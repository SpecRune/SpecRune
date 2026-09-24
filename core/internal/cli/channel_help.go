package cli

import "fmt"

// channelHelp 打印 channel 子命令的用法。
func (a *App) channelHelp() {
	fmt.Fprint(a.Stdout, `specrune channel — 多 Agent 协作运行时

  通过一份共享的 append-only 事件日志（events.jsonl）来 spawn / 协调 / 打断
  worker agent。日志落在 $TRELLIS_CHANNEL_ROOT/<project>/<channel>/events.jsonl
  （默认 ~/.trellis/channels），多进程同时追加，互斥靠文件系统上的 O_EXCL 锁。

用法:
  specrune channel <子命令> [参数]

channel 生命周期:
  create <name> [--type chat|forum] [--task T] [--labels a,b]
                          [--description D] [--ephemeral] [--force] [--scope S]
                          建立一个 channel
  list [--all] [--all-projects] [--scope S] [--project P] [--json]
                          列出当前项目桶里的 channel
                          （默认隐藏 ephemeral，--all 显示）
  rm <name> [--force]     删除一个 channel（有活着的 worker 时会被拒绝）
  prune [--all|--empty|--ephemeral] [--keep a,b] [--older-than 7d] [--yes]
                          批量清理（默认是 dry-run 预览）

消息:
  send <name> [正文] --as <agent> [--to a,b] [--stdin] [--text-file P]
                          [--delivery-mode M] [--idempotency-key K]
                          追加一条消息，并打印该事件的 JSON
  messages <name> [--from a,b] [--to A] [--kind K] [--since N] [--last N]
                  [--thread K] [--action A] [--raw] [--follow] [--no-progress]
                          回放事件日志（forum channel 无过滤时显示帖子看板）
  wait <name> --as <agent> [--from a,b] [--all] [--kind K] [--timeout 30s]
              [--to A] [--include-progress]
                          阻塞等待下一条匹配的消息；超时退出码 124

worker:
  spawn <name> [--agent A] [--provider claude|codex] [--as W] [--model M]
               [--file P] [--jsonl P] [--by A] [--inbox-policy P]
               [--timeout 30m] [--warn-before 5m] [--idle-timeout 5m]
               [--max-live-workers N] [--sandbox M] [--resume ID] [--cwd P]
                          把一个 worker 注册进 channel。它保持空闲，直到
                          第一条 send --to <worker> 到达
  kill <name> --as <worker> [--force]
                          停掉一个 worker（SIGTERM，--force 直接 SIGKILL）
  interrupt <name> [正文] --as <agent> --to <worker> [--stdin] [--text-file P]
                          打断 worker 当前这一轮，并给出替换指令
  run [name] [--agent A] [--provider P] [--message T] [--stdin]
             [--message-file P] [--file P] [--jsonl P] [--timeout 5m]
                          一次性：建 ephemeral channel → spawn → 发提示 →
                          等 done → 打印答案 → 清理
                          （失败时保留 channel 供检查）

forum（--type forum 才可用）:
  post <name> <action> --as <agent> [--thread K] [--title T] [--text T]
                       [--status S] [--labels a,b] [--assignees a,b]
                       [--summary T] [--context-file P] [--context-raw T]
                       追加一条结构化帖子事件
                       action: opened | closed | reopened | updated |
                               labeled | assigned | summarized
  forum <name> [--raw]   列出帖子看板
  thread <name> <thread> [--raw]
                          展示单个帖子的时间线
  thread rename <name> <旧键> <新键> --as <agent>
                          重命名帖子（记录为事件，别名会被展平）
  context list <name> [--thread K] [--raw]
                          列出投影出来的当前上下文条目
  context add|delete <name> --as <agent> [--thread K]
                [--file <abs-path>] [--raw <text>]
                          增删 channel 或帖子的上下文条目
  title set <name> --title <text> --as <agent>
  title clear <name> --as <agent>
                          设置 / 清除 channel 显示标题

通用参数:
  --scope project|global   选择项目桶或全局桶
  --cwd <path>             按另一个工作目录推项目桶
  --json                   以 JSON 输出（各子命令支持面不同）
  -h, --help               显示本帮助

示例:
  specrune channel create design --type forum --task "API 设计"
  specrune channel spawn design --agent architect --as arch
  specrune channel send design --as main --to arch "先给出目录结构"
  specrune channel wait design --as main --from arch --timeout 10m
  specrune channel messages design --follow
  specrune channel run --agent implement --message "修掉这个 flaky 测试"
`)
}
