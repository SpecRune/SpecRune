#!/usr/bin/env node
import { existsSync } from "node:fs";
import { codexTurn } from "../src/goal-turn.mjs";

const local = new URL("../lib/goal-runner.mjs", import.meta.url);
const { runGoal } = await import(existsSync(local) ? local : "../../../npm/cli/lib/goal-runner.mjs");
await runGoal({ host: "codex", turn: codexTurn });
