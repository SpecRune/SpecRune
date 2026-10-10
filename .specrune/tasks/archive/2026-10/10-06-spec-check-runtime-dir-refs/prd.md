# spec check 在新鲜 clone 上退 1：14 条运行期目录引用

## Goal

让 `spec check` 在**任何机器**上都退出 0，而不是只在跑过注入的机器上。

## 已核实的事实（2026-10-06 实测，非推断）

### 现象与量

把 `.trellis/.specrune` 移开模拟新鲜 clone 后：`go run ./cmd/specrune specs --check`
→ **EXIT=1**，**14 条 `path-ref`**，全部指向 gitignore 内的运行期产物。
移回后 EXIT=0 / 0 真错误 / 50 路径示例。

**本任务未制造这 14 条**：实测 HEAD 与当前工作区的 `.specrune` token **均为 15**，
是既有缺陷。

### 这 15 条引用的性质

逐条看过，它们指向的是**目录本身**，内容是描述**工具运行时写在哪**：

| 位置 | 形态 |
|---|---|
| `storage-guidelines.md:14` | 「统一在 `.trellis/.specrune/`（快照、索引、任务运行时状态）」 |
| `index.md:73` | 「**写路径只在 `.trellis/.specrune/` 命名空间**（每仓库）」 |
| `index.md:133` | 疑似缺陷表行内提及 |
| `disk-format.md:48` | 目录表一行：`.trellis/.specrune/` 本仓自有命名空间 |
| `directory-structure.md:76` | `### .runtime/ 与 .specrune/ 的判据：清空后能否重建` |
| `directory-structure.md:91` | 表格：`.runtime/`（可重建状态）｜`.specrune/`（不可重建历史） |
| `directory-structure.md:102` | 「把会话指针收进 `.specrune/` 会破坏…」 |
| `directory-structure.md:107` | 「正确做法：留 `.trellis/.specrune/snapshots/`…」 |

**解析不出是应该的**——它们不是指向某个应当入库的文件，而是描述「这里会
出现一个目录」。与 §12.5 已归类的四类都不同：形态合法、路径真实、只是**尚未被创建**。

### 「当前不存在」那一半到底防什么（原表述有错，已更正）

**原 PRD 写的是「缺了它就会连带放过 `.developer` / `.runtime/`」——实测两条都不成立：**

- `.trellis/.developer`：`pathLikeToken(".trellis/.developer")` 为 **false**
  （`filepath.Ext` 返回 `.developer`，不在 `specKnownExt` 里），它**根本进不了
  检查管线**——实测注入后输出里一个 token 都没有。既不会被报，也不会被放过。
- `.trellis/.runtime/`：它**是**可检查 token（带尾斜杠、`Ext` 为空），且被
  `.trellis/.gitignore` 的**目录型**规则 `.runtime/`（L10）圈住——与 `.specrune/`
  （L34）**结构上完全相同**。R4 禁硬编码 ⇒ 任何放过 `.specrune/` 的判据都必然
  同样放过 `.runtime/`。**两者无法区分，这不是缺陷而是必然。**

**真正让那一半承重的是另一件事**（实现 agent 踩到并已修）：token 会在**整条基准链**
上依次 join，而基准链里含 `.trellis/` 本身。`.trellis/.specrune/` join 到
`.trellis/` 基准会得到 `<root>/.trellis/.trellis/.specrune`——该路径**不存在**，
却被 `.gitignore` 里**无锚点**的 `.specrune/` 规则圈住。于是「路径不存在」这件事
必须在**整条基准链上合取**地判：真实路径存在时，不能因为某个基准 join 出的
不存在路径而被误判成缺失。判据若边判存在边判 gitignore（初版就是这样），
就会把一个**存在**的运行期目录豁免掉。

## Requirements

- **R1**：§12.5 新增一条判据：**路径在 gitignore 内且当前磁盘上不存在** →
  归为 `path-example`（照样逐条输出，不计入退出码）。
  「当前不存在」这一半是承重的，缺了它就会连带放过 `.developer` / `.runtime/`。
- **R2**：判据要窄到可证伪。反例必须仍报真错误：
  - 一个 gitignored 但**不该**缺失的路径（例如被误加进 `.gitignore` 的源文件）
  - 一个非 gitignored 且不存在的路径（既有判据已覆盖）
- **R3**：`message` 必须给出**具体理由**（形如「运行期产物：路径在 gitignore 内
  且当前不存在」），否则「已分类」退化成不可审计的豁免。
- **R4**：`gitignore` 判定要读**实际生效的**忽略规则（仓库根 `.gitignore` +
  `.trellis/.gitignore` + 可能更深层），不能硬编码 `.specrune` 字面量——
  硬编码会让新加的运行期目录漏掉，而新加目录正是最需要豁免的。
- **R5**：反向验证必做——(a) 把 `.trellis/.specrune` 移开，`spec check` 应退出 0；
  (b) 注入一个 gitignored 但不该缺失的路径，必须仍报真错误。

## Acceptance Criteria

- [ ] 把 `.trellis/.specrune` 移开后 `spec check` **退出 0**，且输出仍逐条列出
      这些引用（标为 `path-example`）
- [ ] **存在性检查在整条基准链上合取**（R1 真正的承重点）：构造一个
      「被 gitignore 目录型规则圈住、但经某基准 join 会得到不存在路径、而真实
      路径存在」的场景，必须**仍按真错误/正常解析处理、不得被豁免**。
      这条取代原 AC#2（见下方「已更正的 AC」）
- [ ] R2 反例仍报真错误：被**文件型**规则圈住的路径（实测用 `.trellis/generated.md`）
- [ ] R2 已知边界：被**目录型**规则圈住的源目录无法与 `.specrune/` 区分，会被归为
      示例——这是 R4 禁硬编码的必然代价，须在 §12.5 显式记为已知边界
- [ ] `message` 含具体归类理由
- [ ] gitignore 读取覆盖多层且非硬编码（新增一个 gitignore 条目能被自动覆盖——
      反向验证：临时加一条 gitignore 规则并注入对应路径，应被归为示例）
- [ ] 需求规格 §12.5 追加该判据（只追加、不重排）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`go vet` 干净

## 明确不做

- 不改写那 14/15 处引用本身——它们是**正确**的规格陈述，只是路径当前不存在。
  改写成散文会丢掉「工具写在哪」这个信息。
- 不给 §12.5 已定的四条判据加例外或放宽
- 不动 `decisions/` 分区的既有豁免（`speccheck.go:109-121`，论证成立）
- 不把「gitignored」当成免检通行证（见 R1 的「当前不存在」那一半）

## Notes

- 前置任务：`10-06-spec-check-actionable-gate`（建立了 §12.5 分类机制）、
  `10-06-bare-filename-spec-refs`（裸文件名纳入检查）。本任务是那两件之后
  剩下的最后一类「解析不出是应该的」。
- **`ci.yml` 目前不跑 `spec check`**（只有 `task test` / `lint` / `build`），
  所以这个缺陷一直没在 CI 暴露过。是否把 `spec check` 接进 CI 是独立决策，
  **不在本任务范围**。
- 测这道门禁必须用 `cd core && go run ./cmd/specrune specs --check`；
  仓库里的 `bin/specrune.exe` 是陈旧构建产物。
- 相关 spec：`quality-guidelines.md`（测试纪律）、`disk-format.md`（§12.3 解析基准）。