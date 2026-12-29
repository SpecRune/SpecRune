package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

// cmdHookServe 是两个宿主（Pi 扩展 / OpenCode 插件）共用的注入桥。
//
// 进程形态见 req:architecture#injection-bridge-process-shape：**每次调用 spawn 一个子进程，
// 发一帧、读一帧、随即终止**。不做逐轮复用，进程内因此不存在会陈旧的跨调用状态
// （req:architecture#bridge-no-cache）。
//
// 协议与 ipc 套接字同一分帧（LSP 式 Content-Length），但**刻意不走 JSON-RPC**：那套带
// `jsonrpc` 字段与访问令牌，宿主侧实现没有、也不该有鉴权面
// （req:architecture#injection-bridge-process-shape「无常驻进程、无监听端口、无鉴权面」）。
//
// 正常形态是「一帧请求 → 一帧响应 → stdin 关闭」，所以这个循环在实践中只跑一轮。保留
// 循环是为了让 EOF 与畸形输入都有确定的收束方式：出现不可恢复的解帧错误即结束服务，
// 不在坏流上继续读（req:injection-chain#injection-pipeline-hard-constraints）。
func (a *App) cmdHookServe(args []string) error {
	bridgeStarted := time.Now()
	// req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」，这条比人机命令更硬：桥是宿主
	// popen 出来的 IPC 子进程，**唯一的输入输出就是管道**。少了短路，`hook-serve --help`
	// 会去读 stdin 上的第一帧，读到 EOF 后退出码 0、零输出——正是
	// req:cli-contract#ipc-payload-contract 反对的谎报成功。短路必须早于碰 stdin。
	flags := parseArgs(args, "help", "h")
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.hookServeHelp()
		return nil
	}

	if a.Stdin == nil {
		return fmt.Errorf("hook-serve 需要 stdin")
	}
	reader := bufio.NewReader(a.Stdin)
	for {
		payload, err := ipc.ReadMessage(reader)
		// EOF 与不可恢复的解帧错误同路：结束服务。宿主每次调用都是新进程，
		// 不存在「重起」——下一轮自然是另一个全新的桥（req:architecture#bridge-degradation-contract）。
		if err != nil {
			return nil
		}
		var req hookRequest
		if jerr := json.Unmarshal(payload, &req); jerr != nil {
			// 没有可回的 id，只能丢弃这一帧、继续等下一帧。
			continue
		}
		if req.Method == "session.context" {
			// 自动跟随升级是纯旁路：检测/加锁/spawn 的任何失败都在
			// maybeTriggerAutoUpdate 内部吞掉，本帧响应与预算不受影响
			// （req:upgrade-contract#auto-update-contract）。
			maybeTriggerAutoUpdate(hookSessionRepoRoot(req.Params), a.Version)
		}
		resp := hookResponse{ID: req.ID, Protocol: specrune.ProtocolVersion}
		var stages hookStageDurations
		derr := a.serveHookRequest(&req, &resp, func(method string, params json.RawMessage, out *hookResponse) error {
			// 旧方法沿用原解码规则。回执必须从原始帧核对外层字段，不能只检查已经选中的 params。
			if method == "goal.guard" || method == "workflow.record" || method == "workflow.read" {
				var checked hookRequest
				if err := decodeWorkflowJSON(payload, &checked); err != nil {
					return err
				}
				params = checked.Params
			}
			return a.hookDispatchObserved(method, params, out, func(value hookStageDurations) { stages = value })
		})
		derr.sample.Build, derr.sample.Render, derr.sample.Snapshot = stages.Build, stages.Render, stages.Snapshot
		derr.sample.Startup = time.Since(bridgeStarted)
		a.observeHookPerformance(derr.sample)
		if !derr.served {
			// 超预算：不在坏流上继续读（req:injection-chain#injection-pipeline-hard-constraints / req:architecture#bridge-budget-tiers）。进程退出即关闭管道，
			// 宿主那侧挂着的读被真正取消，本轮降级，下一轮是新进程。
			//
			// 用专用退出码而不是 0：零字节 + 0 退出码对宿主是一个不可区分的信号，
			// 「按预算主动放弃」「崩溃」「被信号杀」三种结局长得一模一样，宿主只能一律
			// 当成故障并累计熔断次数（req:architecture#bridge-degradation-contract）。
			return &silentExit{code: hookServeBudgetMissExitCode}
		}
		if derr.err != nil {
			resp.Error = derr.err.Error()
		}
		out, merr := json.Marshal(resp)
		if merr != nil {
			continue
		}
		// 写响应带 deadline：宿主停止读时管道会填满，写调用会一直挂着。到期即返回
		// 错误，与其它 I/O 失败同路——结束服务。
		//
		// 只有写这一侧有截止时间：写是对端**已经在等**的应答，宿主刚发了请求却不再
		// 读，5s 不动就说明流已经废了。读那一侧由宿主侧兜底（BRIDGE_FALLBACK_MS，
		// 超时即杀子进程，req:architecture#bridge-degradation-contract）。
		setStdioWriteDeadline(a.Stdout, time.Now().Add(hookServeStdioWriteBudget))
		if werr := ipc.WriteMessage(a.Stdout, out); werr != nil {
			return nil
		}
	}
}

// hookServeHelp 打印注入桥的用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
func (a *App) hookServeHelp() {
	fmt.Fprint(a.Stdout, `specrune hook-serve — 逐轮注入桥：stdin/stdout 上的帧协议

用法:
  specrune hook-serve

这条命令不是给人敲的：它由宿主扩展（Pi / OpenCode）用 popen 起成一个子进程，
一帧请求进去、一帧响应出来，宿主随即关闭 stdin，本进程终止。**人直接跑它
通常只会立刻收到 EOF 然后退出，零输出**——没有请求就什么都没有，不是坏了。

协议（LSP 式分帧，与 ipc 套接字同一分帧）:
  请求  Content-Length: <字节数>\r\n\r\n{"id":<n>,"method":"<方法>","params":{...}}
  响应  Content-Length: <字节数>\r\n\r\n{"id":<n>,"protocol":1, ...该方法自己的字段...}

方法:
  session.context   编译会话上下文，返回 text / stable / volatile / status
  workflow.state    返回当前阶段的注入块，返回 block / skipped / status
  goal.guard        用户明确授权后核对单步与恢复依据（goalGuard=1），支持只读预览和查询（goalWorkflow=1）
                    配套 task goal-input 可只读解析验收材料（goalInput=1）
  workflow.record   在当前项目记录宿主活动或工具回执（session.context 返回 workflowReceipts=1 时）
  workflow.read     只读当前项目的工作流窗口，返回 window（可带 epoch / after 增量读取）

帧协议走 stdin/stdout，不是套接字：无常驻进程、无监听端口、无鉴权面
（req:architecture#injection-bridge-process-shape）。请求参数自带 repoRoot/contextKey，所以本命令不认
--repo。每个方法有各自的应答预算（req:architecture#bridge-budget-tiers），超预算即结束服务且**不写响应**——
迟到几百毫秒的答案对宿主与「本轮没拿到」价值相同，却会让日志显示
「注入成功」。

  help, -h, --help   显示本帮助
`)
}

// hookServeBudgets 是逐轮往返的预算档位表（req:architecture#bridge-budget-tiers）。
//
// 数字沿用 req:injection-chain#budget-tier-contract，**生效点在这里**：两个宿主共用同一座桥，
// 预算只能有一个来源，TS 侧不自带 deadline 常数。依据是「这个方法要付多少钱」：
//   - session.context 要跑 BuildSessionContext（git status / for-each-ref / log），
//     净成本约 372ms（req:injection-chain#budget-tier-background）。
//   - goal.guard 在锁内同步保存授权进度，慢写可能超过默认时限。
//   - 其余方法只做小范围文件操作；工作流记录的锁等待另有上限。
var hookServeBudgets = map[string]time.Duration{
	"session.context": 800 * time.Millisecond,
	"goal.guard":      800 * time.Millisecond,
}

const hookServeDefaultBudget = 200 * time.Millisecond

// hookServeStdioWriteBudget 是写**一帧响应**的上限，与按方法的预算档位无关。
//
// 档位管的是「这个方法付多少钱」，这里管的是「对端还在不在读」：管道写满后
// write 会一直挂着，宿主刚发了请求却不再读时 5s 不动就说明流已经废了。
// 这是防畸形输入（与 ipc.MaxMessageSize 同类），不是延迟指标。
const hookServeStdioWriteBudget = 5 * time.Second

// hookServeBudgetMissExitCode 是「按预算主动放弃」的专用退出码。
//
// 桥仍然**不写任何响应**——迟到的答案对宿主毫无价值，这一点不变。变的只是让宿主能
// 把「我按预算放你鸽子」与「我崩了/卡死了」分开：前者是本轮降级、下一轮照旧，累加
// 熔断次数只会把一次偶发变慢升级成 30 秒的注入停摆
// （req:architecture#bridge-degradation-contract）。0/1/2 已被分别占用为「无响应/通用
// 错误/用法错误」，这里取下一个空闲值。
const hookServeBudgetMissExitCode = 3

func hookServeBudget(method string) time.Duration {
	if d, ok := hookServeBudgets[method]; ok {
		return d
	}
	return hookServeDefaultBudget
}

type hookServeResult struct {
	served bool // 预算内完成；false 表示超预算，调用方应结束服务
	err    error
	sample hookPerformanceSample
}

// serveHookRequest 在该方法的预算内完成一次派发。
//
// 超预算不写响应：迟到几百毫秒的答案对宿主与「本轮没拿到」价值相同，但它会让日志
// 显示「注入成功」而实际超出了这一档能接受的等待——静默超时正是从这种「超时了但
// 看不出来」开始的（req:injection-chain#budget-tier-background）。
//
// 这里不做「context 竞速 + 假装取消」：派发同步跑完，判定落在耗时上，真正的 I/O 取消
// 由**进程退出**完成（管道随之关闭，宿主侧的挂起读被真正解除）。
func (a *App) serveHookRequest(
	req *hookRequest,
	resp *hookResponse,
	dispatch func(string, json.RawMessage, *hookResponse) error,
) hookServeResult {
	start := time.Now()
	derr := dispatch(req.Method, req.Params, resp)
	if elapsed := time.Since(start); elapsed > hookServeBudget(req.Method) {
		return hookServeResult{served: false, sample: hookPerformanceSample{Method: req.Method, Total: elapsed, Budget: hookServeBudget(req.Method), Outcome: "timeout", Fallback: true}}
	}
	return hookServeResult{served: true, err: derr, sample: hookPerformanceSample{Method: req.Method, Total: time.Since(start), Budget: hookServeBudget(req.Method), Outcome: outcomeForError(derr), Fallback: derr != nil}}
}

func outcomeForError(err error) string {
	if err != nil {
		return "fallback"
	}
	return "success"
}

func (a *App) observeHookPerformance(sample hookPerformanceSample) {
	if sample.Method == "" {
		return
	}
	// debug 行必须**同步**写：超预算的那一条是本进程最后一条日志，主协程紧接着
	// return 并退场，交给 goroutine 就永远发不出去——最需要日志的时刻正好没有日志。
	if os.Getenv("SPECRUNE_PLUGIN_DEBUG") == "1" && a.Stderr != nil {
		_, _ = fmt.Fprintf(a.Stderr, "hook performance method=%s total_ms=%d build_ms=%d render_ms=%d snapshot_ms=%d startup_ms=%d budget_ms=%d outcome=%s\n", sample.Method, sample.Total.Milliseconds(), sample.Build.Milliseconds(), sample.Render.Milliseconds(), sample.Snapshot.Milliseconds(), sample.Startup.Milliseconds(), sample.Budget.Milliseconds(), sample.Outcome)
	}
	if a.hookPerformanceSink == nil {
		return
	}
	// Diagnostic writers are arbitrary (and may block). A one-slot queue makes
	// observation fail-open: a full queue drops the sample rather than delaying
	// the IPC response. The queue is owned by this App and never crosses calls.
	a.hookPerformanceOnce.Do(func() {
		a.hookPerformanceQueue = make(chan hookPerformanceSample, 1)
		go func() {
			for value := range a.hookPerformanceQueue {
				func() {
					defer func() { _ = recover() }()
					a.hookPerformanceSink(value)
				}()
			}
		}()
	})
	select {
	case a.hookPerformanceQueue <- sample:
	default:
	}
}

type hookRequest struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// hookResponse 是逐轮注入桥的统一响应形状。字段按方法互斥使用：
// session.context 用 Text/Stable/Volatile/Status，workflow.state 用 Block/Skipped/Status。
//
// Protocol 是每一帧都带的契约版本（含错误帧）：插件据此判断后端是否还在自己
// 认识的协议内，而不是去比对产品版本——产品命令可以独立演进。
type hookResponse struct {
	ID               int                      `json:"id"`
	Protocol         int                      `json:"protocol"`
	Text             string                   `json:"text,omitempty"`
	Stable           string                   `json:"stable,omitempty"`
	Volatile         string                   `json:"volatile,omitempty"`
	Block            string                   `json:"block,omitempty"`
	Skipped          bool                     `json:"skipped,omitempty"`
	Status           string                   `json:"status,omitempty"`
	GoalGuard        int                      `json:"goalGuard,omitempty"`
	GoalBoundWrites  int                      `json:"goalBoundWrites,omitempty"`
	GoalWorkflow     int                      `json:"goalWorkflow,omitempty"`
	GoalInput        int                      `json:"goalInput,omitempty"`
	GoalRecheck      int                      `json:"goalRecheck,omitempty"`
	GoalReviewPaths  int                      `json:"goalReviewPaths,omitempty"`
	Decision         *specrune.GoalDecision   `json:"decision,omitempty"`
	WorkflowReceipts int                      `json:"workflowReceipts,omitempty"`
	Window           *specrune.WorkflowWindow `json:"window,omitempty"`
	Error            string                   `json:"error,omitempty"`
}

func (a *App) hookDispatchObserved(method string, params json.RawMessage, resp *hookResponse, observe func(hookStageDurations)) error {
	switch method {
	case "session.context":
		var p struct {
			RepoRoot   string `json:"repoRoot"`
			Mode       string `json:"mode"`
			ContextKey string `json:"contextKey"`
		}
		if err := json.Unmarshal(blankJSON(params), &p); err != nil {
			return err
		}
		var res ipc.SessionContextResult
		// 直接走 CLI 直调那条实现，不包缓存：per-call 之后进程内没有可缓存的
		// 跨调用状态，进程内的缓存恒为空，也就没有任何东西会陈旧（req:architecture#bridge-no-cache）。
		if err := localSessionContextObserved(p.RepoRoot, p.Mode, "", p.ContextKey, false, &res, observe); err != nil {
			return err
		}
		resp.Text = res.Text
		resp.Stable = res.Stable
		resp.Volatile = res.Volatile
		resp.Status = res.Status
		resp.GoalGuard = 1
		resp.GoalBoundWrites = 1
		resp.GoalWorkflow = 1
		resp.GoalInput = 1
		resp.GoalRecheck = 1
		resp.GoalReviewPaths = 1
		resp.WorkflowReceipts = specrune.WorkflowSchema
	case "goal.guard", "workflow.record", "workflow.read":
		return a.hookWorkflow(method, params, resp)
	case "workflow.state":
		var p struct {
			RepoRoot   string `json:"repoRoot"`
			ContextKey string `json:"contextKey"`
			Prompt     string `json:"prompt"`
			// Role 是可选的会话角色标记（req:injection-runtime#workflow-state-decision，取值见 specrune.RoleSubagent）。
			// 由宿主插件按 parentID 判定后传入；缺省 = 主会话。
			Role string `json:"role"`
		}
		if err := json.Unmarshal(blankJSON(params), &p); err != nil {
			return err
		}
		var res ipc.WorkflowStateResult
		if err := localWorkflowState(p.RepoRoot, p.ContextKey, "", p.Prompt, p.Role, &res); err != nil {
			return err
		}
		resp.Block = res.Block
		resp.Skipped = res.Skipped
		resp.Status = res.Status
	default:
		return fmt.Errorf("未知的 hook 方法 %q", method)
	}
	return nil
}

// hookSessionRepoRoot 只从 session.context 参数里取 repoRoot。
//
// 自动升级触发点在派发之前，不能复用 hookDispatchObserved 里的结构体；这里
// 解不开就返回空串，让 maybeTriggerAutoUpdate 直接跳过，不改变派发路径的错误语义。
func hookSessionRepoRoot(raw json.RawMessage) string {
	var params struct {
		RepoRoot string `json:"repoRoot"`
	}
	if err := json.Unmarshal(blankJSON(raw), &params); err != nil {
		return ""
	}
	return strings.TrimSpace(params.RepoRoot)
}

// blankJSON 把空参数补成空对象，避免 json.Unmarshal(nil) 报错。
func blankJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	return raw
}

// writeDeadliner 让 stdio 的写端能带真实 I/O deadline（req:injection-chain#injection-pipeline-hard-constraints）。
//
// 载体从 net.Conn 换成 os.File 后，deadline 不再是「给连接设个时间」而是
// 「给这一个 fd 设」。**但它不是到处都成立**：deadline 只对 pollable 的 fd
// 生效，而 Windows 上从父进程继承来的管道句柄（os.Stdin / os.Stdout）不是。
// 2026-09-27 实测：os.Stdin.SetReadDeadline 与 os.Pipe() 两端都返回
// `file type does not support deadline`。所以「设了就有保护」是错的——
// 下面必须容忍它失败，且**不能**把任何正确性押在它生效上。
type writeDeadliner interface{ SetWriteDeadline(time.Time) error }

// setStdioWriteDeadline 尽力给写端设 deadline；载体不支持时静默跳过。
//
// 跳过是安全的，而且必须跳过：这条 deadline 是对「宿主停止读」的加固，不是
// 协议前提。写失败一律由 ipc.WriteMessage 的返回值兜住，宿主那侧还有一层
// 兜底超时（req:architecture#bridge-degradation-contract），任何一层都足以结束服务。
func setStdioWriteDeadline(f any, at time.Time) {
	if d, ok := f.(writeDeadliner); ok {
		_ = d.SetWriteDeadline(at)
	}
}
