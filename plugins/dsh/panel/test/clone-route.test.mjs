import test from "node:test";
import assert from "node:assert/strict";

import { pathToFileURL } from "node:url";
import { execFile, execFileSync } from "node:child_process";
import { accessSync, chmodSync, mkdirSync, mkdtempSync, realpathSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";

// clone 路由的落点判定过去零覆盖（11-16 评审建议3），正是「clone 失败被前端
// 当成成功」能溜过去的原因。沿用 hosts.test.mjs 的真实装配模式：把面板装进
// 假 ctx、打真 HTTP 路由，git 用真的（唯一新增那条）或临时 PATH 里的假 git
// （需要精确控制退出码 / 磁盘副作用时）。
const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");

/** 把面板装进假 ctx，返回可直接调用的路由 handler。 */
async function boot(env) {
  const route = { handler: null };
  const subprocess = {
    async resolveExecutable(cmd) {
      for (const d of (env.PATH ?? "").split(":")) {
        const c = `${d}/${cmd}`;
        try { accessSync(c, 1); return c; } catch { /* 继续找 */ }
      }
      throw new Error(`subprocess-local: command ${JSON.stringify(cmd)} was not found on PATH`);
    },
    spawn(spec) {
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
    workspaceRegistry: { list: () => [], resolveByPath: async (p) => ({ path: p }) } };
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
  return route.handler;
}

async function post(handler, path) {
  const res = { code: 0, body: "", writeHead(c) { this.code = c; }, end(b) { this.body = b; } };
  await handler({ method: "POST", url: path }, res);
  return { code: res.code, body: JSON.parse(res.body) };
}

const tempDir = (prefix) => mkdtempSync(join(tmpdir(), prefix));

/** 造一个假 git 写进临时 PATH 目录：body 是 sh 脚本正文，cwd 即路由传入的 parent。 */
function fakeGit(body) {
  const dir = tempDir("sp-git-");
  const bin = join(dir, "git");
  writeFileSync(bin, `#!/bin/sh\n${body}\n`);
  chmodSync(bin, 0o755);
  return dir;
}

/** 造一个能 clone 的空裸仓库（不依赖网络，也不要求 git 身份配置）。 */
function bareOrigin(root) {
  const origin = join(root, "origin.git");
  execFileSync("git", ["init", "--bare", "-q", origin]);
  return origin;
}

const clonePath = (url_, parent) =>
  `/specrune/project/clone?url=${encodeURIComponent(url_)}&parent=${encodeURIComponent(parent)}`;

test("clone 成功且 parent 下唯一新增目录：返回 ok:true 与真实落点", async () => {
  const root = tempDir("sp-clone-ok-");
  const origin = bareOrigin(root);
  const parent = join(root, "parent");
  mkdirSync(parent);
  const handler = await boot({ ...process.env, PATH: process.env.PATH });

  const r = await post(handler, clonePath(origin, parent));
  assert.equal(r.code, 200, JSON.stringify(r.body));
  assert.equal(r.body.ok, true);
  // 落点必须来自磁盘事实：唯一新增目录 + rev-parse 修正。git 的 rev-parse 会
  // 解析符号链接（macOS 的 /var → /private/var），断言按真实路径比。
  assert.equal(realpathSync(r.body.dir), realpathSync(join(parent, "origin")));
});

test("parent 下新增多个目录：500 + ok:false，不猜落点", async () => {
  const bin = fakeGit(`mkdir -p "$PWD/a" "$PWD/b"`);
  const parent = tempDir("sp-clone-multi-");
  const handler = await boot({ ...process.env, PATH: `${bin}:${process.env.PATH}` });

  const r = await post(handler, clonePath("https://example.com/x.git", parent));
  assert.equal(r.code, 500, JSON.stringify(r.body));
  assert.equal(r.body.ok, false);
  assert.match(String(r.body.error), /多个目录/);
});

test("clone 失败（git 非零退出）：500 + ok:false + 可读 error（含退出码）", async () => {
  // 前端 chain 的判定是 `r.ok === false || r.error`，而 api.post 不看 HTTP
  // 状态码。这条直接锁住 11-16 评审阻断1：失败分支缺 ok:false/error 时，
  // clone 失败会被记成「✓ Clone 仓库」且落点保持猜测值。
  const bin = fakeGit(`echo "fatal: repository 'https://example.com/x.git' does not exist" >&2\nexit 128`);
  const parent = tempDir("sp-clone-fail-");
  const handler = await boot({ ...process.env, PATH: `${bin}:${process.env.PATH}` });

  const r = await post(handler, clonePath("https://example.com/x.git", parent));
  assert.equal(r.code, 500, JSON.stringify(r.body));
  assert.equal(r.body.ok, false);
  assert.match(String(r.body.error), /clone 失败/);
  assert.match(String(r.body.error), /128/, "error 要带 git 退出码");
  assert.match(String(r.body.error), /does not exist/, "error 要带 git 错误摘要");
  assert.equal(r.body.exitCode, 128, "exitCode 字段保留给诊断");
});

test("clone 进已存在空目录（零新增）：文案点明「目录可能已 clone」", async () => {
  // clone 到已存在的空目录时 parent 下没有新增目录，落点无法判定——但 clone
  // 本身是成功的，文案必须点明这一点，别让用户重跑一遍。
  const bin = fakeGit(`exit 0`);
  const parent = tempDir("sp-clone-none-");
  const handler = await boot({ ...process.env, PATH: `${bin}:${process.env.PATH}` });

  const r = await post(handler, clonePath("https://example.com/x.git", parent));
  assert.equal(r.code, 500, JSON.stringify(r.body));
  assert.equal(r.body.ok, false);
  assert.match(String(r.body.error), /目录可能已 clone/);
});
