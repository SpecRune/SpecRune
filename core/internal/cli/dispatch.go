package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"specrune/internal/trellis"
)

// dispatch.go 实现 `specrune dispatch`（req:injection-chain#research-package-priority）：为一次 research
// 派发落底单——core 记「塞给调查员什么」，与 req:cli-commands#option-registration-background 登记表（调查员自报
// 「翻了什么」）构成两本账。

// dispatchSlugRe 与 trellis 层同款（req:injection-chain#research-package-priority）：CLI 侧先报用法错（退出码 2），
// trellis 层的校验是写穿防御，两侧同集不同责。
var dispatchSlugRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (a *App) cmdDispatch(args []string) error {
	flags := parseArgs(args)
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.dispatchHelp()
		return nil
	}
	slug := flags.arg(0)
	if slug == "" {
		return usagef("用法: specrune dispatch <slug> [--task <ref>] [--package <pkg,...>]\n  slug 是这次调查的名字（与报告文件名同源），例如: specrune dispatch auth-flow")
	}
	if !dispatchSlugRe.MatchString(slug) {
		return usagef("slug %q 含非法字符（合法集：字母/数字/./_/-）", slug)
	}
	// 用法分支全跑完再谈环境（req:backend/cli-command-surface#package-symmetry）。
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskRef := flags.flag("task")
	if taskRef == "" {
		// 与 context compile 同链（req:injection-chain#research-package-priority）：先解析会话身份再查活跃任务。
		// contextKey 来自环境探测（如 CLAUDE_CODE_SESSION_ID），传空串
		// 等于放弃 session 绑定——「task current 有任务、dispatch 却要
		// --task」正是这么来的。
		_, contextKey, err := a.session(flags)
		if err != nil {
			return err
		}
		active := trellis.ResolveActiveTask(root, contextKey)
		taskRef = active.TaskRef
	}
	// 无任务是用法错而不是环境错：底单的价值在于与任务 research/ 对账，
	// 没有任务无从对账（req:injection-chain#research-package-priority），用户要做的是给 --task 或先 task start。
	if taskRef == "" {
		return usagef("没有活跃任务，无法落派发底单。\n  先 specrune task start <task> 绑定任务，或用 --task <ref> 显式指定。")
	}
	rec, derr := trellis.Dispatch(root, taskRef, slug, splitPackageFlag(flags.flag("package")))
	if derr != nil {
		return derr
	}
	for _, w := range rec.Warnings {
		fmt.Fprintf(a.Stderr, "警告: %s\n", w)
	}
	fmt.Fprintf(a.Stdout, "底单已落: %s（进 %d 条 | %s）\n",
		rec.Path, len(rec.Context.Entries), dropSummary(rec.Context.Dropped))
	return nil
}

// splitPackageFlag 解析 --package 的逗号分隔声明（req:injection-chain#research-package-priority）：空串返回 nil，
// 「a, b」按段 trim。两本账由调用方对称传参保证（compile --package 与
// dispatch --package 同 flag 同语义），这里不做包名校验——校验与告警
// 在 CompileContext（拼错的进 Warnings，不静默）。
func splitPackageFlag(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	var out []string
	for _, seg := range strings.Split(v, ",") {
		if name := strings.TrimSpace(seg); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// dropSummary 把 Dropped 账汇总成一行（req:injection-chain#research-package-priority）：不再逐条刷屏——按 spec
// 包路径前缀统计「仅索引行」的分布，人读就看这一行；逐条明细在底单
// JSON 与快照里，机器可查。非 spec 包的落单（路径打错等）按 basename
// 计入 other。
func dropSummary(dropped []trellis.DispatchDrop) string {
	if len(dropped) == 0 {
		return "无裁剪"
	}
	const prefix = trellis.DirWorkflow + "/" + trellis.DirSpec + "/"
	var other int
	counts := map[string]int{}
	var order []string
	for _, d := range dropped {
		pkg := ""
		if rest, ok := strings.CutPrefix(d.File, prefix); ok {
			if i := strings.IndexByte(rest, '/'); i > 0 {
				pkg = rest[:i]
			}
		}
		if pkg == "" {
			other++
			continue
		}
		if counts[pkg] == 0 {
			order = append(order, pkg)
		}
		counts[pkg]++
	}
	sort.Strings(order)
	parts := make([]string, 0, len(order)+1)
	for _, pkg := range order {
		parts = append(parts, fmt.Sprintf("%s %d", pkg, counts[pkg]))
	}
	if other > 0 {
		parts = append(parts, fmt.Sprintf("其他 %d", other))
	}
	return fmt.Sprintf("仅索引行 %d 条: %s", len(dropped), strings.Join(parts, "/"))
}

func (a *App) dispatchHelp() {
	fmt.Fprint(a.Stdout, `specrune dispatch — research 派发底单（req:injection-chain#research-package-priority）

用法:
  specrune dispatch <slug> [--task <ref>] [--package <pkg,...>]

为一次 research 派发落底单：core 记录塞给调查员的完整输入清单
（一次真实编译的实际条目 + git rev），落 .specrune/tasks/<task>/.dispatch/
<slug>.json。与报告头部的证据卡（req:cli-commands#option-registration-background 调查员自报）构成两本账。
同 slug 重复派发覆盖前单。

--package 声明主题优先包（req:injection-chain#research-package-priority）：这些包在装配轮转中吞吐×2，与
specrune context compile --role research --package 同 flag 同语义
（两本账对称传参）。slug 的分隔段恰为包名时自动提升（如
desktop-remote-terminal → desktop）。拼错的包名 stderr 告警并忽略。
`)
}
