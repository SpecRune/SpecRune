#!/usr/bin/env node
import { existsSync } from "node:fs";
import { openCodeTurn } from "../src/goal.mjs";

const bundled = new URL("../lib/goal-runner.mjs", import.meta.url);
const { runGoal } = await import(existsSync(bundled) ? bundled.href : "../../../npm/cli/lib/goal-runner.mjs");
await runGoal({ host: "opencode", turn: openCodeTurn });
