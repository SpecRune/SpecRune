#!/usr/bin/env node
import { fileURLToPath } from "node:url";
import { join } from "node:path";
import { createRequire } from "node:module";
import { locateSpecruneBinary } from "../locate.js";

// 发布包从同版本 CLI 依赖读取，开发树和安装包使用同一个驱动。
const require = createRequire(import.meta.url);
const runner = (() => {
  try { return require.resolve("specrune/lib/goal-runner.mjs"); }
  catch (error) {
    if (error.code !== "MODULE_NOT_FOUND") throw error;
    return fileURLToPath(new URL("../../../npm/cli/lib/goal-runner.mjs", import.meta.url));
  }
})();
const { runGoal } = await import(runner);
const patch = fileURLToPath(new URL("./goal-no-tools.yml", import.meta.url));
await runGoal({
  host: "dsh",
  binary: locateSpecruneBinary(),
  turn: ({ invoke, prompt, cwd }) => invoke("dsh", [
    "headless", "--patch", patch, "--permission-mode", "read-only", "--approval-policy", "never", "-",
  ], { input: prompt, env: { DSH_HOME: join(cwd, "dsh-run"), DSH_TELEMETRY_MODE: "DISABLED" } }),
});
