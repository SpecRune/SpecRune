# Design：平台装配判据 —— 目录存在 → 我方痕迹

## 架构与边界

改动集中在一处判据 + 一处接口 + 四个 adapter 自报，不触碰 update 的写盘流程本身。

```
ConfiguredPlatforms(cwd)                      // managedpaths.go
  ├─ 依据 A：清单里有该平台模板键              ← 不变（最精确，与 uninstall 授权同源）
  └─ 依据 B：平台自报「有我方痕迹」            ← 本次改写
        p.(InstalledMarker).InstalledByMarker(cwd)
             ├─ ccPlatform     .claude
             ├─ ocPlatform     .opencode
             ├─ piPlatform     .pi
             └─ codexPlatform  .codex
```

上游全部不动：`UpdateTemplateSet` 仍然只问 `configured[...]`，`WriteFileAtomic`、
`AnalyzeChanges`、`BuildManagedRemovalPlan` 一行不改。这是刻意的——判据收敛在
`ConfiguredPlatforms` 一个点上，误判的失效方向才能被单点解释。

## 接口设计

现有 `DirImpliesInstalled`（`platform_registry.go:70-78`）语义是「目录存在即已装」，
保留它并改义会让读者按旧语义理解，所以**换名换义**：

```go
// InstalledMarker 是 Platform 的可选能力接口：在该平台的配置目录里找到
// 「只有本工具会写」的痕迹，才判定本工具装过它。
//
// 为什么不用「目录存在」：配置目录是宿主自己与其它工具都会创建的，
// 目录存在只说明「有人用过这个宿主」，不说明「本工具装过」。
type InstalledMarker interface {
    InstalledByMarker(cwd string) bool
}

// 未实现该能力的平台（当前仅 dsh）只认清单。
func installedByMarker(p Platform, cwd string) bool {
    m, ok := p.(InstalledMarker)
    return ok && m.InstalledByMarker(cwd)
}
```

不实现该接口 = 只认清单（dsh 现状，其项目足迹为零，不变）。

## 各平台判据

判据一律**只认本工具独占的落位或本工具写入的字符串常量**。

| 平台 | 判据 | 为什么它是独占的 |
|---|---|---|
| claude | ① `.claude/commands/specrune-*.md` 任一存在；② `.claude/settings.json` 的 hooks 里 `command == HookCommand` | ① 文件名带 `specrune-` 命名空间前缀（Claude 子目录不构成命令前缀，故必须加前缀，反向保证不会与用户命令同名）；② 命令字符串是本工具专属 |
| opencode | `.opencode/plugins/specrune.ts` 存在 | 插件文件名由本工具固定，OpenCode 自己不生成 |
| pi | ① `.pi/extensions/specrune/index.ts` 存在；② `.pi/prompts/specrune-*.md` 任一存在；③ `.pi/settings.json` 的 `extensions` 含 `ExtensionMount`（经 `sameExtensionMount` 规范化） | 扩展目录名 + prompts 前缀都是我们的；③ 复用已有规范化比较，避免 `./x` 与 `x` 判成两个 |
| codex | ① `.codex/hooks.json` 的 hooks 里 `command == "specrune codex-hook"`；② 任一 `.codex/agents/*.toml`（本工具自有 agent 落位，按 `codexplatform.Agents()` 的文件名逐个查） | ② 只查我们自己登记的文件名，不把用户自建的 agent TOML 算进来 |

**判据必须容错**：目录不存在、文件不可读、JSON 非法，一律返回 false 而不是 error——
装配判定是只读探测，不该因为一个坏文件让整个 update 失败。这与现有
`ConfiguredPlatforms` 的无错误签名一致。

**判据必须只读**：不得写盘、不得读写清单以外的进程内状态
（保持 `storage-guidelines.md#platform-detection` 第 4 条）。

## 数据流与契约

`ConfiguredPlatforms` 返回的 map 仍带 `PlatformShared`：任一真实平台已装配才纳入共享技能。
判据收窄后，`.agents/skills/` 在「四个平台都没痕迹」的项目里也不再被认领——这是正确的，
否则空仓库里 update 会往 `.agents/skills/` 铺技能。

## 兼容性与迁移

- **老项目自愈能力的变化**：此前「清单缺键 + 目录存在」能补回缺失文件；改后靠「痕迹存在」
  补回。对本工具正常安装过的项目无影响（资产本身留下了痕迹），但若用户把该平台**全部**
  我方文件都删了（例如整个 `.claude/commands/` 与 hooks 都清了），痕迹消失，update 不再补回。
  这是有意接受的代价：此时「他确实不想要了」比「他误删了想找回」更可能，且显式 `init --<platform>`
  可立即恢复。
- **测试影响**：`TestCorruptManifestStillYieldsFullTemplateSet` 依赖「目录存在即认领」，必须改成
  「清单损坏 + 痕迹存在」形态，否则会退化成只断言 config.yaml/workflow.md。
- **不做迁移**：不清理已误装内容（用户要求）。

## 备选方案

**A. 保留目录判据，只堵「目录不存在时不创建」**——条件是 `ConfigDir()` 不存在就跳过。
放弃原因：用户报告的现场正是「目录存在但不是我们建的」，此方案不解决主诉，只解决副作用
（空 settings.json）。且它堵不住 `.claude/rules.md` 这类他人内容触发的误装。

**B. 按本机是否装了宿主 CLI（`exec.LookPath("claude")`）判断**——放弃原因：仓库是共享的，
按机器环境决定写什么文件，会让同一份 commit 在不同人机器上装出不同结果，是比误装更糟的
不确定性。

**C. 只修 Claude，其余三平台另开任务**——用户明确要求一起修，故不采用。技术上也不划算：
判据收敛在同一函数，四平台自报是同一模式的四次实现，分开做反而要改两遍接口。

**D. 痕迹判据改成「清单 + 目录内容哈希与模板比对」**——放弃原因：用户改过的文件哈希必然不等，
会把「装过但改过」误判成「没装」，恰好反过来让 update 不再升级用户定制过的资产。

**E. 引入独立的状态文件（如 `.specrune/.state/platforms.json`）记录装配事实**——放弃原因：
多一份真相来源就有多一份漂移；且老项目没有这个文件，等于全部判成未装，必须写迁移。
痕迹判据的信息本来就在磁盘上，无需新增存储。
