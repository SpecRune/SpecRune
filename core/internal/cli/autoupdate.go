package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"specrune/internal/specrune"
)

// 项目安装自动跟随升级的触发点（req:upgrade-contract#auto-update-contract）。
//
// 这里只做四件事：比较版本、同版本去重、原子写状态/锁、detached spawn 现有命令。
// 真正的升级逻辑仍属于 `specrune update` 与各宿主插件的 `install`（经 npx 取用，
// 不依赖全局安装，req:npm/npm-distribution#install-awareness）；
// 本文件不复制它们的语义，也不新增命令。任何检测或 spawn 失败都在内部吞掉，
// `hook-serve` 的响应不因自动升级改变（req:upgrade-contract#auto-update-contract）。
const (
	envAutoUpdate       = "SPECRUNE_AUTO_UPDATE"
	autoUpdateStateName = "auto-update.json"
	autoUpdateLockName  = "auto-update.lock"
	autoUpdateLogName   = "auto-update.log"

	// manualProjectUpdate 是项目骨架升级的手工等价命令。
	manualProjectUpdate = "specrune update --yes"

	autoUpdateSchema  = 1
	autoUpdateLockTTL = 30 * time.Minute

	// autoUpdateLogCap 是 auto-update.log 触发轮转的大小。正常的自动升级一次写几 KB
	// （update 的输出加各宿主安装器的输出），256 KiB 够几十次；超过它几乎只可能是子进程失控。
	autoUpdateLogCap = 256 * 1024

	autoUpdateResultStarted   = "started"
	autoUpdateResultCompleted = "completed"
	autoUpdateResultDisabled  = "disabled"
	autoUpdateResultSkipped   = "skipped"
	autoUpdateResultFailed    = "failed"
)

// adapterNamePattern 限定状态文件名里允许的 adapter。
//
// 状态文件在项目目录内，内容不可信：把它当 adapter 用之前必须卡死字符集，
// 名单外的名字更不会被拼进任何命令。
var adapterNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// 插件只读其中稳定字段：lastCheckedVersion / result / skipped / plugins。
// 新增字段只追加，不改旧字段语义。
type autoUpdateState struct {
	Schema             int                     `json:"schema"`
	LastCheckedVersion string                  `json:"lastCheckedVersion,omitempty"`
	LastRunVersion     string                  `json:"lastRunVersion,omitempty"`
	LastRunAt          string                  `json:"lastRunAt,omitempty"`
	Result             string                  `json:"result,omitempty"`
	ProjectBefore      string                  `json:"projectBefore,omitempty"`
	Plugins            []autoUpdatePluginState `json:"plugins,omitempty"`
	Skipped            []autoUpdateSkipState   `json:"skipped,omitempty"`
}

type autoUpdatePluginState struct {
	Adapter string `json:"adapter"`
	From    string `json:"from"`
	Status  string `json:"status,omitempty"`
	Command string `json:"command,omitempty"`
}

type autoUpdateSkipState struct {
	Adapter string `json:"adapter"`
	Command string `json:"command"`
	Reason  string `json:"reason,omitempty"`
}

type autoUpdateLockFile struct {
	PID       int    `json:"pid"`
	Version   string `json:"version"`
	CreatedAt string `json:"createdAt"`
	Token     string `json:"token,omitempty"`
}

type autoUpdateLock struct {
	path  string
	token string
}

type autoUpdateInstaller struct {
	path   string
	viaCmd bool
}

type autoUpdateCommand struct {
	adapter string
	path    string
	viaCmd  bool
	args    []string
	dir     string
	// manual 是写进状态文件的手工等价命令；构造方必填（项目升级与 npx 装插件各有固定形态）。
	manual string
}

type autoUpdatePluginCandidate struct {
	adapter string
	from    string
	// pkg 是 npm 包名；名单外的 adapter 为空，跟随链与 upgrade 都不替它跑命令。
	pkg string
}

// 两个接缝只用于测试：真实路径分别落到 detached spawn 与 PATH/exe 同级查找。
var (
	startAutoUpdateProcess        = startDetachedAutoUpdate
	resolveNpx                    = locateNpx
	scanOutdatedAutoUpdatePlugins = outdatedAutoUpdatePlugins
)

func autoUpdateStatePath(repoRoot string) string {
	return filepath.Join(specrune.SpecruneDir(repoRoot), autoUpdateStateName)
}

func autoUpdateLockPath(repoRoot string) string {
	return filepath.Join(specrune.SpecruneDir(repoRoot), autoUpdateLockName)
}

func autoUpdateLogPath(repoRoot string) string {
	return filepath.Join(specrune.SpecruneDir(repoRoot), autoUpdateLogName)
}

// 开发占位符（*-dev / unknown / 空串）既证明不了「新」也证明不了「旧」，一律
// 不触发；降级（cli <= installed）也不触发。
func autoUpdateNeeded(cliVersion, installedVersion string) bool {
	if specrune.IsPlaceholderVersion(cliVersion) || specrune.IsPlaceholderVersion(installedVersion) {
		return false
	}
	return specrune.CompareVersions(cliVersion, installedVersion) > 0
}

// maybeTriggerAutoUpdate 是 `hook-serve` 的唯一入口。
//
// 所有失败都在内部吞掉：它是旁路，不是 hook 的前置条件。调用方不需要、
// 也不应该检查返回值。
func maybeTriggerAutoUpdate(repoRoot, cliVersion string) {
	// 自动升级是旁路：连意外 panic 也不允许打断 hook 响应。正常路径的
	// 错误都已经在内部处理，这里只是最后一道保险。
	defer func() { _ = recover() }()

	if repoRoot == "" || os.Getenv(envAutoUpdate) == "0" {
		return
	}
	if specrune.IsPlaceholderVersion(cliVersion) {
		return
	}
	if specrune.ProjectDisabled(repoRoot) {
		return
	}

	// 先读状态做早退：记录不旧于当前 CLI 时不再扫插件目录与配置；`started` 分支
	// 只重读 `.version` 判断能否补 `completed`。
	// 这是每轮 `session.context` 的固定读盘成本，必须排在所有扫描之前。
	state := loadAutoUpdateState(repoRoot)
	recordedNewer := autoUpdateRecordedNewer(state, cliVersion)
	if state.LastCheckedVersion == cliVersion || recordedNewer {
		switch state.Result {
		case autoUpdateResultDisabled:
			// 同一 CLI 版本下关闭状态仍需读开关：用户重新打开后要能再次触发。
			// 记录严格更新时是较旧 CLI 的回合，不重扫、不覆写。
			if recordedNewer || !autoUpdateEnabled(repoRoot) {
				return
			}
		case autoUpdateResultStarted:
			// `started` 是唯一需要再读一次磁盘的终态：只看项目骨架是否已推进到
			// 记录版本，插件版本不参与：它由跟随链经 npx 取来的安装器写回，插件失败
			// 不该把骨架的推进算成失败。
			reconcileAutoUpdateState(repoRoot, state)
			return
		default:
			// 已完成 / 已失败 / 已跳过：失败不重试，直接早退。
			return
		}
	}

	projectVersion := specrune.ReadInstalledVersion(repoRoot)
	projectOutdated := autoUpdateNeeded(cliVersion, projectVersion)
	plugins := scanOutdatedAutoUpdatePlugins(repoRoot, cliVersion)
	if !projectOutdated && len(plugins) == 0 {
		return
	}

	lock, ok := acquireAutoUpdateLock(repoRoot, cliVersion)
	if !ok {
		return
	}
	defer lock.release()

	// 抢到锁后重读：另一个 hook 进程可能已经在等锁期间完成触发。
	// 记录严格更新时较旧 CLI 无条件让位（含 `disabled`），否则它会覆写较新的记录。
	state = loadAutoUpdateState(repoRoot)
	if autoUpdateRecordedNewer(state, cliVersion) {
		return
	}
	if state.Result != autoUpdateResultDisabled && state.LastCheckedVersion == cliVersion {
		return
	}

	// `disabled` 也写在这里：写入同样受锁保护，避免两个写者乱序覆盖。
	if !autoUpdateEnabled(repoRoot) {
		_ = writeAutoUpdateState(repoRoot, autoUpdateState{
			Schema:             autoUpdateSchema,
			LastCheckedVersion: cliVersion,
			LastRunAt:          time.Now().Format(time.RFC3339),
			Result:             autoUpdateResultDisabled,
			ProjectBefore:      projectVersion,
			Plugins:            pluginStatesFor(plugins, autoUpdateResultSkipped, npmTargetVersion(cliVersion), repoRoot),
		})
		return
	}

	runAutoUpdate(repoRoot, cliVersion, projectVersion, projectOutdated, plugins)
}

// 只有严格更新才早退：版本序相等但字符串不同（dev 构建与同号发布版）必须继续
// 检测，否则发布版永远轮不到推进 `.version`。
func autoUpdateRecordedNewer(state autoUpdateState, cliVersion string) bool {
	if state.LastCheckedVersion == "" {
		return false
	}
	return specrune.CompareVersions(state.LastCheckedVersion, cliVersion) > 0
}

// autoUpdateEnabled 读 `auto_update.enabled`，缺省 true；配置损坏也按 true 处理。
func autoUpdateEnabled(repoRoot string) bool {
	cfg, err := specrune.LoadConfig(repoRoot)
	if err != nil || cfg == nil {
		return true
	}
	section, ok := cfg.Raw["auto_update"].(map[string]any)
	if !ok {
		return true
	}
	value, ok := section["enabled"]
	if !ok {
		return true
	}
	return specrune.IsTrueConfigValue(value)
}

// 只读 `.specrune/.state/plugins/*.json`；读不懂或没有 version 的文件跳过。
func outdatedAutoUpdatePlugins(repoRoot, cliVersion string) []autoUpdatePluginCandidate {
	all := installedAutoUpdatePlugins(repoRoot)
	out := make([]autoUpdatePluginCandidate, 0, len(all))
	for _, plugin := range all {
		if autoUpdateNeeded(cliVersion, plugin.from) {
			out = append(out, plugin)
		}
	}
	return out
}

// installedAutoUpdatePlugins 读出 project 级安装状态里的全部 adapter 与版本，
// 不按版本筛：`specrune upgrade` 要把每一个都钉到目标版本，不管它落后多少。
// 名单外的 adapter 也返回（pkg 为空），调用方据此跳过并在日志里点名，而不是静默丢弃。
// 排序让状态文件在同样输入下逐字节稳定。
func installedAutoUpdatePlugins(repoRoot string) []autoUpdatePluginCandidate {
	dir := filepath.Join(specrune.SpecruneDir(repoRoot), "plugins")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]autoUpdatePluginCandidate, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		adapter := strings.TrimSuffix(entry.Name(), ".json")
		if !adapterNamePattern.MatchString(adapter) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var installed struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(raw, &installed); err != nil {
			continue
		}
		pkg, _ := pluginPackageName(adapter)
		out = append(out, autoUpdatePluginCandidate{adapter: adapter, from: installed.Version, pkg: pkg})
	}
	slices.SortFunc(out, func(a, b autoUpdatePluginCandidate) int {
		return strings.Compare(a.adapter, b.adapter)
	})
	return out
}

// **先落盘再 spawn**：`lastCheckedVersion` 必须先写成功，否则状态目录不可写时
// 每一轮 hook 都会重复 spawn，正是「失败重试轰炸」要避免的形态。
func runAutoUpdate(
	repoRoot, cliVersion, projectBefore string,
	projectOutdated bool,
	plugins []autoUpdatePluginCandidate,
) autoUpdateState {
	state := autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: cliVersion,
		LastRunAt:          time.Now().Format(time.RFC3339),
		Result:             autoUpdateResultSkipped,
		ProjectBefore:      projectBefore,
	}
	commands := make([]autoUpdateCommand, 0, len(plugins)+1)

	if projectOutdated {
		exe, err := os.Executable()
		if err != nil {
			state.Skipped = append(state.Skipped, autoUpdateSkipState{
				Adapter: "project",
				Command: manualProjectUpdate,
				Reason:  err.Error(),
			})
		} else {
			commands = append(commands, autoUpdateCommand{
				path:   exe,
				args:   []string{"update", "--yes"},
				dir:    repoRoot,
				manual: manualProjectUpdate,
			})
		}
	}

	// 每个宿主恒一条 `npx --yes <包名>@<CLI 版本> install …`：版本钉在取用那一刻，
	// 不依赖机器上有没有全局安装的安装器。npx 整轮只定位一次；定位不到时逐宿主
	// 记下等价的手工命令，日志与状态文件里都能直接抄。
	target := npmTargetVersion(cliVersion)
	state.Plugins = pluginStatesFor(plugins, autoUpdateResultSkipped, target, repoRoot)
	var (
		npx    autoUpdateInstaller
		npxErr error
	)
	if len(plugins) > 0 {
		npx, npxErr = resolveNpx()
	}
	for i, plugin := range plugins {
		if plugin.pkg == "" {
			state.Skipped = append(state.Skipped, autoUpdateSkipState{
				Adapter: plugin.adapter,
				Reason:  unknownPluginReason,
			})
			continue
		}
		if npxErr != nil {
			state.Skipped = append(state.Skipped, autoUpdateSkipState{
				Adapter: plugin.adapter,
				Command: state.Plugins[i].Command,
				Reason:  npxErr.Error(),
			})
			continue
		}
		state.Plugins[i].Status = autoUpdateResultStarted
		commands = append(commands, npxInstallCommand(plugin.adapter, plugin.pkg, target, repoRoot, npx))
	}

	// 先写去重状态；写不进去就放弃 spawn，避免每轮重复点火。
	// 预写就把结果标成 started（有命令时），并发读到的插件不会把「正在点火」
	// 误读成「已跳过」；spawn 完成后再写一次最终结果。
	if len(commands) > 0 {
		state.Result = autoUpdateResultStarted
	}
	if err := writeAutoUpdateState(repoRoot, state); err != nil {
		return state
	}
	rotateAutoUpdateLog(repoRoot)
	writeAutoUpdateLog(repoRoot, cliVersion, commands, state.Skipped)

	started, failed := 0, 0
	var spawnFailures []autoUpdateSkipState
	for _, command := range commands {
		if err := startAutoUpdateProcess(repoRoot, autoUpdateLogPath(repoRoot), command); err != nil {
			failed++
			failure := autoUpdateSkipState{
				Adapter: commandDisplayAdapter(command),
				Command: command.manual,
				Reason:  err.Error(),
			}
			spawnFailures = append(spawnFailures, failure)
			state.Skipped = append(state.Skipped, failure)
			markPluginStatus(state.Plugins, command.adapter, autoUpdateResultFailed)
			continue
		}
		started++
	}
	// spawn 前写的是「计划执行的命令」；失败项只有循环结束后才知道，必须补写，
	// 否则日志停在「即将执行」，排障时看不到失败原因。
	appendAutoUpdateSkippedLog(repoRoot, spawnFailures)

	switch {
	case started > 0:
		state.Result = autoUpdateResultStarted
	case failed > 0:
		state.Result = autoUpdateResultFailed
	default:
		state.Result = autoUpdateResultSkipped
	}
	// 失败不影响已经落盘的去重状态。
	_ = writeAutoUpdateState(repoRoot, state)
	return state
}

// 判据只看项目骨架：适配器包版本由安装器自己写回，参与判定会让状态停在 started。
func reconcileAutoUpdateState(repoRoot string, state autoUpdateState) {
	if state.Result != autoUpdateResultStarted || state.LastCheckedVersion == "" {
		return
	}
	projectVersion := specrune.ReadInstalledVersion(repoRoot)
	if specrune.CompareVersions(projectVersion, state.LastCheckedVersion) < 0 {
		return
	}
	state.LastRunVersion = state.LastCheckedVersion
	state.Result = autoUpdateResultCompleted
	_ = writeAutoUpdateState(repoRoot, state)
}

// pluginStatesFor 给每个落后宿主记一行状态与等价的手工命令；名单外的 adapter
// 没有可给的命令，留空。
func pluginStatesFor(plugins []autoUpdatePluginCandidate, status, target, repoRoot string) []autoUpdatePluginState {
	out := make([]autoUpdatePluginState, 0, len(plugins))
	for _, plugin := range plugins {
		entry := autoUpdatePluginState{
			Adapter: plugin.adapter,
			From:    plugin.from,
			Status:  status,
		}
		if plugin.pkg != "" {
			entry.Command = manualNpxInstall(plugin.pkg, target, repoRoot)
		}
		out = append(out, entry)
	}
	return out
}

func markPluginStatus(plugins []autoUpdatePluginState, adapter, status string) {
	if adapter == "" {
		return
	}
	for i := range plugins {
		if plugins[i].Adapter == adapter {
			plugins[i].Status = status
		}
	}
}

func commandDisplayAdapter(command autoUpdateCommand) string {
	if command.adapter == "" {
		return "project"
	}
	return command.adapter
}

// npmTargetVersion 把 CLI 版本号写成 npm 包版本：构建注入的是 vX.Y.Z，npm 上没有 v 前缀。
func npmTargetVersion(cliVersion string) string {
	return strings.TrimPrefix(cliVersion, "v")
}

func quoteDisplayArg(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t") {
		return value
	}
	return `"` + value + `"`
}

// rotateAutoUpdateLog 在本次触发写摘要、spawn 之前调用一次：日志达到上限就改名为
// auto-update.log.1，只留这一代。改名失败按「不轮转」处理——Windows 下旧进程还握着
// 句柄时改名会被拒，而日志只服务排障，不能因为它挡住升级。
//
// 子进程直接持有日志句柄，这里挡不住一次正在进行的失控写入；它保证的是下一次触发
// 之前一定回到上限以内。
func rotateAutoUpdateLog(repoRoot string) {
	path := autoUpdateLogPath(repoRoot)
	info, err := os.Stat(path)
	if err != nil || info.Size() < autoUpdateLogCap {
		return
	}
	_ = os.Rename(path, path+".1")
}

// writeAutoUpdateLog 追加本次触发的摘要；子进程的 stdout/stderr 也写同一文件。
func writeAutoUpdateLog(repoRoot, cliVersion string, commands []autoUpdateCommand, skipped []autoUpdateSkipState) {
	appendAutoUpdateLog(repoRoot, func(w io.Writer) {
		fmt.Fprintf(w, "\n[%s] specrune auto-update %s\n", time.Now().Format(time.RFC3339), cliVersion)
		for _, command := range commands {
			fmt.Fprintf(w, "  $ %s\n", command.display())
		}
		for _, skip := range skipped {
			fmt.Fprint(w, formatAutoUpdateSkip(skip))
		}
	})
}

// formatAutoUpdateSkip 写一行跳过项；没有等价手工命令的（名单外宿主）不冒号结尾。
func formatAutoUpdateSkip(skip autoUpdateSkipState) string {
	if skip.Command == "" {
		return fmt.Sprintf("  ! %s (%s)\n", skip.Adapter, skip.Reason)
	}
	return fmt.Sprintf("  ! %s: %s (%s)\n", skip.Adapter, skip.Command, skip.Reason)
}

// appendAutoUpdateSkippedLog 补写 spawn 阶段才确定的失败项，与预写摘要同文件。
func appendAutoUpdateSkippedLog(repoRoot string, skipped []autoUpdateSkipState) {
	if len(skipped) == 0 {
		return
	}
	appendAutoUpdateLog(repoRoot, func(w io.Writer) {
		for _, skip := range skipped {
			fmt.Fprint(w, formatAutoUpdateSkip(skip))
		}
	})
}

func appendAutoUpdateLog(repoRoot string, write func(io.Writer)) {
	path := autoUpdateLogPath(repoRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	write(file)
}

func loadAutoUpdateState(repoRoot string) autoUpdateState {
	var state autoUpdateState
	raw, err := os.ReadFile(autoUpdateStatePath(repoRoot))
	if err != nil {
		return state
	}
	_ = json.Unmarshal(raw, &state)
	return state
}

func writeAutoUpdateState(repoRoot string, state autoUpdateState) error {
	state.Schema = autoUpdateSchema
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return specrune.WriteFileAtomic(autoUpdateStatePath(repoRoot), raw, 0o644)
}

// acquireAutoUpdateLock 用 O_EXCL 抢锁；活锁直接返回 false，超过 30 分钟的锁
// 视为崩溃残留并接管一次。
//
// 接管不能「check-then-remove」：两个进程同时看到过期锁时，A 删除并新建后 B 会
// 再删掉 A 的新锁。这里先用 `<lock>.takeover` 这个独立 O_EXCL 文件把「判定并清除
// 过期锁」串行化，清除后重试创建；release 也只删除内容 token 属于自己的锁。
func acquireAutoUpdateLock(repoRoot, cliVersion string) (*autoUpdateLock, bool) {
	path := autoUpdateLockPath(repoRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false
	}
	token, err := newAutoUpdateLockToken()
	if err != nil {
		return nil, false
	}
	for range 2 {
		created, err := createAutoUpdateLockFile(path, cliVersion, token)
		if created {
			return &autoUpdateLock{path: path, token: token}, true
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, false
		}
		if !autoUpdateLockExpired(path) {
			return nil, false
		}
		if !takeOverExpiredAutoUpdateLock(path) {
			return nil, false
		}
	}
	return nil, false
}

func createAutoUpdateLockFile(path, cliVersion, token string) (bool, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return false, err
	}
	payload, err := json.Marshal(autoUpdateLockFile{
		PID:       os.Getpid(),
		Version:   cliVersion,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Token:     token,
	})
	if err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return false, err
	}
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return false, err
	}
	_ = file.Close()
	return true, nil
}

// `<lock>.takeover` 是唯一有权删除过期锁的令牌：并发进程只有一个能创建它，
// 其余直接放弃本轮。清除后由调用方重新竞争 O_EXCL——如果别的进程先建了新锁，
// 它会看到一把活锁并正常退出，不会误删。
func takeOverExpiredAutoUpdateLock(path string) bool {
	takeoverPath := path + ".takeover"
	file, err := os.OpenFile(takeoverPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) && autoUpdateTakeoverExpired(takeoverPath) {
			_ = os.Remove(takeoverPath)
		}
		return false
	}
	_ = file.Close()
	defer func() { _ = os.Remove(takeoverPath) }()

	if !autoUpdateLockExpired(path) {
		return false
	}
	return os.Remove(path) == nil
}

func autoUpdateTakeoverExpired(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return true
	}
	return time.Since(info.ModTime()) > time.Minute
}

func newAutoUpdateLockToken() (string, error) {
	var buf [12]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func autoUpdateLockExpired(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return true
	}
	created := info.ModTime()
	var lock autoUpdateLockFile
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &lock)
		if parsed, err := time.Parse(time.RFC3339, lock.CreatedAt); err == nil {
			created = parsed
		}
	}
	return time.Since(created) > autoUpdateLockTTL
}

func (l *autoUpdateLock) release() {
	if l == nil {
		return
	}
	raw, err := os.ReadFile(l.path)
	if err != nil {
		return
	}
	var lock autoUpdateLockFile
	if err := json.Unmarshal(raw, &lock); err != nil || lock.Token != l.token {
		return
	}
	_ = os.Remove(l.path)
}

// 顺序：PATH → 当前可执行文件同级 → 同级 bin/。Windows 的 npm shim 是
// `.cmd` / `.bat`，LookPath 能定位到它，但启动必须经 cmd.exe（viaCmd）。
// 这是跟随链与 `specrune upgrade` 共用的定位规则：经 npm 全局 bin 目录装出来的
// specrune 与 npx 同级，所以同级目录能兜住 PATH 里没有 npx 的安装形态。
func findToolNearSelf(name string) (autoUpdateInstaller, error) {
	candidates := []string{name}
	if runtime.GOOS == "windows" {
		candidates = []string{name + ".exe", name + ".cmd", name + ".bat"}
	}
	for _, candidate := range candidates {
		if path, err := exec.LookPath(candidate); err == nil {
			return autoUpdateInstaller{path: path, viaCmd: isCmdShimPath(path)}, nil
		}
	}
	if exe, err := os.Executable(); err == nil {
		dirs := []string{filepath.Dir(exe), filepath.Join(filepath.Dir(exe), "bin")}
		for _, dir := range dirs {
			for _, candidate := range candidates {
				path := filepath.Join(dir, candidate)
				if info, err := os.Stat(path); err == nil && !info.IsDir() {
					return autoUpdateInstaller{path: path, viaCmd: isCmdShimPath(path)}, nil
				}
			}
		}
	}
	return autoUpdateInstaller{}, fmt.Errorf("找不到 %s（PATH 与当前二进制同级目录都没有）", name)
}

// locateNpx 是 resolveNpx 的真实实现。找不到时的文案直接给处置（装 Node.js）：
// npx 不在 PATH 也不在同级目录，原因只可能是没装 Node，查找范围对用户没有行动价值。
func locateNpx() (autoUpdateInstaller, error) {
	npx, err := findToolNearSelf("npx")
	if err != nil {
		return autoUpdateInstaller{}, errors.New(npxMissingHint)
	}
	return npx, nil
}

func isCmdShimPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		return true
	default:
		return false
	}
}

// 子进程继承日志文件描述符后与本进程脱钩：hook 退出不会带上它，用户也不需要
// 等它跑完（req:upgrade-contract#auto-update-contract）。环境里固定写入
// `SPECRUNE_AUTO_UPDATE=0`，安装器再调 CLI 时不会递归触发自动升级。
func startDetachedAutoUpdate(repoRoot, logPath string, command autoUpdateCommand) error {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()

	cmd := command.execCmd()
	cmd.Dir = repoRoot
	cmd.Env = autoUpdateChildEnv()
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	prepareDetachedAutoUpdate(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	// Start 已成功；Release 只是把父进程的句柄放掉。Release 失败不影响
	// 「已启动」这个事实，不把它误报成启动失败。
	_ = cmd.Process.Release()
	return nil
}

func (c autoUpdateCommand) execCmd() *exec.Cmd {
	return c.execCmdContext(context.Background())
}

func (c autoUpdateCommand) execCmdContext(ctx context.Context) *exec.Cmd {
	if !c.viaCmd {
		return exec.CommandContext(ctx, c.path, c.args...)
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	cmd := exec.CommandContext(ctx, comspec)
	// /s 的规则是「整串以引号开头且以引号结尾时剥掉最外层」；外层再包一对，
	// 内层路径自己的引号才会原样留给 cmd.exe。
	setAutoUpdateCommandLine(cmd, quoteWindowsArg(comspec)+` /d /s /c "`+c.windowsCommandLine()+`"`)
	return cmd
}

func (c autoUpdateCommand) windowsCommandLine() string {
	parts := make([]string, 0, len(c.args)+1)
	parts = append(parts, quoteWindowsArg(c.path))
	for _, arg := range c.args {
		parts = append(parts, quoteWindowsArg(arg))
	}
	return strings.Join(parts, " ")
}

func quoteWindowsArg(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t\"") {
		return value
	}
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func (c autoUpdateCommand) display() string {
	parts := make([]string, 0, len(c.args)+1)
	parts = append(parts, c.path)
	parts = append(parts, c.args...)
	return strings.Join(parts, " ")
}

func autoUpdateChildEnv() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, envAutoUpdate) {
			continue
		}
		env = append(env, entry)
	}
	return append(env, envAutoUpdate+"=0")
}
