# 需要同步的规格/文档

## 1. `docs/需求规格.md`

- **§N 只追加规则**：文件头 `docs/需求规格.md:1-10`（第 6 行明说「只追加、不重排」；
  废弃内容保留编号标「已废弃」）。新节追加到原 §37 之后（附录说明 4149-4152）。
- **§33.7 写侧已废弃**：`docs/需求规格.md:2219-2225`。表述「既有 `journal-*.md` 原样
  冻结为只读历史……读侧继续有效，改为双代合并」。**本次 breaking change 直接推翻它**。
- **§33.8 JOURNAL FILE 注入段已删**：`docs/需求规格.md:2227-2237`（末尾 2237 明说按
  §N 只追加规则新增，§1–§33.7 编号不动）。
- **§51 逐会话权威记录与派生读取投影**：`docs/需求规格.md:4029` 起。
  - §51.1 背景与定位：4031-4046（4053 双代合并是核心待改点）。
  - §51.2 记录契约：4048-4091（格式与本调研 02 逐条对应）。
  - §51.3 无索引文件：4093-4099（index 解除跟踪）。
  - §51.4 写侧流程与重试收敛：4101-4115（「替代原 journal 内指纹标记机制」4108）。
  - §51.5 读侧双代聚合与投影序：4117-4129（4119-4127 描述双代；代价 4129）。
  - **§51.6 init 与迁移**：4131-4138 —— **"既有仓库：无回填（旧 journal 只读兼容）"**，
    这是需要改写的权威表述；4137-4138 说明 `import`/`update` 仍可补 `.gitattributes`。
  - §51.7 身份元数据化：4140-4145。

> 注意：§49（`docs/需求规格.md:3924`）是**任务记录 worktree 路径**，不是会话记录；
> 多处注释引用「§49」实为写作时的编号漂移（会话记录实际是 §51）。迁移文档时须核对引用。

## 2. `.trellis/spec/backend/disk-format.md`

- 文件树：`disk-format.md:45-49`（`sessions/<id>.md`、`workspace/*/index.md`、
  `workspace/<dev>/journal-N.md` 标注「旧，只读历史」）。
- 顶部注记块：`disk-format.md:53-65`。其中 **58-65「旧 journal 回填评估结论：不实施回填」**
  明确反对回填并给出理由（有损、不可逆、无收益）——**与本次任务的目标正面冲突，必须改写**。
- `### 1.1 逐会话记录文件`：`disk-format.md:67-103`（格式契约，含 102-103 指向实现）。

## 3. `.trellis/spec/backend/injection-chain.md`

- stable 渲染段：`injection-chain.md:129-138`；`## RECENT SESSIONS` 在 135-136，
  明确「数据源：逐会话记录 + 旧 journal 双代合并，§49.5」——**待改**。
- 顺序纪律 2：`injection-chain.md:156-157` 同样提到「记录与旧 journal 条目」。
- 测试锚点：`injection-chain.md:497-498`（JOURNAL 段已删的回归断言）。

## 4. `.trellis/spec/backend/cli-command-inventory.md`

- `session` 子命令清单：`cli-command-inventory.md:115-128`（`record`/`log`/别名）。
- help 覆盖：`:142`（`session record`）、`:199`（`session log` 及 4 个选项）。
- 若迁移新增子命令（如 `session migrate`），此文件与 `sessionSubcommands` 表需同步
  （`core/internal/cli/session.go:36-37` 是生产侧表）。

## 5. `.trellis/workflow.md`

- `### Session Records`：`workflow.md:63-74`。
  - `:72-74`「Legacy `workspace/<developer>/` journals and indexes are frozen
    read-only history; they are merged into the same timeline」——**待改**。
- `### Active Task`：`workflow.md:76-85`（运行时指针，与记录无关，但同为 session 术语）。

## 6. 其它相关文档

- `core/internal/trellis/paths.go:1-25` 包级注释里的磁盘格式清单（第 22-24 行
  逐会话记录 / 旧 index / 旧 journal 描述）。
- `core/internal/trellis/initbootstrap_prd.go:245,258` 有 `sessions/<id>.md` 的引导文案。
