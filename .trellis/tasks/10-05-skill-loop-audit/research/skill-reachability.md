# Skill 可达性与引用完整性审计

审计对象：`.agents/skills/` 下 9 个 skill
判定基准：谁点名它 × 点名的表面是「每轮注入」「用户可直接触发」还是「仅被另一 skill 顺带提及」
真值来源：`core/internal/trellis/assets/skills/`（8 个），安装副本 `.agents/skills/`（9 个）

---

## 一、总表

| skill | description 触发词强度 | 点名它的表面（逐个列出） | 可达性判定 | 闭环角色 | 有无死链 |
|---|---|---|---|---|---|
| `specrune-brainstorm` | **最强**：祈使句 + `Phase 1` + 命令锚 `before specrune task start`（SKILL.md:3） | ① `assets/commands/start.md:87`（常驻路由表）② `start.md:68`（Step 5 正文）③ `assets/commands/continue.md:24`（常驻状态机） | ✅ **最强**：唯一被 2 个独立常驻表面 + 1 张路由表三重点名 | **捕获环**（把需求写进 prd/design/implement） | 无 |
| `specrune-session-insight` | **最强**：祈使句 + 中英字面用户话术「上次怎么解的」/「how did we solve X」（SKILL.md:3） | ① `start.md:29`（正文提及，非路由表）② `skills/specrune-brainstorm/SKILL.md:50`（弱：skill 互引）③ `skills/specrune-break-loop/SKILL.md:25`（弱：skill 互引） | ⚠️ **中**：常驻表面只有 1 处且是行文顺带；不在路由表内；另 2 处为 skill 互引（弱触发） | **学到环**（跨会话回忆） | 无 |
| `specrune-before-dev` | 强：祈使句 `Load ... before writing any code` + `Phase 2 step 2.1`（SKILL.md:3） | ① `assets/commands/start.md:88`（常驻路由表） | ✅ **强**：路由表内；`continue.md` 未点名但正文有 step 2.1 | **回灌环**（下一次开发前吃 spec） | 无 |
| `specrune-check` | 强：祈使句 + `Phase 2 step 2.2` + `before committing`（SKILL.md:3） | ① `assets/commands/start.md:89`（常驻路由表） | ✅ **强**：路由表内 | **捕获环**（SKILL.md:59-60 checklist 直接指向 update-spec） | 无 |
| `specrune-break-loop` | 强：祈使句 + 症状触发词 `same bug came back`（SKILL.md:3） | ① `assets/commands/start.md:90`（常驻路由表） | ✅ **强**：路由表内 | **学到环**（复盘）；SKILL.md:51 交棒给 update-spec | 无 |
| `specrune-spec-bootstrap` | 强：祈使句 + 触发场景枚举（SKILL.md:3） | ① `core/internal/trellis/initbootstrap_prd.go:132`（init 时生成进 PRD 正文） | ✅ **中**：仅 init 期一次性点名，非常驻表面 | **落 spec 环**（冷启动铺底） | 无 |
| `specrune-update-spec` | **中（最弱）**：祈使句但**无 step 号、无命令锚**（SKILL.md:3）。step 锚 `Phase 3 step 3.3` 只写在正文 SKILL.md:12，宿主扫不到 | ① `assets/commands/start.md:91`（常驻路由表**最后一行**）② `skills/specrune-check/SKILL.md:60`（弱）③ `skills/specrune-break-loop/SKILL.md:51`（弱）④ `skills/specrune-session-insight/SKILL.md:101,109`（弱） | 🔴 **最弱**：常驻曝光点唯一，且是路由表末行 + 紧邻死链页脚；4 处提及里 4 处是弱触发 | **落 spec 环**（核心产出者） | 🔴 **有**：`start.md:93` 死链（该页脚正是它唯一的常驻曝光点的下一行） |
| `specrune-meta` | 强：祈使句 `Understand and customize ...`（SKILL.md:3） | **全仓 0 处名字点名**（仅 `.trellis/.template-hashes.json:14-18` 管理清单、`assets/embed.go:60` 代码注释、Go 测试、归档任务/需求文档） | 🔴 **仅靠宿主扫 description 自动唤醒**，无常驻表面 | **维护环**（改安装产物本身，非单任务闭环） | 无 |
| `specrune-channel` | 祈使句，但指向**已删除的命令**（SKILL.md:8-17） | **全仓 0 处名字点名**（仅管理清单 `.template-hashes.json:7-12`） | 🔴🔴 **幽灵 skill**：既无常驻表面，**core 资产里根本不存在**，`specrune channel` CLI 已整体删除 | 无（原协作运行时，已废弃） | 🔴🔴 **整体死链**：6 个文件描述一个不存在的 CLI |

---

## 二、逐个展开

### 1. `specrune-brainstorm` — 可达性最强

**description**（`.agents/skills/specrune-brainstorm/SKILL.md:3`）：

> Turn a request into requirements and planning artifacts during Phase 1. Use when a new feature or unclear requirement arrives, when prd.md is missing or stale, before specrune task start, or when the user asks to brainstorm or refine scope.

三重锚点：阶段号（Phase 1）+ 命令（`specrune task start`）+ 症状（`prd.md is missing or stale`）。

**点名位置**（常驻，共 3 处 2 个表面）：

```
core/internal/trellis/assets/commands/start.md:87
| New feature / unclear requirements | `specrune-brainstorm` |

core/internal/trellis/assets/commands/start.md:68
- **Status `planning` + no `prd.md`** → Phase 1. Load the `specrune-brainstorm`

core/internal/trellis/assets/commands/continue.md:24
- `planning` + no `prd.md` → step **1.1** (load `specrune-brainstorm`)
```

`continue.md:24` 是**状态机分支**——会话恢复时按任务状态直接选 skill，不依赖用户记得路由表。这是 9 个 skill 里唯一被状态机点名的。

**闭环角色**：捕获环。输出 `prd.md` / `design.md` / `implement.md`（SKILL.md:83-91），是 before-dev 的输入源。

**死链检查**：`specrune task create`（SKILL.md:35）、`specrune session log --grep`（:49）、`specrune mem search`（:50）、`specrune task add-context` / `list-context`（:98-100）、`--allow-empty-context`（:104）——全部对照 `core/internal/cli/cli.go:81-125` 分发表存在（`task`/`session`/`mem` 均在）。`specrune-research` 子 agent 在 `.opencode/agents/specrune-research.md` 存在。**无死链**。

---

### 2. `specrune-session-insight` — 触发词最强，常驻点名最弱

**description**（`SKILL.md:3`）带中英双语字面话术，是 9 个里最贴用户口语的：

> …Use whenever the user asks "how did we solve X last time", "have we discussed this before", …, "上次怎么解的", "之前讨论过吗", when starting a brainstorm that overlaps prior work…

**点名位置全部 3 处，没有一处在路由表里**：

```
core/internal/trellis/assets/commands/start.md:29
  behind an old decision, `specrune mem` — see the `specrune-session-insight`
                            ↑ 行文顺带，不是路由表条目

.agents/skills/specrune-brainstorm/SKILL.md:50
  (`specrune mem search "<topic>"` — load `specrune-session-insight` to pick

.agents/skills/specrune-break-loop/SKILL.md:25
  "<symptom>"` — load `specrune-session-insight` if you need the reasoning
```

后两条是**skill 互引——弱触发**：只有当 brainstorm 或 break-loop 已经被加载，这行文字才会进入上下文。它无法独立唤醒自己。

**对照**：`.agents/skills/specrune-channel/SKILL.md:14-17` 反过来把用户话术写进了正文（"和 codex/claude 讨论一下"、"channel 卡住了"）——session-insight 走的是 description 路线，channel 走的是正文路线，两者都没进路由表，但 channel 连宿主 description 扫描都指错了对象。

**闭环角色**：学到环。SKILL.md:101 明写「Promote to `.trellis/spec/` via `specrune-update-spec`… this skill ends at the discovery」——自身明确止步于发现，把落盘外包给 update-spec。

**死链检查**：`specrune session log` 全部子命令（SKILL.md:44-49）、`specrune mem search/list/extract/context/projects`（:64-68）——对照 `cli.go:105,107` 存在。`references/cli-quick-reference.md` 存在（core 与安装副本 SHA256 一致）。`RECENT SESSIONS` 块确实由注入链产出。**无死链**。

---

### 3. `specrune-before-dev` — 强

**description**（`SKILL.md:3`）：`Load the task's requirements, specs and conventions before writing any code. Use when about to implement, when starting Phase 2 step 2.1, or whenever code is touched outside a brainstorm.`

**点名位置**：仅 `core/internal/trellis/assets/commands/start.md:88`（路由表）。

**注意**：这是**回灌环**——闭环链的最后一环，也是唯一消费 `.trellis/spec/` 产出物的 skill。它的可达性直接决定 update-spec 的产出有没有读者。

**死链检查**：`specrune task current` / `task show`（:16-17）、`specrune packages` / `specs`（:27-28）——`cli.go:96,98,101` 均存在。`.trellis/spec/<package>/<layer>/index.md` 与 `.trellis/spec/guides/index.md`（:39-40）——`.trellis/spec/` 下确有 `backend/index.md` 与 `guides/index.md`。**无死链**。

---

### 4. `specrune-check` — 强，且是 update-spec 的主要上游

**description**（`SKILL.md:3`）带 `Phase 2 step 2.2`，是与 before-dev 同级的锚点强度。

**点名位置**：`core/internal/trellis/assets/commands/start.md:89`。

**闭环角色**（关键）：`.agents/skills/specrune-check/SKILL.md:57-60` 是**唯一一条由常驻 skill 主动指向 update-spec 的结构性触发**：

```markdown
### Spec sync

- [ ] does `.trellis/spec/` need an update (new pattern, convention, lesson)?
      If this change taught something non-obvious, load `specrune-update-spec`.
```

这是整个闭环里离 update-spec 最近的一次「常驻上下文内触发」——但仍属弱触发：只有 check 被加载后才生效，而 check 本身只由路由表 `:89` 一处点名。

**死链检查**：`git diff --name-only HEAD`、`git status`、`specrune task show`、`specrune packages`——均有效。**无死链**。

---

### 5. `specrune-break-loop` — 强

**description**（`SKILL.md:3`）：`Deep post-mortem of a just-fixed bug so the class of bug stops recurring. Use after fixing a stubborn bug, when the same bug came back…`

**点名位置**：`core/internal/trellis/assets/commands/start.md:90`。

**闭环角色**：学到环的第二入口。`SKILL.md:51` 交棒：

```markdown
- [ ] update the relevant `.trellis/spec/` docs (load `specrune-update-spec`)
```

`SKILL.md:82-84` 进一步强化交棒的紧迫性（"actually edit the spec files, don't leave TODOs in chat"）——**但整段话在 update-spec 唯一常驻曝光点的断裂之外，等于把整条闭环的成败压在一次弱触发上**。

**死链检查**：`specrune session log --grep`（:24）存在。**无死链**。

---

### 6. `specrune-spec-bootstrap` — init 期点名，非常驻

**description**（`SKILL.md:3`）：`Create or refresh .trellis/spec/ guidelines from the real codebase… Use when bootstrapping project specs, reshaping spec boundaries by package and layer, or filling placeholder spec files…`

**点名位置唯一**：`core/internal/trellis/initbootstrap_prd.go:131-136`

```go
b.WriteString("### Step 0: Use the spec-bootstrap skill if available (fastest path)\n\n")
b.WriteString("If a skill named " + bq("specrune-spec-bootstrap") + " is installed in this ")
b.WriteString("environment, invoke it and let it drive the whole population flow end to end — ")
```

这是**代码里唯一的 skill 名字面点名**，但作用域仅限 `specrune init` 生成的那一份 PRD 模板——一次性、非每轮、且带 "if available" 软措辞。它不参与任何常驻路由。

**闭环角色**：落 spec 环的**冷启动**分支——为 before-dev 提供第一批输入。

**死链检查**：`specrune packages` / `specs`（SKILL.md:16-17）存在；`references/repository-analysis.md`、`references/spec-writing.md`（:32-33）两侧副本 SHA256 一致。**无死链**。

---

### 7. `specrune-update-spec` — 🔴 全表最弱，且带死链

**description**（`SKILL.md:3`）：

> Capture a learned contract, convention or gotcha into .trellis/spec/. Use after finishing a task, fixing a bug, or whenever a decision or pattern emerges that future sessions must know.

**关键缺陷**：description **没有 step 号、没有命令锚**。对比 `specrune-check` 写了 `at Phase 2 step 2.2`、`specrune-before-dev` 写了 `when starting Phase 2 step 2.1`——宿主自动唤醒只扫 description，**这两者写在正文里宿主看不见**：

```
.agents/skills/specrune-update-spec/SKILL.md:11-13   ← 正文里有 step 锚，description 里没有
  **Timing**: after completing a task, fixing a bug, or discovering a new
  pattern. Phase 3 step 3.3 is the scheduled checkpoint; don't wait for it if
  the insight is fresh.
```

**点名位置共 5 处，常驻仅 1 处**：

```
core/internal/trellis/assets/commands/start.md:91    ← 常驻路由表最后一行
| Learned something worth capturing | `specrune-update-spec` |

.agents/skills/specrune-check/SKILL.md:60             ← 弱（skill 互引）
.agents/skills/specrune-break-loop/SKILL.md:51       ← 弱（skill 互引）
.agents/skills/specrune-session-insight/SKILL.md:101 ← 弱（skill 互引）
.agents/skills/specrune-session-insight/SKILL.md:109 ← 弱（skill 互引）
```

**死链 🔴**：`core/internal/trellis/assets/commands/start.md:93`

```markdown
Full rules and anti-rationalization table in `.trellis/workflow.md`.
```

验证：`.trellis/workflow.md` 全文搜 `rational` → **0 命中**。该文件 34 个小节标题里没有任何 anti-rationalization 表（`## Phase Index` @:84、`## Phase 1: Plan` @:229、`## Phase 2: Execute` @:303、`## Phase 3: Finish` @:329、`## Customizing the Workflow` @:363 等）。

**这一行的杀伤力在于位置**：它是路由表的**紧邻页脚**。读者刚读完 5 行 skill 路由（含 update-spec），被告知「完整规则和反合理化表在 workflow.md」，点过去找不到——**削弱的是整张路由表的可信度，不只是 update-spec 一个**。

**闭环角色**：落 spec 环的核心产出者。**它断在闭环的收口处**：before-dev（回灌环）等着吃它的产出，而它自己在常驻层只有一个末行路由条目 + 一句死链页脚。

---

### 8. `specrune-meta` — 🔴 全仓 0 处名字点名

**description**（`SKILL.md:3`）祈使句清晰：

> Understand and customize the SpecRune installation inside a user project — .trellis/ structure, workflow.md, task/spec/workspace systems, platform files (.pi/, .opencode/), skills, commands, agents, context injection, and specrune mem. Use when modifying any generated SpecRune file or mechanism.

**点名位置：0 处真实点名**。全仓 grep `specrune-meta` 命中只有：

| 位置 | 性质 |
|---|---|
| `.trellis/.template-hashes.json:14-18` | 管理清单（安装机制自述） |
| `core/internal/trellis/assets/embed.go:60` | Go 代码注释 |
| `core/internal/trellis/assets_install_test.go:322,325,336` | Go 测试 |
| `docs/需求规格.md`、`功能对照表-…Trellis.md`、归档任务 | 人读文档 |

**没有任何 command、agent、workflow、或其他 skill 点名它。** 它的可达性 100% 依赖宿主扫 description 自动唤醒——而它描述的场景（「modifying any generated SpecRune file」）本身就是低频事件，不常驻上下文。

**闭环角色**：维护环——改安装产物本身，不参与单任务闭环。这个定位可以解释它为何没有路由表条目，**但不能解释它为什么连一个"改安装产物时看这里"的提示都没有**。

**死链检查**：4 个 reference 文件两侧副本 SHA256 一致；`references/architecture.md`/`platform-files.md`/`customization.md`/`console.md`（SKILL.md:29-35）全部存在。`.trellis/workflow.md` 的 `## Phase Index`（@:84）、`[workflow-state:*]` 块（@:110,119,135,146,160,169,182）、`#### N.M` 步骤标题（@:231 起）——SKILL.md:41-43 点名的三个解析契约**全部真实存在**。`specrune update`/`uninstall`/`ablate`/`restore` 对照 `cli.go:113,117,119,121` 存在。**无死链**（这是 9 个里引用完整性最好的一个）。

---

### 9. `specrune-channel` — 🔴🔴 幽灵 skill：core 资产里不存在，CLI 已整体删除

**这是本次审计最重的发现，且严重超出「可达性」范畴。**

**9 个 skill 里唯一在 core 资产中缺席的一个**：

```
core/internal/trellis/assets/skills/  →  8 个目录
  specrune-before-dev  specrune-brainstorm  specrune-break-loop  specrune-check
  specrune-meta  specrune-session-insight  specrune-spec-bootstrap  specrune-update-spec

.agents/skills/  →  9 个目录（多出 specrune-channel）
```

而 `.agents/skills/` 里 `specrune-channel` 的 **6 个文件全部无 core 源**：

```
ORPHAN(no core source): specrune-channel/SKILL.md
ORPHAN(no core source): specrune-channel/references/command-reference.md
ORPHAN(no core source): specrune-channel/references/forum.md
ORPHAN(no core source): specrune-channel/references/progress-debugging.md
ORPHAN(no core source): specrune-channel/references/workers.md
ORPHAN(no core source): specrune-channel/references/workflows.md
```

**`specrune channel` 这个 CLI 已经不存在了**。`core/internal/cli/cli.go:81-125` 的完整分发表：

```
help / version / init / context / inject / hook-serve / packages / specs
task / tasks / session / mem / snapshot / update / upgrade / uninstall
ablate / restore / platforms / workflow
```

**没有 `channel`**。全仓 `core/**/*.go`（排除测试）搜 `channel` 只在 `core/internal/mem/mem.go:601,619,634` 命中，且是**无关的**正则 `^opencode-.+\.db$`（OpenCode 自己的 session 库文件名）。

**而 SKILL.md 正文仍在教用户用它**（`specrune channel` 命令引用共 69 处）：

| 文件 | `specrune channel` 引用数 |
|---|---|
| `references/forum.md` | 19 |
| `references/workflows.md` | 18 |
| `references/progress-debugging.md` | 14 |
| `references/workers.md` | 9 |
| `SKILL.md` | 7 |
| `references/command-reference.md` | 2 |

典型死链原文，`.agents/skills/specrune-channel/SKILL.md:8-17`：

> `specrune channel` is the local multi-agent collaboration runtime. Reach for it when agents need to talk through a durable event log…
> Typical user signals: "和 codex/claude 讨论一下", "brainstorm with another agent", "派一个 implement/check agent"…

`:75` 还引用了一个不存在的环境变量与目录约定：

> The channel store lives at `$TRELLIS_CHANNEL_ROOT/<project>/<channel>/`

`:56` 引用了一个不存在的配置键：

> Paths are jailed to the spawn caller's cwd unless the target directory is listed in `channel.trusted_context_dirs`.

验证：`.trellis/config.yaml` 搜 `channel|trusted` → **0 命中**。

**但它仍在被安装机制当作受管文件**（`.trellis/.template-hashes.json:7-12`，6 条 hash 齐全）。

**三重断裂叠加**：

1. **无 core 源** → `assets/embed.go:73-85` 的 `Skills()` 遍历 `assets/skills`，**永远不会分发这个 skill**。它不是「装错了」，是**上游已删除、下游没删干净的残留**。
2. **CLI 已删除** → 6 个文件的 69 处命令引用全部失效。
3. **0 处名字点名** → 唯一的「可达性」是宿主扫 description。而它的 description 第一句就是 `Use SpecRune channel for…`——**宿主一旦匹配到「派一个 agent」「多 agent 协作」这类真实存在的需求，就会加载一份教用户运行不存在命令的文档**。

**闭环角色**：无。`docs/功能对照表-…Trellis.md:163` 记录 `trellis-meta → specrune-meta | ?`，`:158` 记录自定义 skill 能力已划归 `specrune-meta` 的 references——协作运行时这条线随 v0.1.2 废弃，只留了 skill 尸体。

**待查**：`.trellis/.template-hashes.json:7-12` 为何仍保留这 6 条 hash（`core/internal/trellis/manifestprune.go` 里搜 `channel` → 0 命中，没有对应的清理/迁移规则）。这决定了它会在下次 `specrune update` 时被当作「用户改过的受管文件」询问，还是静默留存。

---

## 三、同类断裂清单

### 断裂类型 A：有 skill，但 workflow 层零路由 —— **9/9（全数命中）**

`.trellis/workflow.md` 全文搜 `specrune-` → **0 命中**。唯一与 skill 沾边的是 `:148`：

```
Codex inline mode: specs are loaded through skills, not jsonl manifests. Read
the relevant spec files directly.
```

这句话里的 "skills" 是**泛指读 spec 的方式**（Codex inline 模式），不是任何一个具名 skill。

**每轮注入链同样零 skill 名**。面包屑由 `[workflow-state:*]` 块产出（`workflow.md:110,119,135,146,160,169,182`，共 7 块），全文搜 `Skill routing|skill routing` 在 `core/internal/cli/*.go` 与 `core/internal/trellis/*.go`（排除测试）→ **0 命中**。

**结论：workflow 从不点名任何 skill，9 个 skill 全部缺席于每轮注入面。** 这不是某一个 skill 的问题，是路由层的结构性缺失——`.trellis/workflow.md` 承担着 `specrune-meta/SKILL.md:41-43` 自己宣称的「local workflow source of truth」，却从不提及它管辖的任何 skill。

### 断裂类型 B：不在常驻路由表内 —— **4/9**

`.agents/skills/` 有 9 个，常驻路由表（`core/internal/trellis/assets/commands/start.md:85-91`）只有 5 个：

| skill | 在 start.md 路由表？ | 常驻点名处数 |
|---|---|---|
| `specrune-brainstorm` | ✅ :87 | 3 |
| `specrune-before-dev` | ✅ :88 | 1 |
| `specrune-check` | ✅ :89 | 1 |
| `specrune-break-loop` | ✅ :90 | 1 |
| `specrune-update-spec` | ✅ :91（末行） | 1 |
| `specrune-session-insight` | ❌ | 1（行文顺带 :29）+ 2 弱 |
| `specrune-spec-bootstrap` | ❌ | 0 常驻（仅 init 期 Go 模板） |
| `specrune-meta` | ❌ | **0** |
| `specrune-channel` | ❌ | **0** |

### 断裂类型 C：全仓 0 处名字点名 —— **2/9**

`specrune-meta`、`specrune-channel`。两者都只能靠宿主扫 description 唤醒，而 `specrune-channel` 的 description 还指向已删除的命令。

### 断裂类型 D：常驻曝光点伴随死链 —— **5/5（整张路由表受污染）**

`start.md:93` 的 `anti-rationalization table` 死链是**整张路由表的页脚**，表内 5 个 skill 全部受影响。这是本次审计发现的**唯一一个死链**，却恰好落在 5 个 skill 唯一的常驻曝光面上。

### 对「孤例还是普遍现象」的直接回答

**不是孤例，但断法与已知的 update-spec 个案不同，需分开记账：**

| 判据 | 结论 |
|---|---|
| 「workflow 层缺路由」 | **N = 9/9**。`workflow.md` 零 skill 名，面包屑零 skill 名。这是系统性缺失。 |
| 「某 skill 在 workflow 层完全没有可达性」 | **N = 9/9**。每个 skill 都一样。 |
| 「不在常驻路由表内」 | **N = 4/9**。session-insight / spec-bootstrap / meta / channel。 |
| 「全仓 0 处名字点名」 | **N = 2/9**。meta / channel。 |
| 「description 缺 step 号锚」 | **N = 2/9**。update-spec（无 step 锚，锚点被错放进正文 :12）、session-insight（无 step 锚，但有中英字面话术兜底）、meta / channel / spec-bootstrap 同属此类。 |
| 「幽灵：core 无源 + CLI 已删」 | **N = 1/9**。仅 `specrune-channel`。**这是最严重的一类，且真正确凿。** |

**所以：`specrune-update-spec` 不是孤例，但它也不是普通的同类断裂。** 它真正的独有缺陷是**死链**（`start.md:93`）与**锚点错位**（step 号写在正文 :12 而非 description :3）——这两项在 9 个 skill 里都只此一家。其余 8 个的可达性缺陷是**共享的结构性缺失**：workflow 层整层不参与 skill 路由。

**优先级建议**（供主 session 排序，本报告不修）：

1. 🔴🔴 `specrune-channel` 幽灵 skill（core 无源 + 69 处 CLI 死链 + 6 条遗留 hash）——唯一的「教用户运行不存在命令」，且 `manifestprune.go` 无清理规则
2. 🔴 `specrune-meta` + `specrune-session-insight` + `specrune-spec-bootstrap` 补常驻路由（补齐 4/9 缺口）
3. 🔴 `start.md:93` 死链——污染整张路由表 5/5 可信度
4. 🟠 `.trellis/workflow.md` 增补 skill 路由层（修 9/9 结构性缺失）
5. 🟠 `specrune-update-spec` description 补 step 锚（`:3` vs `:12` 错位）

---

## 四、待查清单（未确认，不与上面混列）

- **`.trellis/.template-hashes.json:7-12` 为何保留 specrune-channel 的 6 条 hash**：`core/internal/trellis/manifestprune.go` 搜 `channel` → 0 命中，无对应迁移/清理规则。需读 `manifestprune.go` 全文确认是遗漏还是有意保留。
- **`start.md` 路由表与 `continue.md` 状态机的覆盖差**：`continue.md:32-34` 覆盖 step 2.1 / 2.2 / 3.3 / 3.4 但**不点名任何 skill**，而 `continue.md:24` 点名了 brainstorm。是有意区分（会话恢复不该自动加载 skill）还是遗漏，需读 `core/internal/cli/workflow.go` 的上下文选择逻辑确认——本次 grep 该文件的 `workflow-state|breadcrumb` → 0 命中，分发逻辑不在此文件。
- **`specrune-session-insight` 的 `RECENT SESSIONS` 注入块由谁产出**：SKILL.md:56 声称自动注入，本次会话上下文确实含该块（`SESSION CONTEXT (STABLE)` 段），但未定位到 `core` 侧产出代码的确切文件:行号。
- **`.pi/agents/specrune-check.md:2` 与 skill `specrune-check` 同名是否造成宿主路由冲突**：`.pi/extensions/specrune/index.ts:1014` 有 `"specrune-check": "check"` 映射（指向 **agent**），而 `start.md:89` 的同名条目指向 **skill**。宿主按名解析时如何消歧，未验证。

---

*本次审计只读，未修改任何 skill / workflow / 资产文件。*