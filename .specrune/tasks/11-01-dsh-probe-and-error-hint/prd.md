# DSH 两处小修：探测跟 dshBaseDir 走 + /命令错误提示两态

## Goal

修掉 DSH 安装器的存在性探测基准错位，以及 `/` 命令错误提示把两种失败混为一谈。

## Confirmed Facts

### 一、探测基准错位

`InstallDshPlatform` 装配时一律走 `dshBaseDir()`（`DSH_HOME` 优先，否则 `~/.dsh`），
但「DSH 是否安装」的探测写的是 `filepath.Join(dshHomeDir(), ".dsh")`——只认家目录。

`DSH_HOME` 存在、`HOME/.dsh` 不存在时（DSH 用自定义 home 的常见形态），装配全部成功，
却附带一条 `未检测到 ~/.dsh（DSH 可能未安装）` 的 Note，用户以为装错了地方。

`dshBaseDir()` 本来就包含「`DSH_HOME` 优先」的完整语义，探测直接复用它即可。

复现（在 `upstream/master` 上）：

```
$ HOME=/tmp/h DSH_HOME=/tmp/d specrune init -y --dsh
! 未检测到 ~/.dsh（DSH 可能未安装）：配置照写，装好 DSH 后即生效
```

而 `/tmp/d/profiles/desktop/cordis.patch.yml` 与 `/tmp/d/specrune/plugin.js` 都已正常写入。

### 二、错误提示单态

`plugin.js` 的 `/` 命令在拿不到技能正文时报同一句话：

```
specrune: /<cmd> 需要 SpecRune 项目——当前会话目录下找不到 .agents/skills/<x>/SKILL.md
```

两种情况共用它，而排查路径完全不同：

- 当前目录压根不在 SpecRune 项目里（`root === undefined`）
- 项目找到了，但那个技能文件缺失或没 frontmatter（`root` 有值）

第二种情况下提示说「需要 SpecRune 项目」是误导，用户会去查目录而不是查文件。

## Requirements

1. 探测改成 `os.Stat(dshBaseDir())`。
2. `TestDshHomeEnvOverride` 补断言：`DSH_HOME` 已存在时 Notes 里不得出现「未检测到」。
3. `plugin.js` 的错误提示拆两态：无项目时报「向上找不到 .specrune/workflow.md」并带出 cwd；
   有项目但缺文件时报具体路径与「不存在或缺 frontmatter」。

## Acceptance Criteria

- [x] `DSH_HOME` 指向存在目录时，`InstallDshPlatform` 的 Notes 不含「未检测到」
- [x] 新断言在改动前红、改动后绿
- [x] `root === undefined` 与 `root` 有值两条错误分支文案不同，各含自己的排查线索
- [x] 提示文案跟 `dshBaseDir` 走：`DSH_HOME` 指错路径时点名该路径，不写死 `~/.dsh`
- [x] `task lint` 0 issues；`go test ./internal/specrune/ ./internal/cli/` 全绿；`node --test .../dshplatform/*.test.mjs` 绿

## Out of Scope

- 不动定位链的档位顺序
- 不动 `/` 命令的成功路径
- 不改 `dshBaseDir` / `dshHomeDir` 本身

## Open Questions

- 无
