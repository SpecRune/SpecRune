import test, { after } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";
import {
  existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, statSync, symlinkSync,
  unlinkSync, writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { copyPackage, posixGoal as posix, supported, testCli } from "./shared-cli.mjs";

const pkg = mkdtempSync(join(tmpdir(), "codex-goal-pkg-"));
after(() => rmSync(pkg, { recursive: true, force: true }));
const bin = join(pkg, "bin", "specrune-codex.mjs");
const content = (file) => readFileSync(file, "utf8");
const parse = (file) => JSON.parse(content(file));
if (supported) copyPackage(pkg);

function write(path, data) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, typeof data === "string" || Buffer.isBuffer(data) ? data : JSON.stringify(data));
}

function project(t) {
  const tmp = realpathSync(mkdtempSync(join(tmpdir(), "codex-goal-")));
  t.after(() => rmSync(tmp, { recursive: true, force: true }));
  const root = join(tmp, "示例 ' $HOME $(printf BAD)");
  const cli = join(tmp, 'CLI & \\ " \' $HOME $(printf BAD) `printf BAD` $&');
  symlinkSync(testCli(), cli);
  const home = join(tmp, "home");
  const codex = join(root, ".codex");
  const skill = join(codex, "skills/specrune-goal");
  const hooks = join(codex, "hooks.json");
  const workflow = join(root, ".specrune/workflow.md");
  mkdirSync(home);
  write(workflow, "# Workflow");
  const invoke = (action, expected = 0) => {
    const args = [bin, "goal", action, "--dir", root];
    const result = spawnSync(process.execPath, args, {
      cwd: tmp, env: { HOME: home, USERPROFILE: home, PATH: "", SPECRUNE_BIN: cli }, encoding: "utf8",
    });
    assert.equal(result.status, expected, result.stderr || result.stdout);
    assert.equal(existsSync(join(home, ".codex")), false);
    return result.stdout;
  };
  return { root, home, codex, skill, hooks, workflow, invoke, cli };
}

test("市场包的四个 Hook 和技能都使用显式 CLI，路径含 shell 特殊字符，已有目录不覆盖", posix, (t) => {
  const { root, cli } = project(t);
  const out = join(root, "plugin");
  const args = [bin, "bundle", "--out", out, "--cli", cli];
  const result = spawnSync(process.execPath, args, { encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  const manifest = parse(join(out, ".codex-plugin/plugin.json"));
  for (const field of ["logo", "logoDark", "composerIcon", "composerIconDark"]) {
    assert.equal(manifest.interface[field], "./assets/specrune.svg");
  }
  assert.equal(manifest.interface.brandColor, "#242943");
  assert.equal(existsSync(join(out, "assets/moon-phase.svg")), false);
  assert.equal(content(join(out, manifest.interface.logo)), content(join(pkg, "assets/specrune.svg")));
  const skill = content(join(out, "skills/specrune-goal/SKILL.md"));
  assert.match(skill, /\$specrune:specrune-goal/);
  assert.ok(!existsSync(join(out, "skills/specrune-goal/scripts")));
  const { hooks } = parse(join(out, "hooks/hooks.json"));
  const prefix = hooks.SessionStart[0].hooks[0].command.slice(0, -" codex-hook".length);
  for (const event of ["SessionStart", "UserPromptSubmit", "SubagentStart", "PreToolUse"]) {
    const command = hooks[event][0].hooks[0].command;
    assert.equal(command, prefix + (event === "PreToolUse" ? " goal hook" : " codex-hook"));
    const hook = spawnSync("/bin/sh", ["-c", command], {
      encoding: "utf8", input: "{}", env: { PATH: "", SPECRUNE_BIN: "/wrong/cli" }, cwd: root,
    });
    assert.equal(hook.status, 0, hook.stderr);
    assert.equal(hook.stdout, "");
  }
  for (const verb of ["pin", "status", "finish", "archive", "release", "recover"])
    assert.ok(skill.includes(prefix + " goal " + verb + ' --ref "$REF"'));
  assert.ok(skill.includes(prefix + " task current --json"));
  assert.ok(skill.includes(prefix + " context --mode phase"));
  assert.notEqual(spawnSync(process.execPath, args).status, 0);
  assert.deepEqual(parse(join(out, ".codex-plugin/plugin.json")), manifest);
});

test("bundle --cli 允许目标稍后安装，四个事件和技能保留目录链接与 .. 的实际指向", posix, (t) => {
  const { root } = project(t);
  const out = join(root, "plugin");
  const mount = join(root, "a/mount");
  const cli = mount + "/../tool";
  const result = spawnSync(process.execPath, [bin, "bundle", "--out", out, "--cli", cli], { encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);

  // 导出后才创建两个程序。按文件系统查找应运行 b/tool，按字符串消去 mount/.. 会运行 a/tool。
  mkdirSync(join(root, "b/dir"), { recursive: true });
  mkdirSync(dirname(mount));
  symlinkSync(join(root, "b/dir"), mount);
  writeFileSync(join(root, "a/tool"), "#!/bin/sh\necho other\n", { mode: 0o700 });
  writeFileSync(join(root, "b/tool"), "#!/bin/sh\necho selected\n", { mode: 0o700 });
  const selected = spawnSync(cli, [], { encoding: "utf8" });
  assert.equal(selected.stdout, "selected\n", selected.stderr);
  const { hooks } = parse(join(out, "hooks/hooks.json"));
  const outputs = ["SessionStart", "UserPromptSubmit", "SubagentStart", "PreToolUse"].map((event) => {
    const command = hooks[event][0].hooks[0].command;
    const run = spawnSync("/bin/sh", ["-c", command], { cwd: root, encoding: "utf8", env: { PATH: "" } });
    assert.equal(run.status, 0, run.stderr);
    return run.stdout;
  });
  assert.deepEqual(outputs, Array(4).fill(selected.stdout));
  const prefix = hooks.PreToolUse[0].hooks[0].command.slice(0, -" goal hook".length);
  assert.ok(content(join(out, "skills/specrune-goal/SKILL.md")).includes(prefix + ' goal status --ref "$REF"'));
});

test("未指定 --cli 时导出的四个事件和技能统一通过 PATH 启动 specrune", posix, (t) => {
  const { root } = project(t);
  const out = join(root, "plugin");
  const result = spawnSync(process.execPath, [bin, "bundle", "--out", out], { encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  const { hooks } = parse(join(out, "hooks/hooks.json"));
  assert.equal(hooks.PreToolUse[0].hooks[0].command, "specrune goal hook");
  for (const event of ["SessionStart", "UserPromptSubmit", "SubagentStart"])
    assert.equal(hooks[event][0].hooks[0].command, "specrune codex-hook");
  assert.match(content(join(out, "skills/specrune-goal/SKILL.md")), /specrune goal pin --ref/);
});

test("兼容旧版单独安装入口，安装幂等，引用 shell 特殊字符的路径，卸载保留共享技能", posix, (t) => {
  assert.ok(parse(join(pkg, "package.json")).files.includes("goal/specrune-goal"));
  const { root, skill, hooks, invoke, cli } = project(t);
  const shared = join(root, ".agents/skills/specrune-goal/SKILL.md");
  write(shared, "DSH");
  assert.match(invoke("install"), /\/hooks/);
  assert.equal(content(join(skill, "agents/openai.yaml")), content(join(pkg, "goal/specrune-goal/agents/openai.yaml")));
  assert.equal(parse(join(skill, ".install.json")).cliPath, cli);
  assert.ok(!existsSync(join(skill, "scripts")));
  const doc = parse(hooks);
  assert.deepEqual(Object.keys(doc.hooks), ["PreToolUse"]);
  const [group] = doc.hooks.PreToolUse;
  assert.equal(group.matcher, "Bash");
  const cmd = group.hooks[0].command;
  assert.ok(content(join(skill, "SKILL.md")).includes(cmd.replace(/hook$/, 'status --ref "$REF"')));
  const session = "hook-test";
  const receipt = join(root, ".specrune/.runtime/codex-goal", createHash("sha256").update(session).digest("hex") + ".json");
  write(receipt, { contextKey: "codex_" + session, phase: "running" });
  const shell = spawnSync("/bin/sh", ["-c", cmd], {
    cwd: root, encoding: "utf8", env: { PATH: "" },
    input: JSON.stringify({
      hook_event_name: "PreToolUse", tool_name: "Bash", session_id: session, cwd: root,
      tool_input: { command: "specrune task finish" },
    }),
  });
  assert.equal(shell.status, 0, shell.stderr);
  assert.equal(JSON.parse(shell.stdout).hookSpecificOutput.permissionDecision, "deny");
  write(receipt, { phase: "released" });
  const raw = content(hooks);
  invoke("install");
  assert.equal(content(hooks), raw);
  invoke("uninstall");
  invoke("uninstall");
  assert.equal(existsSync(skill), false);
  assert.equal(existsSync(hooks), false);
  assert.equal(content(shared), "DSH");
});

test("goal 不改用户事件及组属性，只清理自己的 handler 和清单文件", posix, (t) => {
  const { hooks, skill, invoke } = project(t);
  const user = { type: "command", command: "echo user" };
  const seed = {
    description: "existing",
    hooks: { SessionStart: [{ hooks: [user] }], PreToolUse: [{ matcher: "Bash", hooks: [user] }] },
  };
  write(hooks, seed);
  invoke("install");
  const doc = parse(hooks);
  assert.equal(doc.hooks.PreToolUse.length, 2);
  doc.hooks.PreToolUse[1].extra = "keep";
  doc.hooks.PreToolUse[1].hooks.push(user);
  write(hooks, doc);
  write(join(skill, "notes.txt"), "keep");
  mkdirSync(join(skill, "scripts"));
  invoke("uninstall");
  seed.hooks.PreToolUse.push({ matcher: "Bash", hooks: [user], extra: "keep" });
  assert.deepEqual(parse(hooks), seed);
  assert.equal(content(join(skill, "notes.txt")), "keep");
  assert.ok(existsSync(join(skill, "scripts")));
  assert.equal(existsSync(join(skill, "SKILL.md")), false);
});

test("goal 拒绝覆盖损坏的 Hook、未初始化项目、同名技能与符号链接", posix, (t) => {
  const { root, hooks, skill, workflow, home, invoke } = project(t);
  unlinkSync(workflow);
  invoke("install", 1);
  assert.equal(existsSync(hooks), false);
  write(workflow, "# Workflow");
  for (const raw of ["{", "[]", '{"hooks":{"PreToolUse":"wrong"}}']) {
    write(hooks, raw);
    invoke("install", 1);
    assert.equal(content(hooks), raw);
    assert.equal(existsSync(skill), false);
  }
  unlinkSync(hooks);
  symlinkSync(join(home, "hook.json"), hooks);
  invoke("install", 1);
  assert.equal(existsSync(join(home, "hook.json")), false);
  unlinkSync(hooks);
  symlinkSync(home, join(root, ".codex/skills"));
  invoke("install", 1);
  assert.equal(existsSync(join(home, "specrune-goal")), false);
  unlinkSync(join(root, ".codex/skills"));
  write(join(skill, "SKILL.md"), "custom");
  invoke("install", 1);
  assert.equal(content(join(skill, "SKILL.md")), "custom");
  assert.equal(existsSync(hooks), false);
});

test("goal 升级、卸载保护用户修改和活动中的线程，释放后允许清理", posix, (t) => {
  const { root, hooks, skill, invoke } = project(t);
  invoke("install");
  const raw = content(hooks);
  const file = join(skill, "SKILL.md");
  const template = readFileSync(file);
  write(file, "modified");
  invoke("install", 1);
  invoke("uninstall", 1);
  assert.equal(content(file), "modified");
  assert.equal(content(hooks), raw);
  write(file, template);
  const state = join(root, ".specrune/.runtime/codex-goal/thread.json");
  for (const phase of ["running", "finishing", "finished", "archiving", "uncertain"]) {
    write(state, { phase });
    invoke("uninstall", 1);
    assert.equal(content(hooks), raw);
    assert.deepEqual(readFileSync(file), template);
  }
  write(state, { phase: "released" });
  invoke("uninstall");
  assert.equal(existsSync(file), false);
  assert.equal(existsSync(hooks), false);
});

test("篡改清单路径和脚本目录符号链接不能越界删除", posix, (t) => {
  const { hooks, skill, home, invoke } = project(t);
  invoke("install");
  const record = join(skill, ".install.json");
  const doc = parse(record);
  doc.files["../../hooks.json"] = doc.files["SKILL.md"];
  write(record, doc);
  const raw = content(hooks);
  invoke("uninstall", 1);
  assert.equal(content(hooks), raw);
  delete doc.files["../../hooks.json"];
  write(record, doc);
  const scripts = join(skill, "scripts");
  symlinkSync(home, scripts);
  write(join(home, "specrune-goal"), "keep");
  invoke("uninstall", 1);
  assert.equal(content(join(home, "specrune-goal")), "keep");
  assert.equal(content(hooks), raw);
});

test("清单不完整、重复字段或 CLI 路径不明时，升级和卸载保留现场", posix, (t) => {
  const { hooks, skill, invoke } = project(t);
  invoke("install");
  const manifest = join(skill, ".install.json");
  const state = parse(manifest);
  const files = [hooks, join(skill, "SKILL.md"), join(skill, "agents/openai.yaml")];
  const before = files.map(content);
  for (const invalid of [
    "{",
    '{"ver\\u0073ion":2,' + content(manifest).slice(1),
    JSON.stringify({ ...state, cliPath: "../foreign" }),
    JSON.stringify({ ...state, files: { "SKILL.md": state.files["SKILL.md"] } }),
    JSON.stringify({ ...state, original: { ...state.original, file: "false" } }),
  ]) {
    write(manifest, invalid);
    for (const action of ["install", "uninstall"]) {
      invoke(action, 1);
      assert.equal(content(manifest), invalid);
      assert.deepEqual(files.map(content), before);
    }
  }
});

test("重复安装修复缺失的技能文件，未变化时避免改写", posix, (t) => {
  const { skill, invoke } = project(t);
  invoke("install");
  const file = join(skill, "SKILL.md");
  const expected = content(file);
  unlinkSync(file);
  invoke("install");
  const info = statSync(file);
  assert.equal(content(file), expected);
  invoke("install");
  assert.equal(statSync(file).ino, info.ino);
});

test("独立 Goal 安装与卸载拒绝 hooks.json 重复键，保留原文和已装资产", posix, (t) => {
  const { hooks, skill, invoke } = project(t);
  const manifest = join(skill, ".install.json");
  invoke("install");
  const installed = content(manifest);
  const original = content(hooks);
  for (const duplicate of [
    '"hooks":{"Stop":[]}',
    '"user":[{"command":"a","command":"b"}]',
    '"user":{"name":"a","na\\u006de":"b"}',
  ]) {
    const raw = Buffer.from('{' + duplicate + ',' + original.slice(1));
    write(hooks, raw);
    for (const action of ["install", "uninstall"]) {
      invoke(action, 1);
      assert.deepEqual(readFileSync(hooks), raw);
      assert.equal(content(manifest), installed);
      assert.ok(existsSync(join(skill, "SKILL.md")));
    }
  }
});

test("独立 Goal 安装拒绝没有项目清单的 codex-hook，包括同名裸命令", posix, (t) => {
  const { hooks, skill, invoke } = project(t);
  for (const command of ['"/other/specrune" codex-hook', "specrune codex-hook"]) {
    const template = content(join(pkg, "hooks.json")).replaceAll('"specrune codex-hook"', JSON.stringify(command));
    write(hooks, template);
    invoke("install", 1);
    assert.equal(content(hooks), template);
    assert.ok(!existsSync(skill));
  }
});
