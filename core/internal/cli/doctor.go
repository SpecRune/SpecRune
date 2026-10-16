package cli

import (
	"fmt"

	"specrune/internal/trellis"
)

// cmdDoctor 实现 `specrune doctor`（req:subagents#codex-host-integration）：research 报告
// 证据卡与 manifest 引用的 core 校验；--fix 对无卡报告自动补
// INCONCLUSIVE 卡。
func (a *App) cmdDoctor(args []string) error {
	flags := parseArgs(args, "json", "fix")
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.doctorHelp()
		return nil
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	res, derr := trellis.Doctor(root, flags.boolFlag("fix"))
	if derr != nil {
		return derr
	}
	// 退出码与输出形态无关（req:cli-contract#house-rule-exit-code，与 task validate 同款）：errors>0=1，
	// 仅 warnings=0——无卡旧格式合法（req:subagents#codex-scope-assets）。
	code := 0
	if !res.OK() {
		code = 1
	}
	if flags.boolFlag("json") {
		if err := a.printJSON(map[string]any{"ok": res.OK(), "errors": res.Errors, "warnings": res.Warnings, "fixed": res.Fixed}); err != nil {
			return err
		}
		if code != 0 {
			return &silentExit{code: code}
		}
		return nil
	}
	u := a.ui()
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
		u.OKf("已自动补卡 %d 份:", len(res.Fixed))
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
	fmt.Fprint(a.Stdout, `specrune doctor — research 证据卡与 manifest 引用校验（req:subagents#codex-host-integration）

用法:
  specrune doctor [--json] [--fix]

校验全部活跃任务：implement/check 清单引用悬空、research 报告证据卡
（状态三值/revision/来源悬空）。--fix 只往保守方向补：无卡报告自动加
INCONCLUSIVE 卡（来源恒空，机器不编造）。archive/ 豁免。
另校验安装物：.agents/skills/*/SKILL.md frontmatter（name 正则、
description 非空、未加引号 ': ' 冒号陷阱）与共享资产包漂移——
挑剔 frontmatter 的宿主解析器会静默丢弃坏技能，doctor 一跑即知。
退出码：errors>0 为 1，仅 warnings 为 0。
`)
}
