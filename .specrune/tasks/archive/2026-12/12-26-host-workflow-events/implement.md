# 为 Pi 和 OpenCode 提供可跟随的 SpecRune 工作流记录 · 执行清单

## 开始前

- [x] 阅读本目录的 PRD、设计与 `research/observations.md`。目标是上游通用功能。先对照 main 与本地工作树，确认下游项目也可用，不将本仓目录或未合并分支当成产品前提。
- [x] 核对依赖与用户授权。所有写入式试验使用独立临时仓库、配置和宿主目录，不改真实用户安装。

## 实施顺序

- [x] 先用 `12-26-workflow-receipts` 固定字段、有效性和错误处理，交给桌面项目一套去标识样例。
- [x] `12-26-pi-plugin-events` 和 `12-26-opencode-plugin-events` 各自实测打包入口、事件路由和退出。优先验证 Pi，再用 OpenCode 的并发场景检验设计。
- [x] 核对协议兼容性、安装互斥和两端事件同义性。把版本、样例位置和已知限制交给桌面任务 `12-26-app-follow-integration`。
- [x] 收尾前逐项检查三个子任务的验收和真实宿主记录。跨仓交付用文字链接，不把另一项目的任务写入依赖字段。

## 验证

从仓库根执行，按顺序处理失败。测试中的跳过项单独记录。

```sh
specrune task next 12-26-host-workflow-events --json
task lint
task npm:test
task plugins:test
task test
```

按项目规范在隔离工作树处理 go fix，测试前清除 SPECRUNE_REPO。不要在真实项目中重装用户插件。所有评价区分加载、工具执行和无人值守续轮。

## 收尾与风险

- [x] 对照 PRD 逐项记录通过证据和未覆盖项。失败时按设计中的回退条件停止，保留本轮以外的改动。
- [x] 依照仓库工作流执行 `specrune-review`，检查问题修复与复审记录。确认授权范围后再完成、记录与归档。建任务本身不授权提交、推送或发布。
