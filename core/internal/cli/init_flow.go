package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"specrune/internal/specrune"
)

// =============================================================================
// init 的交互助手
// =============================================================================
//
// 这里的函数只服务 `specrune init` 的交互语义（req:scope#what-is-in-scope）：开发者姓名询问、
// monorepo 探测清单、重初始化菜单。全部通过 stdinInteractive 把关，非交互
// 环境下调用方根本不该走到这里——走到也只会得到空输入与安全回退。

// initializedWithTasks 判断项目是否「已初始化且任务目录非空」。
//
// 任务目录为空只用来决定菜单交互：任务目录非空（项目确实在用）才值得弹
// 菜单，空目录直接走完整流程。它不再是「中断恢复」的判据——引导任务只在
// 首次 init 创建（见 EnsureInitTasks），任务目录为空无法区分中断与已归档。
// 判据与任务读取侧一致：只数「任务目录」，.gitkeep 与 archive/ 不算。
func (a *App) initializedWithTasks(root string) bool {
	if _, err := os.Stat(filepath.Join(root, specrune.DirWorkflow, specrune.FileWorkflowMD)); err != nil {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(root, specrune.DirWorkflow, specrune.DirTasks))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != specrune.DirArchive {
			return true
		}
	}
	return false
}

// askDeveloperName 交互询问开发者姓名，必答（空输入重问）。
//
// `git config user.name` 作为回车默认建议而非静默采用：上游检测到就直接
// 用，但共享机器的全局配置经常不是本项目身份，写错会静默进 .developer 与
// workspace 目录，事后改起来要动好几处。可见的默认值两全。
func (a *App) askDeveloperName() (string, error) {
	return a.askDeveloperNameSuggested(gitUserName(a.Cwd))
}

// askDeveloperNameSuggested 是可注入建议名的实现体，拆出来是为了测试不依赖
// 机器上的真实 git 全局配置。
func (a *App) askDeveloperNameSuggested(suggestion string) (string, error) {
	reader := bufio.NewReader(a.Stdin)
	for {
		prompt := "你的名字（写入 .developer 与 workspace 目录）"
		if suggestion != "" {
			prompt += fmt.Sprintf("，回车用「%s」", suggestion)
		}
		fmt.Fprintf(a.Stdout, "%s: ", prompt)
		line, err := reader.ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			// EOF / Ctrl+D：拿不到有效输入就失败，不编一个名字。
			return "", fmt.Errorf("名字必答（拿不到输入）。请传 --developer <名字> 或设置 %s。",
				specrune.EnvDeveloper)
		}
		name := strings.TrimSpace(line)
		if name == "" && suggestion != "" {
			name = suggestion
		}
		if name != "" {
			return name, nil
		}
		fmt.Fprintln(a.Stdout, "名字不能为空。")
	}
}

// gitUserName 返回 `git config user.name`（含 local 与 global），拿不到返回空串。
func gitUserName(dir string) string {
	_, out, err := specrune.RunGit([]string{"config", "user.name"}, dir)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// detectedPackage 是探测结果排序展示用的一条（name, path）。
type detectedPackage struct {
	name string
	path string
}

// sortedDetectedPackages 把 name→path 的探测结果转成按 path 排序的切片，
// 保证展示顺序稳定。
func sortedDetectedPackages(m map[string]string) []detectedPackage {
	out := make([]detectedPackage, 0, len(m))
	for n, p := range m {
		out = append(out, detectedPackage{name: n, path: p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}

// reinitAddPlatforms 是重初始化菜单的「补装平台」动作：弹既有平台勾选框，
// 用选中的平台重跑 InitProject（幂等——已有文件跳过，只补新平台的落盘）。
func (a *App) reinitAddPlatforms(root string) error {
	picked, err := a.pickPlatforms()
	if err != nil {
		return err
	}
	if len(picked) == 0 {
		picked = []string{"none"} // 全不勾 = 显式跳过，scaffold 会打警告
	}
	dev := specrune.Developer(root)
	if dev == "" {
		if dev, err = a.askDeveloperName(); err != nil {
			return err
		}
	}
	return a.runInit(root, specrune.InitParams{Developer: dev, Platforms: picked}, false)
}

// reinitAddDeveloper 是重初始化菜单的「重设本机开发者身份」动作。
//
// 上游对应 init_developer.py：无条件覆写本 checkout 的身份。这里通过
// OverwriteDeveloper 只豁免 `.developer` 一个文件的跳过规则；平台布局沿用
// 已配置的（重设身份不该顺手改平台），没有已配置平台时显式 none。
func (a *App) reinitAddDeveloper(root string) error {
	dev, err := a.askDeveloperName()
	if err != nil {
		return err
	}
	var platforms []string
	configured := specrune.ConfiguredPlatforms(root)
	for _, p := range specrune.PlatformIDs() {
		// 旧项目里可能还留着 opencode / pi / dsh / claude / codex 清单条目；重设身份
		// 不该顺手把已迁移的项目级插件再写回来——dsh 的 Install 现在只会返回弃用错误，
		// 带上去会让整个重设身份失败；claude 与 codex 的 Install 虽保留旧行为到 P5，
		// 但 CLI 入口已弃用，重设身份不该成为一条隐式回写通道。
		if p == "opencode" || p == "pi" || p == "dsh" || p == "claude" || p == "codex" {
			continue
		}
		if configured[p] {
			platforms = append(platforms, p)
		}
	}
	if len(platforms) == 0 {
		platforms = []string{"none"}
	}
	return a.runInit(root, specrune.InitParams{
		Developer:          dev,
		Platforms:          platforms,
		OverwriteDeveloper: true,
	}, false)
}
