package cli

import (
	"fmt"
	"strings"

	"specrune/internal/ipc"
	"specrune/internal/trellis"
)

// cmdContext 输出会话上下文。
//
// 这是上游 `get_context.py` 的等价物：会话启动时由钩子调用，把
// 「我是谁、仓库在哪、任务长什么样」一次性交给模型。
func (a *App) cmdContext(args []string) error {
	flags := parseArgs(args, "json")
	mode := flags.flag("mode")
	if mode == "" {
		mode = "default"
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	platform, contextKey := a.session(flags)

	var res ipc.SessionContextResult
	err = a.call(ipc.MethodSessionContext, map[string]any{
		"repoRoot": root, "mode": mode, "step": flags.flag("step"),
		"platform": platform, "contextKey": contextKey, "wantJson": flags.boolFlag("json"),
	}, &res, func() error {
		return localSessionContext(root, mode, flags.flag("step"), contextKey, flags.boolFlag("json"), &res)
	})
	if err != nil {
		return err
	}

	if flags.boolFlag("json") {
		if res.JSON != nil {
			return a.printJSON(res.JSON)
		}
		return a.printJSON(res)
	}

	text := res.Text
	if mode == "phase" && res.Text == "" {
		text = "（workflow.md 里找不到该步骤）"
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	_, werr := fmt.Fprint(a.Stdout, text)
	return werr
}

func localSessionContext(root, mode, step, contextKey string, wantJSON bool, res *ipc.SessionContextResult) error {
	cfg, err := trellis.LoadConfig(root)
	if err != nil {
		return err
	}
	ctx, err := trellis.BuildSessionContext(root, contextKey)
	if err != nil {
		return err
	}
	res.Mode, res.Source, res.Status = mode, ctx.Source, ctx.Status

	switch mode {
	case "record":
		tasks, _ := trellis.IterActiveTasks(trellis.TasksDir(root))
		res.Text = trellis.RenderRecordModeText(ctx, trellis.StatusMap(tasks))
	case "packages":
		res.Text = trellis.GetPackagesText(root, cfg)
	case "phase":
		w, werr := trellis.LoadWorkflow(root)
		if werr != nil {
			return fmt.Errorf("读取 workflow.md 失败: %w", werr)
		}
		if step != "" {
			res.Text = w.Step(step)
		} else {
			res.Text = w.PhaseIndex()
		}
	default:
		res.Text = trellis.RenderSessionText(ctx, cfg)
	}
	if wantJSON {
		res.JSON = ctx
	}
	return nil
}

// cmdInject 输出逐轮状态面包屑。
//
// 钩子每轮调用一次，所以它必须**极快且无副作用**：它只读会话指针与
// workflow.md，然后拼出一个状态块。任何一次写入都会让「只是问一句话」
// 变成一次磁盘修改。
func (a *App) cmdInject(args []string) error {
	flags := parseArgs(args, "json", "quiet")
	root := a.repoRoot(flags)
	// 静默模式：不是在项目里就什么都不输出。
	// 钩子被全局注册时会在任意目录触发，此时打一行错误到 stderr
	// 只会污染用户的终端。
	if info, err := statDir(trellis.WorkflowDir(root)); err != nil || !info {
		if flags.boolFlag("quiet") {
			return nil
		}
		return fmt.Errorf("当前目录不是一个 SpecRune 项目：%s 不存在", trellis.WorkflowDir(root))
	}

	platform, contextKey := a.session(flags)
	prompt := flags.flag("prompt")

	var res ipc.WorkflowStateResult
	err := a.call(ipc.MethodWorkflowState, map[string]any{
		"repoRoot": root, "contextKey": contextKey, "platform": platform, "prompt": prompt,
	}, &res, func() error {
		return localWorkflowState(root, contextKey, platform, prompt, &res)
	})
	if err != nil {
		if flags.boolFlag("quiet") {
			return nil
		}
		return err
	}

	if flags.boolFlag("json") {
		return a.printJSON(res)
	}
	if res.Skipped || res.Block == "" {
		return nil
	}
	_, werr := fmt.Fprintln(a.Stdout, res.Block)
	return werr
}

func localWorkflowState(root, contextKey, platform, prompt string, res *ipc.WorkflowStateResult) error {
	cfg, err := trellis.LoadConfig(root)
	if err != nil {
		return err
	}
	active := trellis.ResolveActiveTask(root, contextKey)
	res.Status = trellis.DeriveWorkflowStatus(active)

	if keyword := cfg.PromptInjectionSkipKeyword(); keyword != "" &&
		trellis.ShouldSkipBreadcrumb(prompt, keyword) {
		res.Skipped = true
		res.Reason = "提示里包含跳过关键字 " + keyword
		return nil
	}

	w, err := trellis.LoadWorkflow(root)
	if err != nil {
		// workflow.md 缺失时退化成纯状态标记，而不是让整条注入链断掉：
		// 一个「没有面包屑」的会话会静默失去任务上下文，而原因只在
		// 一条没人看的 stderr 里。
		res.Block = fmt.Sprintf("[workflow-state:%s]", res.Status)
		res.Reason = "workflow.md 不存在，已退化为纯状态标记"
		return nil
	}
	block, ok := trellis.BuildBreadcrumb(w, trellis.BreadcrumbInput{
		TaskID:   active.BreadcrumbID(root),
		Status:   res.Status,
		Source:   active.Describe(),
		Platform: platform,
	}, cfg)
	if !ok {
		res.Reason = "workflow.md 里没有该状态的标记块"
		return nil
	}
	res.Block = block
	return nil
}

// cmdPackages 输出包与规范信息。
func (a *App) cmdPackages(args []string) error {
	flags := parseArgs(args, "json")
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	var out struct {
		Text string `json:"text"`
	}
	err = a.call(ipc.MethodContextPackages, map[string]any{"repoRoot": root}, &out, func() error {
		cfg, cerr := trellis.LoadConfig(root)
		if cerr != nil {
			return cerr
		}
		out.Text = trellis.GetPackagesText(root, cfg)
		return nil
	})
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	_, werr := fmt.Fprint(a.Stdout, out.Text)
	if !strings.HasSuffix(out.Text, "\n") {
		fmt.Fprintln(a.Stdout)
	}
	return werr
}

// cmdSpecs 列出规范文件。
func (a *App) cmdSpecs(args []string) error {
	flags := parseArgs(args, "json")
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	pkg := flags.flag("package")

	var res ipc.SpecListResult
	err = a.call(ipc.MethodContextSpecList, map[string]any{
		"repoRoot": root, "package": pkg,
	}, &res, func() error {
		cfg, cerr := trellis.LoadConfig(root)
		if cerr != nil {
			return cerr
		}
		specs := trellis.ListSpecs(root, cfg, pkg)
		res.Entries = make([]ipc.SpecEntry, 0, len(specs))
		for _, s := range specs {
			res.Entries = append(res.Entries, ipc.SpecEntry{
				Path: s.Path, Package: s.Package, Layer: s.Layer, Title: s.Title,
				IsIndex: s.IsIndex, Scope: s.Scope, Globs: s.Globs, Tags: s.Tags,
				Priority: s.Priority, Always: s.Always, Bytes: s.Bytes,
				HasFrontmatter: s.HasFrontmatter, IndexRefs: s.IndexRefs,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}
	if len(res.Entries) == 0 {
		fmt.Fprintln(a.Stdout, "没有找到规范文件。")
		fmt.Fprintf(a.Stdout, "在 %s 下建立 <包>/<层>/index.md。\n", trellis.SpecDir(root, ""))
		return nil
	}
	fmt.Fprintf(a.Stdout, "共 %d 个规范文件\n\n", len(res.Entries))
	for _, e := range res.Entries {
		marker := "  "
		if e.IsIndex {
			marker = "▸ "
		}
		title := e.Title
		if title == "" {
			title = "(无标题)"
		}
		fmt.Fprintf(a.Stdout, "%s%-56s %6d  %s\n", marker, e.Path, e.Bytes, title)
		if len(e.IndexRefs) > 0 {
			for _, ref := range e.IndexRefs {
				fmt.Fprintf(a.Stdout, "      └─ %s\n", ref)
			}
		}
	}
	return nil
}

func statDir(path string) (bool, error) {
	info, err := statPath(path)
	if err != nil {
		return false, err
	}
	return info, nil
}
