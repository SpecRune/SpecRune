# Codex 安装预检

在已安装 SpecRune 的项目中运行：

```bash
specrune doctor
specrune doctor --json
```

当安装清单标记 Codex，或项目 Hook 文件包含 `specrune codex-hook` 时，
doctor 自动检查 `.codex/hooks.json`。只有用户自有 `.codex/` 配置的项目不会
因为目录存在就被当作已安装；没有任务目录也会检查 Codex 安装。

## 检查结果

| 情况 | 输出与退出码 |
|---|---|
| Hook 文件缺失、不可读、JSON/必要结构损坏 | errors，退出 1 |
| 三个事件缺少自有命令，或自有 handler 的 type 不是 command | errors，退出 1 |
| 当前 PATH 找不到可执行的 specrune | errors，退出 1 |
| matcher 与内嵌模板不同 | warnings，退出 0；只说明模板漂移，不判断自定义正则是否有效或等价 |
| 同事件重复自有命令、额外事件注册自有命令 | warnings，退出 0 |
| 静态配置正常 | 保留检查范围与宿主信任提示，退出 0 |

文本与 JSON 使用相同退出码。`--fix` 不修改 Codex 的 Hook 文件、安装资产或清单；
它原有的 research 证据卡补全功能保持不变。邻接用户命令不会被计入自有注册。

## 检查边界

预检只查项目文件和当前进程的 PATH，不执行 Hook 或 PATH 中的二进制，
也不读取全局配置。找到可执行文件不代表其版本兼容，当前终端 PATH 也可能
与 Codex 宿主不同。自有命令按安装器既有规则精确识别；用户自定义 wrapper、
绝对路径命令和 inline TOML 不在这次检查范围内。

每次检查都会提示 **宿主信任/启用状态未验证**。在 Codex `/hooks` 中审阅当前定义；
静态结果不能代替项目层和 Hook 定义的信任确认。信任规则见
[Codex 官方 Hook 文档](https://learn.chatgpt.com/docs/hooks)。

## 本轮验证（2026-10-18）

基线 `6c03ad7`，Linux 本机执行。旧二进制在一个新建 Codex 项目、空 PATH 下
返回 `ok: true` 且无提示；当前源码构建的二进制对同一夹具返回 PATH 错误，退出 1。

当前二进制通过 7 个 CLI 场景：正常配置、空 PATH、缺失受管 Hook 文件、matcher
漂移、`--fix` 不改 Hook/清单、坏 JSON、无 tasks 时仍检查 PATH。
单元测试还覆盖所有权识别、缺失事件、错误 type、重复/额外注册、输出顺序、
不可执行文件、文本/JSON 同码，以及可运行哨兵命令未被执行。

- 聚焦测试与独立复核通过。
- 全量 `go test ./...`、非缓存规格门禁、`golangci-lint run ./...` 通过。
- `go fix -diff ./...` 在 25 个未修改的存量文件上给出建议，退出 1；本次改动文件无建议。
- 测试与 CLI 夹具均隔离于临时目录；未修改用户的 Hook 信任配置。

运行命令、二进制 hash、案例输出及检查结果见
[验收证据](codex-install-preflight-evidence.json)。

### 重跑回归

在 `core/` 下执行，先清除外层会话可能注入的环境变量：

```bash
env -u SPECRUNE_REPO -u CODEX_THREAD_ID -u TRELLIS_CONTEXT_ID \
  -u CLAUDE_CODE_SESSION_ID -u DSH_SESSION_ID \
  go test ./internal/trellis ./internal/cli -run '^TestDoctorCodex' -count=1
```

真实 CLI 可在临时目录用当前构建执行 `init --codex --developer preflight-test --json`，
再分别运行 `doctor` 与 `doctor --json`。通过绝对路径调用二进制并将 PATH 指向空目录，
即可重现命令不可用案例。不要在实际工作项目中删改 Hook 文件来模拟故障。
