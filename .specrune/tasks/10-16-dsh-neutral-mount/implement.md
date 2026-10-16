# Implement：DSH 挂载中立化

## D1–D4 落实点

| 决策 | 落实 | 位置 |
|---|---|---|
| D1 中立位置 | `dshNeutralDir()` = `<dshHome>/.dsh/specrune`；profile 块插件行挂该绝对路径 | `core/internal/trellis/dshplatform_install.go:45-50`、`:75-84` |
| D2 足迹收敛 | 新装只写中立目录；存量项目 .dsh/ 按哈希迁移（一致→删+注记，被改→保留+告警），profile 一律重指 | `dshplatform_install.go:268-337`（落盘 + 迁移） |
| D3 提示非闸门 | `~/.dsh` 缺失→一行 Note「配置照写，装好 DSH 后即生效」，探测在创建目录**之前** | `dshplatform_install.go:258-262` |
| D4 home 单一来源 | 继续走既有 `dshHomeDir()`（os.UserHomeDir），未引入 DSH_HOME 猜测；Windows 按 Electron 惯例 `%USERPROFILE%\.dsh`（design 已注明假设） | `dshplatform_install.go:37-42`（未改） |

## 卸载面（PRD R5）

- `HomeManagedFile` 新增 `WholeDir bool` 字段（整目录条目，不用 Scrub）：`core/internal/trellis/platform_registry.go:41-55`
- dsh 申报两条：profile 块（Scrub）+ 中立目录（WholeDir）：`dshplatform_install.go:404-424`
- `ScrubHomeManagedFiles` 处理 WholeDir（不存在→无事可做，删失败→点名进 failed，与文件条目同一可观测纪律）：`core/internal/trellis/managedremoval.go:511-537`

## 测试

`core/internal/trellis/dshplatform_install_test.go` 重写：干净首装（中立四件 + 项目无 .dsh/ + profile 不含项目路径）、幂等、中立文件被改保留+告警、手工块认领、存量迁移（一致/被改两路 + 清单键摘除）、`~/.dsh` 缺失提示、`TestHomeManagedFilesOnlyDsh` 扩为 2 条、卸载端到端（profile 块擦除 + 中立目录整删 + `~/.dsh` 本体保留）。复核补 `TestDshLegacyManifestKeySemantics`（:317-362）：钉住注记 1/2 的两端语义——迁移摘键后 ConfiguredPlatforms 掉出 dsh、UpdateTemplateSet 不含 `.dsh/` 键（update 不铺回）；未迁移存量键在时模板集仍认领（prune 不误剪、uninstall 不漏删）。注意摘键循环只认磁盘上存在的文件：只铺键不铺文件（用户手工删过文件）时键保留、update 按 New 铺回——与所有平台一致的既有语义，非本任务缺陷。

## 执行注记（design 未覆盖的决策）

1. **存量迁移同时摘除清单键**（一致与被改两路都摘，`removeManifestKeys`，:230-244）：留着 `.dsh/*` 授权键，`specrune update` 会按「清单有该平台」把已迁走/已放生的文件当 New 重新铺回项目里。被改文件的键也摘——文件不再归我们管，uninstall 不再删它（与「保留用户改动」一致）。PRD 里「清理并记 manifest」按此理解执行：清理磁盘文件并同步修账。
2. **`dshPlatform.Templates()` 保留项目内四件登记不删**（注释已改为「历史落位」）：删空会破坏 `TestPlatformRegistryCoversBuiltins` 的「各平台 Templates 非空」契约，且会让未迁移项目的存量清单键在 prune 时被当孤儿剪掉→uninstall 漏删旧文件。保留的代价是未迁移项目 update 时维持旧铺写行为（迁移发生在下次 init --dsh）。
3. **`InstallDshPlatform` 的 recorder 参数不再使用**：家目录资产不进仓库清单；参数保留是为 Platform 接口签名统一。
4. **中立目录里被用户改过的文件：init 不覆盖 + 注记告警**（:279-284）；但**卸载时整目录不保护用户改动**——目录名就是我们起的，PRD R5 明说「整目录可删」，注释已声明领地语义。
5. **迁移后空的 `.dsh/` 根目录保留**：`.dsh` 是受管根（CleanupEmptyDirs 的既有闸门不删根），空 `.dsh/agents/` 会被收走。
6. **update 不刷新中立目录**：中立资产不在仓库模板集里，刷新入口是重跑 `init --dsh`（与 profile 块注释一致）。
7. **PR #46 同步（重建提交）未做**：本次硬约束「不 commit」，PR 分支重建留给主会话收尾时执行。
8. spec 顺带修了 `requirements/injection-chain.md:54` 的 `.dsh/plugin.js` 旧路径引用（任务清单只点名两处，但该行已事实性过时）。

## 验证记录

- `env -u DSH_SESSION_ID TERM=xterm-256color go test ./...` 全绿（一次通过，无 TestPluginE2E 重跑）。
- HOME 沙箱真机冒烟（二进制级）：干净新装（中立四件、项目无 .dsh/、profile 指中立）；存量迁移（一致三件清理、被改 research.md 保留）；uninstall --yes（中立目录整删、profile 块擦除、`~/.dsh` 本体保留、dry-run 列两条家目录条目）；真 HOME 的 profile 未被触碰。
