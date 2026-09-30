# pi subagent 扩展生态调研

取证日期：2026-09-30。pi 宿主版本：`@earendil-works/pi-coding-agent` 0.99.1（npm latest，registry modified 2026-09-29T18:23Z，与本地安装一致）。

## 结论摘要

- pi subagent 生态**高度碎片化**：npm 上能搜到 25+ 个 subagent/agent 委派类扩展，没有一个统一的接缝标准。
- 事实上的共同点只有两个：**agent 用 `.pi/agents/*.md`（项目）+ `~/.pi/agent/agents/*.md`（用户）+ YAML frontmatter 定义**（源头是 pi 官方 example），以及**后台子代理完成后向父会话注入一条通知消息**。
- 除这两点外，工具名、参数、事件、服务接缝、状态枚举全部各搞一套。三大家族之间连 fork 血缘都不同源（详见下文谱系）。
- 社区已有零星的「统一」尝试（共享模型选择策略、NDJSON 引擎协议、SQLite 状态库），但都没有形成跨包事实标准。

## 包清单与热度

周下载量区间 2026-09-22 ~ 2026-09-28（来源：api.npmjs.org/downloads/point/last-week，取证 2026-09-30）。

### 第一梯队（周下载 > 5k）

| 包 | 周下载 | 最新版 | 最近发布 | GitHub 星 | Open issues | 仓库 |
|---|---:|---|---|---:|---:|---|
| `pi-subagents`（nicobailon） | 185,674 | 0.73.1 | 2026-09-27 | 3,789 | 7 | github.com/nicobailon/pi-subagents |
| `@henryqw/pi-subagent` | 17,925 | 24.0.1 | 2026-09-29 | — | — | github.com/HenryQW/pi-harness |
| `@tintinweb/pi-subagents` | 7,859 | 0.19.0 | 2026-08-27 | 1,231 | 126 | github.com/tintinweb/pi-subagents |

### 第二梯队（周下载 500 ~ 5k）

| 包 | 周下载 | 最新版 | 最近发布 | GitHub 星 | Open issues | 仓库 |
|---|---:|---|---|---:|---:|---|
| `@gotgenes/pi-subagents` | 2,757 | 21.8.1 | 2026-09-30 | 236（monorepo） | 113（monorepo） | github.com/gotgenes/pi-packages（packages/pi-subagents） |
| `@bacnh85/pi-subagent` | 908 | 0.23.2 | 2026-09-30 | — | — | github.com/bacnh85/pi-extensions |
| `@cr1ms0n/pi-subagent` | 831 | 0.11.5 | 2026-09-29 | — | — | github.com/awoaCrim/pi-smart-subagents |
| `@d3ara1n/pi-subagent` | 762 | 3.6.5 | 2026-09-30 | — | — | github.com/d3ara1n/pi-extensions |
| `@mdgchamomile/pi-subagent` | 688 | 0.6.1 | 2026-09-28 | — | — | github.com/MDGChamomile/pi-subagent |
| `@zhushanwen/pi-subagent-workflow` | 593 | 9.0.0 | 2026-09-29 | — | — | npm（monorepo 内） |
| `pi-subagents-lite`（AlexParamonov） | 545 | 1.15.0 | 2026-09-24 | 59 | 0 | github.com/AlexParamonov/pi-subagents-lite |

### 第三梯队（周下载 < 500，共 15+ 个，列出代表性包）

| 包 | 周下载 | 一句话定位 |
|---|---:|---|
| `@bytetrue/pi-subagent` | 326 | 轻量 runner + TUI 进度卡 |
| `@jmcombs/pi-relay` | 294 | 把 pi subagent 角色中继到外部 agent（headless Claude 等） |
| `pi-dynamic-workflow` | 224 | LLM 现场写 JS 编排脚本做扇出 |
| `@mjakl/pi-subagent` | 221 | 经典委派 + 命名会话 |
| `@mystilleef/pi-subagent` | 208 | SPAE 框架子代理 |
| `@pi-kaush/pi-simple-subagents` | 179 | 极简隔离子进程委派 |
| `@agwab/pi-subagent` | 129 | 最小 runtime |
| `@everyx/pi-subagent` | 53 | spawn/stop/send 三原语 + 消息传递树 |
| `@eggmasonvalue/pi-subagent` | 47 | 单次同步调用原语 |
| `@0xbb2b/pi-subagent-cluster` | 42 | 任务图 → 隔离子进程（中文社区） |
| `pi-subagent-monitor` | 30 | 读 SQLite 历史库的监视面板 |
| `@arcanemachine/pi-subagent` | 27 | 经 RPC 派生子代理 |
| `pi-subagent-model-selection` | — | 共享「小模型选择策略」库（统一尝试） |
| `@zhushanwen/pi-subagent-cli` | — | subagent 引擎独立 CLI（engine-protocol v1，统一尝试） |
| `pi-subagent-model-selection` 之外的胶水 | — | `@each1024/pi-jev-route`、`tps-gentle-pi`、`@sakiko233/pi-agent-runtime` 等 |

搜索来源：`https://registry.npmjs.org/-/v1/search?text=pi%20subagent`（size=25，取证 2026-09-30）。

## 谱系与阵营

**有证据的事实：**

1. **tintinweb → gotgenes 硬分叉**。`@gotgenes/pi-subagents` 自述「Originally forked from tintinweb/pi-subagents … now an independently maintained hard fork」，并有逐特性对比文档（docs/comparison-with-upstream.md）。分叉点之一是上游当时的 peer 依赖问题（该问题上游后来也修了）；fork 把上游的事件 RPC 换成了类型化服务。
2. **nicobailon 独立起源**。`pi-subagents` 仓库 2026-01-07 创建（tintinweb 2026-03-05、gotgenes monorepo 2026-05-15），代码结构与另两家完全不同，README/文档互不引用，是独立实现。
3. **pi-subagents-lite 独立起源**。2026-05-26 首发，自述「Schema-first, minimal token overhead」，与 tintinweb/gotgenes 无血缘声明。
4. **中文社区集群**：`@zhushanwen/*`、`@d3ara1n/*`、`@0xbb2b/*` 等用中文写 README，彼此引用（如 zhushanwen-workflow 依赖 `@zhushanwen/subagent-core` 的 agents 资产），形成一个小生态。
5. **pi 官方只提供 example 不提供内建**。pi 仓库 `packages/coding-agent/examples/extensions/subagent/` 是官方子代理示例（spawn 独立 pi 子进程 + `.pi/agents/*.md`），文档零处提及内建 subagent（详见 pi-native-subagents.md）。

**推测：**

- 周下载 18.5 万的 nicobailon 版远超其余总和，已是一半用户的事实默认；但它 API 面最大、哲学是「全家桶」，其他包作者没有向它收拢的迹象。
- gotgenes 自我定位是「让其他扩展构建其上的最小核心 + 类型化服务」，是三家里**唯一把跨扩展服务当头等卖点**的——这正是 SpecRune 当前依赖它的原因。
- 三家「互相不兼容」的直接原因：都抢占模型工具面（工具名/参数不同则 prompt 不可移植）、都各自实现状态机与完成通知、且都未实现彼此的接缝。tintinweb↔gotgenes 的对比文档原话：「The spawn tool is named `subagent` here versus `Agent` upstream, so prompts and docs that hard-code the tool name are not drop-in portable between the two.」

## 社区统一接缝的动向

**有证据的事实：**

1. **gotgenes 对比文档**（github.com/gotgenes/pi-packages/blob/main/packages/pi-subagents/docs/comparison-with-upstream.md）：唯一成文的跨包兼容性对照，帮助用户「二选一」，但不提供互操作。
2. **tintinweb 与 nicobailon 都有名为 `subagents:rpc:*` 的事件 RPC**，但通道集合与协议不同（tintinweb：`subagents:rpc:ping/spawn/stop/consume` 4 通道、无版本号；nicobailon：`subagents:rpc:v1:request/reply:<id>` 版本化信封 + 能力广告）。通道名形似是巧合性趋同，不是互操作。
3. **`pi-subagent-model-selection`**（github.com/default-anton/pi-subagent-model-selection）：把「给子代理挑小模型」的策略抽成共享库，自述「Shared deterministic model-selection policy for pi subagent extensions」——第一个跨包共享件，但只覆盖模型选择。
4. **`@zhushanwen/pi-subagent-cli` / `subagent-engine-protocolization`**：自述「W7 of subagent-engine-protocolization: speaks engine-protocol v1 over NDJSON stdio」——把子代理引擎做成跨进程 NDJSON 协议，是社区里最像「标准」的尝试，但目前只有 zhushanwen 自家包消费。
5. **`pi-subagent-monitor`**：定义了一个事实交换格式——`~/.local/share/pi/subagents/custom-db.sqlite`（表 `subagent_tasks`/`subagent_events`），自述「any compatible generator writes」均可被监视。这是**文件级**的统一尝试，与进程内接缝正交。
6. pi 官方仓库（earendil-works/pi）有 348 个提及 subagent 的 issue，包括宿主侧可靠性修复（#8250「make subagent progress and failures reliable」）与官方 example 的缺陷修复（#9436、#9872），但**未见宿主收编 subagent 为内建或颁布接缝标准的 issue/讨论**（取证方式：GitHub issue search，2026-09-30）。

**推测：**

- 短期内不会出现官方标准。宿主把 subagent 留给生态，生态头部（nicobailon）用全家桶吸走用户，其余包靠差异化共存；SpecRune 这类「构建在 subagent 之上的扩展」必须自己做适配层。
- 「文件约定」（agent markdown、SQLite 状态、session JSONL）比「进程内符号」更容易成为统一层，因为它们跨进程、跨实现、无模块解析问题。
