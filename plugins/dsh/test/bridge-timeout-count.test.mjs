import test from "node:test";
import assert from "node:assert/strict";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

// 回归：一次超时只能记一次失败。
//
// 旧实现里 timeout 已 noteFailure + finish（settled=true），随后被 kill 的子进程
// stdout 'close' 仍进入无 settled 守卫的处理分支，再次 noteFailure；成功收尾同样
// 会被 close 补记一次失败。两次并行调用（session.context + workflow.state）在一轮
// 内就能把失败计数推过阈值、误触 30 秒冷却。
test(
  "超时后 close 不重复计失败，一轮不会触发熔断冷却",
  { skip: process.platform === "win32" ? "POSIX shebang 假桥" : false },
  async () => {
    const tmp = mkdtempSync(join(tmpdir(), "specrune-dsh-timeout-"));
    const repo = join(tmp, "repo");
    mkdirSync(join(repo, ".specrune"), { recursive: true });
    writeFileSync(join(repo, ".specrune", "workflow.md"), "# workflow\n");
    const fake = join(tmp, "specrune-fake");
    writeFileSync(fake, "#!/usr/bin/env node\nsetInterval(() => {}, 1000);\n");
    chmodSync(fake, 0o755);

    const prevBin = process.env.SPECRUNE_BIN;
    const prevHome = process.env.DSH_HOME;
    process.env.SPECRUNE_BIN = fake;
    process.env.DSH_HOME = join(tmp, "dsh-home");

    const captured = [];
    const origWrite = process.stderr.write;
    process.stderr.write = (chunk) => {
      captured.push(String(chunk));
      return true;
    };
    try {
      const { apply } = await import("../plugin.js");
      const handlers = new Map();
      const ctx = {
        on: (event, fn) => handlers.set(event, fn),
        systemPrompt: {
          section: () => () => {},
          context: () => () => {},
          getSectionOrder: () => 1,
          getContextOrder: () => 1,
        },
      };
      apply(ctx, { quarantineLegacy: "off", autoInstallSkills: false });
      const assemble = handlers.get("system-prompt/assemble");
      const context = {
        agent: { session: { id: "session-timeout-regression", header: { cwd: repo } } },
        scope: {},
      };
      await assemble({ sections: [], contexts: [] }, context, async () => ({
        sections: [],
        contexts: [],
      }));
      await new Promise((r) => setTimeout(r, 150));
    } finally {
      process.stderr.write = origWrite;
      if (prevBin === undefined) delete process.env.SPECRUNE_BIN;
      else process.env.SPECRUNE_BIN = prevBin;
      if (prevHome === undefined) delete process.env.DSH_HOME;
      else process.env.DSH_HOME = prevHome;
      rmSync(tmp, { recursive: true, force: true });
    }

    const stderr = captured.join("");
    assert.match(stderr, /注入桥不可用（timeout）/);
    assert.doesNotMatch(stderr, /连续 3 次/, "一次超时不应把失败计数推过阈值");
  },
);
