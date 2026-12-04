import test from "node:test";
import assert from "node:assert/strict";

import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync, copyFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import { skillPaths } from "../plugin.js";
import { specruneSpawnPlan } from "../locate.js";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("package.json 暴露正确的包名、入口与 Node 下限", () => {
  assert.equal(pkg.name, "specrune-dsh-host");
  assert.equal(pkg.version, "0.2.0");
  // 插件包走独立分发；private 会让 npm publish 直接拒绝。
  assert.ok(!pkg.private, "安装器包不能声明 private");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.bin["specrune-dsh"], "bin/specrune-dsh.mjs");
  assert.equal(pkg.engines.node, ">=20");
  // 插件不自带 CLI：共享二进制由机器上的全局 specrune 提供，由安装器补齐。
  assert.equal(pkg.dependencies?.specrune, undefined, "插件包不应声明 specrune 依赖");
  assert.equal(pkg.scripts.test, "node --test");
  // 安装器从包根读 agents/、skills/ 与 locale/，files 白名单漏掉它们时，
  // npm pack / 全局安装出来的包会在装到一半时报 ENOENT。
  for (const rel of [
    "bin",
    "src",
    "lib",
    "agents",
    "skills",
    "plugin.js",
    "locate.js",
    "panel_follow.js",
    "cordis.patch.yml",
    "locale",
    "panel",
  ]) {
    assert.ok(pkg.files.includes(rel), `files 清单缺 ${rel}`);
  }
  // 组合包声明：DSH 的 listBundles 只认 dsh.bundle.patch，缺了它本包会被当成
  // 普通依赖，5 条组件在面板里退回没有归属的散条。
  assert.deepEqual(pkg.dsh, { bundle: { patch: "./cordis.patch.yml" } });
});

test("组合包 patch 恰好声明 5 条组件，id 与 config 是面板分组的唯一依据", () => {
  const file = join(PKG_ROOT, "cordis.patch.yml");
  assert.ok(existsSync(file), "缺 cordis.patch.yml：dsh.bundle.patch 指向的文件必须随包发布");
  const yaml = readFileSync(file, "utf8");

  const ids = [...yaml.matchAll(/- id: (\S+)/g)].map((m) => m[1]);
  assert.deepEqual(ids, [
    "specrune",
    "specrune-subagent-implement",
    "specrune-subagent-check",
    "specrune-subagent-research",
    "specrune-panel",
  ]);
  // 一条 insert 承载 5 行：面板「包含的组件」按 rows 计数，拆成 5 条 insert 也
  // 能跑，但和旧受管块逐字对不上，迁移时就无法证明「搬的是同一份」。
  assert.equal((yaml.match(/^- insert:/gm) ?? []).length, 1);

  assert.match(yaml, /- id: specrune\n      name: "specrune-dsh-host"\n      config: \{\}/);
  for (const role of ["implement", "check", "research"]) {
    assert.match(
      yaml,
      new RegExp(
        `- id: specrune-subagent-${role}\\n` +
          `      name: "@deepseek-ai/dsh-tool-subagent"\\n` +
          "      config:\\n" +
          `        provider: specrune-${role}\\n` +
          `        toolName: specrune_${role}\\n` +
          "        maxDepth: provider-managed",
      ),
      `${role} 的 provider/toolName/maxDepth 必须与旧受管块逐字一致`,
    );
  }
  assert.match(yaml, /- id: specrune-panel\n      name: "specrune-panel"\n      config: \{\}/);
});

test("宿主桥资产与 locale 都在包里", () => {
  for (const rel of [
    "plugin.js",
    "locate.js",
    "panel_follow.js",
    "locale/en.json",
    "locale/zh.json",
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "agents/specrune-research.md",
    "skills/specrune-goal/SKILL.md",
    "panel/package.json",
    "panel/lib/client.js",
    "panel/lib/index.js",
    "panel/locale/en.json",
    "panel/locale/zh.json",
  ]) {
    assert.ok(existsSync(join(PKG_ROOT, ...rel.split("/"))), `缺资产 ${rel}`);
  }
  const plugin = readFileSync(join(PKG_ROOT, "plugin.js"), "utf8");
  assert.match(plugin, /from "\.\/locate\.js"/);
  assert.match(plugin, /from "\.\/panel_follow\.js"/);

  const en = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "en.json"), "utf8"));
  const zh = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "zh.json"), "utf8"));
  assert.equal(en.meta.title, "SpecRune Host Bridge");
  assert.equal(zh.meta.title, "SpecRune 宿主桥");
});

// 定位链的档位顺序是安全属性：SPECRUNE_BIN 之后是 PATH（用户唯一能自己剥动的杆杆），
// 然后才是安装期写入的状态（整机共享 CLI）与旧中立目录 bin 档；旧档位又必须排在
// npm 平台包之前。顺序被回退时运行期只会静默用到另一代 CLI，不会有异常可抓。
test("locate.js 的定位链含 PATH 档、状态档与同目录 bin 档且顺序正确", () => {
  const src = readFileSync(join(PKG_ROOT, "locate.js"), "utf8");
  const body = src.slice(src.indexOf("export function locateSpecruneBinary()"));
  const envAt = body.indexOf('process.env["SPECRUNE_BIN"]');
  const pathAt = body.indexOf("findOnPathBinary()");
  const stateAt = body.indexOf("locateViaState()");
  const bundledAt = body.indexOf("locateViaBundledBinary()");
  const npmAt = body.indexOf("locateViaNpmPackage()");
  assert.ok(envAt >= 0, "locate 链缺 SPECRUNE_BIN 档");
  assert.ok(pathAt > envAt, "PATH 档必须排在 SPECRUNE_BIN 之后、状态档之前");
  assert.ok(stateAt > pathAt, "状态里的 cliPath 必须排在 PATH 档之后");
  assert.ok(bundledAt > stateAt, "旧中立目录 bin 档必须排在状态档之后（迁移期兜底）");
  assert.ok(npmAt > bundledAt, "npm 平台包档必须排在同目录 bin 档之后");
  assert.match(src, /join\(neutralDir\(\), "bin", BIN_NAME\)/);
  // 运行时不做 npm 探测：状态档只读安装期写下的绝对路径。
  assert.ok(!src.includes("npm root"), "locate.js 不应在运行时 spawn npm");
});

test("面板 specruneExe 含 PATH 档、状态档与中立目录 bin 档且顺序正确", () => {
  const src = readFileSync(join(PKG_ROOT, "panel", "lib", "index.js"), "utf8");
  const body = src.slice(src.indexOf("const specruneExe = () => {"));
  // 锚可选链：面板第二档是 `process.env.SPECRUNE_BIN?.trim()`。锚裸名会先命中
  // 上面的 SPECRUNE_BIN_APP，于是这条顺序断言实际只证明「PATH 档在 APP 档之后」。
  const envAt = body.indexOf("process.env.SPECRUNE_BIN?.");
  const pathAt = body.indexOf("findOnPathExe()");
  const stateAt = body.indexOf("locateViaState()");
  const bundledAt = body.indexOf("locateViaBundledBinary()");
  const npmAt = body.indexOf("locateViaNpmPackage()");
  assert.ok(envAt >= 0, "面板定位链缺 SPECRUNE_BIN 档");
  assert.ok(pathAt > envAt, "面板的 PATH 档必须排在 SPECRUNE_BIN 之后、状态档之前");
  assert.ok(stateAt > pathAt, "面板的状态档必须排在 PATH 档之后");
  assert.ok(bundledAt > stateAt, "面板的旧中立目录 bin 档必须排在状态档之后");
  assert.ok(npmAt > bundledAt, "面板的 npm 平台包档必须排在同目录 bin 档之后");
  // panel/lib → 中立目录：向上两级 + bin。
  assert.match(src, /"\.\.",\s*"\.\.",\s*"bin"/);
  assert.ok(!src.includes("npm root"), "面板不应在运行时 spawn npm");
});

test("locate.js 的状态档：只认存在的文件，其余落下一档", () => {
  const neutral = mkdtempSync(join(tmpdir(), "specrune-locate-state-"));
  copyFileSync(join(PKG_ROOT, "locate.js"), join(neutral, "locate.js"));
  const shared = join(neutral, "shared-cli");
  writeFileSync(shared, "#!/bin/sh\n");
  const legacyBin = join(neutral, "bin", "specrune" + (process.platform === "win32" ? ".exe" : ""));
  mkdirSync(dirname(legacyBin), { recursive: true });
  writeFileSync(legacyBin, "#!/bin/sh\n");
  const statePath = join(neutral, "specrune-install.json");
  const locate = (state, { cwd = process.cwd() } = {}) => {
    if (state === null) rmSync(statePath, { force: true });
    else writeFileSync(statePath, typeof state === "string" ? state : JSON.stringify(state));
    // 对绝对路径直接 import() 在 Windows 上会被当成协议 `c:`，报
    // ERR_UNSUPPORTED_ESM_URL_SCHEME，必须经 pathToFileURL 转成地址。探针跑在 -e 里、
    // 没有本文件的绑定，地址要在测试进程里算好再嵌进代码串。
    const probe = spawnSync(
      process.execPath,
      [
        "--input-type=module",
        "-e",
        `const m = await import(${JSON.stringify(pathToFileURL(join(neutral, "locate.js")).href)});` +
          "process.stdout.write(m.locateSpecruneBinary());",
      ],
      { env: { PATH: "", PATH_ORIG: "" }, cwd, encoding: "utf8" },
    );
    assert.equal(probe.status, 0, probe.stderr);
    return probe.stdout;
  };

  // ① 状态里的共享 CLI 命中即用，比旧 <neutral>/bin 更优先。
  assert.equal(locate({ cliPath: shared }), shared);
  // ② 记录指向已删文件：落回旧 <neutral>/bin（迁移期兜底不能断）。
  assert.equal(locate({ cliPath: join(neutral, "gone") }), legacyBin);
  // ③ 指向目录：existsSync 能过，但 spawn 它只会 EISDIR——同样落下一档。
  assert.equal(locate({ cliPath: neutral }), legacyBin);
  // ④ 状态坏 JSON / 无 cliPath / 无状态文件：都不得抛，均落下一档。
  assert.equal(locate("{坏 JSON"), legacyBin);
  assert.equal(locate({ version: "0.2.0" }), legacyBin);
  assert.equal(locate(null), legacyBin);
  // ⑤ 相对路径不可信：解析基准是 DSH 进程的 cwd（可能是任意目录），一律落档。
  // 故意在 cwd 下放一个同名文件——不校验 isAbsolute 的实现会把它当命中。
  assert.equal(locate({ cliPath: "shared-cli" }, { cwd: neutral }), legacyBin);
  // ⑥ 被写坏的巨型文件：先卡体积，不进 JSON.parse。
  assert.equal(locate({ cliPath: shared, padding: "x".repeat(80 * 1024) }), legacyBin);
});

test("locate.js 的 PATH 档在 win32 上自己找 .exe 再 .cmd/.bat", () => {
  // CreateProcess 对裸名只补 .exe，不会按 PATHEXT 找 npm 的 specrune.cmd；这条分支
  // 被 process.platform 挡着，Linux 上跑不到行为，只能钉形态与顺序。
  const src = readFileSync(join(PKG_ROOT, "locate.js"), "utf8");
  const exeAt = src.indexOf('findOnPath("specrune.exe")');
  const cmdAt = src.indexOf('"specrune.cmd"');
  const batAt = src.indexOf('"specrune.bat"');
  assert.ok(exeAt > 0, "win32 的 PATH 档要先找 specrune.exe");
  assert.ok(cmdAt > exeAt, "再找 specrune.cmd（顺序与 pi/opencode 一致）");
  assert.ok(batAt > cmdAt, "最后补 specrune.bat：npm 的 bin 也可能被指到 .bat shim");
});

test("locate.js 的 spawn 计划：.cmd 必须经 cmd.exe /d /s /c", () => {
  const native = specruneSpawnPlan("/opt/specrune", ["hook-serve"]);
  assert.deepEqual(native, { command: "/opt/specrune", args: ["hook-serve"], options: {} });

  const shim = specruneSpawnPlan(join("C:\\npm", "specrune.cmd"), ["hook-serve", "--flag"]);
  assert.equal(shim.command, process.env.ComSpec || "cmd.exe");
  assert.deepEqual(shim.args.slice(0, 3), ["/d", "/s", "/c"]);
  // 路径含空格、参数含引号都要能被 cmd 还原：每个参数单独加引号并转义内部引号。
  assert.equal(shim.args[3], `"\"${join("C:\\npm", "specrune.cmd")}\" \"hook-serve\" \"--flag\""`);
  assert.equal(shim.options.windowsVerbatimArguments, true);

  // plugin.js 的两处 spawn 都必须走这份计划，直接 spawn 定位结果会在 Windows 上 EINVAL。
  const source = readFileSync(join(PKG_ROOT, "plugin.js"), "utf8");
  assert.equal((source.match(/specruneSpawnPlan\(/g) ?? []).length, 2, "bridge 与 runCliJson 都要走 specruneSpawnPlan");
  assert.doesNotMatch(source, /spawn\(locateSpecruneBinary\(\)/, "不得把定位结果直接塞给 spawn");
});

test("goal 技能正文：先建 goal、被拒才等确认，且不教用户敲命令", () => {
  const skill = readFileSync(join(PKG_ROOT, "skills", "specrune-goal", "SKILL.md"), "utf8");
  const desc = skill.split("---")[1] ?? "";
  // 命令已删；description 里留 /specrune-goal 会教用户敲一个不存在的东西。
  assert.ok(!desc.includes("/specrune-goal"), "description 不应再提斜杠命令");
  assert.ok(
    desc.includes("无人值守") && desc.includes("leaving"),
    "description 应保留中英触发词——没有命令时它是唯一的发现入口",
  );
  // 宿主用极简 YAML 解析 frontmatter：值里出现未加引号的 ": " 会让它静默丢弃整条
  // description（无日志无报错），技能就再也匹配不上。插件技能不在 embedded 的
  // 描述预算闸门里，只能在这里守。
  const descValue = (desc.match(/^description:\s*(.+)$/m) ?? [])[1] ?? "";
  // 整体加引号是规范允许的写法（引号内出现 `: ` 不再有歧义），不能误报。
  const quoted = descValue.startsWith('"') || descValue.startsWith("'");
  assert.ok(
    quoted || !descValue.includes(": "),
    "description 含未加引号的 `: `，宿主会静默丢弃它；要么去掉冒号，要么整体加引号",
  );
  // 自然语言路径上用户那句就是授权，所以先 create_goal；等确认只是兜底。
  // 顺序反过来会让人睡着的用户卡在确认上。
  assert.ok(
    skill.includes("Only if `create_goal` is refused"),
    "步骤应是「先建 goal，被拒才等确认」",
  );
  assert.ok(
    !skill.includes("Print the objective and wait"),
    "不该回到「固定先等确认」——那正是命令时代留下的补丁",
  );
});

// ── 技能正文查找：项目 → 全局两档（回归 2026-11-17 的 global-only bug）──
// DSH 只支持 global scope（`specrune init` 不建项目 .agents/，CLI 把共享技能写到
// ~/.agents/skills）。旧 readSkillBody 只查项目根，三个命令在真实项目里全报「找不到正文」。
// 这些用例用假 HOME，不依赖真实 ~/.agents，干净 CI runner 上也能跑。
test("skillPaths：项目在前、全局在后，顺序固定", () => {
  const project = resolve("/tmp/some-project");
  const paths = skillPaths(project, "specrune-next");
  assert.equal(paths.length, 2);
  assert.ok(paths[0].endsWith(join(".agents", "skills", "specrune-next", "SKILL.md")));
  assert.ok(paths[0].includes("some-project"), "第一档应是项目根");
  assert.ok(paths[1].includes(".agents"), "第二档应是全局 ~/.agents/skills");
  assert.notEqual(paths[0], paths[1], "两档不能是同一条路径");
});

test("skillPaths 命中：项目无 .agents 时，全局档仍能命中（假 HOME）", () => {
  const fakeHome = mkdtempSync(join(tmpdir(), "specrune-skill-home-"));
  const project = mkdtempSync(join(tmpdir(), "specrune-skill-proj-"));
  const globalSkill = join(fakeHome, ".agents", "skills", "specrune-next", "SKILL.md");
  mkdirSync(dirname(globalSkill), { recursive: true });
  writeFileSync(globalSkill, "---\nname: specrune-next\n---\n--- body ---\n正文\n");

  const prevHome = process.env.HOME;
  const prevProfile = process.env.USERPROFILE;
  process.env.HOME = fakeHome;
  process.env.USERPROFILE = fakeHome;
  try {
    // 项目里没有 .agents/，第一档不存在；第二档（假 HOME 的全局根）必须命中。
    assert.ok(!existsSync(join(project, ".agents", "skills", "specrune-next", "SKILL.md")));
    const hit = skillPaths(project, "specrune-next").find((p) => existsSync(p));
    assert.equal(hit, globalSkill, "项目无 .agents 时必须命中全局档");
  } finally {
    process.env.HOME = prevHome;
    process.env.USERPROFILE = prevProfile;
  }
});

test("skillPaths 命中：项目与全局都有时，项目版胜（项目优先）", () => {
  const fakeHome = mkdtempSync(join(tmpdir(), "specrune-skill-home2-"));
  const project = mkdtempSync(join(tmpdir(), "specrune-skill-proj2-"));
  const globalSkill = join(fakeHome, ".agents", "skills", "specrune-next", "SKILL.md");
  const projectSkill = join(project, ".agents", "skills", "specrune-next", "SKILL.md");
  mkdirSync(dirname(globalSkill), { recursive: true });
  mkdirSync(dirname(projectSkill), { recursive: true });
  writeFileSync(globalSkill, "---\nname: global\n---\n全局\n");
  writeFileSync(projectSkill, "---\nname: project\n---\n项目\n");

  const prevHome = process.env.HOME;
  const prevProfile = process.env.USERPROFILE;
  process.env.HOME = fakeHome;
  process.env.USERPROFILE = fakeHome;
  try {
    const hit = skillPaths(project, "specrune-next").find((p) => existsSync(p));
    assert.equal(hit, projectSkill, "两处都有时项目版应胜出");
  } finally {
    process.env.HOME = prevHome;
    process.env.USERPROFILE = prevProfile;
  }
});
