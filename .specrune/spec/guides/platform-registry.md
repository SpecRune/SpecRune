# 平台边界：运行时身份留在 CLI，安装归插件

> 平台安装层已从 CLI 移除。本文只保留 CLI 运行时身份契约与 CLI/插件职责边界；安装器实现和测试以 `plugins/`、`npm/cli/lib/` 为准。

## 职责边界 {#scope-and-triggers}

CLI 负责核心资产：`.specrune/` 骨架、技能共享根、工作流、任务/会话/记忆/规范、注入桥、`doctor`、`update`/`uninstall`/`prune`；另保留运行时身份探测（环境变量、shell 票据、可执行路径）和升级时允许取用的安装器 adapter→包名信任白名单。CLI 不应按平台执行安装/卸载/模板落位；宿主运行时 glue 与安装器归 `plugins/` 和各安装器包，安装器共享编排在 `npm/cli/lib/installer-core.mjs`，stage 时复制进插件包 `lib`。插件的安装、卸载、状态命令统一调用整机 CLI 的 `skills install|remove|status --adapter <adapter> --scope <实际 scope>`；project 缺工作流文件时先调 CLI `init`，失败则不写宿主文件。CLI 不在插件包内，安装期解析共享 CLI，只有交互且非 CI 可补装，否则给命令并非零退出，不能半装。首次无参数安装默认 scope 与重复安装/跨 scope 互斥规则由各安装器实现；切 scope 必须先走卸载，不手删宿主目录。DSH 组合包由 DSH 插件管理器管理，不走 npx 安装器白名单。

验证：go test ./internal/specrune ./internal/cli（职责边界与白名单断言）。

### Pi：扩展与 prompts 由宿主自动发现 {#pi-auto-discovery}

Pi 安装器落在自动发现目录的 extensions/prompts 不再写入 Pi 的 settings 配置：install 对该文件零接触，status/dry-run 不提它；agents 文件照常落盘但不由安装器声称会被宿主自动加载。uninstall 只摘除自己旧版留下的挂载键，不能误删用户键，只有确实存在本工具 prompts 文件时才摘 prompts；互斥检测只看旧版扩展挂载。

Pi 原生包和受管安装共用扩展。原生包声明扩展和带前缀的命令模板，由宿主自行管理包来源和信任。受管安装保留角色文件和共享技能的既有落位。多个新版入口并存时，同一宿主加载周期只注册一次。重载后和其他独立宿主仍能正常注册。项目不受信任或已停用时不投递观察。实际加载、工作流能力和任务绑定分别验证。来源为 `12-26-pi-plugin-events`。

验证：node --test plugins/pi/test/package.test.mjs plugins/pi/test/install.test.mjs plugins/pi/test/workflow.test.mjs（安装归属、原生声明、事件与能力降级）。

### OpenCode 原生和受管入口 {#opencode-server-entry}

原生包的 `exports["./server"]` 导出与受管插件共用入口和插件 ID。安装器只报告所管理的文件和版本适用范围。实际加载由宿主会话验证，同一会话注入不能因入口并存而重复。

优先在单次 shell 执行的环境传递真实会话身份，保留命令原文。宿主提供的消息及工具调用标识只能在对应会话内关联。兼容票据不得替显式身份重新选择任务。工作流观察以当前工作树和主会话为界，shell 成功需有终态和成功退出码。后台启动、子代理派发、取消及缺少结果均不表示执行成功。来源为 `12-26-opencode-plugin-events`。

验证：node --test plugins/opencode/test/package.test.mjs plugins/opencode/test/install.test.mjs plugins/opencode/test/workflow.test.mjs（包入口、安装诊断、并发会话与结果）。

### 四端 Goal 入口 {#host-goal-entry}

宿主专属 `specrune-goal` 随插件提供，保留共享技能清单。Pi 原生包声明技能目录，OpenCode 原生插件在宿主支持技能注册时才添加缺失条目。两端受管安装按原有归属规则管理技能文件。普通聊天事件和活动回执不得启动共享驱动。宿主原生目标继续使用原调度器，跨轮按项目模板的步骤标题和正文定位复审与修复，避免把普通流程的编号套在 TDD 上。详见 req:guides/agent-plugin-contract#goal-guard。来源为 `12-27-goal-hosts`、`12-27-goal-workflow-fit`。

修改 Pi 或 OpenCode 的 Goal 技能时，同步本仓库对应的项目副本。包、受管安装和从本仓库直接加载的正文必须一致。此约定只针对本仓库已跟踪的两份文件，不能据此更改用户安装。来源为 `12-27-goal-delivery-contract`。

验证：node --test plugins/pi/test/package.test.mjs plugins/pi/test/goal.test.mjs plugins/opencode/test/goal.test.mjs plugins/dsh/test/goal-host-contract.test.mjs npm/stage.test.mjs。

### 安装器包名 {#installer-package-names}

提示与文档中的安装器包名只能取白名单（opencode/pi/codex）；命令占位符用 `<包名>`，不用 `<host>`/`<adapter>`。`dsh` 是标准组合包，不是 npx 安装器；提示必须与白名单同源。

验证：go test ./internal/cli（`installerPackageNames` 白名单同源断言）。

## 运行时身份 {#signatures}

`SPECRUNE_PLATFORM` 权威；未设置时按各平台自己的 `*_PROJECT_DIR` 探测（不登记共享兼容别名），再退化到可执行路径点目录名；认不出返回空串，不猜。会话键大小写映射走 `jscompat.LowerCase`，是落盘格式一部分。环境同时出现多个不同身份时拒绝猜测并要求 `--context-key`。

验证：go test ./internal/specrune ./internal/cli（`TestDetectPlatformFullCaseMapping`、`TestDetectPlatformEnvPrecedence` 与优先级断言）。

## `platforms` 命令 {#platforms-command}

只报告当前检测到的宿主：文本显示检测值或“未知”，JSON 输出 `platform`（未知为空串）与 `detected`。不读安装清单、不列安装器、不判断已安装平台。

验证：go test ./internal/cli（`platforms --json` 输出与未知值断言）。

## 已删除的安装面 {#removed-install-layer}

平台注册表、平台模板表、结构化宿主文件安装/清理、init 的平台选择参数和 doctor 的旧插件字段均已删除，不要在 CLI 恢复。旧项目宿主文件由对应插件安装器或手工清理。

验证：人工审阅（已删安装面声明；行为由 CLI 命令面测试覆盖）。

## 校验与错误矩阵 {#validation-error-matrix}

环境身份冲突报错并要求显式 context key；所有探测未命中返回空串且命令明确显示未知；插件未安装不阻止 CLI 识别当前宿主，注入链由插件负责。

验证：go test ./internal/specrune ./internal/cli（环境冲突报错与未知平台空串断言）。

## 验证方式

`验证：go test ./internal/specrune ./internal/cli`（平台探测优先级、完整大小写映射、环境冲突与 `platforms --json` 测试，如 `TestResolveEffectivePlatformDispatchMatrix`）。
