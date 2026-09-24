import os from "node:os";
import path from "node:path";
import net from "node:net";
import { existsSync, readFileSync } from "node:fs";
import { spawn } from "node:child_process";

// normalizeSocketPath 把分隔符统一成当前平台的形式。
//
// 为什么必要：环境变量 / 配置项里混用 `/` 是常态（写着顺手），但 Windows 的
// AF_UNIX 对路径字符串很敏感——Go 侧监听在反斜杠形式上，Node 拿正斜杠去连
// 就可能连不上同一个套接字，症状是每次探测都超时，而不是报「文件不存在」。
function normalizeSocketPath(p: string): string {
  return process.platform === "win32" ? p.split("/").join("\\") : p;
}

// specRuneDir 是用户级运行时目录，与 Go 侧 platform.RuntimeDir 保持一致。
//
// 套接字、pid、令牌、日志都在这里：它们跨仓库共享（守护进程是全局单例），
// 且受 Windows 108 字节 AF_UNIX 路径上限约束，必须短。
function specRuneDir(): string {
  const home = os.homedir();
  let cacheDir: string;
  if (process.platform === "win32") {
    cacheDir = process.env["LOCALAPPDATA"] ?? path.join(home, "AppData", "Local");
  } else if (process.platform === "darwin") {
    cacheDir = path.join(home, "Library", "Caches");
  } else {
    cacheDir = process.env["XDG_CACHE_HOME"] ?? path.join(home, ".cache");
  }
  return path.join(cacheDir, "SpecRune");
}

// 解析守护进程套接字路径。与 Go 侧 core/internal/platform 的运行时目录选择保持一致：
// 套接字落在用户级缓存目录下的 SpecRune/，因为它跨仓库全局单例且受 108 字节路径上限约束。
export function resolveSocketPath(): string {
  const fromEnv = process.env["SPEC_RUNE_SOCKET"];
  if (fromEnv && fromEnv.length > 0) return normalizeSocketPath(fromEnv);

  // 注意：规格 §10.4 文本写的是 specrune.sock，但 Go 侧 platform/dirs.go 的
  // SocketFileName 实际是 daemon.sock——以 Go 侧源码为准。
  return normalizeSocketPath(path.join(specRuneDir(), "daemon.sock"));
}

// resolveTokenPath 返回访问令牌文件路径（Go 侧 platform.TokenPath）。
export function resolveTokenPath(): string {
  return path.join(specRuneDir(), "daemon.token");
}

// readDaemonToken 读取守护进程生成的访问令牌。
//
// 读不到时返回空串而不是抛错：令牌缺失要由守护进程一侧拒绝时不难校对，
// 而在这里抛异常会把「没有令牌」变成「宿主会话启动失败」——那是把一个
// 可降级的问题升级成了不可用的问题。
export function readDaemonToken(): string {
  try {
    const p = resolveTokenPath();
    if (!existsSync(p)) return "";
    return readFileSync(p, "utf8").trim();
  } catch {
    return "";
  }
}

// 定位 specrune 二进制。优先用 SPEC_RUNE_BIN 环境变量（本地开发期指向
// go build 产物），否则依赖 PATH 查找 specrune。不做目录扫描——保持简单。
//
// 合并成单二进制之前这里找的是 specrune-daemon；现在守护进程是同一个
// 可执行文件的一个子命令（见下方的 DAEMON_ARGS），因此定位的路径与拉起
// 的参数要分开表达——环境变量仍然指向「那个文件」，不再是「那个命令」。
export function locateSpecruneBinary(): string {
  const fromEnv = process.env["SPEC_RUNE_BIN"];
  if (fromEnv && fromEnv.length > 0) return fromEnv;
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}

// DAEMON_ARGS 是让「这个进程变成守护进程」的参数。
export const DAEMON_ARGS = ["daemon", "run"] as const;

// socketReachable 探测套接字是否可连接（不发送任何数据）。
export function socketReachable(socketPath: string, timeoutMs = 400): Promise<boolean> {
  return new Promise((resolve) => {
    let done = false;
    let timer: NodeJS.Timeout;
    const finish = (ok: boolean) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      sock.destroy();
      resolve(ok);
    };
    const sock = net.connect({ path: socketPath });
    timer = setTimeout(() => finish(false), timeoutMs);
    // 'error' 必须有监听者。守护进程没起来时走的正是这个分支，而 Node 会把没有
    // 监听者的 'error' 事件当成未捕获异常、直接终止宿主进程——那等于「探测发现
    // 守护进程不在」把宿主自己也带走了。这里要的是返回 false，不是崩溃。
    sock.once("connect", () => finish(true));
    sock.once("error", () => finish(false));
  });
}

// ensureDaemon 如果守护进程不在，就拉起它并等待就绪。
//
// 这是「惰性单例启动」的客户端侧实现：任何客户端发现守护进程不在都可以拉起它，
// 因此不需要安装系统服务，控制台 / 注入想要就有。
// 连续拉起失败的上限与冷却时长（规格 §3.4 健壮性）。
//
// 为什么不是「失败了下次再试」那么简单：拉起失败几乎总是环境性的（二进制
// 不在 PATH、本机禁用 AF_UNIX、运行时目录不可写），重试一万次也不会变好。
// 而每次重试都要等满超时，这些等待全都发生在 Agent 的关键路径上——
// 静默重试的代价是用户看到「Agent 变慢了」却不知道为什么。
const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;

let spawnFailures = 0;
let cooldownUntil = 0;

// resetDaemonFailures 清空失败计数（供测试与「用户手动修好后」使用）。
export function resetDaemonFailures(): void {
  spawnFailures = 0;
  cooldownUntil = 0;
}

// daemonFailureState 暴露内部计数，便于冒烟测试断言熔断是否真的生效。
export function daemonFailureState(): { failures: number; coolingDown: boolean } {
  return { failures: spawnFailures, coolingDown: Date.now() < cooldownUntil };
}

export async function ensureDaemon(
  socketPath = resolveSocketPath(),
  opts: { timeoutMs?: number; spawnBinary?: string } = {},
): Promise<boolean> {
  if (await socketReachable(socketPath, 400)) {
    spawnFailures = 0;
    return true;
  }
  // 熔断期内不再拉起。降级路径（微缓存 / 跳过本轮注入）照常工作，
  // Agent 不会被阻塞——只是这段时间里 nobody 在白等一个起不来的进程。
  if (Date.now() < cooldownUntil) return false;

  const binary = opts.spawnBinary ?? locateSpecruneBinary();
  try {
    // 单二进制：不加参数它就是个普通的命令行工具，只有 `daemon run`
    // 才让它变成守护进程。漏传参数的失败方式很难看——进程起来了、
    // 打印一段 usage 然后退出，而这里看到的是「套接字一直没就绪」。
    const child = spawn(binary, [...DAEMON_ARGS], {
      detached: true,
      stdio: "ignore",
      windowsHide: true,
    });
    // 二进制不在 PATH 上时这里才是真正的失败路径：spawn 本身是异步报错的，
    // 没有 'error' 监听者就会变成未捕获异常把宿主带崩。这里安静记一笔，
    // 让下面的轮询自然返回 false。
    child.on("error", () => {});
    // 不保持对子进程的引用，让它自己成为独立守护进程。
    child.unref();
  } catch {
    return false;
  }

  const deadline = Date.now() + (opts.timeoutMs ?? 4000);
  while (Date.now() < deadline) {
    if (await socketReachable(socketPath, 300)) {
      spawnFailures = 0;
      return true;
    }
    await new Promise((r) => setTimeout(r, 200));
  }

  spawnFailures += 1;
  if (spawnFailures >= MAX_SPAWN_FAILURES) {
    cooldownUntil = Date.now() + RETRY_COOLDOWN_MS;
    // 明确告警，且告警要说清「发生了什么 + 下一步怎么办」。
    // 「在 TUI 明确告警，不静默失败」是规格的原话：静默的失败会让用户
    // 在完全不知道 SpecRune 没工作的情况下，继续用没有规范注入的 Agent。
    process.stderr.write(
      `[specrune] 警告：已连续 ${spawnFailures} 次无法启动守护进程，接下来 ${Math.round(
        RETRY_COOLDOWN_MS / 1000,
      )} 秒内将不再重试，本次会话的规范注入降级为「跳过/微缓存」。\n` +
        `  排查：① 确认 \`${binary}\` 在 PATH 上（可用 SPEC_RUNE_BIN 指定绝对路径）；\n` +
        `        ② 手动执行 \`${binary} daemon run\` 看前台报错；\n` +
        `        ③ 查看 ${resolveSocketPath().replace(/daemon\.sock$/, "daemon.log")}\n`,
    );
  }
  return false;
}
