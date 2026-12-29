import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
  closeSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  openSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { posixGoal, supported, testCli } from "./shared-cli.mjs";
import { shim } from "./fake-codex.mjs";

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
    SPECRUNE_BIN: supported ? testCli() : process.execPath,
    SPECRUNE_NO_UPDATE: "1",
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
  return { home, codex, cwd, env, run, status, codexCli: cli };
}

for (const mode of ["project", "plugin", "global"]) {
  test(`${mode} 指向同一条含特殊字符的 CLI 路径，重装、查询与卸载仍能识别`, posixGoal, (t) => {
    const { home, cwd, codex, codexCli, env, run } = fixture(t);
    const cli = join(home, 'codex-hook " \\ \' $HOME $(printf BAD) `printf BAD` &');
    symlinkSync(testCli(), cli);
    env.SPECRUNE_BIN = cli;
    write(codexCli, shim);
    write(join(cwd, ".specrune/workflow.md"), "# workflow");
    const invoke = (verb) => run([
      ...(mode === "plugin" ? ["plugin", verb] : [verb, "--scope", mode]),
      ...(verb === "status" ? ["--json"] : []),
    ]);
    invoke("install");
    const active = JSON.parse(invoke("status"));
    assert.equal(active.goal.hook, true);
    const root = mode === "project" ? join(cwd, ".codex") : join(codex, "specrune-marketplace/plugins/specrune");
    const file = join(root, mode === "project" ? "hooks.json" : "hooks/hooks.json");
    const skill = readFileSync(join(root, "skills/specrune-goal/SKILL.md"), "utf8");
    const original = readFileSync(file);
    const { hooks } = JSON.parse(original);
    const prefix = hooks.SessionStart[0].hooks[0].command.slice(0, -" codex-hook".length);
    assert.ok(skill.includes(prefix + ' goal status --ref "$REF"'));
    for (const event of ["SessionStart", "SubagentStart", "UserPromptSubmit", "PreToolUse"]) {
      const cmd = hooks[event][0].hooks[0].command;
      assert.equal(cmd, prefix + (event === "PreToolUse" ? " goal hook" : " codex-hook"));
      const result = spawnSync("/bin/sh", ["-c", cmd], { cwd, input: "{}", env: { PATH: "", HOME: home } });
      assert.equal(result.status, 0, String(result.stderr));
    }
    invoke("install");
    assert.deepEqual(readFileSync(file), original);
    assert.deepEqual(JSON.parse(invoke("status")), active);
    invoke("uninstall");
    assert.ok(!existsSync(file));
    assert.ok(!existsSync(join(root, "skills/specrune-goal")));
  });
}

test("SPECRUNE_BIN 经目录链接和 .. 指向另一程序时，安装拒绝改道且不写宿主", posixGoal, (t) => {
  const { cwd, home, codex, env, run } = fixture(t);
  write(join(cwd, ".specrune/workflow.md"), "# workflow");
  write(join(home, "a/tool"), '#!/bin/sh\necho "$@" >> "$WRONG_CLI_LOG"\nexit 3\n');
  mkdirSync(join(home, "b/dir"), { recursive: true });
  symlinkSync(testCli(), join(home, "b/tool"));
  symlinkSync(join(home, "b/dir"), join(home, "a/mount"));
  env.SPECRUNE_BIN = join(home, "a/mount") + "/../tool";
  env.WRONG_CLI_LOG = join(home, "wrong-cli.log");
  for (const args of [["install", "--scope", "project"], ["install", "-g"], ["plugin", "install"], ["goal", "install"]]) {
    const error = run(args, 1);
    assert.equal(existsSync(env.WRONG_CLI_LOG), false, "不得通过化简后的路径探测或加锁");
    assert.match(error, /无法确认同一份 SpecRune CLI/);
    assert.deepEqual(readdirSync(codex), []);
    assert.deepEqual(readdirSync(cwd), [".specrune"]);
    assert.deepEqual(readdirSync(join(cwd, ".specrune")), ["workflow.md"]);
  }
});

test("等待安装锁期间宿主路径变为链接，取得锁后停止写入", posixGoal, (t) => {
  const { cwd, home, env, run } = fixture(t);
  write(join(cwd, ".specrune/workflow.md"), "# workflow");
  const root = join(cwd, ".codex");
  mkdirSync(root);
  const outside = join(home, "user files");
  mkdirSync(outside);
  env.SPECRUNE_BIN = join(home, "cli");
  env.TEST_CLI = testCli();
  env.USER_FILES = outside;
  write(env.SPECRUNE_BIN, `#!/bin/sh
if [ "$1" = goal ] && [ "$2" = _install-lock ]; then
  /bin/ln -s "$USER_FILES" .codex/agents || exit 1
fi
exec "$TEST_CLI" "$@"
`);
  assert.match(run(["install", "--scope", "project"], 1), /符号链接/);
  assert.deepEqual(readdirSync(outside), []);
  assert.deepEqual(readdirSync(root), ["agents"]);
});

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
  ["旧项目 Goal", true, "hooks.json", hooksJson("python3 -B '/p/.codex/skills/specrune-goal/scripts/hook.py'")],
  ["CLI Goal", true, "hooks.json", hooksJson('"/cli with spaces/tool" goal hook').replace("SessionStart", "PreToolUse")],
  ["PATH Goal", false, "config.toml", '[[hooks.PreToolUse.hooks]]\ncommand = "specrune goal hook"\n'],
  [
    "仅有 Goal 的项目",
    true,
    "hooks.json",
    hooksJson("'/p/.codex/skills/specrune-goal/scripts/specrune-goal' hook").replace("SessionStart", "PreToolUse"),
  ],
  [
    "独立 Goal 的内联 Hook",
    false,
    "config.toml",
    '[[hooks.PreToolUse.hooks]]\ncommand = "/p/skills/specrune-goal/scripts/specrune-goal hook"\n',
  ],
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

test("真实 Codex 通过包入口注册会话与 Goal，重复安装和卸载不改变共享资产", { skip: !real }, (t) => {
  const { home, codex, cwd, run, status, env } = fixture(t, real);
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
  assert.deepEqual(readdirSync(path).sort(), [".codex-plugin", "assets", "hooks", ...(supported ? ["skills"] : [])]);
  assert.equal(active.goal.hook, supported);
  assert.deepEqual(
    readFileSync(join(path, "assets/specrune.svg")),
    readFileSync(new URL("../assets/specrune.svg", import.meta.url)),
  );
  const expected = JSON.parse(readFileSync(new URL("../hooks.json", import.meta.url))).hooks;
  for (const [group] of Object.values(expected)) {
    group.hooks[0].command = JSON.stringify(env.SPECRUNE_BIN) + " codex-hook";
  }
  if (supported) {
    expected.PreToolUse = [{
      matcher: "Bash",
      hooks: [{
        type: "command",
        command: JSON.stringify(env.SPECRUNE_BIN) + " goal hook",
        timeout: 5,
      }],
    }];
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


test("有活动或待恢复的 Goal 时拒绝可见项目中的插件写入，查询仍可用", (t) => {
  const { cwd, run, status, codex } = fixture(t);
  const receipt = join(cwd, ".specrune/.runtime/codex-goal/id.json");
  const nested = join(cwd, "a/b");
  mkdirSync(nested, { recursive: true });
  for (const phase of ["running", "archiving", "uncertain"]) {
    write(receipt, JSON.stringify({ phase }));
    for (const verb of ["install", "uninstall"]) {
      assert.match(run(["plugin", verb], 1, nested), /需要恢复的 Goal/);
    }
    assert.equal(status().installed, false);
    assert.deepEqual(readdirSync(codex), []);
  }
  if (!windows) {
    rmSync(receipt);
    symlinkSync(join(cwd, "missing-receipt"), receipt);
    assert.match(run(["plugin", "uninstall"], 1, nested), /符号链接/);
    rmSync(receipt);
  }
  write(receipt, " ".repeat(1024 * 1024) + '{"phase":"released"}');
  assert.match(run(["plugin", "install"], 1, nested), /回执过大/);
  write(receipt, JSON.stringify({ phase: "released" }));
  assert.match(run(["plugin", "install", "--dry-run"], 0, nested), /specrune@specrune-local/);
});

for (const [example, input] of [
  ["重复阶段", '{"phase":"running","phase":"released"}'],
  ["转义重复阶段", '{"phase":"running","ph\\u0061se":"archived"}'],
  ["嵌套对象重复字段", '{"phase":"archived","pins":[{"key":0,"k\\u0065y":1}]}'],
  ["无效 UTF-8", Buffer.from('{"phase":"released","note":"\xff"}', "latin1")],
  ["层级超限", '{"phase":"released","value":' + "[".repeat(129) + "]".repeat(129) + "}"],
]) {
  test(`歧义回执阻止安装与卸载并保留文件（${example}）`, {
    skip: !supported && "当前平台无可安装的 Goal 组件",
  }, (t) => {
    const { cwd, run } = fixture(t);
    const receipt = join(cwd, ".specrune/.runtime/codex-goal/id.json");
    const hooks = join(cwd, ".codex/hooks.json");
    const skill = join(cwd, ".codex/skills/specrune-goal/SKILL.md");
    write(join(cwd, ".specrune/workflow.md"), "# workflow");
    run(["goal", "install"]);
    const originalHooks = readFileSync(hooks);
    const originalSkill = readFileSync(skill);
    write(receipt, input);
    for (const verb of ["uninstall", "install"]) {
      assert.match(run(["goal", verb], 1), /Goal 回执/);
      assert.deepEqual(readFileSync(hooks), originalHooks);
      assert.deepEqual(readFileSync(skill), originalSkill);
      assert.deepEqual(readFileSync(receipt), Buffer.from(input));
    }
  });
}

test("合法回执允许各对象独立使用同名字段及含转义引号的文本", (t) => {
  const { cwd, run } = fixture(t);
  const receipt = join(cwd, ".specrune/.runtime/codex-goal/id.json");
  write(receipt, JSON.stringify({
    phase: "released",
    pins: [{ phase: "running" }, { phase: "finished" }],
    note: '😀 } "phase": "running" { \\',
  }));
  assert.match(run(["plugin", "install", "--dry-run"]), /specrune@specrune-local/);
});

test("没有回执时，工作树或回执目录锁仍阻止所有安装入口，解锁后可重试", {
  skip: !supported && "当前平台无可安装的 Goal 组件",
}, (t) => {
  const { cwd, run, codex, status } = fixture(t);
  const nested = join(cwd, "src");
  const state = join(cwd, ".specrune/.runtime/codex-goal");
  const hooks = join(cwd, ".codex/hooks.json");
  mkdirSync(nested);
  write(join(cwd, ".specrune/workflow.md"), "# workflow");
  run(["goal", "install"]);
  const before = readFileSync(hooks);
  for (const dir of [cwd, state]) {
    mkdirSync(dir, { recursive: true });
    const fd = openSync(dir, "r");
    try {
      const owner = spawnSync(testCli(), ["goal", "_install-lock"], { stdio: ["ignore", "pipe", "pipe", fd] });
      assert.equal(owner.status, 0, String(owner.stderr));
      assert.equal(String(owner.stdout).trim(), "locked");
      for (const verb of ["install", "uninstall"]) {
        for (const args of [
          ["goal", verb, "--dir", cwd], [verb, "--scope", "project", "--dir", cwd, "--force"],
          ["plugin", verb], [verb, "-g", "--force"],
        ]) {
          assert.match(run(args, 1, nested), /Goal 工作树锁/);
        }
      }
      assert.equal(status().installed, false);
      assert.deepEqual(readFileSync(hooks), before);
      assert.deepEqual(readdirSync(codex), []);
    } finally {
      closeSync(fd);
    }
    run(["goal", "install"]);
  }
  run(["goal", "uninstall"]);
  assert.equal(existsSync(hooks), false);
});

test("缺少 CLI 或未确认加锁时，各入口均停止写入并保留现有安装", {
  skip: !supported && "当前平台无可安装的 Goal 组件",
}, (t) => {
  const { cwd, env, run } = fixture(t);
  write(join(cwd, ".specrune/workflow.md"), "# workflow");
  run(["goal", "install"]);
  const hooks = join(cwd, ".codex/hooks.json");
  const before = readFileSync(hooks);
  const helper = join(cwd, "old-cli");
  env.SPECRUNE_BIN = helper;
  for (const stub of [null, "#!/bin/sh\nexit 0\n", "#!/bin/sh\necho locked\nexit 1\n"]) {
    if (stub) write(helper, stub);
    for (const verb of ["install", "uninstall"]) {
      for (const args of [["goal", verb], [verb, "--scope", "project"], ["plugin", verb], [verb, "-g"]]) {
        assert.match(run(args, 1), /Goal 工作树锁/);
        assert.deepEqual(readFileSync(hooks), before);
        assert.ok(!existsSync(join(cwd, ".codex/agents")));
      }
    }
  }
  env.SPECRUNE_BIN = testCli();
  run(["goal", "uninstall"]);
});
