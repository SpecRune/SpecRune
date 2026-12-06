package cli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"specrune/internal/specrune"
)

// upgrade_installchannel_test.go 锁死 npm 渠道的 upgrade 分流（req:upgrade-contract#installer-self-update）。
//
// 关键判据不是文案，而是**零 GitHub 请求**：分流必须在任何网络请求之前。npm 渠道的
// 外部交互全部走 npm 替身，安装器是会记参数的假脚本——测试不碰真 npm、不碰网络。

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
	latest   string
	viewErr  error
	root     string
	rootErr  error
	installs []string
	// installFails 的键是 "pkg@version"；命中的调用返回给定错误。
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
		root: func() (string, error) { return f.root, f.rootErr },
		installG: func(pkg, version string) error {
			f.installs = append(f.installs, pkg+"@"+version)
			if err, ok := f.installFails[pkg+"@"+version]; ok {
				return err
			}
			return nil
		},
	}
}

// writeFakeInstaller 造一个记参数、按 FAKE_EXIT 退出的假 specrune-<adapter>：
// Windows 是 .cmd（经 cmd.exe，viaCmd），POSIX 是带 shebang 的脚本。
func writeFakeInstaller(t *testing.T, dir, exitCode string) autoUpdateInstaller {
	t.Helper()
	if runtime.GOOS == "windows" {
		file := filepath.Join(dir, "fake-installer.cmd")
		script := "@echo off\r\n>> \"%~dp0args.txt\" echo %*\r\nexit /b " + exitCode + "\r\n"
		if err := os.WriteFile(file, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return autoUpdateInstaller{path: file, viaCmd: true}
	}
	file := filepath.Join(dir, "fake-installer.sh")
	script := "#!/bin/sh\necho \"$@\" >> \"$(dirname \"$0\")/args.txt\"\nexit " + exitCode + "\n"
	if err := os.WriteFile(file, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return autoUpdateInstaller{path: file}
}

func readFakeInstallerArgs(t *testing.T, installer autoUpdateInstaller) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(installer.path), "args.txt"))
	if err != nil {
		t.Fatalf("假安装器没有被调用: %v", err)
	}
	return strings.TrimSpace(string(raw))
}

// npmProject 造一个装了 pi@piVersion 与 claude@0.12.1 两个插件的项目，返回项目根与放
// npm 全局包的目录。全局目录里只有 specrune-pi（claude 不是 npm 装的，用来验「只升不装」）。
func npmProject(t *testing.T, piVersion string) (repoRoot, npmRoot string) {
	t.Helper()
	repoRoot = t.TempDir()
	npmRoot = t.TempDir()
	for adapter, version := range map[string]string{"pi": piVersion, "claude": "0.12.1"} {
		stateDir := filepath.Join(repoRoot, ".specrune", ".state", "plugins")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stateDir, adapter+".json"), []byte(`{"protocol":1,"version":"`+version+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkgDir := filepath.Join(npmRoot, "specrune-pi")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "package.json"), []byte(`{"name":"specrune-pi","version":"`+piVersion+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return repoRoot, npmRoot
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
	npm := &fakeNpm{latest: "0.13.0", root: t.TempDir()}
	app := npmUpgradeApp(t, "v0.12.1", t.TempDir())
	deps := upgradeDeps{apiURL: server.URL, client: server.Client(), npm: npm.deps()}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("npm 渠道 upgrade: %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("npm 渠道发起了 %d 次 GitHub 请求，want 0", got)
	}
	if want := []string{"specrune@0.13.0"}; strings.Join(npm.installs, ",") != strings.Join(want, ",") {
		t.Fatalf("npm 安装 = %v, want %v", npm.installs, want)
	}
	if out := stdoutOf(app); !strings.Contains(out, "已升级: v0.12.1 -> 0.13.0") || !strings.Contains(out, "不在项目内") {
		t.Fatalf("输出应包含升级结果与项目外指引，got %q", out)
	}
}

func TestUpgradeNpmChannelCheckOnlyReportsAndInstallsNothing(t *testing.T) {
	server, hits := zeroRequestServer(t)
	repoRoot, npmRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0", root: npmRoot}
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{apiURL: server.URL, client: server.Client(), npm: npm.deps()}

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
	for _, want := range []string{"可升级: v0.12.1 -> 0.13.0", "specrune-pi: 0.12.1 -> 0.13.0", "specrune-claude: 不是 npm 全局安装"} {
		if !strings.Contains(out, want) {
			t.Fatalf("--check 输出应含 %q，got %q", want, out)
		}
	}
}

func TestUpgradeNpmChannelPinsInstalledPluginsToCLIVersion(t *testing.T) {
	server, hits := zeroRequestServer(t)
	repoRoot, npmRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0", root: npmRoot}
	installer := writeFakeInstaller(t, t.TempDir(), "0")
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateInstaller: func(adapter string) (autoUpdateInstaller, error) {
			if adapter != "pi" {
				t.Fatalf("只为 npm 全局装的插件找安装器，got %q", adapter)
			}
			return installer, nil
		},
	}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("npm 渠道 upgrade: %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("发起了 %d 次 GitHub 请求，want 0", got)
	}
	if want := "specrune@0.13.0,specrune-pi@0.13.0"; strings.Join(npm.installs, ",") != want {
		t.Fatalf("npm 安装 = %v, want %v（claude 不是 npm 装的，不新装）", npm.installs, want)
	}
	args := readFakeInstallerArgs(t, installer)
	if want := "upgrade --to 0.13.0 --dir " + repoRoot; args != want {
		t.Fatalf("安装器收到 %q, want %q", args, want)
	}
	if out := stdoutOf(app); !strings.Contains(out, "specrune-claude: 不是 npm 全局安装") {
		t.Fatalf("应说明 claude 被跳过的原因，got %q", out)
	}
}

func TestUpgradeNpmChannelAlreadyLatestStillPinsOlderPlugin(t *testing.T) {
	server, _ := zeroRequestServer(t)
	// CLI 已是 latest，但项目里的 pi 还停在 0.12.0：只钉它，不动 CLI。
	repoRoot, npmRoot := npmProject(t, "0.12.0")
	npm := &fakeNpm{latest: "0.12.1", root: npmRoot}
	installer := writeFakeInstaller(t, t.TempDir(), "0")
	app := npmUpgradeApp(t, "0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateInstaller: func(string) (autoUpdateInstaller, error) { return installer, nil },
	}

	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("已是最新: %v", err)
	}
	if want := "specrune-pi@0.12.1"; strings.Join(npm.installs, ",") != want {
		t.Fatalf("CLI 已最新时只钉落后的插件，got %v", npm.installs)
	}
	if out := stdoutOf(app); !strings.Contains(out, "已是最新版本 0.12.1") {
		t.Fatalf("应报告 CLI 已最新，got %q", out)
	}
}

func TestUpgradeNpmChannelInstallerWithoutUpgradeSubcommand(t *testing.T) {
	server, _ := zeroRequestServer(t)
	repoRoot, npmRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0", root: npmRoot}
	installer := writeFakeInstaller(t, t.TempDir(), "2")
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateInstaller: func(string) (autoUpdateInstaller, error) { return installer, nil },
	}

	err := app.runUpgrade(false, deps)
	if err == nil || !strings.Contains(err.Error(), "未能升到 0.13.0：specrune-pi") {
		t.Fatalf("安装器退出 2 应汇总报错，got %v", err)
	}
	if errs := stderrOf(app); !strings.Contains(errs, "还没有 upgrade 子命令") || !strings.Contains(errs, "specrune-pi install") {
		t.Fatalf("stderr 应给出过渡期手工命令，got %q", errs)
	}
}

func TestUpgradeNpmChannelInstallFailureIsReportedNotSwallowed(t *testing.T) {
	server, _ := zeroRequestServer(t)
	repoRoot, npmRoot := npmProject(t, "0.12.1")
	npm := &fakeNpm{latest: "0.13.0", root: npmRoot, installFails: map[string]error{
		"specrune-pi@0.13.0": errors.New("npm install -g specrune-pi@0.13.0 失败: EACCES"),
	}}
	installer := writeFakeInstaller(t, t.TempDir(), "0")
	app := npmUpgradeApp(t, "v0.12.1", repoRoot)
	deps := upgradeDeps{
		apiURL: server.URL, client: server.Client(), npm: npm.deps(),
		locateInstaller: func(string) (autoUpdateInstaller, error) { return installer, nil },
	}

	err := app.runUpgrade(false, deps)
	if err == nil || !strings.Contains(err.Error(), "未能升到 0.13.0：specrune-pi") {
		t.Fatalf("插件升级失败应汇总报错，got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(installer.path), "args.txt")); statErr == nil {
		t.Fatalf("npm i -g 失败后不得再跑安装器")
	}
	if errs := stderrOf(app); !strings.Contains(errs, "EACCES") {
		t.Fatalf("失败原因应留在 stderr 里，got %q", errs)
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
	npm := &fakeNpm{latest: "0.13.0", root: t.TempDir()}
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

func TestGlobalRootRejectsRelativeOutput(t *testing.T) {
	dir := t.TempDir()
	var script string
	if runtime.GOOS == "windows" {
		script = "@echo off\r\necho relative\\node_modules\r\nexit /b 0\r\n"
	} else {
		script = "#!/bin/sh\necho relative/node_modules\n"
	}
	if err := os.WriteFile(filepath.Join(dir, npmBinaryName()), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir) // 只留假 npm：契约测试禁止测试里读 PATH
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".CMD")
	}
	if _, err := (npmDeps{}).globalRoot(); err == nil || !strings.Contains(err.Error(), "没有绝对路径") {
		t.Fatalf("相对路径输出应报错，got %v", err)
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
