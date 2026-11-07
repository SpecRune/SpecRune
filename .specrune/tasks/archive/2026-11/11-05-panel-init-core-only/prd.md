# 面板初始化适配平台拆分新契约

## Goal

PR #85（platform-plugin-split）把宿主适配从 `specrune init` 拆到独立 npm 包，
init 收到任何平台旗标（--dsh/--pi/...）即报错退出；DSH 面板的 init 路由仍恒拼
`--dsh`（"当前宿主必装"旧契约），导致向导初始化新项目必失败。本任务把面板
适配到新契约：init 只建核心，宿主适配不再由面板拼旗标安装。

## Decompose verdict

单任务：CLI 契约变更的面板配套，改动集中在 panel 两文件的路由与向导段。

## Confirmed Facts

- 本线 CLI（v0.8.3-41）与上游 master 同点的 v0.8.3-35 对 `init --dsh`、
  `init --pi` 均报「init 不再安装宿主适配…用 npx specrune-<host> install」
  ——所有平台旗标已拆，且**该 bug 在上游 master 即存在**（PR #85 新增的
  面板与拆分后的 CLI 不配套），非本地环境引入。
- 纯 `specrune init --developer N` 核心初始化正常（实测 exit 0）。
- DSH 宿主适配是**机器级**的（~/.dsh/specrune/ 中立目录 + profile 块，
  specrune-dsh install 管），与项目无关；DSH 面板能跑即证明已装。
- 项目级所需 = 核心（.specrune/ + .agents/skills/），init 核心即全部落地。
- 面板 init 路由（index.js:780+）：`flags = [...new Set([...wanted, "dsh"])]`
  恒拼 --dsh；PLATFORM_FLAGS 表（index.js:98）只服务该拼接。
- 向导（client.js PLATFORMS）：dsh fixed 勾选 + 四个可选平台勾选 →
  platforms 参数 → init 旗标。
- inspect 路由的 PLATFORM_DIRS 已装检测对旧项目仍有意义（存量 .pi 目录），
  保留。

## Requirements

- R1 init 路由不再拼任何平台旗标：固定跑 `init --developer N --json`；
  PLATFORM_FLAGS 删除；platforms 参数不再影响 CLI 调用（旧 client 副本
  多传参数不炸——静默忽略）。
- R2 向导平台区改造：dsh 行保留但语义改为说明（当前宿主，适配为机器级
  已装）；pi/opencode/claude/codex 勾选移除，替换为一行提示「其他宿主：
  初始化后在对应环境运行 npx specrune-<host> install」；initProject 调用
  不再带 platforms。
- R3 失败可观测：init 响应仍透传 CLI 的 exitCode/out/err（已有逻辑不动）。

## Acceptance Criteria

- [ ] 向导初始化新项目成功（不再报「init 不再安装宿主适配」）
- [ ] init 路由 spawn 的 argv 不含任何平台旗标（断言钉住，回退即红）
- [ ] 向导平台区按新契约工作：DSH 就绪展示 + 四平台可勾选项目级装配（specrune-<host> install --scope project，经 npx），装配结果逐行 ✓/✗ 且单项失败不中断（二修恢复勾选后的事实，替代首修的「移除勾选」表述）
- [ ] inspect 的已装平台检测对存量项目仍工作（PLATFORM_DIRS 不动）

## Deliverables

- plugins/dsh/panel/lib/index.js：init 路由去旗标
- plugins/dsh/panel/lib/client.js：向导平台区改造
- plugins/dsh/panel/test/source.test.mjs：新增断言

## Out of Scope

- CLI 侧任何改动（契约已定，面板适配）
- 面板代跑 npx specrune-<host> install（机器级宿主安装不是项目向导的职责）
- 其他宿主插件包（pi/opencode/claude/codex）的类似配套

## Open Questions

（无）

## 迭代追加（用户决议）

- R4（用户裁决"版本应跟着 CLI 走"）：init 的 `.specrune/.version` 写**装配
  版本**（二进制 git describe 版本）而非固定 ScaffoldVersion=0.1.0。上游
  两条注释顾虑（版本高于二进制触发降级闸门 / 不伪装上游版本）均不适用于
  "写自身版本"方案；init 本就同步建立哈希清单，版本戳如实后 update 首跑
  即判「已经是最新的」，不再从 0.1.0 假起点强制一次升级 + 空迁移分析。
  占位符（-dev/unknown）与空值回退 ScaffoldVersion（IsPlaceholderVersion
  的历史教训：占位符在更新判定里反复横跳）。原 Out of Scope 的"CLI 侧
  改动"限制按此解除（仅限本条）。

## 11-07 复审修订

上游审查（PR #87）四条意见与本分支同一批修复，见任务
`11-07-panel-review-followup`。其中与 init 直接相关的：

- **`platforms=dsh` 400**（R1 的「静默忽略」没做到）：`PROJECT_HOST_INSTALLERS`
  不含 `dsh`，而改动前的客户端默认勾 dsh 且恒传该参数，宿主热更新而页面仍是
  旧副本时初始化直接 400。修法是在判未知平台**之前**把 `dsh` 剔掉。

- **向导仍传 platforms、仍渲染勾选**：R2 的「勾选移除」实际只做到 dsh 单行，
  四个宿主仍可勾。`platforms` 参数保留（安装器形态需要），不删。

- **`.version` 不再记装配版本**：上游 master 用 `9a27cef3` 撤回了 `83ab658d`，
  本分支的「init 写 git describe 版本」随之失效，回落到 `ScaffoldVersion`
  常量 `0.1.0`。面板侧无代码依赖该值（升级判定走 dry-run 文件比对），只影响
  新项目的起始戳——首个 update 会多走一次空升级。
