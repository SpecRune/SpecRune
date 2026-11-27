# 本仓 spec 层按代码刀口拆分：core/ + npm/ + plugins/

## Goal

`.specrune/spec/backend/` 这个名字对本仓库是假的：它装的是 Go CLI、npm 分发层与宿主插件三套代码的约定，跟「backend」没有关系。按本仓库真实的代码刀口把 22 份规范拆到 `spec/core/`、`spec/npm/`、`spec/plugins/`，跨刀口的 5 份进 `spec/guides/`，让层名重新等于「这里的规则管哪个目录的代码」。

## Confirmed Facts

- 22 份文件里按路径引用计数可明确归属的：`npm-distribution.md` 引 `npm/` 29 处、`plugins/` 11 处；`dsh-panel-state.md` 只引 `plugins/` 7 处、零 `core/`；`memory-hosts-sqlite.md` 与 `sqlite-reader.md` 零 `core/` 路径引用但正文主题是 `internal/mem`；其余主要引 `core/`。
- 跨刀口、无法归属单一刀口的 5 份：`quality-guidelines.md`（构建/lint/分支/提交）、`testing-guidelines.md`（含 10 处 `plugins/*/test/` 范本）、`logging-guidelines.md`（Go 两侧输出流 + TS 侧观测口）、`agent-plugin-contract.md`（插件依赖的命令面）、`platform-registry.md`（CLI 与插件边界）。
- 影响面：`req:backend/` 145 处（spec 树内）、`backend/` 字样 154 处、Go 注释里的 `req:backend/` 56 处（`core/internal/cli/*.go` 与 `core/internal/specrune/*.go`）。
- `core/internal/specrune/speccheck.go` 的 `specRefCandidates` 在带层前缀的 `req:` 找不到文件时会回退根目录，**但不会自动补包名前缀**——所以改名必须全量重写，靠回退只会让失效引用静默通过。
- `core/internal/specrune/packages.go` 的 `ScanSpecLayers` 扫 `spec/` 下任意子目录、排除 `guides`，所以新增层目录无需改代码；`specrune packages` 会直接输出 `Spec layers: core, npm, plugins`。
- `guides/` 已是既有的跨模块容器（`ScanSpecLayers` 排除它），2026-11-23 曾把质量与日志从 `guides/` 并进 `backend/`，本次是反向移动。
- `.specrune/spec/index.md` 的 `{#index-*}` 段落与文件清单表、`guides/index.md` 的「相关去向」表、`guides/skill-docs-package.md:82` 都硬编码了 `backend/` 路径。
- `core/internal/specrune/workflow_consistency_test.go:486` 的 `requireSample(t, ".specrune", "spec", "backend", "quality-guidelines.md")` 与 line 498 的 `**顺序**` 断言锁着这份样本，移动后必须改路径（内容是 guides 的写法，不受影响）。
- Go 源码里 56 处 `req:backend/` 是**注释**，改它们不改变行为。

## Requirements

- `git mv` 建立 `spec/core/`（15 份）、`spec/npm/`（1 份）、`spec/plugins/`（3 份），把 5 份跨刀口的移进 `spec/guides/`，`spec/backend/` 目录消失。
- 每层一份 `index.md`，用层名做 H1，文件表只列真实存在的文件。
- 全量重写 `req:backend/<file>#<slug>` → `req:<layer>/<file>#<slug>`，覆盖：spec 树 145 处、Go 注释 56 处、技能文档与 workflow 模板里的路径提及。
- 跨越刀口的散文引用改写成对应新层，不许留下「`backend/` 但指 `plugins/` 文件」这种新的谎。
- `spec/index.md` 的层说明与文件清单表、`guides/index.md` 的「相关去向」表跟着改。
- 迁移备注：在 `spec/index.md` 记一条「2026-11-26 由 backend/ 按代码刀口拆为 core/ + npm/ + plugins/，跨刀口 5 份并入 guides/」。

## Acceptance Criteria

- [x] `ls .specrune/spec/` 只剩 `core/`、`npm/`、`plugins/`、`guides/`、根级散文与 index.md，`backend/` 不存在
- [x] `grep -rn "req:backend/" .specrune/ core/ .agents/ plugins/ npm/ --include='*.md' --include='*.go'` 零命中——**活引用**零命中。仍剩四类：`spec/index.md` 与 `spec/core/injection-chain-impl.md` 的迁移备注（说的就是「旧写法已重写」，删掉就没法读）、`speccheck.go` 注释里的通用 `req:backend/<file>` 占位、以及本任务自身的 prd（记录改动量）
- [x] `grep -rn "spec/backend" --include='*.md' --include='*.go' .` 零命中（`.specrune/tasks/archive/` 与 `.specrune/sessions/` 除外）——本仓引用零命中。仍剩三类且都该留：`specrune-setup` 技能里的 `spec/backend/`+`spec/frontend/` 合法组合示例、Go 测试夹具里的 `.specrune/spec/backend/`（产品默认层名，不是本仓引用）、任务记录里的原文
- [x] `./bin/specrune.exe specs --check` 退出 0，无 `index-orphan`、无失效锚点、无失效路径引用（53 文件 / 703.5 KB / 10538 行，文档示例 76 条）
- [x] `./bin/specrune.exe packages` 输出 `Spec layers: core, npm, plugins`。**原判据写错**：`ScanSpecLayers` 按设计排除 `guides/`（它不按层扫），所以 guides 不会出现在这个列表里；已在 `spec/guides/index.md` 与 `spec/index.md` 里说明 guides 是「跨模块约定」而非受扫层
- [x] `cd core && go test ./...` 全绿（含 `workflow_consistency_test.go` 的样本路径）

## Out of Scope

- 重写规范正文的措辞与判据（除引用前缀与必要的跨刀口归属说明）。
- 拆分某一层的内部文件（如把 `storage-guidelines.md` 再拆细）。
- 动 `spec/guides/` 里已有的两文件（`cli-command-inventory.md`、`skill-docs-package.md`）的内容组织，只改其中的路径引用。

## Open Questions

- 无。已知副作用：`workflow_consistency_test.go` 的样本路径必须改，这是设计内的（它锁的是「规范文件有层级顺序」这条判据，不是目录名）。
