"""Offline workflow acceptance for the source tree or a GOAL_BIN_DIR installation."""
import json
import os
import re
import subprocess as sp
import tempfile
import unittest
from pathlib import Path

from hosts import CLI, RESPONSES, SOURCE, fault_cli, fixture, offline, terminal

ENTRY = (Path(os.environ["GOAL_BIN_DIR"]) / "specrune-pi-goal" if "GOAL_BIN_DIR" in os.environ
         else SOURCE / "plugins/pi/bin/specrune-pi-goal.mjs")
REVIEW = ["implement", "review", "fix", "review"]


def workflow_events(root, env):
    body = json.dumps({"id": 1, "method": "workflow.read", "params": {"repoRoot": str(root)}}).encode()
    request = f"Content-Length: {len(body)}\r\n\r\n".encode() + body
    reply = sp.check_output([CLI, "hook-serve"], input=request, cwd=root, env=env, timeout=20)
    header, payload = reply.split(b"\r\n\r\n", 1)
    assert header == f"Content-Length: {len(payload)}".encode()
    result = json.loads(payload)
    assert result["id"] == result["protocol"] == result["window"]["schema"] == 1, result
    return result["window"]["events"]


class GoalCase(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name).resolve()
        offline(self.home, "pi")
        self.root, self.env, self.command, self.drive, self.opts = fixture(self.home, "pi")
        self.task, = (self.root / ".specrune/tasks").glob("*-test")
        self.ref = self.task.relative_to(self.root).as_posix()
        self.assertEqual(self.opts[-3:], ["--commit", "--finish", "--archive"])
        self.limited = self.opts[:-3]

    def assert_idle(self):
        self.assertFalse((self.root / ".specrune/.runtime/goal-v1.json").exists())
        self.assertFalse((self.home / "0").exists())
        self.assertFalse((self.root / "result.txt").exists())


class GoalWorkflow(GoalCase):
    def test_preview(self):
        args = ["node", ENTRY, "preview", "--task", self.ref, "--context-key", "pi_fixture", *self.opts]
        preview = json.loads(self.command(*args))
        self.assertEqual(preview["criteria"], 0)
        self.assertIn("无法逐项核对", preview["notice"])
        self.criteria("Write OK to result.txt.")
        preview = json.loads(self.command(*args))
        self.assertEqual(preview["criteria"], 1)
        self.assertNotIn("无法逐项核对", preview["notice"])
        self.assert_idle()

    def test_idle_status(self):
        status, = self.drive("status")
        self.assertEqual(status["reason"], "idle")
        self.assertFalse(status.get("run"))
        self.assert_idle()

    def test_no_consent(self):
        denied = sp.run(["node", ENTRY, "run", "--task", self.ref, "--context-key", "pi_fixture", *self.opts],
                        input="", capture_output=True, text=True, env=self.env, cwd=self.root, timeout=20)
        self.assertEqual(denied.returncode, 1, denied)
        self.assertIn("终端", denied.stderr)
        self.assert_idle()

    def explain(self, mode, *args):
        result = sp.run(["node", ENTRY, mode, *args], capture_output=True, text=True, env=self.env,
                        cwd=self.root, timeout=20)
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn(str(self.home), result.stderr)
        return result.stderr

    def test_explain_driver_conflicts(self):
        args = ["--task", self.ref, "--context-key", "pi_fixture", *self.opts]
        native = self.root / ".specrune/.runtime/codex-goal"
        native.mkdir()
        self.assertRegex(self.explain("preview", *args), r"legacy.*Codex.*原生")
        self.assert_idle()
        native.rmdir()
        ledger = self.task / "review.md"
        ledger.write_text("Manual review\n")
        self.assertRegex(self.explain("preview", *args), r"ledger.*review\.md")
        self.assert_idle()
        self.assertEqual(ledger.read_text(), "Manual review\n")
        ledger.unlink()
        workflow = self.root / ".specrune/workflow.md"
        template = workflow.read_text()
        workflow.write_text(template + "\nCustom steps\n")
        self.assertRegex(self.explain("preview", *args), r"plan.*模板")
        self.assert_idle()
        workflow.write_text(template)
        first = self.drive("run", *self.opts, "--steps", "1")
        self.assertRegex(self.explain("preview", *args), r"busy.*status")
        current = ["--current", "--context-key", "pi_fixture"]
        self.assertRegex(self.explain("status", *current, "--run", "unknownrun000"), r"identity.*运行号")
        self.assertRegex(self.explain("status", "--current"), r"task current.*--context-key")
        self.assertFalse((self.home / "1").exists())
        self.drive("resume", *self.opts, "--run", first[0]["run"])
        self.assertRegex(self.explain("status", *current), r"--task .*--context-key")
        self.assert_disk(commit=True, finish=True, archive=True)

    def assert_disk(self, *, commit=False, finish=False, archive=False):
        self.assertEqual(self.command("git", "rev-list", "--count", "HEAD"), "2" if commit else "1")
        if commit:
            self.assertEqual(self.command("git", "show", "HEAD:result.txt"), "OK")
        self.assertEqual(self.command("git", "diff", "--cached", "--name-only"), "")
        sessions = list((self.root / ".specrune/sessions").glob("*.md"))
        self.assertEqual(len(sessions), int(finish))
        archived = list((self.task.parent / "archive").glob("*/" + self.task.name))
        self.assertEqual(len(archived), int(archive))
        self.assertEqual(self.task.exists(), not archive)
        folder = archived[0] if archive else self.task
        status = json.loads((folder / "task.json").read_text())["status"]
        self.assertEqual(status, "completed" if finish else "in_progress")
        return (folder / "review.md").read_text()

    def assert_done(self, reports, actions):
        reserved = [r for r in reports if r["reason"] == "reserved"]
        self.assertEqual([r["pending"] for r in reserved], actions)
        self.assertEqual(len({r["operation"] for r in reserved}), len(actions))
        self.assertEqual({r["run"] for r in reports}, {reports[0]["run"]})
        self.assertEqual(reports[-1]["next"], "done", reports[-1])
        status, = self.drive("status", "--run", reports[0]["run"])
        self.assertEqual((status["reason"], status["next"]), ("done", "done"))
        self.assertEqual((self.root / "result.txt").read_text(), "OK")
        return reserved

    def endpoint(self, *permissions):
        reports = self.drive("run", *self.limited, *permissions)
        self.assert_done(reports, REVIEW + [p[2:] for p in permissions])
        self.assert_disk(commit="--commit" in permissions, finish="--finish" in permissions)

    def test_review_only(self):
        self.endpoint()

    def test_commit_only(self):
        self.endpoint("--commit")

    def test_finish_only(self):
        self.endpoint("--finish")

    def test_next_binding_after_archive(self):
        first = self.drive("run", *self.opts)[0]["run"]

        def task(*args):
            return json.loads(self.command(CLI, "task", *args, "--context-key", "pi_fixture", "--json"))

        ref = task("create", "next", "--slug", "next", "--description", "Check result",
                   "--base-branch", "main", "--no-start")["taskRef"]
        (self.root / ref / "prd.md").write_text("# Confirm OK\n")
        task("set-decompose", ref, "Single file")
        for role in ("implement", "check"):
            task("add-context", ref, role, ".specrune/spec/backend/index.md", "Fixture")
        task("start", ref)
        args = ["node", ENTRY, "status", "--current", "--context-key", "pi_fixture"]
        current, = terminal(args, self.env, self.root)
        self.assertEqual(current, {"reason": "idle"})
        terminal([*args, "--run", first], self.env, self.root, ok=False)
        old, = self.drive("status", "--run", first)
        self.assertEqual((old["run"], old["reason"]), (first, "done"))

    def test_lost_confirmed_review_reply(self):
        # The guard advanced. Losing its reply must not hide the *next* independent review.
        fault_cli(self.home, self.env, "lost-reply-confirm")
        first = self.drive("run", *self.limited, ok=False)
        self.assertTrue((self.home / "once").exists())
        before = workflow_events(self.root, self.env)
        status, = self.drive("status")
        self.assertEqual((status["next"], status["round"], status["recovery"]), ("fix", 1, "resume"))
        self.assertEqual(workflow_events(self.root, self.env), before)
        rest = self.drive("resume", *self.limited, "--run", status["run"])
        self.assert_done(first + rest, REVIEW)
        events = workflow_events(self.root, self.env)
        self.assertEqual([(e["round"], e["verdict"]) for e in events if e["kind"] == "review"],
                         [(1, "red"), (2, "green")])
        self.assertEqual([e["operation"] for e in events if e["kind"] == "end"],
                         [e["operation"] for e in events if e["kind"] == "begin"])

    def test_lost_paused_review_reply(self):
        # Retry in the next turn without treating an unapplied review as a verdict.
        fault_cli(self.home, self.env, "lost-reply-pause")
        (self.home / "retry-review").touch()
        # This fixture already passes verification. The first valid review has no prior findings.
        reviewer = json.dumps({"verdict": "green", "findings": [], "verified": {}})
        change = json.dumps({"writes": [{"path": "result.txt", "text": "OK"}]})
        (self.home / "answers").write_text(json.dumps([change, "invalid", reviewer]))
        self.drive("run", *self.limited, ok=False)
        self.assertTrue((self.home / "once").exists())
        status, = self.drive("status")
        self.assertEqual((status["next"], status["recovery"]), ("review", "resume"))
        self.assertFalse((self.task / "review.md").exists())
        rest = self.drive("resume", *self.limited, "--run", status["run"])
        self.assertEqual(rest[-1]["next"], "done")
        events = workflow_events(self.root, self.env)
        self.assertEqual([e["outcome"] for e in events if e["kind"] == "end"],
                         ["succeeded", "failed", "succeeded"])
        self.assertEqual([(e["round"], e["verdict"]) for e in events if e["kind"] == "review"], [(1, "green")])

    def test_lost_final_review_reply(self):
        # There is no resume at the authorized endpoint. Only a confirmed done can substantiate the result.
        fault_cli(self.home, self.env, "lost-reply-confirm")
        change = json.dumps({"writes": [{"path": "result.txt", "text": "OK"}]})
        reviewer = json.dumps({"verdict": "green", "findings": [], "verified": {}})
        (self.home / "answers").write_text(json.dumps([change, reviewer]))
        self.drive("run", *self.limited, ok=False)
        self.assertTrue((self.home / "once").exists())
        events = workflow_events(self.root, self.env)
        status, = self.drive("status")
        self.assertEqual((status["reason"], status["completed"], status["verdict"]), ("done", "review", "green"))
        self.assertEqual(workflow_events(self.root, self.env), events)
        self.assertEqual([e["verdict"] for e in events if e["kind"] == "review"], ["green"])
        self.assertFalse((self.home / "2").exists())

    def test_round_limit(self):
        first = self.drive("run", *self.limited, "--rounds", "1", ok=False)
        run = first[-1]["run"]
        status, = self.drive("status")
        self.assertEqual((status["run"], status["reason"], status["next"], status["round"]),
                         (run, "active", "fix", 1))
        current, = terminal(["node", ENTRY, "status", "--current", "--context-key", "pi_fixture"],
                            self.env, self.root)
        self.assertEqual(current["run"], run)
        resume = ["--run", run, *self.limited, "--rounds", "2"]
        self.drive("resume", *resume, "--commit", ok=False)
        self.assertEqual(self.drive("status"), [status])
        self.assertEqual((self.root / "result.txt").read_text(), "NO")
        self.assertFalse((self.home / "2").exists())
        self.assertIn("Verdict: red", self.assert_disk())
        rest = self.drive("resume", *resume)
        self.assert_done(first + rest, REVIEW)
        self.assertIn("Verdict: green", self.assert_disk())

    def criteria(self, *items, evidence=None):
        lines = ["# Goal", "Write OK to result.txt.", "", "## Acceptance Criteria", ""]
        (self.task / "prd.md").write_text("\n".join(lines + ["- [ ] " + item for item in items]) + "\n")
        if evidence is not None:
            green = json.loads(RESPONSES[-1])
            green["acceptance"] = evidence
            (self.home / "answers").write_text(json.dumps(RESPONSES[:-1] + [json.dumps(green)]))

    def reject_green(self):
        self.drive("run", *self.opts, ok=False)
        self.assertEqual((self.home / "3").read_text(), "review")
        self.assertEqual(self.command("node", "check.mjs"), "")
        self.assertNotIn("Verdict: green", self.assert_disk())

    def test_missing_evidence(self):
        self.criteria("Write OK to result.txt.", "Provide a separate user guide.")
        self.reject_green()

    def test_invented_line(self):
        self.criteria("Write OK to result.txt.", evidence={"AC1": "result.txt:42 Output is OK"})
        self.reject_green()

    def test_native(self):
        self.criteria("Write OK to result.txt.", evidence={"AC1": "result.txt:1 Output is OK"})
        self.full_run(REVIEW, ["2.1", "2.2", "2.3", "2.2", "3.3", "3.4"])

    def test_tdd(self):
        self.command(CLI, "workflow", "--template", "tdd", "--force")
        self.opts.extend(["--test-file", "test.txt"])
        (self.home / "tdd").touch()
        test = json.dumps({"writes": [{"path": "test.txt", "text": "OK"}]})
        (self.home / "answers").write_text(json.dumps([test] + RESPONSES))
        (self.root / "check.mjs").write_text(
            'import fs from "node:fs"; const expected = fs.readFileSync("test.txt","utf8");'
            'const actual = fs.existsSync("result.txt") ? fs.readFileSync("result.txt","utf8") : "NO";'
            'if (actual !== expected) {console.error("TestResult expected "+expected+", got "+actual); process.exit(1)}')
        self.full_run(["test"] + REVIEW, ["2.1", "2.2", "2.4", "2.5", "2.4", "3.2", "3.3"])
        self.assertEqual(self.command("git", "show", "HEAD:test.txt"), "OK")

    def full_run(self, actions, steps):
        reports = self.drive("run", *self.opts)
        reserved = self.assert_done(reports, actions + ["commit", "finish", "archive"])
        ledger = self.assert_disk(commit=True, finish=True, archive=True)
        events = workflow_events(self.root, self.env)

        def select(kind):
            return [e for e in events if e["kind"] == kind]

        binding, = select("bind")
        self.assertEqual([e["kind"] for e in events if e["source"] == "cli"], ["bind", "finish", "archive"])
        # Archive closes the generation. Its CLI event is the only receipt for that action.
        self.assertEqual(len(steps), len(reserved) - 1)
        expected = [(r["operation"], step) for r, step in zip(reserved[:-1], steps)]
        for kind in ("begin", "end"):
            self.assertEqual([(e["operation"], e["step"]) for e in select(kind)], expected)
        for begin, end in zip(select("begin"), select("end")):
            self.assertEqual((end["beginSeq"], end["outcome"]), (begin["seq"], "succeeded"))
            for event in (begin, end):
                self.assertEqual((event["taskRef"], event["generation"], event["session"]),
                                 (self.ref, binding["generation"], binding["session"]))
        reviews = [r["operation"] for r in reserved if r["pending"] == "review"]
        self.assertEqual(re.findall(r"^Operation: (.+)$", ledger, re.MULTILINE), reviews)
        self.assertEqual(re.findall(r"^Verdict: (.+)$", ledger, re.MULTILINE), ["red", "green"])
        self.assertEqual([(e["operation"], e["round"], e["verdict"]) for e in select("review")],
                         [(reviews[0], 1, "red"), (reviews[1], 2, "green")])


if __name__ == "__main__":
    unittest.main(verbosity=2)
