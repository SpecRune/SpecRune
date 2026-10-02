# implement — workspace 时间线读回

## 0. 前置闸门（不满足不许往下走）

```bash
git branch --show-current        # 输出 master 则先切分支（quality-guidelines.md 分支纪律，2026-10-01 裁决）
git switch -c feature/workspace-timeline-readback
```

本仓 `.trellis/workflow.md` 被 `specrune update` 判为「被你改过」——这是 dogfood 仓库的
常态（`d08d0b3` 同批改过它），**不要**顺手 `specrune update` 去覆盖。
另：`specrune update --help` 不打印帮助，它直接执行 update（本次已误触发一次，
在确认提示处读到 EOF 中止，无损害）。

## 1. 解析层（新增文件）

新建 `core/internal/trellis/timeline.go`：

- `type TimelineEntry`（字段见 design §1）
- `parseTimelineFile(path)` —— 复用 `sessionHeadingRe` 切条目；字段按 design §1 抽取；
  **`### Next Steps` 定位按「条目内出现该标题」**，不靠 Status 段结束判定（它在 Status 段内）
- `RecentTimeline(repoRoot, limit)` —— 文件从新到旧、文件内从尾往前，返回编号降序
- `AllTimelineEntries(repoRoot)` —— 编号升序，供 `--grep`
- `TimelineEntryBody(repoRoot, num)` —— `--session N` 取完整正文
- `RenderTimelineLines(entries)` —— **摘要行渲染，注入与 CLI 共用同一份**

排序一律建立在 `journalFiles()`（`session.go:514`）之上，不重写。
单条解析失败跳过该条，不整体失败。

## 2. 解析层测试

新建 `core/internal/trellis/timeline_test.go`：

- 解析：字段齐全 / 缺 `Task` / 无 `### Next Steps` / 多条
- **跨 11+ 文件的数字序**：造 `journal-1.md` … `journal-12.md`，断言 `AllTimelineEntries`
  返回编号严格升序（这是 `--grep` 的核心风险点，也是字典序会翻车的地方）
- `RecentTimeline` 的 limit 与降序
- `TimelineEntryBody` 命中 / 未命中

## 3. 注入层

`core/internal/trellis/sessionctx.go`：

- `SessionContext` 增 `Timeline []TimelineEntry`（`json:"timeline,omitempty"`）
- `BuildSessionContext` 填充（limit = 3）
- `RenderSessionStable` 在 `## PATHS` 之前插 `## RECENT SESSIONS`；无条目时整段省略
- 标题 / task 按 **rune** 截断（字节切片会切坏中文）
- **不动** `RenderSessionText`（default）与 `RenderSessionVolatile`

## 4. 注入层测试

`core/internal/trellis/sessionctx_render_test.go`：**只新增**一条断言（stable 含
`## RECENT SESSIONS`，且含 task 归属与状态、不含 `### Summary` 正文）。

既有 `goldenDefaultSessionText`（`:13-49`）与 forbidden 列表（`:74`）**一字不改**——
`RECENT SESSIONS` 不在禁用词表内，不改即通过。这是选 stable 拿到的收益，别自己碰它。

## 5. CLI 层

`core/internal/cli/session.go`：

- `case "log"` → `cmdSessionLog`
- 选项 `-n`（默认 3）/ `--grep` / `--session` / `--json`，复用 `parseArgs`
- **重写 help 文本**：现有 help（`:29-50`）只讲 `record`，两个子命令都要列出
- 退出码：无 journal → 0 + 提示；`--session` 未找到 → 1 + 中文错误；非法参数 → `usagef()` → 2

## 6. CLI 层测试

`internal/cli` 行为测试：默认 / `-n 1` / `-n 10` / `--grep` 命中与未命中 /
`--session` / `--json` 合法 JSON / 上表四个退出码。

## 7. 模板 ×5

| 文件 | 改动 |
|---|---|
| `assets/commands/finish-work.md` | 第 4 步加 `--next-step` + 用途说明 + 「旧条目不补写，缺失属正常」 |
| `assets/commands/start.md` | Step 1 后补 `specrune session log -3`（手动平台专用） |
| `assets/skills/specrune-session-insight/SKILL.md` | 重写：journal / mem 分流表 + 先后顺序 |
| `assets/skills/specrune-brainstorm/SKILL.md` | 第 2 步（`:51`）补一行指向 session-insight |
| `assets/skills/specrune-break-loop/SKILL.md` | 第 2 节补一行 |

## 8. 安装副本同批

`.agents/skills/{specrune-session-insight,specrune-brainstorm,specrune-break-loop}/SKILL.md`、
`.opencode/commands/specrune/{start,finish-work}.md`、`.pi/prompts/specrune-{start,finish-work}.md`。

**验收判据是内容一致，不是哈希相等**（Windows 安装副本 CRLF、资产 LF）：

```bash
git diff --no-index --ignore-cr-at-eol <资产> <安装副本>   # 期望无输出
```

## 9. 验证

```bash
cd core && go build ./... && go test -count=1 ./...
```

逐条核对 PRD 验收标准，重点：

- `specrune context --mode stable` 输出含 `## RECENT SESSIONS`，体积 300–500 字节
- `specrune context`（default）输出与改动前逐字节一致
- 无 journal 时 `## RECENT SESSIONS` 整段消失

**dogfood**：跑一次真实的 `specrune session record`（带 `--next-step`），
确认新条目在 `specrune session log` 与 stable 摘要里都出现 `next:`。

**变异验证**：把排序临时改回字典序 → 步骤 2 的跨文件用例必须变红（改回）。

## 10. 提交前自查

```bash
[ "$(git branch --show-current)" != "master" ] || { echo "在 master 上：先切分支"; exit 1; }
task lint && cd core && go fix -diff ./... && gofmt -l . && go vet ./... && go test ./... -count=1
```

`task lint` 必须零；`go fix -diff` 若因拒绝类残留恒非零，按「逐条处置并留痕」判。

## Risky files / 回滚点

| 位置 | 风险 | 回滚 |
|---|---|---|
| `sessionctx.go` `RenderSessionStable` | 碰 golden 测试就红 | 步骤化提交，单独 revert 该函数即可 |
| `sessionctx_render_test.go` | **不动** `:13-49` 与 `:74`；只追加 | 删掉新增断言 |
| `timeline.go` 排序 | 字典序会让 `journal-10` 排到 `journal-2` 前 | 变异验证锁死 |
| `cli/session.go` help | 改 help 影响既有输出习惯 | 与 `log` 子命令同 commit 或分开 |
| 安装副本 | 手改后与资产漂移 | 步骤 8 的 diff 命令可复核 |

单步 revert 即回现状：无磁盘格式变更、无 RPC 契约变更、常驻面不变。