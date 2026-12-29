import test from "node:test";
import assert from "node:assert/strict";

import {
  apply,
  createVolatileCache,
  normalizeDshSessionId,
  VOLATILE_CACHE_LIMIT,
} from "../plugin.js";

// 回归：易变段（VOLATILE_CONTEXT）必须以 `text` 回调 + per-session 缓存注册。
//
// DSH 的机制（@deepseek-ai/dsh-system-prompt/lib/index.js，行为以源码为准）：
//   assemble()        先 resolveContext(provider) 生成初值，再跑
//                     `system-prompt/assemble` waterfall——waterfall 值权威；
//   agent-loop 每步   prepareRequest 调 refreshContext(assembly, context)：
//                     对每个已注册 context provider **重读**（resolveContext 再跑
//                     一遍）；只有 waterfall 新增的 context 保留原值；
//   resolveContext    `typeof text === "function" ? text(context) : text`。
//
// 静态 text（哪怕 waterfall 覆写过 entry.text）在 refresh 重读时被刷回原值——
// 这就是「逐轮面包屑从未到达模型」的根因。本文件用最小模拟复现该序列，防止
// 未来把注册改回静态串。

/** 逐字模拟 DSH resolveContext 的 text 解析语义。 */
const resolveContext = (provider, context) => ({
  name: provider.name,
  text: typeof provider.text === "function" ? provider.text(context) : provider.text,
});

/** assembleContextFor(agent) 产物形态：{ agent, scope }（refresh 与 waterfall 同物）。 */
const dshContext = (sessionId) => ({ agent: { session: { id: sessionId } }, scope: {} });

/** 与插件 contextKeyFor 相同的会话键推导（显式 id 分支）。 */
const keyFor = (sessionId) => `dsh_${normalizeDshSessionId(sessionId)}`;

/** 跑 apply 捕获真实注册出的 provider（稳定段/易变段各一）。 */
const captureRegistrations = () => {
  const sections = [];
  const contexts = [];
  const dispose = () => {};
  const ctx = {
    on: () => {},
    systemPrompt: {
      section: (s) => (sections.push(s), dispose),
      context: (c) => (contexts.push(c), dispose),
      getSectionOrder: () => 1,
      getContextOrder: () => 1,
    },
  };
  apply(ctx, { autoInstallSkills: false });
  return { sections, contexts };
};

// 姿势一（旧 bug 复现）：静态 text 被 refresh 重读刷掉。
test("静态 text：waterfall 覆写活不过 refreshContext 重读", () => {
  const provider = { name: "specrune:volatile", text: "" }; // 旧写法：静态空串占位
  const context = dshContext("session-abc");
  const crumb = "<!--specrune:inject-->\n<workflow-state>Phase 3</workflow-state>";

  // assemble：resolveContext 初值 → waterfall 覆写（waterfall 值权威）
  const accepted = [resolveContext(provider, context)];
  accepted[0].text = crumb;
  assert.equal(accepted[0].text, crumb, "waterfall 后覆写值应在场");

  // prepareRequest：refreshContext 对已注册 provider 重读
  const refreshed = [resolveContext(provider, context)];
  assert.equal(
    refreshed[0].text,
    "",
    "静态 text 在 refresh 重读时被刷回原值——面包屑丢失",
  );
});

// 姿势二（修复）：text 回调读缓存，refresh 重读仍返回最新值。
// 用真实 apply 注册出的 provider 形态 + 真实 createVolatileCache 驱动同一序列。
// 插件实例的缓存是 apply 闭包内部的（waterfall 监听器唯一写入），测试侧以同款
// 缓存 + 同款键推导模拟 waterfall 写入，验证「回调取回缓存值」的联动语义。
test("插件易变段注册的是 text 回调（防改回静态串）", () => {
  const { contexts, sections } = captureRegistrations();
  const provider = contexts.find((c) => c.name === "specrune:volatile");
  assert.ok(provider, "必须注册 specrune:volatile context");
  assert.equal(
    typeof provider.text,
    "function",
    "易变段 text 必须是回调，静态串会被 refreshContext 刷掉",
  );
  assert.equal(provider.interpolate, false);
  // 稳定段（sections 路径）不受本次修复影响，仍可为静态占位 + waterfall 覆写。
  assert.ok(sections.some((s) => s.name === "specrune:stable"));
});

// 回归（issue #199）：易变段必须排在运行时快照的最后一位。
//
// 挂具名位置（SUBAGENT_DELEGATION / WEB_SURFACE …）只是碰巧靠后：DSH 新增更靠后的
// 名字就会越过它，而 GIT STATUS 每轮都变，其后内容会全部重算。测试复制一份 DSH
// CONTEXT_ORDERS 的现值作参照，不 import app.asar。
test("易变段注册在快照最后一位（大于所有具名位置）", () => {
  const { contexts } = captureRegistrations();
  const provider = contexts.find((c) => c.name === "specrune:volatile");
  assert.ok(provider, "必须注册 specrune:volatile context");
  assert.equal(provider.order, Number.MAX_SAFE_INTEGER);
  const namedOrders = [100, 110, 115, 120, 200, 210]; // WORKING_DIRECTORY … WEB_SURFACE
  assert.ok(
    Math.max(...namedOrders) < provider.order,
    "易变段必须排在所有具名位置之后",
  );
});

test("回调姿势：waterfall 写缓存后 refresh 重读仍返回最新面包屑", () => {
  const { contexts } = captureRegistrations();
  const provider = contexts.find((c) => c.name === "specrune:volatile");
  const sessionId = "session-8bb7caca";
  const context = dshContext(sessionId);
  const crumb = "<!--specrune:inject-->\n<workflow-state>Step 2.1 派发</workflow-state>";

  // 首次 assemble 前缓存为空：回调必须安静返回空串，不得抛错（DSH 注册后即可能调）
  assert.equal(resolveContext(provider, context).text, "");

  // 模拟 waterfall（监听器行为）：算好文本写缓存 + 覆写 entry.text。
  // 插件回调读的是闭包缓存，这里用同款缓存实例 + 同款键推导等价驱动。
  const cache = createVolatileCache();
  const probe = { ...provider, text: (c) => cache.get(keyFor(c?.agent?.session?.id)) ?? "" };
  cache.set(keyFor(sessionId), crumb);
  const accepted = [resolveContext(probe, context)];
  accepted[0].text = crumb;
  assert.equal(accepted[0].text, crumb, "waterfall 后覆写值在场");

  // prepareRequest：refreshContext 重读——回调姿势下取回缓存里的最新文本
  const refreshed = [resolveContext(probe, context)];
  assert.equal(refreshed[0].text, crumb, "回调姿势下 refresh 重读保留最新文本");

  // 空段删键：桥本轮没内容时 refresh 渲染为空，不复用旧面包屑
  cache.set(keyFor(sessionId), "");
  assert.equal(resolveContext(probe, context).text, "");
});

test("回调键按会话隔离，多会话不串台", () => {
  const { contexts } = captureRegistrations();
  const provider = contexts.find((c) => c.name === "specrune:volatile");
  const cache = createVolatileCache();
  const probe = { ...provider, text: (c) => cache.get(keyFor(c?.agent?.session?.id)) ?? "" };

  cache.set("dsh_aaa", "会话 A 的面包屑");
  cache.set("dsh_bbb", "会话 B 的面包屑");
  assert.equal(resolveContext(probe, dshContext("session-aaa")).text, "会话 A 的面包屑");
  assert.equal(resolveContext(probe, dshContext("session-bbb")).text, "会话 B 的面包屑");
  assert.equal(resolveContext(probe, dshContext("session-ccc")).text, "", "无缓存会话返回空串");
});

test("缓存上限对齐 lastPrompt 惯例（64），FIFO 淘汰", () => {
  assert.equal(VOLATILE_CACHE_LIMIT, 64);
  const cache = createVolatileCache(2);
  cache.set("k1", "v1");
  cache.set("k2", "v2");
  cache.set("k3", "v3");
  assert.equal(cache.get("k1"), undefined, "最老键被淘汰");
  assert.equal(cache.get("k3"), "v3");
  // 已存在键更新不触发淘汰
  cache.set("k2", "v2b");
  assert.equal(cache.get("k2"), "v2b");
});
