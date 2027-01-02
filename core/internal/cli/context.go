package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

// 会话启动时由钩子调用，把「我是谁、仓库在哪、任务长什么样」一次性交给模型。
func (a *App) cmdContext(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	// req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」：help/h 必须在任何仓库定位与编译之前短路。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.contextHelp()
		return nil
	}
	if flags.arg(0) == "compile" {
		return a.cmdContextCompile(flags)
	}
	mode := flags.flag("mode")
	if mode == "" {
		mode = sessionModeDefault
	}
	// 用法校验必须早于 requireRepo（req:cli-contract#cli-discovery-contract）：在非 SpecRune 目录里 `--mode 拼错`
	// 的用户要的是「这个值不合法」，不是「这里不是 SpecRune 项目」。
	if err := validateSessionMode(mode); err != nil {
		return err
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	// 渲染不消费 platform，但会话身份冲突仍须在读取任务或写快照前报错。
	_, contextKey, err := a.session(flags)
	if err != nil {
		return err
	}

	step, wantJSON := flags.flag("step"), flags.boolFlag("json")
	var recordGuide func(*specrune.Workflow)
	if mode == "phase" && step != "" && !wantJSON {
		recordGuide = specrune.PrepareWorkflowGuide(root, contextKey, step)
	}
	var res ipc.SessionContextResult
	if err := localSessionContext(root, mode, step, contextKey, wantJSON, &res); err != nil {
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
	// split 的正文分列在 Stable/Volatile 两个字段，Text 为空。不在这里拼出来的话
	// `context --mode split` 会退出码 0 却零输出——正是 req:cli-contract#ipc-payload-contract 反对的谎报成功。
	if mode == "split" && text == "" {
		text = res.Stable + "\n" + res.Volatile
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	printText := func() error {
		_, werr := fmt.Fprint(a.Stdout, text)
		return werr
	}
	// stable / volatile / split 是逐轮注入的字节面（req:injection-runtime#opencode-rpc-injection）：
	// 超过 4KB 也不能换成「摘要 + 报告路径」，否则注入格式就变了。
	// 其余 mode 是给人/agent 的一次性查询，套用通用输出预算。
	if mode == "stable" || mode == "volatile" || mode == "split" {
		return printText()
	}
	err = a.boundedTextOutput(root, "context "+mode, fmt.Sprintf("context --mode %s：输出超过 %d 字节", mode, outputBudgetBytes), false, printText)
	// 只记录实际存在的指南。缺失步骤沿用成功退出并给出提示的旧契约，
	// --json 只渲染会话快照；二者都没有访问步骤正文。
	if err == nil && res.Text != "" && recordGuide != nil {
		recordGuide(res.Workflow)
	}
	return err
}

// contextHelp 打印 context 的完整用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
func (a *App) contextHelp() {
	fmt.Fprint(a.Stdout, `specrune context — 会话上下文输出与子代理上下文编译

用法:
  specrune context [--mode MODE]
  specrune context compile --role <角色> [--task <ref>]

模式（--mode，缺省 default）:
  default                  会话启动上下文：身份、仓库、当前任务
  current                  只输出当前任务 + 状态（不采集 git、不列任务树）
  stable                   仅会话内不变项（身份/包/路径），供 systemPrompt 注入
  volatile                 仅易变项（git/任务/会话时间线），供逐轮增量注入
  split                    stable + volatile 两段分列（宿主逐轮注入用；一次构建两段渲染）
  record                   记录模式：活跃任务清单（session record 前查看用）
  packages                 包与规范目录信息
  phase [--step <步骤>]    workflow.md 阶段索引或单步内容

子命令:
  compile                  编译子代理上下文，stdout 恒为单行 JSON（req:subagent-dispatch#subagent-dispatch）
    --role implement|check|research
                           角色（必填）
    --task <ref>           显式任务引用；省略时使用当前会话的活跃任务
                           没有任务时 research 输出规范目录树概览，implement/check 报错
    --package <pkg,...>    优先装配的包（逗号分隔，仅 research 生效）
    --context-key <key>    显式指定会话身份
    --budget <bytes>       总注入预算（字节），覆盖 context_injection.max_total_bytes
                           触顶或因此丢条目时在 stderr 告警；stdout 契约不变

通用参数:
  --repo <路径>            指定仓库根（默认从当前目录向上寻找）
  --json                   以 JSON 输出
  help, -h, --help         显示本帮助
`)
}

func localSessionContext(root, mode, step, contextKey string, wantJSON bool, res *ipc.SessionContextResult) error {
	return localSessionContextObserved(root, mode, step, contextKey, wantJSON, res, nil)
}

func localSessionContextObserved(root, mode, step, contextKey string, wantJSON bool, res *ipc.SessionContextResult, observe func(hookStageDurations)) error {
	cfg, err := config.LoadConfig(root)
	if err != nil {
		return err
	}
	// 只有「渲染稳定段且不要完整 JSON」才跳过 git 采集（req:injection-chain#injection-pipeline-hard-constraints：
	// 易变内容禁入稳定段，而 git 是构建阶段最贵的一步）。JSON 路径要的是完整快照，
	// 缺 git 会让 `--json` 与真实仓库状态不符——那是数据错误，不是省时间。
	// current 同理：它只回答「我在哪个任务上」，git 是纯浪费。
	skipGit := (mode == "stable" || mode == "current") && !wantJSON
	buildStart := time.Now()
	ctx, err := specrune.BuildSessionContext(root, contextKey, specrune.SessionBuildOptions{SkipGit: skipGit})
	buildDuration := time.Since(buildStart)
	if err != nil {
		if observe != nil {
			observe(hookStageDurations{Build: buildDuration})
		}
		return err
	}
	res.Mode, res.Source, res.Status = mode, ctx.Source, ctx.Status
	renderStart := time.Now()
	if err := renderSessionMode(res, ctx, cfg, root, mode, step); err != nil {
		if observe != nil {
			observe(hookStageDurations{Build: buildDuration, Render: time.Since(renderStart)})
		}
		return err
	}
	renderDuration := time.Since(renderStart)
	snapshotStart := time.Now()
	recordSessionSnapshot(root, contextKey, mode, res, ctx)
	if observe != nil {
		observe(hookStageDurations{Build: buildDuration, Render: renderDuration, Snapshot: time.Since(snapshotStart)})
	}
	if wantJSON {
		res.JSON = ctx
	}
	return nil
}

// recordSessionSnapshot 在逐轮注入稳定段字节变化时落一份会话快照（req:injection-runtime#per-round-session-snapshot）。
//
// 只对逐轮的两个 mode 记录：stable 用 Text、split 用 Stable；其余 mode（default /
// volatile / record / packages / phase）不是逐轮注入面，不记。
//
// best-effort：这是纯观测，失败绝不能把「注入成功」变成「注入失败」，也不在热路径
// 写 stderr——变化门失败会每轮重复，刷屏比缺失更难归因（req:injection-runtime#round-snapshot-contract / logging-guidelines）。
func recordSessionSnapshot(root, contextKey, mode string, res *ipc.SessionContextResult, ctx *specrune.SessionContext) {
	var stable string
	switch mode {
	case "stable":
		stable = res.Text
	case "split":
		stable = res.Stable
	default:
		return
	}
	var taskRef, taskName string
	if ctx.CurrentTask != nil {
		taskRef, taskName = ctx.CurrentTask.Path, ctx.CurrentTask.Title
	}
	_, _ = specrune.SaveSessionSnapshot(root, contextKey, stable, taskRef, taskName)
}

const sessionModeDefault = "default"

// 签名覆盖全部分支需要的输入：
// 只有 phase 用得到 step，多数分支用不到 root。
type sessionModeRender func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, cfg *config.Config, root, step string) error

// sessionModes 是 `--mode` 取值的**唯一来源**：合法值清单（validateSessionMode
// 的报错）与渲染分发（renderSessionMode）读同一张表，所以不存在「加了 case 却没
// 进清单」的静默盲区。
//
// 不用 switch 是因为 case 标签在运行时不可枚举，报错要列全部合法值就只能另抄一份
// 字面量，两份清单迟早分叉。表化让「哪些值合法」成为可枚举数据。
var sessionModes = []struct {
	name   string
	render sessionModeRender
}{
	{sessionModeDefault, func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, cfg *config.Config, _, _ string) error {
		res.Text = specrune.RenderSessionText(ctx, cfg)
		return nil
	}},
	{"current", func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, _ *config.Config, _, _ string) error {
		// 「我在哪」的最小答案：当前任务 + 状态。不渲染 git、包与任务树，
		// 也不构建逐轮注入面——给只要一句定位的 agent 用（PRD R4）。
		res.Text = specrune.RenderSessionCurrent(ctx)
		return nil
	}},
	{"stable", func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, cfg *config.Config, _, _ string) error {
		// 会话内不变的身份与路径，供宿主注入 systemPrompt 段（req:injection-chain#injection-pipeline-hard-constraints）。
		res.Text = specrune.RenderSessionStable(ctx, cfg)
		return nil
	}},
	{"volatile", func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, cfg *config.Config, _, _ string) error {
		// 逐轮可能变化的 git / 任务 / 会话时间线，供逐轮增量注入。
		res.Text = specrune.RenderSessionVolatile(ctx, cfg)
		return nil
	}},
	{"split", func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, cfg *config.Config, _, _ string) error {
		// 一次构建、两段渲染（req:injection-runtime#opencode-rpc-injection）：调用方要的是「两段分开」，
		// 不该为拆分付两次 BuildSessionContext 的 git 代价。
		res.Stable = specrune.RenderSessionStable(ctx, cfg)
		res.Volatile = specrune.RenderSessionVolatile(ctx, cfg)
		return nil
	}},
	{"record", func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, _ *config.Config, root, _ string) error {
		tasks, _ := specrune.IterActiveTasks(disk.TasksDir(root))
		res.Text = specrune.RenderRecordModeText(ctx, specrune.StatusMap(tasks))
		return nil
	}},
	{"packages", func(res *ipc.SessionContextResult, ctx *specrune.SessionContext, cfg *config.Config, root, _ string) error {
		res.Text = specrune.GetPackagesText(root, cfg, ctx.ContextKey)
		return nil
	}},
	{"phase", func(res *ipc.SessionContextResult, _ *specrune.SessionContext, _ *config.Config, root, step string) error {
		w, werr := specrune.LoadWorkflow(root)
		if werr != nil {
			return fmt.Errorf("读取 workflow.md 失败: %w", werr)
		}
		if step != "" {
			res.Workflow = w
			res.Text = w.Step(step)
		} else {
			res.Text = w.PhaseIndex()
		}
		return nil
	}},
}

func sessionModeNames() []string {
	names := make([]string, 0, len(sessionModes))
	for _, m := range sessionModes {
		names = append(names, m.name)
	}
	return names
}

// validateSessionMode 对未知的 `--mode` 返回用法错（退出码 2，req:core/cli-command-surface#exit-code-table 退出码表）。
//
// 改判据的依据：拼错的 `--mode` 原先静默落 default 分支，于是既白付一次
// BuildSessionContext 的 git 采集（实测约 372ms），又交回一个「看似正常实则
// 错误」的结果并退出码 0——正是 req:cli-contract#ipc-payload-contract 反对的谎报成功。退出码是本工具对 agent 的
// 唯一机器可读契约，用法有误必须落在 2 上。
func validateSessionMode(mode string) error {
	for _, m := range sessionModes {
		if m.name == mode {
			return nil
		}
	}
	return usagef("--mode 只能是 %s，收到 %q", strings.Join(sessionModeNames(), " / "), mode)
}

// 它是 split 渲染的**唯一实现**：mode=split 一次构建、两段渲染（req:injection-runtime#opencode-rpc-injection），调用方要
// 的是「两段分开」，不该为拆分付两次 BuildSessionContext 的 git 代价。CLI 直调与
// hook-serve 桥共用它，渲染语义只有一份。
func renderSessionMode(res *ipc.SessionContextResult, ctx *specrune.SessionContext, cfg *config.Config, root, mode, step string) error {
	for _, m := range sessionModes {
		if m.name == mode {
			return m.render(res, ctx, cfg, root, step)
		}
	}
	// 未知 mode 落 default 渲染，**刻意保留**：CLI 已在 requireRepo 之前用
	// validateSessionMode 挡住未知值，而 hook-serve 桥（hookserve.go 的
	// session.context）直调 localSessionContext、不经 CLI 校验。让它在这里报错
	// 等于把桥侧一个拼错的 mode 变成整个请求失败——桥没有退出码契约可退回，
	// 报错的代价（宿主会话丢上下文）远大于回退到 default 渲染。
	res.Text = specrune.RenderSessionText(ctx, cfg)
	return nil
}

// cmdContextCompile 处理 `specrune context compile` 子命令（req:subagent-dispatch#subagent-dispatch）。
//
// stdout 恒为**单行** JSON——这是扩展直接解析的机器接口，MarshalIndent 的人读排版会
// 破坏「读一行、解析一行」的消费方式。
func (a *App) cmdContextCompile(flags *argSet) error {
	role := strings.TrimSpace(flags.flag("role"))
	if role == "" {
		return usagef("用法: specrune context compile --role implement|check|research [--task <ref>] [--context-key <key>] [--package <pkg,...>] [--budget <bytes>]")
	}
	switch role {
	case "implement", "check", "research":
	default:
		return usagef("--role 只能是 implement / check / research，收到 %q", role)
	}
	budget, err := parseByteBudgetFlag(flags)
	if err != nil {
		return err
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	_, contextKey, err := a.session(flags)
	if err != nil {
		return err
	}

	// --package（req:injection-chain#research-package-priority）与 dispatch --package 同 flag 同语义：两本账对称传参。
	// 只在 research 角色生效，其他角色忽略。
	out, res, err := a.compileContext(root, role, flags.flag("task"), contextKey,
		splitPackageFlag(flags.flag("package")), budget)
	if err != nil {
		return err
	}
	// 预算诊断走 stderr，且**不**进 stdout 的单行 JSON：stdout 是扩展逐行解析的机器契约
	// （四键 role/task/context/snapshotId + 可选 warnings），加键等于改契约。写 stderr 失败
	// 不能翻转退出码——诊断是旁路，不是执行结果。
	if warn := compileBudgetWarning(res); warn != "" {
		_, _ = fmt.Fprintln(a.Stderr, warn)
	}
	enc, merr := json.Marshal(out)
	if merr != nil {
		return merr
	}
	_, werr := fmt.Fprintln(a.Stdout, string(enc))
	return werr
}

// 未传返回 0，表示沿用配置的
// `context_injection.max_total_bytes`（specrune.CompileParams.Budget 的 0 = 默认约定）。
func parseByteBudgetFlag(flags *argSet) (int, error) {
	raw, present := flags.raw("budget")
	if !present {
		// 裸 `--budget`（后面跟着另一个选项或到末尾）落在 bools：没给取值是调用方的错，
		// 不该静默退回配置默认值——那会让「我调了预算」与「没调」在结果上完全同形。
		if flags.bools["budget"] {
			return 0, usagef("--budget 需要正整数（字节），例如 --budget 65536")
		}
		return 0, nil
	}
	n, aerr := strconv.Atoi(strings.TrimSpace(raw))
	if aerr != nil || n <= 0 {
		return 0, usagef("--budget 需要正整数（字节），收到 %q", raw)
	}
	return n, nil
}

// compileBudgetWarning 生成超预算诊断。只在「已触顶」或「有条目因预算未交付」时返回
// 非空文案——预算充裕的正常编译一行不写，否则每轮派发的 stderr 都是噪声，告警会被习惯性忽略。
func compileBudgetWarning(res *ipc.CompileResult) string {
	if res == nil || res.Budget <= 0 {
		return ""
	}
	if res.Bytes < res.Budget && res.BudgetDrops == 0 {
		return ""
	}
	// research 走导航而非 jsonl 清单：给它「精简 research.jsonl」的建议是错的处方。
	if res.Agent == "research" {
		return fmt.Sprintf(
			"context compile: 规范导航 %d 字节 / 预算 %d 字节，%d 条导航因总预算未注入。要收全导航，用更大的 --budget 重跑。",
			res.Bytes, res.Budget, res.BudgetDrops)
	}
	return fmt.Sprintf(
		"context compile: 注入块 %d 字节 / 预算 %d 字节，%d 条因总预算未注入。要收全上下文，精简 .specrune/tasks/<task>/%s.jsonl 的条目，或用更大的 --budget 重跑。",
		res.Bytes, res.Budget, res.BudgetDrops, res.Agent)
}

// compileContext 取一份编译后的子代理上下文：进程内直调，
// 快照由数据层 CompileContext 自己落盘。返回值里的 res 供调用方做预算诊断
// （--budget 告警），不进 stdout 契约。
func (a *App) compileContext(root, role, taskRef, contextKey string, priority []string, budget int) (*ipc.ContextCompileOut, *ipc.CompileResult, error) {
	var res ipc.CompileResult
	if err := localContextCompile(root, role, taskRef, contextKey, priority, budget, &res); err != nil {
		return nil, nil, err
	}
	return &ipc.ContextCompileOut{
		Role:       res.Agent,
		Task:       res.TaskRef,
		Context:    res.Block,
		SnapshotID: res.SnapshotID,
		Warnings:   res.Warnings,
	}, &res, nil
}

// localContextCompile 是 compileContext 的进程内兜底路径。
func localContextCompile(root, role, taskRef, contextKey string, priority []string, budget int, res *ipc.CompileResult) error {
	compiled, err := specrune.CompileContext(specrune.CompileParams{
		RepoRoot: root, TaskRef: taskRef, Agent: role, ContextKey: contextKey,
		PriorityPkgs: priority,
		// budget 为 0 时 CompileContext 用配置的 max_total_bytes；非 0 则整体覆盖。
		Budget: budget,
	})
	if err != nil {
		return err
	}
	snapshotID := ""
	if compiled.Snapshot != nil {
		snapshotID = compiled.Snapshot.Meta.ID
	}
	res.Block = compiled.Block
	res.SnapshotID = snapshotID
	res.TaskRef = compiled.TaskRef
	res.TaskName = compiled.TaskName
	res.Agent = compiled.Agent
	res.Bytes = compiled.Bytes
	res.Budget = compiled.Budget
	res.BudgetDrops = compiled.BudgetDrops
	res.Entries = compiled.Entries
	res.Dropped = compiled.Dropped
	res.Stable = compiled.Stable
	res.PreviousSnapshotID = compiled.PreviousSnapshotID
	res.CompileMillis = compiled.CompileMillis
	res.Warnings = compiled.Warnings
	return nil
}

// specsCheck 校验规格内引用的存在性（req:consistency#spec-ref-check）。
// 进程内实现、不经 RPC：检查无状态、纯只读、面向 CI 闸门（req:architecture#daemon-rpc-retired）。
func (a *App) specsCheck(root string, flags *argSet) error {
	problems, err := specrune.CheckSpecRefs(root)
	if err != nil {
		return err
	}
	// 退出码与输出形态无关（req:consistency#check-command-surface）：真错误即 1，json 也不例外，
	// 否则 CI 里 --json 会让闸门静默失效。
	//
	// 但**只有真错误计入退出码**（req:consistency#example-classification-exit-code）：path-example 是被归类的文档示例
	// （占位模式、机器本地路径、Go 包路径、已核对过的行号锚点、尚未被创建的
	// 运行期产物目录），解析不出是应该的。默认只列真错误、示例只报计数——
	// 逐轮注入里 1.4 KB 的清单收益是负的；`--verbose` 保留全量供审计。
	real := 0
	for _, p := range problems {
		if !specrune.IsExampleRef(p) {
			real++
		}
	}
	// 汇总的三个数各司其职（req:spec-assertion#spec-assertion-reporting）：
	// 文档示例**数 IsExampleRef 的条数**，不用「总数减真错误」的减法——断言判假
	// 是真错误，减法会把它落进「文档示例」桶，标签直接说谎。
	examples := 0
	assertFalse := 0
	for _, p := range problems {
		if specrune.IsExampleRef(p) {
			examples++
		}
		if p.Kind == specrune.RefKindAssertion {
			assertFalse++
		}
	}
	code := 0
	if real > 0 {
		code = 1
	}
	if flags.boolFlag("json") {
		if perr := a.printJSON(specrune.CheckOutput{
			Problems:       problems,
			AssertionCount: specrune.CountSpecAssertions(root),
			Tree:           specrune.CountSpecTree(root),
		}); perr != nil {
			return perr
		}
		if code != 0 {
			return &silentExit{code: code}
		}
		return nil
	}
	// --verbose 保留旧的全量清单（含文档示例与警告级条目）；默认只列真错误。
	// 与 `specs` 列表同理：显式要审计细节时不受输出预算限制。
	verbose := flags.boolFlag("verbose")
	summary := fmt.Sprintf("specs --check：共 %d 个问题（真错误 %d）", len(problems), real)
	return a.boundedTextOutput(root, "specs check", summary, verbose, func() error {
		for _, p := range problems {
			if !verbose && specrune.IsExampleRef(p) {
				continue
			}
			fmt.Fprintf(a.Stdout, "%s", p.SpecPath)
			if p.Line > 0 {
				fmt.Fprintf(a.Stdout, ":L%d", p.Line)
			}
			fmt.Fprintf(a.Stdout, "  [%s] %s  %s\n", p.Kind, p.Ref, p.Message)
		}
		if len(problems) > 0 {
			if verbose {
				fmt.Fprintf(a.Stdout, "\n共 %d 个问题：真错误 %d（其中断言判假 %d）、文档示例 %d。\n",
					len(problems), real, assertFalse, examples)
				if real == 0 {
					fmt.Fprintln(a.Stdout, "不计退出码的条目已逐条列在上面（文档示例 req:consistency#example-classification-exit-code / 退役预算 req:spec-health#retired-budget），请人眼扫一遍。")
					a.printTreeBaseline(root)
					return nil
				}
				// 正文已经输出，用 silentExit 避免把清单再渲染成一遍错误噪声。
				return &silentExit{code: code}
			}
			if real == 0 {
				// 只剩示例 / 警告：结论与干净态相同，示例只报计数，逐条内容走 --verbose。
				fmt.Fprintln(a.Stdout, "规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。")
				fmt.Fprintf(a.Stdout, "文档示例 %d 条（--verbose 逐条查看）。\n", examples)
				a.printTreeBaseline(root)
				return nil
			}
			headline := fmt.Sprintf("\n共 %d 个问题：真错误 %d（其中断言判假 %d）、文档示例 %d。",
				len(problems), real, assertFalse, examples)
			if examples > 0 {
				// 计数与提示同一行：多一行就多一次逐轮注入的固定成本。
				headline += " 加 --verbose 逐条查看示例。"
			}
			fmt.Fprintln(a.Stdout, headline)
			return &silentExit{code: code}
		}
		fmt.Fprintln(a.Stdout, "规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。")
		a.printTreeBaseline(root)
		return nil
	})
}

// specsImpact reports which living spec blocks reference changed files and which
// changed files no living spec references. It is advisory: findings never change
// the exit code and nothing is written.
func (a *App) specsImpact(root string, flags *argSet) error {
	var files []string
	since := ""
	if raw := strings.TrimSpace(flags.flag("files")); raw != "" {
		for f := range strings.SplitSeq(raw, ",") {
			if f = strings.TrimSpace(f); f != "" {
				files = append(files, f)
			}
		}
	} else {
		since = strings.TrimSpace(flags.flag("since"))
		if since == "" {
			since = "HEAD"
		}
		changed, err := specrune.ChangedFilesSince(root, since)
		if err != nil {
			return err
		}
		files = changed
	}
	report, err := specrune.AnalyzeSpecImpact(root, files)
	if err != nil {
		return err
	}
	report.Since = since
	if flags.boolFlag("json") {
		return a.printJSON(report)
	}
	if len(report.ChangedFiles) == 0 {
		fmt.Fprintln(a.Stdout, "没有变更文件。")
		return nil
	}
	fmt.Fprintf(a.Stdout, "spec 影响：%d 个变更文件，%d 条规格引用，%d 个未关联文件\n",
		len(report.ChangedFiles), len(report.Impacts), len(report.Unreferenced))
	for _, im := range report.Impacts {
		block := im.Anchor
		if block != "" {
			block = "#" + block
		} else if im.Heading != "" {
			block = "「" + im.Heading + "」"
		} else {
			block = "-"
		}
		fmt.Fprintf(a.Stdout, "  %s -> %s:L%d %s  `%s`\n", im.ChangedFile, im.SpecPath, im.Line, block, im.Ref)
	}
	if len(report.Unreferenced) > 0 {
		fmt.Fprintln(a.Stdout, "未被任何活规格引用（影响分析无法覆盖）:")
		for _, f := range report.Unreferenced {
			fmt.Fprintf(a.Stdout, "  %s\n", f)
		}
	}
	return nil
}

// specsVerify reports anchored contract blocks without an assert fence or an
// explicit verification pointer. It is advisory by default; --strict or
// spec_check.strict turns missing associations into exit code 1.
func (a *App) specsVerify(root string, flags *argSet) error {
	report, err := specrune.AnalyzeSpecVerification(root)
	if err != nil {
		return err
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		return err
	}
	strict := flags.boolFlag("strict") || cfg.SpecCheckStrict()
	if flags.boolFlag("json") {
		if perr := a.printJSON(report); perr != nil {
			return perr
		}
		if strict && len(report.Missing) > 0 {
			return &silentExit{code: 1}
		}
		return nil
	}
	fmt.Fprintf(a.Stdout, "验证关联：%d 个契约块，%d 个有关联验证，%d 个缺失\n",
		report.Total, report.Guarded, len(report.Missing))
	if len(report.Missing) > 0 {
		for _, b := range report.Missing {
			fmt.Fprintf(a.Stdout, "  %s:L%d #%s  %s\n", b.SpecPath, b.Line, b.Anchor, b.Heading)
		}
		if !strict {
			fmt.Fprintln(a.Stdout, "缺失验证仅为报告（--strict 或 spec_check.strict 可开启门禁）")
		}
	}
	if strict && len(report.Missing) > 0 {
		return &silentExit{code: 1}
	}
	return nil
}

// printTreeBaseline 打印规格树体积基线（req:spec-health#spec-tree-baseline）。
//
// 只报告不判定：体积该多大取决于项目。这条的价值在**可 diff**——两次运行的两个数字
// 放一起，「spec 这个月胖了没有」就不再需要临时写脚本去数。
func (a *App) printTreeBaseline(root string) {
	st := specrune.CountSpecTree(root)
	if st.Files == 0 {
		return
	}
	fmt.Fprintf(a.Stdout, "spec 体积：%d 文件 / %.1f KB / %d 行（退役块 %d 行，最大 %s %.1f KB）\n",
		st.Files, float64(st.Bytes)/1024, st.Lines, st.RetiredLines,
		st.Largest, float64(st.LargestBytes)/1024)
}

// specsFix 自愈规格引用类腐化（req: 任务 10-27-spec-rot-autofix）。
//
// 与 specsCheck 同走进程内实现：修改直接落盘 + 默认独立 commit。
// 退出码跟随 specs --check 的闸门口径——修复后仍有真错误（如「疑似代码 bug」
// 未修的 assertion、anchor-ref）时退 1，干净退 0，让 CI 在 --fix 后能直接续接
// --check 做闸门。
func (a *App) specsFix(root string, flags *argSet) error {
	var out strings.Builder
	if _, err := specrune.RunSpecFix(root, &out); err != nil {
		return err
	}
	if err := a.boundedTextOutput(root, "specs fix", "specs --fix：完整输出已超过输出预算", false, func() error {
		fmt.Fprint(a.Stdout, out.String())
		return nil
	}); err != nil {
		return err
	}
	// 未提交时的原因（开关关闭 / 无 git）已由内层输出如实说明，
	// 这里不再重复——「✓ 已自动提交」文案只留给真实提交
	// （req:cli-contract#ipc-payload-contract）。
	// 退出码与 --check 同判据：剩余真错误（非警告级）> 0 则 1。
	problems, err := specrune.CheckSpecRefs(root)
	if err != nil {
		return err
	}
	for _, p := range problems {
		if !specrune.IsExampleRef(p) {
			return &silentExit{code: 1}
		}
	}
	return nil
}

// 钩子每轮调用一次，所以它必须**极快且无副作用**：只读会话指针与 workflow.md，
// 然后拼出一个状态块。任何一次写入都会把「只是问一句话」变成一次磁盘修改。
func (a *App) cmdInject(args []string) error {
	flags := parseArgs(args, "json", "quiet", "help", "h")
	// 短路在仓库定位之前：inject 是钩子每轮调用的热路径。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.injectHelp()
		return nil
	}
	root := a.repoRoot(flags)
	// 静默模式：不是在项目里就什么都不输出。钩子被全局注册时会在任意目录触发，
	// 此时打一行错误到 stderr 只会污染用户的终端。
	if info, err := statDir(disk.WorkflowDir(root)); err != nil || !info {
		if flags.boolFlag("quiet") {
			return nil
		}
		return fmt.Errorf("当前目录不是一个 SpecRune 项目：%s 不存在", disk.WorkflowDir(root))
	}

	platform, contextKey, err := a.session(flags)
	if err != nil {
		return err
	}
	prompt := flags.flag("prompt")

	var res ipc.WorkflowStateResult
	// role 缺省传空：`inject` 的 CLI 面不区分子代理（req:injection-runtime#workflow-state-decision 的判定在宿主插件的
	// SDK 面，CLI 钩子拿不到宿主父子关系），主会话语义逐字节不变。
	if err := localWorkflowState(root, contextKey, platform, prompt, "", &res); err != nil {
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

// localWorkflowState 是逐轮面包屑的进程内实现（CLI `inject` 与 hook-serve 共用）。
//
// role 是可选的会话角色标记（req:injection-runtime#workflow-state-decision）：宿主插件经 parentID 判定本会话是子代理时
// 传 specrune.RoleSubagent；缺省传空串 = 主会话，逐字节现行为。语义在
// specrune.DeriveWorkflowStatusForRole 落地——本函数只负责把参数接进去。
func localWorkflowState(root, contextKey, platform, prompt, role string, res *ipc.WorkflowStateResult) error {
	cfg, err := config.LoadConfig(root)
	if err != nil {
		return err
	}
	active := specrune.ResolveActiveTask(root, contextKey)
	res.Status = specrune.DeriveWorkflowStatusForRole(active, role)

	// 跳过词至多一个生效值（PromptInjectionSkipKeywords 返回空集 = 显式禁用逃生口）。
	if keywords := cfg.PromptInjectionSkipKeywords(); len(keywords) > 0 && specrune.ShouldSkipBreadcrumb(prompt, keywords[0]) {
		res.Skipped = true
		res.Reason = "提示里包含跳过关键字 " + keywords[0]
		return nil
	}

	w, err := specrune.LoadWorkflow(root)
	if err != nil {
		// workflow.md 缺失时退化成纯状态标记，而不是让整条注入链断掉——「没有面包屑」
		// 的会话会静默失去任务上下文。delegated 是唯一例外：纯状态标记对子代理零信息，
		// 走内建兜底整块（req:injection-runtime#workflow-state-decision——改过 workflow.md 的存量
		// 用户没有 delegated 块，内建兜底是唯一到达路径）。
		if res.Status == specrune.StatusDelegated {
			res.Block = specrune.DelegatedFallbackBreadcrumb()
			res.Reason = "workflow.md 不存在，delegated 走内建兜底"
		} else {
			res.Block = fmt.Sprintf("[workflow-state:%s]", res.Status)
			res.Reason = "workflow.md 不存在，已退化为纯状态标记"
		}
		return nil
	}
	block, ok := specrune.BuildBreadcrumb(w, specrune.BreadcrumbInput{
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

// injectHelp 打印 inject 的完整用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
func (a *App) injectHelp() {
	fmt.Fprint(a.Stdout, `specrune inject — 输出逐轮状态面包屑（供钩子调用）

用法:
  specrune inject [--prompt TEXT] [--json] [--quiet]

选项:
  --prompt <文本>         交给钩子的原始提示；含跳过关键字时静默不注入
  --json                  以 JSON 输出（宿主逐轮复用的结构化形态）
  --quiet                 不在 SpecRune 项目里时静默退出，不打任何输出
  --repo <路径>           指定仓库根（默认从当前目录向上寻找）
  help, -h, --help        显示本帮助

本命令**无写盘副作用**：它只读会话指针与 workflow.md。宿主扩展每轮调用它，
因此任何写入都会把「只是问一句话」变成一次磁盘修改。
`)
}

func (a *App) cmdPackages(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.packagesHelp()
		return nil
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	var out struct {
		Text string `json:"text"`
	}
	cfg, cerr := config.LoadConfig(root)
	if cerr != nil {
		return cerr
	}
	contextKey := ""
	if specrune.PackageScopeUsesSession(cfg) {
		_, contextKey, err = a.session(flags)
		if err != nil {
			return err
		}
	}
	out.Text = specrune.GetPackagesText(root, cfg, contextKey)
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	_, werr := fmt.Fprint(a.Stdout, out.Text)
	if !strings.HasSuffix(out.Text, "\n") {
		fmt.Fprintln(a.Stdout)
	}
	return werr
}

// packagesHelp 打印 packages 的完整用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
func (a *App) packagesHelp() {
	fmt.Fprint(a.Stdout, `specrune packages — 输出包与规范目录信息

用法:
  specrune packages [--json] [--context-key <key>]

选项:
  --json                  以 JSON 输出（{"text": ...}，与文本同源）
  --context-key <key>     显式指定用于包范围筛选的会话身份
  --repo <路径>           指定仓库根（默认从当前目录向上寻找）
  help, -h, --help        显示本帮助

单包项目只输出一段说明；monorepo 会逐包列出包名、规范目录与索引文件。
`)
}

// cmdSpecs 列出规范文件；--check 切换为引用存在性校验（req:consistency#spec-ref-check），
// --fix 切换为自愈（修机械可判的引用类腐化，req: 任务 10-27-spec-rot-autofix）。
func (a *App) cmdSpecs(args []string) error {
	flags := parseArgs(args, "json", "check", "fix", "terms", "impact", "verify", "strict", "verbose", "help", "h")
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.specsHelp()
		return nil
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	if flags.boolFlag("impact") {
		return a.specsImpact(root, flags)
	}
	if flags.boolFlag("verify") {
		return a.specsVerify(root, flags)
	}
	if flags.boolFlag("check") {
		return a.specsCheck(root, flags)
	}
	if flags.boolFlag("fix") {
		return a.specsFix(root, flags)
	}
	if flags.boolFlag("terms") {
		return a.specsTerms(root, flags)
	}
	pkg := flags.flag("package")

	var res ipc.SpecListResult
	cfg, cerr := config.LoadConfig(root)
	if cerr != nil {
		return cerr
	}
	specs := specrune.ListSpecs(root, cfg, pkg)
	res.Entries = make([]ipc.SpecEntry, 0, len(specs))
	for _, s := range specs {
		res.Entries = append(res.Entries, ipc.SpecEntry{
			Path: s.Path, Package: s.Package, Layer: s.Layer, Title: s.Title,
			IsIndex: s.IsIndex, Scope: s.Scope, Globs: s.Globs, Tags: s.Tags,
			Priority: s.Priority, Always: s.Always, Bytes: s.Bytes,
			HasFrontmatter: s.HasFrontmatter, IndexRefs: s.IndexRefs,
			BodyLines: s.BodyLines, Headings: s.Headings,
		})
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}
	verbose := flags.boolFlag("verbose")
	summary := fmt.Sprintf("规范文件：共 %d 个（--verbose 看字节/密度/index refs）", len(res.Entries))
	// --verbose 是显式要细节的出口，与 --full 同级：落盘摘要会把「我要的细节」换成路径。
	return a.boundedTextOutput(root, "specs", summary, verbose, func() error {
		if len(res.Entries) == 0 {
			fmt.Fprintln(a.Stdout, "没有找到规范文件。")
			fmt.Fprintf(a.Stdout, "在 %s 下建立 <包>/<层>/index.md。\n", disk.SpecDir(root, ""))
			return nil
		}
		fmt.Fprintf(a.Stdout, "共 %d 个规范文件\n\n", len(res.Entries))
		thin := 0
		for _, e := range res.Entries {
			marker := "  "
			if e.IsIndex {
				marker = "▸ "
			}
			title := e.Title
			if title == "" {
				title = "(无标题)"
			}
			if !verbose {
				// 默认只列路径 + 标题：字节数、密度与 index 引用是审计信息，
				// 105 次调用里绝大多数只想确认「有没有这份规范」。
				fmt.Fprintf(a.Stdout, "%s%s  %s\n", marker, e.Path, title)
				continue
			}
			fmt.Fprintf(a.Stdout, "%s%-56s %7d %8s  %s\n", marker, e.Path, e.Bytes, specDensityLabel(e.Headings, e.BodyLines), title)
			if specIsThin(e.Headings, e.BodyLines) {
				thin++
			}
			if len(e.IndexRefs) > 0 {
				for _, ref := range e.IndexRefs {
					fmt.Fprintf(a.Stdout, "      └─ %s\n", ref)
				}
			}
		}
		if verbose && thin > 0 {
			fmt.Fprintf(a.Stdout, "\n%s 个文件的标题多于内容（每个标题不足 %d 行正文）——先合并小节，再考虑补内容。这不是错误，不影响退出码。\n",
				specThinMark(), specThinMinLines)
		}
		return nil
	})
}

// specThinMinLines 是「标题多、内容薄」的提示阈值：每个标题平均不足这么多行
// 正文就提示。数值来自本仓 spec 树的实测分布，选在「多数正常文件之上、空壳
// 之下」的那一段。
const specThinMinLines = 4

// 标题为 0 时写 "-"，不制造除零。
func specDensityLabel(headings, bodyLines int) string {
	if headings == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d", bodyLines, headings)
}

// 少于 3 个标题的文件不判：一两个小节的短文件（如单条裁决记录）本来就该短，
// 判它只会制造噪音。判的是「结构上分了节，却没有一节装得下内容」。
func specIsThin(headings, bodyLines int) bool {
	if headings < 3 {
		return false
	}
	return bodyLines < headings*specThinMinLines
}

func specThinMark() string {
	return "!"
}

// specsHelp 打印 specs（含别名 spec）的完整用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
func (a *App) specsHelp() {
	fmt.Fprint(a.Stdout, `specrune specs — 列出规范文件 / 校验规格内引用（别名 spec）

用法:
  specrune specs [--package PKG] [--terms] [--check [--verbose]] [--fix] [--impact] [--verify] [--json]

选项:
  --package <包名>         只看某个 monorepo 包下的规范（--terms 同样生效）
  --terms                 列出全部术语块：路径:行号 TAB slug TAB 标题 TAB Avoid 行
                          与 --check 共用标题/锚点解析，围栏内的示例不计入
  --impact                只读影响分析：把变更文件与活规格中的路径引用匹配，
                          列出受影响规格块以及未被任何活规格引用的变更文件；
                          永不改变退出码，不修改文件
  --since <rev>           --impact 的 git 比较基准（默认 HEAD，含未跟踪文件）
  --files <a,b>           --impact 直接给定变更文件（逗号分隔，非 git 场景）
  --verify                只读验证关联报告：统计带锚点的契约块是否有 assert 围栏
                          或「验证：/验证方式：/Verified by:」指针；默认只报告
  --strict                与 --verify 同用，缺失验证时退出码 1；也可用
                          spec_check.strict: true 配置开启
  --check                 改为校验规范文件里的引用是否都存在（req:consistency#spec-ref-check）
  --verbose               列表时显示字节数 / 密度 / index refs（默认只列路径 + 标题）；
                          与 --check 同用时逐条列出文档示例与警告级条目
                          （默认只列真错误，示例只报计数）
  --fix                   自愈机械可判的引用类腐化（index-ref / path-ref / index-orphan）：
                          直接改文件并默认产生独立 commit（chore(spec): 自愈 N 处腐化）；
                          只有代码动过时报告「疑似代码 bug」不改 spec；
                          assert 围栏内容永不修改；无 git 仓库降级为只报告
  --json                  以 JSON 输出
  --repo <路径>           指定仓库根（默认从当前目录向上寻找）
  help, -h, --help        显示本帮助

--check 有问题时退出码为 1（闸门），--json 与文本两侧退出码相同。
--fix 结束后按剩余真错误退出（与 --check 同判据）；commit 可用
spec_check.auto_commit: false 关闭（CI 只报告）。
列表输出超过 4KB 时全文写入 .specrune/.runtime/reports/，屏幕只留摘要与路径；
--json 与 --verbose 不受预算限制。
`)
}

// specsTerms 列出规范树里的 `{#term-<word>}` 块与各自的 Avoid 行
// （req:write-time-conflict#naming-drift；写法见 specrune-update-spec/references/code-spec-shape.md）。
//
// 只读投影，不是第二个解析器：口径复用 ListSpecs / headingLevel / headingAnchorRe /
// fencedLines。技能与文档只写命令名——正则一旦分发到下游，规则一改就是每份副本各错各的，
// 而且没有信号（本仓库 12-02-term-blocks 的 F2 就是这么错的）。
func (a *App) specsTerms(root string, flags *argSet) error {
	cfg, err := config.LoadConfig(root)
	if err != nil {
		return err
	}
	terms := specrune.ListTerms(root, cfg, flags.flag("package"))
	if flags.boolFlag("json") {
		return a.printJSON(struct {
			Terms []specrune.Term `json:"terms"`
		}{terms})
	}
	if len(terms) == 0 {
		fmt.Fprintln(a.Stdout, "没有术语块。术语块 = 标题行上的 {#term-<word>} + 块内一行 Avoid 列出的禁用拼法。")
		return nil
	}
	for _, t := range terms {
		avoid := t.Avoid
		if avoid == "" {
			avoid = "-"
		}
		fmt.Fprintf(a.Stdout, "%s:%d\t%s\t%s\t%s\n", t.Path, t.Line, t.Slug, t.Heading, avoid)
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
