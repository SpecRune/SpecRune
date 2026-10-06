# workflow --marketplace 恒不可用 flag 的处置

## Goal

`specrune workflow --marketplace` 与 `-m` 被声明并读取，但唯一用途是触发硬错误
「离线构建不可用」（`core/internal/cli/workflow.go:41-43`）——功能恒不可用。

## 裁决：删除

| 证据 | 出处 |
|---|---|
| marketplace 明确不做、不在范围 | 需求规格 §3-12「外部 marketplace 模板源不在范围内（§6.2）」；功能对比 §6「**有意不做**（§6.2）」 |
| flag 不在 usage 宣传 | `workflow` 裸调用输出是手写用法文本，无 --marketplace（本次复核） |
| 零测试锁这个错误 | `workflow_test.go` 无 marketplace 断言（本次复核） |
| 报错接管方已存在 | `cmdWorkflow` 用 stdlib `flag.FlagSet`（非 parseArgs），未定义 flag 天然报错 `flag provided but not defined` + stdlib 用法清单；退出码 **1**（stdlib flag 命令解析错误契约，cli-command-surface 退出码表明载，实测复核） |

保留选项（写明「永远不可用」）被现有事实削弱：规格已写明不在范围，flag 无额外信息
价值。删除后误用走 stdlib 报错 + 用法清单，自我纠错闭环仍成立（§14.2）。删除是
既有约定的去重，不是新决策。

## Requirements

1. 删 `--marketplace` / `-m` 两处声明与 ：41-43 的错误分支；:26 的注释改为一句
   「marketplace 有意不做（§6.2 / §3-12），故此处无此 flag」防止被当遗漏补回。
2. 加断言：`workflow --marketplace x` → 退出码 1（stdlib 未定义 flag 路径），锁住
   裁决防复活；落既有 workflow 测试所在文件（无 workflow_test.go）。
3. 规格同步：`cli-command-surface.md` workflow 命令行若列了这两个 flag 则删；功能对比
   :283 行「处置中」改为已删标注。
4. 需求规格 §3-12 无需改动（「不在范围内」仍然为真）；归档时决策回写记裁决。

## Acceptance Criteria

- [x] 两 flag 零残留（rg）
- [x] `workflow --marketplace x` → 退出码 1，输出含 stdlib 用法清单
- [x] 断言测试存在且绿；变异验证（临时加回声明 → 断言红；还原绿）
- [x] cli-command-surface 与功能对比同步，`specs --check` 退出码 0
- [x] `cd core && go test ./... -count=1` 全绿，`golangci-lint run ./...` 0 issues

## 非目标

- 不实现 marketplace。
- 不统一 parseArgs 与 stdlib flag 的未知 flag 行为（两套解析器契约不同是既有现状）。
