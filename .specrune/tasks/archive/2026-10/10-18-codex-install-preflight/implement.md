# 执行计划

- [x] 需求契约与两份上下文清单完成，激活任务。
- [x] 增加 Codex 只读检查与最小 Doctor 接线，更新 help。
- [x] 表驱动覆盖安装判据、JSON/事件/type、matcher、重复、PATH、只读、无 tasks；CLI 文本/JSON 同码。
- [x] 聚焦测试后独立检查；运行全量 go test、规格门禁、golangci-lint、go fix -diff。
- [x] 当前源码构建，在临时项目做有效/缺命令/坏注册 CLI 冒烟，记录边界。
- [x] 更新验收记录并独立提交；session record 在 task finish/archive 之前；等待用户验收。

所有 Go 命令在 core/，测试剥离 SPECRUNE_REPO 与外层宿主身份环境。新增测试仅写临时项目。改动面为 doctor_codex.go/test、doctor.go 最小接线、CLI help/test、需求及任务证据；其它文件异常先反馈。

## 验收记录

- 新增缺 tasks / 缺 hooks 回归断言先红后绿；旧 CLI 空 PATH 无诊断，新构建退出 1。
- 实现代理聚焦 TestDoctor 通过；独立检查代理 TestDoctorCodex 通过，无阻塞问题。
- 主会话非缓存 TestSpecCheckGate、全量 go test ./...、golangci-lint、当前源码构建、specs --check 全部通过。
- 临时项目 7 个 CLI 场景通过；详见 docs/codex-install-preflight.md 与相邻 evidence JSON。
- go fix -diff 返回 1，建议仅涉及 25 个未修改存量文件，本项不扩展为全仓重构。
- 运行验收限 Linux，Windows 未运行；宿主信任不属于静态预检结论。
