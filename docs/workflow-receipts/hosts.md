# Pi 与 OpenCode 工作流联调

## 离线核对

在 SpecRune 源码根目录用 Node.js 重放两份脱敏样例，无需宿主、CLI 或账号。

```sh
node npm/cli/test/workflow-receipts/replay.mjs npm/cli/test/workflow-receipts/pi-v1.json npm/cli/test/workflow-receipts/opencode-v1.json
```

[Pi 样例](../../npm/cli/test/workflow-receipts/pi-v1.json) 有 14 条事件，四次工具成功、一次失败。[OpenCode 样例](../../npm/cli/test/workflow-receipts/opencode-v1.json) 有 12 条事件，三次成功、一次失败。两端都只有一条 `2.2` 指南，最后一次工具执行 `exit 7`，随后会话停止。脚本逐个切分事件，核对快照和增量重放一致。标识、任务名和时间已替换。

两份样例中，第 2 条开始执行工具，第 3 条才绑定任务。第 4 条结果的 `beginSeq` 仍为 2，不能算到新绑定的任务上。多会话、撤权、评审、完成和拒绝上报的合成示例见 [v1.json](../../core/internal/cli/testdata/e2e/workflow-receipts/v1.json)，合并规则见[读取契约](README.md)。

## 版本与入口

实测环境为 macOS arm64，使用本地打包的 SpecRune `0.18.1-local.12`，尚未发布。宿主、工具和 CLI 实际运行，模型回复由本机回环服务按脚本提供。插件不会自动续轮。

| 宿主 | 原生入口 | 受管入口与实测结果 |
| --- | --- | --- |
| [Pi 1.6.0](../../plugins/pi/README.md) | 用 `pi install ./package -l` 加载解包目录，全局省略 `-l`。项目须受信任 | `specrune-pi install`。两种入口均验证项目和全局加载，覆盖 31 组场景 |
| [OpenCode 2.6.7](../../plugins/opencode/README.md) | 将解包目录的绝对文件 URL 加入项目 `opencode.json` 的 `plugin` 列表，宿主从 `./server` 加载 `setup` | `specrune-opencode install` 已验证项目和全局加载。含原生入口和旧版对照共 17 组场景 |
| OpenCode 1.18.13 | 加载器要求旧式 `server()`，与当前入口不兼容 | 安装成功、宿主退出码 0 仍可能加载失败。可升级至已验证的 2.6.7 |

每端选一个入口。原生包需要已有的 SpecRune 项目和独立 CLI。受管安装默认按项目，全局加 `-g`，同时部署共享技能和角色。两端均验证过重复安装、更新、停用和卸载。新版入口并存时只注入一次，旧版副本仍可能冲突。

另有两组双端并发实测，分别在同一工作树绑定不同任务、在关联工作树绑定同名任务。按 `repo` 和 `worktree` 隔离窗口，按 `host`、`session` 和 `run` 区分运行，按 `taskRef` 和 `generation` 区分任务。两端共核对 40 个非空窗口（含单会话样例）、535 条事件和 575 个增量分界点。

Codex 和 DSH 仅回归既有接口。基线已移除 Claude Code 适配器，本次未新增。

## 在下游项目核对

1. 从宿主的原生包配置或对应安装器的 `status` 确认**已安装**。让宿主通过 PATH 或 `SPECRUNE_BIN` 找到可信 CLI。
2. 临时设置 `SPECRUNE_PLUGIN_DEBUG=1`，重启宿主，在启用的项目中发送一条消息。首轮日志出现 `注入 STABLE` 和 `注入易变段`，可确认插件**已加载**并连通 CLI。检查后关闭调试，分享日志前去掉路径和会话标识。
3. 在同一主会话的 shell 工具中对可启动的测试任务执行 `specrune task start <任务>`，再执行 `specrune task current --json` 核对绑定。另起一次工具调用执行 `exit 7`，等待宿主结束本轮。
4. 在 SpecRune 源码根目录运行以下命令，将 `/path/to/project` 换成刚才的项目根目录。[读取脚本](../../npm/cli/test/workflow-receipts/read.mjs) 只调用 `workflow.read`，无需会话身份。

```sh
node npm/cli/test/workflow-receipts/read.mjs "/path/to/project"
```

| 状态 | 在窗口中核对 |
| --- | --- |
| 已绑定 | `bind` 给出会话和任务。单凭绑定无法判断工具是否在运行 |
| 活动 | 当前运行的 `active` 尚未到 `expiresAt`，且未停止或撤权。即使没有新事件，90 秒后也要让这条信号失效 |
| 工具成功或失败 | 同一代窗口内按 `beginSeq` 找到 `begin`，核对会话和 `operation`。查看 `end.outcome` 的 `succeeded` 或 `failed`，退出 7 应为 `failed` |
| 任务完成 | 核心的 `finish` 确认任务完成。`guide` 只表示读到指南，评审结论另看 `review.verdict` |
| 停止 | `stop` 事件表示宿主停止当前运行。断连后缺少停止信号时按活动到期时间处理 |
| 撤权或取消 | `end.outcome=revoked` 终止该会话的当前运行。`end.outcome=canceled` 表示该次工具被取消 |
| 未知 | 身份不明、结果缺失、`end.outcome=unknown` 或窗口不可读时保留未知。后台启动和子代理派发不能证明执行成功 |

只有主会话身份和工作树明确，且 `session.context` 成功返回 `protocol=1` 和 `workflowReceipts=1` 时，插件才上报。旧 CLI 或插件可以继续原有上下文流程。缺少回执能力时回退到只读任务快照，不补造活动或重试工具。

## 停用与回滚

项目根放置 `.specrune-disabled` 可停用自动注入和上报。回滚原生入口时，Pi 用同一来源执行 `pi remove ./package -l`（全局省略 `-l`），OpenCode 仅移除新增的配置项。受管安装按原范围执行 `specrune-pi uninstall` 或 `specrune-opencode uninstall`，全局加 `-g`。重启宿主复核，若仍有注入，检查是否还保留另一入口。
