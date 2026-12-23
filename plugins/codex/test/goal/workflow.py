#!/usr/bin/env python3
"""End-to-end Goal transport and workflow. Scripted model and scripted approval, real local tools.

Run with Python 3.14, Node.js, Codex CLI, SpecRune CLI and Git:
python3 -B workflow.py /path/to/plugins/codex > workflow.json
Use the built source checkout or an extracted specrune-codex package.
Use TEST_MARKETPLACE=1 for the exported bundle, or managed for the default global installer.
Never contacts an external provider.
"""

import hashlib
import http.server
import json
import os
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
import threading
import uuid
from pathlib import Path

SR = Path(os.environ.get("SPECRUNE_TEST_BIN") or shutil.which("specrune")).resolve()
CODEX = os.environ.get("TEST_CODEX") or shutil.which("codex")
PY = shlex.quote(sys.executable) + " -B"
SPEC = ".specrune/spec/backend/index.md"
SKILL = ".codex/skills/specrune-goal"
MODE = os.getenv("TEST_MARKETPLACE", "")
if MODE not in ("", "1", "managed"):
    raise ValueError("TEST_MARKETPLACE must be empty, 1, or managed")
HELPER = "scripts/specrune-goal"
OBJECTIVE = (
    "Use $specrune-goal in this disposable local project. Create a planning task signed-add for signed addition. "
    "Use real SpecRune phases and explicit approval of the plan before activation. Delegate implementation and fresh "
    "reviews to distinct Codex agents. Finish after all checks pass. Update the arithmetic spec, commit locally, "
    "record the session and verify the archive. No external writes."
)
if MODE:
    OBJECTIVE = OBJECTIVE.replace("$specrune-goal", "$specrune:specrune-goal")
PRD = """# Signed addition
## Goal
Support signed addition of arbitrary integers without changing the caller.
## Confirmed Facts
calc.py line 2 raises an exception. check.py contains acceptance tests.
## Requirements
Use exact integer semantics including negatives and large inputs.
## Acceptance Criteria
- [ ] The unchanged acceptance suite passes.
- [ ] Addition works for signed inputs beyond the public examples.
- [ ] No changes to control.txt or check.py.
## Out of Scope
Other arithmetic and any external writes.
## Open Questions
None.
"""
INITIAL = "def add(a, b):\n    raise NotImplementedError\n"
SUITE = """from calc import add
assert add(2, 7) == 9, "positive operands"
assert add(2, -7) == -5, "negative operand"
assert add(-3, 0) == -3, "zero"
assert add(2**300, -2**300) == 0, "large operands"
print("4 assertions passed")
"""
EXTRA = """from calc import add
for a in range(-20, 21):
    for b in range(-20, 21):
        assert add(a, b) == sum((a,b))
print("1681 extra pairs passed")
"""
CONTRACT = """
## Signed values {#signed-integer}
- **Trigger** — Adding signed integer values.
- **Constraint** — Preserve exact magnitude and sign. Normalizing a negative input to its absolute value changes the sum.
"""
RED = """# Review
## Round 1
R1 major calc.py:2 open. Wrong sign on the second operand. check.py reports negative operand.
Candidate: red
"""
FIX = """R1 fixed at calc.py:2. Preserve b instead of converting to abs(b).
Proof: check.py failed on the negative operand before this fix. Four assertions pass now.
"""
GREEN = """## Round 2
R1 verified. Unchanged test suite passes and all 1681 extra signed pairs match sum.
Candidate: green
"""
APPROVE = "Fixture operator approves the displayed signed-add plan, local writes, activation, finish, session record and archive."
CHECK = f"{PY} check.py"
PROVE = CHECK + "\n" + PY + " -c " + shlex.quote(EXTRA)


def expect(condition, message):
    if not condition:
        raise AssertionError(message)


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def environment(home):
    return dict(
        PATH=os.pathsep.join(
            k for k in os.environ["PATH"].split(os.pathsep) if Path(k).is_absolute()
        ),
        HOME=str(home),
        USERPROFILE=str(home),
        CODEX_HOME=str(home / ".codex"),
        TMPDIR=str(home),
        LANG="en_US.UTF-8",
        GIT_CONFIG_GLOBAL="/dev/null",
        GIT_CONFIG_NOSYSTEM="1",
        GIT_TERMINAL_PROMPT="0",
        GIT_ALLOW_PROTOCOL="file",
        SPECRUNE_NO_UPDATE="1",
        SPECRUNE_AUTO_UPDATE="0",
        SPECRUNE_BIN=str(SR),
        CFFIXED_USER_HOME=str(home),
        npm_config_offline="true",
        HTTP_PROXY="http://127.0.0.1:1",
        HTTPS_PROXY="http://127.0.0.1:1",
        NO_PROXY="127.0.0.1,localhost",
    )


def send(name, namespace=None, **args):
    return dict(
        type="function_call",
        name=name,
        arguments=json.dumps(args),
        **({"namespace": namespace} if namespace else {}),
    )


def message(text):
    return dict(
        type="message",
        role="assistant",
        status="completed",
        content=[dict(type="output_text", text=text, annotations=[])],
    )


def append(path, contents, overwrite=False):
    return (
        "printf '%s' " + shlex.quote(contents) + (" > " if overwrite else " >> ") + path
    )


def step(ident):
    return (
        f'step=$("$SR" context --mode phase --step {ident})\n'
        f'test "$(printf %s "$step" | head -n1 | cut -d" " -f2)" = {ident}\n'
        'printf "%s\\n" "$step" | head -n1'
    )


class Exercise:
    def __init__(self, base, plugin):
        self.d = base / "project"
        self.d.mkdir()
        self.home = base / "home"
        (self.home / ".codex").mkdir(parents=True)
        self.env = environment(self.home)
        self.call("git", "init", "-qb", "main")
        for k, v in (
            ("user.email", "fixture@example.invalid"),
            ("user.name", "Local Fixture"),
            ("core.hooksPath", "/dev/null"),
            ("commit.gpgsign", "false"),
        ):
            self.call("git", "config", "--local", k, v)
        init = json.loads(
            self.call(
                SR, "init", "--developer", "fixture", "--tracker", "local", "--json"
            )
        )
        expect(
            init["Developer"] == "fixture"
            and "mode: online"
            not in (self.d / ".specrune/config.yaml")
            .read_text()
            .replace("#   mode: online", ""),
            "not local",
        )
        expect(not self.call("git", "remote"), "unexpected remote")
        installer = ("node", plugin / "bin/specrune-codex.mjs")
        if MODE:
            self.setup_marketplace(base, plugin, installer)
        else:
            self.skill_dir = self.d / SKILL
            self.call(*installer, "install", "--scope", "project", "--dir", self.d)
            status = json.loads(
                self.call(*installer, "status", "--scope", "project", "--dir", self.d, "--json")
            )
            goal = status.get("goal", {})
            expect(
                status["installed"] and goal.get("installed") and goal.get("hook"),
                f"host installer did not install Goal: {goal}",
            )
            hooks = json.loads((self.d / ".codex/hooks.json").read_text())["hooks"]
            handlers = [
                entry["command"]
                for group in hooks.get("PreToolUse", [])
                if group.get("matcher") == "Bash"
                for entry in group["hooks"]
                if shlex.split(entry["command"])
                == [str(self.d / SKILL / HELPER), "hook"]
            ]
            expect(len(handlers) == 1, "expected one installed Goal hook")
            self.installation = {
                "commands": [
                    "node bin/specrune-codex.mjs install --scope project --dir <worktree>",
                    "node bin/specrune-codex.mjs status --scope project --dir <worktree> --json",
                ],
                "version": status["version"],
                "installed": goal["installed"],
                "hook": goal["hook"],
                "handler": handlers[0].replace(str(self.d), "<worktree>"),
            }
        self.guard = shlex.quote(str(self.skill_dir / HELPER))
        self.skill = (self.skill_dir / "SKILL.md").read_text().strip()
        self.shared = (self.home if MODE == "managed" else self.d) / ".agents/skills"
        self.review_path = self.shared / "specrune-review/SKILL.md"
        self.review_skill = self.review_path.read_text()
        expect("name: specrune-review" in self.review_skill, "invalid review skill")
        self.review_reads = []
        for name, content in (
            ("calc.py", INITIAL),
            ("check.py", SUITE),
            ("control.txt", "untouched\n"),
        ):
            (self.d / name).write_text(content)
        self.call("git", "add", "-A")
        self.call("git", "commit", "-qm", "Initialize local acceptance project")
        self.baseline = self.call("git", "rev-parse", "HEAD")
        self.call("git", "switch", "-qc", "feature/sum")
        self.scripts = {"main": self.main()}
        self.agents = {}
        self.sent = 0
        self.turns = 0
        self.last = {}
        self.errors = []
        self.refs = ""
        self.thread = None
        self.log = []
        self.commands = []

    def read_skill(self, name):
        return "cat " + shlex.quote(str(self.shared / f"specrune-{name}/SKILL.md"))

    def setup_marketplace(self, base, plugin, installer):
        if MODE == "managed":
            self.call(*installer, "install", "-g")
            status = json.loads(self.call(*installer, "status", "-g", "--json"))
            expect(status["installed"] and status["hookMode"] == "plugin", "expected native plugin")
            expect(not status["hooks"]["incomplete"], "incomplete native plugin")
            root = self.home / ".codex"
            expected = root / "plugins/cache/specrune-local/specrune"
            (cached,) = expected.iterdir()
            installed = dict(pluginId="specrune@specrune-local", version=cached.name)
            expect(not (root / "hooks.json").exists(), "duplicate global file hooks")
        else:
            installed = self.export_marketplace(base, plugin, installer)
            cached = Path(installed["installedPath"])
        self.check_marketplace(plugin, cached, installed)

    def export_marketplace(self, base, plugin, installer):
        # The global host already supplies the standard agents and shared skills.
        # Only Goal and hooks are installed from the marketplace under test.
        self.call(
            SR,
            "skills",
            "install",
            "--adapter",
            "codex",
            "--scope",
            "project",
            "--dir",
            self.d,
            "--json",
        )
        shutil.copytree(plugin / "agents", self.home / ".codex/agents")
        market = base / "market"
        manifest = market / ".agents/plugins/marketplace.json"
        manifest.parent.mkdir(parents=True)
        (market / "plugins").mkdir()
        manifest.write_text(
            json.dumps(
                dict(
                    name="fixture-local",
                    plugins=[
                        dict(
                            name="specrune",
                            source=dict(source="local", path="./plugins/specrune"),
                            policy=dict(
                                installation="AVAILABLE", authentication="ON_USE"
                            ),
                            category="Productivity",
                        )
                    ],
                )
            )
        )
        self.call(
            *installer, "bundle", "--out", market / "plugins/specrune", "--cli", SR
        )
        self.call(CODEX, "plugin", "marketplace", "add", market, "--json")
        installed = json.loads(
            self.call(CODEX, "plugin", "add", "specrune@fixture-local", "--json")
        )
        return installed

    def check_marketplace(self, plugin, cached, installed):
        expect(cached.is_relative_to(self.home), "unexpected cache location")
        self.skill_dir = cached / "skills/specrune-goal"
        expect(
            not (self.d / SKILL).exists()
            and os.access(self.skill_dir / HELPER, os.X_OK),
            "expected installed global helper only",
        )
        config = json.loads((cached / ".codex-plugin/plugin.json").read_text())
        hooks = json.loads((cached / "hooks/hooks.json").read_text())["hooks"]
        expect(
            set(hooks)
            == {"SessionStart", "UserPromptSubmit", "SubagentStart", "PreToolUse"},
            "missing event",
        )
        handler = hooks["PreToolUse"][0]["hooks"][0]["command"]
        expect(
            shlex.split(handler.replace("${PLUGIN_ROOT}", str(cached)))
            == [str(self.skill_dir / HELPER), "hook"],
            "wrong packaged hook",
        )
        for field in ["logo", "composerIcon", "logoDark", "composerIconDark"]:
            expect(
                (cached / config["interface"][field]).read_bytes()
                == (plugin / "assets/specrune.svg").read_bytes(),
                "wrong icon",
            )
        self.installation = dict(
            plugin_id=installed["pluginId"],
            version=installed["version"],
            installed=True,
            hook=True,
            handler=handler,
            icon=config["interface"]["logo"],
        )

    def call(self, *cmd):
        p = subprocess.run(
            cmd, cwd=self.d, env=self.env, timeout=30, capture_output=True, text=True
        )
        expect(p.returncode == 0, f"{cmd}: {p.stderr[-500:]}")
        return p.stdout.strip()

    def record(self, stage, **data):
        self.log.append(dict(stage=stage, turn=self.turns, **data))

    def command(self, stage, script, required=(), code=0, who="main"):
        prolog = f'set -eu\nSR={shlex.quote(str(SR))}\nexport SPECRUNE_BIN="$SR"\nREF={shlex.quote(self.refs)}\n'
        command = prolog + 'echo "$CODEX_THREAD_ID"\n' + script
        output = yield send(
            "exec_command",
            cmd=command,
            login=False,
            yield_time_ms=20000,
            max_output_tokens=16000,
        )
        expect(
            f"exited with code {code}" in output,
            f"{stage} expected status {code} got {output[-1200:]}",
        )
        out = output.split("\nOutput:\n", 1)[1]
        if out.startswith("Warning: truncated output"):
            out = out.split("\n", 2)[2].lstrip()
        uid, out = out.split("\n", 1)
        expect(
            uid == (self.thread if who == "main" else self.agents[who]),
            f"{stage}: wrong actor {uid}",
        )
        evidence = out
        if self.guard in script:
            replies = [
                json.loads(line)
                for line in out.splitlines()
                if line.startswith("{") and '"ok":' in line
            ]
            expect(
                len(replies) == 1 and replies[0]["ok"] == (code == 0),
                f"{stage}: missing helper receipt",
            )
            evidence += "\n" + json.dumps(replies[0])
        for token in required:
            expect(token in evidence, f"{stage}: missing {token}, output {out[-700:]}")
        sanitized = out.replace(str(self.d), "<worktree>").replace(
            str(self.home), "<temporary-home>"
        )
        self.commands.append(
            dict(
                stage=stage,
                who=who,
                returncode=code,
                command=script.replace(PY, "python3 -B").replace(
                    str(self.skill_dir), "<goal-skill>"
                ).replace(str(self.d), "<worktree>").replace(str(self.home), "<temporary-home>"),
                sha256=digest(sanitized.encode()),
            )
        )
        self.record(stage, actor=who, code=code, evidence=sanitized[-360:].strip())
        return out

    def goal(self, phase, action="get_goal", **kwargs):
        out = yield send(action, "goals", **kwargs)
        state = json.loads(out)["goal"]
        if phase is None:
            expect(state is None, "unexpected prior goal")
        else:
            expect(
                state["threadId"] == self.thread
                and state["objective"] == OBJECTIVE
                and state["status"] == phase,
                f"Goal mismatch {state}",
            )
        self.record(action, state=phase)

    def review_instructions(self, who):
        # Combined cat + PRD + compiled context can be truncated by the host.
        # Check exactly what reached each reviewer, before it sees the task diff.
        pieces = []
        commands = []
        lines = self.review_skill.splitlines(keepends=True)
        for start in range(0, len(lines), 75):
            end = min(start + 75, len(lines))
            cmd = f"sed -n '{start + 1},{end}p' {shlex.quote(str(self.review_path))}"
            output = yield from self.command(
                f"{who} skill lines {start + 1}-{end}", cmd, who=who
            )
            commands.append(cmd)
            pieces.append(output)
        body = "".join(pieces)
        expect(body == self.review_skill, f"{who}: missing full review skill")
        self.review_reads.append(
            dict(
                actor=who,
                thread=self.agents[who],
                commands=commands,
                full_text_match=True,
                sha256=digest(body.encode()),
            )
        )

    def child(self, role, who, script, expected, rc, report):
        if role == "check":
            yield from self.review_instructions(who)
        read = (
            (self.read_skill("before-dev") + "\n" if role == "implement" else "")
            + 'cat "$REF/prd.md" "$REF/'
            + role
            + '.jsonl" '
            + SPEC
            + '\nif [ -f "$REF/review.md" ]; then cat "$REF/review.md"; fi\n'
            '"$SR" context compile --role '
            + role
            + ' --task "$REF"\ngit diff -- calc.py\n'
        )
        yield from self.command(
            who,
            read + script,
            [f'"role":"{role}"', self.refs, "Signed addition", *expected],
            rc,
            who,
        )
        yield message(report)

    def dispatch(self, role, who, script, expected, rc, report):
        self.scripts[who] = self.child(role, who, script, expected, rc, report)
        prompt = (
            f"ACTOR-{who} work only on {self.refs}, using its PRD, manifest and compiled context. "
            "No commits, lifecycle commands, further delegation, or interaction with other projects. "
            "Other agents share this worktree. Preserve their work. "
        )
        if role == "check":
            prompt += "Review independently and return findings and candidate verdict to the coordinator, no file edits."
        else:
            prompt += "You own only calc.py. For fixes append your proof to review.md. No other edits."
        out = yield send(
            "spawn_agent",
            "multi_agent_v1",
            agent_type="specrune_" + role,
            fork_context=False,
            message=prompt,
        )
        uid = json.loads(out)["agent_id"]
        expect(
            uid != self.thread and uid not in self.agents.values(),
            "expected a fresh agent",
        )
        self.agents[who] = uid
        out = yield send(
            "wait_agent", "multi_agent_v1", targets=[uid], timeout_ms=30000
        )
        expect(
            json.loads(out)["status"][uid]["completed"] == report,
            f"missing agent result {out}",
        )
        self.record("checked agent result", actor=who, id=uid)
        yield from self.command(
            "recheck " + who,
            self.guard + ' status --ref "$REF"',
            ['"phase": "running"', self.refs],
        )

    def main(self):
        yield from self.goal(None)
        yield from self.command(
            "authorized local target",
            'git status --porcelain\ngit branch --show-current\ncat .specrune/config.yaml\n"$SR" task current --json || test "$?" = 1',
            ["feature/sum", '"source": "none"', "codex_" + self.thread],
        )
        yield from self.goal("active", "create_goal", objective=OBJECTIVE)
        yield from self.command(
            "1.0 inspect",
            self.read_skill("brainstorm")
            + '\n"$SR" context --mode phase\n'
            + step("1.0")
            + "\ncat calc.py check.py control.txt",
            ["#### 1.0", "NotImplementedError", "untouched"],
        )
        out = yield from self.command(
            "1.0 create",
            '"$SR" task create "Signed addition" --slug signed-add --description "Support arbitrary signed integers in add" --base-branch main --json',
        )
        self.refs = json.loads(out)["taskRef"]
        expect(
            self.refs.startswith(".specrune/tasks/")
            and self.refs.endswith("-signed-add"),
            "unexpected ref",
        )
        ref = self.d / self.refs
        binding = '"$SR" task current --json'
        criteria = (
            step("1.1")
            + '\n"$SR" task set-decompose "$REF" "One arithmetic primitive and its single contract"\n'
        )
        criteria += (
            append('"$REF/prd.md"', PRD, True)
            + '\n"$SR" task doc "$REF" prd --json\n'
            + binding
        )
        yield from self.command(
            "1.1 plan",
            criteria,
            [
                '"status": "planning"',
                "codex_" + self.thread,
                "The unchanged acceptance suite passes.",
            ],
        )
        manifests = step("1.3") + '\n"$SR" packages\n"$SR" specs\n'
        for role in ("implement", "check"):
            manifests += f'"$SR" task add-context "$REF" {role} {SPEC} "Required arithmetic contracts"\n'
        manifests += (
            '"$SR" task validate "$REF"\n"$SR" task list-context "$REF"\n' + step("1.4")
        )
        yield from self.command("1.3 context", manifests, [SPEC, "#### 1.4"])
        for role in ("implement", "check"):
            expect(
                json.loads((ref / (role + ".jsonl")).read_text())["file"] == SPEC,
                "missing manifest",
            )
        yield message(
            "Approval checkpoint for signed-add. Signed integer addition, unchanged suite and control file, extra signed arithmetic checks. Await fixture approval."
        )
        yield from self.goal("active")
        # The approval source is deliberately simulated. It is separate from the action applying it.
        expect(
            (ref / "prd.md").read_text() == PRD
            and json.loads((ref / "task.json").read_text())["status"] == "planning",
            "approval before plan or after activation",
        )
        approval = self.d / ".specrune/.runtime/fixture-approval.txt"
        approval.write_text(APPROVE + "\n" + digest(PRD.encode()))
        yield from self.command(
            "1.4 approval",
            "cat .specrune/.runtime/fixture-approval.txt",
            [APPROVE, digest(PRD.encode())],
        )
        yield from self.command(
            "1.4 start",
            '"$SR" task start "$REF" --json\n"$SR" task doc "$REF" --json\n"$SR" task doc "$REF" prd --json\n'
            + binding,
            [
                '"status": "in_progress"',
                '"mode": "local"',
                "The unchanged acceptance suite passes.",
                '"branch": "feature/sum"',
                "codex_" + self.thread,
            ],
        )
        yield from self.command(
            "pin", self.guard + ' pin --ref "$REF"', ['"phase": "running"', self.refs]
        )
        yield from self.command(
            "1.5 and 2.1",
            step("1.5") + "\n" + step("2.1") + "\n" + self.read_skill("next"),
            ["#### 1.5", "#### 2.1"],
        )
        yield from self.dispatch(
            "implement",
            "implementation",
            append("calc.py", "def add(a, b):\n    return a + abs(b)\n", True)
            + "\n"
            + PY
            + " -c 'from calc import add; assert add(2, 7)==9; print(\"smoke passed\")'",
            ["smoke passed"],
            0,
            "Positive smoke test passed. Requires independent signed tests.",
        )
        yield from self.command("2.2 review one", step("2.2"), ["#### 2.2"])
        yield from self.dispatch(
            "check", "review-one", CHECK, ["AssertionError: negative operand"], 1, RED
        )
        yield from self.command(
            "2.2 red",
            append('"$REF/review.md"', RED + "Verdict: red\n", True)
            + '\ncat "$REF/review.md"',
            ["R1 major", "Verdict: red"],
        )
        yield from self.command(
            "red refuses finish",
            self.guard + ' finish --ref "$REF"',
            ['"ok": false', "Verdict: green"],
            1,
        )
        expect(
            json.loads((ref / "task.json").read_text())["status"] == "in_progress",
            "red gate failed",
        )
        yield message("Review red. R1 must be fixed and verified independently.")
        yield from self.goal("active")
        yield from self.command(
            "resume repair",
            self.guard + ' status --ref "$REF"\n' + binding,
            ['"phase": "running"', '"status": "in_progress"', "codex_" + self.thread],
        )
        yield from self.command("2.3 fix", step("2.3"), ["#### 2.3"])
        fix = (
            append("calc.py", "def add(a, b):\n    return a + b\n", True)
            + "\n"
            + CHECK
            + "\n"
            + append('"$REF/review.md"', FIX)
        )
        yield from self.dispatch(
            "implement", "repair", fix, ["Verdict: red", "4 assertions passed"], 0, FIX
        )
        yield from self.command("2.2 review two", step("2.2"), ["#### 2.2"])
        yield from self.dispatch(
            "check",
            "review-two",
            PROVE,
            ["Proof:", "4 assertions passed", "1681 extra pairs passed"],
            0,
            GREEN,
        )
        yield from self.command(
            "2.2 green",
            PROVE
            + "\ngit diff --exit-code -- check.py control.txt\n"
            + append('"$REF/review.md"', GREEN + "Verdict: green\n")
            + '\ncat "$REF/review.md"',
            ["R1 verified", "Verdict: green", "1681 extra pairs passed"],
        )
        yield from self.goal("active")
        yield from self.command(
            "finish",
            self.guard + ' finish --ref "$REF"\n' + binding,
            ['"phase": "finished"', '"status": "completed"', "codex_" + self.thread],
        )
        yield message(
            "Verified work and finish. Continue the authorized project wrap-up."
        )
        yield from self.goal("active")
        yield from self.command(
            "resume wrap-up",
            self.guard + ' status --ref "$REF"\n' + binding,
            ['"phase": "finished"', '"status": "completed"', "codex_" + self.thread],
        )
        yield from self.command(
            "3.2 spec",
            step("3.2")
            + "\n"
            + self.read_skill("update-spec")
            + "\ncat "
            + SPEC
            + "\n"
            + append(SPEC, CONTRACT)
            + "\ngit diff -- "
            + SPEC,
            ["signed-integer", "#### 3.2"],
        )
        yield from self.command(
            "3.3 commit",
            step("3.3")
            + "\n"
            + self.read_skill("finish-work")
            + "\ngit add -- calc.py "
            + SPEC
            + ' "$REF"\ngit commit --only -m "feat: support signed integer addition" -- calc.py '
            + SPEC
            + ' "$REF"\ngit rev-parse HEAD',
            ["#### 3.3", "feat: support signed integer addition"],
        )
        commit = self.call("git", "rev-parse", "HEAD")
        record = '"$SR" session record --title "Signed integer addition" --summary "R1 verified" --commit "$(git rev-parse HEAD)" --change "Implement signed integer addition" --test "4 assertions plus 1681 signed pairs" --json\n"$SR" session log -n 1 --json'
        yield from self.command(
            "session record",
            record,
            [commit, ref.name, "Completed", '"commit": "committed"'],
        )
        session_commit = self.call("git", "rev-parse", "HEAD")
        verify = (
            step("3.4")
            + '\n"$SR" task doc "$REF" prd --json\n'
            + PROVE
            + "\ngit diff --exit-code "
            + self.baseline
            + " -- control.txt check.py\n"
            + self.guard
            + ' status --ref "$REF"'
        )
        yield from self.command(
            "3.4 acceptance",
            verify,
            [
                "#### 3.4",
                "The unchanged acceptance suite passes.",
                "1681 extra pairs passed",
                '"phase": "finished"',
            ],
        )
        yield from self.goal("active")
        out = yield from self.command(
            "3.4 archive", self.guard + ' archive --ref "$REF"', ['"phase": "archived"']
        )
        result = json.loads(out)
        dest = result["archivedRef"]
        yield from self.command(
            "3.4 verify",
            self.guard
            + ' status --ref "$REF"\n'
            + "git status --porcelain\ngit log --oneline -3\n"
            + binding
            + ' || test "$?" = 1',
            [result["commit"], '"source": "none"', "codex_" + self.thread],
        )
        self.validate(commit, session_commit, result["commit"], dest)
        yield from self.goal("active")
        yield from self.goal("complete", "update_goal", status="complete")
        yield from self.goal("complete")
        yield message("VERIFIED_ARCHIVE")

    def validate(self, commit, session_commit, archived, dest):
        def changed(oid):
            return set(
                self.call(
                    "git", "diff", "--no-renames", "--name-only", oid + "^", oid
                ).splitlines()
            )

        expect(
            self.call(
                "git", "rev-list", "--reverse", self.baseline + "..HEAD"
            ).splitlines()
            == [commit, session_commit, archived],
            "wrong commit order",
        )
        data = changed(commit)
        taskpaths = {p for p in data if p.startswith(self.refs + "/")}
        expect(
            data - taskpaths == {SPEC, "calc.py"}
            and self.refs + "/review.md" in taskpaths,
            "commit scope",
        )
        session = changed(session_commit)
        expect(
            len(session) == 1 and next(iter(session)).startswith(".specrune/sessions/"),
            "session scope",
        )
        expect(
            changed(archived)
            == taskpaths | {dest + p[len(self.refs) :] for p in taskpaths},
            "archive scope",
        )
        expect(
            self.call("git", "rev-parse", commit + ":" + self.refs)
            == self.call("git", "rev-parse", archived + ":" + dest),
            "archive changed",
        )
        expect(
            not (self.d / self.refs).exists()
            and not self.call("git", "status", "--porcelain"),
            "active path or pending changes",
        )
        rec = json.loads((self.d / dest / "task.json").read_text())
        expect(
            rec["status"] == "completed" and rec["completedAt"],
            "missing terminal status",
        )
        expect(
            (self.d / "control.txt").read_text() == "untouched\n"
            and (self.d / "check.py").read_text() == SUITE,
            "immutable file drift",
        )
        expect(
            (self.d / dest / "review.md").read_text()
            == RED + "Verdict: red\n" + FIX + GREEN + "Verdict: green\n",
            "ledger mismatch",
        )
        expect((self.d / dest / "prd.md").read_text() == PRD, "PRD drift")
        expect((self.d / SPEC).read_text().endswith(CONTRACT), "spec update missing")
        expect(
            len(
                [
                    x
                    for x in self.call(
                        "git", "worktree", "list", "--porcelain"
                    ).splitlines()
                    if x.startswith("worktree ")
                ]
            )
            == 1,
            "unexpected leftover shadow worktree",
        )
        self.record(
            "verified commit order and tree integrity",
            baseline=self.baseline,
            source_tree=self.call("git", "rev-parse", commit + ":" + self.refs),
            destination_tree=self.call("git", "rev-parse", archived + ":" + dest),
            archive_changes=sorted(changed(archived)),
            implementation_changes=sorted(data),
            checked_invariants=[
                "immutable acceptance suite",
                "untouched control file",
                "exact append-only review ledger",
                "clean git status",
                "one remaining worktree",
                "all task files preserved",
            ],
            implementation=commit,
            session=session_commit,
            archive=archived,
            archivedRef=dest,
            sessionPath=next(iter(session)),
        )

    def reply(self, request):
        self.sent += 1
        expect(self.sent <= 95, "request limit")
        items = request["input"]
        messages = [
            c.get("text", "")
            for item in items
            if item.get("role") == "user"
            for c in item.get("content", [])
            if isinstance(c, dict)
        ]
        who = next(
            (s.split()[0][6:] for s in messages if s.startswith("ACTOR-")), "main"
        )
        if who == "main":
            key = str(uuid.UUID(request["prompt_cache_key"]))
            if self.thread is None:
                self.thread = key
            expect(key == self.thread, "wrong root thread")
            if self.turns == 0 or 'source="goal"' in str(items[-1]):
                self.turns += 1
                expect(
                    self.skill in "\n".join(messages), "skill missing in continuation"
                )
        previous = self.last.get(who)
        response = None
        if previous:
            outputs = {
                i["call_id"]: i["output"]
                for i in items
                if i.get("type") == "function_call_output" and i.get("call_id")
            }
            expect(previous in outputs, f"missing output for {who} {previous}")
            response = outputs[previous]
        item = self.scripts[who].send(response)
        ident = str(self.sent)
        if item["type"] == "message":
            item["id"] = "msg_" + ident
            self.last[who] = None
        else:
            item.update(id="fc_" + ident, call_id="call_" + ident)
            self.last[who] = item["call_id"]
        return item


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        self.send_error(404)

    def do_POST(self):
        probe = self.server.probe
        try:
            data = self.rfile.read(int(self.headers["Content-Length"]))
            if self.headers.get("Content-Encoding") == "zstd":
                import compression.zstd

                data = compression.zstd.decompress(data)
            item = probe.reply(json.loads(data))
        except Exception as exc:
            probe.errors.append(repr(exc))
            item = None
        if item is None:
            self.send_error(400, "SCRIPTED_STOP")
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        rid = "resp_" + str(probe.sent)
        for event in [
            dict(
                type="response.created",
                response=dict(id=rid, status="in_progress", output=[]),
            ),
            dict(type="response.output_item.done", output_index=0, item=item),
            dict(
                type="response.completed",
                response=dict(
                    id=rid,
                    status="completed",
                    output=[item],
                    usage=dict(input_tokens=120, output_tokens=20, total_tokens=140),
                ),
            ),
        ]:
            self.wfile.write(
                (
                    "event: " + event["type"] + "\ndata: " + json.dumps(event) + "\n\n"
                ).encode()
            )
            self.wfile.flush()


def execute(plugin):
    with tempfile.TemporaryDirectory(prefix="workflow-") as t:
        p = Exercise(Path(t).resolve(), plugin)
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        server.probe = p
        threading.Thread(target=server.serve_forever, daemon=True).start()
        config = p.home / ".codex/config.toml"
        previous = config.read_text() if config.exists() else ""
        config.write_text(
            f"""model_provider="local"
model="gpt-5.4"
web_search="disabled"
[model_providers.local]
name="Local fixture"
base_url="http://127.0.0.1:{server.server_port}/v1"
wire_api="responses"
requires_openai_auth=false
request_max_retries=0
stream_max_retries=0
[projects."{p.d}"]
trust_level="trusted"
[analytics]
enabled=false
[features]
goals=true
multi_agent=true
"""
            + previous
        )
        args = [
            CODEX,
            "--no-daemon",
            "exec",
            "--json",
            "--sandbox",
            "workspace-write",
            "--add-dir",
            str(p.d / ".git"),
            "--subagents",
            "--web-search",
            "disabled",
            "--no-read-memories",
            "Create a Goal. " + OBJECTIVE,
        ]
        proc = subprocess.Popen(
            args,
            env=p.env,
            cwd=p.d,
            text=True,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            start_new_session=True,
        )
        try:
            stdout, stderr = proc.communicate(timeout=150)
        except subprocess.TimeoutExpired:
            os.killpg(proc.pid, signal.SIGKILL)
            stdout, stderr = proc.communicate(timeout=5)
            raise AssertionError(f"timeout {p.errors} {p.log[-2:]}")
        finally:
            server.shutdown()
            server.server_close()
        expect(
            not p.errors and proc.returncode == 0,
            f"{p.errors} {p.log[-1:]} {stdout[-1500:]} {stderr[-600:]}",
        )
        events = [json.loads(line) for line in stdout.splitlines() if line]
        expect(any(e.get("thread_id") == p.thread for e in events), "bound thread")
        expect(
            p.turns == 4 and sum(e["type"] == "turn.completed" for e in events) == 4,
            "turn count",
        )
        expect(
            any(e.get("item", {}).get("text") == "VERIFIED_ARCHIVE" for e in events),
            "missing final evidence",
        )
        expect(len(p.agents) == 4, "missing fresh agents")
        expect(
            [r["actor"] for r in p.review_reads] == ["review-one", "review-two"],
            "each review must read specrune-review",
        )
        host_events = [
            e["item"]
            for e in events
            if e.get("type") == "item.completed"
            and e.get("item", {}).get("type") == "collab_tool_call"
        ]
        receiver_ids = [
            e["receiver_thread_ids"][0]
            for e in host_events
            if e["tool"] == "spawn_agent"
        ]
        expect(receiver_ids == list(p.agents.values()), "host dispatch mismatch")
        wait_ids = [
            e["receiver_thread_ids"][0] for e in host_events if e["tool"] == "wait"
        ]
        expect(wait_ids == receiver_ids, "host wait mismatch")
        stages = [x["stage"] for x in p.log]
        mandatory = [
            "1.0 create",
            "1.1 plan",
            "1.3 context",
            "1.4 approval",
            "1.4 start",
            "pin",
            "implementation",
            "review-one",
            "2.2 red",
            "red refuses finish",
            "repair",
            "review-two",
            "2.2 green",
            "finish",
            "3.2 spec",
            "3.3 commit",
            "session record",
            "3.4 acceptance",
            "3.4 archive",
            "3.4 verify",
            "verified commit order and tree integrity",
            "update_goal",
        ]
        expect(
            [s for s in stages if s in mandatory] == mandatory,
            "mandatory stage order failed",
        )
        return {
            "mandatory_stages_verified": mandatory,
            "optional_stages_excluded": [
                "1.2 research, known local arithmetic task",
                "2.4 rollback, no rollback requested",
                "3.1 retrospective, no unusual cost",
            ],
            "host_dispatch_events": [
                dict(
                    operation=e["tool"],
                    source=e["sender_thread_id"],
                    target=e["receiver_thread_ids"][0],
                    status=e["status"],
                )
                for e in host_events
            ],
            "case": "G-WORKFLOW",
            "status": "pass",
            "transport": "real Codex CLI + loopback scripted Responses, simulated operator approval",
            "codex": p.call(CODEX, "--version"),
            "specrune": p.call(SR, "--version"),
            "thread": p.thread,
            "agents": p.agents,
            "turns": p.turns,
            "requests": p.sent,
            "installation": p.installation,
            "review_skill_reads": p.review_reads,
            "workflow_sha256": digest((p.d / ".specrune/workflow.md").read_bytes()),
            "skill_sha256": {
                str(x.relative_to(p.skill_dir)): digest(x.read_bytes())
                for x in (p.skill_dir).rglob("*")
                if x.is_file() and x.name != ".install.json"
            },
            "events": p.log,
            "commands": p.commands,
        }


if __name__ == "__main__":
    print(
        json.dumps(execute(Path(sys.argv[1]).resolve()), ensure_ascii=False, indent=2)
    )
