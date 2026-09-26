# pi 扩展会话身份桥接修复

## 问题

pi 会话里 AI 派生的 `specrune task start/current/finish` 全部进入降级模式：
「task finish 依赖会话指针（我这个终端是降级模式）」。会话指针建立不起来，
每轮 workflow-state 都是 no_task。

## 根因（两个叠加缺陷）

1. **Windows 工具名失配**：pi 扩展 `tool_call` 钩子只拦截 `bash`
   （`ev.toolName !== "bash"` 即返回）。Windows 上 pi 的 shell 工具名是
   `powershell`（pi `ToolName` 联合类型：`"read" | "bash" | "powershell" | …`），
   于是在 Windows 上会话身份从不注入。
2. **变量名失联**：扩展注入 `SPECRUNE_CONTEXT_ID`，Go CLI 权威读取名是
   `TRELLIS_CONTEXT_ID`（`trellis.EnvContextID`，上游继承名，§13.3 契约表
   登记）。即便在 POSIX 平台注入成功，CLI 也读不到。

规格 §13.3 写「扩展逐命令 export 注入 TRELLIS_CONTEXT_ID」、§13.4 却写
「SPECRUNE_CONTEXT_ID 通过 bash 前缀注入」——两处矛盾，正是双头实现各做
各的根源。

## 修复方案

统一到 Go 侧权威名 `TRELLIS_CONTEXT_ID`（方案 A）：

- `tool_call` 同时拦截 `bash` 与 `powershell`，按工具注入对应语法：
  - bash: `export TRELLIS_CONTEXT_ID='…'; `
  - powershell: `$env:TRELLIS_CONTEXT_ID = '…'; `
- `hasContextExport` 识别两种前缀，防重复注入。
- PowerShell 单引号转义用 `''`（与 POSIX `'\''` 不同），新增 psQuote。
- `getKey` 的环境兜底读取同步改为 `TRELLIS_CONTEXT_ID`。
- 修改源模板 `core/internal/trellis/piplatform/extension.ts`，安装产物
  `.pi/extensions/specrune/index.ts`（git 忽略）合并后在主检出同步。

Go 侧零改动：不新增读取点，不扩契约表，env_contract_test 不动。

## 验收标准

1. 守护测试：对嵌入扩展源码做定向断言——必须含 powershell 与
   TRELLIS_CONTEXT_ID 注入、不得再出现 SPECRUNE_CONTEXT_ID（TS 侧无测试
   设施，靠 Go 测试钉住，§13.4 惯例）。
2. `core/` 下 `go build ./... && go test ./...` 全绿。
3. 规格 §13.3/§13.4 描述与实现一致（规格先行修订）。
4. 主检出安装产物 index.ts 与模板一致，当前 pi 会话重启后
   `task start` 输出「✓ 当前任务已设为」而非降级。

## 非目标

- 不改 Go 侧身份解析逻辑（ResolveContextKeyFull 顺序不动）。
- 不动 opencode 插件（其 shell 工具名固定 "shell"，无此问题）。
- 不新增 SPECRUNE_CONTEXT_ID 兼容读取（该名字从未被 Go 读过，无存量
  用户依赖）。
