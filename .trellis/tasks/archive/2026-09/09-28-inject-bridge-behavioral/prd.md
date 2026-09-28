# 补齐注入桥三项行为级验证

## Goal

熔断3次/30s冷却、stdout close快败、微缓存降级三项目前只有文本断言无行为证据；另需在可用 provider 上验到 Pi 注入内容确实到达模型。以 Node 直跑 TS 源码的 harness 取证，不引入 package.json。

## Background

`09-27-stdio-bridge-switch`（已归档，b25ef38/d636f4c/6f032a8）把注入桥改为
per-call，二次 check pass 如实留下四项未验证——不是没跑，而是本环境当时无法
取证。本任务专做取证，不改注入桥行为（除非取证发现真 bug，那按新发现修）。

环境事实（2026-09-28 09:34 实测）：

- Node v26.10.0 可直接跑 `.ts`（类型剥离），两文件全是可擦除语法、只 import
  Node 内置 —— harness 不需要 tsc、不需要 package.json/node_modules
- Pi provider：`zai-coding-cn` ready（但默认走它的 glm-5.3-flash 昨晚 429，
  配额 2026-09-28 22:11:38 重置）、`opencode` ready、`google` not_ready
- 仓库刻意无 JS 测试基建（plugin_contract_test.go:8-14 注明「TS 无运行时」）

## Requirements

- **B1 熔断行为级取证**：驱动 `plugin.ts` / `extension.ts` 真实源码，制造连续
  3 次桥调用失败，断言进入 30s 冷却后：冷却期内的调用**不再拉起子进程**且
  立即返回降级结果（不等 1.5s 兜底），冷却结束后恢复尝试。两侧各验一次。
  「不再拉起子进程」的取证手段自选（stub 计数 / debug 日志 / 等价手段），
  但必须是行为断言，不是「某行文本存在于源码」。
- **B2 stdout close 快败取证**：让子进程 spawn 成功但不回帧即退出（reason
  `dead`），断言调用在远小于 `BRIDGE_FALLBACK_MS`(1500ms) 的实测时间内返回。
  若 close 监听被删，耗时必然落到 ~1500ms，故该断言能真正咬合。两侧各一次。
- **B3 微缓存降级取证**：先用成功调用填充 16 条微缓存，再让同一 key 的桥调用
  失败，断言返回缓存内容而非空/跳过。注意代码里缓存回退的触发条件是
  `reason != "error"`（`dead`/`timeout` 才查缓存），取证必须让失败落在
  `dead`/`timeout` 上，不能用「可执行文件不存在」这种 spawn error。两侧
  stable 段各一次。
- **B4 Pi 注入到达模型**：在未配额受限的 provider 上跑 Pi e2e，注入后让模型
  复述注入内容中的独有事实（如 GIT STATUS 段里的文件名），证明内容确实进入
  模型上下文。优先 `--provider opencode`；若它也 429，等 22:11 后用默认
  `zai-coding-cn`。上次失败只因配额，不是注入链问题。

## Constraints

- 不引入 package.json / node_modules；harness 脚本放临时目录，仓库零新依赖
- Go 代码只在 `core/`（独立 module），go 命令在 `core/` 下执行
- 不改 `web/`；不删任何 daemon 代码与 `specrune daemon` 命令族
- 不 commit（取证证据记入本文件与 journal；代码改动若有必要按发现单独说明）
- 临时探针用完删除；不 `git checkout --` 撤销未提交改动
- 已验证过、不必重跑：gofmt/build/vet/test、tsc --strict、OpenCode 与 Pi 两行
  注入 e2e、AC#4 GIT STATUS 现算、缓存与哨兵已删、守护进程可运行（PID 16040）

## Acceptance Criteria

- [x] AC1（B1）：OpenCode 侧熔断——3 次失败后冷却期内实测无子进程拉起、调用
      立即降级；冷却结束后恢复 spawn。（行为级）**通过，2026-09-28 实测**
- [x] AC2（B1）：Pi 侧同上，各要素齐备。（行为级）**通过，2026-09-28 实测**
- [x] AC3（B2）：两侧 close 快败实测耗时均 ≤500ms（1500ms 兜底下不可达）。
      （行为级）**通过，2026-09-28 实测**
- [x] AC4（B3）：两侧「成功后失败→同 key 返回非空缓存内容」各一轮通过。
      （行为级）**通过，2026-09-28 实测**
- [x] AC5（B4）：Pi e2e 中模型复述出注入独有事实；provider 与配额状态如实
      记录（opencode 优先，否则等 22:11 用 zai-coding-cn）。（行为级）
      **通过，2026-09-28 14:54 补验**：首轮受阻（11 次尝试全被配额/403 拒，
      见下取证结果段），用户将 pi 默认模型改为 `opencode/space-bunny-free`
      后一次通过——`--no-tools` 禁工具，模型仅凭系统提示注入内容原样复述
      5 项独有事实（见下取证结果段的「AC5 ✅ 补验通过」）。
- [x] AC6：门禁全过——`gofmt -l` clean、`go build/vet/test ./...` exit 0、
      `tsc --strict` exit 0；工作树无 package.json/node_modules 等新增依赖。
      **通过，2026-09-28 实测**

## 取证结果（2026-09-28 Phase 2 实测，证据文件全在 Temp，仓库零新增）

证据目录：`C:\Users\jiasui\AppData\Local\Temp\opencode\bridge-evidence\`
（六个 harness `oc-b1/b2/b3.mjs` `pi-b1/b2/b3.mjs`、Go stub `stub\`、
结构化结果 `results\*.json`、B4 原始日志 `results\b4-*`、tsc 工程 `tsc-check\`）。
观测手段：spawn 计数补丁（`syncBuiltinESMExports` 转发包装，只计数不改行为）+
stub 每次启动追加的启动日志 + `SPECRUNE_PLUGIN_DEBUG` 逐调用归属 + 实测耗时，
四者互相印证，均为行为断言（无一断言依赖源码文本）。

- **AC1/oc-b1 ✅**：a1/a2/a3 各 spawn 1 次失败（5.4/1.0/0.9ms），第 3 次当次
  打出「已连续 3 次」告警；冷却期调用 spawn=0、stub 启动日志 0 增长、
  **0.15ms** 返回（跳过 STABLE：dead 且无微缓存，system 仍空）；睡 31s 后
  spawn=1、stub 日志=1（恢复）；告警全程恰 1 次。
- **AC2/pi-b1 ✅**：一次 before_agent_start 内 3 桥调用（stable/volatile/
  breadcrumb）spawn=3、**当次**触发告警；冷却期（含 BIN 换成真 stub 后复测）
  spawn=0、stub 日志 0 增长、**0.26ms** 返回；睡 31s 后 spawn=3、stub=3（恢复）；
  告警全程恰 1 次。
- **AC3/oc-b2 ✅**：3 轮实测 **59.0/51.5/42.9ms** ≤500ms；每轮 spawn=1 且
  stub 真实启动（排除 spawn-error），原因行是 dead 非 timeout；全程无熔断
  告警（dead 不计 noteFailure，与 §26.5「连续 3 次 **spawn 失败**」口径一致）。
- **AC3/pi-b2 ✅**：3 轮整轮（每轮 3 桥调用）**151.8/131.4/135.7ms** ≤500ms
  （close 若被删则每轮 ≥4500ms）；每轮 spawn=3、stub=3；无告警。
- **AC4/oc-b3 ✅**：阶段1 真桥成功注入 365 字节稳定段（sha256/16=
  684bfc53d2f063a6）；阶段2 同 key、spawn=1 且 stub 启动（reason 落 dead，
  debug 行「注入 STABLE 微缓存 365 字节（split dead）」），system 收到与
  阶段1 **逐字节相同**的非空内容，54.3ms。
- **AC4/pi-b3 ✅**：阶段1 注入 365 字节稳定段（sections 值 396B=31B 哨兵+365B，
  sha16=5a14b705801cf932）；阶段2 同 key 命中 stableCache（debug「注入 STABLE
  微缓存 365 字节 session=b3」），sections 返回逐字节相同内容；桥失败可见
  （volatile/breadcrumb 两次 spawn 落 dead、易变段跳过行、spawnDelta=2 ——
  Pi 侧缓存是「先查缓存、miss 才调桥」，stable 桥调用被缓存跳过，这是 §26.5
  降级在 Pi 侧的既有形态，非 bug）。
- **AC5 ❌ 受阻**：`pi --print --no-session --no-tools` 于 opencode（big-pickle/
  mimo-free 403 FreeTierError；claude-fable-5、claude-haiku-4-5、deepseek-v4-
  flash、gpt-5-nano、gemini-3-flash、glm-5.3 六个 403 "Model access is
  disabled"）、zai-coding-cn（glm-5.3、glm-4.6v 429 code=1310 配额 2026-09-28
  22:11:38 重置；glm-5.3-highspeed 429 code=1311 无套餐权限）、opencode-go/
  hyper/nvidia/google not_ready —— 11/11 无一模型可用。**注入侧 11/11 全部
  出现两行**（「注入 STABLE 365 字节」+「注入易变段 1555 字节（面包屑 有）」，
  干净 UTF-8 证据 `results\b4-clean-stderr.txt`）；失败全部发生在模型调用层，
  按 PRD 与 AC5 原文如实标记**未验证**，非注入链问题。
- **AC5 ✅ 补验通过（2026-09-28 14:54）**：用户将 pi 默认模型改为
  `opencode/space-bunny-free`（`~/.pi/agent/settings.json:18-19`；opencode
  key 在 `~/.pi/agent/auth.json`）后一次成功。命令：`pi -p "<复述注入事实>"
  --no-tools --no-session --model opencode/space-bunny-free`，耗时 5.9s、
  exit 0。**`--no-tools` 禁掉全部工具**，模型无法自行 `git log`/读文件——
  回答只能来自注入。模型回答与注入逐条吻合：开发者 `Jia Sui`、Spec 层
  `backend`、归档模板 `.trellis/tasks/archive/<YYYY-MM>/`（STABLE 段）、
  最近提交 `d01aabf`、journal `448 / 2000`（VOLATILE 段）。stderr 同轮两段
  注入齐出（STABLE 365 字节 + 易变段 1025 字节）。干净证据：
  `results\b4-verify-stdout.txt` / `results\b4-verify-stderr.txt`。
- **AC6 ✅**：core/ 下 `gofmt -l` 空、`go build ./...`/`go vet ./...`/
  `go test ./...` exit 0；`tsc --strict`（临时工程 tsc-check，files=两个注入
  源文件）exit 0；`git status --porcelain` 仅既有 3 项（09-27-rpc-stdio/
  task.json 修改 + journal Session 18 条目 + 本任务目录），无
  package.json/node_modules 进仓。

**发现项（已闭合）**：`.pi/extensions/specrune/index.ts`（Pi 实际加载的安装副本）
当时落后 `core/internal/trellis/piplatform/extension.ts` 6 行——缺 6f032a8 补的
「缓存命中」debug 行（`注入 STABLE 微缓存 …`）。**2026-09-28 14:49 核验：副本
已同步**（两侧各 1040 行、`git diff --no-index` 零差异），AC5 补验在其之后运行，
不受旧副本影响。同步副本属 `specrune init`/刷资产动作。

## Out of Scope

- 不重构注入桥、不改熔断参数、不改微缓存容量（取证发现 bug 另记为发现项）
- 不做 `09-27-daemon-teardown` 的任何内容（那是下一任务，且依赖本任务的
  行为级证据作为删除前的基线）
- 不补 OpenCode 侧「注入内容到达模型」的验证（OpenCode 侧两行注入已有 e2e，
  到模型一环只对 Pi 的 B3 bug 有意义——本任务范围照 check pass 的未验证清单）

## Risks

- **Pi 配额**：默认 provider 的 429 到 22:11 才重置（本任务开始时约 12.5 小时
  后）。对策：先试 `--provider opencode`（另一配额池）；两边都受限则 AC5 如实
  标记为受阻，不粉饰成已验证。
- **harness 驱动力**：plugin.ts 导出 `{id, setup}`、extension.ts 导出
  `specruneExtension(pi)`，fake ctx/ PiApi 即可驱动；若某条失败路径必须真实
  宿主才能触发，用对应平台 e2e（OpenCode 有先例，Pi 有先例）。
- **失败路径的子进程计数**：若环境变量在模块加载时读取导致无法中途切换
  BIN，可能需要 stub 代理（前 N 次转真二进制、之后退出）——属实现细节，
  由 implement 决定，不引入仓库依赖即可。

## Decisions

- **取证成果不入库（已拍板：方案 A）**：harness 放临时目录、跑完删，证据记
  journal/prd。不落成 Go test shell-out 到 node——那会打破「TS 无运行时」的
  既有测试约定，且无 Node 环境下 `go test` 表面绿实则空转关键用例。teardown
  改的是 Go 侧 daemon/socket，与 TS 侧熔断/微缓存无代码交集，防回归收益有限；
  若日后需要永久保护，等 teardown 后单独立项。
