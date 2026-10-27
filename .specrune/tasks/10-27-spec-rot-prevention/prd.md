# spec 防腐化与自愈：面向下游项目的机制

## Goal

让 specrune 作为 spec 管理工具，在**任意项目**（含非编程项目）中防止 spec 腐化，并让**已有项目**能自愈已发生的腐化。

本仓库刚完成一次自证：315 处 `file.go:N` 行号引用全量迁移，实测腐化包括「引用的函数已不存在」「行号偏 247 行」「路径基准全错」。但那些机制只在本仓库生效——下游项目 `init` 拿到的模板里 **0 个 `req:` 锚点、0 条 `assert` 围栏**，等于没有任何护栏。

## Confirmed Facts

- 下游 `init` 生成的 spec 模板（`spectemplates.go`）：`req:` 锚点 **0 个**、`assert` 围栏 **0 条**。填法指导只有「写实际做法、引用真实代码、删空段落」三条，无一条讲引用防腐。
- `specs --check` 现有六类检查中，**语言无关**的有：`index-ref`、`path-ref`、`index-orphan`、`anchor-duplicate`、`retired-budget`。语言绑定的只有两类：`checkGoSourceAnchors`（扫描面写死 `core/**/*.go`）与 `line-anchor`（正则写死 `\.go`）。
- `resolveSpecRef` 纯按文件路径解析，天然语言无关。
- spec 树路径写死 `.specrune/spec`（`DirWorkflow` + `DirSpec`）。
- `config.yaml` 当前**没有任何可配置项**，新增配置无兼容负担。
- `RunGit` / `RunGitFull` 等 git 封装已在 `trellis/git.go` 就绪，查文件改动时间无需新依赖。
- `assets.Skills()` 表明 skill 随 `init` 安装到下游项目；现有 skill 已在用 `references/` 目录（`specrune-meta` 3 份、`brainstorm` 2 份）。
- `has-count` / `has-symbol` 已在本仓库落地，`has-symbol` 用 `go/ast` 数具名声明，`line-anchor` 为警告级。

## Requirements

### R1 模板层：下游起步即有护栏

- `init` 生成的 spec 模板内建 `req:` 锚点与 `assert` 围栏样例，下游开箱即可被 `specs --check` 校验。
- 模板的「如何填写」指导补上引用防腐规则：先符号、后文件；行号不作定位手段。

### R2 工具层：检查越过 Go 边界

- `line-anchor` 从只认 `\.go` 扩展到语言无关：任意 `<file>:<行号锚>` 形态都报（含 `.ts` / `.py` / `.md` 等）。
- `checkGoSourceAnchors` 的扫描面从写死 `core/` 改为可配置（`config.yaml` 的源码根列表），非 Go 项目可置空。
- 引用失效类检查（`path-ref` / `anchor-ref` / `index-ref` / `index-orphan` / `line-anchor`）对**任意项目**生效，不依赖语言。

### R3 语言适配：项目自行接入，工具不预设

- 符号存在性检查（`has-symbol`）保持 Go 内建实现不变；其他语言由项目在 `config.yaml` 声明一行探测命令接入。
- 未配置探测命令的项目，`has-symbol` 不可用，其余检查照常。

### R4 skill 层：语言指南放 references

- 在 skill 的 `references/` 下提供语言指南（如 `go.md`、`typescript.md`），讲该语言里怎么引用才不腐。
- **单一真相源约束**：指南里提到的引用形态，必须能被 `specs --check` 判出；不得出现「skill 要求 A、工具验 B」。

### R5 自愈：自动改，留痕可回滚

- 自愈直接改文件，不要求用户预先确认。
- 自愈后生成变更报告，并**默认独立一条 commit**（`chore(spec): 自愈 N 处腐化`）。
- 提供配置开关，CI 环境应关闭自动自愈（只报告）。

### R6 冲突判定：用 git 判断哪边更久没动

- spec 与代码不一致时，查 git 判断哪一侧被改过，据此分类：

| git 显示 | 处置 |
|---|---|
| 只有代码动过 | **报告「疑似代码 bug」，不改 spec** |
| 只有 spec 动过 | 提示代码未跟上 |
| 两边都动过 | 报告有意变更，需人确认 |

- 报告须附证据：两侧最后改动的 commit 与时间。

### R7 分界：机械可判的直接改，语义只报告

- **能机械判定的**（文件没了、引用失效、锚点悬空、符号删除）→ 直接改 spec。
- **语义断言类**（30 秒 vs 60 秒）→ 只报告，附 git 证据，不自动改。

### R8 挡「两边一起错」

- 人声明过的事实（`has-count` / `has-symbol` 断言）不受自愈影响：断言本身不随代码改动而改，故 AI 若同时改坏代码与 spec，断言依然判假。

## Acceptance Criteria

- [x] `init` 生成的 spec 模板含至少 1 个 `req:` 锚点与 1 条可求值的 `assert` 围栏（实测四形态 assertionCount 1/1/2/2）。
- [x] 新建项目后立即执行 `specs --check`，真错误为 0 且断言被真实求值（`assertionCount` > 0）。
- [x] 非 Go 项目里 `foo.ts:42` / `bar.py:10-12` / `baz.md:5` 形态的引用被 `line-anchor` 警告报出（仍警告级，不计退出码）。
- [x] 非 Go 项目不配置源码根时，`specs --check` 正常运行、不报错、不漏掉其他检查。
- [x] `config.yaml` 配置源码根（`spec_check.source_roots`）后，该目录下注释里的 `req:` 锚点被纳入校验。
- [x] 项目未配置符号探测命令时，`has-symbol` 不误报（Go 内建不变；指向非 Go 文件报错而非静默）。
- [x] 自愈（`specs --fix`）修复 index-ref / path-ref 改名改写 / index-orphan 三类并逐处报告；悬空锚点判不出正确目标，只报告不修。
- [x] 自愈默认产生独立 commit；`spec_check.auto_commit: false` 关闭后只报告不提交。
- [x] 当 spec 与代码冲突且目标侧更晚改动时（含只有代码动过），自愈**不修改该 spec**，只产出带 git 证据的报告。
- [x] skill `references/` 下存在 go.md 与 typescript.md 两份语言指南，引用形态与工具检查口径一致（check 代理逐条验证，无编造检查名）。
- [x] `go test ./...` 全绿；本仓库自身 `specs --check` 真错误为 0。

## Out of Scope

- 不实现「语义事实不一致」的自动判定——该层只报告，依据 git 证据，由人或 AI 确认。
- 不预设下游语言清单；除 Go 外的符号探测走项目自配置，工具不内置其他语言解析器。
- 不改 `.specrune/.version` 相关逻辑。

## Open Questions

- 无。冲突处置的分界（R6 / R7）已确认：机械可判的直接改，语义类只报告；「只有代码动过」一律不改 spec。
