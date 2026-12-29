import test from "node:test";
import assert from "node:assert/strict";

// 对应契约见 req:plugins/dsh-panel-state#scope（面板迁出、保留历史状态）。

import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import { roleSkillInstruction, skillPaths } from "../plugin.js";
import { specruneSpawnPlan } from "../locate.js";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("标准组合包 manifest：包名、版本、入口与引擎", () => {
  assert.equal(pkg.name, "specrune-dsh-host");
  assert.equal(pkg.version, "0.5.0");
  assert.ok(!pkg.private, "组合包不能声明 private");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.main, "plugin.js");
  assert.equal(pkg.bin["specrune-dsh"], "bin/specrune-dsh.mjs");
  assert.equal(pkg.scripts.test, "node --test");
  assert.equal(pkg.engines.node, ">=20");
  assert.equal(pkg.engines.dsh, "^0.4.0-rc.1");
  // 源仓库不写 specrune 依赖：版本由 npm/stage.mjs 打包时注入（本地目录安装没有）。
  assert.equal(pkg.dependencies?.specrune, undefined, "源 package.json 不应固定 specrune 依赖");
});

test("exports 只公开宿主桥、包信息、图标与语言文件", () => {
  assert.deepEqual(pkg.exports, {
    ".": "./plugin.js",
    "./package.json": "./package.json",
    "./icon": "./icon.svg",
    "./locale/*.json": "./locale/*.json",
  });
  for (const [key, target] of Object.entries(pkg.exports)) {
    if (key.includes("*")) continue;
    assert.ok(existsSync(join(PKG_ROOT, target)), `exports["${key}"] 指向的文件不存在：${target}`);
  }
  for (const locale of ["en", "zh"]) {
    assert.ok(existsSync(join(PKG_ROOT, "locale", `${locale}.json`)));
  }
});

test("DSH 仅加载宿主组合包，移除面板的 web client", () => {
  assert.deepEqual(pkg.dsh, {
    manifestVersion: 1,
    bundle: { patch: "./cordis.patch.yml" },
  });
});

test("files 白名单覆盖运行时需要的全部目录与文件（不再有 src/lib）", () => {
  for (const rel of [
    "bin",
    "agents",
    "skills",
    "plugin.js",
    "locate.js",
    "state-dir.mjs",
    "quarantine.mjs",
    "cordis.patch.yml",
    "locale",
    "icon.svg",
  ]) {
    assert.ok(pkg.files.includes(rel), `files 清单缺 ${rel}`);
  }
  for (const gone of ["src", "lib", "panel", "panel_follow.js"]) {
    assert.ok(!pkg.files.includes(gone), `files 不该再列 ${gone}`);
  }
});

test("组合包 patch 只声明宿主桥与 implement、check、research 三个委派工具", () => {
  const file = join(PKG_ROOT, "cordis.patch.yml");
  assert.ok(existsSync(file), "缺 cordis.patch.yml：dsh.bundle.patch 指向的文件必须随包发布");
  const yaml = readFileSync(file, "utf8");

  const ids = [...yaml.matchAll(/- id: (\S+)/g)].map((m) => m[1]);
  assert.deepEqual(ids, [
    "specrune",
    "specrune-subagent-implement",
    "specrune-subagent-check",
    "specrune-subagent-research",
  ]);
  assert.equal((yaml.match(/^- insert:/gm) ?? []).length, 1);
  assert.equal((yaml.match(/^\s+name:/gm) ?? []).length, 4, "每个组件都必须有独立的 id 和 name");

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
          "        maxDepth: 1",
      ),
      `${role} 的 provider/toolName/maxDepth 必须是 DSH 0.4 的 local provider 形状`,
    );
  }
  // DSH 0.4 的 tool-subagent 删了 persona/toolFilter；不给 agentPreset——preset 是
  // 独立挂载的子树，persona-only 会让子代理丢掉全部文件/shell 工具。
  assert.doesNotMatch(yaml, /^\s+agentPreset:/m, "角色行不该写 agentPreset 配置");
  assert.doesNotMatch(yaml, /maxDepth:\s*provider-managed/, "maxDepth 必须是数字 1，不能是旧值 provider-managed");
});

test("宿主桥资产与 locale 都在包里", () => {
  for (const rel of [
    "plugin.js",
    "locate.js",
    "state-dir.mjs",
    "quarantine.mjs",
    "icon.svg",
    "locale/en.json",
    "locale/zh.json",
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "agents/specrune-research.md",
    "skills/specrune-goal/SKILL.md",
  ]) {
    assert.ok(existsSync(join(PKG_ROOT, ...rel.split("/"))), `缺资产 ${rel}`);
  }
  const plugin = readFileSync(join(PKG_ROOT, "plugin.js"), "utf8");
  assert.match(plugin, /from "\.\/locate\.js"/);
  assert.match(plugin, /from "\.\/quarantine\.mjs"/);

  const en = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "en.json"), "utf8"));
  const zh = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "zh.json"), "utf8"));
  assert.equal(en.meta.title, "SpecRune Host Bridge");
  assert.equal(zh.meta.title, "SpecRune 宿主桥");
  assert.ok(en.meta.description && zh.meta.description);
});

test("宿主图标采用新版 SpecRune 羽翼和对勾", () => {
  const icon = readFileSync(join(PKG_ROOT, "icon.svg"), "utf8");
  assert.match(icon, /<svg\b/);
  for (const color of ["#242943", "#FFF7E5", "#6CE7B8"]) {
    assert.ok(icon.includes(color), `图标缺少 ${color}`);
  }
});

// 定位链：覆盖 → 自身依赖树 → PATH → 裸名。旧的三档（状态文件 / 中立目录 bin /
// $DSH_HOME/specrune/bin）随自定义安装器一起删除。
test("locate.js 的定位链：APP → ENV → 依赖树 → PATH → 裸名，且旧档已删", () => {
  const src = readFileSync(join(PKG_ROOT, "locate.js"), "utf8");
  const body = src.slice(src.indexOf("export function locateSpecruneBinary()"));
  const appAt = body.indexOf('process.env["SPECRUNE_BIN_APP"]');
  const envAt = body.indexOf('process.env["SPECRUNE_BIN"]');
  const treeAt = body.indexOf("locateViaDependencyTree()");
  const pathAt = body.indexOf("findOnPathBinary()");
  assert.ok(appAt >= 0 && envAt > appAt, "SPECRUNE_BIN_APP 必须排在 SPECRUNE_BIN 之前");
  assert.ok(treeAt > envAt, "依赖树档必须排在显式覆盖之后");
  assert.ok(pathAt > treeAt, "PATH 档必须排在依赖树之后");
  assert.ok(body.indexOf("return BIN_NAME") > pathAt, "全不命中交回 PATH 裸名");
  for (const gone of ["locateViaState", "locateViaBundledBinary", "specrune-install.json", "specrune\", \"bin\""]) {
    assert.ok(!src.includes(gone), `locate.js 还留着旧定位档：${gone}`);
  }
  assert.ok(!src.includes("npm root"), "locate.js 不应在运行时 spawn npm");
});

test("locate.js 的依赖树档认三种布局：pnpm 兄弟、提升 node_modules、都没有", async () => {
  const name =
    process.platform === "win32" ? "specrune.exe" : "specrune";
  const platformPkg = {
    "linux-x64": "specrune-linux-x64",
    "linux-arm64": "specrune-linux-arm64",
    "darwin-x64": "specrune-darwin-x64",
    "darwin-arm64": "specrune-darwin-arm64",
    "win32-x64": "specrune-windows-x64",
    "win32-arm64": "specrune-windows-arm64",
  }[`${process.platform}-${process.arch}`];
  if (!platformPkg) return; // 不支持的平台上只测源码形态

  const saved = {
    app: process.env.SPECRUNE_BIN_APP,
    bin: process.env.SPECRUNE_BIN,
    path: process.env.PATH,
    pathWin: process.env.Path,
  };
  try {
    delete process.env.SPECRUNE_BIN_APP;
    delete process.env.SPECRUNE_BIN;
    process.env.PATH = "";
    process.env.Path = "";

    const imports = [];
    const plant = (file) => {
      mkdirSync(dirname(file), { recursive: true });
      writeFileSync(file, "#!/bin/sh\n");
    };

    // ① 提升布局：<root>/node_modules/<pkg>/bin/<BIN>
    const tempRoot = realpathSync(tmpdir());
    const hoist = mkdtempSync(join(tempRoot, "specrune-locate-hoist-"));
    plant(join(hoist, "node_modules", platformPkg, "bin", name));
    const hoistLocate = join(hoist, "node_modules", "specrune-dsh-host", "locate.js");
    mkdirSync(dirname(hoistLocate), { recursive: true });
    writeFileSync(hoistLocate, readFileSync(join(PKG_ROOT, "locate.js"), "utf8"));
    imports.push(hoist);

    // ② pnpm 的 .pnpm 兄弟布局：<root>/node_modules/.pnpm/<host>/node_modules/<pkg>/bin/<BIN>
    const pnpm = mkdtempSync(join(tempRoot, "specrune-locate-pnpm-"));
    const pnpmNodeModules = join(pnpm, "node_modules", ".pnpm", `specrune-dsh-host@${pkg.version}`, "node_modules");
    plant(join(pnpmNodeModules, platformPkg, "bin", name));
    const pnpmLocate = join(pnpmNodeModules, "specrune-dsh-host", "locate.js");
    mkdirSync(dirname(pnpmLocate), { recursive: true });
    writeFileSync(pnpmLocate, readFileSync(join(PKG_ROOT, "locate.js"), "utf8"));
    imports.push(pnpm);

    // ③ 都没有：落回裸名（让 spawn 报 ENOENT）。
    const bare = mkdtempSync(join(tempRoot, "specrune-locate-bare-"));
    writeFileSync(join(bare, "locate.js"), readFileSync(join(PKG_ROOT, "locate.js"), "utf8"));

    const hoistMod = await import(pathToFileURL(hoistLocate).href);
    assert.equal(hoistMod.locateSpecruneBinary(), join(hoist, "node_modules", platformPkg, "bin", name));
    const pnpmMod = await import(pathToFileURL(pnpmLocate).href);
    assert.equal(pnpmMod.locateSpecruneBinary(), join(pnpmNodeModules, platformPkg, "bin", name));
    const bareMod = await import(pathToFileURL(join(bare, "locate.js")).href);
    assert.equal(bareMod.locateSpecruneBinary(), name);

    // 显式覆盖优先于依赖树。
    process.env.SPECRUNE_BIN = join(bare, "my-specrune");
    assert.equal(hoistMod.locateSpecruneBinary(), join(bare, "my-specrune"));
    process.env.SPECRUNE_BIN_APP = join(bare, "app-specrune");
    assert.equal(hoistMod.locateSpecruneBinary(), join(bare, "app-specrune"));

    for (const dir of [hoist, pnpm, bare]) rmSync(dir, { recursive: true, force: true });
  } finally {
    process.env.SPECRUNE_BIN_APP = saved.app ?? "";
    process.env.SPECRUNE_BIN = saved.bin ?? "";
    if (saved.app === undefined) delete process.env.SPECRUNE_BIN_APP;
    if (saved.bin === undefined) delete process.env.SPECRUNE_BIN;
    process.env.PATH = saved.path ?? "";
    if (saved.pathWin !== undefined) process.env.Path = saved.pathWin;
  }
});

test("locate.js 的 PATH 档在 win32 上自己找 .exe 再 .cmd/.bat", () => {
  const src = readFileSync(join(PKG_ROOT, "locate.js"), "utf8");
  const exeAt = src.indexOf('findOnPath("specrune.exe")');
  const cmdAt = src.indexOf('"specrune.cmd"');
  const batAt = src.indexOf('"specrune.bat"');
  assert.ok(exeAt > 0, "win32 的 PATH 档要先找 specrune.exe");
  assert.ok(cmdAt > exeAt, "再找 specrune.cmd（顺序与 pi/opencode 一致）");
  assert.ok(batAt > cmdAt, "最后补 specrune.bat");
});

test("locate.js 的 spawn 计划：.cmd 必须经 cmd.exe /d /s /c", () => {
  const native = specruneSpawnPlan("/opt/specrune", ["hook-serve"]);
  assert.deepEqual(native, { command: "/opt/specrune", args: ["hook-serve"], options: {} });

  const shim = specruneSpawnPlan(join("C:\\npm", "specrune.cmd"), ["hook-serve", "--flag"]);
  assert.equal(shim.command, process.env.ComSpec || "cmd.exe");
  assert.deepEqual(shim.args.slice(0, 3), ["/d", "/s", "/c"]);
  assert.equal(shim.args[3], `"\"${join("C:\\npm", "specrune.cmd")}\" \"hook-serve\" \"--flag\""`);
  assert.equal(shim.options.windowsVerbatimArguments, true);

  const source = readFileSync(join(PKG_ROOT, "plugin.js"), "utf8");
  assert.equal(
    (source.match(/specruneSpawnPlan\(/g) ?? []).length,
    3,
    "bridge、runCliJson 与技能自动安装都要走 specruneSpawnPlan",
  );
  assert.doesNotMatch(source, /spawn\(locateSpecruneBinary\(\)/, "不得把定位结果直接塞给 spawn");
});

// DSH 0.4 subagent provider 契约：本地 continuable provider，不实现 start / prepareContinuable。
test("plugin.js 的 subagent provider 形状是 DSH 0.4 的 local continuable provider", () => {
  const source = readFileSync(join(PKG_ROOT, "plugin.js"), "utf8");
  assert.match(source, /continuable: true/);
  assert.match(source, /agentPreset: false/);
  assert.match(source, /depthLimit: true/);
  assert.match(source, /inheritsParentContext: false/);
  // 旧 API 的残迹必须删干净：有 start 就会被当 external provider，子代理不能续聊。
  for (const gone of ["prepareContinuable", "compileSeed", "loadSubagentDriver", "prefixPromptWithRole", "recordRoleForChild", "toolFilter", "dsh-subagent-in-process-driver"]) {
    assert.ok(!source.includes(gone), `plugin.js 还留着旧 subagent API：${gone}`);
  }
  // 角色正文经 subagent/start 注入子代理自己的 system prompt section。
  assert.match(source, /subagent\/start/);
  assert.match(source, /ROLE_SECTION\s*=\s*"specrune:role"/);
  assert.match(source, /DEPLOYMENT_PERSONA_PREFIX/);
  // 自带技能经宿主技能注册表注册。
  assert.match(source, /skills\.register\(/);
  assert.match(source, /name: "specrune-goal"/);
  assert.match(source, /source: "bundled"/);
  assert.match(source, /resourceBase:\s*\{\s*kind:\s*"directory",\s*path:\s*skill\.dir\s*\}/);
});

test("apply 的 subagent provider 与技能注册（假 ctx）", async () => {
  const mod = await import("../plugin.js");
  const providers = [];
  const skills = [];
  const sections = [];
  const cleanups = [];
  const fakeCtx = {
    systemPrompt: {
      section: (s) => {
        sections.push(s);
        return () => {};
      },
      context: () => () => {},
      getSectionOrder: () => 10,
      getContextOrder: () => 20,
    },
    on: () => () => {},
    effect: (fn) => {
      const d = fn();
      if (typeof d === "function") cleanups.push(d);
      return () => {};
    },
    inject: (deps, cb) => {
      if (deps.includes("subagents")) {
        cb({
          subagents: { registerProvider: (p) => providers.push(p) },
          agents: { get: () => undefined },
          on: () => () => {},
          effect: (fn, _label) => {
            const d = fn();
            if (typeof d === "function") cleanups.push(d);
            return () => {};
          },
        });
      }
      if (deps.includes("skills")) {
        cb({
          skills: { register: (s) => (skills.push(s), () => {}) },
          effect: (fn) => {
            const d = fn();
            if (typeof d === "function") cleanups.push(d);
            return () => {};
          },
        });
      }
    },
    logger: { info: () => {}, warn: () => {} },
  };

  const saved = process.env.DSH_HOME;
  process.env.DSH_HOME = mkdtempSync(join(tmpdir(), "specrune-dsh-apply-"));
  try {
    mod.apply(fakeCtx, { autoInstallSkills: false });
    for (const d of cleanups) d();
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  }

  assert.deepEqual(
    providers.map((p) => p.name).sort(),
    ["specrune-check", "specrune-implement", "specrune-research"],
  );
  for (const p of providers) {
    assert.equal(p.continuable, true);
    assert.equal(p.start, undefined, "continuable provider 不得实现 start");
    assert.equal(p.inheritsParentContext, false);
    assert.deepEqual(p.capabilities, {
      agentOptions: true,
      agentPreset: false,
      depthLimit: true,
    });
  }
  assert.equal(skills.length, 1);
  assert.equal(skills[0].name, "specrune-goal");
  assert.equal(skills[0].source, "bundled");
  assert.equal(skills[0].resourceBase.kind, "directory");
  assert.ok(skills[0].resourceBase.path.endsWith(join("skills", "specrune-goal")));
  assert.ok(skills[0].description.length > 0);
  assert.ok(skills[0].content.includes("specrune-goal"), "技能正文应随包内容加载");
});

test("goal 技能正文：先建 goal、被拒才等确认，且不教用户敲命令", () => {
  const skill = readFileSync(join(PKG_ROOT, "skills", "specrune-goal", "SKILL.md"), "utf8");
  const desc = skill.split("---")[1] ?? "";
  assert.ok(!desc.includes("/specrune-goal"), "description 不应再提斜杠命令");
  assert.ok(desc.includes("无人值守") && desc.includes("leaving"), "description 应保留中英触发词");
  const descValue = (desc.match(/^description:\s*(.+)$/m) ?? [])[1] ?? "";
  const quoted = descValue.startsWith('"') || descValue.startsWith("'");
  assert.ok(quoted || !descValue.includes(": "), "description 含未加引号的 `: ` 会被宿主静默丢弃");
  assert.ok(skill.includes("Only if `create_goal` is refused"), "步骤应是「先建 goal，被拒才等确认」");
  assert.ok(!skill.includes("Print the objective and wait"), "不该回到「固定先等确认」");
});

test("skillPaths：项目原生/共享在前、用户原生/旧共享兜底，顺序固定", () => {
  const project = resolve("/tmp/some-project");
  const paths = skillPaths(project, "specrune-next");
  assert.equal(paths.length, 4);
  assert.ok(paths[0].endsWith(join(".dsh", "skills", "specrune-next", "SKILL.md")));
  assert.ok(paths[0].includes("some-project"), "第一档应是项目 .dsh/skills");
  assert.ok(paths[1].endsWith(join(".agents", "skills", "specrune-next", "SKILL.md")));
  assert.ok(paths[2].endsWith(join("skills", "specrune-next", "SKILL.md")));
  assert.ok(paths[3].includes(".agents"), "最后一档应是旧全局 ~/.agents/skills 兜底");
});

test("roleSkillInstruction：DSH 原生全局与旧全局兜底都进入角色提示", () => {
  const fake = resolve("/tmp/specrune-role-dsh-home");
  const saved = process.env.DSH_HOME;
  process.env.DSH_HOME = fake;
  try {
    const text = roleSkillInstruction("check");
    assert.ok(text.includes(join(fake, "skills", "<name>", "SKILL.md")), "应使用 DSH_HOME 指向原生目录");
    assert.ok(
      text.includes(join(homedir(), ".agents", "skills", "<name>", "SKILL.md")),
      "应保留旧全局 .agents/skills 作为兜底",
    );
    assert.match(text, /legacy global fallback/);
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  }
});

test("check 角色模板带 fan-out 只读 lens 边界", () => {
  const text = readFileSync(join(PKG_ROOT, "agents", "specrune-check.md"), "utf8").toLowerCase();
  for (const needle of ["fan-out read-only", "requirements", "engineering", "read-only", "lenscandidate: green|red", "frozen diff", "never edit any file", "single-check mode"]) {
    assert.ok(text.includes(needle), `specrune-check.md 缺 ${needle}`);
  }
});

test("DSH 角色模板：原生全局支持 DSH_HOME 并保留旧全局兜底", () => {
  for (const rel of ["agents/specrune-check.md", "agents/specrune-implement.md"]) {
    const text = readFileSync(join(PKG_ROOT, rel), "utf8");
    assert.match(text, /\$DSH_HOME\/skills\/<name>\/SKILL\.md/, `${rel} 应使用 DSH_HOME`);
    assert.match(text, /\$DSH_HOME.*~\/\.agents\/skills\/<name>\/SKILL\.md.*legacy global fallback/, `${rel} 应保留旧全局兜底`);
  }
});

test("skillPaths 命中：项目无技能时，DSH 原生全局档仍能命中（假 HOME）", () => {
  const fakeHome = mkdtempSync(join(tmpdir(), "specrune-skill-home-"));
  const project = mkdtempSync(join(tmpdir(), "specrune-skill-proj-"));
  const globalSkill = join(fakeHome, ".dsh", "skills", "specrune-next", "SKILL.md");
  mkdirSync(dirname(globalSkill), { recursive: true });
  writeFileSync(globalSkill, "---\nname: specrune-next\n---\n--- body ---\n正文\n");

  const prevHome = process.env.HOME;
  const prevProfile = process.env.USERPROFILE;
  const prevDshHome = process.env.DSH_HOME;
  process.env.HOME = fakeHome;
  process.env.USERPROFILE = fakeHome;
  process.env.DSH_HOME = join(fakeHome, ".dsh");
  try {
    assert.ok(!existsSync(join(project, ".agents", "skills", "specrune-next", "SKILL.md")));
    const hit = skillPaths(project, "specrune-next").find((p) => existsSync(p));
    assert.equal(hit, globalSkill, "项目无技能时必须命中 DSH 原生全局档");
  } finally {
    process.env.HOME = prevHome;
    process.env.USERPROFILE = prevProfile;
    if (prevDshHome === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = prevDshHome;
  }
});

test("skillPaths 命中：项目与全局都有时，项目版胜（项目优先）", () => {
  const fakeHome = mkdtempSync(join(tmpdir(), "specrune-skill-home2-"));
  const project = mkdtempSync(join(tmpdir(), "specrune-skill-proj2-"));
  const globalSkill = join(fakeHome, ".dsh", "skills", "specrune-next", "SKILL.md");
  const projectSkill = join(project, ".agents", "skills", "specrune-next", "SKILL.md");
  mkdirSync(dirname(globalSkill), { recursive: true });
  mkdirSync(dirname(projectSkill), { recursive: true });
  writeFileSync(globalSkill, "---\nname: global\n---\n全局\n");
  writeFileSync(projectSkill, "---\nname: project\n---\n项目\n");

  const prevHome = process.env.HOME;
  const prevProfile = process.env.USERPROFILE;
  const prevDshHome = process.env.DSH_HOME;
  process.env.HOME = fakeHome;
  process.env.USERPROFILE = fakeHome;
  process.env.DSH_HOME = join(fakeHome, ".dsh");
  try {
    const hit = skillPaths(project, "specrune-next").find((p) => existsSync(p));
    assert.equal(hit, projectSkill, "两处都有时项目版应胜出");
  } finally {
    process.env.HOME = prevHome;
    process.env.USERPROFILE = prevProfile;
    if (prevDshHome === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = prevDshHome;
  }
});

// ── 状态目录与旧安装隔离 ──
test("state-dir 仅保留旧状态目录定位，不再提供面板状态路径", async () => {
  const mod = await import("../state-dir.mjs");
  const saved = process.env.DSH_HOME;
  const fake = mkdtempSync(join(tmpdir(), "specrune-state-dir-"));
  try {
    process.env.DSH_HOME = fake;
    assert.equal(mod.stateDir(), join(fake, "specrune", "state"));
    assert.equal(mod.activeRepoFile, undefined);
    assert.equal(mod.uiStateFile, undefined);
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
    rmSync(fake, { recursive: true, force: true });
  }
});

test("quarantineLegacy：只搬代码类条目，state/ 原地；幂等；dry-run 不落盘", async () => {
  const mod = await import("../quarantine.mjs");
  const saved = process.env.DSH_HOME;
  const home = mkdtempSync(join(tmpdir(), "specrune-quarantine-"));
  const root = join(home, "specrune");
  const seed = () => {
    mkdirSync(join(root, "state"), { recursive: true });
    writeFileSync(join(root, "state", "active-repo"), "/repo\n");
    writeFileSync(join(root, "state", "ui-state.json"), '{"collapsed":true}');
    writeFileSync(join(root, "specrune-install.json"), JSON.stringify({
      version: "0.2.0",
      cliPath: "/bin/specrune",
      files: [{ path: "plugin.js" }, { path: "state/active-repo" }],
    }));
    writeFileSync(join(root, "plugin.js"), "legacy");
    writeFileSync(join(root, "locate.js"), "legacy");
    mkdirSync(join(root, "panel", "lib"), { recursive: true });
    writeFileSync(join(root, "panel", "lib", "index.js"), "legacy");
    writeFileSync(join(root, "user-note.txt"), "keep me");
  };
  seed();
  try {
    process.env.DSH_HOME = home;
    const dry = mod.quarantineLegacy({ mode: "dry-run", log: () => {} });
    assert.equal(dry.action, "dry-run");
    assert.ok(dry.planned.includes("plugin.js") && dry.planned.includes("panel"));
    assert.ok(!dry.planned.includes("state") && !dry.planned.includes("user-note.txt"));
    assert.ok(existsSync(join(root, "plugin.js")), "dry-run 不得动文件");

    const first = mod.quarantineLegacy({ mode: "auto", log: () => {} });
    assert.equal(first.action, "moved");
    assert.ok(first.backupDir.startsWith(join(root, "backup-")));
    assert.ok(existsSync(join(first.backupDir, "plugin.js")));
    assert.equal(readFileSync(join(root, "state", "active-repo"), "utf8"), "/repo\n");
    assert.equal(readFileSync(join(root, "state", "ui-state.json"), "utf8"), '{"collapsed":true}');
    assert.ok(existsSync(join(root, "user-note.txt")), "清单外的东西不动");
    assert.ok(!existsSync(join(root, "plugin.js")));

    const second = mod.quarantineLegacy({ mode: "auto", log: () => {} });
    assert.equal(second.action, "none", "幂等：第二次执行无操作");

    assert.equal(mod.quarantineLegacy({ mode: "off", log: () => {} }).action, "skipped");
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  }
});

// ── subagent/start 的行为级测试（不靠源码正则）──
test("subagent/start 行为：按 provider 在子代理自己的 ctx 注册 specrune:role section", async () => {
  const mod = await import("../plugin.js");
  const listeners = new Map();
  const agentsById = new Map();
  const pluginCleanups = [];

  const fakeCtx = {
    systemPrompt: {
      section: () => () => {},
      context: () => () => {},
      getSectionOrder: () => 10,
      getContextOrder: () => 20,
    },
    on: () => () => {},
    effect: (fn) => {
      const d = fn();
      if (typeof d === "function") pluginCleanups.push(d);
      return () => {};
    },
    inject: (deps, cb) => {
      if (deps.includes("subagents")) {
        cb({
          subagents: { registerProvider: () => {} },
          agents: { get: (id) => agentsById.get(id) },
          on: (name, fn) => {
            listeners.set(name, fn);
            return () => {};
          },
          effect: (fn) => {
            const d = fn();
            return typeof d === "function" ? d : () => {};
          },
        });
      }
      if (deps.includes("skills")) {
        cb({
          skills: { register: () => () => {} },
          effect: (fn) => {
            fn();
            return () => {};
          },
        });
      }
    },
    logger: { info: () => {}, warn: () => {} },
  };

  const makeAgent = () => {
    let disposed = 0;
    const sections = [];
    const agent = {
      ctx: {
        systemPrompt: {
          section: (s) => {
            sections.push(s);
            return () => {
              disposed += 1;
            };
          },
          getSectionOrder: (key) => (key === "DEPLOYMENT_PERSONA_PREFIX" ? 42 : 7),
        },
        effect: (fn) => fn(),
      },
    };
    return { agent, sections, disposedCount: () => disposed };
  };

  const saved = process.env.DSH_HOME;
  process.env.DSH_HOME = mkdtempSync(join(tmpdir(), "specrune-role-section-"));
  try {
    mod.apply(fakeCtx, { autoInstallSkills: false });
    assert.ok(listeners.has("subagent/start"), "apply 必须注册 subagent/start 监听器");

    const impl = makeAgent();
    agentsById.set("child-impl", impl.agent);
    listeners.get("subagent/start")({ id: "child-impl", provider: "specrune-implement" });
    assert.equal(impl.sections.length, 1, "implement 子代理应注册一个 section");
    assert.equal(impl.sections[0].name, "specrune:role");
    assert.equal(impl.sections[0].order, 42, "order 应取 getSectionOrder(DEPLOYMENT_PERSONA_PREFIX) 的返回值");
    assert.ok(impl.sections[0].text.includes("specrune-before-dev"), "正文含 implement 的角色技能指令");
    assert.ok(impl.sections[0].text.includes("Implement Agent"), "正文含 agents/specrune-implement.md 的正文");

    const chk = makeAgent();
    agentsById.set("child-check", chk.agent);
    listeners.get("subagent/start")({ id: "child-check", provider: "specrune-check" });
    assert.equal(chk.sections.length, 1);
    assert.ok(chk.sections[0].text.includes("specrune-review"));
    assert.ok(!chk.sections[0].text.includes("Implement Agent"), "check 的正文不该是 implement 的");

    const other = makeAgent();
    agentsById.set("child-other", other.agent);
    listeners.get("subagent/start")({ id: "child-other", provider: "some-other-provider" });
    assert.equal(other.sections.length, 0, "非本插件的 provider 不注入");

    for (const d of pluginCleanups) d();
    assert.equal(impl.disposedCount(), 1, "插件清理应释放已登记的角色 section disposer");
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  }
});

test("DSH profile 的 .bin 链接能显示实际插件版本", { skip: process.platform === "win32" && "Windows 使用命令脚本" }, (t) => {
  const bin = mkdtempSync(join(tmpdir(), "specrune-dsh-bin-"));
  t.after(() => rmSync(bin, { recursive: true, force: true }));
  const link = join(bin, "specrune-dsh");
  symlinkSync(join(PKG_ROOT, pkg.bin["specrune-dsh"]), link);
  const result = execFileSync(process.execPath, [link, "--version"], { encoding: "utf8" });
  assert.equal(result.trim(), pkg.version);
});

test("bin/specrune-dsh.mjs 的 main：--version / status / cleanup 与 specrune-panel 孤儿提示", async () => {
  const { main } = await import("../bin/specrune-dsh.mjs");
  const collect = () => {
    const out = [];
    const err = [];
    return { out, err, stdout: (s) => out.push(s), stderr: (s) => err.push(s) };
  };
  const saved = process.env.DSH_HOME;
  const home = mkdtempSync(join(tmpdir(), "specrune-bin-"));
  process.env.DSH_HOME = home;
  try {
    let io = collect();
    assert.equal(await main(["--version"], io), 0);
    assert.equal(io.out.join(""), pkg.version);

    io = collect();
    assert.equal(await main(["status"], io), 0);
    assert.ok(io.out.join("\n").includes("状态目录:"));
    assert.ok(io.out.join("\n").includes(home));

    io = collect();
    assert.equal(await main(["cleanup"], io), 0);
    assert.ok(io.out.join("\n").includes("没有发现旧安装"));

    // 造一个旧安装：cleanup --dry-run 只报计划、不动文件；cleanup 真隔离并给 specrune-panel 提示。
    const root = join(home, "specrune");
    mkdirSync(join(root, "state"), { recursive: true });
    writeFileSync(join(root, "state", "active-repo"), "/repo\n");
    writeFileSync(join(root, "specrune-install.json"), JSON.stringify({ files: [{ path: "plugin.js" }] }));
    writeFileSync(join(root, "plugin.js"), "legacy");

    io = collect();
    assert.equal(await main(["cleanup", "--dry-run"], io), 0);
    assert.ok(io.out.join("\n").includes("[dry-run] 将隔离 plugin.js"));
    assert.ok(io.out.join("\n").includes("specrune-panel"), "cleanup 输出应有 specrune-panel 孤儿依赖提示");
    assert.ok(existsSync(join(root, "plugin.js")), "dry-run 不得动文件");

    io = collect();
    assert.equal(await main(["cleanup"], io), 0);
    const text = io.out.join("\n");
    assert.ok(text.includes("已隔离"));
    assert.ok(text.includes("specrune-panel"));
    assert.ok(text.includes("dsh plugin --profile"));
    assert.ok(existsSync(join(root, "state", "active-repo")), "state 原地保留");

    io = collect();
    assert.equal(await main(["nope"], io), 2);
    assert.ok(io.err.join("\n").includes("未知命令"));
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  }
});

test("apply → quarantineLegacy：旧安装被隔离，state 原地保留（假 ctx 行为）", async () => {
  const mod = await import("../plugin.js");
  const saved = process.env.DSH_HOME;
  const home = mkdtempSync(join(tmpdir(), "specrune-apply-quarantine-"));
  const root = join(home, "specrune");
  mkdirSync(join(root, "state"), { recursive: true });
  writeFileSync(join(root, "state", "active-repo"), "/repo\n");
  writeFileSync(join(root, "specrune-install.json"), JSON.stringify({ files: [{ path: "plugin.js" }] }));
  writeFileSync(join(root, "plugin.js"), "legacy");
  process.env.DSH_HOME = home;

  const fakeCtx = {
    systemPrompt: { section: () => () => {}, context: () => () => {}, getSectionOrder: () => 10, getContextOrder: () => 20 },
    on: () => () => {},
    effect: (fn) => {
      const d = fn();
      return () => {};
    },
    inject: () => {},
    logger: { info: () => {}, warn: () => {} },
  };
  try {
    mod.apply(fakeCtx, { autoInstallSkills: false });
    const backups = readdirSync(root).filter((n) => n.startsWith("backup-"));
    assert.equal(backups.length, 1, "apply 应把旧安装隔离到 backup-*");
    assert.ok(!existsSync(join(root, "plugin.js")), "旧代码已移走");
    assert.ok(existsSync(join(root, "state", "active-repo")), "state 原地保留");
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  }
});

test("独立 Goal 前台驱动与 DSH 原生目标不叠加", () => {
  const entry = pkg.bin["specrune-dsh-goal"];
  assert.equal(entry, "bin/specrune-dsh-goal.mjs");
  const runner = readFileSync(join(PKG_ROOT, entry), "utf8");
  assert.match(runner, /"headless", "--patch", patch, "--permission-mode", "read-only", "--approval-policy", "never"/);
  assert.ok(runner.includes("DSH_HOME: join(cwd"));
  const yaml = readFileSync(join(PKG_ROOT, "bin/goal-no-tools.yml"), "utf8");
  for (const id of ["goal-round-driver", "tool-goal", "tool-bash", "tool-subagent", "tool-fs", "tool-web"]) {
    assert.ok(yaml.includes("- id: " + id + "\n  disabled: true"));
  }
});
