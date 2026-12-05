package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// npm.go 收拢 npm 渠道 upgrade 用到的三次 npm 调用。
//
// 每次调用都是一次 spawn（npm 启动 200–500ms），只出现在 `specrune upgrade`
// 这条显式命令里；hook、doctor 与宿主运行期解析都不碰 npm
// （req:npm/npm-distribution#install-awareness）。

const (
	npmViewTimeout    = 15 * time.Second
	npmRootTimeout    = 5 * time.Second
	npmInstallTimeout = 300 * time.Second
)

// npmSpecVersion 与安装器的 NPM_SPEC_VERSION 同判据：npm 上一个真实存在的版本号。
var npmSpecVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$`)

// npmAbsPath 认 POSIX 与 Windows 两种绝对路径（npm root -g 的输出形态随平台）。
var npmAbsPath = regexp.MustCompile(`^(?:/|[A-Za-z]:[\\/])`)

// npmDeps 的零值走真实 npm；测试注入替身，全程不触网、不装包。
type npmDeps struct {
	view     func(pkg, version string) (string, error) // npm view <pkg>@<version> version
	root     func() (string, error)                    // npm root -g
	installG func(pkg, version string) error           // npm install -g <pkg>@<version>

	// installG 为 nil 时 npm i -g 的输出原样写到这两个流：进度与权限报错要当场可见。
	stdout io.Writer
	stderr io.Writer
}

func (d npmDeps) viewVersion(pkg, version string) (string, error) {
	if d.view != nil {
		return d.view(pkg, version)
	}
	out, err := runNpm([]string{"view", pkg + "@" + version, "version"}, npmViewTimeout)
	if err != nil {
		return "", err
	}
	// dist-tag 或 range 命中多个版本时 npm view 会打出多行；取最后一行像版本号的。
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, line := range slices.Backward(lines) {
		line := strings.TrimSpace(line)
		if npmSpecVersion.MatchString(line) {
			return line, nil
		}
	}
	return "", fmt.Errorf("npm view %s@%s version 的输出里没有版本号: %q", pkg, version, out)
}

func (d npmDeps) globalRoot() (string, error) {
	if d.root != nil {
		return d.root()
	}
	out, err := runNpm([]string{"root", "-g"}, npmRootTimeout)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if npmAbsPath.MatchString(line) {
			return line, nil
		}
	}
	return "", fmt.Errorf("npm root -g 的输出里没有绝对路径: %q", out)
}

func (d npmDeps) installGlobal(pkg, version string) error {
	if d.installG != nil {
		return d.installG(pkg, version)
	}
	return runNpmInherit([]string{"install", "-g", pkg + "@" + version}, npmInstallTimeout, d.stdout, d.stderr)
}

// npmBinaryName 是 PATH 上 npm 的可执行名；Windows 上 npm 是 .cmd 垫片，须经 cmd.exe。
func npmBinaryName() string {
	if runtime.GOOS == "windows" {
		return "npm.cmd"
	}
	return "npm"
}

// runNpm 跑一次 npm 并返回 stdout。非零退出把 stderr 的末尾带进错误——
// npm 的报错（E404、ETARGET、EACCES）本身就说明了原因。
func runNpm(args []string, timeout time.Duration) (string, error) {
	cmd, cancel, err := newNpmCmd(args, timeout)
	if err != nil {
		return "", err
	}
	defer cancel()
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("npm %s 失败：%w%s", strings.Join(args, " "), err, npmErrorTail(err))
	}
	return string(out), nil
}

// runNpmInherit 跑一次 npm，输出原样落到调用方给的流：npm i -g 要跑几十秒，
// 进度与权限报错必须当场可见，不捕获。
func runNpmInherit(args []string, timeout time.Duration, stdout, stderr io.Writer) error {
	cmd, cancel, err := newNpmCmd(args, timeout)
	if err != nil {
		return err
	}
	defer cancel()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if _, exited := errors.AsType[*exec.ExitError](err); exited {
			return fmt.Errorf("npm %s 失败：%w（输出见上）", strings.Join(args, " "), err)
		}
		return fmt.Errorf("npm %s 失败：%w", strings.Join(args, " "), err)
	}
	return nil
}

// newNpmCmd 在 PATH 上找 npm 并带上超时；找不到时连 context 一起收拾干净。
func newNpmCmd(args []string, timeout time.Duration) (*exec.Cmd, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	path, err := exec.LookPath(npmBinaryName())
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("找不到 %s：%w", npmBinaryName(), err)
	}
	cmd := autoUpdateCommand{path: path, args: args, viaCmd: runtime.GOOS == "windows"}.execCmdContext(ctx)
	return cmd, cancel, nil
}

// npmErrorTail 把 ExitError 里捕获的 stderr 取末 3 行并换行；没有 stderr 时为空。
func npmErrorTail(err error) string {
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok || len(exitErr.Stderr) == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(exitErr.Stderr)), "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return "\n" + strings.Join(lines, "\n")
}

// runNpmUpgrade 是 npm 渠道的 upgrade（req:upgrade-contract#installer-self-update）。
//
// CLI 自己归 npm 管：升级 CLI = npm i -g specrune@<latest>。随后把当前项目里已装的
// 宿主安装器钉到同一版本。--check 只报告两件事，不装任何东西。
func (a *App) runNpmUpgrade(checkOnly bool, deps upgradeDeps) error {
	deps.npm.stdout, deps.npm.stderr = a.Stdout, a.Stderr
	latest, err := deps.npm.viewVersion("specrune", "latest")
	if err != nil {
		return fmt.Errorf("查不到 specrune 的最新版本: %w", err)
	}
	target := strings.TrimPrefix(a.Version, "v")
	switch {
	case !needsUpgrade(a.Version, latest):
		a.ui().OKf("已是最新版本 %s", a.Version)
	case checkOnly:
		a.ui().OKf("可升级: %s -> %s", a.Version, latest)
		target = latest
	default:
		target = latest
		a.ui().Printf("升级 specrune %s -> %s（npm i -g specrune@%s）…", a.Version, latest, latest)
		if err := deps.npm.installGlobal("specrune", latest); err != nil {
			return err
		}
		a.ui().OKf("已升级: %s -> %s", a.Version, latest)
	}
	return a.upgradeNpmPlugins(deps, target, checkOnly)
}

// upgradeNpmPlugins 把项目里已装的宿主安装器钉到 target 版本。
//
// 只升不装：npm root -g 下有 specrune-<adapter> 且版本更低才 npm i -g，再同步跑
// 新安装器的 `upgrade --to <target> --dir <项目根>`，由它刷新安装。一个失败不拦
// 其余的，末尾汇总。不在项目内时安装器按项目升级无从谈起，只给指引。
func (a *App) upgradeNpmPlugins(deps upgradeDeps, target string, checkOnly bool) error {
	root := a.repoRootFrom("")
	if info, err := os.Stat(specrune.SpecruneDir(root)); err != nil || !info.IsDir() {
		if !checkOnly {
			a.ui().Printf("不在项目内：在项目根目录重跑 specrune upgrade，或对每个宿主运行 specrune-<host> upgrade")
		}
		return nil
	}
	plugins := installedAutoUpdatePlugins(root)
	if len(plugins) == 0 {
		return nil
	}
	npmRoot, err := deps.npm.globalRoot()
	if err != nil {
		return fmt.Errorf("npm root -g 失败: %w", err)
	}
	var failed []string
	for _, plugin := range plugins {
		pkg := "specrune-" + plugin.adapter
		current, err := readPackageJSONVersion(filepath.Join(npmRoot, pkg, "package.json"))
		if err != nil {
			a.ui().Printf("%s: 不是 npm 全局安装（%s 下没有它），跳过；要安装: npm i -g %s@%s", pkg, npmRoot, pkg, target)
			continue
		}
		if !needsUpgrade(current, target) {
			continue
		}
		if checkOnly {
			a.ui().Printf("%s: %s -> %s", pkg, current, target)
			continue
		}
		a.ui().Printf("升级 %s %s -> %s（npm i -g %s@%s）…", pkg, current, target, pkg, target)
		if err := deps.npm.installGlobal(pkg, target); err != nil {
			failed = append(failed, pkg)
			fmt.Fprintln(a.Stderr, "! "+err.Error())
			continue
		}
		if err := a.runInstallerUpgrade(deps, plugin.adapter, pkg, target, root); err != nil {
			failed = append(failed, pkg)
			fmt.Fprintln(a.Stderr, "! "+err.Error())
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("有宿主安装器未能升到 %s：%s", target, strings.Join(failed, "、"))
	}
	return nil
}

// runInstallerUpgrade 同步跑 `specrune-<adapter> upgrade --to <target> --dir <root>`。
// 子进程带 SPECRUNE_AUTO_UPDATE=0：安装器内部调 CLI 刷技能，不能再触发一条跟随链。
func (a *App) runInstallerUpgrade(deps upgradeDeps, adapter, pkg, target, repoRoot string) error {
	installer, err := deps.installerFor(adapter)
	if err != nil {
		return fmt.Errorf("%s: 找不到安装器（PATH 与 npm 全局 bin 目录都没有）；手动执行: %s upgrade --to %s --dir %s", pkg, pkg, target, repoRoot)
	}
	code, err := runAutoUpdateCommandSync(
		autoUpdateCommand{adapter: adapter, path: installer.path, viaCmd: installer.viaCmd, args: []string{"upgrade", "--to", target, "--dir", repoRoot}, dir: repoRoot},
		a.Stdout, a.Stderr,
	)
	if err != nil {
		return fmt.Errorf("%s: 无法启动安装器 %s: %w", pkg, installer.path, err)
	}
	if code == 0 {
		return nil
	}
	if code == 2 {
		return fmt.Errorf("%s: 安装器 %s 还没有 upgrade 子命令；npm 包已升到 %s，重跑 specrune-%s install 刷新安装", pkg, installer.path, target, adapter)
	}
	return fmt.Errorf("%s: 安装器 upgrade 退出 %d（输出见上）", pkg, code)
}

// runAutoUpdateCommandSync 等子进程跑完并透传 stdout / stderr；退出码单独返回，
// 只有「没能启动」才是 error。
func runAutoUpdateCommandSync(command autoUpdateCommand, stdout, stderr io.Writer) (int, error) {
	cmd := command.execCmd()
	cmd.Dir = command.dir
	cmd.Env = autoUpdateChildEnv()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			return exitErr.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}

// readPackageJSONVersion 读一个 npm 包目录的版本；目录或文件不在、JSON 坏掉都报错。
func readPackageJSONVersion(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return "", fmt.Errorf("%s 不是合法 JSON: %w", path, err)
	}
	if manifest.Version == "" {
		return "", fmt.Errorf("%s 没有 version", path)
	}
	return manifest.Version, nil
}
