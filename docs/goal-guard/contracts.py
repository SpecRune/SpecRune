"""Exercise the real CLI with isolated downstream Git trees and offline host replies."""
import json
import subprocess as sp
import tempfile
import unittest
from pathlib import Path

from hosts import fault_cli, fixture, offline
from workflow import ENTRY, GoalCase

MIXED = "交付 `result.txt`，可选 `notes.md`，`guide.md` 必须存在。"
ANNOTATION = "交付 result.txt、notes.md（可选）和guide.md。"
GROUP = "交付 result.txt，可选 notes.md，guide.md 和 extra.md 都必须存在。"
WRITES = [{"path": "result.txt", "text": "OK"}, {"path": "guide.md", "text": "Usage"},
          {"path": "extra.md", "text": "Example"}]
CITATIONS = ["result.txt:1 The output is OK", "guide.md:1 Usage explained", "extra.md:1 Example included"]
MAPPING = {"AC1": ["result.txt", "guide.md"]}
SCOPE = ["--file", "result.txt", "--file", "guide.md", "--file", "notes.md"]
RESULT_PROFILE = ["--file", "result.txt", "--verify", "@verify.json", "--commit", "--finish", "--archive"]
PROFILE = [*RESULT_PROFILE, *SCOPE[2:]]


def answers(home, count, *, guide="guide.md", extra="extra.md"):
    paths = ["result.txt", guide, extra][:count]
    writes = [dict(item, path=path) for path, item in zip(paths, WRITES)]
    citations = [path + claim[claim.index(":"):] for path, claim in zip(paths, CITATIONS)]
    proposals = [{"writes": writes},
                 {"verdict": "green", "findings": [], "verified": {}, "acceptance": {"AC1": citations}}]
    (home / "answers").write_text(json.dumps(list(map(json.dumps, proposals))))


def requirements(task, line):
    (task / "prd.md").write_text("# Goal\nWrite OK\n## 验收标准\n- [ ] " + line + "\n")


def profile(root, mapping):
    (root / "verify.json").write_text(json.dumps({"command": ["node", "check.mjs"], "deliverables": mapping}))


class DeliveryContract(GoalCase):
    def setUp(self):
        super().setUp()
        self.context = ["--current", "--context-key", "pi_fixture"]
        requirements(self.task, MIXED)
        answers(self.home, 1)

    def count(self):
        return self.command("git", "rev-list", "--count", "HEAD")

    def preview(self, args, issue=None):
        proc = sp.run(["node", ENTRY, "preview", *self.context, *args], cwd=self.root, env=self.env,
                      text=True, capture_output=True, timeout=20)
        if issue:
            self.assertNotEqual(proc.returncode, 0, proc.stdout)
            self.assertRegex(proc.stderr, issue)
        else:
            self.assertEqual(proc.returncode, 0, proc.stderr)
            return json.loads(proc.stdout)

    def test_conflicting_or_incomplete_scope(self):
        self.preview(self.opts, r"AC1.*guide\.md")
        for key, paths in [("AC1", ["result.txt"]), ("AC2", ["guide.md"]),
                           ("AC1", ["result.txt", "notes.md", "guide.md"])]:
            profile(self.root, {key: paths})
            self.preview(PROFILE, key)
        self.assert_idle()

    def test_inferred_cannot_be_replaced_by_unrelated_evidence(self):
        args = [*self.opts, *SCOPE[2:]]
        self.assertEqual(self.preview(args)["deliverables"], MAPPING)
        self.drive("run", *args, ok=False)
        self.assertEqual(self.count(), "1")
        self.assertFalse((self.task / "review.md").exists())
        self.assertFalse((self.root / "guide.md").exists())
        self.assertEqual(self.drive("status")[0]["next"], "review")

    def test_qualified_groups_in_preview(self):
        for line, required in [(ANNOTATION, ["result.txt", "guide.md"]), (GROUP, ["result.txt", "guide.md", "extra.md"])]:
            with self.subTest(line=line):
                requirements(self.task, line)
                self.preview(self.opts, r"AC1.*guide\.md")
                args = [*self.opts, *SCOPE[2:], "--file", "extra.md"]
                self.assertEqual(self.preview(args)["deliverables"], {"AC1": required})
                profile(self.root, {"AC1": ["result.txt"]})
                self.preview([*PROFILE, "--file", "extra.md"], r"AC1.*guide\.md")
                profile(self.root, {"AC1": required})
                self.assertEqual(self.preview([*PROFILE, "--file", "extra.md"])["deliverables"], {"AC1": required})
                self.assert_idle()

    def test_content_requirements_start_a_new_clause(self):
        requirements(self.task, "交付 `result.txt`，可选 `notes.md`，`guide.md` 必须包含示例。")
        profile(self.root, {"AC1": ["result.txt"]})
        self.preview(PROFILE, r"AC1.*guide\.md")
        args = [*self.opts, *SCOPE[2:]]
        self.assertEqual(self.preview(args)["deliverables"], MAPPING)
        self.drive("run", *args, ok=False)
        self.assertEqual(self.drive("status")[0]["next"], "review")
        self.assertTrue(self.task.is_dir())
        self.assertFalse((self.task / "review.md").exists())
        self.assertEqual(self.count(), "1")

    def assert_rejected(self, args, issue):
        head = self.command("git", "rev-parse", "HEAD")
        self.preview(args, issue)
        self.assertEqual(self.drive("run", *args, ok=False), [])
        self.assert_idle()
        self.assertEqual(self.command("git", "rev-parse", "HEAD"), head)

    def test_unselected_file_without_extension(self):
        for phrase, files in [("README 必须存在", ["README"]), ("README 中必须包含示例", ["README"]),
                              ("README和LICENSE 必须存在", ["README", "LICENSE"]),
                              ("README 和 LICENSE 必须存在", ["README", "LICENSE"])]:
            with self.subTest(phrase=phrase):
                requirements(self.task, "交付 result.txt，文件 " + phrase + "。")
                profile(self.root, {"AC1": ["result.txt"]})
                selected = [arg for path in files for arg in ("--file", path)]
                for args in (self.opts, RESULT_PROFILE, [*RESULT_PROFILE, *selected]):
                    self.assert_rejected(args, "AC1.*README")
                if len(files) > 1:
                    self.preview([*self.opts, "--file", "README"], "AC1.*LICENSE")
                required = {"AC1": ["result.txt", *files]}
                self.assertEqual(self.preview([*self.opts, *selected])["deliverables"], required)
                profile(self.root, required)
                self.assertEqual(self.preview([*RESULT_PROFILE, *selected])["deliverables"], required)
                self.assertFalse(any((self.root / path).exists() for path in files))

    def test_global_exclusion_cannot_move_to_another_item(self):
        for phrase in ["不能存在", "不得存在", "禁止创建"]:
            with self.subTest(phrase=phrase):
                requirements(self.task, "交付 result.txt，guide.md " + phrase + "。\n- [ ] 交付文档。")
                profile(self.root, {"AC1": ["result.txt"], "AC2": ["guide.md"]})
                self.assert_rejected(PROFILE, r"AC1.*guide\.md")
                self.preview([*self.opts, *SCOPE[2:]], r"AC1.*guide\.md")
                self.assertFalse((self.root / "guide.md").exists())

    def test_prohibited_action_or_note(self):
        answers(self.home, 2)
        for phrase in ["不得创建或修改", "不得存在（旧版已废弃）"]:
            with self.subTest(phrase=phrase):
                requirements(self.task, "交付 result.txt，guide.md " + phrase + "。")
                profile(self.root, MAPPING)
                for args in ([*self.opts, *SCOPE[2:]], PROFILE):
                    self.assert_rejected(args, r"AC1.*guide\.md")
                required = {"AC1": ["result.txt"]}
                profile(self.root, required)
                for args in (self.opts, RESULT_PROFILE):
                    self.assertEqual(self.preview(args)["deliverables"], required)
                self.assertFalse((self.root / "guide.md").exists())

    def test_existing_file_still_needs_permission(self):
        readme = self.root / "README"
        readme.write_text("Original")
        self.command("git", "add", "README")
        self.command("git", "commit", "-qm", "Existing README")
        requirements(self.task, "交付 result.txt，文件 README 和 LICENSE 必须存在。")
        args = [*self.opts, "--file", "LICENSE"]
        self.assert_rejected(args, "AC1.*README")
        self.assertEqual(self.preview([*args, "--file", "README"])["deliverables"],
                         {"AC1": ["result.txt", "README", "LICENSE"]})
        self.assertEqual(readme.read_text(), "Original")
        self.assertFalse((self.root / "LICENSE").exists())
        self.assert_idle()

    def test_delivery_qualifiers_across_notes_and_spacing(self):
        result = {"AC1": ["result.txt"]}
        group = {"AC1": ["result.txt", "guide.md", "extra.md"]}
        selected = [*SCOPE[2:], "--file", "extra.md"]
        for phrase, files, declared, expected, issue in [
            ("文件 README（可选）和 LICENSE 必须存在", [], result, None, "AC1.*LICENSE"),
            ("guide.md（可选，仅供参考）", selected, MAPPING, result, r"AC1.*guide\.md"),
            ("guide.md 绝对不得存在", selected, MAPPING, None, r"AC1.*guide\.md"),
            ("guide.md 和 extra.md 都 不得创建", selected, group, None, r"AC1.*guide\.md"),
            ("请勿修改 notes.md，guide.md 和 extra.md 都\n  必须存在", selected, result, group, r"AC1.*guide\.md"),
        ]:
            with self.subTest(phrase=phrase):
                requirements(self.task, "交付 result.txt，" + phrase + "。")
                profile(self.root, declared)
                answers(self.home, len(declared["AC1"]))
                self.assert_rejected([*RESULT_PROFILE, *files], issue)
                if expected is None:
                    self.preview([*self.opts, *files], issue)
                else:
                    self.assertEqual(self.preview([*self.opts, *files])["deliverables"], expected)

    def test_symbols_and_conditions_need_no_file_permission(self):
        result = {"AC1": ["result.txt"]}
        profile(self.root, result)
        for line in [
            "交付 result.txt，新增 `parseConfig` 单测覆盖空输入。",
            "交付 result.txt，新增“保存成功”的结构测试。",
            "交付 result.txt，新增 `--mode current` 选项。",
            "交付 result.txt，字段 `user.name` 必须存在。",
            "交付 result.txt，字段：`user.name` 必须存在。",
            "交付 result.txt，方法 `config.parseConfig` 必须存在。",
            "交付 result.txt，单测对象 `config.parseConfig` 必须存在。",
            "交付 result.txt，单测对象：`config.parseConfig` 必须存在。",
            "Deliver result.txt. The fields `user.name`, `user.age` and `user.id` must exist.",
            "交付 result.txt，清单不可用时 `schema.yaml` 保持不变。",
            "交付 result.txt，缺失 config.json、仅草稿或撤权不能触发后续动作。",
        ]:
            requirements(self.task, line)
            for args in (self.opts, RESULT_PROFILE):
                with self.subTest(line=line, configured=args == RESULT_PROFILE):
                    preview = self.preview(args)
                    self.assertEqual(preview["deliverables"], result)
                    self.assertEqual(preview["writable"], ["result.txt"])
        self.assert_idle()

    def test_guide_with_adjacent_field_name(self):
        requirements(self.task, "交付 result.txt 和 guide.md（说明字段user.name 必须存在）。")
        profile(self.root, MAPPING)
        for args in (self.opts, RESULT_PROFILE):
            with self.subTest(configured=args == RESULT_PROFILE):
                preview = self.preview([*args, "--file", "guide.md"])
                self.assertEqual(preview["deliverables"], MAPPING)
                self.assertEqual(preview["writable"], MAPPING["AC1"])
        self.assert_idle()

    def test_adjacent_file_marker_preserves_guide_scope(self):
        profile(self.root, MAPPING)
        declared = [*RESULT_PROFILE, "--file", "guide.md"]
        scopes = ([*self.opts, "--file", "guide.md"], declared)
        requirements(self.task, "交付 result.txt，文件guide.md 必须存在。")
        for args in scopes:
            with self.subTest(configured=args == declared, required=True):
                self.assertEqual(self.preview(args)["deliverables"], MAPPING)
        requirements(self.task, "交付 result.txt，文件guide.md 不得存在。")
        for args in scopes:
            with self.subTest(configured=args == declared, required=False):
                self.preview(args, r'AC1.*"guide\.md"')
        answers(self.home, 2)
        self.assertEqual(self.drive("run", *declared, ok=False), [])
        self.assert_idle()
        self.assertFalse((self.root / "guide.md").exists())
        self.assertTrue(self.task.is_dir())
        self.assertEqual(self.count(), "1")

    def test_relative_file_markers_without_extension(self):
        result = {"AC1": ["result.txt"]}
        pair = {"AC1": ["result.txt", "说明"]}
        selected = ["--file", "说明"]
        for phrase, path, extra, declared, expected in [
            ("文件 ./README 必须存在", "README", [], result, None),
            ("文件 ./docs/notice 必须存在", "docs/notice", [], result, None),
            ("_文件 _./README__ 必须存在", "README", ["--file", "README"], result, {"AC1": ["result.txt", "README"]}),
            ("文件./说明 必须存在", "说明", selected, result, pair),
            ("文件./说明 禁止创建", "说明", selected, pair, None),
        ]:
            with self.subTest(phrase=phrase):
                self.ensure_idle_project()
                requirements(self.task, "交付 result.txt，" + phrase + "。")
                profile(self.root, declared)
                answers(self.home, len(declared["AC1"]), guide="说明")
                issue = 'AC1.*"' + path + '"'
                with self.subTest(configured=False):
                    if expected:
                        self.assertEqual(self.preview([*self.opts, *extra])["deliverables"], expected)
                    else:
                        self.preview([*self.opts, *extra], issue)
                args = [*RESULT_PROFILE, *extra]
                with self.subTest(configured=True):
                    self.preview(args, issue)
                self.assertEqual(self.drive("run", *args, ok=False), [])
                self.assert_idle()
                self.assertFalse((self.root / path).exists())
                self.assertTrue(self.task.is_dir())
                self.assertEqual(self.count(), "1")

    def ensure_idle_project(self):
        # A preflight rejection leaves the same project usable for the next row.
        if not self.task.is_dir() or (self.home / "0").exists() or (self.root / ".specrune/.runtime/goal-v1.json").exists():
            super().setUp()

    def test_emphasized_file_marker_needs_no_underscore_permission(self):
        pair = {"AC1": ["result.txt", "README"]}
        profile(self.root, pair)
        for marker in ("__文件__ `./README`", "___文件___ `./README`", "_文件 _./README__"):
            requirements(self.task, f"交付 result.txt，{marker} 必须存在。")
            for args in (self.opts, RESULT_PROFILE):
                with self.subTest(marker=marker, configured=args == RESULT_PROFILE):
                    preview = self.preview([*args, "--file", "README"])
                    self.assertEqual(preview["deliverables"], pair)
                    self.assertEqual(preview["writable"], pair["AC1"])
        self.assert_idle()

    def reference_notes(self):
        notes = self.root / "notes.md"
        if not notes.exists():
            notes.write_text("Reference")
            self.command("git", "add", "notes.md")
            self.command("git", "commit", "-qm", "Reference")
        return notes

    def test_reference_keeps_following_license_required(self):
        described = "（项目说明，详见 notes.md）"
        for note, complete in [("（详见 notes.md）", False), ("（详见 ./notes.md）", False), (" ", False),
                               (described, False), ("（详见 notes.md。）", False),
                               ("（详见 notes.md）", True), (described, True)]:
            with self.subTest(note=note, complete=complete):
                self.ensure_idle_project()
                notes = self.reference_notes()
                head = self.command("git", "rev-parse", "HEAD")
                requirements(self.task, f"交付 result.txt，文件 README{note}和 LICENSE 都必须存在。")
                extra = ["--file", "README"]
                paths = ["result.txt", "README"]
                if complete:
                    extra.extend(["--file", "LICENSE"])
                    paths.append("LICENSE")
                profile(self.root, {"AC1": paths})
                answers(self.home, len(paths), guide="README", extra="LICENSE")
                for args in (self.opts, RESULT_PROFILE):
                    with self.subTest(configured=args == RESULT_PROFILE):
                        preview = self.preview([*args, *extra], None if complete else 'AC1.*"LICENSE"')
                        if complete:
                            self.assertEqual(preview["deliverables"], {"AC1": paths})
                steps = self.drive("run", *RESULT_PROFILE, *extra, ok=complete)
                if complete:
                    self.assertEqual(steps[-1]["completed"], "archive")
                    for path, value in zip(paths, WRITES):
                        self.assertEqual(self.command("git", "show", f"HEAD:{path}"), value["text"])
                else:
                    self.assertEqual(steps, [])
                    self.assert_idle()
                    self.assertTrue(self.task.is_dir())
                    self.assertEqual(self.command("git", "rev-parse", "HEAD"), head)
                    self.assertFalse((self.root / "README").exists())
                    self.assertFalse((self.root / "LICENSE").exists())
                self.assertEqual(notes.read_text(), "Reference")

    def test_readme_creation_prohibitions(self):
        result = {"AC1": ["result.txt"]}
        for phrase, paths, *claimed_in_first in [
            ("__文件 ./README__ 禁止创建", ["README"]),
            ("___文件 ./README___ 禁止创建", ["README"]),
            ("__文件 _./README___ 禁止创建", ["README"]),
            ("文件 ./README 不得修改（也不得创建）", ["README"]),
            ("文件 ./README 不得修改，且本文件禁止创建", ["README"]),
            ("文件 ./README 和 ./LICENSE 都不得修改（也不得创建）", ["README", "LICENSE"]),
            ("文件 ./README 不得修改（也不得创建，详见 ./notes.md）", ["README"]),
            ("文件 ./README 和 ./LICENSE 都不得修改（也不得创建，详见 ./notes.md）", ["README", "LICENSE"]),
            ("文件 ./README 不得修改（详见 ./notes.md。本文件禁止创建）", ["README"]),
            ("文件 ./README 和 ./LICENSE 都不得修改（详见 ./notes.md。也都不得创建）", ["README", "LICENSE"]),
            ("文件 ./README（详见 notes.md）和 ./LICENSE 都不得创建", ["README", "LICENSE"], "README"),
            ("文件 ./README（项目说明，详见 notes.md）和 ./LICENSE 都不得创建", ["README", "LICENSE"], "README"),
        ]:
            cases = [(path, mode) for path in paths for mode in ("writable", "AC2")]
            for path, scope in [*cases, (None, "omitted")]:
                with self.subTest(phrase=phrase, path=path, scope=scope):
                    self.ensure_idle_project()
                    notes = self.reference_notes() if "notes.md" in phrase else None
                    head = self.command("git", "rev-parse", "HEAD")
                    extra = ["--file", path] if path else []
                    second = "\n- [ ] 交付文档。" if scope == "AC2" else ""
                    requirements(self.task, "交付 result.txt，" + phrase + "。" + second)
                    declared = {**result}
                    writes = [WRITES[0], {"path": path, "text": "Usage"}] if extra else [WRITES[0]]
                    claims = {"AC1": CITATIONS[0]}
                    if path in claimed_in_first:
                        declared["AC1"] = ["result.txt", path]
                        claims["AC1"] = [CITATIONS[0], f"{path}:1 Usage included"]
                    if second:
                        declared["AC2"] = [path]
                        claims["AC2"] = f"{path}:1 Usage explained"
                    profile(self.root, declared)
                    replies = [{"writes": writes}, {"verdict": "green", "verified": {}, "findings": [], "acceptance": claims}]
                    (self.home / "answers").write_text(json.dumps(list(map(json.dumps, replies))))
                    for args in (self.opts, RESULT_PROFILE):
                        with self.subTest(configured=args == RESULT_PROFILE):
                            preview = self.preview([*args, *extra], f'AC1.*"{path}"' if extra else None)
                            if not extra:
                                self.assertEqual(preview["deliverables"], result)
                    steps = self.drive("run", *RESULT_PROFILE, *extra, ok=not extra)
                    if extra:
                        self.assertEqual(steps, [])
                        self.assert_idle()
                        self.assertEqual(self.command("git", "rev-parse", "HEAD"), head)
                    else:
                        self.assertEqual(steps[-1]["completed"], "archive")
                        self.assertEqual(self.command("git", "show", "HEAD:result.txt"), "OK")
                    for blocked in paths:
                        self.assertFalse((self.root / blocked).exists())
                    if notes:
                        self.assertEqual(notes.read_text(), "Reference")

    def assert_guide_needs_evidence(self, line):
        requirements(self.task, line)
        args = [*self.opts, *SCOPE[2:]]
        with self.subTest(mode="preview"):
            self.assertEqual(self.preview(args)["deliverables"], MAPPING)
        self.drive("run", *args, ok=False)
        self.assertEqual(self.drive("status")[0]["next"], "review")
        self.assertEqual((self.root / "result.txt").read_text(), "OK")
        self.assertTrue(self.task.is_dir())
        self.assertFalse((self.root / "guide.md").exists())
        self.assertFalse((self.task / "review.md").exists())
        self.assertEqual(self.count(), "1")

    def test_guide_describing_restrictions_still_needs_evidence(self):
        self.assert_guide_needs_evidence("交付 result.txt，guide.md 必须列出哪些字段不得修改。")

    def test_guide_describing_protected_fields_in_note(self):
        self.assert_guide_needs_evidence("交付 result.txt 和 guide.md（列出哪些字段不得修改）。")

    def test_guide_describing_protected_dotted_field(self):
        self.assert_guide_needs_evidence("交付 result.txt 和 guide.md（说明字段 `user.name` 不得修改）。")

    def test_guide_describing_second_field_value(self):
        self.assert_guide_needs_evidence("交付 result.txt 和 guide.md（说明字段 `user.name` 必须存在，字段 `user.id` 的值不得修改）。")

    def test_guide_describing_both_field_values(self):
        self.assert_guide_needs_evidence("交付 result.txt 和 guide.md（说明字段 `user.name` 的值不得修改，字段 `user.id` 的值不得修改）。")

    def test_guide_describing_unquoted_chinese_fields(self):
        self.assert_guide_needs_evidence("交付 result.txt 和 guide.md（说明字段 门店名 必须存在，字段 订单号 的值不得修改）。")

    def test_guide_itself_forbidden_after_field_rule(self):
        requirements(self.task, "交付 result.txt 和 guide.md（说明字段 `user.name` 必须存在，字段 `user.id` 的值不得修改且本文件禁止创建）。")
        answers(self.home, 2)
        profile(self.root, MAPPING)
        for args in ([*self.opts, *SCOPE[2:]], PROFILE):
            with self.subTest(configured=args == PROFILE):
                self.preview(args, r"AC1.*guide\.md")
        self.assertEqual(self.drive("run", *PROFILE, ok=False), [])
        self.assert_idle()
        self.assertFalse((self.root / "guide.md").exists())
        self.assertEqual(self.count(), "1")

    def assert_guide_needs_permission(self, line):
        requirements(self.task, line)
        with self.subTest(scope="selected"):
            self.assertEqual(self.preview([*self.opts, *SCOPE[2:]])["deliverables"], MAPPING)
        with self.subTest(scope="omitted"):
            self.preview(self.opts, r"AC1.*guide\.md")
        self.assertEqual(self.drive("run", *self.opts, ok=False), [])
        self.assert_idle()
        self.assertEqual(self.count(), "1")

    def test_guide_describing_prohibited_files_in_note(self):
        self.assert_guide_needs_permission("交付 result.txt 和 guide.md（说明哪些文件禁止创建）。")

    def test_guide_describing_prohibited_dotted_field(self):
        self.assert_guide_needs_permission("交付 result.txt 和 guide.md（解释字段 `user.name` 禁止创建）。")

    def test_prohibited_file_outside_write_scope(self):
        requirements(self.task, "交付 result.txt，guide.md 不能存在。")
        self.assertEqual(self.preview(self.opts)["deliverables"], {"AC1": ["result.txt"]})
        self.drive("run", *self.opts)
        self.assertEqual(self.drive("status")[0]["completed"], "archive")
        self.assertFalse((self.root / "guide.md").exists())
        self.assertEqual(self.count(), "2")

    def test_optional_in_one_item_required_in_another(self):
        requirements(self.task, "交付 result.txt，guide.md 是可选的。\n- [ ] 交付文档。")
        declared = {"AC1": ["result.txt"], "AC2": ["guide.md"]}
        profile(self.root, declared)
        proposals = [{"writes": WRITES[:2]}, {"verdict": "green", "verified": {}, "findings": [],
                     "acceptance": {"AC1": CITATIONS[0], "AC2": CITATIONS[1]}}]
        (self.home / "answers").write_text(json.dumps(list(map(json.dumps, proposals))))
        self.assertEqual(self.preview(PROFILE)["deliverables"], declared)
        self.drive("run", *PROFILE)
        self.assertEqual(self.drive("status")[0]["completed"], "archive")
        self.assertEqual(self.command("git", "show", "HEAD:guide.md"), "Usage")
        self.assertEqual(self.count(), "2")

    def test_profile_resume_and_drift(self):
        requirements(self.task, "结果与指南都已交付")
        answers(self.home, 2)
        profile(self.root, MAPPING)
        self.assertEqual(self.preview(PROFILE)["deliverables"], MAPPING)
        self.drive("run", *PROFILE, "--steps", "2")
        state, = self.drive("status")
        self.assertEqual((state["next"], state["recovery"], state["requiredFlags"]), ("commit", "resume", []))
        profile(self.root, {"AC1": ["result.txt"]})
        self.assertEqual(self.drive("status")[0]["recovery"], "inspect")
        self.drive("resume", "--run", state["run"], ok=False)
        self.assertEqual(self.count(), "1")
        profile(self.root, MAPPING)
        self.drive("resume", "--run", state["run"])
        self.assertEqual(self.drive("status")[0]["completed"], "archive")
        self.assertEqual(self.count(), "2")
        self.assertEqual(self.command("git", "show", "HEAD:guide.md"), "Usage")
        self.assertFalse((self.root / "notes.md").exists() or (self.home / "2").exists())

    def hide(self, feature):
        fault_cli(self.home, self.env, "legacy")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace("goalGuard", feature))

    def test_old_path_reader_stops_before_consent_or_write(self):
        requirements(self.task, "交付 result.txt")
        self.hide("goalReviewPaths")
        for flag in ["--file", "--read", "--test-file"]:
            args = [*self.limited, flag, "user guide.md"]
            self.preview(args, r"goalReviewPaths.*升级")
            self.assertEqual(self.drive("run", *args, ok=False), [])
            self.assert_idle()
        self.assertEqual(self.preview(self.limited)["deliverables"], {"AC1": ["result.txt"]})
        self.drive("run", *self.limited)
        self.assertEqual(self.drive("status")[0]["completed"], "review")

    def test_no_recheck_keeps_review_only_available(self):
        requirements(self.task, "交付 result.txt")
        self.hide("goalRecheck")
        self.preview(self.opts, r"goalRecheck.*升级")
        self.assertEqual(self.drive("run", *self.opts, ok=False), [])
        self.assert_idle()
        self.assertEqual(self.preview(self.limited)["endpoint"], "review")
        self.drive("run", *self.limited)
        self.assertEqual(self.drive("status")[0]["completed"], "review")

    def test_cli_change_during_consent(self):
        requirements(self.task, "交付 result.txt")
        args = [*self.limited, "--file", "user guide.md"]
        self.hide("goalReviewPaths")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace('if kind=="legacy":', '''if frame["method"]=="session.context" and not flag.exists():
    flag.touch()
elif kind=="legacy":'''))
        self.assertEqual(self.drive("run", *args, ok=False), [])
        self.assertTrue((self.home / "once").is_file())
        self.assert_idle()

    def test_lost_confirmation_can_be_reconciled_before_capability_block(self):
        requirements(self.task, "交付 result.txt")
        args = [*self.limited, "--file", "user guide.md"]
        fault_cli(self.home, self.env, "confirm")
        self.drive("run", *args, ok=False)
        state, = self.drive("status")
        self.assertEqual(state["pending"], "implement")
        proxy = self.home / "cli"
        proxy.write_text(proxy.read_text().replace("goalGuard", "goalReviewPaths"))
        self.env["FAULT"] = "legacy"
        steps = self.drive("resume", "--run", state["run"], *args, ok=False)
        self.assertEqual([s["reason"] for s in steps], ["confirmed"])
        self.assertFalse((self.home / "1").exists())
        blocked, = self.drive("status")
        self.assertEqual(blocked["recovery"], "inspect")
        self.assertIn("goalReviewPaths", blocked["compatibilityIssue"])
        self.env["SPECRUNE_BIN"] = self.env["REAL_CLI"]
        resumed, = self.drive("status")
        self.assertNotIn("pending", resumed)
        self.assertEqual(resumed["next"], "review")
        self.drive("resume", "--run", state["run"], *args)
        self.assertEqual(self.drive("status")[0]["completed"], "review")

    def assert_local_delivery(self, selected, declared, issue=None, inferred=None):
        head = self.command("git", "rev-parse", "HEAD")
        extra = [arg for path in selected for arg in ("--file", path)]
        profile(self.root, declared)
        paths = set().union(*declared.values())
        writes = [WRITES[0], *({"path": path, "text": "Usage"} for path in selected if path in paths)]
        claims = {"AC1": [CITATIONS[0], *(f"{path}:1 Usage included" for path in declared["AC1"][1:])]}
        if "AC2" in declared:
            claims["AC2"] = declared["AC2"][0] + ":1 Documentation supplied"
        replies = [{"writes": writes}, {"verdict": "green", "verified": {}, "findings": [], "acceptance": claims}]
        (self.home / "answers").write_text(json.dumps(list(map(json.dumps, replies))))
        with self.subTest(configured=False):
            if inferred or not issue:
                self.assertEqual(self.preview([*self.opts, *extra])["deliverables"], inferred or declared)
            else:
                self.preview([*self.opts, *extra], issue)
        with self.subTest(configured=True):
            preview = self.preview([*RESULT_PROFILE, *extra], issue)
            if not issue:
                self.assertEqual(preview["deliverables"], declared)
        steps = self.drive("run", *RESULT_PROFILE, *extra, ok=not issue)
        if issue:
            self.assertEqual(steps, [])
            self.assert_idle()
            self.assertTrue(self.task.is_dir())
            self.assertEqual(self.command("git", "rev-parse", "HEAD"), head)
        else:
            self.assertEqual(steps[-1]["completed"], "archive")
            for write in writes:
                self.assertEqual(self.command("git", "show", "HEAD:" + write["path"]), write["text"])
        for path in ("README", "LICENSE", "guide.md"):
            if issue or path not in paths:
                self.assertFalse((self.root / path).exists())

    def test_consecutive_notes_keep_license_required(self):
        split = "（项目说明）（详见 notes.md）"
        for note, complete in [(split, False), ("（项目说明，详见 notes.md）", False), (split, True)]:
            with self.subTest(note=note, complete=complete):
                self.ensure_idle_project()
                notes = self.reference_notes()
                requirements(self.task, f"交付 result.txt，文件 README（可选）和{note}LICENSE 必须存在。")
                license_files = ["LICENSE"] if complete else []
                self.assert_local_delivery(["README", *license_files], {"AC1": ["result.txt", *license_files]},
                                           None if complete else 'AC1.*"LICENSE"')
                self.assertEqual(notes.read_text(), "Reference")

    def test_repeated_file_marker_limits_qualifier_to_license(self):
        required = {"AC1": ["result.txt", "README"]}
        license_only = {"AC1": ["result.txt", "LICENSE"]}
        both = ["README", "LICENSE"]
        for label, selected, declared, issue in [
            ("可选", ["README"], {"AC1": ["result.txt"]}, 'AC1.*"README"'),
            ("可选", both, license_only, 'AC1.*"LICENSE"'),
            ("禁止创建", ["LICENSE"], license_only, 'AC1.*"(README|LICENSE)"'),
            ("禁止创建", ["LICENSE"], {**license_only, "AC2": ["LICENSE"]}, 'AC1.*"(README|LICENSE)"'),
            ("禁止创建", both, {**required, "AC2": ["LICENSE"]}, 'AC1.*"LICENSE"'),
            ("可选", both, required, None),
            ("禁止创建", ["README"], required, None),
        ]:
            with self.subTest(label=label, selected=selected, declared=declared):
                self.ensure_idle_project()
                second = "\n- [ ] 交付文档。" if "AC2" in declared else ""
                requirements(self.task, f"交付 result.txt，交付文件 README 和文件（{label}）LICENSE。" + second)
                self.assert_local_delivery(selected, declared, issue, required if label == "可选" else None)

    def test_content_note_preserves_guide_qualifier(self):
        required = {"AC1": ["result.txt", "README"]}
        both = ["README", "guide.md"]
        full = {"AC1": ["result.txt", *both]}
        optional = "文件（可选）guide.md（说明哪些字段不得修改）"
        forbidden = "文件（禁止创建）guide.md（说明哪些字段不得修改）"
        issue = r'AC1.*"guide\.md"'
        for guide, selected, declared, error in [
            (optional, ["README"], required, None),
            (optional, both, required, None),
            (optional, both, full, issue),
            (forbidden, both, full, issue),
            (forbidden, both, {**required, "AC2": ["guide.md"]}, issue),
            (forbidden, ["README"], required, None),
            ("文件 guide.md（可选，说明哪些字段不得修改）", ["README"], required, None),
            ("文件 guide.md（禁止创建，说明哪些字段不得修改）", ["README"], required, None),
        ]:
            with self.subTest(guide=guide, selected=selected, declared=declared):
                self.ensure_idle_project()
                second = "\n- [ ] 交付文档。" if "AC2" in declared else ""
                requirements(self.task, f"交付 result.txt，交付文件 README 和{guide}。" + second)
                self.assert_local_delivery(selected, declared, error, required if guide == optional else None)


class FourHosts(unittest.TestCase):
    def exercise(self, host, complete, line=None):
        with tempfile.TemporaryDirectory() as folder:
            home = Path(folder).resolve()
            offline(home, host)
            root, _, run, drive, opts = fixture(home, host)
            task, = (root / ".specrune/tasks").glob("*-test")
            requirements(task, line or "交付输出与指南")
            if line:
                args = [*opts, *SCOPE[2:], "--file", "extra.md"]
            else:
                profile(root, MAPPING)
                args = PROFILE
            answers(home, (3 if line == GROUP else 2) if complete else 1)
            drive("run", *args, ok=complete)
            status, = drive("status")
            if complete:
                self.assertEqual(status.get("completed"), "archive")
                self.assertEqual(run("git", "show", "HEAD:guide.md"), "Usage")
                if line == GROUP:
                    self.assertEqual(run("git", "show", "HEAD:extra.md"), "Example")
                self.assertFalse((root / "notes.md").exists())
            else:
                self.assertEqual(status["next"], "review")
                self.assertTrue(task.is_dir())
                self.assertFalse((task / "review.md").exists())
                self.assertFalse((root / "guide.md").exists() or (root / "extra.md").exists())
            self.assertEqual(run("git", "rev-list", "--count", "HEAD"), "2" if complete else "1")

    def test_all(self):
        for host in ("pi", "opencode", "dsh", "codex"):
            for complete in (False, True):
                with self.subTest(host=host, complete=complete):
                    self.exercise(host, complete)

    def test_inferred_scope(self):
        for host in ("pi", "opencode", "dsh", "codex"):
            for line in (MIXED, ANNOTATION, GROUP):
                for complete in (False, True):
                    with self.subTest(host=host, line=line, complete=complete):
                        self.exercise(host, complete, line)


if __name__ == "__main__":
    unittest.main(verbosity=2)
