# implement — 多运输层兼容（GG+NB 双适配器）

> 前置：design.md 已定接缝与行为；改行为先改规格（AGENTS.md 约定）。

## 有序清单

1. [ ] **规格先行**（worktree `docs/需求规格.md`）
   - §4.5 pi-subagents 段转墓碑（删除线+日期+理由），追加 GG+NB 双适配新裁决段
   - §3 决策表追加「子代理」行
   - 新增节钉字面量契约（探测顺序 / GG Symbol 键 / NB rpc 通道与事件名 / 四值状态词表）
   - `core:` 下 `go run ./cmd/specrune specs --check` 校验规格引用
2. [ ] **字面量收拢 + 接口**（`core/internal/trellis/piplatform/extension.ts`）
   - D1/D9/D11 裸字面量（Symbol 键、状态词表、事件名）集中常量区
   - 定义 `SubagentTransport` 接口（含「子会话须可被 session_start 识别」前提注释）
3. [ ] **GG 适配器**：现派发路径（index.ts:582-676）下沉为实现；终态词表补 `steered`
4. [ ] **NB 适配器**：ready 探测（ping 回信兜底）、RPC spawn/stop、`subagent:async-complete`
   + `status` 轮询、run 工件 outcome 判别
5. [ ] **编排层拆分**：`dispatchSubagent` 拆通用编排与实现专属；惰性探测 + 会话内缓存；
   未支持/Lite 命中的报错文案（附安装命令）
6. [ ] **同步落盘呈现**：`​.pi/extensions/specrune/index.ts` 与 embed 源一致（查 Taskfile
   既有同步/校验任务，勿手工漂移）
7. [ ] **守卫测试**：`core/internal/cli/pi_extension_bridge_test.go` 按既有文本断言模式补
   「接口存在、字面量在常量区、探测顺序」类断言
8. [ ] **agent 定义交集化**：三份 `.pi/agents/*.md`（含 embed 源）收敛 frontmatter 交集字段
9. [ ] **journal/会话记录**：`specrune session record`

## 验证命令

```bash
cd core && go test ./...            # 全量测试（含 bridge 守卫）
cd core && go vet ./...
cd core && go run ./cmd/specrune specs --check
```

手工验证：
- GG 路径（本机现状安装）：主仓开 pi 会话，跑 `specrune_subagent`（research 角色），
  确认进度/终态/中止与改造前一致；制造事件丢失场景确认 `steered` 不再悬挂。
- NB 路径（环境受限，见风险）：临时把用户级 packages 换装 `pi-subagents`（与 GG 互斥，
  测完换回），重复上述冒烟；无法实机时至少验证探测降级文案与单元级判定。
- 裸装降级：卸载两者（或 mock）确认报错文案含两条安装命令。

## 风险文件 / 回滚点

- `core/internal/trellis/piplatform/extension.ts`（唯一实质改动面）＋ `.pi/extensions/specrune/index.ts` 同步
- `core/internal/cli/pi_extension_bridge_test.go`（追加断言）
- `docs/需求规格.md`（§4.5/§3/新节）
- 回滚：单提交粒度回退以上三处；Go 侧零改动，无数据迁移

## Pre-start 检查

- [ ] implement/check 清单各 ≥1 条真实条目（`task add-context`，见下方命令）
- [ ] `specrune task start 09-30-pi-subagent` 在 worktree 目录执行（绑定跟 cwd 走）
- [ ] 实现子代理注意：本会话 `specrune_subagent` 运输层即是改造对象——实现期间
      自举派发（用 specrune_subagent 跑 implement）在 GG 未变路径下仍可用，
      但步骤 3–5 落地后当轮会话需重启扩展再自举

## add-context（start 前执行）

```bash
T=.trellis/tasks/09-30-pi-subagent
specrune task add-context 09-30-pi-subagent implement $T/research/transport-seam.md "接缝候选与改动面清单"
specrune task add-context 09-30-pi-subagent implement $T/research/compat-matrix.md "NB/GG/Lite 接口差异与探测顺序"
specrune task add-context 09-30-pi-subagent implement $T/research/pkg-pi-subagents.md "NB rpc/事件/工件细节"
specrune task add-context 09-30-pi-subagent check $T/research/specrune-coupling.md "依赖面 D1-D19 与守卫断言依据"
specrune task add-context 09-30-pi-subagent check $T/research/compat-matrix.md "状态归一与降级文案验收对照"
```
