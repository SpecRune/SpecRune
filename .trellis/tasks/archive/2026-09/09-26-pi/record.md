# Record: pi 扩展会话身份桥接修复

## 交付

- `083bc67`：tool_call 同时拦截 bash 与 powershell；注入变量名统一为
  Go 侧权威名 `TRELLIS_CONTEXT_ID`；规格 §13.3/§13.4 修订一致；
  `TestPiExtensionSessionBridge` 守护嵌入扩展源码。
- 合并方式：feat/pi-session-bridge 分支在独立 worktree 修复，ff 合并回
  master，worktree 已清理。

## 验证

- `go build ./...` + `go test ./...` 全绿（core/）。
- 端到端：以修复后的注入语法（`$env:TRELLIS_CONTEXT_ID = '…'; specrune …`）
  实测 start → current → finish，全部正常，无降级警告。
- `hasContextExport` 正则行为用提取函数体方式实测 6 例全过。
- npx tsc 对照检查：改动引入的 TS 错误为零（TS2304 曾短暂引入、已修复，
  其余为缺 @types/node 的环境性报错，与改动无关）。
- 安装产物 `.pi/extensions/specrune/index.ts` 与模板哈希一致；
  `bin/specrune.exe` 已按 HEAD 重建。

## 遗留

- pi 扩展在会话启动时加载：修复需**重启 pi 会话**才生效。
- 同期另一会话的 09-26-task-daemon（CLI 用法自发现）尚未提交，其修改
  仍在工作区，本任务未触碰。
