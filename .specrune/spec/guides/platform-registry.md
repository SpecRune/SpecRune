# 平台边界：运行时身份留在 CLI，安装归插件

> 平台安装层已从 CLI 移除。本文只保留 CLI 运行时身份契约与 CLI/插件职责边界；安装器实现和测试以 `plugins/`、`npm/cli/lib/` 为准。

## 职责边界 {#scope-and-triggers}

CLI 负责核心资产：`.specrune/` 骨架、技能共享根、工作流、任务/会话/记忆/规范、注入桥、`doctor`、`update`/`uninstall`/`prune`；另保留运行时身份探测（环境变量、shell 票据、可执行路径）和升级时允许取用的安装器 adapter→包名信任白名单。CLI 不应按平台执行安装/卸载/模板落位；宿主运行时 glue 与安装器归 `plugins/` 和各安装器包，安装器共享编排在 `npm/cli/lib/installer-core.mjs`，stage 时复制进插件包 `lib`。插件的安装、卸载、状态命令统一调用整机 CLI 的 `skills install|remove|status --adapter <adapter> --scope <实际 scope>`；project 缺工作流文件时先调 CLI `init`，失败则不写宿主文件。CLI 不在插件包内，安装期解析共享 CLI，只有交互且非 CI 可补装，否则给命令并非零退出，不能半装。首次无参数安装默认 scope 与重复安装/跨 scope 互斥规则由各安装器实现；切 scope 必须先走卸载，不手删宿主目录。DSH 组合包由 DSH 插件管理器管理，不走 npx 安装器白名单。

验证：go test ./internal/cli（职责边界与白名单断言）。

### Pi：扩展由宿主自动发现 {#pi-auto-discovery}

Pi 安装器只落自动发现目录的 extensions/ 与 agents/，不安装 prompts，也不写入 Pi 的 settings 配置：install 对该文件零接触，status/dry-run 不提它；agents 文件照常落盘但不由安装器声称会被宿主自动加载。旧状态登记且未改动的 prompts 文件由共享安装核心按哈希退休，改过的保留并告警，`--force` 才删除。uninstall 只摘除自己旧版留下的挂载键，不能误删用户键，只有状态或磁盘上确实存在本工具旧 prompts 文件作证据时才摘 prompts；互斥检测只看旧版扩展挂载。

验证：node --test plugins/pi/test/install.test.mjs（Pi 安装器零接触与卸载断言）。

### OpenCode 与 DSH：不安装或注册工作流命令 {#no-workflow-commands}

OpenCode 安装器管理插件、代理和专用目标技能。全局安装和状态查询从指定项目向上查找 OpenCode 会加载的 `.opencode/` 资产，报告最近的冲突目录。未指定项目或只指定全局配置根时，从调用目录开始。Git 根和工作流文件不截断查找。安装器不安装工作流命令。旧状态登记且未改动的命令由共享安装核心按哈希退休，无状态或用户同目录文件不动。DSH 插件保留宿主桥、技能注册与自带 `specrune-goal`，不注册 `specrune-start` / `specrune-next` / `specrune-finish-work` 命令。共享技能是唯一工作流入口，由宿主原生技能能力或自然语言触发。

验证：node --test plugins/opencode/test/install.test.mjs plugins/dsh/test/package.test.mjs 与 `go test ./internal/cli`（宿主工作流命令防回归）。

### 安装器包名 {#installer-package-names}

提示与文档中的安装器包名只能取白名单（opencode/pi/codex）；命令占位符用 `<包名>`，不用 `<host>`/`<adapter>`。`dsh` 是标准组合包，不是 npx 安装器；提示必须与白名单同源。

验证：go test ./internal/cli（`installerPackageNames` 白名单同源断言）。

## 运行时身份 {#signatures}

`SPECRUNE_PLATFORM` 权威；未设置时按各平台自己的 `*_PROJECT_DIR` 探测（不登记共享兼容别名），再退化到可执行路径点目录名；认不出返回空串，不猜。会话键大小写映射走 `jscompat.LowerCase`，是落盘格式一部分。环境同时出现多个不同身份时拒绝猜测并要求 `--context-key`。

验证：go test ./internal/cli（`TestDetectPlatformFullCaseMapping`、`TestDetectPlatformEnvPrecedence` 与优先级断言）。

## `platforms` 命令 {#platforms-command}

只报告当前检测到的宿主：文本显示检测值或“未知”，JSON 输出 `platform`（未知为空串）与 `detected`。不读安装清单、不列安装器、不判断已安装平台。

验证：go test ./internal/cli（`platforms --json` 输出与未知值断言）。

## 已删除的安装面 {#removed-install-layer}

平台注册表、平台模板表、结构化宿主文件安装/清理、init 的平台选择参数和 doctor 的旧插件字段均已删除，不要在 CLI 恢复。旧项目宿主文件由对应插件安装器或手工清理。

验证：人工审阅（已删安装面声明；行为由 CLI 命令面测试覆盖）。

## 校验与错误矩阵 {#validation-error-matrix}

环境身份冲突报错并要求显式 context key；所有探测未命中返回空串且命令明确显示未知；插件未安装不阻止 CLI 识别当前宿主，注入链由插件负责。

验证：go test ./internal/cli（环境冲突报错与未知平台空串断言）。

## 验证方式

`验证：go test ./internal/cli`（平台探测优先级、完整大小写映射、环境冲突与 `platforms --json` 测试，如 `TestResolveEffectivePlatformDispatchMatrix`）。
