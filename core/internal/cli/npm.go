package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"specrune/internal/specrune"
)

// npm.go 收拢 npm 渠道 upgrade 用到的两次 npm 调用（查版本、装全局 CLI）。
//
// 每次调用都是一次 spawn（npm 启动 200–500ms），只出现在 `specrune upgrade`
// 这条显式命令里；hook、doctor 与宿主运行期解析都不碰 npm
// （req:npm/npm-distribution#install-awareness）。宿主插件不经 npm 全局安装，
// 统一经 npx 取用（见 plugin_packages.go）。

const (
	npmViewTimeout    = 15 * time.Second
	npmInstallTimeout = 300 * time.Second
	// npxWaitGrace 是同步跑 npx 时，进程退出后等输出管道关闭的上限
	// （见 runAutoUpdateCommandSync）。
	npxWaitGrace = 10 * time.Second
)

// npmSpecVersion 与安装器的 NPM_SPEC_VERSION 同判据：npm 上一个真实存在的版本号。
var npmSpecVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$`)

// npmDeps 的零值走真实 npm；测试注入替身，全程不触网、不装包。
type npmDeps struct {
	view     func(pkg, version string) (string, error) // npm view <pkg>@<version> version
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
// 宿主插件钉到同一版本（安装器经 npx 取用）。--check 只报告两件事，不装任何东西。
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

// upgradeNpmPlugins 把项目里已装的宿主插件钉到 target 版本。
//
// 只升不装：`.specrune/.state/plugins/<adapter>.json` 记着的版本更低才处理，且只认
// 名单内的宿主。状态文件在、宿主文件已不在（project → global 迁移后手工删目录）的
// 孤儿不升也不计失败，只给清理命令。每个宿主前台同步跑 `npx --yes <包名>@<target>
// install --scope project --dir <项目根>`：不要求机器上全局装过安装器，也不先
// npm i -g。一个失败不拦其余的，末尾汇总。不在项目内时按项目升级无从谈起，只给指引。
func (a *App) upgradeNpmPlugins(deps upgradeDeps, target string, checkOnly bool) error {
	root := a.repoRootFrom("")
	if info, err := os.Stat(specrune.SpecruneDir(root)); err != nil || !info.IsDir() {
		if !checkOnly {
			a.ui().Printf("不在项目内：在项目根目录重跑 specrune upgrade，或对单个宿主运行 npx --yes <安装器包名>@%s install（包名：%s）",
				target, strings.Join(pluginInstallerPackageNames(), " / "))
		}
		return nil
	}
	var outdated []autoUpdatePluginCandidate
	for _, plugin := range installedAutoUpdatePlugins(root) {
		if pluginSelfManaged(plugin.adapter) {
			// 安装/更新权已交给宿主自己（dsh 是标准组合包）：不升、不计失败，
			// 但要把「为什么它没跟着升级」说出来，否则看着像漏了。
			a.ui().Printf("%s: %s", plugin.adapter, dshPluginManagerHint)
			continue
		}
		if plugin.pkg == "" {
			a.ui().Printf("%s: %s", plugin.adapter, unknownPluginReason)
			continue
		}
		if plugin.orphan {
			// 宿主文件已不在：不装回来，只给清理残留状态的命令。--check 也报告，
			// 它不是「可升级」项，而是一条待清理的记录。
			a.ui().Printf("%s: %s；清理残留状态: %s", plugin.pkg, orphanPluginReason, manualNpxUninstall(plugin.pkg, target, root))
			continue
		}
		if !needsUpgrade(plugin.from, target) {
			continue
		}
		outdated = append(outdated, plugin)
	}
	if len(outdated) == 0 {
		return nil
	}
	if checkOnly {
		for _, plugin := range outdated {
			a.ui().Printf("%s: %s -> %s", plugin.pkg, plugin.from, target)
		}
		return nil
	}

	npx, err := deps.npxFor()
	if err != nil {
		for _, plugin := range outdated {
			fmt.Fprintf(a.Stderr, "! %s: %v；手动执行: %s\n", plugin.pkg, err, manualNpxInstall(plugin.pkg, target, root))
		}
		return fmt.Errorf("%w，%d 个宿主插件未能升到 %s", err, len(outdated), target)
	}

	var failed []string
	for _, plugin := range outdated {
		command := npxInstallCommand(plugin.adapter, plugin.pkg, target, root, npx)
		a.ui().Printf("升级 %s %s -> %s（%s）\n", plugin.pkg, plugin.from, target, command.manual)
		code, err := runAutoUpdateCommandSync(command, deps.pluginInstallTimeout(), a.Stdout, a.Stderr)
		if err != nil {
			failed = append(failed, plugin.pkg)
			fmt.Fprintf(a.Stderr, "! %s: %v\n", plugin.pkg, err)
			continue
		}
		if code != 0 {
			failed = append(failed, plugin.pkg)
			fmt.Fprintf(a.Stderr, "! %s: npx 退出 %d（输出见上）\n", plugin.pkg, code)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("有宿主插件未能升到 %s：%s", target, strings.Join(failed, "、"))
	}
	return nil
}

// runAutoUpdateCommandSync 等子进程跑完并透传 stdout / stderr；退出码单独返回。
// 「没能启动」与「超过 timeout 被终止」是 error，非零退出不是。子进程带
// SPECRUNE_AUTO_UPDATE=0：安装器内部调 CLI 刷技能，不能再触发一条跟随链。
//
// WaitDelay 兜住 Windows 的已知限制：npx 是经 cmd.exe 拉起的 .cmd，超时只能杀掉
// cmd.exe，它下面的 node 可能还在跑并握着输出管道；不给宽限的话 Run 会一直等到
// 那个 node 自己退出，前台 upgrade 的超时就名存实亡。残留的 node 本身无法在这里回收。
func runAutoUpdateCommandSync(command autoUpdateCommand, timeout time.Duration, stdout, stderr io.Writer) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := command.execCmdContext(ctx)
	cmd.Dir = command.dir
	cmd.Env = autoUpdateChildEnv()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = npxWaitGrace
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return -1, fmt.Errorf("超过 %s 未结束，已终止", timeout)
		}
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			return exitErr.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}
