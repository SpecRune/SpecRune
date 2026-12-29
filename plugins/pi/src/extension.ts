/**
 * SpecRune — Pi Agent 扩展
 */

import { spawn } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { existsSync, readFileSync, realpathSync, statSync } from "node:fs";
import { delimiter, dirname, isAbsolute, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

// BRIDGE_FALLBACK_MS 是「等不到响应就降级」的兜底，**不是**决定成败的预算。
//
// 预算档位表只在 Go 侧（`cli/hookserve.go` 按方法查表）：两个宿主
// 共用同一座桥，预算只能有一个来源。
//
// 它必须大于桥的最高档（800ms），否则兜底会抢在档位之前掐掉请求，那等于把预算
// 又搬回 TS 侧。它只负责「桥已经没了 / 卡住了」这两种情况。
const BRIDGE_FALLBACK_MS = 1_500;
const RUNTIME_CONTEXT_TYPE = "specrune-runtime-context";

// 宿主自带的子代理工具名：
// 派发由宿主的模型工具完成，这里只做「本会话有没有派发能力」的识别，并把指引指向实际
// 存在的那个工具。顺序即优先序——billion-context 的 acp_delegate、pi-subagents 的
// subagent、pi-subagents 家族的 Agent。识别不到就不假装有。
const DELEGATE_TOOL_HINTS = ["acp_delegate", "subagent", "Agent"] as const;

// 派发指引进哪个 prompt 段（与 specrune-context 并列）。
const DISPATCH_SECTION = "specrune-dispatch";

// 与 Go 侧 specrune.InjectionSentinel 同值：编译产物不含哨兵，由扩展置于 prompt 之首，
// 保持「上下文块可被识别去重」的约定。
const INJECTION_SENTINEL = "<!-- specrune-hook-injected -->";

// SPECRUNE_PLUGIN_DEBUG 打开后，注入的关键节点各打一行到 stderr，格式与
// `plugins/opencode/src/plugin.ts` 对齐。
//
// 插件跑在宿主进程里，出问题时唯一的观测口就是宿主日志——没有它，「没注入」与
// 「注入了但内容为空」在外部看来是同一件事。
const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg: string): void {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}


// per-call 注入桥
//
// 逐轮上下文获取走「每次调用 spawn 一个 `specrune hook-serve` 子进程，发一帧、读一帧、
// 随即终止」。宿主只等 BRIDGE_FALLBACK_MS，超时即降级，绝不阻塞推理循环。
//
// 不做套接字直连：Pi 由 Node 启动，而 Node 在 Windows 上不支持 AF_UNIX。spawn
// `hook-serve` 并用它的 stdin/stdout 帧管道跨平台可行，领域逻辑仍全在 Go 一处。

const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;
const HEADER_END = "\r\n\r\n";

// npm 全局安装的 Windows bin 只有 specrune.cmd，没有 .exe；spawn 不能直接执行 .cmd。
// 定位顺序见 locateSpecruneBinary；任何一档命中 .cmd / .bat 都经 cmd.exe 拉起。
type BinarySpec = { command: string; viaCmd: boolean };

// npm 平台包映射表：出处是 npm/cli/lib/platforms.cjs（installer-core 直接 import 它）。
// 运行时不能直接 import：`lib/` 只在 stage 出来的插件包里才存在，仓库内 link 形态
// 的扩展是从源码目录加载的，硬 import 会让开发态直接加载失败。所以这里留一张极小的
// 镜像，漂移由 npm/stage.test.mjs 对着 launcher.TARGETS 逐项对账兜住。
const NPM_PLATFORM_PACKAGES: Record<string, string> = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};

// 安装器在落盘前把带引号的占位符替换成本机平台二进制的绝对路径，但只对 global
// 安装这样做：project 的扩展文件通常随仓库提交，绝对路径换台机器就失效。project
// 安装把路径记在机器本地状态里，见 findProjectStateBinary。
const BUNDLED_SPECRUNE = "__SPECRUNE_BUNDLED_BIN__";

interface ExtensionSource {
  entry: string;
  bundled: string;
}

// project 安装的入口和状态文件相对项目根。.specrune/.state/ 已在 .specrune/.gitignore
// 内，不会随项目提交，正好放机器本地路径。
const PROJECT_ENTRY_REL = join(".pi", "extensions", "specrune", "index.ts");
const PROJECT_STATE_REL = [".specrune", ".state", "plugins", "pi.json"];

// hook-serve 写入的自动升级状态；扩展只读，路径与 Go 侧 autoUpdateStatePath 一致。
// 提示只允许进易变段（append-only 消息），不得进入结构化 prompt 段。
const AUTO_UPDATE_STATE_REL = [".specrune", ".state", "auto-update.json"];
const AUTO_UPDATE_NOTICE_LIMIT = 16;
// 状态文件在项目目录内，内容不可信：手工命令只接受 Go 侧生成的精确形状
// （`specrune update --yes` / `npx --yes specrune-<包名>@<版本> install|uninstall
// --scope project --dir <root>`），并限制长度与字符。任意追加文本、超长行都不会进入易变段。
const AUTO_UPDATE_COMMAND =
  /^(?:specrune update --yes|npx --yes specrune-[a-z0-9-]+@[0-9A-Za-z][0-9A-Za-z.+-]* (?:install|uninstall) --scope project --dir .+)$/;
const AUTO_UPDATE_COMMAND_MAX = 300;
const AUTO_UPDATE_COMMAND_LIMIT = 4;

// findOnPath 在 PATH 里找一个存在的文件；名字自带扩展名，不做 PATHEXT 展开。
function findOnPath(name: string): string | undefined {
  const raw = process.env["PATH"] ?? process.env["Path"] ?? "";
  for (const dir of raw.split(delimiter)) {
    if (!dir) continue;
    const candidate = join(dir, name);
    try {
      if (existsSync(candidate) && statSync(candidate).isFile()) return candidate;
    } catch {
      // 单个坏目录项不该让整条 PATH 解析失败。
    }
  }
  return undefined;
}

// .cmd / .bat 在 Windows 上不能直接 spawn，必须经 cmd.exe 拉起。安装器通常注入
// 原生平台二进制，但 SPECRUNE_BIN 也可能被覆盖成 npm 的 shim，所以按扩展名判定，
// 不能假设某个来源一定是原生可执行文件。
function isCmdShim(command: string): boolean {
  return /\.(?:cmd|bat)$/i.test(command);
}

// findPlatformPackageBinary 沿已加载入口的目录向上找 node_modules 里的平台包。
// 迁移期保留，下个大版本删：插件包不带 specrune 依赖，正常机器上命中前面几档
// （注入的整机共享 CLI / 状态里的 cliPath）就够了；留这一档是因为老项目里仍可能
// 躺着按旧契约装的 node_modules/specrune-<os>-<arch>。
//
// 用纯 fs 查找而不是 createRequire：扩展可能被 Pi 以任意路径加载，纯 fs
// 的向上查找对 npm / pnpm 的 node_modules 布局都成立。
//
// 每层查两处：npm 提升后的 <dir>/node_modules/<pkg>，以及 npm 因版本冲突
// 塞进 <dir>/node_modules/specrune/node_modules/<pkg> 的嵌套副本。
function findPlatformPackageBinary(entry: string): string | undefined {
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return undefined;
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  for (let dir = dirname(entry); ; dir = dirname(dir)) {
    for (const base of [dir, join(dir, "node_modules", "specrune")]) {
      const bin = join(base, "node_modules", pkg, "bin", binName);
      try {
        if (existsSync(bin) && statSync(bin).isFile()) return bin;
      } catch {
        // 单个坏目录项不该让整条查找失败。
      }
    }
    const parent = dirname(dir);
    if (parent === dir) return undefined;
  }
}

function findProjectStateBinary(root: string): string | undefined {
  try {
    const { cliPath } = JSON.parse(readFileSync(join(root, ...PROJECT_STATE_REL), "utf8")) as {
      cliPath?: unknown;
    };
    if (typeof cliPath === "string" && isAbsolute(cliPath) && statSync(cliPath).isFile()) return cliPath;
  } catch {
    // 状态或路径失效时继续查找平台包。
    return undefined;
  }
}

// findOnPathBinary 在 PATH 上解析 specrune，返回可直接 spawn 的定位结果。
//
// Windows 上按「原生 exe → .cmd → .bat」的顺序找：三种都可能是同一份安装（scoop
// 装的是 shim，npm -g 装的是 .cmd），先拿原生二进制能少一层 cmd.exe。找不到返回
// undefined，交给后面的各档兜底。
function findOnPathBinary(): BinarySpec | undefined {
  if (process.platform === "win32") {
    const exe = findOnPath("specrune.exe");
    if (exe) return { command: exe, viaCmd: false };
    for (const shim of ["specrune.cmd", "specrune.bat"]) {
      const found = findOnPath(shim);
      if (found) return { command: found, viaCmd: true };
    }
    return undefined;
  }
  const found = findOnPath("specrune");
  return found ? { command: found, viaCmd: false } : undefined;
}

// locateSpecruneBinary 定位 specrune 可执行文件。顺序：
//   SPECRUNE_BIN（开发期覆盖）→ PATH → global 安装器注入的平台二进制 →
//   project 安装状态的 cliPath → npm 平台包向上查找 → 裸名（让 spawn 自己报 ENOENT）。
//
// **PATH 排在注入路径之前是刻意的**。安装期把「哪一份」钉死进状态/注入值时，用户
// 之后换安装方式（scoop、npm -g、自建 bin、新版本）都不会生效，症状是「我明明换了
// 新版本，注入却永远走旧的那份」。PATH 是用户唯一能自己拨动的杆杆，让它有最终
// 话语权；注入值与状态退回「PATH 上没有才用」的兜底位置。
//
// viaCmd 只由扩展名决定：注入档与 npm 档通常是原生平台二进制，但 SPECRUNE_BIN
// 或安装时的覆盖可能指向 .cmd shim，漏判会让 Windows 上的 spawn 直接 EINVAL。
function locateSpecruneBinary(root: string, sources: ExtensionSource[]): BinarySpec {
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return { command: fromEnv, viaCmd: isCmdShim(fromEnv) };
  const fromPath = findOnPathBinary();
  if (fromPath) return fromPath;
  // 注入路径可能因用户后来删掉依赖而失效；存在性检查让这种情况自然落到下一档，
  // 而不是每轮 spawn 一个不存在的文件。
  for (const { bundled } of sources) {
    if (bundled && !bundled.startsWith("__") && existsSync(bundled)) {
      return { command: bundled, viaCmd: isCmdShim(bundled) };
    }
  }
  // 只有 Pi 实际加载了当前项目的受管入口，才能用该项目的状态和依赖。
  // 切换项目后跳过旧项目的入口，原生包和全局入口仍沿各自目录查找。
  let projectEntry: string | undefined;
  try {
    projectEntry = join(realpathSync(root), PROJECT_ENTRY_REL);
  } catch {
    // 无法确认项目归属时，仍可使用全局和原生入口。
  }
  if (sources.some(({ entry }) => entry === projectEntry)) {
    const fromState = findProjectStateBinary(root);
    if (fromState) return { command: fromState, viaCmd: isCmdShim(fromState) };
  }
  for (const { entry } of sources) {
    if (entry.endsWith(sep + PROJECT_ENTRY_REL) && entry !== projectEntry) continue;
    const viaNpm = findPlatformPackageBinary(entry);
    if (viaNpm) return { command: viaNpm, viaCmd: false };
  }
  if (process.platform !== "win32") return { command: "specrune", viaCmd: false };
  return { command: "specrune.exe", viaCmd: false };
}

// cmdCommandLine 拼 cmd.exe /c 的命令行。每个参数单独加引号：路径与 --task
// 取值都可能含空格，裸拼会被 cmd 拆成多个参数；windowsVerbatimArguments 下
// Node 不替我们转义。
function cmdCommandLine(spec: BinarySpec, args: string[]): string {
  return [`"${spec.command}"`, ...args.map((a) => `"${a.replace(/"/g, '""')}"`)].join(" ");
}

// spawnSpecrune 按定位结果起进程：.cmd 必须经 cmd.exe /d /s /c 执行，
// windowsVerbatimArguments 保证路径里的空格不被 Node 的二次转义拆坏。
function spawnSpecrune(
  spec: BinarySpec,
  args: string[],
  options: Parameters<typeof spawn>[2],
): ReturnType<typeof spawn> {
  if (!spec.viaCmd) return spawn(spec.command, args, options);
  return spawn(process.env["ComSpec"] || "cmd.exe", ["/d", "/s", "/c", `"${cmdCommandLine(spec, args)}"`], {
    ...options,
    windowsVerbatimArguments: true,
  });
}

// killSpecrune 终止一次调用的进程树。.cmd 分支的 child.pid 是 cmd.exe，
// 只 kill 它会把真正的 specrune 子进程留下；taskkill /pid <pid> /T /F 才是整棵树。
//
// 只允许在超时 / 管道异常路径调用：成功或 error 应答的收尾必须走
// settleBridgeProcess，否则升级进程会作为 hook-serve 的后代被一起杀掉。
function killSpecrune(child: ReturnType<typeof spawn>, viaCmd: boolean): void {
  if (!viaCmd) {
    try {
      if (child.exitCode === null) child.kill();
    } catch {
      /* 已经死了 */
    }
    return;
  }
  const pid = child.pid;
  if (pid === undefined) return;
  const fallback = (): void => {
    try {
      if (child.exitCode === null) child.kill();
    } catch {
      /* 已经死了 */
    }
  };
  try {
    const killer = spawn("taskkill", ["/pid", String(pid), "/T", "/F"], {
      windowsHide: true,
      stdio: "ignore",
    });
    killer.on("error", fallback);
  } catch {
    fallback();
  }
}

// BRIDGE_EXIT_GRACE_MS 是成功收尾后等桥自行退出的窗口。
//
// 不能一拿到响应就 taskkill /T /F：升级进程是 hook-serve 的后代，杀树会把它一起
// 杀光，状态停在 started 且同版本不再重试。
// 关 stdin 后桥按协议读到 EOF 退出；超过这个窗口仍活着才按异常处理。
const BRIDGE_EXIT_GRACE_MS = 1_000;

// settleBridgeProcess 关 stdin 后给桥一个短窗口自行退出；超时才兜底杀树。
function settleBridgeProcess(child: ReturnType<typeof spawn>, viaCmd: boolean): void {
  if (child.exitCode !== null) return;
  const timer = setTimeout(() => {
    if (child.exitCode === null) killSpecrune(child, viaCmd);
  }, BRIDGE_EXIT_GRACE_MS);
  timer.unref?.();
  child.once("exit", () => clearTimeout(timer));
}

function encodeFrame(obj: unknown): Buffer {
  const payload = Buffer.from(JSON.stringify(obj), "utf8");
  return Buffer.concat([Buffer.from(`Content-Length: ${payload.length}${HEADER_END}`, "utf8"), payload]);
}

// decodeFrame 从缓冲里解出**一帧**。
//
// 返回 undefined 表示半截帧（等更多字节），null 表示头坏了（整条流已废）。
// per-call 下只读一帧，所以解出即返回，不扫「缓冲里剩下的所有帧」。
function decodeFrame(buf: Buffer): Record<string, unknown> | undefined | null {
  const headerEnd = buf.indexOf(HEADER_END);
  if (headerEnd < 0) return undefined;
  const m = /Content-Length:\s*(\d+)/i.exec(buf.subarray(0, headerEnd).toString("utf8"));
  if (!m) return null;
  const length = parseInt(m[1], 10);
  const start = headerEnd + HEADER_END.length;
  if (buf.length < start + length) return undefined;
  try {
    return JSON.parse(buf.subarray(start, start + length).toString("utf8")) as Record<string, unknown>;
  } catch {
    return null;
  }
}

interface CallResult<T> {
  ok: boolean;
  value?: T;
  reason?: "dead" | "timeout" | "error" | "budget";
  message?: string;
}

// BUDGET_MISS_EXIT_CODE 与 core/internal/cli/hookserve.go 的 hookServeBudgetMissExitCode
// 是同一个数：桥按预算主动放弃时用这个退出码收场。
//
// 它是宿主区分「本轮没答案，但不是故障」与「真出事」的唯一凭据。没有它，零字节 +
// 退出码 0/1 对宿主不可区分，一次偶发改慢就被累加成三次「连续失败」、升格成 30
// 秒注入停摆。
const BUDGET_MISS_EXIT_CODE = 3;

// HookBridge 是一次性的注入桥：**每次调用 spawn 一个 `specrune hook-serve` 子进程，
// 发一帧、读一帧、随即终止**。
//
// 不做常驻：常驻唯一的收益是省掉重复的 `BuildSessionContext`，而缓存 TTL 1s、每轮只
// 调一次，那个节省从不发生。per-call 后新进程没有状态。
//
// **一次调用只发一帧、只读一帧，所以响应错配在结构上不可能发生**——child 引用、请求表、
// 按 id 配对、存活探测、跨调用的缓冲累积全都不需要，它们都是为常驻服务的。
class HookBridge {
  readonly root: string;
  private readonly sources: ExtensionSource[];
  private failures = 0;
  private cooldownUntil = 0;
  private lastFailure = "";

  constructor(root: string, sources: ExtensionSource[]) {
    this.root = root;
    this.sources = sources;
  }

  call<T>(method: string, params: unknown): Promise<CallResult<T>> {
    if (Date.now() < this.cooldownUntil) {
      // 冷却期内的调用直接返回，但把最近一次失败原因带上：宿主日志里只看得到
      // 「本轮没注入」，看不到为什么，这一行是唯一的线索。
      return Promise.resolve({ ok: false, reason: "dead", message: this.lastFailure } as CallResult<T>);
    }
    return this.exchange<T>(method, params);
  }

  // exchange 完成一次「spawn → 发一帧 → 读一帧 → 终止」。
  private exchange<T>(method: string, params: unknown): Promise<CallResult<T>> {
    const root = this.root;
    return new Promise<CallResult<T>>((resolve) => {
      let child: ReturnType<typeof spawn>;
      let viaCmd = false;
      try {
        const spec = locateSpecruneBinary(root, this.sources);
        viaCmd = spec.viaCmd;
        // detached: false —— 父子同生共死，不做后台进程。
        child = spawnSpecrune(spec, ["hook-serve"], {
          cwd: root,
          windowsHide: true,
          stdio: ["pipe", "pipe", "ignore"],
          detached: false,
          env: { ...process.env, SPECRUNE_REPO: root },
        });
      } catch (err) {
        this.noteFailure(`启动失败：${(err as Error)?.message ?? String(err)}`);
        resolve({ ok: false, reason: "dead" } as CallResult<T>);
        return;
      }

      // exitCode 是判定「按预算主动放弃」的唯一证据：桥超预算时不写任何字节就退出，
      // 除退出码外没有别的信号可看。
      let exitCode: number | null = null;
      child.on("exit", (code) => {
        exitCode = code;
      });

      // buf 是**这一次调用**的局部累积，不跨调用：进程随调用而生灭。
      let buf = Buffer.alloc(0);
      let settled = false;
      const finish = (result: CallResult<T>): void => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        // 读完即毁：关 stdin 让 Go 侧读到 EOF 正常退出。成功与 error 帧都是桥
        // **已经应答**的收尾：给桥一个短窗口自行退出，**不杀进程树**——升级进程
        // 是桥的后代，taskkill /T 会连它一起杀掉。
        // 只有超时 / 管道异常才立即杀树。
        try {
          child.stdin?.end();
        } catch {
          /* 已关闭 */
        }
        if (!result.ok && result.reason !== "error") killSpecrune(child, viaCmd);
        else settleBridgeProcess(child, viaCmd);
        resolve(result);
      };
      // 超时**必须**计入熔断：这段预算防的是「桥还在但不回话」——卡死、
      // 死锁、git 探测挂起。只计 spawn 失败的话，这类卡死每轮都重试、永不冷却，
      // 症状恰好是熔断当初要消灭的「注入时灵时不灵且零报错」。
      const timer = setTimeout(() => {
        this.noteFailure(`超时：${BRIDGE_FALLBACK_MS}ms 内没回话`);
        finish({ ok: false, reason: "timeout" } as CallResult<T>);
      }, BRIDGE_FALLBACK_MS);

      // settleNoResponse 是「桥一个字节都没给就结束了」的定案：先看退出码，再看别的。
      //
      // stdout 的 'close' 通常排在子进程 'exit' 之后，但不保证；拿不到退出码时等一个
      // 'exit'（它一定会来），仍等不到就按普通失败收场，不让本轮悬挂在 1500ms 兜底上。
      const settleNoResponse = (): void => {
        if (settled) return;
        if (exitCode === BUDGET_MISS_EXIT_CODE) {
          // 预算放弃是**正常结局**：本轮降级、下一轮是全新进程。既不计失败，也不
          // 清零计数——把它当成功会让若相干失败永远攒不满。
          debug(`budget-miss method=${method}`);
          finish({ ok: false, reason: "budget" } as CallResult<T>);
          return;
        }
        this.noteFailure(
          exitCode === null ? "没有响应帧就结束了" : `没有响应帧就退出（exit ${exitCode}）`,
        );
        finish({ ok: false, reason: "dead" } as CallResult<T>);
      };

      // spawn 失败是异步的：二进制不在 PATH 时若没有 'error' 监听者会变成
      // 未捕获异常。收到即判本轮失败（下一轮是另一个全新进程）。
      child.on("error", (err) => {
        this.noteFailure(`启动失败：${(err as Error)?.message ?? String(err)}`);
        finish({ ok: false, reason: "dead" } as CallResult<T>);
      });
      child.stdin?.on("error", () => {
        if (settled) return;
        this.noteFailure("写入请求帧失败（stdin 已关）");
        finish({ ok: false, reason: "dead" } as CallResult<T>);
      });
      child.stdout?.on("data", (chunk: Buffer) => {
        buf = Buffer.concat([buf, chunk]);
        const frame = decodeFrame(buf);
        if (frame === undefined) return; // 半截帧，等下一块
        if (frame === null) {
          // 头解不出来：整条流已废，丢弃它。
          this.noteFailure("响应流解帧失败");
          finish({ ok: false, reason: "dead" } as CallResult<T>);
          return;
        }
        // 桥的 error 是**裸字符串**（不是 JSON-RPC 的那个对象）。
        const err = frame["error"];
        if (typeof err === "string" && err.length > 0) {
          finish({ ok: false, reason: "error", message: err } as CallResult<T>);
          return;
        }
        // 一次成功往返清零连续失败计数。缺了它，偶发超时会在长会话里
        // 攒满三次、把一条基本健康的桥打进 30 秒冷却，而告警写的是「连续 3 次」
        // ——与事实相反（对齐 plugins/opencode/src/plugin.ts 的同名调用）。
        this.noteSuccess();
        finish({ ok: true, value: frame as unknown as T });
      });

      // 桥没给出任何帧就收流了（超预算退出、崩溃、半截帧）——立刻判本轮失败，不让宿主
      // 干等 BRIDGE_FALLBACK_MS 走完。
      //
      // 监听 stdout 的 'close' 而不是子进程的 'exit'：'exit' 可能早于 stdout 排空触发，
      // 那一刻判失败会把**已经写完、正在路上的**应答丢掉。'close' 保证排在所有 'data'
      // 之后，顺序确定：先 data（拿到应答或 error），后 close（什么都没拿到）。
      child.stdout?.on("close", () => {
        if (settled) return;
        if (exitCode !== null) {
          settleNoResponse();
          return;
        }
        let waited = false;
        const give = setTimeout(() => {
          waited = true;
          settleNoResponse();
        }, 50);
        give.unref?.();
        child.once("exit", () => {
          if (waited) return;
          clearTimeout(give);
          settleNoResponse();
        });
      });

      try {
        // 刻意不带 jsonrpc / token 字段：hook-serve 协议不含这两样。
        // id 恒为 1 —— 它只是协议要求的字段，不用于配对（每进程只有一个请求）。
        child.stdin?.write(encodeFrame({ id: 1, method, params }));
      } catch {
        this.noteFailure("写入请求帧失败（stdin 已关）");
        finish({ ok: false, reason: "dead" } as CallResult<T>);
      }
    });
  }

  // noteFailure 累计失败并决定是否进入冷却。
  //
  // 熔断在 per-call 下**比常驻版更要紧**：per-call 每轮都 spawn，二进制缺失会让每轮都
  // 失败，熔断是唯一的止血手段。
  //
  // 冷却要**显式告警**而不静默失败：降级还在跑（保留上一轮的块），用户看到的现象只是
  // 「规范好像没生效」，没人知道原因。
  //
  // 告警措辞必须覆盖两类失败：spawn 失败（桥起不来）与超时（桥起来了但不回话）。只写
  // 「无法启动」的话，超时熔断会打出一条与真实故障相反的日志（同 plugins/opencode/src/plugin.ts）。
  private noteFailure(reason: string): void {
    this.failures += 1;
    this.lastFailure = reason;
    if (this.failures < MAX_SPAWN_FAILURES) return;
    this.cooldownUntil = Date.now() + RETRY_COOLDOWN_MS;
    this.failures = 0;
    const binary = locateSpecruneBinary(this.root, this.sources);
    process.stderr.write(
      `[specrune] 警告：已连续 ${MAX_SPAWN_FAILURES} 次没能应答（本轮原因：${reason}），接下来 ` +
        `${Math.round(RETRY_COOLDOWN_MS / 1000)} 秒内不再重试，规范注入降级为「跳过/微缓存」。\n` +
        `  排查：① 当前解析到 \`${binary.command}\`，先确认它能跑（可用 SPECRUNE_BIN 指定绝对路径）；\n` +
        `        ② 手动执行 \`${binary.command} hook-serve\` 看前台报错；\n` +
        `        ③ 若能启动但经常超时，用 SPECRUNE_PLUGIN_DEBUG=1 看总耗时与预算，再决定调预算还是剪 git 采集。\n`,
    );
  }

  // noteSuccess 清零连续失败计数。
  //
  // 熔断要判的是「**连续**失败」。超时是瞬时故障（机器某刻繁忙、git 探测偶尔挂起），若成功
  // 不重置，偶发超时会在长会话里攒满三次、把一条基本健康的桥打进冷却——而告警写的是
  // 「连续 3 次」，与事实相反。成功后清零，真正卡死的桥照样在三次后冷却。
  private noteSuccess(): void {
    this.failures = 0;
  }
}

interface PiContext {
  cwd?: string;
  isProjectTrusted?: () => boolean;
  signal?: AbortSignal;
  ui?: { notify?: (message: string, level?: string) => void };
  // pi 的扩展上下文**没有** sessionId 字段，会话标识只有这一个入口。
  // 声明 sessionId 会让「宿主到底给没给」永远测不出来（假宿主自带该字段）。
  sessionManager?: {
    getSessionId?: () => string | null | undefined;
    getHeader?: () => { parentSession?: string } | null | undefined;
  };
}

interface PiApi {
  events?: {
    emit?: (channel: string, data: unknown) => void;
    on?: (channel: string, handler: (data: unknown) => void) => () => void;
  };
  on?: (
    event: string,
    handler: (event: unknown, ctx?: PiContext) => unknown,
  ) => void;
  getActiveTools?: () => string[];
}

/**
 * 从起始目录向上找到第一个含 `.specrune/` 的目录。
 *
 * `.specrune` 必须是**目录**才认。同名文件不是项目标记；接受它会让解析
 * 停在一个并不含任何工作流的位置，之后所有路径都偏。
 */
function findRoot(start: string): string {
  const origin = resolve(start);
  let cur = origin;
  for (;;) {
    const marker = join(cur, ".specrune");
    try {
      if (existsSync(marker) && statSync(marker).isDirectory()) return cur;
    } catch {
      // 权限问题按「这里没有标记」处理，继续向上找。
    }
    const parent = dirname(cur);
    if (parent === cur) return origin;
    cur = parent;
  }
}

/**
 * 用会话工作目录解析根，而不是进程启动目录。
 *
 * 在 pi-web / RPC / 多项目宿主里，两者并不相同——用进程 cwd 会让
 * `.pi/agents/` 的查找落到错误的项目上，或者干脆找不到。
 */
function resolveRoot(ctx?: PiContext): string {
  return findRoot(ctx?.cwd || process.cwd());
}

function isSpecruneProject(root: string): boolean {
  try {
    const marker = join(root, ".specrune");
    return existsSync(marker) && statSync(marker).isDirectory();
  } catch {
    return false;
  }
}

/**
 * 项目级禁用判定，与 Go 侧 specrune.ProjectDisabled 同判据：
 * 没有 `.specrune/`（非项目）或根目录存在 `.specrune-disabled`（显式禁用）。
 *
 * 标记只关闭自动注入与扩展 hook；显式 CLI 命令不受影响。
 */
function projectDisabled(root: string): boolean {
  if (!isSpecruneProject(root)) return true;
  return existsSync(join(root, ".specrune-disabled"));
}

const KEY_FIELDS = [
  "sessionId",
  "session_id",
  "sessionID",
  "contextId",
  "context_id",
  "conversationId",
];

/** 在嵌套对象里按字段名捞出第一个非空字符串。 */
function lookup(value: unknown, depth = 0): string | null {
  if (depth > 3 || !value || typeof value !== "object") return null;
  const obj = value as Record<string, unknown>;
  for (const k of KEY_FIELDS) {
    const v = obj[k];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  for (const nested of ["session", "context", "input", "properties", "event"]) {
    const found = lookup(obj[nested], depth + 1);
    if (found) return found;
  }
  return null;
}

let fallbackKey: string | null = null;

/**
 * 从宿主读会话标识。
 *
 * pi 只提供 `ctx.sessionManager.getSessionId()` 一个入口；读失败或读到空值
 * 都返回 null，交给调用方决定退化，不在这里猜。
 */
function hostSessionKey(ctx?: PiContext): string | null {
  let id: string | null | undefined;
  try {
    id = ctx?.sessionManager?.getSessionId?.();
  } catch (err) {
    console.warn("[specrune] 读取宿主会话标识失败，按无身份继续:", err);
    return null;
  }
  if (typeof id !== "string") return null;
  const trimmed = id.trim();
  if (!trimmed) return null;
  // 前缀让 Go 侧 platformFromContextKey 认成 pi 平台；裸 uuid 会退化成 "session"。
  return `pi_${trimmed}`;
}

/**
 * 解析会话标识。
 *
 * 优先宿主权威 id；拿不到才退化成一个进程级标识，并且**明确知道这是退化的**：
 * 多窗口并行时进程级标识会把两个会话认成同一个，重启即丢绑定。上游用
 * #549 / #608 / #511 / #415 四个缺陷证明了按「候选文件数量」猜会话是有害的，
 * 所以这里不猜，只记录。
 */
function getKey(event: unknown, ctx?: PiContext): string {
  const fromHost = hostSessionKey(ctx);
  if (fromHost) return fromHost;
  const fromEvent = lookup(event);
  if (fromEvent) return fromEvent;
  const fromCtx = lookup(ctx);
  if (fromCtx) return fromCtx;
  // 变量名必须与 Go 侧权威名一致（specrune.EnvContextID）。
  // 改名时同步守护测试 TestPiExtensionSessionBridge。
  const fromEnv = (process.env.SPECRUNE_CONTEXT_ID || "").trim();
  if (fromEnv) return fromEnv;
  if (!fallbackKey) {
    fallbackKey = `pi_process_${process.pid}`;
    console.warn(
      "[specrune] 宿主未提供会话标识，退化为进程级身份（重启后任务绑定会丢）:",
      fallbackKey,
    );
  }
  return fallbackKey;
}

/**
 * 旧宿主缺少信任接口或会话头时保留原注入行为。工作流回执要求两项均可核实。
 */
function projectTrusted(ctx?: PiContext): boolean | undefined {
  try {
    if (ctx?.isProjectTrusted) return ctx.isProjectTrusted() === true;
  } catch {
    return false;
  }
}

function isChildSession(ctx?: PiContext): boolean | undefined {
  try {
    const header = ctx?.sessionManager?.getHeader?.();
    if (!header || typeof header !== "object") return undefined;
    return !!header.parentSession;
  } catch {
    console.warn("[specrune] 读取会话头失败，保留原注入并跳过工作流回执。");
    return undefined;
  }
}

// shell 引号（tool_call 注入会话标识用）

function shellQuote(v: string): string {
  return `'${v.replace(/'/g, `'\\''`)}'`;
}

function psQuote(v: string): string {
  // PowerShell 单引号字面量：内部单引号只能双写转义，不支持 POSIX 的
  // 跨引号拼接。会话 id 通常不含单引号，但桥接代码不能赌这一点。
  return `'${v.replace(/'/g, "''")}'`;
}

function hasContextExport(cmd: string): boolean {
  // 整串匹配，而不是只看行首：`cd x && export SPECRUNE_CONTEXT_ID=…` 这类写法
  // 也要认出来，否则会被再前缀一层（会话标识被覆盖是本函数要防的唯一后果）。
  // 单条正则同时覆盖 POSIX（`export X=` / `X=` / `env … X=`）与 PowerShell
  // （`$env:X =`，等号前可有空白）。
  return /SPECRUNE_CONTEXT_ID\s*=/.test(cmd);
}

// 按「会话 + 项目根」做键。一个会话的生命周期里 cwd 可能变化（项目切换、
// 多项目宿主），只按会话键会让 A 项目的上下文泄进 B 项目。
// 上限是硬性的：未发 session_shutdown 的宿主（RPC / 长期进程）否则会无界增长。
const CACHE_LIMIT = 16;
const autoUpdateNoticeSeen = new Map<string, string>(); // root -> 已提示的状态指纹

function boundedSet(map: Map<string, string>, key: string, value: string): void {
  if (map.has(key)) map.delete(key);
  map.set(key, value);
  while (map.size > CACHE_LIMIT) {
    const oldest = map.keys().next().value;
    if (oldest === undefined) break;
    map.delete(oldest);
  }
}

function scopedKey(key: string, root: string): string {
  return `${key}::${root}`;
}

interface BridgeResponse {
  id?: number;
  protocol?: number;
  error?: string;
  workflowReceipts?: number;
  text?: string;
}

async function fetchContext(bridge: HookBridge, key: string, mode: string) {
  const res = await bridge.call<BridgeResponse>(
    "session.context",
    { repoRoot: bridge.root, mode, contextKey: key },
  );
  const frame = res.ok ? res.value : undefined;
  return {
    text: typeof frame?.text === "string" ? frame.text : null,
    receipts: frame?.id === 1 && frame.protocol === 1 && frame.workflowReceipts === 1 && frame.error === undefined,
  };
}

/**
 * 取本轮用户 prompt —— `prompt_injection.skip_keyword` 逃生口的数据来源。
 *
 * 取值来源是 `before_agent_start` 事件载荷自带的 `prompt` 字段，与 OpenCode 侧
 * 另开 `session/prompt` 钩子缓存 `lastPrompt`（`plugins/opencode/src/plugin.ts` 的
 * `stashPrompt`）不同：那边注入发生在 `session/context` 钩子里、而 prompt 由另一个
 * 事件送达，两处不同源才需要缓存；Pi 的逐轮注入就发生在带 prompt 的这个事件内，
 * 当场取当场用，少一份状态也少一份上限。
 *
 * **不得传空串充数**：`ShouldSkipBreadcrumb("", kw)` 恒为 false（`workflow.go` 的
 * `strings.Index("", kw)` = -1），传 "" 等于把「逃生口静默失效」换一种写法继续留着。
 * 宿主确实没给 prompt 时返回 `undefined`，让该键不进 JSON——此时不跳过是正确默认
 * （没有 prompt 可匹配），而 Go 侧对缺失与空串的处理本就一致。
 */
function currentPrompt(event: unknown): string | undefined {
  const raw = (event as { prompt?: unknown } | undefined)?.prompt;
  if (typeof raw === "string") return raw;
  const text = (raw as { text?: unknown } | undefined)?.text;
  return typeof text === "string" ? text : undefined;
}

/** 取逐轮面包屑；桥不可用时返回 null（调用方降级）。空块（skipped）返回 ""。 */
async function fetchBreadcrumb(bridge: HookBridge, key: string, prompt?: string): Promise<string | null> {
  const res = await bridge.call<{ block?: string }>(
    "workflow.state",
    // prompt 为 undefined 时 JSON.stringify 直接丢掉该键，Go 侧零值 ""——
    // 与「宿主没给 prompt」这一事实一致，不用哨兵值冒充。
    { repoRoot: bridge.root, contextKey: key, prompt },
  );
  if (res.ok) return res.value?.block ?? "";
  return null;
}

interface AutoUpdateFile {
  lastCheckedVersion?: unknown;
  result?: unknown;
  plugins?: unknown;
  skipped?: unknown;
}

interface AutoUpdateNotice {
  fingerprint: string;
  text: string;
}

/**
 * 统计本次真正启动的插件安装器。
 *
 * `started` 不能只看「有 plugins」：安装器缺失 / spawn 失败的条目也在数组里，
 * 但状态是 skipped/failed，宣称「宿主插件将在后台更新」是在说反话。`completed`
 * 则相反——它必须保留「本次启动过插件」这个事实，否则插件更新后的重启提醒会丢。
 */
function autoUpdatePluginProgress(state: AutoUpdateFile): { started: number; pending: number } {
  const entries = Array.isArray(state.plugins) ? state.plugins : [];
  let started = 0;
  for (const item of entries) {
    if ((item as { status?: unknown } | undefined)?.status === "started") started += 1;
  }
  return { started, pending: entries.length - started };
}

/**
 * 从状态对象构造提示；不读环境、不写 seen（纯函数，行为可直接执行）。
 *
 * `skipped` 覆盖安装器缺失、exe 获取失败与 spawn 失败，因此不能固定说
 * 「未找到安装器」；手工命令只渲染 Go 侧生成的白名单形状。
 */
function buildAutoUpdateNotice(state: AutoUpdateFile): AutoUpdateNotice | undefined {
  const version = typeof state.lastCheckedVersion === "string" ? state.lastCheckedVersion : "";
  const result = typeof state.result === "string" ? state.result : "";
  if (!version || result === "disabled") return undefined;

  const plugins = autoUpdatePluginProgress(state);
  let line = "";
  if (result === "started") {
    if (plugins.started > 0) {
      const scope =
        plugins.pending > 0
          ? "项目骨架与部分宿主插件将在后台更新；其余宿主插件需手动处理。"
          : "项目骨架与宿主插件将在后台更新。";
      line = `自动升级已启动（CLI ${version}）：${scope}宿主插件更新后需重启宿主生效。`;
    } else {
      line = `自动升级已启动（CLI ${version}）：项目骨架将在后台更新，不会覆盖你改过的文件。`;
    }
  } else if (result === "completed") {
    line =
      plugins.started > 0
        ? `自动升级已完成（CLI ${version}）。宿主插件更新后需重启宿主生效。`
        : `自动升级已完成（CLI ${version}）。`;
  } else if (result === "failed") {
    line = `自动升级失败（CLI ${version}），本轮不受影响；详见 .specrune/.state/auto-update.log。`;
  } else if (result === "skipped") {
    line = `自动升级未执行（CLI ${version}），原因与命令详见 .specrune/.state/auto-update.log。`;
  } else {
    return undefined;
  }

  const manual = autoUpdateManualCommands(state);
  if (manual.length > 0) line += ` 手动执行: ${manual.join("；")}`;
  return { fingerprint: `${version}|${result}`, text: `SpecRune ${line}` };
}

function autoUpdateManualCommands(state: AutoUpdateFile): string[] {
  const out: string[] = [];
  for (const item of Array.isArray(state.skipped) ? state.skipped : []) {
    const command = (item as { command?: unknown } | undefined)?.command;
    if (typeof command !== "string") continue;
    if (command.length > AUTO_UPDATE_COMMAND_MAX || !AUTO_UPDATE_COMMAND.test(command)) continue;
    if (/[\u0000-\u001f\u007f]/.test(command)) continue;
    out.push(command);
    if (out.length >= AUTO_UPDATE_COMMAND_LIMIT) break;
  }
  return [...new Set(out)];
}

/**
 * 读 `.specrune/.state/auto-update.json`，返回给易变段的一行提示。
 *
 * hook-serve 已经完成检测与 spawn；扩展只负责把结果说给用户，不执行升级。
 * 同一 root + 同一状态只提示一次，避免长会话重复；读不到/读坏了静默跳过。
 * `SPECRUNE_AUTO_UPDATE=0` 是全局关闭开关，提示也一并停掉（与 Go 侧触发点一致）。
 *
 * 计算阶段不写 seen：调用方只有在消息真正追加后才 markAutoUpdateNoticeSeen，
 * 否则桥不可用、提示未送达时这一条会永久丢失。
 */
function autoUpdateNotice(root: string): AutoUpdateNotice | undefined {
  if (process.env["SPECRUNE_AUTO_UPDATE"] === "0") return undefined;
  try {
    const state = JSON.parse(
      readFileSync(join(root, ...AUTO_UPDATE_STATE_REL), "utf8"),
    ) as AutoUpdateFile;
    const notice = buildAutoUpdateNotice(state);
    if (!notice) return undefined;
    return autoUpdateNoticeSeen.get(root) === notice.fingerprint ? undefined : notice;
  } catch {
    return undefined;
  }
}

function markAutoUpdateNoticeSeen(root: string, fingerprint: string): void {
  if (autoUpdateNoticeSeen.size >= AUTO_UPDATE_NOTICE_LIMIT) {
    const oldest = autoUpdateNoticeSeen.keys().next();
    if (!oldest.done) autoUpdateNoticeSeen.delete(oldest.value);
  }
  autoUpdateNoticeSeen.set(root, fingerprint);
}

/** 本会话可用的子代理派发工具名；没有则 undefined。 */
function detectDelegateTool(pi: PiApi): string | undefined {
  let active: unknown[];
  try {
    active = pi.getActiveTools?.() || [];
  } catch {
    // 取不到活动工具集就当作「没有派发能力」：宁可不派发，也不把一个不存在的工具
    // 写进 prompt。
    return undefined;
  }
  // 宿主也可能给对象列表（`{name, …}`）。只认字符串会把「有工具」读成「没工具」，
  // 而这条判定的错向代价不对称：漏判让模型以为只能就地做，误判让它调一个不存在的工具。
  const names = new Set(
    active.map((t) =>
      typeof t === "string" ? t : (t as { name?: unknown } | null)?.name,
    ),
  );
  return DELEGATE_TOOL_HINTS.find((name) => names.has(name));
}

/**
 * 派发指引。
 *
 * 措辞须与 workflow 模板、brainstorm skill 语义一致。
 *
 * 两种宿主面差别很大，不能一句话带过：
 * pi-subagents 家族从 `.pi/agents/<type>.md` 加载角色定义，直接传角色名即可；
 * billion-context 的 acp_delegate 用的是它自己的固定角色（worker/reviewer/researcher…），
 * 不读 `.pi/agents`——所以指引里得给出映射表，并让子代理自己先读角色定义。
 */
function dispatchBrief(tool: string | undefined): string {
  if (!tool) {
    return [
      "SpecRune workflow dispatch: this session has no sub-agent dispatch tool.",
      "Do implementation / review / investigation inline and say so in the report; never claim a sub-agent ran.",
    ].join("\n");
  }
  const trigger =
    "Dispatch investigation to the research role when the reading spans five or more files, the answers live outside the repository yet affect requirements, or the reading itself would crowd out the main session's context.";
  const logistics = [
    "Split an oversized investigation into smaller questions, one research dispatch each; they may run in parallel.",
    "Before each research dispatch, run `specrune dispatch <slug>` to record the handed-in inputs as a dispatch slip (.dispatch/<slug>.json) — the ledger the report's evidence card answers to. Without a bound task, pass `--task <ref>` instead.",
    "Use a fan-out read-only check for large non-inline changes only when the host can truly run two sub-agents concurrently: dispatch one requirements lens and one engineering lens against the same frozen diff and round, assign every existing open/fixed finding to exactly one lens, and tell both they must not edit files or write review.md. Otherwise use one check; never run parallel implement or writable checks on the same task.",
    "Name any main-session skill the sub-agent needs in the prompt; the role skill is loaded by its role definition.",
    "When the dispatch comes back failed or timed out, read whatever artifacts it produced and relay the outcome as it is; an unfinished check is never a pass.",
  ];
  if (tool === "acp_delegate") {
    const readRole = (file: string, role: string) =>
      `"Read ${file} and follow it as your role definition, then run \`specrune context compile --role ${role} --task <task ref> --json\` and read its context field."`;
    return [
      "SpecRune workflow dispatch — this session's dispatch tool is `acp_delegate` (billion-context). It has its own fixed roles and does not read .pi/agents, so map SpecRune roles onto it and make the child read its role definition (project install: `.pi/agents/specrune-*.md`; global install: `~/.pi/agent/agents/specrune-*.md`):",
      `- implementation → \`agent: "worker"\` + ${readRole(".pi/agents/specrune-implement.md", "implement")}`,
      `- review → \`agent: "reviewer"\` + ${readRole(".pi/agents/specrune-check.md", "check")}`,
      `- investigation → \`agent: "researcher"\` + ${readRole(".pi/agents/specrune-research.md", "research")}`,
      trigger,
      "Pass the exact task ref; do not paste file contents into the task — the child reads the files itself.",
      ...logistics,
    ].join("\n");
  }
  return [
    `SpecRune workflow dispatch — this session's dispatch tool is \`${tool}\`. Pass the SpecRune agent name as the agent/type so the host loads its definition: specrune-implement (implementation), specrune-check (review), specrune-research (investigation).`,
    "The definition tells the child to compile its own curated context, so pass the exact task ref and do not paste file contents.",
    trigger,
    ...logistics,
  ].join("\n");
}

interface ReceiptSession {
  repoRoot: string;
  contextKey: string;
}

type Receipt =
  | { kind: "active" | "stop" }
  | { kind: "begin"; action: "tool"; operation: string }
  | { kind: "end"; operation: string; outcome: ReturnType<typeof toolOutcome> };

interface ToolEvent {
  toolCallId?: string;
  toolName?: string;
  durationMs?: number;
  isError?: boolean;
  result?: { content?: unknown; isError?: boolean };
}

function toolOutcome(event: ToolEvent, aborted: boolean) {
  if (aborted) return "canceled";
  if (event.isError === true || event.result?.isError === true) return "failed";
  // Pi 在参数校验、阻止执行之前就发送 start，只有实际执行过的 end 才带耗时。
  if (event.isError === false && Array.isArray(event.result?.content) &&
      typeof event.durationMs === "number" && Number.isFinite(event.durationMs) && event.durationMs >= 0) return "succeeded";
  return "unknown";
}

interface ToolOperation {
  name: string;
  operation: string;
  signal?: AbortSignal;
  accepted: Promise<boolean>;
}

interface WorkflowRun {
  session: ReceiptSession;
  salt: Buffer;
  tools: Map<string, ToolOperation | null>;
}

export default function specruneExtension(pi: PiApi): void {
  // 工厂没有会话 cwd，项目启用和信任判定留给事件回调。Pi 的各入口共用
  // 同一轮加载的同步总线，首个入口注册回调，后续入口只补充受管安装信息。
  const channel = "specrune:extension";
  const source = { entry: fileURLToPath(import.meta.url), bundled: BUNDLED_SPECRUNE };
  const claim = { taken: false, source };
  pi.events?.emit?.(channel, claim);
  if (claim.taken) return;
  const sources: ExtensionSource[] = [source];
  const release = pi.events?.on?.(channel, (probe) => {
    if (!probe || typeof probe !== "object") return;
    const other = probe as typeof claim;
    other.taken = true;
    if (typeof other.source?.entry === "string" && typeof other.source.bundled === "string") {
      sources.push(other.source);
    }
  });

  // 冷却只作用于当前宿主和项目，回执失败也不能影响注入。
  let contextBridge: HookBridge | undefined;
  let receiptBridge: HookBridge | undefined;
  const stableCache = new Map<string, string>();
  const lastTurn = new Map<string, string>();
  let session: { root: string; key: string | null; child?: boolean; receipts: boolean } | null | undefined;
  let run: WorkflowRun | undefined;

  async function record(session: ReceiptSession, receipt: Receipt): Promise<boolean> {
    if (receiptBridge?.root !== session.repoRoot) receiptBridge = new HookBridge(session.repoRoot, sources);
    const res = await receiptBridge.call<BridgeResponse>("workflow.record", { ...session, ...receipt });
    return res.ok && res.value?.id === 1 && res.value.protocol === 1 && res.value.error === undefined;
  }

  function matchesSession(ctx?: PiContext): boolean {
    // 旧宿主可能没有 session_start。保留旧注入，不把兜底键用于回执。
    if (session === undefined) return true;
    return !!session && session.key === hostSessionKey(ctx) && session.root === resolveRoot(ctx);
  }

  function canReport(ctx?: PiContext): boolean {
    return !!session?.key && !session.key.startsWith("pi_process_") &&
      session.child === false && isChildSession(ctx) === false &&
      projectTrusted(ctx) === true && !!ctx?.cwd && isAbsolute(ctx.cwd) &&
      !projectDisabled(session.root);
  }

  function currentRun(ctx?: PiContext): WorkflowRun | undefined {
    if (!run || !matchesSession(ctx)) return undefined;
    if (!canReport(ctx)) run = undefined;
    return run;
  }

  async function stop(ctx?: PiContext): Promise<void> {
    if (!session || !matchesSession(ctx)) return;
    session.receipts = false;
    const current = run;
    run = undefined;
    if (current && canReport(ctx)) await record(current.session, { kind: "stop" });
  }

  pi.on?.("session_start", (_event, ctx) => {
    const root = resolveRoot(ctx);
    if (projectTrusted(ctx) === false || projectDisabled(root)) {
      run = undefined;
      session = null;
      return;
    }
    const key = hostSessionKey(ctx);
    const child = isChildSession(ctx);
    if (session?.root === root && session.key === key && session.child === child) return;
    run = undefined;
    session = { root, key, child, receipts: false };
    if (child) return;
    const delegateTool = detectDelegateTool(pi);
    ctx?.ui?.notify?.(
      delegateTool
        ? `SpecRune project context is available. Dispatch implement / check / research work with ${delegateTool}.`
        : "SpecRune project context is available. No sub-agent dispatch tool in this session: run implement / check / research work inline and say so in the report.",
      "info",
    );
    return undefined;
  });

  pi.on?.("session_shutdown", (_event, ctx) => {
    if (session && ctx && !matchesSession(ctx)) return;
    const stopped = stop(ctx);
    run = undefined;
    session = null;
    release?.();
    stableCache.clear();
    lastTurn.clear();
    autoUpdateNoticeSeen.clear();
    return stopped;
  });

  // before_agent_start 后准备消息仍可能失败。只由真正的 agent_start 开启活动，
  // 自动重试中的 agent_end 不代表结束，最终的 agent_settled 才关闭。
  pi.on?.("agent_start", async (_event, ctx) => {
    if (run || !session?.receipts || !session.key || !matchesSession(ctx)) return;
    session.receipts = false;
    if (!canReport(ctx) || ctx?.signal?.aborted) return;
    const current: WorkflowRun = {
      session: { repoRoot: session.root, contextKey: session.key },
      salt: randomBytes(16),
      tools: new Map(),
    };
    run = current;
    const accepted = await record(current.session, { kind: "active" });
    if (!accepted && run === current) run = undefined;
  });

  pi.on?.("agent_settled", (_event, ctx) => stop(ctx));

  pi.on?.("tool_execution_start", async (event, ctx) => {
    const current = currentRun(ctx);
    if (!current || ctx?.signal?.aborted) return;
    const { toolCallId: id, toolName: name } = event as ToolEvent;
    if (typeof id !== "string" || !id || typeof name !== "string" || !name || current.tools.has(id)) return;
    // 同一次运行中记住已结束和乱序的 ID。下次运行使用新盐，避免重用工具 ID 时误配。
    const operation = createHash("sha256").update(current.salt).update(id).digest("hex").slice(0, 32);
    const accepted = record(current.session, { kind: "begin", action: "tool", operation });
    current.tools.set(id, { name, operation, signal: ctx?.signal, accepted });
    await accepted;
  });

  pi.on?.("tool_execution_end", async (event, ctx) => {
    const current = currentRun(ctx);
    if (!current) return;
    const end = event as ToolEvent;
    const id = end.toolCallId;
    if (typeof id !== "string" || !id) return;
    const tool = current.tools.get(id);
    current.tools.set(id, null);
    if (!tool || tool.name !== end.toolName) return;
    if (!(await tool.accepted) || currentRun(ctx) !== current) return;
    const outcome = toolOutcome(end, !!(tool.signal?.aborted || ctx?.signal?.aborted));
    await record(current.session, { kind: "end", operation: tool.operation, outcome });
  });

  /**
   * 逐轮注入。
   *
   * 稳定内容写进 pi 的结构化 prompt 段（systemPromptOptions.sections）：pi 会
   * 按段名包标签、只在变化时向 transcript 追补 delta，前缀缓存因此天然安全。返回 systemPrompt 是「整体替换该 run 的 prompt」的重手段，
   * 只在老宿主没有 sections 时才退化为它。
   * 逐轮变化的易变项与面包屑走 append-only 消息，变化时才追加。
   */
  pi.on?.("before_agent_start", async (event, ctx) => {
    if (projectTrusted(ctx) === false || !matchesSession(ctx) || session?.child) return;
    const started = session;
    if (started) started.receipts = false;
    const root = resolveRoot(ctx);
    if (projectDisabled(root)) return undefined;
    if (contextBridge?.root !== root) contextBridge = new HookBridge(root, sources);
    const bridge = contextBridge;
    const stillCurrent = () => started === session && projectTrusted(ctx) !== false &&
      matchesSession(ctx) && !projectDisabled(root);

    const key = getKey(event, ctx);
    const scoped = scopedKey(key, root);

    // ① 稳定段：每「会话 + 根」只算一次，进结构化 prompt 段。
    let stable = stableCache.get(scoped);
    if (stable === undefined) {
      const { text: fetched } = await fetchContext(bridge, key, "stable");
      if (!stillCurrent()) return;
      if (fetched !== null) {
        stable = fetched;
        boundedSet(stableCache, scoped, stable);
        debug(`注入 STABLE ${Buffer.byteLength(stable, "utf8")} 字节 session=${key}`);
      } else {
        // stable 为 undefined 即微缓存本就没命中，没有可回退的东西——如实记跳过。
        // 「没注入」与「注入了但内容为空」在宿主日志里必须能被区分。
        debug("跳过 STABLE：桥不可用（本轮无微缓存）");
      }
    } else {
      // 缓存命中是逐轮注入的**常态**（第一轮之后每轮都走这里）。不打这行的话，
      // 开了 SPECRUNE_PLUGIN_DEBUG 的第二轮起日志里只有易变段——外部会读成
      // 「稳定段没注入」（与 OpenCode 侧
      // plugin.ts 的「注入 STABLE 微缓存」对齐）。
      debug(`注入 STABLE 微缓存 ${Buffer.byteLength(stable, "utf8")} 字节 session=${key}`);
    }

    // ② 易变段 + 面包屑：逐轮取，变化时才作为 append-only 消息送达。
    let message:
      | { customType: string; content: string; display: boolean }
      | undefined;
    const { text: volatile, receipts } = await fetchContext(bridge, key, "volatile");
    if (!stillCurrent()) return;
    const breadcrumb = await fetchBreadcrumb(bridge, key, currentPrompt(event));
    if (!stillCurrent()) return;
    // 每轮只信任本次易变段的协商结果，不能复用稳定段微缓存里的旧能力。
    if (started) {
      started.receipts = receipts && started.key === key && canReport(ctx);
      if (!started.receipts) run = undefined;
    }
    // 自动升级提示是易变内容：只进 append-only 消息，绝不进 systemPromptOptions.sections。
    // 两者都为 null 表示桥不可用：保留上一次的块，本轮不追加、不阻塞。per-call 之下没有「重起」这个动作——下一次调用本来就是另一个
    // 全新子进程（冷却期内除外）。
    if (volatile !== null || breadcrumb !== null) {
      // 只在真正有投递机会时读提示：桥不可用的轮次不标记 seen，下一轮还能送达。
      const autoUpdate = autoUpdateNotice(root);
      const combined = [breadcrumb, volatile, autoUpdate?.text]
        .filter((s): s is string => !!s && s.trim().length > 0)
        .join("\n\n");
      if (combined && combined !== lastTurn.get(scoped)) {
        boundedSet(lastTurn, scoped, combined);
        message = {
          customType: RUNTIME_CONTEXT_TYPE,
          content: `${INJECTION_SENTINEL}\n${combined}`,
          display: false,
        };
        // 消息真正追加后才标记已读。
        if (autoUpdate) markAutoUpdateNoticeSeen(root, autoUpdate.fingerprint);
        const hasCrumb = !!breadcrumb && breadcrumb.trim().length > 0;
        debug(`注入易变段 ${Buffer.byteLength(combined, "utf8")} 字节（面包屑 ${hasCrumb ? "有" : "无"}）`);
      } else if (combined) {
        // append-only 的正常结果：与上一轮逐字节相同就不重复送达。
        // 这不是降级，如实记成「未变化」而不是「跳过」，免得被误读成故障。
        debug("易变段未变化：与上一轮逐字节相同，按 append-only 不重复送达");
      } else {
        debug("跳过易变段：桥返回空段");
      }
    } else {
      debug("跳过易变段：桥不可用（保留上一轮的块，不阻塞本轮）");
    }

    // ③ 派发指引：点名本会话实际可用的工具，或明说没有（不假装有）。
    const dispatch = dispatchBrief(detectDelegateTool(pi));

    const options = (
      event as
        | { systemPromptOptions?: { sections?: Record<string, string> } }
        | undefined
    )?.systemPromptOptions;
    if (options?.sections) {
      if (stable) options.sections["specrune-context"] = `${INJECTION_SENTINEL}\n${stable}`;
      options.sections[DISPATCH_SECTION] = dispatch;
      return message ? { message } : undefined;
    }

    // 老宿主没有 systemPromptOptions：退化为整体替换该 run 的 prompt。
    // 拿不到当前 prompt 就不能返回 systemPrompt——那是「整体替换」，会把宿主自己的
    // system prompt 清成只剩这两段。宁可只投消息，也不能删掉宿主的指令。
    const current = String(
      (event as { systemPrompt?: string } | undefined)?.systemPrompt || "",
    );
    if (!current) return message ? { message } : undefined;
    return {
      message,
      systemPrompt: [current, stable && `${INJECTION_SENTINEL}\n${stable}`, dispatch]
        .filter(Boolean)
        .join("\n\n"),
    };
  });

  /**
   * 给 shell 命令带上会话标识。
   *
   * 宿主把会话 id 交给钩子，却不交给钩子派生出的 shell 子进程。没有这一步，
   * AI 派生的 `specrune task start/finish` 拿不到身份，只能降级——不写
   * / 清不掉会话指针。
   *
   * 必须同时拦两个 shell 工具：POSIX 上是 `bash`，Windows 上是
   * `powershell`（pi 的 ToolName 联合类型里两者并存）。注入语法与引号
   * 转义按目标 shell 分别处理，变量名用 Go 侧权威名 SPECRUNE_CONTEXT_ID。
   * 这是身份通道而非工作流注入，子会话里同样保留。
   */
  pi.on?.("tool_call", (event, ctx) => {
    if (projectTrusted(ctx) === false || !matchesSession(ctx) || projectDisabled(resolveRoot(ctx))) return;
    const ev = event as
      | { toolName?: string; input?: Record<string, unknown> }
      | undefined;
    if (!ev || !ev.input) return undefined;
    const command = ev.input.command;
    if (typeof command !== "string" || hasContextExport(command)) return undefined;
    if (ev.toolName === "bash") {
      ev.input.command = `export SPECRUNE_CONTEXT_ID=${shellQuote(getKey(event, ctx))}; ${command}`;
    } else if (ev.toolName === "powershell") {
      ev.input.command = `$env:SPECRUNE_CONTEXT_ID = ${psQuote(getKey(event, ctx))}; ${command}`;
    }
    return undefined;
  });

}
