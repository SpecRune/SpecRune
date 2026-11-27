# setup 技能补层选型与改名指引

## Goal

`specrune-setup` 技能要告诉使用者：层名来自代码里真实存在的刀口，`backend`/`frontend` 只是一对合法组合。今天它只说「Decompose by package and layer only where that mirrors the real codebase」，没有说清无层形态长什么样、层名不符时怎么改，也没写清分层的代价。

## Confirmed Facts

- `core/internal/specrune/assets/skills/specrune-setup/SKILL.md` 的 Spec workflow 第 3 条是全部相关文字：「Decompose by package and layer only where that mirrors the real codebase; do not invent a hierarchy the repo does not have.」
- `core/internal/specrune/assets/skills/specrune-setup/references/repository-analysis.md` Pass 1 第 3 条只说 "Layering — name the actual layers and where the seams are"；Pass 3 末尾说「place each unit: `<package>/<layer>/` for implementation rules, `guides/` for cross-cutting thinking checklists」。
- Lite 版 `SKILL.md` 有一整段 "Which layers? Derive them from the repository, never from a fixed menu"，含三条路徑（多刀口 / 单用途或无拆分 / 真前后端）、无层形态、以及「空的层 index 比没有更坏」。
- Lite 版还写了无层的真实代价：闸门只对层内文件跑反引号路径扫描，根级散文仍校验 `req:` 锚点但不校验路径。
- SpecRune 的 `isRootProse`（`core/internal/specrune/speccheck.go:428`）与 Lite 的判据一致：散文＝`spec/<file>.md`，只查锚点与 markdown 链接。故这条代价在 SpecRune 同样成立，可以照写。
- `core/internal/specrune/assets/skills/` 是权威副本，`.agents/skills/` 是安装副本，两者当前逐字相同；仓库测试里没有锁这份技能的正文。

## Requirements

- `SKILL.md` 的 Spec workflow 第 3 条扩成一小节，含：层名取自目录名、三条推导路径、无层形态（`spec/<file>.md` 平铺 + `index.md` 文件表管账）、空层禁止、分层的代价（反引号路径扫描只覆盖层内文件）。
- `references/repository-analysis.md` 的 Pass 3 末尾同步：给无层形态留出落点，并说明「层切分是起点不是契约」。
- 层名与代码不符时的改名流程要写清：`git mv` 目录 → 全量重写 `req:` 前缀与路径提及 → 跑 `specs --check` 验证 → 在 `index.md` 记一条迁移备注。
- `assets/skills/` 与 `.agents/skills/` 两份逐字一致。
- 不引入 CLI 名词（`specrune specs` 与 `specs --check` 已有，照用）。

## Acceptance Criteria

- [x] `diff -r core/internal/specrune/assets/skills .agents/skills` 无输出
- [x] `SKILL.md` 含「层名取自目录名」「无层平铺形态」「空层禁止」三处判据，各有一条可执行动作
- [x] `references/repository-analysis.md` 的 Pass 3 给出无层落点
- [x] 改名流程含 `git mv`、全量重写、`specs --check` 验证三步
- [x] `cd core && go test ./...` 全绿（技能正文被嵌入二进制，改动不影响编译但需确认无漂移测试）

## Out of Scope

- 改 `specrune-setup` 的状态检查表与 Legacy refresh 流程。
- 改模板正文（本任务只写选型与改名，"层 index 模板由层集合推导"在父任务的另一个子任务里）。

## Open Questions

- 无。
