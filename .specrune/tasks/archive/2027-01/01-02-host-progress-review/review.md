# 宿主回执修正复审

## Findings

### F1 · blocker · plugins/opencode/src/plugin.ts:987–988,1151–1157

- R1 open · AC4。两方都复现了已确认的主会话暂时缺少目录或会话号时旧活动丢失。会话信息恢复后，新的工具和空闲仍没有回执。明确冲突仍应拒绝。主会话在第一轮代码上加两项后得到 39/41，两次失败都只收到 active。
- R1 fixed · F1。缺目录或会话号时暂停上报。重新核实同一主会话、目录和回执能力后恢复原活动，明确冲突仍使旧活动失效。
- Proof: `plugins/opencode/src/plugin.ts:987–988` 与镜像同步修复。`core/internal/cli/testdata/e2e/bridge_parity.mjs:558–559` 的 `oc/receipts` 用例「缺目录后恢复原活动」「缺会话号后恢复原活动」在修复前均未通过第 578–579 行的事件序列断言，预期 `active,begin,end,stop`，实际仅 `active`（39/41）。修复后隔离运行 `node core/internal/cli/testdata/e2e/bridge_parity.mjs receipts oc`，41/41 通过。

## Rounds

### Round 1
- Diff: 891e62eb..52bd9fa5
- Mode: fan-out (requirements, engineering)
- requirements LensCandidate: red · 五项验收与规范逐条核对，AC4 未满足。
- engineering LensCandidate: red · 核对配对、跨层行为、清理、缓存和回归。确认 F1。镜像相同，DSH 11/11。
- New: F1
- Verified: none
- Candidate: red
- Verdict: red

### Round 2
- Diff: 891e62eb..358dc2c9
- Mode: fan-out (requirements, engineering)
- requirements LensCandidate: green · F1 verified。缺字段时暂停，完整确认后续报，明确错配、子会话和旧桥仍不能恢复。五项验收均有对应实现和验证。
- engineering LensCandidate: green · 复核跨宿主行为、清理失败和镜像。DSH 11/11，Pi 与 OpenCode 各重复 20 次通过。
- New: none
- Verified: F1
- Candidate: green
- Verdict: green
