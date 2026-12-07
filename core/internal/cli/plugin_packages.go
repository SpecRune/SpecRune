package cli

import (
	"maps"
	"slices"
)

const (
	// npxMissingHint 是找不到 npx 时写进日志与状态文件的原因。npx 随 Node.js 自带，
	// 用户的处置是装 Node，不是找路径。
	npxMissingHint = "找不到 npx（需要 Node.js）"
	// unknownPluginReason 对应 `.state/plugins/` 下名单外的 adapter。
	unknownPluginReason = "不是已知宿主，跳过"
)

// 宿主 adapter → npm 包名。这是 Go 侧唯一认得的宿主名单：`.specrune/.state/plugins/`
// 下的状态文件在项目目录内、内容不可信，只有名单内的 adapter 才会被拼进 npx 命令；
// 其余一律跳过。dsh 的包名带 `-host` 后缀，与其余四个不同构，所以用表而不是拼接。
var pluginPackages = map[string]string{
	"claude":   "specrune-claude",
	"codex":    "specrune-codex",
	"dsh":      "specrune-dsh-host",
	"opencode": "specrune-opencode",
	"pi":       "specrune-pi",
}

// pluginPackageName 给出 adapter 对应的 npm 包名；名单外返回 false。
func pluginPackageName(adapter string) (string, bool) {
	pkg, ok := pluginPackages[adapter]
	return pkg, ok
}

// pluginPackageNames 把白名单里的包名按字典序列出，给帮助文案用：文案里的包名
// 清单只从这张表出，dsh 的 -host 后缀不再靠谁凭记忆抄对。
func pluginPackageNames() []string {
	return slices.Sorted(maps.Values(pluginPackages))
}

// manualNpxInstall 是写进状态文件与提示里的手工命令：取用契约的唯一形态
// `npx --yes <包名>@<版本> <子命令>`（req:npm/npm-distribution#install-awareness）。
// --yes 必须显式带上，脱离终端时 npx 没有 stdin 可问。
func manualNpxInstall(pkg, version, repoRoot string) string {
	return "npx --yes " + pkg + "@" + version + " install --scope project --dir " + quoteDisplayArg(repoRoot)
}

// npxInstallArgs 是 npx 装插件的真实参数：旗标在位置参数之前。
func npxInstallArgs(pkg, version, repoRoot string) []string {
	return []string{"--yes", pkg + "@" + version, "install", "--scope", "project", "--dir", repoRoot}
}

// npxInstallCommand 组一条经 npx 重装宿主插件的命令，后台跟随链与 `specrune upgrade`
// 共用，保证两条路径跑的是同一句话。
func npxInstallCommand(adapter, pkg, version, repoRoot string, npx autoUpdateInstaller) autoUpdateCommand {
	return autoUpdateCommand{
		adapter: adapter,
		path:    npx.path,
		viaCmd:  npx.viaCmd,
		args:    npxInstallArgs(pkg, version, repoRoot),
		dir:     repoRoot,
		manual:  manualNpxInstall(pkg, version, repoRoot),
	}
}
