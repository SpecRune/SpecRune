# W4 报告 · 与代码对不上的注释

范围：`proof/fix/W4.txt` 的 12 个文件。行号按内容定位，下表行号为当前工作区。只删不改，未动清单外文件。

处置代码：a 假话删句 / e 行号只改数字 / f 核实成立保留。

## 逐条

| # | 文件 | 注释声称 | 代码实际 | 处置 |
|---|------|----------|----------|------|
| 1 | `core/internal/mem/api_test.go`（原 :1186） | `asNotFound` 是 errors.As 的薄封装，为的是测试文件不到处 import errors | 函数体是 `v, ok := err.(*NotFoundError)` 直接类型断言，不沿 Unwrap 链；文件不 import errors | a：删整行 |
| 2 | `core/internal/mem/api_test.go:18` | 从三个对外入口走完整条链路 | 文件调用了 5 个公开入口：ListMemSessions ×6、SearchMemSessions ×11、ReadMemContext ×6、ExtractMemDialogue ×9、ListMemProjects ×3 | a：删「三个」，留「然后从对外入口走完整条链路。」 |
| 3 | `core/internal/mem/platform_dsh_test.go:172` | `TestDshSkipsNonV4AndBadFiles` 有「旧版本文件」用例 | 函数体只铺一个坏头部文件（首事件 `type=permission/preset`）；旧版本 `session.jsonl.zstd` 是靠文件名过滤（`dshJSONLUnder` 只收 `dshSessionFileName` = `session.v4.jsonl.zstd`）排掉的，没有用例锁 | a：删「旧版本文件与」，留「坏头部不认。」；测试名不动 |
| 4 | `core/internal/mem/context.go:13` | `ContextDefaults` 是 `readMemContext` 各参数缺省值 | 仓库里两个名字都不存在；实际函数是导出的 `ReadMemContext` | a：删整行；gofmt 后 const 块对齐不变 |
| 5 | `core/internal/mem/jsonl.go:25` | `:15` 承诺的「有界内存」 | 「有界内存」在第 12 行，第 15 行是空 `//` | e：`:15` → `:12`，已核对第 12 行内容 |
| 6 | `core/internal/mem/platforms.go:46` | 让七个适配器都去认识一个编排层才需要的结构体 | `Platforms` 表 8 项，但签名为 `([]Turn, []TaskEvent)`、经 `collectAdapter` 包装的恰好 7 个（Claude、Codex、Dsh、Grok、Pi、Zcode、Devin）；OpenCode 没有 Collect 函数，表项内联返回 `TurnsAndEvents` | f：保留。句子主语是上一行限定的「签名为 `([]Turn, []TaskEvent)` 的适配器」，该集合正好 7 个；不够精确，不算假 |
| 7 | `core/internal/mem/parity_dump_test.go:13` | 渲染刻意用 `%q` 引用文本 | 用自写 `quote()`（只转义 `\n \r \t " \\`，其余原样），文件不 import fmt | a：删「用 %q」，留「渲染刻意引用文本：…」；冒号后「为什么转义」为真，保留 |
| 8 | `core/internal/mem/sessions.go:78` | `sliceTurns` 等价于 JS 的 `turns.slice(start, end)`（两端都会夹取） | 负 start / end 时不等价：JS 从尾部算，这里负 start 夹到 0、负 end 恒返回空 | f：保留。唯一非测试调用点 `sessions.go:251`（`sliceMemPhase`），start / end 来自 `TaskEvent.TurnIndex` 与 `totalTurns`；7 个平台的 `AppendTaskEvents` 调用点一律传 `len(turns)` / `pool.len()`，非负，且窗口经 `pushWindow`（`phase.go:318`）保证 end ≥ start。测试 `helpers_test.go:506-513` 的三组入参也全非负。在调用方取值范围内等价成立 |
| 9 | `core/cmd/specrune/main.go:3` | CLI 与控制台都在这一个可执行文件里 | 控制台 v0.4.0 整包删除（`.specrune/spec/scope.md:80`、`.specrune/spec/cli-commands.md:3`） | a：删「CLI 与控制台都在这一个可执行文件里。」；首句 `Command specrune 是 SpecRune 的主入口。` 为真保留 |
| 10 | `core/internal/ipc/frame_test.go:29` | 大负载接近 64 MiB 上限 | 负载 `1<<20` = 1 MiB，`MaxMessageSize` = `64 << 20`，差 64 倍 | a：删「（接近 64 MiB 上限）」 |
| 11a | `core/internal/ipc/methods.go:31` | 兼容 `add_session.py` | 仓库无 Python（只有 `.specrune/tasks/archive/2026-11/11-23-spec-appendix-migrate/` 下两个无关的迁移脚本） | a：删「（兼容 add_session.py）」 |
| 11b | `core/internal/ipc/methods.go:142` | 与 Rust `data.rs` 的 `spec_refs` 同步产出 | 仓库无 `.rs`；`data.rs` 只在 `plugins/dsh/panel/lib/index.js` 里被称为「旧壳」 | a：删整行，前一行随删的尾随逗号一并去掉 |
| 12 | `core/internal/jscompat/jscompat_test.go:428-429` | 伪造一个异常短的字符串，函数有保护；这里直接测正常路径 | `TestISODatePrefixShort` 函数体为空：没伪造、没测。且 `ISODatePrefix(t time.Time)` 接收时间值，「短字符串」无从传入 | a：两行全删；「函数有保护」单独留下缺主语读不通。空测试体不动 |
| 13 | `core/internal/ui/windows.go:14` | `misc.go` 的重绘逻辑依赖同一前提 | `core/internal/ui/` 没有 misc.go（12 个文件，见下）；`prompt.go:14` 记载自研 raw 模式重绘已于 2026-09-27 替换；`core/internal/cli/misc.go` 是 init / snapshot 命令入口，与重绘无关 | a：删该句 |

`core/internal/ui/` 现有文件：color_test.go、env_test.go、env.go、feedback_test.go、feedback.go、help_test.go、help.go、other.go、prompt_test.go、prompt.go、style.go、symbol_test.go、symbol.go、theme.go、windows.go。

## 疑似代码缺陷（未改代码）

1. `core/internal/mem/platform_dsh_test.go:172` `TestDshSkipsNonV4AndBadFiles`
   - 注释原声称：跳过旧版本文件与坏头部。
   - 代码实际：只测坏头部。旧版本文件靠 `dshJSONLUnder` 的文件名白名单排掉，改白名单不会红。
   - 判断：测试名与原注释的意图对，缺一例旧版本文件名的夹具。
2. `core/internal/jscompat/jscompat_test.go` `TestISODatePrefixShort` 空测试
   - 注释原声称：伪造异常短的输入，验证 `ISODatePrefix` 的保护分支。
   - 代码实际：函数体空，恒绿。`jscompat/time.go:118-124` 的 `len(s) < 10` 分支恒假，因为 `ISOFromTime` 用固定 layout 输出 24 字符；且参数类型是 `time.Time`，构造不出短串。
   - 判断：保护分支不可达，测试在当前签名下写不出来。二选一：删掉这个空测试，或把保护分支一起删。
3. `core/internal/mem/parity_dump_test.go:96-109`：`TestParityDump` 的 cases 7 项，没有 dsh。注释「7 个平台适配器」本身为真，但「抽取前后逐字节对照」的覆盖不含 dsh。判断：dsh 适配器晚于基线生成，未补基线。

## 不是注释问题

- `core/internal/mem/platform_dsh_test.go:101`：`if s.Created != "2026-10-14T22:13:20.000Z" && s.Created == ""`，前半条件被后半吞掉，实际只断言「Created 为空」。
- `core/internal/mem/parity_dump_test.go`：dsh 缺 parity 基线（见上「疑似代码缺陷」3）。
- `core/internal/ipc/methods.go:4-8` 文件头：叙述「曾…删除后…~~RepoStatus~~ 一并删除」，与代码对得上（只剩数据形状），不是假话；但它含「控制台」字样，而 `.specrune/spec/task-workflow.md:86` 写「注释不得再出现『控制台』」。`.specrune/spec/core/ipc-protocol.md:379、:384` 又明确要求这段留档。两条规范打架，交主会话。
- `core/internal/ipc/methods.go:78` `SessionRecordResult` doc、`:81-83` 快照别名 doc：理由写的是「两份定义漂移会让看板显示的与落盘的对不上」。看板随 v0.4.0 删除（`.specrune/spec/architecture.md:168`）。理由本身成立（别名防漂移），只是对照物过时。清单未列，未动。
- `core/internal/specrune/task.go:353`：同样写着「与 Rust data.rs 同步产出」，在清单外，未动。
- `core/internal/specrune/git.go:21`「上游 `add_session.py` 给 … 设了 15 秒」：这是与上游的对照说明，不是兼容声明，成立。

## 被规范 / 文档引用

无。被删句子逐条 grep 过 `.specrune/spec`、`docs`、`README.md`、`AGENTS.md`、`CONTRIBUTING.md`、`plugins/*/README.md`、`npm/cli/README.md`、`.agents/skills`、`.pi/agents`，全部 0 命中；prove 的 P4 片段命中 0。

`.specrune/spec/core/memory-hosts-jsonl.md:39` 含「有界内存」四字，对应第 5 条只改数字、不删句，未触发。

## 拿不准

1. `core/internal/mem/platforms.go:5`「sessions.go 遍历这张表，而不是长出第七个 if 链、switch」：「第七个」是修辞（现在 8 个适配器），`ListAll` 实际遍历的是 `SourceKinds` 再经 `platformOf` 查表。不算假，未动。
2. `core/internal/ipc/methods.go:31`「session.record 的入参」：`session.record` 这个 RPC 方法名代码里已不存在，该结构现在只被 `core/internal/cli/session.go:306`（`specrune session record` 子命令）使用。旧的点号写法，不够精确，未动。
3. `core/cmd/specrune/main.go:3-5` 留下的「单二进制：单进程意味着没有『CLI 与另一进程协议不一致』这类故障面——不存在需要重新拉起的常驻进程，也就不存在版本错配」：每句为真，但它辩护的对照物（CLI + 常驻控制台服务）已不存在。整段是否删，交主会话。
4. `core/internal/mem/parity_dump_test.go:5`「把 7 个平台适配器的输出渲染」：cases 正好 7 项，为真；读者容易误以为是全部适配器。

## 自检

- `gofmt -l`（core 目录，10 个改过的 Go 文件）：无输出。
- `node --check`：本轮无 JS / MJS / TS 改动，不适用。
- 聚焦测试：`go test ./internal/mem/ -run TestDshSkipsNonV4AndBadFiles` ok；`-run 'TestParityDump|TestSessionAPI|TestAPI|TestReadMemContext'` ok；`go test ./internal/ipc/ -run TestWriteRead` ok；`go test ./internal/jscompat/ -run TestISODatePrefix` 2 个 PASS；`go test ./internal/ui/` ok。
- `go build ./...` 通过；`go vet ./internal/mem/ ./internal/ipc/ ./internal/jscompat/ ./cmd/... ./internal/ui/` 通过。
- prove 最后一行（另一遍输出）：`范围：.specrune/tasks/12-06-comment-noise-cleanup/proof/fix/W4.txt（12 个文件）；已改动 12 个；整行删除 34 行；P4 片段命中 0；只变数字的注释行 1（重锚）`，末行 `通过（4.2s）→ deletions.log`。P0 的 ⚠ 全部是任务目录与规范文件的清单外改动，不在这 12 个文件内。
- 未跑全量测试，未 commit。
