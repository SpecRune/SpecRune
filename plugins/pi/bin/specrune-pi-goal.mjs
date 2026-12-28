#!/usr/bin/env node
import { existsSync } from "node:fs";

const bundled = new URL("../lib/goal-runner.mjs", import.meta.url);
const { runGoal } = await import(existsSync(bundled) ? bundled.href : "../../../npm/cli/lib/goal-runner.mjs");

await runGoal({
  host: "pi",
  async turn({ prompt, invoke }) {
    // Pi 的 text 模式只输出末条回复，截断、中止和模型错误均以非零退出。
    // --offline 仅关启动联网，提议仍由用户配置的模型处理。
    return invoke("pi", [
      "--print", "--mode", "text", "--offline", "--no-approve", "--no-session",
      "--no-extensions", "--no-tools", "--no-mcp", "--no-skills",
      "--no-prompt-templates", "--no-themes", "--no-context-files",
    ], { input: prompt });
  },
});
