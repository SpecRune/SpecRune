package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"specrune/internal/channel"
)

// =============================================================================
// supervisor 进程
// =============================================================================
//
// 以 `specrune channel __supervisor <channel> <worker> <config-path>` 运行，
// 独占一个 worker（claude 或 codex），在 worker 与 channel 的 events.jsonl
// 之间做桥。
//
// 三个并发循环：
//  1. stdout reader —— 按行读 worker stdout → 适配器 → 追加事件
//  2. inbox watcher —— 在 events.jsonl 上等 `to=<worker>` 的消息与打断请求，
//     经适配器编码后写进 worker stdin
//  3. 信号处理 —— SIGTERM → 关 worker stdin → 3s → SIGTERM → 3s → SIGKILL
//     → 写 `killed` 事件 → 退出

// supervisorConfig 是 spawn 写给 supervisor 的配置。
//
// 字段名与上游逐字对齐：这个文件是 `channel spawn` 与被 fork 出来的
// supervisor 之间的契约，两边可能是不同版本的二进制。
type supervisorConfig struct {
	Provider string `json:"provider"`
	Cwd      string `json:"cwd"`
	// SystemPrompt 是「channel 协议前缀 + agent 正文」拼出来的完整提示词。
	// 通过 claude 的 `--append-system-prompt(-file)` 或 codex 的
	// `developerInstructions` 注入。supervisor 还会把它持久化到
	// `<worker>.system-prompt.md`，并把路径交给适配器，好让适配器绕开
	// 操作系统的 argv 长度上限。
	//
	// 没有「初始用户消息」——worker spawn 之后就保持在收件箱空闲状态，它
	// 看到的第一条消息是 channel 里下一条 `send --to <worker>`。
	SystemPrompt     string            `json:"systemPrompt"`
	Env              map[string]string `json:"env,omitempty"`
	Model            string            `json:"model,omitempty"`
	Resume           string            `json:"resume,omitempty"`
	Sandbox          string            `json:"sandbox,omitempty"`
	TimeoutMs        float64           `json:"timeoutMs,omitempty"`
	WarnBeforeMs     float64           `json:"warnBeforeMs,omitempty"`
	IdleTimeoutMs    float64           `json:"idleTimeoutMs,omitempty"`
	SpawnedBy        string            `json:"spawnedBy,omitempty"`
	Agent            string            `json:"agent,omitempty"`
	ContextFiles     []string          `json:"contextFiles,omitempty"`
	ContextManifests []string          `json:"contextManifests,omitempty"`
	InboxPolicy      string            `json:"inboxPolicy,omitempty"`
}

// shutdownReason 是「这个 worker 为什么没了」。
type shutdownReason string

const (
	reasonExplicitKill shutdownReason = "explicit-kill"
	reasonTimeout      shutdownReason = "timeout"
	reasonCrash        shutdownReason = "crash"
	reasonIdleTimeout  shutdownReason = "idle-timeout"
)

// supervisorTimeoutWarningRemainingMs 是超时预警的默认提前量。
const supervisorTimeoutWarningRemainingMs = 5 * 60 * 1000.0

// shutdownGraceMs 是关闭阶梯里每一级的等待时间。
const shutdownGraceMs = 3000.0

// =============================================================================
// 关闭控制器
// =============================================================================
//
// 所有「这个 worker 要走了」的触发（显式 kill、超时、spawn 后崩溃、信号、
// 子进程退出）都汇到这一个漏斗里。它独占：
//
//   - shutdownReason 标志（幂等，先到先得）
//   - SIGTERM → 宽限 → SIGKILL 阶梯
//   - 收尾那条 `killed` 事件的追加
//   - terminalEmitted 标志（适配器已经写过 done / error）
//   - finalizeOnExit —— 子进程退出而适配器没给终态时合成一条兜底终态
//
// 合成兜底这件事是必须的：不合成的话 `wait --kind done` 会永久挂住。

type shutdownController struct {
	channelName   string
	workerName    string
	project       string
	log           io.Writer
	getChild      func() *supervisedChild
	graceMs       time.Duration
	timeoutMs     float64
	idleTimeoutMs float64

	mu              sync.Mutex
	reason          shutdownReason
	requestSignal   string
	terminalEmitted bool
	killedOnce      sync.Once
	killedDone      chan struct{}
	killedStarted   bool
}

// supervisedChild 是被 supervisor 看管的 worker 进程。
//
// 这里刻意不持有 `*exec.Cmd`：Go 的 `cmd.Stdin` 是 io.Reader（给子进程喂数据
// 的方向），而我们要的是**写**方向，那是 `cmd.StdinPipe()` 返回的
// io.WriteCloser。把两者混起来会让人以为 `cmd.Stdin` 可以写。
type supervisedChild struct {
	stdin io.WriteCloser
	proc  *os.Process
}

func (c *supervisedChild) alive() bool {
	return c.proc != nil && c.proc.Signal(syscall.Signal(0)) == nil
}

func (c *supervisedChild) write(s string) error {
	if c.stdin == nil {
		return fmt.Errorf("worker stdin closed")
	}
	_, err := io.WriteString(c.stdin, s)
	return err
}

func (c *supervisedChild) closeStdin() {
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
}

func (c *supervisedChild) terminate() {
	if c.proc != nil {
		channel.TerminateProcess(c.proc.Pid)
	}
}

func (c *supervisedChild) kill() {
	if c.proc != nil {
		channel.KillProcess(c.proc.Pid)
	}
}

func newShutdownController(channelName, workerName, project string, log io.Writer,
	getChild func() *supervisedChild, timeoutMs, idleTimeoutMs float64) *shutdownController {
	return &shutdownController{
		channelName:   channelName,
		workerName:    workerName,
		project:       project,
		log:           log,
		getChild:      getChild,
		graceMs:       time.Duration(shutdownGraceMs) * time.Millisecond,
		timeoutMs:     timeoutMs,
		idleTimeoutMs: idleTimeoutMs,
		killedDone:    make(chan struct{}),
	}
}

// claim 同步地标记关闭意图，但不启动 kill 阶梯、也不追加 killed。
//
// 用在「别的代码必须在调用方走到任何 await 之前就看到 isShuttingDown=true」
// 的地方——比如 spawn 后的错误处理，它要先 await 一次 appendEvent，又不希望
// 主流程继续去写 `spawned`。
func (s *shutdownController) claim(reason shutdownReason) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reason != "" {
		return false
	}
	s.reason = reason
	return true
}

func (s *shutdownController) isShuttingDown() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reason != ""
}

func (s *shutdownController) reasonOrEmpty() shutdownReason {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reason
}

// request 幂等地跑一次 kill 阶梯 + killed 追加。
func (s *shutdownController) request(sig string, reason shutdownReason) {
	s.mu.Lock()
	if s.reason == "" {
		s.reason = reason
	}
	if s.requestSignal == "" {
		s.requestSignal = sig
	}
	curReason, curSig := s.reason, s.requestSignal
	started := s.killedStarted
	s.killedStarted = true
	s.mu.Unlock()

	if started {
		<-s.killedDone
		return
	}
	fmt.Fprintf(s.log, "[supervisor] shutting down worker (reason=%s, signal=%s)\n", curReason, curSig)
	// 阶梯必须在后台跑：它会睡两个 grace 周期，而 request 的调用方（信号
	// 处理器、`finalizeOnExit`）常常需要立刻返回。
	go func() {
		defer close(s.killedDone)
		child := s.getChild()
		if child != nil {
			child.closeStdin()
			time.Sleep(s.graceMs)
			if child.alive() {
				fmt.Fprintf(s.log, "[supervisor] grace expired, SIGTERM worker\n")
				child.terminate()
				time.Sleep(s.graceMs)
				if child.alive() {
					fmt.Fprintf(s.log, "[supervisor] still alive, SIGKILL worker\n")
					child.kill()
				}
			}
		}
		s.writeKilled(curReason, curSig)
	}()
}

func (s *shutdownController) writeKilled(reason shutdownReason, sig string) {
	ref, err := channel.ResolveExistingRef(s.channelName, channel.ResolveOptions{Cwd: s.project})
	p := channel.NewPartial(channel.KindKilled, "supervisor:"+s.workerName)
	p["reason"] = string(reason)
	p["signal"] = sig
	if reason == reasonTimeout && s.timeoutMs > 0 {
		p["timeout_ms"] = s.timeoutMs
	}
	if reason == reasonIdleTimeout && s.idleTimeoutMs > 0 {
		p["idle_timeout_ms"] = s.idleTimeoutMs
	}
	if err != nil {
		// 解析失败也要写——用一个按 project 直接算出的 ref，而不是放弃。
		dir, derr := channel.ChannelDir(s.channelName, s.project)
		if derr != nil {
			fmt.Fprintf(s.log, "[supervisor] killed append failed: %v\n", err)
			return
		}
		ref = channel.Ref{Name: s.channelName, Project: s.project, Dir: dir}
	}
	if _, err := channel.AppendEvent(ref, p); err != nil {
		fmt.Fprintf(s.log, "[supervisor] killed append failed: %v\n", err)
	}
}

func (s *shutdownController) markTerminalEmitted() {
	s.mu.Lock()
	s.terminalEmitted = true
	s.mu.Unlock()
}

func (s *shutdownController) hasTerminalEvent() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.terminalEmitted
}

// finalizeOnExit 由子进程退出事件调用。
//
// 只在**冷退出**（没有显式请求过关闭）时合成兜底终态：已经请求过关闭的话
// `killed` 本身就是终态信号，再合成一条 error 只是重复。
//
// 标志是同步抢占的，这样两个并发调用（或 applyParseResult 与退出事件竞争）
// 不会都通过闸门写出两条合成事件。`by` 用 worker 名而不是
// `supervisor:<name>`，好让 `wait --from <worker> --kind done` 对合成事件与
// 适配器发出的事件一视同仁。
func (s *shutdownController) finalizeOnExit(code int, sig string) {
	s.mu.Lock()
	if s.terminalEmitted || s.reason != "" {
		s.mu.Unlock()
		return
	}
	s.terminalEmitted = true
	s.mu.Unlock()

	ref, err := channel.ResolveExistingRef(s.channelName, channel.ResolveOptions{Cwd: s.project})
	if err != nil {
		return
	}
	if code == 0 {
		p := channel.NewPartial(channel.KindDone, s.workerName)
		p["synthesized"] = true
		p["exit_code"] = code
		if _, err := channel.AppendEvent(ref, p); err != nil {
			fmt.Fprintf(s.log, "[supervisor] synthesized done append failed: %v\n", err)
		}
		return
	}
	p := channel.NewPartial(channel.KindError, s.workerName)
	p["message"] = fmt.Sprintf("worker exited without terminal event (code=%d, signal=%s)", code, orNull(sig))
	p["synthesized"] = true
	p["exit_code"] = code
	p["exit_signal"] = sig
	if _, err := channel.AppendEvent(ref, p); err != nil {
		fmt.Fprintf(s.log, "[supervisor] synthesized error append failed: %v\n", err)
	}
}

// awaitFinalize 等到 killed 追加完成。
func (s *shutdownController) awaitFinalize() {
	s.mu.Lock()
	started := s.killedStarted
	s.mu.Unlock()
	if !started {
		return
	}
	<-s.killedDone
}

func orNull(s string) string {
	if s == "" {
		return "null"
	}
	return s
}

// =============================================================================
// 轮次跟踪
// =============================================================================

// activeTurn 是一个进行中的轮次。
type activeTurn struct {
	InputSeq channel.Seq
	TurnID   string
}

// turnTracker 是 supervisor 进程内的轮次栈。
//
// 持久真相是 events.jsonl；这个对象只负责记住「输入消息的 seq」，好让收件箱
// watcher 与 stdout pump 能配对地发出 `turn_started` / `turn_finished`。
type turnTracker struct {
	mu          sync.Mutex
	turns       []activeTurn
	onIdleExit  func()
	onIdleEnter func()
}

func newTurnTracker(onIdleExit, onIdleEnter func()) *turnTracker {
	return &turnTracker{onIdleExit: onIdleExit, onIdleEnter: onIdleEnter}
}

func (t *turnTracker) begin(inputSeq channel.Seq) activeTurn {
	t.mu.Lock()
	wasIdle := len(t.turns) == 0
	turn := activeTurn{InputSeq: inputSeq, TurnID: fmt.Sprintf("msg:%s", formatSeq(inputSeq))}
	t.turns = append(t.turns, turn)
	t.mu.Unlock()
	if wasIdle && t.onIdleExit != nil {
		t.onIdleExit()
	}
	return turn
}

func (t *turnTracker) finish() (activeTurn, bool) {
	t.mu.Lock()
	if len(t.turns) == 0 {
		t.mu.Unlock()
		return activeTurn{}, false
	}
	turn := t.turns[len(t.turns)-1]
	t.turns = t.turns[:len(t.turns)-1]
	empty := len(t.turns) == 0
	t.mu.Unlock()
	if empty && t.onIdleEnter != nil {
		t.onIdleEnter()
	}
	return turn, true
}

// abortCurrent 弹掉当前轮次（被打断时用）。
func (t *turnTracker) abortCurrent() (activeTurn, bool) {
	return t.finish()
}

func (t *turnTracker) current() (activeTurn, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.turns) == 0 {
		return activeTurn{}, false
	}
	return t.turns[len(t.turns)-1], true
}

// =============================================================================
// stdout 泵
// =============================================================================

// stdoutDrain 协调「尽早开始捕获 stdout」与「持久的 spawned 事件」。
//
// 启动失败会丢掉已捕获的行（那时还没有 spawned 事件）；正常关闭可能停止等待
// 继承来的管道持有者，但必须把「要不要处理」的决定交给正在飞行中的 spawned
// 追加，这样 stdout 事件永远不可能超车到它前面。
type stdoutDrain struct {
	mu        sync.Mutex
	decided   bool
	process   bool
	done      chan struct{}
	abort     chan struct{}
	abortOnce sync.Once
}

func newStdoutDrain() *stdoutDrain {
	return &stdoutDrain{done: make(chan struct{}), abort: make(chan struct{})}
}

func (d *stdoutDrain) resolve(v bool) {
	d.mu.Lock()
	if d.decided {
		d.mu.Unlock()
		return
	}
	d.decided = true
	d.process = v
	d.mu.Unlock()
	close(d.done)
}

func (d *stdoutDrain) allowProcessing() { d.resolve(true) }

func (d *stdoutDrain) discard() {
	d.resolve(false)
	d.abortOnce.Do(func() { close(d.abort) })
}

func (d *stdoutDrain) abortReading() {
	d.abortOnce.Do(func() { close(d.abort) })
}

// wait 返回「要不要处理这些行」，在决定做出前阻塞。
func (d *stdoutDrain) wait() bool {
	<-d.done
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.process
}

// startStdoutPump 起一个按行读 stream 的后台泵，把非空行**串行**交给 onLine。
//
// 串行是刻意的：适配器是纯函数，但 applyParseResult 要往 events.jsonl 追加，
// 而追加的顺序就是 seq 的顺序。并行处理会让同一个 worker 的两条事件以任意
// 顺序落盘。
//
// 它必须**立刻返回**：调用方紧接着就要 `cmd.Start()`，而这里如果阻塞在管道
// 读取上，worker 永远不会被启动——这是本项目最初实现时真实踩到的一次死锁。
func startStdoutPump(stream io.Reader, onLine func(string), onError func(error), abort <-chan struct{}) {
	reader := bufio.NewReaderSize(stream, 64*1024)
	go func() {
		for {
			line, err := reader.ReadString('\n')
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				func() {
					defer func() {
						if r := recover(); r != nil && onError != nil {
							onError(fmt.Errorf("%v", r))
						}
					}()
					onLine(trimmed)
				}()
			}
			if err != nil {
				return
			}
			select {
			case <-abort:
				return
			default:
			}
		}
	}()
}

// applyParseResult 把适配器的解析结果翻译成 channel 事件 + 适配器侧的副作用
// （session-id 持久化、往 stdin 回写）。同时告诉关闭控制器「适配器已经出过
// done / error」，这样兜底合成器不会重复。
func applyParseResult(channelName, workerName, project string, result ParseResult,
	child *supervisedChild, shutdown *shutdownController, tracker *turnTracker, log io.Writer) {
	ref, err := channel.ResolveExistingRef(channelName, channel.ResolveOptions{Cwd: project})
	if err != nil {
		return
	}
	for _, ev := range result.Events {
		// 在 await 之前**同步**抢占终态槽位，好让竞争的
		// `child exit → finalizeOnExit` 不会看到 terminalEmitted=false 而在
		// 我们写真正的终态事件写到一半时又合成一条兜底。
		if ev.Kind == channel.KindDone || ev.Kind == channel.KindError {
			shutdown.markTerminalEmitted()
		}
		p := channel.NewPartial(ev.Kind, workerName)
		for k, v := range ev.Payload {
			p[k] = v
		}
		if _, err := channel.AppendEvent(ref, p); err != nil {
			fmt.Fprintf(log, "[supervisor] event append failed: %v\n", err)
		}
		if ev.Kind == channel.KindDone || ev.Kind == channel.KindError {
			if turn, ok := tracker.finish(); ok {
				outcome := "done"
				if ev.Kind == channel.KindError {
					outcome = "error"
				}
				p := channel.NewPartial(channel.KindTurnFinished, workerName)
				p["worker"] = workerName
				p["inputSeq"] = turn.InputSeq
				p["turnId"] = turn.TurnID
				p["outcome"] = outcome
				if _, err := channel.AppendEvent(ref, p); err != nil {
					fmt.Fprintf(log, "[supervisor] turn_finished append failed: %v\n", err)
				}
			}
		}
	}
	if result.Side == nil {
		return
	}
	side := result.Side
	if side.PersistSessionID != "" {
		if p, err := channel.WorkerFile(channelName, workerName, "session-id", project); err == nil {
			_ = os.WriteFile(p, []byte(side.PersistSessionID), 0o600)
		}
	}
	if side.PersistThreadID != "" {
		if p, err := channel.WorkerFile(channelName, workerName, "thread-id", project); err == nil {
			_ = os.WriteFile(p, []byte(side.PersistThreadID), 0o600)
		}
	}
	for _, r := range side.Reply {
		if err := child.write(r); err != nil {
			// worker stdin 已关，supervisor 马上就要退出了。
			break
		}
	}
}

// =============================================================================
// 收件箱 watcher
// =============================================================================

// inboxCursorPath 返回收件箱游标文件路径。
func inboxCursorPath(channelName, workerName, project string) string {
	p, err := channel.WorkerFile(channelName, workerName, "inbox-cursor", project)
	if err != nil {
		return ""
	}
	return p
}

// readInboxCursor 读出持久游标。
//
// 首次 spawn → 0（读完整积压）；kill 后重启 → 上次转发到的 seq（不重放）。
func readInboxCursor(channelName, workerName, project string) channel.Seq {
	p := inboxCursorPath(channelName, workerName, project)
	if p == "" {
		return 0
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	var n float64
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &n); err != nil {
		return 0
	}
	if n > 0 {
		return n
	}
	return 0
}

func writeInboxCursor(channelName, workerName, project string, seq channel.Seq) {
	p := inboxCursorPath(channelName, workerName, project)
	if p == "" {
		return
	}
	// 游标是尽力而为的：写失败最坏的结果是重放一条消息。
	_ = os.WriteFile(p, []byte(formatSeq(seq)), 0o600)
}

// runInboxWatcher 尾随 events.jsonl 上发给本 worker 的消息与打断请求，把被
// 接受的输入转发进 worker 的 stdin。
func runInboxWatcher(args supervisorRuntime, adapter WorkerAdapter, ctx any,
	child *supervisedChild, stop <-chan struct{}, policy channel.InboxPolicy, tracker *turnTracker) {
	cursor := readInboxCursor(args.channelName, args.workerName, args.project)
	ref := args.ref
	filter := channel.EventFilter{
		Self:                 args.workerName, // 忽略我们自己发出的事件
		Kind:                 []channel.EventKind{channel.KindMessage, channel.KindInterruptRequested},
		IncludeNonMeaningful: true,
	}
	opts := channel.WatchOptions{SinceSeq: &cursor}
	if cursor == 0 {
		opts.FromStart = true
		opts.SinceSeq = nil
	}

	_ = channel.WatchEvents(ref, filter, opts, func(ev channel.Event) bool {
		select {
		case <-stop:
			return false
		default:
		}
		if ev.Kind() == channel.KindMessage {
			if !channel.MatchesInboxPolicy(ev, args.workerName, policy) {
				return true
			}
		} else if ev.Str("worker") != args.workerName {
			return true
		}

		text := strings.TrimSpace(ev.Str("text"))
		interruptText := strings.TrimSpace(ev.Str("message"))
		isInterrupt := ev.Kind() == channel.KindInterruptRequested
		if text == "" && (!isInterrupt || interruptText == "") {
			return true
		}

		// 阻塞到适配器说它能收输入为止（codex 要等 thread/start 给出
		// threadId）。到被中止都没就绪就丢弃这条消息。
		if !adapter.IsReady(ctx) {
			deadline := time.Now().Add(60 * time.Second)
			for !adapter.IsReady(ctx) && time.Now().Before(deadline) {
				select {
				case <-stop:
					return false
				case <-time.After(25 * time.Millisecond):
				}
			}
			if !adapter.IsReady(ctx) {
				// 始终没就绪：仍然推进游标，免得下次启动再试这一条。
				cursor = ev.SeqOr0()
				writeInboxCursor(args.channelName, args.workerName, args.project, cursor)
				return true
			}
		}

		if !isInterrupt {
			// 等当前轮次跑完再投递下一条输入。
			for {
				if _, ok := tracker.current(); !ok {
					break
				}
				select {
				case <-stop:
					return false
				case <-time.After(25 * time.Millisecond):
				}
			}
		}

		if isInterrupt {
			if aborted, ok := tracker.abortCurrent(); ok {
				appendTurnFinished(args, tracker, aborted, "aborted")
			}
			p := channel.NewPartial(channel.KindInterrupted, args.workerName)
			p["worker"] = args.workerName
			p["reason"] = string(channel.InterruptReasonUser)
			p["method"] = string(channel.InterruptMethodStdin)
			if aborted, _ := tracker.current(); aborted.TurnID != "" {
				p["turnId"] = aborted.TurnID
			}
			p["outcome"] = string(channel.InterruptOutcomeNoActiveTurn)
			appendPartial(args, p)
		}

		turn := tracker.begin(ev.SeqOr0())
		appendPartial(args, channel.Partial{
			"kind": string(channel.KindTurnStarted), "by": args.workerName,
			"worker": args.workerName, "inputSeq": ev.SeqOr0(), "turnId": turn.TurnID,
		})

		var payload string
		if isInterrupt {
			payload = adapter.EncodeInterruptMessage(interruptText, ctx)
		} else {
			payload = adapter.EncodeUserMessage(text, ctx)
		}
		if err := child.write(payload); err != nil {
			if finished, ok := tracker.finish(); ok {
				appendTurnFinished(args, tracker, finished, "aborted")
			}
			return false
		}
		cursor = ev.SeqOr0()
		writeInboxCursor(args.channelName, args.workerName, args.project, cursor)
		return true
	})
}

func appendPartial(args supervisorRuntime, p channel.Partial) {
	if _, err := channel.AppendEvent(args.ref, p); err != nil {
		fmt.Fprintf(args.log, "[supervisor] inbox append failed: %v\n", err)
	}
}

func appendTurnFinished(args supervisorRuntime, _ *turnTracker, turn activeTurn, outcome string) {
	appendPartial(args, channel.Partial{
		"kind": string(channel.KindTurnFinished), "by": args.workerName,
		"worker": args.workerName, "inputSeq": turn.InputSeq,
		"turnId": turn.TurnID, "outcome": outcome,
	})
}

// =============================================================================
// 空闲 / 超时定时器
// =============================================================================

// idleTimerHandle 是空闲定时器的控制柄。
type idleTimerHandle struct {
	reset  func()
	pause  func()
	cancel func()
}

// scheduleIdleTimer 起一个自我重置的空闲定时器。
//
// idleTimeoutMs <= 0 时短路成一个空操作句柄（关掉空闲清理）。
func scheduleIdleTimer(idleTimeoutMs float64, shutdown *shutdownController,
	isChildExited func() bool, log io.Writer) idleTimerHandle {
	noop := idleTimerHandle{
		reset:  func() {},
		pause:  func() {},
		cancel: func() {},
	}
	if idleTimeoutMs <= 0 {
		return noop
	}
	var mu sync.Mutex
	var timer *time.Timer
	cancelled := false

	clear := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
		}
	}
	fire := func() {
		mu.Lock()
		timer = nil
		if cancelled || shutdown.isShuttingDown() || isChildExited() {
			mu.Unlock()
			return
		}
		mu.Unlock()
		fmt.Fprintf(log, "[supervisor] idle timeout %sms reached, requesting shutdown\n", formatFloat(idleTimeoutMs))
		shutdown.request("SIGTERM", reasonIdleTimeout)
	}
	start := func() {
		mu.Lock()
		defer mu.Unlock()
		if cancelled {
			return
		}
		clear()
		timer = time.AfterFunc(time.Duration(idleTimeoutMs)*time.Millisecond, fire)
	}
	// worker 刚 spawn，当前是空闲的。
	start()
	return idleTimerHandle{
		reset:  start,
		pause:  func() { mu.Lock(); clear(); mu.Unlock() },
		cancel: func() { mu.Lock(); cancelled = true; clear(); mu.Unlock() },
	}
}

// scheduleTimeoutWarning 在 `timeoutMs - warnBeforeMs` 处安排一次
// `supervisor_warning` 追加。
//
// 这条事件纯粹是可观测性——它**不**替代最终的 killed / done / error，也不在
// meaningful 集合里，所以普通的 `wait` 不会被它唤醒，除非显式给了
// `--kind supervisor_warning`。
func scheduleTimeoutWarning(args supervisorRuntime, timeoutMs, warnBeforeMs float64,
	shutdown *shutdownController, isChildExited func() bool) {
	if timeoutMs <= 0 {
		return
	}
	if warnBeforeMs <= 0 {
		return
	}
	remaining := math.Min(timeoutMs, warnBeforeMs)
	delay := math.Max(0, timeoutMs-remaining)
	time.AfterFunc(time.Duration(delay)*time.Millisecond, func() {
		if shutdown.isShuttingDown() || shutdown.hasTerminalEvent() || isChildExited() {
			return
		}
		p := channel.NewPartial(channel.KindSupervisorWarning, "supervisor:"+args.workerName)
		p["worker"] = args.workerName
		p["reason"] = "approaching_timeout"
		p["timeout_ms"] = timeoutMs
		p["remaining_ms"] = remaining
		if _, err := channel.AppendEvent(args.ref, p); err != nil {
			fmt.Fprintf(args.log, "[supervisor] warning append failed: %v\n", err)
		}
	})
}

// =============================================================================
// 入口
// =============================================================================

// supervisorRuntime 是 supervisor 运行时的公共参数。
type supervisorRuntime struct {
	channelName string
	workerName  string
	project     string
	ref         channel.Ref
	log         io.Writer
}

// channelSupervisor 实现 `specrune channel __supervisor`。
//
// 这是一个隐藏子命令：`channel spawn` fork 出这个进程来管理单个 worker。
func (a *App) channelSupervisor(args []string) error {
	if len(args) < 3 {
		return usagef("channel __supervisor <channel> <worker> <config>")
	}
	channelName, workerName, configPath := args[0], args[1], args[2]
	project := os.Getenv(channel.EnvChannelProject)

	config, err := readSupervisorConfig(configPath)
	if err != nil {
		return err
	}

	// 自 pid 文件让 `specrune channel kill` 能找到我们。
	if pidPath, err := channel.WorkerFile(channelName, workerName, "pid", project); err == nil {
		_ = os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o600)
	}

	adapter, err := getAdapter(config.Provider)
	if err != nil {
		return err
	}
	adapterCtx := adapter.CreateCtx()

	// 过大的系统提示词要落盘再交给适配器一个文件路径。把大提示词内联在
	// worker 的命令行上会让 spawn 失败：Windows 的 CreateProcess 把整条
	// 命令行卡在 32,767 字符（报 ENAMETOOLONG），而用户看到的是一句没有
	// 上下文的失败。
	//
	// 在预算之内的提示词仍然走 argv 开关，好让 Claude Code v2.0.34 之前
	// （没有 --append-system-prompt-file）的安装照旧工作。
	var systemPromptFile string
	if shouldUseSystemPromptFile(config.SystemPrompt) {
		if p, err := channel.WorkerFile(channelName, workerName, "system-prompt.md", project); err == nil {
			if err := os.WriteFile(p, []byte(config.SystemPrompt), 0o600); err == nil {
				systemPromptFile = p
			}
		}
	}
	view := SupervisorView{
		Resume:           config.Resume,
		Model:            config.Model,
		SystemPrompt:     config.SystemPrompt,
		SystemPromptFile: systemPromptFile,
		Cwd:              config.Cwd,
		Sandbox:          config.Sandbox,
	}
	argList := adapter.BuildArgs(view)

	env := append(os.Environ(), "TRELLIS_HOOKS=0",
		"TRELLIS_CHANNEL="+channelName, "TRELLIS_CHANNEL_AS="+workerName)
	for k, v := range config.Env {
		env = append(env, k+"="+v)
	}

	logPath, err := channel.WorkerFile(channelName, workerName, "log", project)
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	command, prefixArgs := resolveProviderPath(adapter.Provider(), config.Cwd)
	fullArgs := append(append([]string{}, prefixArgs...), argList...)
	fmt.Fprintf(logFile, "[supervisor] starting %s (resolved: %s) %s\n",
		adapter.Provider(), strings.Join(append([]string{command}, prefixArgs...), " "), strings.Join(argList, " "))

	cmd := exec.Command(command, fullArgs...)
	cmd.Dir = config.Cwd
	cmd.Env = env
	applyWorkerSpawnAttrs(cmd) // 无控制台宿主链派生 worker 不闪黑框，见 workerspawn_windows.go
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return err
	}

	// 关闭控制器要在 attach 监听器**之前**声明：spawn 失败（ENOENT / EACCES）
	// 时我们要能立刻把错误写进日志，而不是等某个 await 之后。
	var childMu sync.Mutex
	var childProc *os.Process
	exited := false
	getChild := func() *supervisedChild {
		childMu.Lock()
		defer childMu.Unlock()
		if exited {
			return &supervisedChild{stdin: stdinPipe}
		}
		return &supervisedChild{stdin: stdinPipe, proc: childProc}
	}
	shutdown := newShutdownController(channelName, workerName, project, logFile,
		getChild, config.TimeoutMs, config.IdleTimeoutMs)

	drain := newStdoutDrain()
	var idleRef struct {
		mu    sync.Mutex
		timer idleTimerHandle
	}
	idleRef.timer = idleTimerHandle{reset: func() {}, pause: func() {}, cancel: func() {}}
	tracker := newTurnTracker(
		func() { idleRef.mu.Lock(); idleRef.timer.pause(); idleRef.mu.Unlock() },
		func() { idleRef.mu.Lock(); idleRef.timer.reset(); idleRef.mu.Unlock() },
	)

	// 在任何 await 之前就把 stdout 泵挂上。Go 的 StdoutPipe 在 Wait 之后会
	// 关掉读端，晚挂会静默丢掉一个很快的 worker 的最后输出。行处理仍然被
	// `spawned` 是否已持久化门控着，从而保住事件日志的顺序。
	isChildExited := func() bool {
		childMu.Lock()
		defer childMu.Unlock()
		return exited
	}
	ref, err := channel.ResolveExistingRef(channelName, channel.ResolveOptions{Cwd: project})
	if err != nil {
		fmt.Fprintf(logFile, "[supervisor] resolve failed: %v\n", err)
		// 目录可能还不存在（spawn 刚建好）；用 project 直接算一个 ref。
		dir, derr := channel.ChannelDir(channelName, project)
		if derr != nil {
			return err
		}
		ref = channel.Ref{Name: channelName, Project: project, Dir: dir}
	}
	rt := supervisorRuntime{channelName: channelName, workerName: workerName, project: project, ref: ref, log: logFile}

	// stderr 直接进日志。
	go func() { _, _ = io.Copy(logFile, stderrPipe) }()

	startStdoutPump(stdoutPipe, func(line string) {
		if !drain.wait() {
			return
		}
		fmt.Fprintln(logFile, line)
		result := adapter.ParseLine(line, adapterCtx)
		applyParseResult(channelName, workerName, project, result, getChild(), shutdown, tracker, logFile)
	}, func(err error) {
		fmt.Fprintf(logFile, "[supervisor] stdout line handler failed: %v\n", err)
		p := channel.NewPartial(channel.KindError, "supervisor:"+workerName)
		p["message"] = fmt.Sprintf("stdout pipeline error: %v", err)
		appendPartial(rt, p)
	}, drain.abort)

	// 启动。失败（ENOENT 等）在这里同步返回。
	if err := cmd.Start(); err != nil {
		drain.discard()
		p := channel.NewPartial(channel.KindError, "supervisor:"+workerName)
		p["message"] = fmt.Sprintf("worker spawn failed: %v", err)
		p["provider"] = config.Provider
		appendPartial(rt, p)
		cleanupSupervisorFiles(channelName, workerName, project)
		return fmt.Errorf("failed to launch worker '%s': %w", workerName, err)
	}
	childMu.Lock()
	childProc = cmd.Process
	childMu.Unlock()
	// 真正的 stdin 写端要用 cmd 自己的，而不是 getChild 里重建的那个。
	getChild = func() *supervisedChild {
		childMu.Lock()
		defer childMu.Unlock()
		if exited {
			return &supervisedChild{stdin: stdinPipe}
		}
		return &supervisedChild{stdin: stdinPipe, proc: cmd.Process}
	}
	shutdown.getChild = getChild

	// 信号处理必须在任何 await 之前注册，这样在 spawn-settle / spawned 追加
	// 窗口里到达的 SIGTERM 会流进 shutdown.request，而不是走系统默认行为
	// （那会留下孤儿子进程并跳过 killed 事件）。
	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		for sig := range sigCh {
			name := "SIG" + sig.String()
			switch sig {
			case syscall.SIGINT, syscall.SIGHUP:
				shutdown.request(name, reasonExplicitKill)
			default:
				shutdown.request(name, readExternalShutdownReason(channelName, workerName, project))
			}
		}
	}()

	go func() {
		err := cmd.Wait()
		childMu.Lock()
		exited = true
		childMu.Unlock()
		code := 0
		sig := ""
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
				if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
					sig = ws.Signal().String()
				}
			}
		}
		stdoutDone := make(chan struct{})
		go func() {
			drain.abortReading()
			<-stdoutDone
		}()
		close(stdoutDone)
		// 先排干 stdout（有上限），再合成终态，再清理，最后退出。
		waitTimeout := time.After(time.Duration(shutdownGraceMs) * time.Millisecond)
		select {
		case <-waitTimeout:
			fmt.Fprintf(logFile,
				"[supervisor] stdout did not close within %sms; draining buffered lines and exiting\n",
				formatFloat(shutdownGraceMs))
			drain.abortReading()
		case <-time.After(50 * time.Millisecond):
		}
		shutdown.finalizeOnExit(code, sig)
		shutdown.awaitFinalize()
		cleanupSupervisorFiles(channelName, workerName, project)
		os.Exit(0)
	}()

	if shutdown.isShuttingDown() {
		drain.discard()
		shutdown.awaitFinalize()
		return nil
	}

	if p, err := channel.WorkerFile(channelName, workerName, "worker-pid", project); err == nil {
		_ = os.WriteFile(p, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	}

	p := channel.NewPartial(channel.KindSpawned, orDefault(config.SpawnedBy, "main"))
	p["as"] = workerName
	p["provider"] = config.Provider
	p["pid"] = cmd.Process.Pid
	policy := config.InboxPolicy
	if policy == "" {
		policy = string(channel.DefaultInboxPolicy)
	}
	p["inboxPolicy"] = policy
	if config.Agent != "" {
		p["agent"] = config.Agent
	}
	if len(config.ContextFiles) > 0 {
		p["files"] = config.ContextFiles
	}
	if len(config.ContextManifests) > 0 {
		p["manifests"] = config.ContextManifests
	}
	if _, err := channel.AppendEvent(ref, p); err != nil {
		drain.discard()
		return err
	}

	// OOM-guard 空闲定时器只在 spawned 持久化之后才起。它通过 TurnTracker
	// 的钩子在轮中暂停、在轮次结束 / 被打断时重置——与驱动持久 `idleSince`
	// 的是同一组状态迁移。
	idleRef.mu.Lock()
	idleRef.timer = scheduleIdleTimer(config.IdleTimeoutMs, shutdown, isChildExited, logFile)
	idleRef.mu.Unlock()
	drain.allowProcessing()

	// ── 超时看门狗（防僵尸）──
	if config.TimeoutMs > 0 {
		time.AfterFunc(time.Duration(config.TimeoutMs)*time.Millisecond, func() {
			fmt.Fprintf(logFile, "[supervisor] timeout %sms reached, killing worker\n", formatFloat(config.TimeoutMs))
			// shutdown.request 会发出唯一那条 killed{reason:"timeout"}，
			// 这里不需要再单独发一条。
			shutdown.request("SIGTERM", reasonTimeout)
		})
		// `warnBeforeMs` 三态：没给（0，回落到默认 5m）、显式给了 `0ms`
		// （编码成负数，关掉预警）、给了正值。
		//
		// 默认提前量与 `channel run` 的默认 5m 超时相等，于是那条预警会在
		// t=0 就发出去。这是上游的真实行为（延迟取 max(0, timeout-lead)），
		// 保留它——它只是可观测性噪音，而偏离上游会让两边的日志对不上。
		warnBefore := config.WarnBeforeMs
		if warnBefore == 0 {
			warnBefore = supervisorTimeoutWarningRemainingMs
		}
		scheduleTimeoutWarning(rt, config.TimeoutMs, warnBefore, shutdown, isChildExited)
	}

	// ── 收件箱 watcher ──
	// 在 adapter.Handshake() **之前**启动，这样握手窗口里到达的消息不会丢。
	// 适配器自己的 IsReady() 在 watcher 内部被检查，codex 会阻塞在那里直到
	// thread/start 落地。
	stop := make(chan struct{})
	go runInboxWatcher(rt, adapter, adapterCtx, getChild(), stop,
		channel.InboxPolicy(policy), tracker)

	if hs, ok := adapter.(AdapterHandshaker); ok {
		if err := hs.Handshake(AdapterHandshakeArgs{Stdin: stdinPipe, Ctx: adapterCtx, View: view}); err != nil {
			fmt.Fprintf(logFile, "[supervisor] adapter handshake failed: %v\n", err)
			// 先写一条带握手细节的 error，再请求关闭——否则 channel 上只会看到
			// 一条 killed{reason:"crash"}，看不出到底哪里错了。
			p := channel.NewPartial(channel.KindError, "supervisor:"+workerName)
			p["message"] = fmt.Sprintf("handshake failed: %v", err)
			p["provider"] = config.Provider
			p["detail"] = map[string]any{"source": "handshake"}
			appendPartial(rt, p)
			shutdown.request("SIGTERM", reasonCrash)
		}
	}

	// 阻塞到子进程退出（上面的 goroutine 会 os.Exit）。
	select {}
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func readSupervisorConfig(p string) (supervisorConfig, error) {
	var cfg supervisorConfig
	data, err := os.ReadFile(p)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("supervisor config %s: %w", p, err)
	}
	return cfg, nil
}

// writeSupervisorConfig 在 fork supervisor 之前写一份新配置。
func writeSupervisorConfig(channelName, workerName string, config supervisorConfig, project string) (string, error) {
	p, err := channel.WorkerFile(channelName, workerName, "config", project)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// cleanupSupervisorFiles 删掉临时运行文件。
//
// 保留 `log`（取证）、`session-id` / `thread-id`（将来 resume）以及
// `inbox-cursor`（这样同名的 respawn 不会重放消息）。`system-prompt.md` 带上
// 的可能是很大的注入上下文，一律删掉——被 SIGKILL 的 supervisor 在 Windows
// 上没法跑自己的清理，所以这里无条件删，好让上一次过大的运行不留东西。
func cleanupSupervisorFiles(channelName, workerName, project string) {
	for _, suffix := range []string{
		"pid", "worker-pid", "config", "system-prompt.md", "spawnlock",
		"shutdown-reason", "reservation",
	} {
		if p, err := channel.WorkerFile(channelName, workerName, suffix, project); err == nil {
			_ = os.Remove(p)
		}
	}
}

// readExternalShutdownReason 读一次性的 shutdown-reason 旁车文件。
//
// 这个旁车是 OOM guard 在发信号之前写的——没有它，一次「空闲超时」在日志里
// 会退化成 explicit-kill，看日志的人永远搞不清这个 worker 是被人杀的还是
// 自己退的。
func readExternalShutdownReason(channelName, workerName, project string) shutdownReason {
	p, err := channel.WorkerFile(channelName, workerName, "shutdown-reason", project)
	if err != nil {
		return reasonExplicitKill
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return reasonExplicitKill
	}
	_ = os.Remove(p)
	if strings.TrimSpace(string(data)) == "idle-timeout" {
		return reasonIdleTimeout
	}
	return reasonExplicitKill
}

// =============================================================================
// provider 可执行文件路径解析
// =============================================================================

// resolveProviderPath 在 Windows 上解析 npm `.cmd` 垫片背后的真实目标。
//
// npm 在 Windows 上放的 `codex.cmd` 不是可执行程序，而是一个批处理垫片。直接
// 用它做 spawn 的目标在 detached 场景下会拿不到正确的 pid（我们拿到的是
// cmd.exe 的），而 supervisor 的整套 kill 阶梯都依赖那个 pid。所以这里把垫片
// 拆开，直接指向它背后真正的 .exe 或 .js。
func resolveProviderPath(provider, cwd string) (command string, prefixArgs []string) {
	if runtime.GOOS != "windows" {
		return provider, nil
	}
	cmdName := provider + ".cmd"
	dirs := []string{}
	if cwd != "" {
		dirs = append(dirs, filepath.Join(cwd, "node_modules", ".bin"))
	}
	dirs = append(dirs, filepath.SplitList(os.Getenv("PATH"))...)
	exeRe := regexp.MustCompile(`(?i)"%dp0%\\\\([^"]+?\.exe)"`)
	jsRe := regexp.MustCompile(`(?i)"%dp0%\\\\([^"]+?\.(?:js|cjs|mjs))"`)
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		cmdFile := filepath.Join(dir, cmdName)
		data, err := os.ReadFile(cmdFile)
		if err != nil {
			continue
		}
		content := string(data)
		if m := exeRe.FindStringSubmatch(content); m != nil {
			exePath := filepath.Join(dir, m[1])
			if strings.ToLower(filepath.Base(exePath)) != "node.exe" {
				if _, err := os.Stat(exePath); err == nil {
					return exePath, nil
				}
			}
		}
		if m := jsRe.FindStringSubmatch(content); m != nil {
			jsPath := filepath.Join(dir, m[1])
			if _, err := os.Stat(jsPath); err == nil {
				return "node", []string{jsPath}
			}
		}
	}
	return provider, nil
}
