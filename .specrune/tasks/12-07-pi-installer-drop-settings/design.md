# 设计：Pi 安装器与 settings.json 脱钩

契约以 `prd.md`（R1–R6、AC1–AC5）为准；本文件只记录取舍。行号写于规划时，动手前按符号名重新定位。

## 改动面

| 位置 | 动作 |
|---|---|
| `plugins/pi/src/install.mjs` | 删 `defaultSettings`、`mergeSettings`、`mergeOwnedConfig`、`statusPayload`；`installedAt`、`statusSummary`、`installPlanLines`、`installSummary`、USAGE 去掉 settings 输出；adapter 不再登记 `mergeOwnedConfig` / `statusPayload`。`scrubSettings`、`scrubOwnedConfig`、`settingsHasOurMount`、`parseSettingsDoc`、`sameMount`、`arrayHasMount`、`settingsPath` 保留。 |
| `plugins/pi/test/install.test.mjs` | 删 `mergeSettings` 单测与「合并进已有 settings」「非法 JSON 不被覆盖」两例；新增「install 不创建 settings.json」「install 不改动已有 settings.json（三种形态）」；status 用例去掉 `settings` 断言；擦除类用例改为预置旧版形态的 `settings.json`。 |
| `plugins/pi/README.md` | 四类内容的表去掉 `settings.json` 行；「安装器写入四类内容」改三类；补一段说明 Pi 自动发现、旧残留如何清理。 |
| specrune-meta：`references/platform-files.md`、`SKILL.md`（`core/internal/specrune/assets/skills/`、`.agents/skills/`、`plugins/claude/skills/` 三份） | Pi 表去掉 `settings.json` 行；Key rules 里「`.pi/settings.json` mounts the extension and prompts」改为自动发现；「The installer merges settings.json」改为只擦不写。三份逐字节一致。 |
| `.specrune/spec/guides/platform-registry.md` | 职责边界里补一句：Pi 安装器不写 `settings.json`（宿主自动发现 + 去重），只在 uninstall 擦旧残留。 |

## 为什么是「零接触」而不是「install 时顺手摘掉旧挂载」

- 旧挂载无害：Pi 的 `toResolvedPaths()` 按真实路径去重，自动发现与显式登记指向同一文件只加载一次。
- install 摘挂载等于在一次升级路径上改写用户配置文件；而现在的 install 对该文件已经是「读出来判断要不要合并」，改成「读出来判断要不要擦」并不更安全——用户手写了一条同路径挂载时，擦掉就是丢配置。
- 真正需要摘挂载的时机只有卸载（文件即将不存在），那正是 `scrubOwnedConfig` 已经覆盖的路径。

## 为什么删掉整个 `statusPayload` 钩子

去掉 `settings` 后，Pi 想输出的字段与共享核心的默认 payload（`installer-core.mjs:2491-2500`）逐字段同序。留一个只为复述默认值的钩子是噪音；`status --json` 的唯一非人类消费者（CLI 升级链）根本不读它。

## 测试形态

擦除类用例不再依赖 install 先写出挂载：直接在临时目录预置旧版安装器会生成的
`settings.json`，再跑 `uninstall`。这样用例描述的是「存量机器上的卸载」，而不是
「本次安装的逆操作」。

## 备选方案

- **install 时顺手摘掉旧挂载**：否决。install 从此要在升级路径上改写用户配置文件；
  用户手写一条同路径挂载时会被当成「本工具的旧残留」摘掉，丢的是用户配置。残留本身
  无害（Pi 去重），唯一需要摘挂载的时机是卸载，`scrubOwnedConfig` 已覆盖。
- **保留写入、只在文档里注明可选**：否决。混合所有权文件的维护成本（键级合并、非法
  JSON、数组顺序、幂等）全在写入一侧；写一个 Pi 不需要的文件，换来的只是「看起来和
  旧版一致」。
- **`status --json` 保留 `settings` 字段做向后兼容**：否决。唯一的机器消费者（CLI 升级链）
  不读 status，字段只剩给人和脚本看；新语义下它恒为「present 取决于用户有没有这个
  文件」，是噪音。
- **连 uninstall 的擦除一起删，让 Pi 自己容错**：否决。存量机器上有旧安装器留下的
  挂载，卸载后它指向已删除的文件，Pi 每次启动都会报扩展加载失败。
- **新增 `prune-settings` 子命令**：否决。没有独立需求；需要摘挂载的时机只有卸载，
  再开一个入口只是多一条要测试和写文档的命令。
