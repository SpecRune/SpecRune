package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"specrune/internal/channel"
	"specrune/internal/jscompat"
	"specrune/internal/trellis"
)

// =============================================================================
// channel worker OOM guard
// =============================================================================
//
// 从「CLI 参数 / 环境变量 / 项目 config.yaml / 内建默认值」这个优先级解出
// 空闲清理 TTL 与存活 worker 预算，然后在 spawn 时扫描项目桶内的存活 worker
// 注册表，同时执行这两条约束。
//
// 边界：本模块属于 CLI 运行时层。core 只负责 worker 的 activity / idleSince
// 投影，supervisor 只负责起进程与信号。guard 消费那份持久状态，并**只通过
// pid 文件**发 OS 信号。

const (
	// defaultIdleTTL 是内建的空闲清理 TTL（5 分钟）。
	defaultIdleTTL = 5 * time.Minute
	// defaultMaxLiveWorkers 是每个 project/scope 内建的存活 worker 预算。
	defaultMaxLiveWorkers = 6

	envIdleTimeout    = "TRELLIS_CHANNEL_WORKER_IDLE_TIMEOUT"
	envMaxLiveWorkers = "TRELLIS_CHANNEL_MAX_LIVE_WORKERS"
)

// WorkerGuardConfig 是解出来的 guard 策略。
type WorkerGuardConfig struct {
	// IdleTimeoutMs 是空闲清理 TTL。0 表示关掉新 spawn 的空闲清理。
	IdleTimeoutMs float64
	// MaxLiveWorkers 是存活预算。0 表示关掉 spawn 时的预算检查。
	MaxLiveWorkers int
}

// resolveGuardOptions 是解策略的输入。
type resolveGuardOptions struct {
	FlagIdleTimeoutMs *float64
	FlagMaxLive       *int
	Cwd               string
}

// resolveWorkerGuardConfig 按优先级解出有效策略。
func resolveWorkerGuardConfig(opts resolveGuardOptions) (WorkerGuardConfig, error) {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	fromConfig, err := loadWorkerGuardConfig(cwd)
	if err != nil {
		return WorkerGuardConfig{}, err
	}

	defaultIdle := float64(defaultIdleTTL / time.Millisecond)
	defaultMax := defaultMaxLiveWorkers
	envIdle, err := parseEnvDuration(envIdleTimeout)
	if err != nil {
		return WorkerGuardConfig{}, err
	}
	envMax, err := parseEnvInt(envMaxLiveWorkers)
	if err != nil {
		return WorkerGuardConfig{}, err
	}
	idle, err := pickNonNegativeMs(opts.FlagIdleTimeoutMs, envIdle, fromConfig.idleTimeoutMs, &defaultIdle)
	if err != nil {
		return WorkerGuardConfig{}, err
	}
	maxLive, err := pickNonNegativeInt(opts.FlagMaxLive, envMax, fromConfig.maxLiveWorkers, &defaultMax)
	if err != nil {
		return WorkerGuardConfig{}, err
	}
	return WorkerGuardConfig{IdleTimeoutMs: idle, MaxLiveWorkers: maxLive}, nil
}

func pickNonNegativeMs(candidates ...*float64) (float64, error) {
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if *c < 0 || *c != *c { // NaN
			return 0, fmt.Errorf("Idle timeout must be a non-negative duration (got %s)", formatFloat(*c))
		}
		return *c, nil
	}
	return float64(defaultIdleTTL / time.Millisecond), nil
}

func pickNonNegativeInt(candidates ...*int) (int, error) {
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if *c < 0 {
			return 0, fmt.Errorf("Max live workers must be a non-negative integer (got %d)", *c)
		}
		return *c, nil
	}
	return defaultMaxLiveWorkers, nil
}

func parseEnvDuration(name string) (*float64, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return nil, nil
	}
	d, ok, err := parseDuration(raw)
	if err != nil {
		// 环境变量写错是配置错误，不是「忽略即可」——静默回落到默认值会让
		// 用户以为自己收紧了 TTL 而实际没有。
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if !ok {
		return nil, nil
	}
	v := float64(d / time.Millisecond)
	return &v, nil
}

func parseEnvInt(name string) (*int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return nil, fmt.Errorf("%s must be a non-negative integer (got '%s')", name, raw)
	}
	return &n, nil
}

// projectGuardConfig 是 config.yaml 里 channel.worker_guard 一节。
type projectGuardConfig struct {
	idleTimeoutMs  *float64
	maxLiveWorkers *int
}

// loadWorkerGuardConfig 从 `.trellis/config.yaml` 读出 worker_guard 一节。
//
// 这里用的是和其它地方一样的轻量行扫描器，而不是引入一个 YAML 依赖——只为
// 两个字段拉一棵 YAML 解析树不值得，而且 `channel:` 这一节本来就被上游以
// 同样的「行 + 缩进」方式读。
func loadWorkerGuardConfig(cwd string) (projectGuardConfig, error) {
	path := filepath.Join(cwd, trellis.DirWorkflow, trellis.FileConfig)
	data, err := os.ReadFile(path)
	if err != nil {
		return projectGuardConfig{}, nil
	}
	return parseWorkerGuardSection(string(data))
}

// parseWorkerGuardSection 解析 `channel.worker_guard` 一节（导出给测试）。
func parseWorkerGuardSection(content string) (projectGuardConfig, error) {
	var found projectGuardConfig
	any := false
	inChannel, inGuard := false, false

	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimRight(line, " \t")
		if trimmed == "" || strings.HasPrefix(strings.TrimSpace(trimmed), "#") {
			continue
		}
		if regexp.MustCompile(`^channel:\s*$`).MatchString(trimmed) {
			inChannel, inGuard = true, false
			continue
		}
		if inChannel && regexp.MustCompile(`^ {2}worker_guard:\s*$`).MatchString(trimmed) {
			inGuard = true
			continue
		}
		if inGuard {
			if m := regexp.MustCompile(`^ {4}idle_timeout:\s*(.+)$`).FindStringSubmatch(trimmed); m != nil {
				v, err := parseGuardDuration(stripYAMLValue(m[1]), "idle_timeout")
				if err != nil {
					return projectGuardConfig{}, err
				}
				found.idleTimeoutMs = &v
				any = true
				continue
			}
			if m := regexp.MustCompile(`^ {4}max_live_workers:\s*(.+)$`).FindStringSubmatch(trimmed); m != nil {
				val := stripYAMLValue(m[1])
				n, err := strconv.Atoi(val)
				if err != nil || n < 0 {
					return projectGuardConfig{}, fmt.Errorf(
						"channel.worker_guard.max_live_workers must be a non-negative integer (got '%s')", val)
				}
				found.maxLiveWorkers = &n
				any = true
				continue
			}
			if !regexp.MustCompile(`^ {4}\S`).MatchString(line) {
				inGuard = false
			}
		}
		if inChannel && !regexp.MustCompile(`^ {2}\S`).MatchString(line) && regexp.MustCompile(`^\S`).MatchString(line) {
			inChannel, inGuard = false, false
		}
	}
	if !any {
		return projectGuardConfig{}, nil
	}
	return found, nil
}

func stripYAMLValue(s string) string {
	s = strings.TrimSpace(s)
	s = regexp.MustCompile(`\s*#.*$`).ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	return strings.Trim(s, "'\"")
}

func parseGuardDuration(raw, key string) (float64, error) {
	// 裸整数按毫秒算，这样 `0` 能干净地表示「关掉」。
	if regexp.MustCompile(`^\d+$`).MatchString(raw) {
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return 0, fmt.Errorf("channel.worker_guard.%s must be non-negative (got '%s')", key, raw)
		}
		if n < 0 {
			return 0, fmt.Errorf("channel.worker_guard.%s must be non-negative (got '%s')", key, raw)
		}
		return n, nil
	}
	d, ok, err := parseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("channel.worker_guard.%s: %v", key, err)
	}
	if !ok {
		return 0, nil
	}
	return float64(d / time.Millisecond), nil
}

// =============================================================================
// 扫描存活 worker
// =============================================================================

// LiveWorker 是 spawn 时 guard 扫到的一个存活 worker。
type LiveWorker struct {
	Channel            string
	WorkerID           string
	State              channel.WorkerState
	SupervisorPid      *int
	SupervisorVerified *bool
	WorkerPid          *int
}

// scanLiveWorkersOptions 是扫描选项。
type scanLiveWorkersOptions struct {
	ProjectKey string
	// Root 覆盖 channel root（测试用）。
	Root                string
	IsSupervisorProcess func(pid int, ch, worker string) bool
}

// scanLiveWorkers 枚举一个项目桶内所有 channel 里的存活 worker。
func scanLiveWorkers(opts scanLiveWorkersOptions) []LiveWorker {
	project := opts.ProjectKey
	if project == "" {
		project = channel.CurrentProjectKey()
	}
	bucket := channel.ProjectDir(project)
	if opts.Root != "" {
		bucket = filepath.Join(opts.Root, project)
	}
	entries, err := os.ReadDir(bucket)
	if err != nil {
		return nil
	}

	var out []LiveWorker
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		// 名字校验出现之前建的库可能留下带空格／CJK 的 channel 目录。它们永远
		// 不可能承载 worker，跳过而不是让 workerFile 在扫描中途抛错。
		if !channel.IsSafeName(name) {
			continue
		}
		dir := filepath.Join(bucket, name)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		eventsPath := filepath.Join(dir, "events.jsonl")
		if _, err := os.Stat(eventsPath); err != nil {
			continue
		}
		events, err := channel.ReadEvents(channel.Ref{Name: name, Project: project, Dir: dir}, nil)
		if err != nil && len(events) == 0 {
			continue
		}
		registry := channel.ReduceWorkerRegistry(events, nil)

		appendIfLive := func(state channel.WorkerState) {
			if state.Terminal || channel.IsTerminalLifecycle(state.Lifecycle) {
				return
			}
			pidPath, err := channel.WorkerFile(name, state.WorkerID, "pid", project)
			if err != nil {
				return
			}
			pid, ok := channel.ReadPidFile(pidPath)
			if !ok || !channel.PidAlive(pid) {
				// pid 文件缺失或进程已死 → 不是存活的 OS 进程，即使持久状态
				// 还写着 running。对账器 / 以后的清理会补上，guard 忽略它。
				return
			}
			live := LiveWorker{Channel: name, WorkerID: state.WorkerID, State: state, SupervisorPid: &pid}
			verified := false
			if opts.IsSupervisorProcess != nil {
				verified = opts.IsSupervisorProcess(pid, name, state.WorkerID)
			} else {
				verified = isSupervisorProcess(pid, name, state.WorkerID)
			}
			live.SupervisorVerified = &verified
			if wp, err := channel.WorkerFile(name, state.WorkerID, "worker-pid", project); err == nil {
				if wpid, ok := channel.ReadPidFile(wp); ok {
					live.WorkerPid = &wpid
				}
			}
			out = append(out, live)
		}

		for _, state := range registry.Workers {
			appendIfLive(state)
		}
		// reservation 文件代表「已经认领了槽位但还没写出 spawned 事件」的
		// worker。它们在持久注册表里还不存在，但预算必须算上它们——否则两个
		// 并发 spawn 会同时认为自己有空位。
		for _, state := range readReservationWorkers(name, project) {
			if hasLiveWorker(out, name, state.WorkerID) {
				continue
			}
			appendIfLive(state)
		}
	}
	return out
}

func hasLiveWorker(list []LiveWorker, ch, worker string) bool {
	for _, w := range list {
		if w.Channel == ch && w.WorkerID == worker {
			return true
		}
	}
	return false
}

// readReservationWorkers 从 `<worker>.reservation` 文件还原出占位 worker。
func readReservationWorkers(ch, project string) []channel.WorkerState {
	dir, err := channel.ChannelDir(ch, project)
	if err != nil {
		return nil
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []channel.WorkerState
	for _, f := range files {
		name := f.Name()
		if !strings.HasSuffix(name, ".reservation") {
			continue
		}
		worker := strings.TrimSuffix(name, ".reservation")
		out = append(out, channel.WorkerState{
			WorkerID:    worker,
			Lifecycle:   channel.LifecycleStarting,
			Activity:    channel.ActivityIdle,
			InboxPolicy: channel.PolicyExplicitOnly,
			UpdatedAt:   "1970-01-01T00:00:00.000Z",
		})
	}
	return out
}

// isSupervisorProcess 用 OS 命令行确认这个 pid 确实是本 worker 的 supervisor。
//
// 这一步是**必须的**：pid 会被操作系统回收。一个完全无关的进程可能正好拿到
// 了那个 pid，而我们会给它发 SIGTERM。上游在 Windows 上直接返回 false（没有
// 稳定的 `ps`），代价是 Windows 上 `supervisorVerified` 永远为 false，从而
// 空闲清理在 Windows 上不生效——这个降级比误杀无辜进程安全得多。
func isSupervisorProcess(pid int, ch, worker string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	if err != nil {
		return false
	}
	pattern := regexp.MustCompile(
		`(?:^|\s)channel\s+__supervisor\s+` + regexp.QuoteMeta(ch) + `\s+` + regexp.QuoteMeta(worker) + `(?:\s|$)`)
	return pattern.MatchString(strings.TrimSpace(string(out)))
}

// isIdleCleanupEligible 判断一个存活 worker 现在能不能被空闲清理掉。
//
// 正在跑一轮的、以及压根没有 idleSince（说明它没干净地起来过）的 worker 永远
// 不会被 guard 杀掉。
func isIdleCleanupEligible(live LiveWorker, idleTimeoutMs float64, now time.Time) bool {
	if idleTimeoutMs <= 0 {
		return false
	}
	state := live.State
	if state.Activity != channel.ActivityIdle || state.Terminal || state.IdleSince == nil {
		return false
	}
	idleSince, ok := parseISOTime(*state.IdleSince)
	if !ok {
		return false
	}
	return now.Sub(idleSince) >= time.Duration(idleTimeoutMs)*time.Millisecond
}

// cleanupResult 是空闲清理的结果。
type cleanupResult struct {
	Killed []LiveWorker
	Failed []cleanupFailure
}

type cleanupFailure struct {
	Worker LiveWorker
	Error  string
}

// cleanupExpiredIdleWorkers 杀掉空闲 TTL 已过期的 worker。
//
// 发信号**之前**先写一个一次性的 shutdown-reason 旁车文件，这样 supervisor
// 现成的 shutdown 漏斗会写出唯一那条 `killed{reason:"idle-timeout"}` —— 否则
// 外部 SIGTERM 会退化成 explicit-kill，看日志的人永远搞不清这个 worker 是
// 被人杀的还是自己超时退的。
func cleanupExpiredIdleWorkers(candidates []LiveWorker, idleTimeoutMs float64, project string, now time.Time) cleanupResult {
	var result cleanupResult
	if idleTimeoutMs <= 0 {
		return result
	}
	for _, live := range candidates {
		if !isIdleCleanupEligible(live, idleTimeoutMs, now) {
			continue
		}
		if live.SupervisorPid == nil || live.SupervisorVerified == nil || !*live.SupervisorVerified ||
			!channel.PidAlive(*live.SupervisorPid) {
			continue
		}
		reasonFile, err := channel.WorkerFile(live.Channel, live.WorkerID, "shutdown-reason", project)
		if err != nil {
			continue
		}
		if err := os.WriteFile(reasonFile, []byte("idle-timeout\n"), 0o600); err != nil {
			result.Failed = append(result.Failed, cleanupFailure{Worker: live, Error: err.Error()})
			continue
		}
		channel.TerminateProcess(*live.SupervisorPid)
		result.Killed = append(result.Killed, live)
	}
	return result
}

// enforceBudgetInput 是预算检查的输入。
type enforceBudgetInput struct {
	ProjectKey          string
	Root                string
	Policy              WorkerGuardConfig
	Now                 time.Time
	IsSupervisorProcess func(pid int, ch, worker string) bool
}

// enforceBudgetResult 是预算检查的结果。
type enforceBudgetResult struct {
	Cleaned   []LiveWorker
	Remaining []LiveWorker
	Allowed   bool
}

// enforceSpawnBudget 跑一次项目桶的 spawn 前 guard：先清过期空闲 worker，
// 重新扫描，再决定存活预算还有没有位置。
func enforceSpawnBudget(input enforceBudgetInput) enforceBudgetResult {
	project := input.ProjectKey
	if project == "" {
		project = channel.CurrentProjectKey()
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	scanOpts := scanLiveWorkersOptions{
		ProjectKey:          project,
		Root:                input.Root,
		IsSupervisorProcess: input.IsSupervisorProcess,
	}

	initial := scanLiveWorkers(scanOpts)
	cleanup := cleanupExpiredIdleWorkers(initial, input.Policy.IdleTimeoutMs, project, now)

	// 清理后**重新扫一遍**，免得把「已经收到信号但还没删掉 pid 文件」的
	// worker 重复计数。
	killed := map[string]bool{}
	for _, w := range cleanup.Killed {
		killed[w.Channel+"::"+w.WorkerID] = true
	}
	var remaining []LiveWorker
	for _, w := range scanLiveWorkers(scanOpts) {
		if killed[w.Channel+"::"+w.WorkerID] {
			continue
		}
		remaining = append(remaining, w)
	}

	allowed := input.Policy.MaxLiveWorkers <= 0 || len(remaining) < input.Policy.MaxLiveWorkers
	return enforceBudgetResult{Cleaned: cleanup.Killed, Remaining: remaining, Allowed: allowed}
}

// formatBudgetOverflowError 拼出可操作的多行超限错误。
func formatBudgetOverflowError(projectKey string, live []LiveWorker, limit int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Live worker budget exhausted for project '%s': %d/%d live worker(s).",
		projectKey, len(live), limit)
	for _, w := range live {
		provider := "?"
		if w.State.Provider != nil {
			provider = *w.State.Provider
		}
		pid := "?"
		if w.SupervisorPid != nil {
			pid = strconv.Itoa(*w.SupervisorPid)
		}
		verified := ""
		if w.SupervisorVerified != nil && !*w.SupervisorVerified {
			verified = " supervisor=unverified"
		}
		fmt.Fprintf(&sb, "\n  • channel='%s' worker='%s' provider=%s lifecycle=%s activity=%s pid=%s%s",
			w.Channel, w.WorkerID, provider, w.State.Lifecycle, w.State.Activity, pid, verified)
	}
	fmt.Fprintf(&sb, "\nFree a slot before spawning, e.g.:")
	fmt.Fprintf(&sb, "\n  specrune channel kill <channel> --as <worker>")
	fmt.Fprintf(&sb, "\nOr override per spawn:")
	fmt.Fprintf(&sb, "\n  specrune channel spawn ... --max-live-workers %d", len(live)+1)
	fmt.Fprintf(&sb, "\nOr raise the default in .trellis/config.yaml under channel.worker_guard.max_live_workers.")
	return sb.String()
}

func parseISOTime(s string) (time.Time, bool) {
	ms, ok := jscompat.ParseISOMillis(s)
	if !ok {
		return time.Time{}, false
	}
	return time.UnixMilli(int64(ms)).UTC(), true
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
