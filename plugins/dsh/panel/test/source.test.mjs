import test from "node:test";
import assert from "node:assert/strict";

import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// 源码级回归：面板是单文件宿主半侧，这些校验一旦被回退不会在运行期报错，
// 只会重新放开「空参数落 cwd / git 参数注入 / 路径越界」。逐条钉住修复的
// 原始形态，比启动一个假 Cordis 宿主去撞每条分支更直接。
const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SRC = readFileSync(join(PKG_ROOT, "lib", "index.js"), "utf8");
const CLIENT = readFileSync(join(PKG_ROOT, "lib", "client.js"), "utf8");

test("worktrees/delete 清理 base 用命中的分支名", () => {
  assert.match(SRC, /await removeBase\(repo, hit\.branch\)/);
  // hit 是 porcelain 解析出的对象；hit[1] 恒 undefined，base 记录永不清理。
  assert.doesNotMatch(SRC, /hit\[1\]/);
  // 删除失败（脏 worktree）时不能先清 base：worktree 还在，挂靠关系得留着。
  const rm = SRC.indexOf('const rm = await runGit(repo, "worktree", "remove"');
  const clear = SRC.indexOf("await removeBase(repo, hit.branch)");
  assert.ok(rm >= 0 && clear > rm, "base 记录必须在 worktree 删除成功后才清");
});

test("project 路由先校验原始参数非空，再 resolve", () => {
  // resolve("") 返回宿主进程 cwd，先 resolve 再判 !dir 的守卫永远不成立。
  assert.doesNotMatch(SRC, /resolve\(url\.searchParams\.get\("(?:dir|parent)"\) \|\| ""\)/);

  const rawDirs = SRC.match(/const rawDir = \(url\.searchParams\.get\("dir"\) \|\| ""\)\.trim\(\);/g) ?? [];
  // init / import / gitinit / register / inspect / remove 六处；
  // clone 与 create 用 parent。
  assert.equal(rawDirs.length, 6, "dir 参数守卫应覆盖全部 project 路由");

  const rawParents = SRC.match(/const rawParent = \(url\.searchParams\.get\("parent"\) \|\| ""\)\.trim\(\);/g) ?? [];
  assert.equal(rawParents.length, 2, "parent 参数守卫应覆盖 clone/create");

  for (const raw of ["rawDir", "rawParent"]) {
    assert.match(SRC, new RegExp(`if \\(!${raw}\\b`), `${raw} 必须在 resolve 之前判空`);
  }
  assert.match(SRC, /const dir = resolve\(rawDir\);/);
  assert.match(SRC, /const parent = resolve\(rawParent\);/);

  // 全局存在判空还不够：单个路由把 resolve 挪回守卫前面仍能骗过上面的断言。
  // 逐路由切开，确认每个块内「判空」出现在「resolve」之前。
  const PROJECT_ROUTES = [
    ["GET /specrune/project/inspect", "rawDir", "dir"],
    ["POST /specrune/project/init", "rawDir", "dir"],
    ["POST /specrune/project/import", "rawDir", "dir"],
    ["POST /specrune/project/gitinit", "rawDir", "dir"],
    ["POST /specrune/project/register", "rawDir", "dir"],
    ["POST /specrune/project/remove", "rawDir", "dir"],
    ["POST /specrune/project/clone", "rawParent", "parent"],
    ["POST /specrune/project/create", "rawParent", "parent"],
  ];
  for (const [route, raw, local] of PROJECT_ROUTES) {
    const at = SRC.indexOf(`route === "${route}"`);
    assert.ok(at >= 0, `缺路由 ${route}`);
    const next = SRC.indexOf('if (route ===', at + 1);
    const block = SRC.slice(at, next === -1 ? undefined : next);
    const guard = block.search(new RegExp(`if \\([^)]*!${raw}\\b`));
    const resolved = block.search(new RegExp(`const ${local} = resolve\\(${raw}\\)`));
    assert.ok(guard >= 0, `${route} 缺 ${raw} 判空`);
    assert.ok(resolved > guard, `${route} 必须先判空再 resolve`);
  }
});

test("POST /worktrees 的 base 拒绝 - 前缀并校验本仓 ref", () => {
  assert.match(SRC, /if \(base\.startsWith\("-"\)\) return reply\(res, 400/);
  assert.match(SRC, /if \(!baseRefs\.includes\(base\)\) return reply\(res, 400/);
  // 与 /worktrees/base 路由同口径：ref 清单来自 refs/heads。
  assert.match(SRC, /const baseRefs = \(await runGit\(repo, "for-each-ref", "refs\/heads"/);
});

test("project/clone 的 url 拒绝 - 前缀", () => {
  assert.match(SRC, /if \(url_\.startsWith\("-"\)\) return reply\(res, 400/);
});

test("project/create 的 name 拒绝路径分隔符、空段与 ..", () => {
  assert.match(SRC, /name === "\.\."/);
  assert.match(SRC, /name\.includes\("\/"\)/);
  assert.match(SRC, /name\.includes\("\\\\"\)/);
  // 光声明 badName 不够：守卫必须真的用它，否则校验形同虚设。
  assert.match(SRC, /if \(!rawParent \|\| badName\)/);
});

test("项目预热只跑 task list，不 spawn 不存在的 worktrees 命令", () => {
  assert.match(SRC, /\["task", "list", "--json"\]/);
  assert.doesNotMatch(SRC, /\["worktrees", "list", "--json"\]/);
  assert.doesNotMatch(SRC, /worktrees list/);
});

test("路由集合保持不变", () => {
  const routes = [...SRC.matchAll(/route === "([^"]+)"/g)].map((m) => m[1]).sort();
  assert.deepEqual(routes, [
    "GET /specrune/open",
    "GET /specrune/project/inspect",
    "GET /specrune/project/update-check",
    "GET /specrune/projects",
    "GET /specrune/refs",
    "GET /specrune/session-task",
    "GET /specrune/spec",
    "GET /specrune/task",
    "GET /specrune/tasks",
    "GET /specrune/version",
    "GET /specrune/worktrees",
    "POST /specrune/project/clone",
    "POST /specrune/project/create",
    "POST /specrune/project/gitinit",
    "POST /specrune/project/import",
    "POST /specrune/project/init",
    "POST /specrune/project/register",
    "POST /specrune/project/remove",
    "POST /specrune/project/update",
    "POST /specrune/worktrees",
    "POST /specrune/worktrees/base",
    "POST /specrune/worktrees/checkout",
    "POST /specrune/worktrees/delete",
    "POST /specrune/worktrees/merge",
  ]);
});

// ── 版本升级（11-05-panel-project-version-upgrade）──
// update 会写盘，守卫与旗标坏了不会在运行期立刻报错，只会重演
// 「空 repo 落宿主 cwd 对错误目录升级 / -f 覆盖用户改动 / 标记比对幽灵提示」。

test("update 系路由先判空再 resolve，且必须是 SpecRune 项目", () => {
  // resolve("") 落宿主 cwd：先 trim 判空的守卫必须先于 resolve 出现。守卫提取
  // 成共享函数 resolveSpecRepo，两条路由共用一处（改守卫只改一份）。
  const guard = 'const rawRepo = (u.searchParams.get("repo") || "").trim();';
  const gi = SRC.indexOf(guard);
  assert.ok(gi >= 0, "update 路由必须有 repo 判空守卫");
  assert.ok(SRC.indexOf("const repo = resolve(rawRepo);", gi) > gi, "resolve 必须在判空之后");
  assert.ok(
    SRC.indexOf('existsSync(join(repo, ".specrune", "workflow.md"))', gi) > gi,
    "workflow.md 存在性校验必须在同一守卫内",
  );
  // 两条升级路由都必须经过守卫，不能有一条绕开（update 写盘）。
  const uses = SRC.match(/const g = resolveSpecRepo\(url\);/g) ?? [];
  assert.equal(uses.length, 2, "update-check 与 update 两条路由都要过守卫");
});

test("init 建核心 + 勾选平台走安装器项目级形态（PR #85 拆分后的契约）", () => {
  // 上游 c4913471 起平台旗标已删，init 收到 --dsh/--pi 等直接 usagef 报错
  // （misc.go：防脚本静默装出残缺项目）。面板旧形态恒拼 --dsh，向导初始化
  // 必失败——回退到旗标拼接必须红。
  assert.match(SRC, /\["init", "--developer", developer, "--json"\]/);
  assert.doesNotMatch(SRC, /PLATFORM_FLAGS/);
  assert.doesNotMatch(SRC, /\["init", \.\.\.flags/);
  // 勾选的其他宿主走各安装器的项目级形态（四平台全支持 --scope project，
  // codex 只有项目级）。首修曾误砍勾选，二修恢复——砍掉必须红。
  assert.match(SRC, /PROJECT_HOST_INSTALLERS = \{/);
  // 三修：弃 npx（安装器把 CLI 绝对路径写进扩展文件，npx 临时路径退出即清，
  // 项目里留死路径）——只调已全局安装的 specrune-<host> 命令，未装给指引。
  assert.doesNotMatch(SRC, /"-y", `specrune-/);
  assert.match(SRC, /resolveExecutable\(`specrune-\$\{host\}`\)/);
  assert.match(SRC, /\["install", "--scope", "project", "--dir", dir\],\s*\n\s*120_000/);
  assert.match(SRC, /npm i -g specrune-\$\{host\}/);
  assert.match(CLIENT, /setPlatforms/);
  assert.match(CLIENT, /platforms\.includes\(p\.key\)/);
  // inspect 的已装检测（PLATFORM_DIRS）对存量项目仍工作，不得顺手删。
  assert.match(SRC, /const PLATFORM_DIRS = \{/);
});


