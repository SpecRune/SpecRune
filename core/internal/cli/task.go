package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
	"specrune/internal/tracker"
	"specrune/internal/ui"
)

// taskSubcommands 是 task 子命令清单（usage 提示与一致性测试共用）。
var taskSubcommands = []string{
	"create", "start", "current", "finish", "next", "list", "show", "archive",
	"list-archive", "rename", "add-context", "list-context", "validate",
	"add-subtask", "remove-subtask", "set-branch", "set-base-branch",
	"set-scope", "set-meta", "set-status", "set-decompose", "tracker", "doc", "goal-input",
}

func (a *App) cmdTask(args []string) error {
	if len(args) == 0 {
		return usagef("task 需要一个子命令（%s）", strings.Join(taskSubcommands, " / "))
	}
	sub, rest := args[0], args[1:]
	// Only the sole raw help argument is a shortcut: -- help and option values
	// remain data, and unknown subcommands still report the valid command list.
	if len(rest) == 1 && rest[0] == "help" && (slices.Contains(taskSubcommands, sub) || sub == "ls" || sub == "get") {
		a.taskHelp()
		return nil
	}
	switch sub {
	// req:cli-contract#cli-self-discovery-contract：agent 靠「试一下 + 看报错」自我纠错，help/-h/--help 必须是
	// 可用路径而不是报错——「未知的 task 子命令: --help」正是 req:cli-contract#cli-discovery-background 的实录病灶。
	case "help", "-h", "--help":
		a.taskHelp()
		return nil

	case "create":
		return a.taskCreate(rest)
	case "start":
		return a.taskStart(rest)
	case "current":
		return a.taskCurrent(rest)
	case "finish":
		return a.taskFinish(rest)
	case "next":
		return a.taskNext(rest)
	case "list", "ls":
		return a.taskList(rest)
	case "list-archive":
		return a.taskListArchive(rest)
	case "show", "get":
		return a.taskShow(rest)
	case "archive":
		return a.taskArchive(rest)
	case "rename":
		return a.taskRename(rest)
	case "add-context":
		return a.taskAddContext(rest)
	case "list-context":
		return a.taskListContext(rest)
	case "validate":
		return a.taskValidate(rest)
	case "add-subtask":
		return a.taskLinkSubtask(rest, true)
	case "remove-subtask":
		return a.taskLinkSubtask(rest, false)
	case "set-branch":
		return a.taskSetField(rest, "branch")
	case "set-base-branch":
		return a.taskSetField(rest, "base_branch")
	case "set-scope":
		return a.taskSetField(rest, "scope")
	case "set-meta":
		return a.taskSetField(rest, "meta")
	case "set-status":
		return a.taskSetStatus(rest)
	case "set-decompose":
		return a.taskSetDecompose(rest)
	case "tracker":
		return a.cmdTracker(rest)
	case "doc":
		return a.taskDoc(rest)
	case "goal-input":
		return a.taskGoalInput(rest)
	}
	// req:cli-contract#cli-self-discovery-contract：报错附完整清单，一次报错即可完成自我纠正，不必再敲裸命令。
	return usagef("未知的 task 子命令: %s（可用：%s）", sub, strings.Join(taskSubcommands, " / "))
}

// taskHelp 打印 task 子命令的完整用法（req:cli-contract#cli-self-discovery-contract）。文本与 taskSubcommands 的
// 一致性由 help_test.go 锁死：清单加项漏改这里会先红。状态词表同样受锁
// （对照 TaskStatusValues，req:task-set-status-pathway#set-status-contract/req:task-lifecycle#terminal-state-done-merge）：帮助列出照抄即报错的值，比不写更坏。
func (a *App) taskHelp() {
	fmt.Fprint(a.Stdout, `specrune task — 任务全生命周期管理

用法:
  specrune task <子命令> [参数]

生命周期:
  create <标题> --slug <S> --description <描述>
        [--assignee A] [--priority P] [--parent P] [--depends-on T]
        [--package <包名>] [--base-branch B] [--meta K=V]
        [--no-start] [--force] [--verbose] [--token-source <来源>]
                          建立任务并绑定为本会话活跃任务（--no-start 只建不绑）
                          --slug 必填：ASCII 字母/数字/连字符，标题不做推导
                          --depends-on 可重复或逗号分隔；依赖必须是同一父下的
                          兄弟任务，不依赖就各自独立（不要加 --parent）
  start <任务> [--allow-empty-context] [--verbose]
                          把任务绑定为本会话活跃任务
                          （清单零条目时须显式 --allow-empty-context 才放行）
                          有子任务、或写过不拆理由、或验收标准与交付物未超阈值
                          才放行；否则先拆或先写理由（见 set-decompose）
  current [--source] [--json]
                          显示当前会话绑定的活跃任务
  finish [--force] [--json] [--verbose]
                          标记当前任务为完成（保留绑定，收尾用 archive）
                          有未完成子任务时拒绝；--force 越过并在输出里列出
  next [<父任务>] [--json]
                          列出当前可开工的子任务（依赖已全部完成的在手子任务）
                          无参数时取活跃任务的父任务（活跃任务本身是父任务则取自己）
  list [--mine] [--status S] [--all] [--json]
                          列出活跃任务（默认只列前 20 条，其余只报计数；
                          空上下文告警默认收成一行计数）
                          --all 含已归档任务、展开完整清单与逐条告警
                          （不受 4KB 输出预算限制）
  list-archive [YYYY-MM]  列出已归档任务
  show <任务> [--json]    查看任务详情
  archive <任务> [--skip-branch-validation] [--no-commit] [--json] [--verbose]
                          归档任务

内容与结构:
  rename <任务> <新slug> [--dry-run] [--json]
                          重命名任务
  add-context <任务> <implement|check> <文件> [原因]
  add-context <任务> <implement|check> --file <文件>...
               [--reason <原因>]...
                          向任务的 implement/check 清单添加规范条目
                          --file 可重复：一次加入多个文件；--reason 可重复，
                          数量与 --file 相等时按顺序配对，只给一条则用于全部
  list-context <任务>     列出任务清单条目
  validate <任务>         校验任务清单
  `+goalInputHelp()+`
                          只读解析标准输入中的验收清单、任务范围、工作流或最终评审
                          输入为不超过 4 MiB 的 UTF-8 文档，不读取项目文件
  add-subtask <父> <子>   建立父子任务关联
  remove-subtask <父> <子>
                          解除父子任务关联

外部追踪（外部平台 issue/work item 关联）:
  tracker <子命令> [参数]        把本地任务与外部平台 issue 关联
    init [任务] [--type T --owner O --project P]
                          读配置 + 探测平台；首次配置时写 external_tracker 段
                          （--type / --owner / --project 必填，token-env 可选）
    link <任务> <issue URL>      把已存在的本地任务关联到已存在的外部 issue
    link-pr <任务> <PR URL>      记下任务关联的 PR/MR（评论默认落在这里）
    push <任务>                  把本地状态推到外部平台（无关联则创建新 issue）
    pull <任务>                  从外部平台读回状态（只读，不改本地 status）
    adopt <任务> [--remove]      在线模式：把本地 prd/design/implement 迁进
                          issue body 分节，然后删除本地文件
    comment <任务> [<文件>]      把一段文本追加到关联 PR/issue 的评论上
                          （--stdin 读标准输入，--list 列出已有评论；
                          只留言，不提交 review 状态）
  doc <任务> [prd|design|implement] [--show|--set --stdin|--refresh]
                          读写任务正文：本地模式读写任务目录的 md，在线模式
                          读写 issue body 的分节（--refresh 从远端刷新本地缓存）

字段:
  set-branch <任务> <分支>       设置任务分支
  set-base-branch <任务> <分支>  设置任务基线分支
  set-scope <任务> <scope>       设置任务领域分类
  set-meta <任务> <键> <值>      设置任务元数据（键与值是两个独立参数）
  set-status <任务> <状态> [--note <文本>]
                          设置状态（planning / in_progress / completed /
                          canceled）
                          canceled = 放弃该任务：不算完成，也不写完成日期，
                          但会解除全部会话绑定（归档不会抹掉它）
                          --note 追加一条备注；只有 canceled 解除会话绑定
                          （completed 保留绑定，解绑在归档时发生）
  set-decompose <任务> "<理由>"
                          写明「为什么这个任务不需要拆分」（不拆的理由）
                          写了 task start 才放行；留空等于没做判定

通用参数:
  --repo <路径>            指定仓库根（默认从当前目录向上寻找）
  --context-key <key>      显式指定会话身份
  --json                   以 JSON 输出（在支持的子命令上）
  --verbose                输出完整下一步提示（默认只打一行结果）
  help, -h, --help         显示本帮助

示例:
  specrune task create "接入限流" --slug rate-limit --description "给网关加令牌桶限流"
  specrune task start 09-26-rate-limit
  specrune task current --source
  specrune task add-context 09-26-rate-limit implement .specrune/spec/index.md "降级契约"
  specrune task set-status 09-26-rate-limit completed --note "已上线，回滚窗口结束"
  specrune task help
`)
	// 组级帮助是 `task <子命令> --help` 的唯一输出（help_contract_test.go 逐字节
	// 比对），所以 doc/adopt 的旗标细节挂在这里而不是各自的子命令分支里。
	a.taskDocHelp()
}

// taskHelpShortCircuit 在任何副作用之前短路**选项位**的帮助令牌，返回是否已短路。
//
// req:cli-contract#cli-self-discovery-contract 只要求 help 落在子命令位，本函数
// 补的是它留下的口子：`task finish --help` 的 `--help` 落进 parseArgs 的未知
// 布尔被忽略，命令照常执行写操作——退出码 0、输出像成功，而任务状态已被改。
// 修法沿用同契约的既有先例（`context --help` 曾把 `--help` 当参数吞掉）。
//
// 打的是组级帮助而非逐子命令帮助：后者是 req:cli-contract#cli-discovery-non-goals
// 的非目标，且新文本必然与 taskSubcommands 清单漂移——组级帮助已覆盖全部子命令
// 与参数形态，其与清单的一致性由 help_test.go 守着。
func (a *App) taskHelpShortCircuit(flags *argSet) bool {
	if !flags.boolFlag("help", "h") {
		return false
	}
	a.taskHelp()
	return true
}

func (a *App) taskCreate(args []string) error {
	flags := parseArgs(args, "force", "no-start", "json", "verbose", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	title := strings.TrimSpace(flags.arg(0))
	if title == "" {
		return usagef("需要标题：specrune task create \"<标题>\" --slug <S> --description \"<描述>\"")
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	// 在线模式建 issue 时用得到；裸旗标在这里就要报错，不能等到 trackerPlatform 里静默落 auto。
	tokenSource, err := tokenSourceFlag(flags)
	if err != nil {
		return err
	}
	platform, contextKey := specrune.DetectPlatform(), ""
	if !flags.boolFlag("no-start") {
		platform, contextKey, err = a.session(flags)
		if err != nil {
			return err
		}
	}

	meta := map[string]string{}
	for _, pair := range flags.multi("meta") {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return usagef("--meta 格式错误 %q（应为 key=value）", pair)
		}
		meta[key] = value
	}

	// --depends-on 可重复给出；逗号分隔同样接受，因为一次列三条依赖时
	// `--depends-on a,b,c` 是更自然的写法，而 parseArgs 不会替调用方拆。
	var dependsOn []string
	for _, raw := range flags.multi("depends-on") {
		for part := range strings.SplitSeq(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				dependsOn = append(dependsOn, p)
			}
		}
	}

	params := specrune.CreateParams{
		Title: title,
		Slug:  flags.flag("slug"),
		// 不留 --desc 别名（req:cli-commands#option-registration-cleanup）：未文档别名是隐藏面，缺参时 usagef 列正名即可自纠。
		Description: flags.flag("description"),
		Assignee:    flags.flag("assignee"),
		Priority:    flags.flag("priority"),
		Parent:      flags.flag("parent"),
		DependsOn:   dependsOn,
		Package:     flags.flag("package"),
		BaseBranch:  flags.flag("base-branch"),
		Meta:        meta,
		Force:       flags.boolFlag("force"),
		NoStart:     flags.boolFlag("no-start"),
		ContextKey:  contextKey,
		Platform:    platform,
	}

	var remote struct {
		TaskRef     string   `json:"taskRef"`
		DirName     string   `json:"dirName"`
		TaskDir     string   `json:"taskDir"`
		Activated   bool     `json:"activated"`
		CreatedJL   bool     `json:"createdJl"`
		Tracker     string   `json:"tracker,omitempty"`
		TokenSource string   `json:"token_source,omitempty"`
		Warnings    []string `json:"warnings"`
	}
	res, err := specrune.CreateTask(root, params)
	if err != nil {
		return err
	}
	remote.TaskRef, remote.DirName, remote.TaskDir = res.TaskRef, res.DirName, res.TaskDir
	remote.Activated, remote.CreatedJL, remote.Warnings = res.Activated, res.CreatedJL, res.Warnings

	// 在线模式：建任务即建 issue——用户要的是「任务在哪」，不是「先建本地再 push」。
	// 网络失败不回滚任务（身份文件已经写好），只留警告；但警告必须带上补建命令的
	// **正确形态**：`task tracker push` 在任务没有 meta.tracker 时会新建 issue，
	// 光靠它补建不会认领已建好的那个（会留下孤儿），所以同时给出 tracker link。
	if res.Online {
		if ref, credSource, cerr := a.createRemoteIssue(root, res.TaskDir, title, params.Description, tokenSource); cerr != nil {
			// ref 非空说明 issue 已经建好、只是写回本地失败：这时必须把号码和认领
			// 命令一起报出来，否则用户照着 push 再建一个，远端就多一个孤儿。
			hint := "（稍后用 specrune task tracker push " + res.DirName + " 新建，或 specrune task tracker link " + res.DirName + " <issue URL> 认领已有 issue）"
			if ref != "" {
				hint = "（issue 已建好: " + ref + "——用 specrune task tracker link " + res.DirName + " <issue URL> 认领它，不要再 push 新建）"
			}
			remote.Warnings = append(remote.Warnings, "在线模式创建 issue 失败: "+cerr.Error()+hint)
		} else {
			remote.Tracker = ref
			remote.TokenSource = credSource
		}
	}

	if flags.boolFlag("json") {
		return a.printJSON(remote)
	}

	for _, w := range remote.Warnings {
		a.uiErr().Warn("警告: %s", w)
	}
	// 反馈行统一走 ui 语法（req:cli-contract#cli-interaction-style）：绿✓ + 默认文本 + 实体名 bold。
	u := a.ui()
	if !flags.boolFlag("verbose") {
		// 默认一行：长会话里每条多行提示都会被逐轮缓存放大，详细指引走 --verbose
		// 与 task help（两处都覆盖，默认输出才敢只留结果）。
		line := u.OkMark() + " 已创建任务: " + u.Bold(remote.DirName)
		if remote.Activated {
			line += u.Muted("（已激活为本会话任务）")
		}
		if remote.Tracker != "" {
			line += u.Muted("（" + remote.Tracker + "）")
		}
		u.Println(line)
		return nil
	}
	u.OK(remote.DirName, "已创建任务")
	u.Println()
	u.Println(u.Bold("下一步:"))
	// 分支看「模式」而不是「有没有拿到 tracker 引用」：在线模式建 issue 失败时
	// 引用是空的，但正文仍在远端，叫人去填 prd.md 会把人导向错误的一侧（R1-16）。
	switch {
	case remote.Tracker != "":
		u.Println("  - 正文在远端 issue（" + remote.Tracker + "），本地不生成 prd/design/implement")
		u.Println("      写需求: specrune task doc " + remote.DirName + " prd --set --stdin")
		u.Println("      刷新缓存: specrune task doc " + remote.DirName + " --refresh")
	case res.Online:
		u.Println("  - 正文在远端 issue，但这次没建出来：先 specrune task tracker push " + remote.DirName +
			"（或 tracker link 认领已有 issue），再写需求")
		u.Println("      写需求: specrune task doc " + remote.DirName + " prd --set --stdin")
	default:
		u.Println("  - 用需求与验收标准填充 prd.md")
	}
	u.Println("  - 轻量任务: 只写 PRD 是合法的")
	if res.Online {
		u.Println("  - 复杂任务: 在 task start 之前用 task doc <任务> design --set --stdin 补 design / implement 分节")
	} else {
		u.Println("  - 复杂任务: 在 task start 之前补上 design.md 与 implement.md")
	}
	if remote.CreatedJL {
		u.Println("  - 整理 implement.jsonl / check.jsonl（已创建为空）:")
		u.Println("      每行一个 JSON 对象 — {\"file\": \"<路径>\", \"reason\": \"<原因>\"}")
		u.Println("      只放规范/研究文档，不放代码路径")
		u.Println("      列出可用规范: specrune packages")
	}
	if remote.Activated {
		u.Println()
		u.OK(remote.TaskRef, "已为本次会话激活")
	}
	_ = filepath.Separator
	return nil
}

func (a *App) taskStart(args []string) error {
	flags := parseArgs(args, "allow-empty-context", "json", "verbose", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	if ref == "" {
		return usagef("需要一个任务名或路径：specrune task start <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	// 拆分闸门（req:task-decomposition#task-decomposition-gate）：排在 requireRepo **之后**——
	// 它要读任务目录里的 prd.md 与 task.json，没有仓库就没有判定对象；排在会话
	// 绑定**之前**——被拒的 start 不得留下指针、不得翻状态。
	// 与上面的用法校验次序相反是刻意的：缺参数是用法错（2），未通过拆分判定
	// 是执行结果（1），两者不该共用同一条退出码。
	if err := a.checkDecomposition(root, ref); err != nil {
		return err
	}
	platform, contextKey, err := a.sessionWithTicket("start", ref, flags)
	if err != nil {
		return err
	}

	var remote struct {
		TaskRef    string   `json:"taskRef"`
		Degraded   bool     `json:"degraded"`
		StatusFlip bool     `json:"statusFlip"`
		Revived    bool     `json:"revived"`
		Branch     string   `json:"branch"`
		Worktree   string   `json:"worktree,omitempty"`
		Warnings   []string `json:"warnings"`
	}
	allowEmpty := flags.boolFlag("allow-empty-context")
	res, err := specrune.StartTask(root, ref, contextKey, platform, allowEmpty)
	if err != nil {
		return err
	}
	remote.TaskRef, remote.Degraded = res.TaskRef, res.Degraded
	remote.StatusFlip, remote.Revived = res.StatusFlip, res.Revived
	remote.Branch, remote.Worktree = res.Branch, res.Worktree
	remote.Warnings = res.Warnings

	if flags.boolFlag("json") {
		return a.printJSON(remote)
	}
	for _, w := range remote.Warnings {
		// 「说明」是中性注记（元数据语义），不冒充警告也不上错误色。
		// Muted 是 token 方法只负责着色，落地必须经打印出口，否则整行丢失。
		a.uiErr().Println(a.uiErr().Muted("说明: " + w))
	}
	u := a.ui()
	verbose := flags.boolFlag("verbose")
	if remote.Degraded {
		// 降级不是失败：任务状态仍然翻转过，AI 会靠对话上下文继续。
		// 注意色提示「有折衷」，而不是错误红。
		u.Warn("任务已启动（降级模式，未持久化会话指针）: %s", remote.TaskRef)
		// 捡回提示在这里也要打：降级只是没绑指针，recordStartState 照样翻了状态、
		// 照样写了留痕。不提示就是「能走，但静默走错」（req:task-workflow#task-start-revives-canceled R3）。
		if remote.Revived {
			a.printReviveHint(remote.TaskRef, verbose)
		}
		return nil
	}
	if !verbose {
		// 默认一行结果：来源/状态翻转/分支/worktree 收进同一行的括号里，
		// 逐轮注入的固定成本从 4-7 行降到 1 行（要求见 PRD R1）。
		line := u.OkMark() + " 当前任务已设为: " + u.Bold(remote.TaskRef)
		notes := []string{"来源: session:" + contextKey}
		if remote.StatusFlip {
			from := specrune.StatusPlanning
			if remote.Revived {
				from = specrune.StatusCanceled
			}
			notes = append(notes, "状态: "+from+" → "+specrune.StatusInProgress)
		}
		if remote.Branch != "" {
			notes = append(notes, "已记录分支 "+remote.Branch)
		}
		if remote.Worktree != "" {
			notes = append(notes, "已记录 worktree "+remote.Worktree)
		}
		u.Println(line + u.Muted("（"+strings.Join(notes, "；")+"）"))
		if remote.Revived {
			a.printReviveHint(remote.TaskRef, false)
		}
		return nil
	}
	u.OK(remote.TaskRef, "当前任务已设为")
	u.Println(u.Muted("来源: session:" + contextKey))
	if remote.StatusFlip {
		// 捡回时来源状态是 canceled，不是 planning——照抄下面那句就是在说谎。
		from := specrune.StatusPlanning
		if remote.Revived {
			from = specrune.StatusCanceled
		}
		u.OKf("%s 状态: %s → %s", u.OkMark(), from, specrune.StatusInProgress)
	}
	if remote.Branch != "" {
		u.OK(remote.Branch, "已记录分支")
	}
	if remote.Worktree != "" {
		u.OK(remote.Worktree, "已记录 worktree")
	}
	if remote.Revived {
		a.printReviveHint(remote.TaskRef, true)
	}
	u.Println()
	u.Println("逐轮钩子现在会从该任务的 jsonl 清单注入上下文。")
	return nil
}

// printReviveHint 打 req:task-workflow#task-start-revives-canceled R3 的捡回提示：Phase 内的进度没有任何字段可记
// （仓库里不存在 resume / lastStep 一类键），所以得让人自己补一句。
//
// **不自动推断进度**：自动猜测必然不准，且不准时不报错——正是 req:workflow-surface-consistency#contract 修掉的 D3 那类
// 缺陷。少了这句提示，捡回就是「能走，但静默从 Phase 起点重走」。
//
// 两条输出路径都要经过它：正常路径与降级路径都真的翻了状态、真的写了留痕，
// 少任何一条都会让这次捡回静默发生。措辞刻意不提面包屑——降级路径压根不渲染
// 面包屑，在那里说「面包屑只会说 Phase 起点」就是在讲一个不存在的东西。
func (a *App) printReviveHint(taskRef string, verbose bool) {
	u := a.ui()
	if !verbose {
		// 默认只留一行，但保留 --note 与进度语义：省略的是排版，不是提示本身。
		u.Println(u.Muted("说明: 已往 notes 追加捡回记录；用 specrune task set-status " + taskRef +
			" in_progress --note \"进度到哪一步\" 补进度（--verbose 看完整提示）"))
		return
	}
	u.Println()
	u.Println("已往 notes 追加一条捡回记录。Phase 内的进度没有任何字段可记，补一句你干到哪了：")
	u.Printf("  specrune task set-status %s in_progress --note \"进度到哪一步\"\n", taskRef)
}

func (a *App) taskCurrent(args []string) error {
	flags := parseArgs(args, "source", "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	// platform 只服务于跨进程调用的入参；进程内直调不消费它，
	// 但会话解析必须照跑（shell 票据在解析过程中生效）。
	_, contextKey, err := a.sessionWithTicket("current", "", flags)
	if err != nil {
		return err
	}

	var res ipc.CurrentTaskResult
	{
		active := specrune.ResolveActiveTask(root, contextKey)
		res = ipc.CurrentTaskResult{
			TaskRef: active.TaskRef, Source: active.Describe(),
			ContextKey: active.ContextKey, Stale: active.Stale,
		}
		if active.TaskRef != "" && !active.Stale {
			if abs, rerr := specrune.ResolveTaskRef(active.TaskRef, root); rerr == nil {
				if t, lerr := specrune.LoadTask(abs); lerr == nil && t != nil {
					res.TaskPath, res.TaskName, res.Title, res.Status = active.TaskRef, t.Name(), t.Title, t.Status
				}
			}
		}
	}

	if flags.boolFlag("json") {
		if err := a.printJSON(res); err != nil {
			return err
		}
		if res.TaskRef == "" {
			return &silentExit{code: 1}
		}
		return nil
	}
	if flags.boolFlag("source") {
		u := a.ui()
		ref := res.TaskRef
		if ref == "" {
			ref = "(无)"
		}
		u.Printf("%s %s\n", u.Muted("当前任务:"), u.Bold(ref))
		u.Printf("%s %s\n", u.Muted("来源:"), res.Source)
		if res.Stale {
			u.Warn("状态: 已失效（指针指向的目录不存在）")
		}
		if res.TaskRef == "" {
			return &silentExit{code: 1}
		}
		return nil
	}
	if res.TaskRef == "" {
		return &silentExit{code: 1}
	}
	fmt.Fprintln(a.Stdout, res.TaskRef)
	return nil
}

// 只在收尾的三条命令读取。变量即使为空也不能退回无条件的手动写入。
func boundGoalWrite(flags *argSet) *specrune.GoalWrite {
	op, ok := os.LookupEnv("SPECRUNE_GOAL_OPERATION")
	if !ok {
		return nil
	}
	return &specrune.GoalWrite{Operation: op, ContextKey: flags.flag("context-key"), Ref: flags.arg(0)}
}

func (a *App) taskFinish(args []string) error {
	flags := parseArgs(args, "json", "verbose", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}

	root, err := a.requireRepo(flags)

	if err != nil {
		return err
	}
	_, contextKey, err := a.sessionWithTicket("finish", "", flags)
	if err != nil {
		return err
	}

	// finish 只作用于当前绑定任务，位置参数历来被静默忽略——finish <别的任务>
	// 实际完成的是当前任务，误标直接落盘。参数与绑定不符时报错且零副作用；
	// 名字兼容完整指针、目录名、剥掉 MM-DD- 前缀的裸名三种形态。
	if given := flags.arg(0); given != "" {
		if ref := specrune.ResolveActiveTask(root, contextKey).TaskRef; ref != "" {
			base := filepath.Base(ref)
			bare := base
			if len(base) > 6 && base[2] == '-' && base[5] == '-' {
				bare = base[6:]
			}
			if given != ref && given != base && given != bare {
				return fmt.Errorf("finish 只作用于当前任务（当前是 %s）；要收尾 %s 先 specrune task start 绑定它", ref, given)
			}
		}
	}

	var remote struct {
		PreviousRef string   `json:"previousRef"`
		Completed   bool     `json:"completed"`
		Bypassed    []string `json:"bypassed"`
		Warnings    []string `json:"warnings"`
	}
	fres, err := specrune.FinishTaskWithGoal(root, contextKey, flags.boolFlag("force"), boundGoalWrite(flags))
	if err != nil {
		return err
	}
	remote.PreviousRef, remote.Completed = fres.PreviousRef, fres.Completed
	remote.Bypassed, remote.Warnings = fres.Bypassed, fres.Warnings
	if remote.Bypassed == nil {
		remote.Bypassed = []string{}
	}
	if flags.boolFlag("json") {
		return a.printJSON(remote)
	}
	for _, w := range remote.Warnings {
		a.uiErr().Warn("警告: %s", w)
	}
	if !remote.Completed {
		fmt.Fprintln(a.Stdout, "当前没有设置活跃任务")
		return nil
	}
	if !flags.boolFlag("verbose") {
		u := a.ui()
		u.Println(u.OkMark() + " 已标记完成: " + u.Bold(remote.PreviousRef))
		// 越过必须说出来：静默越过让「父任务做完了」变成一句不可信的话
		// （req:task-decomposition#task-parent-finish-gate）。
		if len(remote.Bypassed) > 0 {
			u.Warn("--force 越过 %d 个未完成的子任务: %s", len(remote.Bypassed), strings.Join(remote.Bypassed, ", "))
		}
		return nil
	}
	// 实体在括号内，不在行尾——用自由形态组装（req:cli-contract#cli-interaction-style：实体 bold）。
	// 明说「绑定保留」：finish 不清指针是 req:task-lifecycle#terminal-state-done-merge 的刻意设计（completed 面包屑靠它
	// 渲染），文案若仍说「已清除」会让人以为可以跳过 archive。
	u := a.ui()
	u.OKf("%s 已标记完成：%s（绑定保留，收尾用 specrune task archive）",
		u.OkMark(), u.Bold(remote.PreviousRef))
	// 越过必须说出来：静默越过让「父任务做完了」变成一句不可信的话
	// （req:task-decomposition#task-parent-finish-gate）。
	if len(remote.Bypassed) > 0 {
		u.Warn("--force 越过 %d 个未完成的子任务: %s", len(remote.Bypassed), strings.Join(remote.Bypassed, ", "))
	}
	return nil
}

// checkDecomposition 是 `task start` 的拆分闸门（req:task-decomposition#task-decomposition-gate）。
//
// 判定顺序固定，第一条命中即返回（design.md「闸门语义」）：
//
//  1. 已有子任务          → 放行（父做规划，不做实现）
//  2. decompose_reason 非空 → 放行（显式声明不拆）
//  3. 超阈值              → 拒：列出超出的信号与各自阈值，给拆 / 不拆两条路径
//  4. 其余                → 拒：只说「先写不拆理由」，给具体命令
//
// 排在 `--allow-empty-context` 之前是刻意的：两者正交，任一不过都该拒，
// 但先报的那条必须是「需求太大」——它是这一步真正的决策，缺失的清单是它的下游。
//
// 拒绝走普通 error（退出码 1），因为它是「任务当前的规划状态不允许开工」，
// 不是命令写错了。文案必须可执行（req:cli-contract#cli-discovery-contract）：
// 只说「未通过拆分判定」，agent 会再猜一轮该怎么过。
func (a *App) checkDecomposition(root, ref string) error {
	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		// 解析失败留给 StartTask 报它自己的错：同一个失败只该有一个诊断。
		return nil
	}
	t, err := specrune.LoadTask(taskDir)
	if err != nil || t == nil {
		// 读不出来的 task.json 由 StartTask 的既有路径处理（它要保证会话指针
		// 与状态的一致性），这里不抢答。
		return nil
	}
	if len(t.Children) > 0 {
		return nil
	}
	if strings.TrimSpace(t.DecomposeReason) != "" {
		return nil
	}

	c := specrune.TaskComplexityFor(t)
	if c.Over {
		return fmt.Errorf("拒绝开始：%s 未通过拆分判定\n"+
			"  %s\n"+
			"  两条路径：\n"+
			"    拆分:  specrune task create \"<子标题>\" --slug %s-part1 --description \"<描述>\" --parent %s\n"+
			"            （无关联的切片不加 --parent，各自独立）\n"+
			"    不拆:  specrune task set-decompose %s \"<为什么可以一个任务做完>\"",
			t.DirName, strings.Join(c.Reasons, "，"), t.Name(), t.DirName, t.DirName)
	}
	return fmt.Errorf("拒绝开始：%s 还没做过拆分判定\n"+
		"  验收标准 %d 条（阈值 %d），交付物 %d 个（阈值 %d）——未超阈值，所以只差一句理由。\n"+
		"  确实不拆:  specrune task set-decompose %s \"<为什么可以一个任务做完>\"\n"+
		"  要拆:      specrune task create \"<子标题>\" --slug %s-part1 --description \"<描述>\" --parent %s",
		t.DirName, c.Acceptance, c.ThresholdAcc, c.Deliverables, c.ThresholdDel,
		t.DirName, t.Name(), t.DirName)
}

// taskSetDecompose 写「不拆的理由」（req:task-decomposition#task-decomposition-keys）。
//
// 空理由直接 UsageError：写进空串等于让任务看起来「已判定」，而 `task start`
// 的闸门会放行——那正是这个字段要防的形态。
func (a *App) taskSetDecompose(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	reason := strings.TrimSpace(flags.arg(1))
	if reason == "" {
		// 理由里极可能带空格，位置参数形态最容易踩「忘了加引号」。
		reason = strings.TrimSpace(flags.flag("reason"))
	}
	if ref == "" || reason == "" {
		return usagef("用法: specrune task set-decompose <任务> \"<为什么可以一个任务做完>\"\n" +
			"  理由必填：留空等于没做判定，specrune task start 仍会拒绝")
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		return err
	}
	if err := specrune.SetTaskDecomposeReason(taskDir, reason); err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"ok": true, "decomposeReason": reason})
	}
	a.ui().OKf("%s decompose_reason = %s", a.ui().OkMark(), a.ui().Bold(reason))
	return nil
}

// taskNext 列出当前可开工的子任务（req:task-decomposition#task-next-contract）。
//
// 无参数时取当前会话活跃任务的父任务：活跃任务是父任务则取自己，是子任务则取
// 它的父。两条都不命中就报 UsageError——「猜一个看起来像父的任务」会让 agent
// 在错误的树上取活，而这条命令是循环的入口，猜错的代价是整轮跑偏。
func (a *App) taskNext(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	_, contextKey, err := a.sessionWithTicket("next", ref, flags)
	if err != nil {
		return err
	}

	parentRef := ref
	if parentRef == "" {
		parentRef, err = resolveNextParent(root, contextKey)
		if err != nil {
			return err
		}
	}

	res, err := specrune.NextSubtasks(root, parentRef)
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}

	u := a.ui()
	for _, w := range res.Warnings {
		a.uiErr().Warn("警告: %s", w)
	}
	u.Printf("%s %s\n", u.Muted("父任务:"), u.Bold(res.Parent))
	if len(res.Ready) == 0 {
		fmt.Fprintln(a.Stdout, "没有可开工的子任务。")
	} else {
		u.Println()
		u.Println(u.Bold("可开工:"))
		for _, r := range res.Ready {
			u.Printf("  %s %s %s\n", u.Bold(fmt.Sprintf("%-34s", r.Ref)),
				u.StatusPill(statusLabel(r.Status), 12), r.Title)
		}
	}
	if len(res.Blocked) > 0 {
		u.Println()
		u.Println(u.Bold("等待依赖:"))
		for _, b := range res.Blocked {
			waiting := strings.Join(b.WaitingOn, ", ")
			if waiting == "" {
				waiting = "父任务未收尾"
			}
			u.Printf("  %s %s  ← %s\n", u.Bold(fmt.Sprintf("%-34s", b.Ref)), b.Title, u.Muted(waiting))
		}
	}
	return nil
}

// resolveNextParent 在无参数时定位 `task next` 要列的父任务。
//
// 会话没有活跃任务、或活跃任务既不是父任务也没有父任务时返回 UsageError（退出码 2）：
// 这不是「环境不对」，而是「输入不足以确定一棵树」——让 agent 直接改成
// `task next <父任务>`，而不是先去排查目录。
//
// 只认活跃树：父任务已归档时它的子任务也已各自收口，列出来没有可执行动作。
func resolveNextParent(root, contextKey string) (string, error) {
	active := specrune.ResolveActiveTask(root, contextKey)
	if active.TaskRef == "" || active.Stale {
		return "", usagef("没有活跃任务，无法推断要列哪个父任务：specrune task next <父任务>")
	}
	dir, err := specrune.ResolveTaskDir(active.TaskRef, root)
	if err != nil {
		return "", usagef("活跃任务 %s 无法解析（%v）：specrune task next <父任务>", active.TaskRef, err)
	}
	t, err := specrune.LoadTask(dir)
	if err != nil || t == nil {
		return "", usagef("活跃任务 %s 的 task.json 读不出来：specrune task next <父任务>", active.TaskRef)
	}
	if len(t.Children) > 0 {
		return t.DirName, nil
	}
	if t.Parent != "" {
		return t.Parent, nil
	}
	return "", usagef("%s 既不是父任务也没有父任务：specrune task next <父任务>", t.DirName)
}

func (a *App) taskList(args []string) error {
	flags := parseArgs(args, "mine", "json", "all", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	_, contextKey, err := a.session(flags)
	if err != nil {
		return err
	}

	var res ipc.TaskListResult
	if err := localTaskList(root, contextKey, &res); err != nil {
		return err
	}

	dev := specrune.Developer(root)
	statusFilter := flags.flag("status")
	mine := flags.boolFlag("mine")

	filter := func(items []ipc.TaskSummary) []ipc.TaskSummary {
		var out []ipc.TaskSummary
		for _, t := range items {
			if mine && (t.Assignee == "" || t.Assignee != dev) {
				continue
			}
			if statusFilter != "" && t.Status != statusFilter {
				continue
			}
			out = append(out, t)
		}
		return out
	}

	active := filter(res.Tasks)
	archived := filter(res.Archive)

	// 按创建时间倒序。上游把任务目录名做成 `MM-DD-slug`，跨年之后
	// 目录名字典序就不再等于时间序（`01-05` 会排在 `12-20` 前面），
	// 所以这里用 task.json 里的 createdAt 而不是目录名。缺失 createdAt 的
	// 任务（手工建目录、旧数据）排到最后，而不是被当成「最早」。
	sortByCreatedDesc := func(items []ipc.TaskSummary) {
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i].CreatedAt, items[j].CreatedAt
			if a == "" || b == "" {
				return a != "" && b == ""
			}
			if a != b {
				return a > b
			}
			return items[i].Dir < items[j].Dir
		})
	}
	sortByCreatedDesc(active)
	sortByCreatedDesc(archived)

	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"tasks": active, "archive": archived})
	}

	showAll := flags.boolFlag("all")
	shownActive := active
	if !showAll && len(shownActive) > taskListRowLimit {
		shownActive = shownActive[:taskListRowLimit]
	}
	// 空上下文告警在默认视图里收成一行计数：24 个任务就是 24 行同义警告，
	// 它曾把「默认 brief」的缩减吃掉近一半。`--all` 是逐条查看的出口。
	emptyContext := 0
	for _, t := range active {
		if t.ContextCount == 0 {
			emptyContext++
		}
	}

	summary := fmt.Sprintf("任务列表：活跃 %d 条", len(active))
	// --all 是 task list 的「看全」出口：与 --full 同级，超过 4KB 也不能换成
	// 摘要 + 报告路径，否则「展开完整清单」这句帮助就是假话。
	return a.boundedTextOutput(root, "task list", summary, showAll, func() error {
		if len(active) == 0 {
			fmt.Fprintln(a.Stdout, "没有活跃任务。")
		} else {
			u := a.ui()
			u.Println(u.Bold(fmt.Sprintf("活跃任务 (%d):", len(active))))
			for _, t := range shownActive {
				// 列扫读线：活跃指示（活动色）→ ID（bold）→ 状态药丸（语义色）
				// → 优先级（P1 注意色）→ 标题 → 进度阵列 → 负责人（弱化）。
				// 补齐在着色前做：着色后的串混入 ANSI，pad 会数错。
				marker := "  "
				if t.Active {
					marker = u.Accent(u.Sym(ui.SymCurrent) + " ")
				}
				line := fmt.Sprintf("%s%s %s %s %s",
					marker,
					u.Bold(fmt.Sprintf("%-34s", t.Dir)),
					u.StatusPill(statusLabel(t.Status), 12),
					priorityCell(u, t.Priority),
					t.Title)
				if done := childProgress(u, t); done != "" {
					line += "  " + done
				}
				if len(t.DependsOn) > 0 {
					line += "  " + u.Muted("<- "+strings.Join(t.DependsOn, ", "))
				}
				if t.Assignee != "" {
					line += "  " + u.Muted("@"+t.Assignee)
				}
				u.Println(line)
				if showAll && t.ContextCount == 0 {
					u.Warn("     注意: 上下文清单为空，子代理将在零规范上下文下运行")
				}
			}
			// 长列表只报计数：条数本身就是信息，逐行展开是长尾成本的来源。
			// `--all` 同时承担「展开完整清单」的出口（含归档）。
			if len(active) > len(shownActive) {
				u.Println(u.Muted(fmt.Sprintf("  …还有 %d 条（共 %d 条；--all 展开完整清单）",
					len(active)-len(shownActive), len(active))))
			}
			if !showAll && emptyContext > 0 {
				u.Warn("%s", fmt.Sprintf("     注意: %d 个任务的上下文清单为空，子代理将在零规范上下文下运行（--all 逐条标注）", emptyContext))
			}
		}

		if showAll && len(archived) > 0 {
			u := a.ui()
			u.Println(u.Bold(fmt.Sprintf("\n已归档 (%d):", len(archived))))
			for _, t := range archived {
				u.Printf("  %s %s %s %s  %s\n",
					u.Bold(fmt.Sprintf("%-34s", t.Dir)),
					u.StatusPill(statusLabel(t.Status), 12),
					priorityCell(u, t.Priority),
					t.Title,
					u.Muted("["+t.ArchiveMonth+"]"))
			}
		} else if !showAll && len(archived) > 0 {
			a.ui().Println(a.ui().Muted(fmt.Sprintf("已归档 %d 条（--all 查看）", len(archived))))
		}
		return nil
	})
}

// taskListRowLimit 是 task list 默认展开的活跃任务条数上限（PRD R2）。
const taskListRowLimit = 20

// archiveMonthRe 限制 list-archive 的月份入参形态。
//
// 上游不校验，但月份要直接拼进归档路径，一个 `../../` 就能把列表命令
// 变成目录探测；这里收窄成 YYYY-MM，同时与归档目录的命名一致。
var archiveMonthRe = regexp.MustCompile(`^\d{4}-\d{2}$`)

// taskListArchive 实现 `task list-archive [month]`，与上游 task.py 同名命令对齐：
// 不带月份列出各归档月份与任务数；带月份列出该月归档的任务目录。
func (a *App) taskListArchive(args []string) error {
	flags := parseArgs(args, "help", "h")
	// req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」：短路必须早于 requireRepo 与月份校验。
	// 少了它 `--help` 会落进 arg(0) 被当月份，撞 archiveMonthRe 报出
	// 「月份格式应为 YYYY-MM」——把帮助令牌当成用户输入的报错，正是 req:cli-contract#cli-discovery-background
	// 说的「agent 自我纠错通道被堵死」。
	if flags.boolFlag("help", "h") || (len(args) > 0 && args[0] == "help") {
		a.taskHelp()
		return nil
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	month := flags.arg(0)
	if month != "" && !archiveMonthRe.MatchString(month) {
		return usagef("月份格式应为 YYYY-MM，得到 %q", month)
	}

	archiveDir := filepath.Join(specrune.TasksDir(root), "archive")
	fmt.Fprintln(a.Stdout, "已归档任务:")
	fmt.Fprintln(a.Stdout)

	if month != "" {
		entries, err := os.ReadDir(filepath.Join(archiveDir, month))
		if err != nil {
			fmt.Fprintf(a.Stdout, "  %s 没有归档\n", month)
			return nil
		}
		fmt.Fprintf(a.Stdout, "[%s]\n", month)
		for _, e := range entries {
			if e.IsDir() {
				fmt.Fprintf(a.Stdout, "  - %s/\n", e.Name())
			}
		}
		return nil
	}

	entries, err := os.ReadDir(archiveDir)
	if err != nil {
		// 没有归档目录 = 从未归档过任务，这是正常状态不是错误。
		fmt.Fprintln(a.Stdout, "  (无)")
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		count := 0
		if months, err := os.ReadDir(filepath.Join(archiveDir, e.Name())); err == nil {
			for _, m := range months {
				if m.IsDir() {
					count++
				}
			}
		}
		fmt.Fprintf(a.Stdout, "[%s] - %d 个任务\n", e.Name(), count)
	}
	return nil
}

// childProgress 子任务进度阵列：1 ■ = 1 项（req:cli-contract#cli-interaction-style）；无子任务不显示。
func childProgress(u *ui.Env, t ipc.TaskSummary) string {
	if len(t.Children) == 0 {
		return ""
	}
	return u.Items(t.ChildDone, len(t.Children))
}

// priorityCell 优先级列：P1 落注意色（design.md §1），其余素面；
// 定宽补齐在着色前完成。
func priorityCell(u *ui.Env, prio string) string {
	cell := fmt.Sprintf("%-4s", prio)
	if prio == "P1" {
		return u.WarnText(cell)
	}
	return cell
}

func localTaskList(root, contextKey string, res *ipc.TaskListResult) error {
	active := specrune.ResolveActiveTask(root, contextKey)
	activeRef := ""
	if active.TaskRef != "" && !active.Stale {
		activeRef = filepath.Base(active.TaskRef)
	}
	tasks, err := specrune.IterActiveTasks(specrune.TasksDir(root))
	if err != nil {
		return err
	}
	statuses := specrune.StatusMap(tasks)
	res.Tasks = make([]ipc.TaskSummary, 0, len(tasks))
	res.TotalActive = len(tasks)
	for _, t := range tasks {
		res.Tasks = append(res.Tasks, summaryFrom(t, statuses, activeRef))
	}
	archived, _ := specrune.IterArchivedTasks(root)
	res.Archive = make([]ipc.TaskSummary, 0, len(archived))
	for _, t := range archived {
		res.Archive = append(res.Archive, summaryFrom(t, statuses, activeRef))
	}
	return nil
}

func summaryFrom(t *specrune.TaskInfo, statuses map[string]string, activeRef string) ipc.TaskSummary {
	raw := specrune.TaskSummaryOf(t, statuses, activeRef)
	s := ipc.TaskSummary{
		Dir: t.DirName, Name: t.Name(), Title: t.Title,
		Status: specrune.DisplayStatus(t, statuses), Priority: t.Priority,
		Assignee: t.Assignee, Package: t.Package, Children: t.Children, Parent: t.Parent,
		DependsOn: t.DependsOn, DecomposeReason: t.DecomposeReason,
		CreatedAt: t.CreatedAt(), CompletedAt: t.CompletedAt(),
		Path: t.Directory, Active: t.DirName == activeRef,
	}
	if s.Children == nil {
		s.Children = []string{}
	}
	if s.DependsOn == nil {
		s.DependsOn = []string{}
	}
	if v, ok := raw["hasPrd"].(bool); ok {
		s.HasPRD = v
	}
	if v, ok := raw["hasDesign"].(bool); ok {
		s.HasDesign = v
	}
	if v, ok := raw["hasImpl"].(bool); ok {
		s.HasImplement = v
	}
	if v, ok := raw["contextCnt"].(int); ok {
		s.ContextCount = v
	}
	if v, ok := raw["childDone"].(int); ok {
		s.ChildDone = v
	}
	if v, ok := raw["implDone"].(int); ok {
		s.ImplDone = v
	}
	if v, ok := raw["implTotal"].(int); ok {
		s.ImplTotal = v
	}
	if v, ok := raw["archived"].(bool); ok {
		s.Archived = v
	}
	if v, ok := raw["archiveMonth"].(string); ok {
		s.ArchiveMonth = v
	}
	if v, ok := raw["specRefs"].([]string); ok {
		s.SpecRefs = v
	}
	if v, ok := raw["worktreePath"].(string); ok {
		s.WorktreePath = v
	}

	// 外部追踪与在线正文：都在 task.json 的 meta 里，不联网。
	meta := t.Meta()
	if v, ok := meta["tracker"].(string); ok {
		s.Tracker = v
	}
	if v, ok := meta["tracker_remote_state"].(string); ok {
		s.TrackerRemoteState = v
	}
	if root := specrune.FindRepoRoot(t.Directory); root != "" && specrune.IsOnlineTracker(root) {
		s.Online = true
		if cached, ok := specrune.TaskCachedBody(root, t); ok {
			s.DocCache = specrune.TaskDocCacheRel(root, t.DirName)
			s.DocCacheFetched = cached.Fetched
			_, s.HasPRD = specrune.DocSection(cached.Body, specrune.DocPRD)
			_, s.HasDesign = specrune.DocSection(cached.Body, specrune.DocDesign)
			_, s.HasImplement = specrune.DocSection(cached.Body, specrune.DocImplement)
		}
	}
	return s
}

func (a *App) taskShow(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	if ref == "" {
		return usagef("需要一个任务名：specrune task show <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	_, contextKey, err := a.session(flags)
	if err != nil {
		return err
	}

	var res ipc.TaskSummary
	var t *specrune.TaskInfo
	// mode 写坏就报错：静默按 local 显示会让用户以为正文在本地。
	if _, merr := specrune.TrackerModeChecked(root); merr != nil {
		return merr
	}
	{
		found, lerr := specrune.FindTask(root, ref)
		if lerr != nil {
			return lerr
		}
		t = found
		tasks, _ := specrune.IterActiveTasks(specrune.TasksDir(root))
		active := specrune.ResolveActiveTask(root, contextKey)
		activeRef := ""
		if active.TaskRef != "" {
			activeRef = filepath.Base(active.TaskRef)
		}
		res = summaryFrom(t, specrune.StatusMap(tasks), activeRef)
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}

	// 详情页：字段标签弱化（元数据语义），状态用药丸，实体标题 bold；
	// 子任务进度用固定刻度阵列（1 ■ = 1 项，req:cli-contract#cli-interaction-style）。对齐空格随标签
	// 进弱化段，与原版面逐字一致。
	u := a.ui()
	u.Println(u.Bold(res.Title))
	u.Printf("%s%s\n", u.Muted("  目录:     "), res.Dir)
	u.Printf("%s%s\n", u.Muted("  状态:     "), u.StatusPill(statusLabel(res.Status), 0))
	u.Printf("%s%s\n", u.Muted("  优先级:   "), res.Priority)
	u.Printf("%s%s\n", u.Muted("  负责人:   "), dashIfEmpty(res.Assignee))
	u.Printf("%s%s\n", u.Muted("  创建:     "), dashIfEmpty(res.CreatedAt))
	if res.WorktreePath != "" {
		// 只在有值时增行（req:sessions-memory#task-worktree-path-record）：未用 worktree 的任务详情逐字节不变。
		u.Printf("%s%s\n", u.Muted("  worktree: "), res.WorktreePath)
	}
	if res.Parent != "" {
		u.Printf("%s%s\n", u.Muted("  父任务:   "), res.Parent)
	}
	if len(res.Children) > 0 {
		u.Printf("%s%s %s\n", u.Muted("  子任务:   "),
			strings.Join(res.Children, ", "), u.Items(res.ChildDone, len(res.Children)))
	}
	if len(res.DependsOn) > 0 {
		u.Printf("%s%s\n", u.Muted("  依赖:     "), strings.Join(res.DependsOn, ", "))
	}
	if res.DecomposeReason != "" {
		u.Printf("%s%s\n", u.Muted("  不拆理由: "), res.DecomposeReason)
	}
	if res.Archived {
		u.Printf("%s%s\n", u.Muted("  已归档:   "), u.Muted(res.ArchiveMonth))
	}
	u.Println(u.Bold("  产物:"))
	if res.Online {
		// 在线模式的正文在远端分节里，写 "prd.md" 会让人去找一个不存在的文件。
		u.Printf("%s%s\n", u.Muted("    prd 分节       "), presence(u, res.HasPRD))
		u.Printf("%s%s\n", u.Muted("    design 分节    "), presence(u, res.HasDesign))
		u.Printf("%s%s\n", u.Muted("    implement 分节 "), presence(u, res.HasImplement))
	} else {
		u.Printf("%s%s\n", u.Muted("    prd.md         "), presence(u, res.HasPRD))
		u.Printf("%s%s\n", u.Muted("    design.md      "), presence(u, res.HasDesign))
		u.Printf("%s%s\n", u.Muted("    implement.md   "), presence(u, res.HasImplement))
	}
	u.Printf("%s%d\n", u.Muted("    上下文条目     "), res.ContextCount)
	if res.Tracker != "" {
		line := res.Tracker
		if res.TrackerRemoteState != "" {
			line += u.Muted("（远端 " + res.TrackerRemoteState + "）")
		}
		u.Printf("%s%s\n", u.Muted("  追踪:     "), line)
	}
	if res.Online {
		a.showOnlineTaskBody(root, t, res, u)
	}
	return nil
}

// presence 产物存在性：✓ 落成功色，缺失保持弱化的 -。
func presence(u *ui.Env, ok bool) string {
	if ok {
		return u.OkMark()
	}
	return u.Muted("-")
}

// remoteStateHint 在归档时判断远端是否还开着，返回一条提醒（空串 = 不用提）。
//
// 只读本地记的 tracker_remote_state，不联网：归档是本地收尾动作，抓不到远端也不该变慢。
// 「还开着」的判据交给 tracker.IsOpenState：三平台词表不一（GitHub open、GitLab opened、
// Azure 的 New/Active/…），在这里写死两个值会让 GitLab 与 Azure 上永远不提醒。
func remoteStateHint(t *specrune.TaskInfo) string {
	if t == nil {
		return ""
	}
	// 有 PR 就靠它关：PR body 里的 Closes 在合并时关 issue，再推一次是重复动作。
	// 收尾发生在合并之前（req:task-lifecycle#wrapup-rides-the-pr），此刻远端必然
	// 还开着——提醒只会让人以为漏了一步。
	if ref, _ := t.Meta()["pr_ref"].(string); strings.TrimSpace(ref) != "" {
		return ""
	}
	state, _ := t.Meta()["tracker_remote_state"].(string)
	if !tracker.IsOpenState(state) {
		return ""
	}
	return "远端 issue 仍是 " + state + "：收尾请跑 specrune task tracker push " + t.DirName
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func (a *App) taskArchive(args []string) error {
	flags := parseArgs(args, "skip-branch-validation", "no-commit", "json", "verbose", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	if ref == "" {
		return usagef("需要一个任务名：specrune task archive <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	skip, noCommit := flags.boolFlag("skip-branch-validation"), flags.boolFlag("no-commit")

	var remote struct {
		DirName     string   `json:"dirName"`
		ArchivedRef string   `json:"archivedRef"`
		Month       string   `json:"month"`
		Committed   bool     `json:"committed"`
		Warnings    []string `json:"warnings"`
	}
	ares, err := specrune.ArchiveTask(root, specrune.ArchiveParams{
		Ref: ref, SkipBranchValidation: skip, NoCommit: noCommit, Goal: boundGoalWrite(flags),
	})
	if err != nil {
		return err
	}
	remote.DirName, remote.ArchivedRef = ares.DirName, ares.ArchivedRef
	remote.Month, remote.Committed, remote.Warnings = ares.Month, ares.Committed, ares.Warnings
	// 在线模式：归档后远端 issue 常常还开着。只提醒、不自动推（推是显式动作，
	// 归档命令不该偷偷联网）。判据用本地记的远端状态，不联网。
	if archived, lerr := specrune.LoadTask(filepath.Join(root, filepath.FromSlash(ares.ArchivedRef))); lerr == nil {
		if hint := remoteStateHint(archived); hint != "" {
			remote.Warnings = append(remote.Warnings, hint)
		}
	}
	if flags.boolFlag("json") {
		return a.printJSON(remote)
	}
	for _, w := range remote.Warnings {
		a.uiErr().Warn("警告: %s", w)
	}
	u := a.ui()
	// 提交状态必须如实可见（req:cli-contract#ipc-payload-contract）：压缩成一行时
	// 不再另起一行，但仍逐字表达「提交了没有」。
	commitNote := ""
	if remote.Committed {
		commitNote = "（已自动提交）"
	} else if !noCommit {
		// 不预设原因——禁用、pathspec 过滤、无需提交都会走到这里，
		// 操作层失败另有 stderr 警告。
		commitNote = "（未自动提交）"
	}
	if !flags.boolFlag("verbose") {
		u.Println(u.OkMark() + " 已归档: " + u.Bold(remote.DirName) + " -> archive/" + remote.Month + "/" + u.Muted(commitNote))
		return nil
	}
	u.OKf("%s 已归档: %s -> archive/%s/", u.OkMark(), u.Bold(remote.DirName), remote.Month)
	if remote.Committed {
		u.OK(fmt.Sprintf("chore(task): archive %s", remote.DirName), "已自动提交")
	} else if !noCommit {
		fmt.Fprintln(a.Stdout, "说明: 归档移动未进 git（未执行自动提交）。")
	}
	fmt.Fprintln(a.Stdout, remote.ArchivedRef)
	return nil
}

func (a *App) taskRename(args []string) error {
	flags := parseArgs(args, "dry-run", "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	newSlug := strings.TrimSpace(flags.arg(1))
	if ref == "" || newSlug == "" {
		return usagef("用法: specrune task rename <任务> <新slug> [--dry-run]")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	dry := flags.boolFlag("dry-run")

	res, rerr := specrune.RenameTask(root, specrune.RenameParams{Ref: ref, NewSlug: newSlug, DryRun: dry})
	if rerr != nil {
		return rerr
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}

	prefix := ""
	if dry {
		prefix = "[dry-run] "
	}
	fmt.Fprintf(a.Stdout, "%srename: %s -> %s\n", prefix, res.OldName, res.NewName)
	fmt.Fprintf(a.Stdout, "  dir: %s -> %s\n", res.OldRel, res.NewRel)
	for _, id := range res.Identity {
		fmt.Fprintf(a.Stdout, "  task.json %s: %q -> %q\n", id[0], id[1], id[2])
	}
	for _, p := range res.JSONL {
		fmt.Fprintf(a.Stdout, "  jsonl: %s\n", p)
	}
	for _, p := range res.Backrefs {
		fmt.Fprintf(a.Stdout, "  backref: %s\n", p)
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(a.Stderr, "警告: "+w)
	}
	if len(res.Reported) > 0 {
		fmt.Fprintf(a.Stdout, "\n以下位置仍提到旧名（未自动改写，请人工确认）:\n")
		for _, r := range res.Reported {
			fmt.Fprintf(a.Stdout, "  %s:%d\n", r.Path, r.Line)
		}
	}
	if len(res.Unreadable) > 0 {
		fmt.Fprintf(a.Stdout, "\n以下 task.json 读取失败，其中的引用既未改写也无法排除:\n")
		for _, p := range res.Unreadable {
			fmt.Fprintf(a.Stdout, "  %s\n", p)
		}
	}
	if !dry {
		if res.SessionsMoved > 0 {
			fmt.Fprintf(a.Stdout, "\n已重指 %d 个会话指针。\n", res.SessionsMoved)
		}
	}
	return nil
}

// addContextResult 是单条清单写入的结果。键集是单文件 --json 形态的既有契约，
// 逐字保留（req:core/cli-command-surface#json-bypass-discipline 之外还有兼容性：
// 已有脚本按这些键读）。
type addContextResult struct {
	Added   bool   `json:"added"`
	Already bool   `json:"already"`
	File    string `json:"file"`
	Reason  string `json:"reason"`
	Count   int    `json:"count"`
}

// addContextBatchResult 是批量形态的载荷。单文件形态不套这层壳——
// 那会改掉既有 --json 字段；批量是新增面，因此另开形状。
type addContextBatchResult struct {
	Added   int                `json:"added"`
	Already int                `json:"already"`
	Entries []addContextResult `json:"entries"`
}

const addContextUsage = "用法: specrune task add-context <任务> <implement|check> <文件> [原因]\n" +
	"      批量: specrune task add-context <任务> <implement|check> --file <文件>... [--reason <原因>]..."

func (a *App) taskAddContext(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	ref, action, positionalFile := flags.arg(0), flags.arg(1), flags.arg(2)
	files := flags.multi("file")
	// 裸 --file（后面没有值）会落进 bools，静默忽略就等于丢条目。
	if flags.bools["file"] {
		return usagef("--file 需要文件路径\n%s", addContextUsage)
	}
	// 任务与动作是两种形态共用的前置：批量形态若不在这里拦，空 ref 会拖到
	// ResolveTaskDir 才失败（退出码 1），与单文件形态的 2 不一致。
	if ref == "" || action == "" {
		return usagef("%s", addContextUsage)
	}
	if len(files) > 0 && positionalFile != "" {
		return usagef("单文件位置参数与 --file 不能混用\n%s", addContextUsage)
	}
	if len(files) == 0 && positionalFile == "" {
		return usagef("%s", addContextUsage)
	}

	if len(files) > 0 {
		// 空路径必须在循环之前拒绝：否则第二条为空时第一条已落盘，
		// 而且退出码会是 1（AppendContextEntry 的 I/O 错）而不是用法错的 2。
		for _, f := range files {
			if strings.TrimSpace(f) == "" {
				return usagef("--file 的路径不能为空\n%s", addContextUsage)
			}
		}
		return a.taskAddContextBatch(root, ref, action, files, flags)
	}

	reason := flags.arg(3)
	if reason == "" {
		reason = flags.flag("reason")
	}
	var remote addContextResult
	err = localAddContext(root, ref, action, positionalFile, reason, &remote)
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(remote)
	}
	if remote.Already {
		fmt.Fprintf(a.Stdout, "已存在，跳过: %s\n", remote.File)
		return nil
	}
	a.ui().OK(remote.File, "已加入 %s", action)
	return nil
}

// taskAddContextBatch 是 --file 批量形态：一次追加多条，顺序与 --file 的给出顺序一致。
//
// 逐条追加而不整份重写：jsonl 是追加式清单（req:core/disk-format#artifacts-and-manifest），
// 按 file 去重后重跑同一条命令即收敛——中途 I/O 失败留下的是已写入的前缀，
// 不会出现「少写一条却报成功」。
//
// 独立成函数而不是挤在 taskAddContext 里，是为了让 --json 出口的检查点有稳定
// 锚点（taskAddContextBatch#1）：单文件形态的旧锚点 taskAddContext#1 因此不动。
func (a *App) taskAddContextBatch(root, ref, action string, files []string, flags *argSet) error {
	reasons, err := addContextReasons(flags, len(files))
	if err != nil {
		return err
	}
	batch := addContextBatchResult{Entries: make([]addContextResult, 0, len(files))}
	for i, file := range files {
		var one addContextResult
		if err := localAddContext(root, ref, action, file, reasons[i], &one); err != nil {
			return err
		}
		if one.Already {
			batch.Already++
		} else {
			batch.Added++
		}
		batch.Entries = append(batch.Entries, one)
	}
	if flags.boolFlag("json") {
		return a.printJSON(batch)
	}
	// 一次调用只打一行汇总：条目数按「新增」计，跳过的另起括号计数。
	summary := fmt.Sprintf("已加入 %s: %d 条", strings.ToLower(action), batch.Added)
	if batch.Already > 0 {
		summary += fmt.Sprintf("（已存在跳过 %d 条）", batch.Already)
	}
	a.ui().OKf("%s %s", a.ui().OkMark(), summary)
	return nil
}

// addContextReasons 把可重复的 --reason 展开成与 files 等长的原因列表。
//
// 三种合法形态：不写（全空）、写一条（用于全部）、逐条配对（数量相等）。
// 数量对不上时报错而不是静默截断——静默会让「第三条的 reason 丢了」这种
// 数据损失看起来像成功。
func addContextReasons(flags *argSet, n int) ([]string, error) {
	if flags.bools["reason"] {
		return nil, usagef("--reason 需要文本\n%s", addContextUsage)
	}
	reasons := flags.multi("reason")
	switch {
	case len(reasons) == 0:
		return make([]string, n), nil
	case len(reasons) == 1:
		out := make([]string, n)
		for i := range out {
			out[i] = reasons[0]
		}
		return out, nil
	case len(reasons) == n:
		return reasons, nil
	default:
		return nil, usagef("--reason 给了 %d 条，--file 有 %d 个：数量必须相等，或只给一条用于全部\n%s",
			len(reasons), n, addContextUsage)
	}
}

func localAddContext(root, ref, action, file, reason string, out *addContextResult) error {
	var name string
	switch strings.ToLower(action) {
	case "implement":
		name = specrune.FileImplementJL
	case "check":
		name = specrune.FileCheckJL
	default:
		return usagef("action 必须是 implement 或 check，收到 %q", action)
	}
	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		return err
	}
	exists, count := specrune.ContainsContextEntry(taskDir, name, file)
	if exists {
		out.Already, out.File, out.Count = true, filepath.ToSlash(file), count
		return nil
	}
	if err := specrune.AppendContextEntry(taskDir, name, file, reason); err != nil {
		return err
	}
	out.Added, out.File, out.Reason = true, filepath.ToSlash(file), reason
	return nil
}

func (a *App) taskListContext(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := flags.arg(0)
	if ref == "" {
		return usagef("用法: specrune task list-context <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		return err
	}

	out := map[string]any{}
	for _, name := range []string{specrune.FileImplementJL, specrune.FileCheckJL} {
		rows, rerr := specrune.ReadContextFile(filepath.Join(taskDir, name))
		if rerr != nil {
			out[name] = map[string]any{"error": rerr.Error()}
			continue
		}
		real := specrune.RealEntries(rows)
		entries := make([]map[string]string, 0, len(real))
		for _, r := range real {
			entries = append(entries, map[string]string{"file": r.File, "reason": r.Reason})
		}
		// 坏行也列出来（键恒在）：count 只数生效的条目，但手改写坏的行得有地方看见。
		skipped := specrune.SkippedEntries(rows)
		skips := make([]map[string]any, 0, len(skipped))
		for _, r := range skipped {
			skips = append(skips, map[string]any{"line": r.Line, "reason": r.Skipped})
		}
		out[name] = map[string]any{"entries": entries, "count": len(real), "skipped": skips}
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	for _, name := range []string{specrune.FileImplementJL, specrune.FileCheckJL} {
		m, _ := out[name].(map[string]any)
		if m == nil {
			continue
		}
		entries, _ := m["entries"].([]map[string]string)
		fmt.Fprintf(a.Stdout, "%s (%d 条)\n", name, len(entries))
		if len(entries) == 0 {
			fmt.Fprintln(a.Stdout, "  （空——子代理会拿到零规范上下文）")
		}
		for _, e := range entries {
			fmt.Fprintf(a.Stdout, "  %s\n      %s\n", e["file"], e["reason"])
		}
		skips, _ := m["skipped"].([]map[string]any)
		for _, s := range skips {
			fmt.Fprintf(a.Stdout, "  第 %v 行未生效：%v\n", s["line"], s["reason"])
		}
	}
	return nil
}

func (a *App) taskValidate(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := flags.arg(0)
	if ref == "" {
		return usagef("用法: specrune task validate <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	// 显式任务引用不读取当前会话。
	problems := specrune.ValidateProject(root, ref, "")

	// 退出码与输出形态无关（req:task-validate-contract#house-rule-exit-code）：有 problems = 1，json 也不例外，否则
	// 退出码与载荷互相矛盾——看退出码的消费者把不通过读成通过。形状照同族的
	// specsCheck（context.go），先算 code，json 侧打印完载荷再判。
	code := 0
	if len(problems) > 0 {
		code = 1
	}
	if flags.boolFlag("json") {
		if err := a.printJSON(map[string]any{"ok": len(problems) == 0, "problems": problems}); err != nil {
			return err
		}
		if code != 0 {
			// 载荷已输出过，只需退出码——silentExit 零打印，避免把清单再渲染一遍。
			return &silentExit{code: code}
		}
		return nil
	}
	if len(problems) == 0 {
		a.ui().OK("", "校验通过")
		return nil
	}
	u := a.ui()
	u.Println(u.Danger(fmt.Sprintf("发现 %d 个问题:", len(problems))))
	for _, p := range problems {
		fmt.Fprintln(a.Stdout, "  - "+p)
	}
	return &silentExit{code: 1}
}

func (a *App) taskLinkSubtask(args []string, link bool) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	parent, child := flags.arg(0), flags.arg(1)
	if parent == "" || child == "" {
		verb := "add-subtask"
		if !link {
			verb = "remove-subtask"
		}
		return usagef("用法: specrune task %s <父任务> <子任务>", verb)
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	parentName, childName, err := specrune.LinkSubtask(root, parent, child, link)
	if err != nil {
		return err
	}
	remote := map[string]any{"ok": true, "linked": link, "parent": parentName, "child": childName}
	if flags.boolFlag("json") {
		return a.printJSON(remote)
	}
	verb := "链接"
	if !link {
		verb = "解除链接"
	}
	a.ui().OKf("%s 已%s: %s <- %s", a.ui().OkMark(), verb, a.ui().Bold(parent), child)
	return nil
}

func (a *App) taskSetField(args []string, field string) error {
	// 六处死 --json（本函数与 update / uninstall）已于 2026-10-06 删除：
	// 声明即死是静默说谎，json_style_test.go 的声明点护栏禁止它回来。
	flags := parseArgs(args, "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}

	// 缺引用与 set-meta 的键值校验一律放在 requireRepo 之前（与 taskSetStatus
	// 同一条纪律）：用法错误必须以退出码 2 报出，而不是先被「这里不是
	// SpecRune 项目」的环境错误抢答——agent 靠一次报错自我纠错（req:cli-contract#cli-discovery-contract）。
	// 同族的 set-branch / set-scope 的取值校验仍在 requireRepo 之后：
	// req:task-lifecycle#task-cancel-and-setmeta 只改 set-meta 的报错形态，不动它们的既有退出码语义。
	ref := flags.arg(0)
	if ref == "" {
		if field == "meta" {
			return usagef("%s", setMetaUsage())
		}
		return usagef("用法: specrune task set-%s <任务> <值>", strings.ReplaceAll(field, "_", "-"))
	}

	// set-meta 的键与值是两个独立参数，通用文案里的「<值>」对它不成立——
	// usage 先算好，缺键、缺值、含 `=` 三条路径共用同一份说明。
	var key, value string
	if field == "meta" {
		metaUsage := setMetaUsage()
		key, value = flags.arg(1), flags.arg(2)
		// `K=V` 是 task create --meta 的形态，两处形态不一致是可预期的
		// 混淆源（2026-10-05 实录：`probe_key=probe` 被当成键名写进了
		// task.json）。不拦的话它一路落盘，只有一个空值暴露异常。
		if strings.Contains(key, "=") {
			return usagef("键 %q 里不能带 `=`：键与值是两个独立参数\n%s", key, metaUsage)
		}
		if strings.TrimSpace(key) == "" {
			return usagef("键不能是纯空白\n%s", metaUsage)
		}
		if strings.TrimSpace(value) == "" {
			return usagef("键 %q 需要一个非空值（不给值会静默写入空串）\n%s", key, metaUsage)
		}
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		return err
	}

	switch field {
	case "branch", "base_branch", "scope":
		v := flags.arg(1)
		if v == "" {
			return usagef("需要一个取值")
		}
		if err := specrune.SetTaskField(taskDir, field, v); err != nil {
			return err
		}
		a.ui().OKf("%s %s = %s", a.ui().OkMark(), field, a.ui().Bold(v))
	case "meta":
		if err := specrune.SetTaskMeta(taskDir, key, value); err != nil {
			return err
		}
		a.ui().OKf("%s meta.%s = %s", a.ui().OkMark(), key, a.ui().Bold(value))
	}
	return nil
}

// setMetaUsage 给出 set-meta 的参数形态，并在一次报错里点明它与
// `task create --meta K=V` 的区别（req:task-lifecycle#task-cancel-and-setmeta）。
//
// req:cli-contract#cli-discovery-contract 要求一次报错即可自我纠错：只说「用法: …」而不说清键与值怎么分，
// agent 会在 K=V 与位置参数之间再猜一轮——这正是实录里的那一次试错。
func setMetaUsage() string {
	return "用法: specrune task set-meta <任务> <键> <值>\n" +
		"  例: specrune task set-meta 09-26-rate-limit owner @alice\n" +
		"  注意: 键与值是两个独立参数；K=V 是 task create --meta 的形态"
}

// taskSetStatus 写任务状态（req:task-set-status-pathway#task-set-status-pathway：状态终结的正式通路）。
//
// 参数校验放在 requireRepo 之前：用法错误必须以退出码 2 报出，而不是先被
// 「这里不是 SpecRune 项目」的环境错误抢答——agent 靠一次报错自我纠错（req:cli-contract#cli-discovery-contract）。
func (a *App) taskSetStatus(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	status := strings.TrimSpace(flags.arg(1))
	if ref == "" {
		return usagef("用法: specrune task set-status <任务> <状态> [--note <文本>]\n  可用状态: %s",
			statusValues())
	}
	if status == "" {
		return usagef("需要一个状态：specrune task set-status <任务> <状态> [--note <文本>]\n  可用状态: %s",
			statusValues())
	}
	if !specrune.ValidTaskStatus(status) {
		// 不做状态转移图校验（req:task-set-status-pathway#set-status-contract）：只收窄取值，终态可逆回 in_progress。
		return usagef("非法状态 %q\n  可用状态: %s", status, statusValues())
	}

	// 裸 `--note`（末尾无值、或后跟的是另一个选项）会被 parseArgs 折成布尔
	// 标志，`--note=""` 同样没有内容——不拦就会静默丢掉备注还打印成功。
	// 失败必须可见（error-handling）：这是用法错误，退出码 2。
	note, notePresent := flags.raw("note")
	if strings.TrimSpace(note) == "" && (notePresent || flags.bools["note"]) {
		return usagef("--note 需要非空文本：specrune task set-status <任务> <状态> --note <文本>")
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		return err
	}

	res, err := specrune.SetTaskStatus(root, taskDir, status, note)
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}
	for _, w := range res.Warnings {
		a.uiErr().Warn("警告: %s", w)
	}
	u := a.ui()
	u.OKf("%s status = %s", u.OkMark(), u.Bold(res.Status))
	// 解绑提示只在真有指针被清时出现：没绑会话的终端上打印「已解除 0 个」
	// 会让人以为发生了什么。
	if res.ClearedPointers > 0 {
		u.OKf("%s 已解除 %d 个会话的任务绑定", u.OkMark(), res.ClearedPointers)
	}
	return nil
}

// statusValues 拼出错误文本里的状态清单：一次列出全部可用值，
// 让「试一下 + 看报错」这条自我纠错通道一次就走通（req:cli-contract#cli-discovery-contract / req:task-set-status-pathway#set-status-contract）。
func statusValues() string {
	return strings.Join(specrune.TaskStatusValues(), " / ")
}

// silentExit 表示「已经输出过结果，只需要一个非零退出码」。
//
// 单独立一个类型而不是直接返回 error：`task current` 在「没有活跃任务」
// 时是**正常结果**，打印一行「错误: ...」会把脚本里常见的
// `if specrune task current >/dev/null` 变成噪声满屏。
type silentExit struct{ code int }

func (e *silentExit) Error() string { return fmt.Sprintf("exit %d", e.code) }
