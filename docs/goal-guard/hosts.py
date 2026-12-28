"""PTY acceptance for the packaged host commands with a real CLI and offline model stubs."""
import concurrent.futures
import json
import os
import pty
import re
import select
import subprocess as sp
import tempfile
import time
from pathlib import Path

SOURCE = Path(__file__).resolve().parents[2]
CLI = Path(os.getenv("SPECRUNE_BIN", SOURCE / "bin/specrune")).resolve()
RESPONSES = list(map(json.dumps, [
    {"writes": [{"path": "result.txt", "text": "NO"}]},
    {"verdict": "red", "verified": {}, "findings": [
        {"location": "result.txt:1", "evidence": "NO", "reason": "Expected OK"}]},
    {"writes": [{"path": "result.txt", "text": "OK"}],
     "fixes": {"F1": {"change": "corrected output", "proof": "result.txt:1 TestResult expected OK, got NO"}}},
    {"verdict": "green", "findings": [], "verified": {"F1": "TestResult passes with OK"}},
]))

FAKE = '''#!/usr/bin/env python3
import json, sys
from pathlib import Path
prompt=sys.stdin.read()
i=0
folder=Path.home()
while (folder/str(i)).exists(): i+=1
actions=["implement","review","fix","review"]
if (folder/"tdd").exists(): actions.insert(0,"test")
if (folder/"retry-review").exists(): actions.insert(1,"review")
action=actions[i]
assert '"action":"'+action+'"' in prompt and 'Write OK' in prompt
(folder/str(i)).write_text(action)
if (folder/"block").exists():
    import time
    time.sleep(30)
text=json.loads((folder/"answers").read_text())[i]
host=Path(sys.argv[0]).name
if host=="codex":
    for e in [{"type":"thread.started","thread_id":"fixture"},{"type":"turn.started"},
            {"type":"item.completed","item":{"type":"agent_message","text":text}},{"type":"turn.completed"}]:
        print(json.dumps(e))
elif host=="opencode":
    for t in ["step_start","text","step_finish"]:
        print(json.dumps(dict(type=t,sessionID="s",part=dict(type=t.replace("_","-"),text=text,
            reason="stop",sessionID="s",messageID="m"))))
else:
    print(text)
'''


def terminal(cmd, env, root, ok=True):
    master, slave = pty.openpty()
    try:
        with sp.Popen(cmd, cwd=root, env=env, stdin=slave, stderr=slave, stdout=slave) as child:
            output = b""
            start = time.monotonic()
            approved = False
            while True:
                if time.monotonic() - start > 100:
                    child.kill()
                    raise TimeoutError(output[-2000:])
                if select.select([master], [], [], 0.10)[0]:
                    output += os.read(master, 8192)
                    challenge = re.search(rb" ([a-f0-9]{8}) > ", output)
                    if challenge and not approved:
                        os.write(master, challenge[1] + b"\n")
                        approved = True
                elif child.poll() is not None:
                    break
        assert (child.returncode == 0) == ok, output.decode(errors="replace")[-3000:]
        return [json.loads(line) for line in output.splitlines() if line.startswith(b'{"reason":')]
    finally:
        os.close(master)
        os.close(slave)


def fixture(home, host):
    root = home / "repo"
    root.mkdir()
    key = host + "_fixture"
    env = dict(PATH=str(home) + os.pathsep + os.environ["PATH"], HOME=str(home), USERPROFILE=str(home),
               GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull, GIT_AUTHOR_NAME="Fixture",
               GIT_AUTHOR_EMAIL="test@example.org", GIT_COMMITTER_NAME="Fixture", GIT_COMMITTER_EMAIL="test@example.org",
               SPECRUNE_NO_UPDATE="1", SPECRUNE_AUTO_UPDATE="0", SPECRUNE_BIN=str(CLI))
    env.update(TMPDIR=str(home), XDG_CONFIG_HOME=str(home / "config"), XDG_DATA_HOME=str(home / "data"),
               XDG_STATE_HOME=str(home / "state"), XDG_CACHE_HOME=str(home / "cache"))

    def run(*args):
        return sp.check_output(args, env=env, cwd=root, timeout=20, text=True).strip()

    def cli(*args):
        return json.loads(run(CLI, *args, "--context-key", key, "--json"))

    run("git", "init", "-q", "-b", "fixture")
    cli("init", "--developer", "fixture", "--tracker", "local")
    ref = cli("task", "create", "test", "--slug", "test", "--description", "Write OK",
              "--base-branch", "main", "--no-start")["taskRef"]
    (root / ref / "prd.md").write_text("# Goal\nWrite OK to result.txt.\n")
    cli("task", "set-decompose", ref, "One file")
    for role in ("implement", "check"):
        cli("task", "add-context", ref, role, ".specrune/spec/backend/index.md", "Fixture")
    cli("task", "start", ref)
    (root / "check.mjs").write_text('import fs from "node:fs"; if(fs.readFileSync("result.txt","utf8") !== "OK") '
                                    '{console.error("TestResult expected OK, got NO");process.exit(1)}')
    run("git", "add", "--", "check.mjs")
    run("git", "commit", "-qm", "fixture")
    command = "specrune-" + host + "-goal"
    if "GOAL_BIN_DIR" in os.environ:
        entry = Path(os.environ["GOAL_BIN_DIR"]) / command
    else:
        entry = SOURCE / "plugins" / host / "bin" / (command + ".mjs")
    base = ["--task", ref, "--context-key", key]
    opts = ["--file", "result.txt", "--verify", '["node","check.mjs"]',
            "--assertion", "TestResult", "--commit", "--finish", "--archive"]

    def drive(mode, *extra, ok=True):
        return terminal(["node", entry, mode, *base, *extra], env, root, ok)

    return root, env, run, drive, opts


def offline(home, host):
    (home / "answers").write_text(json.dumps(RESPONSES))
    exe = home / host
    exe.write_text(FAKE)
    exe.chmod(0o755)


def uninterrupted(root, env, run, drive, opts):
    rounds = drive("run", *opts)
    assert rounds[-1]["next"] == "done"
    assert run("git", "show", "HEAD:result.txt") == "OK"
    assert [r["pending"] for r in rounds if r["reason"] == "reserved"] == [
        "implement", "review", "fix", "review", "commit", "finish", "archive"]


def verify(root, run, drive, opts):
    drive("preview", *opts)
    first = drive("run", *opts, "--steps", "1")
    assert first[-1]["next"] == "review" and first[-1]["reason"] == "confirmed"
    prior = ["--run", first[-1]["run"]]
    assert drive("status", *prior)[0]["reason"] == "active"
    drive("resume", *prior, *opts, "--read", "check.mjs", ok=False)
    rest = drive("resume", *prior, *opts)
    assert rest[-1]["next"] == "done"
    assert drive("status", *prior)[0]["reason"] == "done"
    assert [x["pending"] for x in first + rest if x["reason"] == "reserved"] == [
        "implement", "review", "fix", "review", "commit", "finish", "archive"]
    assert run("git", "show", "HEAD:result.txt") == "OK"
    assert run("git", "diff", "--name-only", "HEAD~1", "HEAD") == "result.txt"
    archived, = (root / ".specrune/tasks/archive").glob("*/*/review.md")
    assert "Verdict: red" in archived.read_text() and "Verdict: green" in archived.read_text()
    assert json.loads(archived.with_name("task.json").read_text())["status"] == "completed"
    assert len(list((root / ".specrune/sessions").glob("*.md"))) == 1


# The proxy only handles fixtures in a temporary directory. Use an actual CLI
# for each request, injecting a lost frame or changing the task before record.
PROXY = '''#!/usr/bin/env python3
import json,os,subprocess,sys
from pathlib import Path
command=[os.environ["REAL_CLI"],*sys.argv[1:]]
if command[1:3]==["session","record"] and os.environ["FAULT"]=="rebind":
    env=os.environ.copy()
    env.pop("SPECRUNE_GOAL_OPERATION",None)
    subprocess.check_output([command[0],"task","create","Other","--slug","other","--description","another",
                             "--context-key","pi_fixture","--json"],env=env)
if command[1]!="hook-serve":
    os.execv(command[0],command)
raw=sys.stdin.buffer.read()
frame=json.loads(raw.split(b"\\r\\n\\r\\n",1)[1])
p=frame["params"]
flag=Path.home()/"once"
kind=os.environ["FAULT"]
if frame["method"]=="goal.guard" and not flag.exists() and p.get("action")=="implement" and p["command"]==kind:
    flag.touch()
    if kind=="begin":
        subprocess.check_output(command,input=raw)
    sys.exit(1)
reply=subprocess.check_output(command,input=raw)
if (frame["method"]=="goal.guard" and not flag.exists() and p.get("action")=="review"
        and kind=="lost-reply-"+p["command"]):
    flag.touch()
    sys.exit(1)
if kind=="legacy":
    reply=reply.replace(b'"goalGuard":1',b'"goalGuard":0')
sys.stdout.buffer.write(reply)
'''


def fault_cli(home, env, kind):
    proxy = home / "cli"
    proxy.write_text(PROXY)
    proxy.chmod(0o755)
    env.update(REAL_CLI=env["SPECRUNE_BIN"], SPECRUNE_BIN=str(proxy), FAULT=kind)


def interrupted(kind):
    with tempfile.TemporaryDirectory() as folder:
        home = Path(folder).resolve()
        offline(home, "pi")
        root, env, run, drive, opts = fixture(home, "pi")
        fault_cli(home, env, kind)
        first = drive("run", *opts, ok=False)
        if kind == "legacy":
            assert not first and not (home / "0").exists()
            assert not (root / ".specrune/.runtime/goal-v1.json").exists()
            return
        prior = ["--run", first[-1]["run"]]
        assert drive("status", *prior)[0]["pending"] == "implement"
        if kind == "begin":
            drive("resume", *prior, *opts, ok=False)
            assert not (home / "0").exists()
            assert drive("cancel", *prior)[0]["pending"] == "implement"
        else:
            rest = drive("resume", *prior, *opts, "--steps", "1")
            assert rest[0]["reason"] == "confirmed"
            assert rest[0]["next"] == "review"
            assert (home / "1").read_text() == "review" and not (home / "2").exists()


def routing():
    with tempfile.TemporaryDirectory() as folder:
        home = Path(folder).resolve()
        other = home / "other"
        other.mkdir()
        offline(home, "pi")
        root, env, run, drive, opts = fixture(home, "pi")
        foreign, _, _, _, _ = fixture(other, "pi")
        env["SPECRUNE_REPO"] = str(foreign)
        env["SPECRUNE_GOAL_OPERATION"] = "wrong"
        uninterrupted(root, env, run, drive, opts)
        task, = (foreign / ".specrune/tasks").glob("*/task.json")
        assert json.loads(task.read_text())["status"] == "in_progress"
        assert not (foreign / "result.txt").exists()
        assert not list((foreign / ".specrune/sessions").glob("*.md"))


def switch():
    with tempfile.TemporaryDirectory() as folder:
        home = Path(folder).resolve()
        offline(home, "pi")
        root, env, run, drive, opts = fixture(home, "pi")
        prior = ["--run", drive("run", *opts, "--steps", "1")[-1]["run"]]
        run(CLI, "task", "create", "Other", "--slug", "other", "--description", "New task",
            "--context-key", "pi_fixture", "--json")
        drive("resume", *prior, *opts, ok=False)
        assert not (home / "1").exists()
        assert drive("cancel", *prior)[0]["reason"] == "revoked"


def regression(scenario):
    with tempfile.TemporaryDirectory() as folder:
        home = Path(folder).resolve()
        offline(home, "pi")
        root, env, run, drive, opts = fixture(home, "pi")
        ref, = (root / ".specrune/tasks").glob("*-test")
        result = root / "result.txt"
        check = root / "check.mjs"
        if scenario == "ignored":
            (root / ".gitignore").write_text("result.txt\n")
            result.write_text("PRIVATE")
            drive("run", *opts[:-3], "--steps", "1", ok=False)
            assert result.read_text() == "PRIVATE" and not (home / "0").exists()
        elif scenario in ("missing", "truncated"):
            if scenario == "missing":
                (root / ".specrune/spec/backend/index.md").unlink()
            else:
                with (ref / "prd.md").open("a") as stream:
                    stream.write("x" * 90000 + "\nRequired: preserve other files.\n")
            drive("run", *opts, "--steps", "1", ok=False)
            assert not (home / "0").exists() and not result.exists()
        elif scenario in ("flaky-implement", "flaky-fix", "infra-implement"):
            # The first verification of OK fails. A second call would pass.
            if scenario != "flaky-fix":
                (home / "answers").write_text(json.dumps([
                    json.dumps({"writes": [{"path": "result.txt", "text": "OK"}]}),
                    json.dumps({"verdict": "green", "findings": [], "verified": {}})]))
            code = "2" if scenario == "infra-implement" else "1"
            check.write_text(check.read_text() +
                             '\nif(!fs.existsSync("once")){fs.writeFileSync("once","");'
                             'console.error("TestResult failed once");process.exit(' + code + ')}')
            drive("run", *opts, ok=False)
            assert (root / "once").exists()
            assert result.read_text() == "OK"
            assert run("node", "check.mjs") == ""
        elif scenario == "rebind":
            fault_cli(home, env, "rebind")
            drive("run", *opts, ok=False)
            bound = json.loads(run(CLI, "task", "current", "--context-key", "pi_fixture", "--json"))
            assert bound["taskRef"].endswith("-other")
            assert not list((root / ".specrune/sessions").glob("*.md"))
            assert json.loads((ref / "task.json").read_text())["status"] == "in_progress"
            return
        elif scenario == "mode":
            first = drive("run", *opts, "--steps", "4")
            assert first[-1]["next"] == "commit" and first[-1]["reason"] == "confirmed"
            result.chmod(result.stat().st_mode | 0o100)
            drive("resume", "--run", first[-1]["run"], *opts, ok=False)
            assert result.read_text() == "OK"
        elif scenario == "invented-proof":
            check.write_text('process.exit(0)')
            drive("run", *opts, ok=False)
            assert (home / "1").read_text() == "review"
            assert not (home / "2").exists()
        elif scenario == "wrong-proof":
            answers = RESPONSES.copy()
            answers[2] = answers[2].replace("got NO", "got something else")
            (home / "answers").write_text(json.dumps(answers))
            drive("run", *opts, ok=False)
            assert (home / "2").read_text() == "fix" and result.read_text() == "NO"
            assert "Proof:" not in (ref / "review.md").read_text()
        elif scenario in ("tdd", "tdd-infra", "tdd-assertion", "tdd-scope"):
            run(CLI, "workflow", "--template", "tdd", "--force")
            opts.extend(["--test-file", "test.txt"])
            (home / "tdd").touch()
            path = "result.txt" if scenario == "tdd-scope" else "test.txt"
            test = json.dumps({"writes": [{"path": path, "text": "OK"}]})
            (home / "answers").write_text(json.dumps([test] + RESPONSES))
            check.write_text(
                'import fs from "node:fs"; const expected = fs.readFileSync("test.txt","utf8");'
                'const actual = fs.existsSync("result.txt") ? fs.readFileSync("result.txt","utf8") : "NO";'
                'if (actual !== expected) { console.error("TestResult expected "+expected+", got "+actual);process.exit(1) }'
                if scenario == "tdd" else
                'console.error("TestResult missing dependency");process.exit(127)' if scenario == "tdd-infra" else
                'console.error("UnexpectedFailure");process.exit(1)')
            out = drive("run", *opts, ok=scenario == "tdd")
            assert (home / "0").read_text() == "test"
            if scenario == "tdd":
                assert [x["pending"] for x in out if x["reason"] == "reserved"] == [
                    "test", "implement", "review", "fix", "review", "commit", "finish", "archive"]
                assert out[-1]["next"] == "done"
                assert run("git", "show", "HEAD:result.txt") == run("git", "show", "HEAD:test.txt") == "OK"
                return
            assert not result.exists() and not (home / "1").exists()
            if scenario != "tdd-scope":
                assert (root / "test.txt").read_text() == "OK"
        elif scenario == "limited":
            out = drive("run", *opts[:-3])
            assert [x["pending"] for x in out if x["reason"] == "reserved"] == ["implement", "review", "fix", "review"]
            assert not list((root / ".specrune/sessions").glob("*.md"))
        elif scenario == "in-flight":
            (home / "block").touch()
            with concurrent.futures.ThreadPoolExecutor() as pool:
                future = pool.submit(drive, "run", *opts, ok=False)
                for _ in range(100):
                    if (home / "0").exists() or future.done():
                        break
                    time.sleep(.2)
                assert (home / "0").exists()
                state = json.loads((root / ".specrune/.runtime/goal-v1.json").read_text())["State"]
                out = drive("cancel", "--run", state["Run"])
                assert out[0]["reason"] == "revoked" and out[0]["pending"] == "implement"
                future.result(timeout=8)
            assert not result.exists() and not (home / "1").exists()
        else:
            raise ValueError(scenario)
        assert run("git", "rev-list", "--count", "HEAD") == "1"
        assert json.loads((ref / "task.json").read_text())["status"] == "in_progress"
        if scenario not in ("mode", "limited") and (ref / "review.md").exists():
            assert "Verdict: green" not in (ref / "review.md").read_text()


def edge(scenario):
    with tempfile.TemporaryDirectory() as folder:
        home = Path(folder).resolve()
        offline(home, "pi")
        root, env, run, drive, opts = fixture(home, "pi")
        result = root / "result.txt"
        if scenario in ("skip-worktree", "assume-unchanged"):
            result.write_text("Original")
            run("git", "add", "--", "result.txt")
            run("git", "commit", "-qm", "original")
            run("git", "update-index", "--" + scenario, "result.txt")
            result.write_text("PRIVATE")
            assert not run("git", "status", "--porcelain", "--", "result.txt")
            drive("run", *opts[:-3], "--steps", "1", ok=False)
            assert result.read_text() == "PRIVATE" and not (home / "0").exists()
        elif scenario in ("mode-regular", "mode-exec", "mode-new"):
            mode = {"mode-regular": 0o664, "mode-exec": 0o755, "mode-new": 0o600}[scenario]
            if scenario != "mode-new":
                result.write_text("Original")
                result.chmod(mode)
                run("git", "add", "--", "result.txt")
                run("git", "commit", "-qm", "original")
                assert not run("git", "status", "--porcelain", "--", "result.txt")
            mask = os.umask(0o077)
            try:
                step = drive("run", *opts, "--steps", "1")
            finally:
                os.umask(mask)
            assert step[-1]["reason"] == "confirmed" and step[-1]["next"] == "review"
            assert result.read_text() == "NO" and result.stat().st_mode & 0o777 == mode
            resumed = drive("resume", "--run", step[-1]["run"], *opts, "--steps", "2")
            assert resumed[-1]["next"] == "review" and result.read_text() == "OK"
            assert result.stat().st_mode & 0o777 == mode
        elif scenario in ("blank", "appendix-only", "body-appendix"):
            valid = scenario == "body-appendix"
            body = "Fixture rules.\n" if valid else "  \n"
            if scenario != "blank":
                body += "## Appendix\nFixture notes.\n"
            (root / ".specrune/spec/backend/index.md").write_text(body)
            drive("run", *opts, "--steps", "1", ok=valid)
            assert (home / "0").exists() == valid and result.exists() == valid
        elif scenario in ("drift", "long-drift", "split-stream"):
            check = root / "check.mjs"
            first = {
                "drift": 'console.error("TestResult different failure");process.exit(1)',
                "long-drift": 'console.error("TestResult different failure");console.error("trace-"+"a".repeat(4500))',
                "split-stream": 'process.stdout.write("Test");console.error("Result expected OK, got NO");process.exit(1)',
            }[scenario]
            check.write_text('import fs from "node:fs";\n'
                             'if(!fs.existsSync("once")){fs.writeFileSync("once","");' + first + '}\n' +
                             check.read_text().split(";", 1)[1])
            drive("run", *opts, ok=False)
            assert result.read_text() == "NO" and not (home / "1").exists()
            assert run("git", "rev-list", "--count", "HEAD") == "1"
        else:
            raise ValueError(scenario)


REGRESSIONS = ("ignored", "missing", "truncated", "infra-implement", "flaky-implement", "flaky-fix", "rebind", "mode",
               "invented-proof", "wrong-proof", "tdd-infra", "tdd-assertion", "tdd-scope", "tdd", "limited", "in-flight")


def main():
    for scenario in ("skip-worktree", "assume-unchanged", "mode-regular", "mode-exec", "mode-new",
                     "blank", "appendix-only", "body-appendix", "drift", "long-drift", "split-stream"):
        edge(scenario)
        print(scenario, "passed")
    for scenario in REGRESSIONS:
        regression(scenario)
        print(scenario, "passed")
    routing()
    print("uninterrupted + separate worktrees passed")
    switch()
    print("task switch passed")
    for fault in ("legacy", "begin", "confirm"):
        interrupted(fault)
        print(fault, "passed")
    for host in ("dsh", "pi", "codex", "opencode"):
        with tempfile.TemporaryDirectory() as folder:
            home = Path(folder).resolve()
            offline(home, host)
            root, env, run, drive, opts = fixture(home, host)
            verify(root, run, drive, opts)
            assert (home / "3").read_text() == "review"
            print(host, "passed")
    with tempfile.TemporaryDirectory() as folder:
        home = Path(folder).resolve()
        offline(home, "pi")
        root, env, run, drive, opts = fixture(home, "pi")
        first = drive("run", *opts, "--steps", "1")
        prior = ["--run", first[-1]["run"]]
        assert drive("cancel", *prior)[0]["reason"] == "revoked"
        drive("resume", *prior, *opts, ok=False)
        assert not (home / "1").exists()
        assert run("git", "rev-list", "--count", "HEAD") == "1"
        print("cancel passed")


if __name__ == "__main__":
    main()
