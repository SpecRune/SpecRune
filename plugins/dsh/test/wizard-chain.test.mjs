import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

// 回归：向导 clone/create 链 `step.fn is not a function`（11-14）。
//
// client.js 是浏览器 bundle（window.__ModuleLoader__.load({factory})），无法被
// ESM 直接 import；`require` 只解析宿主包 id，不认相对路径。所以这里从源码里把
// `#region wizard-chain-pure` 标记区间原样取出、求值，得到**生产代码里真实的**
// buildSteps / advanceDir 来测——不是复制品，删了生产实现这里就会失败。
const HERE = dirname(fileURLToPath(import.meta.url));
const CLIENT = join(HERE, "..", "panel", "lib", "client.js");
const SRC = readFileSync(CLIENT, "utf8");

function extractPureBlock() {
  const begin = SRC.indexOf("// #region wizard-chain-pure");
  const end = SRC.indexOf("// #endregion wizard-chain-pure");
  assert.ok(begin !== -1 && end !== -1, "client.js 缺少 wizard-chain-pure 标记区间");
  const body = SRC.slice(begin, end);
  // 求值区间：只含 buildSteps / advanceDir 两个函数声明，无外部依赖。
  // eslint-disable-next-line no-new-func
  const factory = new Function(`${body}\nreturn { buildSteps, advanceDir };`);
  return factory();
}

const { buildSteps, advanceDir } = extractPureBlock();

// ── buildSteps：首参类型 + 展开顺序 ────────────────────────────────────

test("buildSteps：首参传数组立刻抛明确错误（挡住同类回归，不静默展平）", () => {
  assert.throws(
    () => buildSteps([{ name: "a" }, { name: "b" }], [], []),
    /首参必须是单个步骤对象/,
    "数组误传必须显式报错——这正是 clone/create 历史崩溃的根因",
  );
});

test("buildSteps：steps(single, extra) 展开顺序为 init → hostSteps → extra", () => {
  const init = { name: "init" };
  const host1 = { name: "host1" };
  const host2 = { name: "host2" };
  const extra = [{ name: "mid" }, { name: "reg" }];
  const out = buildSteps(init, [host1, host2], extra);
  assert.deepEqual(out.map((s) => s.name), ["init", "host1", "host2", "mid", "reg"]);
});

test("buildSteps：hostSteps / extra 缺省或含 falsy 时被过滤，保留 init", () => {
  assert.deepEqual(buildSteps({ name: "x" }, undefined, undefined).map((s) => s.name), ["x"]);
  const out = buildSteps({ name: "x" }, [null], [false, { name: "y" }]);
  assert.deepEqual(out.map((s) => s.name), ["x", "y"]);
});

test("buildSteps：local 形态 steps(localInit(),[reg()])（单步 + reg）顺序不变", () => {
  const out = buildSteps({ name: "初始化 SpecRune" }, [], [{ name: "登记到工作区清单" }]);
  assert.deepEqual(out.map((s) => s.name), ["初始化 SpecRune", "登记到工作区清单"]);
});

// ── advanceDir：落点优先级 step.dir() > r.dir > 保持 d ──────────────────

test("advanceDir：step.dir() 优先于 r.dir", () => {
  const step = { dir: () => "/from/step/dir" };
  assert.equal(advanceDir(step, { dir: "/from/route" }, "/prev"), "/from/step/dir");
});

test("advanceDir：无 step.dir() 时用路由返回的 r.dir", () => {
  assert.equal(advanceDir({}, { dir: "/route/dir" }, "/prev"), "/route/dir");
});

test("advanceDir：step 与 r 都不给落点时保持上一步的 d", () => {
  assert.equal(advanceDir({}, {}, "/prev"), "/prev");
  assert.equal(advanceDir({}, { ok: true, out: "x" }, "/prev"), "/prev");
});

test("advanceDir：step.dir() 返回空串视为未给出，回退 r.dir", () => {
  const step = { dir: () => "" };
  assert.equal(advanceDir(step, { dir: "/route/dir" }, "/prev"), "/route/dir");
});

test("advanceDir：clone 落点与 URL 尾段不一致时以 dir()/r.dir 为准（不按 URL 猜）", () => {
  // 场景：URL 尾段算出的猜值 /guess/tail 是进入 chain 时的初始 d；
  // clone 路由返回真实目录 /real/cloned，应覆盖猜值。
  const initialGuess = "/guess/tail";
  const cloned = advanceDir({}, { ok: true, dir: "/real/cloned" }, initialGuess);
  assert.equal(cloned, "/real/cloned");
  // 若步骤自报 dir()，同样压过初始猜值。
  const stepSays = advanceDir({ dir: () => "/step/landing" }, {}, initialGuess);
  assert.equal(stepSays, "/step/landing");
});

// ── 源码守卫：call site 必须是单对象（不是数组）+ 无 nextDir 死契约 ───────

test("源码守卫：clone/create 的 steps(...) 首参是 { 单对象，不是 [ 数组", () => {
  // 抓出 clone / create 两个 tab 的 onClick chain(steps(...)) 调用实参开头。
  const misuses = SRC.match(/chain\(\s*steps\(\s*\[/g) || [];
  assert.equal(misuses.length, 0, "steps() 首参又被传成数组——正是本次崩溃的形态");
  // 正向：两处都应出现 steps({ 单对象开头。
  const okSites = SRC.match(/chain\(\s*steps\(\s*\{/g) || [];
  assert.ok(okSites.length >= 2, `期望 clone/create 两处 steps({...})，实际 ${okSites.length} 处`);
});

test("源码守卫：nextDir 死契约已清除，落点推进走 advanceDir", () => {
  assert.ok(!/nextDir/.test(SRC), "nextDir 应已删除（要么被 step.dir() 取代，要么由路由 r.dir 提供）");
  assert.ok(/d = advanceDir\(step, r, d\)/.test(SRC), "chain 必须用 advanceDir 推进落点");
});

test("源码守卫：steps() 统一走 buildSteps(init, hostSteps(), extra)", () => {
  assert.ok(/const steps = \(init, extra = \[\]\) => buildSteps\(init, hostSteps\(\), extra\)/.test(SRC),
    "steps 必须委托 buildSteps，避免两套装配逻辑");
});
