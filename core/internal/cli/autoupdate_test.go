package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/specrune"
)

// 本文件锁住自动跟随升级的判定与副作用边界（req:upgrade-contract#auto-update-contract）：
// 只比较版本、只写 .state/、只 spawn 现有命令，任何失败都不能影响 hook 响应。

// writeAutoUpdatePluginState 造一份 project 安装状态，字段形状与安装器一致：
// files 里的路径相对宿主根，磁盘上真有这份文件（「已安装」形态）。
// dsh 与名单外的 adapter 没有 project 宿主根，只写版本、不造文件——
// 与真实安装器不会在 project 落这两种状态同形。
func writeAutoUpdatePluginState(t *testing.T, root, adapter, version string) {
	t.Helper()
	dir := filepath.Join(disk.SpecruneDir(root), "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{"protocol": 1, "version": version}
	if hostDir, known := pluginHostRoots[adapter]; known {
		const rel = "plugins/specrune.ts"
		abs := filepath.Join(root, filepath.FromSlash(hostDir), filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("host:"+adapter+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		payload["files"] = []map[string]string{{"path": rel}}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, adapter+".json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// removeHostInstall 抹掉 adapter 的宿主根、留下状态文件：project → global 迁移后
// 手工删目录的典型现场（状态残留，宿主已不在）。
func removeHostInstall(t *testing.T, root, adapter string) {
	t.Helper()
	hostDir, known := pluginHostRoots[adapter]
	if !known {
		t.Fatalf("%s 没有 project 宿主根，不能用来造孤儿现场", adapter)
	}
	if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(hostDir))); err != nil {
		t.Fatal(err)
	}
}

// autoUpdateRecorder 替换真实的 spawn 与 npx 定位：测试只断言「打算执行什么」，
// 不拉起任何进程（detached 进程会跨测试存活，污染临时目录），也不碰机器上的 npx。
type autoUpdateRecorder struct {
	commands []autoUpdateCommand
	failWith error
	npxErr   error
	npxCalls int
}

func withAutoUpdateRecorder(t *testing.T) *autoUpdateRecorder {
	t.Helper()
	rec := &autoUpdateRecorder{}
	oldStart, oldResolve := startAutoUpdateProcess, resolveNpx
	startAutoUpdateProcess = func(root, logPath string, command autoUpdateCommand) error {
		if rec.failWith != nil {
			return rec.failWith
		}
		rec.commands = append(rec.commands, command)
		return nil
	}
	resolveNpx = func() (autoUpdateInstaller, error) {
		rec.npxCalls++
		if rec.npxErr != nil {
			return autoUpdateInstaller{}, rec.npxErr
		}
		return autoUpdateInstaller{path: "npx"}, nil
	}
	t.Cleanup(func() {
		startAutoUpdateProcess = oldStart
		resolveNpx = oldResolve
	})
	return rec
}

func readAutoUpdateStateForTest(t *testing.T, root string) autoUpdateState {
	t.Helper()
	raw, err := os.ReadFile(autoUpdateStatePath(root))
	if err != nil {
		t.Fatalf("读取自动升级状态失败: %v", err)
	}
	var state autoUpdateState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("自动升级状态不是合法 JSON: %v\n%s", err, raw)
	}
	return state
}

// TestAutoUpdateNeededVersionRules 钉住「开发构建、降级、unknown 都不触发」。
func TestAutoUpdateNeededVersionRules(t *testing.T) {
	t.Setenv(envAutoUpdate, "")
	for _, tc := range []struct {
		name      string
		cli       string
		installed string
		want      bool
	}{
		{"项目落后", "0.9.4", "0.9.3", true},
		{"v 前缀仍按数值比较", "v0.9.4", "0.9.3", true},
		{"同版本", "0.9.4", "0.9.4", false},
		{"降级", "0.9.3", "0.9.4", false},
		{"开发构建", "0.9.4-dev", "0.9.3", false},
		{"项目是开发占位符", "0.9.4", "0.9.3-dev", false},
		{"项目版本缺失", "0.9.4", "unknown", false},
		{"空版本", "0.9.4", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := autoUpdateNeeded(tc.cli, tc.installed); got != tc.want {
				t.Fatalf("autoUpdateNeeded(%q, %q) = %v, want %v", tc.cli, tc.installed, got, tc.want)
			}
		})
	}
}

// TestAutoUpdateSpawnsProjectAndOutdatedPlugins 覆盖项目骨架与插件两条升级路径。
func TestAutoUpdateSpawnsProjectAndOutdatedPlugins(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdatePluginState(t, root, "opencode", "0.9.2")
	writeAutoUpdatePluginState(t, root, "pi", "0.9.4") // 已对齐，不触发
	t.Setenv(envAutoUpdate, "")

	rec := withAutoUpdateRecorder(t)
	maybeTriggerAutoUpdate(root, "0.9.4")

	if len(rec.commands) != 2 {
		t.Fatalf("应 spawn 项目 update 与 opencode 的 npx 安装两条命令，实际 %d: %+v", len(rec.commands), rec.commands)
	}
	var project, plugin *autoUpdateCommand
	for i := range rec.commands {
		switch rec.commands[i].adapter {
		case "":
			project = &rec.commands[i]
		case "opencode":
			plugin = &rec.commands[i]
		}
	}
	if project == nil || len(project.args) != 2 || project.args[0] != "update" || project.args[1] != "--yes" {
		t.Fatalf("项目骨架必须执行当前二进制的 update --yes: %+v", project)
	}
	if plugin == nil {
		t.Fatalf("opencode 落后必须 spawn npx 安装: %+v", rec.commands)
	}
	// 版本钉在取用那一刻：包名来自内置名单，版本是当前 CLI（不带 v 前缀）。
	wantArgs := []string{"--yes", "specrune-opencode@0.9.4", "install", "--scope", "project", "--dir", root}
	if plugin.path != "npx" || plugin.dir != root || strings.Join(plugin.args, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("npx 命令 = %s %v (dir %s), want npx %v", plugin.path, plugin.args, plugin.dir, wantArgs)
	}

	state := readAutoUpdateStateForTest(t, root)
	if state.Schema != 1 || state.LastCheckedVersion != "0.9.4" {
		t.Fatalf("状态去重字段不对: %+v", state)
	}
	if state.Result != "started" || state.ProjectBefore != "0.9.3" {
		t.Fatalf("状态结果不对: %+v", state)
	}
	if len(state.Plugins) != 1 || state.Plugins[0].Adapter != "opencode" || state.Plugins[0].From != "0.9.2" {
		t.Fatalf("状态插件清单不对: %+v", state.Plugins)
	}

	logRaw, err := os.ReadFile(autoUpdateLogPath(root))
	if err != nil {
		t.Fatalf("自动升级日志未落盘: %v", err)
	}
	logText := string(logRaw)
	if !strings.Contains(logText, "update --yes") || !strings.Contains(logText, "specrune-opencode") {
		t.Fatalf("日志应记录将执行的命令:\n%s", logText)
	}
}

// TestAutoUpdateRunsOncePerCLIVersion 钉住同版本去重：第二次调用不再扫描/spawn。
func TestAutoUpdateRunsOncePerCLIVersion(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")
	first := len(rec.commands)
	if first == 0 {
		t.Fatal("首次检测应触发升级")
	}
	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != first {
		t.Fatalf("同一 CLI 版本不得重复 spawn：首次 %d，第二次后 %d", first, len(rec.commands))
	}
}

// TestAutoUpdateLiveLockBlocksAndStaleLockFileDoesNot 覆盖锁的两面：别的进程持有时
// 本轮不触发；锁文件里留着上一个进程的旧内容时照常触发——内容与修改时间都不
// 参与，被杀的持锁者不会留下一把要等的锁。
func TestAutoUpdateLiveLockBlocksAndStaleLockFileDoesNot(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	lockPath := autoUpdateLockPath(root)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	stale, _ := json.Marshal(autoUpdateLockFile{PID: 7, Version: "0.9.4", CreatedAt: "2000-01-01T00:00:00Z"})
	if err := os.WriteFile(lockPath, stale, 0o644); err != nil {
		t.Fatal(err)
	}

	// 内容看着早就过期，但锁被另一个句柄持有：内核说了算，内容不算。
	holder, ok := acquireAutoUpdateLock(root, "0.9.4")
	if !ok {
		t.Fatal("前提：本进程先持锁")
	}
	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("活锁期间不得 spawn: %+v", rec.commands)
	}
	holder.release()

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) == 0 {
		t.Fatal("持锁者退出后必须能继续升级，不受锁文件里旧内容的影响")
	}
	again, ok := acquireAutoUpdateLock(root, "0.9.4")
	if !ok {
		t.Fatal("检测结束后锁应可立即再次获取")
	}
	again.release()
}

// TestAutoUpdateConfigDisabledOnlyChecks 钉住开关：关闭时不 spawn，但状态可见；
// 重新打开后同一 CLI 版本仍可触发（disabled 状态不参与同版本去重）。
func TestAutoUpdateConfigDisabledOnlyChecks(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(disk.WorkflowDir(root), disk.FileConfig)
	if err := os.WriteFile(configPath, []byte("auto_update:\n  enabled: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("auto_update.enabled=false 不得 spawn: %+v", rec.commands)
	}
	state := readAutoUpdateStateForTest(t, root)
	if state.Result != "disabled" || state.LastCheckedVersion != "0.9.4" {
		t.Fatalf("关闭时应记录检测状态: %+v", state)
	}

	if err := os.WriteFile(configPath, []byte("auto_update:\n  enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) == 0 {
		t.Fatal("重新启用后同一 CLI 版本应可触发")
	}
}

// TestAutoUpdateMissingNpxRecordsManualCommand 钉住「找不到 npx 只记录命令」。
func TestAutoUpdateMissingNpxRecordsManualCommand(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.4"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdatePluginState(t, root, "opencode", "0.9.3")
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	rec.npxErr = errors.New("not found")

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("npx 不存在时不应 spawn: %+v", rec.commands)
	}
	state := readAutoUpdateStateForTest(t, root)
	if state.Result != "skipped" {
		t.Fatalf("结果应为 skipped: %+v", state)
	}
	if len(state.Skipped) != 1 {
		t.Fatalf("应记录一条跳过项: %+v", state.Skipped)
	}
	cmd := state.Skipped[0].Command
	if !strings.Contains(cmd, "npx --yes specrune-opencode@0.9.4 install --scope project") || !strings.Contains(cmd, root) {
		t.Fatalf("跳过项必须带可手工执行的 npx 命令: %q", cmd)
	}
	if state.Skipped[0].Reason != "not found" {
		t.Fatalf("跳过项应带原因: %+v", state.Skipped[0])
	}
	if state.Plugins[0].Status != "skipped" {
		t.Fatalf("插件状态应为 skipped: %+v", state.Plugins)
	}
}

// TestAutoUpdateSkipsUnknownPluginAdapter 钉住信任边界：状态目录里出现名单外的
// adapter 时既不定位 npx 也不 spawn，只记一条不带命令的跳过项。
func TestAutoUpdateSkipsUnknownPluginAdapter(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.4"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdatePluginState(t, root, "evil", "0.1.0")
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	rec.npxErr = errors.New("npx lookup must not run for unknown adapters")

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("名单外的 adapter 不得 spawn: %+v", rec.commands)
	}
	state := readAutoUpdateStateForTest(t, root)
	if len(state.Skipped) != 1 || state.Skipped[0].Adapter != "evil" || state.Skipped[0].Command != "" || state.Skipped[0].Reason != unknownPluginReason {
		t.Fatalf("名单外的 adapter 只应记一条不带命令的跳过项: %+v", state.Skipped)
	}
	logRaw, err := os.ReadFile(autoUpdateLogPath(root))
	if err != nil {
		t.Fatal(err)
	}
	logText := string(logRaw)
	if !strings.Contains(logText, "! evil ("+unknownPluginReason+")") || strings.Contains(logText, "npx") {
		t.Fatalf("日志应说明名单外被跳过，且不出现任何 npx 命令:\n%s", logText)
	}
}

// TestAutoUpdateEnvKillSwitch 钉住 SPECRUNE_AUTO_UPDATE=0：安装器递归调用不被自动升级。
func TestAutoUpdateEnvKillSwitch(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "0")
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("SPECRUNE_AUTO_UPDATE=0 不得 spawn: %+v", rec.commands)
	}
	if _, err := os.Stat(autoUpdateStatePath(root)); !os.IsNotExist(err) {
		t.Fatalf("kill switch 下不应写状态，stat err=%v", err)
	}
}

// TestHookServeAutoUpdateSpawnFailureDoesNotAffectResponse 是「失败不影响响应」的硬断言。
func TestHookServeAutoUpdateSpawnFailureDoesNotAffectResponse(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)
	if err := specrune.WriteInstalledVersion(root, "0.9.0"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	rec.failWith = errors.New("spawn denied")

	var in bytes.Buffer
	writeHookFrame(t, &in, map[string]any{
		"id": 1, "method": "session.context",
		"params": map[string]any{"repoRoot": root, "mode": "split", "contextKey": "au-fail"},
	})
	var out bytes.Buffer
	app := &App{Version: "0.9.1", Stdout: &out, Stderr: &bytes.Buffer{}, Stdin: &in, Cwd: root}
	if err := app.cmdHookServe(nil); err != nil {
		t.Fatalf("自动升级 spawn 失败不得让 hook-serve 报错: %v", err)
	}
	resp := readHookResponse(t, bufio.NewReader(&out))
	if got, _ := resp["protocol"].(float64); int(got) != disk.ProtocolVersion {
		t.Fatalf("失败路径仍须回协议帧: %+v", resp)
	}
	if !strings.Contains(stableOf(t, resp), "## PATHS") {
		t.Fatalf("自动升级失败后稳定段仍须完整返回:\n%s", stableOf(t, resp))
	}

	state := readAutoUpdateStateForTest(t, root)
	if state.Result != "failed" {
		t.Fatalf("spawn 失败应记录 failed: %+v", state)
	}
}

// TestAutoUpdateMarksCompletedWhenVersionsAlign 钉住 lastRunVersion 的写入时机：
// 只在版本真正对齐后的下一次检测写入，不在点火时乐观写。
func TestAutoUpdateMarksCompletedWhenVersionsAlign(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.4"); err != nil {
		t.Fatal(err)
	}
	if err := writeAutoUpdateState(root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.4",
		Result:             autoUpdateResultStarted,
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("对齐后不得再 spawn: %+v", rec.commands)
	}
	state := readAutoUpdateStateForTest(t, root)
	if state.Result != autoUpdateResultCompleted || state.LastRunVersion != "0.9.4" {
		t.Fatalf("版本对齐后应补成 completed: %+v", state)
	}
}

// TestAutoUpdateOlderCLIDoesNotRescanOrRewrite 钉住单调去重：记录版本严格新于当前
// CLI 时不重扫、不 spawn、不覆写状态（较旧 CLI 不得把记录改回自己）。
func TestAutoUpdateOlderCLIDoesNotRescanOrRewrite(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.5"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdateStateForTest(t, root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.5",
		LastRunVersion:     "0.9.5",
		Result:             autoUpdateResultCompleted,
	})
	before, err := os.ReadFile(autoUpdateStatePath(root))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	scanned := false
	oldScan := scanOutdatedAutoUpdatePlugins
	scanOutdatedAutoUpdatePlugins = func(string, string) []autoUpdatePluginCandidate {
		scanned = true
		return nil
	}
	t.Cleanup(func() { scanOutdatedAutoUpdatePlugins = oldScan })

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("记录版本更新时不得 spawn: %+v", rec.commands)
	}
	if scanned {
		t.Fatal("记录版本更新时不得扫描插件目录")
	}
	after, err := os.ReadFile(autoUpdateStatePath(root))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("记录版本更新时状态文件必须逐字节不变:\nbefore=%s\nafter=%s", before, after)
	}
}

// TestAutoUpdateDisabledRecordNotOverwrittenByOlderCLI 钉住 `disabled` 也受单调去重
// 保护：较旧 CLI 不得把较新记录覆写成 disabled，也不得 spawn。
func TestAutoUpdateDisabledRecordNotOverwrittenByOlderCLI(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.5"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdateStateForTest(t, root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.5",
		Result:             autoUpdateResultDisabled,
	})
	before, err := os.ReadFile(autoUpdateStatePath(root))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	scanned := false
	oldScan := scanOutdatedAutoUpdatePlugins
	scanOutdatedAutoUpdatePlugins = func(string, string) []autoUpdatePluginCandidate {
		scanned = true
		return nil
	}
	t.Cleanup(func() { scanOutdatedAutoUpdatePlugins = oldScan })

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("较旧 CLI 不得覆写 disabled 记录并 spawn: %+v", rec.commands)
	}
	if scanned {
		t.Fatal("记录版本更新时不得重扫插件目录")
	}
	after, err := os.ReadFile(autoUpdateStatePath(root))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("disabled 记录也必须逐字节不变:\nbefore=%s\nafter=%s", before, after)
	}
}

// TestAutoUpdateLockRecheckSeesNewerRecord 钉住抢锁后二次检查：扫描期间另一个较新
// CLI 完成并写了 disabled 记录，较旧一方必须在锁内重读后让位（项目版本落后，
// 确保流程一定走到抢锁）。
func TestAutoUpdateLockRecheckSeesNewerRecord(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdateStateForTest(t, root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.3",
		Result:             autoUpdateResultCompleted,
	})
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	oldScan := scanOutdatedAutoUpdatePlugins
	scanOutdatedAutoUpdatePlugins = func(string, string) []autoUpdatePluginCandidate {
		writeAutoUpdateStateForTest(t, root, autoUpdateState{
			Schema:             autoUpdateSchema,
			LastCheckedVersion: "0.9.5",
			Result:             autoUpdateResultDisabled,
		})
		return nil
	}
	t.Cleanup(func() { scanOutdatedAutoUpdatePlugins = oldScan })

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("锁内重读到更新记录后不得 spawn: %+v", rec.commands)
	}
	state := readAutoUpdateStateForTest(t, root)
	if state.LastCheckedVersion != "0.9.5" || state.Result != autoUpdateResultDisabled {
		t.Fatalf("不得覆写较新记录: %+v", state)
	}
}

// TestAutoUpdateLockRecheckSeesSameVersionRecord 钉住锁内同版本去重：两个同版本 hook
// 同时跑时，先赢的一方已写盘，后赢的一方只能在锁内重读后发现并让位。
func TestAutoUpdateLockRecheckSeesSameVersionRecord(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdateStateForTest(t, root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.3",
		Result:             autoUpdateResultCompleted,
	})
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	oldScan := scanOutdatedAutoUpdatePlugins
	scanOutdatedAutoUpdatePlugins = func(string, string) []autoUpdatePluginCandidate {
		writeAutoUpdateStateForTest(t, root, autoUpdateState{
			Schema:             autoUpdateSchema,
			LastCheckedVersion: "0.9.4",
			Result:             autoUpdateResultStarted,
		})
		return nil
	}
	t.Cleanup(func() { scanOutdatedAutoUpdatePlugins = oldScan })

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("同版本已被另一个进程处理时不得 spawn: %+v", rec.commands)
	}
	state := readAutoUpdateStateForTest(t, root)
	if state.LastCheckedVersion != "0.9.4" || state.Result != autoUpdateResultStarted {
		t.Fatalf("不得覆写并发写入的同版本记录: %+v", state)
	}
}

// TestAutoUpdateCompletesWhenProjectAdvancedIgnoringPlugin 钉住完成判定只看项目
// 骨架：插件落后不阻塞 started → completed，也不触发插件目录扫描。
func TestAutoUpdateCompletesWhenProjectAdvancedIgnoringPlugin(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.5"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdatePluginState(t, root, "pi", "0.9.2")
	writeAutoUpdateStateForTest(t, root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.5",
		Result:             autoUpdateResultStarted,
	})
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	scanned := false
	oldScan := scanOutdatedAutoUpdatePlugins
	scanOutdatedAutoUpdatePlugins = func(string, string) []autoUpdatePluginCandidate {
		scanned = true
		return nil
	}
	t.Cleanup(func() { scanOutdatedAutoUpdatePlugins = oldScan })

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("记录版本更新时不得 spawn: %+v", rec.commands)
	}
	if scanned {
		t.Fatal("completed 判定只看项目骨架，不得扫描插件目录")
	}
	state := readAutoUpdateStateForTest(t, root)
	if state.Result != autoUpdateResultCompleted || state.LastRunVersion != "0.9.5" {
		t.Fatalf("项目骨架已推进时插件落后不阻塞 completed: %+v", state)
	}
}

// TestAutoUpdateEqualVersionOrderStillTriggers 钉住「版本序相等不算更旧」：
// dev 构建记录与同号发布版必须继续全量检测，让发布版能推进 `.version`。
func TestAutoUpdateEqualVersionOrderStillTriggers(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.11.4"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdateStateForTest(t, root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.12.0-9-g39b08130",
		Result:             autoUpdateResultCompleted,
	})
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.12.0")
	spawnedUpdate := false
	for _, command := range rec.commands {
		if command.adapter == "" && strings.Join(command.args, " ") == "update --yes" {
			spawnedUpdate = true
		}
	}
	if !spawnedUpdate {
		t.Fatalf("版本序相等（dev 与发布版）不算更旧，仍须 spawn update --yes: %+v", rec.commands)
	}
	if state := readAutoUpdateStateForTest(t, root); state.LastCheckedVersion != "0.12.0" {
		t.Fatalf("发布版应推进去重记录: %+v", state)
	}
}

// TestAutoUpdatePluginCommandIsPinnedNpxInstall 钉住跟随链的宿主命令形态：安装器包
// 恒一条 `npx --yes <包名>@<CLI 版本> install --scope project --dir <项目根>`，
// 与已装版本无关——版本钉在取用那一刻，不存在「旧安装器」分流；dsh 的包名带 -host。
// dsh 例外：它自 0.3.0 起是 DSH 标准组合包，更新权归 DSH 插件管理器，跟随链跳过它。
func TestAutoUpdatePluginCommandIsPinnedNpxInstall(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.14.0"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdatePluginState(t, root, "pi", "0.13.5")
	writeAutoUpdatePluginState(t, root, "dsh", "0.12.1")
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	// 构建注入的 CLI 版本带 v 前缀；npm 包版本没有，钉给 npx 的必须剥掉。
	maybeTriggerAutoUpdate(root, "v0.14.0")
	if len(rec.commands) != 1 {
		t.Fatalf("只有 pi 应当经 npx 跟随；dsh 归 DSH 插件管理器: %+v", rec.commands)
	}
	byAdapter := map[string]autoUpdateCommand{}
	for _, command := range rec.commands {
		byAdapter[command.adapter] = command
	}
	state := readAutoUpdateStateForTest(t, root)
	for _, tc := range []struct{ adapter, pkg string }{{"pi", "specrune-pi"}} {
		got, ok := byAdapter[tc.adapter]
		if !ok {
			t.Fatalf("%s 落后应 spawn npx 安装: %+v", tc.adapter, rec.commands)
		}
		wantArgs := []string{"--yes", tc.pkg + "@0.14.0", "install", "--scope", "project", "--dir", root}
		if got.path != "npx" || strings.Join(got.args, "\x00") != strings.Join(wantArgs, "\x00") {
			t.Fatalf("%s 的 npx 命令 = %s %v, want npx %v", tc.adapter, got.path, got.args, wantArgs)
		}
		wantManual := "npx --yes " + tc.pkg + "@0.14.0 install --scope project --dir " + quoteDisplayArg(root)
		if got.manual != wantManual {
			t.Fatalf("%s 的手工命令 %q, want %q", tc.adapter, got.manual, wantManual)
		}
		var recorded *autoUpdatePluginState
		for i := range state.Plugins {
			if state.Plugins[i].Adapter == tc.adapter {
				recorded = &state.Plugins[i]
			}
		}
		if recorded == nil || recorded.Status != "started" || recorded.Command != wantManual {
			t.Fatalf("状态里的手工命令应与实际执行的一致: %+v", state.Plugins)
		}
	}
	var dshState *autoUpdatePluginState
	for i := range state.Plugins {
		if state.Plugins[i].Adapter == "dsh" {
			dshState = &state.Plugins[i]
		}
	}
	if dshState == nil || dshState.Status != "skipped" || dshState.Command != "" {
		t.Fatalf("dsh 应记 skipped 且不给 npx 命令: %+v", state.Plugins)
	}
	dshReason := ""
	for _, skip := range state.Skipped {
		if skip.Adapter == "dsh" {
			dshReason = skip.Reason
		}
	}
	if dshReason != dshPluginManagerHint {
		t.Fatalf("dsh 的跳过原因应指向 DSH 插件管理器: %q", dshReason)
	}
	logRaw, err := os.ReadFile(autoUpdateLogPath(root))
	if err != nil {
		t.Fatalf("自动升级日志未落盘: %v", err)
	}
	logText := string(logRaw)
	if !strings.Contains(logText, "npx --yes specrune-pi@0.14.0 install") {
		t.Fatalf("日志应记录将执行的 npx 命令:\n%s", logText)
	}
	if strings.Contains(logText, "specrune-dsh-host@0.14.0 install") {
		t.Fatalf("日志不应再给 dsh 出 npx 安装命令:\n%s", logText)
	}
	for _, stale := range []string{"旧安装器", "自更新", "specrune-dsh-host upgrade", "specrune-pi upgrade"} {
		if strings.Contains(logText, stale) {
			t.Fatalf("日志不应再出现安装器分流的说法（%q）:\n%s", stale, logText)
		}
	}
}

// TestAutoUpdateSkipsOrphanPluginState 钉住「状态文件残留不等于安装请求」：
// project → global 迁移后手工删掉宿主目录、只留下 .state/plugins/<adapter>.json 时，
// 跟随链必须把它当已卸载处理，不能把 project 级插件装回来
// （req:upgrade-contract#auto-update-trigger）。
func TestAutoUpdateSkipsOrphanPluginState(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.4"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdatePluginState(t, root, "opencode", "0.9.2")
	removeHostInstall(t, root, "opencode")
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("孤儿状态不得 spawn 任何安装命令: %+v", rec.commands)
	}
	state := readAutoUpdateStateForTest(t, root)
	if len(state.Skipped) != 1 || state.Skipped[0].Adapter != "opencode" || state.Skipped[0].Reason != orphanPluginReason {
		t.Fatalf("应点名孤儿 adapter 与原因: %+v", state.Skipped)
	}
	// 给的是清理残留状态的命令，不是把它装回来。
	if want := "npx --yes specrune-opencode@0.9.4 uninstall --scope project --dir " + quoteDisplayArg(root); state.Skipped[0].Command != want {
		t.Fatalf("孤儿的等价命令 %q, want %q", state.Skipped[0].Command, want)
	}
	if len(state.Plugins) != 1 || state.Plugins[0].Status != "skipped" || state.Plugins[0].Command != "" {
		t.Fatalf("孤儿在插件清单里应是 skipped 且不带安装命令: %+v", state.Plugins)
	}
	logRaw, err := os.ReadFile(autoUpdateLogPath(root))
	if err != nil {
		t.Fatalf("自动升级日志未落盘: %v", err)
	}
	logText := string(logRaw)
	if !strings.Contains(logText, "specrune-opencode@0.9.4 uninstall --scope project") || strings.Contains(logText, "specrune-opencode@0.9.4 install") {
		t.Fatalf("日志应给卸载命令、不得出现安装命令:\n%s", logText)
	}
}

// TestAutoUpdateDoesNotSpawnWhenStateCannotBeWritten 钉住「先落盘再 spawn」：
// 状态目录不可写时必须放弃点火，否则每一轮 hook 都会重复 spawn。
func TestAutoUpdateDoesNotSpawnWhenStateCannotBeWritten(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	// 用同名目录占住状态文件路径：锁能拿到，但 WriteFileAtomic 无法覆盖目录。
	statePath := autoUpdateStatePath(root)
	if err := os.MkdirAll(statePath, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("状态写不进去时不得 spawn: %+v", rec.commands)
	}
	lock, ok := acquireAutoUpdateLock(root, "0.9.4")
	if !ok {
		t.Fatal("放弃 spawn 后仍应释放锁")
	}
	lock.release()
}

// TestFindToolNearSelfPrefersPath 验证真实定位链能命中 PATH 上的 npx。
func TestFindToolNearSelfPrefersPath(t *testing.T) {
	dir := t.TempDir()
	var file string
	if runtime.GOOS == "windows" {
		file = filepath.Join(dir, "npx.cmd")
		if err := os.WriteFile(file, []byte("@echo off\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		file = filepath.Join(dir, "npx")
		if err := os.WriteFile(file, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)

	got, err := findToolNearSelf("npx")
	if err != nil {
		t.Fatalf("应命中 PATH 上的 npx: %v", err)
	}
	if filepath.Base(got.path) != filepath.Base(file) {
		t.Fatalf("定位结果 = %q, want %q", got.path, file)
	}
	if got.viaCmd != (runtime.GOOS == "windows") {
		t.Fatalf("viaCmd = %v, want %v（Windows 的 .cmd 必须经 cmd.exe）", got.viaCmd, runtime.GOOS == "windows")
	}
}

// TestLocateNpxExplainsMissingNode 钉住找不到 npx 时的文案是处置（装 Node.js），
// 而不是查找范围。
func TestLocateNpxExplainsMissingNode(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	// 测试二进制的同级目录里也不会有 npx（那是 go test 的临时构建目录）。
	_, err := locateNpx()
	if err == nil || err.Error() != npxMissingHint {
		t.Fatalf("找不到 npx 的文案 = %v, want %q", err, npxMissingHint)
	}
	if _, err := findToolNearSelf("specrune-no-such-tool"); err == nil || !strings.Contains(err.Error(), "找不到 specrune-no-such-tool") {
		t.Fatalf("通用查找错误应点名工具: %v", err)
	}
}

// TestAutoUpdateCommandLineQuotesWindowsArguments 锁住 .cmd 的 cmd.exe 命令行拼装。
func TestAutoUpdateCommandLineQuotesWindowsArguments(t *testing.T) {
	cmd := autoUpdateCommand{
		path:   `C:\Program Files\specrune-opencode.cmd`,
		viaCmd: true,
		args:   []string{"install", "--scope", "project", "--dir", `C:\My Repo`},
	}
	line := cmd.windowsCommandLine()
	for _, want := range []string{`"C:\Program Files\specrune-opencode.cmd"`, `"C:\My Repo"`, "install", "--scope"} {
		if !strings.Contains(line, want) {
			t.Fatalf("命令行缺少 %q:\n%s", want, line)
		}
	}
}

// TestAutoUpdateEarlyReturnSkipsScan 钉住同版本终态的早退成本：不扫插件目录、
// 不读配置。`disabled` 仍需读开关，但开关仍关闭时同样不扫。
func TestAutoUpdateEarlyReturnSkipsScan(t *testing.T) {
	root, _ := initProject(t)
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	scanned := false
	oldScan := scanOutdatedAutoUpdatePlugins
	scanOutdatedAutoUpdatePlugins = func(string, string) []autoUpdatePluginCandidate {
		scanned = true
		return nil
	}
	t.Cleanup(func() { scanOutdatedAutoUpdatePlugins = oldScan })

	configPath := filepath.Join(disk.WorkflowDir(root), disk.FileConfig)
	if err := os.WriteFile(configPath, []byte("auto_update:\n  enabled: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeAutoUpdateState(root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.4",
		Result:             autoUpdateResultCompleted,
	}); err != nil {
		t.Fatal(err)
	}
	maybeTriggerAutoUpdate(root, "0.9.4")
	if scanned {
		t.Fatal("同版本 completed 必须早退，不得扫描插件目录")
	}
	if state := readAutoUpdateStateForTest(t, root); state.Result != autoUpdateResultCompleted {
		t.Fatalf("终态早退不得改写状态: %+v", state)
	}

	writeAutoUpdateStateForTest(t, root, autoUpdateState{
		Schema:             autoUpdateSchema,
		LastCheckedVersion: "0.9.4",
		Result:             autoUpdateResultDisabled,
	})
	maybeTriggerAutoUpdate(root, "0.9.4")
	if scanned {
		t.Fatal("开关仍关闭时不得扫描插件目录")
	}
	if len(rec.commands) != 0 {
		t.Fatalf("开关仍关闭时不得 spawn: %+v", rec.commands)
	}

	// 重新打开后必须重新扫描并触发：disabled 不参与同版本早退。
	if err := os.WriteFile(configPath, []byte("auto_update:\n  enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	maybeTriggerAutoUpdate(root, "0.9.4")
	if !scanned {
		t.Fatal("重新打开开关后必须重新检测")
	}
	if len(rec.commands) == 0 {
		t.Fatal("重新打开开关后应触发升级")
	}
}

func writeAutoUpdateStateForTest(t *testing.T, root string, state autoUpdateState) {
	t.Helper()
	if err := writeAutoUpdateState(root, state); err != nil {
		t.Fatal(err)
	}
}

// TestAutoUpdateSpawnFailureIsLogged 钉住 spawn 失败必须补写日志（命令 + 原因），
// 不能只停在状态里。
func TestAutoUpdateSpawnFailureIsLogged(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	writeAutoUpdatePluginState(t, root, "opencode", "0.9.2")
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	rec.failWith = errors.New("spawn denied")

	maybeTriggerAutoUpdate(root, "0.9.4")
	logRaw, err := os.ReadFile(autoUpdateLogPath(root))
	if err != nil {
		t.Fatalf("自动升级日志未落盘: %v", err)
	}
	logText := string(logRaw)
	for _, want := range []string{"specrune update --yes", "spawn denied", "npx --yes specrune-opencode@0.9.4 install"} {
		if !strings.Contains(logText, want) {
			t.Fatalf("日志缺少 %q（spawn 失败项必须在循环结束后补写）:\n%s", want, logText)
		}
	}
}

// seedAutoUpdateLog 预置 auto-update.log（rotated 非空时再放一份上一代 .log.1），
// 返回两条路径。
func seedAutoUpdateLog(t *testing.T, root, log, rotated string) (logPath, rotatedPath string) {
	t.Helper()
	logPath = autoUpdateLogPath(root)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	rotatedPath = logPath + ".1"
	if rotated != "" {
		if err := os.WriteFile(rotatedPath, []byte(rotated), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return logPath, rotatedPath
}

func readAutoUpdateLogForTest(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读日志 %s 失败: %v", path, err)
	}
	return string(raw)
}

// TestAutoUpdateLogRotatesWhenOversize 钉住日志上限：达到上限的日志在下一次触发前
// 整体改名为 .log.1（只留一代，旧的 .1 被覆盖），本次摘要写进新建的空日志。
func TestAutoUpdateLogRotatesWhenOversize(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	// 恰好达到上限即轮转（规范：「达到上限」），锁住比较符的方向。
	oversize := strings.Repeat("x", autoUpdateLogCap-1) + "\n"
	logPath, rotatedPath := seedAutoUpdateLog(t, root, oversize, "older\n")
	withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")

	if got := readAutoUpdateLogForTest(t, rotatedPath); got != oversize {
		t.Fatalf("超限日志应整体改名为 .log.1 并覆盖上一代，实际 %d 字节（期望 %d）", len(got), len(oversize))
	}
	logText := readAutoUpdateLogForTest(t, logPath)
	if !strings.HasPrefix(logText, "\n[") || !strings.Contains(logText, "specrune auto-update 0.9.4") {
		t.Fatalf("轮转后新日志应只含本次摘要，实际:\n%q", logText)
	}
	if strings.Contains(logText, "xxxx") {
		t.Fatal("轮转后旧内容不得留在新日志里")
	}
}

// TestAutoUpdateLogBelowCapIsAppended 钉住未超限时不轮转：日志原样保留，本次摘要追加在后。
func TestAutoUpdateLogBelowCapIsAppended(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	// 差一字节到上限不算达到，锁住边界的另一侧。
	prefix := strings.Repeat("y", autoUpdateLogCap-2) + "\n"
	logPath, rotatedPath := seedAutoUpdateLog(t, root, prefix, "")
	withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")

	logText := readAutoUpdateLogForTest(t, logPath)
	if !strings.HasPrefix(logText, prefix) || !strings.Contains(logText, "specrune auto-update 0.9.4") {
		t.Fatalf("未超限的日志应原样保留并追加本次摘要，实际:\n%q", logText)
	}
	if _, err := os.Stat(rotatedPath); !os.IsNotExist(err) {
		t.Fatalf("未超限不应产生 .log.1（stat err=%v）", err)
	}
}

// TestAutoUpdateLogRotationFailureStillSpawns 钉住改名失败的降级：日志只服务排障，
// 轮转不了就照常追加，触发与 spawn 不受影响。夹具用占着 .log.1 位置的目录让
// rename 失败——Windows 上旧进程还握着日志句柄时是同一种失败。
func TestAutoUpdateLogRotationFailureStillSpawns(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	oversize := strings.Repeat("x", autoUpdateLogCap) + "\n"
	logPath, rotatedPath := seedAutoUpdateLog(t, root, oversize, "")
	if err := os.Mkdir(rotatedPath, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := withAutoUpdateRecorder(t)

	maybeTriggerAutoUpdate(root, "0.9.4")

	if len(rec.commands) != 1 {
		t.Fatalf("改名失败不得挡住触发，实际 spawn %d 条", len(rec.commands))
	}
	logText := readAutoUpdateLogForTest(t, logPath)
	if !strings.HasPrefix(logText, oversize) || !strings.Contains(logText, "specrune auto-update 0.9.4") {
		t.Fatalf("改名失败时本次摘要应追加进原日志，实际前缀是否保留=%v", strings.HasPrefix(logText, oversize))
	}
	if state := readAutoUpdateStateForTest(t, root); state.Result != autoUpdateResultStarted {
		t.Fatalf("状态应照常记为 started，实际 %+v", state)
	}
}

// TestAutoUpdateConcurrentAcquireOnlyOneWins 钉住抢锁的互斥：并发竞争者只能有一个
// 拿到锁。前提是一把残留的旧锁文件——上一个持锁进程被杀后留下的就是它，它不能
// 挡住后面的人，也不能让后面的人各拿一把。跨进程的那一半由
// TestAutoUpdateLockReleasedWhenHolderKilled 覆盖，这里只测同进程的多个句柄。
func TestAutoUpdateConcurrentAcquireOnlyOneWins(t *testing.T) {
	root, _ := initProject(t)
	path := autoUpdateLockPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	stale, err := json.Marshal(autoUpdateLockFile{PID: 7, Version: "0.9.3", CreatedAt: "2000-01-01T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, stale, 0o644); err != nil {
		t.Fatal(err)
	}

	const workers = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	var acquired []*autoUpdateLock
	start := make(chan struct{})
	for range workers {
		wg.Go(func() {
			<-start
			if lock, ok := acquireAutoUpdateLock(root, "0.9.4"); ok {
				mu.Lock()
				acquired = append(acquired, lock)
				mu.Unlock()
			}
		})
	}
	close(start)
	wg.Wait()

	if len(acquired) != 1 {
		for _, lock := range acquired {
			lock.release()
		}
		t.Fatalf("并发抢锁只能有一个赢家，实际 %d 个", len(acquired))
	}
	acquired[0].release()

	again, ok := acquireAutoUpdateLock(root, "0.9.4")
	if !ok {
		t.Fatal("释放后应能立即再次拿到锁")
	}
	again.release()
}

const autoUpdateLockHelperEnv = "SPECRUNE_TEST_AUTOUPDATE_LOCK_HOLDER"

// TestAutoUpdateLockHelperProcess 不是用例，是被 TestAutoUpdateLockReleasedWhenHolderKilled
// 拉起的辅助进程：拿到锁后打印一行，然后等 stdin 到 EOF。
func TestAutoUpdateLockHelperProcess(t *testing.T) {
	root := os.Getenv(autoUpdateLockHelperEnv)
	if root == "" {
		t.Skip("只在被 TestAutoUpdateLockReleasedWhenHolderKilled 拉起时运行")
	}
	lock, ok := acquireAutoUpdateLock(root, "0.9.4")
	if !ok {
		fmt.Fprintln(os.Stderr, "辅助进程没拿到锁")
		os.Exit(3)
	}
	defer lock.release()
	fmt.Println("held")
	// 父进程不关管道，这里一直等；被杀时进程直接结束，锁随之释放。
	_, _ = io.Copy(io.Discard, os.Stdin)
}

// TestAutoUpdateLockReleasedWhenHolderKilled 钉住真实场景：持锁的 hook-serve 被
// 宿主超时杀掉后，下一个进程不必等任何时长就能触发升级。辅助进程持锁期间本进程
// 抢不到，同时证明跨进程的互斥是真的。
func TestAutoUpdateLockReleasedWhenHolderKilled(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	holder := exec.Command(os.Args[0], "-test.run=^TestAutoUpdateLockHelperProcess$")
	holder.Env = append(os.Environ(), autoUpdateLockHelperEnv+"="+root)
	stdin, err := holder.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close() })
	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var holderErr bytes.Buffer
	holder.Stderr = &holderErr
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Process.Kill(); _ = holder.Wait() })
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "held" {
		t.Fatalf("辅助进程应先拿到锁再报告，实际 %q（%v）\n%s", line, err, holderErr.String())
	}

	if lock, ok := acquireAutoUpdateLock(root, "0.9.4"); ok {
		lock.release()
		t.Fatal("别的进程持锁时本进程不得拿到锁")
	}
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = holder.Wait()

	// 真实场景的收尾：下一个 hook-serve 进来，不等任何时长就触发升级。
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) == 0 {
		t.Fatal("持锁进程被杀后，下一个进程应立即触发升级")
	}
}

// TestAutoUpdateUnlockMakesLockAvailableBeforeClose 钉住显式解锁本身生效：解锁之后、
// 句柄还没关，另一个句柄就能拿到锁。release 忽略了解锁的返回值，关句柄也会放锁，
// 解锁的范围要是和加锁对不上，只有这条用例看得见。
func TestAutoUpdateUnlockMakesLockAvailableBeforeClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), autoUpdateLockName)
	holder, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	if err := lockAutoUpdateFile(holder); err != nil {
		t.Fatalf("前提：先持锁，实际 %v", err)
	}
	if err := unlockAutoUpdateFile(holder); err != nil {
		t.Fatalf("解锁失败: %v", err)
	}

	contender, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = contender.Close() }()
	if err := lockAutoUpdateFile(contender); err != nil {
		t.Fatalf("解锁后、关句柄前，另一个句柄应能拿到锁，实际 %v", err)
	}
}

// TestAutoUpdateLockFailureLogRotatesWhenOversize 钉住加锁失败那一行也走轮转：这种错误
// 每轮出现一次，没有轮转日志会无限长。
func TestAutoUpdateLockFailureLogRotatesWhenOversize(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	withAutoUpdateRecorder(t)
	oversize := strings.Repeat("x", autoUpdateLogCap) + "\n"
	logPath, rotatedPath := seedAutoUpdateLog(t, root, oversize, "")
	oldLock := tryLockAutoUpdateFile
	t.Cleanup(func() { tryLockAutoUpdateFile = oldLock })
	tryLockAutoUpdateFile = func(*os.File) error { return errors.New("operation not supported") }

	maybeTriggerAutoUpdate(root, "0.9.4")

	if got := readAutoUpdateLogForTest(t, rotatedPath); got != oversize {
		t.Fatalf("超限日志应在写加锁失败那一行之前改名为 .log.1，实际 %d 字节（期望 %d）", len(got), len(oversize))
	}
	if got := readAutoUpdateLogForTest(t, logPath); strings.Contains(got, "xxxx") || !strings.Contains(got, "! lock:") {
		t.Fatalf("新日志应只有加锁失败那一行，实际:\n%q", got)
	}
}

// TestAutoUpdateLockUnavailableIsLogged 钉住降级也要留日志：文件系统不支持文件锁
// 这类错误本机造不出来，用接缝替身。被占用是常态，不写日志；其他加锁错误本轮
// 不触发、不写状态，日志里有一行。
func TestAutoUpdateLockUnavailableIsLogged(t *testing.T) {
	root, _ := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "0.9.3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envAutoUpdate, "")
	rec := withAutoUpdateRecorder(t)
	oldLock := tryLockAutoUpdateFile
	t.Cleanup(func() { tryLockAutoUpdateFile = oldLock })

	tryLockAutoUpdateFile = func(*os.File) error { return errors.New("operation not supported") }
	maybeTriggerAutoUpdate(root, "0.9.4")
	if len(rec.commands) != 0 {
		t.Fatalf("加锁失败时不得 spawn: %+v", rec.commands)
	}
	if _, err := os.Stat(autoUpdateStatePath(root)); !os.IsNotExist(err) {
		t.Fatalf("加锁失败时不得写状态，stat err=%v", err)
	}
	logText := readAutoUpdateLogForTest(t, autoUpdateLogPath(root))
	if !strings.Contains(logText, "! lock: "+autoUpdateLockPath(root)) || !strings.Contains(logText, "operation not supported") {
		t.Fatalf("加锁失败应留一行带路径与原因的日志:\n%s", logText)
	}

	tryLockAutoUpdateFile = func(*os.File) error { return errAutoUpdateLockBusy }
	maybeTriggerAutoUpdate(root, "0.9.4")
	if got := strings.Count(readAutoUpdateLogForTest(t, autoUpdateLogPath(root)), "! lock:"); got != 1 {
		t.Fatalf("被占用是常态，不得再写日志，实际 %d 行", got)
	}
}

// TestAutoUpdateLockFileRecordsLastHolder 钉住锁文件内容只供排障：拿锁之后改写成
// 本次持有者，旧内容被覆盖；持锁期间正文照常可读（Windows 的锁范围落在正文之外）。
func TestAutoUpdateLockFileRecordsLastHolder(t *testing.T) {
	root, _ := initProject(t)
	path := autoUpdateLockPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// 旧内容比新内容长：截断没生效的话 JSON 就不合法。
	stale := `{"pid":7,"version":"0.1.0","createdAt":"2000-01-01T00:00:00Z","token":"stale-and-long-enough-to-overflow"}`
	if err := os.WriteFile(path, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}

	lock, ok := acquireAutoUpdateLock(root, "0.9.4")
	if !ok {
		t.Fatal("旧锁文件不得挡住加锁")
	}
	defer lock.release()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("持锁期间应能读锁文件内容: %v", err)
	}
	var recorded autoUpdateLockFile
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatalf("锁文件不是合法 JSON（旧尾巴没截掉？）: %v\n%s", err, raw)
	}
	if recorded.PID != os.Getpid() || recorded.Version != "0.9.4" {
		t.Fatalf("锁文件应记录本次持有者，实际 %+v", recorded)
	}
}
