import test from "node:test";
import assert from "node:assert/strict";

import { readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// 源码级回归：面板是单文件宿主半侧，这些校验一旦被回退不会在运行期报错，
// 只会重新放开「空参数落 cwd / git 参数注入 / 路径越界」。逐条钉住修复的
// 原始形态，比启动一个假 Cordis 宿主去撞每条分支更直接。
const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SRC = readFileSync(join(PKG_ROOT, "lib", "index.js"), "utf8");
const CLIENT = readFileSync(join(PKG_ROOT, "lib", "client.js"), "utf8");

test("宿主半侧语法可解析（语法错会让插件整体不加载）", () => {
  // 源码级测试全是正则匹配，对语法错天然免疫。11-08 实录：在同步的 apply
  // 里写 await，测试 45/45 全绿，重启后面板整块消失——宿主加载失败不弹提示。
  execFileSync(process.execPath, ["--check", join(PKG_ROOT, "lib", "index.js")], { stdio: "pipe" });
  execFileSync(process.execPath, ["--check", join(PKG_ROOT, "lib", "client.js")], { stdio: "pipe" });
});


test("spawn 的 argv[0] 一律是绝对路径", () => {
  // subprocess.spawn 不再自动解析 argv[0]：裸名要求宿主进程 PATH 里找得到，
  // 找不到在真 spawn 时才抛。宿主进程 PATH 常与登录 shell 不同（GUI 启动、
  // npm 全局 bin 不在 PATH），裸名一抛，宿主状态查询全塌成「安装器不可用」。
  const calls = [...SRC.matchAll(/subprocess\.spawn\(\{[\s\S]*?argv: \[([^\]\n]+)\]/g)].map((m) => m[1]);
  assert.ok(calls.length >= 2, "spawn 调用点应当被扫到");
  // bin / exe / warm 是上游已解析好的变量（解析点各有一处 assert 兜住）。
  for (const argv of calls) {
    // 括号必须排字符类首位：写成 [\s,)] 时 JS 会把 "(" 连同前面的 \s 一起吞掉。
    assert.match(argv, /^(isAbsolute|await subprocess\.resolveExecutable|bin|exe|warm)[(\s,]/, `裸名 argv[0]：${argv}`);
  }
  // 兜底必须落在共享的 runExe 上，不能只在某个调用方解析。
  assert.match(SRC, /argv: \[isAbsolute\(exe\) \? exe : await subprocess\.resolveExecutable\(exe\), \.\.\.args\]/);
  assert.match(SRC, /argv: \[bin, "version"\]/);
  assert.match(SRC, /if \(!isAbsolute\(exe\)\) bin = await subSvc\.subprocess\.resolveExecutable\(exe\)/);
});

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
  // init / import / gitinit / register / inspect / remove 六处，加 11-08 的
  // host 动作路由；clone 与 create 用 parent。
  assert.equal(rawDirs.length, 8, "dir 参数守卫应覆盖全部 project 路由");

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
    "GET /specrune/hosts",
    "GET /specrune/open",
    "GET /specrune/project/inspect",
    "GET /specrune/project/update-check",
    "GET /specrune/project/update-status",
    "GET /specrune/projects",
    "GET /specrune/refs",
    "GET /specrune/session-task",
    "GET /specrune/spec",
    "GET /specrune/task",
    "GET /specrune/tasks",
    "GET /specrune/ui-state",
    "GET /specrune/version",
    "GET /specrune/worktrees",
    "POST /specrune/host",
    "POST /specrune/project/clone",
    "POST /specrune/project/create",
    "POST /specrune/project/gitinit",
    "POST /specrune/project/import",
    "POST /specrune/project/init",
    "POST /specrune/project/register",
    "POST /specrune/project/remove",
    "POST /specrune/project/update",
    "POST /specrune/ui-state",
    "POST /specrune/worktrees",
    "POST /specrune/worktrees/base",
    "POST /specrune/worktrees/checkout",
    "POST /specrune/worktrees/delete",
    "POST /specrune/worktrees/merge",
  ]);
});

test("首屏、宿主与初始化链豁免 repo 守卫", () => {
  // 项目列表是「填 repo 之前」唯一的首屏数据源，被守卫拦下就整页只剩
  // 「缺 repo」一句；全局宿主同理与当前项目无关。初始化链更甚——项目还没
  // 进注册表，正是要在这时候建出来（11-08 实录：点初始化先报缺 repo）。
  // 必须按 method 精确豁免，否则任意能连端口的人都能对任意目录动作。
  const block = SRC.slice(SRC.indexOf("const REPO_FREE_ROUTES = new Set(["));
  const listed = block.slice(0, block.indexOf("])")).match(/"([A-Z]+ \/specrune\/[^"]+)"/g) || [];
  assert.deepEqual(listed.map((s) => s.slice(1, -1)), [
    "GET /specrune/projects",
    "GET /specrune/version",
    "GET /specrune/hosts",
    "POST /specrune/host",
    "GET /specrune/project/inspect",
    "POST /specrune/project/init",
    "POST /specrune/project/import",
    "POST /specrune/project/clone",
    "POST /specrune/project/create",
    "POST /specrune/project/gitinit",
    "POST /specrune/project/register",
    "POST /specrune/project/remove",
    "GET /specrune/project/update-status",
    "GET /specrune/ui-state",
    "POST /specrune/ui-state",
  ]);
  assert.match(SRC, /if \(!isRepoFree && !repo\) return reply\(res, 400/);
  // 上面两条只证明「表对了、守卫写法在」，还得证明守卫真读那个变量：
  // 改成恒 false 时表本身不变，只有这行能拦住。
  assert.match(SRC, /const isRepoFree = REPO_FREE_ROUTES\.has\(`\$\{req\.method\} \$\{url\.pathname\}`\)/);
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
  // 两条升级路由都必须经过守卫，不能有一条绕开（update 写盘）。守卫查完
  // workflow.md 还要查工作区注册表：存在性只证明「像项目」，注册表才是本账。
  const uses = SRC.match(/const g = await resolveSpecRepo\(url\);/g) ?? [];
  assert.equal(uses.length, 2, "update-check 与 update 两条路由都要过守卫（守卫是 async，必须 await）");
  assert.match(SRC, /await registry\.resolveByPath\(repo\)/);
  assert.match(SRC, /if \(!w\) return \{ error: "该项目不在工作区清单中", repo \};/);
});

test("真检与执行用同一组旗标，冲突一律 -f 覆盖", () => {
  // 真检旗标必须与执行同构，否则预览承诺执行不做的事（11-07 审查）。
  // 面板放弃旧代 CLI 兼容：新版 update 默认执行迁移，不再传兼容旗标。
  // 不带 --allow-downgrade 时 CLI 在扫描前就 return，降级预览没有清单。
  // --dry-run 在写盘前提前返回，两者都不会真跑迁移。
  assert.match(SRC, /DRY_RUN_ARGS = \["update", "--dry-run", "-y", "--allow-downgrade"\]/);
  assert.match(SRC, /await run\(g\.repo, DRY_RUN_ARGS, 60_000\)/);
  // 执行旗标：非交互 + 冲突另存 .new + 允许降级。-f 会覆盖用户改动，永不
  // 出现；缺 --allow-downgrade 时项目戳比宿主 CLI 新会退出 1（本仓真机实录）。
  // 执行走异步 + 日志落盘：最后两参是 300s 预算与 logFile（见死锁用例）。
  assert.match(SRC, /\["update", "-y", "-f", "--allow-downgrade"\], 300_000, logFile\)/);
  // 回显命令必须与执行参数同形（只差 `specrune ` 前缀）：用户照着日志手敲
  // 不能得到另一组旗标。
  assert.match(CLIENT, /\$ specrune update -y -f --allow-downgrade\\n/);
  assert.doesNotMatch(SRC, /\["update", "[^\]]*"-n"/);
  // 放弃旧代 CLI 兼容后不得重新引入迁移兼容旗标：源码与客户端都不得含。
  assert.doesNotMatch(SRC, /--migrate/);
  assert.doesNotMatch(CLIENT, /--migrate/);
  // 超时预算独立于默认值：update 写备份 + 多文件合并，15s 默认会误杀。
  assert.match(SRC, /runExe = async \(cwd, exe, args, timeoutMs = SPAWN_TIMEOUT_MS, logFile\)/);
  // 超时只放弃等待不终止进程，会让同一仓库并发跑两个 update（11-07 审查）。
  // 锚行首缩进：注释里也写着 `handle.terminate()` 这个词。
  assert.match(SRC, /^\s+handle\.terminate\(\);$/m);
});

test("降级与空改动两条可执行文案都先于退出码判定被认出", () => {
  // 降级：CLI 以 exit 1 退出，必须先按文案认成可执行（downgrade）再判退出码。
  const downIdx = SRC.indexOf("低于项目版本");
  const exitIdx = SRC.indexOf("if (r.exitCode !== 0) {", downIdx - 2000);
  assert.ok(downIdx >= 0 && exitIdx > downIdx, "降级文案必须在退出码判定之前");
  assert.match(SRC, /工具版本（\(\\S\+\)）低于项目版本/);
  // 「无需改动任何文件」只在版本不等时出现，是一次纯刷版本戳的升级，必须归
  // upgradable + stampOnly——归成 downgrade 会把纯刷戳误显为「强制对齐」。
  // 但它只在没有方向文案时才作判据：带 --allow-downgrade 后降级方向也会走到
  // 这句，先认「这将降级」才不会反过来把降级误判成刷戳。
  // 用代码行而非文案定位：注释里也会出现这些文案。
  const dlIdx = SRC.indexOf("const dl = out.match(/这将降级：");
  const noopIdx = SRC.indexOf("if (/无需改动任何文件/.test(out)) {");
  assert.ok(dlIdx >= 0 && noopIdx > dlIdx, "降级方向文案必须先于「无需改动」判据");
  assert.match(SRC, /stampOnly: \/无需改动任何文件\/\.test\(out\)/);
  // 客户端两条状态都要能点（actionable），否则降级项目没有入口。
  assert.match(CLIENT, /const actionable = ustat\?\.status === "upgradable" \|\| ustat\?\.status === "downgrade";/);
  assert.match(CLIENT, /actionable && h\(Tooltip/);
  assert.match(CLIENT, /downgrade: u\?\.status === "downgrade"/);
  // 降级方向必须显式叫「强制」：按钮、悬停、弹层标题三处都要，用户得在
  // 点击前就知道版本戳会朝下走，不能只靠版本号自己猜。
  assert.match(CLIENT, /const forced = ustat\?\.status === "downgrade"/);
  assert.match(CLIENT, /forced \? "强制对齐到 CLI" : "预览升级"/);
  assert.match(CLIENT, /forced \? "强制对齐到 CLI 版本" : "预览并升级项目文件"/);
  assert.match(CLIENT, /updater\.downgrade \? "强制对齐" : "升级"/);
});

test("dry-run 输出解析三态：latest / upgradable / unknown 兜底", () => {
  // latest 判据是 CLI 的「已经是最新的」行；upgradable 判据是「这将升级：A → B」
  // 行的版本对。两个都匹配不上必须落 unknown，不许回退字符串比对（标记滞后
  // 场景会产生点了也洗不掉的幽灵提示）。
  assert.match(SRC, /includes\("已经是最新的"\)/);
  assert.match(SRC, /这将升级：\\s\*\(\\S\+\)\\s\*→\\s\*\(\\S\+\)/);
  const gi = SRC.indexOf('if (out.includes("已经是最新的"))');
  const ui = SRC.indexOf("status: \"unknown\", error: \"无法解析 dry-run 输出\"");
  assert.ok(gi >= 0 && ui > gi, "解析不认识输出时必须落到 unknown 兜底");
  // 「可升级」只由真检驱动：徽标文案不得出现 .version 与 cli 的比较逻辑。
  assert.doesNotMatch(CLIENT, /p\.version\s*[!=]==?\s*ver\.cli/);
});

test("同 tag 不同 commit 与版本相同有改动都不落 unknown", () => {
  // CompareVersions 遇 - 截断（updater.go:1119），v0.9.1-42-gabc 与 v0.9.1-50-gdef
  // 比较相等：CLI 两句方向文案都不打，只有分桶清单（11-07 审查）。三个已知
  // 文案全匹配不上就落 unknown，入口静默消失——本仓自己就是这种构建形态。
  const bucketIdx = SRC.indexOf("新文件（将新增）|模板已升级（将自动更新）|被你改过（需要决定）");
  assert.ok(bucketIdx >= 0, "分桶标题必须参与判定");
  assert.match(SRC, /if \(buckets\) \{\s*\n\s*return reply\(res, 200, \{\s*\n\s*status: "upgradable",\s*\n\s*summary: "有文件差异",/);
  assert.ok(SRC.indexOf('if (out.includes("已经是最新的"))') < bucketIdx);
  assert.ok(bucketIdx < SRC.indexOf('status: "unknown", error: "无法解析 dry-run 输出"'));
  // 徽标显示完整版本串：截到第一个 - 会把同 tag 不同 commit 的差异抹平。
  assert.doesNotMatch(CLIENT, /p\.version\.replace\(\/\^v\?\/, "v"\)\.split\("-"\)\[0\]/);
  assert.match(CLIENT, /const vshort = p\.version \? p\.version\.replace\(\/\^v\?\/, "v"\) : null;/);
});

test("开发构建的版本戳被钉住时不假装可收敛", () => {
  // devBuild 下 CLI 跳过降级判定（lifecycle.go:232）且不推进版本戳（408/577），
  // 点完重查还是同一状态，徽标永远消不掉（11-07 审查）。面板要照实说明。
  assert.match(SRC, /版本戳保持 \\S\+ 不变/);
  assert.match(SRC, /stampPinned/);
  // 方向文案必须排在「无需改动」之前：devBuild 的收尾分支也打这句，先判
  // 无需改动会把「工具版本朝下」误判成刷戳升级。
  const dl = SRC.indexOf("const dl = out.match(/这将降级：");
  const noop = SRC.indexOf("if (/无需改动任何文件/.test(out)) {");
  assert.ok(dl >= 0 && noop > dl, "方向文案必须先于「无需改动」判据");
  // 悬停与预览两处都要照实说（悬停解释为什么点完不消失，预览说点完还在）。
  assert.match(CLIENT, /ustat\?\.stampPinned \? "\\nCLI 是开发构建/);
  assert.match(CLIENT, /updater\.stampPinned \? "。CLI 是开发构建/);
});

test("失败态可观测：stderr 优先、400 原因不丢、超时输出保留", () => {
  // 失败态 `out || err` 永停在 stdout，而错误走 stderr（11-07 审查）。
  assert.match(CLIENT, /\[updater\.err, updater\.out\]\.filter\(Boolean\)\.join/);
  assert.doesNotMatch(CLIENT, /\(updater\.out \|\| updater\.err \|\| "\(无输出\)"\)/);
  // 路由守卫的 400 只带 { error }，必须原样映射进弹层，否则显示「退出码 -1」。
  assert.match(CLIENT, /finish\(\{ exitCode: -1, out: "", err: r\.error \|\| "启动失败" \}\)/);
  // 超时分支要把已跑出来的输出带进错误，悬停才看得到卡在哪一步。
  assert.match(SRC, /detail: e\?\.out \|\| ""/);
});

test("纯刷版本戳成功态不提备份", () => {
  // stampOnly 走 CLI 的提前返回（lifecycle.go:404），还没到 CreateBackup（437），
  // 无条件说「备份已建立」是谎报（11-07 审查）。
  assert.match(CLIENT, /updater\.stampOnly \? " · 完整日志见「查看输出」" : " · 备份已建立，完整日志见「查看输出」"/);
  // 降级成功不叫「升级完成」，确认按钮也不叫「确认升级」。
  assert.match(CLIENT, /updater\.downgrade \? "已对齐到 CLI 版本" : "升级完成"/);
  assert.match(CLIENT, /updater\.downgrade \? "确认对齐" : "确认升级"/);
});

test("旧客户端传 platforms=dsh 静默忽略，不 400", () => {
  // 改动前客户端默认勾 dsh 且恒传 platforms=dsh（11-07 审查）：宿主热更新而
  // 页面还是旧副本时会直接 400，初始化必失败。
  assert.match(SRC, /filter\(\(p\) => p && p !== "dsh"\)/);
  assert.match(SRC, /const bad = wanted\.filter\(\(p\) => !PROJECT_HOST_INSTALLERS\[p\]\)/);
  assert.ok(SRC.indexOf('p !== "dsh"') < SRC.indexOf('`未知平台：'));
});

test("客户端升级链路：真检缓存、失效重查与二段式预览", () => {
  assert.match(CLIENT, /updateCheck: \(repo\) => api\.get\(`\/specrune\/project\/update-check/);
  assert.match(CLIENT, /runUpdate: \(repo\) => api\.post\(`\/specrune\/project\/update\?/);
  // 终态缓存闸：没有它，refreshProjects 每次都逐项目 spawn dry-run。
  assert.match(CLIENT, /known\.status && known\.status !== "checking"/);
  assert.match(CLIENT, /checkInFlight\.current\.has\(dir\)/);
  // 升级成功：先失效该项目真检缓存再重拉列表（refreshProjects 触发 effect 重查）。
  assert.match(CLIENT, /delete n\[dir\]/);
  // 二段式：升级按钮只开预览（openUpdater → phase preview），写盘必须经
  // 预览的「确认升级」按钮（confirmUpdate）——两个函数分离是契约：直写盘
  // 的一键形态就是被「先预览后确认」需求撤掉的，回退即红。
  assert.match(CLIENT, /openUpdater = \(p\) =>/);
  assert.match(CLIENT, /phase: "preview"/);
  assert.match(CLIENT, /onClick: \(\) => confirmUpdate\(updater\.repo\)/);
  // 真检响应的 detail（dry-run 全文）必须进预览弹层，不为预览二次请求。
  assert.match(SRC, /detail: out/);
  assert.match(CLIENT, /detail: u\?\.detail \|\| ""/);
  // 弹层输出区：等宽滚动，执行期不可关闭（写盘中途误关丢结果态）。
  assert.match(CLIENT, /sp-updOut/);
  assert.match(CLIENT, /if \(updater\.phase !== "running"\) setUpdater\(null\)/);
});

test("init 只建核心，不装任何宿主", () => {
  // 平台旗标时代结束（PR #85 拆分）：init 收到 --dsh/--pi 等直接 usagef 报错。
  assert.match(SRC, /\["init", "--developer", developer, "--json"\]/);
  assert.doesNotMatch(SRC, /PLATFORM_FLAGS/);
  assert.doesNotMatch(SRC, /\["init", \.\.\.flags/);
  // 11-08 拆分：装宿主归宿主管理区，init 不再调安装器（回退必须红）。
  const initBody = SRC.slice(SRC.indexOf('if (route === "POST /specrune/project/init")'),
    SRC.indexOf('if (route === "POST /specrune/project/import")'));
  assert.doesNotMatch(initBody, /resolveExecutable/);
  assert.doesNotMatch(initBody, /\["install"/);
  assert.doesNotMatch(initBody, /body\.hosts/);
  // 平台名仍校验，拼错照样 400。
  assert.match(initBody, /未知平台/);
  // init 结果展示人话摘要（created/skipped/initTask），不把 JSON 原文尾巴
  // 塞给用户（11-05 实录：日志出现 "Updated": null 碎片）。
  assert.match(CLIENT, /Array\.isArray\(r\.created\)/);
  assert.match(SRC, /body\.initTask = typeof j\.InitTask/);
  // 向导勾选仍在（只作记录，不触发安装）。
  assert.match(CLIENT, /setPlatforms/);
  assert.match(CLIENT, /platforms\.includes\(p\.key\)/);
  // inspect 的已装检测（PLATFORM_DIRS）对存量项目仍工作，不得顺手删。
  assert.match(SRC, /const PLATFORM_DIRS = \{/);
  // 旧客户端传 platforms=dsh 必须静默忽略：dsh 不在可装集合里，改动前的
  // 客户端默认勾 dsh 且恒传该参数，直接 400 会让旧页面初始化失败。
  assert.match(SRC, /filter\(\(p\) => p && p !== "dsh"\)/);
  assert.ok(SRC.indexOf('p !== "dsh"') < SRC.indexOf('`未知平台：'));
});

test("客户端升级链路：真检缓存、失效重查与二段式预览", () => {
  assert.match(CLIENT, /updateCheck: \(repo\) => api\.get\(`\/specrune\/project\/update-check/);
  assert.match(CLIENT, /runUpdate: \(repo\) => api\.post\(`\/specrune\/project\/update\?/);
  // 终态缓存闸：没有它，refreshProjects 每次都逐项目 spawn dry-run。
  assert.match(CLIENT, /known\.status && known\.status !== "checking"/);
  assert.match(CLIENT, /checkInFlight\.current\.has\(dir\)/);
  // 升级成功：先失效该项目真检缓存再重拉列表（refreshProjects 触发 effect 重查）。
  assert.match(CLIENT, /delete n\[dir\]/);
  // 二段式：升级按钮只开预览（openUpdater → phase preview），写盘必须经
  // 预览的「确认升级」按钮（confirmUpdate）——两个函数分离是契约：直写盘
  // 的一键形态就是被「先预览后确认」需求撤掉的，回退即红。
  assert.match(CLIENT, /openUpdater = \(p\) =>/);
  assert.match(CLIENT, /phase: "preview"/);
  assert.match(CLIENT, /onClick: \(\) => confirmUpdate\(updater\.repo\)/);
  // 真检响应的 detail（dry-run 全文）必须进预览弹层，不为预览二次请求。
  assert.match(SRC, /detail: out/);
  assert.match(CLIENT, /detail: u\?\.detail \|\| ""/);
  // 弹层输出区：等宽滚动，执行期不可关闭（写盘中途误关丢结果态）。
  assert.match(CLIENT, /sp-updOut/);
  assert.match(CLIENT, /if \(updater\.phase !== "running"\) setUpdater\(null\)/);
});

test("升级输出落盘 + 轮询，不再阻塞在管道缓冲上", () => {
  // 死锁实录（wallpaper 项目两次）：stdio 的 { maxBytes } 收集器只在结束后
  // readFrom(0)，运行期不抽干管道；unix socket 缓冲 4KB 级，update 光扫描摘要
  // 就 3-6KB，写满即阻塞 → 面板 120s 超时、CLI 却在后台活着。
  // 修法：给 runExe 传 logFile，起泵按偏移增量 readFrom 并追加进文件。
  // DSH 的 stdio 只认对象形态（数组会炸在 stdio.stdout.maxBytes，11-07 实录），
  // 所以泵是唯一可行的抽干手段，别改回 fd。
  assert.match(SRC, /const pumpOnce = \(\) =>/);
  assert.match(SRC, /stream\?\.readFrom\(offsets\[key\]\)/);
  assert.match(SRC, /appendFileSync\(logFile, r\.text\)/);
  assert.match(SRC, /pump = setInterval\(pumpOnce, 150\)/);
  assert.doesNotMatch(SRC, /stdio = \["ignore", fd, fd\]/);
  assert.match(SRC, /return reply\(res, 200, \{ runId \}\)/);
  assert.match(SRC, /run\(g\.repo, \["update"[^\]]*\], 300_000, logFile\)\s*\n\s*\.then/);
  assert.match(SRC, /url\.searchParams\.get\("offset"\)/);
  assert.match(SRC, /done: entry\.exitCode !== null/);
  // 前端按 runId 轮询并把增量追加进弹层；追加前归一 CRLF（Windows 的 CLI
  // 写 CRLF，<pre> 已按换行断行，多余 \r 会渲染成空行）。
  assert.match(CLIENT, /update-status\?runId=/);
  assert.match(CLIENT, /String\(d\.text\)\.replace\(\/\\r\\n\?\/g, "\\n"\)/);
});

test("spawn 带 NO_COLOR，避免混合 TTY 态触发 TUI 空转", () => {
  // 面板 stdout 是管道、stdin 是 /dev/null（字符设备 → isTerminalFile 判 true）。
  // 这个混合态让 CLI 走 TUI 渲染：ESC[J 刷 18000 个、进程空转不结束
  // （11-07 wallpaper 实录）。NO_COLOR 一票否决 ANSI，同一命令变 4KB 纯文本秒完。
  assert.match(SRC, /env: \{ \.\.\.process\.env, NO_COLOR: "1" \}/);
  // env 必须铺满 process.env：整体替换会丢 PATH。
  assert.doesNotMatch(SRC, /env: \{ NO_COLOR: "1" \}/);
});

test("stdin 预置终端查询应答，避免 bubbletea 空转", () => {
  // /dev/null 是字符设备 → CLI 判成「有终端」→ bubbletea 发 DECRQM/kitty
  // 探测等回复，而 /dev/null 永不回：ESC[J 刷 18001 个、10 分钟不结束
  // （11-07 wallpaper 实录）。喂应答后 3.4KB、零清屏、秒级完成。
  assert.match(SRC, /const TTY_REPLIES = "\\x1b\[\?2026;1\$y/);
  assert.match(SRC, /stdin: \{ data: TTY_REPLIES \}/);
  // NO_COLOR 只是让日志更好读，不能替代 stdin 应答。
  assert.match(SRC, /env: \{ \.\.\.process\.env, NO_COLOR: "1" \}/);
});

test("执行中默认折叠正文，只留状态行与秒表", () => {
  // 喂了终端应答后 update 是秒级，逐条滚动等于白闪——正文默认收起，
  // 卡住时才点开看。折叠与秒表都不能丢。
  assert.match(CLIENT, /data-hidden/);
  assert.match(CLIENT, /sp-updToggle/);
  assert.match(CLIENT, /showLog \? "收起输出" : "查看输出"/);
  assert.match(CLIENT, /`正在执行 specrune update…（\$\{updater\.secs \|\| 0\}s）`/);
  // 秒表必须在每条结束路径上停掉，否则弹层关了还在 setInterval。
  assert.match(CLIENT, /const finish = \(patch\) => \{\s*\n\s*clearInterval\(secTimer\);/);
});

test("结束后只给摘要，完整日志折叠", () => {
  // 用户不要逐条：成功给「新增/更新/N 个文件」这类汇总，失败给退出码 +
  // 「原因见查看输出末尾」，整段原始日志（大半是未变化行）默认收起。
  assert.match(CLIENT, /const summarizeOut = \(text\) =>/);
  assert.match(CLIENT, /--- 汇总 ---/);
  assert.match(CLIENT, /无文件变动/);
  assert.match(CLIENT, /原因见「查看输出」末尾/);
  // 折叠开关覆盖执行中与结束态（预览不需要）。
  assert.match(CLIENT, /updater\.phase !== "preview" && h\("button"/);
  assert.match(CLIENT, /updater\.phase !== "preview" && !updater\.showLog \? \{ "data-hidden": "" \}/);
});

test("升级输出落盘 + 轮询，不再阻塞在管道缓冲上", () => {
  // 死锁实录（wallpaper 项目两次）：stdio 的 { maxBytes } 收集器只在结束后
  // readFrom(0)，运行期不抽干管道；unix socket 缓冲 4KB 级，update 光扫描摘要
  // 就 3-6KB，写满即阻塞 → 面板 120s 超时、CLI 却在后台活着。
  // 修法：给 runExe 传 logFile，起泵按偏移增量 readFrom 并追加进文件。
  // DSH 的 stdio 只认对象形态（数组会炸在 stdio.stdout.maxBytes，11-07 实录），
  // 所以泵是唯一可行的抽干手段，别改回 fd。
  assert.match(SRC, /const pumpOnce = \(\) =>/);
  assert.match(SRC, /stream\?\.readFrom\(offsets\[key\]\)/);
  assert.match(SRC, /appendFileSync\(logFile, r\.text\)/);
  assert.match(SRC, /pump = setInterval\(pumpOnce, 150\)/);
  assert.doesNotMatch(SRC, /stdio = \["ignore", fd, fd\]/);
  assert.match(SRC, /return reply\(res, 200, \{ runId \}\)/);
  assert.match(SRC, /run\(g\.repo, \["update"[^\]]*\], 300_000, logFile\)\s*\n\s*\.then/);
  assert.match(SRC, /url\.searchParams\.get\("offset"\)/);
  assert.match(SRC, /done: entry\.exitCode !== null/);
  // 前端按 runId 轮询并把增量追加进弹层；追加前归一 CRLF（Windows 的 CLI
  // 写 CRLF，<pre> 已按换行断行，多余 \r 会渲染成空行）。
  assert.match(CLIENT, /update-status\?runId=/);
  assert.match(CLIENT, /String\(d\.text\)\.replace\(\/\\r\\n\?\/g, "\\n"\)/);
});

test("spawn 带 NO_COLOR，避免混合 TTY 态触发 TUI 空转", () => {
  // 面板 stdout 是管道、stdin 是 /dev/null（字符设备 → isTerminalFile 判 true）。
  // 这个混合态让 CLI 走 TUI 渲染：ESC[J 刷 18000 个、进程空转不结束
  // （11-07 wallpaper 实录）。NO_COLOR 一票否决 ANSI，同一命令变 4KB 纯文本秒完。
  assert.match(SRC, /env: \{ \.\.\.process\.env, NO_COLOR: "1" \}/);
  // env 必须铺满 process.env：整体替换会丢 PATH。
  assert.doesNotMatch(SRC, /env: \{ NO_COLOR: "1" \}/);
});

test("stdin 预置终端查询应答，避免 bubbletea 空转", () => {
  // /dev/null 是字符设备 → CLI 判成「有终端」→ bubbletea 发 DECRQM/kitty
  // 探测等回复，而 /dev/null 永不回：ESC[J 刷 18001 个、10 分钟不结束
  // （11-07 wallpaper 实录）。喂应答后 3.4KB、零清屏、秒级完成。
  assert.match(SRC, /const TTY_REPLIES = "\\x1b\[\?2026;1\$y/);
  assert.match(SRC, /stdin: \{ data: TTY_REPLIES \}/);
  // NO_COLOR 只是让日志更好读，不能替代 stdin 应答。
  assert.match(SRC, /env: \{ \.\.\.process\.env, NO_COLOR: "1" \}/);
});

test("执行中默认折叠正文，只留状态行与秒表", () => {
  // 喂了终端应答后 update 是秒级，逐条滚动等于白闪——正文默认收起，
  // 卡住时才点开看。折叠与秒表都不能丢。
  assert.match(CLIENT, /data-hidden/);
  assert.match(CLIENT, /sp-updToggle/);
  assert.match(CLIENT, /showLog \? "收起输出" : "查看输出"/);
  assert.match(CLIENT, /`正在执行 specrune update…（\$\{updater\.secs \|\| 0\}s）`/);
  // 秒表必须在每条结束路径上停掉，否则弹层关了还在 setInterval。
  assert.match(CLIENT, /const finish = \(patch\) => \{\s*\n\s*clearInterval\(secTimer\);/);
});

test("结束后只给摘要，完整日志折叠", () => {
  // 用户不要逐条：成功给「新增/更新/N 个文件」这类汇总，失败给退出码 +
  // 「原因见查看输出末尾」，整段原始日志（大半是未变化行）默认收起。
  assert.match(CLIENT, /const summarizeOut = \(text\) =>/);
  assert.match(CLIENT, /--- 汇总 ---/);
  assert.match(CLIENT, /无文件变动/);
  assert.match(CLIENT, /原因见「查看输出」末尾/);
  // 折叠开关覆盖执行中与结束态（预览不需要）。
  assert.match(CLIENT, /updater\.phase !== "preview" && h\("button"/);
  assert.match(CLIENT, /updater\.phase !== "preview" && !updater\.showLog \? \{ "data-hidden": "" \}/);
});

test("版本徽标限宽省略，不挤坏卡头", () => {
  // 保留完整串（截到第一个 - 会抹平同 tag 不同 commit 的差异），靠 CSS
  // 省略号收口；悬停给全量。
  assert.match(CLIENT, /sp-verpill\{[^}]*text-overflow:ellipsis/);
  assert.match(CLIENT, /sp-verpill\{[^}]*max-width:14ch/);
});

test("有冲突就算有事可做，不因残留 .new 判 latest", () => {
  // -f 会覆盖冲突文件，所以只要还有「被你改过」就确实有事做；残留的 .new
  // 只是历史痕迹，不能据此说已最新（否则点了也没人清它）。
  assert.match(SRC, /const buckets = out\.match\(/);
  assert.match(SRC, /if \(buckets\) \{/);
});

test("升级只跑 update，不碰宿主目录", () => {
  // 11-08 终版裁决：宿主目录的清理/重装等上游专门的清理功能，面板升级
  // 只管 .specrune/ 与技能。钉住升级路由里不得出现宿主安装调用。
  const updateBody = SRC.slice(SRC.indexOf('if (route === "POST /specrune/project/update")'),
    SRC.indexOf('if (route === "GET /specrune/project/update-status")'));
  assert.doesNotMatch(updateBody, /runHost\(/);
  assert.doesNotMatch(updateBody, /reinstallHosts|snapshotHosts|findLegacy/);
  // update 本体旗标不变：一律 -f（有备份兜底）。
  assert.match(updateBody, /\["update", "-y", "-f", "--allow-downgrade"\], 300_000, logFile\)/);
  assert.doesNotMatch(updateBody, /\["update", "[^\]]*"-n"/);
});
test("宿主表按能力声明 scope，dsh 不列入状态", () => {
  // codex 只有 project。按能力写死，不靠安装器纠正（纠正会多一条告警噪音）。
  assert.match(SRC, /codex: \{ scope: "project", manageable: true \}/);
  for (const h of ["pi", "opencode", "claude"]) {
    assert.match(SRC, new RegExp(`${h}: \\{ scope: "global", manageable: true \\}`));
  }
  // 全局区只列三个；codex 走项目卡。dsh 不进 HOSTS——能打开面板就证明它在，
  // 再列出来只是噪声（11-08 用户裁定）。
  assert.match(SRC, /GLOBAL_HOSTS = \["pi", "opencode", "claude"\]/);
  assert.doesNotMatch(SRC, /^\s*dsh: \{ scope:/m);
  // 但包名映射留着：文案里仍要能拼出 specrune-dsh-host。
  assert.doesNotMatch(SRC, /dsh: "specrune-dsh-host"/);
});

test("宿主状态与动作：global 不带 dir，project 必带且校验项目", () => {
  // 状态查询与动作都按 scope 拼参数，同一处判断。
  assert.match(SRC, /spec\.scope === "project" \? \["--scope", "project", "--dir", dir\] : \["--scope", "global"\]/);
  // codex 缺 dir 或目录不是项目都 400，不落到宿主 cwd 上乱装。
  assert.match(SRC, /\{ error: `\$\{host\} 需要 dir 参数` \}/);
  assert.match(SRC, /不是 SpecRune 项目/);
  // 状态读不出/安装器缺失一律算未装：面板显示「未装」比显示错误有用。
  assert.match(SRC, /catch \(e\) \{\s*\n\s*return \{ host, installed: false, error:/);
  // dsh 不可管理：动作路由直接拒。
  assert.match(SRC, /不支持面板管理/);
});

test("卸载默认不强制，勾选才带 --force", () => {
  // 卸载是删除且没有备份，所以默认保守（改过的文件保留）；升级是覆盖且有
  // .backup-<ts>/ 兜底，才敢一律 -f。两者语义不同，别抄。
  assert.match(SRC, /url\.searchParams\.get\("force"\) === "1"/);
  // 确认前先 dry-run 出计划。
  assert.match(SRC, /url\.searchParams\.get\("dry"\) === "1"/);
  assert.match(SRC, /const args = \[verb, \.\.\./);
  assert.match(SRC, /if \(force\) args\.push\("--force"\);/);
  // 光读 dry 参数不够：runHost 必须真把它拼成 --dry-run，否则「预览」就是
  // 真卸载（11-08 实录：第一次点卸载就把文件删了，再点看到删除 0）。
  assert.match(SRC, /if \(dry\) args\.push\("--dry-run"\);/);
  assert.match(SRC, /const r = await runHost\(host, verb, dir, false, true, pscope, pin\)/);
  assert.match(SRC, /runHost\(host, verb, dir, url\.searchParams\.get\("force"\) === "1", false, pscope, pin\)/);
  assert.match(CLIENT, /askUninstall/);
  assert.match(CLIENT, /dry: true/);
  assert.match(CLIENT, /连改过的文件一起删/);
  // 动作后回新状态，前端不自己猜。
  assert.match(SRC, /const fresh = await hostStatus\(host, dir, pin\)/);
});

test("有冲突就算有事可做，不因残留 .new 判 latest", () => {
  // -f 会覆盖冲突文件，所以只要还有「被你改过」就确实有事做；残留的 .new
  // 只是历史痕迹，不能据此说已最新（否则点了也没人清它）。
  assert.match(SRC, /const buckets = out\.match\(/);
  assert.match(SRC, /if \(buckets\) \{/);
});





test("宿主状态与动作：global 不带 dir，project 必带且校验项目", () => {
  // 状态查询与动作都按 scope 拼参数，同一处判断。
  assert.match(SRC, /spec\.scope === "project" \? \["--scope", "project", "--dir", dir\] : \["--scope", "global"\]/);
  // codex 缺 dir 或目录不是项目都 400，不落到宿主 cwd 上乱装。
  assert.match(SRC, /\{ error: `\$\{host\} 需要 dir 参数` \}/);
  assert.match(SRC, /不是 SpecRune 项目/);
  // 状态读不出/安装器缺失一律算未装：面板显示「未装」比显示错误有用。
  assert.match(SRC, /catch \(e\) \{\s*\n\s*return \{ host, installed: false, error:/);
  // dsh 不可管理：动作路由直接拒。
  assert.match(SRC, /不支持面板管理/);
});


test("宿主区 UI：卡片形态，codex 入口在向导，卸载先确认", () => {
  // 宿主区是一张可折叠卡（与项目卡同构），里面每宿主一张小卡。
  // 外层必须包在 .sp-cards 里：磨砂变量 --sp-frost-* 只在那上面赋值，
  // 掉一层就全塌成透明（11-08 截图实录：卡片样式整个没出来）。
  assert.match(CLIENT, /className: "sp-cards", style: \{ marginTop: 10 \}/);
  assert.match(CLIENT, /setHostsOpen\(\(v\) => !v\)/);
  assert.match(CLIENT, /className: "sp-hostgrid"/);
  // 小卡复用 .sp-card 本体，不自造一套底与描边。
  assert.match(CLIENT, /className: "sp-card sp-hostcard"/);
  // 只列可管理的。
  assert.match(CLIENT, /const rows = hosts\.filter\(\(x\) => x\.manageable && !x\.dir\)/);
  // codex 入口在添加项目向导（11-09 裁决，取代项目卡图标）：项目卡上
  // 不得再有 codex 图标按钮。
  assert.doesNotMatch(CLIENT, /askUninstall\("codex", p\.dir\)/);
  assert.doesNotMatch(CLIENT, /actOnHost\("codex", "install", \{ dir: p\.dir \}\)/);
  assert.match(CLIENT, /const hostStep = \(key, label\) =>/);
  assert.match(CLIENT, /api\.host\(key, "install", \{ dir: d, pscope: true \}\)/);
  // 卸载必须先拿 dry-run 计划再弹确认，确认框里才有执行。
  const ask = CLIENT.indexOf("const askUninstall");
  const confirm = CLIENT.indexOf('actOnHost(t.host, "uninstall"');
  assert.ok(ask >= 0 && confirm > ask, "卸载必须先出计划再确认");
  assert.match(CLIENT, /api\.host\(host, "uninstall", \{ dir, dry: true \}\)/);
});

test("宿主安装器经 npx 取用，不再落 npm 全局", () => {
  // 安装器只在装/升/卸时用得到：按本机 CLI 版本经 npx 现取现用，与 specrune
  // upgrade 同一条命令，npm 全局只留 specrune。
  assert.match(SRC, /process\.platform === "win32" \? "npx\.cmd" : "npx"/);
  // 旗标在包名之前；包名钉精确版本，不会被当前项目的本地依赖截胡。
  assert.match(SRC, /\["--yes", `\$\{HOST_PKG\[host\]\}@\$\{version\}`, \.\.\.args\]/);
  // 包名由后端表给（dsh → -host），前端一个字符都不拼。
  assert.match(SRC, /const HOST_PKG = \{/);
  assert.doesNotMatch(SRC, /dsh: "specrune-dsh-host"/);
  assert.doesNotMatch(CLIENT, /`npm i -g \$\{/);
  // 全局安装器包的两步（npm i -g / npm rm -g）随之退场，源码里不得再解析 npm。
  assert.doesNotMatch(SRC, /"npm\.cmd"|"npm"\)/);
  assert.doesNotMatch(SRC, /"-g"/);
  // 命令仍回给前端：失败时看得出卡在哪一步。
  assert.match(SRC, /steps\.push\(/);
});

test("宿主状态不再有 missing：取不到安装器一律进 error", () => {
  // 安装器不常驻，「PATH 上没有安装器」不再是独立状态；前端只认 installed / error。
  assert.doesNotMatch(SRC, /missing: true/);
  assert.doesNotMatch(SRC, /install: `npm i -g/);
  assert.doesNotMatch(CLIENT, /row\.missing|含装安装器|row\.install(?!ed)/);
  // 超时：status 60 s，装/卸 300 s——npx 要先取包再跑命令，比本地命令慢。
  assert.match(SRC, /const STATUS_TIMEOUT_MS = 60_000;/);
  assert.match(SRC, /const INSTALLER_TIMEOUT_MS = 300_000;/);
  // 没有 specrune CLI 时版本无从钉起：提示先装 CLI，不去取安装器。
  assert.match(SRC, /npx specrune init/);
});

test("宿主动作进行中按钮置灰并显示「安装中 / 卸载中」", () => {
  // 置灰是为了挡住连点：两条 npx 并发跑同一个宿主会互相踩。
  assert.match(CLIENT, /const \[hostBusy, setHostBusy\] = useState\(null\)/);
  // 两处宿主按钮（卸载 / 安装）都必须带 disabled，且绑的是 busy。
  const acts = [...CLIENT.matchAll(/h\(Button, \{[\s\S]{0,200}?onClick: \(\) => (?:askUninstall|actOnHost)\(row\.host[\s\S]{0,40}?\)/g)].map((m) => m[0]);
  const hostActs = acts.filter((a) => /askUninstall\(row\.host\)|actOnHost\(row\.host/.test(a));
  assert.equal(hostActs.length, 2, `应当恰好两个宿主按钮，实际 ${hostActs.length}`);
  for (const a of hostActs) assert.match(a, /disabled: busy/);
  assert.match(CLIENT, /verb === "install" \? "安装中"/);
  assert.match(CLIENT, /verb === "uninstall" \? "卸载中"/);
  // 进行中不再隐藏按钮（旧实现 return null，格子会跳）。
  assert.doesNotMatch(CLIENT, /if \(!cx \|\| busy\) return null/);
});

test("弹层 footer 带 border-box，主按钮不被 100% + 内边距挤出", () => {
  // width:100% 不配 border-box 时，左右 28px 内边距会加到 100% 之外，
  // 靠右的「确认卸载」正好被裁掉（11-08 用户实测）。
  const rule = CLIENT.match(/\.sp-modalfoot\{[^}]*\}/);
  assert.ok(rule, "必须存在 .sp-modalfoot 规则");
  assert.match(rule[0], /box-sizing:border-box/);
  assert.match(rule[0], /justify-content:flex-end/);
});

test("宿主小卡内容居中、宽度自适应", () => {
  // auto-fit 而不是 auto-fill：后者在最后一行不满时会留出空洞。
  const grid = CLIENT.match(/\.sp-hostgrid\{[^}]*\}/)[0];
  assert.match(grid, /repeat\(auto-fit,minmax\(/);
  // 卡头和卡体都居中，按钮撑满卡宽；文字不能被固定宽度卡住。
  for (const sel of [".sp-hostcardtop", ".sp-hostbody"]) {
    const rule = CLIENT.match(new RegExp(`\\${sel.slice(0, 1)}${sel.slice(1)}\\{[^}]*\\}`))[0];
    assert.match(rule, /align-items:center/, `${sel} 必须居中`);
  }
  assert.match(CLIENT, /\.sp-hostbody button\{width:100%\}/);
  const card = CLIENT.match(/\.sp-hostcard\{[^}]*\}/)[0];
  assert.doesNotMatch(card, /(^|;)\s*height:/);
});

test("dry-run 的废弃清理与自动迁移也算「有活可干」", () => {
  // 版本相等时 CLI 不打方向文案，只列分桶。废弃清理（×）和自动迁移（+）
  // 是这时候唯一的信号，漏认就落 unknown——卡片显示「差异判定不可用」，
  // 明明有活却点不了（11-08 实录）。
  const m = SRC.match(/const buckets = out\.match\(([\s\S]*?)\);/);
  assert.ok(m, "分桶识别必须存在");
  assert.match(m[1], /废弃文件清理/);
  assert.match(m[1], /将自动迁移/);
  for (const k of ["新文件（将新增）", "模板已升级（将自动更新）", "被你改过（需要决定）"]) {
    assert.ok(m[1].includes(k), `丢了原有分桶：${k}`);
  }
});

test("UI 状态持久化走服务端，滚动按项目根分开", () => {
  // localStorage 在 DSH webview 里切会话不保证落盘（11-08 实录：切对话回来
  // 状态全丢），改存服务端中立目录的 state/ui-state.json。
  assert.match(SRC, /GET \/specrune\/ui-state/);
  assert.match(SRC, /POST \/specrune\/ui-state/);
  // 原子写：tmp + rename，读方永远看不到半截 JSON。
  assert.match(SRC, /writeFileSync\(tmp, JSON\.stringify\(next\)\)/);
  assert.match(SRC, /renameSync\(tmp, file\)/);
  assert.doesNotMatch(CLIENT, /localStorage\.setItem\(storeKey/);
  // 键按项目根分开，写是 fire-and-forget。
  assert.match(CLIENT, /const storeKey = \(scope, root\) => `specrune-ui:\$\{scope\}:\$\{root \|\| ""\}`/);
  assert.match(CLIENT, /api\.post\(`\/specrune\/ui-state\?key=/);
  // 取回后应用一次；滚动还原要等 uiState 到位（0 高度夹回顶会把存好的
  // 位置写成 0 毁掉）。
  // 水合闸必须是状态旗而不是 ref 标记：ref 的 consume-once 依赖 effect 声明
  // 顺序（hostsOpen 写 effect 声明在 apply 之前时，同拍先跑、闸还没加上，
  // 初始值就写出去了——11-08 日志实录）。状态旗的提交时序由 React 保证。
  assert.match(CLIENT, /const \[hydrated, setHydrated\] = useState\(false\)/);
  assert.match(CLIENT, /setHydrated\(true\);/);
  assert.match(CLIENT, /if \(!hydrated\) return;\n\s*writeUi\(storeKey\("collapsed"/);
  assert.match(CLIENT, /if \(!hydrated\) return;\n\s*writeUi\(storeKey\("hostsOpen"/);
  assert.doesNotMatch(CLIENT, /hydrating/);
  // 拉取必须禁缓存（服务端 no-store 头 + 客户端 no-store 双保险），
  // 否则重挂载水合到内存缓存的旧值。
  assert.match(CLIENT, /fetch\("\/specrune\/ui-state", \{ cache: "no-store" \}\)/);
  assert.match(SRC, /"cache-control": "no-store"/);
  assert.match(CLIENT, /if \(!el \|\| !uiState\) return;/);
  assert.match(CLIENT, /uiState\[storeKey\("scroll", root\)\]/);
  assert.match(CLIENT, /writeUi\(storeKey\("scroll", root\), el\.scrollTop\)/);
  assert.match(CLIENT, /\}, \[meta\.active, uiState\]\);/);
  // 还原要等内容长够：铺开中设 scrollTop 会被夹回 0，夹回的 scroll 事件
  // 再把 0 写回存档——恢复窗口（settling）内的滚动事件一律不写。
  assert.match(CLIENT, /if \(room >= saved \|\| \+\+tries > 90\)/);
  // 写盘只在离开面板（cleanup）发生：滚动事件来源无法区分（滚轮/钳位/
  // scrollIntoView 同貌），直接写盘必被伪事件污染（11-09 三轮实录）。滚动
  // 只更新内存里的最后有效位置，须同时满足 1.5s 内有真实输入 + 高度未收缩。
  assert.match(CLIENT, /let lastInput = 0;/);
  assert.match(CLIENT, /let lastH = el\.scrollHeight;/);
  assert.match(CLIENT, /const shrank = h < lastH;/);
  assert.match(CLIENT, /Date\.now\(\) - lastInput > 1500 \|\| shrank/);
  assert.match(CLIENT, /lastGood = el\.scrollTop;/);
  assert.doesNotMatch(CLIENT, /setTimeout\(\(\) => writeUi\(storeKey\("scroll", root\), el\.scrollTop\), 300\)/);
  // cleanup 写最后有效位置，不写当前（可能已被钳到顶）。
  assert.match(CLIENT, /writeUi\(storeKey\("scroll", root\), lastGood\);/);
  assert.match(CLIENT, /let settling = typeof saved === "number" && saved > 0;/);

  // 续跑不清输出：分代迁移两段日志要连在一起。
  assert.match(CLIENT, /out: pass > 1 \? \(s\.out \|\| ""\) : ""/);
  // 升级进度轮询只带 runId，必须豁免 repo 守卫（11-08 实录：升级报缺 repo）。
  assert.match(SRC, /"GET \/specrune\/project\/update-status"/);
});

test("升级自动续跑分代迁移，上限三轮", () => {
  // 技能迁移分代一次 update 只走一代；一轮跑完真检仍有活就自动续跑，
  // 用户只点一次确认（11-09 用户裁决：引导继续，不要逼人再找徽标按钮）。
  assert.match(CLIENT, /const confirmUpdate = \(dir, pass = 1\) =>/);
  assert.match(CLIENT, /if \(d\.exitCode === 0 && pass < 3\)/);
  assert.match(CLIENT, /chk\.status === "upgradable" \|\| chk\.status === "downgrade"/);
  assert.match(CLIENT, /confirmUpdate\(dir, pass \+ 1\)/);
  // 续跑前清旧秒表，别让两个 interval 并行。
  assert.match(CLIENT, /clearInterval\(secTimer\); \/\/ 旧秒表让位给新一轮的/);
  // 续跑说明要进输出区，用户看得见发生了什么。
  assert.match(CLIENT, /自动继续第 \$\{pass \+ 1\} 轮/);
});

test("进面板预热只取数不展开，收起状态不被抹掉", () => {
  // 11-09 日志实录：预热对每个项目 expandProject，水合回来的收起集合在
  // 30ms 内被清空并写回存档——「记不住」的真凶。预热改用 ensureWtLoaded，
  // 收起状态只由持久化水合与用户点击决定。
  assert.match(CLIENT, /const ensureWtLoaded = useCallback\(\(dir\) =>/);
  const warm = CLIENT.slice(CLIENT.indexOf("// 只预热数据，不 expand"));
  assert.ok(warm.slice(0, 300).includes("ensureWtLoaded(p.dir)"), "预热用取数而不是展开");
  const eff = CLIENT.slice(0, CLIENT.indexOf("}, [meta, ensureWtLoaded]);"));
  assert.ok(!eff.slice(eff.lastIndexOf("useEffect(() => {")).includes("expandProject(p.dir"), "预热不得调 expandProject");
});

test("升级收尾收拢项目技能副本，只在零风险形态动真格", () => {
  // 0.6 代项目装的技能副本与全局重复，update 有意不搬；面板在升级收尾
  // 自动收拢，但必须 dry-run 验过「目标已一致」（全局是超集，删项目副本
  // 零损失）才执行——项目模式用户（全局缺东西）只提示不搬。
  const updateBody = SRC.slice(SRC.indexOf('if (route === "POST /specrune/project/update")'),
    SRC.indexOf('if (route === "GET /specrune/project/update-status")'));
  assert.match(updateBody, /const dedupeSkills = async \(repo\) =>/);
  assert.match(updateBody, /"skills", "migrate", "--scope", "global", "--dry-run"/);
  assert.match(updateBody, /if \(!\/目标已一致\/\.test\(dr\.out\)\)/);
  assert.match(updateBody, /从源删除:\\s\*\(\\d\+\)/);
  assert.match(updateBody, /"skills", "migrate", "--scope", "global"\], 120_000, logFile/);
  assert.match(updateBody, /if \(r\.exitCode === 0\) worst = \(await dedupeSkills\(g\.repo\)\) \|\| 0;/);
});

test("向导平台区：四平台项目级真装，全局互斥由后端闸", () => {
  // 上游 init 无平台旗标，但 pi/opencode/claude 支持项目模式——向导勾选
  // 即项目级装配；全局已装会被后端拒（两处并存重复加载）。
  const plats = CLIENT.slice(CLIENT.indexOf("const PLATFORMS = ["));
  const body = plats.slice(0, plats.indexOf("];"));
  for (const k of ["pi", "opencode", "claude", "codex"]) assert.match(body, new RegExp(`"${k}"`));
  assert.match(body, /fixed: true/);
  assert.match(CLIENT, /pscope: true/);
  // 后端互斥闸：项目级安装前查全局态，已装全局拒绝并给出路。
  assert.match(SRC, /项目级会重复加载；要项目级请先在「宿主适配」区卸载全局/);
  // init 后自动对齐版本戳（ScaffoldVersion=0.1.0 是上游有意的初值）。
  assert.match(SRC, /\["update", "-y", "-f", "--allow-downgrade"\], 120_000/);
  assert.match(SRC, /body\.versionAligned = u\.exitCode === 0/);
});

test("向导可见 init 内嵌版本对齐的失败", () => {
  // versionAligned=false 前端必须显示一句话：徽标要等列表刷新才出现，
  // 用户不该靠猜（复审发现，specrune-check 建议）。
  assert.match(CLIENT, /versionAligned === false/);
  assert.match(CLIENT, /版本对齐未完成/);
});

test("审查维度（review.md）两端同构：宿主 DOC_FILES 与前端 DOC_ORDER/DOC_LABEL 都含 review", () => {
  // 10-22 补第六维「审查」：宿主按 DOC_FILES 逐个读，前端标签按 DOC_ORDER
  // 出现、按 DOC_LABEL 起名。任一处被回退都会让两端详情的审查维度静默消失，
  // 运行期不报错，只能靠源码级断言钉住。顺序须一致（review 排 research 之后）。
  const hostFiles = SRC.slice(SRC.indexOf("const DOC_FILES = ["), SRC.indexOf("];", SRC.indexOf("const DOC_FILES = [")));
  assert.match(hostFiles, /\["review", "review\.md"\]/, "宿主 DOC_FILES 必须含 review.md");
  assert.ok(hostFiles.indexOf('"research"') < hostFiles.indexOf('"review"'), "review 必须排在 research 之后");

  const order = CLIENT.match(/const DOC_ORDER = \[([^\]]*)\]/);
  assert.ok(order, "必须存在 DOC_ORDER");
  assert.match(order[1], /"review"/, "DOC_ORDER 必须含 review");
  assert.ok(order[1].indexOf('"research"') < order[1].indexOf('"review"'), "review 必须排在 research 之后");

  const label = CLIENT.match(/const DOC_LABEL = \{([^}]*)\}/);
  assert.ok(label, "必须存在 DOC_LABEL");
  assert.match(label[1], /review:\s*"审查"/, "DOC_LABEL.review 必须是「审查」");
});

test("记录维度：会话记录读取面与会话清单分派", () => {
  // 「记录」从 record.md 单文档扩展为多来源清单（11-23）：宿主 readSessionRecords
  // 按 frontmatter task 匹配；路由必须把 sessionRecords 带出去；前端记录标签
  // 在 docs.record 之外还要认 sessionRecords。
  assert.match(SRC, /export const readSessionRecords = \(repo, taskRef\) =>/);
  const taskRoute = SRC.slice(SRC.indexOf('if (route === "GET /specrune/task")'),
    SRC.indexOf('if (route === "GET /specrune/spec")'));
  assert.match(taskRoute, /sessionRecords: readSessionRecords\(repo, r\.data\.dir \|\| basename\(dir\)\)/);
  assert.match(CLIENT, /k === "record" && sessionRecords\.length > 0/);

  // 渲染链三处都是「删掉不报错、只让记录页空白或丢历史内容」的静默回退点，逐段钉住：
  // 清单必须来自 sessionRecords；recordBody 必须定义；body 三元必须真的分派到它；
  // record.md 必须作为历史兼容项进入 recordItems（F1 复审证据）。
  assert.match(CLIENT, /const recordItems = sessionRecords\.slice\(\);/);
  // F3：宿主已按文件名倒序，前端不得再按 at（mtime）重排；record.md 兼容项固定末尾。
  assert.doesNotMatch(CLIENT, /recordItems\.sort\(/);
  assert.ok(CLIENT.indexOf("if (docs.record)") > CLIENT.indexOf("const recordItems = sessionRecords.slice();"),
    "record.md 兼容项必须附在 sessionRecords 副本之后");
  assert.match(CLIENT, /const recordBody = activeTab === "record"/);
  assert.match(CLIENT, /activeTab === "record" \? recordBody/);
  assert.match(CLIENT, /if \(docs\.record\) \{\s*recordItems\.push\(\{[\s\S]*?name: "record\.md"/);

  // 11-23 排版修复：展开区必须渲染去 frontmatter 的 body（兼容项无 body 时回落 content），
  // 并在正文上方用既有 sp-note 小字展示 meta 行（title/status/created/branch，缺省跳过）。
  assert.match(CLIENT, /h\(MarkdownText, \{ text: f\.body \|\| f\.content, labels: MD_LABELS \}\)/);
  assert.match(CLIENT, /f\.meta && \(f\.meta\.title \|\| f\.meta\.status \|\| f\.meta\.created \|\| f\.meta\.branch\)/);
  assert.match(CLIENT, /\[f\.meta\.title, f\.meta\.status, f\.meta\.created, f\.meta\.branch\]\.filter\(Boolean\)\.join\(" · "\)/);
});

// ── 任务列表时间（task-time-pure）──────────────────────────────────────
// 11-25：任务列表时间从文件系统 birthtime/mtime 改为 task.json 业务日期。
// client.js 是浏览器 bundle，无法 ESM import；沿用 wizard-chain 的 region
// 提取方式，直接求值生产代码里的纯函数，删掉实现或用例都会红。
function extractTaskTimeBlock() {
  const begin = CLIENT.indexOf("// #region task-time-pure");
  const end = CLIENT.indexOf("// #endregion task-time-pure");
  assert.ok(begin !== -1 && end !== -1, "client.js 缺少 task-time-pure 标记区间");
  const body = CLIENT.slice(begin, end);
  // eslint-disable-next-line no-new-func
  const factory = new Function(`${body}\nreturn { taskTimeDay, taskTimeDate, taskTimeLabel, taskTimeTip, taskTimeValue, compareTaskTime };`);
  return factory();
}

const taskTime = extractTaskTimeBlock();

test("task-time：活跃取 createdAt，归档取 completedAt（缺失回退 createdAt）", () => {
  const active = { dir: "11-20-a", createdAt: "2026-11-20" };
  assert.equal(taskTime.taskTimeDate(active, false), "2026-11-20");
  assert.equal(taskTime.taskTimeDate({ ...active, completedAt: "2026-11-22" }, false), "2026-11-20");
  assert.equal(taskTime.taskTimeDate({ ...active, completedAt: "2026-11-22" }, true), "2026-11-22");
  assert.equal(taskTime.taskTimeDate(active, true), "2026-11-20");
});

test("task-time：活跃行只标创建，归档行同时标创建与完成", () => {
  const active = { dir: "11-20-a", createdAt: "2026-11-20" };
  assert.equal(taskTime.taskTimeLabel(active, false), "创建 2026-11-20");
  assert.equal(taskTime.taskTimeLabel({ ...active, completedAt: "2026-11-22" }, true), "创建 2026-11-20 · 完成 2026-11-22");
  assert.equal(taskTime.taskTimeLabel({ dir: "11-20-a", createdAt: "2026-11-20" }, true), "创建 2026-11-20 · 完成 —");
});

test("task-time：tooltip 只讲创建/完成语义，缺完成日期如实说明", () => {
  const active = { dir: "11-20-a", createdAt: "2026-11-20" };
  assert.equal(taskTime.taskTimeTip(active, false), "创建于 2026-11-20");
  assert.equal(taskTime.taskTimeTip({ ...active, completedAt: "2026-11-22" }, true), "创建于 2026-11-20；完成于 2026-11-22");
  assert.equal(taskTime.taskTimeTip(active, true), "创建于 2026-11-20；完成日期缺失");
  assert.equal(taskTime.taskTimeTip({ dir: "x" }, false), "创建日期缺失");
});

test("task-time：非法日期按缺失处理，不伪造成 1970 或溢出日期", () => {
  assert.equal(taskTime.taskTimeDate({ dir: "x", createdAt: "not-a-date" }, false), "");
  assert.ok(Number.isNaN(taskTime.taskTimeValue({ dir: "x", createdAt: "not-a-date" }, false)));
  assert.ok(Number.isNaN(taskTime.taskTimeValue({ dir: "x", createdAt: "2026-13-40" }, false)));
  assert.equal(taskTime.taskTimeLabel({ dir: "x", createdAt: "2026-13-40" }, false), "创建 —");
});

test("task-time：从晚到早/从早到晚按业务日期翻转，同日期按目录名稳定不翻转", () => {
  const older = { dir: "11-01-a", createdAt: "2026-11-01" };
  const newer = { dir: "11-20-b", createdAt: "2026-11-20" };
  const sameA = { dir: "11-20-a", createdAt: "2026-11-20" };
  const sameB = { dir: "11-20-b", createdAt: "2026-11-20" };
  // 倒序：新的在前（比较函数返回负表示 a 在 b 前）。
  assert.ok(taskTime.compareTaskTime(newer, older, false, -1) < 0);
  assert.ok(taskTime.compareTaskTime(older, newer, false, 1) < 0);
  assert.ok(taskTime.compareTaskTime(sameA, sameB, false, -1) < 0);
  assert.ok(taskTime.compareTaskTime(sameA, sameB, false, 1) < 0);
});

test("task-time：无时间任务无论升降序恒排最后", () => {
  const older = { dir: "11-01-a", createdAt: "2026-11-01" };
  const noTime = { dir: "99-none" };
  assert.ok(taskTime.compareTaskTime(noTime, older, false, -1) > 0);
  assert.ok(taskTime.compareTaskTime(noTime, older, false, 1) > 0);
  assert.ok(taskTime.compareTaskTime(older, noTime, false, -1) < 0);
  assert.ok(taskTime.compareTaskTime(older, noTime, false, 1) < 0);
});

test("task-time：归档 completedAt 非法时回退 createdAt，不当作无时间排最后", () => {
  const broken = { dir: "11-20-a", createdAt: "2026-11-20", completedAt: "not-a-date" };
  const createdOnly = { dir: "11-20-a", createdAt: "2026-11-20" };
  assert.equal(taskTime.taskTimeDate(broken, true), "2026-11-20");
  assert.equal(taskTime.taskTimeValue(broken, true), taskTime.taskTimeValue(createdOnly, false));
  assert.equal(taskTime.taskTimeLabel(broken, true), "创建 2026-11-20 · 完成 —");
});

test("task-time：即使对象带 born / at，也只取 createdAt / completedAt", () => {
  const withFsTimes = {
    dir: "11-20-a", createdAt: "2026-11-20", completedAt: "2026-11-22",
    born: "2026-10-18 03:37:43", at: "2026-11-23 20:23:24",
  };
  assert.equal(taskTime.taskTimeDate(withFsTimes, false), "2026-11-20");
  assert.equal(taskTime.taskTimeDate(withFsTimes, true), "2026-11-22");
  assert.equal(taskTime.taskTimeLabel(withFsTimes, false), "创建 2026-11-20");
  assert.equal(taskTime.taskTimeLabel(withFsTimes, true), "创建 2026-11-20 · 完成 2026-11-22");
});

test("task-time：带时间后缀的 createdAt 与纯日期按同一天排序", () => {
  // 10-19 的「时间乱」是精确时间与日期兜底混排时字典序错位；新逻辑只取
  // 日期前缀，混合精度必须落到同一个毫秒值，排序才稳定。
  const dateOnly = { dir: "11-20-a", createdAt: "2026-11-20" };
  const withTime = { dir: "11-20-b", createdAt: "2026-11-20 23:59:59" };
  assert.equal(taskTime.taskTimeDay(withTime.createdAt), "2026-11-20");
  assert.equal(taskTime.taskTimeValue(dateOnly, false), taskTime.taskTimeValue(withTime, false));
});

test("task-time：源码不再让任务行时间消费 born / at", () => {
  const region = CLIENT.slice(CLIENT.indexOf("// #region task-time-pure"), CLIENT.indexOf("// #endregion task-time-pure"));
  assert.doesNotMatch(region, /\.born\b|\.at\b/);
  assert.doesNotMatch(CLIENT, /stampOf\(/);
  assert.doesNotMatch(CLIENT, /timeOf\(/);
  assert.doesNotMatch(CLIENT, /归档\/最后写入/);
  assert.doesNotMatch(CLIENT, /建立 \$\{stamp\}/);
});
