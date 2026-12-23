# 验收记录

验收对象为 [PR #211](https://github.com/SpecRune/SpecRune/pull/211) 的实现提交 `82828ce1`。任务在首次提交 PR 后补录。以下结果来自实际执行的检查。

## 宿主与产物

- DSH 全部 75 项通过。装配测试加载本机 DSH 运行包，覆盖 Goal 工具的异步注册和权限断言。另用 `npm pack` 生成的 0.4.0 源包检查清单、导出和文件，只有宿主桥与 implement、check、research 四项注册。未发现面板目录、客户端或跟随脚本。
- 在临时项目中用真实构建的 SpecRune CLI 和解包后的 DSH 宿主桥调用上下文装配回调。新安装和已有历史状态两种情形分别连续执行两轮，稳定段和易变段均成功注入。`active-repo`、`ui-state.json` 在第一种情形中未创建，在第二种情形中原内容未改变。
- Codex 全部 107 项通过。设置 `WF_CODEX` 运行真实 CLI 的隔离安装、修复、重装与卸载。旧版无图标清单升级、用户修改保护及失败回滚使用模拟 CLI 验证。三个 Hook 事件保持原样。
- 解包比较 Codex 的 `assets/specrune.svg` 和 DSH 的 `icon.svg`，两者内容逐字节相同。

## 整体验证

- `task pr` 通过，含 Go 检查与测试、502 项 Node.js 测试和构建。Node.js 测试无跳过。另在 `core/` 执行 `go vet ./...` 和 `gofmt -l .`，均无输出。
- 首轮 `TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin` 超时，单独连续执行五遍通过，后续完整 Go 测试通过。未修改 CLI 代码或调整超时阈值。
- 首次提交 PR 后的 [GitHub CI](https://github.com/SpecRune/SpecRune/actions/runs/51396748473/job/158805239441) 通过。该次运行对应补录任务前的提交 `fdaa29df`。
