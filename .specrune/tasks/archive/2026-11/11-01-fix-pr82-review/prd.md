# 修正 PR #82 评审发现

## Goal

修正 PR #82（`refactor: rename trellis package to specrune`）评审发现的 5 项问题。PR 已把目录与包声明改为 `core/internal/specrune` + `package specrune`，但留下三类不一致：55 个调用方用反向别名维持 `trellis.` 标识符、规格三处仍声称「包名沿用旧名」、`.template-hashes.json` 四条哈希漂移。

## Confirmed Facts

- `core/internal/specrune/**` 全部文件已声明 `package specrune`；子包仍为 `assets` / `ccplatform` / `codexplatform` / `dshplatform` / `ocplatform` / `piplatform`。
- `core/internal/{cli,ipc}` 共 55 个文件、799 处 `trellis.` 标识符引用，全部经别名 `trellis "specrune/internal/specrune"` 解析；子包别名另有 `trellisassets` / `trellisoc` / `trellispi`。
- 规格三处仍写「包名沿用旧名」：`.specrune/spec/architecture.md:19`、`.specrune/spec/naming-review.md:11`、`.specrune/spec/engineering.md:149`（后者机械替换后成了「不动的协议名：…、`internal/specrune` 包名」）。
- `.specrune/.template-hashes.json` 四条记录与工作区文件不一致，且这四条在 master 上完全匹配，漂移由 PR #82 引入：
  - `.codex/agents/specrune_research.toml`：记录 `cc253b23…`，实际 `78e82140…`
  - `.opencode/agents/specrune-research.md`：记录 `5ecf7c8d…`，实际 `7616e28f…`
  - `.pi/agents/specrune-research.md`：记录 `27a84a35…`，实际 `ee66f82f…`
  - `.agents/skills/specrune-update-spec/references/go.md`：记录 `5835078e…`，实际 `abd58177…`
- 哈希算法：`ComputeHash` 先把 `\r\n` 归一为 `\n` 再算 SHA256 十六进制小写（`core/internal/specrune/templatehash.go`）。
- 四个安装副本与嵌入源逐字节一致，PR 已同步内容，只差清单。
- 活文件里仅剩两处 `internal/trellis` 文本：`.gitignore:38` 注释、`core/internal/specrune/testdata/channel-skill-hashes.txt:5` 溯源说明。

## Requirements

1. **统一标识符**：`core/internal/{cli,ipc}` 下所有 `trellis.` → `specrune.`；`trellisassets.` → `assets.`、`trellisoc.` → `ocplatform.`、`trellispi.` → `piplatform.`；删除对应 import 别名，import 路径保持 `specrune/internal/specrune[/<sub>]`。
2. **规格表述**：三处改成「目录与包名均已改为 `specrune`，沿用旧名的只剩协议名（`TRELLIS_DEVELOPER` / `TRELLIS_CONTEXT_ID` 环境变量、`<!-- trellis-hook-injected -->` 哨兵）」。
3. **清单哈希**：按 `ComputeHash` 规则重算并刷新 `.specrune/.template-hashes.json` 四条记录，其余条目与 JSON 形状不动。
4. **注释路径**：`.gitignore:38` 的 `internal/trellis/session.go` 改为 `internal/specrune/session.go`；`channel-skill-hashes.txt:5` 的溯源路径补上当前路径（保留历史事实，不用新路径冒充当时路径）。
5. **包文档注释**：`core/internal/specrune/paths.go:1` 与 `active.go:1` 的 `// Package trellis` 改为 `// Package specrune`（两条注释紧贴 package 子句，属包文档，`go doc` 会展示）。
6. **分段路径**：`core/internal/specrune/workflow_consistency_test.go` 用 `filepath.Join(root, "core", "internal", "trellis", …)` 拼路径，字符串被拆成独立段，子串 grep 查不到。该目录已不存在，`WalkDir`/`ReadFile` 的错误又被忽略，`TestLiveSurfacesDropContinueName` 一直空转（`checked==0` 才 Fatal，其它目录仍能喂到文件所以没红）。改为 `specrune` 并确认 `checked` 覆盖到嵌入源。
7. **规格内标识符引用**：`.specrune/spec/` 里 `trellis.Xxx` 形式的代码标识符引用（约 28 处，含 `architecture.md` 的「`trellis` 包」、`ipc-protocol.md` 的类型别名、`directory-structure.md` 的导入方向）改为 `specrune`；`.trellis` 路径与协议名字面量保留。
8. **注释包名**：Go 注释里指本仓库包的「trellis 包 / trellis 层 / trellis 侧」统一为 `specrune`；`import_flow.go` 系列里指向旧根的 `.trellis` 一律不动。
5. **验证**：`go build ./...`、`go vet ./...`、`gofmt -l .`（空）、`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`、`go test -count=1 ./internal/cli/ ./internal/ipc/ ./internal/specrune/` 全绿。

## Acceptance Criteria

- [ ] 活文件里不再有指向 `internal/trellis` 的路径引用；唯一例外是 `channel-skill-hashes.txt:5` 的历史溯源注释（同时标注「当时路径」与「现为」），这是需求 4 的有意保留
- [ ] `git grep -n 'trellis "'` 在 `core/` 为空（无别名 import）
- [ ] `git grep -nE '\btrellis\.' core/internal/cli core/internal/ipc` 为空
- [ ] `.specrune/spec/` 里不再有 `trellis.Xxx` 形式的代码标识符引用（`.trellis` 路径、`trellis-hook-injected`、`no-trellis` 等协议/路径字面量保留）
- [ ] 规格三处不再出现「包名沿用历史名 / 沿用旧名」的表述，且不再把 `internal/specrune` 列为不改名项
- [ ] `git grep -n "Package trellis" core/` 为空
- [ ] 用 `ComputeHash` 复算四条记录，与 `.specrune/.template-hashes.json` 完全一致
- [ ] `go test -run '^TestLiveSurfacesDropContinueName$' -count=1 ./internal/specrune/` 通过，且不再依赖失效目录空转
- [ ] 上述验证命令全绿

## Out of Scope

- 不改 `.trellis` 目录名、`TRELLIS_*` 环境变量、`trellis-hook-injected` 哨兵（协议兼容面）
- 不改 PR #82 已完成的目录改名、嵌入资产内容与安装副本
- 不动 `.specrune/tasks/`、`.specrune/sessions/` 下的历史记录
- 不提交、不推送

## Open Questions

- 无
