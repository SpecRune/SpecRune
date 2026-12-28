# 磁盘格式契约（`.specrune/` 落盘形态）

> 覆盖 Go 写盘 / fork（Rust 直读）共用的磁盘格式：目录布局、`task.json` 键集、任务目录命名、产物文件、快照结构、spec frontmatter。不覆盖：读取语义与 JS 兼容原语（req:core/jscompat-primitives#scope-and-triggers）、CLI 行为。**HTTP API 已随 v0.4.0 删除**——本文件只覆盖磁盘形态。

**为什么这份规范是 code-spec**：Go 写盘、Rust 读盘，两侧无任何编译期检查——键名或布局一漂移，破坏在 fork 运行时才暴露。**纪律：Go 侧改下列任何键名 / 布局，必须先改本文件**，fork 按语义化版本感知后对齐。

---

## 规范树的两种布局：`<pkg>` 只在 monorepo 出现 {#spec-layout-shapes}

同一份代码两种形态都支持（按路径段数分流）：单仓库 `.specrune/spec/<layer>/<file>.md`（未声明 packages 的项目，**本仓库即此形态**）；monorepo `.specrune/spec/<pkg>/<layer>/<file>.md`（config.yaml 声明了 packages）。写路径引用时先看自己是哪种形态：把包名写进单仓库项目的路径会指到不存在的目录，反过来会让层名解析成包名。根目录 vs 子目录的分界两形态相同（req:consistency#spec-ref-check）。

验证：go test ./internal/specrune ./internal/cli（两种布局的路径解析断言）。

## 目录布局 {#directory-layout}

权威出处 `core/internal/specrune/paths.go` 包注释。`.specrune/` 下：`config.yaml`（配置）、`.version`（项目版本号）、`.developer`（gitignored 开发者身份）、`workflow.md`（工作流定义 + `[workflow-state:*]` 面包屑块）、`spec/<layer>/index.md`（规范索引，纯 markdown，monorepo 多一层包目录）、`tasks/<MM-DD-slug>/`（task.json + prd.md / design.md / implement.md / implement.jsonl / check.jsonl / research/*.md）、`tasks/archive/<YYYY-MM>/`（归档）、`sessions/<id>.md`（逐会话权威记录）、`.runtime/sessions/<key>.json`（会话级活跃任务指针）、`.runtime/reports/<cmd>-<ts>.txt`（超预算输出全文，可删自动重建）、`.state/`（自有命名空间，快照等）。

### 工作流回执 {#workflow-receipts}

工作流观察数据保存在工作树内被忽略的 `.specrune/.runtime/workflow-v1.json`。它是随时可丢弃的短期窗口，任务、会话指针和审查账本仍各自权威。按仓库与工作树隔离，在同目录用内核锁串行更新并原子替换。损坏或不认识的版本不覆盖，缺身份、绑定失效和过期都不能推断活动或成功。读取与兼容规则见 req:guides/agent-plugin-contract#hook-serve-frames。会话指针写入与任务移动的独立锁见 req:core/storage-guidelines#atomic-write。

取消、改名或归档需要同步会话时，即使进程中止也不能让旧指针重新生效。工作树内的 `.specrune/.runtime/sessions.pending.json` 只保存待处理指针的版本摘要，不记录路径、正文或工具内容。操作尚未完成时，读者不认领这些旧绑定。后续写入在锁内核对版本，只清理仍然匹配的旧指针，保留其间已完成的改绑。恢复无需依赖可丢弃的观察窗口。来源为 `12-26-workflow-receipts`。

会话指针可附带 `context_key_hash` 和 `workflow_task_hash`，分别供回执核对写入时的精确会话键与物理任务目录。旧指针继续可读。遇到大小写别名时，身份无法确认就放弃归属，不能把一个会话的结果记给另一个。取 `current_task`、`status` 时沿用权威读者的准确键名。同一物理任务的别名共享一个代次，归档只在移动成功后关代。

指针中的可选 `workflow_binding_id` 标识本会话连续操作同一任务的一次绑定。切换任务、取消后重新绑定、改名等转换会更换这个标识，重复启动同一有效绑定则保留。指针更新不依赖观察窗口写入成功。窗口私有的 `bindings` 随保留范围裁剪，用来核对可见运行所属的绑定。即使中间记录丢失，无法确认连续性时也不能用旧尝试补记成功。内部绑定信息不进入任务正文或 `workflow.read` 响应。旧 DSH 会话若只能从 `dsh_session-` 前缀的兼容指针取到任务，可读取绑定与活动，但无法核实操作期间是否始终使用同一指针。此时不认领绑定内的操作结果，显式启动任务写入现代指针后恢复。兼容读取不会迁移旧文件。

验证：go test ./internal/specrune ./internal/cli（隔离工作树、并发写入与增量重放）。

### 单步授权记录 {#goal-guard}

选择共享守卫的工作树以独立的 `.specrune/.runtime/goal-v1.json` 保存本次授权范围、会话和任务绑定、评审基线及待确认动作。它与可裁剪的观察窗口分开。核对与原子替换复用会话锁，不能无锁降级。损坏时保留原件，丢失后旧授权不能重放。中断后由宿主核对既有结果，无法确认时保留待确认状态，不重做。见 req:guides/agent-plugin-contract#goal-guard。

四端前台驱动的 `.specrune/.runtime/goal-host-<run>-<revision>.json` 检查点保留授权摘要、文件选择、配置路径及指纹、操作标识、交付行号和复验进度，不能独立授予许可。确认和未应用提议的暂停使用不同凭据。检查点只能补交同一操作的同一种结果，缺失或损坏不重发。恢复沿用原轮数，达到上限后仅用户明确扩大轮数时允许保留其他范围继续。不得保存原始命令、回复或验证日志。来源为 `12-27-goal-hosts`、`12-27-goal-workflow-fit`。

接续范围和未决验证的含义变化时必须升级检查点签名，防止旧版把暂停当成完成或忽略恢复复验。运行号和目标修订号与签名、进度一起校验。只有首次授权的检查点尚无上一步。新版可在原范围内读取可核实的旧检查点，旧格式没有内嵌运行号，仍须核对上一步修订和在途操作。缺少逐项依据的旧绿灯不能替代新版清单验收。补确认待决的通过结论之前也要核对依据，即使操作终点就是复审。已经做过的提交、完成和归档只能核实原结果。用户明确选定的命令配置只保留路径和内容指纹，不能保存断言与成功行明文。旧记录不提供简写范围，须核实完整原参数。来源为 `12-27-goal-workflow-fit`、`12-27-goal-reliable-resume`。

验收项与生效交付清单共同参与依据核对，显式声明受原配置指纹约束。旧检查点缺必需依据时，查询不得提示直接接续。来源为 12-27-goal-delivery-contract。

验证：go test ./internal/specrune -run TestGoalGuard，node --test npm/cli/test/goal-resume.test.mjs npm/cli/test/goal-reliable.test.mjs，python3 -B docs/goal-guard/hosts.py。

### 调研文件可显示性 {#research-file-visibility}

三种落点：`research/<slug>.md`（平铺，**唯一标准落点**，新任务只写这里，读）；任务根单报告 `research` 文件（兼容形态，读；与目录并存时两者都进清单不遮蔽）；任务根 `research-<slug>.md`（历史旧命名，只读供存量展示，`doctor` 对活跃任务 warning 提示迁移）。任务目录之外的旧版 workspace 目录、`docs/` 等调研文件无任务归属，不纳入任务详情。

**工作区目录与脚本目录是上游遗留，import 后不再存在**：`import` 在 journal→记录转换完成后把两者整树删除（原件在全量备份里，`--restore` 回拷）；唯一例外是坏块导致源 journal 被保留时整个工作区保留不删并如实报告。`init` 与 `import` 都不再补建它们（req:sessions-memory#journal-to-session-conversion）。

**两个自写命名空间**：`.state/`（快照、装配清单）与 `.runtime/`（会话指针、票据与观察窗口）。运行期只认 `.specrune` 根，不再识别旧根（req:engineering#metadata-root-rename）；旧树仅由 `import` 一次性识别并迁移。

**输出报告是 `.runtime/` 的一次性产物**：检索/列表类命令文本输出超过 4KB 时，全文原子写入 `.runtime/reports/<command>-<UTC 时间戳>.txt`，stdout 只留摘要与路径；`--json` 与 `--full` 绕过预算；`task list --all` 与 `specs --verbose` 是显式展开出口同样绕过。目录可整删、自动重建，不进受管清单，没有读取方依赖。

**会话读侧只认记录**：`import` 之后不再有工作区目录（journal 已转为 `sessions/<id>.md`）；时间线按 `created` 稳定排序投影 `#N`，legacy journal 解析只留在一次性转换器 `legacyjournal.go` 内。`sessions/` 同时进保护路径与哈希排除模式（req:sessions-memory#sessions-protection-manifest-exclusion）。工作区目录刻意**不**进保护路径：它是 import 的清理对象，不是长期保护的用户数据。

验证：go test ./internal/specrune ./internal/cli（目录布局、报告落点与调研落点断言）。

### `init` 生成的 spec 模板自带护栏 {#spec-template-guards}

模板是下游规范树的唯一初始形态，必须自己示范可被校验的规范：层 index.md 的示例契约块带像 `{#spec-hygiene}` 的锚点（`TestSpecTemplatesCarryGuards`）；同一文件里有指向该锚点的 `req:` 引用；assert 围栏用 `has-count` 计数同一个锚点字面量；backend / frontend / fullstack / monorepo 四种形态 init 后真错误 0 且断言数 > 0（`TestFreshInitPassesSpecCheck`）；层 index.md 带唯一一张空文件表，`specs --fix` 能把新文件追加进去（`TestSpecFixAppendsIntoEmptyTemplateShell`）。

**锚点必须被引用**：只声明 `{#slug}` 而不写 `req:` 时 `anchor-ref` 永远不会解析它，锚点写错也没有任何输出——「看起来有护栏、实际没有」是最坏的失败形态。断言目标与锚点都落在 init 无条件生成的层 index.md 上：示例契约块是演示值，下游必须替换或删除，删掉示例块时那条 assert 要一起删；空文件表是刻意的（`index-orphan` 只在 index 有文件表时判），模板必须提供落点。spec 目录已存在时 init 整块跳过，用户改过的 index.md 不会被覆盖（req:scope#what-is-in-scope）。

验证：go test ./internal/specrune（`TestSpecTemplatesCarryGuards`、`TestFreshInitPassesSpecCheck`、`TestSpecFixAppendsIntoEmptyTemplateShell`）。

### 版本戳 `.specrune/.version` 的写入口径 {#version-stamp}

版本戳只表达本工具写到了哪一代，三个写入方口径刻意不同：`init` 写脚手架版本，`update` / `import` 写二进制版本。写入字节、占位符构建不写、改写前从哪个根读、`--restore` 回拷什么，由 `TestInitWritesScaffoldVersion`、`TestUpdateDevBuildKeepsVersionStamp`、`TestImportForcesVersionRewrite`、`TestImportLegacyVersionBeforeTracksLegacyRoot` 等钉住，本节只留取舍：**import 强制改写不比大小**（接管前版本号与 SpecRune 不在同一坐标系，照搬降级闸门会让接管版本号更大的上游项目直接失败；上游版本只留在操作日志里作 origination）；**占位符构建不写**（把 `-dev` 写进版本戳会污染版本坐标，依赖版本戳做升降级判定的命令全部失真）；**`--restore` 回拷备份里的上游值**（恢复语义是回到导入前，不特判）。

验证：go test ./internal/cli ./internal/specrune（`TestInitWritesScaffoldVersion`、`TestUpdateDevBuildKeepsVersionStamp`、`TestImportForcesVersionRewrite`）。

### 逐会话记录文件 `.specrune/sessions/<id>.md` {#session-record-file}

一个会话一份 markdown，`<id>` 文件名即寻址键（ID 形态与多条取最新规则由 `core/internal/specrune/sessionrecord_test.go` 钉住）。记录内容（frontmatter 键集、章节同构、畸形记录跳过语义、`schema` 版本）归 req:sessions-memory#record-contract，本节不重复抄一份。

验证：go test ./internal/specrune（`sessionrecord_test.go` 的记录形态断言）。

### `workflow.md` 里的两种占位符 {#workflow-placeholders}

`.specrune/workflow.md` 既是磁盘格式又是逐轮注入模板，fork 直读它，「哪些字节会被替换」属于本节职责。

| 占位符 | 语义 | 处理 | 计数 |
|---|---|---|---|
| `{task}` | 待填槽位 | 逐轮渲染填成任务 id（req:breadcrumb-task-placeholder#breadcrumb-task-placeholder）。**任务 id 为空时保留槽位原文** | native 8、tdd 6、安装副本 8，共 22 处；8 个含槽位的块各 1 处——`no_task` 与 `delegated` 不含槽位（`TestSlotlessBlocksRenderUnchanged` 钉住） |
| `<task>` | 命令示例里的读法 | **不填** | 不计入本节——计数与块归属的唯一权威是 req:core/workflow-templates#placeholders |

**`<task>` 不填的理由**：填了就是改写交付给模型的命令原文，与输出格式逐字一致冲突；模型能从首行推出该代入什么。**fork 侧注意：Rust 直读 `workflow.md` 时不得对 `<task>` 做替换。** 计数纪律：数 `{task}` 必须带花括号，数 `<task>` 必须带尖括号。渲染契约见 req:core/workflow-templates#workflow-templates。

验证：go test ./internal/specrune（`TestSlotlessBlocksRenderUnchanged` 与占位符渲染断言）。

---

## `task.json` 键集 {#task-json-keys}

`CreateTask`（`core/internal/specrune/store.go`）写入的键集与缺省值由 `TestCreateTaskInitialKeys`（`core/internal/specrune/diskformat_test.go`）逐键钉住；下表只讲各键的含义与写入口：

| 键 | 说明 |
|---|---|
| `id` / `name` | 同为 slug，二者相同；读侧回退链 name → id → 目录名 |
| `title` / `description` | `description` 必填，纯空白视为空，缺失拒绝创建 |
| `status` | 写入口白名单：`planning` / `in_progress` / `completed` / `canceled`（req:task-set-status-pathway#set-status-contract） |
| `dev_type` / `scope` / `branch` / `commit` / `pr_url` / `parent` | 上游字段占位 |
| `worktree_path` | 任务开工时所在的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record）。`start` 在 linked worktree 内且该键为空时写入；主检出内保持 `null`；**非空时绝不覆盖**；写失败不阻断 `start`，走警告。判定与写入在 `recordStartState`（`core/internal/specrune/store.go`），与分支同一次读写 |
| `package` | 包名；未指定时为 `null` |
| `priority` / `creator` / `assignee` | 优先级与开发者身份 |
| `createdAt` / `completedAt` | `YYYY-MM-DD` |
| `base_branch` | 仓库默认分支，PR 目标而非工作分支；解析不出时记为当前分支并附警告 |
| `subtasks` / `children` / `relatedFiles` | 关系字段 |
| `depends_on` | 本任务依赖的兄弟任务目录名列表（不是 slug）。`create --parent X --depends-on Y` 是唯一写入口；只在有依赖时落键（req:task-decomposition#task-depends-on-contract） |
| `decompose_reason` | 不拆的理由。空串或缺键 = 没做过拆分判定，`task start` 会拒；只有 `task set-decompose` 写非空值 |
| `notes` / `meta` | 备注与自定义元数据 map |

**`meta` 的外部追踪键**（req:external-tracker#tracker-command-surface）：`tracker` 存 `<platform>:<owner>/<project>#<number>`（尚未关联 issue 时到仓库级）、`pr_ref` 同形（唯一消费者是评论命令的落点选择）、`tracker_remote_state` 存最近一次远端读到的状态。三者都是**缓存，不是权威**——本地 status 只由 `task set-status` 写，远端状态回写不得改它。

**父子链接：一个子任务同一时刻只有一个父**：挂到其它父任务时拒绝并指路先移除旧父（静默改挂会留下双写不一致）；`parent` 写父目录名；同父重复挂载幂等。

**改状态词表时问三个问题，不是问一个**：算完成吗（`IsTerminalStatus`，决定写完成日期与子任务进度计入）；该解绑吗（`IsUnboundStatus`，决定清会话指针）；是在手工作吗（`IsActiveTask`，进 MY TASKS 注入清单）。**禁止把 `canceled` 加进 `IsTerminalStatus`**（取消的子任务会算作已完成，进度数字失真）；**任何新增的解绑判据一律加进 `IsUnboundStatus`**；**MY TASKS 不能用「非未绑定状态」表达**（会让 completed 混回清单），必须用 `IsActiveTask`。展示映射刻意不收敛到这三个谓词里。谓词认哪些状态由 `core/internal/specrune/status_predicate_test.go` 与 `core/internal/cli/task_set_status_test.go` 钉住。

**读取纪律**：**键集不封死**，读侧把整个文件读进 raw map，取值走键查找 + 容忍缺失——未知键必须原样保留并在写回时保住。新增字段按本表**追加**，不改既有键。

验证：go test ./internal/specrune ./internal/cli（`TestCreateTaskInitialKeys` 与状态谓词断言）。

### 归档写什么 {#archive-writes}

- 归档是整目录搬移到 `archive/<YYYY-MM>/`，不新增任何键；但 task.json 会被写：任务不是 `canceled` 时写 `status=completed`，并仅当 `completedAt` 缺失时补当天。状态判据是「不等于 `canceled`」，不是「属于 planning / in_progress 的白名单」（req:injection-chain#task-state-machine-binding 允许任意字符串作 status，`blocked` 这类自定义态同样是在手工作）；日期判据是缺失才写，不走 `IsUnboundStatus`（该谓词已收窄为仅 `canceled`，用它会把首次完成日期不可变丢掉）。
- `completedAt` 是首次完成日期，归档不得覆盖它（req:task-lifecycle#terminal-state-done-merge）；判据与 `task finish`、`set-status` 共用。
- `canceled` 的任务归档时保持原状态且完成日期保持空——覆盖它等于在归档这个唯一该长期保留「这个任务被放弃了」的时刻把它销毁。
- 归档按 req:task-lifecycle#cancel-contract 核实并清理会话指针。完成后仍保留指针供收尾使用（req:task-lifecycle#terminal-state-done-merge）。

验证：go test ./internal/specrune ./internal/cli（归档状态/日期判据与指针清理断言）。

---

## 任务目录命名与 slug {#task-dir-naming}

形态 `<MM-DD>-<slug>`。slug 一律由用户显式 `--slug` 传入（约定 ASCII `[a-z0-9-]`，req:task-lifecycle#task-create-slug-required）；自带日期前缀会被规范化或拒绝。**落盘键的大小写映射纪律**（完整映射，禁 `strings.ToLower`，见 req:architecture#disk-key-case-mapping）如今只剩平台/会话键与开发者名 slug 两处适用；任务目录 slug 不经过任何程序化映射。开发者工作区目录走开发者名 slug（NFKD 分解 + 保留 Unicode 字母数字 + 同样的完整大小写映射）。

验证：go test ./internal/specrune（任务命名与开发者名 slug 断言）。

---

## 产物文件与清单 {#artifacts-and-manifest}

- 产物名枚举只有 prd / design / implement 三项；`prd.md` 在 create 时必写，另两项可选；`prd.md` 章节骨架固定，唯一权威是 brainstorm 技能的 Artifact rules。
- `implement.jsonl` / `check.jsonl`：装了子代理平台的项目在 create 时建空文件。每行一个 JSON 对象，规范形态是 `{"file": "<路径>", "reason": "<原因>"}`（路径仓库相对），别名是容错不是第二种规范形态；变体行可能带额外键，解析侧保留并如实标注，fork 同理不要丢弃未知键的行。
- **坏行被跳过，但不静默**（不是 JSON 对象、没有 file/path 的行；种子行与空行不算）：读取方把它们带成 skipped 属性、不计入真实条目；校验、compile（写进 warnings，不进 prompt 正文）、list-context、doctor 各自逐行出声，报告形态由 `core/internal/specrune/` 的多个测试与 `core/internal/cli/task_output_slim_test.go` 钉住；看板的解析器按同一套行分类读取：坏行逐行列出原因、种子行单列，两者都不计入条目数（不重放 Go 的解析错误文本，但分类结果与取值一致）。
- 产物正文是 GFM markdown，任务清单是常态（写侧写 `- [ ]` / `- [x]`，读侧必须认识这个语法；新增读取方时把任务清单写进必认语法）。

验证：go test ./internal/specrune ./internal/cli（jsonl 坏行与产物枚举断言）。

---

## 快照（`.specrune/.state/snapshots/`） {#snapshot}

自有命名空间，与上游数据物理隔离；整目录可删并自动重建。

- 文件名与 ID 形态、保留上限、索引格式版本与键集由 `core/internal/specrune/diskformat_test.go` 的 `TestSnapshotDiskKeys`、`TestNewSnapshotIDIsUTCTimestampPrefixed` 与同目录 `snapshot_test.go` 的 `TestSnapshotRetentionMatchesSpec` 钉住。
- 一份快照一个 `<id>.json` 外加轻量索引文件；整个快照目录被 gitignore 排除，路径不写进规范。
- 元数据键：`kind` 取 `subagent` ∨ `session`（旧记录缺失按 subagent 处理）；`hash` 是注入块 sha256。记录键：`block`（注入正文）、`dropped`（被裁候选 + 原因）、`warnings`（缺失即无告警）、`limits`（生效预算，复算用）。
- **交付条目形态**：`entries[].kind` 可选，`navigation` 表示只交付规范路径/主题入口，缺失时按既有正文条目解释；条目 `bytes` 是实际交付字节（不代表文件全文大小或已阅读量）；派发底单 `context.entries[]` 同步该字段，旧 JSON 无需重写。正常未预加载正文不属于 `dropped`，导航入口本身未交付才记遗漏原因；`dropped[].kind` 同样可选，导航遗漏写 `navigation`。
- **`stable` 的两种语义**（同一个键，按 `kind` 分）：`kind=subagent` 表示本次注入块与上一轮同任务同角色逐字节相同；`kind=session` 表示这条记录（变化点）在之后的某一轮被逐字节复现过——会话路径在稳定段未变时不新建记录，只把既有记录就地标为 true，所以同一会话里最新那份通常为 false、更早那份为 true。读侧不能把会话记录当子代理语义直接用。

验证：go test ./internal/specrune（`TestSnapshotDiskKeys`、`TestNewSnapshotIDIsUTCTimestampPrefixed`、`TestSnapshotRetentionMatchesSpec`）。

---

## spec frontmatter 键 {#spec-frontmatter}

规范文件是纯 markdown + 可选 frontmatter。五个键全部可选，缺失时行为与上游一致：`scope`（string）、`globs`（string[]）、`tags`（string[]）、`priority`（int）、`always`（bool）。路径布局同时是包名与层的推导来源，两形态差别见 req:core/disk-format#spec-layout-shapes。

验证：go test ./internal/specrune（frontmatter 解析断言）。

---

## 读取方登记（无闸门） {#readers}

本文件是跨语言契约，每个读取方都要各自对齐；除 CLI 与 fork（Rust 直读），看板是第三个读取方，也是最容易漏掉的那个：

- **读盘面**：规范目录（契约块与引用图）、任务目录与归档（task.json、三份产物、调研、两个 jsonl 清单）、`sessions/<id>.md`。
- **刻意不读**：`.state/` 快照与遗留工作区 journal——读取侧与 CLI 同为单代际，只认 `sessions/`。
- **不是写方**：看板只读，目录句柄记忆存在浏览器本地，不落盘、不回写仓库。
- **没有闸门**：看板是 HTML 资产，资产闸门只扫命令令牌、不校验解析正确性；磁盘格式或资产路径一变，看板静默显示空数据而全套测试仍绿。**纪律：改本文件的键名 / 布局 / 资产路径时，把看板过一遍。**

行为、限制与范围的唯一权威是看板技能文档——本文件不复制它。

验证：go test ./internal/specrune（看板资产文本断言）。

---

## 反例 {#counterexamples}

错：Go 侧把状态词表加一个值就发版——fork 的终态判定会把它当未知态悬挂；先改本文件与 req:task-set-status-pathway#set-status-contract，fork 对齐后再发版。错：读侧假设 task.json 键集固定、遇到未知键丢弃——键集不封死原则下这是数据损失，写回时会把别人加的字段抹掉。

验证：人工审阅（反例说明）。
