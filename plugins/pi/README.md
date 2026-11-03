# specrune-pi

SpecRune 的 Pi Agent 宿主扩展与安装器。

## 安装

默认装到宿主全局目录（`~/.pi/agent/`），装一次所有项目共用：

```bash
npx specrune-pi install
```

项目级安装只作为例外与回退路径（例如全局目录不可写）：

```bash
npx specrune-pi install --scope project --dir <项目根>
```

安装器写入四类内容：

| 内容 | 位置（global） | 说明 |
|---|---|---|
| `extensions/specrune/index.ts` | `~/.pi/agent/extensions/specrune/` | 逐轮注入与子代理派发 |
| `agents/specrune-*.md` | `~/.pi/agent/agents/` | implement / check / research 子代理 |
| `prompts/specrune-*.md` | `~/.pi/agent/prompts/` | `/specrune-start` 等命令 |
| `settings.json` | `~/.pi/agent/settings.json` | 只合并两条挂载 |

`settings.json` 是混合所有权文件，安装器只增删本工具的条目：

```json
{
  "extensions": ["./extensions/specrune/index.ts"],
  "prompts": ["./prompts"]
}
```

用户的其它键与其它挂载原样保留；非法 JSON 不改并告警；卸载后空数组对应的键
会被删除（与 Go 的 `ScrubPiSettings` 同语义）。

状态写在 `<宿主根>/specrune-install.json`（项目级为
`.specrune/.state/plugins/pi.json`），记录 `{ protocol, version, files }`。
CLI 不读它；它只服务安装器的升级与卸载。`settings.json` 不进 `files`：它走
键级擦除，不能按整文件哈希删除。

## 命令

```bash
specrune-pi install   [--scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-pi uninstall [--scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-pi status    [--scope global|project] [--dir <路径>] [--json]
```

- `--dry-run` 只打印计划，不写盘。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的文件。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从项目级旧装配迁移

旧版 `specrune init --pi` 会写 `<项目>/.pi/`。Pi 同时加载全局与项目级扩展，
两处都在会重复挂 hook、每轮注入两次。在项目里运行：

```bash
specrune doctor --json   # 报告项目级旧文件与 settings 挂载
specrune doctor --fix    # 删除与旧模板哈希一致的文件；改过的保留并告警
```

`doctor --fix` 对 `.pi/settings.json` 用键级擦除，保留用户其它配置；非法 JSON
不动文件。迁移期哈希基准是 CLI 的 Go embed 模板；P5 删除 embed 后改为插件包
自带的 legacy 清单，判据不变。

## 开发

```bash
npm test
```

扩展本体是 `src/extension.ts`，由 Pi 直接加载，无编译步骤。迁移期它与
`core/internal/specrune/piplatform/extension.ts` 逐字节一致，由 Go 测试守住。
