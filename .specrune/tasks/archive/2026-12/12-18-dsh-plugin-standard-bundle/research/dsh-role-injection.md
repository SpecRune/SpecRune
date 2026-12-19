# DSH 0.3 组合包取证：子代理角色正文、技能注册、数据目录、单包多面、CLI 验证

> 只读取证。未修改 DSH 安装、未改动任何 profile、未安装/卸载插件。
> 除「实测」标注的两条命令外，所有结论来自源码与随包文档；**未在运行中的 Desktop 里装包验证**。

## 1. 证据卡

| 项 | 值 |
|---|---|
| status | **VERIFIED**（Q1①②③④⑤、Q2、Q3、Q4①②③、Q5 均有源码证据）；**运行时未验证**（见第 4 节） |
| DSH 版本 | `0.3.0-rc.3`（`@deepseek-ai/dsh/package.json`，Desktop 打包版） |
| 安装根 | `C:\Users\jiasui\AppData\Local\Programs\DeepSeek Harness\resources\app.asar\dsh\node_modules\@deepseek-ai\` |
| git revision | `0ebdee73fdf4e7ae411d39e6f6b9ca5ec0adc372`（`git rev-parse HEAD`；`git status` 因沙箱命名管道不可用，工作区状态未取） |
| 取证对象 | `dsh-subagent`、`dsh-tool-subagent`、`dsh-agent-preset-registry`、`dsh-agent-preset`（文档）、`dsh-system-prompt`、`dsh-agent`、`dsh-skill`、`dsh-skill-filesystem`、`dsh-storage`、`dsh-storage-domain`、`dsh-storage-json`、`dsh-base`、`dsh-app-boot`、`dsh-client-modules`、`dsh-package-manifest`、`dsh-plugin-manager`、`dsh` |
| 实测命令 | ① `ELECTRON_RUN_AS_NODE=1` + `"…\DeepSeek Harness.exe" "…\@deepseek-ai\dsh\lib\bin.js" --version` → 输出 `0.3.0-rc.3`；② `read` 工具可直接读 asar 内路径（原生 `Test-Path` 对同一路径返回 False） |

下文行号均指该版本 asar 内的 `src/*.ts`（`read` 工具可复核）。

---

## 2. 逐条结论

### Q1 continuable 本地 provider 的角色正文如何进子代理首轮

**结论（一句话）**：`continuable: true` 且不实现 `start` 的 provider 由 manager 走 `startLocal`，子代理在 `agents.create()` 的 setup 窗口里执行 `applyChildComposition`：**给了 `agentPreset` 就挂一棵独立的 preset 子树（不是叠加父 composition），没给就 `composeFrom` 加入父的同一 preset revision**。因此「角色正文」只有两条正路：① 给每个角色一个**自包含** preset（要复制整套工具），② 不配 preset、让子代理继承父 composition，然后在 `subagent/start` 里往该 agent 的 ctx 注入 persona section。**推荐 ②**，因为 ① 会在 DSH 升级时随 `standard` preset 漂移，且一个只含 persona 的 preset 会让子代理**丢掉全部文件/shell 工具**。

#### ① manager 如何创建子代理（continuable 无 start）

| 证据 | 内容 |
|---|---|
| `dsh-subagent/src/index.ts:600-619` | `registerProvider`；`:602-604` 既无 `start` 又无 `continuable === true` → 抛 `UNSUPPORTED_CAPABILITY` |
| `dsh-subagent/src/index.ts:287-292` | `if (provider.continuable === true) return manager.startLocal(spec, …)`；否则 `startExternal` |
| `dsh-subagent/src/manager.ts:330-436` | `startLocal` → `startLocalNamed`：`:406` `meta: childSessionMeta(parent, childDepth, spec.agentPreset)`；`:412` `composition: { agentPreset: spec.agentPreset }` |
| `dsh-subagent/src/manager.ts:1019-1045` | `setup(childCtx, child)`：`:1022-1024` 有 preset 时 `await applyChildComposition(...)`；`:1026-1027` 追加 `agent-preset/selected`；`:1038` 无 preset 时在 descriptor/policy 之后 `applyChildComposition` |
| `dsh-subagent/src/child-agent.ts:127-144` | `childSessionMeta(parent, childDepth, selectedPreset)`：`agentPreset = selectedPreset ?? parent.ctx.get('agentPresets')?.composedPreset(parent.ctx)` |

⇒ `spec.agentPreset` **确实被 mount**，且发生在子 Agent 发布之前（`setup` 是 `agents.create` 的入参，见 `manager.ts:1046-1063`）。provider 自身**没有任何字段**能携带 persona：`SubagentProvider` 只有 `name / capabilities / inheritsParentContext / agentRouteDefaults? / continuable? / start?`（`dsh-subagent/src/types.ts:294-331`）。

#### ② preset 是完整替换还是叠加

| 证据 | 内容 |
|---|---|
| `dsh-subagent/src/child-agent.ts:182-198` | `if (composition.agentPreset !== undefined) return presets.mount(childCtx, composition.agentPreset).then(...)`；`else if (parent !== undefined) childCtx.get('agentPresets')?.composeFrom(childCtx, parent.ctx)` —— **二选一** |
| `dsh-agent-preset-registry/src/mount.ts:204-215` | `mountPreset`：`new PresetTree(ctx)` + `prepareProfileEntries(ctx, plugins, ctx.baseUrl)`，`auditRows` 有失败行或 `leakedServices` 非空即抛 → preset 是一棵**独立挂载的子树** |
| `dsh-agent-preset-registry/src/index.ts:308-317` | `join()` 用 `bindScopeParent(key, generation.key)` 把 agent scope 挂到 preset scope 之下 |
| `dsh-agent-preset-registry/src/index.ts:340-354` | `composeFrom` 让子 agent 加入父的**同一 revision**（"A child has no existing binding"） |
| `dsh-tools/src/index.ts:305-322` | 工具可见性 = global layer + scope chain，近者遮蔽远者 |
| `dsh-skill/src/index.ts:576-590` | 技能同理：global 先、chain 后，**近层同名直接覆盖** |

⇒ 语义是「**加入一个 composition**」，不是「在父 composition 上叠一层」。父 preset 的行不是子 agent 的祖先；根（host/global）层仍然可见。所以子代理的工具 = host 平面注册的工具 + 它加入的那棵 preset 子树里的工具。

#### ③ 只含 persona 的 preset 会不会让子代理失去工具

**会。** 出厂 `standard` preset 是一份**完整 composition**，工具全在 preset 里：

`dsh-web-app/presets/standard.patch.yml:10-136` 的 `plugins` 列表包含 `persona`、`agent-instructions`、`time-context`、`tool-bash`/`tool-pwsh`、`tool-fs`、`tool-fs-search`、`tool-jobs`、`tool-schedule`、`skill-filesystem`、`tool-skill`、`command-goal`、`tool-goal`、`plan-mode` 组、`compaction` 组、`delegation` 组（`tool-subagent-control`、`tool-subagent`、`tool-subagent-fork`、`workflow-ptc`、`tool-workflow`）、`tool-ask-user`、`tool-todo`、`tool-web`、`tool-cordis`、`present`、`tool-document`、`tool-plugin-manager`。

`dsh-base/cordis.patch.yml:328-340` 在 host 平面只挂了 `skill`、`skill-filesystem`、`tool-skill`、`upstream-skills`；`agents`/`tools` 等基础服务之外，**文件与 shell 工具都不在 host 平面**。加上 profile 自己的 MCP 行（`~/.dsh/profiles/desktop/cordis.patch.yml` 的 6 条 `@deepseek-ai/dsh-mcp-client`），一个 persona-only preset 的子代理会只剩 MCP 工具 + 技能，**没有 read/write/edit/bash/pwsh/grep/glob**。

#### ④ 还有哪些「子代理创建时」注入正文/技能的官方机制

| 机制 | 证据 | 适用范围 | 评价 |
|---|---|---|---|
| `subagent/start` 事件 + `agent.ctx.systemPrompt.section()` | 事件声明 `dsh-subagent/src/index.ts:161`；`SubagentRunInfo` 含 `provider`（`types.ts:103-117`）；发射点在 `manager.ts:1117-1119`（"Publish after residency and inbox listeners, as the last rollback-protected step"），**早于**首条 prompt 投递（`manager.ts:421-432`） | 只对子代理，按 provider 名区分角色 | 最贴合需求：provider 名就是角色名，时序在首轮之前 |
| `agent/created` 事件 | `dsh-agent/src/runtime-types.ts:291` 声明；`dsh-agent/src/index.ts:632` serial 派发 | 所有 agent（含主 agent），需自己判断 `delegationDepthOf(agent) > 0` / `session.header.parentSession` | 可以，但角色身份要另找（此时 descriptor 可能还没写） |
| `agent.inject()` | `dsh-agent-preset/…/practices.md:18`："logged as `agent/inbox/spliced` at call time and enters the next admitted step" | 任意 agent | 会进会话记录、以 user 消息形态出现；正文更适合 section |
| `label` | `dsh-subagent/src/types.ts:161-162`（`label` 是"Optional short display label persisted with a session-backed child"） | 仅显示 | 不能承载角色正文 |
| 工具行 `persona` / `toolFilter` | `dsh-tool-subagent/src/index.ts:152-157` 直接抛错 | — | 0.3 已删除 |

`systemPrompt.section()` 的可见性按 scope：`dsh-system-prompt/src/index.ts:544-568`（近 scope 胜、同 scope 后者胜）、`:708-716`（global + chain 合并）。注册在 `agent.ctx` 上 → 只影响该 agent。`PERSONA_PREFIX_SECTION = 'deployment:persona-prefix'`（`:249`），`getSectionOrder('DEPLOYMENT_PERSONA_PREFIX')` 可取到官方位置。

#### ⑤ 三个角色的推荐形状

**推荐方案（A）——不配 preset，靠 `subagent/start` 注入（最省事、最不易碎）**

provider（一个类，三个实例；对齐官方 spawn provider 的最小形状，见 `dsh-subagent-spawn-in-process/src/index.ts:34-50`）：

```js
class SpecRuneRoleProvider {
  capabilities = { agentOptions: true, agentPreset: false, outputSchema: true, depthLimit: true }
  inheritsParentContext = false   // 子代理不继承父会话历史（与官方 spawn 一致）
  continuable = true              // 不实现 start：由 manager.startLocal 建子 agent
  constructor(name) { this.name = name }
}
// ctx.inject(['subagents'], s => { for (const r of ROLES) s.subagents.registerProvider(new SpecRuneRoleProvider(`specrune-${r}`)) })
```

工具行（`cordis.patch.yml`，三条，**不要写 `agentPreset`**）：

```yaml
- id: specrune-subagent-implement
  name: "@deepseek-ai/dsh-tool-subagent"
  config:
    provider: specrune-implement
    toolName: specrune_implement
    maxDepth: 1                 # 本地 continuable provider 支持 depthLimit，可真正限深
```

角色正文注入（同一插件内）：

```js
const ROLE_TEXT = { 'specrune-implement': '…', 'specrune-check': '…', 'specrune-research': '…' }
ctx.inject(['agents', 'subagents'], (inner) => {
  inner.effect(() => inner.on('subagent/start', ({ id, provider }) => {
    const text = ROLE_TEXT[provider]
    const agent = text && inner.agents.get(id)
    if (!agent) return
    agent.ctx.effect(() => agent.ctx.systemPrompt.section({
      name: 'specrune:role',
      order: agent.ctx.systemPrompt.getSectionOrder('DEPLOYMENT_PERSONA_PREFIX'),
      text,
    }), 'specrune.role-section')
  }), 'specrune.role-listener')
})
```

- 子代理此时已 `composeFrom(parent)` 加入父的 `standard` preset（`child-agent.ts:196`），工具齐全；`subagent/start` 早于首条 prompt（`manager.ts:1119` vs `:421-432`）。
- 代价：正文不是「deployment persona」，而是一个独立命名 section；对模型而言等价（都在 system prompt 里、按 order 排序）。

**备选方案（B）——每个角色一个自包含 preset**（文档指定的「正统」路径，`tool-subagent` 的报错原文就让人这么做）

```yaml
# 每个角色一份，plugins 必须是完整列表（照抄 standard 的 30+ 行）+ 自己的 persona
- id: preset-specrune-implement
  name: '@deepseek-ai/dsh-agent-preset'
  config:
    id: specrune-implement
    plugins:
      - id: persona
        name: '@deepseek-ai/dsh-persona'
        config: { prefix: '…implement 角色正文…' }
      - id: tool-fs
        name: '@deepseek-ai/dsh-tool-fs'
      # … standard 的其余行，一个都不能少
```

工具行加 `agentPreset: specrune-implement`。要求 provider `capabilities.agentPreset: true` 且 `inheritsParentContext: false`（`dsh-subagent/src/index.ts:659`、`dsh-tool-subagent/src/preset-selection.ts:53-57`，两处同条件拒绝）。

- 代价：3 份 preset × 每次 DSH 升级都要跟 `standard.patch.yml` 对齐；漏一行就静默少一个工具。
- 收益：角色选择可暴露给模型（`allowedAgentPresets` → `agent_preset` 参数，`dsh-tool-subagent/src/index.ts:252-258`）。

**不推荐**：继续用现在的 `prefixPromptWithRole`（把正文拼进首条 user prompt，见 `plugins/dsh/plugin.js:846-857`）。它在 0.3 里还能跑，但角色正文落在用户消息里、每轮都要靠模型自己记住，且与「system prompt 稳定、可缓存」的目标相反。

**迁移注意**：当前 `plugins/dsh/plugin.js:807-870` 用的是 `prepareContinuable` + `compileSeed` + `capabilities.toolFilter/persona`，这些在 0.3 **已不存在**（`SubagentProvider` 只有 `continuable?`/`start?`；`SubagentCapabilities` 只有 4 个布尔位，`dsh-subagent/src/types.ts:140-146`）。`prepareContinuable` 不在了，注册时又提供了 `start`，所以现状会被当成 **external** provider（`index.ts:293-298`），子代理**不能续聊**（`send_message` 不成立）。迁移必须删 `start`/`prepareContinuable`/`compileSeed`，改成 `continuable: true`。

---

### Q2 技能注册

**结论**：`ctx.skills.register()` 收 `SkillRegistration`；单文件技能用 `content` 内联最省事，正文里要引用同目录资源才用 `resourceBase:{kind:'directory',path}`。`source` 是自由字符串、**不参与优先级**（runtime 注册固定 rank 250）。同名冲突**先看层、再看 rank**：宿主插件注册进 global 层，而 `skill-filesystem` 在 `standard` preset 层（更近），所以**用户 `~/.dsh/skills` 里的同名技能会盖掉宿主插件注册的那份**。

| 证据 | 内容 |
|---|---|
| `dsh-skill/src/index.ts:102-108` | `SkillRegistration = Omit<SkillDefinition,'invocation'\|'provider'> & { invocation?: SkillInvocationPolicy; provider?: string }` |
| `dsh-skill/src/index.ts:95-100` | `SkillDefinition` = `SkillSummary` + `content: string` + `metadata?` |
| `dsh-skill/src/index.ts:65-82` | `SkillSummary` = `path?`、`name`、`description`、`whenToUse?`、`invocation`、`source`、`provider`、`resourceBase?` |
| `dsh-skill/src/index.ts:51-54` | `SkillResourceBase` = `{kind:'directory',path,host?}` \| `{kind:'url',url}` \| `{kind:'opaque',description}` |
| `dsh-skill/src/index.ts:460-481` | `register()`：`:470` invocation 缺省 `{modelInvocable:true,userInvocable:true}`；`:471` provider 缺省 `'runtime'`；`:464-467` 同层同名 runtime 先到先得（warn + 空 disposer） |
| `dsh-skill/src/index.ts:25` | 名字必须匹配 `/^[a-z0-9]+(?:-[a-z0-9]+)*$/`；description 必须非空（`:766-770`） |
| `dsh-skill/src/index.ts:29,32` | `RUNTIME_RANK = 250`、`BUNDLED_SKILL_RANK = 600` |
| `dsh-skill/src/index.ts:44` | `SkillSource = 'project-dsh' \| … \| 'custom' \| 'bundled' \| (string & {})`，注释："The value is prompt-visible metadata, not precedence by itself." |
| `dsh-skill/src/index.ts:576-590` | 合并顺序 `[global, ...chainLayers(scope)]`，后写覆盖前写 → **近层同名直接胜出**；`rank` 只在同一层内比较（`:592-607`） |
| `dsh-skill/src/index.ts:185-198` | `renderSkillContent` 输出 `<skill_resources>Base directory for this skill: <path>` 并提示 "Resolve relative paths mentioned by this skill against the base directory" |
| `dsh-skill-filesystem/src/index.ts:59-70` | rank：project-dsh **100**、project-agents **200**、custom **300**、user-dsh **400**、user-agents **500**、bundled **600** |
| `dsh-skill-filesystem/src/discover.ts:184-185` | 项目根：`.dsh/skills`（project-dsh）、`.agents/skills`（project-agents） |
| `dsh-skill-filesystem/src/index.ts:382-387` | 用户根：`$DSH_HOME/skills`（user-dsh）、`$AGENTS_HOME/skills`（user-agents）、bundled 根 |
| `dsh-web-app/presets/standard.patch.yml:37-43` | `skill-filesystem` 挂在 **preset 层**，`customSkillDirs` 指向 `@deepseek-ai/dsh-agent-preset/skills` |
| `dsh-base/cordis.patch.yml:331-332` | `skill-filesystem` 同时也在 host 层挂了一份（无 config） |

**推论（同层 / 跨层两种情形）**：

- 宿主插件 `register()` → global 层、rank 250。`skill-filesystem` 在 preset 层 → **preset 层更近，直接赢**，与 rank 无关。所以用户 `~/.dsh/skills/specrune-goal/SKILL.md`、项目 `.dsh/skills` 或 `.agents/skills` 的同名技能都会盖掉包内注册的那份。
- 若把注册放进 **preset 行**（同一层），则按 rank：project 100/200 仍赢 250；250 赢 custom 300 / user 400/500 / bundled 600。

**实现建议**：

| 选择 | 建议 | 理由 |
|---|---|---|
| `content` vs `resourceBase` | 单文件 → `content` 内联（构建时读 `skills/specrune-goal/SKILL.md`）；正文引用 `references/*.md` 等同目录资源 → `resourceBase: { kind: 'directory', path: <安装目录>/skills/specrune-goal }` | `resourceBase` 只影响渲染出的 base 提示，不改写正文里的相对路径（`:185-198`） |
| `path` 怎么取 | `createRequire(import.meta.url).resolve('specrune-dsh-host/package.json')` → `dirname` → `join(dir,'skills','specrune-goal')`；不要用 `process.cwd()` | 包被 link/打包后位置不同；asar 内也走 Node 解析 |
| `source` | 用 `'bundled'`（语义最准），**不影响优先级** | 只是 prompt 可见元数据（`:44`） |
| 优先级策略 | 想「用户可覆盖」→ 保持 host 注册（现状语义）；想「包内为准」→ 把注册挂成 preset 行 | 见上推论 |

---

### Q3 稳定数据目录

**结论**：DSH 有官方约定位置，就是 storage 栈：`ctx.storageDomain.open(spec)` 把域落到 `$DSH_HOME/storages/<domain>/…`。它天生在包外，**升级/卸载插件不丢**，并且带 schema 校验、原子写、跨进程单开。自建 `$DSH_HOME/specrune/` 也能活，但丢掉这些保证。

| 证据 | 内容 |
|---|---|
| `dsh-base/cordis.patch.yml:189-204` | 注释 "Durable KV storage: the storage hub, the json backend, and the schema-validated domain form over them."；`storage`→`@deepseek-ai/dsh-storage`；`storage-json` 的 `config.root: !!js dshHomePath('storages')`；`storage-domain` 的 `config.backend: json` |
| `dsh-storage-domain/src/index.ts:103` | `async open<S extends DomainSpec>(spec: S): Promise<Domain<S>>` |
| `dsh-storage-domain/src/index.ts:37` | 服务名 `storageDomain`（`Context.storageDomain`）；`:29-32` 同时挂在 `ctx.storage.domain` |
| `dsh-storage-domain/src/index.ts:44` | `export const inject = ['storage']` |
| `dsh-storage-domain/src/index.ts:55-57` | 插件 config：`backend`（默认后端）+ 按域覆盖路由 |
| `dsh-storage-domain/src/index.ts:117` | `const unit = await backend.kv.open(descriptorOf(spec))` |
| `dsh-storage-domain/src/domain.ts:115-137` | `Domain`：`name`、`global`、`table(name)`、`close()` |
| `dsh-storage-domain/src/domain.ts:20-36` | `DomainGlobal.get()/set()`（`set` 落盘成功后才改内存） |
| `dsh-storage-domain/src/domain.ts:43-108` | `KvTable`：`get/entries/keys/size/put/delete/deleteMany/update` |
| `dsh-storage-domain/src/domain.ts:1-11` | 写链语义：先 backend 持久化、再改内存、再 emit `domain/changed`；backend 报 `unknown-state` 会隔离该域 |
| `dsh-storage/src/backend.ts:10` | `UNIT_NAME_RE = /^[a-z][a-z0-9_]*$/`（域名/表名都受此约束） |
| `dsh-storage-json/src/index.ts:29-30` | `root` 是"Directory holding one `<unit>.json` file (or `<unit>/` tree) per unit"，且**没有默认值**（避免 cwd 污染） |
| `dsh-storage-json/src/single-unit.ts:3-4` | `single` 布局：`<root>/<name>.json` |
| `dsh-storage-json/src/per-record-unit.ts:2-4` | `per-record` 布局：`<root>/<name>/<table>/<key>.json` + `global.json` |

**实际落盘**（本机已验证存在）：`~/.dsh/storages/remote_config/`、`~/.dsh/storages/session_projcache/`、`~/.dsh/storages/workspace.json`、`~/.dsh/storages/cua_permissions_<sha>.json`。

**推荐用法**：

```js
import { defineDomain, domainTable } from '@deepseek-ai/dsh-storage-domain'
const spec = defineDomain({
  name: 'specrune_panel',        // 必须匹配 /^[a-z][a-z0-9_]*$/
  version: 1,
  layout: 'per-record',          // 面板状态按 key 分文件，单文件损坏不牵连全局
  global: { schema: z.object({ activeRepo: z.string().nullable() }), initial: { activeRepo: null } },
  tables: { ui: domainTable(z.object({ value: z.unknown() })) },
})
const domain = await ctx.storageDomain.open(spec)   // → $DSH_HOME/storages/specrune_panel/…
ctx.effect(() => () => domain.close(), 'specrune.store')
```

**取舍**：

| | storage domain | 自建 `$DSH_HOME/specrune/` |
|---|---|---|
| 位置 | `$DSH_HOME/storages/<domain>`（包外，升级/卸载不丢） | 自定（同样在包外） |
| 校验 | zod schema，坏记录可 `backup-and-skip`（`dsh-storage-domain/src/spec.ts:58-63`） | 自己做 |
| 写入 | 原子写 + fsync + 单写链（`dsh-storage-json/src/atomic.ts:1-10`） | 自己做 |
| 并发 | 同域单开（`already-open`），跨进程由 backend 保证 | 自己做文件锁 |
| 风险 | 依赖 `storageDomain` 服务存在（base bundle 有；非 Desktop 宿主未必） | 无依赖 |
| 建议 | **主选**；用 `ctx.inject(['storageDomain'], …)` 可选注入，服务缺失时降级到自建目录 | 仅作 fallback |

面板要持久化的 `active-repo`、`ui-state.json` 建议拆成 `global`（activeRepo）+ `table('ui')`（每 key 一个文件），而不是整份 JSON 一次覆盖写。

---

### Q4 单包同时是 bundle + host 插件 + client + 子路径 host 插件

**结论**：合法。一个包可以同时声明 `dsh.bundle.patch`、根 `main`/`exports["."]`、`dsh.client`、`exports["./client"]`，再导出 `./panel` 子路径。但 **client 半边只能挂在「裸包名」那一行**：子路径行（`specrune-dsh-host/panel`）在 client-modules 里被明确判定为「不是 client row」。

#### ① 子路径 loader 行是否被接受；locale/icon 怎么解析

| 证据 | 内容 |
|---|---|
| `dsh-app-boot/src/package-meta.ts:158-168` | 文档原文："Only a package-root specifier reads its exported package.json… **A subpath specifier never reads package.json; its icon comes only from `<specifier>/icon`.**" |
| `dsh-app-boot/src/package-meta.ts:175-199` | `readPluginMeta(specifier, parentURL)`：`:179` 解析 `${specifier}/locale/en.json`；`:181` `manifestPath` 仅当 `packageName === specifier`；`:191` icon 走 `iconOf` |
| `dsh-app-boot/src/package-meta.ts:124-145` | `dictionariesOf`：遍历英文 locale 所在目录的 `*.json`，每个语言文件按 `${specifier}/locale/<lang>.json` 解析，且必须与 `en.json` 同目录 |
| `dsh-app-boot/src/package-meta.ts:22-55` | icon：manifest 的 `icon` 必须包内相对路径；否则取导出资源 `${specifier}/icon`；SVG/PNG/JPEG/WebP，≤256 KiB |
| `dsh-agent-preset/skills/dsh-doc/references/host-plugin.md:54` | "A subpath plugin such as `my-plugins/search` is not a package and never reads a `package.json`; it exports `./search/locale/*.json` and `./search/icon` instead." |

⇒ 行 `name: "specrune-dsh-host/panel"` 被接受；它的元数据解析为 `specrune-dsh-host/panel/locale/*.json` 与 `specrune-dsh-host/panel/icon`。`package.json` 需要：

```json
"exports": {
  ".": "./plugin.js",
  "./client": "./panel/lib/client.js",
  "./panel": "./panel/lib/index.js",
  "./panel/locale/*.json": "./panel/locale/*.json",
  "./panel/icon": "./panel/icon.svg",
  "./locale/*.json": "./locale/*.json",
  "./icon": "./icon.svg",
  "./package.json": "./package.json"
}
```

注意：子路径行**没有** `package.json` 兜底，`meta.title` 缺失时标题回退成完整 specifier（`package-meta.ts:183` 的 `specifier` 实参），所以 `panel/locale/en.json` 必须写 `meta.title`/`meta.description`。

#### ② 一个包同时声明四种角色是否合法；client 行是否必须对应根包名

| 证据 | 内容 |
|---|---|
| `dsh-package-manifest/src/types.ts:31` | "Public author fields under `package.json.dsh`; **a package may declare several roles**." |
| `dsh-package-manifest/src/types.ts:32-41` | `DshManifest { manifestVersion?; bundle?; profile?; client? }` |
| `dsh-client-modules/src/index.ts:930-936` | `resolveMeta`：`locatePkgJson` 失败时注释 "…**subpath entries (…/gateway) land here — not a client row**." |
| `dsh-client-modules/src/index.ts:970-974` | `expectedPackageName = pathLike ? undefined : exactPackageSpecifier(loaderName)`；为 undefined 直接 `return undefined` |
| `dsh-client-modules/src/client/manifest.ts:260-272` | `exactPackageSpecifier`：**子路径返回 undefined**（"or undefined for a subpath, a path, or any scheme-qualified specifier"） |
| `dsh-client-modules/src/index.ts:944-948` | `decl.platform !== 'web'` → 不算 client；声明了 `dsh.client` 但缺 `exports["./client"]` → 抛 `client-modules: <pkg> declares dsh.client but exports no "./client" bundle` |
| `dsh-client-modules/src/client/manifest.ts:274-285` | `<id>/client` 与裸包名归一到同一 graph row（`stripClientSuffix`） |

⇒ 结论：**client 半边只能由裸包名行承载**；`specrune-dsh-host/panel` 行只提供 host 插件与 locale/icon，不会产生第二个 client bundle。`dsh.client` 必须与 `exports["./client"]` 成对出现。

#### ③ `dsh.manifestVersion`

| 证据 | 内容 |
|---|---|
| `dsh-package-manifest/src/types.ts:33-34` | `/** Manifest format version, independent of the npm package and Session format versions. */ manifestVersion?: 1` |
| `dsh-package-manifest/README.md:50-54` | "The following metadata fields are optional."；`dsh.manifestVersion` = "Manifest format identifier; the declared format is `1`" |
| `dsh-package-manifest/README.md:95` | "**Compatibility is declarative.** Current installers and loaders do not enforce `dsh.manifestVersion` or `engines.dsh`" |

⇒ 可选字段，唯一允许值 `1`，**不写也行、写了也没人校验**。要写就写 `"manifestVersion": 1`，与 `engines.dsh: "^0.3.0-rc.3"` 一起当作文档性声明。

#### ④ 建议的最终包形状

```jsonc
{
  "name": "specrune-dsh-host",
  "type": "module",
  "main": "plugin.js",
  "exports": { ".": "./plugin.js", "./client": "./panel/lib/client.js", "./panel": "./panel/lib/index.js", "./panel/locale/*.json": "./panel/locale/*.json", "./panel/icon": "./panel/icon.svg", "./locale/*.json": "./locale/*.json", "./icon": "./icon.svg", "./package.json": "./package.json" },
  "dsh": { "manifestVersion": 1, "bundle": { "patch": "./cordis.patch.yml" }, "client": { "platform": "web" } }
}
```

`cordis.patch.yml` 里 **5 条**：根包行（承载 host + client）、三个 `@deepseek-ai/dsh-tool-subagent` 行、一条 `specrune-dsh-host/panel` 子路径行。

---

### Q5 干净 profile 验证

**结论**：能。Desktop 的 `dsh` 不在 PATH，但 `DSH_INSTALL_DIR/lib/bin.js` 就是 CLI 入口，用 `ELECTRON_RUN_AS_NODE=1` 跑 `DeepSeek Harness.exe` 即可（**实测 `--version` 输出 `0.3.0-rc.3`**）。`dsh plugin --profile <name> …` 把参数转给 pnpm，profile 首次使用时初始化；`desktop` 这个 profile 名被保留给 Electron，**必须用别的名字**。

| 证据 | 内容 |
|---|---|
| `dsh/package.json` | `"bin": { "dsh": "lib/bin.js" }`，version `0.3.0-rc.3` |
| `dsh/src/bin.ts:26-29` | `runCli` → `parseDshArgs(process.argv.slice(2), version, manageDesktopProfile)` |
| `dsh/src/bin.ts:53-57` | plugin 模式 → `runPlugin(invocation.profile, invocation.args, options.packageManager)` |
| `dsh/src/bin.ts:79-81` | `if (import.meta.main) { await runCli() }` |
| `dsh/src/args.ts:93-97` | `rejectElectronProfile`：`profile "desktop" is managed exclusively by the Electron application` |
| `dsh/src/args.ts:13-14` | "`dsh <name>` abbreviates `dsh --profile <name>`; `plugin` manages a profile's plugin dependencies by forwarding to pnpm." |
| `dsh/src/args.ts:197-213` | `plugin` 子命令：`--profile` 必填（"initialized on first use"），其余参数原样转发 pnpm |
| `dsh/src/plugin.ts:71-107` | `runPlugin` → `runPluginCommand(context, args, options)`；`:99` exit 127 时提示 "pnpm was not found; install pnpm and make it available on PATH." |
| `dsh/src/plugin.ts:44-48` | 非 desktop profile 首次使用时 `initProfile(dir, PROFILE_TEMPLATES[profile]?.bundles ?? DEFAULT_PROFILE_BUNDLES)` |
| `dsh-plugin-manager/src/install-spec.ts:16-20,70-93` | 支持的 spec 形态：registry `name@range`、**绝对路径目录**、绝对路径 `.tgz`/`.tar.gz`、git（含 `github:` 简写）；相对路径被拒 |

**可复制命令**（PowerShell；只读验证用前两条，后两条会真的建 profile，按需再跑）：

```powershell
$env:DSH_NODE_EXECUTABLE = 'C:\Users\jiasui\AppData\Local\Programs\DeepSeek Harness\DeepSeek Harness.exe'
$env:DSH_INSTALL_DIR     = 'C:\Users\jiasui\AppData\Local\Programs\DeepSeek Harness\resources\app.asar\dsh\node_modules\@deepseek-ai\dsh'
$env:ELECTRON_RUN_AS_NODE = '1'

# 1) 入口可用性（实测通过）
& $env:DSH_NODE_EXECUTABLE "$env:DSH_INSTALL_DIR\lib\bin.js" --version

# 2) 看某个 profile 组合后的树（不启动、不写 profile）
& $env:DSH_NODE_EXECUTABLE "$env:DSH_INSTALL_DIR\lib\bin.js" --profile specrune-test --dump-config

# 3) 建干净 profile 并装本地目录包（会初始化 profile、跑 pnpm）
& $env:DSH_NODE_EXECUTABLE "$env:DSH_INSTALL_DIR\lib\bin.js" plugin --profile specrune-test add "C:\Users\jiasui\Documents\Repos\SpecRune\plugins\dsh"

# 4) 装打包好的 tgz
& $env:DSH_NODE_EXECUTABLE "$env:DSH_INSTALL_DIR\lib\bin.js" plugin --profile specrune-test add "C:\path\to\specrune-dsh-host-0.3.0.tgz"

# 5) 卸载
& $env:DSH_NODE_EXECUTABLE "$env:DSH_INSTALL_DIR\lib\bin.js" plugin --profile specrune-test remove specrune-dsh-host
```

补充：

- `plugin_manager` 的 `install_bundle` 目标形态同样是「绝对目录 / 绝对 tgz / registry / git」（`install-spec.ts` 是它和 CLI 共用的解析器）。Desktop 内推荐走 `plugin_manager`，不需要 PATH 上有 pnpm。
- 干净 profile 起来后建议验三件事：`--dump-config` 里出现 5 条行；子代理首轮 system prompt 含角色 section；`panel/locale/zh.json` 的标题出现在插件列表。
- 若 `plugin add` 报 127，装 pnpm 或改用 `plugin_manager`。

---

## 3. 未解问题 / 只能跑起来才能定的

| # | 问题 | 现状 | 建议验证 |
|---|---|---|---|
| 1 | `subagent/start` 里注册的 section 是否**确实进入首轮请求**（事件在 `manager.ts:1119`，首条 prompt 在 `:421-432`，顺序上成立，但没跑过） | INCONCLUSIVE（时序证据强） | 装包后派一个 implement 子代理，读其 session 首条 `system/message` 的 sections，找 `specrune:role` |
| 2 | persona-only preset 是否真的「零工具」（由 preset 组成 + tools 合并规则推出，未运行） | INCONCLUSIVE | 建一个只含 persona 的 preset，`--dump-config` 看子代理工具的 `tools` 列表 |
| 3 | 子路径 host 行 + 根 client 行在同一包里，Desktop 是否正常加载（HMR、图标、locale） | INCONCLUSIVE | 装包后看插件列表图标/标题，再看浏览器 console 有无 `client-modules:` 报错 |
| 4 | 用户 `~/.dsh/skills` 同名技能确实盖掉包内注册（层规则推出，未运行） | INCONCLUSIVE | 放一份同名 SKILL.md，`skill` 工具加载后看 `provider` 字段 |
| 5 | `ctx.storageDomain` 在目标宿主一定可用（base bundle 有，但非 Desktop 宿主可能没有 storage-domain） | 部分（本机有） | 用 `ctx.inject(['storageDomain'], …)` 并在缺失时降级；在目标宿主上打印 `ctx.get('storageDomain')` |
| 6 | 迁移后 `send_message` 对三个角色是否可用（依赖 `continuable: true` 生效） | 未验证 | 派子代理后调 `send_message`，看是否被接收 |

## 4. 与当前实现的差异（迁移清单）

| 现状（`plugins/dsh`） | 0.3 事实 | 处置 |
|---|---|---|
| `plugin.js:863` `prepareContinuable` | 该字段已不存在（`types.ts:294-331`） | 删；改 `continuable: true` |
| `plugin.js:846` `start()` + `loadSubagentDriver()` | 有 `start` 就不是本地 provider（`index.ts:293-298`） | 删 `start`，让 manager 建子 agent |
| `plugin.js:817-823` `capabilities.toolFilter/persona` | `SubagentCapabilities` 只有 4 位（`types.ts:140-146`） | 删多余字段；本地 provider 四位都可 `true` |
| `plugin.js:855` `prefixPromptWithRole` | 仍能跑，但正文进 user 消息 | 换成 `subagent/start` + `agent.ctx.systemPrompt.section` |
| `cordis.patch.yml:35-37` `name: "specrune-panel"`（独立包） | 子路径行可用（Q4①） | 改 `name: "specrune-dsh-host/panel"`，补 exports |
| `cordis.patch.yml:22` `maxDepth: provider-managed` | 本地 provider 支持 `depthLimit`（`dsh-subagent-spawn-in-process/src/index.ts:35-40`） | 改 `maxDepth: 1`，让递归预算真正生效 |
| `package.json` 无 `exports` | 根行/子路径行都要 Node 解析（Q4） | 补 `exports`，保留 `main` 兼容 |
