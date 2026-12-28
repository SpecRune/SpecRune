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

test("并列文件的后置必交要求能结束前一组可选项，缺少授权时不能跳过", () => {
  for (const item of [
    "交付 `result.txt`，可选 `notes.md`，`guide.md` 必须存在。",
    "交付 result.txt，可选 notes.md、guide.md必须交付。",
    "交付 result.txt，可选 notes.md 和 guide.md（必需）",
    "交付 result.txt，可选 notes.md，guide.md 也必须存在。",
    "交付 result.txt，可选 notes.md，guide.md 不能缺少。",
    "Deliver result.txt, optional notes.md, guide.md is required.",
    "Deliver result.txt, optional notes.md, guide.md must be included.",
    "Write result.txt, optionally add notes.md and guide.md must exist.",
    "Write result.txt, optional notes.md, guide.md must not be empty.",
  ]) {
    assert.deepEqual(deliverables([item], ["result.txt", "notes.md", "guide.md"]),
      { AC1: ["result.txt", "guide.md"] }, item);
    const declared = { AC1: ["result.txt", "guide.md"] };
    assert.deepEqual(deliverables([item], ["result.txt", "notes.md", "guide.md"], { declared }), declared, item);
    assert.throws(() => deliverables([item], ["result.txt", "notes.md"]), /AC1.*--file.*guide\.md/, item);
  }
  for (const item of ["可选 notes.md、guide.md", "无需修改 notes.md 和 guide.md",
    "Optional notes.md and guide.md", "可选 notes.md，guide.md 非必需", "guide.md must not exist"]) {
    assert.deepEqual(deliverables([item], ["notes.md", "guide.md"]), {}, item);
  }
});

test("中文文件紧邻动词或连词时也要核对完整路径与原授权", () => {
  const docs = ["指南.md", "说明.md"];
  for (const item of ["交付指南.md 和说明.md", "交付指南.md和说明.md", "新增指南.md、说明.md",
    "请新增指南.md及说明.md", "交付 指南.md 与 说明.md", "Deliver 指南.md and 说明.md"]) {
    assert.deepEqual(deliverables([item], docs), { AC1: docs }, item);
    assert.throws(() => deliverables([item], ["指南.md"]), /AC1.*--file.*"说明\.md"/, item);
    assert.deepEqual(deliverables([item], ["指南.md"], { afterReview: true }), { AC1: docs }, item);
  }
  for (const item of ["新增指南.md，包含使用说明", "请新增指南.md", "指南.md 必须存在。", "交付 docs/指南.md"]) {
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*指南\.md/, item);
  }
  for (const item of ["个人说明.md", "参考提纲.md", "可选新增指南.md", "不必交付指南.md和说明.md",
    "指南.md或说明.md", "无需修改指南.md 和说明.md", "请勿修改指南.md 和说明.md"]) {
    assert.deepEqual(deliverables([item], docs), {}, item);
  }
  assert.throws(() => deliverables(["新增个人说明.md"], docs), /--file.*"个人说明\.md"/);
});

test("紧邻中文的路径保留数字、路由、链接目标和命名的一部分", () => {
  for (const [item, paths] of [
    ["交付指南.md和说明2.md", ["指南.md", "说明2.md"]],
    ["交付指南.md、和谐.md", ["指南.md", "和谐.md"]],
    ["请新增./指南.md", ["指南.md"]],
    ["交付指南.md并提供说明.md", ["指南.md", "说明.md"]],
    ["交付指南.md及可选说明.md", ["指南.md"]],
    ["交付[标签.md](./指南.md)", ["指南.md"]],
    ["交付docs/(tabs)/[id]/说明.md", ["docs/(tabs)/[id]/说明.md"]],
  ]) {
    assert.deepEqual(deliverables([item], [...paths, "标签.md"]), { AC1: paths }, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: paths }, item);
  }
  for (const name of ["文件说明.md", "新增记录.md", "和谐.md"]) {
    const paths = ["指南.md", name];
    assert.deepEqual(deliverables(["交付指南.md 和" + name], paths), { AC1: paths });
  }
});

test("逐项声明按验收顺序生效，不能缩小已识别的交付要求或推翻排除项", () => {
  const criteria = ["输出符合要求", "新增 guide.md", "交付 result.txt，notes.md 可选"];
  const writable = ["result.txt", "guide.md", "notes.md", "docs/指南.md"];
  const declared = { AC3: ["docs/指南.md", "result.txt"], AC1: ["result.txt"] };
  const effective = deliverables(criteria, writable, { declared });
  assert.deepEqual(effective, { AC1: ["result.txt"], AC2: ["guide.md"], AC3: ["docs/指南.md", "result.txt"] });
  assert.deepEqual(Object.keys(effective), ["AC1", "AC2", "AC3"]);
  assert.throws(() => deliverables(criteria, writable, { declared: { AC4: ["notes.md"] } }), /AC4/);
  assert.throws(() => deliverables(criteria, writable, { declared: { AC2: ["result.txt"] } }), /AC2.*guide\.md/);
  for (const item of ["交付 result.txt，notes.md 可选", "交付 result.txt，可选 notes.md",
    "交付 result.txt，无需修改 notes.md", "Deliver result.txt, notes.md (optional)",
    "Deliver result.txt without changing notes.md", "Write result.txt; do not create notes.md"]) {
    assert.throws(() => deliverables([item], writable, { declared: { AC1: ["result.txt", "notes.md"] } }),
      /AC1.*notes\.md/, item);
  }
});

test("补确认按原范围区分文件引用、明确的交付要求与局部可选项", () => {
  const criteria = ["result.txt 的内容为 OK", "输出结果即可", "可选 notes.md，`guide.md` 必须存在。", "不必新增指南.md"];
  assert.deepEqual(deliverables(criteria, ["result.txt"], { afterReview: true }),
    { AC1: ["result.txt"], AC3: ["guide.md"] });
  assert.deepEqual(deliverables(criteria.slice(0, 2), []), {});
  assert.deepEqual(deliverables(["交付 `README`", "Deliver [License](LICENSE)", "返回 `OK`", "可选 `NOTICE`"],
    ["README", "LICENSE", "NOTICE"], { afterReview: true }), { AC1: ["README"], AC2: ["LICENSE"] });
});

test("显式声明可消解逗号后仅靠前项推断的可选语义，不能覆盖明确排除", () => {
  const writable = ["notes.md", "guide.md"];
  const declared = { AC1: ["guide.md"] };
  assert.deepEqual(deliverables(["可选 notes.md，guide.md"], writable, { declared }), declared);
  for (const item of ["请勿修改 notes.md，guide.md", "不能交付 notes.md 和 guide.md", "可选 notes.md，guide.md 可选",
    "无需修改 notes.md 和 guide.md", "Do not modify notes.md, guide.md", "Optional notes.md and guide.md"]) {
    assert.throws(() => deliverables([item], writable, { declared }), /AC1.*guide\.md/, item);
  }
});

test("局部括注后紧邻连词的路径仍属于原交付清单", () => {
  const paths = ["result.txt", "notes.md", "guide.md"];
  const declared = { AC1: ["result.txt", "guide.md"] };
  for (const item of ["交付 result.txt、notes.md（可选）和guide.md。",
    "交付 `result.txt`、`notes.md`（可选）和`guide.md`。", "交付 result.txt、notes.md (optional) 及guide.md。",
    "交付 result.txt、notes.md（不必修改）与guide.md。", "交付 result.txt、notes.md 可选和guide.md。",
    "交付 result.txt、notes.md（不要修改）以及guide.md。", "交付 result.txt（不要修改 notes.md）和guide.md。",
    "交付 `result.txt`（不用修改 `notes.md` 和 `extra.md`）和`guide.md`。",
    "交付 result.txt (do not edit notes.md) 和guide.md。"]) {
    const inferred = deliverables([item], paths);
    assert.deepEqual(inferred, declared, item);
    assert.deepEqual(deliverables([item], paths, { declared }), declared, item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt"] } }), /AC1.*guide\.md/, item);
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*guide\.md/, item);
    assert.deepEqual(deliverables([item], ["result.txt"], { afterReview: true }), declared, item);
    const evidence = { criteria: [item], files, deliverables: inferred };
    assert.throws(() => green({ AC1: result }, evidence), /AC1.*guide\.md/, item);
    assert.deepEqual(green({ AC1: [result, guide] }, evidence).locations, { AC1: [1, 2] });
  }
  for (const name of ["说明.md", "和谐.md", "使用 指南.md"]) {
    const docs = ["结果.txt", name];
    assert.deepEqual(deliverables(["交付结果.txt、备注.md（可选）和" + name], docs), { AC1: docs });
    assert.deepEqual(deliverables(["交付结果.txt（请勿修改 备注.md）和" + name], docs), { AC1: docs });
  }
});

test("后一分句的并列必交条件覆盖整组文件，不继承可选或排除前缀", () => {
  const paths = ["result.txt", "notes.md", "guide.md", "extra.md"];
  const declared = { AC1: ["result.txt", "guide.md", "extra.md"] };
  for (const item of ["交付 result.txt，可选 notes.md，guide.md 和 extra.md 都必须存在。",
    "交付 `result.txt`，可选 `notes.md`，`guide.md` 和 `extra.md` 必须存在。",
    "交付 result.txt，可选 notes.md，guide.md、extra.md 均须交付。",
    "交付 result.txt，可选 notes.md，guide.md 与 extra.md 均需交付。",
    "交付 result.txt，可选 notes.md，guide.md，extra.md 都必须存在。",
    "交付 result.txt，可选 notes.md，guide.md以及extra.md（都必须存在）。",
    "交付 result.txt，请勿修改 notes.md，guide.md和extra.md都必须存在。",
    "Deliver result.txt, optional notes.md, guide.md and extra.md must both exist.",
    "Deliver result.txt, optional notes.md, guide.md and extra.md are required."]) {
    const inferred = deliverables([item], paths);
    assert.deepEqual(inferred, declared, item);
    assert.deepEqual(deliverables([item], paths, { declared }), declared, item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt"] } }), /AC1.*guide\.md/, item);
    for (const missing of ["guide.md", "extra.md"]) {
      const test = error => error.message.includes(missing);
      assert.throws(() => deliverables([item], paths.filter(name => name !== missing)), test, item);
      assert.throws(() => deliverables([item], paths, {
        declared: { AC1: declared.AC1.filter(name => name !== missing) },
      }), test, item);
    }
    assert.deepEqual(deliverables([item], ["result.txt"], { afterReview: true }), declared, item);
    const evidence = { criteria: [item], files: { ...files, "extra.md": "Additional info" }, deliverables: inferred };
    assert.throws(() => green({ AC1: [result, guide] }, evidence), /AC1.*extra\.md/, item);
    assert.deepEqual(green({ AC1: [result, guide, "extra.md:1 Extra"] }, evidence).locations, { AC1: [1, 2, 1] });
  }
  for (const phrase of ["可选 notes.md 和guide.md", "请勿修改 notes.md 和guide.md", "可选 notes.md、guide.md",
    "notes.md 和 guide.md 都可选", "notes.md 与 guide.md 都不需要交付",
    "Optional notes.md and guide.md", "Do not modify notes.md and guide.md", "notes.md and guide.md are optional"]) {
    const item = phrase + "，result.txt 和 extra.md 都必须存在。";
    assert.deepEqual(deliverables([item], paths), { AC1: ["result.txt", "extra.md"] }, item);
    assert.throws(() => deliverables([item], paths, { declared }), /AC1.*guide\.md/, item);
  }
});

test("括注的显式复数限定作用于同组文件，单项括注不能改掉其他要求", () => {
  const writable = ["result.txt", "guide.md"];
  for (const item of ["交付 result.txt 和 guide.md（均可选）。", "交付 `result.txt` 和 `guide.md`（都不需要交付）。",
    "Deliver result.txt and guide.md (both optional)."]) {
    assert.deepEqual(deliverables([item], writable), {}, item);
    assert.deepEqual(deliverables([item], []), {}, item);
    for (const path of writable) {
      assert.throws(() => deliverables([item], writable, { declared: { AC1: [path] } }), /AC1.*冲突/, item);
    }
  }
  assert.deepEqual(deliverables(["交付 result.txt 和 guide.md（可选）。"], writable), { AC1: ["result.txt"] });
});

test("明确交付的无扩展名文件与链接也要逐份取得授权", () => {
  for (const [item, paths] of [
    ["交付 result.txt 和 `README`。", ["result.txt", "README"]],
    ["交付 result.txt、`docs/usage` 和 `LICENSE`。", ["result.txt", "docs/usage", "LICENSE"]],
    ["交付 result.txt、[指南](docs/usage) 和 `LICENSE`。", ["result.txt", "docs/usage", "LICENSE"]],
    ["交付 [说明](./README#usage)", ["README"]],
    ["新增文件 `COPYING`", ["COPYING"]],
    ["创建文件 README", ["README"]],
    ["交付文件README。", ["README"]],
    ["交付 result.txt（无需修改 `NOTICE`）和`LICENSE`。", ["result.txt", "LICENSE"]],
    ["Create a file named LICENSE.", ["LICENSE"]],
    ["交付 `用户指南`", ["用户指南"]],
    ["Deliver `MANUAL` and [Info](docs/info)", ["MANUAL", "docs/info"]],
    ["文件 `README` 必须存在。", ["README"]],
    ["文件 README 和文件 LICENSE 都必须存在。", ["README", "LICENSE"]],
    ["文件 README 和 LICENSE 必须都存在。", ["README", "LICENSE"]],
  ]) {
    const declared = { AC1: paths };
    assert.deepEqual(deliverables([item], paths), declared, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), declared, item);
    for (const missing of paths) {
      const selected = paths.filter(path => path !== missing);
      assert.throws(() => deliverables([item], selected), error => error.message.includes("--file") &&
        error.message.includes(JSON.stringify(missing)), item);
      if (selected.length) assert.throws(() => deliverables([item], paths, { declared: { AC1: selected } }),
        error => error.message.includes("遗漏") && error.message.includes(JSON.stringify(missing)), item);
    }
  }
});

test("函数调用、输出文本、外部链接和可选的无扩展名文件不会要求扩大范围", () => {
  for (const item of ["Create `getResult()`", "Create `getResult(value)`", "输出 `OK`", "返回 `YES` 或 `NO`",
    "字段 `status` 必须存在", "The field `id` must exist.", "输出 `OK` 不能为空", "Add `name` to the object",
    "Write `OK` to result.txt", "Write \"Hello\" into result.txt.", "创建字段 `status`", "创建一个文件用于说明",
    "Create a file for each user.", "参考 `docs/usage`", "阅读 [说明](docs/usage)", "交付 [链接](https://example.org/docs)",
    "无需创建文件 `LICENSE`", "可选交付 `README`", "Deliver `docs/usage` (optional)", "Deliver README or LICENSE"]) {
    assert.deepEqual(deliverables([item], []), {}, item);
  }
});

test("必交条件按语气作用于分句，不依赖内容动词或复数标记位置", () => {
  const paths = ["result.txt", "notes.md", "guide.md", "extra.md"];
  for (const [item, group] of [
    ["交付 result.txt，可选 notes.md，guide.md 和 extra.md 必须都存在。", true],
    ["交付 result.txt，可选 notes.md，guide.md 和 extra.md 都要交付。", true],
    ["交付 result.txt，可选 notes.md，guide.md 要包含示例。"],
    ["交付 result.txt，可选 notes.md，guide.md 与 extra.md（必须均写明版本）。", true],
    ["交付 `result.txt`，可选 `notes.md`，`guide.md` 必须包含示例。"],
    ["交付 result.txt，无需修改 notes.md，[指南](guide.md) 需要说明如何运行。"],
    ["交付 result.txt，可选 notes.md，guide.md 应明确标注版本。"],
    ["交付 result.txt，可选 notes.md，guide.md 不能缺少。"],
    ["交付 result.txt，可选 notes.md，guide.md 不能为空。"],
    ["交付 result.txt，可选 notes.md，guide.md 不能存在错误。"],
    ["交付 result.txt，可选 notes.md，guide.md 必须说明如何打开 `result.txt`。"],
    ["交付 result.txt，可选 notes.md，guide.md 必须包含 result.txt 的用法。"],
    ["交付 result.txt，可选 notes.md，guide.md 必须引用 extra.md 的用法。"],
    ["Deliver result.txt, optional notes.md, guide.md must document [source](extra.md)."],
    ["Deliver result.txt, optional notes.md, guide.md must contain a usage example."],
    ["Deliver result.txt, optional notes.md, guide.md and extra.md shall document installation.", true],
    ["Deliver result.txt, optional notes.md, guide.md must not be empty."],
  ]) {
    const expected = { AC1: group ? ["result.txt", "guide.md", "extra.md"] : ["result.txt", "guide.md"] };
    assert.deepEqual(deliverables([item], paths), expected, item);
    assert.deepEqual(deliverables([item], paths, { declared: expected }), expected, item);
    assert.deepEqual(deliverables([item], ["result.txt"], { afterReview: true }), expected, item);
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*guide\.md/, item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏.*guide\.md/, item);
  }
});

test("有文件指示的无扩展名路径保留其后置要求，未选时不能跳过", () => {
  for (const [name, phrase] of [["README", "文件 README 必须存在"], ["docs/notice", "文件 docs/notice 需写明用法"],
    ["README", "文件 README必须存在"], ["README", "文件README必须存在"], ["docs/notice", "文件 docs/notice（必须存在）"],
    ["LICENSE", "文件 LICENSE 必须包含安装示例"], ["NOTICE", "the file NOTICE must document the license"]]) {
    const item = "交付 result.txt，" + phrase + "。";
    const paths = ["result.txt", name];
    assert.throws(() => deliverables([item], ["result.txt"]), error =>
      /AC1.*--file/.test(error.message) && error.message.includes(JSON.stringify(name)), item);
    assert.deepEqual(deliverables([item], ["result.txt"], { afterReview: true }), { AC1: paths }, item);
    assert.deepEqual(deliverables([item], paths), { AC1: paths }, item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏/, item);
  }
});

test("禁止存在或创建和局部可选均不能被本项声明覆盖，只有明确禁止传给写入检查", () => {
  const paths = ["result.txt", "guide.md"];
  for (const [restriction, hard] of [
    ["guide.md 不能存在", true], ["guide.md 不得存在", true], ["guide.md 禁止创建", true],
    ["guide.md 不要创建", true],
    ["guide.md 不能存在于项目里", true], ["guide.md 不可以存在", true], ["guide.md 不允许存在", true],
    ["guide.md must not exist in the project", true], ["guide.md cannot exist", true], ["guide.md mustn't exist", true],
    ["guide.md must not be created in this repository", true], ["禁止创建 guide.md（可选）", true],
    ["guide.md 必须不存在", true], ["禁止创建 guide.md", true], ["请勿新建 guide.md", true],
    ["guide.md must not exist", true], ["guide.md must not be created", true], ["Do not create guide.md", true],
    ["guide.md 是可选的"], ["guide.md（可选）"], ["guide.md 无需修改"], ["guide.md must remain unchanged"],
    ["guide.md must not be modified"], ["Do not modify guide.md"], ["可选新增 guide.md"],
    ["guide.md 不要修改"],
    ["guide.md 不是必须的"], ["guide.md 不应该被修改"], ["guide.md 必须保持不变"],
  ]) {
    const item = "交付 result.txt，" + restriction + "。";
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], paths, { forbidden }), { AC1: ["result.txt"] }, item);
    assert.deepEqual([...forbidden], hard ? [["guide.md", "AC1"]] : [], item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: paths } }), /AC1.*冲突.*guide\.md/, item);
    if (!hard) {
      const declared = { AC2: ["guide.md"] };
      assert.deepEqual(deliverables([item, "交付文档。"], paths, { declared }), required, item);
      assert.deepEqual(deliverables([item, "交付 guide.md。"], paths), required, item);
    }
  }
});

test("紧接下一操作的动词只约束后一项", () => {
  for (const item of ["可选 notes.md 必须交付 guide.md。", "Optional notes.md must create guide.md.",
    "可选 notes.md（必须交付 guide.md）。", "可选 notes.md，应创建 guide.md。"]) {
    assert.deepEqual(deliverables([item], ["guide.md", "notes.md"]), { AC1: ["guide.md"] }, item);
    assert.throws(() => deliverables([item], []), /AC1.*--file.*guide\.md/, item);
  }
});

test("前项可选不能掩盖新分句中语义不清的正文", () => {
  for (const item of ["可选 notes.md，guide.md 写清如何安装。", "可选 notes.md，guide.md 和 extra.md 各写一份。",
    "Optional notes.md, guide.md describes installation."]) {
    assert.throws(() => deliverables([item], []), /AC1.*拆分/, item);
    assert.throws(() => deliverables([item], ["notes.md", "guide.md", "extra.md"]), /AC1.*拆分/, item);
  }
});

test("明确禁止与整份交付清单核对，声明和自动识别都不受验收顺序影响", () => {
  const paths = ["result.txt", "guide.md", "extra.md"];
  const block = "交付 result.txt，guide.md 不得存在。";
  const doc = "交付文档。";
  const need = "交付 guide.md。";
  assert.throws(() => deliverables([block, doc], paths, { declared: required }), /AC2.*AC1.*冲突.*guide\.md/);
  assert.throws(() => deliverables([doc, block], paths, { declared: { AC1: ["guide.md"] } }), /AC1.*AC2.*冲突.*guide\.md/);
  assert.throws(() => deliverables([block, need], paths), /AC2.*AC1.*冲突.*guide\.md/);
  assert.throws(() => deliverables([need, block], paths), /AC1.*AC2.*冲突.*guide\.md/);
  assert.throws(() => deliverables([block + need], paths), /AC1.*冲突.*guide\.md/);
  for (const phrase of ["Do not create guide.md and extra.md", "guide.md 与 extra.md 都禁止创建",
    "禁止创建 guide.md 或 extra.md", "guide.md 或 extra.md 均不得存在"]) {
    const forbidden = new Map();
    assert.deepEqual(deliverables([phrase], [], { forbidden }), {}, phrase);
    assert.deepEqual([...forbidden], [["guide.md", "AC1"], ["extra.md", "AC1"]], phrase);
  }
  const forbidden = new Map();
  assert.deepEqual(deliverables(["guide.md 或 extra.md 二选一", need], paths, { forbidden }), { AC2: ["guide.md"] });
  assert.equal(forbidden.size, 0);
});

test("文件标记保留整组无扩展名路径，位置、空格和后置条件不影响授权", () => {
  for (const [phrase, names] of [
    ["文件 README和LICENSE 必须存在", ["README", "LICENSE"]],
    ["文件 README 和 LICENSE 必须存在", ["README", "LICENSE"]],
    ["文件 docs/notice以及文件 LICENSE 中都必须包含示例", ["docs/notice", "LICENSE"]],
    ["文件 README与docs/notice、LICENSE 都需要说明用法", ["README", "docs/notice", "LICENSE"]],
    ["文件 README 中必须包含示例", ["README"]],
    ["文件 README中必须包含示例", ["README"]],
    ["文件 docs/notice 的内容必须包括示例", ["docs/notice"]],
    ["文件 README 的第一节必须说明安装方法", ["README"]],
    ["文件 README 里的内容不应出现错误", ["README"]],
    ["文件 `README` 里需要写明安装步骤", ["README"]],
    ["文件 [指南](docs/notice) 内须列出版本", ["docs/notice"]],
  ]) {
    const item = "交付 result.txt，" + phrase + "。";
    const paths = ["result.txt", ...names];
    const declared = { AC1: paths };
    const omit = { AC1: ["result.txt"] };
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file/, item);
    assert.throws(() => deliverables([item], ["result.txt"], { declared: omit }), /AC1.*--file/, item);
    assert.throws(() => deliverables([item], paths, { declared: omit }), /AC1.*遗漏/, item);
    assert.deepEqual(deliverables([item], paths), declared, item);
    assert.deepEqual(deliverables([item], paths, { declared }), declared, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), declared, item);
    assert.deepEqual(deliverables([phrase], [], { afterReview: true }), { AC1: names }, phrase);
    for (const missing of names) {
      const selected = paths.filter(path => path !== missing);
      assert.throws(() => deliverables([item], selected), e => e.message.includes(JSON.stringify(missing)), item);
    }
  }
  for (const item of ["创建一个文件用于说明", "Create a file for each user.", "Create a file containing sample data.",
    "字段 `status` 中必须包含示例", "输出 `OK`", "Return `YES` or `NO`", "Read the file README as input.",
    "读取文件 README 作为输入", "文件 README 和 LICENSE 均可选", "文件 README 或 LICENSE 二选一"]) {
    assert.deepEqual(deliverables([item], []), {}, item);
  }
  for (const item of ["读取文件 README 作为输入", "Read the file README as input.", "文件 README 和 LICENSE 均可选",
    "文件 README 或 LICENSE 二选一"]) {
    assert.deepEqual(deliverables([item], ["README", "LICENSE"]), {}, item);
  }
});

test("禁止动作逐个作用于同一文件或文件组，前置、后置、括注和尾注保持一致", () => {
  for (const [phrase, group] of [
    ["guide.md 不得创建或修改"], ["guide.md 不得修改和创建"], ["guide.md 不能被创建或修改"], ["guide.md 不得修改或是创建"],
    ["guide.md 不得存在（旧版已废弃）"], ["guide.md 不能存在 (旧版)"], ["guide.md（禁止生成或更新）"],
    ["guide.md 不得存在（旧版 v1.0，已废弃）"], ["guide.md 不得存在（旧版（已废弃））"],
    ["guide.md 不得存在（说明见 source.md）"], ["guide.md must not exist (deprecated, see v1.0)"],
    ["禁止创建或修改 guide.md"], ["请勿新建和修改 `guide.md`"], ["禁止修改或创建guide.md"],
    ["guide.md（旧版）不得存在"], ["请不要创建或修改 guide.md"], ["Please do not create or modify guide.md"],
    ["不得在项目中创建 guide.md"], ["guide.md 不得在项目中存在"], ["guide.md 不得出现于项目内"],
    ["Do not create or modify guide.md"], ["guide.md must not be modified or created"],
    ["guide.md must not exist (retired)"], ["guide.md 与 extra.md 都不得修改或创建", true],
    ["禁止创建或修改 guide.md 和 extra.md", true], ["guide.md and extra.md must not be created or modified", true],
  ]) {
    const item = "交付 result.txt，" + phrase + "。";
    const names = group ? ["guide.md", "extra.md"] : ["guide.md"];
    const paths = ["result.txt", ...names];
    for (const selected of [paths, ["result.txt"]]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], selected, { forbidden }), { AC1: ["result.txt"] }, item);
      assert.deepEqual([...forbidden], names.map(path => [path, "AC1"]), item);
    }
    for (const name of names) {
      assert.throws(() => deliverables([item, "交付文档"], paths, { declared: { AC2: [name] } }), /AC2.*AC1.*冲突/, item);
      assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt", name] } }), /AC1.*冲突/, item);
    }
  }
});

test("文件本身与内容质量约束分开判断，不明的否定条件提示拆分", () => {
  for (const predicate of ["不得存在错误", "中不得存在多余空行", "的内容不能存在错误（必须检查）", "不得出现多余空格",
    "不能缺少安装示例", "不能为空", "must not be empty", "must not contain invalid examples"]) {
    const item = "交付 result.txt，可选 notes.md，guide.md " + predicate + "。";
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], [], { afterReview: true, forbidden }), { AC1: ["result.txt", "guide.md"] }, item);
    assert.equal(forbidden.size, 0, item);
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*guide\.md/, item);
  }
  for (const predicate of ["不得修改或更新", "不必修改", "must not be modified or changed"]) {
    const item = "交付 result.txt，guide.md " + predicate + "。";
    const forbidden = new Map();
    assert.deepEqual(deliverables([item, "交付 guide.md"], ["result.txt", "guide.md"], { forbidden }), required, item);
    assert.equal(forbidden.size, 0, item);
  }
  assert.throws(() => deliverables(["交付 result.txt，guide.md 不得处理。"], ["result.txt", "guide.md"]),
    /AC1.*guide\.md.*拆分/);
  assert.throws(() => deliverables(["交付 result.txt，禁止处理 guide.md。"], ["result.txt", "guide.md"]),
    /AC1.*guide\.md.*拆分/);
  assert.throws(() => deliverables(["交付 result.txt，guide.md 不得修改或另行处理。"], ["result.txt", "guide.md"]),
    /AC1.*guide\.md.*拆分/);
});

test("禁令括注中明确引用的可写文件不因此变成必交文件", () => {
  const paths = ["result.txt", "guide.md", "notes.md"];
  for (const phrase of ["guide.md 不得存在（旧版说明见 `notes.md`）", "guide.md must not exist (see notes.md)"]) {
    const item = "交付 result.txt，" + phrase + "。";
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], paths, { forbidden }), { AC1: ["result.txt"] }, item);
    assert.deepEqual([...forbidden], [["guide.md", "AC1"]], item);
  }
  assert.deepEqual(deliverables(["交付 result.txt，guide.md 不得存在（另需创建 notes.md）。"], paths),
    { AC1: ["result.txt", "notes.md"] });
});

test("文件标记穿过局部限定继续约束并列路径，未选后项时不能从预览消失", () => {
  const paths = ["result.txt", "README", "LICENSE"];
  const expected = { AC1: ["result.txt", "LICENSE"] };
  for (const detail of ["（可选）", " (optional) ", "（无需修改）", "（可选，仅供参考）", "（旧版）（可选）", " **可选** "]) {
    for (const join of ["和 ", " 和 ", "和", "以及", "、", " 与 ", " and "]) {
      const item = "交付 result.txt，文件 README" + detail + join + "LICENSE 必须存在。";
      for (const selected of [["result.txt"], ["result.txt", "README"]]) {
        assert.throws(() => deliverables([item], selected), /AC1.*--file.*LICENSE/, item);
        assert.throws(() => deliverables([item], selected, { declared: { AC1: ["result.txt"] } }), /AC1.*--file.*LICENSE/, item);
        assert.deepEqual(deliverables([item], selected, { afterReview: true }), expected, item);
      }
      assert.deepEqual(deliverables([item], paths), expected, item);
      assert.deepEqual(deliverables([item], paths, { declared: expected }), expected, item);
      assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏.*LICENSE/, item);
    }
  }
});

test("并列要求中的空白、软换行和强调格式不改变正负语气", () => {
  const paths = ["result.txt", "notes.md", "guide.md", "extra.md"];
  const expected = { AC1: ["result.txt", "guide.md", "extra.md"] };
  for (const gap of [" ", "  ", "\t", "　", "\n  "]) {
    for (const [text, banned] of [
      ["guide.md 和 extra.md 都" + gap + "不得创建", true],
      ["guide.md 和 extra.md（均" + gap + "**不得**存在）", true],
      ["guide.md 和 extra.md（绝对都" + gap + "不得存在）", true],
      ["guide.md and extra.md must" + gap + "not" + gap + "be created", true],
      ["请勿修改 notes.md，guide.md 和 extra.md 都" + gap + "必须存在"],
      ["可选 notes.md，guide.md 与 extra.md 均" + gap + "_需交付_"],
      ["可选 notes.md，guide.md 和 extra.md 都" + gap + "不能存在错误"],
    ]) {
      const ac = acceptanceCriteria("## 验收标准\n- [ ] 交付 result.txt，" + text + "。\n", { includeContinuations: true });
      const forbidden = new Map();
      const plan = banned ? { AC1: ["result.txt"] } : expected;
      assert.deepEqual(deliverables(ac, paths, { forbidden }), plan, text);
      assert.deepEqual([...forbidden.keys()], banned ? paths.slice(2) : [], text);
      assert.deepEqual(deliverables(ac, paths, { declared: plan }), plan, text);
      assert.deepEqual(deliverables(ac, ["result.txt"], { afterReview: true }), plan, text);
      if (banned) {
        for (const item of paths.slice(2)) {
          assert.throws(() => deliverables([...ac, "交付文档"], paths, { declared: { AC2: [item] } }), /AC2.*AC1.*冲突/, text);
        }
      } else {
        assert.throws(() => deliverables(ac, ["result.txt"]), /AC1.*--file.*guide\.md/, text);
        assert.throws(() => deliverables(ac, paths, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏/, text);
      }
    }
  }
});

test("语气词或说明不掩盖明确禁令和局部可选，要求正文中的可选参数仍是内容", () => {
  const paths = ["result.txt", "guide.md"];
  for (const [qualifier, hard] of [
    ["绝对不得存在", true], ["在项目中 不得生成", true], ["一定不要创建", true], ["必须 不存在", true],
    ["（旧版 v1.0，已废弃）绝对不得存在", true], ["（一律 **禁止创建**，详见上文）", true],
    ["（可选，仅供参考）"], ["（仅供参考，可选）"], ["(optional, for reference)"], ["（可选）"],
    ...["*", "**", "_", "__"].flatMap(mark => [[mark + "不得存在" + mark, true], [mark + "可选" + mark]]),
  ]) {
    const item = "交付 result.txt，guide.md " + qualifier + "。";
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], paths, { forbidden }), { AC1: ["result.txt"] }, item);
    assert.deepEqual([...forbidden.keys()], hard ? ["guide.md"] : [], item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: paths } }), /AC1.*冲突/, item);
    if (!hard) assert.deepEqual(deliverables([item, "交付 guide.md"], paths), required, item);
  }
  for (const term of ["必须包含可选参数", "必须说明如何禁止创建文件", "不得存在错误", "的正文不得含有空白行"]) {
    const item = "交付 result.txt，guide.md " + term + "。";
    assert.deepEqual(deliverables([item], paths), { AC1: paths }, item);
    assert.throws(() => deliverables([item], ["result.txt"], { declared: { AC1: paths } }), /AC1.*--file.*guide\.md/, item);
  }
  const path = "docs/__User  Guide__.md";
  const item = "交付 `" + path + "` **必须**存在，guide.md **可选**。";
  assert.deepEqual(deliverables([item], [path, ...paths]), { AC1: [path] });
  assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: [path] });
});

test("文件标记只在并列文件间延续，不能把并列动作和内容当作额外文件", () => {
  for (const item of ["文件 README 和 LICENSE 不得创建和修改", "文件 README 与 LICENSE 禁止修改、创建",
    "文件 README 和 LICENSE must not be created and modified"]) {
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], [], { afterReview: true, forbidden }), {}, item);
    assert.deepEqual([...forbidden.keys()], ["README", "LICENSE"], item);
  }
  for (const item of ["文件 README 中必须包含用法和示例", "文件 README 的内容必须包含使用和安装说明",
    "文件 README 中必须包含 OK 和 ERROR", "文件 README 必须解释 BEGIN 和 END"]) {
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: ["README"] }, item);
  }
  for (const item of ["文件 README 必须存在和 LICENSE 必须存在", "文件 README 必须存在和 notice 也要交付"]) {
    const next = item.includes("LICENSE") ? "LICENSE" : "notice";
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: ["README", next] }, item);
  }
});

test("函数、测试对象、字段和选项不因行内代码或同名授权变成交付文件", () => {
  const expected = { AC1: ["result.txt"] };
  for (const phrase of [
    "新增 `parseConfig` 单测覆盖空输入", "新增 `--mode current` 选项", "新增 `--quiet` 参数", "新增 `parseConfig` 函数",
    "新增 `parseConfig` 和 `loadConfig` 单元测试", "字段 `parseConfig` 和 `loadConfig` 必须存在",
    "新增字段 `parseConfig`", "Create `parseConfig` unit tests", "Create the `--quiet` flag",
    "Add the `parseConfig` field", "The field `parseConfig` must exist", "Create a function named `parseConfig`",
  ]) {
    const item = "交付 result.txt，" + phrase + "。";
    for (const paths of [["result.txt"], ["result.txt", "parseConfig.test.mjs"],
      ["result.txt", "parseConfig", "loadConfig", "--mode current", "--quiet"]]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], paths, { forbidden }), expected, item);
      assert.deepEqual([...forbidden], [], item);
      assert.deepEqual(deliverables([item], paths, { declared: expected }), expected, item);
      assert.deepEqual(deliverables([item], paths, { afterReview: true }), expected, item);
    }
  }
});

test("同名文件、路径和显式并列交付仍然逐份核对授权与声明", () => {
  for (const [phrase, names] of [
    ["新增文件 `parseConfig`", ["parseConfig"]], ["交付 `parseConfig`", ["parseConfig"]],
    ["交付 `parseConfig` 和 `loadConfig`", ["parseConfig", "loadConfig"]],
    ["文件 `parseConfig` 必须存在", ["parseConfig"]], ["新增文件 `--quiet`", ["--quiet"]],
    ["新增 `tests/parseConfig` 测试文件", ["tests/parseConfig"]], ["新增 `parseConfig.test.mjs` 单测", ["parseConfig.test.mjs"]],
  ]) {
    const item = "交付 result.txt，" + phrase + "。";
    const full = ["result.txt", ...names];
    assert.deepEqual(deliverables([item], full), { AC1: full }, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: full }, item);
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file/, item);
    assert.throws(() => deliverables([item], full, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏/, item);
  }
});

test("说明禁令是文档内容要求，不能豁免文档或把它列入禁止清单", () => {
  for (const [clause, grouped] of [
    ["guide.md 必须列出哪些字段不得修改"], ["可选 notes.md，guide.md 必须说明如何禁止修改"],
    ["可选 notes.md，guide.md 与 extra.md 必须标明哪些条目不得创建", true],
    ["guide.md 和 extra.md 均需解释哪些文件不能存在", true], ["guide.md 必须说明如何禁止创建"],
    ["guide.md 应该解释哪些文件不得存在"], ["guide.md 必须列出 `mode` 字段不得修改的条件"],
    ["guide.md must list which fields must not be modified"],
    ["guide.md and extra.md shall explain which files must not exist", true],
    ["guide.md must describe how to prevent updates"],
  ]) {
    const item = "交付 result.txt，" + clause + "。";
    const paths = ["result.txt", "guide.md", "extra.md", "notes.md", "mode"];
    const expected = { AC1: grouped ? ["result.txt", "guide.md", "extra.md"] : ["result.txt", "guide.md"] };
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], paths, { forbidden }), expected, item);
    assert.deepEqual([...forbidden], [], item);
    assert.deepEqual(deliverables([item], paths, { declared: expected }), expected, item);
    assert.deepEqual(deliverables([item], ["result.txt"], { afterReview: true }), expected, item);
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*guide\.md/, item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏.*guide\.md/, item);
    const evidence = { criteria: [item], files, deliverables: expected };
    assert.throws(() => green({ AC1: result }, evidence), /AC1.*guide\.md/, item);
  }
});

test("输入条件与其他行为的否定不决定文件去留，直接约束文件时仍要核对", () => {
  const paths = ["result.txt", "schema.yaml", "config.json", "input.json", "guide.md"];
  const expected = { AC1: ["result.txt"] };
  for (const clause of [
    "清单不可用时 `schema.yaml` 保持不变", "缺失 config.json、仅草稿或撤权不能触发后续动作",
    "输入文件 `schema.yaml` 只读（回归检查，不得误判为可写）", "校验读取 `input.json` 时的行为（不能只测返回值）",
    "When the list cannot be loaded, schema.yaml must remain unchanged",
    "Missing config.json must not trigger a write", "Read input.json as input (do not check only the exit code)",
  ]) {
    const item = "交付 result.txt，" + clause + "。";
    for (const selected of [paths, ["result.txt"]]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], selected, { forbidden }), expected, item);
      assert.deepEqual([...forbidden], [], item);
      assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
      assert.deepEqual(deliverables([item], selected, { afterReview: true }), expected, item);
    }
  }
  for (const clause of ["guide.md 必须不存在", "文件 `guide.md` 不得创建", "清单不可用时禁止创建 guide.md",
    "禁止在临时目录创建 guide.md", "guide.md must not exist", "Do not create guide.md"]) {
    const forbidden = new Map();
    const item = "交付 result.txt，" + clause + "。";
    assert.deepEqual(deliverables([item], paths, { forbidden }), expected, item);
    assert.deepEqual([...forbidden], [["guide.md", "AC1"]], item);
    assert.throws(() => deliverables([item, "交付文档"], paths, { declared: { AC2: ["guide.md"] } }), /冲突/, item);
  }
  assert.throws(() => deliverables(["禁止处理 guide.md"], paths), /AC1.*guide\.md.*拆分/);
  assert.throws(() => deliverables(["guide.md 不得修改"], paths, { declared: { AC1: ["guide.md"] } }), /冲突/);
});

test("并列中的测试对象不覆盖先前明确要求的文件，显式文件名仍可与符号同名", () => {
  const paths = ["result.txt", "README", "parseConfig"];
  const expected = { AC1: ["result.txt", "README"] };
  for (const phrase of ["交付 `README` 和 `parseConfig` 单测", "交付文件 `README` 和 `parseConfig` 单测",
    "Deliver `README` and `parseConfig` unit tests", "新增 `README` 测试文件", "Create `README` test file"]) {
    const item = "交付 result.txt，" + phrase + "。";
    assert.deepEqual(deliverables([item], paths), expected, item);
    assert.deepEqual(deliverables([item], ["result.txt"], { afterReview: true }), expected, item);
    assert.throws(() => deliverables([item], ["result.txt", "parseConfig"]), /AC1.*--file.*README/, item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏.*README/, item);
    assert.deepEqual(deliverables([item], paths, { declared: expected }), expected, item);
  }
});

test("条件从句和读取附注不覆盖直接作用于同一路径的禁令", () => {
  for (const phrase of ["当 input.json 不可用时自动回退", "当 input.json 不存在时不能触发后续动作",
    "读取 input.json 时不能修改数据", "When input.json cannot be read, stop"]) {
    const item = "交付 result.txt，" + phrase + "。";
    for (const paths of [["result.txt", "input.json"], ["result.txt"]]) {
      assert.deepEqual(deliverables([item], paths), { AC1: ["result.txt"] }, item);
    }
  }
  assert.throws(() => deliverables(["读取 input.json（禁止处理）"], ["input.json"]), /AC1.*拆分/);
  assert.throws(() => deliverables(["输入文件 input.json 禁止处理"], ["input.json"]), /AC1.*拆分/);
});

test("带点的字段、方法和参数优先按明确角色识别，反引号和同名授权不影响结果", () => {
  const expected = { AC1: ["result.txt"] };
  for (const quote of [name => "`" + name + "`", name => name]) {
    for (const [role, english, name] of [["字段", "field", "user.name"], ["方法", "method", "config.parseConfig"],
      ["参数", "parameter", "store.region.id"], ["选项", "option", "--format.json"], ["函数", "function", "app.parse"]]) {
      const word = quote(name);
      for (const phrase of [role + " " + word + " 必须存在", "新增 " + word + " " + role,
        "The " + english + " " + word + " must exist", "Create " + word + " " + english]) {
        const item = "交付 result.txt，" + phrase + "。";
        for (const files of [["result.txt"], ["result.txt", name]]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([item], files, { forbidden }), expected, item);
          assert.equal(forbidden.size, 0, item);
          assert.deepEqual(deliverables([item], files, { declared: expected }), expected, item);
          assert.deepEqual(deliverables([item], files, { afterReview: true }), expected, item);
        }
      }
      for (const phrase of ["文件 " + word + " 必须存在", "新增文件 " + word, "交付 " + word]) {
        const item = "交付 result.txt，" + phrase + "。";
        const full = ["result.txt", name];
        assert.deepEqual(deliverables([item], full), { AC1: full }, item);
        assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: full }, item);
        assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file/, item);
        assert.throws(() => deliverables([item], full, { declared: expected }), /AC1.*遗漏/, item);
      }
    }
  }
});

test("字段组与文件组相邻时角色互不改变，测试文件仍有交付义务", () => {
  for (const phrase of ["字段 user.name 和 user.id 必须存在", "字段 `user.name`、`user.id` 必须存在",
    "字段user.name和user.id必须存在", "方法user.name和user.id必须存在",
    "新增 `user.name` 和 `user.id` 字段", "The fields user.name and user.id must exist",
    "Add `user.name` and `user.id` fields", "字段 `user.name` 和 `user.id` 不得修改"]) {
    const item = "交付 result.txt，" + phrase + "，另交付 guide.md。";
    const files = ["result.txt", "guide.md"];
    for (const selected of [files, [...files, "user.name", "user.id"]]) {
      assert.deepEqual(deliverables([item], selected), { AC1: files }, item);
      assert.throws(() => deliverables([item], selected.filter(p => p !== "guide.md")), /AC1.*--file.*guide\.md/, item);
    }
  }
  for (const item of ["新增 `parseConfig.test.mjs` 单测", "Create parseConfig.test.mjs unit tests"]) {
    assert.throws(() => deliverables([item], []), /AC1.*--file.*parseConfig\.test\.mjs/, item);
  }
});

test("说明禁令不要求特定语气或括注格式，外层交付和可选仍各自有效", () => {
  const paths = ["result.txt", "guide.md"];
  const expected = { AC1: paths };
  const onlyResult = { AC1: ["result.txt"] };
  for (const description of ["列出哪些字段不得修改", "说明哪些文件禁止创建", "解释哪些条目不能存在",
    "写明哪些文件禁止创建", "标注哪些字段不得修改", "state which fields must not be modified",
    "列出哪些参数禁止更新", "说明如何禁止修改", "说明字段不得修改", "必须标明哪些字段不得修改",
    "list which fields must not be modified", "explain which files must not exist"]) {
    for (const detail of ["（" + description + "）", " (" + description + ")", " " + description]) {
      const item = "交付 result.txt 和 guide.md" + detail + "。";
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], paths, { forbidden }), expected, item);
      assert.equal(forbidden.size, 0, item);
      assert.deepEqual(deliverables([item], ["result.txt"], { afterReview: true }), expected, item);
      assert.deepEqual(deliverables([item], paths, { declared: expected }), expected, item);
      assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*guide\.md/, item);
      assert.throws(() => deliverables([item], paths, { declared: onlyResult }), /AC1.*遗漏.*guide\.md/, item);
      assert.throws(() => green({ AC1: result }, { criteria: [item], files, deliverables: expected }), /AC1.*guide\.md/, item);
      const optional = "交付 result.txt，可选 guide.md" + detail + "。";
      assert.deepEqual(deliverables([optional], paths, { forbidden }), onlyResult, optional);
      assert.equal(forbidden.size, 0, optional);
    }
  }
});

test("直接限制文件的括注与说明性内容分开处理", () => {
  for (const [note, hard] of [["不得修改", false], ["不要修改", false], ["不得创建", true], ["禁止生成或更新", true],
    ["可选，说明哪些文件不得创建", false], ["本说明文件禁止生成", true], ["this document must not exist", true],
    ["optional, list which fields must not be modified", false], ["说明哪些字段不得修改，本文件禁止存在", true],
    ["必须不存在", true], ["must not exist", true], ["must not be modified", false]]) {
    const item = "交付 result.txt 和 guide.md（" + note + "）。";
    const paths = ["result.txt", "guide.md"];
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], paths, { forbidden }), { AC1: ["result.txt"] }, item);
    assert.deepEqual([...forbidden], hard ? [["guide.md", "AC1"]] : [], item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: paths } }), /AC1.*冲突/, item);
  }
});

test("英文并列标识符共享角色，逗号后独立的文件要求仍要交付", () => {
  const names = ["user.name", "user.age", "user.id"];
  const expected = { AC1: ["result.txt"] };
  for (const label of ["fields", "methods", "functions", "options", "parameters"]) {
    for (const group of ["`user.name`, `user.age` and `user.id`", "user.name, user.age, and user.id"]) {
      const item = "Deliver result.txt. The " + label + " " + group + " must exist.";
      for (const selected of [expected.AC1, [...expected.AC1, ...names]]) {
        assert.deepEqual(deliverables([item], selected), expected, item);
        assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
        assert.deepEqual(deliverables([item], selected, { afterReview: true }), expected, item);
      }
    }
  }
  for (const phrase of ["字段 `user.name`，guide.md 必须存在", "字段 `user.name`, guide.md 必须存在",
    "The fields user.name, user.age and user.id, guide.md must exist",
    "字段 user.name，文件 guide.md 必须存在", "字段 user.name，禁止创建文件 guide.md"]) {
    const item = "交付 result.txt，" + phrase + "。";
    const forbidden = new Map();
    const pair = ["result.txt", "guide.md"];
    if (phrase.includes("禁止")) {
      assert.deepEqual(deliverables([item], pair, { forbidden }), expected, item);
      assert.deepEqual([...forbidden], [["guide.md", "AC1"]], item);
    } else {
      assert.deepEqual(deliverables([item], [...pair, ...names]), { AC1: pair }, item);
      assert.throws(() => deliverables([item], expected.AC1), /AC1.*--file.*guide\.md/, item);
    }
  }
});

test("明确的单测对象无需授权同名文件，测试文件仍需授权", () => {
  const expected = { AC1: ["result.txt"] };
  for (const role of ["单测对象", "测试对象", "单元测试对象", "unit test subject"]) {
    for (const word of ["`config.parseConfig`", "config.parseConfig"]) {
      const item = "交付 result.txt，" + role + " " + word + " 必须存在。";
      for (const selected of [expected.AC1, [...expected.AC1, "config.parseConfig"]]) {
        assert.deepEqual(deliverables([item], selected), expected, item);
        assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
      }
    }
  }
  for (const item of ["新增 `parseConfig.test.mjs` 单测", "新增 `parseConfig.test.mjs` 测试文件",
    "创建文件 `config.parseConfig` 作为测试对象"]) {
    assert.throws(() => deliverables([item], []), /AC1.*--file/, item);
  }
});

test("说明中的代码和标识符组不切断外层交付或可选要求", () => {
  const pair = ["result.txt", "guide.md"];
  const expected = { AC1: pair };
  const onlyResult = { AC1: ["result.txt"] };
  for (const text of ["说明字段 `user.name` 不得修改", "解释字段 user.name 禁止创建", "字段 `user.name` 不得修改",
    "说明方法 `cfg.call(a, b)` 不能存在", "说明函数 `不允许,例子()` 不得修改",
    "说明 `print(a,b.c)` 不得修改", "说明 `foo，禁止创建` 只是示例",
    "说明字段 `user.name` 和 `user.id` 不得修改", "explain which fields `user.name`, `user.age`, and `user.id` must not exist"]) {
    for (const suffix of ["（" + text + "）", " 必须" + text, " " + text + "，另附示例"]) {
      const item = "交付 result.txt 和 guide.md" + suffix + "。";
      const optional = "交付 result.txt，可选 guide.md" + suffix + "。";
      for (const selected of [pair, [...pair, "user.name", "user.age", "user.id", "cfg.call(a, b)"]]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([item], selected, { forbidden }), expected, item);
        assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
        assert.throws(() => deliverables([item], selected, { declared: onlyResult }), /AC1.*遗漏.*guide/, item);
        assert.deepEqual(deliverables([optional], selected, { forbidden }), onlyResult, optional);
        assert.equal(forbidden.size, 0, item);
      }
      assert.deepEqual(deliverables([item], onlyResult.AC1, { afterReview: true }), expected, item);
      assert.throws(() => deliverables([item], onlyResult.AC1), /AC1.*--file.*guide/, item);
      assert.throws(() => green({ AC1: result }, { criteria: [item], files, deliverables: expected }), /AC1.*guide/, item);
    }
  }
});

test("符号后的独立禁令和同名文件禁令在合并分句后仍有效", () => {
  for (const [clause, banned] of [["guide.md（说明字段 `user.name` 不得修改，本文件禁止存在）", "guide.md"],
    ["字段 `user.name` 必须存在，禁止创建文件 `user.name`", "user.name"],
    ["说明函数 `cfg.call(a,b)` 后，guide.md 不得创建", "guide.md"]]) {
    const item = "交付 result.txt，" + clause + "。";
    const forbidden = new Map();
    const paths = ["result.txt", banned];
    assert.deepEqual(deliverables([item], paths, { forbidden }), { AC1: ["result.txt"] }, item);
    assert.deepEqual([...forbidden], [[banned, "AC1"]], item);
    assert.throws(() => deliverables([item, "交付文档"], paths, { declared: { AC2: [banned] } }), /冲突/, item);
  }
});

test("中英文冒号与强调格式不改变单个或并列标识符的角色", () => {
  const expected = { AC1: ["result.txt"] };
  const names = ["user.name", "config.parseConfig", "user.id"];
  const available = [...expected.AC1, ...names];
  for (const mark of ["：", ": ", " : ", "　：　"]) {
    for (const phrase of ["字段" + mark + "`user.name` 必须存在", "**单测对象**" + mark + "config.parseConfig 必须存在",
      "方法" + mark + "`config.parseConfig` 不得修改", "__字段__" + mark + "user.name 和 user.id 必须存在",
      "Fields" + mark + "`user.name`, `config.parseConfig` and `user.id` must exist",
      "**Fields**" + mark + "user.name, config.parseConfig, and user.id must exist"]) {
      const item = "交付 result.txt，" + phrase + "。";
      for (const selected of [expected.AC1, available]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([item], selected, { forbidden }), expected, item);
        assert.equal(forbidden.size, 0, item);
        assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
        assert.deepEqual(deliverables([item], selected, { afterReview: true }), expected, item);
      }
    }
    for (const label of ["文件", "**文件**", "File"]) {
      const item = "交付 result.txt，" + label + mark + "`user.name` 必须存在。";
      assert.deepEqual(deliverables([item], available), { AC1: ["result.txt", "user.name"] }, item);
      assert.throws(() => deliverables([item], expected.AC1), /AC1.*--file.*user\.name/, item);
      assert.throws(() => deliverables([item], available, { declared: expected }), /AC1.*遗漏.*user\.name/, item);
    }
  }
});

test("说明中后续分句的字段性质不改变外层文档的交付要求", () => {
  const pair = ["result.txt", "guide.md"];
  const expected = { AC1: pair };
  const base = { AC1: ["result.txt"] };
  for (const first of ["必须存在", "的值不得修改"]) {
    for (const clause of ["字段 `user.id` 的值不得修改", "字段：`user.id` 的默认值不得修改",
      "**字段** : user.id 的显示格式禁止更新", "方法 `config.parseConfig` 的返回结果不得修改", "字段 id 的属性不得修改",
      "字段 `user.id` 的来源文件不得修改",
      "字段 `user.id` 和 `user.name` 的类型不得修改", "the field `user.id` value must not be changed"]) {
      for (const separator of ["，", "；", ", "]) {
        const note = "（说明字段 `user.name` " + first + separator + clause + "）。";
        const item = "交付 result.txt 和 guide.md" + note;
        for (const selected of [pair, [...pair, "user.name", "user.id", "config.parseConfig"]]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([item], selected, { forbidden }), expected, item);
          assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
          assert.throws(() => deliverables([item], selected, { declared: base }), /AC1.*遗漏.*guide/, item);
          const optional = "交付 result.txt，可选 guide.md" + note;
          assert.deepEqual(deliverables([optional], selected, { forbidden }), base, optional);
          assert.equal(forbidden.size, 0, item);
        }
        assert.deepEqual(deliverables([item], base.AC1, { afterReview: true }), expected, item);
        assert.throws(() => deliverables([item], base.AC1), /AC1.*--file.*guide/, item);
        assert.throws(() => green({ AC1: result }, { criteria: [item], files, deliverables: expected }), /AC1.*guide/, item);
        const joined = item.slice(0, -1) + "和 extra.md。";
        assert.deepEqual(deliverables([joined], base.AC1, { afterReview: true }), { AC1: [...pair, "extra.md"] }, joined);
      }
    }
  }
});

test("字段性质说明后直接限制文档本身时仍按实际文件要求处理", () => {
  const paths = ["result.txt", "guide.md", "user.id"];
  for (const [restriction, hard] of [["本文件禁止生成", true], ["this document must not exist", true],
    ["禁止创建", true], ["不得修改", false], ["可选", false]]) {
    const item = "交付 result.txt 和 guide.md（说明字段 `user.name` 必须存在，字段 `user.id` 的值不得修改，" + restriction + "）。";
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], paths, { forbidden }), { AC1: ["result.txt"] }, item);
    assert.deepEqual([...forbidden], hard ? [["guide.md", "AC1"]] : [], item);
    assert.throws(() => deliverables([item], paths, { declared: { AC1: paths.slice(0, 2) } }), /冲突/, item);
  }
});

test("字段之后另起的文件禁令和输入中的占位字符不会变成字段说明", () => {
  const paths = ["result.txt", "guide.md", "user.id"];
  for (const clause of ["字段 `user.id` 必须存在且禁止创建 guide.md", "字段 `user.id` 必须存在并禁止创建文件 guide.md",
    "The field `user.id` must exist and do not create guide.md",
    "guide.md (when field `user.id` is set this document must not exist)",
    "guide.md（字段 `user.id` 的值正常时本文件禁止生成）", "guide.md（\uE000禁止创建）", "guide.md（\uFFFC禁止创建）"]) {
    const item = "交付 result.txt，" + clause + "。";
    for (const selected of [paths, ["result.txt"]]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], selected, { forbidden }), { AC1: ["result.txt"] }, item);
      assert.deepEqual([...forbidden], [["guide.md", "AC1"]], item);
    }
  }
});

test("字段名的语言、引号、角色位置和空白不影响指南交付", () => {
  const pair = ["result.txt", "guide.md"];
  const expected = { AC1: pair };
  const base = { AC1: ["result.txt"] };
  for (const name of ["订单号", "`订单号`", "「订单号」", "『订单号』", "“订单号”", "orderId", "`user.id`"]) {
    for (const subject of ["字段 " + name + " 的值", "字段" + name + "的默认值", name + "字段的值"]) {
      const detail = "（说明字段 门店名 必须存在，" + subject + "不得修改）。";
      const item = "交付 result.txt 和 guide.md" + detail;
      for (const selected of [pair, [...pair, "订单号", "orderId", "user.id"]]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([item], selected, { forbidden }), expected, item);
        assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
        assert.throws(() => deliverables([item], selected, { declared: base }), /AC1.*遗漏.*guide/, item);
        assert.deepEqual(deliverables(["交付 result.txt，可选 guide.md" + detail], selected, { forbidden }), base, item);
        assert.equal(forbidden.size, 0, item);
      }
      assert.throws(() => deliverables([item], base.AC1), /AC1.*--file.*guide/, item);
      assert.deepEqual(deliverables([item], base.AC1, { afterReview: true }), expected, item);
      assert.throws(() => green({ AC1: result }, { criteria: [item], files, deliverables: expected }), /AC1.*guide/, item);
    }
  }
  for (const name of ["订单号", "「订单号」", "『订单号』"]) {
    const item = "交付 result.txt，文件 " + name + " 必须存在。";
    assert.deepEqual(deliverables([item], ["result.txt", "订单号"]), { AC1: ["result.txt", "订单号"] }, item);
    assert.throws(() => deliverables([item], base.AC1), /AC1.*--file.*订单号/, item);
  }
  for (const item of ["新增「Start 前隔离已就位」的结构测试", "新增『检查结果』的单测"]) {
    assert.deepEqual(deliverables([item], []), {}, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), {}, item);
  }
});

test("字段限制与文档禁令在同一句分别生效，先后顺序和标点不改变结果", () => {
  const pair = ["result.txt", "guide.md"];
  const base = { AC1: ["result.txt"] };
  for (const description of ["说明字段 `user.name` 必须存在，字段 `user.id` 的值不得修改",
    "说明字段 订单号 的值不得修改", "门店名字段的类型禁止更新"]) {
    for (const sep of ["且", "并且", "，", "，且", "；"]) {
      for (const direct of ["本文件禁止创建", "该文件不得存在", "本文档禁止生成"]) {
        for (const note of [description + sep + direct, direct + sep + description]) {
          const item = "交付 result.txt 和 guide.md（" + note + "）。";
          for (const selected of [base.AC1, pair]) {
            const forbidden = new Map();
            assert.deepEqual(deliverables([item], selected, { forbidden }), base, item);
            assert.deepEqual([...forbidden], [["guide.md", "AC1"]], item);
            assert.deepEqual(deliverables([item], selected, { afterReview: true }), base, item);
          }
          assert.throws(() => deliverables([item], pair, { declared: { AC1: pair } }), /冲突/, item);
          assert.throws(() => deliverables([item, "交付文档"], pair, { declared: { AC2: ["guide.md"] } }), /冲突/, item);
        }
      }
    }
  }
});

test("直接修改限制、局部可选和不明确的文件动作均不被内容说明覆盖", () => {
  const pair = ["result.txt", "guide.md"];
  for (const phrase of ["订单号字段的值不得修改且本文件不得修改", "本文件不得修改且说明字段 订单号 不得生成",
    "可选，字段 订单号 的值不得修改", "字段 订单号 的值不得修改，可选"]) {
    const item = "交付 result.txt 和 guide.md（" + phrase + "）。";
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], pair, { forbidden }), { AC1: ["result.txt"] }, item);
    assert.equal(forbidden.size, 0, item);
    assert.throws(() => deliverables([item], pair, { declared: { AC1: pair } }), /冲突/, item);
  }
  for (const phrase of ["说明字段 订单号 不得修改且本文件禁止处理", "本文件禁止处理，说明订单号字段不得修改",
    "本文件禁止创建说明字段 订单号 不得修改"]) {
    const item = "交付 result.txt 和 guide.md（" + phrase + "）。";
    assert.throws(() => deliverables([item], pair), /AC1.*guide.*拆分/, item);
  }
});

test("本文件中的字段与本文件本身分别判定", () => {
  const pair = ["result.txt", "guide.md"];
  for (const topic of ["本文件中的字段 订单号 不得修改", "说明本文件中的字段 订单号 的值不得修改",
    "在本文件中列出哪些字段不得修改", "说明该文档中的字段 `user.id` 的值不得修改",
    "explain which fields in this document must not be changed", "fields in this file must not be changed"]) {
    const item = "交付 result.txt 和 guide.md（" + topic + "）。";
    assert.deepEqual(deliverables([item], pair), { AC1: pair }, item);
    assert.deepEqual(deliverables([item], [...pair, "must"]), { AC1: pair }, item);
    assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*guide/, item);
    for (const extra of ["且本文件禁止创建", " and this file must not exist"]) {
      const blocked = "交付 result.txt 和 guide.md（" + topic + extra + "）。";
      const forbidden = new Map();
      assert.deepEqual(deliverables([blocked], [...pair, "must"], { forbidden }), { AC1: ["result.txt"] }, blocked);
      assert.deepEqual([...forbidden], [["guide.md", "AC1"]], blocked);
    }
  }
});

test("紧连说明文字与带点符号时保留角色，文件标记保留完整中文路径", () => {
  const pair = ["result.txt", "guide.md"];
  const expected = { AC1: pair };
  for (const lead of ["说明", "必须说明", "在示例中列出", "请在第二节解释"]) {
    for (const [role, name] of [["字段", "user.name"], ["参数", "user.id"], ["方法", "config.parseConfig"],
      ["单测对象", "config.parseConfig"]]) {
      const joined = lead + role + name;
      for (const tail of [" 必须存在", "的值不得修改"]) {
        const item = "交付 result.txt 和 guide.md（" + joined + tail + "）。";
        for (const selected of [pair, [...pair, name, joined]]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([item], selected, { forbidden }), expected, item);
          assert.equal(forbidden.size, 0, item);
          assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
          assert.deepEqual(deliverables([item], selected, { afterReview: true }), expected, item);
        }
        assert.throws(() => deliverables([item], ["result.txt"]), /AC1.*--file.*guide/, item);
      }
      for (const request of ["新增文件 " + joined, "交付 " + joined, "交付 `" + joined + "`"]) {
        assert.deepEqual(deliverables([request], [joined]), { AC1: [joined] }, request);
        assert.throws(() => deliverables([request], []), e => e.message.includes("--file") && e.message.includes(joined), request);
      }
    }
  }
});

test("新增普通引文不要求同名文件，显式交付、并列和文件标记仍核对授权", () => {
  const base = { AC1: ["result.txt"] };
  for (const [left, right] of [["“", "”"], ["‘", "’"], ["「", "」"], ["『", "』"], ["'", "'"], ['"', '"'], ["`", "`"]]) {
    for (const [title, subject] of [["Start 前隔离已就位", "的结构测试"], ["保存成功", "的测试"],
      ["登录", "按钮"], ["Run", "菜单项"]]) {
      const quote = left + title + right;
      const paths = ["result.txt", title];
      for (const verb of ["新增", "添加", "Add "]) {
        const item = "交付 result.txt，" + verb + quote + subject + "。";
        for (const selected of [base.AC1, paths]) {
          assert.deepEqual(deliverables([item], selected), base, item);
          assert.deepEqual(deliverables([item], selected, { declared: base }), base, item);
          assert.deepEqual(deliverables([item], selected, { afterReview: true }), base, item);
        }
      }
      for (const request of ["交付 result.txt，新增文件" + quote, "交付 result.txt 和" + quote,
        "交付 result.txt，交付 " + quote, "交付 result.txt，文件" + quote + "必须存在"]) {
        assert.deepEqual(deliverables([request], paths), { AC1: paths }, request);
        assert.deepEqual(deliverables([request], base.AC1, { afterReview: true }), { AC1: paths }, request);
        assert.throws(() => deliverables([request], base.AC1), e => e.message.includes("--file") && e.message.includes(title), request);
        assert.throws(() => deliverables([request], paths, { declared: base }), /AC1.*遗漏/, request);
      }
    }
  }
});

test("无扩展名的测试文件、链接及带目录的路径仍有独立文件依据", () => {
  for (const [item, name] of [["新增 README 测试文件", "README"], ["新增 `README` 测试文件", "README"],
    ["Create `README` test file", "README"], ["新增 [检查说明](README)", "README"],
    ["新增 `docs/README`", "docs/README"], ["添加“guide.md”", "guide.md"]]) {
    assert.deepEqual(deliverables([item], [name]), { AC1: [name] }, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: [name] }, item);
    assert.throws(() => deliverables([item], []), e => e.message.includes("--file") && e.message.includes(name), item);
  }
  for (const item of ["新增“登录”和“保存”按钮", "添加『成功』和『失败』提示", "Create a test file"]) {
    assert.deepEqual(deliverables([item], ["登录", "保存", "成功", "失败"]), {}, item);
  }
  for (const item of ["新增按钮“登录”", "添加提示文案『登录』", "新增菜单项「登录」", "Add a button called '登录'"]) {
    assert.deepEqual(deliverables([item], ["登录"]), {}, item);
  }
});

test("已选无扩展名文件仍需交付，不能用普通引文的规则漏掉证据", () => {
  for (const name of ["README", "CONTRIBUTING", "项目说明"]) {
    const word = "`" + name + "`";
    const pair = ["result.txt", name];
    for (const phrase of ["创建 " + word, "新增 " + word, "更新 " + word + " 并提供示例", "在 " + word + " 中写明用法",
      "在 " + word + " 的内容中添加测试", "更新 " + word + " 的内容必须包含测试",
      "Create " + word, "Modify " + word + " to list steps"]) {
      const item = "交付 result.txt，" + phrase + "。";
      assert.deepEqual(deliverables([item], pair), { AC1: pair }, item);
      assert.deepEqual(deliverables([item], pair, { afterReview: true }), { AC1: pair }, item);
      assert.throws(() => deliverables([item], pair, { declared: { AC1: ["result.txt"] } }), /AC1.*遗漏/, item);
    }
    for (const phrase of ["禁止创建 " + word, "文件 " + word + " 禁止生成"]) {
      const item = "交付 result.txt，" + phrase + "。";
      for (const selected of [pair, ["result.txt"]]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([item], selected, { forbidden }), { AC1: ["result.txt"] }, item);
        assert.deepEqual([...forbidden], [[name, "AC1"]], item);
      }
    }
  }
});

test("中文文件名里出现角色词或并列测试文件时仍逐份检查", () => {
  for (const [item, paths] of [["新增 用户字段v2.md", ["用户字段v2.md"]], ["新增文件说明字段user.name", ["说明字段user.name"]],
    ["新增 `README` 和 `LICENSE` 测试文件", ["README", "LICENSE"]], ["新增 README 文件", ["README"]],
    ["新增 `README` 和 guide.md", ["README", "guide.md"]], ["新增 `README` 和文件 `LICENSE`", ["README", "LICENSE"]]]) {
    assert.deepEqual(deliverables([item], paths), { AC1: paths }, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: paths }, item);
    for (const path of paths) {
      assert.throws(() => deliverables([item], paths.filter(p => p !== path)),
        error => error.message.includes("--file") && error.message.includes(path), item);
    }
  }
});

test("文件标记紧连或隔开时，必交与禁止检查同一条路径", () => {
  const base = { AC1: ["result.txt"] };
  for (const [token, path] of [["guide.md", "guide.md"], ["./guide.md", "guide.md"], ["docs/指南.md", "docs/指南.md"],
    ["更新记录.md", "更新记录.md"], ["文件说明.md", "文件说明.md"], ["./文件指南.md", "文件指南.md"]]) {
    const paths = [...base.AC1, path];
    for (const gap of ["", " ", "　", "："]) {
      const lead = "交付 result.txt，文件" + gap + token;
      for (const suffix of ["必须存在", "（必交）"]) {
        const item = lead + suffix + "。";
        assert.deepEqual(deliverables([item], paths), { AC1: paths }, item);
        assert.deepEqual(deliverables([item], base.AC1, { afterReview: true }), { AC1: paths }, item);
        assert.throws(() => deliverables([item], base.AC1), e => e.message.includes("--file") && e.message.includes(JSON.stringify(path)), item);
        assert.throws(() => deliverables([item], paths, { declared: base }), /AC1.*遗漏/, item);
      }
      const item = lead + " 不得存在。";
      for (const selected of [base.AC1, paths]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([item], selected, { forbidden }), base, item);
        assert.deepEqual([...forbidden], [[path, "AC1"]], item);
      }
      assert.throws(() => deliverables([item], paths, { declared: { AC1: paths } }), /冲突/, item);
    }
  }
});

test("并列的文件标记各自生效，保留显式路径与字面文件名", () => {
  for (const [text, paths] of [["文件README和文件guide.md", ["README", "guide.md"]],
    ["文件 guide.md及文件README", ["guide.md", "README"]], ["文件 README和文件指南.md", ["README", "指南.md"]],
    ["文件README与文件LICENSE和文件guide.md", ["README", "LICENSE", "guide.md"]],
    ["文件guide.md和文件更新记录.md", ["guide.md", "更新记录.md"]], ["文件guide.md、文件./文件名.md", ["guide.md", "文件名.md"]],
    ["文件「文件说明.md」", ["文件说明.md"]], ["./文件说明.md", ["文件说明.md"]]]) {
    const required = text + "必须存在。";
    const banned = text + "禁止创建。";
    for (const selected of [paths, []]) {
      assert.deepEqual(deliverables([required], selected, { afterReview: true }), { AC1: paths }, required);
      const forbidden = new Map();
      assert.deepEqual(deliverables([banned], selected, { forbidden }), {}, banned);
      assert.deepEqual([...forbidden.keys()], paths, banned);
    }
  }
  for (const path of ["文件说明.md", "文件guide.md"]) {
    for (const prefix of ["交付", "交付文件", "交付文件 ", "新增文件"]) {
      const item = prefix + path;
      assert.deepEqual(deliverables([item], [path]), { AC1: [path] }, item);
    }
  }
});

test("明确项目路径先保留原文边界，再按同一相对名称核对授权与禁令", () => {
  const base = { AC1: ["result.txt"] };
  for (const name of ["README", "说明", "docs/notice", "docs/使用说明", "目录/说明", "repo.v2/NOTICE",
    "[id]/README", "docs/(tabs)/使用说明", "README中文版", "文件说明.md", "更新记录.md"]) {
    const paths = [...base.AC1, name];
    for (const prefix of ["文件 ./", "文件./", "./", "文件：", "文件 "]) {
      const text = "交付 result.txt，" + prefix + name;
      const required = text + " 必须存在。";
      assert.throws(() => deliverables([required], base.AC1), error =>
        error.message.includes("--file") && error.message.includes(JSON.stringify(name)), required);
      assert.deepEqual(deliverables([required], base.AC1, { afterReview: true }), { AC1: paths }, required);
      assert.deepEqual(deliverables([required], paths, { declared: { AC1: paths } }), { AC1: paths }, required);
      assert.throws(() => deliverables([required], paths, { declared: base }), /AC1.*遗漏/, required);
      const denied = text + " 禁止创建。";
      for (const selected of [base.AC1, paths]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([denied], selected, { forbidden }), base, denied);
        assert.deepEqual([...forbidden], [[name, "AC1"]], denied);
      }
      assert.throws(() => deliverables([denied, "交付说明"], paths, { declared: { AC2: [name] } }), /冲突/, denied);
    }
  }
});

test("紧连文件标记的中文路径、路由目录与相对路径可并列，正文和越界引用不扩大范围", () => {
  for (const [text, paths] of [["文件./说明", ["说明"]], ["文件手册", ["手册"]], ["文件docs/使用说明", ["docs/使用说明"]],
    ["文件[id]/README", ["[id]/README"]], ["文件docs/(tabs)/README", ["docs/(tabs)/README"]],
    ["文件repo.v2/NOTICE", ["repo.v2/NOTICE"]], ["文件 ./README 和 ./说明", ["README", "说明"]],
    ["文件 ./docs/notice、文件 ./repo.v2/手册", ["docs/notice", "repo.v2/手册"]],
    ["文件./说明和文件./guide.md", ["说明", "guide.md"]], ["./repo.v2/NOTICE与./guide.md", ["repo.v2/NOTICE", "guide.md"]]]) {
    for (const selected of [paths, []]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([text + " 必须存在"], selected, { afterReview: true }), { AC1: paths }, text);
      assert.deepEqual(deliverables([text + " 不得存在"], selected, { forbidden }), {}, text);
      assert.deepEqual([...forbidden.keys()], paths, text);
    }
  }
  for (const text of ["../README", "/README", "./../README", "./docs/../README", "docs\\README"]) {
    assert.deepEqual(deliverables(["文件 " + text + " 必须存在。"], ["README"], { afterReview: true }), {}, text);
  }
  for (const text of ["创建一个文件用于说明", "阅读 ./README 作为输入", "可选文件 ./说明", "Create a file for each user.",
    "用户改过的文件与不可逆迁移不被静默覆盖。", "交付文件与要求一致。", "文件中必须包含说明", "新增文件并说明用途"]) {
    assert.deepEqual(deliverables([text], [], { afterReview: true }), {}, text);
  }
  for (const text of ["文件./与必须存在。", "文件「与」必须存在。"]) {
    assert.deepEqual(deliverables([text], [], { afterReview: true }), { AC1: ["与"] }, text);
  }
  const item = "交付 result.txt 和 guide.md（说明字段 user.id 的来源文件不得修改；本文件禁止生成）。";
  const forbidden = new Map();
  assert.deepEqual(deliverables([item], ["result.txt", "guide.md"], { forbidden }), { AC1: ["result.txt"] });
  assert.deepEqual([...forbidden], [["guide.md", "AC1"]]);
});

test("成对下划线强调文件指示或整段路径，不改变实际授权、声明和禁止范围", () => {
  const base = { AC1: ["result.txt"] };
  for (const name of ["README", "说明", "docs/notice", "__init__.py", "docs/user_guide.md"]) {
    const paths = [...base.AC1, name];
    for (const mark of ["_", "__", "*", "**"]) {
      for (const body of [mark + "文件" + mark + " `./" + name + "`", mark + "文件 ./" + name + mark,
        mark + "文件 `./" + name + "`" + mark, mark + "文件 [链接](./" + name + ")" + mark,
        mark + "文件 " + name + mark]) {
        const item = "交付 result.txt，" + body;
        const required = item + " 必须存在。";
        assert.deepEqual(deliverables([required], paths), { AC1: paths }, required);
        assert.deepEqual(deliverables([required], base.AC1, { afterReview: true }), { AC1: paths }, required);
        assert.throws(() => deliverables([required], base.AC1), e => e.message.includes("--file") && e.message.includes(JSON.stringify(name)), required);
        assert.throws(() => deliverables([required], paths, { declared: base }), /AC1.*遗漏/, required);
        const denied = item + " 禁止创建。";
        for (const selected of [base.AC1, paths]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([denied], selected, { forbidden }), base, denied);
          assert.deepEqual([...forbidden], [[name, "AC1"]], denied);
        }
        assert.throws(() => deliverables([denied, "交付说明"], paths, { declared: { AC2: [name] } }), /冲突/, denied);
      }
    }
  }
});

test("文件名中的下划线、未配对标记和字面量里的强调符按原样核对", () => {
  for (const name of ["_", "__", "_name", "name__", "user_guide.md", "__init__.py", "docs/__guide__/README", "__说明__"]) {
    for (const head of ["./" + name, "`" + name + "`", "[" + name + "](./" + name + ")"]) {
      for (const selected of [[], [name]]) {
        const item = "文件 " + head;
        assert.deepEqual(deliverables([item + " 必须存在"], selected, { afterReview: true }), { AC1: [name] }, item);
        const forbidden = new Map();
        assert.deepEqual(deliverables([item + " 不得存在"], selected, { forbidden }), {}, item);
        assert.deepEqual([...forbidden.keys()], [name], item);
      }
    }
  }
  for (const [item, name] of [["_文件 _name_必须存在", "_name"], ["交付__文件 __init__.py__", "__init__.py"],
    ["__文件 ./name____ 必须存在", "name__"], ["文件 __./__init__.py__ 必须存在", "__init__.py"]]) {
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: [name] }, item);
  }
});

test("已有谓语后括注里的同文件禁令也要限制授权，内容说明不改变文件要求", () => {
  const base = { AC1: ["result.txt"] };
  for (const name of ["README", "说明", "docs/guide.md"]) {
    const paths = [...base.AC1, name];
    for (const [open, close] of [["（", "）"], [" (", ")"]]) {
      const lead = "交付 result.txt，文件 ./" + name + " ";
      for (const detail of ["也不得创建", "禁止生成", "说明字段不得修改；本文件不得存在", "旧版（仍在读取），也不得创建"]) {
        const denied = lead + "不得修改" + open + detail + close + "。";
        for (const selected of [base.AC1, paths]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([denied], selected, { forbidden }), base, denied);
          assert.deepEqual([...forbidden], [[name, "AC1"]], denied);
        }
        assert.throws(() => deliverables([denied, "交付说明"], paths, { declared: { AC2: [name] } }), /冲突/, denied);
      }
      for (const note of ["不得修改", "说明字段不得创建", "说明哪些文件禁止创建", "字段 `user.id` 的值不得修改"]) {
        const required = lead + "必须存在" + open + note + close + "。";
        const forbidden = new Map();
        assert.deepEqual(deliverables([required], paths, { forbidden }), { AC1: paths }, required);
        assert.equal(forbidden.size, 0, required);
      }
      const field = lead + "必须说明字段" + open;
      assert.deepEqual(deliverables([field + "禁止创建" + close], paths), { AC1: paths });
      const forbidden = new Map();
      assert.deepEqual(deliverables([field + "本文件禁止创建" + close], paths, { forbidden }), base);
      assert.deepEqual([...forbidden.keys()], [name]);
    }
  }
});

test("任意等宽强调按原始宽度配对，保留真实文件和代码里的下划线", () => {
  for (const width of [3, 4, 7, 19, 64]) {
    const mark = "_".repeat(width);
    for (const name of ["README", "__init__.py", "docs/file_name.md", "name__"]) {
      for (const phrase of [mark + "文件" + mark + " `./" + name + "`", mark + "文件 ./" + name + mark,
        mark + "文件 [说明](./" + name + ")" + mark, "文件 `./" + name + "`"]) {
        const item = "交付 result.txt，" + phrase;
        const expected = { AC1: ["result.txt", name] };
        for (const selected of [expected.AC1, ["result.txt"]]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([item + " 必须存在。"], selected, { afterReview: true }), expected, item);
          assert.deepEqual(deliverables([item + " 禁止创建。"], selected, { forbidden }), { AC1: ["result.txt"] }, item);
          assert.deepEqual([...forbidden], [[name, "AC1"]], item);
        }
        assert.throws(() => deliverables([item + " 禁止创建。", "交付说明"], expected.AC1,
          { declared: { AC2: [name] } }), /AC2.*AC1.*冲突/, item);
      }
    }
  }
});

test("逗号和括注后的连续禁令沿用原文件范围，另起的对象独立核对", () => {
  for (const names of [["README"], ["README", "LICENSE"], ["指南.md", "须知", "docs/notice"]]) {
    const text = "交付 result.txt，文件 " + names.map(path => "./" + path).join(" 和 ") + (names.length > 1 ? " 都" : " ");
    const base = { AC1: ["result.txt"] };
    const paths = [...base.AC1, ...names];
    const continuations = ["，也不得创建", ", 仍禁止生成", "（也不得创建）", "（禁止生成）", "，也不允许生成",
      "，也不得创建（旧版已弃用）", "，也不得创建（详见 ./notes.md）", "，也不得更新，仍禁止创建"];
    if (names.length === 1) continuations.push("，且本文件禁止创建", "，但该文件不得存在");
    for (const suffix of continuations) {
      const item = text + "不得修改" + suffix + "。";
      for (const selected of [base.AC1, paths]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([item], selected, { forbidden }), base, item);
        assert.deepEqual([...forbidden.keys()], names, item);
      }
      for (const path of names) {
        assert.throws(() => deliverables([item, "交付文档"], paths, { declared: { AC2: [path] } }), /AC2.*AC1.*冲突/, item);
      }
    }
    for (const [tail, expected, bans] of [["不得修改，也不得创建文件 ./other.md", base, ["other.md"]],
      ["不得修改（也不得创建）且文件 ./other.md 必须存在", { AC1: ["result.txt", "other.md"] }, names],
      ["不得修改，也不得创建，交付 ./other.md", { AC1: ["result.txt", "other.md"] }, names],
      ["不得修改，说明字段禁止创建", base, []], ["不得修改，也不得更新", base, []],
      ["必须存在，字段 id 不得修改", { AC1: paths }, []]]) {
      const item = text + tail + "。";
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], paths, { afterReview: true, forbidden }), expected, item);
      assert.deepEqual([...forbidden.keys()], bans, item);
    }
  }
  const forbidden = new Map();
  assert.deepEqual(deliverables(["禁止修改文件 ./README，也不得创建。"], ["README"], { forbidden }), {});
  assert.deepEqual([...forbidden.keys()], ["README"]);
});

test("嵌套强调可共用闭合标记，文件名、代码与链接按原名核实", () => {
  const base = { AC1: ["result.txt"] };
  for (const [outer, inner] of [["_", "_"], ["__", "_"], ["_", "__"], ["__", "__"], ["___", "_____"], ["_", "***"]]) {
    for (const name of ["README", "手册", "docs/user_guide.md", "__init__.py", "name__"]) {
      const paths = [...base.AC1, name];
      for (const token of ["./" + name, "`./" + name + "`", "[指南](./" + name + ")"]) {
        const item = "交付 result.txt，" + outer + "文件 " + inner + token + inner + outer;
        const required = item + " 必须存在。";
        assert.deepEqual(deliverables([required], paths), { AC1: paths }, item);
        assert.deepEqual(deliverables([required], base.AC1, { afterReview: true }), { AC1: paths }, item);
        assert.throws(() => deliverables([required], paths, { declared: base }), /遗漏/, item);
        const banned = item + " 禁止创建。";
        for (const selected of [paths, base.AC1]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([banned], selected, { forbidden }), base, item);
          assert.deepEqual([...forbidden], [[name, "AC1"]], item);
        }
        assert.throws(() => deliverables([banned, "文档"], paths, { declared: { AC2: [name] } }), /冲突/, item);
      }
    }
  }
});

test("括注中的参考路径不截断外层要求，独立动作仍只约束其指向的文件", () => {
  const base = { AC1: ["result.txt"] };
  const pair = { AC1: ["result.txt", "README"] };
  const full = [...pair.AC1, "LICENSE", "notes.md", "other.md"];
  for (const ref of ["详见 ./notes.md", "见 `./notes.md`", "详见 [说明](./notes.md)", "see notes.md"]) {
    for (const first of [false, true]) {
      for (const [subject, rule, target, banned] of [
        ["文件 ./README 不得修改", "也不得创建", base, ["README"]],
        ["文件 ./README 和 ./LICENSE 都不得修改", "也不得创建", base, ["README", "LICENSE"]],
        ["文件 ./README", "禁止创建", base, ["README"]], ["文件 ./README", "可选", base, []],
        ["文件 ./README", "必交", pair, []], ["文件 ./README 必须存在", "说明字段 user.id 不得修改", pair, []],
        ["文件 ./README 不得修改", "也不得创建 ./other.md", base, ["other.md"]],
      ]) {
        const note = first ? ref + "，" + rule : rule + "，" + ref;
        const item = "交付 result.txt，" + subject + "（" + note + "）。";
        for (const selected of [full, base.AC1]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([item], selected, { afterReview: true, forbidden }), target, item);
          assert.deepEqual([...forbidden.keys()], banned, item);
        }
        assert.deepEqual(deliverables([item], full, { declared: target }), target, item);
        if (target === pair) assert.throws(() => deliverables([item], full, { declared: base }), /遗漏/, item);
        for (const path of banned) {
          assert.throws(() => deliverables([item, "文档"], full, { declared: { AC2: [path] } }), /冲突/, item);
        }
      }
    }
  }
});

test("纯引用不切断并列组，参考、外层限制和另起文件可同处一个括注", () => {
  const group = ["README", "LICENSE"];
  const paths = [...group, "notes.md", "other.md", "old.md"];
  for (const [item, required, banned] of [
    ["文件 ./README（详见 ./notes.md）和 ./LICENSE 都不得创建", [], group],
    ["文件 ./README（详见 ./notes.md）与 ./LICENSE 都不得修改（也不得创建）", [], group],
    ["文件 ./README（详见 ./notes.md）和 ./LICENSE 都必须存在", group, []],
    ["文件 ./README 不得修改（也不得创建，详见 ./notes.md 和 ./old.md）", [], ["README"]],
    ["文件 ./README（禁止创建 详见 ./notes.md）", [], ["README"]],
    ["文件 ./README（可选 见 ./notes.md）", [], []],
    ["文件 ./README（可选，详见 ./notes.md，禁止创建 ./other.md）", [], ["other.md"]],
    ["文件 ./README（详见 ./notes.md，另需创建 ./other.md，必交）", ["README", "other.md"], []],
    ["文件 ./README 不得修改（也不得创建，参见 ./notes.md，另创建 ./other.md）", ["other.md"], ["README"]],
    ["文件 ./README（详见 ./notes.md，另创建 ./other.md）必须存在", ["README", "other.md"], []],
  ]) {
    for (const selected of [paths, []]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], selected, { afterReview: true, forbidden }).AC1 ?? [], required, item);
      assert.deepEqual([...forbidden.keys()], banned, item);
    }
  }
  assert.throws(() => deliverables(["文件 ./README（详见 ./notes.md 禁止创建）"], paths), /AC1.*notes.md.*拆分/);
  assert.throws(() => deliverables(["文件 ./README（禁止创建，详见 ./notes.md"], paths), /AC1.*拆分/);
});

test("无扩展名路径继承外层文件组标记，参考资料和所选文件不改变分组", () => {
  const base = ["result.txt"];
  for (const [first, second] of [["README", "LICENSE"], ["指南", "docs/notice"], ["README", "手册"]]) {
    const paths = [...base, first, second];
    for (const note of ["（详见 notes.md）", "（详见 ./notes.md）", "（参见 `notes.md`）", "（见 [详情](notes.md)）", ""]) {
      for (const group of [first + note + "和 " + second, "./" + first + " 和 " + second + note]) {
        const stem = "交付 result.txt，文件 " + group;
        const required = stem + " 都必须存在。";
        const denied = stem + " 都不得创建。";
        assert.throws(() => deliverables([required], [base[0], first]), /--file/, required);
        assert.throws(() => deliverables([required], paths, { declared: { AC1: [base[0], first] } }), /遗漏/, required);
        for (const selected of [base, [base[0], first], [...paths, "notes.md"]]) {
          assert.deepEqual(deliverables([required], selected, { afterReview: true }), { AC1: paths }, required);
          const forbidden = new Map();
          assert.deepEqual(deliverables([denied], selected, { forbidden }), { AC1: base }, denied);
          assert.deepEqual([...forbidden.keys()], [first, second], denied);
        }
        assert.throws(() => deliverables([denied, "文档"], paths, { declared: { AC2: [second] } }), /AC2.*AC1.*冲突/, denied);
      }
    }
  }
  for (const second of [" 手册", " 文件 ./手册", "./手册", "`手册`", "[详情](手册)"]) {
    const item = "文件 指南和" + second + " 都必须存在。";
    const paths = ["指南", "手册"];
    for (const selected of [[], paths]) {
      assert.deepEqual(deliverables([item], selected, { afterReview: true }), { AC1: paths }, item);
    }
  }
  for (const name of ["和平与发展", "和平与[id]/指南", "调和"]) {
    const item = "文件 " + name + " 必须存在。";
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: [name] }, item);
  }
});

test("只在路径外按相同标点分句，引用前后仍核对原文件及文件组的禁令", () => {
  const base = { AC1: ["result.txt"] };
  const paths = [...base.AC1, "README", "LICENSE", "docs/v1.2/notes.md", "other.md"];
  const ref = "详见 ./docs/v1.2/notes.md";
  for (const separator of ["。", ". ", "！", "! ", "？", "? ", "，", ", ", "；", "; "]) {
    for (const before of [true, false]) {
      for (const [subject, rule, banned] of [
        ["./README", "本文件禁止创建", ["README"]],
        ["./README 和 ./LICENSE 都", "也都不得创建", ["README", "LICENSE"]],
        ["./README", "禁止创建 ./other.md", ["other.md"]],
        ["./README", "说明字段 user.id 禁止创建", []],
      ]) {
        const note = (before ? [ref, rule] : [rule, ref]).join(separator);
        const item = "交付 result.txt，文件 " + subject + "不得修改（" + note + "）。";
        for (const selected of [paths, base.AC1]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([item], selected, { forbidden }), base, item);
          assert.deepEqual([...forbidden.keys()], banned, item);
        }
        for (const path of banned) {
          assert.throws(() => deliverables([item, "文档"], paths, { declared: { AC2: [path] } }), /AC2.*AC1.*冲突/, item);
        }
      }
    }
  }
});

test("说明括注不切断无扩展名文件组，漏选与漏报均须提示", () => {
  const base = ["result.txt", "README"];
  const paths = [...base, "LICENSE"];
  for (const detail of ["项目说明，详见 notes.md", "详见 notes.md。", "项目说明", "项目说明（背景）",
    "说明 `字段`", "详见 [说明](notes.md)，项目说明", "项目说明）（详见 notes.md"]) {
    const note = "（" + detail + "）";
    for (const group of ["README" + note + "和 LICENSE", "./README 和 LICENSE" + note,
      "README" + note + " 与 LICENSE" + note, "README" + note + "、LICENSE 和 NOTICE"]) {
      const names = group.endsWith("NOTICE") ? [...paths, "NOTICE"] : paths;
      const item = "交付 result.txt，文件 " + group + " 都必须存在。";
      assert.throws(() => deliverables([item], base), /AC1.*--file.*LICENSE/, item);
      assert.throws(() => deliverables([item], base, { declared: { AC1: base } }), /AC1.*--file.*LICENSE/, item);
      assert.throws(() => deliverables([item], names, { declared: { AC1: base } }), /AC1.*遗漏.*LICENSE/, item);
      for (const selected of [[], base, [...names, "notes.md"]]) {
        assert.deepEqual(deliverables([item], selected, { afterReview: true }), { AC1: names }, item);
      }
    }
  }
});

test("无约束的说明和参考保留整组禁令，局部要求和另起动作单独核对", () => {
  const base = { AC1: ["result.txt"] };
  const group = ["README", "LICENSE"];
  const paths = [...base.AC1, ...group, "notes.md", "other.md"];
  for (const detail of ["（项目说明，详见 notes.md）", "（详见 notes.md。）", "（背景）", "（背景（见 notes.md））", " (details) "]) {
    for (const rule of ["都不得创建", "都不得修改（也不得创建）"]) {
      const item = "交付 result.txt，文件 ./README" + detail + "和 ./LICENSE " + rule + "。";
      for (const selected of [paths, base.AC1, [...base.AC1, "README"]]) {
        const forbidden = new Map();
        assert.deepEqual(deliverables([item], selected, { forbidden }), base, item);
        assert.deepEqual([...forbidden.keys()], group, item);
      }
      for (const path of group) {
        assert.throws(() => deliverables([item, "文档"], paths, { declared: { AC2: [path] } }), /AC2.*AC1.*冲突/, item);
      }
    }
  }
  for (const [detail, required, banned] of [
    ["（项目说明（背景），可选）", ["LICENSE"], []],
    ["（项目说明，详见 notes.md，可选）", ["LICENSE"], []],
    ["（项目说明（背景），禁止创建）", ["LICENSE"], ["README"]],
    ["（项目说明（本文件禁止创建））", ["LICENSE"], ["README"]],
    ["（项目说明，详见 notes.md，禁止创建 ./other.md）", group, ["other.md"]],
  ]) {
    const item = "文件 README" + detail + "和 LICENSE 必须存在。";
    for (const selected of [[], paths]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], selected, { afterReview: true, forbidden }), { AC1: required }, item);
      assert.deepEqual([...forbidden.keys()], banned, item);
    }
  }
});

test("文件标记和连词后的说明不遮住前置动作，真实的局部条件只修饰相应文件", () => {
  const names = ["README", "LICENSE"];
  for (const path of ["和平与(tabs)/指南", "docs/(tabs)/README"]) {
    const item = "文件 " + path + "（项目说明）和 LICENSE 都必须存在。";
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: [path, "LICENSE"] }, item);
  }
  for (const detail of ["（项目说明）", "（参见 [说明](notes.md)）", "（字段 `user.id` 的值禁止修改）"]) {
    const pair = "文件 " + detail + "README" + detail + " 和 " + detail + "LICENSE" + detail;
    for (const selected of [[], [...names, "notes.md"]]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables(["交付" + pair], selected, { afterReview: true }), { AC1: names }, pair);
      assert.deepEqual(deliverables(["禁止创建" + pair], selected, { forbidden }), {}, pair);
      assert.deepEqual([...forbidden.keys()], names, pair);
    }
  }
  for (const [detail, required, denied] of [["项目说明，可选", ["README"], []], ["可选，详见 notes.md", ["README"], []],
    ["禁止创建", ["README"], ["LICENSE"]], ["项目说明，必交", names, []]]) {
    const item = "交付文件 README 和（" + detail + "）LICENSE。";
    for (const selected of [[], names]) {
      const forbidden = new Map();
      assert.deepEqual(deliverables([item], selected, { afterReview: true, forbidden }), { AC1: required }, item);
      assert.deepEqual([...forbidden.keys()], denied, item);
    }
  }
});

test("连词后连续说明不吞掉下一文件的标记，前项可选时仍检查后项", () => {
  const base = { AC1: ["result.txt"] };
  const selected = [...base.AC1, "README"];
  const paths = [...selected, "LICENSE", "notes.md"];
  const required = { AC1: [...base.AC1, "LICENSE"] };
  for (const detail of ["（项目说明）（详见 notes.md）", "（项目说明，详见 notes.md）", "（说明）（附注）", "（背景（说明））（详见 `notes.md`）"]) {
    for (const join of ["和", "与文件 ", "、文件：", " and file "]) {
      const item = "交付 result.txt，文件 README（可选）" + join + detail + "LICENSE 必须存在。";
      assert.throws(() => deliverables([item], selected), /AC1.*--file.*LICENSE/, item);
      assert.throws(() => deliverables([item], selected, { declared: base }), /AC1.*--file.*LICENSE/, item);
      assert.throws(() => deliverables([item], paths, { declared: base }), /AC1.*遗漏.*LICENSE/, item);
      assert.deepEqual(deliverables([item], selected, { afterReview: true }), required, item);
      assert.deepEqual(deliverables([item], paths, { declared: required }), required, item);
    }
  }
});

test("重复文件标记和连词两侧的限定分别核对，不调换可选、必交和禁令对象", () => {
  const base = ["result.txt"];
  const pair = [...base, "README", "LICENSE"];
  for (const marker of ["文件", "文件：", ""]) {
    for (const note of ["", "（说明）（附注）", "（详见 notes.md。）"]) {
      for (const [left, right, targets, banned] of [
        ["", "（可选）", ["README"], []], ["", "（禁止创建）", ["README"], ["LICENSE"]],
        ["（可选）", "（禁止创建）", [], ["LICENSE"]], ["（禁止创建）", "（可选）", [], ["README"]],
        ["（必交）", "（可选）", ["README"], []], ["（可选）", "（必交）", ["LICENSE"], []],
        [" 禁止创建", "（必交）", ["LICENSE"], ["README"]], [" 必须存在", "（禁止创建）", ["README"], ["LICENSE"]],
      ]) {
        const item = "交付 result.txt，交付文件 README" + left + " 和" + marker + note + right + "LICENSE。";
        const expected = { AC1: [...base, ...targets] };
        for (const selected of [pair, base, [...base, "README"], [...base, "LICENSE"]]) {
          const forbidden = new Map();
          assert.deepEqual(deliverables([item], selected, { afterReview: true, forbidden }), expected, item);
          assert.deepEqual([...forbidden.keys()], banned, item);
        }
        assert.deepEqual(deliverables([item], pair, { declared: expected }), expected, item);
        if (targets.length) assert.throws(() => deliverables([item], pair, { declared: { AC1: base } }), /遗漏/, item);
        for (const path of banned) {
          assert.throws(() => deliverables([item], pair, { declared: { AC1: [...expected.AC1, path] } }), /冲突/, item);
          assert.throws(() => deliverables([item, "文档"], pair, { declared: { AC2: [path] } }), /AC2.*AC1.*冲突/, item);
        }
      }
    }
  }
});

test("字段和引用括注后仍要识别引号内的文件，完整动作后裸名范围不明时提示拆分", () => {
  const pair = ["README", "LICENSE"];
  for (const detail of ["说明字段 `user.id` 的值禁止修改", "详见 notes.md，项目说明"]) {
    const item = "交付文件 `README` 和（" + detail + "）`LICENSE`。";
    assert.throws(() => deliverables([item], ["README"]), /--file.*LICENSE/, item);
    assert.deepEqual(deliverables([item], [], { afterReview: true }), { AC1: pair }, item);
    assert.deepEqual(deliverables([item], pair), { AC1: pair }, item);
  }
  for (const predicate of ["必须存在", "禁止创建"]) {
    const item = "交付文件 README " + predicate + " 和 LICENSE。";
    for (const selected of [pair, []]) {
      assert.throws(() => deliverables([item], selected, { afterReview: true }), /AC1.*LICENSE.*拆分/, item);
    }
  }
  const forbidden = new Map();
  assert.deepEqual(deliverables(["文件 README 和 LICENSE 不得创建或是修改。"], [], { forbidden }), {});
  assert.deepEqual([...forbidden.keys()], pair);
});

test("说明字段的限制不能改写同一文件的前置可选、必交或禁令", () => {
  const base = ["result.txt", "README"];
  const paths = [...base, "guide.md", "LICENSE", "notes.md"];
  for (const rule of ["可选", "禁止创建", "必交"]) {
    for (const detail of ["说明哪些字段不得修改", "说明字段 `user.id` 的值禁止创建", "说明哪些字段不得修改，详见 notes.md"]) {
      for (const target of ["（" + rule + "）guide.md（" + detail + "）", "（" + detail + "）guide.md（" + rule + "）",
        "guide.md（" + detail + "，" + rule + "）", "guide.md（" + rule + "）（" + detail + "）"]) {
        for (const others of [["README"], [], ["README", "LICENSE"]]) {
          for (const position of new Set([others.length, 0, Math.min(1, others.length)])) {
            const tokens = [...others];
            tokens.splice(position, 0, target);
            const item = "交付 result.txt，交付文件 " + tokens.join(" 和文件") + "。";
            const files = [...others];
            if (rule === "必交") files.splice(position, 0, "guide.md");
            const expected = { AC1: ["result.txt", ...files] };
            for (const selected of [expected.AC1, paths]) {
              const forbidden = new Map();
              assert.deepEqual(deliverables([item], selected, { forbidden }), expected, item);
              assert.deepEqual([...forbidden], rule === "禁止创建" ? [["guide.md", "AC1"]] : [], item);
              assert.deepEqual(deliverables([item], selected, { declared: expected }), expected, item);
            }
            assert.deepEqual(deliverables([item], [], { afterReview: true }), expected, item);
            if (rule === "必交") {
              assert.throws(() => deliverables([item], paths.filter(path => path !== "guide.md")), /--file.*guide/, item);
              assert.throws(() => deliverables([item], paths, { declared: { AC1: ["result.txt", ...others] } }), /遗漏.*guide/, item);
            } else {
              assert.throws(() => deliverables([item], paths, { declared: { AC1: [...expected.AC1, "guide.md"] } }), /冲突.*guide/, item);
              const cross = () => deliverables([item, "文档"], paths, { declared: { AC2: ["guide.md"] } });
              if (rule === "禁止创建") assert.throws(cross, /AC2.*AC1.*冲突.*guide/, item);
              else assert.deepEqual(cross(), { ...expected, AC2: ["guide.md"] }, item);
            }
          }
        }
      }
    }
  }
});

test("说明引用不额外要求交付，明确必交和禁止创建同一文件时提示拆分", () => {
  const paths = ["result.txt", "README", "guide.md", "other.md"];
  const stem = "交付 result.txt，交付文件 README 和文件";
  for (const rule of ["可选", "必交", "禁止创建"]) {
    const item = stem + "（" + rule + "）guide.md 必须说明如何打开 other.md。";
    const expected = { AC1: paths.slice(0, rule === "必交" ? 3 : 2) };
    const forbidden = new Map();
    assert.deepEqual(deliverables([item], paths, { forbidden }), expected, item);
    assert.deepEqual([...forbidden.keys()], rule === "禁止创建" ? ["guide.md"] : [], item);
  }
  for (const guide of ["（必交）guide.md（说明哪些字段不得修改，本文件禁止创建）",
    "（禁止创建）guide.md（说明哪些字段不得修改，必交）", "guide.md（必交）（本文件禁止创建）",
    "guide.md（禁止创建，说明哪些字段不得修改，必交）"]) {
    for (const selected of [paths, paths.slice(0, 2)]) {
      assert.throws(() => deliverables([stem + guide + "。"], selected), /AC1.*guide.*冲突.*拆分/, guide);
    }
  }
});
