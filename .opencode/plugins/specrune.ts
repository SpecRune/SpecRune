// SpecRune 的 OpenCode v2 宿主插件（由 OpenCode 以 Bun 加载，无编译步骤）。
//
// 对应关系：Pi 那边这套职责由 `.pi/extensions/specrune/index.ts` 承担；OpenCode
// 的等价物就是本文件，落盘在 `.opencode/plugins/specrune.ts`，OpenCode 启动时
// 自动加载该目录下的所有插件，不需要任何配置挂载。
//
// 模块形状与钩子名是**实测** OpenCode v2.0.15 得出的，不是文档抄写：
//   - 模块必须 `export default { id, setup }`，Effect schema 会校验这个形状；
//     v1 时代的「具名导出函数」与 dev 分支文档的 `{ server }` 字段名在 2.0.15
//     上都会被静默拒载（WARN "failed to load plugin"）。
//   - `setup(ctx)` 收到的是服务注册表（ctx.session / ctx.tool / ctx.shell /
//     ctx.permission / ctx.aisdk / ctx.rpc …），钩子用 `ctx.<域>.hook(名字, 处理器)`
//     命令式注册，而不是 v1 那样返回一个 hooks 对象。注册时名字不做校验，
//     名字打错就静默不触发——所以下面的名字全部经过真机触发验证。
//   - `session/prompt`  ：每条用户发言触发，载荷含 sessionID / prompt.text。
//   - `session/context` ：每轮组装 LLM 上下文时触发，载荷含 sessionID / agent /
//     system（{type:"text",text} 块数组）/ messages。往 system **追加**文本块即完成
//     稳定段注入：前面的块保持逐字节不变，provider 的前缀缓存不受影响
//     （req:injection-chain#injection-pipeline-hard-constraints）。易变段与 workflow-state 面包屑改走 messages——易变内容
//     禁入 system（req:injection-chain#injection-pipeline-hard-constraints），而 messages 的改动只影响当次模型调用、不进持久历史。
//     messages 的 Message 形状实测为 { id, role, content:[{type,text}], metadata }，
//     字段是 `content` **不是** `parts`；push 无运行时校验，写错字段不报错但内容
//     不会到达模型（静默失效）。见 req:injection-runtime#opencode-rpc-injection。
//   - `tool/execute.before`：工具调用前触发，载荷含 tool / input，只读审计用。
//
// 注入与审计逻辑与具体 OpenCode 版本解耦：若 2.x 后续小版本改了钩子名，
// 只改本文件顶部的注册表，协议层（分帧、超时、微缓存、降级）不动。

import path from "node:path";
import { existsSync, mkdirSync, writeFileSync } from "node:fs";
import { spawn } from "node:child_process";

// =============================================================================
// 二进制定位 + 熔断
// =============================================================================

// 定位 specrune 可执行文件。SPECRUNE_BIN 供本地开发期指向 go build 产物
// （与 pi 扩展同名，见 req:cli-contract#env-contract-table），其余交给 PATH。不做目录扫描。
function locateSpecruneBinary(): string {
  const fromEnv = process.env["SPECRUNE_BIN"];
  if (fromEnv && fromEnv.length > 0) return fromEnv;
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}

// 拉起失败几乎总是环境性的（二进制不在 PATH、目录不可写、权限不足），
// 重试一万次也不会变好，而每次重试都发生在 Agent 的关键路径上。熔断：
// 连续 3 次失败后冷却 30 秒，期间直接走降级（微缓存 / 跳过注入）。
const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;

// =============================================================================
// 注入桥：每次调用 popen 一个 `specrune hook-serve` 子进程（req:architecture#injection-bridge-process-shape）
// =============================================================================

// 逐轮上下文走 stdio 帧管道，不走套接字（req:injection-chain#injection-pipeline-hard-constraints）。
//
// 为什么不是直连守护进程套接字：OpenCode 跑在 Bun 上，直连套接字本来可行，
// 但那是 Bun 独有的能力，Pi（Node）连不了，两条注入链于是分叉。改成宿主各自
// popen 一个 hook-serve 子进程后，stdio 管道在 Node 与 Bun 上行为一致，
// 「只有 Bun 能直连」不再是设计变量（req:architecture#injection-bridge-process-shape）。
//
// 父子同生共死：不设 detached，子进程绑宿主生命周期，宿主退出即随之退出。
// 2026-09-25 那次「spawn 一个 detached 全局进程、两分钟倍增出上百进程」的
// 事故整类成因在结构上消失。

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

// CallFailure 是一次调用没拿到结果的四种原因。
//
// "error" 与其它三种是不同性质的一类：它意味着桥**应答了**（最常见是「没有活跃
// 任务」），属于正常跳过而不是故障——所以消息要单独带出来。
type CallFailure = "dead" | "timeout" | "error";

// CallResult 承载一次调用的三种结局：结果 / 子进程已死 / 超时 / 对端报错。
// message 只在 reason==="error" 时有值。
type CallResult<T> =
  | { ok: true; value: T }
  | { ok: false; reason: CallFailure; message?: string };

// BRIDGE_FALLBACK_MS 是「等不到响应就降级」的兜底，**不是**决定成败的预算。
//
// 预算档位表只在 Go 侧（`cli/hookserve.go` 按方法查表，req:architecture#bridge-budget-tiers）：两个宿主共用
// 同一座桥，预算只能有一个来源。TS 侧各写一份常数正是「Pi 至今每轮静默超时」
// 的成因——单一 200ms 常数对 372ms 的实测成本，稳定段与易变段每轮都在丢。
//
// 它必须大于桥的最高档（800ms），否则兜底会抢在档位之前把请求掐掉，那等于把
// 预算又搬回了 TS 侧。它只负责「桥已经没了 / 卡住了」这两种情况。
const BRIDGE_FALLBACK_MS = 1_500;

// HookBridge 是一次性的注入桥：**每次调用 spawn 一个 `specrune hook-serve`
// 子进程，发一帧、读一帧、随即终止**（req:architecture#injection-bridge-process-shape）。
//
// 为什么不常驻：常驻唯一的收益是省掉重复的 `BuildSessionContext`，而实测证明
// 那个节省**从不发生**——缓存 TTL 1s，而 `session.context` 每轮只调一次、
// 轮次间隔秒到分钟（req:architecture#bridge-no-cache）。于是常驻每轮都在白养一个进程，只多付约 18ms 的
// 启动成本（相对 372ms 的 git 成本约 5%），换来的却是一整类「长命进程里的
// 状态需要保持新鲜」的 bug。per-call 之后新进程没有状态，也就不需要新鲜。
//
// 一句话推论，也是这套实现比常驻版简单得多的原因：**一次调用只发一帧、
// 只读一帧，所以响应错配在结构上不可能发生**。child 引用、请求表、按 id
// 配对、存活探测、跨调用的缓冲累积全都不需要——它们都是为常驻服务的。
class HookBridge {
  private failures = 0;
  private cooldownUntil = 0;
  // 微缓存：key = repoRoot|agent → 最近一次成功的稳定段。桥不可用或超时
  // 时注入降级用它的值，Agent 的推理循环不被阻塞（req:architecture#daemon-process-retired / req:architecture#bridge-degradation-contract）。
  //
  // 它**不是加速器**：加速器已被 req:architecture#bridge-no-cache 删除。这 16 条是失败降级路径，
  // 与「进程内会话上下文缓存」是两回事，必须保留。
  private cache = new Map<string, string>();

  call<T>(method: string, params: unknown, root: string): Promise<CallResult<T>> {
    if (Date.now() < this.cooldownUntil) {
      return Promise.resolve({ ok: false, reason: "dead" } as CallResult<T>);
    }
    return this.exchange<T>(method, params, root);
  }

  // exchange 完成一次「spawn → 发一帧 → 读一帧 → 终止」。
  private exchange<T>(method: string, params: unknown, root: string): Promise<CallResult<T>> {
    return new Promise<CallResult<T>>((resolve) => {
      let child: ReturnType<typeof spawn>;
      try {
        // cwd + SPECRUNE_REPO：桥要知道服务哪个仓库，而它不继承宿主的启动
        // 目录（OpenCode 的 location.directory 可能是子目录）。
        // detached: false —— 父子同生共死，不做后台进程（req:architecture#injection-bridge-process-shape）。
        child = spawn(locateSpecruneBinary(), ["hook-serve"], {
          cwd: root,
          windowsHide: true,
          stdio: ["pipe", "pipe", "ignore"],
          detached: false,
          env: { ...process.env, SPECRUNE_REPO: root },
        });
      } catch {
        this.noteFailure();
        resolve({ ok: false, reason: "dead" } as CallResult<T>);
        return;
      }

      // buf 是**这一次调用**的局部累积，不跨调用：进程随调用而生灭。
      let buf = Buffer.alloc(0);
      let settled = false;
      const finish = (result: CallResult<T>): void => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        // 读完即毁：关 stdin 让 Go 侧读到 EOF 正常退出，再 kill 兜底。
        // 不留活进程是 per-call 的硬要求（req:architecture#injection-bridge-process-shape）。
        try {
          child.stdin?.end();
        } catch {
          /* 已关闭 */
        }
        try {
          if (child.exitCode === null) child.kill();
        } catch {
          /* 已经死了 */
        }
        resolve(result);
      };
      // 超时**必须**计入熔断（req:architecture#bridge-degradation-contract）：这段预算防的是「桥还在但不回话」——卡死、
      // 死锁、git 探测挂起。只计 spawn 失败的话，这类卡死每轮都重试、永不冷却，
      // 症状恰好是熔断当初要消灭的「注入时灵时不灵且零报错」。
      const timer = setTimeout(() => {
        this.noteFailure();
        finish({ ok: false, reason: "timeout" } as CallResult<T>);
      }, BRIDGE_FALLBACK_MS);

      // spawn 失败是异步的：二进制不在 PATH 时若没有 'error' 监听者会变成
      // 未捕获异常。收到即判本轮失败（下一轮是另一个全新进程）。
      child.on("error", () => {
        this.noteFailure();
        finish({ ok: false, reason: "dead" } as CallResult<T>);
      });
      child.stdout?.on("data", (chunk: Buffer) => {
        buf = Buffer.concat([buf, chunk]);
        const frame = decodeFrame(buf);
        if (frame === undefined) return; // 半截帧，等下一块
        if (frame === null) {
          // 头解不出来：整条流已废，丢弃它。
          finish({ ok: false, reason: "dead" } as CallResult<T>);
          return;
        }
        // 桥的 error 是**裸字符串**（不是 JSON-RPC 的那个对象）：hook-serve
        // 刻意不走守护进程那套带 jsonrpc 字段与令牌的自研协议（req:architecture#injection-bridge-process-shape 无鉴权面）。
        // 两侧形状不同是设计，不是 bug——所以也绝不能复用 ipc/jsonrpc.go。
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
      child.stdout?.on("close", () => finish({ ok: false, reason: "dead" } as CallResult<T>));

      try {
        // 刻意不带 jsonrpc / token 字段：hook-serve 协议不含这两样。
        // id 恒为 1 —— 它只是协议要求的字段，不用于配对（每进程只有一个请求）。
        child.stdin?.write(encodeFrame({ id: 1, method, params }));
      } catch {
        this.noteFailure();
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
  // 现象只是「规范好像没生效」，没人知道原因（req:architecture#daemon-lifecycle-retired / req:architecture#bridge-degradation-contract）。
  //
  // 告警措辞必须覆盖两类失败：spawn 失败（桥起不来）与超时（桥起来了但不回话）。
  // 只写「无法启动」的话，超时熔断会打出一条与真实故障相反的日志——排障第一步
  // 就是错的，这正是本任务要消灭的那类「说反话的降级」。
  private noteFailure(): void {
    this.failures += 1;
    if (this.failures < MAX_SPAWN_FAILURES) return;
    this.cooldownUntil = Date.now() + RETRY_COOLDOWN_MS;
    this.failures = 0;
    const binary = locateSpecruneBinary();
    process.stderr.write(
      `[specrune] 警告：注入桥已连续 ${MAX_SPAWN_FAILURES} 次没能应答（启动失败或超时未回），接下来 ` +
        `${Math.round(RETRY_COOLDOWN_MS / 1000)} 秒内不再重试，规范注入降级为「跳过/微缓存」。\n` +
        `  排查：① 确认 \`${binary}\` 在 PATH 上（可用 SPECRUNE_BIN 指定绝对路径）；\n` +
        `        ② 手动执行 \`${binary} hook-serve\` 看前台报错；\n` +
        `        ③ 若能启动但经常超时，多半是仓库过大或 git 探测挂起，先复现本条告警再调预算。\n`,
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

// =============================================================================
// 插件状态（每个 setup 调用一份；OpenCode 可能按目录多次实例化插件）
// =============================================================================

// 逐轮注入的预算档位表**不在这里**（req:architecture#bridge-budget-tiers）。
//
// 它只存在于 Go 侧 `cli/hookserve.go`（按方法查表）：两个宿主共用同一座桥，
// 预算只能有一个来源。TS 侧曾各写一份常数，那正是「Pi 至今每轮静默超时」的
// 成因——单一 200ms 对 372ms 的实测成本，稳定段与易变段每轮都在丢，而症状是
// 「注入时灵时不灵」且零报错。扩展只保留「等不到响应就降级」的兜底
// （BRIDGE_FALLBACK_MS），那不是决定成败的预算值。

// SPECRUNE_PLUGIN_DEBUG 打开后，注入的关键节点各打一行到 stderr。
// 插件跑在宿主进程里，出问题时唯一的观测口就是宿主日志——没有这个开关，
// 「注入没生效」和「注入了但内容为空」在外部看来是同一件事。
const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg: string): void {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}

let bridgeDown = false; // 一轮会话里「注入桥不在」只告警一次，不刷屏

// lastPrompt 暂存本会话最近一条用户 prompt。
//
// `workflow.state` 需要 prompt 判定跳过关键字（`prompt_injection.skip_keyword`），
// 而 `context` 钩子不携带 prompt——同一会话里只有 `prompt` 钩子拿得到。两个事件
// 是先后关系，暂存足够；取不到时按空串传，跳过关键字判定失效（面包屑照发，
// 不是故障，故不告警）。上限 64 条：只为防长会话无界增长，LRU 不做——逐轮覆盖
// 同一 sessionID，实际占用是「活跃会话数」量级。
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
// （req:injection-chain#subagent-dispatch 的跨宿主约定）。此前只有 pi 侧发出，本插件全文无引用，
// 约定实际只对一半宿主成立。
//
// 刻意不加在 `<workflow-state>` 面包屑上：那是 workflow 块自己的格式，
// 哨兵会让两处的存在性判定互相干扰（同 workflow.go:438）。
const INJECTION_SENTINEL = "<!-- trellis-hook-injected -->";

// 易变段**不做**逐轮去重，且这是刻意的——不要照抄 pi 侧的 `lastTurn`。
//
// 两个宿主的持久化语义相反，所以同一段代码在一侧是优化、在另一侧是信息丢失：
//
//   pi       `before_agent_start` 返回 `{ message }`，是 append-only 消息，
//            **进 transcript 历史**。内容逐字节未变时不再重复投递是对的——
//            历史里已经有一份，再发只是噪声（`extension.ts:1338` 的 lastTurn）。
//
//   opencode `session/context` 的 `ev.messages` **只影响当次模型调用、不进持久
//            历史**（见下方三处证据）。于是「未变就不投递」等于**这一轮的上下文里
//            根本没有易变段与面包屑**——模型会突然失去 git 状态、当前任务和
//            workflow 引导。那不是省 token，是丢信息。
//
// 三处独立证据（2026-10-03 取证）：
//   1. 本文件 `:20` 与 `injectContext` 内注释：「messages 的改动只影响当次模型
//      调用、不进持久历史」——原作者的显式声明。
//   2. `testdata/e2e/harness.mjs` 每轮构造**全新**的 `ev = { messages: [] }`。
//   3. `session.hook("context")` 语义即「每轮注入」。
//
// 原实现的无条件 `ev.messages.push` 是正确的，不是疏漏。曾被误判为「与 pi 不对称」
// 并加上 lastTurn 去重（`10-02-injection-confirmed-defects` W1），已由
// `10-03-revert-oc-volatile-dedupe` 撤销——那次只对齐了**写法**，没对齐**语义**。
//
// 判据（改动这段之前先答）：**这份内容下一轮还在不在？** 在 → 可以去重；
// 不在 → 去重就是丢信息。

// subagentCache 暂存「会话 → 是否子代理」的判定结果（req:injection-runtime#workflow-state-decision）。
//
// 判据是宿主持久化的 parentID：子会话创建时写死、此后不变，所以**确定性的**
// 结论（含「确认主会话」，主会话 parentID 为 NULL）可以按 sessionID 缓存，
// 每会话只付一次 SDK 往返。`session.get` 的异常**不缓存**：那不是确定性结论，
// 下一轮重试；失败方向遵循「宁漏关不误关」——判不出子代理就按主会话处理
// （= 现状，不会比今天更坏），而 parentID 判据天然不会把主会话误报成子代理。
const subagentCache = new Map<string, boolean>();
const SUBAGENT_CACHE_LIMIT = 64;

function cacheSubagentFlag(sessionID: string, isSub: boolean): void {
  if (subagentCache.size >= SUBAGENT_CACHE_LIMIT) {
    const oldest = subagentCache.keys().next();
    if (!oldest.done) subagentCache.delete(oldest.value);
  }
  subagentCache.set(sessionID, isSub);
}

// HostSessionApi 是子代理判定用到的最小宿主 SDK 面（ctx 就是 OpenCode server
// client，`session.get` 返回 Session.Info；这里只声明消费到的字段）。
interface HostSessionApi {
  get?: (args: { sessionID: string }) => Promise<{ parentID?: string } | undefined>;
}

// resolveSubagent 判定会话是否子代理（宿主派生的独立 session）。
//
// 判据用 parentID 而不是 agent 名单：名单会漂移（内置改名、用户自定义），只配
// 做辅助信号；parentID 是宿主持久化的权威事实（research/01 §4 的旁路评级）。
// 宿主没有 `session.get`（老版本）时按主会话处理 = 现状。
async function resolveSubagent(sessionApi: HostSessionApi | undefined, sessionID: string): Promise<boolean> {
  const cached = subagentCache.get(sessionID);
  if (cached !== undefined) return cached;
  if (!sessionApi?.get) return false;
  try {
    const info = await sessionApi.get({ sessionID });
    const isSub = typeof info?.parentID === "string" && info.parentID.length > 0;
    cacheSubagentFlag(sessionID, isSub);
    return isSub;
  } catch (e) {
    debug(`session.get 失败，按主会话处理：${(e as Error).message}`);
    return false; // 异常不缓存，下轮重试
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
  // messages 是本次模型调用的消息数组（形状见文件头）。易变段与面包屑走这里。
  messages?: Array<{ id?: string; role?: string; content?: Array<{ type: string; text: string }>; metadata?: unknown }>;
}

// session.context 与 workflow.state 的响应形状（对齐 Go 侧 ipc 包）。
interface SessionCtxResult {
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
  input?: unknown;
}

// resolveRepoRoot 从起点目录向上找 `.specrune`。
//
// OpenCode 的项目目录不保证是仓库根（从子目录启动、monorepo），直接把 cwd
// 当 repoRoot 会让注入桥回答「这不是一个 SpecRune 项目」——注入静默消失，
// 而症状看起来像桥坏了。向上走到根为止，找不到就原样返回（交给桥去明确报错，
// 那条错误比这里猜一个仓库强）。
// SPECRUNE_REPO 是显式覆盖（与 CLI 同名，见 req:cli-contract#env-contract-table），优先于向上查找。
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

// warnOnceBridgeDown 一轮会话里只告警一次，不刷屏。
//
// 降级必须留日志（req:architecture#daemon-lifecycle-retired / req:architecture#bridge-degradation-contract）：注入还在跑（微缓存 / 跳过），用户看到的现象
// 只是「规范好像没生效」，没人知道原因就跟没修一样。
function warnOnceBridgeDown(): void {
  if (bridgeDown) return;
  bridgeDown = true;
  process.stderr.write("[specrune] 注入桥不可用，本轮注入降级（不影响 Agent 运行）\n");
}

// injectContext 在每轮上下文组装时注入会话上下文。
//
// 与 Pi 侧同构：稳定段进 system，易变段与 workflow-state 面包屑进 messages
// （req:injection-chain#injection-pipeline-hard-constraints 的二分在两个宿主上必须一致，否则「前缀稳定」这条承诺只对 Pi 成立）。
//
// 为什么每轮都调：任务状态在会话中途可能切换（task start / finish），注入内容
// 必须跟着走。桥超时或不在时回退微缓存，再不行就跳过——本轮注入失败绝不允许
// 阻断 Agent 的推理循环。
//
// 曾经这里调的是 `context.compile`（子代理派发专用），于是无活跃任务时整轮
// 零注入、且永远拿不到 no_task 引导块。修复见 req:injection-runtime#opencode-rpc-injection。
//
// sessionApi 是宿主 SDK 面（setup 的 ctx.session），供子代理判定用（req:injection-runtime#workflow-state-decision）：
// 判定成立时 workflow.state 带 `role: "subagent"`，Go 侧对无指针的子代理渲染
// delegated——no_task 的建任务引导到不了在岗子代理。TS 只传事实（req:injection-chain#injection-pipeline-hard-constraints），
// delegated 的语义在 Go/模板侧；sessionApi 缺席（老宿主）= 现状。
async function injectContext(
  ev: ContextEvent,
  repoRoot: string,
  sessionApi?: HostSessionApi,
): Promise<void> {
  try {
    const params = { repoRoot, contextKey: `opencode_${ev.sessionID}`, platform: "opencode" };
    // 一次 session.context(mode=split) 拿两段，不分两次调。BuildSessionContext
    // 每次都要跑 git（status / for-each-ref / log），两次调用等于把 git 成本翻倍
    // ——而 per-call 之后**没有进程内缓存可省**（req:architecture#bridge-no-cache），所以翻倍就是实打实的
    // 翻倍。桥侧 800ms 档让这一次付得起（req:architecture#bridge-budget-tiers）。
    const split = await client.call<SessionCtxResult>("session.context", { ...params, mode: "split" }, repoRoot);

    // ① 稳定段 → system。内容是身份/包/路径，逐轮相同即逐字节稳定，进 system
    //    不破前缀缓存（req:injection-chain#injection-pipeline-hard-constraints）。桥缺席时回退微缓存。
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
        // dead / timeout / error 三种都要说话：降级可以，静默不行（req:architecture#daemon-lifecycle-retired）。
        // 「没打这行日志」与「注入了但内容为空」在外部看来是同一件事——
        // 那是上一轮把 context.compile 的失败静默掉之后踩过的坑。
        debug(`跳过 STABLE：${split.reason}${split.reason === "error" ? `（${split.message ?? ""}）` : ""}`);
      }
    }

    // ② 易变段 + workflow-state 面包屑 → messages。易变内容禁入 system
    //    （req:injection-chain#injection-pipeline-hard-constraints）；messages 的改动只影响当次模型调用，不进持久历史。
    //    无活跃任务时 workflow.state 仍会回 no_task 引导块——这正是「恰好在
    //    最需要引导的状态下引导为空」那个缺口的修复点（req:injection-runtime#opencode-rpc-injection）。
    if (Array.isArray(ev.messages)) {
      // 子代理判定（req:injection-runtime#workflow-state-decision）：parentID 非空 ⇒ 子代理。判定只服务 workflow.state
      // 的 role 传参，放这里而不是函数入口——messages 缺席时无需付 SDK 往返。
      // ev.agent 只作 debug 观测不参与判定（名单会漂移，research/01 §4）。
      const isSub = await resolveSubagent(sessionApi, ev.sessionID);
      if (isSub) {
        debug(`子代理判定成立（parentID 非空）session=${ev.sessionID} agent=${ev.agent ?? "-"}`);
      }
      const wf = await client.call<WorkflowStateResult>("workflow.state", {
        ...params,
        // role 只在判定成立时出现：缺省（主会话 / 判定失败降级）= 逐字节现行为。
        ...(isSub ? { role: "subagent" } : {}),
        prompt: lastPrompt.get(ev.sessionID) ?? "",
      }, repoRoot);
      const parts: string[] = [];
      if (split.ok && split.value?.volatile) parts.push(split.value.volatile);
      // 面包屑取一次并就地判空：skipped 的空块不是故障，是「本轮按配置不注入」。
      // 用三元取值而不是 Boolean(...) 中间别名：别名会切断控制流窄化，
      // 迫使后面用 `!` 断言 `wf.value`（tsc TS2339）。
      const crumb =
        wf.ok && wf.value?.block && !wf.value.skipped ? wf.value.block : undefined;
      if (crumb) parts.push(crumb);
      const hasBreadcrumb = crumb !== undefined;
      if (parts.length > 0) {
        const text = parts.join("\n\n");
        // 每轮**无条件**投递，不做逐字节去重：ev.messages 不进持久历史，未变而不
        // 投递 = 这一轮的上下文里没有易变段与面包屑（模型会失去 git 状态、当前
        // 任务与 workflow 引导）。判据与 pi 侧 lastTurn 的差别见 INJECTION_SENTINEL
        // 上方的注释——不要照抄，详见 10-03-revert-oc-volatile-dedupe。
        ev.messages.push({
          id: `specrune_${ev.sessionID}_${ev.messages.length}`,
          role: "user",
          content: [{ type: "text", text: `${INJECTION_SENTINEL}\n${text}` }],
          metadata: { specrune: true },
        });
        debug(`注入易变段 ${Buffer.byteLength(text, "utf8")} 字节（面包屑 ${hasBreadcrumb ? "有" : "无"}）`);
      } else {
        debug(`跳过易变段：volatile=${split.ok ? "空段" : split.reason} 面包屑=${hasBreadcrumb ? "有" : "无"}`);
      }
    }
    if (!split.ok && split.reason !== "error") warnOnceBridgeDown();
  } catch (e) {
    process.stderr.write(`[specrune] 注入失败（已跳过本轮）：${(e as Error).message}\n`);
  }
}

// parseTicketCommands 从 shell 命令串里识别会话敏感的 specrune 命令。
//
// 这是 shell 票据的写端。存在理由是实测结论（见 Go 侧 active.go 的票据注释）：
// **没有任何被调研的平台会把会话 id 导出到 shell 子进程**——OpenCode 也是。
// 于是 `specrune task start <ref>` 在 OpenCode 的 bash 里跑时无从得知自己属于
// 哪个会话，任务指针写不到 `opencode_<sessionID>` 名下，注入就永远不会发生。
// 钩子恰好在 shell 命令执行**前**触发，这里是唯一能桥接的时机。
//
// 只认显式 `specrune task start/current/finish` 与 `specrune session record`
// （带路径前缀与 .exe 后缀也认）；解析不出任务引用的 start 不写——票据侧
// taskRefsMatch 对空引用本来也判不中。
//
// `session record` 在名单里：记录头的 session / platform / task 全靠会话身份，
// OpenCode 不注入环境变量、也不把会话 id 交给 shell 子进程，票据是它唯一的
// 通道。少了它，OpenCode 下每条记录都写不出身份（Pi 走注入变量因而正常）。
//
// 路径前缀不是可选项：Windows 上二进制叫 specrune.exe，且 agent 几乎总是用
// 相对路径调它（bin\specrune.exe）。原正则只认裸 `specrune`，于是 Windows 上
// 票据桥**从未生效过**——`task start` 一律走降级模式、指针绑不上。症状是
// 「OpenCode 绑不上 session」，与 worktree 缺陷表象相同，两个问题极易互相掩盖。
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
// （.specrune/.runtime/shell-tickets/*.json，TTL 30 秒与 ShellTicketTTLSeconds
// 对齐）。任何一步失败都静默退化为「无身份」——那是 task start 会显式报错的
// 状态，不是崩溃状态。
function writeShellTicket(ev: ToolEvent, repoRoot: string): void {
  try {
    if (ev.tool !== "shell" || !ev.sessionID) return;
    const input = ev.input as { command?: string; workdir?: string } | undefined;
    if (!input?.command) return;
    const subs = parseTicketCommands(input.command);
    if (subs.length === 0) return; // 没有会话敏感的命令就不需要桥接
    // 非 SpecRune 仓库不落任何文件：不能因为装了 OpenCode 就在每个项目里
    // 制造 .specrune/。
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

// =============================================================================
// 插件入口
// =============================================================================

// 钩子注册在 setup 闭包里而不是模块顶层：OpenCode 可能以不同项目目录多次
// 实例化同一份插件，repoRoot 必须跟各自的 location.directory 走，共享的
// 只有连接与微缓存。
const setup = async (ctx: {
  location?: { directory?: string };
  session: {
    hook: (name: string, handler: (ev: any) => Promise<void>) => void;
    // get 是宿主 SDK 面：`session.get({ sessionID })` 返回 Session.Info
    // （本插件只消费 parentID，req:injection-runtime#workflow-state-decision 子代理判定）。可选：宿主缺它时按主会话
    // 处理（= 现状，宁漏关不误关）。
    get?: (args: { sessionID: string }) => Promise<{ parentID?: string } | undefined>;
  };
  tool: { hook: (name: string, handler: (ev: any) => Promise<void>) => void };
}) => {
  const baseDir = ctx.location?.directory || process.cwd();
  const repoRoot = () => resolveRepoRoot(baseDir);

  // 曾经每条会话首句都走一次 session.handshake（登记仓库 + 协议版本协商）。
  // 那套握手是给守护进程设计的：协议版本不一致时要让旧实例退出重起，而单例锁
  // 握在旧实例手里。注入桥没有这个对象——它每轮只服务自己的父进程、协议只有一
  // 种形状、无常驻实例可重启（req:architecture#injection-bridge-process-shape）。所以这里只剩 prompt 暂存。
  ctx.session.hook("prompt", async (ev: PromptEvent) => {
    stashPrompt(ev.sessionID, ev.prompt?.text);
  });

  ctx.session.hook("context", async (ev: ContextEvent) => {
    await injectContext(ev, repoRoot(), ctx.session);
  });

  ctx.tool.hook("execute.before", async (ev: ToolEvent) => {
    auditToolCall(ev);
    writeShellTicket(ev, repoRoot());
  });
};

export default {
  id: "specrune",
  // 字段名必须是 setup：2.0.15 的加载 schema 只认 id + setup/effect 之一，
  // 名字写错（比如 dev 分支的 server）整份插件会被静默拒载。
  setup,
};
