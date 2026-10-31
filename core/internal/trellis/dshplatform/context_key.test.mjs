// DSH 会话键归一回归（node --test）：显式 id 与 env 兜底必须走同一归一，
// 旧宿主 DSH_SESSION_ID=session-<uuid> 与新宿主裸 uuid 归一到同一键。
// Go 侧 SanitizeKey 同款行为（active.go TestSanitizeKeyPrefixNormalization）。
import test from "node:test";
import assert from "node:assert/strict";
import { normalizeDshSessionId } from "./plugin.js";

test("显式 id：session- 前缀剥除归一", () => {
  assert.equal(normalizeDshSessionId("session-abc123"), "abc123");
});

test("显式 id：裸 uuid 原样（清洗后）", () => {
  assert.equal(normalizeDshSessionId("abc123"), "abc123");
});

test("env 兜底同款归一：旧宿主带前缀形态（review 指出的分支）", () => {
  // contextKeyFor 的 env 分支与显式分支共用本函数——这里直接验证函数
  // 对 env 形态的输入产出与显式形态一致（双键漂移即回归）。
  assert.equal(
    normalizeDshSessionId("session-4b60-4923-8a0c"),
    normalizeDshSessionId("4b60-4923-8a0c"),
  );
});

test("非法字符清洗与首尾裁剪", () => {
  assert.equal(normalizeDshSessionId("session-a b/c"), "a_b_c");
  assert.equal(normalizeDshSessionId("._-x-"), "x");
});
