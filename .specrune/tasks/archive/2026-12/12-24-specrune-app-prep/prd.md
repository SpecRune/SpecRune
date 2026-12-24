# 独立 SpecRune 项目管理 App 前期改造和宿主图标统一

## Goal

项目、任务和工作树的管理界面将由独立 SpecRune App 承接。DSH 保留会话上下文与子代理能力，两种宿主使用统一图标。

## Confirmed Facts

- 本任务在 [PR #211](https://github.com/SpecRune/SpecRune/pull/211) 提交后补录。原会话已记录，未关联任务。
- 上游基线为 `59929755`。当时 DSH 在同一个包内加载面板、宿主桥和三个委派工具。Codex 已提供原生插件安装器，旧版市场清单中没有图标。

## Requirements

- DSH 源包升级至 0.4.0，移除面板服务、客户端、资源和跟随逻辑。升级保留已有数据和宿主桥功能。
- Codex 原生插件和 DSH 使用新版 SpecRune 图标。旧 Codex 安装能升级，用户修改过的文件受到保护。

## Acceptance Criteria

- [x] DSH 只注册宿主桥和 implement、check、research 三个委派工具。打包文件和导出均不含面板。
- [x] DSH 仍能逐轮注入上下文，不新建或修改旧面板状态。
- [x] 两个包的 SVG 字节一致。Codex 明暗模式使用同一资源，旧清单可升级，缺失图标可修复。
- [x] 通过仓库全量预检，提供升级说明，保持核心 CLI 与其余宿主行为不变。

## Out of Scope

独立 App 的实现、Codex Goal 运行时、其他宿主改造、npm 发布。

## Open Questions

无。
