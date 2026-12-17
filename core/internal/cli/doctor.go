package cli

import (
	"fmt"
	"os"
	"strings"

	"specrune/internal/specrune"
)

// cmdDoctor 实现 `specrune doctor`（req:codex-host#codex-scope-assets）：research 报告
// 证据卡与 manifest 引用的 core 校验；--fix 对无卡报告自动补
// INCONCLUSIVE 卡。
func (a *App) cmdDoctor(args []string) error {
	flags := parseArgs(args, "json", "fix")
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.doctorHelp()
		return nil
	}
	// doctor 本身是显式命令：即使 .specrune/ 不存在也要能回答「为什么这个
	// 目录没有自动激活」，所以不走 requireRepo。
	root := a.repoRoot(flags)
	res, derr := specrune.Doctor(root, flags.boolFlag("fix"))
	if derr != nil {
		return derr
	}
	// 共享 CLI：插件包不再自带二进制，五个宿主的 hook / 注入路径 / 状态 cliPath
	// 都该指向同一份。这里只报告当前进程的身份（信息行），一致性由
	// DoctorSharedCLI 在宿主记录之间比对——拿进程路径去比会在 npm 全局安装下
	// 处处假阳性（进程是平台二进制，记录是启动器 shim）。
	if exe, err := os.Executable(); err == nil {
		res.SharedCLI = exe
		res.SharedCLIVersion = a.Version
	}
	specrune.DoctorSharedCLI(root, &res)
	// doctor 是显式命令，可以在非项目目录运行；项目版本只在 .version 存在时比较。
	projectVersion := specrune.ReadProjectVersion(root)
	if projectVersion != "" && a.Version != "" &&
		!specrune.IsPlaceholderVersion(a.Version) && !specrune.IsPlaceholderVersion(projectVersion) &&
		projectVersion != a.Version {
		res.Warnings = append(res.Warnings, fmt.Sprintf(
			"项目 .specrune/.version=%s 与当前 CLI=%s 不一致；运行 specrune update 对齐",
			projectVersion, a.Version))
	}
	// 退出码与输出形态无关（req:task-validate-contract#house-rule-exit-code，与 task validate 同款）：errors>0=1，
	// 仅 warnings=0——无卡旧格式合法（req:codex-host#codex-scope-assets）。
	code := 0
	if !res.OK() {
		code = 1
	}
	if flags.boolFlag("json") {
		if err := a.printJSON(map[string]any{"ok": res.OK(), "disabled": res.Disabled, "disabledReason": res.DisabledReason, "installChannel": res.InstallChannel, "skillsScopes": res.SkillsScopes, "protocol": specrune.ProtocolVersion, "version": a.Version, "projectVersion": projectVersion, "sharedCli": res.SharedCLI, "sharedCliVersion": res.SharedCLIVersion, "promptSurface": res.PromptSurface, "errors": res.Errors, "warnings": res.Warnings, "fixed": res.Fixed}); err != nil {
			return err
		}
		if code != 0 {
			return &silentExit{code: code}
		}
		return nil
	}
	u := a.ui()
	u.Printf("安装渠道: %s\n", res.InstallChannel)
	if res.SharedCLI != "" {
		u.Printf("共享 CLI: %s（%s）\n", res.SharedCLI, res.SharedCLIVersion)
	}
	if projectVersion != "" {
		u.Printf("项目版本: %s\n", projectVersion)
	}
	if res.Disabled {
		u.Println(u.WarnText("项目未激活: " + res.DisabledReason + "。"))
		u.Println("  自动注入与宿主插件已禁用；显式 CLI 命令（task / context / session）不受影响。")
		return nil
	}
	if len(res.SkillsScopes) > 0 {
		u.Printf("技能 scope: %s\n", strings.Join(res.SkillsScopes, ", "))
	} else {
		u.Println("技能 scope: 未安装")
	}
	if res.PromptSurface != nil {
		fmt.Fprintln(a.Stdout, specrune.FormatPromptSurface(res.PromptSurface))
	}
	if code == 0 && len(res.Warnings) == 0 && len(res.Fixed) == 0 {
		u.OK("", "校验通过")
		return nil
	}
	if len(res.Errors) > 0 {
		u.Println(u.Danger(fmt.Sprintf("发现 %d 个问题:", len(res.Errors))))
		for _, e := range res.Errors {
			fmt.Fprintln(a.Stdout, "  - "+e)
		}
	}
	if len(res.Warnings) > 0 {
		u.Println(u.WarnText(fmt.Sprintf("%d 个警告（不拦退出码）:", len(res.Warnings))))
		for _, w := range res.Warnings {
			fmt.Fprintln(a.Stdout, "  - "+w)
		}
	}
	if len(res.Fixed) > 0 {
		// Fixed 现在同时收「补的证据卡」与「删的旧宿主文件」；写死成「补卡」
		// 会让删了 7 个旧插件文件的 doctor 谎报补了 7 张卡。
		u.OKf("已自动修复 %d 项:", len(res.Fixed))
		for _, f := range res.Fixed {
			fmt.Fprintln(a.Stdout, "  - "+f)
		}
	}
	if code != 0 {
		return &silentExit{code: code}
	}
	return nil
}

func (a *App) doctorHelp() {
	fmt.Fprint(a.Stdout, `specrune doctor — research 证据卡与 manifest 引用校验（req:codex-host#codex-scope-assets）

用法:
  specrune doctor [--json] [--fix]

校验全部活跃任务：implement/check 清单引用悬空、research 报告证据卡
（状态三值/revision/来源悬空）。--fix 只往保守方向补：无卡报告自动加
INCONCLUSIVE 卡（来源恒空，机器不编造）。archive/ 豁免。
项目未激活时（缺 .specrune/ 或根目录存在 .specrune-disabled）只报告
禁用状态与原因，不做任务/技能检查。
另校验安装物：.agents/skills/*/SKILL.md frontmatter（name 正则、
description 非空、未加引号 ': ' 冒号陷阱）与共享资产包漂移——
挑剔 frontmatter 的宿主解析器会静默丢弃坏技能，doctor 一跑即知。
报告受管技能 scope（global / project）与清单缺失/漂移，并打印提示面体量
（面包屑各状态正文、受管技能 SKILL.md、规范树；--json 字段 promptSurface）；项目 .claude/skills
或 .pi/skills 里残留的 specrune-spec-bootstrap 旧副本只告警——update 会清理
未改动的副本，改过的保留。
已安装 Codex 时，静态检查 .codex/hooks.json 的注册、matcher 模板漂移与
当前 PATH 的 specrune；无 tasks 目录也检查。--fix 不修改 Codex 安装物。
项目级旧宿主插件（OpenCode 的 .opencode/plugins/specrune.ts、Pi 的
.pi/extensions/specrune/index.ts、agents / prompts，以及 Claude Code 的
.claude/agents、commands、skills）也会报告；--fix 只删除与当前 Go embed 模板
哈希一致的文件，改过的保留并告警。Pi 的 .pi/settings.json 与 Claude 的
.claude/settings.json 走键级擦除，只摘本工具条目、保留用户其它配置；非法
JSON 不动文件。
哈希基准改为插件包自带的 legacy 清单。
不执行 Hook，不验证版本兼容或宿主 PATH、信任/启用状态；请在 Codex /hooks
审阅并信任当前定义。
退出码：errors>0 为 1，仅 warnings 为 0。
`)
}
