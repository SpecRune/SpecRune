// SpecRune 的 OpenCode v2 宿主插件（由 OpenCode 以 Bun 加载，无编译步骤）。

import path from "node:path";
import { existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { randomBytes } from "node:crypto";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

// npm 全局安装的 Windows bin 只有 specrune.cmd，没有 .exe；spawn 不能直接执行 .cmd。
type BinarySpec = { command: string; viaCmd: boolean };

// findOnPath 在 PATH 里找一个存在的文件；名字自带扩展名，不做 PATHEXT 展开。
// 扫 PATH 而不是 `where`：省一次进程，且宿主启动路径上任何额外进程都要付
// 控制台闪窗与超时的代价。
function findOnPath(name: string): string | undefined {
  const raw = process.env["PATH"] ?? process.env["Path"] ?? "";
  for (const dir of raw.split(path.delimiter)) {
    if (!dir) continue;
    const candidate = path.join(dir, name);
    try {
      if (existsSync(candidate) && statSync(candidate).isFile()) return candidate;
    } catch {
      // 单个坏目录项不该让整条 PATH 解析失败。
    }
  }
  return undefined;
}

// npm 平台包映射表：出处是 npm/cli/lib/platforms.cjs（installer-core 直接 import 它）。
// 运行时不能直接 import：`lib/` 只在 stage 出来的插件包里才存在，仓库内 link 形态的
// 插件是从源码目录加载的，硬 import 会让开发态直接加载失败。所以这里留一张极小的
// 镜像，漂移由 npm/stage.test.mjs 对着 launcher.TARGETS 逐项对账兜住。
const NPM_PLATFORM_PACKAGES: Record<string, string> = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};

// 安装器在落盘前把带引号的占位符替换成整机共享 CLI 的绝对路径，但只对 global
// 安装这样做：project 的插件文件通常随仓库提交，绝对路径换台机器就失效。project
// 安装把路径记在机器本地状态里，见 findProjectStateBinary。
const BUNDLED_SPECRUNE = "__SPECRUNE_BUNDLED_BIN__";

// project 安装的状态文件相对项目根。.specrune/.state/ 已在 .specrune/.gitignore
// 内，不会随项目提交，正好放机器本地路径。
const PROJECT_STATE_REL = [".specrune", ".state", "plugins", "opencode.json"];

// hook-serve 写入的自动升级状态；插件只读，路径与 Go 侧 autoUpdateStatePath 一致。
const AUTO_UPDATE_STATE_REL = [".specrune", ".state", "auto-update.json"];
const AUTO_UPDATE_NOTICE_LIMIT = 16;
// 状态文件在项目目录内，内容不可信：手工命令只接受 Go 侧生成的精确形状
// （`specrune update --yes` / `npx --yes specrune-<包名>@<版本> install|uninstall
// --scope project --dir <root>`），并限制长度与字符。任意追加文本、超长行都不会进入易变段。
const AUTO_UPDATE_COMMAND =
  /^(?:specrune update --yes|npx --yes specrune-[a-z0-9-]+@[0-9A-Za-z][0-9A-Za-z.+-]* (?:install|uninstall) --scope project --dir .+)$/;
const AUTO_UPDATE_COMMAND_MAX = 300;
const AUTO_UPDATE_COMMAND_LIMIT = 4;

// .cmd / .bat 在 Windows 上不能直接 spawn，必须经 cmd.exe 拉起。安装器通常注入
// 原生平台二进制，但 SPECRUNE_BIN 也可能被覆盖成 npm 的 shim，所以按扩展名判定，
// 不能假设某个来源一定是原生可执行文件。
function isCmdShim(command: string): boolean {
  return /\.(?:cmd|bat)$/i.test(command);
}

// findPlatformPackageBinary 沿自身目录向上找 node_modules 里的平台包。
// 用纯 fs 查找而不是 createRequire：插件可能被 Bun 以任意路径加载，纯 fs
// 的向上查找对 npm / pnpm / Bun 的 node_modules 布局都成立。
//
// 每层查两处：npm 提升后的 <dir>/node_modules/<pkg>，以及 npm 因版本冲突
// 塞进 <dir>/node_modules/specrune/node_modules/<pkg> 的嵌套副本。
// 迁移期保留，下个大版本删：插件包不带 specrune 依赖，正常机器上命中前面几档
// （注入的整机共享 CLI / 状态里的 cliPath）就够；留这一档是因为老项目里仍可能
// 躺着按旧契约装的 node_modules/specrune-<os>-<arch>。
function findPlatformPackageBinary(): string | undefined {
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return undefined;
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  for (let dir = path.dirname(fileURLToPath(import.meta.url)); ; dir = path.dirname(dir)) {
    for (const base of [dir, path.join(dir, "node_modules", "specrune")]) {
      const bin = path.join(base, "node_modules", pkg, "bin", binName);
      try {
        if (existsSync(bin) && statSync(bin).isFile()) return bin;
      } catch {
        // 单个坏目录项不该让整条查找失败。
      }
    }
    const parent = path.dirname(dir);
    if (parent === dir) return undefined;
  }
}

// findProjectStateBinary 读 project 安装写入的机器本地状态。插件文件本身是
// 可提交的（保留占位符），cliPath 只存在于 .specrune/.state/ 下；从插件位置
// 向上找最近的 .specrune，命中即读，不越过项目边界去用父项目的状态。
function findProjectStateBinary(): string | undefined {
  for (let dir = path.dirname(fileURLToPath(import.meta.url)); ; dir = path.dirname(dir)) {
    if (existsSync(path.join(dir, ".specrune"))) {
      let cliPath = "";
      try {
        const parsed = JSON.parse(readFileSync(path.join(dir, ...PROJECT_STATE_REL), "utf8")) as {
          cliPath?: unknown;
        };
        if (typeof parsed.cliPath === "string") cliPath = parsed.cliPath;
      } catch {
        return undefined;
      }
      if (cliPath === "" || !existsSync(cliPath)) return undefined;
      try {
        return statSync(cliPath).isFile() ? cliPath : undefined;
      } catch {
        return undefined;
      }
    }
    const parent = path.dirname(dir);
    if (parent === dir) return undefined;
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

// locateSpecruneBinary 定位 specrune 可执行文件。
//
// **PATH 排在注入路径之前是刻意的**。安装期把「哪一份」钉死进状态/注入值时，用户
// 之后换安装方式（scoop、npm -g、自建 bin、新版本）都不会生效，症状是「我明明换了
// 新版本，注入却永远走旧的那份」。PATH 是用户唯一能自己拨动的杆杆，让它有最终
// 话语权；注入值与状态退回「PATH 上没有才用」的兜底位置。
//
// viaCmd 只由扩展名决定：注入档与 npm 档通常是原生平台二进制，但 SPECRUNE_BIN
// 或安装时的覆盖可能指向 .cmd shim，漏判会让 Windows 上的 spawn 直接 EINVAL。
function locateSpecruneBinary(): BinarySpec {
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return { command: fromEnv, viaCmd: isCmdShim(fromEnv) };
  const fromPath = findOnPathBinary();
  if (fromPath) return fromPath;
  // 注入路径可能因用户后来删掉依赖而失效；存在性检查让这种情况自然落到下一档，
  // 而不是每轮 spawn 一个不存在的文件。
  if (BUNDLED_SPECRUNE && !BUNDLED_SPECRUNE.startsWith("__") && existsSync(BUNDLED_SPECRUNE)) {
    return { command: BUNDLED_SPECRUNE, viaCmd: isCmdShim(BUNDLED_SPECRUNE) };
  }
  const fromState = findProjectStateBinary();
  if (fromState) return { command: fromState, viaCmd: isCmdShim(fromState) };
  const viaNpm = findPlatformPackageBinary();
  if (viaNpm) return { command: viaNpm, viaCmd: false };
  if (process.platform !== "win32") return { command: "specrune", viaCmd: false };
  return { command: "specrune.exe", viaCmd: false };
}

// spawnSpecrune 按定位结果起进程：.cmd 必须经 cmd.exe /d /s /c 执行，
// windowsVerbatimArguments 保证路径里的空格不被 Node 的二次转义拆坏。
function spawnSpecrune(
  spec: BinarySpec,
  args: string[],
  options: Parameters<typeof spawn>[2],
): ReturnType<typeof spawn> {
  if (!spec.viaCmd) return spawn(spec.command, args, options);
  const line = [`"${spec.command}"`, ...args].join(" ");
  return spawn(process.env["ComSpec"] || "cmd.exe", ["/d", "/s", "/c", `"${line}"`], {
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

// 拉起失败几乎总是环境性的（二进制不在 PATH、目录不可写、权限不足），重试不会
// 变好，而每次重试都在 Agent 的关键路径上。熔断：连续 3 次失败后冷却 30 秒，期间
// 直接走降级（微缓存 / 跳过注入）。
const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;

// 逐轮上下文走 stdio 帧管道，不走套接字。
//
// 不做套接字直连：stdio 管道在 Node 与 Bun 上行为一致，而套接字直连只有 Bun 可行，
// 两条注入链会因此分叉。
//
// 父子同生共死：不设 detached，子进程绑宿主生命周期，宿主退出即随之退出——detached
// 全局进程倍增那类事故在结构上不可能发生。

const HEADER_END = "\r\n\r\n";

function encodeFrame(obj: unknown): Buffer {
  const payload = Buffer.from(JSON.stringify(obj), "utf8");
  return Buffer.concat([Buffer.from(`Content-Length: ${payload.length}${HEADER_END}`, "utf8"), payload]);
}

// decodeFrame 从缓冲里解出**一帧**。
//
// 返回 undefined 表示半截帧（等更多字节），null 表示头坏了（整条流已废）。
// per-call 下只读一帧，所以解出即返回，不做「扫完整个缓冲里所有帧」。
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

// CallFailure 是一次调用没拿到结果的原因。
//
// "error" 与其它几种性质不同：它意味着桥**应答了**（最常见是「没有活跃任务」），
// 属于正常跳过而不是故障——所以消息要单独带出来。
//
// "budget" 也不是故障：桥按自己的预算主动放弃（退出码见 BUDGET_MISS_EXIT_CODE）。
// 它既不该计入熔断，也不该清零计数。
type CallFailure = "dead" | "timeout" | "error" | "budget";

// CallResult 承载一次调用的结局：结果 / 子进程已死 / 超时 / 对端报错。
// message 只在 reason==="error" 时有值。
type CallResult<T> =
  | { ok: true; value: T }
  | { ok: false; reason: CallFailure; message?: string };

// BRIDGE_FALLBACK_MS 是「等不到响应就降级」的兜底，**不是**决定成败的预算。
//
// 预算档位表只在 Go 侧（`cli/hookserve.go` 按方法查表）：两个宿主共用
// 同一座桥，预算只能有一个来源。TS 侧另写常数会让兜底抢在档位之前把请求掐掉，
// 等于把预算又搬回 TS 侧。
//
// 它必须大于桥的最高档（800ms），只负责「桥已经没了 / 卡住了」这两种情况。
const BRIDGE_FALLBACK_MS = 1_500;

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
// 不做常驻：常驻唯一的收益是省掉重复的 `BuildSessionContext`，而缓存 TTL 1s、每轮只调
// 一次，那个节省从不发生。per-call 后新进程没有状态。
//
// **一次调用只发一帧、只读一帧，所以响应错配在结构上不可能发生**——child 引用、请求表、
// 按 id 配对、存活探测、跨调用的缓冲累积全都不需要，它们都是为常驻服务的。
class HookBridge {
  private failures = 0;
  private cooldownUntil = 0;
  private lastFailure = "";
  private readonly receipts: boolean;

  constructor(receipts = false) {
    this.receipts = receipts;
  }

  // 由核心按实际 cwd 核实 repoRoot，不能用注入根代替宿主目录。
  async record({ repoRoot, contextKey, cwd }: WorkflowSession, kind: "active" | "begin" | "end" | "stop",
               fields: { operation?: string; action?: "tool"; outcome?: string } = {}): Promise<boolean> {
    const res = await this.call<ReceiptFrame>("workflow.record", { repoRoot, contextKey, kind, ...fields }, cwd)
      .catch(() => undefined);
    return !!res?.ok && validFrame(res.value);
  }
  // 微缓存：key = repoRoot|agent → 最近一次成功的稳定段。桥不可用或超时时注入降级用它，
  // Agent 的推理循环不被阻塞。
  //
  // 它**不是加速器**，是失败降级路径，
  // 与「进程内会话上下文缓存」是两回事。
  private cache = new Map<string, string>();

  call<T>(method: string, params: unknown, root: string): Promise<CallResult<T>> {
    if (Date.now() < this.cooldownUntil) {
      // 冷却期内的调用直接返回，但把最近一次失败原因带上：宿主日志里只看得到
      // 「本轮没注入」，看不到为什么，这一行是唯一的线索。
      return Promise.resolve({ ok: false, reason: "dead", message: this.lastFailure } as CallResult<T>);
    }
    return this.exchange<T>(method, params, root);
  }

  // exchange 完成一次「spawn → 发一帧 → 读一帧 → 终止」。
  private exchange<T>(method: string, params: unknown, root: string): Promise<CallResult<T>> {
    return new Promise<CallResult<T>>((resolve) => {
      let child: ReturnType<typeof spawn>;
      let viaCmd = false;
      try {
        const spec = locateSpecruneBinary();
        viaCmd = spec.viaCmd;
        // cwd + SPECRUNE_REPO：桥要知道服务哪个仓库，而它不继承宿主的启动目录
        // （OpenCode 的 location.directory 可能是子目录）。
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
        if (settled) return;
        this.noteFailure(`启动失败：${(err as Error)?.message ?? String(err)}`);
        finish({ ok: false, reason: "dead" } as CallResult<T>);
      });
      child.stdin?.on("error", () => {
        if (settled) return;
        this.noteFailure("写入请求帧失败");
        finish({ ok: false, reason: "dead" });
      });
      child.stdout?.on("data", (chunk: Buffer) => {
        if (settled) return;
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
        // 两侧形状不同是设计，不是 bug。
        const err = frame["error"];
        if (typeof err === "string" && err.length > 0) {
          finish({ ok: false, reason: "error", message: err } as CallResult<T>);
          return;
        }
        // 整帧交给调用方：响应字段按方法互斥（text / stable+volatile / block），
        // 与 ipc.SessionContextResult、WorkflowStateResult 的 json tag 一一对应。
        this.noteSuccess();
        finish({ ok: true, value: frame as unknown as T });
      });

      // 桥没给出任何帧就收流了（超预算退出、崩溃、半截帧）——立刻判本轮失败，
      // 不让宿主干等 BRIDGE_FALLBACK_MS 走完。
      //
      // 为什么监听 stdout 的 'close' 而不是子进程的 'exit'：'exit' 可能早于
      // stdout 排空触发（进程已经死了，管道里的字节还没被父进程读走），那一刻
      // 判失败会把**已经写完、正在路上的**应答丢掉。'close' 保证排在所有
      // 'data' 之后，于是顺序是确定的：先 data（拿到应答或拿到 error），
      // 后 close（什么都没拿到）。settled 标志让两者只有一次生效。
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
  // 熔断在 per-call 下**比常驻版更要紧**：常驻版一次会话只 spawn 一次，
  // per-call 每轮都 spawn——二进制缺失会让每轮都失败，熔断是唯一的止血手段。
  //
  // 冷却要**显式告警**而不静默失败：降级还在跑（微缓存 / 跳过），用户看到的
  // 现象只是「规范好像没生效」，没人知道原因。
  //
  // 告警措词必须覆盖每一类失败，并且**带上本轮的真实原因**：spawn 失败（桥起不来）、
  // 超时（桥起来了但不回话）、零响应退出（崩溃/被信号杀）、解帧失败——四种的处置
  // 完全不同，混成一句「无法启动」会让排查从读一行日志变成猜三轮。
  private noteFailure(reason: string): void {
    this.failures += 1;
    this.lastFailure = reason;
    if (this.failures < MAX_SPAWN_FAILURES) return;
    this.cooldownUntil = Date.now() + RETRY_COOLDOWN_MS;
    this.failures = 0;
    if (this.receipts) return debug("工作流回执暂不可用");
    const binary = locateSpecruneBinary();
    process.stderr.write(
      `[specrune] 警告：注入桥已连续 ${MAX_SPAWN_FAILURES} 次没能应答（本轮原因：${reason}），接下来 ` +
        `${Math.round(RETRY_COOLDOWN_MS / 1000)} 秒内不再重试，规范注入降级为「跳过/微缓存」。\n` +
        `  排查：① 当前解析到 \`${binary.command}\`，先确认它能跑（可用 SPECRUNE_BIN 指定绝对路径）；\n` +
        `        ② 手动执行 \`${binary.command} hook-serve\` 看前台报错；\n` +
        `        ③ 若能启动但经常超时，用 SPECRUNE_PLUGIN_DEBUG=1 看总耗时与预算，再决定调预算还是剪 git 采集。\n`,
    );
  }

  // noteSuccess 清零连续失败计数。
  //
  // 为什么必须有：超时是**瞬时**故障（机器某刻繁忙、git 探测偶尔挂起），而
  // 熔断要判的是「连续失败」。若成功不重置，插件进程活得越久、偶发超时攒得越多，
  // 总有一天凑满三次就把一个基本健康的桥打进 30 秒冷却——而告警里写的却是
  // 「连续 3 次」，与事实相反。成功后清零让「连续」名副其实，也让真正卡死的桥
  // （每轮都超时，没有成功可清）照样在三次后冷却。
  private noteSuccess(): void {
    this.failures = 0;
  }

  cacheKey(repoRoot: string, agent?: string): string {
    return `${repoRoot}|${agent ?? ""}`;
  }

  cacheGet(key: string): string | undefined {
    return this.cache.get(key);
  }

  // cacheSet 是有界的（16 条）：宿主进程可能长时间不退出，不封顶就是无界增长。
  cacheSet(key: string, block: string): void {
    if (this.cache.size > 16) {
      const first = this.cache.keys().next().value;
      if (first !== undefined) this.cache.delete(first);
    }
    this.cache.set(key, block);
  }
}

const client = new HookBridge();

interface ReceiptFrame {
  id?: number;
  protocol?: number;
  error?: unknown;
  workflowReceipts?: number;
}

function validFrame(frame?: ReceiptFrame): boolean {
  return frame?.id === 1 && frame.protocol === 1 && frame.error === undefined;
}

interface WorkflowSession {
  cwd: string;
  repoRoot: string;
  contextKey: string;
}

interface Operation {
  run: Run;
  id: string;
  messageID: string;
  tool: string;
  operation: string;
  accepted: Promise<boolean>;
}

interface Run extends WorkflowSession {
  active: Promise<boolean>;
  suspended?: boolean;
}

// SPECRUNE_PLUGIN_DEBUG 打开后，注入的关键节点各打一行到 stderr。插件跑在宿主进程里，
// 出问题时唯一的观测口就是宿主日志。
const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg: string): void {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}

let bridgeDown = false; // 一轮会话里「注入桥不在」只告警一次，不刷屏

// INJECTION_SENTINEL 标记「以下内容由 specrune 注入」。
//
// 值必须与 Go 侧 `context.go` 的 InjectionSentinel 和 pi 扩展三处逐字一致
// （跨宿主约定）。
//
// 刻意不加在 `<workflow-state>` 面包屑上：那是 workflow 块自己的格式，哨兵会让两处的
// 存在性判定互相干扰（同 workflow.go）。
const INJECTION_SENTINEL = "<!-- specrune-hook-injected -->";

// SUBAGENT_SKILL_INSTRUCTION 是子代理会话的兜底技能加载指令。
// OpenCode 没有派发钩子，子代理由宿主
// Task 工具创建；这里在子代理的 system 段补一条，旧模板或用户自定义模板也能生效。
// 主会话不会看到它（parentID 判定为子代理才注入）。
const SUBAGENT_SKILL_INSTRUCTION =
  "Before acting, load your SpecRune role skill: `specrune-before-dev` for the implement role, `specrune-review` for the check role. Also load any skills named in your dispatch prompt. Use your host's skill tool when it has one; otherwise read `.agents/skills/<name>/SKILL.md` (project), `~/.config/opencode/skills/<name>/SKILL.md` (global), or `~/.agents/skills/<name>/SKILL.md` (legacy global fallback) for each. If any is unavailable, report `<name> skill unavailable` and stop. Research may ignore the role-skill sentence.";

// 易变段**不做**逐轮去重，且这是刻意的——不要照抄 pi 侧的 `lastTurn`。
//
// 两个宿主的持久化语义相反，所以同一段代码在一侧是优化、在另一侧是信息丢失：
//
//   pi       `before_agent_start` 返回 `{ message }`，是 append-only 消息，**进 transcript
//            历史**。内容逐字节未变时不再重复投递是对的——历史里已经有一份。
//
//   opencode `session/context` 的 `ev.messages` **只影响当次模型调用、不进持久历史**。
//            于是「未变就不投递」等于**这一轮的上下文里根本没有易变段与面包屑**——
//            模型会突然失去 git 状态、当前任务和 workflow 引导。这不是省 token，是丢信息。
//
// 判据（改动这段之前先答）：**这份内容下一轮还在不在？** 在 → 可以去重；不在 → 去重就是丢信息。

interface SessionInfo {
  id?: string;
  parentID?: string | null;
  location?: { directory?: string };
}

interface HostSessionApi {
  get?: (args: { sessionID: string }) => Promise<SessionInfo | undefined>;
}

// 注入在身份不明时按主会话降级。回执必须核实本次会话及其目录，不能沿用缓存。
async function sessionInfo(api: HostSessionApi, sessionID: string) {
  if (!api.get) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    return await Promise.race([
      api.get({ sessionID }),
      new Promise<undefined>(resolve => { timer = setTimeout(() => resolve(undefined), BRIDGE_FALLBACK_MS); }),
    ]);
  } catch {
    debug("session.get 失败，保留注入并跳过回执");
  } finally {
    clearTimeout(timer);
  }
}

interface PromptEvent {
  sessionID: string;
  messageID?: string;
  prompt?: { text?: string };
}

interface ContextEvent {
  sessionID: string;
  agent?: string;
  // system 是 {type:"text",text} 块数组；追加块 = 注入，前缀保持逐字节稳定。
  system: Array<{ type: string; text: string }>;
  // messages 是本次模型调用的消息数组。易变段与面包屑走这里。
  // messages 的 Message 形状为 { id, role, content:[{type,text}], metadata }，
  // 字段是 `content` **不是** `parts`；push 无运行时校验，写错字段不报错但内容
  // 不会到达模型（静默失效）。
  messages?: Array<{ id?: string; role?: string; content?: Array<{ type: string; text: string }>; metadata?: unknown }>;
}

// session.context 与 workflow.state 的响应形状（对齐 Go 侧 ipc 包）。
interface SessionCtxResult extends ReceiptFrame {
  // mode="split" 时两段分列；其余 mode 只有 text。
  text?: string;
  stable?: string;
  volatile?: string;
  status?: string;
}

interface WorkflowStateResult {
  block?: string;
  skipped?: boolean;
  status?: string;
}

interface ToolEvent {
  tool: string;
  sessionID?: string;
  messageID?: string;
  id?: string;
  input?: Record<string, unknown>;
  status?: string;
  error?: { metadata?: { interrupted?: boolean } };
  result?: {
    isError?: boolean;
    content?: unknown;
    output?: { exitCode?: number; shellID?: string };
    metadata?: { status?: string; exit?: number; interrupted?: boolean; shellID?: string };
  };
}

function toolOutcome(ev: ToolEvent) {
  const result = ev.result;
  const meta = result?.metadata;
  if (ev.error?.metadata?.interrupted || meta?.interrupted ||
      ev.status === "canceled" || ev.status === "interrupted") return "canceled";
  if (ev.status === "error" || ev.error || result?.isError) return "failed";
  if (ev.status !== "completed" || !result || ev.input?.background === true ||
      (meta?.status !== undefined && meta.status !== "completed")) return "unknown";
  // shell 非零退出也会收到 completed。后台启动和派发不能证明工作完成。
  if (ev.tool === "subagent") return "unknown";
  if (ev.tool !== "shell") return Array.isArray(result.content) ? "succeeded" : "unknown";
  const code = result.output?.exitCode;
  if (result.output?.shellID || meta?.shellID || !Number.isInteger(code) ||
      (meta?.exit !== undefined && meta.exit !== code)) return "unknown";
  return code === 0 ? "succeeded" : "failed";
}

// resolveRepoRoot 从起点目录向上找 `.specrune`。
//
// OpenCode 的项目目录不保证是仓库根（从子目录启动、monorepo），直接把 cwd
// 当 repoRoot 会让注入桥回答「这不是一个 SpecRune 项目」——注入静默消失，
// 而症状看起来像桥坏了。向上走到根为止，找不到就原样返回（交给桥去明确报错，
// 那条错误比这里猜一个仓库强）。
// SPECRUNE_REPO 是显式覆盖（与 CLI 同名），优先于向上查找。
function resolveRepoRoot(baseDir: string): string {
  const start = process.env["SPECRUNE_REPO"] || baseDir;
  let dir = path.resolve(start);
  for (;;) {
    if (existsSync(path.join(dir, ".specrune"))) return dir;
    const parent = path.dirname(dir);
    if (parent === dir) return path.resolve(start);
    dir = parent;
  }
}

// projectDisabled 判定项目是否应完全跳过自动注入。
//
// 判据与 Go 侧 specrune.ProjectDisabled 一致：没有 `.specrune/`（非项目）或
// 根目录存在 `.specrune-disabled`（显式禁用）。标记只影响自动注入与宿主插件；
// 显式 CLI 命令（task / context / session）由用户主动调用，不受影响。
function projectDisabled(root: string): boolean {
  try {
    if (!statSync(path.join(root, ".specrune")).isDirectory()) return true;
  } catch {
    return true;
  }
  return existsSync(path.join(root, ".specrune-disabled"));
}

// warnOnceBridgeDown 一轮会话里只告警一次，不刷屏。
//
// 降级必须留日志：
// 用户看到的现象只是「规范好像没生效」，没人知道原因就跟没修一样。
function warnOnceBridgeDown(): void {
  if (bridgeDown) return;
  bridgeDown = true;
  process.stderr.write("[specrune] 注入桥不可用，本轮注入降级（不影响 Agent 运行）\n");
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

const autoUpdateNoticeSeen = new Map<string, string>();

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

// autoUpdatePluginProgress 统计本次真正启动的插件安装器。
//
// `started` 不能只看「有 plugins」：安装器缺失 / spawn 失败的条目也在数组里，
// 但状态是 skipped/failed，宣称「宿主插件将在后台更新」是在说反话。`completed`
// 则相反——它必须保留「本次启动过插件」这个事实，否则插件更新后的重启提醒会丢。
function autoUpdatePluginProgress(state: AutoUpdateFile): { started: number; pending: number } {
  const entries = Array.isArray(state.plugins) ? state.plugins : [];
  let started = 0;
  for (const item of entries) {
    if ((item as { status?: unknown } | undefined)?.status === "started") started += 1;
  }
  return { started, pending: entries.length - started };
}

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
    // skipped 覆盖安装器缺失、exe 获取失败与 spawn 失败，不能只说「未找到安装器」。
    line = `自动升级未执行（CLI ${version}），原因与命令详见 .specrune/.state/auto-update.log。`;
  } else {
    return undefined;
  }

  const manual = autoUpdateManualCommands(state);
  if (manual.length > 0) line += ` 手动执行: ${manual.join("；")}`;
  return { fingerprint: `${version}|${result}`, text: `SpecRune ${line}` };
}

// autoUpdateNotice 读 `.specrune/.state/auto-update.json`，返回给易变段的一行提示。
//
// hook-serve 已经完成检测与 spawn；插件只负责把结果说给用户，不执行升级。
// 同一 root + 同一状态只提示一次，避免长会话每轮重复；读不到/读坏了静默跳过。
// `SPECRUNE_AUTO_UPDATE=0` 是全局关闭开关，提示也一并停掉（与 Go 侧触发点一致）。
//
// 计算阶段不写 seen：调用方只有在消息真正追加后才 markAutoUpdateNoticeSeen，
// 否则桥不可用、提示未送达时这一条会永久丢失。
function autoUpdateNotice(root: string): AutoUpdateNotice | undefined {
  if (process.env["SPECRUNE_AUTO_UPDATE"] === "0") return undefined;
  try {
    const state = JSON.parse(readFileSync(path.join(root, ...AUTO_UPDATE_STATE_REL), "utf8")) as AutoUpdateFile;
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

// injectContext 在每轮上下文组装时注入会话上下文。
//
// 与 Pi 侧同构：稳定段进 system，易变段与 workflow-state 面包屑进 messages
// （二分在两个宿主上必须一致，否则「前缀稳定」这条承诺只对 Pi 成立）。
//
// 每轮都调是因为任务状态在会话中途可能切换（task start / finish），注入内容必须跟着走。
// 桥超时或不在时回退微缓存，再不行就跳过——本轮注入失败绝不允许阻断 Agent 的推理循环。
//
// sessionApi 是宿主 SDK 面（setup 的 ctx.session），供子代理判定用：
// 判定成立时 workflow.state 带 `role: "subagent"`，Go 侧对无指针的子代理渲染 delegated。TS 只传
// 事实，delegated 的语义在 Go/模板侧。
async function injectContext(
  ev: ContextEvent,
  repoRoot: string,
  cwd: string,
  sessionApi: HostSessionApi,
  prompt: string,
  subagents: Set<string>,
): Promise<"confirmed" | "unavailable" | undefined> {
  // 会话中途才放上禁用标记时也要停下；setup 时已禁用的项目根本不会注册到这里。
  if (projectDisabled(repoRoot)) {
    debug("项目已禁用（缺少 .specrune/ 或存在 .specrune-disabled），跳过注入");
    return;
  }
  try {
    const params = { repoRoot, contextKey: `opencode_${ev.sessionID}`, platform: "opencode" };
    // 角色查询与两段上下文共用等待窗口，宿主查询卡住也不能阻止注入。
    const [session, split] = await Promise.all([
      sessionInfo(sessionApi, ev.sessionID),
      client.call<SessionCtxResult>("session.context", { ...params, mode: "split" }, repoRoot),
    ]);
    // 仅注入可复用先前确认的子身份。回执仍需要本次查询成功。
    const mismatch = (session?.id !== undefined && session.id !== ev.sessionID) ||
      (session?.location?.directory !== undefined && session.location.directory !== cwd);
    const info = mismatch ? undefined : session;
    const scope = JSON.stringify([repoRoot, ev.sessionID]);
    const isSub = info ? !!info.parentID : subagents.has(scope);
    if (info?.parentID && !subagents.has(scope)) {
      const oldest = subagents.values().next();
      if (subagents.size >= 64 && !oldest.done) subagents.delete(oldest.value);
      subagents.add(scope);
    }
    if (isSub) {
      debug(`子代理判定成立（parentID 非空）session=${ev.sessionID} agent=${ev.agent ?? "-"}`);
    }
    // ① 稳定段 → system。内容是身份/包/路径，逐轮相同即逐字节稳定，进 system
    //    不破前缀缓存。桥缺席时回退微缓存。
    if (Array.isArray(ev.system)) {
      const key = client.cacheKey(repoRoot);
      const stable = split.ok ? split.value?.stable : undefined;
      if (stable) {
        client.cacheSet(key, stable);
        ev.system.push({ type: "text", text: `${INJECTION_SENTINEL}\n${stable}` });
        debug(`注入 STABLE ${Buffer.byteLength(stable, "utf8")} 字节 session=${ev.sessionID}`);
      } else if (!split.ok && split.reason !== "error") {
        const cached = client.cacheGet(key);
        if (cached) {
          ev.system.push({ type: "text", text: `${INJECTION_SENTINEL}\n${cached}` });
          debug(`注入 STABLE 微缓存 ${Buffer.byteLength(cached, "utf8")} 字节（split ${split.reason}）`);
        } else {
          debug(`跳过 STABLE：${split.reason} 且无微缓存`);
        }
      } else if (split.ok) {
        debug("跳过 STABLE：注入桥返回空段");
      } else {
        // dead / timeout / error 三种都要说话：降级可以，静默不行。
        // 「没打这行日志」与「注入了但内容为空」在外部看来是同一件事。
        debug(`跳过 STABLE：${split.reason}${split.reason === "error" ? `（${split.message ?? ""}）` : ""}`);
      }
      if (isSub) {
        ev.system.push({ type: "text", text: `${INJECTION_SENTINEL}\n${SUBAGENT_SKILL_INSTRUCTION}` });
        debug(`注入子代理技能兜底 ${Buffer.byteLength(SUBAGENT_SKILL_INSTRUCTION, "utf8")} 字节`);
      }
    }

    // ② 易变段 + workflow-state 面包屑 → messages。易变内容禁入 system；
    //    messages 的改动只影响当次模型调用，不进持久历史。
    //    无活跃任务时 workflow.state 仍会回 no_task 引导块。
    if (Array.isArray(ev.messages)) {
      // 子代理判定已在稳定段前完成；这里只消费 isSub 传 workflow.state 的 role。
      const wf = await client.call<WorkflowStateResult>("workflow.state", {
        ...params,
        // role 只在判定成立时出现：缺省（主会话 / 判定失败降级）= 逐字节现行为。
        ...(isSub ? { role: "subagent" } : {}),
        prompt,
      }, repoRoot);
      const parts: string[] = [];
      if (split.ok && split.value?.volatile) parts.push(split.value.volatile);
      // 面包屑取一次并就地判空：skipped 的空块不是故障，是「本轮按配置不注入」。
      // 用三元取值而不是 Boolean(...) 中间别名：别名会切断控制流窄化，迫使后面用 `!`
      // 断言 `wf.value`（tsc TS2339）。
      const crumb =
        wf.ok && wf.value?.block && !wf.value.skipped ? wf.value.block : undefined;
      if (crumb) parts.push(crumb);
      // 自动升级提示是易变内容：与 volatile / 面包屑同走 messages，绝不进 system。
      // 子代理只接收工作流上下文，不重复主会话的升级提示。
      const autoUpdate = isSub ? undefined : autoUpdateNotice(repoRoot);
      if (autoUpdate) parts.push(autoUpdate.text);
      const hasBreadcrumb = crumb !== undefined;
      if (parts.length > 0) {
        const text = parts.join("\n\n");
        // 每轮**无条件**投递，不做逐字节去重：ev.messages 不进持久历史，未变而不投递 =
        // 这一轮的上下文里没有易变段与面包屑。
        ev.messages.push({
          id: `specrune_${ev.sessionID}_${ev.messages.length}`,
          role: "user",
          content: [{ type: "text", text: `${INJECTION_SENTINEL}\n${text}` }],
          metadata: { specrune: true },
        });
        debug(`注入易变段 ${Buffer.byteLength(text, "utf8")} 字节（面包屑 ${hasBreadcrumb ? "有" : "无"}）`);
        // 只有真正并入消息后才标记已读：没投递出去的提示下一轮还要再试。
        if (autoUpdate) markAutoUpdateNoticeSeen(repoRoot, autoUpdate.fingerprint);
      } else {
        debug(`跳过易变段：volatile=${split.ok ? "空段" : split.reason} 面包屑=${hasBreadcrumb ? "有" : "无"}`);
      }
    }
    // 预算放弃不是「桥挂了」：本轮无答案但桥健康，下一轮照旧。把它当故障告警
    // 等于每轮都喊一次狼来了。
    if (!split.ok && split.reason !== "error" && split.reason !== "budget") warnOnceBridgeDown();
    // 身份冲突或能力降级使旧运行失效。只有暂时查不到时才允许下轮重新核实。
    if (mismatch || info?.parentID ||
        (split.ok && (!validFrame(split.value) || split.value.workflowReceipts !== 1))) return;
    if (split.ok && info && info.id === ev.sessionID && info.location?.directory === cwd) return "confirmed";
    return "unavailable";
  } catch (e) {
    process.stderr.write(`[specrune] 注入失败（已跳过本轮）：${(e as Error).message}\n`);
  }
}

// parseTicketCommands 从 shell 命令串里识别会话敏感的 specrune 命令。
//
// 这是 shell 票据的写端。存在理由：**没有任何被调研的平台会把会话 id 导出到 shell
// 子进程**——OpenCode 也是。于是 `specrune task start <ref>` 在 OpenCode 的 bash 里
// 跑时无从得知自己属于哪个会话，任务指针写不到 `opencode_<sessionID>` 名下。钩子恰好
// 在 shell 命令执行**前**触发，这里是唯一能桥接的时机。
//
// 只认显式 `specrune task start/current/finish` 与 `specrune session record`；解析不出
// 任务引用的 start 不写——票据侧 taskRefsMatch 对空引用本来也判不中。
//
// `session record` 在名单里：记录头的 session / platform / task 全靠会话身份，票据是
// OpenCode 下唯一的通道（Pi 走注入变量因而正常）。
//
// 路径前缀不是可选项：Windows 上二进制叫 specrune.exe，且 agent 几乎总是用相对路径调它
// （bin\specrune.exe）。只认裸 `specrune` 会让 Windows 上的票据桥失效，症状是
// 「OpenCode 绑不上 session」，与 worktree 缺陷表象相同。
function parseTicketCommands(command: string): Array<{ name: string; task_ref?: string }> {
  const out: Array<{ name: string; task_ref?: string }> = [];
  const re =
    /\b(?:[^\s;&|]*[\\/])?specrune(?:\.exe)?\s+(?:task\s+(start|current|finish)|session\s+(record))\b(?:\s+([^\s;&|]+))?/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(command)) !== null) {
    const name = m[1] ?? m[2];
    if (!name) continue;
    if (name === "start") {
      const ref = m[3];
      if (!ref || ref.startsWith("-")) continue;
      out.push({ name, task_ref: ref });
    } else {
      out.push({ name });
    }
  }
  return out;
}

// writeShellTicket 在 shell 工具执行前写一张 30 秒票据。
//
// 字段与 TTL 必须与 Go 侧 lookupShellTicketContextKey 的读取逻辑逐项一致
// （.specrune/.runtime/shell-tickets/*.json，TTL 对齐 ShellTicketTTLSeconds）。任何一步
// 失败都静默退化为「无身份」——那是 task start 会显式报错的状态，不是崩溃状态。
function writeShellTicket(ev: ToolEvent, repoRoot: string): void {
  try {
    if (ev.tool !== "shell" || !ev.sessionID) return;
    const input = ev.input as { command?: string; workdir?: string } | undefined;
    if (!input?.command) return;
    const subs = parseTicketCommands(input.command);
    if (subs.length === 0) return; // 没有会话敏感的命令就不需要桥接
    // 只看 `.specrune/` 是否存在：票据服务于显式 CLI 命令（task / session），
    // 项目被禁用时这些命令仍然可用，因此不能因为 `.specrune-disabled` 就
    // 掐断它们的会话身份。也不能因为没有 `.specrune/` 就在每个项目里凭空
    // 制造一个（禁用项目本身已有 `.specrune/`，不受影响）。
    if (!existsSync(path.join(repoRoot, ".specrune"))) return;
    const dir = path.join(repoRoot, ".specrune", ".runtime", "shell-tickets");
    mkdirSync(dir, { recursive: true });
    const now = Date.now() / 1000;
    const ticket = {
      context_key: `opencode_${ev.sessionID}`,
      platform: "opencode",
      cwd: input.workdir || repoRoot,
      created_at_epoch: now,
      expires_at_epoch: now + 30,
      subcommands: subs,
    };
    const file = path.join(dir, `opencode_${ev.sessionID.replace(/[^\w-]/g, "_")}.json`);
    writeFileSync(file, JSON.stringify(ticket), "utf8");
    debug(`写 shell 票据：${subs.map((s) => s.name).join(" / ")}`);
  } catch {
    /* 票据是尽力而为：失败退化为无身份，命令侧会显式报错，不会静默错绑 */
  }
}

// auditToolCall 只读审计：打到 stderr，由 OpenCode 收进日志。不拦截、不改参。
function auditToolCall(ev: ToolEvent): void {
  try {
    let input = "";
    try {
      input = JSON.stringify(ev.input ?? "").slice(0, 200);
    } catch {
      input = String(ev.input).slice(0, 200);
    }
    process.stderr.write(`[specrune-audit] ${ev.tool} ${input}\n`);
  } catch {
    /* 审计是旁路，任何失败都不许影响工具调用 */
  }
}

// 钩子注册在 setup 闭包里而不是模块顶层：OpenCode 可能以不同项目目录多次实例化同一份
// 插件，repoRoot 必须跟各自的 location.directory 走，共享的只有连接与微缓存。
// 落盘在 `.opencode/plugins/specrune.ts`，OpenCode 启动时自动加载该目录下的所有插件，
// 不需要任何配置挂载。
// 注册时名字不做校验，名字打错就静默不触发。
// 注入与审计逻辑与具体 OpenCode 版本解耦：钩子名改了只改本文件的注册表，
// 协议层（分帧、超时、微缓存、降级）不动。
type Hook = (name: string, handler: (ev: any) => Promise<void>) => void | Promise<unknown>;

const setup = async (ctx: {
  location?: { directory?: string };
  session: HostSessionApi & { hook: Hook };
  tool?: { hook: Hook };
}) => {
  const baseDir = ctx.location?.directory || process.cwd();
  // 项目级禁用：没有 .specrune/ 或根目录存在 .specrune-disabled 时完全不注册
  // SpecRune hook。必须在任何 hook 注册之前返回——否则「不激活」只是不注入，
  // 宿主里仍留着 prompt/工具审计钩子。
  if (projectDisabled(resolveRepoRoot(baseDir))) return;
  const directory = () => ctx.location?.directory || baseDir;
  const repoRoot = () => resolveRepoRoot(directory());
  const receipts = new HookBridge(true);
  const prompts = new Map<string, { text: string; root: string; cwd: string; pending: boolean; run?: Run }>();
  const subagents = new Set<string>();
  // 两次执行钩子共用 input 对象。只用弱键辨认调用，null 表示已消费或有歧义。
  const calls = new WeakMap<object, Operation | null>();

  function promptFor(id: string, root: string) {
    const prompt = prompts.get(id);
    if (prompt && (prompt.root !== root || prompt.cwd !== directory())) {
      prompts.delete(id);
      return;
    }
    return prompt;
  }

  function current(id?: string) {
    if (!id) return;
    const prompt = promptFor(id, repoRoot());
    if (!prompt?.run) return;
    const run = prompt.run;
    if (run.cwd === ctx.location?.directory && !projectDisabled(run.repoRoot)) return run.suspended ? undefined : run;
    prompt.run = undefined;
  }

  async function stop(id: string) {
    const run = current(id);
    prompts.delete(id);
    if (run && await run.active) await receipts.record(run, "stop");
  }

  // prompt 带用户输入，context 会在每次工具调用后再次组装。
  const promptHook = ctx.session.hook("prompt", async (ev: PromptEvent) => {
    if (prompts.size >= 64) {
      const oldest = prompts.keys().next();
      if (!oldest.done) prompts.delete(oldest.value);
    }
    const root = repoRoot();
    prompts.set(ev.sessionID, { text: ev.prompt?.text ?? "", root, cwd: directory(), pending: !projectDisabled(root) });
  });

  const contextHook = ctx.session.hook("context", async (ev: ContextEvent) => {
    const id = ev.sessionID;
    const root = repoRoot();
    const prompt = promptFor(id, root);
    const cwd = directory();
    const status = await injectContext(ev, root, cwd, ctx.session, prompt?.text ?? "", subagents);
    if (!prompt || promptFor(id, repoRoot()) !== prompt) return;
    const pending = prompt.pending;
    prompt.pending = false;
    const contextKey = `opencode_${id}`;
    if (typeof id !== "string" || !/^[\w.-]*[a-zA-Z0-9]$/.test(id) || contextKey.length > 160 ||
        !status || cwd !== ctx.location?.directory || !path.isAbsolute(cwd) || projectDisabled(root)) {
      prompt.run = undefined;
      return;
    }
    if (prompt.run) prompt.run.suspended = status === "unavailable";
    if (!pending || status === "unavailable") return;
    const session = { repoRoot: root, contextKey, cwd };
    const active = receipts.record(session, "active");
    prompt.run = { ...session, active };
    if (!(await active)) prompt.run = undefined;
  });

  await Promise.all([promptHook, contextHook]);
  if (!ctx.tool?.hook) return;
  await ctx.tool.hook("execute.before", async (ev: ToolEvent) => {
    const root = repoRoot();
    // 会话中途放上标记时 hook 无法注销，但审计（stderr）必须停下。票据仍要写：
    // task / session 这类显式 CLI 命令不因禁用而失效，OpenCode 的会话身份
    // 只靠这张票据传递。
    if (!projectDisabled(root)) auditToolCall(ev);
    writeShellTicket(ev, root);
    const { input, id, messageID, tool, sessionID } = ev;
    if (!input || typeof input !== "object") return;
    const run = current(sessionID);
    if (!run || typeof id !== "string" || !id || typeof messageID !== "string" || !messageID ||
        typeof tool !== "string" || !tool || !(await run.active) || current(sessionID) !== run || calls.has(input)) {
      calls.set(input, null);
      return;
    }
    const operation = randomBytes(16).toString("hex");
    const accepted = receipts.record(run, "begin", { operation, action: "tool" });
    calls.set(input, { run, id, messageID, tool, operation, accepted });
    await accepted;
  });
  try {
    await ctx.tool.hook("execute.after", async (ev: ToolEvent) => {
      if (!ev.input || typeof ev.input !== "object") return;
      const call = calls.get(ev.input);
      calls.set(ev.input, null);
      if (!call || !ev.sessionID || call.id !== ev.id || call.messageID !== ev.messageID || call.tool !== ev.tool) return;
      const run = call.run;
      if (!run.suspended && await call.accepted && current(ev.sessionID) === run) {
        await receipts.record(run, "end", { operation: call.operation, outcome: toolOutcome(ev) });
      }
      // begin 可能已写入但没有回包。宿主明确中断时不会再触发 idle。
      if (ev.error?.metadata?.interrupted && prompts.get(ev.sessionID)?.run === run) await stop(ev.sessionID);
    });
    await ctx.session.hook("experimental.idle", async ({ sessionID }) => stop(sessionID));
  } catch {
    debug("宿主不支持可选的工作流事件");
  }
};

export default {
  id: "specrune",
  // 字段名必须是 setup：2.0.15 的加载 schema 只认 id + setup/effect 之一，
  // 名字写错（比如 dev 分支的 server）整份插件会被静默拒载。
  setup,
};
