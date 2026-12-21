# 原生 Hooks 验收记录

## 安装包和宿主

- macOS arm64，Node 24.24.0，Codex CLI 0.179.0-alpha.5.1。设置 WF_CODEX 指向本机可执行文件后运行 node --test plugins/codex/test/*.test.mjs npm/stage.test.mjs，100 项通过，零跳过。
- 使用 npm/stage.mjs 暂存安装器，npm pack 后离线装入临时目录。共享 CLI 由本次源代码编译，其他平台打包输入使用占位文件，未做跨平台发版。预览没有写入，安装后 hooks/list 恰好三个插件事件，初始信任均为 untrusted。重复安装、手动移除后清理、卸载归零均通过。
- 既有用户或项目 Hook、其他来源的同名插件均阻止安装。项目安装的反向保护包含显式目录和强制安装。拒绝覆盖修改过的文件、同名外部市场和用户子表。模拟缓存更换后失败和并发编辑，核对原文与备份。

## 会话

使用隔离的用户目录、真实 Codex app-server 和本地回环响应服务。只在临时配置内按 hooks/list 返回的三条记录设置测试信任。校验 hook/completed 事件来源和实际发给模型的上下文，不依赖生成文本。未调用线上模型。

| 场景 | 结果 |
| --- | --- |
| 同一线程连续两轮 | SessionStart 一次，UserPromptSubmit 每轮一次。第二轮读到新绑定的任务。 |
| 停用插件、未信任 | 两种场景均无 Hook 注入。 |
| 停用项目、普通目录 | 已加载的 Hook 不返回工作流上下文。 |
| 跳过一轮 | 首轮跳过状态注入，下一轮恢复。 |
| 实现、审查、调研子代理 | 每个角色分别收到一次匹配的 SubagentStart 和对应的编译上下文。 |
| 通用子代理 | 无专属 SubagentStart 注入。 |

## 全量检查

Ubuntu 24.04 arm64 使用 Go 1.27.3、golangci-lint 2.14.0、Node 24.24.0、Task 3.54.0。task pr、go vet 和 gofmt 检查通过。Linux 的真实 Codex 测试按宿主条件跳过，已在 macOS 逐项执行。

macOS 的完整预检遇到既有的模拟 npx 启动超时。单独运行 DSH goal 宿主契约也与本机 DSH 版本不一致。使用未修改的上游 867343a4 分别复现了这两组失败。本次没有改动对应测试、超时或 DSH。
