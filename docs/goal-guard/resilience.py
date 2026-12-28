"""Verify crash boundaries and what the independent reviewer actually receives, offline."""
import concurrent.futures
import json
import subprocess as sp
import time
import unittest

from hosts import CLI, RESPONSES, fault_cli, terminal
from workflow import ENTRY, GoalCase, workflow_events

WRITE = {"writes": [{"path": "result.txt", "text": "OK"}]}
GREEN = {"verdict": "green", "verified": {}, "findings": []}

# Persist requests in this fixture's isolated HOME only. Production has no prompt log.
MODEL = r'''#!/usr/bin/env python3
import json, sys, time
from pathlib import Path
home = Path.home()
request = sys.stdin.read()
i = len(list(home.glob("prompt-*")))
(home / ("prompt-" + str(i))).write_text(request)
for _ in range(200):
    if not (home / "hold").exists():
        break
    time.sleep(.05)
print(json.loads((home / "sequence").read_text())[i])
'''


class Resilience(GoalCase):
    def setUp(self):
        super().setUp()
        (self.home / "pi").write_text(MODEL)
        self.result = self.root / "result.txt"
        self.runtime = self.root / ".specrune/.runtime"
        self.ledger = self.task / "review.md"

    def answers(self, *values):
        replies = [v if isinstance(v, str) else json.dumps(v) for v in values]
        (self.home / "sequence").write_text(json.dumps(replies))

    def prompt(self, n):
        return json.loads((self.home / f"prompt-{n}").read_text().splitlines()[-1])

    def status(self):
        status, = self.drive("status")
        return status

    def stored(self):
        return "".join(p.read_text() for p in self.runtime.glob("goal-*.json"))

    def test_malformed_then_explicit_retry(self):
        self.answers("bad-private-content", WRITE, GREEN)
        failed = self.drive("run", *self.limited, ok=False)
        self.assertEqual(failed[-1]["reason"], "paused")
        self.assertFalse(self.result.exists())
        status = self.status()
        self.assertNotIn("pending", status)
        self.assertNotIn("bad-private-content", self.stored())
        self.assertFalse((self.home / "prompt-1").exists())
        resume = ["--run", status["run"], *self.limited]
        self.drive("resume", *resume, "--commit", ok=False)
        retry = self.drive("resume", *resume)
        self.assertEqual(retry[-1]["next"], "done")
        self.assertNotEqual(failed[1]["operation"], retry[1]["operation"])
        events = workflow_events(self.root, self.env)
        self.assertEqual([e["outcome"] for e in events if e["kind"] == "end"],
                         ["failed", "succeeded", "succeeded"])

    def test_invalid_writes_pause_each_step(self):
        self.command(CLI, "workflow", "--template", "tdd", "--force")
        flags = [*self.limited, "--test-file", "test.txt"]
        test = self.root / "test.txt"
        (self.root / "check.mjs").write_text(
            'import fs from "node:fs"; const expected = fs.readFileSync("test.txt","utf8");'
            'const actual = fs.existsSync("result.txt") ? fs.readFileSync("result.txt","utf8") : "NO";'
            'if (actual !== expected) {console.error("TestResult expected "+expected+", got "+actual); process.exit(1)}')
        bad_fix = json.loads(RESPONSES[2])
        bad_fix["writes"].append({"path": "test.txt", "text": "changed"})
        self.answers({}, {"writes": [{"path": "test.txt", "text": "OK"}]}, {"writes": {}},
                     *RESPONSES[:2], bad_fix, *RESPONSES[2:])
        command = ["run"]
        for step in ["test", "implement", "fix"]:
            reports = self.drive(*command, *flags, ok=False)
            self.assertEqual(reports[-1]["reason"], "paused")
            state = self.status()
            self.assertEqual((state["next"], state["recovery"]), (step, "resume"))
            self.assertNotIn("pending", state)
            self.assertEqual(test.read_text() if test.exists() else None, None if step == "test" else "OK")
            if step == "fix":
                self.assertEqual(self.result.read_text(), "NO")
                self.assertNotIn("Proof:", self.ledger.read_text())
            else:
                self.assertFalse(self.result.exists() or self.ledger.exists())
            command = ["resume", "--run", state["run"]]
        self.assertEqual(self.drive(*command, *flags)[-1]["next"], "done")
        self.assertEqual(self.ledger.read_text().count("Proof:"), 1)
        self.assertEqual(self.result.read_text(), "OK")

    def test_invalid_writes_changed_materials_stay_pending(self):
        self.answers({"writes": {}})
        (self.home / "pi").write_text(MODEL + '\n(home / "repo/.specrune/spec/backend/index.md").write_text("changed")\n')
        self.drive("run", *self.limited, ok=False)
        state = self.status()
        self.assertEqual((state["pending"], state["recovery"]), ("implement", "inspect"))
        self.assertFalse(self.result.exists() or self.ledger.exists())

    def test_lost_pause_ack(self):
        self.answers("invalid", WRITE, GREEN)
        fault_cli(self.home, self.env, "pause")
        self.drive("run", *self.limited, ok=False)
        status = self.status()
        self.assertEqual(status["pending"], "implement")
        self.assertFalse(self.result.exists())
        retry = self.drive("resume", "--run", status["run"], *self.limited)
        self.assertEqual(retry[0]["reason"], "paused")
        self.assertNotEqual(retry[1]["operation"], status["operation"])
        self.assertEqual(self.prompt(1)["action"], "implement")
        self.assertEqual(retry[-1]["verdict"], "green")

    def test_unknown_outcome_not_replayed(self):
        self.answers(WRITE)
        (self.home / "pi").write_text(MODEL + "\nsys.exit(17)\n")
        self.drive("run", *self.opts, ok=False)
        state = self.status()
        self.assertEqual(state["pending"], "implement")
        self.drive("resume", "--run", state["run"], *self.opts, ok=False)
        self.assertEqual(self.status(), state)
        self.assertFalse(self.result.exists())
        self.assertFalse((self.home / "prompt-1").exists())
        self.assertNotIn("end", [e["kind"] for e in workflow_events(self.root, self.env)])

    def test_old_cli_does_not_claim_tree(self):
        fault_cli(self.home, self.env, "legacy")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace("goalGuard", "goalWorkflow"))
        self.drive("preview", *self.opts, ok=False)
        self.drive("run", *self.opts, ok=False)
        self.assert_idle()
        self.assertFalse((self.home / "prompt-0").exists())

    def test_receipt_loss_is_observational(self):
        self.answers(WRITE, GREEN)
        fault_cli(self.home, self.env, "observe")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace('p=frame["params"]',
                         'p=frame["params"]\nif frame["method"]=="workflow.record": sys.exit(3)'))
        reports = self.drive("run", *self.limited)
        self.assertEqual([r.get("completed") for r in reports if r["reason"] == "confirmed"], ["implement", "review"])
        self.assertEqual(reports[-1]["next"], "done")
        self.assertIn("Verdict: green", self.ledger.read_text())
        self.assertEqual([e["kind"] for e in workflow_events(self.root, self.env)], ["bind"])

    def test_already_satisfied(self):
        self.result.write_text("OK")
        self.command("git", "add", "result.txt")
        self.command("git", "commit", "-qm", "existing")
        head = self.command("git", "rev-parse", "HEAD")
        self.answers({"writes": [], "unchanged": "result.txt:1 Contains OK"}, GREEN)
        reports = self.drive("run", *self.opts)
        self.assertEqual(self.command("git", "rev-parse", "HEAD"), head)
        self.assertEqual([r.get("skipped") for r in reports if r.get("completed") == "commit"], ["unchanged"])
        self.assertEqual(reports[-1]["completed"], "archive")
        self.assertEqual(self.prompt(1)["original"], self.prompt(1)["files"])
        record, = (self.root / ".specrune/sessions").glob("*.md")
        self.assertIn("already satisfied", record.read_text())

    def test_bare_noop_never_passes(self):
        self.answers({"writes": []})
        reports = self.drive("run", *self.opts, ok=False)
        self.assertEqual(reports[-1]["reason"], "paused")
        self.assertFalse(self.result.exists() or self.ledger.exists())

    def test_review_only_failure_is_preserved(self):
        self.answers(WRITE, RESPONSES[1])
        self.drive("run", *self.opts, ok=False)
        state = self.status()
        self.assertEqual(state["next"], "fix")
        self.assertEqual(state.get("verdict"), "red")
        self.assertNotIn("pending", state)
        self.assertIn("Verdict: red", self.ledger.read_text())
        self.drive("resume", "--run", state["run"], *self.opts, ok=False)
        self.assertFalse((self.home / "prompt-2").exists())
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")
        self.assertNotIn("Proof:", self.ledger.read_text())

    def test_wrong_proof_retries_only_the_fix(self):
        wrong = json.loads(RESPONSES[2])
        wrong["fixes"]["F1"]["proof"] = "result.txt:1 TestResult unrelated failure"
        self.answers(*RESPONSES[:2], wrong, *RESPONSES[2:])
        self.drive("run", *self.limited, ok=False)
        state = self.status()
        self.assertEqual((state["recovery"], state["next"]), ("resume", "fix"))
        self.assertNotIn("pending", state)
        self.assertEqual(self.result.read_text(), "NO")
        self.assertNotIn("Proof:", self.ledger.read_text())
        rest = self.drive("resume", "--run", state["run"], *self.limited)
        self.assertEqual([r["pending"] for r in rest if r["reason"] == "reserved"], ["fix", "review"])
        self.assertEqual(self.ledger.read_text().count("Proof:"), 1)

    def test_nonblocking_nit_keeps_reason(self):
        nit = {"location": "result.txt:1", "severity": "nit", "reason": "style", "evidence": "no newline",
               "defer": "the exact output is required"}
        self.answers(WRITE, dict(GREEN, findings=[nit]))
        reports = self.drive("run", *self.limited)
        self.assertEqual(reports[-1]["verdict"], "green")
        self.assertIn("· nit · result.txt:1", self.ledger.read_text())
        self.assertIn("- R1 deferred: the exact output is required", self.ledger.read_text())
        events = workflow_events(self.root, self.env)
        self.assertEqual([e["verdict"] for e in events if e["kind"] == "review"], ["green"])

    def test_acceptance_retry_and_original(self):
        self.result.write_bytes("原文  \n\n".encode())
        self.command("git", "add", "result.txt")
        self.command("git", "commit", "-qm", "original")
        (self.task / "prd.md").write_text("# Write OK\n## 验收标准\n- [ ] 输出 OK\n+ [x] 保留验证逻辑\n")
        self.answers(WRITE, GREEN, dict(GREEN, acceptance={"AC1": "result.txt:1 输出 OK", "AC2": "check.mjs:1 原断言未变"}))
        # The check file is an approved model input. The command, arguments and its output stay private.
        (self.root / "verify-private.mjs").write_text('import "./check.mjs"; console.log("private-output")')
        flags = [*self.limited, "--read", "check.mjs"]
        flags[flags.index("--verify") + 1] = json.dumps(["node", "verify-private.mjs", "private-argument"])
        first = self.drive("run", *flags, ok=False)
        self.assertEqual(first[-1]["reason"], "paused")
        self.assertFalse(self.ledger.exists())
        state = self.status()
        self.assertEqual(state["next"], "review")
        self.assertNotIn("pending", state)
        self.assertEqual(state.get("completed"), "implement")
        self.assertNotIn("verdict", state)
        self.drive("resume", "--run", state["run"], *flags)
        for index in [1, 2]:
            request = self.prompt(index)
            self.assertEqual(request["action"], "review")
            self.assertEqual(request["criteria"], ["输出 OK", "保留验证逻辑"])
            self.assertEqual(request["original"], {"result.txt": "原文  \n\n"})
            self.assertEqual(request["files"]["result.txt"], "OK")
        ledger = self.ledger.read_text()
        self.assertIn("AC1=result.txt:1", ledger)
        self.assertIn("AC2=check.mjs:1", ledger)
        self.assertEqual(ledger.count("Verdict: green"), 1)
        stored = self.stored()
        for private in ("原文", "verify-private.mjs", "private-argument", "private-output", "TestResult", "原断言未变"):
            self.assertNotIn(private, stored)
        for path in self.runtime.glob("goal-host-*.json"):
            self.assertEqual(json.loads(path.read_text())["data"]["selection"]["context"], ["check.mjs"])

    def test_missing_ordered_evidence_after_indented_examples(self):
        (self.task / "prd.md").write_text(
            "## Requirements\n\n    ```\n\n## Acceptance Criteria\n1. [ ] Write OK\n\n"
            "    ## Example\n\n2. [ ] Provide a separate guide\n")
        self.answers(WRITE, GREEN, dict(GREEN, acceptance={"AC1": "result.txt:1 contains OK"}))
        command = ["run"]
        for index in [1, 2]:
            reports = self.drive(*command, *self.limited, ok=False)
            self.assertEqual(self.prompt(index)["criteria"], ["Write OK", "Provide a separate guide"])
            self.assertEqual((reports[-1]["reason"], reports[-1]["next"]), ("paused", "review"))
            self.assertFalse(self.ledger.exists())
            command = ["resume", "--run", reports[0]["run"]]

    def reject_missing_second(self, rest, first="One", second="Two"):
        (self.task / "prd.md").write_text(f"## Acceptance Criteria\n- [ ] {first}\n{rest}\n")
        self.answers(WRITE, dict(GREEN, acceptance={"AC1": "result.txt:1 contains OK"}))
        reports = self.drive("run", *self.limited, "--finish", "--archive", ok=False)
        self.assertEqual(self.prompt(1)["criteria"], [first, second])
        self.assertEqual((reports[-1]["reason"], reports[-1]["next"]), ("paused", "review"))
        self.assertTrue(self.task.exists())
        self.assertFalse(self.ledger.exists())

    def test_missing_evidence_after_html_example(self):
        self.reject_missing_second("\n<pre><code>\n## Example heading\n</code></pre>\n\n- [ ] Two")

    def test_missing_evidence_in_nested_ordered_list(self):
        self.reject_missing_second("- 10. Category\n      - [ ] Two")

    def test_missing_evidence_in_nested_unordered_list(self):
        self.reject_missing_second("- -   Category\n      - [ ] Two")

    def test_unclosed_html_stops_before_consent(self):
        (self.task / "prd.md").write_text("## Acceptance Criteria\n- [ ] One\n\n<pre>\n## Other\n- [ ] Two\n")
        self.drive("preview", *self.limited, ok=False)
        self.assert_idle()
        self.assertFalse((self.home / "prompt-0").exists())

    def test_missing_evidence_after_quoted_html_attribute(self):
        self.reject_missing_second('\n<code title="a > b">\n## Example\n</code>\n\n- [ ] Supply a separate guide',
                                   "Write OK", "Supply a separate guide")

    def test_ambiguous_html_attribute_stops_before_consent(self):
        (self.task / "prd.md").write_text(
            '## Acceptance Criteria\n- [ ] One\n\n<pre title="</pre>>\n## Example\n</pre>\n\n- [ ] Two\n')
        self.drive("preview", *self.limited, ok=False)
        self.assert_idle()
        self.assertFalse((self.home / "prompt-0").exists())

    def test_three_red_rounds_change_strategy(self):
        bad = json.loads(RESPONSES[2])
        bad["writes"][0]["text"] = "Not yet"
        reopen = dict(GREEN, verdict="red", reopened={"F1": "still incorrect"})
        again = dict(bad, writes=[{"path": "result.txt", "text": "Again"}])
        self.answers(*RESPONSES[:2], bad, reopen, again, reopen, *RESPONSES[2:])
        reports = self.drive("run", *self.limited)
        self.assertEqual([r["verdict"] for r in reports if "verdict" in r], ["red", "red", "red", "green"])
        self.assertEqual(self.prompt(6)["action"], "fix")
        self.assertIn("Strategy checkpoint", (self.home / "prompt-6").read_text())
        self.assertEqual(self.ledger.read_text().count("Proof:"), 3)

    def test_manifest_change_mid_step(self):
        self.answers(WRITE, GREEN)
        check = self.root / "check.mjs"
        check.write_text(check.read_text() + '\nfs.appendFileSync(".specrune/spec/backend/index.md","new rule");')
        self.drive("run", *self.opts, ok=False)
        self.assertEqual(self.result.read_text(), "OK")
        self.assertEqual(self.status()["pending"], "implement")
        self.assertFalse((self.home / "prompt-1").exists())
        self.assertFalse(self.ledger.exists())
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")

    def test_bound_current_never_guesses(self):
        key = "pi_fixture"
        for env in [self.env, dict(self.env, SPECRUNE_CONTEXT_ID="dsh_fixture"),
                    dict(self.env, SPECRUNE_CONTEXT_ID="pi_unknown")]:
            denied = sp.run(["node", ENTRY, "status", "--current"], env=env, cwd=self.root, capture_output=True)
            self.assertNotEqual(denied.returncode, 0)
        self.assert_idle()
        self.answers(WRITE, GREEN)
        env = dict(self.env, SPECRUNE_CONTEXT_ID=key)
        reports = terminal(["node", ENTRY, "run", "--current", *self.limited], env, self.root)
        self.assertEqual(reports[-1]["next"], "done")
        self.assertEqual(self.status()["run"], reports[0]["run"])

    def test_concurrent_resume(self):
        self.answers(WRITE, GREEN)
        first = self.drive("run", *self.limited, "--steps", "1")
        args = ["resume", "--run", first[0]["run"], *self.limited]
        hold = self.home / "hold"
        hold.touch()
        with concurrent.futures.ThreadPoolExecutor() as pool:
            leader = pool.submit(self.drive, *args)
            try:
                for _ in range(100):
                    if (self.home / "prompt-1").exists() or leader.done():
                        break
                    time.sleep(.1)
                self.assertTrue((self.home / "prompt-1").exists())
                self.drive(*args, ok=False)
                self.assertEqual(self.status()["pending"], "review")
            finally:
                hold.unlink()
            self.assertEqual(leader.result(timeout=20)[-1]["next"], "done")
        self.assertFalse((self.home / "prompt-2").exists())
        self.assertEqual(self.ledger.read_text().count("Verdict: green"), 1)

    def test_round_extension_must_be_explicit(self):
        self.answers(*RESPONSES)
        first = self.drive("run", *self.limited, "--rounds", "1", ok=False)
        resume = ["resume", "--run", first[0]["run"], *self.limited]
        self.drive(*resume, ok=False)
        self.assertFalse((self.home / "prompt-2").exists())
        self.assertEqual(self.status()["recovery"], "extend-rounds")
        self.assertEqual(self.drive(*resume, "--rounds", "2")[-1]["next"], "done")

    def task_cmd(self, *args):
        return json.loads(self.command(CLI, "task", *args, "--context-key", "pi_fixture", "--json"))

    def test_archived_dependency_chain(self):
        task = self.task_cmd
        parent = task("create", "chain", "--slug", "chain", "--description", "chain", "--no-start")["taskRef"]
        task("add-subtask", parent, self.task.name)
        children = [self.task]
        for name in ["second", "third"]:
            ref = task("create", name, "--slug", name, "--description", "Write OK", "--no-start",
                       "--base-branch", "main", "--parent", parent, "--depends-on", children[-1].name)["taskRef"]
            task("set-decompose", ref, "One file")
            for role in ["implement", "check"]:
                task("add-context", ref, role, ".specrune/spec/backend/index.md", "Fixture")
            children.append(self.root / ref)

        answers = []
        for index, child in enumerate(children):
            path = f"result-{index}.txt"
            (child / "prd.md").write_text(f"# Goal\nWrite OK to {path}.\n## 验收标准\n- [ ] Output OK\n")
            answers.extend([{"writes": [{"path": path, "text": "OK"}]},
                            dict(GREEN, acceptance={"AC1": f"{path}:1 Contains OK"})])
        self.answers(*answers)

        runs = set()
        for index, child in enumerate(children):
            if index:
                task("start", child.name)
            family = task("next", parent)
            self.assertEqual([item["ref"] for item in family["ready"]], [child.name])
            self.assertEqual(family["warnings"], [])
            self.check_validation(child, True)
            path = f"result-{index}.txt"
            verify = ["node", "-e", 'if(require("node:fs").readFileSync(process.argv[1],"utf8")!=="OK")process.exit(1)', path]
            reports = terminal(["node", ENTRY, "run", "--current", "--context-key", "pi_fixture",
                                "--file", path, "--verify", json.dumps(verify), "--commit", "--finish", "--archive"],
                               self.env, self.root)
            self.assertEqual((reports[-1]["completed"], reports[-1]["next"]), ("archive", "done"))
            self.assertNotIn(reports[-1]["run"], runs)
            runs.add(reports[-1]["run"])
            self.assertEqual(self.command("git", "show", "HEAD:" + path), "OK")
            self.assertFalse(child.exists())
            for pending in children[index + 1:]:
                self.assertEqual(json.loads((pending / "task.json").read_text())["status"], "planning")
        reviews = [e["taskRef"] for e in workflow_events(self.root, self.env)
                   if e["kind"] == "review" and e["verdict"] == "green"]
        self.assertEqual(reviews, [child.relative_to(self.root).as_posix() for child in children])
        self.assertTrue((self.root / parent).is_dir())

    def check_validation(self, child, valid):
        result = sp.run([CLI, "task", "validate", child.name, "--context-key", "pi_fixture", "--json"],
                        env=self.env, cwd=self.root, text=True, capture_output=True, timeout=20)
        self.assertEqual(result.returncode, 0 if valid else 1, result.stdout + result.stderr)
        self.assertEqual(json.loads(result.stdout)["ok"], valid)

    def child_task(self):
        task = self.task_cmd
        parent = task("create", "parent", "--slug", "parent", "--description", "parent", "--no-start")["taskRef"]
        dep = task("create", "first", "--slug", "first", "--description", "first",
                   "--parent", parent, "--no-start")["dirName"]
        task("add-subtask", parent, self.task.name)
        meta = self.task / "task.json"
        meta.write_text(json.dumps(dict(json.loads(meta.read_text()), depends_on=[dep])))
        self.answers(WRITE, GREEN)
        return task, dep

    def test_dependency_not_ready(self):
        task, dep = self.child_task()
        self.drive("run", *self.limited, ok=False)
        self.assert_idle()
        self.assertFalse((self.home / "prompt-0").exists())
        task("set-status", dep, "completed")
        self.assertEqual(self.drive("run", *self.limited)[-1]["next"], "done")

    def test_archived_dependency_canceled(self):
        task, dep = self.child_task()
        task("set-status", dep, "canceled")
        task("archive", dep, "--no-commit")
        self.assertEqual(task("next")["blocked"][0]["waitingOn"], [dep])
        self.check_validation(self.task, False)
        self.drive("run", *self.limited, ok=False)
        self.assert_idle()
        self.assertFalse((self.home / "prompt-0").exists())

    def test_ambiguous_archived_dependency(self):
        task, dep = self.child_task()
        task("set-status", dep, "completed")
        task("archive", dep, "--no-commit")
        (self.task.parent / "archive" / "2001-01" / dep).mkdir(parents=True)
        self.assertTrue(task("next")["warnings"])
        self.check_validation(self.task, False)
        self.drive("run", *self.limited, ok=False)
        self.assert_idle()
        self.assertFalse((self.home / "prompt-0").exists())

    def test_dependency_reopens_during_proposal(self):
        self.check_dependency_reopens(archive=False)

    def test_archived_dependency_reopens_during_proposal(self):
        self.check_dependency_reopens(archive=True)

    def check_dependency_reopens(self, archive):
        task, dep = self.child_task()
        task("set-status", dep, "completed")
        if archive:
            archived = self.root / task("archive", dep, "--no-commit")["archivedRef"]
        hold = self.home / "hold"
        hold.touch()
        with concurrent.futures.ThreadPoolExecutor() as pool:
            active = pool.submit(self.drive, "run", *self.limited, ok=False)
            try:
                for _ in range(100):
                    if (self.home / "prompt-0").exists() or active.done():
                        break
                    time.sleep(.1)
                self.assertTrue((self.home / "prompt-0").exists())
                if archive:
                    archived.rename(self.task.parent / dep)
                task("set-status", dep, "in_progress")
            finally:
                hold.unlink()
            active.result(timeout=20)
        self.assertFalse(self.result.exists())
        self.assertFalse(self.ledger.exists())

    def test_fifty_rounds(self):
        """Pass on the last allowed review, after truncation of the observation window."""
        (self.task / "prd.md").write_text("# Write OK\n## 验收标准\n- [ ] 输出 OK\n")
        answers = RESPONSES[:2]
        for n in range(2, 50):
            fix = json.loads(RESPONSES[2])
            fix["writes"][0]["text"] = "bad" + str(n)
            answers.extend([fix, dict(GREEN, verdict="red", reopened={"F1": "still wrong"})])
        answers.extend([RESPONSES[2], dict(json.loads(RESPONSES[3]), acceptance={"AC1": "result.txt:1 output OK"})])
        self.answers(*answers)
        pieces = self.drive("run", *self.opts, "--steps", "12", "--rounds", "50")
        run = pieces[0]["run"]
        for n in range(6, 49, 6):
            state = self.status()
            self.assertEqual((state["run"], state["round"], state["rounds"], state["next"]), (run, n, 50, "fix"))
            pieces.extend(self.drive("resume", "--run", run, *self.opts, "--steps", "12"))
        self.assertEqual((pieces[-1]["next"], pieces[-1]["round"]), ("done", 50))
        operations = [r["operation"] for r in pieces if r["reason"] == "reserved"]
        self.assertEqual((len(operations), len(set(operations))), (103, 103))
        self.assertEqual(self.command("git", "show", "HEAD:result.txt"), "OK")
        ledger, = (self.task.parent / "archive").glob("*/*/review.md")
        body = ledger.read_text()
        self.assertEqual((body.count("Verdict: green"), body.count("Verdict: red"), body.count("Proof:")), (1, 49, 49))
        self.assertEqual(len(list(self.home.glob("prompt-*"))), 100)
        events = workflow_events(self.root, self.env)
        self.assertGreater(events[0]["seq"], 1)
        self.assertEqual(events[-1]["kind"], "archive")
        self.assertEqual([e["verdict"] for e in events if e["kind"] == "review"][-1], "green")

    def test_missing_evidence_after_blockquote_and_html(self):
        self.reject_missing_second("\n> ### Note\n<code>\n## Example\n</code>\n\n- [ ] Supply a separate guide",
                                   "Write OK", "Supply a separate guide")

    def test_ambiguous_html_after_continuation_stops_before_consent(self):
        (self.task / "prd.md").write_text(
            "## Acceptance Criteria\n- [ ] One\n\n> Note\ncontinued\n<code>\n## Example\n</code>\n\n- [ ] Two\n")
        self.drive("preview", *self.limited, ok=False)
        self.assert_idle()
        self.assertFalse((self.home / "prompt-0").exists())

    def test_missing_evidence_after_spaced_raw_html_end(self):
        self.reject_missing_second("\n<pre>\n<textarea>demo</textarea >\n## Example\n</pre>\n\n"
                                   "- [ ] Supply a separate guide", "Write OK", "Supply a separate guide")

    def test_quoted_raw_end_with_fenced_heading_stops_before_consent(self):
        (self.task / "prd.md").write_text(
            '## Acceptance Criteria\n- [ ] Write OK\n\n<pre title="</pre>">\n'
            "~~~md\n## Example\n~~~\n\n- [ ] Supply a separate guide\n</pre>\n")
        self.drive("preview", *self.limited, ok=False)
        self.assert_idle()
        self.assertFalse(self.ledger.exists())
        self.assertFalse((self.home / "prompt-0").exists())

    def test_missing_evidence_after_unicode_fence_tail(self):
        self.reject_missing_second("\n~~~md\n~~~\u3000\n## Example\n~~~\n\n- [ ] Supply a separate guide",
                                   "Write OK", "Supply a separate guide")

    def test_missing_evidence_after_paragraph_number(self):
        self.reject_missing_second("\nParagraph\n2. More\n   ~~~md\n## Example\n~~~\n\n- [ ] Supply a separate guide",
                                   "Write OK", "Supply a separate guide")

    def test_task_box_before_list_stops_before_consent(self):
        (self.task / "prd.md").write_text(
            "## Acceptance Criteria\n- [ ] 1. Write OK\n      - [ ] Supply a separate guide\n")
        self.answers(WRITE, dict(GREEN, acceptance={"AC1": "result.txt:1 contains OK"}))
        self.drive("run", *self.limited, "--finish", "--archive", ok=False)
        self.assert_idle()
        self.assertTrue(self.task.exists())
        self.assertFalse(self.ledger.exists())
        self.assertFalse((self.home / "prompt-0").exists())

    def test_two_task_boxes_on_one_line_stop_in_preview(self):
        (self.task / "prd.md").write_text(
            "## Acceptance Criteria\n- [ ] - [ ] Write OK\n      - [ ] Supply a separate guide\n")
        self.drive("preview", *self.limited, ok=False)
        self.assert_idle()
        self.assertTrue(self.task.exists())
        self.assertFalse(self.ledger.exists())
        self.assertFalse((self.home / "prompt-0").exists())


if __name__ == "__main__":
    unittest.main(verbosity=2)
