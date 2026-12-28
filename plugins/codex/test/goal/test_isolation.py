"""Offline races and process interruption tests for the native Codex coordinator."""

import json
import os
import shlex
import shutil
import signal
import subprocess
import tempfile
import threading
import time
import unittest
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from pathlib import Path

# Match the installer when tests run via an x64 Python under Rosetta.
TARGET = subprocess.check_output(
    ["node", "-p", 'process.platform + "-" + process.arch'], text=True
).strip()
PACKAGE = Path(__file__).resolve().parents[2]
NATIVE = PACKAGE / "native" / TARGET
GUARD = Path(os.environ.get("SPECRUNE_GOAL_BIN") or NATIVE / "specrune-goal").resolve()
BINARY = os.environ.get("SPECRUNE_TEST_BIN") or shutil.which("specrune")
TASKS = ".specrune/tasks"
REF = TASKS + "/01-01-item"
OTHER = TASKS + "/01-02-item"
LOCAL = "fixture"


def snapshot(root):
    return {
        p.relative_to(root).as_posix(): p.read_bytes()
        for p in root.rglob("*")
        if p.is_file()
    }


@unittest.skipUnless(os.name == "posix", "The coordinator requires POSIX file locking")
class IsolationTests(unittest.TestCase):
    def setUp(self):
        self.assertTrue(
            BINARY, "Set SPECRUNE_TEST_BIN to an installed SpecRune executable"
        )
        self.assertTrue(GUARD.is_file(), GUARD)
        self.assertTrue(os.access(GUARD, os.X_OK), GUARD)
        temp = tempfile.TemporaryDirectory(prefix="sr-codex-goal-")
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.repo = self.root / "项目 (isolated)"
        self.repo.mkdir()
        home = self.root / "home"
        home.mkdir()
        self.environment = dict(
            PATH=os.environ["PATH"],
            HOME=str(home),
            USERPROFILE=str(home),
            CFFIXED_USER_HOME=str(home),
            TMPDIR=str(home),
            CODEX_HOME=str(home / ".codex"),
            GIT_CONFIG_GLOBAL="/dev/null",
            GIT_CONFIG_NOSYSTEM="1",
            GIT_ALLOW_PROTOCOL="file",
            GIT_TERMINAL_PROMPT="0",
            SPECRUNE_NO_UPDATE="1",
            HTTPS_PROXY="http://127.0.0.1:1",
            HTTP_PROXY="http://127.0.0.1:1",
            npm_config_offline="true",
        )
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "Local Fixture")
        self.git("config", "user.email", "fixture@example.invalid")
        self.git("config", "core.hooksPath", "/dev/null")
        self.command(
            BINARY, "init", "--tracker", "local", "--developer", "fixture", "--json"
        )
        self.git("add", ".specrune")
        self.git("commit", "-qm", "Initialize disposable project")
        self.git("switch", "-qc", "feature/items")
        self.sessions = self.repo / ".specrune/.runtime/sessions"
        self.receipts = self.repo / ".specrune/.runtime/codex-goal"
        self.sessions.mkdir(parents=True, exist_ok=True)
        self.task(REF, "first")
        self.task(OTHER, "other")
        self.bind(LOCAL, REF)
        self.git("add", TASKS)
        self.git("commit", "-qm", "Prepare reviewed items")
        self.before = self.worktrees()

    def worktrees(self):
        return [
            line
            for line in self.git("worktree", "list", "--porcelain").splitlines()
            if line.startswith("worktree ")
        ]

    def task(self, ref, name):
        folder = self.repo / ref
        folder.mkdir()
        fields = dict(
            id=name,
            name=name,
            title=name,
            status="in_progress",
            createdAt="2026-01-01",
            branch="feature/items",
            base_branch="main",
            children=[],
            meta={},
        )
        (folder / "task.json").write_text(json.dumps(fields))
        (folder / "prd.md").write_text("# Goal\nVerify " + name + "\n")
        (folder / "review.md").write_text("Review complete.\nVerdict: green\n")

    def bind(self, thread, ref):
        (self.sessions / f"codex_{thread}.json").write_text(
            json.dumps(dict(platform="codex", current_task=ref))
        )

    def command(self, *args):
        return subprocess.run(
            args,
            cwd=self.repo,
            env=self.environment,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            check=True,
            timeout=30,
            text=True,
        ).stdout.strip()

    def git(self, *args):
        return self.command("git", *args)

    def invocation(self, action, thread=LOCAL, ref=REF, binary=BINARY):
        return dict(
            args=[str(GUARD), action, "--ref", ref],
            cwd=self.repo,
            env=dict(
                self.environment, CODEX_THREAD_ID=thread, SPECRUNE_BIN=str(binary)
            ),
            stdin=subprocess.DEVNULL,
            text=True,
        )

    def guard(self, action, thread=LOCAL, ref=REF, binary=BINARY):
        return subprocess.run(
            **self.invocation(action, thread, ref, binary),
            capture_output=True,
            timeout=180,
        )

    def expect(self, result, phase):
        self.assertEqual(result.returncode, 0, result)
        self.assertEqual(json.loads(result.stdout)["phase"], phase, result)

    def shared_inspect(self, command="inspect"):
        request = dict(
            id=1,
            method="goal.guard",
            params=dict(
                repoRoot=str(self.repo),
                contextKey="codex_" + LOCAL,
                taskRef=REF,
                command=command,
            ),
        )
        payload = json.dumps(request).encode()
        out = subprocess.run(
            [BINARY, "hook-serve"],
            cwd=self.repo,
            env=self.environment,
            input=f"Content-Length: {len(payload)}\r\n\r\n".encode() + payload,
            capture_output=True,
            check=True,
            timeout=10,
        ).stdout
        return json.loads(out.split(b"\r\n\r\n", 1)[1])["decision"]

    def test_failed_first_pin_does_not_block_preview(self):
        (self.repo / REF / "review.md").unlink()
        before = self.shared_inspect("preview")
        self.assertEqual(before["reason"], "consent")
        self.assertNotEqual(self.guard("pin", thread="unbound").returncode, 0)
        self.assertFalse(self.receipts.exists())
        self.assertEqual(self.shared_inspect("preview"), before)
        self.expect(self.guard("pin"), "running")
        self.assertEqual(self.shared_inspect("preview")["reason"], "legacy")

    def test_preexisting_empty_journal_stays_reserved_on_failure(self):
        self.receipts.mkdir()
        original = self.receipts.stat()
        self.assertNotEqual(self.guard("pin", thread="unbound").returncode, 0)
        self.assertTrue(os.path.samestat(original, self.receipts.stat()))
        self.assertEqual(self.shared_inspect("preview")["reason"], "legacy")

    def test_shared_claim_during_first_pin(self):
        wrapper = self.pause_cli("task doc")
        with self.paused(self.guard, "pin", binary=wrapper) as operation:
            self.assertFalse(self.receipts.exists())
            self.shared_inspect()
            record = self.receipts.parent / "goal-v1.json"
            before = record.read_bytes()
        result = operation.result()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("shared Goal", json.loads(result.stdout)["reason"])
        self.assertFalse(self.receipts.exists())
        self.assertEqual(record.read_bytes(), before)

    def test_native_claim_during_first_pin(self):
        self.bind("other", REF)
        wrapper = self.pause_cli("task doc")
        with self.paused(self.guard, "pin", binary=wrapper) as operation:
            self.assertFalse(self.receipts.exists())
            self.expect(self.guard("pin", thread="other"), "running")
            before = snapshot(self.receipts)
        result = operation.result()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("already guarded", json.loads(result.stdout)["reason"])
        self.assertEqual(snapshot(self.receipts), before)

    def test_rebind_during_first_pin_does_not_publish(self):
        wrapper = self.pause_cli("task doc")
        with self.paused(self.guard, "pin", binary=wrapper) as operation:
            self.bind(LOCAL, OTHER)
        self.assertNotEqual(operation.result().returncode, 0)
        self.assertFalse(self.receipts.exists())
        self.expect(self.guard("pin", ref=OTHER), "running")

    def test_replaced_legacy_pointer_during_first_pin(self):
        # Without a binding ID, even a byte-for-byte copy is a new binding.
        pointer = self.sessions / f"codex_{LOCAL}.json"
        wrapper = self.pause_cli("task doc")
        with self.paused(self.guard, "pin", binary=wrapper) as operation:
            moved = pointer.rename(self.root / "old-pointer")
            pointer.write_bytes(moved.read_bytes())
        self.assertNotEqual(operation.result().returncode, 0)
        self.assertFalse(self.receipts.exists())

    def test_branch_change_during_first_pin(self):
        wrapper = self.pause_cli("task doc")
        with self.paused(self.guard, "pin", binary=wrapper) as operation:
            self.git("switch", "-qc", "different-branch")
        self.assertNotEqual(operation.result().returncode, 0)
        self.assertFalse(self.receipts.exists())

    def check_first_pin_input_change(self, name):
        (self.repo / REF / "review.md").unlink()
        path = self.repo / ".specrune" / name
        original = path.read_bytes()
        wrapper = self.pause_cli("task doc")
        with self.paused(self.guard, "pin", binary=wrapper) as operation:
            path.write_bytes(original + b"\n# changed during inspection\n")
        result = operation.result()
        self.assertNotEqual(result.returncode, 0, result)
        self.assertIn("changed during pin", json.loads(result.stdout)["reason"])
        self.assertFalse(self.receipts.exists())
        # Shared preview requires an exact workflow template.
        path.write_bytes(original)
        self.assertEqual(self.shared_inspect("preview")["reason"], "consent")
        self.expect(self.guard("pin", binary=wrapper), "running")
        self.expect(self.guard("status", binary=wrapper), "running")

    def test_workflow_change_during_first_pin(self):
        self.check_first_pin_input_change("workflow.md")

    def test_config_change_during_first_pin(self):
        self.check_first_pin_input_change("config.yaml")

    def test_killed_first_pin_leaves_preview_usable(self):
        (self.repo / REF / "review.md").unlink()
        wrapper = self.pause_cli("task doc")
        with subprocess.Popen(
            **self.invocation("pin", binary=wrapper), start_new_session=True,
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        ) as process:
            try:
                self.wait_for((self.root / "ready").exists, "pin inspection")
                self.assertIsNone(process.poll())
                self.assertEqual(os.getsid(process.pid), process.pid)
                self.assertEqual(os.getpgid(process.pid), process.pid)
                os.killpg(process.pid, signal.SIGKILL)
                self.assertEqual(process.wait(timeout=10), -signal.SIGKILL)
            finally:
                (self.root / "release").touch()
        self.assertFalse(self.receipts.exists())
        self.assertEqual(self.shared_inspect("preview")["reason"], "consent")

    def test_concurrent_pins_own_one_journal(self):
        with ThreadPoolExecutor(max_workers=2) as pool:
            shared = pool.submit(self.shared_inspect)
            native = pool.submit(self.guard, "pin")
        decision = shared.result()
        result = native.result()
        record = self.receipts.parent / "goal-v1.json"
        self.assertNotEqual(self.receipts.exists(), record.exists())
        if self.receipts.exists():
            self.expect(result, "running")
            self.assertIn(decision["reason"], ("legacy", "busy"))
            self.assertEqual(self.shared_inspect()["reason"], "legacy")
        else:
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("shared Goal", json.loads(result.stdout)["reason"])

    def test_pin_excludes_shared_guard(self):
        # The real CLI creates a seed even if this deliberately incomplete
        # fixture cannot authorize. Never interpret or erase that record.
        record = self.receipts.parent / "goal-v1.json"
        self.assertFalse(self.shared_inspect()["allow"])
        before = record.read_bytes()
        denied = self.guard("pin")
        self.assertNotEqual(denied.returncode, 0)
        self.assertIn("shared Goal", json.loads(denied.stdout)["reason"])
        self.assertFalse(self.receipts.exists())
        self.assertEqual(record.read_bytes(), before)

    def inject(self, shell, action="finish"):
        # Resolve all injection targets against the original repo. The coordinator may
        # execute a scratch CLI in a different cwd, which must stay independent.
        wrapper = self.root / f"change at {action}"
        marker = self.root / "injected"
        wrapper.write_text(
            "#!/bin/sh\nset -eu\n"
            f'if [ "$1" = task ] && [ "$2" = {action} ]; then\n'
            + shell
            + "\n"
            + "  pwd >> "
            + shlex.quote(str(marker))
            + "\n"
            + "fi\nexec "
            + shlex.quote(str(BINARY))
            + ' "$@"\n'
        )
        wrapper.chmod(0o755)
        self.expect(self.guard("pin", binary=wrapper), "running")
        if action == "archive":
            self.expect(self.guard("finish", binary=wrapper), "finished")
            self.git("add", REF)
            self.git("commit", "-qm", "Record the original completed task")
        head = self.git("rev-parse", "HEAD")
        result = self.guard(action, binary=wrapper)
        self.assertTrue(marker.exists(), result)
        self.assertEqual(len(marker.read_text().splitlines()), 1)
        self.assertNotEqual(result.returncode, 0, result)
        self.assertFalse(json.loads(result.stdout)["ok"])
        self.assertEqual(self.worktrees(), self.before)
        self.assertEqual(self.git("rev-parse", "HEAD"), head)
        self.assertFalse(self.git("diff", "--cached", "--name-only"))

    def lifecycle_snapshot(self):
        return (
            snapshot(self.repo / TASKS),
            snapshot(self.sessions),
            snapshot(self.receipts),
        )

    def test_case_alias_cannot_pin_another_sessions_task(self):
        alias = REF.replace("item", "ITEM")
        if not (self.repo / alias).exists() or not (self.repo / alias).samefile(
            self.repo / REF
        ):
            self.skipTest("Requires a case-insensitive volume")
        self.bind("second", alias)
        self.expect(self.guard("pin"), "running")
        before = self.lifecycle_snapshot()
        result = self.guard("pin", thread="second", ref=alias)
        self.assertNotEqual(result.returncode, 0, result)
        self.assertIn("already guarded", result.stdout)
        self.assertEqual(self.lifecycle_snapshot(), before)

    def test_released_pin_cannot_authorize_lifecycle_writes(self):
        self.expect(self.guard("pin"), "running")
        self.expect(self.guard("release"), "released")
        before = self.lifecycle_snapshot()
        head = self.git("rev-parse", "HEAD")
        for action in ("finish", "archive", "recover"):
            with self.subTest(action=action):
                result = self.guard(action)
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse(json.loads(result.stdout)["ok"])
                self.assertEqual(
                    self.lifecycle_snapshot(),
                    before,
                )
                self.assertEqual(self.git("rev-parse", "HEAD"), head)
        self.assertEqual(self.worktrees(), self.before)

    def test_finish_checks_scope_before_writing(self):
        self.expect(self.guard("pin"), "running")
        prd = self.repo / REF / "prd.md"
        original = prd.read_bytes()
        disabled = self.repo / ".specrune-disabled"
        for change in ("request", "disabled", "branch"):
            with self.subTest(change=change):
                if change == "request":
                    prd.write_bytes(original + b"Different acceptance criteria.\n")
                elif change == "disabled":
                    disabled.touch()
                else:
                    self.git("switch", "-qc", "other")
                before = self.lifecycle_snapshot()
                result = self.guard("finish")
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse(json.loads(result.stdout)["ok"])
                self.assertEqual(
                    self.lifecycle_snapshot(),
                    before,
                )
                prd.write_bytes(original)
                disabled.unlink(missing_ok=True)
                if change == "branch":
                    self.git("switch", "-q", "feature/items")
        self.expect(self.guard("finish"), "finished")
        self.assertEqual(self.worktrees(), self.before)

    def test_archive_preserves_unrelated_staged_and_unstaged_edits(self):
        head = self.committed_task()
        other = self.repo / "user file.txt"
        other.write_text("staged text\n")
        self.git("add", "--", other.name)
        other.write_text("uncommitted text\n")
        cached = self.git("diff", "--cached", "--", other.name)
        working = self.git("diff", "--", other.name)
        self.assertTrue(cached and working)
        self.expect(self.guard("archive"), "archived")
        self.assertEqual(self.git("rev-parse", "HEAD^"), head)
        self.assertEqual(self.git("diff", head, "HEAD", "--", other.name), "")
        self.assertEqual(self.git("diff", "--cached", "--", other.name), cached)
        self.assertEqual(self.git("diff", "--", other.name), working)
        self.assertEqual(self.worktrees(), self.before)

    def test_new_candidate_invalidates_old_verdict(self):
        self.expect(self.guard("pin"), "running")
        ledger = self.repo / REF / "review.md"
        prior = ledger.read_text()
        for result in ("red", "green"):
            ledger.write_text(prior + "\n## Round 2\nCandidate: " + result + "\n")
            before = snapshot(self.repo / REF)
            self.assertNotEqual(self.guard("finish").returncode, 0)
            self.assertEqual(snapshot(self.repo / REF), before)

    def test_inline_example_cannot_hide_a_newer_candidate(self):
        self.expect(self.guard("pin"), "running")
        ledger = self.repo / REF / "review.md"
        ledger.write_text(
            ledger.read_text()
            + "\nEvidence: Markdown opening delimiter `<!--`.\n\nCandidate: red\n"
            + "\nEvidence: closing delimiter `-->`.\n"
        )
        before = self.lifecycle_snapshot()
        result = self.guard("finish")
        self.assertNotEqual(result.returncode, 0, result)
        self.assertIn("Verdict: green", result.stdout)
        self.assertEqual(self.lifecycle_snapshot(), before)
        self.assertEqual(self.worktrees(), self.before)

    def test_respect_manual_commit_policy(self):
        config = self.repo / ".specrune/config.yaml"
        config.write_text(config.read_text() + "\nsession_auto_commit: false\n")
        self.expect(self.guard("pin"), "running")
        self.expect(self.guard("finish"), "finished")
        self.git("add", REF)
        self.git("commit", "-qm", "Record completion")
        head = self.git("rev-parse", "HEAD")
        before = snapshot(self.repo / REF)
        result = self.guard("archive")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("session_auto_commit", result.stdout)
        self.assertEqual(snapshot(self.repo / REF), before)
        self.assertEqual(self.git("rev-parse", "HEAD"), head)
        self.expect(self.guard("status"), "finished")

    def test_recover_original_state_after_staging_failure(self):
        wrapper = self.root / "refuse-transition"
        wrapper.write_text(
            '#!/bin/sh\nif [ "$2" = finish ]; then exit 71; fi\nexec '
            + shlex.quote(str(BINARY))
            + ' "$@"\n'
        )
        wrapper.chmod(0o755)
        self.expect(self.guard("pin", binary=wrapper), "running")
        before = snapshot(self.repo / REF)
        self.assertNotEqual(self.guard("finish", binary=wrapper).returncode, 0)
        self.assertNotEqual(self.guard("finish", binary=wrapper).returncode, 0)
        path = self.repo / REF / "task.json"
        path.write_bytes(before["task.json"] + b"\n")
        self.assertNotEqual(self.guard("recover", binary=wrapper).returncode, 0)
        path.write_bytes(before["task.json"])
        self.expect(self.guard("recover", binary=wrapper), "running")
        self.expect(self.guard("release", binary=wrapper), "released")
        self.assertEqual(snapshot(self.repo / REF), before)

    def test_replacement_at_archive(self):
        self.replace_directory("archive")

    def test_replacement_at_finish(self):
        self.replace_directory("finish")

    def replace_directory(self, action):
        # G05: swap only after the coordinator launches the mutating CLI.
        folder = self.repo / REF
        old = self.root / "old"
        new = self.root / "new"
        shutil.copytree(folder, new)
        path = new / "task.json"
        fields = json.loads(path.read_text())
        fields.update(createdAt="2026-01-03", title="Replacement")
        path.write_text(json.dumps(fields))
        original, replacement = snapshot(folder), snapshot(new)
        self.assertNotEqual(original, replacement)
        self.inject(
            shlex.join(["mv", str(folder), str(old)])
            + "\n"
            + shlex.join(["mv", str(new), str(folder)]),
            action,
        )
        self.assertEqual(snapshot(folder), replacement)
        if action == "finish":
            self.assertEqual(snapshot(old), original)
        else:
            self.assertEqual(
                json.loads((old / "task.json").read_text())["status"], "completed"
            )
            self.assertFalse(
                list((self.repo / TASKS / "archive").glob("*/" + folder.name))
            )
            self.assertEqual(
                json.loads((self.sessions / f"codex_{LOCAL}.json").read_text())[
                    "current_task"
                ],
                REF,
            )

    def test_same_directory_new_metadata_after_last_check(self):
        folder = self.repo / REF
        fields = json.loads((folder / "task.json").read_text())
        fields.update(createdAt="2026-01-03", description="Reused task directory")
        new = self.root / "metadata"
        new.write_text(json.dumps(fields))
        expected = snapshot(folder)
        expected["task.json"] = new.read_bytes()
        self.inject(shlex.join(["cp", str(new), str(folder / "task.json")]))
        self.assertEqual(snapshot(folder), expected)

    def test_rebound_thread_after_last_check(self):
        # M09: change only the source session immediately before invoking the CLI.
        before = snapshot(self.repo / TASKS)
        pointer = self.sessions / f"codex_{LOCAL}.json"
        other = self.root / "changed"
        other.write_text(json.dumps(dict(platform="codex", current_task=OTHER)))
        self.inject(shlex.join(["cp", str(other), str(pointer)]))
        self.assertEqual(pointer.read_bytes(), other.read_bytes())
        self.assertEqual(snapshot(self.repo / TASKS), before)

    def committed_task(self):
        self.expect(self.guard("pin"), "running")
        self.expect(self.guard("finish"), "finished")
        self.git("add", REF)
        self.git("commit", "-qm", "Record completion evidence")
        return self.git("rev-parse", "HEAD")

    def test_other_session_binding_prevents_archive(self):
        head = self.committed_task()
        slug = Path(REF).name
        alias = self.sessions.parent / "alias"
        alias.symlink_to(self.repo / REF, target_is_directory=True)
        for target in (
            REF,
            slug,
            "./" + slug,
            "tasks/" + slug,
            "./tasks/" + slug,
            REF.replace("/", "\\"),
            " ././" + REF + " ",
            str(self.repo / REF),
            str(alias),
        ):
            with self.subTest(target=target):
                self.bind("reader", target)
                before = snapshot(self.repo / TASKS), snapshot(self.sessions)
                result = self.guard("archive")
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("another session", result.stdout)
                self.assertEqual(self.git("rev-parse", "HEAD"), head)
                self.assertEqual(
                    (snapshot(self.repo / TASKS), snapshot(self.sessions)), before
                )
                self.assertEqual(self.worktrees(), self.before)
        self.expect(self.guard("status"), "finished")

    def interrupt_archive_before_commit(self):
        other = ("second", OTHER)
        self.bind(*other)
        self.expect(self.guard("pin", *other), "running")
        self.expect(self.guard("finish", *other), "finished")
        self.git("add", OTHER)
        head = self.committed_task()
        self.git("config", "core.hooksPath", ".git/hooks")
        hook = self.repo / ".git/hooks/pre-commit"
        hook.write_text("#!/bin/sh\necho attempted >> .git/rejections\nexit 1\n")
        hook.chmod(0o755)
        self.assertNotEqual(self.guard("archive").returncode, 0)
        self.assertFalse((self.repo / REF).exists())
        data = next(
            d
            for path in self.receipts.glob("*.json")
            if (d := json.loads(path.read_bytes()))["taskRef"] == REF
        )
        self.assertEqual(data["phase"], "uncertain")
        self.assertEqual(data["interrupted"], "archiving")
        self.assertTrue((self.repo / data["archivedRef"] / "task.json").is_file())
        hook.unlink()
        return head, data["archivedRef"], other

    def test_rejected_archive_commit_cannot_be_replayed(self):
        head, _, other = self.interrupt_archive_before_commit()
        before = snapshot(self.repo / TASKS), self.git("status", "--porcelain")
        # B has valid evidence and the rejecting hook is gone. It still cannot
        # take the next commit position while A's move is unresolved.
        blocked = self.guard("archive", *other)
        self.assertNotEqual(blocked.returncode, 0)
        self.assertIn("another archive requires recovery", blocked.stdout)
        self.expect(self.guard("status", *other), "finished")
        for action in ("recover", "archive"):
            self.assertNotEqual(self.guard(action).returncode, 0)
            self.assertEqual(self.git("rev-parse", "HEAD"), head)
            self.assertEqual(
                (snapshot(self.repo / TASKS), self.git("status", "--porcelain")), before
            )
        self.assertEqual((self.repo / ".git/rejections").read_text(), "attempted\n")

    def commit_move(self, dest):
        # Simulate the operator committing precisely the pending move. Neither
        # recover nor a repeated archive call is allowed to do this for them.
        self.git("add", "-A", "--", REF, dest)
        self.git("commit", "--only", "-qm", "Record pending archive", "--", REF, dest)
        return self.git("rev-parse", "HEAD")

    def test_unrelated_commit_before_manual_archive_blocks_recovery(self):
        head, dest, other = self.interrupt_archive_before_commit()
        (self.repo / "unrelated.txt").write_text("Independent change\n")
        self.git("add", "unrelated.txt")
        self.git("commit", "--only", "-qm", "Independent change", "--", "unrelated.txt")
        self.assertEqual(self.git("rev-parse", "HEAD^"), head)
        self.assertEqual(self.git("diff", "--name-only", head, "HEAD"), "unrelated.txt")
        final = self.commit_move(dest)
        self.assertEqual(
            self.git("rev-parse", f"{final}:{dest}"),
            self.git("rev-parse", f"{head}:{REF}"),
        )
        self.assertEqual(self.git("status", "--porcelain"), "")
        before = (
            snapshot(self.repo / TASKS),
            snapshot(self.sessions),
            snapshot(self.receipts),
        )
        result = self.guard("recover")
        self.assertNotEqual(result.returncode, 0, result)
        self.assertIn("archive diff includes unexpected paths", result.stdout)
        self.assertNotEqual(self.guard("archive", *other).returncode, 0)
        self.assertEqual(self.git("rev-parse", "HEAD"), final)
        self.assertEqual(self.git("status", "--porcelain"), "")
        self.assertEqual(
            (
                snapshot(self.repo / TASKS),
                snapshot(self.sessions),
                snapshot(self.receipts),
            ),
            before,
        )
        self.assertEqual(self.worktrees(), self.before)

    def test_manual_archive_then_recovery_unblocks_second_task(self):
        head, dest, other = self.interrupt_archive_before_commit()
        recorded = self.commit_move(dest)
        self.assertEqual(self.git("rev-parse", "HEAD^"), head)
        self.assertNotEqual(self.guard("archive", *other).returncode, 0)
        result = self.guard("recover")
        self.expect(result, "archived")
        self.assertEqual(json.loads(result.stdout)["commit"], recorded)
        self.assertEqual(self.git("rev-parse", "HEAD"), recorded)
        self.expect(self.guard("archive", *other), "archived")
        self.assertEqual(self.git("rev-parse", "HEAD^"), recorded)
        self.assertEqual(self.git("rev-list", "--count", f"{head}..HEAD"), "2")
        self.assertEqual(self.git("status", "--porcelain"), "")
        self.assertEqual(self.worktrees(), self.before)

    def barrier(self):
        # Both markers are private to this TemporaryDirectory. No PID comes
        # from a hook or a file. The child has its own bounded wait on failure.
        return f"""
        dir={shlex.quote(str(self.root))}
        pwd -P >> "$dir/visits"
        touch "$dir/ready"
        n=0
        while [ ! -f "$dir/release" ]; do
            n=$((n + 1))
            [ "$n" -lt 600 ] || exit 70
            sleep 0.05
        done
        """

    def wait_for(self, predicate, description):
        deadline = time.monotonic() + 30
        while not predicate():
            if time.monotonic() > deadline:
                self.fail(f"Timeout waiting for {description}")
            time.sleep(0.02)

    def lock_held(self, directory=None):
        import fcntl

        fd = os.open(directory or self.receipts, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                return True
            return False
        finally:
            os.close(fd)

    def installer(self, *args, binary=BINARY):
        return subprocess.run(
            ["node", PACKAGE / "bin/specrune-codex.mjs", *args],
            cwd=self.repo,
            env=dict(self.environment, SPECRUNE_BIN=str(binary)),
            stdin=subprocess.DEVNULL,
            capture_output=True,
            timeout=15,
            text=True,
        )

    def pause_cli(self, command):
        wrapper = self.root / "pause-cli"
        wrapper.write_text(
            "#!/bin/sh\nset -eu\n"
            + f'if [ "$1 ${{2:-}}" = "{command}" ]; then\n'
            + self.barrier()
            + "\nfi\nexec "
            + shlex.quote(str(BINARY))
            + ' "$@"\n'
        )
        wrapper.chmod(0o755)
        return wrapper

    @contextmanager
    def paused(self, run, *args, binary):
        ready = self.root / "ready"
        with ThreadPoolExecutor(1) as pool:
            future = pool.submit(run, *args, binary=binary)
            try:
                self.wait_for(lambda: ready.exists() or future.done(), "CLI barrier")
                if future.done():
                    self.fail(f"Process exited before barrier: {future.result()}")
                yield future
            finally:
                (self.root / "release").touch()

    def race_installer(self, action, *args):
        wrapper = self.pause_cli(
            "task current" if action == "pin" else "task " + action
        )
        if action != "pin":
            self.expect(self.guard("pin", binary=wrapper), "running")
        if action == "archive":
            self.expect(self.guard("finish", binary=wrapper), "finished")
            self.git("add", REF)
            self.git("commit", "-qm", "Record completion evidence")

        def assets():
            return [
                snapshot(self.repo / ".codex"),
                snapshot(self.repo / ".agents"),
                snapshot(self.repo / ".specrune/.state"),
                snapshot(Path(self.environment["CODEX_HOME"])),
            ]

        with self.paused(self.guard, action, binary=wrapper) as operation:
            self.assertTrue(self.lock_held(self.repo))
            if action == "pin":
                self.assertFalse(self.receipts.exists())
            else:
                self.assertTrue(self.lock_held())
            before = assets()
            result = self.installer(*args)
            self.assertEqual(result.returncode, 1, result)
            self.assertIn("Goal 工作树锁", result.stderr)
            self.assertTrue(assets() == before, "Installer changed protected assets")
        phase = {"pin": "running", "finish": "finished", "archive": "archived"}
        self.expect(operation.result(), phase[action])
        return wrapper

    def install_project(self):
        installed = self.installer("install", "--scope", "project")
        self.assertEqual(installed.returncode, 0, installed)
        hooks = self.repo / ".codex/hooks.json"
        self.assertIn("PreToolUse", json.loads(hooks.read_bytes())["hooks"])

    def test_installer_project_uninstall_while_pinning(self):
        self.install_project()
        self.race_installer("pin", "uninstall", "--scope", "project")

    def test_installer_plugin_upgrade_while_pinning(self):
        shim = (PACKAGE / "test/fake-codex.mjs").as_uri()
        codex = self.root / "codex"
        codex.write_text(
            self.command(
                "node",
                "--input-type=module",
                "-e",
                f'import {{shim}} from "{shim}"; process.stdout.write(shim)',
            )
        )
        codex.chmod(0o755)
        self.environment["PATH"] = (
            str(self.root) + os.pathsep + self.environment["PATH"]
        )
        old = self.root / "old-cli"
        old.symlink_to(BINARY)
        installed = self.installer("plugin", "install", binary=old)
        self.assertEqual(installed.returncode, 0, installed)

        # Changing the CLI path forces replacement of the managed plugin and cache.
        def check_cli(path):
            status = self.installer("plugin", "status", "--json")
            self.assertEqual(status.returncode, 0, status)
            hooks = Path(json.loads(status.stdout)["path"])
            (group,) = json.loads(hooks.read_bytes())["hooks"]["SessionStart"]
            expected = json.dumps(str(path), ensure_ascii=False) + " codex-hook"
            self.assertEqual(group["hooks"][0]["command"], expected)

        check_cli(old)
        wrapper = self.race_installer("pin", "plugin", "install")
        self.expect(self.guard("release", binary=wrapper), "released")
        upgraded = self.installer("plugin", "install")
        self.assertEqual(upgraded.returncode, 0, upgraded)
        check_cli(BINARY)

    def test_installer_project_install_during_finish(self):
        self.race_installer("finish", "install", "--scope", "project")

    def test_installer_project_install_during_archive(self):
        self.race_installer("archive", "install", "--scope", "project")
        self.install_project()

    def test_installer_blocks_first_pin_until_uninstall_completes(self):
        self.install_project()
        wrapper = self.pause_cli("skills remove")
        with self.paused(
            self.installer, "uninstall", "--scope", "project", binary=wrapper
        ) as operation:
            self.assertFalse(self.receipts.exists())
            result = self.guard("pin")
            self.assertEqual(result.returncode, 1, result)
            self.assertIn("worktree busy", json.loads(result.stdout)["reason"])
            self.assertEqual(snapshot(self.receipts), {})
        result = operation.result()
        self.assertEqual(result.returncode, 0, result)
        self.assertFalse((self.repo / ".codex/skills/specrune-goal").exists())

    def interrupt(self, action, phase, binary=BINARY, *, whole_stage=False):
        (receipt,) = self.receipts.glob("*.json")
        ready = self.root / "ready"
        self.assertFalse(ready.exists())
        log = self.root / "coordinator-output"
        with (
            log.open("w") as stream,
            subprocess.Popen(
                **self.invocation(action, binary=binary),
                start_new_session=whole_stage,
                stdout=stream,
                stderr=subprocess.STDOUT,
            ) as coordinator,
        ):
            try:
                self.wait_for(
                    lambda: ready.exists() or coordinator.poll() is not None,
                    f"{action} barrier",
                )
                self.assertTrue(ready.exists(), log.read_text())
                self.assertEqual(json.loads(receipt.read_bytes())["phase"], phase)
                self.assertTrue(self.lock_held())
                # The signal target always comes from this unreaped Popen
                # child. The group case requires its own private session.
                self.assertIsNone(coordinator.poll(), log.read_text())
                if whole_stage:
                    self.assertEqual(action, "finish")
                    self.assertEqual(os.getsid(coordinator.pid), coordinator.pid)
                    self.assertEqual(os.getpgid(coordinator.pid), coordinator.pid)
                    self.assertNotEqual(os.getpgrp(), coordinator.pid)
                    self.assertEqual(len(self.worktrees()), len(self.before) + 1)
                    self.assertIsNone(coordinator.poll())
                    os.killpg(coordinator.pid, signal.SIGKILL)
                else:
                    coordinator.kill()
                self.assertEqual(coordinator.wait(timeout=10), -signal.SIGKILL)
                if action == "finish" and not whole_stage:
                    self.assertTrue(
                        self.lock_held(), "CLI child lost the inherited worktree lock"
                    )
            finally:
                (self.root / "release").touch()
        if not whole_stage:
            self.wait_for((self.root / "done").exists, f"{action} child completion")
        self.wait_for(lambda: not self.lock_held(), "release of inherited lock")
        self.assertEqual(json.loads(receipt.read_bytes())["phase"], phase)
        return receipt

    def test_sigkill_after_real_archive_commit(self):
        head = self.committed_task()
        self.git("config", "core.hooksPath", ".git/hooks")
        hook = self.repo / ".git/hooks/post-commit"
        hook.write_text(
            "#!/bin/sh\nset -eu\n" + self.barrier() + '\ntouch "$dir/done"\n'
        )
        hook.chmod(0o755)
        receipt = self.interrupt("archive", "archiving")
        commit = self.git("rev-parse", "HEAD")
        self.assertNotEqual(commit, head)
        self.assertEqual(self.git("rev-parse", "HEAD^"), head)
        self.assertNotIn("commit", json.loads(receipt.read_bytes()))
        before = snapshot(self.repo / TASKS)
        self.assertNotEqual(self.guard("archive").returncode, 0)
        for _ in range(2):
            result = self.guard("recover")
            self.expect(result, "archived")
            self.assertEqual(json.loads(result.stdout)["commit"], commit)
        self.assertEqual(self.git("rev-parse", "HEAD"), commit)
        self.assertEqual(
            (self.root / "visits").read_text().splitlines(), [str(self.repo)]
        )
        self.assertEqual(snapshot(self.repo / TASKS), before)
        self.assertEqual(self.git("status", "--porcelain"), "")
        self.assertEqual(self.worktrees(), self.before)

    def pause_finish(self):
        wrapper = self.root / "pause-finish"
        cli = shlex.quote(str(BINARY))
        wrapper.write_text(
            '#!/bin/sh\nset -eu\nif [ "$1" = task ] && [ "$2" = finish ]; then\n'
            + self.barrier()
            + f'\n{cli} "$@" > "$dir/result" 2> "$dir/error"\n'
            + 'touch "$dir/done"\nexit 0\nfi\n'
            + f'exec {cli} "$@"\n'
        )
        wrapper.chmod(0o755)
        self.expect(self.guard("pin", binary=wrapper), "running")
        return wrapper

    def test_sigkill_while_isolated_finish_holds_lock(self):
        wrapper = self.pause_finish()
        before = snapshot(self.repo / TASKS), snapshot(self.sessions)
        head = self.git("rev-parse", "HEAD")
        self.interrupt("finish", "finishing", wrapper)
        self.assertTrue(json.loads((self.root / "result").read_bytes())["completed"])
        self.assertNotEqual(self.guard("finish", binary=wrapper).returncode, 0)
        self.expect(self.guard("recover", binary=wrapper), "running")
        self.assertEqual(self.git("rev-parse", "HEAD"), head)
        self.assertEqual((snapshot(self.repo / TASKS), snapshot(self.sessions)), before)
        (visit,) = (self.root / "visits").read_text().splitlines()
        work = Path(visit).resolve()
        self.assertEqual(work.parent.parent, self.root / "home")
        self.assertTrue(work.parent.name.startswith("specrune-goal-"))
        self.assertEqual(work.name, "work")
        self.assertFalse(
            os.path.lexists(work.parent), "staging directory survived SIGKILL"
        )
        self.assertEqual(self.worktrees(), self.before)
        self.expect(self.guard("release", binary=wrapper), "released")

    def test_sigkill_coordinator_and_stage_in_private_session(self):
        # A separate developer's worktree must survive any cleanup.
        sibling = self.root / "independent"
        self.git("worktree", "add", "--quiet", "--detach", str(sibling), "HEAD")
        note = sibling / "private-note"
        note.write_text("keep\n")
        self.before = self.worktrees()
        wrapper = self.pause_finish()
        before = snapshot(self.repo / TASKS), snapshot(self.sessions)
        head = self.git("rev-parse", "HEAD")
        self.interrupt("finish", "finishing", wrapper, whole_stage=True)
        self.assertFalse((self.root / "done").exists())
        self.assertNotEqual(self.guard("finish", binary=wrapper).returncode, 0)
        self.expect(self.guard("recover", binary=wrapper), "running")
        self.assertEqual(self.git("rev-parse", "HEAD"), head)
        self.assertEqual(self.git("status", "--porcelain"), "")
        self.assertEqual((snapshot(self.repo / TASKS), snapshot(self.sessions)), before)
        (visit,) = (self.root / "visits").read_text().splitlines()
        work = Path(visit).resolve()
        self.assertEqual(work.parent.parent, self.root / "home")
        self.assertTrue(work.parent.name.startswith("specrune-goal-"))
        self.assertEqual(work.name, "work")
        # An uncatchable signal to the whole private session may prevent
        # cleanup. Report that separately from recovery of the live project.
        extra = set(self.worktrees()) - set(self.before)
        self.assertTrue(extra <= {"worktree " + str(work)})
        print(
            f"whole-stage SIGKILL: extra Git worktrees={len(extra)}, "
            f"temporary directory exists={os.path.lexists(work.parent)}",
            flush=True,
        )
        # Only the fixture knows the process group has exited and owns the
        # exact directory reported by the barrier. Production recovery must
        # never prune an arbitrary path based on its name or a stale receipt.
        if extra:
            self.assertEqual(self.git("-C", str(work), "rev-parse", "HEAD"), head)
            self.assertEqual(snapshot(work / REF), snapshot(self.repo / REF))
            self.git("worktree", "remove", "--force", str(work))
            work.parent.rmdir()
        self.assertEqual(self.worktrees(), self.before)
        self.assertEqual(note.read_text(), "keep\n")
        self.assertEqual((snapshot(self.repo / TASKS), snapshot(self.sessions)), before)
        self.assertEqual(self.git("rev-parse", "HEAD"), head)
        self.expect(self.guard("release", binary=wrapper), "released")

    def test_reconcile_commit_after_receipt_loss(self):
        self.expect(self.guard("pin"), "running")
        self.expect(self.guard("finish"), "finished")
        self.git("add", REF)
        self.git("commit", "-qm", "Finish task")
        self.git("config", "core.hooksPath", ".git/hooks")
        hook = self.repo / ".git/hooks/post-commit"
        hook.write_text(
            "#!/bin/sh\ncp .specrune/.runtime/codex-goal/*.json .git/old-receipt\n"
        )
        hook.chmod(0o755)
        result = self.guard("archive")
        self.expect(result, "archived")
        head = self.git("rev-parse", "HEAD")
        original = json.loads(result.stdout)
        self.assertEqual(head, original["commit"])
        # Simulate interruption after the actual commit but before the final
        # receipt reaches disk. A second archive invocation must not write.
        stale = (self.repo / ".git/old-receipt").read_bytes()
        self.assertEqual(json.loads(stale)["phase"], "archiving")
        (receipt,) = (self.repo / ".specrune/.runtime/codex-goal").glob("*.json")
        receipt.write_bytes(stale)
        before = snapshot(self.repo / TASKS)
        self.assertNotEqual(self.guard("archive").returncode, 0)
        self.assertEqual(receipt.read_bytes(), stale)
        recovered = self.guard("recover")
        self.expect(recovered, "archived")
        self.assertEqual(json.loads(recovered.stdout), original)
        self.assertEqual(self.git("rev-parse", "HEAD"), head)
        self.assertEqual(snapshot(self.repo / TASKS), before)
        self.assertEqual(self.git("status", "--porcelain"), "")
        self.assertEqual(self.worktrees(), self.before)

    def test_24_tasks_in_six_concurrent_archive_lanes(self):
        jobs = [(f"worker-{i:02d}", f"{REF}-{i:02d}") for i in range(24)]
        control = snapshot(self.repo / REF)
        for thread, ref in jobs:
            self.task(ref, thread)
            self.bind(thread, ref)
        self.git("add", TASKS)
        self.git("commit", "-qm", "Prepare 24 tasks")

        def batch(action, phase, width):
            barrier = threading.Barrier(width, timeout=180)

            def call(job):
                barrier.wait()
                return self.guard(action, *job)

            with ThreadPoolExecutor(width) as pool:
                for result in pool.map(call, jobs):
                    self.expect(result, phase)

        batch("pin", "running", 24)
        batch("finish", "finished", 24)
        finished = {}
        for thread, ref in jobs:
            finished[ref] = snapshot(self.repo / ref)
            data = json.loads(finished[ref]["task.json"])
            self.assertEqual((data["id"], data["status"]), (thread, "completed"))
            self.assertTrue(data["completedAt"])
        self.git("add", *(ref for _, ref in jobs))
        self.git("commit", "-qm", "Commit all completion evidence")
        self.assertEqual(self.git("status", "--porcelain"), "")
        start = self.git("rev-parse", "HEAD")
        batch("archive", "archived", 6)
        expected = []
        for thread, ref in jobs:
            self.assertFalse((self.repo / ref).exists())
            pointer = self.sessions / f"codex_{thread}.json"
            if pointer.exists():
                self.assertFalse(json.loads(pointer.read_text()).get("current_task"))
            archives = list((self.repo / TASKS / "archive").glob("*/" + Path(ref).name))
            self.assertEqual(len(archives), 1)
            archive = archives[0]
            files = finished[ref]
            self.assertEqual(snapshot(archive), files)
            dest = archive.relative_to(self.repo)
            expected.append(
                frozenset(f"D\t{ref}/{path}" for path in files)
                | frozenset(f"A\t{dest}/{path}" for path in files)
            )
        actual = []
        for commit in self.git("rev-list", start + "..HEAD").splitlines():
            changes = self.git(
                "diff-tree",
                "--no-commit-id",
                "--no-renames",
                "--name-status",
                "-r",
                commit,
            )
            actual.append(frozenset(changes.splitlines()))
        self.assertCountEqual(actual, expected)
        self.assertEqual(snapshot(self.repo / REF), control)
        self.assertEqual(self.git("status", "--porcelain"), "")
        self.assertEqual(self.worktrees(), self.before)


if __name__ == "__main__":
    unittest.main(verbosity=2)
