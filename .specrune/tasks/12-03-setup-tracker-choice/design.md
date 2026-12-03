# 设计：setup 阶段的选择如何落地

## 目标与边界

同一件事（任务正文放本地 md 还是放远端 issue）要在三种入口都问得出来、落得下去：

| 入口 | 谁在问 | 落盘手段 |
|---|---|---|
| 人跑 `specrune init` | CLI 的 `resolveTrackerInit` 交互菜单 | `--tracker*` 旗标 / 菜单答案 |
| 人跑 `specrune-pi install`（含 agent 代跑） | 没有中间人：安装器自动 init | 安装器透传的 `--tracker*` 旗标 |
| 人在宿主里喊 setup 技能 | 技能正文的状态机（agent 提问） | `specrune task tracker init --no-probe` |

三者的分工定死一条：**只有一个实现写 `external_tracker` 段**——`internal/specrune`
的 `SetExternalTracker` / `SetTrackerMode`。技能是纯文字，安装器只拼参数，都不许手写 YAML。

## 决策一：setup 不探测连通性，`task tracker init` 补 `--no-probe`

- **选择**：`task tracker init` 新增 `--no-probe`，写入配置后跳过 `p.Probe(ctx)`；
  setup 技能与安装器透传路径都走 `--no-probe`。不带该旗标时行为一字不变（写段 + 探测，
  探测失败即报错）。
- **原因**：现状写段之后必探测，token 缺失时连段都写不进去（`trackerPlatform` 在
  `os.Getenv` 为空时直接报错返回，`SetExternalTracker` 根本没执行）。token 是机器级凭证，
  CI 与新机器在 setup 阶段普遍没有；让「选哪种追踪方式」这个项目级决策依赖一台机器的
  env，等于把产品决策卡在运维细节后面。探测的价值（提前发现 typo）不抵这个代价，而
  `task create` / `tracker push` 第一次真的联网时会以同一句话暴露问题。
- **代价/权衡**：可能出现「配了但用不了」的中间态，直到第一次真正用才暴露；用户可能把
  setup 成功当成连通性已验。缓解：`--no-probe` 的成功输出必须明说「未探测，首次使用
  时会联网校验」，而不是只打一个 ✓。
- **影响范围**：`core/internal/cli/tracker.go` 的 `trackerInit` + `trackerHelp`；
  `.specrune/spec/external-tracker.md` 命令表；setup 技能正文；安装器介绍的追踪旗标路径。
- **重新评估条件**：如果出现「配置写对了但 setup 就该拦下」的高频事故（例如平台域名
  写错、enterprise 实例漏 `--base-url`），把探测改回可选前置校验（默认探测，setup 传
  `--no-probe`）——这本来就是本次的形态，只需改默认值。

## 决策二：安装器把追踪旗标透传给自动 init，而不是自己写 config

- **选择**：`installer-core.mjs` 用既有 `adapter.options` 之外的**共享旗标解析**（与
  `--developer` 同层，不是 per-adapter `options`），旗标名与 init 完全同名：
  `--tracker` / `--tracker-type` / `--tracker-owner` / `--tracker-project` /
  `--tracker-token-env` / `--tracker-base-url`，原样拼进 `init` 参数。
- **原因**：`--developer` 已经确立了这条纪律——「安装器只透传，解析与落盘都在 init」。
  per-adapter `options` 机制是给宿主私有旗标用的（dsh 的 `--home` / `--profile`），跨适配器
  一致的旗标放进它会让五个适配器各写一遍同样的定义，且 `USAGE` 由各适配器手写，必然漂。
  放在共享核心意味着**不传旗标时 init 参数数组逐字不变**，现有用例（`installer-core.test.mjs:891`、
  各插件 `install.test.mjs` 的 `--developer 透传`）零改动。
- **代价/权衡**：共享核心的旗标集与 init 的旗标集成为跨包契约，init 改名时安装器不会自动
  跟进。缓解：安装器侧只做形态校验（`--tracker` 值域、online 三件套是否齐全），其余交给
  init 的 `tracker.Config.Validate()`，让 init 保持唯一语义权威。
- **影响范围**：`npm/cli/lib/installer-core.mjs`（解析、`ensureProjectCore` 参数拼接、
  `rerunCommand`、`commandUsage` 之外的 USAGE 文案）、五个适配器的 `USAGE` 常量与 README、
  `plugins/*/test/install.test.mjs`。
- **重新评估条件**：真出现「同一旗标在不同宿主语义不同」的需求（例如 dsh 无 project
  init），才迁到 `adapter.options`。

## 决策三：setup 技能的追踪阶段判据是「config 有无段」，不是「有没有 config.yaml」

- **选择**：技能读 `.specrune/config.yaml`，找顶格 `external_tracker:`；有段就只复述，
  无段才问。用户选本地时**什么都不写**。
- **原因**：缺段即 local 是既有语义（`tracker_mode.go:71-75` 返回 nil 即不动配置），
  写 `mode: local` 存根会让「有段 = 已配置在线」的判据失效，也让老仓库重跑 init 的输出
  发生变化。技能必须读同一判据，不能自己发明「local 也要落一条」。
- **代价/权衡**：技能无法区分「用户从没选过」与「用户明确选了本地」——但两者在行为上
  完全等价，不值得为此加状态文件。
- **影响范围**：`specrune-setup/SKILL.md`（三份副本）、`setupskill_test.go` 的契约 token、
  `.specrune/spec/external-tracker.md` 的 setup 段落。
- **重新评估条件**：出现「必须记录用户选过本地」的需求（例如面板要按选择分栏）。

## 数据流

```
安装器 install ──┐
                 ├─→ specrune init [--tracker*] ─→ resolveTrackerInit ─→ applyTrackerInit
人跑 init ───────┘                                                          │
                                                             SetExternalTracker / SetTrackerMode
                                                                            │
setup 技能（agent 提问）────→ specrune task tracker init --no-probe ────────┘
                                                                            ↓
                                                              .specrune/config.yaml（唯一权威）
```

## 兼容与迁移

- 不带新旗标的调用，安装器参数数组、init 输出、config 内容全部逐字不变；老仓库重跑
  setup 技能只会读段、不改段。
- `--no-probe` 是纯增量旗标，`task tracker init` 的既有测试（`TestTrackerInitWithFlagsWritesConfigSection`
  等）不带它，行为必须保持「写段 + 探测」。
- 已配 online 的仓库改 setup：技能只复述 `mode` / `type` / `owner` / `project`，不碰 `mode`
  切换（切换仍是 `init --tracker local|online` 的职责）。

## 回滚

三处改动彼此独立，可分别回滚：删 `--no-probe`（技能回到手抄命令的现状）、剥掉安装器
旗标解析、还原 `misc.go` 菜单条件。config.yaml 里已写入的段不会被任何回滚删除——
它本来就是这个文件的正常内容。

## 备选方案

| 方案 | 为什么没选 |
|---|---|
| 让 `resolveTrackerInit` 在非交互时也写 `mode: local` 存根 | 破坏「缺段即 local」的既有语义，老仓库 init 输出会变，且技能无法再用「有无段」判断是否问过 |
| 安装器自动 init 时直接把 `--tracker local` 塞进去 | 用户没表达意图，等于代替项目决策；且会让每个新仓库都多出一段本地存根 |
| 追踪选择做成 `.specrune/.state` 里的一次性向导标记 | 引入第二处状态，与 config 段可能不一致；判据越少越稳 |
| setup 技能自带交互式问答（跑一个 `specrune tracker wizard`） | 多一条命令面要维护，宿主 agent 本来就能提问；CLI 已有一条 `task tracker init` 足够 |
| 安装器用 per-adapter `adapter.options` 定义追踪旗标 | 五个适配器重复定义同一语义，`USAGE` 手写必然漂；`--developer` 已给出共享透传的先例 |
