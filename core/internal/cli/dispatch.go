package cli

import (
	"fmt"
	"regexp"

	"specrune/internal/trellis"
)

// dispatch.go 实现 `specrune dispatch`（需求规格 §50）：为一次 research
// 派发落底单——core 记「塞给调查员什么」，与 §47.1 登记表（调查员自报
// 「翻了什么」）构成两本账。

// dispatchSlugRe 与 trellis 层同款（§50.1）：CLI 侧先报用法错（退出码 2），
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
		return usagef("用法: specrune dispatch <slug> [--task <ref>]\n  slug 是这次调查的名字（与报告文件名同源），例如: specrune dispatch auth-flow")
	}
	if !dispatchSlugRe.MatchString(slug) {
		return usagef("slug %q 含非法字符（合法集：字母/数字/./_/-）", slug)
	}
	// 用法分支全跑完再谈环境（cli-command-surface.md §13）。
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskRef := flags.flag("task")
	if taskRef == "" {
		// 与 context compile 同链（§50.1）：先解析会话身份再查活跃任务。
		// contextKey 来自环境探测（如 CLAUDE_CODE_SESSION_ID），传空串
		// 等于放弃 session 绑定——「task current 有任务、dispatch 却要
		// --task」正是这么来的。
		_, contextKey := a.session(flags)
		active := trellis.ResolveActiveTask(root, contextKey)
		taskRef = active.TaskRef
	}
	// 无任务是用法错而不是环境错：底单的价值在于与任务 research/ 对账，
	// 没有任务无从对账（§50.1），用户要做的是给 --task 或先 task start。
	if taskRef == "" {
		return usagef("没有活跃任务，无法落派发底单。\n  先 specrune task start <task> 绑定任务，或用 --task <ref> 显式指定。")
	}
	path, derr := trellis.Dispatch(root, taskRef, slug)
	if derr != nil {
		return derr
	}
	fmt.Fprintf(a.Stdout, "%s\n", path)
	return nil
}

func (a *App) dispatchHelp() {
	fmt.Fprint(a.Stdout, `specrune dispatch — research 派发底单（需求规格 §50）

用法:
  specrune dispatch <slug> [--task <ref>]

为一次 research 派发落底单：core 记录塞给调查员的完整输入清单
（一次真实编译的实际条目 + git rev），落 .trellis/tasks/<task>/.dispatch/
<slug>.json。与报告头部的证据卡（§47.1 调查员自报）构成两本账。
同 slug 重复派发覆盖前单。
`)
}
