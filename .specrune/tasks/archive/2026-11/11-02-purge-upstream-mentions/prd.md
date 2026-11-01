# 清除 import 链路之外的全部 trellis 字样

## Goal

用户裁决：**除 import 命令实现链路外**，全仓不再出现 trellis 字样（不区分大小写）。import 链路（识别、迁移、清理上游痕迹）的字面量是迁移功能的必要组成，全部保留。链路之外的提及——上游产品名、对标说明、旧包限定名——改写为不点名表述（「上游」）或删除；纯对比文档整篇删除。

## Confirmed Facts

- **import 链路保留清单**（这些文件/字面量不动）：
  - `cli/import_flow.go`、`cli/import_flow_test.go`、`cli/import_legacydirs_test.go`、`cli/cli.go`（import 帮助文本）
  - `specrune/legacycleanup.go`、`legacymigrate.go`、`legacyroot.go`、`legacyjournal.go`、`importbackup.go` 及各自测试
  - `paths.go` 的 `LegacyDirWorkflow = ".trellis"`；`trellis-session:` journal 标记解析；`TRELLIS:START/END` 块标记清理
  - `manifestprune.go` 的 `trellis-implement.md` 等旧文件迁移条目；`undistributed_test.go` 的 `trellis-check.md`；`ccplatform/embed.go`、`ccplatform_install.go` 的 `commands/trellis/` 识别
  - `timeline_test.go` 的 journal fixture
- **import 链路之外待清除的命中**（上一轮全量审计确认）：
  - `docs/功能对比-与上游Trellis.md`：整篇 53 处，纯上游对比载体 → 整篇删除，并清理其他文件对它的引用
  - `README.md`（3 处）：对标段落 → 改写为不点名或删除
  - `core/internal/specrune/io.go`（2 处）：「Trellis 的历史实现」「Trellis 跑在真实 git 仓库里」→ 改「上游」
  - `core/internal/specrune/active.go:126`：「Snow … 明确为 Trellis 准备」→ 改「上游」
  - `core/internal/cli/parity_test.go:227`：「上游 Trellis 输出」→「上游输出」
  - `core/internal/specrune/injection_invariants_test.go:1`：mindfold-ai/Trellis 缺陷号引用 → 保留缺陷号、去掉产品名（如「上游 #154」）
  - `core/internal/specrune/workflowtemplates.go:3`：「上游 `trellis workflow` 命令」→「上游 workflow 命令」
  - `core/internal/specrune/managedpaths.go:1`：「上游 `trellis platforms --json` 字段」→「上游 platforms --json 字段」
  - `core/internal/specrune/assets/skills/specrune-meta/SKILL.md:57` 与安装副本 `.agents/skills/specrune-meta/SKILL.md`：「upstream Trellis source」→「upstream source」；**改动必须同步嵌入源与安装副本一致并刷新 `.template-hashes.json` 对应条目**
  - `.pi/extensions/specrune/index.ts`：上游产品名注释 → 改「上游」（与嵌入源 `piplatform/extension.ts` 保持逐字节一致——若嵌入源同句也改）
  - `core/internal/cli/pi_extension_bridge_test.go`、`core/internal/cli/dispatch_test.go`、`core/internal/specrune/paths_case_test.go`、`speccheck_test.go`、`breadcrumb` 等如仍有非链路命中，逐条按本判据处理
  - `.specrune/spec/**`：`cli-command-surface.md`、`directory-structure.md`、`disk-format.md`、`cli-commands.md`、`consistency.md`、`injection-chain.md`、`scope.md`、`engineering.md` 等仍有命中——**import/`.trellis` 迁移语境的保留**；非 import 语境的上游产品名提及改「上游」（论证内容不得丢失）
- `.template-hashes.json` 当前 51 键全部新鲜（上一轮复验 0 stale）；本任务改动受管文件后需重刷对应键。
- 规格闸门 `TestSpecCheckGate` 校验规格引用与 `core/**/*.go` 注释一致性；删文档、改注释后必须保持绿。

## Requirements

1. **删除** `docs/功能对比-与上游Trellis.md` 整篇；全仓 grep 该文件名/`功能对比` 引用并清理死链。
2. **README.md**：上游对标段落改写为不点名（不出现 Trellis/trellis 字样），保留项目自身说明的完整性。
3. **代码注释/测试注释**：上表所列各处，「上游 Trellis」→「上游」（缺陷号、机制描述等内容保留）；`trellis.X` 式旧包限定名（如有残余）改 `specrune.` 或不点名。
4. **SKILL.md**：嵌入源与安装副本同句改写，逐字节一致，刷新清单哈希。
5. **规格**：非 import 语境的上游产品名改「上游」；import/`.trellis` 迁移语境的命中保留；改写后规格闸门必须绿。
6. **终态判据**：`git grep -in 'trellis' -- . ':!.git' ':!.specrune/tasks' ':!.specrune/sessions'` 的全部命中可归入且仅归入 import 链路保留清单。

## Acceptance Criteria

- [ ] `docs/功能对比-与上游Trellis.md` 不存在，且无死链引用
- [ ] import 链路保留清单之外，`git grep -in 'trellis'` 逐文件为零（`.specrune/tasks`、`.specrune/sessions` 归档历史除外）
- [ ] SKILL.md 嵌入源与安装副本逐字节一致，清单哈希复算一致
- [ ] `go build ./...`、`go vet ./...`、`gofmt -l .`、`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`、`go test -count=1 ./...` 全绿
- [ ] 残留命中清单（报告里）逐条标注所属 import 链路文件

## Out of Scope

- import 命令及其实现链路的任何功能与字面量改动
- 已归档任务与 `.specrune/sessions/` 历史记录
- `git` 历史本身

## Open Questions

- 无
