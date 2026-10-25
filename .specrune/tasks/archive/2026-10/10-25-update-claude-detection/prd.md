# 平台装配判据从「目录存在」收窄为「我方痕迹」（四平台）

## Goal

`specrune update` 在一个**从未被 SpecRune 装配过某平台**的仓库里，不得把该平台的资产铺进
配置目录，尤其不得在配置目录根本不存在时凭空创建目录与配置文件。判据从「`ConfigDir()`
存在」收窄为「该平台自己申报的**我方痕迹**存在」。

用户价值：`.claude/`、`.opencode/`、`.pi/`、`.codex/` 都是宿主自己与其它工具都会创建的目录，
拿目录存在当装配证据等于把别人的目录判成我们的领地；一次误跑就在别人仓库里留下不可逆的污染。
同一缺陷存在于全部四个平台，本次一次修根因。

## Confirmed Facts

- `ConfiguredPlatforms`（`core/internal/trellis/managedpaths.go:200-231`）的平台判据是析取：
  清单里有该平台模板键 **或** `p.ConfigDir()` 是已存在目录。
- 四个 adapter 的 `ConfigDirImpliesInstalled()` 全返回 `true`：
  `ccplatform_install.go:385`、`ocplatform_install.go:94`、`piplatform_install.go:293`、
  `codexplatform_install.go:256`。故「目录存在」单独就足以让平台进 `ConfiguredPlatforms`。
- `UpdateTemplateSet`（`managedpaths.go:105-145`）据 `configured[PlatformOfTemplate(p)]` 决定是否把
  该平台 `Templates()` 纳入本次模板集；未纳入的路径 update 一概不管。
- `WriteFileAtomic`（`core/internal/trellis/io.go:60-64`）先 `os.MkdirAll(filepath.Dir(path))`，
  所以把 `<dir>/settings.json` 判成 `New` 就等于**连配置目录本身一并创建**。
- 各平台已有的、本工具独占的落位（现成可用作痕迹，无需新增常量）：
  - claude：`ccplatform.CommandDir + "/specrune-" + <cmd> + ".md"`（`ccplatform_install.go:61-66`）；
    `ccplatform.HookCommand`（settings.json hooks 里的命令字符串）。
  - opencode：`ocplatform.PluginRelPath`（`.opencode/plugins/specrune.ts`，`ocplatform_install.go:63`）。
  - pi：`piplatform.ExtensionPath`、`piplatform.CommandDir + "/specrune-*.md"`、
    `piplatform.ExtensionMount`（settings.json `extensions` 数组里，`sameExtensionMount` 已做规范化比较）。
  - codex：`codexplatform.HooksPath` 里的 `specrune codex-hook`（`isSpecRuneCodexCommand` 已有）、
    `codexplatform.Agents()` 的 TOML 落位。
- 当前工作树里 `.claude/` 不存在，`.pi/`、`.opencode/`、`.agents/` 存在。
- 现有守护测试 `TestCorruptManifestStillYieldsFullTemplateSet`（`manifest_state_test.go:74`）只覆盖
  opencode 的清单损坏路径，不覆盖「目录存在但我方痕迹缺失」。

## Requirements

1. **判据接口改名换义**：把可选能力 `DirImpliesInstalled`（`platform_registry.go:70-78`）的语义
   从「ConfigDir 存在即已装」改为「**本工具在该目录留有痕迹即已装**」，接口方法与语义
   改名（建议 `InstalledMarker` / `InstalledByMarker`），避免调用方按旧语义理解。
2. **各平台自报痕迹**：四个 adapter 各自实现新判据，判据只用本工具独占的落位或本工具写入的
   字符串常量，不得引入平台自己也会写的内容（如 opencode 的 `opencode.json`、claude 的
   `.claude/rules.md`）。
3. **清单判据不变且优先**：清单里登记过该平台模板键仍算装配——这是最精确的依据，且与
   uninstall / ablate 的授权边界同源。痕迹判据是它的补充，不是替代。
4. **不许无中生有**：配置目录不存在时，update 的模板集不含任何该目录下的路径，因此不得创建
   目录、不得写任何配置文件。
5. **别人在用照常更新**：目录里有我方痕迹时，update 照常补齐与升级全套资产，行为不变。
6. **他人内容不触发**：只有当目录里的内容**全是**别人的（如只有 `.claude/rules.md`、
   只有 `.opencode/agents/<用户自己的>.md`）时，视为未装配。
7. **不自动删除**：不清理已误装的内容。误装由用户自行 `specrune uninstall` 或手工清理。
8. **init 行为不变**：显式 `init --<platform>` 时照常创建目录（显式意图不属于误装）。
9. **规格同步**：`.specrune/spec/backend/storage-guidelines.md#platform-detection` 改成痕迹判据，
   并说明放弃裸目录判据的理由与误判的失效方向。

## Acceptance Criteria

- [ ] 空仓库（无任何平台目录）里跑 update：不创建 `.claude/`、`.opencode/`、`.pi/`、`.codex/`，
  不写任何配置文件，`.specrune/.template-hashes.json` 里不出现这些目录的键。
- [ ] 只有他人自建内容的目录（`.claude/rules.md`、`.opencode/agents/mine.md` 等）：update 不往里写任何文件。
- [ ] 各平台痕迹存在时 update 照常认领并补齐缺失资产：
  - claude：存在 `.claude/commands/specrune-<cmd>.md`，或 `settings.json` 含 `specrune hook-claude`；
  - opencode：存在 `.opencode/plugins/specrune.ts`；
  - pi：存在 `.pi/extensions/specrune/index.ts`，或 `settings.json` 的 `extensions` 含 `ExtensionMount`；
  - codex：`.codex/hooks.json` 含 `specrune codex-hook`。
- [ ] 清单里登记过该平台键的旧项目：即使磁盘痕迹缺失，update 仍认领（清单权威）。
- [ ] `init --<platform>` 行为不变：仍创建目录与全套资产。
- [ ] 既有测试全绿（`go test ./...`），其中 `TestCorruptManifestStillYieldsFullTemplateSet`
  若因新判据失效，须同步改为「清单损坏 + 痕迹存在」形态而不是删掉断言。

## Out of Scope

- 清理已误装的平台目录内容（用户自行 uninstall）。
- 按本机是否装了对应宿主 CLI 做判断（同仓库在不同机器上装配结果必须一致）。
- 改变 uninstall / ablate 的删除面（仍只删清单登记过的路径）。

## Open Questions

（无）
