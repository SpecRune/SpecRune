# 命名核查记录

> 从 [engineering.md](./engineering.md) 拆出的**纯搬运**（该文件触达注入预算上限），判据与语义一字未改；上游缺陷修复、风险未决项、Go 工程约束与迁移见 req:engineering#go-engineering-constraints。

## 命名核查记录（2026-09-23 实测） {#naming-review}

### 最终命名：SpecRune（已确认） {#final-name-specrune}

| 平台 | 状态 |
|---|---|
| Go module | Go 不经过中心化包注册表（`go get` 直接从 VCS 取，proxy 只做缓存），**不存在包名抢注问题**；`specrune` 作为 module 路径无冲突 |
| npm | `specrune` **空闲** |
| crates.io | `specrune` **空闲**（本项目已不走 Rust，此项仅作旁证） |
| GitHub | 检索命中 2 个无关仓库，最高 1★，无同域项目 |

**结论：采用 `SpecRune`。** 需同步的命名：本文档标题、Go module 路径与可执行文件名 `specrune`、仓库内运行时目录 `.specrune/.state/`、npm 扩展包名。（历史上曾同时有第二个可执行文件 `specrune-daemon`，**曾**合并进 `specrune daemon run`；2026-09-27 守护进程删除后该子命令组一并消失，只余 `hook-serve` 这一个子命令形态的常驻进程入口，见 req:architecture#daemon-process-retired「单二进制」与 req:architecture#injection-bridge-process-shape。**用户级目录 `SpecRune/` 随守护进程删除而不再有写入方**——它是套接字 / pid / 令牌 / 日志的落点，见 req:engineering#runtime-directory-retired 墓碑。）

### 曾用名 SpecForge 的占用情况（保留备查） {#specforge-name-occupancy}

> 保留本节是为了留下「为何改名」的事实依据，同时记录一条可复用的经验：**在 AI 编程工具赛道，`Spec*` 前缀的好名字基本已被耗尽**。

| 平台 | 状态 |
|---|---|
| crates.io | `specforge` **空闲** —— 若走 Rust 路线本可直接发布 |
| npm | `specforge` **已被占用**（hardware 规范类 CLI，ISC，1.0.1）；`@specforge/cli`、`@specforge/canary-cli`、`@avantmedia/specforge`、`@angelkurten/specforge` 同被占用 |
| GitHub | 组织名 `SpecForge` **已于 2016-02-25 被注册**，仓库只能置于个人账号下 |

### SpecForge 的同领域撞名（改名原因） {#specforge-collision}

GitHub 检索 `specforge` 命中 **354** 个仓库，其中至少 7 个与「AI / 规范驱动开发」直接同域：

| 项目 | 星数 | 说明 |
|---|---|---|
| MingYuePop/SpecForge | 268 | 文档驱动的 AI 开发工作流，**中文**，13 个 Skill 引导需求澄清到编码实现 |
| GodModeAI2025/specforge-ai-skill | 33 | 需求工程治理（KRITIS / NIS） |
| marcmallet/specforge | 9 | Claude Code plugin，spec-driven feature development |
| NAMEWTA/specforge | 8 | artifact gating 类规范工作流 |
| angelkurten/specforge-framework | 8 | 严格规范（PRD / ADR）写作框架 |
| cadic/specforge | 7 | AI 辅助软件开发的结构化方法论 |
| npm `@avantmedia/specforge` | — | OpenSpec 工作区浏览器，**仍在活跃发布**（2026-09-22 更新，latest 0.25.0） |

> 另有 `sgl-project/SpecForge`（1,189★），但属推测解码模型训练，与本案不同领域。

**结论**：该名在 AI 规范驱动赛道已被通用化，**无法独占**。作为内部代号使用没有法律或技术障碍，但对外发布或做检索优化时会持续「搜不到自己」——尤其撞名最重的那个项目也是中文的 AI 开发工作流，与本项目「中文优先」的定位高度重叠。故弃用。

### 其余备选（同日实测） {#other-candidates}

| 备选 | 含义 | crates.io | npm | GitHub 撞名 |
|---|---|---|---|---|
| SpecAnvil | 铁砧，延续锻造隐喻 | 空闲 | 空闲 | 0 |
| SpecKeel | 龙骨，支撑与约束 | 空闲 | 空闲 | 0 |
| SpecVault | 规范库 | 空闲 | 空闲 | 10 个，最高 1★ |
| SpecMill | 规范锻造厂 | 空闲 | 空闲 | 4 个，最高 1★ |

> 已排除的常见候选：`anvil` / `kiln` / `cairn` / `runestone` / `whetstone` / `lodestar` / `quench` / `runeforge` 在三大平台均被大量占用；`specsmith` / `specloom` / `specweave` / `ruleforge` 的 npm 包名已被占用。
