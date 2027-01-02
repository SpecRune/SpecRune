# 验证顺序

- [x] 核对 DSH 技能和 CLI 契约。在现有 goal-host-contract 测试中先让三个旧指引触发失败，再最小化改写对应段落。
- [x] 运行 `node --test plugins/dsh/test/goal-host-contract.test.mjs`，用隔离客户端、真实模型和同卷及跨卷 CLI 实测检查正反例。
- [x] 运行 `task pr`、`specrune specs --check` 并独立复审。检查公开差异仅含技能、测试和任务记录。
