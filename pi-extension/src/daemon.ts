import os from "node:os";
import path from "node:path";
import net from "node:net";
import { spawn } from "node:child_process";

// normalizeSocketPath 把分隔符统一成当前平台的形式。
//
// 为什么必要：环境变量 / 配置项里混用 `/` 是常态（写着顺手），但 Windows 的
// AF_UNIX 对路径字符串很敏感——Go 侧监听在反斜杠形式上，Node 拿正斜杠去连
// 就可能连不上同一个套接字，症状是每次探测都超时，而不是报「文件不存在」。
function normalizeSocketPath(p: string): string {
  return process.platform === "win32" ? p.split("/").join("\\") : p;
}

// 解析守护进程套接字路径。与 Go 侧 core/internal/platform 的运行时目录选择保持一致：
// 套接字落在用户级缓存目录下的 SpecRune/，因为它跨仓库全局单例且受 108 字节路径上限约束。
export function resolveSocketPath(): string {
  const fromEnv = process.env["SPEC_RUNE_SOCKET"];
  if (fromEnv && fromEnv.length > 0) return normalizeSocketPath(fromEnv);

  const home = os.homedir();
  let cacheDir: string;
  if (process.platform === "win32") {
    cacheDir = process.env["LOCALAPPDATA"] ?? path.join(home, "AppData", "Local");
  } else if (process.platform === "darwin") {
    cacheDir = path.join(home, "Library", "Caches");
  } else {
    cacheDir = process.env["XDG_CACHE_HOME"] ?? path.join(home, ".cache");
  }
  // 注意：规格 §10.4 文本写的是 specrune.sock，但 Go 侧 platform/dirs.go 的
  // SocketFileName 实际是 daemon.sock——以 Go 侧源码为准。
  return normalizeSocketPath(path.join(cacheDir, "SpecRune", "daemon.sock"));
}

// 定位守护进程二进制。优先用 SPEC_RUNE_DAEMON 环境变量（本地开发期指向 go build 产物），
// 否则依赖 PATH 查找 specrune-daemon。不做目录扫描——保持简单。
export function locateDaemonBinary(): string {
  const fromEnv = process.env["SPEC_RUNE_DAEMON"];
  if (fromEnv && fromEnv.length > 0) return fromEnv;
  return process.platform === "win32" ? "specrune-daemon.exe" : "specrune-daemon";
}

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
export async function ensureDaemon(
  socketPath = resolveSocketPath(),
  opts: { timeoutMs?: number; spawnBinary?: string } = {},
): Promise<boolean> {
  if (await socketReachable(socketPath, 400)) return true;

  const binary = opts.spawnBinary ?? locateDaemonBinary();
  try {
    const child = spawn(binary, [], {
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
    if (await socketReachable(socketPath, 300)) return true;
    await new Promise((r) => setTimeout(r, 200));
  }
  return false;
}
