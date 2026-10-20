# 执行清单

- [x] 当前代码构建、记录版本与 hash，建立独立 Git fixture。
- [x] 执行无信任项目的负向案例，记录原始事件与最终回答。
- [x] 正常信任后完成启动、逐轮、父子身份、A/B 隔离、长输出、research、异常案例。
- [x] 如有本地可修复故障，先改需求契约，补回归测试、修复并重跑相关真实案例。
- [x] 汇总 PASS/FAIL/BLOCKED 与复现步骤；阻塞保留现场，不把阻塞记为完成。
- [x] specrune-check：检查 diff/范围/证据；specs --check、聚焦 Codex 测试；按改动运行 task test、task lint、go fix -diff。
- [x] 本地提交可审阅产物；只在全部验收通过时 record、finish、archive。
- [x] 交付用户后暂停，下一项须用户验收确认。

## 结果

- 真实宿主结果与两处修复见 docs/codex-host-acceptance.md；可重放脚本与筛选证据位于 docs/codex-host-acceptance/。
- 规格门禁、聚焦/全量 Go 测试、lint 通过；go fix -diff 的 25 个存量文件建议已记录，未改动这些文件。
- 核对了实际注入消息、完整 Hook 输出读取、A/B 子身份、两份报告和负向夹具；不只依据模型自述。
