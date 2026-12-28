import test from "node:test";
import assert from "node:assert/strict";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { spawnSync } from "node:child_process";

test("Pi Goal 每步仅向无工具、无历史的新会话发送提议请求，失败不重试", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pi-goal-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  mkdirSync(join(dir, "bin"));
  mkdirSync(join(dir, "lib"));
  const entry = join(dir, "bin", "specrune-pi-goal.mjs");
  copyFileSync(new URL("../bin/specrune-pi-goal.mjs", import.meta.url), entry);
  writeFileSync(join(dir, "lib", "goal-runner.mjs"), `
    import assert from "node:assert/strict";
    export async function runGoal({host, turn}) {
      assert.equal(host, "pi");
      let calls = 0;
      const prompt = "Only JSON. 不要回显目标或文件。";
      const invoke = async (file, args, {input}) => {
        calls++;
        assert.equal(file, "pi");
        assert.equal(input, prompt);
        assert.ok(!args.includes(prompt));
        for (const flag of ["--print", "--no-tools", "--no-mcp", "--no-session",
          "--offline", "--no-extensions", "--no-skills", "--no-context-files",
          "--no-prompt-templates", "--no-approve"]) assert.ok(args.includes(flag), flag);
        assert.ok(!args.some(arg => ["--approve", "--resume", "--continue"].includes(arg)));
        if (calls > 1) throw new Error("pi stopped");
        return "proposal";
      };
      assert.equal(await turn({prompt, invoke, action:"implement"}), "proposal");
      await assert.rejects(turn({prompt, invoke, action:"review"}), /pi stopped/);
      assert.equal(calls, 2);
      console.log("tested");
    }
  `);
  const result = spawnSync(process.execPath, [entry], { cwd: dir, encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stdout.trim(), "tested");
});
