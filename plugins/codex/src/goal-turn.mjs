// One disposable conversation per proposal. Never attach to the user's
// coordinating thread or continue its native Goal or Persistent turn.
export async function codexTurn({ prompt, invoke }) {
  const output = await invoke("codex", [
    "--no-daemon", "exec", "--json", "--ephemeral", "--skip-git-repo-check",
    "--sandbox", "read-only", "--web-search", "disabled", "--no-read-memories", "--no-subagents",
    "--disable", "multi_agent_v2", "--disable", "shell_tool", "--disable", "unified_exec",
    "--disable", "plugins", "--disable", "apps", "--disable", "goals", "-",
  ], { input: prompt });

  // Success exit alone does not identify a final response. A turn containing
  // tools, errors or multiple messages is ambiguous, so refuse the proposal.
  let phase = "thread.started";
  let answer;
  for (const line of output.trim().split("\n")) {
    const { type, item, thread_id } = JSON.parse(line);
    if (type === phase && type === "thread.started" && thread_id) {
      phase = "turn.started";
    } else if (type === phase && type === "turn.started") {
      phase = "turn.completed";
    } else if (type === phase && type === "turn.completed" && answer) {
      phase = "done";
    } else if (type === "item.completed" && phase !== "done" &&
               item?.type === "error" && item.severity === "warning") {
      continue;
    } else if (phase === "turn.completed" && (type === "item.started" || type === "item.completed") &&
               (item?.type === "reasoning" || item?.type === "agent_message")) {
      if (type === "item.completed" && item.type === "agent_message") {
        if (answer !== undefined || typeof item.text !== "string") throw Error("Codex 返回了不明确的提议");
        answer = item.text;
      }
    } else {
      throw Error("Codex 会话事件不符合单轮只读提议要求");
    }
  }
  if (phase !== "done") throw Error("Codex 会话未完整结束");
  return answer;
}
