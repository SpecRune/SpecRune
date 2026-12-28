import { randomBytes } from "node:crypto";

// 每个步骤单独启动私有服务器和新会话。不要使用 --auto 或接受恢复会话的参数。
export async function openCodeTurn({ prompt, invoke }) {
  // 用户的默认代理可以单独开启工具。为本次提议新建同样禁用工具的独立代理。
  const name = "specrune-proposal-" + randomBytes(8).toString("hex");
  const policy = { permission: { "*": "deny" }, tools: { "*": false } };
  const stdout = await invoke("opencode", [
    "run", "--standalone", "--agent", name, "--format", "json", "--archived", "--title", "SpecRune Goal",
  ], {
    input: prompt,
    env: {
      OPENCODE_CONFIG_CONTENT: JSON.stringify({
        ...policy, agent: { [name]: { mode: "primary", ...policy } }, share: "disabled", autoupdate: false,
      }),
      OPENCODE_DISABLE_AUTO_SHARE: "true",
    },
  });
  // OpenCode 即使正常退出，也可能只有错误事件或不完整的回复。
  const frames = stdout.trim().split(/\r?\n/).map(line => JSON.parse(line));
  const [start, reply, finish] = frames;
  const { sessionID, messageID } = start?.part ?? {};
  if (frames.length !== 3 || !sessionID || !messageID ||
      frames.some(f => f.sessionID !== sessionID || f.part?.sessionID !== sessionID || f.part.messageID !== messageID) ||
      start.type !== "step_start" || start.part.type !== "step-start" ||
      reply.type !== "text" || reply.part.type !== "text" || typeof reply.part.text !== "string" ||
      finish.type !== "step_finish" || finish.part.type !== "step-finish" || finish.part.reason !== "stop") {
    throw new Error("OpenCode 未返回同一会话的一次完整无工具回复");
  }
  return reply.part.text;
}
