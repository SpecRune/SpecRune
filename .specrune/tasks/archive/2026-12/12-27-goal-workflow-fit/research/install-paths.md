# 四端技能安装与更新的复验口径

## 场景

第三轮的 Goal 夹具根目录修正后，全量 Go 测试在 macOS 默认临时目录仍有七个安装场景失败。在旧版 9a1600c1 用同一目录分别重跑，七项都复现。原先使用物理目录的全量检查和 task pr 则全部通过。本次额外检查局限于四端依赖的技能安装、安装器升级路径和测试夹具，不修改任何生产安装行为。测试改动单独提交，便于独立取用。

## 复现和证据

- 在临时 HOME 和 USERPROFILE 下，用系统提供的 TMPDIR 及其物理目录分别运行完整 Go 测试。对照实际路径与清单，而不修改断言含义。入口为 core 目录下的 go test -count=1 ./...。
- internal/specrune 的 TestInstallSkillsUpdatesUnmodifiedOutdatedFile 和 TestInstallSkillsKeepsUserModifiedFile 检查 OpenCode 共享技能文件。产品按物理项目根返回 Updated 和 Kept。手工预期使用了带别名的目录。
- internal/cli 的 TestUpdateSkillCopyDryRunPlan、TestUpdateCreatesLandingDirForSkillAddedThisRun 手工写入历史 DSH 副本清单。清单内保存的是目录别名，而生产入口按物理根计算相对路径，导致展示路径不同或新建的相对链接无效。
- internal/cli 的 TestUpgradeNpmChannelInstallsPluginsThroughNpx、TestUpgradeNpmChannelSkipsOrphanPluginState 和 TestUpgradeNpmChannelMissingNpxGivesManualCommands 分别核对 Codex、Pi、OpenCode 的本机模拟安装器命令。命令行预期包含原临时目录名，实际输出为同一目录的物理路径。
- 另以 0.18.1-local.15 与本次试装包跑安装对照。隔离的中文别名目录下，Pi、OpenCode 受管项目安装与 Codex 项目 Goal 安装分别确认升级及自定义保留。DSH 在临时宿主目录核对包内技能及共享技能保留。DSH 桌面组合实际升级未测试。

## 规范出处

参考 .specrune/spec/guides/testing-guidelines.md 的夹具与落盘形态、.specrune/spec/skills-commands.md 的 skills-command-contract 和 skills-copy-refresh、.specrune/spec/upgrade-contract.md 的 installer-self-update。安装器测试沿用原有离线假命令。任何真实安装和网络升级都不在本次验证范围内。
