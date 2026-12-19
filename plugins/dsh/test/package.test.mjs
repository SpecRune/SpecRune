import test from "node:test";
import assert from "node:assert/strict";

import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import { skillPaths } from "../plugin.js";
import { specruneSpawnPlan } from "../locate.js";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("标准组合包 manifest：包名、版本、入口与引擎", () => {
  assert.equal(pkg.name, "specrune-dsh-host");
  assert.equal(pkg.version, "0.3.0");
  assert.ok(!pkg.private, "组合包不能声明 private");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.main, "plugin.js");
  assert.equal(pkg.bin["specrune-dsh"], "bin/specrune-dsh.mjs");
  assert.equal(pkg.scripts.test, "node --test");
  assert.equal(pkg.engines.node, ">=20");
  assert.equal(pkg.engines.dsh, "^0.3.0-rc.3");
  // 源仓库不写 specrune 依赖：版本由 npm/stage.mjs 打包时注入（本地目录安装没有）。
  assert.equal(pkg.dependencies?.specrune, undefined, "源 package.json 不应固定 specrune 依赖");
});

test("exports 覆盖四种角色：主入口、panel 子路径、client、locale 与 icon", () => {
  assert.deepEqual(pkg.exports, {
    ".": "./plugin.js",
    "./panel": "./panel/lib/index.js",
    "./client": "./panel/lib/client.js",
    "./package.json": "./package.json",
    "./icon": "./icon.svg",
    "./panel/icon": "./panel/icon.svg",
    "./locale/*.json": "./locale/*.json",
    "./panel/locale/*.json": "./panel/locale/*.json",
  });
  for (const [key, target] of Object.entries(pkg.exports)) {
    if (key.includes("*")) continue;
    assert.ok(existsSync(join(PKG_ROOT, target)), `exports["${key}"] 指向的文件不存在：${target}`);
  }
  // 子路径行没有 package.json 兜底：locale 与 icon 必须能从导出的路径解析到。
  for (const locale of ["en", "zh"]) {
    assert.ok(existsSync(join(PKG_ROOT, "panel", "locale", `${locale}.json`)));
    assert.ok(existsSync(join(PKG_ROOT, "locale", `${locale}.json`)));
  }
});

test("dsh 声明：manifestVersion、bundle 与 client（面板从独立子包并回同一包）", () => {
  assert.equal(pkg.dsh?.manifestVersion, 1);
  assert.deepEqual(pkg.dsh.bundle, { patch: "./cordis.patch.yml" });
  assert.equal(pkg.dsh.client.platform, "web");
  assert.deepEqual(pkg.dsh.client.inject, [
    "@deepseek-ai/dsh-api-remotes",
    "@deepseek-ai/dsh-client-connection",
    "@deepseek-ai/dsh-client-locale",
    "@deepseek-ai/dsh-client-ui-conversation",
    "@deepseek-ai/dsh-client-ui-layout",
    "@deepseek-ai/dsh-client-ui-sidebar",
    "@deepseek-ai/dsh-client-ui-sidebar-right",
    "@deepseek-ai/dsh-client-ui-tool",
    "@deepseek-ai/dsh-client-ui-workspace",
    "@deepseek-ai/dsh-client-ui-primitives",
  ]);
  // panel/ 不再是独立 npm 包：面板 Host 半边经 ./panel 子路径挂同一包。
  assert.equal(existsSync(join(PKG_ROOT, "panel", "package.json")), false, "panel/package.json 已删除");
});

test("files 白名单覆盖运行时需要的全部目录与文件（不再有 src/lib）", () => {
  for (const rel of [
    "bin",
    "agents",
    "skills",
    "plugin.js",
    "specrune_task.js",
    "locate.js",
    "panel_follow.js",
    "state-dir.mjs",
    "quarantine.mjs",
    "cordis.patch.yml",
    "locale",
    "panel",
    "icon.svg",
  ]) {
    assert.ok(pkg.files.includes(rel), `files 清单缺 ${rel}`);
  }
  for (const gone of ["src", "lib"]) {
    assert.ok(!pkg.files.includes(gone), `files 不该再列 ${gone}（安装器已删除，共享核心也不再复制）`);
  }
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
          "        maxDepth: 1",
      ),
      `${role} 的 provider/toolName/maxDepth 必须是 0.3 的 local provider 形状`,
    );
  }
  // 0.3 的 tool-subagent 删了 persona/toolFilter；不给 agentPreset——preset 是
  // 独立挂载的子树，persona-only 会让子代理丢掉全部文件/shell 工具。
  assert.doesNotMatch(yaml, /^\s+agentPreset:/m, "角色行不该写 agentPreset 配置");
  assert.doesNotMatch(yaml, /maxDepth:\s*provider-managed/, "maxDepth 必须是数字 1，不能是旧值 provider-managed");
  assert.match(yaml, /- id: specrune-panel\n      name: "specrune-dsh-host\/panel"\n      config: \{\}/);
});

test("宿主桥资产与 locale 都在包里", () => {
  for (const rel of [
    "plugin.js",
    "specrune_task.js",
    "locate.js",
    "panel_follow.js",
    "state-dir.mjs",
    "quarantine.mjs",
    "icon.svg",
    "locale/en.json",
    "locale/zh.json",
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "agents/specrune-research.md",
    "skills/specrune-goal/SKILL.md",
    "skills/specrune-workflow-canvas/SKILL.md",
    "panel/icon.svg",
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
  assert.match(plugin, /from "\.\/quarantine\.mjs"/);
  assert.match(plugin, /from "\.\/specrune_task\.js"/);

  const en = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "en.json"), "utf8"));
  const zh = JSON.parse(readFileSync(join(PKG_ROOT, "locale", "zh.json"), "utf8"));
  assert.equal(en.meta.title, "SpecRune Host Bridge");
  assert.equal(zh.meta.title, "SpecRune 宿主桥");

  // 子路径行没有 package.json 兜底：panel/locale 必须自带 meta.title/description。
  const pen = JSON.parse(readFileSync(join(PKG_ROOT, "panel", "locale", "en.json"), "utf8"));
  const pzh = JSON.parse(readFileSync(join(PKG_ROOT, "panel", "locale", "zh.json"), "utf8"));
  assert.equal(pen.meta.title, "SpecRune Workspace");
  assert.equal(pzh.meta.title, "SpecRune 工作区");
  assert.ok(pen.meta.description && pzh.meta.description);
});

test("面板两个半侧：Host 经 ./panel 导出，Client 的模块 id 等于包名", () => {
  const host = readFileSync(join(PKG_ROOT, "panel", "lib", "index.js"), "utf8");
  assert.match(host, /export function apply\(ctx\)/);
  assert.match(host, /svc\.webServer\.register\(/);

  const client = readFileSync(join(PKG_ROOT, "panel", "lib", "client.js"), "utf8");
  assert.match(client, /window\.__ModuleLoader__\.load\(/);
  // lazy factory 的 id 必须等于裸包名（client 只能由裸包名行承载）。
  assert.match(client, /id: "specrune-dsh-host"/);
  assert.match(client, /const PANEL_ID = "specrune-dsh-host"/);
  assert.ok(client.includes("specrune-panel-style"), "样式 id 不属于模块 id，必须保持不动");
});

test("plugin.js 的每个相对导入都在 files 白名单里", () => {
  // files 白名单决定 npm tarball 的内容；根文件漏一个就是发布后
  // ERR_MODULE_NOT_FOUND。标准组合包里没有安装器兜这一层，只剩这条守卫。
  const source = readFileSync(join(PKG_ROOT, "plugin.js"), "utf8");
  const imports = [...source.matchAll(/from\s+"\.\/([\w./-]+)"/g)].map((m) => m[1]);
  assert.ok(imports.length >= 2, `没匹配到相对导入（${imports.length} 个），正则可能失效`);
  for (const name of imports) {
    assert.ok(pkg.files.includes(name), `plugin.js 引了 ${name}，但 files 白名单没收录`);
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
    const hoist = mkdtempSync(join(tmpdir(), "specrune-locate-hoist-"));
    plant(join(hoist, "node_modules", platformPkg, "bin", name));
    const hoistLocate = join(hoist, "node_modules", "specrune-dsh-host", "locate.js");
    mkdirSync(dirname(hoistLocate), { recursive: true });
    writeFileSync(hoistLocate, readFileSync(join(PKG_ROOT, "locate.js"), "utf8"));
    imports.push(hoist);

    // ② pnpm 的 .pnpm 兄弟布局：<root>/node_modules/.pnpm/<host>/node_modules/<pkg>/bin/<BIN>
    const pnpm = mkdtempSync(join(tmpdir(), "specrune-locate-pnpm-"));
    const pnpmNodeModules = join(pnpm, "node_modules", ".pnpm", "specrune-dsh-host@0.3.0", "node_modules");
    plant(join(pnpmNodeModules, platformPkg, "bin", name));
    const pnpmLocate = join(pnpmNodeModules, "specrune-dsh-host", "locate.js");
    mkdirSync(dirname(pnpmLocate), { recursive: true });
    writeFileSync(pnpmLocate, readFileSync(join(PKG_ROOT, "locate.js"), "utf8"));
    imports.push(pnpm);

    // ③ 都没有：落回裸名（让 spawn 报 ENOENT）。
    const bare = mkdtempSync(join(tmpdir(), "specrune-locate-bare-"));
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
  assert.equal((source.match(/specruneSpawnPlan\(/g) ?? []).length, 2, "bridge 与 runCliJson 都要走 specruneSpawnPlan");
  assert.doesNotMatch(source, /spawn\(locateSpecruneBinary\(\)/, "不得把定位结果直接塞给 spawn");
});

// 0.3 subagent provider 契约：本地 continuable provider，不实现 start / prepareContinuable。
test("plugin.js 的 subagent provider 形状是 0.3 的 local continuable provider", () => {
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
  // 自带技能经宿主技能注册表注册；名单是显式列表，不扫 skills/ 目录。
  assert.match(source, /skills\.register\(/);
  assert.match(source, /BUNDLED_SKILLS = \["specrune-goal", "specrune-workflow-canvas"\]/);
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
    mod.apply(fakeCtx, {});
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
      outputSchema: true,
      depthLimit: true,
    });
  }
  // 两个自带技能都注册，顺序即 BUNDLED_SKILLS。
  assert.deepEqual(
    skills.map((s) => s.name),
    ["specrune-goal", "specrune-workflow-canvas"],
  );
  for (const s of skills) {
    assert.equal(s.source, "bundled");
    assert.equal(s.resourceBase.kind, "directory");
    assert.ok(s.resourceBase.path.endsWith(join("skills", s.name)));
    assert.ok(s.description.length > 0, `${s.name} 缺 description`);
    assert.ok(s.content.includes(s.name), `技能正文应随包内容加载：${s.name}`);
  }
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

// ── 状态目录与旧安装隔离 ──
test("state-dir：<DSH_HOME>/specrune/state 下的 active-repo 与 ui-state", async () => {
  const mod = await import("../state-dir.mjs");
  const saved = process.env.DSH_HOME;
  const fake = mkdtempSync(join(tmpdir(), "specrune-state-dir-"));
  try {
    process.env.DSH_HOME = fake;
    assert.equal(mod.stateDir(), join(fake, "specrune", "state"));
    assert.equal(mod.activeRepoFile(), join(fake, "specrune", "state", "active-repo"));
    assert.equal(mod.uiStateFile(), join(fake, "specrune", "state", "ui-state.json"));
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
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
    assert.ok(existsSync(join(root, "state", "active-repo")), "state 原地不动");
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
    mod.apply(fakeCtx, {});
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
    mod.apply(fakeCtx, {});
    const backups = readdirSync(root).filter((n) => n.startsWith("backup-"));
    assert.equal(backups.length, 1, "apply 应把旧安装隔离到 backup-*");
    assert.ok(!existsSync(join(root, "plugin.js")), "旧代码已移走");
    assert.ok(existsSync(join(root, "state", "active-repo")), "state 原地保留");
  } finally {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  }
});
