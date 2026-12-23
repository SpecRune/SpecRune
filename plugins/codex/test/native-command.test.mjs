import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const bin = fileURLToPath(new URL("../bin/specrune-codex.mjs", import.meta.url));
const pluginId = "specrune@specrune-local";
const real = process.env.WF_CODEX;
const windows = process.platform === "win32";

function write(path, content) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, content, { mode: 0o700 });
}

function fakeCommand(dir, name) {
  const path = join(dir, windows ? name + ".cmd" : name);
  write(path, windows ? "@exit /b 97\r\n" : "#!/bin/sh\nexit 97\n");
  return path;
}

function fixture(t, cli) {
  const tmp = realpathSync(mkdtempSync(join(tmpdir(), "specrune-native-command-")));
  t.after(() => rmSync(tmp, { recursive: true, force: true, maxRetries: 3 }));
  const home = join(tmp, "home");
  const codex = join(tmp, "Codex 目录 & spaces");
  const cwd = join(tmp, "workspace");
  for (const dir of [home, codex, cwd]) mkdirSync(dir);
  cli ??= fakeCommand(join(tmp, "bin"), "codex");
  const env = {
    HOME: home,
    USERPROFILE: home,
    LOCALAPPDATA: home,
    APPDATA: home,
    TMPDIR: tmp,
    TEMP: tmp,
    TMP: tmp,
    CODEX_HOME: codex,
    SPECRUNE_BIN: process.execPath,
    PATH: [dirname(cli), dirname(process.execPath)].join(delimiter),
    PATHEXT: ".COM;.EXE;.BAT;.cmd",
  };
  for (const key of ["SystemRoot", "COMSPEC", "WINDIR"]) {
    if (process.env[key]) env[key] = process.env[key];
  }
  function run(args, code = 0, dir = cwd) {
    const result = spawnSync(process.execPath, [bin, ...args], {
      cwd: dir,
      env,
      encoding: "utf8",
      timeout: 30_000,
    });
    assert.ifError(result.error);
    assert.equal(result.signal, null);
    assert.equal(result.status, code, [args.join(" "), result.stdout, result.stderr].join("\n"));
    return code === 0 ? result.stdout : result.stderr;
  }
  const status = () => JSON.parse(run(["plugin", "status", "--json"]));
  return { home, codex, cwd, env, run, status };
}

test("plugin 帮助、错误参数、查询和预览不初始化宿主或项目", (t) => {
  const { home, codex, cwd, run, status } = fixture(t);
  assert.match(run(["plugin", "--help"]), /install/);
  for (const args of [
    ["unknown"],
    ["status", "--force"],
    ["install", "--json"],
    ["uninstall", "--dir", cwd],
  ]) {
    run(["plugin", ...args], 2);
  }
  const empty = status();
  assert.equal(empty.pluginId, pluginId);
  assert.equal(empty.installed, false);
  assert.equal(empty.incomplete, false);
  assert.match(run(["plugin", "install", "--dry-run"]), /specrune@specrune-local/);
  for (const root of [home, codex, cwd]) assert.deepEqual(readdirSync(root), []);
});

const hooksJson = (command) =>
  JSON.stringify({
    hooks: { SessionStart: [{ hooks: [{ type: "command", command }] }] },
  });

for (const [name, project, filename, content] of [
  ["当前项目", true, "hooks.json", hooksJson("specrune codex-hook")],
  ["用户注册", false, "hooks.json", hooksJson(JSON.stringify(process.execPath) + " codex-hook")],
  ["非法 JSON", false, "hooks.json", "{"],
  [
    "用户 TOML",
    false,
    "config.toml",
    '[[hooks.SessionStart.hooks]]\ncommand = "specrune codex-hook"\n',
  ],
  ["插件表内联注册", false, "config.toml", '[plugins]\n"specrune@other" = { enabled = true }\n'],
  ["插件点号键注册", false, "config.toml", 'plugins."specrune@other".enabled = true\n'],
  [
    "内联 Hook 命令",
    false,
    "config.toml",
    '[[hooks.SessionStart]]\nhooks = [{ type = "command", command = "specrune codex-hook" }]\n',
  ],
  ["带引号的插件表", false, "config.toml", '["plugins"."specrune@other"]\nenabled = true\n'],
  ["转义的插件名", false, "config.toml", '["plugins"."specrune\\u0040other"]\nenabled = true\n'],
  [
    "多行 Hook 命令",
    false,
    "config.toml",
    '[[hooks.SessionStart.hooks]]\ncommand = """\nspecrune codex-hook\n"""\n',
  ],
  ["其他市场", false, "config.toml", '[plugins."specrune@workflow-lite-local"]\nenabled = true\n'],
]) {
  test(`plugin 预览和安装都拒绝冲突（${name}）`, (t) => {
    const { codex, cwd, run } = fixture(t);
    const dir = project ? join(cwd, "src") : cwd;
    if (project) {
      mkdirSync(dir);
      mkdirSync(join(cwd, ".specrune"));
    }
    const file = join(project ? join(cwd, ".codex") : codex, filename);
    write(file, content);
    for (const flags of [["--dry-run"], []]) {
      const error = run(["plugin", "install", ...flags], 1, dir);
      assert.ok(error.includes(file), error);
      assert.equal(readFileSync(file, "utf8"), content);
      assert.deepEqual(readdirSync(codex), project ? [] : [filename]);
    }
  });
}

test("残留信任记录不算注册，npx 注入的项目 .bin 不写入用户 Hook", (t) => {
  const { codex, cwd, env, run } = fixture(t);
  const state =
    '[hooks.state."specrune@other:hooks/hooks.json:session_start:0:0"]\ntrusted_hash = "old"\n' +
    '[hooks.state."specrune@specrune-local:hooks/hooks.json:user_prompt_submit:0:0"]\n';
  const file = join(codex, "config.toml");
  write(file, state);
  const project = join(cwd, "node_modules/.bin");
  const global = join(codex, "shared");
  fakeCommand(project, "specrune");
  const shared = fakeCommand(global, "specrune");
  env.PATH = [project, global, env.PATH].join(delimiter);
  delete env.SPECRUNE_BIN;
  const plan = run(["plugin", "install", "--dry-run"]);
  assert.ok(plan.includes(JSON.stringify(shared)), plan);
  assert.equal(readFileSync(file, "utf8"), state);
});

test("已登记原生插件时，即使用 --force 也在项目初始化之前拦截重复安装", (t) => {
  const { codex, cwd, run } = fixture(t);
  const registration = `[plugins."${pluginId}"]\nenabled = true\n`;
  const config = join(codex, "config.toml");
  write(config, registration);
  assert.match(run(["install", "--scope", "project", "--force"], 1), /插件|specrune-local/);
  assert.deepEqual(readdirSync(cwd), []);
  assert.equal(readFileSync(config, "utf8"), registration);
});

test("真实 Codex 通过包入口只注册三条事件，重复安装和卸载不改变共享资产", { skip: !real }, (t) => {
  const { home, codex, cwd, run, status } = fixture(t, real);
  const files = new Map([
    [join(home, ".agents/skills/specrune-review/SKILL.md"), "custom skill"],
    [join(codex, "agents/specrune-check.toml"), 'name = "specrune_check"\n'],
    [join(codex, "hooks.json"), hooksJson("echo mine")],
  ]);
  for (const [path, body] of files) write(path, body);
  const config = join(codex, "config.toml");
  write(config, 'model = "keep"\n');
  run(["plugin", "install"]);
  const active = status();
  assert.equal(active.installed, true);
  assert.equal(active.incomplete, false);
  assert.equal(active.pluginId, pluginId);
  const path = join(codex, "specrune-marketplace/plugins/specrune");
  const hooks = join(path, "hooks/hooks.json");
  assert.equal(active.path, hooks);
  assert.deepEqual(readdirSync(path).sort(), [".codex-plugin", "assets", "hooks"]);
  assert.deepEqual(
    readFileSync(join(path, "assets/specrune.svg")),
    readFileSync(new URL("../assets/specrune.svg", import.meta.url)),
  );
  const expected = JSON.parse(readFileSync(new URL("../hooks.json", import.meta.url))).hooks;
  for (const [group] of Object.values(expected)) {
    group.hooks[0].command = JSON.stringify(process.execPath) + " codex-hook";
  }
  assert.deepEqual(JSON.parse(readFileSync(hooks)).hooks, expected);
  const registered = readFileSync(config, "utf8");
  assert.equal(registered.split(pluginId).length - 1, 1);
  assert.doesNotMatch(registered, /trusted_hash/);
  run(["plugin", "install"]);
  run(["plugin", "uninstall", "--dry-run"]);
  assert.deepEqual(status(), active);
  assert.equal(readFileSync(config, "utf8"), registered);
  run(["plugin", "uninstall"]);
  assert.equal(status().installed, false);
  assert.equal(existsSync(path), false);
  assert.match(readFileSync(config, "utf8"), /model = "keep"/);
  for (const [file, body] of files) assert.equal(readFileSync(file, "utf8"), body);
  assert.equal(existsSync(join(home, ".codex")), false);
  assert.deepEqual(readdirSync(cwd), []);
});

test("自定义项目目录的插件也在初始化前拦截", (t) => {
  const { cwd, run } = fixture(t);
  const dest = join(cwd, "target");
  const conf = join(dest, ".codex/config.toml");
  const content = '["plugins"."specrune@specrune-local"]\nenabled = true\n';
  write(conf, content);
  assert.match(run(["install", "--dir", dest, "--force", "--dry-run"], 1), /插件/);
  assert.deepEqual(readdirSync(dest), [".codex"]);
  assert.equal(readFileSync(conf, "utf8"), content);
});

test("注释和多行文本中的注册示例不阻止安装预览", (t) => {
  const { codex, run } = fixture(t);
  const file = join(codex, "config.toml");
  const text = [
    '# [plugins."specrune@other"]',
    'instructions = """',
    '["marketplaces"."specrune-local"]',
    'command = "specrune codex-hook"',
    '"""',
    '',
  ].join("\n");
  write(file, text);
  assert.match(run(["plugin", "install", "--dry-run"]), /specrune@specrune-local/);
  assert.equal(readFileSync(file, "utf8"), text);
});
