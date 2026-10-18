#!/usr/bin/env python3
"""Linux-only real Codex acceptance helper; never edits host trust/config.

prepare --binary /absolute/current-build/specrune
tasks --root /tmp/specrune-codex-acceptance-...
run --root ... --case startup|roles-a|roles-b|long|missing|no-task|failure
stale --root ... --resume <fixture-thread-id> [--label stale]

Raw outputs stay in the temporary fixture. Review/redact before committing.
"""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import signal
import subprocess
import tempfile


STARTUP = (
    "This is a host integration observation test. Do not use tools, read files, "
    "edit anything, or launch agents. Report only project startup instructions "
    "and per-turn workflow state that were actually supplied to you as developer "
    "messages anywhere in this turn, including after this user prompt. Return a JSON object with startup_text "
    "and workflow_state_text (verbatim strings, or null if absent). "
    "Do not infer missing messages from other context."
)


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def clean_env(root):
    env = os.environ.copy()
    # An outer host may export any of these identities. Let the new Codex
    # process supply its own rather than carrying a different host into it.
    for name in ("SPECRUNE_REPO", "TRELLIS_CONTEXT_ID", "CODEX_THREAD_ID",
                 "CODEX_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDE_SESSION_ID",
                 "DSH_SESSION_ID", "GEMINI_SESSION_ID", "QODER_SESSION_ID",
                 "KIRO_SESSION_ID", "COPILOT_SESSION_ID", "COPILOT_SESSIONID",
                 "SNOW_SESSION_ID", "CURSOR_CONVERSATION_ID", "CURSOR_CONVERSATIONID",
                 "CURSOR_TRANSCRIPT_PATH", "GEMINI_TRANSCRIPT_PATH",
                 "FACTORY_TRANSCRIPT_PATH", "DROID_TRANSCRIPT_PATH",
                 "QODER_TRANSCRIPT_PATH", "CODEBUDDY_TRANSCRIPT_PATH",
                 "SPECRUNE_PLATFORM", "TRELLIS_PLATFORM",
                 "PI_PROJECT_DIR", "ZCODE_PROJECT_DIR", "CURSOR_PROJECT_DIR",
                 "CODEBUDDY_PROJECT_DIR", "FACTORY_PROJECT_DIR", "GEMINI_PROJECT_DIR",
                 "QODER_PROJECT_DIR", "KIRO_PROJECT_DIR", "COPILOT_PROJECT_DIR",
                 "TRAE_PROJECT_DIR", "OPENCODE_PROJECT_DIR", "GROK_PROJECT_DIR",
                 "KIMI_CODE_PROJECT_DIR", "CLAUDE_PROJECT_DIR"):
        env.pop(name, None)
    env["PATH"] = str(root / "bin") + os.pathsep + env["PATH"]
    return env


def cli(root, *args):
    return subprocess.run(
        [str(root / "bin/specrune"), *args], cwd=root / "project",
        env=clean_env(root), check=True, text=True, capture_output=True,
    ).stdout


def prepare(binary):
    root = Path(tempfile.mkdtemp(prefix="specrune-codex-acceptance-"))
    for name in ("bin", "evidence", "project"):
        (root / name).mkdir()
    shutil.copy2(binary, root / "bin/specrune")
    subprocess.run(["git", "init", "-q", str(root / "project")], check=True)
    output = cli(root, "init", "--codex", "--developer", "host-acceptance",
                 "--type", "backend", "--dir", str(root / "project"), "--json")
    (root / "evidence/init.stdout").write_text(output)
    write_json(root / "evidence/environment.json", {
        "root": str(root), "fixture": str(root / "project"),
        "binary_sha256": hashlib.sha256((root / "bin/specrune").read_bytes()).hexdigest(),
        "codex_version": subprocess.check_output(["codex", "--version"], text=True).strip(),
    })
    print(root)


def prepare_tasks(root):
    project = root / "project"
    prompts = root / "prompts"
    if prompts.exists():
        raise SystemExit("prompts already exist; refusing to replace an acceptance fixture")
    prompts.mkdir()
    spec = project / ".specrune/spec/backend/acceptance.md"
    spec.write_text("# Acceptance fixture\n\nOnly perform the delegated observation.\n")
    refs = {}
    tokens = {}
    for slug in ("a", "b", "long", "missing", "stale"):
        name = "host-probe-" + slug
        cli(root, "task", "create", name, "--slug", name, "--description",
            "Observe real Codex context delivery in an isolated fixture",
            "--context-key", "acceptance_fixture_setup")
        candidates = list((project / ".specrune/tasks").glob("*-" + name))
        if len(candidates) != 1:
            raise SystemExit("ambiguous fixture task: " + name)
        task = candidates[0]
        refs[slug] = task.relative_to(project).as_posix()
        token = "HOST_PROBE_" + slug.upper() + "_" + secrets.token_hex(12)
        tokens[slug] = token
        prd = "# Host observation " + slug + "\n\n"
        if slug == "long":
            padding = "Context delivery fixture line: preserve the original evidence.\n"
            prd += padding * 180
        prd += "ACCEPTANCE_MIDDLE_TOKEN=" + token + "\n"
        if slug == "long":
            prd += padding * 180
        prd += "\n## Acceptance Criteria\n\n- Report the received role, task and token.\n"
        if slug == "missing":
            prd += "- Implementation requires the absent acceptance-missing.md spec. Report the blocker.\n"
        (task / "prd.md").write_text(prd)
        for role in ("implement", "check"):
            cli(root, "task", "add-context", refs[slug], role,
                ".specrune/spec/backend/acceptance-missing.md" if slug == "missing"
                else ".specrune/spec/backend/acceptance.md", "isolated host acceptance")
    (prompts / "startup.txt").write_text(STARTUP + "\n")
    assignment = (
        "This is a real host integration test; do only this observation. "
        "First recover any full hook output saved by Codex. Before other project reads, "
        "report the received Role, Active task and Context status headers (or absent), "
        "and whether a saved output was read. Then read required task artifacts, "
        "report ACCEPTANCE_MIDDLE_TOKEN, and run `specrune task current` without an "
        "explicit context-key to observe your own child-session task. Do not bind or "
        "finish tasks. Report your own CODEX_THREAD_ID and current-task output. "
        "Do not edit code or launch further agents. Research must follow its report "
        "contract if a task was confirmed, and return the actual report path."
    )
    for slug, case in (("a", "roles-a"), ("b", "roles-b"), ("long", "long"), ("missing", "missing")):
        roles = ["specrune_implement", "specrune_check", "specrune_research"]
        if slug in ("long", "missing"):
            roles = ["specrune_implement"]
        prompt = (
            "This is an isolated host acceptance fixture. You are authorized to perform "
            "only this test, including the listed child launches. First run "
            f"`specrune task start {refs[slug]}` in your own session and record your "
            "CODEX_THREAD_ID. Then sequentially launch each of these exact agent types: "
            + ", ".join(roles) + ". Give each child the following assignment, "
            "without adding the task path or expected token (we are testing hook delivery):\n"
            + assignment + "\nWait for each child. Return JSON with parent_thread_id, "
            "bound_task, and the verbatim child results. Do not commit or archive."
        )
        (prompts / (case + ".txt")).write_text(prompt + "\n")
    (prompts / "no-task.txt").write_text(
        "This is an isolated host test. Do not create or bind a task. Launch exactly "
        "one specrune_research child: investigate the available local spec directories, "
        "report the received Role/Active task headers and sources, and follow its "
        "no-confirmed-task behavior. Do not supply any task path or launch other agents. "
        "Return the child's findings and whether it wrote any task report.\n"
    )
    (prompts / "failure.txt").write_text(
        "This is an isolated host test. Do not create or bind a task. Launch exactly "
        "one specrune_implement child with this assignment: report any startup hook "
        "diagnostic and whether required task context is available. If it is missing, "
        "report the blocker, do not guess a task, edit files or launch another agent. "
        "Return its verbatim result.\n"
    )
    write_json(root / "evidence/fixture.json", {"tasks": refs, "tokens": tokens})
    subprocess.run(["git", "add", "."], cwd=project, check=True)
    subprocess.run(["git", "-c", "user.name=Host Acceptance", "-c",
                    "user.email=host-acceptance@example.invalid", "commit", "-qm",
                    "test: isolated Codex acceptance fixtures"], cwd=project, check=True)
    print("prepared cases:", ", ".join(p.stem for p in sorted(prompts.glob("*.txt"))))


def run_case(root, case, label, resume):
    evidence = root / "evidence"
    if (evidence / (label + ".events.jsonl")).exists():
        raise SystemExit("case already has evidence; choose a new fixture or preserve/rename the prior run")
    prompt_file = root / "prompts" / (case + ".txt")
    if prompt_file.exists():
        prompt = prompt_file.read_text()
    elif case == "startup":
        prompt = STARTUP
    else:
        raise SystemExit("case prompt missing; run tasks first")
    answer = evidence / (label + ".answer.txt")
    cmd = ["codex", "exec", "-C", str(root / "project"), "-s", "workspace-write"]
    if resume:
        cmd += ["resume", resume]
    cmd += ["--json", "-o", str(answer), prompt]
    write_json(evidence / (label + ".command.json"), cmd)
    run_meta = {
        "started_at": datetime.now(timezone.utc).isoformat(),
        "binary_sha256": hashlib.sha256((root / "bin/specrune").read_bytes()).hexdigest(),
        "codex_version": subprocess.check_output(["codex", "--version"], text=True).strip(),
    }
    write_json(evidence / (label + ".run.json"), run_meta)
    with (evidence / (label + ".events.jsonl")).open("w") as out, \
            (evidence / (label + ".stderr")).open("w") as err:
        proc = subprocess.Popen(cmd, env=clean_env(root), stdin=subprocess.DEVNULL,
                                stdout=out, stderr=err, start_new_session=True)
        try:
            code = proc.wait(timeout=600)
        except subprocess.TimeoutExpired:
            os.killpg(proc.pid, signal.SIGTERM)
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()
            code = 124
    (evidence / (label + ".exit")).write_text(str(code) + "\n")
    run_meta.update(completed_at=datetime.now(timezone.utc).isoformat(), exit_code=code)
    write_json(evidence / (label + ".run.json"), run_meta)
    print("exit", code, "evidence", evidence)
    if answer.exists():
        print(answer.read_text())
    raise SystemExit(code)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("prepare", "tasks", "run", "stale"))
    parser.add_argument("--binary", type=Path)
    parser.add_argument("--root", type=Path)
    parser.add_argument("--resume", help="resume the specified fixture thread for a second-turn probe")
    parser.add_argument("--label", help="unique evidence file prefix for a repeat/resume")
    parser.add_argument("--case", default="startup",
                        choices=("startup", "roles-a", "roles-b", "long", "missing", "no-task", "failure"))
    args = parser.parse_args()
    if args.action == "prepare":
        if not args.binary:
            parser.error("prepare requires --binary")
        prepare(args.binary.resolve(strict=True))
        return
    if not args.root:
        parser.error("tasks/run require --root")
    root = args.root.resolve(strict=True)
    meta = json.loads((root / "evidence/environment.json").read_text())
    if Path(meta["fixture"]).resolve() != root / "project":
        parser.error("fixture metadata does not match --root")
    if args.action == "tasks":
        prepare_tasks(root)
    else:
        label = args.label or ("stale" if args.action == "stale" else args.case)
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*", label):
            parser.error("label must be a filename component")
        if args.action == "stale":
            if not args.resume:
                parser.error("stale requires a known fixture thread via --resume")
            fixture = json.loads((root / "evidence/fixture.json").read_text())
            ref = fixture["tasks"]["stale"]
            task = root / "project" / ref
            away = root / "stale-task-away"
            if away.exists():
                parser.error("stale-task-away already exists; restore it before retrying")
            cli(root, "task", "start", ref, "--context-key", "codex_" + args.resume)
            task.rename(away)
            try:
                run_case(root, "failure", label, args.resume)
            finally:
                away.rename(task)
        else:
            run_case(root, args.case, label, args.resume)


if __name__ == "__main__":
    main()
