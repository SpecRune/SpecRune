// SpecRune 面板 —— 宿主半侧（Node）：同源 HTTP 路由 + ctx.subprocess 调 specrune CLI。
//
// 契约依据（E1/E2 实证，见任务 research/e1-probe-verification.md）：
//   - webServer / subprocess 都是 Cordis 服务：必须 ctx.inject 声明后访问，
//     否则静默 "cannot get ... without inject"。
//   - handler 是 Node http 风格 (req, res)；register 经 svc.effect 包裹以便卸载。
//   - readFrom(0) 返回 {text, nextOffset, lossy}，文本在 .text。
//
// 路由面（只读看板，无写路径）：
//   GET  /specrune/tasks?repo=        → specrune task list --json
//   GET  /specrune/task?repo=&ref=    → specrune task show <ref> --json
//   GET  /specrune/open?repo=&path=   → 在 Finder 打开目录（限 repo 内路径）
//   GET  /specrune/worktrees?repo=    → git worktree 列表（dirty/ahead/…装配）
//   GET  /specrune/refs?repo=         → 本地分支名列表
//   POST /specrune/worktrees          → 双形态创建（attach / -b 派生）
//   POST /specrune/worktrees/merge    → merge --no-ff 回主分支
//   POST /specrune/worktrees/delete   → remove + branch -d（全程不 force）
//
// repo 来源是显式 ?repo=，无默认值（prd Q1 开放：自动取会话 workspace 是下一轮）；
// 缺 repo 一律 400，由面板提示用户填写。

import { relative, isAbsolute, resolve, dirname, join, basename } from "node:path";

const SPAWN_TIMEOUT_MS = 15_000;

// CLI 定位顺序（与宿主桥 locate.js 同一契约）。双分发形态并存：壳注入的
// SPECRUNE_BIN_APP 只在 Harness 壳里存在，纯插件形态从 SPECRUNE_BIN 起。
// 中立目录档：安装器把插件依赖里的平台二进制复制到 <neutral>/bin，本包在
// <neutral>/panel/lib 下，向上两级就是 <neutral>/bin；profile 里是 symlink，
// 解析后的真实位置同样命中。npm 档（10-30 market-pkg-npm）：市场安装把
// specrune 平台包随插件拉进 profile node_modules（hoisted 平铺，与本包同级），
// fs 向上查找——映射表是 npm/cli/lib/launcher.js TARGETS 的镜像，locate.js
// 同款。PATH 会漂到用户自装的旧代 CLI（v0.8.0-1085 实录：徽标/注入器跨代）。
// 放模块顶层：warm 回调可能在 apply 体内的定义点之前执行，const 不 hoist（TDZ）。
const NPM_PLATFORM_PACKAGES = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};
// 中立目录自带的二进制：<neutral>/bin/specrune[.exe]。本文件在
// <neutral>/panel/lib 下，向上两级即 <neutral>；profile 里的 symlink 解析后
// 同样指向这里。市场实装（真实复制到 profile node_modules）时这条自然落空。
const locateViaBundledBinary = () => {
  const bin = join(
    dirname(fileURLToPath(import.meta.url)),
    "..",
    "..",
    "bin",
    process.platform === "win32" ? "specrune.exe" : "specrune",
  );
  try {
    return existsSync(bin) ? bin : "";
  } catch {
    return "";
  }
};
const locateViaNpmPackage = () => {
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return "";
  // 不用 createRequire().resolve：DSH host 是 Electron main（asar 感知模块
  // 系统），对裸包名子路径 resolve 抛 "Invalid URL"（10-30 探针实录）。
  // 改纯 fs 向上查找 node_modules/<pkg>/bin——npm/pnpm hoisted 布局的
  // 标准查找，Node/Electron 通吃。本文件在 <profile>/node_modules/
  // specrune-panel/lib/ 下，向上两级即 profile 的 node_modules。
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  for (let dir = dirname(fileURLToPath(import.meta.url)); ; dir = dirname(dir)) {
    const bin = join(dir, "node_modules", pkg, "bin", binName);
    if (existsSync(bin)) return bin;
    const parent = dirname(dir);
    if (parent === dir) return ""; // 走到文件系统根仍未命中（非实装形态）
  }
};
const specruneExe = () => {
  const fromApp = process.env.SPECRUNE_BIN_APP?.trim();
  if (fromApp) return fromApp;
  const fromEnv = process.env.SPECRUNE_BIN?.trim();
  if (fromEnv) return fromEnv;
  const viaBundled = locateViaBundledBinary();
  if (viaBundled) return viaBundled;
  const viaNpm = locateViaNpmPackage();
  if (viaNpm) return viaNpm;
  const home = (process.env.DSH_HOME || "").trim();
  if (home) {
    const bin = join(home, "specrune", "bin", process.platform === "win32" ? "specrune.exe" : "specrune");
    try {
      if (existsSync(bin)) return bin;
    } catch { /* 探测失败落 PATH */ }
  }
  return "specrune";
};

// 平台目录名（旧契约时代 init 装的项目级平台文件）：服务 inspect 的已装
// 检测（存量项目与安装器新装的 .pi/.opencode/... 都算）。宿主适配新契约
// 走各平台安装器的项目级形态（见 init 路由），不由 init 旗标安装。
const PLATFORM_DIRS = {
  pi: ".pi",
  opencode: ".opencode",
  claude: ".claude",
  codex: ".codex",
  // --dsh 落的是 .specrune/ 与 .agents/skills/（DSH 从 .agents 读技能），
  dsh: ".agents",
};

// 可在项目级装配的宿主安装器（init 路由按勾选拉起）：四平台安装器都支持
// `--scope project --dir <根>`（codex 只有项目级形态）。DSH 不在其中——
// 它的适配是机器级中立目录，与项目无关。
const PROJECT_HOST_INSTALLERS = {
  pi: true,
  opencode: true,
  claude: true,
  codex: true,
};

// 分支命名规范（10-20 用户裁决）：派生新分支必须是 `<type>/<slug>`。
// 为什么管在这里而不是只在前端：前端归一只是引导，直接调 HTTP 能绕过；
// 闸门必须落在真正执行 `worktree add -b` 的这个 handler 里。
// attach 形态（分支已存在）不校验——那个名字不是本次操作创造的，
// 挂 master 或历史遗留分支是合法用法（Q4 裁决）。
const BRANCH_TYPES = ["feature", "bugfix", "hotfix", "chore", "refactor", "docs", "test"];
// slug 规则（用户给的字符规范）：全小写字母/数字/连字符，不出现连续
// 连字符、不以连字符结尾。长度上限 50 按「类型/slug」整体算——用户
// 看到的、复制走的就是整体。
const BRANCH_SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const BRANCH_MAX_LEN = 50;

/**
 * 校验派生分支名是否合规范。
 * @param {string} branch - 完整分支名（含类型前缀）。
 * @returns {string} 错误文案；合规时返回空串。
 */
const validateNewBranch = (branch) => {
  if (branch.length > BRANCH_MAX_LEN) {
    return `分支名过长（${branch.length} > ${BRANCH_MAX_LEN} 字符）`;
  }
  const slash = branch.indexOf("/");
  if (slash <= 0) {
    return `分支名须为 <类型>/<名称>，类型取 ${BRANCH_TYPES.join(" / ")}；例如 feature/add-user-profile`;
  }
  const type = branch.slice(0, slash);
  const slug = branch.slice(slash + 1);
  if (!BRANCH_TYPES.includes(type)) {
    return `未知类型「${type}」，可用：${BRANCH_TYPES.join(" / ")}`;
  }
  if (!BRANCH_SLUG_RE.test(slug)) {
    return "名称只能用全小写字母、数字与连字符，且不能以连字符开头或结尾、不能出现连续连字符";
  }
  return "";
};

// 任务产物与上下文清单（旧壳 data.rs task_detail 同契约）：docs 固定四
// 文档、1MiB 字节生切；context = implement/check 两个 jsonl 的条目。
const MAX_DOC_BYTES = 1 << 20;
// 任务产物五维（10-19 增「调研」）：research.md 是调研结论的落点，与四件套
// 同权限同截断口径；缺文件时 files[key]=false，前端据此决定要不要给入口。
const DOC_FILES = [
  ["prd", "prd.md"],
  ["design", "design.md"],
  ["implement", "implement.md"],
  ["record", "record.md"],
  ["research", "research.md"],
];
// jsonl 逐行解析：坏行跳过（与旧壳一致）；_example 行是模板占位，
// 保留为 example 标记行（面板显示为「示例」而不是当成真实条目）。
const readCtxRows = (file) => {
  let text;
  try { text = readFileSync(file, "utf8"); } catch { return []; }
  const rows = [];
  for (const line of text.split("\n")) {
    const s = line.trim();
    if (!s) continue;
    let obj;
    try { obj = JSON.parse(s); } catch { continue; }
    if (!obj || typeof obj !== "object") continue;
    if ("_example" in obj) { rows.push({ file: "", reason: "", example: true }); continue; }
    const f = String(obj.file || obj.path || "").trim();
    if (!f) continue;
    rows.push({ file: f, reason: String(obj.reason || obj.description || "").trim(), example: false });
  }
  return rows;
};
// 时间戳（10-19）：task.json 的 createdAt/completedAt 只有日期（YYYY-MM-DD），
// 面板要精确到时分秒，只能取文件系统时间。口径写死在这里，前端不再猜：
//   dirAt   = 任务目录 birthtime（不可用时退 mtime）→ 任务建立时刻
//   dirEnd  = 任务目录 mtime（最后被写过）→ 任务收尾/最近活动时刻
//   files.* = 对应文档文件的 mtime（不存在的文档省键）
// 全部转成本地时区的 ISO 秒级字符串，前端只做展示。
const isoOf = (d) => {
  const t = d instanceof Date ? d.getTime() : Number.NaN;
  if (!Number.isFinite(t)) return "";
  const off = d.getTimezoneOffset() * 60000;
  return new Date(t - off).toISOString().slice(0, 19).replace("T", " ");
};
const statTimes = (dir) => {
  let dirAt = "";
  let dirEnd = "";
  try {
    const st = statSync(dir);
    dirAt = isoOf(st.birthtime && st.birthtime.getTime() ? st.birthtime : st.mtime);
    dirEnd = isoOf(st.mtime);
  } catch { /* 目录不可读：留空，前端退日期 */ }
  const files = {};
  for (const [key, name] of DOC_FILES) {
    try { files[key] = isoOf(statSync(join(dir, name)).mtime); } catch { /* 缺失 */ }
  }
  return { dirAt, dirEnd, files };
};
// 调研目录清单（10-19）：research/ 下的 .md 文件，按 mtime 降序（新的在前），
// 每个 1 MiB 字节生切，与单文件文档同口径。缺目录返回空数组。
const readResearchFiles = (dir) => {
  const rd = join(dir, "research");
  let names;
  try { names = readdirSync(rd); } catch { return []; }
  const rows = [];
  for (const name of names) {
    if (!/\.md$/i.test(name)) continue;
    const abs = join(rd, name);
    let st;
    try { st = statSync(abs); } catch { continue; }
    if (!st.isFile()) continue;
    let raw;
    try { raw = readFileSync(abs); } catch { continue; }
    rows.push({
      name,
      at: isoOf(st.mtime),
      mtime: st.mtimeMs,
      bytes: raw.length,
      truncated: raw.length > MAX_DOC_BYTES,
      content: raw.subarray(0, MAX_DOC_BYTES).toString("utf8"),
    });
  }
  rows.sort((a, b) => b.mtime - a.mtime);
  return rows.map(({ mtime, ...rest }) => rest);
};
const readTaskDocs = (dir) => {
  const files = {};
  const docs = {};
  for (const [key] of DOC_FILES) files[key] = false;
  for (const [key, name] of DOC_FILES) {
    let raw;
    try { raw = readFileSync(join(dir, name)); } catch { continue; }
    files[key] = true;
    docs[key] = {
      content: raw.subarray(0, MAX_DOC_BYTES).toString("utf8"),
      bytes: raw.length,
      truncated: raw.length > MAX_DOC_BYTES,
    };
  }
  return { files, docs };
};

// 中立目录 = panel/lib 的上两级（plugin.js 与本包同住 <neutral>/）。
// active-repo 由注入插件每轮写（last-write-wins），是「面板自动跟随当前
// 工作项目」的信号源——见 plugin.js 的 recordActiveRepo。
import { appendFileSync, existsSync, mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
const NEUTRAL_DIR = resolve(join(dirname(fileURLToPath(import.meta.url)), "..", ".."));
// 会话 → 任务指针（10-19）：**直接用 SpecRune CLI 自己的会话文件**，
// 不另起一套。CLI 每轮把当前任务写进
//   <repo>/.specrune/.runtime/sessions/dsh_<sessionId>.json
// 内容形如 { current_task: ".specrune/tasks/10-19-xxx", platform: "dsh", ... }。
// 这是任务的权威指针（task start/finish 维护），比插件自己记一份可靠得多。
// 返回 { taskRef: <目录名> } 或 null。
const readSessionTask = (repo, sessionId) => {
  const id = String(sessionId || "").trim();
  if (!id || !repo) return null;
  const key = `dsh_${id.replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^[._-]+|[._-]+$/g, "")}`;
  let raw;
  try {
    raw = JSON.parse(readFileSync(join(repo, ".specrune", ".runtime", "sessions", key + ".json"), "utf8"));
  } catch {
    return null;
  }
  const cur = String((raw && raw.current_task) || "").trim();
  if (!cur) return null;
  // current_task 是相对仓库根的路径（.specrune/tasks/<dir>，归档则是
  // .specrune/tasks/archive/<月>/<dir>）——取最后一段即目录名。
  const dir = cur.replace(/\/+$/, "").split("/").pop();
  return dir ? { taskRef: dir, raw: cur } : null;
};
const readActiveRepo = () => {
  try {
    return readFileSync(join(NEUTRAL_DIR, "state", "active-repo"), "utf8").trim() || "";
  } catch {
    return "";
  }
};

// worktree 的 .git 是文件（`gitdir: <root>/.git/worktrees/<name>`），主仓
// 的 .git 是目录。返回该目录所属的主仓根——仅当主仓也在工作区列表里时
// 才算「某项目的分支工作树」（10-19 用户反馈：开对话把 bug-fix 注册成
// 工作区后，面板多出一个不该存在的项目）。
const worktreeRootOf = (dir, roots) => {
  try {
    const gi = join(dir, ".git");
    if (!statSync(gi).isFile()) return null;
    const m = readFileSync(gi, "utf8").match(/^gitdir:\s*(.+)$/m);
    if (!m) return null;
    // <root>/.git/worktrees/<name> → 上两级到 .git，再上一级到仓库根。
    const root = resolve(dir, m[1].trim(), "..", "..", "..");
    return roots.has(root) ? root : null;
  } catch {
    return null;
  }
};

export function apply(ctx) {
  // workspaceRegistry 是可选增强：组合里没有它时 inject 永不回调，projects
  // 退化为「仅活跃信号」。不能并进下面的 inject——缺服务会把路由注册整个挂死。
  let registry = null;
  // 项目级预热只跑一次（inject 回调可能重入；ref 防重入用）。
  let projectsWarmed = false;
  try {
    ctx.inject(["workspaceRegistry"], (wsSvc) => {
      registry = wsSvc?.workspaceRegistry ?? null;
      // 项目级真预热（10-22 cli-perf-quit-wait 二轮）：只预热 `version` 不够
      // ——Go 二进制按页加载，task list 的代码路径 + 任务目录遍历 + git 调用
      // 全没热到；实测「进面板立刻退 app」仍卡 10s（等在飞 CLI 收尾），
      // 等 10s 再退只要 2s。这里按项目清单各发一次真实的 task list，把面板
      // 最常走的 CLI 路径页进内存（worktree 列表走 git，不经 CLI）。
      // fire-and-forget。
      if (projectsWarmed || !registry?.list) return;
      projectsWarmed = true;
      ctx.inject(["subprocess"], (subSvc) => {
        const exe = specruneExe();
        const roots = new Set();
        for (const w of registry.list()) {
          try {
            const dir = resolve(w?.path || "");
            if (!dir || !existsSync(join(dir, ".specrune", "workflow.md"))) continue;
            roots.add(dir);
          } catch { /* 单项失败跳过 */ }
        }
        for (const dir of roots) {
          // worktree 归一到主仓根再预热（与 projects 路由同过滤口径）。
          const main = worktreeRootOf(dir, roots) || dir;
          for (const args of [["task", "list", "--json"]]) {
            try {
              subSvc.subprocess.spawn({
                argv: [exe, ...args],
                cwd: main,
                stdio: {
                  stdin: "ignore",
                  stdout: { maxBytes: 4 * 1024 * 1024 },
                  stderr: { maxBytes: 64 * 1024 },
                },
                graceMs: 10_000,
              });
            } catch { /* 预热失败静默 */ }
          }
        }
      });
    });
  } catch {
    /* 可选服务，捕获失败不影响路由面 */
  }
  ctx.inject(["webServer", "subprocess"], (svc) => {
    const subprocess = svc.subprocess;

    // 预热线程（10-22 cli-perf-quit-wait）：app 冷启动后第一次进面板，每个
    // /specrune/* 路由的 CLI 子进程都是冷页缓存（实测首跑 0.5-1.3s，warm
    // 仅 40ms）——宿主退出要等在飞请求收尾，用户看到「退 app 卡几秒」。
    // 插件装配时发一个最小命令把二进制与运行时页进内存，用户点开面板时
    // 全走 warm 路径。fire-and-forget：失败不影响路由面。
    try {
      subprocess.spawn({
        argv: [specruneExe(), "version"],
        cwd: process.cwd(),
        // stdio 形态照抄 runExe 的已知可用写法，避免运行时才炸的 API 猜测。
        stdio: {
          stdin: "ignore",
          stdout: { maxBytes: 4 * 1024 },
          stderr: { maxBytes: 4 * 1024 },
        },
        graceMs: 5_000,
      });
    } catch {
      /* 预热是纯优化，任何失败都静默 */
    }

    const reply = (res, code, payload) => {
      res.writeHead(code, { "content-type": "application/json; charset=utf-8" });
      res.end(JSON.stringify(payload));
    };

    // runExe 执行一次给定可执行文件，收集 stdout/stderr 文本。
    // timeoutMs 可选：长命令（update 写备份 + 多文件合并）需要超出默认查询
    // 预算，不传走 SPAWN_TIMEOUT_MS，现有调用点全部无感。
    const runExe = async (cwd, exe, args, timeoutMs = SPAWN_TIMEOUT_MS) => {
      const handle = subprocess.spawn({
        argv: [exe, ...args],
        cwd,
        stdio: {
          stdin: "ignore",
          stdout: { maxBytes: 4 * 1024 * 1024 },
          stderr: { maxBytes: 64 * 1024 },
        },
        graceMs: 10_000,
      });
      // 兜底超时：graceMs 只在终止时生效，done 本身可能永挂。
      const done = await Promise.race([
        handle.done,
        new Promise((_, reject) =>
          setTimeout(() => reject(new Error(`命令超时(${timeoutMs / 1000}s)`)), timeoutMs)),
      ]);
      return {
        exitCode: done.exitCode,
        out: handle.collected.stdout?.readFrom(0)?.text ?? "",
        err: handle.collected.stderr?.readFrom(0)?.text ?? "",
      };
    };

    // run 执行一次 specrune CLI。二进制定位用模块顶层的 specruneExe()
    // （五级顺序含 npm 平台包档，与宿主桥 plugin.js 同一契约，见顶层注释）。
    const run = async (cwd, args, timeoutMs) => {
      const exe = specruneExe();
      return runExe(cwd, exe, args, timeoutMs);
    };
    // runGit 执行一次 git。
    const runGit = async (cwd, ...args) => {
      const exe = await subprocess.resolveExecutable("git");
      return runExe(cwd, exe, args);
    };
    // runJson 跑 CLI 并把 stdout 解析为 JSON；非零退出或坏 JSON 都归一成错误对象。
    const runJson = async (repo, args) => {
      const r = await run(repo, args);
      if (r.exitCode !== 0) {
        return { ok: false, error: `specrune 退出码 ${r.exitCode}`, stderr: r.err.slice(0, 2000) };
      }
      try {
        return { ok: true, data: JSON.parse(r.out) };
      } catch {
        return { ok: false, error: "CLI 输出不是合法 JSON", stderr: r.out.slice(0, 500) };
      }
    };

    const repoOf = (url) => url.searchParams.get("repo") || "";

    // ── worktree 编排（10-18-panel-project-worktree）──
    // 契约对齐旧壳 worktrees.rs（语义原样搬，D2）：安全纪律三条——删除
    // 全程不 force、merge 拒 detached 基准、path 必须命中本仓 porcelain
    // 列表（防越仓删任意目录）。非 git 仓一律静默空集合（对齐旧壳 D4）。

    // porcelain 解析：块以空行分隔，字段行 worktree <path> /
    // branch refs/heads/<名> / detached / bare；bare 块跳过；首块即主检出。
    const parsePorcelain = (out) => {
      const rows = [];
      let cur = null;
      const flush = () => {
        if (cur && !cur.bare) rows.push(cur);
        cur = null;
      };
      for (const raw of out.split("\n")) {
        const line = raw.trim();
        if (!line) { flush(); continue; }
        if (line.startsWith("worktree ")) {
          flush();
          cur = { path: line.slice(9).trim(), branch: "", detached: false, bare: false };
        } else if (line.startsWith("branch ") && cur) {
          cur.branch = line.slice(7).trim().replace(/^refs\/heads\//, "");
        } else if (line === "detached" && cur) {
          cur.detached = true;
        } else if (line === "bare" && cur) {
          cur.bare = true;
        }
        // 未知字段行按 porcelain 契约向后兼容地忽略
      }
      flush();
      return rows;
    };
    const porcelainRows = async (repo) => {
      const r = await runGit(repo, "worktree", "list", "--porcelain");
      return r.exitCode === 0 ? parsePorcelain(r.out) : [];
    };

    // 列表装配（WorktreeRow 契约同旧壳）：dirty（status --porcelain 非空）、
    // ahead/behind（仅非主非 detached 行，rev-list left-right count）、
    // lastCommit（log -1，失败省键）。单项探测失败不拖垮整行（键缺省）。
    // 派生关系推导（10-19 用户需求「在 bug-fix 下开的分支显示关系」）：git
    // 分支无父子记录，用 merge-base --is-ancestor 判「X 派生自 M」——M 是
    // X 的祖先且 X 领先。只把 bare 分支挂到已挂载/主检出的父下（mounted×
    // bare 对数小，spawn 成本可控）；无命中照旧（前端收进「其他分支」）。
    // 挂靠标记的集中存储（.git/specrune-bases.json）：键=分支名，值=基准。
    // 两个翻过车的载体：git config（仓库共享键互覆）与 worktree 内文件
    // （untracked 弄脏 status → 删除被拒）。.git/ 内 git 永不跟踪，零污染。
    // 必须用 --git-common-dir 的绝对路径：--git-dir 在 worktree 里是相对
    // 路径（`.git`），按宿主进程 cwd 解析会落到 profile 目录（10-19 实测
    // ENOENT：读写全跑偏，bases 恒空）；common dir 同时让所有 worktree
    // 共享同一份记录。
    const baseStore = async (repo) => {
      const gd = (await runGit(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")).out.trim();
      return gd ? resolve(gd, "specrune-bases.json") : null;
    };
    const readBases = async (repo) => {
      const f = await baseStore(repo);
      if (!f || !existsSync(f)) return {};
      try { return JSON.parse(readFileSync(f, "utf8")); } catch { return {}; }
    };
    const writeBase = async (repo, branch, base) => {
      const f = await baseStore(repo);
      if (!f) return;
      const m = await readBases(repo);
      m[branch] = base;
      writeFileSync(f, JSON.stringify(m, null, 2) + "\n");
    };
    const removeBase = async (repo, branch) => {
      const f = await baseStore(repo);
      if (!f || !existsSync(f)) return;
      const m = await readBases(repo);
      if (!(branch in m)) return;
      delete m[branch];
      writeFileSync(f, JSON.stringify(m, null, 2) + "\n");
    };

    const deriveChildren = async (repo) => {
      const rows = await porcelainRows(repo);
      const refs = (await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)")).out
        .split("\n").map((l) => l.trim()).filter(Boolean);
      const mounted = rows.filter((w) => !w.detached && w.branch);
      const out = new Map(); // parent branch -> [child branches]
      // ① 权威：面板创建时写的 <worktree>/.specrune-base 标记文件——
      // 零提交分支也有确定父。（曾是 git config，共享键互覆事故后改文件。）
      const bases = await readBases(repo);
      for (const [child, base] of Object.entries(bases)) {
        if (base !== child && refs.includes(base) && refs.includes(child)) {
          if (!out.has(base)) out.set(base, []);
          out.get(base).push(child);
        }
      }
      // （拓扑兜底推导已删，10-19 两轮实录证伪：merge-base==tip 对「从 m
      // 分叉」与「m 已被合并进后代」形状相同，dsh-client/master 全被误挂。
      // 语义收敛为：面板创建的分支（有 .specrune-base 标记）显示挂靠，
      // 仓库里已有的分支不猜关系、收进「其他分支」。）
      return out;
    };

    const listWorktrees = async (repo) => {
      const rows = await porcelainRows(repo);
      const mainBranch = rows[0] && !rows[0].detached && rows[0].branch ? rows[0].branch : null;
      const childrenBy = await deriveChildren(repo);
      return Promise.all(rows.map(async (w, i) => {
        const row = { path: w.path, branch: w.branch, detached: w.detached, main: i === 0 };
        if (!w.detached && w.branch && childrenBy.has(w.branch)) {
          row.children = childrenBy.get(w.branch);
        }
        const st = await runGit(w.path, "status", "--porcelain");
        row.dirty = st.exitCode === 0 && st.out.trim() !== "";
        if (i > 0 && mainBranch && !w.detached && w.branch) {
          const rv = await runGit(repo, "rev-list", "--left-right", "--count", `${mainBranch}...${w.branch}`);
          if (rv.exitCode === 0) {
            const [l, r2] = rv.out.trim().split("\t");
            const behind = parseInt(l, 10), ahead = parseInt(r2, 10);
            if (Number.isFinite(ahead) && Number.isFinite(behind)) {
              row.ahead = ahead; row.behind = behind;
            }
          }
        }
        const lg = await runGit(w.path, "log", "-1", "--format=%h %s");
        if (lg.exitCode === 0 && lg.out.trim()) row.lastCommit = lg.out.trim().slice(0, 80);
        return row;
      }));
    };

    // git stderr 首行中文化映射（同旧壳 map_git_err：仅高频断言类，兜底原样）。
    const mapGitErr = (stderr) => {
      const lines = (stderr || "").split("\n").filter((l) => l.trim());
      // git 的进度输出（Preparing worktree…）也走 stderr——错误文案优先取
      // 真错误行，取不到再退首行（10-19 实录：attach 成功后的失败重试里
      // 首行是 Preparing，红字显示成"假错误"）。
      const first = lines.find((l) => /fatal|error/i.test(l)) || lines[0] || "git 命令失败";
      const low = first.toLowerCase();
      if (low.includes("modified or untracked") || low.includes("contains modified")) {
        return "worktree 有未提交改动，请先提交或暂存（不提供强制删除）";
      }
      if (low.includes("not fully merged")) return "分支有未合并提交（不提供强制删除）";
      if (low.includes("conflict") || low.includes("merge abort")) return "合并冲突";
      return first;
    };
    // 行命中查找：双侧 resolve 归一后比较（外部调用者拼路径的 /tmp 前缀差异）。
    const findRow = (rows, path) => {
      const want = resolve(path);
      return rows.find((w) => resolve(w.path) === want);
    };

    svc.effect(() => svc.webServer.register({
      // prefix 匹配规则（webserver 源码）：pathname === prefix 或 startsWith(prefix + "/")。
      // 必须注册不带尾斜杠的 "/specrune"，注册 "/specrune/" 会查 "/specrune//" 永不命中。
      kind: "prefix",
      path: "/specrune",
      handler: async (req, res) => {
        let url;
        try {
          url = new URL(req.url, "http://localhost");
        } catch {
          return reply(res, 400, { error: "坏 URL" });
        }
        const route = `${req.method} ${url.pathname}`;
        try {
          if (route === "GET /specrune/version") {
            // 版本面：CLI 构建戳 + 面板包版本。CLI 不可用时 cli 留 null，前端
            // 降级显示面板版本——标题徽标永远不空白（版本是「我在跑哪一版」的
            // 唯一线索，空着比显示旧值更糟）。
            let cli = null;
            try {
              const r = await run(process.cwd(), ["version"]);
              if (r.exitCode === 0) cli = (r.out || "").trim().split(/\r?\n/)[0] || null;
            } catch {
              /* 无 CLI 或超时：保留 null，面板版本仍可显示 */
            }
            let panel = null;
            try {
              panel = JSON.parse(readFileSync(fileURLToPath(new URL("../package.json", import.meta.url)), "utf8")).version || null;
            } catch {
              /* 打包形态缺 manifest：面板版本留空 */
            }
            // 第三套坐标系：项目版本戳（updater 用，与 CLI 的 git 代际不同源）。
            // cwd 是宿主进程的当前项目根；非 SpecRune 项目下读不到留 null。
            let project = null;
            try {
              project = (readFileSync(join(process.cwd(), ".specrune", ".version"), "utf8") || "").trim() || null;
            } catch {
              /* 非项目 cwd 或无版本戳：留 null */
            }
            // 代际对账（10-29 version-parity-gate）：stamp 是铺装 CLI 写的
            // 版本戳（中立目录清单外文件），cli 是当前 spawn 到的版本。两者
            // 不一致=资产与 CLI 跨代组合（半失效风险），徽标悬停显式告警。
            // stamp 缺失（dev 铺装/旧版装）时 parity 为 null——不算错，降级。
            let stamped = null;
            try {
              stamped = (readFileSync(fileURLToPath(new URL("../../.cli-version-stamp", import.meta.url)), "utf8") || "").trim() || null;
            } catch {
              /* 无 stamp：dev 铺装或旧版装配，降级不告警 */
            }
            const parity = stamped && cli ? (stamped === cli ? "ok" : "stale") : null;
            return reply(res, 200, { cli, panel, project, stamped, parity });
          }
          if (route === "GET /specrune/projects") {
            // 项目列表 = DSH 工作区注册表（与侧栏同一本账）+ 活跃信号。
            // hasSpecrune 让面板只列真正装了 SpecRune 的项目；version 顺手
            // 静态读 .specrune/.version（零 spawn），给卡头徽标用——注意它只是
            // updater 的标记戳，可能落后于文件真实内容（强同步场景），「可升级」
            // 的权威判定走 update-check 的 dry-run，别拿它做字符串比对。
            const rows = [];
            if (registry?.list) {
              for (const w of registry.list()) {
                try {
                  const dir = w?.path;
                  if (!dir) continue;
                  const abs = resolve(dir);
                  let version = null;
                  try {
                    version = (readFileSync(join(abs, ".specrune", ".version"), "utf8") || "").trim() || null;
                  } catch {
                    /* 无版本戳：非项目或老版本装的，留 null */
                  }
                  rows.push({
                    title: w?.title || basename(dir),
                    dir: abs,
                    hasSpecrune: existsSync(join(abs, ".specrune", "workflow.md")),
                    version,
                  });
                } catch {
                  /* 单个工作区投影失败不拖垮整张列表 */
                }
              }
            }
            // 分支工作树不是独立项目：它是列表里主仓的子分支（开对话会把
            // worktree 注册成工作区，直接照抄注册表会多出 bug-fix 之类的
            // 重复项）。活跃信号同理归一到主仓根。
            const roots = new Set(rows.map((p) => p.dir));
            const projects = rows.filter((p) => !worktreeRootOf(p.dir, roots));
            const activeRaw = readActiveRepo();
            const activeDir = activeRaw ? resolve(activeRaw) : "";
            const active = activeDir ? (worktreeRootOf(activeDir, roots) || activeDir) : "";
            return reply(res, 200, { projects, active: active || null });
          }
          // ── 版本升级（11-05-panel-project-version-upgrade）──
          // 守卫纪律与 project 系路由同源：repo 先判空再 resolve（防 resolve("")
          // 落宿主 cwd），且必须是真 SpecRune 项目（存在 workflow.md）——update
          // 会写盘，不能对任意目录执行。
          const resolveSpecRepo = (u) => {
            const rawRepo = (u.searchParams.get("repo") || "").trim();
            if (!rawRepo) return { error: "缺少 repo 参数" };
            const repo = resolve(rawRepo);
            if (!existsSync(join(repo, ".specrune", "workflow.md"))) {
              return { error: "不是 SpecRune 项目", repo };
            }
            return { repo };
          };
          if (route === "GET /specrune/project/update-check") {
            const g = resolveSpecRepo(url);
            if (g.error) return reply(res, 400, { error: g.error, repo: g.repo });
            // 真检：dry-run 比文件内容与当前 CLI 内嵌模板，不经过 .version
            // 标记（标记会滞后，见 projects 路由注释）。解析失败降级 unknown
            // 而非回退字符串比对——后者会复活幽灵提示（标记旧但内容已新时，
            // 常驻「可升级」且点了也洗不掉的假提示）。
            try {
              const r = await run(g.repo, ["update", "--dry-run", "-y"], 60_000);
              const out = r.out || "";
              // 降级路径（宿主 CLI 比项目戳旧）CLI 以 exit 1 + 专用文案退出，
              // 这是可执行的升级（只是方向朝下），不是判定失败——必须排在
              // 退出码判定之前认出来。
              const down = out.match(/工具版本（(\S+)）低于项目版本（(\S+)）/);
              if (down) {
                return reply(res, 200, {
                  status: "downgrade",
                  summary: `${down[2]} → ${down[1]}`,
                  detail: out,
                });
              }
              if (r.exitCode !== 0) {
                return reply(res, 200, { status: "unknown", error: `specrune 退出码 ${r.exitCode}`, stderr: r.err.slice(0, 500) });
              }
              if (out.includes("已经是最新的")) {
                return reply(res, 200, { status: "latest" });
              }
              // 「无需改动任何文件」只出现在升级方向（工具比项目新、但文件
              // 恰好全一致）：这是一次纯刷版本戳的升级，不是降级——CLI 在
              // 工具比项目旧时输出的是上面的「低于项目版本」文案并 exit 1，
              // 两种文案不会互换。stampOnly 让前端文案如实说明。
              const noop = out.match(/(\S+) → (\S+) 无需改动任何文件/);
              if (noop) {
                return reply(res, 200, {
                  status: "upgradable",
                  summary: `${noop[1]} → ${noop[2]}`,
                  detail: out,
                  stampOnly: true,
                });
              }
              const m = out.match(/这将升级：\s*(\S+)\s*→\s*(\S+)/);
              if (m) {
                // detail 带 dry-run 全文：升级弹层的预览段直接用它（分类清单
                // ——未变化/将升级/被你改过/新文件——CLI 已排好版），前端
                // 不再为预览发第二次请求。
                return reply(res, 200, { status: "upgradable", summary: `${m[1]} → ${m[2]}`, detail: out });
              }
              return reply(res, 200, { status: "unknown", error: "无法解析 dry-run 输出" });
            } catch (e) {
              return reply(res, 200, { status: "unknown", error: String(e?.message || e) });
            }
          }
          if (route === "POST /specrune/project/update") {
            const g = resolveSpecRepo(url);
            if (g.error) return reply(res, 400, { error: g.error, repo: g.repo });
            // -y 跳过「继续？」；-n 冲突文件另存 .new，不覆盖用户改动
            // （信息无损——新版在旁边，用户可自行 diff）；--migrate 应用改名
            // 迁移（如 specrune-check→review）——破坏性版本的迁移不执行时
            // update 直接退出 1（lifecycle 硬闸门），非交互下逐条确认自动落
            // 「先备份再执行」，同样不丢内容；--allow-downgrade 让「项目戳比
            // 宿主 CLI 新」的项目也能执行（否则 exit 1），预览已展示方向。
            try {
              const r = await run(g.repo, ["update", "-y", "-n", "--migrate", "--allow-downgrade"], 120_000);
              return reply(res, 200, {
                exitCode: r.exitCode,
                out: r.out,
                err: r.err,
              });
            } catch (e) {
              return reply(res, 200, { exitCode: -1, out: "", err: String(e?.message || e) });
            }
          }
          if (route === "GET /specrune/project/inspect") {
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "目录不存在" });
            const dir = resolve(rawDir);
            if (!existsSync(dir)) return reply(res, 400, { error: "目录不存在" });
            // 各平台已装检测：向导据此把已装的勾选项标出来，避免重复装配。
            const platforms = {};
            for (const [key, sub] of Object.entries(PLATFORM_DIRS)) {
              platforms[key] = existsSync(join(dir, sub));
            }
            return reply(res, 200, {
              dir,
              hasSpecrune: existsSync(join(dir, ".specrune", "workflow.md")),
              hasTrellis: existsSync(join(dir, ".trellis")),
              isGit: existsSync(join(dir, ".git")),
              platforms,
            });
          }
          if (route === "POST /specrune/project/init") {
            // 原始参数先判空再 resolve：resolve("") 会返回宿主进程的 cwd，
            // 后续 `!dir` 永远不成立，空 dir 会被当成「当前项目」静默执行。
            const rawDir = (url.searchParams.get("dir") || "").trim();
            const developer = (url.searchParams.get("developer") || "").trim();
            if (!rawDir || !developer) return reply(res, 400, { error: "缺 dir 或 developer" });
            const dir = resolve(rawDir);
            // 平台旗标时代结束（PR #85 拆分）：init 收到 --dsh/--pi 等任何平台
            // 旗标都直接报错。项目级核心由 init 建；勾选的其他宿主走各平台
            // 安装器的**项目级**形态（`specrune-<host> install --scope project
            // --dir <根>`，四平台全支持，codex 只有项目级）。npx 拉包有网络
            // 成本，逐个装、单项失败不拖垮其余；DSH 不在其中——DSH 的适配
            // 是机器级（中立目录，本面板即证明已装）。
            //
            // `dsh` 单列剔除而不是报未知平台：改动前的客户端默认勾 dsh 且恒传
            // platforms=dsh，宿主侧热更新而页面还挂着旧副本时会直接 400。
            const wanted = (url.searchParams.get("platforms") || "")
              .split(",").map((s) => s.trim()).filter((p) => p && p !== "dsh");
            const bad = wanted.filter((p) => !PROJECT_HOST_INSTALLERS[p]);
            if (bad.length) return reply(res, 400, { error: `未知平台：${bad.join(", ")}` });
            // --json：脚本化重初始化不弹交互菜单（非交互环境下弹菜单会卡住）；
            // 输出也是结构化的，面板能拿到「建了什么/跳过了什么」而不是一段文本。
            const r = await run(dir, ["init", "--developer", developer, "--json"]);
            const body = { exitCode: r.exitCode, out: r.out.slice(-4000), err: r.err.slice(-2000) };
            // 已初始化目录重跑时 CLI 会「保留已有内容」并以非零码收尾——那不是失败，
            // 而是「没覆盖用户文件」。把 skipped 挑出来，面板据此显示中性提示。
            try {
              const j = JSON.parse(r.out);
              body.created = j.Created ?? [];
              body.skipped = j.Skipped ?? j.Preserved ?? [];
              body.initTask = typeof j.InitTask === "string" && j.InitTask ? j.InitTask : null;
              body.ok = true;
            } catch {
              body.ok = r.exitCode === 0;
            }
            // 其他宿主的项目级装配（11-05 三修：弃 npx）。上游主形态是全局
            // 安装（README：npm i -g specrune-<host> && … install），npx 不受
            // 支持——安装器会把解析到的 CLI 绝对路径写进扩展文件，npx 的
            // 临时路径退出即清，项目里留死路径（install.mjs 的注入逻辑）。
            // 面板只调**已全局安装**的安装器（specrune-<host> 命令，路径稳定）；
            // 未装就如实提示安装命令，不代跑 npx。核心已成功，单项失败只
            // 记录不抛——前端逐行展示 ✓/✗。
            if (wanted.length) {
              body.hosts = [];
              for (const host of wanted) {
                try {
                  const exe = await subprocess.resolveExecutable(`specrune-${host}`);
                  const ir = await runExe(dir, exe,
                    ["install", "--scope", "project", "--dir", dir],
                    120_000);
                  body.hosts.push({
                    host,
                    exitCode: ir.exitCode,
                    out: ir.out.slice(-1500),
                    err: ir.err.slice(-500),
                  });
                } catch (e) {
                  body.hosts.push({
                    host,
                    exitCode: -1,
                    out: "",
                    err: `安装器不可用（${String(e?.message || e).slice(0, 120)}）——先全局安装：npm i -g specrune-${host}`,
                  });
                }
              }
            }
            return reply(res, 200, body);
          }
          if (route === "POST /specrune/project/import") {
            // step=preview（dry-run 文本）| commit（--yes 执行）
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            const step = url.searchParams.get("step") === "commit" ? "commit" : "preview";
            const r = await run(process.cwd(), ["import", dir, ...(step === "commit" ? ["--yes"] : ["--dry-run"])]);
            return reply(res, r.exitCode === 0 ? 200 : 500, {
              step, exitCode: r.exitCode, out: r.out.slice(-6000), err: r.err.slice(-2000),
            });
          }
          if (route === "POST /specrune/project/clone") {
            const url_ = url.searchParams.get("url") || "";
            const rawParent = (url.searchParams.get("parent") || "").trim();
            if (!url_ || !rawParent) return reply(res, 400, { error: "缺 url 或 parent" });
            // url 是 git clone 的位置参数：`-` 开头会被 git 当成选项（参数注入）。
            if (url_.startsWith("-")) return reply(res, 400, { error: "url 不能以 - 开头" });
            const parent = resolve(rawParent);
            const r = await runGit(parent, "clone", url_);
            return reply(res, r.exitCode === 0 ? 200 : 500, {
              exitCode: r.exitCode, out: r.out.slice(-4000), err: r.err.slice(-2000),
            });
          }
          if (route === "POST /specrune/project/create") {
            const rawParent = (url.searchParams.get("parent") || "").trim();
            const name = (url.searchParams.get("name") || "").trim();
            const origin = (url.searchParams.get("origin") || "").trim();
            // name 只能是单段目录名：`/`、`\` 是路径分隔符，`.`/`..` 与空段
            // 会把落点带出 parent（Windows 上 `\` 与 `..` 之前都能越界）。
            const badName = !name || name === "." || name === ".."
              || name.includes("/") || name.includes("\\");
            if (!rawParent || badName) {
              return reply(res, 400, { error: "缺 parent/name，或 name 含路径分隔符/空段/.." });
            }
            const parent = resolve(rawParent);
            const target = join(parent, name);
            try { mkdirSync(target, { recursive: true }); } catch (e) {
              return reply(res, 500, { error: `建目录失败：${e?.message || e}` });
            }
            const r = await runGit(target, "init");
            if (r.exitCode !== 0) return reply(res, 500, { exitCode: r.exitCode, err: r.err.slice(-2000) });
            if (origin) {
              const ro = await runGit(target, "remote", "add", "origin", origin);
              if (ro.exitCode !== 0) return reply(res, 500, { exitCode: ro.exitCode, err: ro.err.slice(-2000) });
            }
            return reply(res, 200, { ok: true, dir: target });
          }
          if (route === "POST /specrune/project/gitinit") {
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            const r = await runGit(dir, "init");
            if (r.exitCode !== 0) return reply(res, 500, { exitCode: r.exitCode, err: r.err.slice(-2000) });
            // 空初始提交：worktree 面板与很多 git 操作需要至少一个提交。
            const rc = await runGit(dir, "commit", "--allow-empty", "-m", "init");
            return reply(res, rc.exitCode === 0 ? 200 : 500, {
              exitCode: rc.exitCode, out: (r.out + rc.out).slice(-4000), err: rc.err.slice(-2000),
            });
          }
          if (route === "POST /specrune/project/register") {
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            if (!registry?.create) return reply(res, 503, { error: "工作区注册表不可用" });
            try {
              await registry.create(dir, basename(dir));
              return reply(res, 200, { ok: true, dir });
            } catch (e) {
              return reply(res, 500, { error: `登记失败：${e?.message || e}` });
            }
          }
          if (route === "POST /specrune/project/remove") {
            // 仅从工作区清单移除：目录、文件、会话历史都不动（registry.delete
            // 的语义就是保留一切只删注册行）。重新添加走 register 即可。
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            if (!registry?.resolveByPath || !registry?.delete) {
              return reply(res, 503, { error: "工作区注册表不可用" });
            }
            try {
              const w = await registry.resolveByPath(dir);
              if (!w) return reply(res, 404, { error: "该项目不在工作区清单中" });
              await registry.delete(w.id);
              return reply(res, 200, { ok: true, dir });
            } catch (e) {
              return reply(res, 500, { error: `移除失败：${e?.message || e}` });
            }
          }
          // 三条路由都依赖 repo；缺 repo 统一 400（面板负责引导填写）。
          const repo = repoOf(url);
          if (!repo) return reply(res, 400, { error: "缺 repo：在面板顶部填写仓库路径" });
          if (route === "GET /specrune/session-task") {
            const sessionId = url.searchParams.get("session") || "";
            if (!sessionId) return reply(res, 400, { error: "缺 session" });
            const entry = readSessionTask(repo, sessionId);
            return reply(res, 200, { entry });
          }
          if (route === "GET /specrune/tasks") {
            const r = await runJson(repo, ["task", "list", "--json"]);
            if (!r.ok) return reply(res, 500, r);
            // 给每条任务补上目录时间（秒级），列表的「按时间排序」用它——
            // task.json 的 createdAt 只有日期，排序精度不够。
            const root = resolve(repo);
            const stamp = (t) => {
              const dir = resolve(String(t.path || ""));
              const rel = relative(root, dir);
              if (!t.path || rel.startsWith("..") || isAbsolute(rel)) return t;
              try { const st = statSync(dir); return { ...t, at: isoOf(st.mtime), born: isoOf(st.birthtime && st.birthtime.getTime() ? st.birthtime : st.mtime) }; }
              catch { return t; }
            };
            const data = r.data || {};
            return reply(res, 200, {
              ...data,
              tasks: (data.tasks || []).map(stamp),
              archive: (data.archive || []).map(stamp),
            });
          }
          if (route === "GET /specrune/task") {
            const ref = url.searchParams.get("ref") || "";
            if (!ref) return reply(res, 400, { error: "缺 ref" });
            const r = await runJson(repo, ["task", "show", ref, "--json"]);
            if (!r.ok) return reply(res, 500, r);
            // 详情 = CLI 摘要 + 产物正文 + 上下文清单（旧壳 data.rs 同契约）。
            const dir = resolve(String(r.data.path || ""));
            const rel = relative(resolve(repo), dir);
            if (!r.data.path || rel.startsWith("..") || isAbsolute(rel)) {
              return reply(res, 403, { error: "任务目录不在仓库内" });
            }
            const { files, docs } = readTaskDocs(dir);
            const times = statTimes(dir);
            return reply(res, 200, {
              ...r.data,
              files,
              docs,
              // 精确时间（本地时区、秒级）与调研目录清单：前端排序/展示的唯一来源。
              times,
              researchFiles: readResearchFiles(dir),
              context: {
                implement: readCtxRows(join(dir, "implement.jsonl")),
                check: readCtxRows(join(dir, "check.jsonl")),
              },
            });
          }
          if (route === "GET /specrune/spec") {
            // 规范正文（任务详情「规范引用」就地展开用）：只放行仓库
            // .specrune/spec/ 下的相对路径，1MiB 字节生切与产物文档同口径。
            const rel = (url.searchParams.get("path") || "").trim();
            const root = resolve(repo);
            const abs = resolve(root, rel);
            const within = relative(root, abs).replace(/\\/g, "/");
            if (!rel || within.startsWith("..") || isAbsolute(within)
              || !within.startsWith(".specrune/spec/")) {
              return reply(res, 403, { error: "只能读取仓库 .specrune/spec/ 下的文件" });
            }
            let raw;
            try { raw = readFileSync(abs); } catch { return reply(res, 404, { error: "文件不存在" }); }
            return reply(res, 200, {
              path: within,
              content: raw.subarray(0, MAX_DOC_BYTES).toString("utf8"),
              bytes: raw.length,
              truncated: raw.length > MAX_DOC_BYTES,
            });
          }
          if (route === "GET /specrune/open") {
            const target = resolve(url.searchParams.get("path") || "");
            // 只放行 repo 内路径：面板是本地工具，防的是误开，不是攻防。
            const rel = relative(resolve(repo), target);
            if (rel.startsWith("..") || isAbsolute(rel)) {
              return reply(res, 403, { error: "路径不在仓库内", path: target });
            }
            // 目录在 Finder（macOS）/资源管理器（Windows）打开。
            const exe = await subprocess.resolveExecutable(
              process.platform === "win32" ? "explorer" : "open");
            const handle = subprocess.spawn({
              argv: [exe, target],
              cwd: repo,
              stdio: { stdin: "ignore", stdout: "ignore", stderr: "ignore" },
              graceMs: 5_000,
            });
            await Promise.race([
              handle.done,
              new Promise((r2) => setTimeout(r2, 5_000)),
            ]);
            return reply(res, 200, { opened: target });
          }
          if (route === "GET /specrune/worktrees") {
            // 非 git 仓 → 静默空集合（对齐旧壳 D4：不阻塞面板）。
            // bases 是挂靠关系的权威映射（child→parent）：前端据此渲染
            // 多级树——纯分支作父、多级派生都不依赖「父行已挂载」。
            return reply(res, 200, {
              worktrees: await listWorktrees(repo),
              bases: await readBases(repo),
            });
          }
          if (route === "GET /specrune/refs") {
            const r = await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)");
            const refs = r.exitCode === 0
              ? r.out.split("\n").map((s) => s.trim()).filter(Boolean)
              : [];
            return reply(res, 200, { refs });
          }
          if (route === "POST /specrune/worktrees/base") {
            // 手动修正挂靠（10-19 用户需求：仓库里已有分支没有创建记录，
            // 需要能指定父子）。base 为空 = 清除记录（回到「其他分支」）。
            const branch = (url.searchParams.get("branch") || "").trim();
            const base = (url.searchParams.get("base") || "").trim();
            if (!branch || branch.startsWith("-")) {
              return reply(res, 400, { error: "缺 branch 或 branch 以 - 开头" });
            }
            const refs = (await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)")).out
              .split("\n").map((s) => s.trim()).filter(Boolean);
            if (!refs.includes(branch)) return reply(res, 400, { error: `分支不存在：${branch}` });
            if (base === branch) return reply(res, 400, { error: "父分支不能是自身" });
            if (base && !refs.includes(base)) return reply(res, 400, { error: `父分支不存在：${base}` });
            if (base) await writeBase(repo, branch, base);
            else await removeBase(repo, branch);
            return reply(res, 200, { ok: true, bases: await readBases(repo) });
          }
          if (route === "POST /specrune/worktrees") {
            // 双形态创建（D2）：形态以后端 rev-parse 判定（防前端预检的
            // TOCTOU）——分支已存在 → attach（base 语义矛盾，拒）；不存在
            // → -b 派生（base 缺省 HEAD）。
            const branch = (url.searchParams.get("branch") || "").trim();
            const base = (url.searchParams.get("base") || "").trim();
            const pathParam = (url.searchParams.get("path") || "").trim();
            if (!branch || branch.startsWith("-")) {
              return reply(res, 400, { error: "缺 branch 或 branch 以 - 开头" });
            }
            // base 会作为 `git worktree add` 的位置参数：`-` 开头会被 git 当成
            // 选项（参数注入），不存在于本仓的 ref 则让 add 以难读的 git 错误
            // 收场。与 /worktrees/base 路由同口径——只认本仓已有分支。
            if (base) {
              if (base.startsWith("-")) return reply(res, 400, { error: "base 不能以 - 开头" });
              const baseRefs = (await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)")).out
                .split("\n").map((s) => s.trim()).filter(Boolean);
              if (!baseRefs.includes(base)) return reply(res, 400, { error: `基准分支不存在：${base}` });
            }
            const exists = (await runGit(repo, "rev-parse", "--verify", "--quiet", `refs/heads/${branch}`)).exitCode === 0;
            if (exists && base) {
              return reply(res, 200, { error: "分支已存在：attach 形态不支持指定 base" });
            }
            // 命名规范闸门（Q4 裁决：只约束派生形态）。放在 exists 判定
            // 之后、任何写操作之前——attach 挂的是别人已有的分支名，不该
            // 被规范拦；且校验失败时 .gitignore 与 .worktrees/ 都没动过。
            if (!exists) {
              const namingError = validateNewBranch(branch);
              if (namingError) return reply(res, 400, { error: namingError });
            }
            // 落点缺省：repo 内 .worktrees/<分支名安全化>（/ 与 \ 换 -，
            // feature/x 不至于变成嵌套目录）。住项目内（10-19 用户实录：
            // 同级落点在无关的上级目录建 .worktrees，用户误以为出错）；
            // 首次建池时把 .worktrees/ 追加进 repo 的 .gitignore。
            const safe = branch.replace(/[\\/]/g, "-");
            const repoRoot = resolve(repo);
            const wtPath = pathParam ? resolve(pathParam) : join(repoRoot, ".worktrees", safe);
            if (!pathParam) {
              const gi = join(repoRoot, ".gitignore");
              const cur = existsSync(gi) ? readFileSync(gi, "utf8") : "";
              if (!cur.split("\n").some((l) => l.trim() === ".worktrees/" || l.trim() === ".worktrees")) {
                writeFileSync(gi, (cur.endsWith("\n") || cur === "" ? cur : cur + "\n") + ".worktrees/\n");
              }
            }
            const r = exists
              ? await runGit(repo, "worktree", "add", wtPath, branch)
              : await runGit(repo, "worktree", "add", "-b", branch, wtPath, ...(base ? [base] : []));
            if (r.exitCode !== 0) return reply(res, 200, { error: mapGitErr(r.err) });
            // 记录派生基准：挂靠关系的权威来源——merge-base 推导在零提交
            // 分支上失效（ahead=0 无法区分父），而创建时基准是明确知道的。
            // 载体用 worktree 目录内的标记文件而非 git config——config 默认
            // 是仓库共享的，多 worktree 写同名键互相覆盖（10-19 实录：mobile/
            // pr* 全被误挂到最近创建的父下，症状逐字吻合）。.worktrees/ 已
            // 整体 gitignore，标记文件不污染 status。
            if (!exists && base) {
              await writeBase(repo, branch, base);
            }
            return reply(res, 200, { worktrees: await listWorktrees(repo) });
          }
          if (route === "POST /specrune/worktrees/merge") {
            const path = (url.searchParams.get("path") || "").trim();
            if (!path) return reply(res, 400, { error: "缺 path" });
            const rows = await porcelainRows(repo);
            const hit = findRow(rows, path);
            if (!hit) return reply(res, 200, { error: `path 不是本仓的 worktree: ${path}` });
            // 合并目标 = 挂靠父分支（bases 记录）；没有父才回落到主检出
            // 分支（10-19 用户反馈：原来恒合主检出，dae 合不回 bug-fix，
            // 看起来「没用」）。在目标分支的 worktree 目录里执行 merge，
            // 移动的是该 worktree 的分支指针。
            if (!rows[0] || rows[0].detached || !rows[0].branch) {
              return reply(res, 200, { error: "主工作树处于 detached 状态，无法确定合并基准" });
            }
            if (hit.detached || !hit.branch) {
              return reply(res, 200, { error: "detached 或无分支的 worktree 不能合并" });
            }
            const bases = await readBases(repo);
            const targetBranch = bases[hit.branch] || rows[0].branch;
            const targetRow = rows.find((w) => !w.detached && w.branch === targetBranch);
            if (!targetRow) {
              return reply(res, 200, {
                error: `目标分支 ${targetBranch} 没有检出 worktree，无法合并（先在终端检出它或改用主检出）`,
              });
            }
            if (targetRow === hit) return reply(res, 200, { error: "合并目标不能是自身" });
            const r = await runGit(targetRow.path, "merge", "--no-ff", hit.branch, "-m",
              `Merge ${hit.branch} into ${targetBranch}`);
            if (r.exitCode !== 0) {
              // 冲突/失败：abort 回退，不留半合并 staged 态（旧壳同款纪律）。
              await runGit(targetRow.path, "merge", "--abort");
              return reply(res, 200, { error: `合并到 ${targetBranch} 失败（已回退）：${mapGitErr(r.err || r.out)}` });
            }
            // no-op 要如实回报：分支没有新提交时 git 只输出 Already up to
            // date，面板若只显示「合并完成」会让人以为按钮没生效。
            const noop = /already up[- ]?to[- ]?date/i.test(r.out || "");
            return reply(res, 200, {
              worktrees: await listWorktrees(repo),
              mergedInto: targetBranch,
              merged: !noop,
            });
          }
          // 主检出切换（10-19 用户需求）：主仓 git checkout 到目标分支。
          // 脏主仓/分支已被别处检出时 git 拒绝——错误原样映射返回。
          if (route === "POST /specrune/worktrees/checkout") {
            const branch = (url.searchParams.get("branch") || "").trim();
            if (!branch || branch.startsWith("-")) return reply(res, 400, { error: "缺 branch 或 branch 以 - 开头" });
            const r = await runGit(repo, "checkout", branch);
            if (r.exitCode !== 0) return reply(res, 200, { error: mapGitErr(r.err) });
            return reply(res, 200, { worktrees: await listWorktrees(repo) });
          }
          if (route === "POST /specrune/worktrees/delete") {
            const path = (url.searchParams.get("path") || "").trim();
            if (!path) return reply(res, 400, { error: "缺 path" });
            const rows = await porcelainRows(repo);
            // 防任意目录删除：path 必须命中本仓 porcelain 列表（D4）。
            const hit = findRow(rows, path);
            if (!hit) return reply(res, 200, { error: `path 不是本仓的 worktree: ${path}` });
            if (hit === rows[0]) return reply(res, 200, { error: "主工作树不可删除" });
            // 绝不加 --force：脏 worktree 在这里失败，错误文案引导先提交。
            const rm = await runGit(repo, "worktree", "remove", resolve(path));
            // base 记录只在删除成功后清：删除失败时 worktree 还在，挂靠关系
            // 必须保留，否则重试前合并目标会悄悄回落主检出。
            if (rm.exitCode !== 0) return reply(res, 200, { error: mapGitErr(rm.err) });
            if (!hit.detached && hit.branch) await removeBase(repo, hit.branch);
            if (!hit.detached && hit.branch) {
              const bd = await runGit(repo, "branch", "-d", hit.branch);
              // 中间态不回滚（无孤儿目录，可重试）：点名说明现状并引导终端处置。
              if (bd.exitCode !== 0) {
                return reply(res, 200, {
                  warning: `worktree 已删，分支 ${hit.branch} 保留：${mapGitErr(bd.err)}；确认不再需要请在终端 git branch -d ${hit.branch}`,
                  worktrees: await listWorktrees(repo),
                });
              }
            }
            return reply(res, 200, { worktrees: await listWorktrees(repo) });
          }
          return reply(res, 404, { error: `未知路由 ${route}` });
        } catch (e) {
          return reply(res, 500, { error: String(e?.message || e) });
        }
      },
    }), "specrune-panel: /specrune/ 路由");
  });
}
