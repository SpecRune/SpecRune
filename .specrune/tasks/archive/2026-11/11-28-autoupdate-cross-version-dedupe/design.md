# 设计：自动升级跨 CLI 版本去重

## 现状与失效路径

`maybeTriggerAutoUpdate`（`core/internal/cli/autoupdate.go:143`）的去重键是
`lastCheckedVersion` 字符串，判据是 `==`。同一项目上两个 CLI 版本交替运行时：

| 轮次 | CLI | 结果 |
|---|---|---|
| 1 | dev `0.12.0-9-g…` | 记录 `0.12.0-9-g…`，spawn update + 安装器 |
| 2 | npm `0.11.4` | 记录不等 → 重扫；插件 `0.11.2 < 0.11.4` 恒落后 → spawn 安装器，覆写记录为 `0.11.4` |
| 3 | dev `0.12.0-9-g…` | 记录又不等 → 重扫 → spawn（同一版本第二次触发） |

插件判据（`autoupdate.go:263`）把适配器包版本与 CLI 版本当同一序列比较，而安装器
（`specrune-pi@0.11.2`）无法升级自身，所以「落后」永不消失；再叠加 `reconcile` 要求
插件全部对齐（`autoupdate.go:383`），`auto-update.json` 只能停在 `started`。

## 决策

### D1：去重改为单调语义（采纳）

- 记录版本在版本序上**严格新于**当前 CLI → 直接返回，不重扫、不覆写、不 spawn；
  `result=started` 时仍尝试补 `completed`。
- 记录与当前 CLI 字符串相等 → 保持今天的终态早退。
- 字符串不等但版本序相等（dev `0.12.0-9-g…` 与发布 `0.12.0`）→ 走全量检测。
  理由：dev 构建的 `update` 会写 `.version`，发布版必须能推进版本戳；把「序相等」
  当「已处理」会让发布版永远跳过自己的 `update`。

### D2：完成判定只看项目骨架（采纳）

`started → completed` 的判据改成「项目 `.version` 已不落后于记录的
`lastCheckedVersion`」，插件版本不参与。理由：

- 适配器包是独立 npm 包，auto-update 无权升级它；把它的版本当完成门槛会让状态
  永久 `started`，并让每轮检测多一次 `plugins/` 目录扫描。
- 代价：安装器真失败时也会在下一轮被标 `completed`。可接受——同一 CLI 版本本来
  就不重试（`upgrade-contract.md:79-82`），且失败原因已写在日志里。

### D3：安装器无法推进版本时给日志提示（采纳，只写日志）

`runAutoUpdate` 组装适配器命令时，把本次 `plugin.from` 与上一份状态里同适配器的
`From` 比较；相同且非空 → 追加一行：
`! pi: 安装器未能推进版本（0.11.2），可能需要 npm i -g specrune-pi@latest`。
不新增状态字段，不改注入提示（提示行属于易变段，扩文案是另一件事）。

## 备选方案

| 方案 | 做法 | 否决理由 |
|---|---|---|
| B 插件跟随项目骨架 | 只在项目骨架落后时才 spawn 安装器 | 适配器单独升级（`npm i -g specrune-pi@latest`）后项目已对齐，插件永远不再刷新 |
| C 让安装器报自身版本 | 安装器加 `--version`，CLI 拿它跟 CLI 版本比 | 要改 pi / opencode / claude / codex 四个包 + 协议，超出本次范围 |
| D 每个 CLI 版本各存一条记录 | 状态里存版本数组 | 无界增长，且解决不了「较旧 CLI 覆写」的语义问题，只是把互搏摊平 |

## 影响面与回滚

- 改动文件：`core/internal/cli/autoupdate.go`、`core/internal/cli/autoupdate_test.go`、
  `.specrune/spec/upgrade-contract.md`。
- 不涉及状态文件 schema、不改安装器、不改注入链路；回滚为单文件 revert。
- 已知边界：较旧 CLI 不再为较新 CLI 的失败重试（失败本来就不重试同一版本）。

## 验证

- 新增单测覆盖 D1 / D2 / D3 四个分支（见 `prd.md` 验收标准）。
- `go test ./core/internal/cli -run AutoUpdate`、`go vet ./...`、`gofmt -l`。
- 本仓库实测：连续两次 `session.context`（dev 构建）只 spawn 一次；再用 npm CLI
  跑一次不新增 spawn；日志出现安装器落后提示一次。
