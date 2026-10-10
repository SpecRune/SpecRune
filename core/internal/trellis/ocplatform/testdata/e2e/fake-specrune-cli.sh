#!/bin/sh
# 假 specrune CLI：只实现 hook-serve 注入桥的两个方法（OpenCode 插件 e2e 专用）。
#
# 协议（req:architecture#injection-bridge-process-shape）：stdin 收一帧（Content-Length + JSON），stdout 回一帧。
# **必须按 Content-Length 流式解帧、读完一帧立即应答**——插件在收到响应之前
# 不关 stdin，「读到 EOF 再处理」会跟它互相等到超时（真 Go 桥用 bufio 流式
# 解帧，所以从不等 EOF；假 CLI 必须同款，否则测的是死锁不是注入）。
#
# 应答按 Go 侧（localWorkflowState / localSessionContext）的契约形状伪造：
#   - workflow.state 镜像 req:injection-runtime#workflow-state-decision 的语义表：
#       会话指针存在（current_task 非空）→ in_progress 面包屑（Task: 头）；
#       role=subagent × 无指针           → delegated 面包屑；
#       其余（无 role 的主会话）          → no_task 面包屑。
#   - no_task 文案照抄真实模板（含 --slug 示例）——它是 R5/AC3 的断言锚点；
#     delegated 文案是角色宣告——它是 AC2 的断言锚点。真 CLI 不会产出这些
#     固定句子之外的形状，所以「断言红」与「调错二进制」能被区分开。
#   - session.context(mode=split) 回固定两段；volatile 里的 ACTIVE TASKS
#     （全局口径）是 req:injection-runtime#workflow-state-consistency 口径矛盾的另一半，每一轮都到达——与线上行为一致。
#
# 指针查找位与 Go 侧同（SessionPath）：.specrune/.runtime/sessions/<contextKey>.json。
# 假工程里该文件由 harness 夹具写入，键名 current_task 与 keyCurrentTask 一致。

# 测试用 PATH 隔离（只留本脚本所在目录）防「测到真 specrune」，但脚本自身
# 需要 coreutils 工具。系统路径只在脚本内部追加：插件侧 spawn 看到的 PATH
# 依旧不含 tr/grep 之外的任何可执行二进制，「退回裸名 specrune」的防退化
# 断言强度不变。找不到工具时必须大声死，不许静默 exit 0——那会被插件判成
# 注入链死亡，症状与协议 bug 无法区分（2026-10-06 CI 事故即此）。
PATH="$PATH:/usr/bin:/bin"
command -v tr >/dev/null 2>&1 || { echo "fake-cli: PATH 上没有 coreutils（tr）" >&2; exit 3; }

# ── 流式解帧：读头到空行为止，再按 Content-Length 精确读载荷 ──────────────
len=""
while IFS= read -r line; do
  clean=$(printf '%s' "$line" | tr -d '\r')
  case "$clean" in
    Content-Length:*) len=${clean#*: } ;;
    '') break ;;
  esac
done
if [ -z "$len" ]; then
  exit 0
fi
json=$(head -c "$len")

if [ -n "$SPECRUNE_E2E_CLI_LOG" ]; then
  printf '%s\n' "$json" >>"$SPECRUNE_E2E_CLI_LOG"
fi

ck=$(printf '%s' "$json" | grep -o '"contextKey":"[^"]*"' | head -n 1 | cut -d'"' -f4)
role=$(printf '%s' "$json" | grep -o '"role":"[^"]*"' | head -n 1 | cut -d'"' -f4)

case "$json" in
  *'"method":"workflow.state"'*)
    sess="$SPECRUNE_E2E_PROJ/.specrune/.runtime/sessions/$ck.json"
    if [ -n "$ck" ] && [ -f "$sess" ] && grep -q '"current_task"' "$sess"; then
      resp='{"id":1,"status":"in_progress","block":"<workflow-state>\nTask: 10-02-e2e-fake (in_progress)\nFollow the workflow for the active task. Active task: 10-02-e2e-fake\n</workflow-state>"}'
    elif [ "$role" = "subagent" ]; then
      resp='{"id":1,"status":"delegated","block":"<workflow-state>\nStatus: delegated\nYou are a subagent session: your task context arrives in the curated prompt, not via a session pointer. Do not create, start, finish, or set the status of tasks. If reality contradicts this block, report the mismatch to the main session and continue your assigned work.\n</workflow-state>"}'
    else
      resp='{"id":1,"status":"no_task","block":"<workflow-state>\nStatus: no_task\nNo active task. If this request is task-shaped, start Phase 1 by creating one:\n  specrune task create \"<title>\" --slug <ascii-slug> --description \"<what it delivers>\"\nOtherwise just answer it. Do not invent a task to look busy.\n</workflow-state>"}'
    fi
    ;;
  *'"method":"session.context"'*)
    resp='{"id":1,"status":"ok","stable":"SPEC-E2E-STABLE identity packages paths","volatile":"========================================\nSESSION CONTEXT (VOLATILE)\n========================================\n\n## GIT STATUS\nBranch: fake-master\nWorking directory: 1 uncommitted change(s)\n\n## CURRENT TASK\n(none)\n\n## ACTIVE TASKS\n- 10-02-e2e-fake/ (in_progress) @FakeDev\nTotal: 1 active task(s)\n\n## MY TASKS (Assigned to me)\n- [P1] fake task (in_progress)\n"}'
    ;;
  *)
    resp='{"id":1,"error":"fake-cli: unknown method"}'
    ;;
esac

len=$(printf '%s' "$resp" | wc -c | tr -d ' ')
printf 'Content-Length: %s\r\n\r\n%s' "$len" "$resp"
