# implement — 有序步骤

## 前置检查

- [ ] `core/` 下 `go build ./... && go test ./...` 基线绿
- [ ] 通读 §32（含回填后的 32.3/32.4）与 research/00、01、04、05

## 步骤

1. [ ] OpenCode 行为 harness 骨架 + 矛盾口径复现用例（research/05 路径 B）：假 ctx
       （`session.hook` / `session.get` mock）+ 假 specrune CLI（Content-Length 帧）。
       此刻跑出「子会话轮收到 no_task 建任务引导 + 同块 ACTIVE TASKS 在册」的**红**
       ——AC1 复现锚定，修复前必须先见红。
2. [ ] Go：`StatusDelegated` 常量（workflow.go:291-300）；`workflow.state` 接可选
       `role` 参数（hookserve.go:173-188 → context.go:336-372）；语义按 design §2
       （subagent × 无指针 ⇒ delegated；有指针 ⇒ 现行为；缺省 ⇒ 逐字节现行为）；
       delegated 内建兜底常量 + BuildBreadcrumb 分支特化（workflow.go:348-353、:390-396）。
       附 Go 测试：role × 指针四象限、兜底两档（缺块 / workflow.md 整缺）、缺省兼容。
3. [ ] TS：injectContext 判定（`session.get` → parentID，按 sessionID 缓存，失败降级，
       research/01 §5 接线形态）；判定成立时 `workflow.state` 带 `role: "subagent"`
       （plugin.ts:397-468）。`npx tsc --noEmit` 对照检查（§13.4 纪律：嵌入 TS 改动
       必须过类型检查）。步骤 1 的红在本步转绿（AC2）。
4. [ ] 模板 ×2 + 安装副本：native（scaffold.go `DefaultWorkflowMD`，no_task 块 :252-259
       旁）与 tdd（workflowtemplates.go:118-124）加 `[workflow-state:delegated]` 块；
       `.trellis/workflow.md` 同提交更新（先例 dd7a5b7）。核对 no_task 块一字不动
       （`--slug` 示例三处，§31）。
5. [ ] 文本断言追加（plugin_contract_test.go）：`ctx.session.get` 在场、`role` 传参
       在场、no_task 模板源 `--slug` 在场（R5 防回归；每条对应真实失效模式）。
6. [ ] pi 补断言：子会话 `before_agent_start` 返回 undefined（extension_e2e_test.go
       的 harness 用例，research/05 缺口 1）。
7. [ ] 全量验证（见下）。可选验收辅助：`SPECRUNE_PLUGIN_DEBUG=1 opencode run`
       手动观测子会话日志（research/05 路径 C，不进 CI）。

## 验证命令

- `cd core && go build ./... && go test ./...`
- `npx tsc --noEmit`（TS 资产类型面）
- harness / pi e2e 经 `go test` 驱动（Windows 按既有条件跳过，CI ubuntu+node22 实跑）

## 风险文件 / 回滚点

- `plugin.ts` —— 注入链核心，动坏 = 整条注入静默失效；靠文本断言 + 新 harness 兜底
- `workflow.go` —— 面包屑核心，主会话语义回归风险；R5 用例锁定
- `workflowtemplates.go` / `scaffold.go` —— 模板源，动错影响新 init 仓库；
  no_task 一字不动是红线
- 每步一提交，单步 revert 可回；无磁盘格式变更，fork 零影响
