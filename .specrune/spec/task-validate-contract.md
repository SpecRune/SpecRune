# `task validate` 的退出码契约

## house rule：退出码与输出形态无关 {#house-rule-exit-code}

一条命令的退出码只取决于判定结果，`--json` 也不例外。`--json` 改变的是载荷编码，不是判定内容；若只看 JSON 分支打印成功而吞掉非零退出码，脚本看到的“通过”与载荷里的“有问题”就会互相矛盾，且消费方不会主动回头解析载荷。退出码是 agent/脚本唯一机器可读契约。

实现形态：先计算 `code`（有 problems → 1，否则 0）；JSON 或文本分支都完整输出载荷后，仅在 `code != 0` 时返回 `silentExit{code}`，否则返回 nil。`silentExit` 零打印，避免把已输出的清单再渲染成错误噪声。完整判定顺序见 req:core/cli-command-surface#exit-code-table。

验证：go test ./internal/cli（JSON 与文本退出码一致断言）。

## 契约 {#task-validate-contract}

`specrune task validate <任务> [--json]`

- 无 problems：退出码 0；JSON 为 `{"ok":true,"problems":[]}`；文本报告校验通过。
- 有 problems：退出码 1；JSON 为 `{"ok":false,"problems":[...]}` 且清单逐字保留；文本逐条列出并在首行给出计数。
- 缺任务引用：用法错误退出 2，且必须在 `requireRepo` 之前判定；`--json` 不能把用法错从 2 降级。

problems 包含清单校验：坏行（非 JSON 对象、缺 `file`/`path`）和引用不存在文件（只查存在性，不读内容），文本进入同一 problems 数组，不新增载荷字段。载荷字段固定为 `ok` 与 `problems`，不影响 `silentExit` 语义，也不改其他命令退出码。

测试逐格覆盖“有/无 problems × JSON/文本”，同一份 problem 集合两侧退出码一致；缺任务引用在无 `.specrune` 当前目录也要断言为 2。

验证：go test ./internal/cli ./internal/specrune（退出码矩阵与用法错优先断言）。

## 不做 {#task-validate-not-done}

不改 `silentExit` 语义、不增删 `task validate` 参数或载荷字段、不改其他命令退出码、不调整 CI 门禁步骤。

验证方式：`验证：go test ./internal/cli ./internal/specrune`（`task_validate_test.go`、`ops_test.go`）。
