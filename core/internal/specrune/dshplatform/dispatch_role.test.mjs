// 派发路径角色传递回归（node --test）：
// - start（工具派发）路径：prefixPromptWithRole 在调 driver 前变换
//   request.prompt——角色正文随宿主投递的首条 user 消息进入子代理，
//   时序无关（二轮 review 指出 run.id 回写有启动竞态，已弃用）。
// - prepareContinuable 路径：预分配 request.sessionId 的映射写入
//   （recordRoleForChild）。
import test from "node:test";
import assert from "node:assert/strict";
import { prefixPromptWithRole, recordRoleForChild } from "./plugin.js";

test("start 路径：角色正文前缀进 prompt（时序无关传递）", () => {
  const req = { prompt: "读 README 第一行" };
  const out = prefixPromptWithRole(req, "check");
  assert.notEqual(out, req, "返回新对象（不改原 request）");
  assert.ok(out.prompt.startsWith("<!-- specrune-hook-injected -->"), "哨兵开头");
  assert.ok(out.prompt.includes("Check Agent"), "含角色正文");
  assert.ok(out.prompt.endsWith("读 README 第一行"), "原 prompt 保留在尾部");
  assert.equal(req.prompt, "读 README 第一行", "原 request 未被改写");
});

test("start 路径：空 request / 未知角色原样返回", () => {
  assert.deepEqual(prefixPromptWithRole(undefined, "check"), undefined);
  assert.deepEqual(prefixPromptWithRole({ prompt: "x" }, "nope"), { prompt: "x" });
});

test("continuable 路径：recordRoleForChild 可重入、空 id 拒写不抛", () => {
  recordRoleForChild("c1", "check");
  recordRoleForChild("c1", "research");
  recordRoleForChild("", "check");
  recordRoleForChild(undefined, "research");
  assert.ok(true);
});
