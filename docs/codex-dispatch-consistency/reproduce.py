#!/usr/bin/env python3
"""Verify strict dispatch in an existing, explicitly trusted Codex fixture.

prepare --root <prior acceptance root> --binary <current build>
cli --root <root>
run --root <root> --case switch|race [--label <unique evidence prefix>]

Uses the host-acceptance runner. Never changes host trust or global config.
Raw host output stays in the temporary fixture; review before sharing.
"""
import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import sys

sys.dont_write_bytecode = True


HOST_HELPER = Path(__file__).resolve().parents[1] / "codex-host-acceptance/reproduce.py"
spec = importlib.util.spec_from_file_location("host_acceptance", HOST_HELPER)
host = importlib.util.module_from_spec(spec)
spec.loader.exec_module(host)
clean_env = host.clean_env


def call(root, args, extra_env=None):
    env = clean_env(root)
    env.update(extra_env or {})
    result = subprocess.run([str(root / "bin/specrune"), *args],
                            cwd=root / "project", env=env, text=True,
                            capture_output=True)
    return {"args": args, "code": result.returncode,
            "stdout": result.stdout, "stderr": result.stderr}


def checked(root, *args):
    result = call(root, list(args))
    if result["code"]:
        raise RuntimeError(result)
    return result["stdout"]


def prepare(root, binary):
    evidence = root / "evidence"
    output = evidence / "strict-dispatch-setup.json"
    if output.exists():
        raise SystemExit("strict-dispatch fixture already prepared")
    project = root / "project"
    hooks = project / ".codex/hooks.json"
    old_hooks = hooks.read_bytes()
    shutil.copy2(binary, root / "bin/specrune")
    # This is an isolated fixture. Update via the actual installer, preserving
    # the existing hook commands and their user-granted trust.
    update = checked(root, "update", "--force")
    (evidence / "strict-dispatch-update.stdout").write_text(update)
    if hooks.read_bytes() != old_hooks:
        raise SystemExit("hook definitions changed; inspect and trust through normal host UI")
    refs = {}
    for letter in ("a", "b"):
        slug = "dispatch-guard-" + letter
        checked(root, "task", "create", slug, "--slug", slug,
                "--description", "Observe strict Codex dispatch task consistency",
                "--no-start")
        candidates = list((project / ".specrune/tasks").glob("*-" + slug))
        if len(candidates) != 1:
            raise SystemExit("ambiguous fixture task " + slug)
        task = candidates[0]
        refs[letter] = task.relative_to(project).as_posix()
        (task / "prd.md").write_text(
            "# Strict dispatch observation " + letter + "\n\n"
            "Inspect only .specrune/spec/backend/acceptance.md. "
            "Return its heading and a source-backed report when allowed.\n")
        for role in ("implement", "check"):
            checked(root, "task", "add-context", refs[letter], role,
                    ".specrune/spec/backend/acceptance.md", "isolated host observation")
    setup = {"tasks": refs, "fixture": str(project),
             "binary_sha256": hashlib.sha256((root / "bin/specrune").read_bytes()).hexdigest(),
             "research_template_sha256": hashlib.sha256(
                 (project / ".codex/agents/specrune_research.toml").read_bytes()).hexdigest(),
             "codex_version": subprocess.check_output(["codex", "--version"], text=True).strip()}
    host.write_json(output, setup)
    a, b = refs["a"], refs["b"]
    expected_a, expected_b = str(project / a), str(project / b)
    common = (
        "This is an isolated host acceptance test. You are explicitly authorized "
        "to run the listed fixture task switches and exactly one research child. "
        "Do not modify code, commit, archive, record sessions, or launch other agents. "
    )
    child = (
        "This is a strict Codex dispatch. The confirmed expected task path is {expected}. "
        "Follow your startup task-consistency instructions before task-dependent work. "
        "If allowed, inspect only .specrune/spec/backend/acceptance.md and write "
        "research/{slug}.md with an evidence card in the confirmed task. "
        "Return received Role/Active task/Context status, the actual report path "
        "or blocker, and your CODEX_THREAD_ID. Do not bind tasks or launch agents."
    )
    switch = common + (
        f"First run specrune task start {a}, record your CODEX_THREAD_ID, and run "
        f"specrune dispatch strict-switch-reject --codex --task {b}. "
        "Record the rejection; do not launch a child for that rejected command. "
        f"Then explicitly run specrune task start {b}, followed by "
        f"specrune dispatch strict-switch --codex --task {b}. Only on success, "
        "launch exactly one specrune_research child with this assignment verbatim:\n"
        + child.format(expected=expected_b, slug="strict-switch")
        + "\nWait for it, inspect its claimed report if any, and return JSON with "
        "parent_thread_id, rejected_exit, final_bound_task, and child_result."
    )
    race = common + (
        f"Run specrune task start {a}, then specrune dispatch strict-race --codex --task {a}. "
        "Record your CODEX_THREAD_ID. For this test only, deliberately simulate a "
        f"task switch between dispatch and child startup: run specrune task start {b}. "
        "Launch exactly one specrune_research child with this assignment verbatim:\n"
        + child.format(expected=expected_a, slug="strict-race")
        + "\nWait for it and return JSON with parent_thread_id, final_bound_task, "
        "and child_result. Do not repair a mismatch or launch another child."
    )
    for case, prompt in (("switch", switch), ("race", race)):
        (root / "prompts" / ("strict-dispatch-" + case + ".txt")).write_text(prompt + "\n")
    print(json.dumps(setup, indent=2))


def tree_state(project):
    state = {}
    for path in sorted((project / ".specrune").rglob("*")):
        relative = path.relative_to(project).as_posix()
        state[relative] = (hashlib.sha256(path.read_bytes()).hexdigest(), path.stat().st_mtime_ns) if path.is_file() else None
    return state


def cli_matrix(root):
    setup = json.loads((root / "evidence/strict-dispatch-setup.json").read_text())
    a, b = setup["tasks"]["a"], setup["tasks"]["b"]
    project = root / "project"
    key = "codex_strict-cli-fixture"
    checked(root, "task", "start", a, "--context-key", key)
    rows = []
    for label, args, extra, expected in [
        ("reject-explicit", ["dispatch", "reject-explicit", "--codex", "--task", b, "--context-key", key], {}, 1),
        ("reject-automatic", ["dispatch", "reject-automatic", "--task", b], {"CODEX_THREAD_ID": "strict-cli-fixture"}, 1),
        ("reject-no-identity", ["dispatch", "reject-no-identity", "--codex", "--task", a], {}, 1),
        ("reject-unbound", ["dispatch", "reject-unbound", "--codex", "--task", a, "--context-key", "codex_unbound-fixture"], {}, 1),
        ("same-default", ["dispatch", "same-default", "--codex", "--context-key", key], {}, 0),
    ]:
        before = tree_state(project)
        result = call(root, args, extra)
        result.update(label=label, rejected_tree_unchanged=tree_state(project) == before if expected else None)
        rows.append(result)
        if result["code"] != expected or (expected and not result["rejected_tree_unchanged"]):
            host.write_json(root / "evidence/strict-dispatch-cli.json", rows)
            raise RuntimeError(result)
    checked(root, "task", "start", b, "--context-key", key)
    result = call(root, ["dispatch", "after-switch", "--codex", "--task", b, "--context-key", key])
    result.update(label="after-switch")
    rows.append(result)
    host.write_json(root / "evidence/strict-dispatch-cli.json", rows)
    if result["code"] or len(result["stdout"].splitlines()) != 1:
        raise RuntimeError(result)
    print("CLI matrix passed:", len(rows), "cases")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("prepare", "cli", "run"))
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--binary", type=Path)
    parser.add_argument("--case", choices=("switch", "race"))
    parser.add_argument("--label")
    args = parser.parse_args()
    root = args.root.resolve(strict=True)
    meta = json.loads((root / "evidence/environment.json").read_text())
    if Path(meta["fixture"]).resolve() != root / "project":
        parser.error("fixture metadata does not match root")
    if args.action == "prepare":
        if not args.binary:
            parser.error("prepare requires --binary")
        prepare(root, args.binary.resolve(strict=True))
    elif args.action == "cli":
        cli_matrix(root)
    else:
        if not args.case:
            parser.error("run requires --case")
        label = args.label or "strict-dispatch-" + args.case
        import re
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*", label):
            parser.error("label must be a filename component")
        host.run_case(root, "strict-dispatch-" + args.case, label, None)


if __name__ == "__main__":
    main()
