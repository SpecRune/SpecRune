// SpecRune 的 OpenCode v2 宿主插件（由 OpenCode 以 Bun 加载，无编译步骤）。

import { AsyncLocalStorage } from "node:async_hooks";
import { randomBytes } from "node:crypto";
import path from "node:path";
import { existsSync, mkdirSync, readFileSync, realpathSync, statSync, writeFileSync } from "node:fs";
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
        this.noteFailure(`启动失败：${(err as Error)?.message ?? String(err)}`);
        finish({ ok: false, reason: "dead" } as CallResult<T>);
      });
      // 桥可能在请求写完前退出。仍由 stdout 关闭和退出码判定失败或预算放弃。
      child.stdin?.on("error", () => {});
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

// SPECRUNE_PLUGIN_DEBUG 打开后，注入的关键节点各打一行到 stderr。插件跑在宿主进程里，
// 出问题时唯一的观测口就是宿主日志。
const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg: string): void {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}

let bridgeDown = false; // 一轮会话里「注入桥不在」只告警一次，不刷屏

// lastPrompt 暂存本会话最近一条用户 prompt。
//
// `workflow.state` 需要 prompt 判定跳过关键字（`prompt_injection.skip_keyword`），而
// `context` 钩子不携带 prompt——同一会话里只有 `prompt` 钩子拿得到。取不到时按空串传，
// 跳过关键字判定失效（面包屑照发，不是故障，故不告警）。上限 64 条只为防长会话无界
// 增长；逐轮覆盖同一 sessionID，实际占用是「活跃会话数」量级。
const lastPrompt = new Map<string, string>();
const LAST_PROMPT_LIMIT = 64;

function stashPrompt(sessionID: string, text: string | undefined): void {
  if (!text) return;
  if (lastPrompt.size >= LAST_PROMPT_LIMIT) {
    const oldest = lastPrompt.keys().next();
    if (!oldest.done) lastPrompt.delete(oldest.value);
  }
  lastPrompt.set(sessionID, text);
}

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

// parentID 决定子代理注入。主会话回执还需核对本轮的会话 ID 与工作目录，
// 不能把 SDK 缺席、异常或其他工作树上缓存的判定当成主会话凭据。
interface SessionInfo {
  id?: string;
  parentID?: string | null;
  location?: { directory?: string };
}

interface HostSessionApi {
  get?: (args: { sessionID: string }) => Promise<SessionInfo | undefined>;
}

async function sessionInfo(api: HostSessionApi, sessionID: string): Promise<SessionInfo | undefined> {
  try {
    return await api.get?.({ sessionID });
  } catch {
    debug("session.get 失败，保留注入并跳过回执");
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
interface BridgeResponse {
  id?: number;
  protocol?: number;
  error?: unknown;
}

interface SessionCtxResult extends BridgeResponse {
  workflowReceipts?: number;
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

interface ToolCall {
  sessionID?: string;
  messageID?: string;
  id?: string;
  signal?: AbortSignal;
}

interface ToolEvent extends ToolCall {
  tool: string;
  input?: { command?: string; workdir?: string; background?: boolean };
  status?: string;
  error?: { metadata?: { interrupted?: boolean } };
  result?: {
    output?: { exitCode?: number | null; shellID?: string };
    metadata?: { status?: string; exit?: number; interrupted?: boolean; shellID?: string };
    content?: unknown[];
    isError?: boolean;
  };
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
  sessionApi: HostSessionApi,
  subagents: Set<string>,
): Promise<boolean | undefined> {
  // 会话中途才放上禁用标记时也要停下；setup 时已禁用的项目根本不会注册到这里。
  if (projectDisabled(repoRoot)) {
    debug("项目已禁用（缺少 .specrune/ 或存在 .specrune-disabled），跳过注入");
    return;
  }
  try {
    const params = { repoRoot, contextKey: `opencode_${ev.sessionID}`, platform: "opencode" };
    // 子代理判定提前：parentID 是权威事实，稳定段和 workflow.state 都要用。
    // ev.agent 只作 debug 观测，不参与判定（名单会漂移）。
    const scope = JSON.stringify([realpathSync(repoRoot), ev.sessionID]);
    const info = await sessionInfo(sessionApi, ev.sessionID);
    // parentID 在会话创建时确定。只记住子会话，后续查询失败或缺字段
    // 不得改发主会话指引。主会话身份和回执能力仍须逐轮核实。
    const isSub = subagents.has(scope) || (
      typeof info?.parentID === "string" && info.parentID.length > 0 &&
      (info.id === undefined || info.id === ev.sessionID) &&
      (!info.location?.directory || sameProject(repoRoot, info.location.directory))
    );
    if (isSub) {
      subagents.delete(scope);
      subagents.add(scope);
      if (subagents.size > SUBAGENT_CACHE_LIMIT) {
        const oldest = subagents.values().next();
        if (!oldest.done) subagents.delete(oldest.value);
      }
      debug(`子代理判定成立 session=${ev.sessionID} agent=${ev.agent ?? "-"}`);
    }
    // 一次 session.context(mode=split) 拿两段，不分两次调：BuildSessionContext 每次都要跑
    // git（status / for-each-ref / log），两次调用等于把 git 成本翻倍，而 per-call 之后没有
    // 进程内缓存可省。
    const split = await client.call<SessionCtxResult>("session.context", { ...params, mode: "split" }, repoRoot);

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
        prompt: lastPrompt.get(ev.sessionID) ?? "",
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
    return !isSub && split.ok && validResponse(split.value) && split.value.workflowReceipts === 1 &&
      info?.id === ev.sessionID && info.parentID == null && sameProject(repoRoot, info.location?.directory);
  } catch (e) {
    process.stderr.write(`[specrune] 注入失败（已跳过本轮）：${(e as Error).message}\n`);
  }
}

// parseTicketCommands 从 shell 命令串里识别会话敏感的 specrune 命令。
//
// 仅在旧宿主无法按次设置 shell 环境时写票据。只认显式
// `specrune task start/current/finish` 与 `specrune session record`；
// 解析不出任务引用的 start 不写，票据侧 taskRefsMatch 对空引用判不中。
//
// 路径前缀不是可选项：Windows 上二进制叫 specrune.exe，且 agent 几乎总是用相对路径调它
// （bin\specrune.exe）。只认裸 `specrune` 会让 Windows 上的票据桥失效，症状是
// 「OpenCode 绑不上 session」，与 worktree 缺陷表象相同。
function parseTicketCommands(command: string): Array<{ name: string; task_ref?: string }> {
  const out: Array<{ name: string; task_ref?: string }> = [];
  const re =
    /(?:^|[\s;&|(])(?:[^\s;&|]*[\\/])?specrune(?:\.exe)?\s+(?:task\s+(start|current|finish)|session\s+(record))\b(?:\s+([^\s;&|]+))?/g;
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

// 身份来自本次宿主调用，不接受会被 CLI 截断或改写为其他会话的键。
function sessionKey(id?: string): string | undefined {
  if (typeof id !== "string" || !/^[\w.-]*[a-zA-Z0-9]$/.test(id) || id.startsWith("process_")) return;
  const key = `opencode_${id}`;
  if (key.length <= 160) return key;
}

// 回执不能靠 SPECRUNE_REPO 把另一棵工作树的 cwd 解释为本项目。
// 先解析符号链接，再找最近的项目；嵌套的独立 Git 工作树也是边界。
function sameProject(root: string, directory?: string): boolean {
  if (typeof directory !== "string" || !path.isAbsolute(directory)) return false;
  try {
    const project = realpathSync(root);
    for (let dir = realpathSync(directory); ; dir = path.dirname(dir)) {
      if (dir === project) return true;
      if (dir === path.dirname(dir) || existsSync(path.join(dir, ".specrune")) ||
          existsSync(path.join(dir, ".git"))) return false;
    }
  } catch {
    return false;
  }
}

function validResponse(frame?: BridgeResponse): boolean {
  return frame?.id === 1 && frame.protocol === 1 && frame.error === undefined;
}

function callKey(ev: ToolCall): string | undefined {
  if (typeof ev.messageID === "string" && ev.messageID && typeof ev.id === "string" && ev.id) {
    return JSON.stringify([ev.messageID, ev.id]);
  }
}

interface Operation {
  tool: string;
  operation: string;
  accepted: Promise<boolean>;
  signal?: AbortSignal;
  localShell?: boolean;
  background?: boolean;
}

interface Run {
  repoRoot: string;
  contextKey: string;
  active: Promise<boolean>;
  calls: Map<string, Operation | null>;
}

function toolOutcome(ev: ToolEvent, op: Operation) {
  const result = ev.result;
  const meta = result?.metadata;
  if (op.signal?.aborted || ev.signal?.aborted || ev.error?.metadata?.interrupted || meta?.interrupted ||
      ev.status === "canceled" || ev.status === "interrupted") return "canceled";
  if (ev.status === "error" || ev.error || result?.isError) return "failed";
  if (ev.status !== "completed" || !result || (meta?.status !== undefined && meta.status !== "completed")) {
    return "unknown";
  }
  // 派发成功不等于子任务完成。shell 退出非零时宿主仍报告 completed；
  // 后台启动、没有实际 cwd 或缺失退出码均不提供成功证据。
  if (op.tool === "subagent") return "unknown";
  if (op.tool !== "shell") return Array.isArray(result.content) ? "succeeded" : "unknown";
  const code = result.output?.exitCode;
  if (!op.localShell || op.background || result.output?.shellID || meta?.shellID ||
      !Number.isInteger(code) || (meta?.exit !== undefined && meta.exit !== code)) return "unknown";
  return code === 0 ? "succeeded" : "failed";
}

type Hook = (name: string, handler: (ev: any) => Promise<void>) => void | Promise<unknown>;
interface ShellTool {
  execute: (input: unknown, call: ToolCall) => Promise<unknown>;
}
interface ShellEvent {
  cwd?: string;
  env: Record<string, string>;
}
interface Host {
  skill?: {
    transform: (edit: (editor: {
      get: (id: string) => unknown;
      add: (skill: { id: string; name: string; description: string; path: string; content: string }) => void;
    }) => void) => Promise<unknown>;
  };
  location?: { directory?: string };
  session: HostSessionApi & { hook: Hook };
  tool: {
    hook: Hook;
    transform?: (edit: (editor: {
      update: (name: string, change: (tool: ShellTool) => void) => void;
    }) => void) => void | Promise<unknown>;
  };
  shell?: { hook: Hook };
  event?: {
    subscribe: (opts: { signal: AbortSignal }) => AsyncIterable<{ type: string; data?: { sessionID?: string } }>;
  };
}

// create.before 自身没有 sessionID。只在原 shell.execute 的异步调用链中
// 传递工具上下文；并发的同名命令不能按先后顺序或命令文本匹配。
async function installShellIdentity(
  ctx: Host,
  pending: (call: ToolCall) => Operation | undefined,
  repoRoot: () => string,
): Promise<boolean> {
  if (!ctx.shell?.hook || !ctx.tool.transform) return false;
  const scope = new AsyncLocalStorage<{ key?: string; op?: Operation }>();
  try {
    await ctx.shell.hook("create.before", async (ev: ShellEvent) => {
      const shell = scope.getStore();
      if (!shell?.key || !ev.env || ev.env === process.env) return;
      const { key, op } = shell;
      shell.key = undefined; // 后台派生的异步回调不能复用这次创建的身份。
      try {
        ev.env.SPECRUNE_CONTEXT_ID = key;
        ev.env.SPECRUNE_PLATFORM = "opencode";
        if (op?.tool === "shell") op.localShell = sameProject(repoRoot(), ev.cwd);
      } catch {
        debug("无法设置本次 shell 环境，跳过身份注入");
      }
    });
    await ctx.tool.transform((editor) => editor.update("shell", (tool) => {
      const execute = tool.execute;
      tool.execute = function (input, call) {
        const key = sessionKey(call?.sessionID);
        const op = key ? pending(call) : undefined;
        if (op?.tool === "shell" && call.signal) op.signal = call.signal;
        return scope.run({ key, op }, () => execute.call(this, input, call));
      };
    }));
    return true;
  } catch {
    debug("宿主不支持按次设置 shell 环境，保留旧票据");
    return false;
  }
}

const SUBAGENT_CACHE_LIMIT = 64;

// 受管安装的 skills/ 已由宿主发现，只有包入口需要注册自身携带的技能。
async function registerGoalSkill(ctx: Host) {
  if (!ctx.skill?.transform || path.basename(fileURLToPath(import.meta.url)) !== "plugin.ts") return;
  try {
    const id = "specrune-goal";
    const file = fileURLToPath(new URL("../skills/specrune-goal/SKILL.md", import.meta.url));
    const text = readFileSync(file, "utf8").replaceAll("\r\n", "\n");
    const match = /^---\nname: specrune-goal\ndescription: (.+)\n---\n+([\s\S]+)$/.exec(text);
    if (!match) return;
    await ctx.skill.transform(editor => {
      if (!editor.get(id)) editor.add({ id, name: id, description: match[1], path: file, content: match[2] });
    });
  } catch {
    // 缺少可选技能接口时，普通注入与回执仍可用。
  }
}

// 每个 setup 对应宿主的一次项目加载。回执的熔断、活动与工具配对
// 都限制在本次加载内，不与上下文注入共享故障计数。
const setup = async (ctx: Host) => {
  const baseDir = ctx.location?.directory || process.cwd();
  if (projectDisabled(resolveRepoRoot(baseDir))) return;
  const repoRoot = () => resolveRepoRoot(ctx.location?.directory || baseDir);
  const receipts = new HookBridge();
  const subagents = new Set<string>();
  const runs = new Map<string, Run>();
  const contexts = new Map<string, ContextEvent>();
  const shutdown = new AbortController();

  function current(sessionID?: string): Run | undefined {
    if (!sessionID || shutdown.signal.aborted) return;
    const run = runs.get(sessionID);
    if (!run) return;
    if (run.repoRoot === repoRoot() && !projectDisabled(run.repoRoot) &&
        sameProject(run.repoRoot, ctx.location?.directory)) return run;
    runs.delete(sessionID);
  }

  async function record({ repoRoot, contextKey }: Pick<Run, "repoRoot" | "contextKey">,
                        kind: string, params = {}): Promise<boolean> {
    try {
      const res = await receipts.call<BridgeResponse>("workflow.record", { repoRoot, contextKey, kind, ...params }, repoRoot);
      return res.ok && validResponse(res.value);
    } catch {
      return false;
    }
  }

  async function stop(sessionID?: string) {
    if (!sessionID) return;
    contexts.delete(sessionID);
    const run = current(sessionID);
    if (!run) return;
    runs.delete(sessionID);
    if (await run.active) await record(run, "stop");
  }

  const promptHook = ctx.session.hook("prompt", async (ev: PromptEvent) => {
    stashPrompt(ev.sessionID, ev.prompt?.text);
  });

  const contextHook = ctx.session.hook("context", async (ev: ContextEvent) => {
    const root = repoRoot();
    const contextKey = sessionKey(ev.sessionID);
    if (!contextKey) return;
    // 中断或下一轮可能比注入桥的响应更早到达，迟到的响应不能重新开启活动。
    contexts.set(ev.sessionID, ev);
    const enabled = await injectContext(ev, root, ctx.session, subagents);
    if (contexts.get(ev.sessionID) !== ev) return;
    contexts.delete(ev.sessionID);
    if (!enabled || shutdown.signal.aborted || projectDisabled(root) ||
        root !== repoRoot() || !sameProject(root, ctx.location?.directory)) {
      runs.delete(ev.sessionID);
      return;
    }
    if (current(ev.sessionID)) return;
    const session = { repoRoot: root, contextKey };
    const run: Run = { ...session, active: record(session, "active"), calls: new Map() };
    runs.set(ev.sessionID, run);
    if (!(await run.active) && runs.get(ev.sessionID) === run) runs.delete(ev.sessionID);
  });

  // 兼容会在 setup 返回后立即投递首轮事件的宿主，先同步挂好会话钩子。
  await Promise.all([promptHook, contextHook, registerGoalSkill(ctx)]);
  const explicitShell = await installShellIdentity(ctx, (call) =>
    current(call.sessionID)?.calls.get(callKey(call) ?? "") ?? undefined, repoRoot);

  await ctx.tool.hook("execute.before", async (ev: ToolEvent) => {
    const root = repoRoot();
    if (!projectDisabled(root)) auditToolCall(ev);
    if (!sessionKey(ev.sessionID)) return;
    if (!explicitShell) writeShellTicket(ev, root);
    const run = current(ev.sessionID);
    const key = callKey(ev);
    if (!run || !key || !ev.tool || (ev.tool === "shell" && !explicitShell)) return;
    if (!(await run.active) || current(ev.sessionID) !== run) return;
    // 同一会话、消息及调用号重复或乱序时不再有唯一配对。
    if (run.calls.has(key)) {
      run.calls.set(key, null);
      return;
    }
    const dir = ev.input?.workdir;
    if (dir !== undefined && (typeof dir !== "string" ||
        !sameProject(root, path.resolve(ctx.location?.directory || baseDir, dir)))) return;
    const operation = randomBytes(16).toString("hex");
    const accepted = record(run, "begin", { operation, action: "tool" });
    run.calls.set(key, { tool: ev.tool, operation, accepted, signal: ev.signal, background: ev.input?.background });
    await accepted;
  });

  try {
    await ctx.tool.hook("execute.after", async (ev: ToolEvent) => {
      const run = current(ev.sessionID);
      const key = callKey(ev);
      if (!run || !key) return;
      const op = run.calls.get(key);
      run.calls.set(key, null);
      if (!op || op.tool !== ev.tool || !(await op.accepted) || current(ev.sessionID) !== run) return;
      const outcome = toolOutcome(ev, op);
      await record(run, "end", { operation: op.operation, outcome });
      // 2.6.7 中断时不经过 idle，进程可能在事件订阅写完之前退出。
      // 在宿主等待的工具回调中先送达取消结果，再结束本次活动。
      if (outcome === "canceled" && current(ev.sessionID) === run) await stop(ev.sessionID);
    });

    await ctx.session.hook("experimental.idle", async ({ sessionID }) => stop(sessionID));
  } catch {
    // 旧宿主可能直接拒绝注册可选钩子，不能影响已注册的注入、审计和票据。
    shutdown.abort();
    debug("宿主不支持结果或停止通知，跳过工作流回执");
    return;
  }
  // 用户中断不会走 idle。事件流不可用、进程突然退出时由核心的有限租期失效。
  if (ctx.event?.subscribe) {
    const events = ctx.event;
    void (async () => {
      for await (const event of events.subscribe({ signal: shutdown.signal })) {
        if (event.type === "session.execution.interrupted" || event.type === "session.execution.failed") {
          await stop(event.data?.sessionID);
        }
      }
    })().catch(() => debug("会话事件订阅已结束"));
  }
  return async () => {
    subagents.clear();
    const stops = Array.from(runs.keys(), stop);
    shutdown.abort();
    await Promise.all(stops);
  };
};

export default {
  id: "specrune",
  // 字段名必须是 setup：2.0.15 的加载 schema 只认 id + setup/effect 之一，
  // 名字写错（比如 dev 分支的 server）整份插件会被静默拒载。
  setup,
};
