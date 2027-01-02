# 质量规范

> 具体命令清单、工具版本和 CI 步骤以 `Taskfile.yml`、`.github/`、`core/go.mod` 与 `core/.golangci.yml` 为准；本文只保留必须遵守的质量契约和选择依据。

## 规范文件的篇幅预算 {#spec-file-budget}

活规格受单文件与注入预算上限约束，超限是红。预算的目的是保证规范能进入每轮上下文。结论写正文，来历写 `## 附录`；正文只留判据、契约和指向附录的锚点。贴顶时先清理重复或把历史移入附录，不要靠删掉有效判据换空间。判定由 `specs --check` 与 `core/internal/specrune` 的规格预算测试守护。

验证：go test ./internal/specrune ./internal/cli（规格预算与单文件上限断言）。

## 构建与工具链 {#build-toolchain}

仓库唯一入口是根目录 `Taskfile.yml`；Go 命令在 `core/` module 内执行，产物落 `bin/`。静态单二进制、版本号来自 `git describe --tags`，由构建注入。`bin/` 是发版产物，不随工作区更新；验证 CLI 行为必须运行当前源码的构建（`cd core && go run ./cmd/specrune ...`），不能用过期二进制下结论。

验证：go test ./internal/archtest（`TestOnlyOneGoModule`）；构建入口由 `task pr` 的 build 步骤实际执行证明。

## 发布流水线与工具链版本来源 {#ci-version-source}

CI 与本地发布统一复用 `task pr`，不要在多个地方复制步骤清单。Go 版本单一来源是 `core/go.mod`，lint 版本固定在 CI 的 setup action，发布 tag 需要完整历史。平台侧可能没有 required checks 或 fork PR 不执行，因此对要推送的提交在本机跑出的结果才是门禁证据；CI 红叉也可能是额度/审批导致根本没执行，不能为了红叉盲改代码。核对本地与流水线 lint 版本后再判断差异。

验证：go test ./internal/specrune（`TestSpecCheckGateWorkflowsDelegateToTaskPr`：CI 与发布流程统一调 `task pr`）。

### 本地发布 {#local-release}

不可逆发布动作（建 release、推 tag、npm publish）仍由人确认并可走 `Taskfile.yml` 的本地发布任务；它复用同一套检查与构建。不要绕过检查直接发版。

验证：人工审阅（人工确认步骤，不可机械判定）。

## 静态检查：`go fix` 必过 {#go-fix}

`task lint` 必须同时通过 `go fix` 与 `golangci-lint`。`go fix ./...` 命中后应用并全量编译+测试；不支持逐行抑制时只能改写触发模式，并在现场注释说明原因。工具链下限见 `core/go.mod`；现代化改写单独成 `chore:` 提交。

验证：`task lint` 实际执行证明（`go fix -diff ./...` 为门禁）。

## 静态检查：`golangci-lint` 必过 {#golangci-lint}

入口与工具版本见 `Taskfile.yml` 和 CI。linter 集合与豁免只写在 `core/.golangci.yml`；不要静默截断告警或用整包豁免掩盖问题。能补救的错误返回值在代码里显式承担（如 `_ = f.Close()`），只有输出写入这类调用方无法补救的错误才由配置豁免。编译错误先修，再解读 linter 结果。

验证：`task lint` 实际执行证明（golangci-lint 退出码即门禁）。

## 依赖纪律：stdlib 优先 {#dependency-discipline}

直接依赖与版本以 `core/go.mod` 为准；选型判据与既有否决理由见 req:engineering#dependency-selection。新增依赖必须回答 stdlib 为什么不够、维护状态、是否破坏纯 Go 静态构建。不要为了小型一次性交互引入终端框架或重依赖。

验证：go test ./internal/specrune（依赖与导入面约束断言，见 req:engineering#dependency-selection）。

## jscompat 铁律 {#jscompat-rules}

需要 JS 语义（完整大小写映射、UTF-16 码元/偏移、ECMAScript 空白、ISO 毫秒时间、有损 UTF-8）时使用 `internal/jscompat`，不要就地近似。`strings.ToLower` 等近似只有在值域被构造约束为 ASCII 且不流出进程时才安全；不确定时按 req:core/jscompat-primitives#full-vs-simple-mapping 的三问判断。新增“刻意如此”的判断必须有上游或显式决策依据。

验证：go test ./internal/jscompat ./internal/specrune（jscompat 覆盖与近似禁用断言）。

## 注释与文档约定 {#comment-doc-conventions}

非必要不写注释；只在复杂逻辑、模块限制和设计权衡处解释“为什么”，不复述过程、不写变更历史、不留与代码对不上的注释。注释引用符号名而非 `file.go:N`；引用规格用 `req:<file>#<slug>`；行为改动先改规格再改代码，机制变更留决策记录。

验证：人工审阅（书写约定，不可机械判定）。

### 文档按读者分面 {#doc-audience}

文档必须分清读者再下笔：`README.md` 只面向使用 SpecRune 的人（及其宿主 agent），写用户能看到的价值、安装与使用流程，不写源码构建、内部实现指标或贡献流程；贡献与开发流程归 `CONTRIBUTING.md`，宿主安装细节归各插件 README，行为契约归 `.specrune/spec/`。面向用户的操作流程以用户/agent 可做的动作表述，不要求用户手敲 CLI；实现机制与命令细节留在对应文档。

验证：人工审阅（文档读者与表述约定，不可机械判定）。

### `ponytail:` 标记 {#ponytail-marker}

刻意的简化用 `// ponytail:` 说明省掉了什么、代价上限和升级条件；它不是待办清单。

验证：人工审阅（标记约定，不可机械判定）。

## 分支纪律：禁止直接在 master 上提交 {#branch-discipline}

新功能和修复从 master 拉主题分支；规范/文档变更跟所在分支走，不另开分支。发现已在 master 上改完时先切分支再提交。

验证：人工审阅（仓库操作纪律，不可机械判定）。

### 合入 master 走 PR {#merge-via-pr}

分支成果经 Pull Request 合入 master，不做本地合并后直推。建 PR 前在本机跑完检查，确认工作区干净，并把收尾（会话记录、任务归档）提交留在功能分支上；CI 只是留痕，不替代本地门禁。

  - **顺序**（`specrune-finish-work` 技能）：工作提交 → `chore: record session` → `chore(task): archive …`。记录头的 `task:` 靠活跃任务指针解析，归档会清掉指向该任务的会话指针，归档在前则 `task:` 恒为空且命令仍退出码 0。


验证：人工审阅（仓库操作纪律，不可机械判定）。

## 提交前自查 {#pre-commit-checklist}

在仓库根执行 `task pr`，在 `core/` 执行 `gofmt -l .` 与 `go vet ./...`；检查必须针对要推送的那份提交，任何一项红都不建 PR。具体步骤由 `Taskfile.yml` 的 `pr` 任务维护，不在此复制清单。

验证：go test ./internal/archtest ./internal/specrune（`TestOnlyOneGoModule`、`TestSpecCheckGateWorkflowsDelegateToTaskPr`）；CI 与 Taskfile 一致性由 `task pr` 实际执行证明。
