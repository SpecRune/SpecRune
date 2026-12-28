package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"specrune/internal/specrune"
)

// upgrade_installchannel_test.go 锁死 npm 渠道的 upgrade 分流（req:upgrade-contract#installer-self-update）。
//
// 关键判据不是文案，而是**零 GitHub 请求**：分流必须在任何网络请求之前。npm 渠道的
// 外部交互全部走 npm 替身与记参数的假 npx——测试不碰真 npm / npx、不碰网络，也不要求
// 机器上全局装过任何宿主插件。

// zeroRequestServer 返回一个记录请求次数的 server；测试断言它为 0。
func zeroRequestServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","assets":[]}`))
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

// fakeNpm 记下 upgrade 对 npm 发起的每一次调用；latest 是 `npm view` 的回答。
type fakeNpm struct {
	latest  string
	viewErr error
	// installs 是 npm i -g 的全部调用；插件不再走它，只应有 CLI 自己。
	installs     []string
	installFails map[string]error
}

func (f *fakeNpm) deps() npmDeps {
	return npmDeps{
		view: func(pkg, version string) (string, error) {
			if f.viewErr != nil {
				return "", f.viewErr
			}
			if version != "latest" {
				return strings.TrimPrefix(version, "@latest"), nil
			}
			return f.latest, nil
		},
		installG: func(pkg, version string) error {
			f.installs = append(f.installs, pkg+"@"+version)
			if err, ok := f.installFails[pkg+"@"+version]; ok {
				return err
			}
			return nil
		},
	}
}

// writeFakeNpx 造一个记参数的假 npx：每次调用把收到的参数写成一行，按 exitCode 退出。
// failFor 形如 "pkg@version"，命中的那次调用退 1（验单个宿主失败不拦其余的）；
// delay 为正时记录参数后睡这么久（验超时）。Windows 是 .cmd（经 cmd.exe，viaCmd），POSIX
// 是带 shebang 的脚本。
func writeFakeNpx(t *testing.T, exitCode, failFor string, delay time.Duration) autoUpdateInstaller {
	t.Helper()
	dir := t.TempDir()
	// macOS 首次执行新脚本可能耗尽 200ms 预算，先独立探测启动，不记为插件调用。
	probe := runtime.GOOS == "darwin" && delay > 0
	var name, script string
	if runtime.GOOS == "windows" {
		name = "fake-npx.cmd"
		script = "@echo off\r\n>> \"%~dp0args.txt\" echo %*\r\n"
		if failFor != "" {
			script += "if \"%~2\"==\"" + failFor + "\" exit /b 1\r\n"
		}
		if delay > 0 {
			// ping -n N 约等 N-1 秒，是 cmd 里不依赖外部工具的睡法。
			script += fmt.Sprintf("ping -n %d 127.0.0.1 >nul 2>nul\r\n", int(delay/time.Second)+1)
		}
		script += "exit /b " + exitCode + "\r\n"
	} else {
		name = "fake-npx.sh"
		script = "#!/bin/sh\n"
		if probe {
			script += "[ \"$1\" = --probe ] && exit 0\n"
		}
		script += "echo \"$@\" >> \"$(dirname \"$0\")/args.txt\"\n"
		if failFor != "" {
			script += "[ \"$2\" = \"" + failFor + "\" ] && exit 1\n"
		}
		if delay > 0 {
			script += "sleep " + strconv.Itoa(int(delay/time.Second)) + "\n"
		}
		script += "exit " + exitCode + "\n"
	}
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if probe {
		if err := exec.CommandContext(t.Context(), file, "--probe").Run(); err != nil {
			t.Fatalf("假 npx 启动检查失败: %v", err)
		}
	}
	return autoUpdateInstaller{path: file, viaCmd: runtime.GOOS == "windows"}
}

// readFakeNpxArgs 返回假 npx 每次调用收到的参数，一次一行。
func readFakeNpxArgs(t *testing.T, npx autoUpdateInstaller) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(npx.path), "args.txt"))
	if err != nil {
		t.Fatalf("假 npx 没有被调用: %v", err)
	}
	var lines []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// npxInstallLine 是假 npx 收到的一次宿主安装；dir 可能被引号包着，所以只断言前缀。
func npxInstallLine(t *testing.T, line, pkgAndVersion, repoRoot string) {
	t.Helper()
	if !strings.HasPrefix(line, "--yes "+pkgAndVersion+" install --scope project --dir ") || !strings.Contains(line, repoRoot) {
		t.Fatalf("npx 收到 %q, want --yes %s install --scope project --dir <项目根 %s>", line, pkgAndVersion, repoRoot)
	}
}

// npmProject 造一个装了 pi@piVersion 与 codex@0.12.1 两个插件的项目，返回项目根。
// 机器上不需要任何全局安装：宿主插件一律经 npx 取用。
func npmProject(t *testing.T, piVersion string) string {
	t.Helper()
	repoRoot := evalTestPath(t.TempDir())
	for adapter, version := range map[string]string{"pi": piVersion, "codex": "0.12.1"} {
		writeAutoUpdatePluginState(t, repoRoot, adapter, version)
	}
	return repoRoot
}

func npmUpgradeApp(t *testing.T, version, cwd string) *App {
	t.Helper()
	t.Setenv(specrune.LauncherEnv, "npm")
	t.Setenv("SPECRUNE_REPO", "")
	app := newUpgradeTestApp(version)
	app.Cwd = cwd
	return app
}

func stdoutOf(app *App) string { return app.Stdout.(*strings.Builder).String() }

func stderrOf(app *App) string { return app.Stderr.(*strings.Builder).String() }

func TestUpgradeNpmChannelNeverTouchesGitHub(t *testing.T) {
	server, hits := zeroRequestServer(t)
	npm := &fakeNpm{latest: "0.13.0"}
	app := npmUpgradeApp(t, "v0.12.1", t.TempDir())
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) {
			t.Fatal("不在项目内时没有宿主插件可升，不得定位 npx")
			return autoUpdateInstaller{}, nil
		},
	}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("npm 渠道 upgrade: %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("npm 渠道发起了 %d 次 GitHub 请求，want 0", got)
	}
	if want := []string{"specrune@0.13.0"}; strings.Join(npm.installs, ",") != strings.Join(want, ",") {
		t.Fatalf("npm 安装 = %v, want %v", npm.installs, want)
	}
	if out := stdoutOf(app); !strings.Contains(out, "已升级: v0.12.1 -> 0.13.0") || !strings.Contains(out, "不在项目内") ||
		!strings.Contains(out, "npx --yes <安装器包名>@0.13.0 install") || strings.Contains(out, "specrune-dsh-host") {
		t.Fatalf("输出应包含升级结果与项目外的 npx 指引（不含已不再走 npx 的 dsh 包名），got %q", out)
	}
}

func TestUpgradeNpmChannelCheckOnlyReportsAndRunsNothing(t *testing.T) {
	server, hits := zeroRequestServer(t)
	repoRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0"}
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) {
			return autoUpdateInstaller{}, errors.New("--check 不得定位 npx")
		},
	}

	if err := app.runUpgrade(true, deps); err != nil {
		t.Fatalf("--check: %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("--check 发起了 %d 次 GitHub 请求，want 0", got)
	}
	if len(npm.installs) != 0 {
		t.Fatalf("--check 不得安装任何包，got %v", npm.installs)
	}
	out := stdoutOf(app)
	for _, want := range []string{"可升级: v0.12.1 -> 0.13.0", "specrune-pi: 0.12.1 -> 0.13.0", "specrune-codex: 0.12.1 -> 0.13.0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("--check 输出应含 %q，got %q", want, out)
		}
	}
}

// 宿主插件全部经 npx 取用并钉到 CLI 目标版本：不 npm i -g 插件，不要求机器上装过
// 安装器；codex 与 pi 这两个宿主各跑一条命令，版本就是 CLI 的目标版本。
func TestUpgradeNpmChannelInstallsPluginsThroughNpx(t *testing.T) {
	server, hits := zeroRequestServer(t)
	repoRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0"}
	npx := writeFakeNpx(t, "0", "", 0)
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) { return npx, nil },
	}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("npm 渠道 upgrade: %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("发起了 %d 次 GitHub 请求，want 0", got)
	}
	if want := "specrune@0.13.0"; strings.Join(npm.installs, ",") != want {
		t.Fatalf("npm i -g 只装 CLI 自己，got %v, want %v", npm.installs, want)
	}
	lines := readFakeNpxArgs(t, npx)
	if len(lines) != 2 {
		t.Fatalf("pi 与 codex 各跑一条 npx 命令，got %d: %q", len(lines), lines)
	}
	npxInstallLine(t, lines[0], "specrune-codex@0.13.0", repoRoot)
	npxInstallLine(t, lines[1], "specrune-pi@0.13.0", repoRoot)
	if out := stdoutOf(app); !strings.Contains(out, "升级 specrune-pi 0.12.1 -> 0.13.0（npx --yes specrune-pi@0.13.0 install --scope project --dir "+repoRoot+"）") {
		t.Fatalf("应原样打印将执行的 npx 命令，got %q", out)
	}
}

func TestUpgradeNpmChannelAlreadyLatestStillPinsOlderPlugin(t *testing.T) {
	server, _ := zeroRequestServer(t)
	// CLI 已是 latest，但项目里的 pi 还停在 0.12.0：只钉它，不动 CLI，也不碰已对齐的 codex。
	repoRoot := npmProject(t, "0.12.0")
	npm := &fakeNpm{latest: "0.12.1"}
	npx := writeFakeNpx(t, "0", "", 0)
	app := npmUpgradeApp(t, "0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) { return npx, nil },
	}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("已是最新: %v", err)
	}
	if len(npm.installs) != 0 {
		t.Fatalf("CLI 已最新时不得 npm i -g 任何包，got %v", npm.installs)
	}
	lines := readFakeNpxArgs(t, npx)
	if len(lines) != 1 {
		t.Fatalf("只应为落后的 pi 跑 npx，got %q", lines)
	}
	npxInstallLine(t, lines[0], "specrune-pi@0.12.1", repoRoot)
	if out := stdoutOf(app); !strings.Contains(out, "已是最新版本 0.12.1") {
		t.Fatalf("应报告 CLI 已最新，got %q", out)
	}
}

// 状态目录里出现名单外的 adapter：不定位 npx 之外的任何东西、不 spawn，点名说明后
// 不计入失败——它不是本项目已知的宿主，版本再低也不是 upgrade 的职责。
func TestUpgradeNpmChannelSkipsUnknownPluginAdapter(t *testing.T) {
	server, _ := zeroRequestServer(t)
	repoRoot := npmProject(t, "0.12.1")
	writeAutoUpdatePluginState(t, repoRoot, "evil", "0.1.0")
	npm := &fakeNpm{latest: "0.13.0"}
	npx := writeFakeNpx(t, "0", "", 0)
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) { return npx, nil },
	}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("名单外的 adapter 不算失败: %v", err)
	}
	lines := readFakeNpxArgs(t, npx)
	if len(lines) != 2 {
		t.Fatalf("名单外的 adapter 不得调 npx（只应有 codex 与 pi），got %q", lines)
	}
	if out := stdoutOf(app); !strings.Contains(out, "evil: "+unknownPluginReason) || strings.Contains(out, "specrune-evil") {
		t.Fatalf("应点名 evil 被跳过且不拼出包名，got %q", out)
	}
}

// 孤儿状态（宿主目录已删、状态文件还在）不是升级对象：不调 npx、不计失败，
// 只给一行可抄的卸载命令清理残留（req:upgrade-contract#auto-update-trigger）。
func TestUpgradeNpmChannelSkipsOrphanPluginState(t *testing.T) {
	server, _ := zeroRequestServer(t)
	repoRoot := npmProject(t, "0.12.1")
	writeAutoUpdatePluginState(t, repoRoot, "opencode", "0.12.1")
	removeHostInstall(t, repoRoot, "opencode")
	npm := &fakeNpm{latest: "0.13.0"}
	npx := writeFakeNpx(t, "0", "", 0)
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) { return npx, nil },
	}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("孤儿状态不算失败: %v", err)
	}
	lines := readFakeNpxArgs(t, npx)
	if len(lines) != 2 {
		t.Fatalf("孤儿不得调 npx（只应有 codex 与 pi），got %q", lines)
	}
	for _, line := range lines {
		if strings.Contains(line, "specrune-opencode") {
			t.Fatalf("opencode 的宿主已不存在，不得安装: %q", line)
		}
	}
	want := "specrune-opencode: " + orphanPluginReason + "；清理残留状态: npx --yes specrune-opencode@0.13.0 uninstall --scope project --dir " + quoteDisplayArg(repoRoot)
	if out := stdoutOf(app); !strings.Contains(out, want) {
		t.Fatalf("应给出孤儿提示与卸载命令（缺 %q），got %q", want, out)
	}
}

// 一个宿主的 npx 失败不拦其余宿主：失败的进汇总报错，成功的照常跑完。
func TestUpgradeNpmChannelNpxFailureIsReportedNotSwallowed(t *testing.T) {
	server, _ := zeroRequestServer(t)
	repoRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0"}
	npx := writeFakeNpx(t, "0", "specrune-pi@0.13.0", 0)
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) { return npx, nil },
	}

	err := app.runUpgrade(false, deps)
	if err == nil || !strings.Contains(err.Error(), "有宿主插件未能升到 0.13.0：specrune-pi") || strings.Contains(err.Error(), "specrune-codex") {
		t.Fatalf("只有 pi 失败时汇总里只能有 pi，got %v", err)
	}
	if len(readFakeNpxArgs(t, npx)) != 2 {
		t.Fatal("pi 失败后仍应轮到 codex")
	}
	if errs := stderrOf(app); !strings.Contains(errs, "! specrune-pi: npx 退出 1") {
		t.Fatalf("stderr 应带出失败的宿主与退出码，got %q", errs)
	}
}

// 找不到 npx：每个落后宿主各给一行可直接抄的 npx 命令，CLI 自己照常升。
func TestUpgradeNpmChannelMissingNpxGivesManualCommands(t *testing.T) {
	server, _ := zeroRequestServer(t)
	repoRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0"}
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx: func() (autoUpdateInstaller, error) { return autoUpdateInstaller{}, errors.New(npxMissingHint) },
	}

	err := app.runUpgrade(false, deps)
	if err == nil || !strings.Contains(err.Error(), npxMissingHint) || !strings.Contains(err.Error(), "2 个宿主插件未能升到 0.13.0") {
		t.Fatalf("找不到 npx 应报出原因与受影响的宿主数，got %v", err)
	}
	if strings.Join(npm.installs, ",") != "specrune@0.13.0" {
		t.Fatalf("CLI 自己的升级不受影响，got %v", npm.installs)
	}
	errs := stderrOf(app)
	for _, pkg := range []string{"specrune-codex", "specrune-pi"} {
		want := "! " + pkg + ": " + npxMissingHint + "；手动执行: npx --yes " + pkg + "@0.13.0 install --scope project --dir " + quoteDisplayArg(repoRoot)
		if !strings.Contains(errs, want) {
			t.Fatalf("每个宿主应各给一行手工命令（缺 %q），got %q", want, errs)
		}
	}
}

// 前台 upgrade 的每宿主超时可注入：超时的进汇总，且不拦其余宿主。
func TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin(t *testing.T) {
	server, _ := zeroRequestServer(t)
	repoRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0"}
	npx := writeFakeNpx(t, "0", "", 2*time.Second)
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateNpx:  func() (autoUpdateInstaller, error) { return npx, nil },
		npxTimeout: 200 * time.Millisecond,
	}

	err := app.runUpgrade(false, deps)
	if err == nil || !strings.Contains(err.Error(), "有宿主插件未能升到 0.13.0：specrune-codex、specrune-pi") {
		t.Fatalf("两个宿主都超时应全部进汇总，got %v", err)
	}
	if len(readFakeNpxArgs(t, npx)) != 2 {
		t.Fatal("第一个宿主超时后仍应轮到第二个")
	}
	if errs := stderrOf(app); strings.Count(errs, "超过 200ms 未结束，已终止") != 2 {
		t.Fatalf("每个超时宿主各留一行原因，got %q", errs)
	}
}

// upgradeDeps 零值的 npx 定位走真实查找：找不到时的文案是处置，不是查找范围。
func TestUpgradeDepsZeroValueLocatesRealNpx(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // 只留空目录：契约测试禁止依赖机器上的 PATH
	if _, err := (upgradeDeps{}).npxFor(); err == nil || err.Error() != npxMissingHint {
		t.Fatalf("PATH 上没有 npx 时应报可读错误，got %v", err)
	}
	if got := (upgradeDeps{}).pluginInstallTimeout(); got != npmInstallTimeout {
		t.Fatalf("零值超时应取 npmInstallTimeout，got %v", got)
	}
	if got := (upgradeDeps{npxTimeout: time.Second}).pluginInstallTimeout(); got != time.Second {
		t.Fatalf("注入的超时应原样生效，got %v", got)
	}
}

func TestUpgradeNpmChannelLatestLookupFailure(t *testing.T) {
	npm := &fakeNpm{viewErr: errors.New("npm view specrune@latest version 失败: ENOTFOUND")}
	app := npmUpgradeApp(t, "v0.12.1", t.TempDir())

	err := app.runUpgrade(false, upgradeDeps{npm: npm.deps()})
	if err == nil || !strings.Contains(err.Error(), "查不到 specrune 的最新版本") || !strings.Contains(err.Error(), "ENOTFOUND") {
		t.Fatalf("查不到 latest 应报错且不安装，got %v", err)
	}
	if len(npm.installs) != 0 {
		t.Fatalf("不得安装任何包，got %v", npm.installs)
	}
}

func TestUpgradeNpmChannelByNodeModulesPath(t *testing.T) {
	server, hits := zeroRequestServer(t)
	// 路径兜底：绕过 npm 启动器直接执行平台包里的二进制时没有 env。
	exe := filepath.Join(t.TempDir(), "node_modules", "specrune-windows-x64", "bin", "specrune.exe")
	t.Setenv(specrune.LauncherEnv, "")
	npm := &fakeNpm{latest: "0.13.0"}
	app := newUpgradeTestApp("v0.12.1")
	app.Cwd = t.TempDir()

	if err := app.runUpgrade(false, upgradeDeps{apiURL: server.URL, client: server.Client(), exePath: exe, npm: npm.deps()}); err != nil {
		t.Fatalf("node_modules 路径走 npm 渠道: %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("发起了 %d 次 GitHub 请求，want 0", got)
	}
	if want := "specrune@0.13.0"; strings.Join(npm.installs, ",") != want {
		t.Fatalf("npm 安装 = %v, want %v", npm.installs, want)
	}
}

func TestUpgradeInstallChannelUsesInjectedExePath(t *testing.T) {
	t.Setenv(specrune.LauncherEnv, "")
	deps := upgradeDeps{exePath: filepath.Join("x", "node_modules", "specrune", "bin", "specrune")}
	if got := deps.installChannel(); got != specrune.InstallChannelNPM {
		t.Fatalf("deps.installChannel() = %q, want %q", got, specrune.InstallChannelNPM)
	}
	deps.exePath = filepath.Join("x", "bin", "specrune")
	if got := deps.installChannel(); got != specrune.InstallChannelStandalone {
		t.Fatalf("普通路径 deps.installChannel() = %q, want %q", got, specrune.InstallChannelStandalone)
	}
}

// 真 npm 的调用封装：只验参数拼装与输出解析，用一个冒充 npm 的脚本顶替 npm.cmd / npm。
func TestRunNpmParsesOutputAndSurfacesFailure(t *testing.T) {
	dir := t.TempDir()
	var script string
	if runtime.GOOS == "windows" {
		// 经 cmd /d /s /c 启动时 %* 带着引号，读参数用 %~1 一类去引号写法。
		script = "@echo off\r\nif \"%~1\"==\"boom\" (echo boom 1>&2 & exit /b 1)\r\necho %~1 %~2 %~3\r\nexit /b 0\r\n"
	} else {
		script = "#!/bin/sh\nif [ \"$1\" = boom ]; then echo boom 1>&2; exit 1; fi\necho \"$@\"\n"
	}
	npmBin := filepath.Join(dir, npmBinaryName())
	if err := os.WriteFile(npmBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir) // 只留假 npm：契约测试禁止测试里读 PATH
	if runtime.GOOS == "windows" {
		// Windows 上 runNpm 用 exec.LookPath 找 npm.cmd；LookPath 认 PATHEXT。
		t.Setenv("PATHEXT", ".CMD")
	}

	got, err := runNpm([]string{"view", "specrune-pi@latest", "version"}, npmViewTimeout)
	if err != nil || strings.TrimSpace(got) != "view specrune-pi@latest version" {
		t.Fatalf("runNpm = %q, %v", got, err)
	}
	if _, err := runNpm([]string{"boom"}, npmViewTimeout); err == nil || !strings.Contains(err.Error(), "npm boom 失败") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("npm 非零退出应带出 stderr，got %v", err)
	}
}

// npm i -g 的输出必须原样落到调用方的流（进度与权限报错当场可见），不被捕获吞掉。
func TestRunNpmInheritStreamsToWriters(t *testing.T) {
	dir := t.TempDir()
	var script string
	if runtime.GOOS == "windows" {
		script = "@echo off\r\nif \"%~1\"==\"boom\" (echo boom 1>&2 & exit /b 1)\r\necho out-line\r\necho err-line 1>&2\r\nexit /b 0\r\n"
	} else {
		script = "#!/bin/sh\nif [ \"$1\" = boom ]; then echo boom 1>&2; exit 1; fi\necho out-line; echo err-line 1>&2\n"
	}
	if err := os.WriteFile(filepath.Join(dir, npmBinaryName()), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir) // 只留假 npm：契约测试禁止测试里读 PATH
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".CMD")
	}
	var out, errOut strings.Builder
	if err := runNpmInherit([]string{"install", "-g", "specrune-pi@0.13.0"}, npmInstallTimeout, &out, &errOut); err != nil {
		t.Fatalf("runNpmInherit: %v", err)
	}
	if !strings.Contains(out.String(), "out-line") || !strings.Contains(errOut.String(), "err-line") {
		t.Fatalf("输出应原样落到调用方的流，got stdout=%q stderr=%q", out.String(), errOut.String())
	}
	if err := runNpmInherit([]string{"boom"}, npmViewTimeout, &out, &errOut); err == nil || !strings.Contains(err.Error(), "npm boom 失败") {
		t.Fatalf("非零退出应报错，got %v", err)
	}
	if err := (npmDeps{}).installGlobal("specrune", "0.13.0"); err != nil {
		t.Fatalf("零值 npmDeps 的流为 nil：输出丢弃即可，假 npm 返回 0 不该报错，got %v", err)
	}
}

func TestNpmDepsZeroValueFindsNpmOrFailsCleanly(t *testing.T) {
	// 零值走真 npm；本机有 npm 时只验调用链通，没有时验报错可读。
	t.Setenv("PATH", t.TempDir())
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".CMD")
	}
	if _, err := (npmDeps{}).viewVersion("specrune", "latest"); err == nil || !strings.Contains(err.Error(), "找不到 "+npmBinaryName()) {
		t.Fatalf("PATH 上没有 npm 时应报可读错误，got %v", err)
	}
}
