# 命令面契约（`internal/cli`）

> 具体命令、函数位置、错误表和测试实现以 `core/internal/cli` 源码与测试为准；本文只保留命令面必须遵守的行为契约。

## `--json` 绕过样式层：纪律不是机制 {#json-bypass-discipline}

`--json` 分支必须在输出 JSON 后立即返回，不能触碰 `a.ui()` 或继续打印人类文本，否则消费方会静默解析失败。运行时没有强制隔离；`json_style_test.go` 的检查点表和 AST 扫描源码双向比对，新增或改变 JSON 出口必须补齐表项。不要直接读写 `bools["json"]` 绕过 `boolFlag`；只声明不读取的 `--json` 也由测试拦住。

验证：go test ./internal/cli（`TestJSONCheckpointTableMatchesSource`、`TestJSONCheckpointCountsMatchSpec`、`TestJSONFlagDeclarationsHaveReaders`）。

## 输出体积与 brief 默认 {#output-budget-discipline}

列表/检索命令默认给简要视图；完整视图用 `--verbose`、`--all`、`--full` 等显式出口。默认文本超过 4KB 时完整内容写入报告文件，屏幕只留摘要和路径；`--json`、`--verbose` 不受屏幕预算截断。退出码与输出形态无关，预算实现由 `core/internal/cli/brief_output_test.go` 等测试守护。

验证：go test ./internal/cli（brief 输出预算与报告文件断言）。

## 退出码映射全表 {#exit-code-table}

`App.Run` 按自上而下顺序判定：无参数、帮助、版本 → 0；未知根命令 → 2；成功 → 0；`*UsageError` → 2；`*silentExit` → 返回其 code 且不打印；其他错误 → 1。命令的退出码语义必须有明确契约，不能依赖碰巧实现；`--json` 与文本退出码必须相同。用法错误必须写在 `requireRepo` 等环境检查之前：用法有误退 2，环境不对退 1。见 req:task-validate-contract#house-rule-exit-code。

验证：go test ./internal/cli（退出码映射与用法错优先断言）。

### 语义判断入口契约 {#decide-contract}

`specrune decide` 默认关闭、只读提示，不修改任务、规格、门禁或工作流，也不进入联网 hook；用户级配置是唯一开关，关闭时不读凭据、不解析余项、不联网。启用后配置与阈值键集合封闭，非法配置、缺凭据、审计失败等都必须沿 `fallback` 安全降级并保留诊断；stderr 诊断不得回显配置值或凭据。只有 `accepted` 可作为建议输入，`answers` 仅诊断不能绕过顶层 outcome；它不代表验收已满足，也不改变验收标准。输入必须是有效 UTF-8 文本并受文件大小上限约束；输出含 schema/outcome/reason/threshold/model/pack/audit 信息，审计文件不得保存原文、凭据或响应体。用法错误退 2，非仓库/读文件失败退 1，其余退 0；五入口共享同一份组帮助并遵循 JSON 检查点。

验证：go test ./internal/cli（decide 入口契约与退出码断言）。

## `parseArgs` 契约 {#parse-args}

`parseArgs` 手写而不用 `flag` 包，因为标准 `flag` 遇到第一个位置参数就停止解析选项，无法支持 `task create <title> --slug x`。契约：选项可出现在任意位置；`--` 之后全部是位置参数；裸 `-` 是位置参数；`---foo` 与 `--foo` 同形；`--key=value` 支持；短布尔选项可聚合；未声明的选项不报错，可能取值或变布尔；布尔与取值的区分完全由调用方 `boolFlags` 声明；`--offset -5` 这类负数值不被当作旗标；重复选项 `flag()` 取最后一个、`multi()` 保留全部；`arg(i)` 越界返回空串不报错。`boolFlag` 识别 `true`、`yes`、`1`、`on` 折叠；`raw()` 区分未出现与显式空串，只认 `flags`，需和裸布尔形态一并校验。新增命令必须把取值旗标声明完整，漏声明会吃掉下一个 token 且不报错。行为锁定见 `core/internal/cli/cli_input_surface_test.go`、`help_test.go`。

验证：go test ./internal/cli（parseArgs 输入面锁定测试）。

## 仓库定位链 {#repo-location-chain}

优先级：`--repo` → `SPECRUNE_REPO` → 从当前目录向上寻找 `.specrune/`。找不到时 `requireRepo` 返回普通错误（退出码 1）并带绝对路径；`workflow`、`platforms` 也复用同一链。`init` 是唯一例外：只使用当前目录，避免把脚手架写进祖先仓库。用法校验先于环境探测，否则 agent 会先 cd 再重试。见 req:core/error-handling#error-layering。

验证：go test ./internal/cli（仓库定位链优先级与 init 例外断言）。

## 三条 stdlib `flag` 命令 {#stdlib-flag-commands}

`upgrade`、`platforms`、`workflow` 经 `parseFlagSet` 接入帮助与解析错误，帮助必须无副作用地短路。已知差异：这三条未定义 flag/位置参数处理与手写解析路径不完全一致（当前用法错退出码为 1 而非 2），登记为待裁决，不在本文改变。

验证：go test ./internal/cli（`TestStdlibFlagCommandsPositionalArgs`）。

## 外部命令与网络 {#external-commands-network}

CLI 的网络调用仅限升级/发布链，查询、下载、校验、替换任一步失败都必须保持现有二进制字节不变，且不设自动回滚。确认型破坏操作在非交互 shell 中必须拒绝并要求显式同意，不能默认同意。子进程遵守三条纪律：隔离设置在 `Start()` 前完成；绝不给自身进程组发信号，不确定时只杀直接子进程；超时设置 `WaitDelay` 并把宽限归一成超时且保留已捕获输出，共享输出缓冲必须并发安全。具体实现与测试见 `core/internal/cli`、`core/internal/specrune/git.go`、`core/internal/specrune/hooks.go`。

验证：go test ./internal/specrune ./internal/cli（外部命令超时、进程组与确认型操作断言）。

## import 的迁移分流 {#import-routing}

`cmdImport` 先检测：存在 `<root>/.trellis/workflow.md` 走旧根结构化搬迁，否则存在 `.specrune/workflow.md` 走幂等补缺，两者皆无返回普通错误（退出 1）。`--dry-run` 只打印计划不落盘；搬迁前在旧根内全量备份，搬迁后、补缺前完成 journal→逐会话记录转换；`--restore` 回拷旧根备份并清理搬迁产物。详见 req:sessions-memory#journal-to-session-conversion 与 disk-format 迁移规则。

验证：go test ./internal/cli（import 三分流、备份与 restore 断言）。

## 错误报法 {#usage-error-reporting}

用法错误必须优先于环境/仓库定位错误报告（退 2 而不是先报 1）；同一命令的 `--json` 与文本路径退出码一致且都走同一判定。错误文本走 `uiErr`，`silentExit` 永不打印占位错误。

验证：go test ./internal/cli（用法错优先与退出码一致断言）。

## 待裁决 {#open-questions}

- 三条 stdlib `flag` 命令的解析错误退出码 1 与 `parseArgs` 用法错退出码 2 不一致；
- `platforms`/`workflow` 对多余位置参数静默忽略，`upgrade` 显式拒绝；
- `snapshot --full` 声明面大于实际消费面。

本文只记录，不在此裁决；实现变化时同步更新对应测试。

验证：人工审阅（待裁决登记，不可机械判定）。
