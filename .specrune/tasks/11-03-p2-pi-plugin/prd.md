# P2 specrune-pi 全局插件与 settings 合并

## Goal

把 Pi 扩展从 CLI 的 Go embed 资产迁成独立 npm 包 `specrune-pi`，默认装进宿主全局目录；项目只留 `.specrune/` 与 `.agents/`。`specrune init --pi` 退化为弃用提示，`init` 无平台旗标时只建核心。

## Confirmed Facts

- Pi 全局：`~/.pi/agent/extensions/`、`~/.pi/agent/settings.json`、`~/.pi/agent/agents/`、`~/.pi/agent/prompts/`；项目：`.pi/extensions/`、`.pi/settings.json`、`.pi/agents/`、`.pi/prompts/`。全局与项目扩展会同时加载。
- 现有安装：`InstallPiPlatform` 写 `.pi/agents/specrune-*.md`、`.pi/prompts/specrune-*.md`、`.pi/extensions/specrune/index.ts`，并把挂载点并进 `.pi/settings.json` 的 `extensions` 与 `prompts` 数组。
- `.pi/settings.json` 是混合所有权文件：只增删本工具的条目，用户其它键必须保留；`ScrubPiSettings` 已有键级擦除实现。
- 扩展挂载是相对 settings 文件的 `./extensions/specrune/index.ts`；prompts 是 `./prompts`，因此同一套挂载值在全局与项目两处都成立。
- P0 已冻结 `protocol: 1` 与插件命令面；P1 已建立 `plugins/` 布局与安装器模式。
- 迁移期 Go embed 仍是旧模板的哈希基准；P5 才删除 registry 与 embed。

## Requirements

1. 新建 `plugins/pi/`：`package.json`（`specrune-pi`）、`src/extension.ts`、`agents/`、`prompts/`、`bin/specrune-pi.mjs`。
2. 安装器：`install` / `uninstall` / `status`，`--scope global|project`、`--dir`、`--dry-run`、`--force`。全局写 `~/.pi/agent/`，项目写 `.pi/`；原子写；状态文件记录 `{protocol, version, files}`。
3. `settings.json` 合并：只增删 `extensions` 里的 `./extensions/specrune/index.ts` 与 `prompts` 里的 `./prompts`；保留用户其它键；非法 JSON 不动并告警；uninstall 只擦除本工具条目。
4. 迁移与检测：`specrune doctor --json` 报告项目级旧 Pi 文件与 settings 挂载；`--fix` 删除哈希一致的文件并擦除挂载，改过的保留并告警。
5. CLI 收敛：`init --pi` / `--platform pi` 只打印安装指引并退出 2；`init` 无平台旗标时只建核心，不再默认装 Pi。资产同步测试守住 `plugins/pi` 与 Go embed 一致。

## 验收标准

- [ ] `plugins/pi` 包可独立安装；`install --scope global` 写 `~/.pi/agent/`，`--scope project` 写 `.pi/`；`uninstall` 清干净。
- [ ] settings 合并只动本工具条目，用户键保留；非法 JSON 不被覆盖；uninstall 擦除后其它配置原样。
- [ ] `doctor --json` 报告旧 Pi 文件与挂载；`--fix` 只删哈希一致的，改过的保留并告警。
- [ ] `init --pi` 只打印指引并退出 2；无平台旗标时只建核心；交互路径不再默认勾选 Pi。
- [ ] Node e2e 覆盖全局/项目安装、settings 合并与擦除、旧文件迁移；Go 同步与 init/settings 回归全绿。

## 交付物

- `plugins/pi` 包（扩展 + 安装器）
- CLI 弃用与核心默认
- Node e2e 与 Go 回归测试

## Out of Scope

- 不迁移 dsh / claude / codex（P3–P4）。
- 不删除平台注册表与 Go embed（P5）。
- 不改 Pi 扩展的注入与子代理运行逻辑，只搬位置与安装方式。

## Open Questions

- 无。继承父任务 Q1–Q6 的裁决。

## Deferred

- 全局插件启动时检测项目级旧插件（P1/P2 同缺口）：目前只有安装器在当前项目告警，`doctor --fix` 兜底。P5 统一评估是否在插件启动时提示。
- 过渡期 `specrune uninstall` 的 `ScrubPiSettings` 没有文件系统证据，可能把用户自挂的 `./prompts` 当成我们的；doctor 路径已用文件证据解决。P5 改为插件自带 legacy 清单后一起收口。
- `core/internal/specrune/piplatform/legacy/extension-v1.ts` 是 P2 的冻结旧扩展，仅服务迁移判据；P5 删除 embed 时一并删除，改由插件包自带 legacy 清单。
