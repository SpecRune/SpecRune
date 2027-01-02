package cli

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/specrune"
	"specrune/internal/task"
)

// dispatch.go 实现 `specrune dispatch`（req:injection-chain#research-package-priority）：为一次 research
// 派发落底单——core 记「塞给调查员什么」，与 req:cli-commands#option-registration-background 登记表（调查员自报
// 「翻了什么」）构成两本账。

// dispatchSlugRe 与 specrune 层同款（req:injection-chain#research-package-priority）：CLI 侧先报用法错（退出码 2），
// specrune 层的校验是写穿防御，两侧同集不同责。
var dispatchSlugRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (a *App) cmdDispatch(args []string) error {
	flags := parseArgs(args, "codex")
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.dispatchHelp()
		return nil
	}
	slug := flags.arg(0)
	if slug == "" {
		return usagef("用法: specrune dispatch <slug> [--codex] [--task <ref>] [--package <pkg,...>]\n  slug 是这次调查的名字（与报告文件名同源），例如: specrune dispatch auth-flow")
	}
	if !dispatchSlugRe.MatchString(slug) {
		return usagef("slug %q 含非法字符（合法集：字母/数字/./_/-）", slug)
	}
	// 用法分支全跑完再谈环境（req:core/package-symmetry#package-symmetry）。
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskRef := flags.flag("task")
	platform, contextKey, sessionErr := a.session(flags)
	strict := flags.boolFlag("codex") || platform == "codex"
	// ResolveSession 在冲突时返回空平台，不能据此放过 Codex 的显式任务。
	// 成功的非 Codex 显式覆盖仍遵循原身份优先级；非 Codex 显式任务也
	// 保留从前不要求会话身份的路径（req:codex-host#codex-dispatch-consistency）。
	if sessionErr != nil && (strict || strings.TrimSpace(os.Getenv("CODEX_THREAD_ID")) != "" || taskRef == "") {
		return fmt.Errorf("%w；当前任务无法确认，目标任务=%q", sessionErr, taskRef)
	}
	if strict {
		taskRef, err = codexDispatchTask(root, platform, contextKey, taskRef)
		if err != nil {
			return err
		}
	} else if taskRef == "" {
		active := specrune.ResolveActiveTask(root, contextKey)
		taskRef = active.TaskRef
	}
	// 无任务是用法错而不是环境错：底单的价值在于与任务 research/ 对账，
	// 没有任务无从对账（req:injection-chain#research-package-priority），用户要做的是给 --task 或先 task start。
	if taskRef == "" {
		return usagef("没有活跃任务，无法落派发底单。\n  先 specrune task start <task> 绑定任务，或用 --task <ref> 显式指定。")
	}
	rec, derr := specrune.Dispatch(root, taskRef, slug, splitPackageFlag(flags.flag("package")))
	if derr != nil {
		return derr
	}
	for _, w := range rec.Warnings {
		fmt.Fprintf(a.Stderr, "警告: %s\n", w)
	}
	fmt.Fprintf(a.Stdout, "底单已落: %s（导航 %d 条 | %s）\n",
		rec.Path, len(rec.Context.Entries), dropSummary(rec.Context.Dropped))
	return nil
}

// codexDispatchTask finishes all identity/path checks before Dispatch can compile
// or write a snapshot. It never changes the coordinator's binding or task state.
func codexDispatchTask(root, platform, contextKey, target string) (string, error) {
	current := "（无法确认）"
	fail := func(reason string) (string, error) {
		return "", fmt.Errorf("派发已停止（Codex）：%s；当前任务=%q，目标任务=%q。\n  请由协调会话确认身份与任务，必要时显式执行 specrune task start <task> 切换；task start 会激活任务并可能推进状态，请勿将规划研究自动推进到实现。", reason, current, target)
	}
	if platform != "codex" || !strings.HasPrefix(contextKey, "codex_") || contextKey == "codex_" {
		return fail("需要可确认的 Codex 会话身份（--context-key codex_<id> 或当前 Codex 原生身份）")
	}
	active := specrune.ResolveActiveTask(root, contextKey)
	current = active.TaskRef
	if strings.TrimSpace(target) == "" {
		target = current
	}
	if current == "" {
		return fail("当前会话没有绑定任务")
	}
	if active.Stale {
		return fail("当前绑定任务已失效")
	}
	currentDir, currentInfo, err := dispatchTaskDirectory(root, current)
	if err != nil {
		return fail("当前任务无效：" + err.Error())
	}
	_, targetInfo, err := dispatchTaskDirectory(root, target)
	if err != nil {
		return fail("目标任务无效：" + err.Error())
	}
	if !os.SameFile(currentInfo, targetInfo) {
		return fail("目标任务与当前绑定任务不一致")
	}
	return currentDir, nil
}

func dispatchTaskDirectory(root, ref string) (string, os.FileInfo, error) {
	dir, err := task.ResolveTaskDir(ref, root)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("不是任务目录：%s", dir)
	}
	ti, err := task.LoadTask(dir)
	if err != nil {
		return "", nil, err
	}
	// Status defaults to "unknown" when the field is missing. Inspect the raw
	// field instead; the read contract still allows legacy and custom statuses.
	status := ""
	if ti != nil {
		status, _ = ti.Raw["status"].(string)
	}
	if strings.TrimSpace(status) == "" {
		return "", nil, fmt.Errorf("task.json 缺失或状态无效：%s", dir)
	}
	return dir, info, nil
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
	for seg := range strings.SplitSeq(v, ",") {
		if name := strings.TrimSpace(seg); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// dropSummary 把 Dropped 账汇总成一行（req:injection-chain#research-package-priority）：不再逐条刷屏——按 spec
// 包路径前缀统计未交付导航的分布，人读就看这一行；逐条明细在底单
// JSON 与快照里，机器可查。非 spec 包的落单（路径打错等）按 basename
// 计入 other。
func dropSummary(dropped []specrune.DispatchDrop) string {
	if len(dropped) == 0 {
		return "无裁剪"
	}
	const prefix = disk.DirWorkflow + "/" + disk.DirSpec + "/"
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
	label := "仅索引行"
	if dropped[0].Kind == specrune.EntryKindNavigation {
		label = "导航未交付"
	}
	return fmt.Sprintf("%s %d 条: %s", label, len(dropped), strings.Join(parts, "/"))
}

func (a *App) dispatchHelp() {
	fmt.Fprint(a.Stdout, `specrune dispatch — research 派发底单（req:injection-chain#research-package-priority）

用法:
  specrune dispatch <slug> [--codex] [--task <ref>] [--package <pkg,...>]

为一次 research 派发落底单：core 记录塞给调查员的完整输入清单
（一次真实编译的实际条目 + git rev），落 .specrune/tasks/<task>/.dispatch/
<slug>.json。与报告头部的证据卡（req:cli-commands#option-registration-background 调查员自报）构成两本账。
同 slug 重复派发覆盖前单。

--codex 要求有效 Codex 会话及绑定任务，只能为同一任务派发；已识别 Codex
会话自动执行该检查。--task 不得跨任务，失败不写底单或快照、不修改绑定。
需要切换时由协调会话显式执行 task start；该命令会激活任务并可能推进状态。

--package 声明主题优先包（req:injection-chain#research-package-priority）：这些包在装配轮转中吞吐×2，与
specrune context compile --role research --package 同 flag 同语义
（两本账对称传参）。slug 的分隔段恰为包名时自动提升（如
api-remote-terminal → api）。拼错的包名 stderr 告警并忽略。
`)
}
