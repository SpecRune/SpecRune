# 命名核查记录

> 从 [engineering.md](./engineering.md) 拆出；Go 工程约束与迁移见 req:engineering#go-engineering-constraints。

## 命名核查记录 {#naming-review}

**结论：采用 `SpecRune`。** 需同步的命名面：Go module 路径与可执行文件名 `specrune`、运行时目录 `.specrune/.state/`、npm 扩展包名。上游遗留名只保留在 import 识别面（旧根目录、journal 标记、上游文件/二进制前缀等），字面量集中在一处，其余位置不点名。协议名与内部命名已全部 specrune、**无兼容层**：`SPECRUNE_*` 环境变量与 `<!-- specrune-hook-injected -->` 哨兵只认新名，不回退旧名（req:engineering#metadata-rename-contract）；`hook-serve` 是唯一常驻进程入口（req:architecture#injection-bridge-process-shape）。

弃用 `SpecForge`（赛道内已被通用化、npm scope 被占）与其余候选的实测记录留在任务归档。

验证：go test ./internal/specrune（遗留名集中与哨兵/环境变量断言）。
