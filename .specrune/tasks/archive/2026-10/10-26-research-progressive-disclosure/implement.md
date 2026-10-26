# 实施计划

## 执行位置

按用户要求在独立 worktree `<worktree-root>` 实施，分支 `feat/research-progressive-disclosure`。38 个任务所属文件迁移前后逐一核对 SHA-256；主检出恢复 master 且无工作区改动。迁移备份位于 `<migration-backup>`。后续测试、提交和归档只在该 worktree 进行。

## 开始前

- [x] 用户确认最终任务计划后执行 `specrune task start 10-26-research-progressive-disclosure`。
- [x] 使用 specrune-before-dev 读取本任务 PRD、design、research 报告及 manifest 中的规范，检查工作区并保护他人改动。

## 实现顺序

1. 添加可复现旧 research 问题的行为用例：大正文、根目录规范、深层规范、无 index.md；断言新的导航内容与字节预算。
2. 在共享 Go 层生成精简规范导航，复用路径沙箱和现有 Markdown 元数据能力；只替换 research 候选/装配策略。保留主题排序语义和 implement/check 路径。
3. 贯通条目导航标识与字节计量到编译结果、快照、派发底单、IPC/Hook 消费；补旧记录读取与遗漏摘要测试，排查本仓离线看板等直接读记录的消费者。
4. 同步五宿主 research 模板与相关恢复文案；用项目模板同步机制校验安装副本，避免手工改清单哈希。
5. 就地更新现有注入链、运行时实现、子代理与必要落盘规格，替换全文轮转的旧描述，保留仍有效的优先包与预算契约。
6. 派发质量检查代理，按 PRD 验证后修复发现的问题；用户已纠正旧验收偏好，检查通过后按项目流程提交、记录会话并归档，不另设人工验收前置条件，不推送。

## 验证

所有 Go 命令在 `core/` 内运行，剥离 `SPECRUNE_REPO`，避免测试指向真实仓库。测试产物使用临时目录。

- 定向 research/预算/派发/快照/Hook 与宿主模板回归，针对本次改动使用 `-count=1`。
- `env -u SPECRUNE_REPO go test -run '^TestSpecCheckGate' -count=1 ./internal/trellis/`。
- `env -u SPECRUNE_REPO go test ./...`。
- `env -u SPECRUNE_REPO golangci-lint run ./...`。
- 必要的宿主子进程用例使用已有 harness；若工具/运行环境不具备，明确记录未测范围。
- 通过构建后的 CLI 对代表性临时仓库检查 research compile/dispatch 输出、JSON 单行格式、记录字段和重复编译 hash；不依赖修改全局已安装二进制。
- 如需人工核对真实项目导航，用独立输出和可丢弃快照；不得把准备好的角色模板视为实际模型阅读证据。

## 变更边界与回滚

主要生产边界是 `core/internal/trellis/context.go` 及研究专用辅助文件、记录结构/拷贝点、必要 CLI/IPC/Hook 消费点和 research 模板。测试文件与相关规格随契约一起更新。研究报告给出精确调用点后以最小修改完成，不扩成全仓格式重构。

不更新用户全局安装，不提高默认预算，不引入新外部服务。不执行 git reset/clean 或清理历史快照；回滚仅撤销本任务修改。
