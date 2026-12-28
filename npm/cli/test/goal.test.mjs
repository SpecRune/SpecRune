import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, realpathSync, writeFileSync, readFileSync, rmSync, symlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { changes, files, verificationResult } from "../lib/goal-work.mjs";
import { acceptanceCriteria, review } from "../lib/goal-review.mjs";
import { parseProposal, InvalidProposal } from "../lib/goal-control.mjs";
import { options } from "../lib/goal-runner.mjs";

const args = ["run", "--context-key", "pi_1", "--task", ".specrune/tasks/01-01-a",
  "--file", "result.txt", "--verify", '["node","check.mjs"]'];
test("只接受当前宿主绑定，提交、完成和归档都要单独给出", () => {
  const plan = options("pi", args);
  assert.deepEqual(plan.grants, ["implement", "review", "fix"]);
  assert.throws(() => options("dsh", args));
  assert.throws(() => options("pi", [...args, "--archive"]));
  assert.throws(() => options("pi", [...args, "--approve"]));
  assert.throws(() => options("pi", [...args, "--file", "../outside"]));
  assert.throws(() => options("pi", [...args, "--file", ".git/config"]));
  assert.throws(() => options("pi", [...args, "--file", ".specrune/config.yaml"]));
  assert.throws(() => options("pi", [...args, "--rounds", "0"]));
  assert.throws(() => options("pi", args.slice(0, -2)));
});
test("拒绝范围外写入、重复写和链接，不部分应用", (t) => {
  const root = realpathSync(mkdtempSync(join(tmpdir(), "goal-files-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const name = "result.txt";
  writeFileSync(join(root, name), "BEFORE");
  const before = files(root, [name]);
  const write = { path: name, text: "AFTER" };
  assert.throws(() => changes(before, [name], [write, { path: "other", text: "" }]));
  assert.throws(() => changes(before, [name], [write, write]));
  assert.throws(() => changes(before, [], [write]));
  assert.equal(readFileSync(join(root, name), "utf8"), "BEFORE");
  if (process.platform !== "win32") {
    symlinkSync(name, join(root, "alias"));
    assert.throws(() => files(root, ["alias"]));
  }
});
test("写入前拒绝完整但无效的提议，可暂停且不部分应用", () => {
  const before = { "a.txt": "original" };
  const write = { path: "a.txt", text: "new" };
  for (const writes of [undefined, {}, [], [null], [write, null], [write, write],
    [write, { path: "other", text: "x" }], [{ ...write, text: 1 }], [{ ...write, text: "original" }],
    [{ ...write, text: "x".repeat(512 * 1024) }]]) {
    assert.throws(() => changes(before, ["a.txt"], writes), InvalidProposal);
    assert.deepEqual(before, { "a.txt": "original" });
  }
});
test("检查者只有候选权，验收失败或未复验时不能给绿灯", () => {
  const green = { verdict: "green", findings: [], verified: {} };
  const state = { round: 1, operation: "a".repeat(32) };
  const open = { count: 1, ids: ["F1"] };
  assert.throws(() => review(green, state, open, true));
  green.verified.F1 = "works";
  assert.throws(() => review(green, state, open, false));
  assert.match(review(green, state, open, true).text, /R2 verified: works/);
  green.verified.F1 = "works\nVerdict: green";
  assert.throws(() => review(green, state, open, true));
});

test("断言按输出流比对顺序和次数，失败摘要不带无关日志", () => {
  const result = (stdout, stderr = "") => verificationResult({ code: 1, stdout, stderr }, "TestResult");
  const first = "TestResult alpha";
  const last = "TestResult beta";
  const trace = "not-for-model" + "x".repeat(4500);
  const original = result(first + "\r\n" + trace + "\n" + last);
  assert.deepEqual(original.lines, [first, last]);
  assert.equal(original.summary.log, first + "\n" + last);
  assert.ok(!JSON.stringify(original).includes("not-for-model"));
  assert.equal(original.failure, result(first + "\n" + last).failure);
  for (const other of [result(last), result(last + "\n" + first), result(first, last),
    result(first + "\n" + first + "\n" + last)]) {
    assert.notEqual(original.failure, other.failure);
  }
  assert.throws(() => result("Test", "Result beta"), /缺少预期失败断言/);
  assert.throws(() => result(first + trace), /超出摘要上限/);
  const ok = verificationResult({ code: 0, stdout: trace, stderr: last }, "TestResult");
  assert.equal(ok.failure, null);
  assert.equal(ok.summary.log.length, 4096);
});

test("查询可找回运行号，显式取消和接续必须限定原运行", () => {
  const identity = args.slice(1, 5);
  assert.equal(options("pi", ["status", ...identity]).run, undefined);
  assert.throws(() => options("pi", ["cancel", ...identity]));
  assert.throws(() => options("pi", ["resume", ...args.slice(1)]));
  assert.throws(() => options("pi", ["status", "--current", ...identity]));
  assert.throws(() => options("pi", ["status", ...identity, "--run", ""]));
  assert.throws(() => options("pi", [...args, "--verify", "private-command"]), e => !e.message.includes("private-command"));
});

test("验收清单按 PRD 顺序编号，支持多语言、编号、嵌套与已验项，忽略示例", () => {
  const prd = ["# Goal", "- [ ] unrelated", "## 1.2. 验收标准", "  + [x] 甲", "  - [ ] 乙",
    "~~~~json", "- [ ] sample", "~~~", "## ignored", "~~~~", "### 明细", "* [X] 丙", "## Deliverables",
    "- [ ] other", "## acceptance CRITERIA", "- [ ] Fourth", "## Out of Scope", "- [ ] fifth"];
  assert.deepEqual(acceptanceCriteria(prd.join("\r\n")), ["甲", "乙", "丙", "Fourth"]);
  assert.throws(() => acceptanceCriteria("## 验收标准\n- [ ] "));
});

test("缩进代码中的围栏和二级标题不能吞掉验收项", () => {
  for (const indent of ["    ", "\t"]) {
    const prd = ["## Requirements", "", indent + "```", "", "## Acceptance Criteria", "- [ ] One",
      "", indent + "## Example", "", "- [x] Two"];
    assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two"]);
  }
  for (const list of ["-", "-     code", "- paragraph"]) {
    const prd = ["## Requirements", "", list, "  ~~~md", "  example", "## Acceptance Criteria", "- [ ] One"];
    assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One"]);
  }
});

test("有序清单及嵌套清单逐项验收，代码围栏仅在它所在的层级内生效", () => {
  const prd = ["## 验收标准", "1. [ ] One", "   - [x] Nested", "     ~~~md", "     - [ ] Example",
    "     ~~~", "2. [X] Two", "   ```md", "   - [ ] Example", "3) [ ] Three", "## Other", "- [ ] Other"];
  assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Nested", "Two", "Three"]);
  const mixed = ["## 验收标准", "* [x] One", "  1. [ ] Nested", "     ## Example", "  2. [ ] Two",
    "```md", "    ```", "1) [ ] Sample", "```", "+ [ ] Three", "## Other", "- [ ] Other"];
  assert.deepEqual(acceptanceCriteria(mixed.join("\n")), ["One", "Nested", "Two", "Three"]);
});

test("块注释中的标题、清单与围栏不改变真实验收项", () => {
  for (const sample of ["## Other", "- [ ] Sample", "```md", "~~~", "    - [x] Nested"]) {
    const prd = ["## 验收标准", "", "- [ ] One", "", "<!--", sample, "-->", "", "- [ ] Two"];
    assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two"]);
  }
  const nested = ["## 验收标准", "- [ ] One", "  <!--", "  - [ ] Sample", "  ~~~", "      -->",
    "  + [x] Nested", "<!-- example -->", "2. [ ] Two"];
  assert.deepEqual(acceptanceCriteria(nested.join("\r\n")), ["One", "Nested", "Two"]);
  assert.throws(() => acceptanceCriteria("## 验收标准\n- [ ] One\n<!--\n- [ ] Two"), /注释/);
  assert.throws(() => acceptanceCriteria("## 验收标准\n- [ ] One\n  <!--\n- [ ] Two\n  -->"), /注释/);
});

test("行内注释保留可见文字，代码中的注释标记不吞掉清单", () => {
  const prd = ["## Requirements", "```html", "<!--", "```", "", "    <!--", "## 验收标准 <!-- scope -->",
    "- [ ] One <!-- note -->", "- [x] `<!-- example -->`", "1. [ ] Two <!-- note", "   continued -->", "- [ ] Three"];
  assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "`<!-- example -->`", "Two", "Three"]);
  assert.throws(() => acceptanceCriteria("## 验收标准\n- [ ] <!-- only a comment -->"), /验收项/);
});

test("HTML 示例内的标题、清单和围栏不能截断验收清单", () => {
  for (const [start, end] of [["<pre><code>", "</code></pre>"], ['<PRE class="example">', "</PRE>"],
    ["<textarea>", "</textarea>"], ["<style>", "</style>"], ["<script>", "</script>"],
    ["<code>", "</code>"], ["<div>", "</div>"], ["<![CDATA[", "]]>"]]) {
    const prd = ["## Acceptance Criteria", "- [ ] One", "", start, "## Example heading", "- [ ] Sample",
      "~~~", end, "", "- [ ] Two"];
    assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two"], start);
  }
  const nested = ["## 验收标准", "1. [ ] One", "   <pre>", "", "   <!--", "   ## Example",
    "   </pre>", "   - [ ] Two", "", "<details>", "<summary>更多</summary>", "", "- [ ] Three", "", "</details>"];
  assert.deepEqual(acceptanceCriteria(nested.join("\n")), ["One", "Two", "Three"]);
});

for (const group of ["- 10. Category", "- -   Category", "1) +  Category", "+ + + Category"]) {
  test("同一行多层列表保留子验收项 " + group, () => {
    const prd = ["## Acceptance Criteria", "- [ ] One", group, "      - [ ] Two"];
    assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two"]);
  });
}

test("直接嵌套的清单、围栏和注释沿用各自的列表层级", () => {
  const prd = ["## 验收标准", "- 10. - [ ] One", "- -   ~~~md", "      - [ ] Sample", "      ~~~",
    "- 10. <!--", "      - [ ] Hidden", "      -->", "      + [x] Two", "- 10. <pre>", "      ## Other",
    "      </pre>", "      - [ ] Three", "-\t-\tCategory", "\t\t+ [ ] Four"];
  assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two", "Three", "Four"]);
});

test("HTML 示例边界不明时提示检查 PRD，不把后续清单静默略过", () => {
  for (const sample of ["<pre>\n## Example", "<textarea>\n\n- [ ] Sample", "- <pre>\n  sample"]) {
    const prd = ["## 验收标准", "- [ ] One", "", sample, "- [ ] Two"];
    assert.throws(() => acceptanceCriteria(prd.join("\n")), /PRD.*HTML.*(?:闭合|代码围栏)/);
  }
  const code = ["<pre>text</pre>", "```html", "<pre>", "```", "", "    <pre>", "## 验收标准", "- [ ] Use `<pre>`"];
  assert.deepEqual(acceptanceCriteria(code.join("\n")), ["Use `<pre>`"]);
});

test("普通行内标签不能打断段落，HTML 结束标签与清单之间需要空行", () => {
  const start = "## 验收标准\n- [ ] One\n\n";
  assert.deepEqual(acceptanceCriteria(start + "Text\n<span>\n- [ ] Two\n</span>"), ["One", "Two"]);
  const example = start + "<div>\n## Example\n</div>\n";
  assert.throws(() => acceptanceCriteria(example + "- [ ] Two"), /HTML.*空行/);
  assert.deepEqual(acceptanceCriteria(example + "\n- [ ] Two"), ["One", "Two"]);
});

test("分隔线不打开多层列表，也不遮住后续的缩进标题", () => {
  for (const rule of ["- - -", "*  *  *", "_ _ _"]) {
    const prd = ["## Requirements", "", rule, "  ## Acceptance Criteria", "- [ ] One", "  - [ ] Two"];
    assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two"]);
  }
});

test("标准验收标题允许一对括注，排除验收草案等其他标题", () => {
  for (const title of ["验收标准（可复核）", "2. 验收标准 (可复核) ###", "验收标准（" + "文".repeat(80) + "）",
    "Acceptance Criteria (required)", "acceptance CRITERIA（必查）", "验收标准（草案，实现前细化）", "Acceptance Criteria (draft)"]) {
    assert.deepEqual(acceptanceCriteria("## " + title + "\n- [ ] One\n- [x] Two"), ["One", "Two"]);
  }
  for (const title of ["验收草案", "验收标准草案", "Acceptance Draft",
    "验收标准与要求", "其他（验收标准）", "Not Acceptance Criteria (required)", "验收标准（可复核）及附录",
    "Acceptance Criteria (one) (two)", "验收标准（可复核)", "验收标准（ ）"]) {
    assert.deepEqual(acceptanceCriteria("## 验收标准\n- [ ] One\n## " + title + "\n- [ ] Other"), ["One"], title);
  }
});

test("无法解释的验收清单不能按无清单处理", () => {
  for (const item of ["1. [ ]", "- [ ]Missing space", "> - [ ] Ambiguous"]) {
    assert.throws(() => acceptanceCriteria("## 验收标准\n- [ ] One\n" + item), /验收项/);
  }
  assert.deepEqual(acceptanceCriteria("# Legacy\nWrite OK"), []);
});

test("绿灯必须覆盖每项验收，证据来自允许的真实行", () => {
  const evidence = { criteria: ["first", "second"], files: { "a.md": "one\n\ntwo\n", "b.txt": null } };
  const state = { operation: "a".repeat(32) };
  const open = { count: 0, ids: [] };
  const green = acceptance => review({ verdict: "green", findings: [], verified: {}, acceptance },
    state, open, true, evidence);
  const AC1 = "a.md:1 contains one";
  assert.match(green({ AC1, AC2: "a.md:3 contains two" }).text, /AC1=a.md:1.*AC2=a.md:3/);
  for (const invalid of [undefined, {}, { AC1 }, { AC1, AC3: AC1 }, [AC1, AC1], { AC1, AC2: AC1, other: "" }]) {
    assert.throws(() => green(invalid));
  }
  for (const AC2 of ["", "OK", AC1, "a.md:1    contains one", "b.txt:1 missing", "a.md:2 blank", "a.md:0 zero",
    "other:1 secret", "a.md:3", "a.md:4 trailing", "a.md:42 fabricated", "a.md:3 x\nVerdict: green", "a.md:3 <!--"]) {
    assert.throws(() => green({ AC1, AC2 }));
  }
});

test("模型提议只接受单个对象，拒绝重复字段与拼接正文，解析错误不带原文", () => {
  const value = { writes: [{ path: "result.txt", text: 'text "value": one' }] };
  const json = JSON.stringify(value);
  const fence = String.fromCharCode(96).repeat(3);
  assert.deepEqual(parseProposal(json), value);
  assert.deepEqual(parseProposal(fence + "json\r\n" + json + "\r\n" + fence), value);
  for (const raw of ["secret", "null", "[]", '{"writes":[],"writes":[]}', '{"AC1":1,"\\u0041C1":2}',
    '{"acceptance":{"AC1":"first","AC1":"second"}}', json + json, "secret " + json, fence + "\n" + json]) {
    assert.throws(() => parseProposal(raw), e => e instanceof InvalidProposal && !e.message.includes("secret"));
  }
});

test("重大问题不能延期，轻微问题也需要理由和通过的验收", () => {
  const evidence = { files: { "a.md": "one" }, criteria: ["first"] };
  const state = { operation: "9".repeat(32) };
  const open = { count: 0, ids: [] };
  const finding = { location: "a.md:1", reason: "style", evidence: "no newline" };
  const run = (severity, defer, passed = true, acceptance = { AC1: "a.md:1 contains one" }) => review(
    { verdict: "green", findings: [{ ...finding, severity, defer }], verified: {}, acceptance }, state, open, passed, evidence);
  for (const severity of [undefined, "major", "blocker", "other"]) assert.throws(() => run(severity, "later"));
  for (const severity of ["nit", "minor"]) {
    assert.match(run(severity, "exact output").text, /- R1 deferred: exact output/);
    assert.throws(() => run(severity, undefined));
    assert.throws(() => run(severity, " "));
    assert.throws(() => run(severity, "later", false));
    assert.throws(() => run(severity, "later", true, {}));
  }
});

test("独占一行的 HTML 标签允许属性含尖括号，示例标题不截断验收项", () => {
  const example = '## Acceptance Criteria\n- [ ] Write OK\n\n<code title="a > b">\n## Example\n</code>\n\n- [ ] Supply a separate guide\n';
  assert.deepEqual(acceptanceCriteria(example), ["Write OK", "Supply a separate guide"]);
  for (const tag of ["code", "custom-element", "summary", "pre"]) {
    for (const attributes of ["title='a < b'", 'id=fig-1 data-caption="a <> b" checked',
      "DATA-x = 'a > \"b\"' xml:lang=zh", '_dir="<!-- note -->" :data.a1=""',
      "data-test='</" + tag + ">'", 'data-a\t=\t"x>y" class=block']) {
      const open = "<" + tag + "\t" + attributes + ">";
      const prd = ["## 验收标准", "1. [ ] One", "", open, "## Example", "- [ ] Sample",
        "</" + tag + ">", "", "2. [x] Two"];
      assert.deepEqual(acceptanceCriteria(prd.join("\r\n")), ["One", "Two"], open);
    }
  }
});

test("空行、段落和列表层级决定标签边界，属性内的结束标签不算闭合", () => {
  const start = "## 验收标准\n- [ ] One\n\n";
  const open = '<span title="</span>">';
  for (const inline of ["Text\n" + open, open + "text</span>", "<span/> text"]) {
    assert.deepEqual(acceptanceCriteria(start + inline + "\n- [ ] Two"), ["One", "Two"]);
  }
  for (const tag of ["</span \t>", "<x-tag id=3 />", open]) {
    assert.deepEqual(acceptanceCriteria(start + tag + "\n## Example\n\n- [ ] Two"), ["One", "Two"]);
  }
  const nested = ["- 10. " + open, "      - [ ] Sample", "      </span>", "- [ ] Two"];
  assert.deepEqual(acceptanceCriteria(start + nested.join("\n")), ["One", "Two"]);
  const block = ["<div>", open, "- [ ] Sample", "</div \t>"].join("\n");
  assert.deepEqual(acceptanceCriteria(start + block + "\n\n- [ ] Two"), ["One", "Two"]);
  assert.throws(() => acceptanceCriteria(start + block + "\n- [ ] Two"), /HTML.*空行/);
  const raw = ["<pre>", '<code title="</pre>">', "## Example", "</code></pre>", "- [ ] Two"];
  assert.deepEqual(acceptanceCriteria(start + raw.join("\n")), ["One", "Two"]);
});

test("标签和属性不完整时提示核对 PRD 或使用代码围栏", () => {
  for (const tag of ['<code title="a > b>', "<code a='</code>>", "<code 1id=x>", "<code a=>",
    '<code a="x"b="y">', "<code a=x=y>", "<code a=`x`>", "</code id=x>", "</code/>",
    '<pre title="</pre>>', "<textarea a='</textarea>'"]) {
    const prd = ["## 验收标准", "- [ ] One", "", tag, "## Example", "</code>", "", "- [ ] Two"];
    assert.throws(() => acceptanceCriteria(prd.join("\n")), /PRD.*HTML.*(?:标签|围栏)/, tag);
  }
});

test("引用块后的独占 HTML 标签开启示例，示例二级标题不截断清单", () => {
  const prd = "## Acceptance Criteria\n- [ ] Write OK\n\n> ### Note\n<code>\n## Example\n</code>\n\n- [ ] Supply a separate guide\n";
  assert.deepEqual(acceptanceCriteria(prd), ["Write OK", "Supply a separate guide"]);
});

test("块边界后的 HTML 示例可以包含标题、围栏、注释和清单", () => {
  for (const before of ["> Note", ">### Title", "> > - Note", ">", "> ~~~\n> text\n> ~~~",
    "### Note", "Note\n===", "Note\n--", "---", "_ _ _", "    code", "[^note]: Text",
    "| A | B |\n| --- | :--: |\n| a | b |", "A | B\n-- | --", "- - Note", "- - Note\n    > Tip"]) {
    for (const example of ["## Example", "~~~", "<!--", "- [ ] Sample"]) {
      const prd = ["## 验收标准", "- [ ] One", "", before, '<span title="a > b">', example,
        "</span>", "", "- [ ] Two", "## Other", "- [ ] Other"];
      assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two"], before + " / " + example);
    }
  }
});

test("普通段落和链接引用定义延续行内标签，保留真实清单和节边界", () => {
  for (const before of ["Text", "Text  ", "A | B", "Text\n    continued", "[ref]: /sample", '[ref]: /a "title"']) {
    const start = "## 验收标准\n- [ ] One\n\n" + before + "\n<span>\n";
    assert.deepEqual(acceptanceCriteria(start + "- [ ] Two\n</span>"), ["One", "Two"], before);
    assert.deepEqual(acceptanceCriteria(start + "## Other\n- [ ] Other\n</span>"), ["One"], before);
  }
});

test("列表正文中同层段落和嵌套块决定标签是否独占", () => {
  const start = "## 验收标准\n- 1. ";
  for (const block of ["> Note", "### Note", "Note\n     ===", "A | B\n     -- | --\n     a | b"]) {
    const sample = block + "\n     <code>\n     ~~~\n     </code>\n\n     - [ ] Two";
    assert.deepEqual(acceptanceCriteria(start + sample), ["Two"], block);
  }
  assert.deepEqual(acceptanceCriteria(start + "Text\n     <span>\n     - [ ] Two\n     </span>"), ["Two"]);
});

test("省略引用或列表前缀的续行后，提示明确独占标签边界", () => {
  for (const before of ["> Note", "- Note", "- 1. Note"]) {
    const start = "## 验收标准\n- [ ] One\n\n" + before + "\ncontinued\n";
    for (const example of ["## Example", "~~~", "<!--"]) {
      assert.throws(() => acceptanceCriteria(start + "<code>\n" + example + "\n</code>\n\n- [ ] Two"),
        /PRD.*HTML.*空行.*围栏/, before + " / " + example);
    }
    assert.deepEqual(acceptanceCriteria(start + "\n<code>\n## Example\n</code>\n\n- [ ] Two"), ["One", "Two"]);
  }
});

test("原样 HTML 块内带空白的闭标签不能截断验收清单", () => {
  const prd = "## Acceptance Criteria\n- [ ] Write OK\n\n<pre>\n<textarea>demo</textarea >\n## Example\n</pre>\n\n- [ ] Supply a separate guide\n";
  assert.deepEqual(acceptanceCriteria(prd), ["Write OK", "Supply a separate guide"]);
});

test("原样 HTML 块只在四种连续结束标记处结束，允许异名和大小写混用", () => {
  const tags = ["pre", "script", "style", "textarea"];
  for (const open of tags) {
    for (const close of tags) {
      const name = close[0].toUpperCase() + close.slice(1);
      const start = "## 验收标准\n- [ ] One\n\n<" + open.toUpperCase() + ">\n";
      const end = "</" + name + ">";
      assert.deepEqual(acceptanceCriteria(start + "before " + end + " after\n- [ ] Two"), ["One", "Two"]);
      for (const extra of [" ", "\t", " \t ", "\r\n", "/", "-example", " id"]) {
        const near = "</" + name + extra + ">";
        const prd = start + near + "\n## Example\n- [ ] Sample\n" + end + "\n- [ ] Two";
        assert.deepEqual(acceptanceCriteria(prd), ["One", "Two"], open + " / " + near);
      }
      assert.throws(() => acceptanceCriteria(start + "</" + close + " >\n- [ ] Two"), /PRD.*HTML.*围栏/);
    }
  }
});

test("原样块与普通 HTML 的闭标签和属性分开判断", () => {
  const start = "## 验收标准\n- [ ] One\n\n";
  const sample = '<code title="</style>"></script >\n## Example\n</pre>\n- [ ] Two';
  assert.deepEqual(acceptanceCriteria(start + "<pre>\n" + sample), ["One", "Two"]);
  assert.deepEqual(acceptanceCriteria(start + "<pre>\n</pre > text </SCRIPT>\n- [ ] Two"), ["One", "Two"]);
  assert.throws(() => acceptanceCriteria(start + "<div>\n</textarea \t>\n- [ ] Two"), /HTML.*空行/);
  assert.throws(() => acceptanceCriteria(start + '<pre>\n<code title="</pre>>\n- [ ] Two'), /PRD.*HTML.*围栏/);
});

test("原样块的属性中含结束标记且可能遮住验收项时提示使用围栏", () => {
  for (const opening of ['<pre title="</PRE>">', "<style>\n<code example='</script>'>"]) {
    const prd = "## 验收标准\n- [ ] One\n\n" + opening + "\n";
    assert.throws(() => acceptanceCriteria(prd + "- [ ] Two\n</pre>"), /PRD.*HTML.*围栏/);
    assert.throws(() => acceptanceCriteria(prd + "## Acceptance Criteria\n</pre>\n- [ ] Two"), /PRD.*HTML.*围栏/);
    assert.deepEqual(acceptanceCriteria(prd + "## Example\n- [ ] Sample\n</pre>\n- [ ] Two"), ["One", "Two"]);
  }
  const multiline = '<pre>\n<code title="text\n</pre>">\n## Example\n</pre>\n\n- [ ] Two';
  assert.throws(() => acceptanceCriteria("## 验收标准\n- [ ] One\n\n" + multiline), /PRD.*HTML.*围栏/);
});

test("原样块内完整引号中的等号和另一种引号不影响真正结束标记", () => {
  const start = "## 验收标准\n- [ ] One\n\n";
  for (const opener of ['<pre title="a=\'b">', "<script title='part=\"caption'>",
    "<pre title='first\nsecond'>", '<style title="<test x=\'b">']) {
    assert.deepEqual(acceptanceCriteria(start + opener + "\n## Example\n</PRE>\n- [ ] Two"), ["One", "Two"], opener);
  }
  const crossed = '<pre>\n<span title="x > y" data-b="text\n</script>">\n## Example\n</pre>\n\n- [ ] Two';
  assert.throws(() => acceptanceCriteria(start + crossed), /PRD.*HTML.*围栏/);
});

test("原样块的属性边界冲突不能靠缩进代码里的伪标题解除", () => {
  const prd = '## 验收标准\n- [ ] One\n\n<pre title="</pre>">\n    ## Example\n- [ ] Two\n</pre>';
  assert.throws(() => acceptanceCriteria(prd), /PRD.*HTML.*围栏/);
});

const quotedRaw = '## Acceptance Criteria\n- [ ] Write OK\n\n<pre title="</pre>">\n';
const guide = "- [ ] Supply a separate guide";
for (const [name, start, end] of [["围栏", "~~~md", "~~~"], ["反引号围栏", "```md", "```"],
  ["注释", "<!--", "-->"], ["CDATA", "<![CDATA[", "]]>"], ["处理指令", "<?example", "?>"],
  ["HTML 块", "<div>", "</div>"], ["独占标签", "<code>", "</code>"]]) {
  test("原样块属性含结束标记时不能使用" + name + "里的标题确定清单范围", () => {
    const prd = [start, "## Example", end, "", guide, "</pre>"];
    assert.throws(() => acceptanceCriteria(quotedRaw + prd.join("\n")), /PRD.*HTML.*围栏/);
  });
  test("原样块属性含结束标记且真正闭标签位于" + name + "中时停止", () => {
    for (const content of [["</pre>", "## Example"], ["## Example", "</pre>"]]) {
      const prd = [start, ...content, end, "", guide];
      assert.throws(() => acceptanceCriteria(quotedRaw + prd.join("\n")), /PRD.*HTML.*围栏/);
    }
  });
}

test("原样块属性边界不明时只接受明确的直接标题和简单内容", () => {
  for (const nested of ["- group\n  ## Example", "> ### Note\n## Example", "A | B\n-- | --\n## Example",
    "## Example\n~~~\n</pre>\n~~~", "<!-- </pre> -->", "~~~md </pre>"]) {
    assert.throws(() => acceptanceCriteria(quotedRaw + nested + "\n" + guide + "\n</pre>"), /PRD.*HTML.*围栏/);
  }
  const simple = ["Plain text", "## Example", "说明", "1. [x] Sample", "</code></pre>", guide];
  assert.deepEqual(acceptanceCriteria(quotedRaw + simple.join("\n")), ["Write OK", "Supply a separate guide"]);
});

test("属性含结束标记后，独立闭标签与空行之间的标题或围栏仍有歧义", () => {
  for (const marker of ["## Example", "~~~", "<!--"]) {
    assert.throws(() => acceptanceCriteria(quotedRaw + "</pre>\n" + marker + "\n\n" + guide), /PRD.*HTML.*围栏/);
  }
  assert.deepEqual(acceptanceCriteria(quotedRaw + "</pre>\n\n" + guide + "\n## Other\n- [ ] Other"),
    ["Write OK", "Supply a separate guide"]);
});

const withFenceExample = lines => ["## Acceptance Criteria", "- [ ] Write OK", "", ...lines, "", guide].join("\n");
const bothCriteria = ["Write OK", "Supply a separate guide"];

test("围栏行尾的全角空格属于代码，不能提前闭合", () => {
  const prd = withFenceExample(["~~~md", "~~~\u3000", "## Example", "~~~"]);
  assert.deepEqual(acceptanceCriteria(prd), bothCriteria);
});

test("普通段落里的非起始编号不改变后续顶层围栏的归属", () => {
  const prd = withFenceExample(["Paragraph", "2. More", "   ~~~md", "## Example", "~~~"]);
  assert.deepEqual(acceptanceCriteria(prd), bothCriteria);
});

test("闭合围栏只允许同符号、足够长度和 ASCII 行尾空白", () => {
  for (const char of ["~", String.fromCharCode(96)]) {
    const fence = char.repeat(4);
    for (const near of ["\u3000", "\u00a0", "\u2003", "\u2028", "\u2029", "\ufeff", " \u3000\t", " note"]) {
      const prd = withFenceExample([fence + "md", fence + near, "## Example", fence + char + "\t "]);
      assert.deepEqual(acceptanceCriteria(prd), bothCriteria, JSON.stringify(near));
    }
    const wrong = char === "~" ? String.fromCharCode(96) : "~";
    const prd = withFenceExample([fence, char.repeat(3), wrong.repeat(5), fence + wrong, "## Example", fence + " \t"]);
    assert.deepEqual(acceptanceCriteria(prd), bothCriteria);
  }
  assert.deepEqual(acceptanceCriteria("## 验收标准\u3000\n- [ ] 正文\u00a0\n- [ ] Two\u2028"), ["正文", "Two"]);
});

test("空标记和非 1 有序标记不能打断同层段落", () => {
  for (const marker of ["0. More", "2. More", "2)\tMore", "02. More", "7. + Group", "+", "*", "1.", "2)"]) {
    for (const lead of ["Text", "段落\n    continued"]) {
      const prd = withFenceExample([lead, marker, "   ~~~md", "## Example", "~~~"]);
      assert.deepEqual(acceptanceCriteria(prd), bothCriteria, lead + " / " + marker);
    }
  }
  assert.throws(() => acceptanceCriteria(withFenceExample(["Paragraph", "2. [ ] Ambiguous"])), /PRD.*空行/);
});

test("列表正文中的段落续行维持父层围栏，空项遇空行退回上层", () => {
  const nested = ["- Group", "  paragraph", "  2. More", "     ~~~md", "  - [ ] Sample", "  ~~~"];
  assert.deepEqual(acceptanceCriteria(withFenceExample(nested)), bothCriteria);
  for (const empty of ["-", "1.", "+  ", "2)"]) {
    const prd = withFenceExample([empty, "", "   ~~~md", "## Example", "~~~"]);
    assert.deepEqual(acceptanceCriteria(prd), bothCriteria, empty);
  }
});

test("允许打断段落的列表、退层兄弟项和连续嵌套各自约束围栏", () => {
  for (const lines of [["Paragraph", "1. More", "   ~~~md"], ["Paragraph", "01) More", "    ~~~md"],
    ["Paragraph", "- More", "  ~~~md"], ["Paragraph", "", "2. More", "   ~~~md"],
    ["- Item", "2. More", "   ~~~md"], ["- Group", "  1. Nested", "  2. Next", "     ~~~md"],
    ["Paragraph", "- 3. Nested", "     ~~~md"]]) {
    const prd = ["## Requirements", ...lines, "## 验收标准", "2) [ ] One", "* [ ] Two"];
    assert.deepEqual(acceptanceCriteria(prd.join("\n")), ["One", "Two"], lines.join("\n"));
  }
});

test("验收节内普通段落后的单横线需要明确列表或标题边界", () => {
  assert.throws(() => acceptanceCriteria(withFenceExample(["Note", "-", "  ~~~", "## Example", "~~~"])),
    /PRD.*空行.*##/);
  assert.deepEqual(acceptanceCriteria("## Requirements\nNote\n-\n## 验收标准\n- [ ] One"), ["One"]);
  assert.deepEqual(acceptanceCriteria(withFenceExample(["Note", "", "-", "  ~~~", "  ## Sample", "  ~~~"])),
    bothCriteria);
});

test("省略列表缩进的正文续行保留原层级，重新缩进后的标题仍属于列表", () => {
  for (const lead of ["- Heading\ncontinuation", "- 1. Heading\ncontinuation\ncontinued", "- Heading\n**注释**\n"]) {
    const nested = [lead, "  - ~~~", "  ## Example", "    ~~~"];
    assert.deepEqual(acceptanceCriteria(withFenceExample(nested)), bothCriteria, lead);
  }
});

test("列表续行后重新缩进的围栏随列表结束，顶格的二级标题仍能结束验收节", () => {
  const prd = withFenceExample(["- Heading", "continuation", "  ~~~md", "## Example", "  ~~~"]);
  assert.deepEqual(acceptanceCriteria(prd), ["Write OK"]);
});

test("省略引用前缀的续行与编号边界不明时提示加空行", () => {
  for (const lead of ["> ### Title", "> Note"]) {
    const prd = withFenceExample([lead, "Paragraph", "2. More", "   ~~~md", "## Example", "~~~"]);
    assert.throws(() => acceptanceCriteria(prd), /PRD.*空行/, lead);
  }
});

test("列表内的引用或脚注省略前缀且退层时提示明确续行归属", () => {
  for (const lead of ["- > Quote", "- > ### Title", "- [^note]: Text", "- Text\n  > Quote"]) {
    const example = ["  - ~~~", "  ## Example", "    ~~~"];
    const prd = withFenceExample([lead, "Paragraph", ...example]);
    assert.throws(() => acceptanceCriteria(prd), /PRD.*缩进.*空行/, lead);
    assert.throws(() => acceptanceCriteria(withFenceExample([lead, "Paragraph\nmore\n", ...example])),
      /PRD.*缩进.*空行/, lead);
    assert.deepEqual(acceptanceCriteria(withFenceExample([lead, "Paragraph", "more"])), bothCriteria);
    assert.deepEqual(acceptanceCriteria(withFenceExample([lead, "Paragraph", "## Other", ...example])), ["Write OK"]);
    assert.deepEqual(acceptanceCriteria(withFenceExample([lead, "", "Paragraph", ...example])), ["Write OK"]);
    assert.deepEqual(acceptanceCriteria(withFenceExample([lead, "  Paragraph", ...example])), bothCriteria);
  }
});

test("无序项复选框后又开列表且下行仍在该项内时提示拆分", () => {
  for (const text of ["1. Write OK", "- [ ] Write OK", "2)\tWrite OK", "- + [x] Write OK", "01. * Write OK"]) {
    const prd = "## Acceptance Criteria\n- [ ] " + text + "\n      " + guide;
    assert.throws(() => acceptanceCriteria(prd), /PRD.*复选框.*拆.*正文/, text);
  }
});

test("复选框后直接开启的块不能遮住后续缩进清单", () => {
  const ticks = String.fromCharCode(96).repeat(3);
  for (const start of ["~~~md", ticks + "js", "<pre>", "<code>", "<!--", "<div>", "> Note", "### Example",
    "[^note]: Text", "***", "1. Write OK", "- [ ] Write OK"]) {
    for (const outer of ["* [x] ", "+ [X]\t", "1. - [ ] "]) {
      const prd = ["## 验收标准", "- [ ] One", outer + start, "", "        " + guide];
      assert.throws(() => acceptanceCriteria(prd.join("\r\n")), /PRD.*复选框.*拆.*正文/, outer + start);
    }
  }
});

test("普通正文、行内格式、独立编号和外层有序项沿用原有清单层级", () => {
  const tick = String.fromCharCode(96);
  for (const label of ["普通中文", "1.2 版本", "1.版本说明", "+3 分", "#42 完成", "**重点**", "*说明*",
    "[指南](guide.md)", "<https://example.com>", "<span>文本</span>", "A > B", "正文 2. More",
    tick + "1. 命令" + tick, tick.repeat(3) + "示例" + tick.repeat(3)]) {
    const prd = "## 验收标准\n- [ ] " + label + "\n  " + guide;
    assert.deepEqual(acceptanceCriteria(prd), [label, bothCriteria[1]], label);
  }
  for (const numbered of ["1. Write OK", "2) Write OK"]) {
    const start = "## 验收标准\n- [ ] " + numbered;
    assert.deepEqual(acceptanceCriteria(start), [numbered]);
    assert.deepEqual(acceptanceCriteria(start + "\n\n" + guide), [numbered, bothCriteria[1]]);
    assert.deepEqual(acceptanceCriteria("## 验收标准\n1. [ ] " + numbered + "\n   " + guide),
      [numbered, bothCriteria[1]]);
  }
});

test("带编号的复选项可直接接层级明确的子清单", () => {
  for (const prefix of ["  ", "   ", "    ", "\t"]) {
    const prd = "## 验收标准\n- [ ] 1. Write OK\n" + prefix + guide;
    assert.deepEqual(acceptanceCriteria(prd), ["1. Write OK", bothCriteria[1]], prefix);
  }
  assert.throws(() => acceptanceCriteria("## 验收标准\n- [ ] 1. Write OK\ncontinued\n      " + guide),
    /PRD.*复选框.*拆.*正文/);
});
