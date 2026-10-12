# 设计：断言收敛与「结构不可控」统一

## D1 单值断言 → comma-ok（两处）

- `scrub_claude.go:43`、`legacycleanup.go:182` 改为：

  ```go
  if obj, isObj := e.(map[string]any); isObj {
      if cmd, _ := obj["command"].(string); cmd == 目标 { continue }
  }
  ```

  非对象元素**保留**（append 原值）——纯收敛：命中我方命令的条目照旧摘除，其余一律不动。

## D2 cc 内核的「非数组」拒绝

- `ensureHookEntry` 签名改为 `(changed bool, ok bool)`：
  - `raw, exists := hooks[event]`；`exists && raw != nil` 且不是 `[]any` → `(false, false)`；
  - 缺失/nil → 新建数组（现状）；
  - 数组 → 既有逻辑；其中分组内 `g["hooks"]`「存在且非 nil 且非数组」→ `(false, false)`（替换用户结构 = 丢内容，与事件值同判据）。
- `mergeClaudeSettingsDoc` 在调用点按事件名拼备注：`%s 里的 hooks.%s 不是数组（该事件的值本身，或其某个分组内的 hooks 键），已保留原文件未改动；请手工把它改成数组（或删掉该键）后重跑`（与 hooks/env 非对象文案同款：fail-visible + 可执行）。
  - **check 期修订（2026-10-11）**：初稿此处只写 `hooks.%s 不是数组` 一句。分组内 `hooks`
    非数组时事件值本身**恰恰是合法数组**，那句话会把用户引到一个没问题的键上——他照着看完
    只会转而怀疑工具有毛病，而 init/update 从此永远装不上自己的 hook。取舍上选了「一句话覆盖
    两个位置」而非给 `ensureHookEntry` 加返回路径参数：参数要改签名（本节 D2 定的 `(changed, ok)`）
    并把消息拼装推给内核，换来的只是多一个可能随数组下标漂移的路径串；两处位置同在
    `hooks.<event>` 一层之内，措辞覆盖足够，且判据仍只留在内核一处。
- 幂等：拒绝时不写盘；下次仍拒绝并报同一指引，直到用户修好——不会反复改文件。

## D3 对抗性测试矩阵

- 文档矩阵（每个入口跑一遍）：
  1. `{"hooks":{"SessionStart":[null]}}`
  2. `{"hooks":{"SessionStart":["str"]}}`
  3. `{"hooks":{"SessionStart":"oops"}}`
  4. `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":"oops"}]}}`
  5. `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[null,"x"]}]}}`
  6. `{"hooks":"oops"}` / `{"env":"oops"}`（既有覆盖，回归）
  7. 混合：我方条目与畸形元素同数组
- 断言三件套：不 panic；ok/可写性判定与设计一致；写盘结果对用户元素逐字节保留（或文件逐字节未动）。
- 落点：`scrub_claude_test.go`、`legacycleanup_test.go`、`ccplatform_install_test.go`。

## 备选方案

（否决了哪些做法 + 为什么）

1. **cc 保留非数组事件值、跳过该事件继续装其它键** —— 否决：跳过只处理「事件值」这一层，分组内 `hooks` 非数组等同层问题还会重演；且与 pi/codex 的整文件拒绝语义漂移，三处判据迟早再次分叉。
2. **只修两处 panic、不动 F5** —— 否决：F5 是同一类「畸形结构被替换」的静默丢内容路径（审计与 check 均点名）；崩溃没了、数据仍会被替换，等于只修一半。
3. **把非数组值挪到备份键（如 hooks_orig）再补我方条目** —— 否决：自作主张的改名破坏用户对文件结构的预期，且无先例；拒绝 + 指引是既有模式。
