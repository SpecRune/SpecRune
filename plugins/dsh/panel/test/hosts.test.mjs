import test from "node:test";
import assert from "node:assert/strict";

import { pathToFileURL } from "node:url";
import { execFile } from "node:child_process";
import { accessSync, chmodSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { tmpdir } from "node:os";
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
      const child = execFile(spec.argv[0], spec.argv.slice(1), { cwd: spec.cwd, env });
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

/** 造一个只会回固定 JSON 的假安装器，放进临时 PATH 目录。 */
function fakeInstallerDir(host, statusJson) {
  const dir = mkdtempSync(join(tmpdir(), "sp-host-"));
  const bin = join(dir, `specrune-${host}`);
  writeFileSync(bin, `#!/bin/sh\necho '${JSON.stringify(statusJson)}'\n`);
  chmodSync(bin, 0o755);
  return dir;
}

test("装好插件后宿主状态路由可用，且不因缺 repo 被拦", async () => {
  const { handler, spawned } = await boot({ ...process.env, PATH: `${fakeInstallerDir("pi", { installed: true })}:${process.env.PATH}` });
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200);
  assert.ok(Array.isArray(r.body.hosts), "hosts 必须是数组");
  const pi = r.body.hosts.find((x) => x.host === "pi");
  assert.equal(pi.installed, true, "安装器说装了就得回 true");
  // installed 也会因为解析失败变 false，光看它区分不出「没装」和「没解析到」。
  assert.equal(pi.error, undefined, "解析成功就不该有 error");
  assert.equal(pi.manageable, true);
  // spawn 拿到的必须都是绝对路径：安装器在 PATH 里也一样，见上面 spawn 的注释。
  assert.ok(spawned.some((p) => p.endsWith("/specrune-pi")), `spawn 没收到安装器绝对路径：${spawned}`);
  // dsh 不在状态列表里：能打开面板就证明它在（11-08 用户裁定）。
  assert.equal(r.body.hosts.find((x) => x.host === "dsh"), undefined);
});

test("安装器缺失标 missing 并给出包名正确的安装命令", async () => {
  // 空 PATH 目录：任何 specrune-* 都解析不到，等价于这台机器没装安装器。
  const { handler } = await boot({ ...process.env, PATH: mkdtempSync(join(tmpdir(), "sp-empty-")) });
  const r = await get(handler, "/specrune/hosts");
  assert.equal(r.code, 200, "缺安装器不能变成整块失败");
  for (const row of r.body.hosts.filter((x) => x.manageable)) {
    assert.equal(row.installed, false);
    assert.equal(row.missing, true, "缺安装器要单独标，前端才知道给复制命令");
    assert.equal(row.install, `npm i -g ${HOST_PKG[row.host]}`);
  }
  // dsh 的包名带 -host 后缀，拼错就是一条跑不通的命令。
  assert.equal(HOST_PKG.dsh, "specrune-dsh-host");
});

test("dry=1 只出计划，不真卸载", async () => {
  // 11-08 实录：runHost 忘了拼 --dry-run，确认弹窗第一次打开就把文件删了。
  // 这里造一个会留下痕迹的安装器，dry 之后痕迹必须还在。
  const dir = fakeInstallerDir("pi", { installed: true });
  const marker = join(dir, "marker");
  writeFileSync(join(dir, "specrune-pi"), `#!/bin/sh\ncase "$*" in *--dry-run*) ;; *) touch '${marker}' ;; esac\necho '{"installed":true,"files":[]}'\n`);
  const { handler } = await boot({ ...process.env, PATH: `${dir}:${process.env.PATH}` });

  const dry = await post(handler, "/specrune/host?host=pi&verb=uninstall&dry=1");
  assert.equal(dry.code, 200);
  assert.equal(dry.body.dry, true);
  assert.equal(existsSync(marker), false, "dry-run 不能真删");

  const real = await post(handler, "/specrune/host?host=pi&verb=uninstall");
  assert.equal(real.code, 200);
  assert.equal(existsSync(marker), true, "确认后必须真执行");
});

test("缺安装器时先 npm i -g 再 install，两步都记进 steps", async () => {
  // 用一个假 npm：跑的时候往 PATH 目录里放一个假安装器，模拟「装上了」。
  const dir = mkdtempSync(join(tmpdir(), "sp-boot-"));
  const npmLog = join(dir, "npm.log");
  writeFileSync(join(dir, "npm"), `#!/bin/sh
echo "$*" >> '${npmLog}'
cat > '${dir}/specrune-pi' <<'SH'
#!/bin/sh
echo '{"installed":true,"files":[]}'
SH
chmod +x '${dir}/specrune-pi'
`);
  chmodSync(join(dir, "npm"), 0o755);
  const { handler, spawned } = await boot({ ...process.env, PATH: `${dir}:/usr/bin:/bin` });

  const r = await post(handler, "/specrune/host?host=pi&verb=install");
  assert.equal(r.code, 200);
  assert.equal(r.body.ok, true);
  // npm 只该被调一次，且是 i -g 加正确的包名。
  assert.equal(readFileSync(npmLog, "utf8").trim(), "i -g specrune-pi");
  // 两步都要留痕：npm 那步 + install 那步。
  assert.deepEqual(r.body.steps.map((s) => s.ok), [true, true]);
  assert.match(r.body.steps[0].step, /npm i -g specrune-pi/);
  assert.match(r.body.steps[1].step, /^specrune-pi install/);
  assert.ok(spawned.some((p) => p.endsWith("/npm")));
  assert.ok(spawned.some((p) => p.endsWith("/specrune-pi")));
});

test("卸载不跑 npm：缺安装器时没装过，拉包没意义", async () => {
  const dir = mkdtempSync(join(tmpdir(), "sp-nonpm-"));
  const { handler, spawned } = await boot({ ...process.env, PATH: `${dir}:/usr/bin:/bin` });
  const r = await post(handler, "/specrune/host?host=pi&verb=uninstall");
  assert.equal(r.body.ok, false, "缺安装器时卸载应当失败");
  assert.equal(r.body.steps.length, 0);
  assert.ok(!spawned.some((p) => p.endsWith("/npm")));
});

test("卸载连 npm 包一起卸，dry 时不动 npm", async () => {
  const dir = fakeInstallerDir("pi", { installed: true });
  const npmLog = join(dir, "npm.log");
  writeFileSync(join(dir, "npm"), `#!/bin/sh\necho "$*" >> '${npmLog}'\nexit 0\n`);
  chmodSync(join(dir, "npm"), 0o755);
  const { handler } = await boot({ ...process.env, PATH: `${dir}:/usr/bin:/bin` });

  await post(handler, "/specrune/host?host=pi&verb=uninstall&dry=1");
  assert.equal(existsSync(npmLog), false, "dry 不能卸包");

  const r = await post(handler, "/specrune/host?host=pi&verb=uninstall");
  assert.equal(r.body.ok, true);
  // 先落文件、再卸包，顺序不能反（反了包没了，卸载命令也就没了）。
  assert.deepEqual(r.body.steps.map((x) => x.step.split(" ").slice(0, 2).join(" ")),
    ["specrune-pi uninstall", "npm rm"]);
  assert.equal(readFileSync(npmLog, "utf8").trim(), "rm -g specrune-pi");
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
  const { handler } = await boot({ ...process.env, PATH: "/usr/bin:/bin" });
  const w = await post(handler, "/specrune/ui-state?key=specrune-ui%3Ascroll%3A%2Ftmp%2Fp&value=812");
  assert.equal(w.code, 200, `写 ui-state 不需要 repo：${JSON.stringify(w.body)}`);
  const r = await get(handler, "/specrune/ui-state");
  assert.equal(r.code, 200);
  assert.equal(r.body["specrune-ui:scroll:/tmp/p"], 812, "POST 后 GET 应回读到");
  // 坏 JSON 拒收，不落盘。
  const bad = await post(handler, "/specrune/ui-state?key=k&value={oops");
  assert.equal(bad.code, 400);
  // NEUTRAL_DIR 在测试环境解析到包目录：清掉测试落盘，别污染仓库。
  rmSync(join(PKG_ROOT, "..", "state"), { recursive: true, force: true });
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
  writeFileSync(join(bin, "specrune-pi"), `#!/bin/sh\necho \"$*\" >> '${hostLog}'\n`);
  for (const f of ["specrune", "specrune-pi"]) chmodSync(join(bin, f), 0o755);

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
  // 宿主安装器一次都不能被调；宿主目录原样。
  assert.equal(existsSync(hostLog), false, "升级不得调用宿主安装器");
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
    // 只含本任务两份，按文件名倒序；其他任务不串入。
    assert.deepEqual((r.body.sessionRecords || []).map((f) => f.name),
      ["20261121T100000-bbbb.md", "20261120T100000-aaaa.md"]);
    assert.ok(!(r.body.sessionRecords || []).some((f) => f.name === "20261122T100000-cccc.md"));
  } finally {
    rmSync(repo, { recursive: true, force: true });
    rmSync(bin, { recursive: true, force: true });
  }
});
