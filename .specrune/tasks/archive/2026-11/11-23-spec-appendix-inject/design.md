# 设计：附录约定与编译期切分

## 结论

在 `materializeFile`（`core/internal/specrune/context.go:804-887`）里、截断之前，对非 artifact 文件做
「末段附录切分」：正文原样走既有流程，附录整体替换成一行 notice，并在 `SnapshotEntry`
（`core/internal/specrune/snapshot.go:54-66`）上挂段级字段记事实。不做 manifest selector、不改
`--check`、不改 stdout 契约。

## 备选方案

调研给了三个接入点，逐一否决理由：

| 方案 | 位置 | 结论 |
| --- | --- | --- |
| A 切分点放 `materializeFile` | `core/internal/specrune/context.go:804` | **采纳**：所有 spec 注入都必须过这里，账本就在 `SnapshotEntry`；代价是要扩一个字段 |
| B manifest 加 selector（`file#section`） | `implement.jsonl` / `check.jsonl` 写入端 | 弃：dedupe key 从 `Rel` 变 `Rel+selector`，写端、校验、去重三处都要改；且「段落」是文件自己的属性，不该由清单逐条声明 |
| C 只改 research 导航层 | 研究导航 | 弃：语义最顺却只覆盖 research，`implement`/`check` 主路径（真实体积所在）完全覆盖不到 |

标记方式也做了一次取舍：

| 标记 | 结论 |
| --- | --- |
| `## 附录` / `## Appendix` 标题（可选 `{#anchor}` 后缀） | **采纳**：人在正文里看得见、`--check` 天然读到、零新语法 |
| HTML 注释 `<!-- specrune:appendix -->` | 弃：正文不可见，作者容易漏写；仍需解析器 |
| frontmatter 键 `appendix_from: <line>` | 弃：行号是易腐值，改正文就错；frontmatter 在本仓只展示不参与选择 |

## 切分规则

- 命中：一个 CommonMark ATX 标题（最多 3 空格缩进 + 1-6 个 `#` + 空格/制表符分隔）且层级为 2，剥掉行尾
  `{#...}`（可多个）后标题名匹配 `^(附录|appendix)(\s*[:：].*)?$`：本仓标题普遍带 anchor（如
  `## 核心机制设计 {#injection-core-mechanisms}`），英文别名大小写不敏感；`：`/`:` 引出的子标题
  一并认（`## 附录：命令清单`）——只认光标题会让人写了不生效、还查不出原因。分隔符必须显式存在，
  `## 附录怎么用` 这类正文标题不会被误判。4 空格缩进是代码块、不是标题。
- 围栏外才算：`## 附录` 出现在围栏代码块里是**示例**而非真附录；反之附录里贴一段带 `## ` 的示例，
  不能被当成「后续正文」。两侧都靠 `fencedLines`（`core/internal/specrune/speccheck.go:815`）判围栏。
- 合法性：它必须是文件末段——其后不得再出现层级 ≤2 的标题。判定与识别用**同一个** ATX 解析（同一个
  正则，不另写 `^# ` / `^## `）。`###` 及更深子标题、`---` 分隔线都不算终止。
- 不合法时：**不切分**，整文件照旧注入，并发一条 `Warnings: appendix-not-trailing: <rel>`。理由：
  中段附录意味着后面还有正文，切了就把正文当附录丢掉；宁可多注入，也不能让契约消失。
- 行号：1-based 全文行号（含 frontmatter 与标题行），可直接喂给 `read <path>:start-end`。

## 实施记录（实施时收紧的两处 + 一处不做）

- 标题正则从「光标题」放宽到「可带 `：` 子标题」：写作习惯下 `## 附录：命令清单` 几乎必然出现。
- 切分加围栏感知：否则「演示附录写法」的代码块会被当真附录切走，附录里贴 `## ` 示例又会被误判成
  「不在末尾」。
- 不做 stderr 汇总行：附录在块内以指针行自证，异常走 `Warnings`；再开一行「附录 n 个 / N 字节」只多花
  4KB 汇总预算而不带新信息（`implement.md` 第 5 步据此作罢）。

## 输出形状

正文与既有形状完全一致，附录位置追加一行（与 `truncateNotice`
`core/internal/specrune/context.go:120-122` 同风格）：

```
=== <HeaderLabel> ===
<正文，必要时含既有 truncateNotice>
[SpecRune: appendix omitted (lines 120-260, 8123 bytes) — read <rel>:120-260 when needed]
```

- 顺序：正文截断提示在前，附录提示在后——截断提示必须紧贴被截断处。
- 只有附录、正文为空：块内只有标题行 + 该提示，`Inlined` 仍为 true（文件确实进了块，只是没有正文）。
- 一行放不下总预算：降级为 `Warnings`（`appendix pointer dropped: budget exhausted: <rel>`），
  与 `core/internal/specrune/context.go:850-884` 的 fail-visible 口径一致。

## 账本

`SnapshotEntry` 新增：

```go
type SnapshotAppendix struct {
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Bytes     int    `json:"bytes"`
	Reason    string `json:"reason"` // 只有 appendix-deferred：未切分只发 warning，不挂事实
}
```

挂为 `Appendix *SnapshotAppendix \`json:"appendix,omitempty"\``。三者的可区分性：

| 情况 | 落点 |
| --- | --- |
| 附录未注入 | `entries[].appendix.reason = "appendix-deferred"`，文件本身仍 `entries[]` |
| 读取失败 | `dropped[]`（`core/internal/specrune/snapshot.go:68-77`） |
| 预算裁剪 | `entries[].truncated = true` |

`DispatchDrop` 与 stdout 四键（`core/internal/ipc/methods.go:171-179`）都不动：附录不是「没送」，
是「送了正文」，底单语义不需要新维度。

## 适用范围

| 候选 | 是否切分 |
| --- | --- |
| spec 文件（含 `directory` 候选展开出的文件） | 是 |
| 任务产物 `prd.md` / `design.md` / `implement.md` | 否（`c.IsArtifact` 分支跳过：作者与读者是同一批，切了会找不到自己刚写的验收标准） |
| research 报告 | 是（同样经 `materializeFile` 注入，没有单独的排除分支——它不是 `IsArtifact`） |

## 实现要点

- 切分写成纯函数（`[]byte` → `body []byte, ref *SnapshotAppendix, warning string`），不读时钟、不看仓库
  状态 ⇒ 同输入同输出，prefix cache 与既有 golden 稳定。
- `materialized` 结构（`core/internal/specrune/context.go`）新增 `Appendix *SnapshotAppendix`，由
  `materializeFile` 填、装配层透传到快照。
- `cap` 语义不变：先切分，再把 `max_file_bytes` 施加于正文；`Original` 仍记整文件字节数。
- 既有测试零修改必须仍绿（R5），新行为只由新测试覆盖。

## 待验证假设（实现时先确认）

- 快照写入路径与 `SnapshotEntry` 的填充点：`core/internal/specrune/snapshot.go` 之外是否还有别处
  构造 entry（需全仓 grep `SnapshotEntry{`）。
- `materializeDirectory` 是否复用 `materializeFile` 并原样透传字段（决定 `appendix` 会不会在目录候选里丢）。
- stderr 汇总行（4KB 预算内）新增「附录」计数是否会挤掉既有行——若挤掉，则并入既有「裁剪」行而不新开。
