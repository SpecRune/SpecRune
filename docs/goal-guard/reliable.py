"""Offline regression cases. Each run owns a temporary project and simulated host."""
import concurrent.futures
import hashlib
import json
import os
import pty
import shlex
import subprocess as sp
import tempfile
import time
import unittest
from pathlib import Path

from hosts import RESPONSES, SOURCE, fault_cli, fixture, offline, terminal
from workflow import ENTRY, GoalCase, workflow_events


class Reliable(GoalCase):
    def setUp(self):
        super().setUp()
        self.result = self.root / "result.txt"
        self.check = self.root / "check.mjs"
        self.runtime = self.root / ".specrune/.runtime"
        self.context = ["--current", "--context-key", "pi_fixture"]
        self.green = dict(verdict="green", findings=[], verified={}, acceptance={
            "AC1": "result.txt:1 The output is OK"})
        self.write = {"writes": [{"path": "result.txt", "text": "OK"}]}
        self.criteria("Output result.txt with OK")
        self.answers(self.write, self.green)

    def answers(self, *values):
        (self.home / "answers").write_text(json.dumps([json.dumps(v) for v in values]))

    def criteria(self, *lines):
        (self.task / "prd.md").write_text("# Goal\nWrite OK\n## 验收标准\n" +
                                         "".join("- [ ] " + line + "\n" for line in lines))

    def state(self):
        s, = self.drive("status")
        return s

    def quick_resume(self, *args, ok=True):
        return terminal(["node", ENTRY, "resume", *self.context, *args], self.env, self.root, ok=ok)

    def invocations(self):
        return len((self.home / "checks").read_text())

    def environment(self):
        self.env["FIXTURE_EXPECTED"] = "OK"
        self.check.write_text('import fs from "node:fs"; fs.appendFileSync(process.env.HOME+"/checks","1");'
                              'if (fs.readFileSync("result.txt","utf8") !== process.env.FIXTURE_EXPECTED) {'
                              'console.error("TestResult output differs");process.exit(1)}')
        self.opts.extend(["--read", "check.mjs"])

    def verify_boundary(self, steps, action):
        self.environment()
        self.drive("run", *self.opts, "--steps", str(steps))
        self.assertEqual(self.invocations(), 2)
        self.env["FIXTURE_EXPECTED"] = "CHANGED"
        last = self.state()
        self.assertEqual(last["next"], action)
        head = self.command("git", "rev-parse", "HEAD")
        self.drive("resume", "--run", last["run"], *self.opts, ok=False)
        self.assertEqual(self.invocations(), 3)
        blocked = self.state()
        self.assertEqual(blocked["next"], action)
        self.assertEqual(blocked["recovery"], "recheck")
        self.assertNotIn("pending", blocked)
        self.assertTrue(self.task.exists())
        self.assertEqual(self.command("git", "rev-parse", "HEAD"), head)
        self.assertEqual(json.loads((self.task / "task.json").read_text())["status"],
                         "completed" if action == "archive" else "in_progress")
        self.env["FIXTURE_EXPECTED"] = "OK"
        self.drive("resume", "--run", last["run"], *self.opts)
        self.assertEqual(self.invocations(), 4)
        self.assertEqual(self.state()["completed"], "archive")
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "2")
        self.assertEqual(len(list((self.root / ".specrune/sessions").glob("*.md"))), 1)
        self.assertFalse((self.home / "2").exists())

    def test_before_commit(self):
        self.verify_boundary(2, "commit")

    def test_before_finish(self):
        self.verify_boundary(3, "finish")

    def test_before_archive(self):
        self.verify_boundary(4, "archive")

    def test_recheck_uses_no_step_or_extra_review(self):
        self.environment()
        self.drive("run", *self.opts, "--steps", "2")
        status = self.state()
        self.assertEqual(status["requiredFlags"], ["--verify", "--assertion"])
        for args in ([], self.opts[2:4], self.opts[2:6] + ["--finish"], ["--verify", '["node","other.mjs"]', *self.opts[4:6]]):
            self.quick_resume(*args, ok=False)
            self.assertEqual(self.state(), status)
        denied = sp.run(["node", ENTRY, "resume", *self.context, *self.opts[2:6]],
                        input="", capture_output=True, text=True, env=self.env, cwd=self.root, timeout=30)
        self.assertNotEqual(denied.returncode, 0)
        self.assertIn("终端", denied.stderr)
        self.assertEqual(self.state(), status)
        self.assertEqual(self.invocations(), 2)
        resumed = self.quick_resume(*self.opts[2:6], "--steps", "1")
        self.assertEqual([s["pending"] for s in resumed if s["reason"] == "reserved"], ["recheck", "commit"])
        self.assertEqual([s["completed"] for s in resumed if "completed" in s and s["reason"] == "confirmed"], ["commit"])
        self.assertFalse(any("verdict" in s for s in resumed))
        self.assertEqual(self.state()["next"], "finish")
        self.assertEqual(self.invocations(), 3)
        self.assertEqual(self.state()["round"], 1)
        self.assertFalse((self.home / "2").exists())

    def lost_recheck(self, after):
        self.environment()
        self.drive("run", *self.opts, "--steps", "2")
        before = workflow_events(self.root, self.env)
        fault_cli(self.home, self.env, "lost-reply-confirm" if after else "confirm")
        proxy = self.home / "cli"
        target = "review" if after else "implement"
        proxy.write_text(proxy.read_text().replace('p.get("action")=="' + target + '"', 'p.get("action")=="recheck"'))
        self.quick_resume(*self.opts[2:6], ok=False)
        self.assertTrue((self.home / "once").exists())
        state = self.state()
        self.assertEqual(state["next"], "commit")
        self.assertEqual(state["recovery"], "resume" if after else "reconcile")
        self.assertEqual(state.get("pending"), None if after else "recheck")
        self.assertEqual(self.invocations(), 3)
        self.assertEqual(workflow_events(self.root, self.env), before)
        self.env["FIXTURE_EXPECTED"] = "NEW"
        self.quick_resume(*self.opts[2:6], ok=False)
        self.assertEqual(self.invocations(), 4)
        self.assertEqual(self.state()["recovery"], "recheck")
        self.assertNotIn("verdict", self.state())
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")
        self.env["FIXTURE_EXPECTED"] = "OK"
        self.quick_resume(*self.opts[2:6])
        self.assertEqual(self.invocations(), 5)
        self.assertEqual(self.state()["completed"], "archive")
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "2")
        self.assertEqual(len(list((self.root / ".specrune/sessions").glob("*.md"))), 1)

    def test_before_confirm_recheck(self):
        self.lost_recheck(False)

    def test_after_confirm_recheck(self):
        self.lost_recheck(True)

    def test_archive_hint_uses_original_task_after_unbind(self):
        self.environment()
        fault_cli(self.home, self.env, "confirm")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace('p.get("action")=="implement"', 'p.get("action")=="archive"'))
        self.drive("run", *self.opts, ok=False)
        self.assertFalse(self.task.exists())
        status = ["node", ENTRY, "status", "--task", self.ref, "--context-key", "pi_fixture"]
        master, slave = pty.openpty()
        try:
            result = sp.run(status, cwd=self.root, env=self.env, check=True, timeout=20,
                            stdout=sp.PIPE, stderr=slave, text=True)
            os.set_blocking(master, False)
            hint = os.read(master, 8192).decode()
        finally:
            os.close(slave)
            os.close(master)
        state = json.loads(result.stdout)
        self.assertEqual((state["pending"], state["recovery"]), ("archive", "reconcile"))
        self.assertNotIn("resume --current", hint)
        for flag in state["requiredFlags"]:
            self.assertIn(flag, hint)
        command, = [shlex.split(line) for line in hint.splitlines() if line.startswith("specrune-pi-goal ")]
        self.assertEqual(command, ["specrune-pi-goal", "resume", *status[3:], "--run", state["run"]])
        resumed = terminal(["node", ENTRY, *command[1:], *self.opts[2:6]], self.env, self.root)
        self.assertEqual([step["reason"] for step in resumed], ["confirmed"])
        self.assertEqual(self.state()["completed"], "archive")
        self.assertEqual(self.invocations(), 2)
        self.assertEqual(len(list((self.root / ".specrune/sessions").glob("*.md"))), 1)
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "2")

    def test_concurrent_recheck_and_revoke(self):
        self.environment()
        self.check.write_text(self.check.read_text() +
                              'if (process.env.HOLD) {fs.writeFileSync(process.env.HOME+"/waiting","");'
                              'setTimeout(() => {}, 15000);}')
        self.drive("run", *self.opts, "--steps", "2")
        self.env["HOLD"] = "1"
        with concurrent.futures.ThreadPoolExecutor(1) as pool:
            first = pool.submit(self.quick_resume, *self.opts[2:6], ok=False)
            deadline = time.monotonic() + 20
            while not (self.home / "waiting").exists() and time.monotonic() < deadline and not first.done():
                time.sleep(.05)
            self.assertTrue((self.home / "waiting").exists())
            state = self.state()
            self.assertEqual((state["pending"], state["recovery"]), ("recheck", "inspect"))
            self.quick_resume(*self.opts[2:6], ok=False)
            self.assertEqual(self.state()["operation"], state["operation"])
            self.drive("cancel", "--run", state["run"])
            first.result(timeout=8)
        self.assertEqual(self.state()["reason"], "revoked")
        self.quick_resume(*self.opts[2:6], ok=False)
        self.assertEqual(self.invocations(), 3)
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")
        self.assertFalse(list((self.root / ".specrune/sessions").glob("*.md")))

    def checkpoint_path(self, state):
        revision = state["revision"] + int(bool(state.get("pending")))
        return self.runtime / ("goal-host-" + state["run"] + "-" + str(revision) + ".json")

    @staticmethod
    def write_checkpoint(path, checkpoint):
        payload = [checkpoint[k] for k in ("run", "revision", "signature", "data")]
        raw = json.dumps(payload, ensure_ascii=False, separators=(",", ":")).encode()
        checkpoint["checksum"] = hashlib.sha256(raw).hexdigest()
        path.write_text(json.dumps(checkpoint))

    def legacy_checkpoint(self, state):
        path = self.checkpoint_path(state)
        checkpoint = json.loads(path.read_text())
        for field in ("selection", "locations", "requirements"):
            checkpoint["data"].pop(field, None)
        checkpoint["signature"] = checkpoint["signature"].replace("v4:", "v2:")
        self.write_checkpoint(path, checkpoint)
        return path

    def legacy(self, named, has_criteria=True):
        self.environment()
        self.drive("run", *self.opts, "--steps", "2")
        state = self.state()
        self.assertEqual(state["verdict"], "green")
        path = self.legacy_checkpoint(state)
        checkpoint = path.read_bytes()
        events = workflow_events(self.root, self.env)
        index = self.root / ".specrune/.state/snapshots/index.json"
        snapshots = index.read_bytes()
        current = self.state()
        self.assertEqual((current["completed"], current["next"]), ("review", "commit"))
        self.assertEqual(current["recovery"], "inspect" if has_criteria else "resume")
        if has_criteria:
            self.assertNotIn("verdict", current)
        self.assertNotIn("requiredFlags", current)
        self.assertEqual(path.read_bytes(), checkpoint)
        self.assertEqual(index.read_bytes(), snapshots)
        self.assertEqual(workflow_events(self.root, self.env), events)
        self.assertFalse((self.home / "2").exists())
        self.quick_resume(*self.opts[2:6], ok=False)
        self.assertEqual(self.invocations(), 2)
        self.drive("resume", "--run", state["run"], *self.opts, ok=not named)
        if named:
            self.assertEqual(self.invocations(), 2)
            self.assertEqual(self.state()["next"], "commit")
            self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")
        else:
            self.assertEqual(self.invocations(), 3)
            self.assertEqual(self.state()["completed"], "archive")

    def test_legacy_unmapped_requires_manual_review(self):
        self.legacy(True)

    def test_legacy_mention_without_selection(self):
        self.criteria("result.txt 的内容为 OK")
        self.legacy(True)

    def legacy_extensionless(self, path, criterion):
        self.criteria(criterion)
        self.opts.extend(["--file", path])
        (self.root / path).parent.mkdir(parents=True, exist_ok=True)
        self.write["writes"].append({"path": path, "text": "Required document"})
        self.green["acceptance"]["AC1"] = path + ":1 The document exists"
        self.answers(self.write, self.green)
        preview = json.loads(self.command("node", ENTRY, "preview", *self.context, *self.opts))
        self.assertEqual(preview["deliverables"], {"AC1": [path]})
        self.legacy(True)

    def test_legacy_bare_readme(self):
        self.legacy_extensionless("README", "交付 README")

    def test_legacy_bare_license(self):
        self.legacy_extensionless("LICENSE", "LICENSE 必须存在")

    def test_legacy_extensionless_subpath(self):
        self.legacy_extensionless("docs/notice", "Deliver docs/notice")

    def test_legacy_complete_options_recheck(self):
        self.criteria("The output is OK")
        self.legacy(False)

    def test_legacy_no_criteria_can_resume(self):
        self.criteria()
        self.green["acceptance"] = {}
        self.answers(self.write, self.green)
        self.legacy(False, has_criteria=False)

    def test_status_invalid_review_evidence(self):
        self.environment()
        self.drive("run", *self.opts, "--steps", "2")
        state = self.state()
        path = self.checkpoint_path(state)
        original = path.read_bytes()
        for field, value in [("requirements", "0" * 64), ("locations", {"AC1": [99]}), ("verified", None)]:
            with self.subTest(field=field):
                checkpoint = json.loads(original)
                checkpoint["data"][field] = value
                self.write_checkpoint(path, checkpoint)
                current = self.state()
                self.assertEqual((current["completed"], current["recovery"]), ("review", "inspect"))
                self.assertNotIn("verdict", current)
                self.assertNotIn("requiredFlags", current)
        path.write_bytes(original)
        self.assertEqual(self.state(), state)
        self.assertEqual(self.invocations(), 2)
        self.assertFalse((self.home / "2").exists())

    def test_legacy_commit_reconcile_only(self):
        self.environment()
        fault_cli(self.home, self.env, "confirm")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace('p.get("action")=="implement"', 'p.get("action")=="commit"'))
        self.drive("run", *self.opts, ok=False)
        state = self.state()
        self.assertEqual(state["pending"], "commit")
        self.legacy_checkpoint(state)
        self.assertEqual(self.state()["recovery"], "reconcile")
        confirmed, = self.drive("resume", "--run", state["run"], *self.opts, ok=False)
        self.assertEqual(confirmed["completed"], "commit")
        current = self.state()
        self.assertEqual((current["next"], current["recovery"]), ("finish", "inspect"))
        self.assertNotIn("pending", current)
        self.assertEqual(self.invocations(), 2)
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "2")
        self.assertFalse(list((self.root / ".specrune/sessions").glob("*.md")))

    def pending_green(self, opts):
        self.environment()
        fault_cli(self.home, self.env, "confirm")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace('p.get("action")=="implement"', 'p.get("action")=="review"'))
        self.drive("run", *opts, ok=False)
        state = self.state()
        self.assertEqual(state["pending"], "review")
        self.assertEqual(state["recovery"], "reconcile")
        self.assertEqual(self.invocations(), 2)
        path = self.legacy_checkpoint(state)
        previous = path.read_bytes()
        ledger = (self.task / "review.md").read_bytes()
        self.drive("resume", "--run", state["run"], *opts, ok=False)
        current = self.state()
        self.assertEqual(current.get("pending"), "review", current)
        self.assertEqual(current["recovery"], "inspect")
        self.assertEqual(current["revision"], state["revision"])
        self.assertNotIn("verdict", current)
        self.assertEqual(path.read_bytes(), previous)
        self.assertEqual((self.task / "review.md").read_bytes(), ledger)
        self.assertEqual(self.invocations(), 2)
        self.assertFalse((self.home / "2").exists())
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")

    def test_legacy_green_pending_at_endpoint(self):
        self.pending_green(self.limited)

    def test_legacy_green_pending_before_commit(self):
        self.pending_green(self.opts)

    def missing_guide(self, requirement):
        self.criteria("result.txt 的内容为 OK", requirement)
        self.green["acceptance"]["AC2"] = "result.txt:1 Output is documented for users"
        self.answers(self.write, self.green)
        self.drive("run", *self.opts, "--file", "guide.md", "--file", "notes.md", ok=False)
        self.assertEqual(self.state()["next"], "review")
        self.assertFalse((self.task / "review.md").exists())
        self.assertFalse((self.root / "guide.md").exists())
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")

    def test_misdirected_evidence(self):
        self.missing_guide("新增 guide.md，包含使用说明")

    def test_missing_guide_on_continuation(self):
        self.missing_guide("新增\n  `guide.md`，包含使用说明。")

    def test_missing_guide_next_to_optional_note(self):
        self.missing_guide("新增 `guide.md`（无需修改 `notes.md`）。")

    def test_continuation_and_optional_file(self):
        self.criteria("Write `result.txt` and (optionally) `notes.md`.",
                      "新增\n  `guide.md`，包含使用说明。\n\n  ```text\n  新增 `example.md`\n  ```")
        self.write["writes"].append({"path": "guide.md", "text": "Read result.txt"})
        self.green["acceptance"]["AC2"] = "guide.md:1 Explains where to read the output"
        self.answers(self.write, self.green)
        opts = [*self.opts, "--file", "guide.md", "--file", "notes.md"]
        preview = json.loads(self.command("node", ENTRY, "preview", *self.context, *opts))
        self.assertEqual(preview["criteria"], 2)
        self.assertEqual(preview["deliverables"], {"AC1": ["result.txt"], "AC2": ["guide.md"]})
        self.drive("run", *opts)
        self.assertEqual(self.state()["completed"], "archive")
        self.assertEqual(self.command("git", "show", "HEAD:guide.md"), "Read result.txt")
        self.assertFalse((self.root / "notes.md").exists())

    def no_marker(self, output, lost=False):
        self.check.write_text('import fs from "node:fs"; fs.appendFileSync(process.env.HOME+"/checks","1");'
                              + output + 'process.exit(1);')
        if lost:
            fault_cli(self.home, self.env, "confirm")
        self.drive("run", *self.opts[:4], "--steps", "1", ok=False)
        if lost:
            pending = self.state()
            self.assertEqual((pending["pending"], pending["recovery"]), ("implement", "reconcile"))
            resumed = self.quick_resume(*self.opts[2:4], ok=False)
            self.assertEqual([entry["reason"] for entry in resumed], ["confirmed"])
        initial = self.state()
        self.assertEqual(initial.get("recovery"), "inspect", initial)
        self.assertEqual(initial.get("completed"), "implement")
        self.assertNotIn("pending", initial)
        self.assertNotIn("requiredFlags", initial)
        self.assertNotIn("verdict", initial)
        self.assertEqual(self.result.read_text(), "OK")
        self.assertEqual(self.invocations(), 1)
        self.quick_resume(*self.opts[2:4], ok=False)
        self.quick_resume(*self.opts[2:6], ok=False)
        self.assertEqual(self.state(), initial)
        self.assertEqual(self.invocations(), 1)
        self.assertFalse((self.home / "1").exists() or (self.task / "review.md").exists())
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")

    def test_silent_failure_requires_inspection(self):
        self.no_marker("")

    def test_silent_failure_after_confirmation_loss(self):
        self.no_marker("", lost=True)

    def test_blank_output_requires_inspection(self):
        self.no_marker('console.log("  "); console.error("\\t");')

    def test_missing_assertion(self):
        (self.task / "prd.md").write_text("# Goal\nWrite OK.\n")
        (self.home / "answers").write_text(json.dumps(RESPONSES))
        self.drive("run", *self.opts[:4], ok=False)
        first = self.state()
        self.assertEqual(first["recovery"], "add-assertion")
        self.assertNotIn("pending", first)
        self.assertEqual(self.result.read_text(), "NO")
        self.quick_resume(*self.opts[2:4], ok=False)
        self.quick_resume(*self.opts[2:4], "--assertion", "WrongToken", ok=False)
        self.assertEqual(self.state()["recovery"], "add-assertion")
        self.assertFalse((self.home / "1").exists())
        self.quick_resume(*self.opts[2:6])
        self.assertEqual(self.result.read_text(), "OK")
        self.assertEqual(self.state()["completed"], "review")
        self.assertEqual((self.task / "review.md").read_text().count("Verdict:"), 2)

    def test_each_check_must_report_success(self):
        self.criteria("Output result.txt with OK", "Include a user-facing explanation")
        self.green["acceptance"]["AC2"] = "result.txt:1 Contains the explanation"
        self.answers(self.write, self.green)
        settings = {"command": ["node", "check.mjs"], "checks": {"AC1": "Output passed", "AC2": "Guide passed"}}
        (self.root / "checks.json").write_text(json.dumps(settings))
        self.check.write_text('console.log("Output passed");console.error("Guide passed");')
        self.drive("run", "--file", "result.txt", "--verify", "@checks.json", *self.opts[-3:], ok=False)
        self.assertFalse((self.home / "1").exists())
        self.assertFalse((self.task / "review.md").exists())
        self.assertEqual(self.state()["next"], "review")
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")

    def test_first_success_line_missing_then_returning(self):
        self.environment()
        settings = {"command": ["node", "check.mjs"], "checks": {"AC1": "Output passed"}}
        (self.root / "checks.json").write_text(json.dumps(settings))
        self.check.write_text(self.check.read_text() +
                              'if(fs.statSync(process.env.HOME+"/checks").size>1) console.log("Output passed");')
        self.drive("run", "--file", "result.txt", "--verify", "@checks.json", *self.opts[6:], ok=False)
        self.assertEqual(self.invocations(), 1)
        self.assertEqual(self.state()["recovery"], "retry-checks")
        self.assertEqual(self.state()["missingChecks"], ["AC1"])
        self.assertFalse((self.home / "1").exists())
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")
        self.quick_resume()
        self.assertEqual(self.invocations(), 3)
        self.assertEqual(self.state()["completed"], "archive")
        self.assertFalse((self.home / "2").exists())

    def test_environment_changes_before_review(self):
        self.environment()
        self.drive("run", *self.opts, "--steps", "1")
        self.env["FIXTURE_EXPECTED"] = "CHANGED"
        self.quick_resume(*self.opts[2:6], ok=False)
        state = self.state()
        self.assertEqual((state["next"], state["recovery"]), ("review", "retry-checks"))
        self.assertNotIn("pending", state)
        self.assertFalse((self.home / "1").exists())
        self.assertEqual(self.invocations(), 2)
        self.env["FIXTURE_EXPECTED"] = "OK"
        self.quick_resume(*self.opts[2:6])
        self.assertEqual(self.invocations(), 4)
        self.assertEqual(self.state()["completed"], "archive")
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "2")

    def test_status_detects_edited_targets_and_explicit_grants(self):
        self.drive("run", *self.opts, "--steps", "1")
        original = self.state()
        self.assertEqual(original["requiredFlags"], ["--verify", "--assertion"])
        self.quick_resume(*self.opts[2:6], "--archive", ok=False)
        self.quick_resume(*self.opts[2:6], "--commit", ok=False)
        self.quick_resume(*self.opts[:6], ok=False)
        self.quick_resume("--verify", '["node","other.mjs"]', "--assertion", "TestResult", ok=False)
        self.assertEqual(self.state(), original)
        self.result.write_text("personal draft")
        self.assertEqual(self.state()["recovery"], "inspect")
        self.quick_resume(*self.opts[2:6], ok=False)
        self.assertEqual(self.result.read_text(), "personal draft")
        self.assertFalse((self.home / "1").exists())
        self.result.write_text("OK")
        self.assertEqual(self.state(), original)
        self.quick_resume(*self.opts[2:6])
        self.assertEqual(self.state()["completed"], "archive")

    def test_spaced_path_fix(self):
        path = "docs/user guide.md"
        (self.root / "docs").mkdir()
        self.criteria("Write OK to " + path)
        answers = [json.loads(answer.replace("result.txt", path)) for answer in RESPONSES]
        answers[-1]["acceptance"] = {"AC1": path + ":1 Output is OK"}
        self.answers(*answers)
        self.check.write_text(self.check.read_text().replace("result.txt", path))
        self.drive("run", "--file", path, *self.opts[2:])
        self.assertEqual(self.state()["completed"], "archive")
        self.assertEqual(self.command("git", "show", "HEAD:" + path), "OK")
        ledger, = (self.task.parent / "archive").glob("*/*/review.md")
        self.assertIn("Proof: " + path + ":1 TestResult", ledger.read_text())
        self.assertIn("Verdict: red", ledger.read_text())
        self.assertIn("Verdict: green", ledger.read_text())

    def test_default_failure_drift(self):
        (self.task / "prd.md").write_text("# Goal\nWrite OK.\n")
        (self.home / "answers").write_text(json.dumps(RESPONSES))
        initial = self.check.read_text()
        self.drive("run", *self.opts[:4], ok=False)
        self.check.write_text(initial.replace("expected OK", "expected NEW"))
        self.quick_resume(*self.opts[2:6], ok=False)
        self.assertEqual(self.state()["recovery"], "add-assertion")
        self.assertFalse((self.home / "1").exists())
        self.check.write_text(initial)
        self.quick_resume(*self.opts[2:6])
        self.assertEqual(self.state()["completed"], "review")

    def test_bad_profile(self):
        path = self.root / "checks.json"
        profile = {"command": ["node", "check.mjs"], "checks": {"AC3": "missing"}}
        path.write_text(json.dumps(profile))
        self.drive("preview", "--file", "result.txt", "--verify", "@checks.json", ok=False)
        self.assert_idle()
        profile["checks"] = {"AC1": "ok"}
        self.check.write_text(self.check.read_text() + '\nconsole.log("ok");')
        path.write_text(json.dumps(profile))
        self.drive("run", "--file", "result.txt", "--verify", "@checks.json", "--steps", "1")
        self.assertEqual(self.state()["recovery"], "resume")
        (self.root / "other.mjs").write_text('import fs from "node:fs"; fs.writeFileSync("unexpected", "1")')
        path.write_text(json.dumps({"command": ["node", "other.mjs"]}))
        self.assertEqual(self.state()["recovery"], "inspect")
        self.quick_resume(ok=False)
        self.assertFalse((self.root / "unexpected").exists() or (self.home / "1").exists())
        self.assertEqual(self.state()["next"], "review")
        path.write_text(json.dumps(profile))
        self.quick_resume()
        self.assertEqual(self.state()["completed"], "review")

    def test_old_cli_never_skips_recheck(self):
        self.criteria("The output is OK")
        self.drive("run", *self.opts, "--steps", "2")
        proxy = self.home / "cli"
        proxy.write_text("""#!/usr/bin/env python3
import os, sys, subprocess
cmd = [os.environ["REAL_CLI"], *sys.argv[1:]]
if cmd[1] != "hook-serve":
    os.execv(cmd[0],cmd)
out = subprocess.check_output(cmd, input=sys.stdin.buffer.read())
sys.stdout.buffer.write(out.replace(b'"goalRecheck":1', b'"goalRecheck":0'))
""")
        proxy.chmod(0o755)
        self.env.update(REAL_CLI=self.env["SPECRUNE_BIN"], SPECRUNE_BIN=str(proxy))
        self.quick_resume(*self.opts[2:6], ok=False)
        state = self.state()
        self.legacy_checkpoint(state)
        for current in (state, self.state()):
            self.assertEqual((current["next"], current["recovery"]), ("commit", "inspect"))
            self.assertIn("goalRecheck", current["compatibilityIssue"])
            self.assertNotIn("pending", current)
            self.assertNotIn("verdict", current)
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "1")


class HostParity(unittest.TestCase):
    def exercise(self, host, omit):
        with tempfile.TemporaryDirectory() as folder:
            home = Path(folder).resolve()
            offline(home, host)
            root, env, run, drive, _ = fixture(home, host)
            task, = (root / ".specrune/tasks").glob("*-test")
            if omit:
                (task / "prd.md").write_text("# Goal\nWrite OK.\n## 验收标准\n- [ ] result.txt 的内容为 OK\n"
                                             "- [ ] 新增 guide.md，包含使用说明\n")
                answers = [{"writes": [{"path": "result.txt", "text": "OK"}]},
                           {"verdict": "green", "verified": {}, "findings": [], "acceptance": {
                               "AC1": "result.txt:1 Outputs OK", "AC2": "result.txt:1 Output is documented"}}]
                (home / "answers").write_text(json.dumps([json.dumps(v) for v in answers]))
                drive("preview", "--file", "result.txt", "--verify", '["node","check.mjs"]', ok=False)
                self.assertEqual(drive("status"), [{"reason": "idle"}])
                self.assertFalse((home / "0").exists() or (root / ".specrune/.runtime/goal-v1.json").exists())
                drive("run", "--file", "result.txt", "--file", "guide.md", "--verify", '["node","check.mjs"]',
                      "--commit", "--finish", "--archive", ok=False)
                self.assertEqual(drive("status")[0]["next"], "review")
                self.assertEqual(run("git", "rev-list", "--count", "HEAD"), "1")
                self.assertFalse((root / "guide.md").exists() or (task / "review.md").exists())
                return
            paths = ["src/app/[id]/page.tsx", "app/(tabs)/index.tsx", "docs/user guide.md"]
            other = "src/app/i/page.tsx"
            for path in [*paths, other]:
                (root / path).parent.mkdir(parents=True, exist_ok=True)
            (root / other).write_text("do not touch")
            run("git", "add", "--", other)
            run("git", "commit", "-qm", "other page")
            (root / other).write_text("personal draft")
            (task / "prd.md").write_text("# Goal\nWrite OK.\n## 验收标准\n" +
                                         "".join("- [ ] Deliver " + chr(96) + p + chr(96) + "\n" for p in paths))
            checks = {"AC" + str(i+1): "check passed " + str(i+1) for i in range(len(paths))}
            plan = {"command": ["node", "check.mjs", "confidential-fixture"], "assertion": "TestResult", "checks": checks}
            (root / "verify.json").write_text(json.dumps(plan))
            env["FIXTURE_EXPECTED"] = "OK"
            (root / "check.mjs").write_text(
                'import fs from "node:fs"; fs.appendFileSync(process.env.HOME + "/calls", "1");'
                'for(const [i,name] of ' + json.dumps(paths) + '.entries()) {'
                'if(fs.readFileSync(name,"utf8") !== process.env.FIXTURE_EXPECTED) {'
                'console.error("TestResult output changed"); process.exit(1); }'
                'if (i !== 1 || !process.env.OMIT) console.log("check passed " + (i+1)); }')
            answers = [{"writes": [{"path": p, "text": "OK"} for p in paths]},
                       {"verdict": "green", "findings": [], "verified": {},
                        "acceptance": {"AC" + str(i+1): p + ":1 Output OK" for i, p in enumerate(paths)}}]
            (home / "answers").write_text(json.dumps([json.dumps(v) for v in answers]))
            opts = [x for p in paths for x in ("--file", p)]
            opts += ["--verify", "@verify.json", "--read", "check.mjs", "--commit", "--finish", "--archive"]
            entry_name = "specrune-" + host + "-goal"
            entry = (Path(os.environ["GOAL_BIN_DIR"]) / entry_name if "GOAL_BIN_DIR" in os.environ
                     else SOURCE / "plugins" / host / "bin" / (entry_name + ".mjs"))
            current = ["--current", "--context-key", host + "_fixture"]
            preview = json.loads(run("node", entry, "preview", *current, *opts))
            self.assertEqual(preview["deliverables"], {"AC" + str(i+1): [p] for i, p in enumerate(paths)})
            self.assertFalse((home / "calls").exists())
            drive("run", *opts, "--steps", "2")
            self.assertEqual(drive("status")[0]["requiredFlags"], [])
            self.assertEqual((home / "calls").read_text(), "11")
            cmd = ["node", entry, "resume", *current]
            for n, delta in enumerate(({"FIXTURE_EXPECTED": "NEW"}, {"OMIT": "1"}), 1):
                terminal(cmd, {**env, **delta}, root, ok=False)
                state, = drive("status")
                self.assertEqual((state["recovery"], state["next"]), ("recheck", "commit"))
                self.assertNotIn("pending", state)
                self.assertEqual(run("git", "rev-list", "--count", "HEAD"), "2")
                self.assertEqual((home / "calls").read_text(), "1" * (n+2))
            terminal(cmd, env, root)
            self.assertEqual(drive("status")[0]["completed"], "archive")
            self.assertEqual((home / "calls").read_text(), "11111")
            self.assertEqual(run("git", "rev-list", "--count", "HEAD"), "3")
            self.assertEqual(set(run("git", "diff", "--name-only", "HEAD~1", "HEAD").splitlines()), set(paths))
            self.assertEqual((root / other).read_text(), "personal draft")
            self.assertEqual(run("git", "show", "HEAD:" + other), "do not touch")
            self.assertFalse((home / "2").exists())
            for file in (root / ".specrune/.runtime").glob("goal-host-*.json"):
                data = file.read_text()
                for private in ["confidential-fixture", "TestResult", "check passed", "Output OK"]:
                    self.assertNotIn(private, data)

    def test_all_hosts(self):
        for host in ("pi", "codex", "dsh", "opencode"):
            for omit in (True, False):
                with self.subTest(host=host, missingGuide=omit):
                    self.exercise(host, omit)


if __name__ == "__main__":
    unittest.main(verbosity=2)
