# 已安装技能副本与嵌入源的一致性守护

## Goal

给「仓库里已提交的技能安装副本」补上逐字节一致性测试，使「嵌入源改了、忘了跑
init」这种静默落后在 `task test` 里立即暴露，而不是等宿主加载到旧技能正文。

## Confirmed Facts

- 嵌入源：`core/internal/trellis/assets/skills/**`（`assets.Skills()` 返回
  `{Name, Rel, Content}`）。
- 安装落位可能多处：共享根 `.agents/skills`（Pi / OpenCode）与 `.claude/skills`
  （Claude Code，`ccplatform.SkillsDir`）。两者都由模板表 `PlatformTemplates()`
  登记，正文同源于 `assets.Skills()`。
- 现有测试覆盖两侧却漏了「仓库副本 vs 嵌入源」这一对：
  - `TestPlatformTemplatesCoverInstallOutputs` 比对模板表与 `assets.Skills()`；
  - `TestInstallPiLandsSharedAssets` 把内容写进**临时仓库**后比对；
  - `agents_consistency_test.go` 对 research 代理模板做了「安装副本 vs 源」逐字节
    比对，但只覆盖代理模板，不覆盖技能。
- 测试读 module 外的仓库副本，按 `testing-guidelines.md`「闸门测试读模块外文件」
  须挂进 `TestSpecCheckGate` 新鲜性组（Taskfile 首行 `-count=1`）。
- 实测：当前 `.agents/skills/**` 与 `assets/skills/**` 逐字节一致（LF）。

## Requirements

- R1：新增 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource`，遍历
  `assets.Skills()`，对每个文件在**模板表登记的所有落位**上断言：落位根存在时，
  副本必须存在且逐字节等于嵌入源。
- R2：某平台本仓未安装（落位根目录不存在）时跳过该落位，不误报；但共享根
  `SharedSkillDir` 是本仓必装的锚点，缺失时 `t.Fatal`（与本文件其它闸门「锚点缺失
  必失败而非跳过」同哲学）。
- R3：名字落在 `TestSpecCheckGate` 前缀下，随 `task test` 首行恒新鲜执行；由既有
  `TestSpecCheckGateNamesMatchRunnerRegex` 锁定。
- R4：模板表里没有任何落位指向某个嵌入技能文件时报错（防落位登记漏项）。

## Acceptance Criteria

- [ ] 一致时通过；`.agents/skills` 内容被改或文件被删时失败（反向验证）。
- [ ] 模拟 `.claude/skills` 落位漂移时失败（反向验证）。
- [ ] 共享根 `.agents/skills` 整体缺失时失败而非跳过（反向验证）。
- [ ] 名字以 `TestSpecCheckGate` 开头，`TestSpecCheckGateNamesMatchRunnerRegex` 仍绿。
- [ ] `cd core && go build ./... && go vet ./... && go test ./...` 全绿。

## Out of Scope

- 不改技能正文或安装机制。
- 不做「安装副本有而嵌入源没有」的孤儿检测（归模板表 / 清单的既有守护）。
- 不改 `.pi` / `.opencode` 侧落位（它们无技能副本：`.pi/skills` 已迁移删除、
  `.opencode/skills` 不再登记）。

## Open Questions

（无）
