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
    "GET /specrune/project/update-status",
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
  // CompareVersions 遇 - 截断（updater.go:922），v0.9.1-42-gabc 与 v0.9.1-50-gdef
  // 比较相等：CLI 两句方向文案都不打，只有分桶清单（11-07 审查）。三个已知
  // 文案全匹配不上就落 unknown，入口静默消失——本仓自己就是这种构建形态。
  const bucketIdx = SRC.indexOf("新文件（将新增）|模板已升级（将自动更新）|被你改过（需要决定）");
  assert.ok(bucketIdx >= 0, "分桶标题必须参与判定");
  assert.match(SRC, /if \(buckets\) \{\s*\n\s*return reply\(res, 200, \{\s*\n\s*status: "upgradable",\s*\n\s*summary: "有文件差异",/);
  // 分桶判定必须排在 unknown 兜底之前，且 latest 仍优先（「已经是最新的」）。
  assert.ok(SRC.indexOf('if (out.includes("已经是最新的"))') < bucketIdx);
  assert.ok(bucketIdx < SRC.indexOf('status: "unknown", error: "无法解析 dry-run 输出"'));
  // 徽标显示完整版本串：截到第一个 - 会把同 tag 不同 commit 的差异抹平。
  assert.doesNotMatch(CLIENT, /p\.version\.replace\(\/\^v\?\/, "v"\)\.split\("-"\)\[0\]/);
  assert.match(CLIENT, /const vshort = p\.version \? p\.version\.replace\(\/\^v\?\/, "v"\) : null;/);
});

test("开发构建的版本戳被钉住时不假装可收敛", () => {
  // devBuild 下 CLI 跳过降级判定（lifecycle.go:228）且不推进版本戳（368/471），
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
  // stampOnly 走 CLI 的提前返回（lifecycle.go:356），还没到 CreateBackup（397），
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
  // dsh 必须在判未知平台之前就被剔掉。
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
  // Windows 的安装器是 .cmd shim，必须显式带后缀（见 cmd 变量的注释）。
  assert.match(SRC, /process\.platform === "win32" \? `specrune-\$\{host\}\.cmd` : `specrune-\$\{host\}`/);
  assert.match(SRC, /resolveExecutable\(cmd\)/);
  assert.match(SRC, /\["install", "--scope", "project", "--dir", dir\],\s*\n\s*120_000/);
  assert.match(SRC, /npm i -g specrune-\$\{host\}/);
  assert.match(CLIENT, /setPlatforms/);
  assert.match(CLIENT, /p\.fixed \|\| platforms\.includes\(p\.key\)/);
  // 装配结果逐行展示（✓/✗），单项失败不中断链。
  assert.match(CLIENT, /Array\.isArray\(r\.hosts\)/);
  // init 结果展示人话摘要（created/skipped/initTask），不把 JSON 原文尾巴
  // 塞给用户（11-05 实录：日志出现 "Updated": null 碎片）。
  assert.match(CLIENT, /Array\.isArray\(r\.created\)/);
  assert.match(SRC, /body\.initTask = typeof j\.InitTask/);
  // inspect 的已装检测（PLATFORM_DIRS）对存量项目仍工作，不得顺手删。
  assert.match(SRC, /const PLATFORM_DIRS = \{/);
  // 旧客户端传 platforms=dsh 必须静默忽略：PROJECT_HOST_INSTALLERS 不含 dsh，
  // 改动前的客户端默认勾 dsh 且恒传该参数，宿主热更新而页面还是旧副本时
  // 初始化会直接 400。dsh 要在判未知平台之前就被剔掉。
  assert.match(SRC, /filter\(\(p\) => p && p !== "dsh"\)/);
  assert.ok(SRC.indexOf('p !== "dsh"') < SRC.indexOf('`未知平台：'));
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
  // 路由异步：立刻回 runId，不 await。
  assert.match(SRC, /return reply\(res, 200, \{ runId \}\)/);
  assert.match(SRC, /run\(g\.repo, \["update"[^\]]*\], 300_000, logFile\)\s*\n\s*\.then/);
  // 轮询接口回增量（offset）与结束态。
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
  // 路由异步：立刻回 runId，不 await。
  assert.match(SRC, /return reply\(res, 200, \{ runId \}\)/);
  assert.match(SRC, /run\(g\.repo, \["update"[^\]]*\], 300_000, logFile\)\s*\n\s*\.then/);
  // 轮询接口回增量（offset）与结束态。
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

test("升级一并重装已装宿主：update 成功后才跑，一律 --force", () => {
  // update 只管 .specrune/ 与技能，各宿主目录是安装器的地盘，它一个都不碰；
  // 不在这里补，旧副本就一直留着（doctor 只告警不删）。
  // 顺序：update 失败就不碰宿主，半升级比不升更难收拾。
  assert.match(SRC, /if \(r\.exitCode !== 0\) \{ e\.exitCode = r\.exitCode; return; \}/);
  assert.match(SRC, /e\.exitCode = await upgradeHosts\(g\.repo, logFile\);/);
  // 宿主动作一律 install ... --force：与 update -f 同语义，覆盖用户改动。
  assert.match(SRC, /\["install", \.\.\.UPGRADE_HOSTS\[host\]\.args\(repo\), "--force"\]/);
  // 单项失败不中断：失败只计数，循环继续；有失败整体非零。
  assert.match(SRC, /if \(r\.exitCode !== 0\) failed \+= 1;/);
  assert.match(SRC, /return failed \? 1 : 0;/);
});

test("宿主按各自能力传参：dsh 不带 --dir，其余传 project + --dir", () => {
  // dsh 只有 global 且 allowDir=false（传 --dir 直接 usagef）；codex 只有
  // project。按能力写死，不靠安装器纠正（纠正会多一条告警噪音）。
  assert.match(SRC, /dsh: \{ dirs: \["\.agents"\], probeScope: "global", args: \(\) => \["--scope", "global"\] \}/);
  for (const h of ["pi", "opencode", "claude", "codex"]) {
    const scope = h === "codex" ? "project" : "global";
    assert.match(SRC, new RegExp(`${h}: \\{ dirs: \\["\\.${h}"\\], probeScope: "${scope}", args: \\(dir\\) => \\["--scope", "project", "--dir", dir\\] \\}`));
  }
  // probeScope 按能力：codex 查 project（它没有 global），dsh 查 global。
  assert.match(SRC, /codex: \{ dirs: \["\.codex"\], probeScope: "project"/);
  assert.match(SRC, /dsh: \{ dirs: \["\.agents"\], probeScope: "global"/);
  // dsh 的 args 不接受 dir 参数，钉死「没带 --dir」。
  assert.doesNotMatch(SRC, /dsh: \{[^}]*"--dir"/);
});

test("宿主探测覆盖项目目录与全局两侧，无命中时行为不变", () => {
  // 全局装的宿主项目里没有目录，只看目录会整片漏掉——目录不在要再查
  // status --json 的 installed。探测失败按未装处理（宁缺勿错装）。
  assert.match(SRC, /spec\.dirs\.some\(\(d\) => existsSync\(join\(repo, d\)\)\)/);
  assert.match(SRC, /spec\.probeScope === "project"/);
  assert.match(SRC, /\["status", "--scope", "project", "--dir", repo, "--json"\]/);
  assert.match(SRC, /\["status", "--scope", "global", "--json"\]/);
  assert.match(SRC, /JSON\.parse\(st\.out\)\.installed/);
  // 一个都没探测到就只跑 update：直接返回 0，不写任何宿主行。
  assert.match(SRC, /if \(!installed\.length\) return 0;/);
  // 不补 init、不补项目状态判断：.specrune/ 由 init 一次性建立，与宿主无关，
  // 安装器自己也会拦未初始化目录。
  assert.doesNotMatch(SRC, /upgradeHosts[\s\S]{0,900}?\["init"/);
});

test("预览提前说明会重装哪些宿主", () => {
  // 用户确认前就该知道这一下会动哪些宿主的文件，不能点完才发现。
  // 数量来自真检响应（update-check 里探测），不另发请求。
  assert.match(SRC, /const hosts = await detectHosts\(g\.repo\)\.catch\(\(\) => \[\]\);/);
  assert.match(SRC, /const common = \{ detail: out, hosts,/);
  assert.match(CLIENT, /hosts: u\?\.hosts \|\| \[\]/);
  assert.match(CLIENT, /还会强制重装 \$\{updater\.hosts\.length\} 个已装宿主/);
  // 探测失败不算错：空数组即「只升核心」，预览不出现宿主句。
  assert.match(CLIENT, /updater\.hosts\?\.length \?/);
});
