# Pi 安装器不再写 settings.json：扩展与 prompts 由 Pi 自动发现

## Goal

Pi 会自动发现宿主目录下的 `extensions/`、`prompts/`（项目级 `.pi/` 同理），并按真实
路径去重；`agents/` 不由 Pi 本体读取（见 Confirmed Facts），同样不需要登记。安装器往
`settings.json` 合并 `extensions` / `prompts` 两条挂载因此是冗余：它多写一个
混合所有权文件，多出一整类「合并 / 非法 JSON / 顺序」的边界要维护，用户还要为一个
用不上的文件负责。目标：`specrune-pi install` 对 `settings.json` 零接触（不创建、不
改写）；`status` 不再报告挂载状态；`uninstall` 保留键级擦除，用来摘掉旧版安装器留下
的挂载。扩展、agents、prompts 的落点与安装编排不变。

**跑通也算失败**：

- 全新安装之后宿主根多出一个只含两条挂载的 `settings.json`。
- 用户已有的 `settings.json`（含本工具旧挂载、含非法 JSON）在 install 前后有任何一个字节不同。
- `uninstall` 把旧版安装器留下的 `extensions: ["./extensions/specrune/index.ts"]` 原样留下。
- install 顺手「清理」用户 `settings.json` 里的挂载：用户文件不该在升级路径上被改写，残留无害（见 D1）。
- 改动波及其它宿主的 settings / hooks 合并：Claude、Codex、DSH 的宿主确实要显式登记，不在本任务范围。

## Confirmed Facts

### Pi 自动发现并对同一路径去重

- 本机 Pi 1.8.0 文档 `docs/extensions.md:123-136`：「Extensions are auto-discovered
  from trusted locations.」全局 `~/.pi/agent/extensions/*.ts`、`*/index.ts`、
  `*/package.json`（含 `pi.extensions`），项目级 `.pi/extensions/...` 同布局；
  「Discovery goes one level deep.」`settings.json` 的 `extensions` / `packages` 只是
  「Additional paths」。
- 上游 `packages/coding-agent/src/core/package-manager.ts`（tag v1.8.0）`resolve()`：
  先收项目级与全局的本地条目，再 `addAutoDiscoveredResources(...)`；`toResolvedPaths()`
  用 `getResourcePathKey(entry.path)`（真实路径 + 平台大小写归一）去重。
  → 自动发现与 `settings.json` 显式登记指向同一文件时，扩展只加载一次；prompts 目录
  同理，且 prompt 再按名字去重（重名报 collision）。
  去重这一点 `docs/` 里没有明文：第 2 轮审查在本机 pi 1.8.0 发行二进制的内嵌源码里
  复核过——`getResourcePathKey(path)` 对真实路径取平台比较键，`mergePaths` 按该键去重。
- 用户观察（本会话）：只把 `.ts` 放进 `~/.pi/extensions`（或 `~/.pi/agent/extensions`）就能工作，不需要写 `settings.json`。
- prompts 同属自动发现：本机 `docs/prompt-templates.md:9`「Create
  `~/.pi/agent/prompts/review.md`」；`docs/configuration.md:36`「`.pi/prompts/` | Project
  prompt templates exposed as slash commands」；`docs/security.md:41` 把 `.pi/extensions`、
  `.pi/skills`、`.pi/prompts`、`.pi/themes` 并列为项目级资源位置。

### agents/ 不是 Pi 本体读取的

- 本机 Pi 1.8.0 `README.md:19`：「Pi ships with powerful defaults but skips features like
  sub-agents and plan mode.」；`examples/extensions/subagent/README.md:40-61` 把角色文件
  链接进 `~/.pi/agent/agents`，并写明只有用户级 agents 默认加载、项目级 `.pi/agents/*.md`
  由该扩展另行处理；上游文档目录没有 `agents.md`。→ `agents/` 是子代理扩展读取角色
  定义的约定目录；安装器照常落文件，但文案不得说成「Pi 自动加载」。
- 更正记录：本任务早期的 prd / README / 技能文档 / 规范写过「Pi 自动发现 agents/」，
  第 1 轮审查后按上述证据订正。

### 现状：安装器把 settings.json 当成安装面的一部分

- `plugins/pi/src/install.mjs`：`defaultSettings()`（:163-168）、`mergeSettings()`
  （:200-229）、`mergeOwnedConfig()`（:372-399）负责创建 / 合并；`statusPayload()`
  （:446-468）输出 `settings` 对象并把「有扩展挂载」算作已安装；`statusSummary()`
  输出 `settings.json: 已挂载/未挂载`；`installPlanLines()` / `installSummary()` 输出
  merge 行；USAGE 有「settings.json 合并只动本工具的两条挂载」段。
- `scrubSettings()` / `scrubOwnedConfig()` 负责卸载擦除；`installedAt()`（:302-317）
  在互斥检测里把 settings 挂载算作已安装证据。
- 共享核心 `npm/cli/lib/installer-core.mjs:2224-2227`、`:2394-2397`：`mergeOwnedConfig`
  与 `scrubOwnedConfig` 都是可选钩子（`typeof adapter.x === "function" ? … : null`）。
- 共享核心的默认 status payload（`:2491-2500`）字段顺序为 scope / root / statePath /
  installed / protocol / version / cli / files / skills / otherScope——与 Pi 去掉
  `settings` 后的输出完全一致，Pi 的 `statusPayload` 钩子届时可以整个删除。
- `status --json` 的 `settings` 字段没有机器消费者：CLI 升级链只重跑
  `npx --yes specrune-pi@<版本> install --scope project --dir <根>`，不解析 status。

### 残留的旧挂载无害

- 由旧安装器写入的 `settings.json` 挂载与自动发现指向同一路径，Pi 去重后只加载一次。

## Requirements

| 编号 | 要求 |
|---|---|
| R1 | `install`（global 与 project）对 `settings.json` 零接触：文件不存在时不创建；存在时逐字节不变（包括非法 JSON、含旧挂载、含用户自己的挂载）。 |
| R2 | install 的 `--dry-run` 计划与安装摘要不再出现 settings 相关行；USAGE 不再描述 settings 合并。 |
| R3 | `status`（文本与 `--json`）不再输出挂载状态；`--json` 字段为 scope / root / statePath / installed / protocol / version / cli / files / skills / otherScope。 |
| R4 | `uninstall` 保留键级擦除，语义不变：只摘本工具的扩展挂载（`./x`、`x`、`.\\x` 三种拼法都认）；prompts 挂载只在有本工具 prompts 文件作证据时才摘；空数组删键；擦除后只剩本工具挂载的文件删除；非法 JSON 不动并告警；用户其它键保留。 |
| R5 | 互斥检测不变：另一 scope 只剩 settings 挂载（旧残留）时仍算已安装并拒绝重复安装；证据只认本工具的扩展挂载——另一 scope 的 `settings.json` 里只有用户自己的挂载、只有 `./prompts`、没有任何挂载或不是合法 JSON 时不算已安装，照常安装。 |
| R6 | 文案同步：`plugins/pi/README.md`、`plugins/pi/package.json` 的 description、`plugins/pi/bin/specrune-pi.mjs` 头注释、USAGE、specrune-meta 的 `references/platform-files.md` 与 `SKILL.md`（三份副本一致）不再说安装器写 / 合并 `settings.json`，写明 uninstall 仍擦除旧残留；凡描述 Pi 资源加载的句子只说 `extensions/` 与 `prompts/` 自动发现，`agents/` 如实写成子代理扩展读取。 |

## 设计决策

| 编号 | 决策 | 理由 |
|---|---|---|
| D1 | install 对旧挂载零接触，不顺手清理 | 那是用户文件；残留无害（Pi 去重）；升级路径上改写用户配置的风险远大于收益。清理留给 `uninstall`。 |
| D2 | uninstall 保留 `scrubSettings` / `scrubOwnedConfig` | 存量机器上有旧安装器留下的挂载；卸载后留一个指向已删文件的挂载会让 Pi 报加载失败。 |
| D3 | 删除 `statusPayload` 钩子与 `settings` 字段 | 无机器消费者；默认顺序已相同。少一个字段好过留一个恒为噪音的字段。 |
| D4 | `installedAt` 保留 settings 探针 | 旧残留是「那个 scope 装过」的可靠证据，与 R5 一致。 |
| D5 | `EXTENSION_MOUNT` / `PROMPTS_MOUNT` / `SETTINGS_REL` 常量保留 | 擦除与互斥检测仍要识别旧条目：`sameMount` 把 `./x`、`x`、反斜杠写法归一后比较，按字面比较会漏摘、漏认。 |

## Acceptance Criteria

- [x] AC1 install 对 `settings.json` 零接触，两种 scope 逐个立例：global × project 乘以「不存在 / 只有用户自己的挂载 / 含旧版安装器留下的挂载 / 非法 JSON」共 8 例，全部走真实 CLI 二进制；「不存在」档断言文件未被创建，其余三档断言逐字节不变。（`plugins/pi/test/install.test.mjs`：表驱动「install 不创建也不改动 settings.json：<scope> × <形态>」）
- [x] AC2 install 的 `--dry-run` 计划、安装摘要与 `--help` 的 install 说明不再出现 `settings.json` 或 `settings:` 行，`--help` 不再描述 settings 合并；`--help` 保留 uninstall 擦除旧挂载的一句说明。（同文件：「--dry-run 只打印计划，不写盘」、「--help 不再描述 settings 合并…」）
- [x] AC3 `status --json` 的字段恰为 scope / root / statePath / installed / protocol / version / cli / files / skills / otherScope；文本输出没有 `settings.json:` 行。（同文件：「status --json 报告已安装文件为 ok，不再带 settings 字段」）
- [x] AC4 uninstall 的键级擦除逐形态立例并通过：摘旧扩展挂载且用户条目与用户扩展文件（`.pi/extensions/mine.ts`）保留（project，旧挂载的三种拼法表驱动）、空数组删键、只剩本工具挂载时删文件、用户 `./prompts` 无证据时保留；非法 JSON 与「顶层不是对象」两种坏文件各一例，断言不改不删、告警、其余文件照常卸干净；互斥检测两个方向各立例——global 检测到项目残留（三种拼法表驱动）、project 检测到全局残留（后者断言退出 1 并提示 `--scope global`）；互斥检测的反向也立例——另一 scope 的 `settings.json` 只有用户自己的挂载 / 只有 `./prompts` / 没有任何挂载 / 不是合法 JSON × 两个方向共 8 例，断言照常安装、stderr 无「先卸载」、该文件逐字节不变。（同文件：表驱动「project uninstall 摘掉旧版留下的扩展挂载（<拼法>），用户条目与文件保留」、表驱动「uninstall 遇到<形态>的 settings.json：不改不删，告警后其余照常卸干净」、表驱动「global 安装检测到项目 settings 里旧版留下的扩展挂载（<拼法>）也算已安装」、「project 安装检测到全局 settings 里旧版留下的扩展挂载也算已安装」、表驱动「<scope> 安装：另一 scope 的 settings.json <形态>时不算已安装」）
- [x] AC5 文案同步到位：`plugins/pi/README.md`、`plugins/pi/package.json` description、`plugins/pi/bin/specrune-pi.mjs` 头注释、USAGE、specrune-meta 的 `references/platform-files.md` 与 `SKILL.md`（`.agents/skills/`、`core/internal/specrune/assets/skills/`、`plugins/claude/skills/` 三副本逐字节一致）、规范 `.specrune/spec/guides/platform-registry.md` 均不再说安装器写 / 合并 `settings.json`、不再说 Pi 自动发现 `agents/`（含 `package.json` description 不把子代理角色算作「由 Pi 自动发现」、`references/platform-files.md` 不写「native dispatch」），并写明 uninstall 仍擦旧残留。验证：`cd plugins/pi && node --test test/` 70/70；`task npm:test` 161 例 160 过 1 跳过；claude 46 / codex 51 / opencode 40 全过；`cd core && go test ./...` 全过；规范闸门 `go test -run '^TestSpecCheckGate'` ok。

## 交付物

1. 安装器与测试：`plugins/pi/src/install.mjs`、`plugins/pi/test/install.test.mjs`。
2. 文案：`plugins/pi/README.md`、`plugins/pi/package.json`（description）、`plugins/pi/bin/specrune-pi.mjs`（头注释）、specrune-meta 的 `references/platform-files.md` 与 `SKILL.md`（`core/internal/specrune/assets/skills/`、`.agents/skills/`、`plugins/claude/skills/` 三份）。
3. 规范：`.specrune/spec/guides/platform-registry.md` 记下 Pi 安装器不写 `settings.json` 的契约；`.specrune/spec/core/storage-guidelines.md` 指向它。

## 范围外

- `core/internal/cli/doctor.go:127-133` 的帮助文本仍写着「Pi 的 .pi/settings.json … 走键级
  擦除」，而规范 `req:guides/platform-registry#removed-install-layer` 已记 doctor 不再做
  旧宿主文件检测——既有的陈旧文本，另案处理。
- 本仓库自己的 `.pi/settings.json`（已跟踪的 dogfood 文件）：新安装器不再生成它；删不删
  由仓库负责人决定。
- 其它宿主（Claude / Codex / DSH / OpenCode）的 settings / hooks 合并。
