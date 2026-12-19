import test from "node:test";
import assert from "node:assert/strict";

import { pathToFileURL } from "node:url";
import { execFile } from "node:child_process";
import { accessSync, chmodSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { homedir, tmpdir } from "node:os";
import { fileURLToPath } from "node:url";

// 真实装配：把面板当插件装进一个假 ctx，再打真 HTTP 路由。
// 源码级测试只认文本，抓不到「加载期抛错 / 路由注册不出来 / 状态字段拼错」，
// 这几类恰好都是 11-08 连踩三次的（TDZ、同步函数里 await、安装器缺失）。
const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");

// specruneExe() 读的是测试进程的 process.env，boot 的 env 只传给子进程；
// 壳（DSH Harness）注入的 SPECRUNE_BIN_APP 和开发机的 SPECRUNE_BIN 会优先于
// 用例准备在 PATH 里的假 CLI，测试进程内一律不继承这两档。
delete process.env.SPECRUNE_BIN_APP;
delete process.env.SPECRUNE_BIN;

// 从面板源码里抠出包名映射，避免测试自己再抄一份而两边漂移。
const HOST_PKG = Object.fromEntries(
  [...readFileSync(join(PKG_ROOT, "lib", "index.js"), "utf8")
    .matchAll(/^\s{2}(\w+): "(specrune-[\w-]+)",$/gm)].map((m) => [m[1], m[2]]),
);

/** 把面板装进假 ctx，返回可直接调用的路由 handler。 */
async function boot(env, registry) {
  const route = { handler: null };
  const spawned = [];
  const subprocess = {
    async resolveExecutable(cmd) {
      for (const d of (env.PATH ?? "").split(":")) {
        const c = `${d}/${cmd}`;
        try { accessSync(c, 1); return c; } catch { /* 继续找 */ }
      }
      throw new Error(`subprocess-local: command ${JSON.stringify(cmd)} was not found on PATH`);
    },
    spawn(spec) {
      // 真 subprocess.spawn 不解析 argv[0]：裸名只在 PATH 里找，找不到就抛。
      // execFile 会替我们找，所以这里显式拦一道并记下，裸名回归才暴露得出来。
      spawned.push(spec.argv[0]);
      if (!spec.argv[0].startsWith("/")) {
        throw new Error(`subprocess-local: command ${JSON.stringify(spec.argv[0])} was not found on PATH`);
      }
      // 真实 spawn 认 spec.env；runExe 会给子进程叠 NO_COLOR，上面的预热线程不带。
      // 夹具照此透传，用例才能把预热那次 `specrune version` 排除在计数外。
      const child = execFile(spec.argv[0], spec.argv.slice(1), {
        cwd: spec.cwd,
        env: { ...env, NO_COLOR: spec.env?.NO_COLOR ? "1" : "" },
      });
      const buf = { out: "", err: "" };
      child.stdout.on("data", (d) => (buf.out += d));
      child.stderr.on("data", (d) => (buf.err += d));
      // 照 subprocess-local 的 handle 形状造：collected.*.readFrom(offset) 与
      // waitForExit()。面板按这两样取输出，缺了就拿不到 stdout。
      const stream = (key) => ({
        readFrom(offset) {
          const text = buf[key].slice(offset);
          return { text, nextOffset: buf[key].length };
        },
      });
      const done = new Promise((r) => child.on("close", (code) => r({ exitCode: code, ...buf })));
      return {
        collected: { stdout: stream("out"), stderr: stream("err") },
        done,
        waitForExit: () => done,
        terminate: () => child.kill(),
      };
    },
  };
  const svc = { effect(fn) { fn(); }, subprocess, webServer: { register(r) { route.handler = r.handler; } },
    workspaceRegistry: registry ?? { list: () => [], resolveByPath: async (p) => ({ path: p }) } };
  const ctx = {
    inject(names, cb) {
      if (names.includes("subprocess") && names.includes("webServer")) setImmediate(() => cb(svc));
      if (names.includes("workspaceRegistry")) setImmediate(() => cb(svc));
    },
    effect() {},
    webServer: { register() {} },
    get() {},
  };
  const mod = await import(pathToFileURL(join(PKG_ROOT, "lib", "index.js")).href);
  mod.apply(ctx);
  for (let i = 0; i < 50 && !route.handler; i++) await new Promise((r) => setTimeout(r, 10));
  assert.ok(route.handler, "路由没注册出来");
  return { handler: route.handler, spawned };
}

async function get(handler, path) {
  const res = { code: 0, body: "", writeHead(c) { this.code = c; }, end(b) { this.body = b; } };
  await handler({ method: "GET", url: path }, res);
  return { code: res.code, body: JSON.parse(res.body) };
}

async function post(handler, path) {
  const res = { code: 0, body: "", writeHead(c) { this.code = c; }, end(b) { this.body = b; } };
  await handler({ method: "POST", url: path }, res);
  return { code: res.code, body: JSON.parse(res.body) };
}

/** 往 dir 里放一个 sh 假命令，返回它的路径。 */
function writeFakeBin(dir, name, body) {
  const file = join(dir, name);
  writeFileSync(file, `#!/bin/sh\n${body}\n`);
  chmodSync(file, 0o755);
  return file;
}

/**
 * 造假 specrune CLI：`version` 回一串版本，并把 runExe 发起的调用记进 cli.log。
 * 只记 runExe 发起的（它给子进程叠了 NO_COLOR）：装配时的预热线程也跑
 * `specrune version`，但不带这个变量，见 boot 里 spawn 的注释。
 */
function fakeCliDir(versionBody = 'echo "v0.13.0"') {
  const dir = mkdtempSync(join(tmpdir(), "sp-cli-"));
  const log = join(dir, "cli.log");
  writeFakeBin(dir, "specrune", `[ -n "$NO_COLOR" ] && echo "$*" >> '${log}'\n[ "$1" = version ] && { ${versionBody}; }\nexit 0`);
  return { dir, log };
}

/**
 * 造假 npx：argv 记进 npx.log，再把「包@版本」去掉 @版本 当命令名，转交给同
 * 目录的假安装器。没有假安装器时由 npx 自己回一份 status JSON——真 npx 的职责
 * 也只是把安装器带到，安装器本身不常驻 PATH。
 */
function fakeNpxDir() {
  const dir = mkdtempSync(join(tmpdir(), "sp-npx-"));
  const log = join(dir, "npx.log");
  writeFakeBin(dir, "npx", `echo "$*" >> '${log}'
pkg=\${2%@*}
if [ -x '${dir}'/"$pkg" ]; then shift 2; exec '${dir}'/"$pkg" "$@"; fi
[ "$3" = status ] && echo '{"installed":true,"files":[]}'
exit 0`);
  return { dir, log };
}

const lines = (file) => readFileSync(file, "utf8").trim().split("\n");

// 宿主管理用例的 PATH 只放假命令目录，不接系统目录：接上就够得着真的
// npm / npx，用例一旦回归成旧实现就真往 npm 全局装包（12-07 实录：对着旧
// 实现跑一遍红测试，多出两个全局包）。假脚本因此只用 sh 内建。

/**
 * 把测试进程的 PATH 也钉到用例准备的假目录上，并返回给 boot 的子进程环境。
 * specruneExe() 的 findOnPathExe 读的是测试进程的 PATH（boot 的 env 只传给
 * 子进程）：开发机 PATH 上的真 specrune 会抢在假 CLI 前面，同一个用例在干净
 * PATH 下绿、带着 Windows PATH 就红。经 t.after 恢复，断言失败也不留污染。
 */
function pinProcessPath(t, PATH) {
  const prev = process.env.PATH;
  process.env.PATH = PATH;
  t.after(() => {
    if (prev === undefined) delete process.env.PATH;
    else process.env.PATH = prev;
  });
  return { ...process.env, PATH };
}

/** 造一个 SpecRune 项目目录（codex 与项目级安装的路由要校验它）。 */
const fakeProject = () => {
  const dir = mkdtempSync(join(tmpdir(), "sp-proj-"));
  mkdirSync(join(dir, ".specrune"), { recursive: true });
  return dir;
};

test("装好插件后宿主状态经 npx 查询，且不因缺 repo 被拦", async (t) => {
  const npx = fakeNpxDir();
  const cli = fakeCliDir();
  const { handler, spawned } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200);
  assert.ok(Array.isArray(r.body.hosts), "hosts 必须是数组");
  const pi = r.body.hosts.find((x) => x.host === "pi");
  assert.equal(pi.installed, true, "安装器说装了就得回 true");
  // installed 也会因为查询失败变 false，光看它区分不出「没装」和「没查到」。
  assert.equal(pi.error, undefined, "查询成功就不该有 error");
  assert.equal(pi.manageable, true);
  // 命令形态钉死：旗标在包名之前，包名带本机 CLI 版本（v 已去掉）。
  assert.match(readFileSync(npx.log, "utf8"), /^--yes specrune-pi@0\.13\.0 status --scope global --json$/m);
  // spawn 拿到的必须都是绝对路径：npx 在 PATH 里也一样，见上面 spawn 的注释。
  assert.ok(spawned.some((p) => p.endsWith("/npx")), `spawn 没收到 npx 绝对路径：${spawned}`);
  // dsh 不在状态列表里：能打开面板就证明它在（11-08 用户裁定）。
  assert.equal(r.body.hosts.find((x) => x.host === "dsh"), undefined);
});

test("一个请求只向 CLI 问一次版本，各宿主共用", async (t) => {
  const npx = fakeNpxDir();
  const cli = fakeCliDir();
  const { handler } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200);
  assert.deepEqual(lines(cli.log), ["version"]);
  // 三个全局宿主并发查，落盘顺序不定，按内容比。
  assert.deepEqual(lines(npx.log).sort(), [
    "--yes specrune-claude@0.13.0 status --scope global --json",
    "--yes specrune-opencode@0.13.0 status --scope global --json",
    "--yes specrune-pi@0.13.0 status --scope global --json",
  ]);
});

test("没有 specrune CLI 时宿主管理回 error 并提示先装 CLI，不去取安装器", async (t) => {
  // PATH 上只有 npx：安装器版本无从钉起。
  const npx = fakeNpxDir();
  const { handler } = await boot(pinProcessPath(t, npx.dir));
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200, "没有 CLI 不能变成整块失败");
  assert.ok(r.body.hosts.length > 0);
  for (const row of r.body.hosts) {
    assert.equal(row.installed, false, row.host);
    assert.match(String(row.error), /npx specrune init/, `${row.host} 要提示先装 CLI`);
    // 「缺安装器」随全局安装器一起退场：不再回 missing，也不再回 npm 命令。
    assert.equal(row.missing, undefined, row.host);
    assert.equal(row.install, undefined, row.host);
  }
  const act = await post(handler, "/specrune/host?host=pi&verb=install");
  assert.equal(act.body.ok, false);
  assert.match(String(act.body.err), /npx specrune init/);
  assert.equal(existsSync(npx.log), false, "版本都拿不到，不该去取安装器");
});

test("包名映射：适配器名与 npm 包名不同名；dsh 是标准组合包，不在 npx 宿主名单里", () => {
  // npx 后面跟的是包名，specrune-dsh 只是命令名，registry 上没有这个包。
  // dsh 0.3.0 起由 DSH 插件管理器（Plugins 页）管，面板不再经 npx 给它装安装器。
  assert.equal(HOST_PKG.dsh, undefined, "dsh 不该出现在面板的 npx 宿主包名表里");
  assert.deepEqual(Object.keys(HOST_PKG).sort(), ["claude", "codex", "opencode", "pi"]);
});

test("包名映射与各插件自己的 package.json 逐一对应：改了某个 plugins/*/package.json 的 name，面板必须跟着红", () => {
  // 判据与 Go 侧 TestPluginPackagesMatchPluginManifests 的 plugins/*/package.json 同口径：
  // 只认 plugins/ 直接子目录里还带安装器的包（src/install.mjs 在）；dsh 不再是
  // npx 安装器（标准组合包，安装器已删），因此不进这份名单。
  const pluginsDir = join(PKG_ROOT, "..", "..");
  const declared = {};
  for (const entry of readdirSync(pluginsDir, { withFileTypes: true })) {
    const dir = join(pluginsDir, entry.name);
    if (!entry.isDirectory() || !existsSync(join(dir, "package.json")) || !existsSync(join(dir, "src", "install.mjs"))) continue;
    declared[entry.name] = JSON.parse(readFileSync(join(dir, "package.json"), "utf8")).name;
  }
  assert.deepEqual(Object.keys(declared).sort(), Object.keys(HOST_PKG).sort(),
    "面板的宿主名单必须与 plugins/ 下的安装器包完全一致：多一个少一个都是漂移");
  for (const [host, name] of Object.entries(declared)) {
    assert.equal(HOST_PKG[host], name, `${host}: 面板写的是 ${HOST_PKG[host]}，plugins/${host}/package.json 声明的是 ${name}`);
  }
});

test("dry=1 只出计划，不真卸载", async (t) => {
  // 11-08 实录：runHost 忘了拼 --dry-run，确认弹窗第一次打开就把文件删了。
  // 这里造一个会留下痕迹的安装器，dry 之后痕迹必须还在。
  const npx = fakeNpxDir();
  const marker = join(npx.dir, "marker");
  writeFakeBin(npx.dir, "specrune-pi", `case "$*" in *--dry-run*) ;; *) > '${marker}' ;; esac\necho '{"installed":true,"files":[]}'`);
  const cli = fakeCliDir();
  const { handler } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));

  const dry = await post(handler, "/specrune/host?host=pi&verb=uninstall&dry=1");
  assert.equal(dry.code, 200);
  assert.equal(dry.body.dry, true);
  assert.equal(existsSync(marker), false, "dry-run 不能真删");

  const real = await post(handler, "/specrune/host?host=pi&verb=uninstall");
  assert.equal(real.code, 200);
  assert.equal(existsSync(marker), true, "确认后必须真执行");
});

test("install 经 npx 取安装器：PATH 上没有安装器也装得上，且不碰 npm", async (t) => {
  // 安装器不常驻（12-07）：面板按本机 CLI 版本现取现用，npm 全局只留 specrune。
  // PATH 上既没有安装器也没有 npm。
  const npx = fakeNpxDir();
  const cli = fakeCliDir();
  const { handler, spawned } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));

  const r = await post(handler, "/specrune/host?host=pi&verb=install");
  assert.equal(r.code, 200, JSON.stringify(r.body));
  assert.equal(r.body.ok, true);
  assert.deepEqual(lines(npx.log), [
    "--yes specrune-pi@0.13.0 install --scope global",
    "--yes specrune-pi@0.13.0 status --scope global --json", // 动作后立刻重查
  ]);
  // 一步到位：steps 只剩 npx 这一条，与实际执行的命令同形，照着抄就能手动重跑。
  assert.deepEqual(r.body.steps.map((s) => [s.step, s.ok]), [["npx --yes specrune-pi@0.13.0 install --scope global", true]]);
  assert.ok(spawned.some((p) => p.endsWith("/npx")));
  assert.ok(!spawned.some((p) => p.endsWith("/npm")), "不该再碰 npm");
  assert.ok(!spawned.some((p) => p.endsWith("/specrune-pi")), "安装器不在 PATH 上也该装得上");
});

test("uninstall 同样经 npx，缺安装器不再是跳过理由", async (t) => {
  const npx = fakeNpxDir();
  const cli = fakeCliDir();
  const { handler, spawned } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));
  const dry = await post(handler, "/specrune/host?host=pi&verb=uninstall&dry=1");
  assert.equal(dry.code, 200);
  assert.equal(dry.body.ok, true, JSON.stringify(dry.body));
  assert.deepEqual(lines(npx.log), ["--yes specrune-pi@0.13.0 uninstall --scope global --dry-run"]);
  const real = await post(handler, "/specrune/host?host=pi&verb=uninstall");
  assert.equal(real.body.ok, true, JSON.stringify(real.body));
  assert.deepEqual(real.body.steps.map((s) => [s.step, s.ok]), [["npx --yes specrune-pi@0.13.0 uninstall --scope global", true]]);
  // 卸载不碰 npm：安装器本来就不在 npm 全局里，没有包可卸。
  assert.ok(!spawned.some((p) => p.endsWith("/npm")));
});

test("codex 的状态与动作带项目目录，钉的是同一个版本", async (t) => {
  const npx = fakeNpxDir();
  const cli = fakeCliDir();
  const dir = fakeProject();
  const { handler } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));
  const q = `dir=${encodeURIComponent(dir)}`;
  await get(handler, `/specrune/hosts?${q}`);
  const r = await post(handler, `/specrune/host?host=codex&verb=install&${q}`);
  assert.equal(r.code, 200, JSON.stringify(r.body));
  // 全局三宿主的 status 行并发落盘、顺序不定，只比 codex 自己的三步。
  assert.deepEqual(lines(npx.log).filter((c) => c.includes("specrune-codex")), [
    `--yes specrune-codex@0.13.0 status --scope project --dir ${dir} --json`,
    `--yes specrune-codex@0.13.0 install --scope project --dir ${dir}`,
    `--yes specrune-codex@0.13.0 status --scope project --dir ${dir} --json`,
  ]);
});

test("项目级安装前先经 npx 查全局态，已装全局就拒绝", async (t) => {
  // 上游铁律：全局与项目级并存会重复加载。闸门那次 status 也走 npx。
  const npx = fakeNpxDir();
  writeFakeBin(npx.dir, "specrune-pi", `[ "$1" = status ] && [ "$3" = global ] && echo '{"installed":true,"files":[]}'`);
  const cli = fakeCliDir();
  const dir = fakeProject();
  const { handler } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));
  const r = await post(handler, `/specrune/host?host=pi&verb=install&dir=${encodeURIComponent(dir)}&pscope=1`);
  assert.equal(r.code, 400);
  assert.match(String(r.body.error), /已是全局安装/);
  assert.deepEqual(lines(npx.log), ["--yes specrune-pi@0.13.0 status --scope global --json"], "拒绝后不该再去 install");
});

test("CLI 版本读不出时回退面板包自身版本，宿主管理照常可用", async (t) => {
  const npx = fakeNpxDir();
  const cli = fakeCliDir('echo "garbage" >&2; exit 7');
  const panelVersion = JSON.parse(readFileSync(join(PKG_ROOT, "..", "package.json"), "utf8")).version;
  const { handler } = await boot(pinProcessPath(t, `${npx.dir}:${cli.dir}`));
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200);
  assert.equal(r.body.hosts.find((x) => x.host === "pi").error, undefined);
  const pinned = new RegExp(`^--yes specrune-[\\w-]+@${panelVersion.replace(/\./g, "\\.")} status `);
  assert.deepEqual(lines(npx.log).map((c) => pinned.test(c)), [true, true, true]);
});

test("npx 退出非 0（404、断网）归入 error，不崩路由", async (t) => {
  const dir = mkdtempSync(join(tmpdir(), "sp-npxfail-"));
  writeFakeBin(dir, "npx", 'echo "npm ERR! code E404" >&2\nexit 1');
  const cli = fakeCliDir();
  const { handler } = await boot(pinProcessPath(t, `${dir}:${cli.dir}`));
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200);
  const pi = r.body.hosts.find((x) => x.host === "pi");
  assert.equal(pi.installed, false);
  assert.match(String(pi.error), /E404/, "失败原因要回给前端");
  const act = await post(handler, "/specrune/host?host=pi&verb=install");
  assert.equal(act.code, 500);
  assert.equal(act.body.ok, false);
  assert.equal(act.body.exitCode, 1);
  assert.match(String(act.body.err), /E404/);
});

test("有 CLI 但找不到 npx 时回 error，并给出可复制的手动命令", async (t) => {
  // PATH 里只有 CLI。没装 Node 的机器（standalone 渠道）就是这个形态。
  const cli = fakeCliDir();
  const { handler } = await boot(pinProcessPath(t, cli.dir));
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200);
  for (const row of r.body.hosts) {
    assert.match(String(row.error), /找不到 npx/, row.host);
    assert.ok(String(row.error).includes(`npx --yes ${HOST_PKG[row.host]}@0.13.0 status`), `${row.host}: ${row.error}`);
  }
});

test("没有任何项目时，初始化链不被 repo 守卫拦", async () => {
  // 初始化时项目还没进注册表，前端也还没填过 repo。被 400 挡住就是死锁。
  const { handler } = await boot({ ...process.env, PATH: "/usr/bin:/bin" });
  const dir = mkdtempSync(join(tmpdir(), "sp-insp-"));
  for (const [method, path] of [
    ["GET", `/specrune/project/inspect?dir=${encodeURIComponent(dir)}`],
    ["POST", `/specrune/project/init?dir=${encodeURIComponent(dir)}&developer=t`],
  ]) {
    const res = { code: 0, body: "", writeHead(c) { this.code = c; }, end(b) { this.body = b; } };
    await handler({ method, url: path }, res);
    const body = JSON.parse(res.body);
    assert.doesNotMatch(String(body.error || ""), /缺 repo/, `${method} ${path.split("?")[0]} 不该缺 repo`);
  }
});

test("ui-state 落服务端文件：POST 合并、GET 回读、原子写", async () => {
  // 状态写在 <DSH_HOME>/specrune/state：测试把自己的 DSH_HOME 指到临时目录，
  // 绝不读写（更不删）真实用户的 state。
  const home = mkdtempSync(join(tmpdir(), "sp-uistate-home-"));
  const prevHome = process.env.DSH_HOME;
  process.env.DSH_HOME = home;
  try {
    const { handler } = await boot({ ...process.env, PATH: "/usr/bin:/bin" });
    const w = await post(handler, "/specrune/ui-state?key=specrune-ui%3Ascroll%3A%2Ftmp%2Fp&value=812");
    assert.equal(w.code, 200, `写 ui-state 不需要 repo：${JSON.stringify(w.body)}`);
    const r = await get(handler, "/specrune/ui-state");
    assert.equal(r.code, 200);
    assert.equal(r.body["specrune-ui:scroll:/tmp/p"], 812, "POST 后 GET 应回读到");
    // 坏 JSON 拒收，不落盘。
    const bad = await post(handler, "/specrune/ui-state?key=k&value={oops");
    assert.equal(bad.code, 400);
    assert.ok(existsSync(join(home, "specrune", "state", "ui-state.json")),
      "状态应落在临时 DSH_HOME 的 specrune/state 下");
  } finally {
    if (prevHome === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = prevHome;
    rmSync(home, { recursive: true, force: true });
  }
});

test("升级进度轮询 update-status 不带 repo 也能查", async () => {
  // 实录：升级在跑、轮询全被 repo 守卫 400，前端报「升级失败 退出码 -1」。
  const { handler } = await boot({ ...process.env, PATH: "/usr/bin:/bin" });
  const r = await get(handler, "/specrune/project/update-status?runId=none&offset=0");
  // 不存在的 runId 回 404「已过期」是路由自己的语义；关键是没被 400「缺 repo」
  // 拦下——拦下的话升级在跑、轮询全断。
  assert.notEqual(r.code, 400, JSON.stringify(r.body));
  assert.doesNotMatch(String(r.body.error || ""), /缺 repo/);
});

test("升级只跑 update，不动项目里的宿主目录（端到端）", async () => {
  const bin = mkdtempSync(join(tmpdir(), "sp-upd-"));
  const repo = mkdtempSync(join(tmpdir(), "sp-repo-"));
  mkdirSync(join(repo, ".specrune"), { recursive: true });
  writeFileSync(join(repo, ".specrune", "workflow.md"), "# w");
  mkdirSync(join(repo, ".pi", "agents"), { recursive: true });
  writeFileSync(join(repo, ".pi", "agents", "specrune-check.md"), "old");
  const hostLog = join(bin, "host.log");
  writeFileSync(join(bin, "specrune"), "#!/bin/sh\necho update-ok\nexit 0\n");
  // 宿主安装器经 npx 取用：假 npx 留痕，升级路由一旦碰宿主管理就有记录。
  writeFileSync(join(bin, "npx"), `#!/bin/sh\necho \"$*\" >> '${hostLog}'\n`);
  for (const f of ["specrune", "npx"]) chmodSync(join(bin, f), 0o755);

  const { handler } = await boot({ ...process.env, PATH: bin, SPECRUNE_BIN: join(bin, "specrune") });
  const start = await post(handler, `/specrune/project/update?repo=${encodeURIComponent(repo)}`);
  assert.ok(start.body.runId, JSON.stringify(start.body));
  let done = false, log = "", exitCode = null;
  for (let i = 0; i < 100 && !done; i++) {
    await new Promise((r) => setTimeout(r, 50));
    const st = await get(handler, `/specrune/project/update-status?runId=${start.body.runId}&offset=0`);
    log = st.body.text || log;
    done = st.body.done;
    exitCode = st.body.exitCode;
  }
  assert.equal(done, true, "升级要走到 done");
  assert.equal(exitCode, 0);
  assert.equal(existsSync(hostLog), false, "升级不得经 npx 取宿主安装器");
  assert.ok(existsSync(join(repo, ".pi", "agents", "specrune-check.md")), "宿主目录不能动");
  // 也不留快照目录（没动就不需要）。
  const snaps = readdirSync(join(repo, ".specrune")).filter((d) => d.startsWith(".backup-hosts-"));
  assert.equal(snaps.length, 0);
  // 真检响应不再附 needsHosts。
  const chk = await get(handler, `/specrune/project/update-check?repo=${encodeURIComponent(repo)}`);
  assert.equal(chk.body.needsHosts, undefined);
});

test("任务详情 researchFiles 聚合任务根 research.md、旧命名与 research/ 报告（真装配）", async () => {
  // 真装配：假 specrune CLI 返回临时任务 path，路由从真实文件系统读三类调研文件。
  const repo = mkdtempSync(join(tmpdir(), "sp-research-repo-"));
  const taskDir = join(repo, ".specrune", "tasks", "11-22-research-demo");
  mkdirSync(join(taskDir, "research"), { recursive: true });
  writeFileSync(join(taskDir, "research.md"), "# root\n");
  writeFileSync(join(taskDir, "research-legacy.md"), "# legacy\n");
  writeFileSync(join(taskDir, "research", "topic.md"), "# topic\n");
  const bin = mkdtempSync(join(tmpdir(), "sp-research-bin-"));
  writeFileSync(join(bin, "specrune"), `#!/bin/sh\ncat <<'EOF'\n${JSON.stringify({ path: taskDir, title: "调研文件展示" })}\nEOF\n`);
  chmodSync(join(bin, "specrune"), 0o755);
  try {
    // 进程级定位变量已在文件顶部清掉；这里再把子进程环境固定到同一个假 CLI，
    // 并显式清掉 SPECRUNE_BIN_APP，确保用例内任何 spawn 都不会落到真实 CLI。
    const env = { ...process.env, PATH: `${bin}:${process.env.PATH}`, SPECRUNE_BIN: join(bin, "specrune") };
    delete env.SPECRUNE_BIN_APP;
    const { handler } = await boot(env);
    const r = await get(handler, `/specrune/task?repo=${encodeURIComponent(repo)}&ref=11-22-research-demo`);
    assert.equal(r.code, 200, JSON.stringify(r.body));
    assert.deepEqual((r.body.researchFiles || []).map((f) => f.name).sort(),
      ["research-legacy.md", "research.md", "topic.md"]);
    // docs.research 仍按 DOC_FILES 标记根 research.md，既有契约不变。
    assert.equal(r.body.files.research, true);
  } finally {
    rmSync(repo, { recursive: true, force: true });
    rmSync(bin, { recursive: true, force: true });
  }
});

test("任务详情 sessionRecords 按任务匹配会话记录（真装配）", async () => {
  // 假 CLI 只给任务目录；宿主从真实 .specrune/sessions/ 按 frontmatter task 匹配。
  const repo = mkdtempSync(join(tmpdir(), "sp-records-repo-"));
  const taskDir = join(repo, ".specrune", "tasks", "11-23-record-demo");
  mkdirSync(taskDir, { recursive: true });
  const sessions = join(repo, ".specrune", "sessions");
  mkdirSync(sessions, { recursive: true });
  const session = (name, task, body) => writeFileSync(join(sessions, name),
    `---\nschema: 1\nid: ${name.replace(/\.md$/, "")}\ntask: ${task}\n---\n\n${body}\n`);
  session("20261120T100000-aaaa.md", "11-23-record-demo", "# 第一次");
  session("20261121T100000-bbbb.md", "11-23-record-demo", "# 第二次");
  session("20261122T100000-cccc.md", "11-23-other-task", "# 其他任务");
  const bin = mkdtempSync(join(tmpdir(), "sp-records-bin-"));
  writeFileSync(join(bin, "specrune"), `#!/bin/sh\ncat <<'EOF'\n${JSON.stringify({ path: taskDir, dir: "11-23-record-demo", title: "记录维度" })}\nEOF\n`);
  chmodSync(join(bin, "specrune"), 0o755);
  try {
    const env = { ...process.env, PATH: `${bin}:${process.env.PATH}`, SPECRUNE_BIN: join(bin, "specrune") };
    delete env.SPECRUNE_BIN_APP;
    const { handler } = await boot(env);
    const r = await get(handler, `/specrune/task?repo=${encodeURIComponent(repo)}&ref=11-23-record-demo`);
    assert.equal(r.code, 200, JSON.stringify(r.body));
    assert.deepEqual((r.body.sessionRecords || []).map((f) => f.name),
      ["20261121T100000-bbbb.md", "20261120T100000-aaaa.md"]);
    assert.ok(!(r.body.sessionRecords || []).some((f) => f.name === "20261122T100000-cccc.md"));
  } finally {
    rmSync(repo, { recursive: true, force: true });
    rmSync(bin, { recursive: true, force: true });
  }
});
