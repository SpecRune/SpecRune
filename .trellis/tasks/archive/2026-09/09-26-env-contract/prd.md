# PRD：环境变量继承契约——审计表与守护测试

## 背景

`097f3ef` 事故：扩展注入的 `SPECRUNE_REPO` 经环境透传进入 `go test` 子进程，测试内
repoRoot 被劫持、对真实仓库执行了 uninstall。这是**一类**风险而非孤立 bug：core 与
扩展读取的环境变量没有统一契约，哪些必须剥离、哪些必须透传全靠口口相传。

已确认的读取点（`os.Getenv`/`os.LookupEnv`）：`SPECRUNE_REPO`、`SPECRUNE_CONSOLE_ADDR`、
`SPECRUNE_NO_DAEMON_SPAWN`、`SPECRUNE_BIN`、`SPECRUNE_CONTEXT_ID`、`TRELLIS_CHANNEL_*`、
`TRELLIS_ALLOW_HOMEDIR`、`TRELLIS_ALLOW_DIRTY_UNINSTALL`、`TRELLIS_DEV`（EnvDeveloper），
以及 mem 读的宿主原生变量（`HOME`/`APPDATA`/`XDG_DATA_HOME`/`OPENCODE_DB`/`DEVIN_DB_PATH`/
`PI_CODING_AGENT_DIR*`）和仅测试用的（`MEM_CASE_CORPUS`/`MEM_TIME_CORPUS`/
`MEM_ALLOW_ANY_TZ`）。扩展侧 `.pi/extensions/specrune/index.ts:247` 以
`{...process.env, SPECRUNE_REPO: root}` 全量透传，`:539` 向 bash 命令注入
`SPECRUNE_CONTEXT_ID`。

## 需求

1. **契约表入需求规格**（新增顶层节，编号只追加）：每个变量一行——名称、读取点、
   分类、继承语义说明。分类四种：
   - `strip-in-test`：测试进程必须剥离（防劫持，如 `SPECRUNE_REPO`）；
   - `propagate`：跨进程必须透传（语义依赖，如 `SPECRUNE_NO_DAEMON_SPAWN`）；
   - `test-only`：仅测试注入使用；
   - `host-native`：宿主 OS/其它工具的原生变量，按需读取不剥离。
   扩展侧注入行为（`SPECRUNE_REPO` 覆盖、`SPECRUNE_CONTEXT_ID` bash 注入与
   `:247` 全量透传备注）一并写入，TS 侧无测试设施，文档化即可。
2. **Go 守护测试**：扫描 `core/` 下 `.go` 源码中的 `os.Getenv("<NAME>")` /
   `os.LookupEnv("<NAME>")` 字面量，出现契约表之外的变量名即失败，报错文案指引
   「先补契约表再新增读取」。表驱动，契约表用 Go 常量映射表达并与规格节互引。
3. **规格先行**：先追加需求规格节，再落测试。

## 非目标

- 不改任何运行时行为（本任务只加文档与测试）；
- 不为 TS 扩展建测试设施；
- 不重构 `:247` 的全量透传（只记录风险备注）。

## 验收标准

1. `go test ./...`（core/ 下）全绿。
2. 守护测试覆盖 core 内现存全部环境变量读取点，逐一可归入契约表。
3. 临时在测试夹具中加一个未分类的 `os.Getenv("FOO_BAR")`，守护测试变红。
