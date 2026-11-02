// `/` 命令错误分支回归（node --test）。
//
// 两条分支的文案是本次改动唯一的产出，只有 node --check 兜不住。这里用假 ctx
// 把 handler 抓出来直接调，断言两句文案各自带出该带的信息。
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { apply } from "./plugin.js";

/** 跑一次 apply，把注册的 command 定义收集出来。 */
const collectCommands = () => {
  const cmds = [];
  const anyMock = new Proxy(
    {},
    {
      get(_t, key) {
        if (key === "commands") return { register: (def) => cmds.push(def) };
        return () => anyMock;
      },
    },
  );
  const ctx = {
    effect: () => {},
    on: () => {},
    logger: { debug() {}, info() {}, warn() {}, error() {} },
    inject: (_names, fn) => fn(anyMock),
    systemPrompt: anyMock,
  };
  apply(ctx, {});
  return cmds;
};

test("无项目：点名会话目录并指向 workflow.md", async () => {
  const cmds = collectCommands();
  assert.ok(cmds.length > 0, "应注册了命令");
  const handler = cmds[0].handler;
  const res = await handler({ agent: { session: { header: { cwd: "/tmp/nowhere-xyz" } } } });
  assert.equal(res.kind, "error");
  assert.ok(res.text.includes("需要 SpecRune 项目"), res.text);
  assert.ok(res.text.includes("/tmp/nowhere-xyz"), "要点名会话目录");
  assert.ok(res.text.includes(".specrune/workflow.md"), "要指向判据文件");
});

test("有项目但技能缺失：点名缺失路径，不说「需要项目」", async () => {
  const root = mkdtempSync(join(tmpdir(), "specrune-hint-"));
  mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(join(root, ".specrune", "workflow.md"), "# wf\n", "utf8");

  const cmds = collectCommands();
  const handler = cmds[0].handler;
  const res = await handler({ agent: { session: { header: { cwd: root } } } });
  assert.equal(res.kind, "error");
  assert.ok(res.text.includes("找不到技能正文"), res.text);
  assert.ok(res.text.includes(root), "要点名项目根");
  assert.ok(!res.text.includes("需要 SpecRune 项目"), "项目已找到，不该说需要项目");
  assert.ok(res.text.includes("frontmatter"), "要给出缺失原因");
});
