import assert from "node:assert/strict";
import test from "node:test";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { materials } from "../lib/goal-work.mjs";
import { checkResumeReview } from "../lib/goal-runner.mjs";
import { acceptanceCriteria, deliverables, fixes, review, supportedClaim, verifyDeliverables } from "../lib/goal-review.mjs";

const state = { operation: "a".repeat(32) };
const open = { count: 0, ids: [] };
const criteria = ["result.txt 的内容为 OK", "新增 guide.md，包含使用说明"];
const required = { AC1: ["result.txt"], AC2: ["guide.md"] };
const files = { "result.txt": "OK", "guide.md": "\r\n使用说明\r\n", "extra.md": null };
const result = "result.txt:1 Output is OK";
const guide = "guide.md:2 Guide explains output";

function green(acceptance, evidence, passed = true) {
  return review({ verdict: "green", findings: [], verified: {}, acceptance }, state, open, passed, evidence);
}

test("真实但无关的行不能代替缺失、空白或已有的另一项交付文件", () => {
  const acceptance = { AC1: result, AC2: "result.txt:1 Output is documented for the user" };
  for (const content of [null, "", " \n", files["guide.md"]]) {
    const evidence = { criteria, files: { ...files, "guide.md": content }, deliverables: required };
    assert.throws(() => green(acceptance, evidence), /AC2.*guide\.md/);
  }
  const evidence = { criteria, files, deliverables: required };
  assert.throws(() => green({ AC1: guide, AC2: result }, evidence), /AC1.*result\.txt/);
  assert.throws(() => green({ AC1: result, AC2: "guide.md:1 空行" }, evidence), /空行/);
  assert.throws(() => green({ AC1: result, AC2: guide }, evidence, false), /未通过验收/);
  assert.match(green({ AC1: result, AC2: guide }, evidence).text, /AC2=guide\.md:2/);
});

test("一项多份交付必须逐份给出真实依据，顺序由交付映射决定", () => {
  const evidence = { criteria: ["Write result.txt and guide.md"], files,
    deliverables: { AC1: ["result.txt", "guide.md"] } };
  for (const AC1 of [result, [guide], [], [result, result], [guide, ""], [guide, [result]], [result, "guide.md:1 blank"]]) {
    assert.throws(() => green({ AC1 }, evidence));
  }
  const accepted = green({ AC1: [guide, result] }, evidence);
  assert.deepEqual(accepted.locations, { AC1: [1, 2] });
  assert.ok(accepted.text.includes(result) && accepted.text.includes(guide));
});

test("证据、问题和修复依据按字面保留路径内空格与括号", () => {
  const path = "app/(tabs)/[id]/User  Guide.md";
  const files = { [path]: "Title\nUsage" };
  const location = path + ":2";
  const observed = location + " explains usage";
  assert.equal(supportedClaim(observed, files), observed);
  const finding = { location, evidence: "No sample", reason: "Needs an example" };
  const red = review({ verdict: "red", findings: [finding], verified: {} }, state, open, false,
    { files, criteria, deliverables: required });
  assert.equal(Object.hasOwn(red, "locations"), false);
  assert.ok(red.text.includes(" · " + location + "\n"));
  const failure = "TestGuide expected sample at guide.md:1";
  const note = proof => fixes({ F1: { change: "add example", proof } }, ["F1"], 1, [failure], files);
  assert.ok(note(location + " " + failure).includes("Proof: " + location + " " + failure));
  for (const bad of [path + ":0", path + ":3", path + ":02", location.replace("  ", " "), "Guide.md:2", "../" + location]) {
    assert.throws(() => supportedClaim(bad + " text", files));
    assert.throws(() => note(bad + " " + failure));
  }
  assert.throws(() => note(location + " TestGuide fake output"), /验证失败行/);
});

test("交付映射只取验收项明确点名的完整可写路径，保留出现顺序", () => {
  const page = "src/(tabs)/[id]/page.tsx";
  const docs = "docs/User Guide.md";
  const writable = ["guide.md", "result.txt", "Guide.md", page, docs, "extra.md"];
  assert.deepEqual(deliverables(criteria, writable), required);
  assert.deepEqual(deliverables([
    "新增guide.md并提供使用说明。", "Read check.mjs.", "Write ./result.txt.",
    "Create `" + page + "` and \"" + docs + "\". Retain " + page + ".",
    "更新" + docs + "和`./guide.md`", "输出 OK", "guide.md must not be empty",
  ], writable), { AC1: ["guide.md"], AC3: ["result.txt"], AC4: [page, docs],
    AC5: [docs, "guide.md"], AC7: ["guide.md"] });
  for (const other of ["myguide.md", "old-guide.md", "guide.md.bak", "guide.md5", "guideXmd", "guide.md/sub",
    "README-guide.md", "docs/guide.md", "../guide.md", "/guide.md", "folder\\guide.md", "GUIDE.md",
    "`Other Guide.md`", "src/(tabs)/i/page.tsx", "src/tabs/[id]/page.tsx", "result.txtguide.md"]) {
    assert.deepEqual(deliverables(["See " + other + "."], writable), {}, other);
  }
  assert.deepEqual(deliverables(["Check result.txt."], []), {});
});

test("明确要求创建或交付但未选中的文件须在预览前提示补充授权", () => {
  for (const item of ["新增 guide.md，包含使用说明", "新增guide.md并说明用法", "Create guide.md.",
    "Deliver 'guide.md'", "新建“使用 说明.md”", "Create `docs/user guide.md`", "创建文件 ./guide.md",
    "Generate \"docs/(tabs)/[id]/user guide.md\"", "交付 result.txt 和 guide.md", "Create result.txt and guide.md."]) {
    const writable = ["result.txt"];
    assert.throws(() => deliverables(["输出 OK", item], writable), /AC2.*--file.*\.md/, item);
    assert.deepEqual(writable, ["result.txt"]);
  }
  assert.throws(() => deliverables(["Create guide.md."], []), /--file.*guide\.md/);
  assert.deepEqual(deliverables(["Create guide.md."], ["guide.md"]), { AC1: ["guide.md"] });
  for (const item of ["Refer to guide.md", "在说明中引用 `docs/user guide.md`", "输出 OK", "新增使用说明",
    "Create a guide for users.", "Create `getResult()`", "Create the field described in guide.md",
    "Explain how to create guide.md", "说明如何生成 guide.md", "Users can create guide.md", "Mustn't create guide.md",
    "Do not create guide.md", "可选新增 guide.md", "Create guide.md (optional)", "不必生成 guide.md",
    "Optional: create guide.md", "可选项：新增 guide.md", "Create guide.md if needed",
    "创建 result.txt 或 guide.md", "Create guide.md or result.txt", "Create a directory named docs/"]) {
    assert.deepEqual(deliverables([item], ["result.txt"]), {}, item);
  }
});

test("可选、否定和备选文件不要求逐份交付，不能遮住同一项里的必要文件", () => {
  const writable = ["result.txt", "guide.md", "extra.md"];
  for (const suffix of ["可选文件 guide.md", "guide.md 可选", "不修改 guide.md", "无需新增 `guide.md`",
    "不要创建 guide.md", "guide.md 或 extra.md 二选一", "可选的 guide.md", "guide.md 可不生成", "guide.md 不得存在",
    "guide.md (optional)", "optionally add guide.md", "without creating 'guide.md'", "do not generate guide.md",
    "do not change guide.md", "don't create guide.md", "no changes to guide.md", "guide.md is not required",
    "guide.md must not exist", "without modifying guide.md", "`guide.md` or `extra.md`",
    "Do not create guide.md and extra.md", "可选文件 guide.md、extra.md"]) {
    assert.deepEqual(deliverables(["Write result.txt, " + suffix], writable), { AC1: ["result.txt"] }, suffix);
  }
  assert.deepEqual(deliverables(["guide.md 可选，result.txt 不得为空", "guide.md must not be empty",
    "Write result.txt with OK or ERROR", "Create guide.md and optionally extra.md"], writable),
    { AC1: ["result.txt"], AC2: ["guide.md"], AC3: ["result.txt"], AC4: ["guide.md"] });
});

test("单独括注、项目内链接和中文动词都能指向已选文件，不把标点或链接文字当成文件名", () => {
  const page = "app/(tabs)/[id]/index.tsx";
  const writable = ["guide.md", "result.txt", "说明.md", "docs/user guide.md", page];
  for (const [item, target] of [
    ["新增使用说明 (guide.md)", "guide.md"],
    ["Add (guide.md)", "guide.md"],
    ["Deliver [guide.md](./guide.md)", "guide.md"],
    ["新增 [说明](guide.md#usage)", "guide.md"],
    ["补充 [使用文档](<docs/user guide.md>)", "docs/user guide.md"],
    ["Deliver [sample](" + page + ")", page],
    ["交付 [" + page + "](" + page + ")", page],
    ["新增说明.md并附示例。", "说明.md"],
  ]) assert.deepEqual(deliverables([item], writable), { AC1: [target] }, item);
  for (const item of ["个人说明.md", "Leave guide.md unchanged", "Create guide.md (or result.txt)",
    "Read [guide.md](https://example.org/guide.md)"]) {
    assert.deepEqual(deliverables([item], writable), {}, item);
  }
  assert.throws(() => deliverables(["新增 [说明书](guide.md)"], []), /--file.*guide\.md/);
});

test("同名近似路径不能替换引用，路径内部连续空格仍有区别", () => {
  const names = ["docs/使用 说明.md", "docs/使用  说明.md", "src/[[...slug]]/page.tsx"];
  const criteria = names.map(name => "交付 `" + name + "`");
  const files = Object.fromEntries(names.map(name => [name, "正文"]));
  const evidence = { criteria, files, deliverables: deliverables(criteria, names) };
  const expected = { AC1: [names[0]], AC2: [names[1]], AC3: [names[2]] };
  assert.deepEqual(evidence.deliverables, expected);
  const citations = names.map(name => name + ":1 现有正文");
  const acceptance = { AC1: citations[0], AC2: citations[1], AC3: citations[2] };
  assert.deepEqual(green(acceptance, evidence).locations, { AC1: [1], AC2: [1], AC3: [1] });
  assert.throws(() => green({ ...acceptance, AC2: names[0] + ":1 其他正文" }, evidence), /AC2/);
});

test("允许不同说明指向共用行，拒绝换空格的重复证据和伪造的位置", () => {
  const criteria = ["result.txt 的内容为 OK", "result.txt 不含换行"];
  const evidence = { criteria, files, deliverables: deliverables(criteria, Object.keys(files)) };
  const shared = { AC1: result, AC2: "result.txt:1 No trailing newline" };
  assert.deepEqual(green(shared, evidence).locations, { AC1: [1], AC2: [1] });
  assert.throws(() => green({ ...shared, AC2: ["result.txt:1 Output  is OK"] }, evidence), /独立依据/);
  assert.throws(() => green({ ...shared, AC2: ["result.txt:1 No trailing newline", "guide.md:42 fake"] }, evidence));
  assert.equal(Object.hasOwn(green(shared, { criteria, files }), "locations"), false);
});

test("收尾只需保存已核实的行号，复验拒绝丢失、空行和旧记录缺失对应依据", () => {
  const { locations } = green({ AC1: result, AC2: guide }, { criteria, files, deliverables: required });
  assert.deepEqual(locations, { AC1: [1], AC2: [2] });
  verifyDeliverables(required, files, locations);
  verifyDeliverables({}, files);
  for (const other of [undefined, null, [], {}, { AC1: [1], AC3: [2] }, { ...locations, AC3: [3] }]) {
    assert.throws(() => verifyDeliverables(required, files, other));
  }
  for (const AC2 of [1, [], [1, 2], ["2"], [0], [1], [3], [1.5], [null]]) {
    assert.throws(() => verifyDeliverables(required, files, { ...locations, AC2 }));
  }
  for (const changed of [null, "", "title\n  \n", "title"]) {
    assert.throws(() => verifyDeliverables(required, { ...files, "guide.md": changed }, locations), /guide\.md/);
  }
});

function materialSource(t, prd) {
  const root = realpathSync(mkdtempSync(join(tmpdir(), "goal-prd-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const taskRef = ".specrune/tasks/01-01-demo";
  const key = "pi_demo";
  mkdirSync(join(root, taskRef), { recursive: true });
  writeFileSync(join(root, taskRef, "prd.md"), prd);
  writeFileSync(join(root, "spec.md"), "Test spec");
  const api = { cli(command, action, arg, role) {
    const context = prd + "\nTest spec";
    if (command === "context") return { task: taskRef, role, context, snapshotId: role };
    const meta = { id: arg, agent: arg, kind: "subagent", taskRef, repoRoot: root, contextKey: key, droppedCount: 0, entryCount: 2 };
    return { meta, block: context, entries: [
      { source: "manifest", file: "spec.md" }, { source: "artifact", file: taskRef + "/prd.md" },
    ] };
  } };
  return (writable, state) => materials(api, { root, key, taskRef, writable }, state);
}

test("生产材料保留验收续行，错引结果文件不能代替缺失的说明书", t => {
  const prd = ["## 验收标准", "- [ ] result.txt 的内容为 OK", "- [ ] 新增",
    "  `guide.md`，包含使用说明。", "", "  ```text", "  新增 `example.md`", "  ```"].join("\r\n");
  const load = materialSource(t, prd);
  const evidence = load(Object.keys(files));
  const wrong = { AC1: result, AC2: "result.txt:1 Describes usage" };
  assert.throws(() => green(wrong, { ...evidence, files: { ...files, "guide.md": null } }), /AC2.*guide\.md/);
  assert.deepEqual(evidence.deliverables, required);
  assert.deepEqual(evidence.criteria, [criteria[0], "新增 `guide.md`，包含使用说明。"]);
  assert.deepEqual(acceptanceCriteria(prd), [criteria[0], "新增"]);
  assert.deepEqual(green({ AC1: result, AC2: guide }, { ...evidence, files }).locations, { AC1: [1], AC2: [2] });
  assert.throws(() => load(["result.txt"]), /AC2.*--file.*guide\.md/);
});

for (const [pending, next] of [["commit", "finish"], ["finish", "archive"]]) {
  test("原范围未选必交文件时只核实已执行的 " + pending + "，不得继续 " + next, t => {
    const load = materialSource(t, "## 验收标准\n- [ ] 输出符合要求\n- [ ] 新增 `guide.md`");
    const writable = ["result.txt"];
    const state = { pending, next: pending };
    const legacy = { open, verified: "old-digest" };
    let contexts;
    assert.doesNotThrow(() => { contexts = load(writable, state); });
    assert.deepEqual(contexts.paths, ["spec.md", ".specrune/tasks/01-01-demo/prd.md"]);
    assert.deepEqual(contexts.deliverables, { AC2: ["guide.md"] });
    assert.doesNotThrow(() => checkResumeReview(state, { writable }, contexts, legacy));
    assert.throws(() => checkResumeReview({ next }, { writable }, contexts, legacy), /交付.*人工核查/);
    assert.throws(() => load(writable, { pending: "review", next: "review" }), /AC2.*guide\.md/);
    assert.deepEqual(writable, ["result.txt"]);
  });
}

test("验收正文按列表层级归属，保留路径空格，排除示例、注释和相邻段落", () => {
  const path = "app/(user)/[id]/User  Guide.md";
  const prd = ["## Acceptance Criteria", "1. [ ] Write", "   `result.txt`.", "   - [x] Create",
    "     `" + path + "`. <!-- 暂不考虑", "     `extra.md` -->", "",
    "   新增 `guide.md`。", "   <!--", "   Create `extra.md`", "   -->",
    "   ~~~md", "   - [ ] Create `extra.md`", "   ~~~", "", "       Create `extra.md`",
    "", "Create `extra.md`.", "", "- [ ] Document", "the change in `changelog.md`.",
    "- [ ] 新增", "      `notes.md`", "- 另有 `extra.md`", "## Other", "- [ ] Create `extra.md`"].join("\n");
  const items = acceptanceCriteria(prd, { includeContinuations: true });
  assert.equal(items.length, 4);
  assert.deepEqual(deliverables(items, [...Object.keys(files), path, "changelog.md", "notes.md"]),
    { AC1: ["result.txt", "guide.md"], AC2: [path], AC3: ["changelog.md"], AC4: ["notes.md"] });
});

test("括注修饰下一文件时保留上一文件的交付要求", () => {
  const writable = ["guide.md", "notes.md", "extra.md"];
  for (const item of ["新增 `guide.md`（无需修改 `notes.md`）。", "新增 guide.md（可选新增 notes.md）",
    "新增 guide.md（不必修改 notes.md 和 extra.md）。", "Create guide.md (optional: notes.md).",
    "Write guide.md (no need to change notes.md).", "Write guide.md (do not modify notes.md)."]) {
    assert.deepEqual(deliverables([item], writable), { AC1: ["guide.md"] }, item);
    assert.throws(() => deliverables([item], ["notes.md"]), /AC1.*--file.*guide\.md/, item);
  }
});

test("局部可选括注只修饰对应文件，不传到相邻必交文件", () => {
  const writable = ["result.txt", "notes.md", "guide.md"];
  const single = "Write `result.txt` and (optionally) `notes.md`.";
  const evidence = { criteria: [single], files, deliverables: deliverables([single], writable) };
  assert.deepEqual(evidence.deliverables, { AC1: ["result.txt"] });
  assert.deepEqual(green({ AC1: result }, evidence).locations, { AC1: [1] });
  for (const item of ["Write result.txt and (optionally) notes.md and guide.md.",
    "Write result.txt, (optional) notes.md, guide.md.", "Write result.txt and notes.md (optional) and guide.md.",
    "Write result.txt and (if needed) create notes.md, then write guide.md.",
    "新增 result.txt 和（可选）notes.md、guide.md", "新增 result.txt（无需修改 notes.md）和 guide.md"]) {
    assert.deepEqual(deliverables([item], writable), { AC1: ["result.txt", "guide.md"] }, item);
  }
  for (const item of ["(optional) notes.md and guide.md.", "notes.md (optional) and guide.md.",
    "notes.md（可选），guide.md", "notes.md 可选，guide.md 不得为空"]) {
    assert.deepEqual(deliverables([item], writable), { AC1: ["guide.md"] }, item);
  }
});

test("下一行的可选操作和未选中的参考文件不能抵消本项必交要求", () => {
  for (const detail of ["\n  无需修改 `notes.md`", "\n\n  可选新增 `notes.md`", "（无需修改 `LICENSE`）",
    "（无需修改其他文件）", "（无需包含图片）", " (optional: include screenshots)"]) {
    const items = acceptanceCriteria("## 验收标准\n- [ ] 新增 `guide.md`" + detail, { includeContinuations: true });
    assert.deepEqual(deliverables(items, ["guide.md", "notes.md"]), { AC1: ["guide.md"] }, detail);
    assert.throws(() => deliverables(items, []), /AC1.*--file.*guide\.md/, detail);
  }
});

test("前一文件的括注不能再充当下一操作的前缀", () => {
  for (const item of ["`notes.md`（可选）新增 `guide.md`", "notes.md (optional) create guide.md",
    "Do not change extra.md. (Optional) notes.md and guide.md."]) {
    assert.deepEqual(deliverables([item], ["notes.md", "extra.md", "guide.md"]), { AC1: ["guide.md"] }, item);
  }
});
