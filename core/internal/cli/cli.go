// Package cli 实现 specrune 命令行入口。
//
// 分层约定：命令**只走进程内直调**（`specrune.*` 或本包内的实现），
// 不经任何跨进程间接层。曾经的「远程优先 / 本地兜底」两跳已随守护进程
// 删除塌陷为一跳——「一个起不来的常驻进程不该让用户的 Agent 停在原地」
// 这条硬约束仍然成立，只是现在的形态变成了**结构上根本没有第二个进程**
// （req:architecture#injection-bridge-process-shape）。
package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"specrune/internal/specrune"
	"specrune/internal/ui"
)

// App 是一次 CLI 调用的上下文。
type App struct {
	Version string
	Stdout  io.Writer
	Stderr  io.Writer
	Stdin   io.Reader
	Cwd     string

	// 样式环境（req:cli-contract#cli-interaction-style）惰性构建：TTY/NO_COLOR/背景色探测在首次输出时做一次。
	// App 以指针流转不做值拷贝，字段可以安全挂在结构上。
	uiOut    *ui.Env
	uiErrEnv *ui.Env
	// uiProbe 是输出预算缓冲期间的「能力探测流」：探测在真实 stdout 上做，
	// 渲染仍写进缓冲。为 nil 时探测流就是 Stdout。
	uiProbe io.Writer
	// hookPerformanceSink is test/debug-only observation. It is intentionally
	// not shared between App instances or calls.
	hookPerformanceSink  func(hookPerformanceSample)
	hookPerformanceOnce  sync.Once
	hookPerformanceQueue chan hookPerformanceSample
	// inputReader 是 Stdin 的唯一行读取器，惰性创建。
	//
	// 每次询问新建 bufio.Reader 会把它多读进来的行丢掉：管道里连续答两问时
	// 第二问拿到 EOF（R1-05）。同一个 App 只允许一个 reader。
	inputReader *bufio.Reader
	// decideDeps 是 decide 命令的测试注入点；生产路径为 nil。
	decideDeps *decideTestDeps
}

// ui 返回绑定 Stdout 的样式环境（req:cli-contract#cli-interaction-style：业务代码不手写 ANSI，统一经 ui 出口）。
// --json 路径不调用本方法——机器输出禁止接触样式层（req:cli-contract#cli-interaction-style）。
//
// 环境在首次使用时绑定当时的流并缓存在 App 上（uiErr 同理）。测试夹具不要替换
// a.Stdout / a.Stderr：缓存的环境仍写旧流，断言读不到告警；重置同一个 writer。
func (a *App) ui() *ui.Env {
	if a.uiOut == nil {
		probe := a.Stdout
		if a.uiProbe != nil {
			probe = a.uiProbe
		}
		env := ui.NewEnv(probe, os.Environ())
		if a.uiProbe != nil {
			// 能力判定沿用真实流，字节写进缓冲：否则预算缓冲会把 TTY 样式整体降级。
			env = env.WithWriter(a.Stdout)
		}
		a.uiOut = env
	}
	return a.uiOut
}

func (a *App) uiErr() *ui.Env {
	if a.uiErrEnv == nil {
		a.uiErrEnv = ui.NewEnv(a.Stderr, os.Environ())
	}
	return a.uiErrEnv
}

// New 构造一个 App。
func New(version string) *App {
	cwd, _ := os.Getwd()
	return &App{Version: version, Stdout: os.Stdout, Stderr: os.Stderr, Stdin: os.Stdin, Cwd: cwd}
}

// UsageError 表示调用方式有误（退出码 2，与「执行失败」区分开）。
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func usagef(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...)}
}

// Run 解析并执行一条命令，返回进程退出码。
func (a *App) Run(args []string) int {
	if len(args) == 0 {
		a.printHelp()
		return 0
	}

	command := args[0]
	rest := args[1:]

	var err error
	switch command {
	case "help", "-h", "--help":
		a.printHelp()
		return 0
	case "version", "-v", "--version":
		fmt.Fprintln(a.Stdout, a.Version)
		return 0

	case "init":
		err = a.cmdInit(rest)
	case "context":
		err = a.cmdContext(rest)
	case "decide":
		err = a.cmdDecide(rest)
	case "inject":
		err = a.cmdInject(rest)
	case "hook-serve":
		err = a.cmdHookServe(rest)
	case "import":
		err = a.cmdImport(rest)
	case "goal":
		err = a.cmdGoal(rest)
	case "codex-hook":
		err = a.cmdCodexHook(rest)
	case "packages":
		err = a.cmdPackages(rest)
	case "specs", "spec":
		err = a.cmdSpecs(rest)

	case "task":
		err = a.cmdTask(rest)
	case "tasks":
		err = a.cmdTask(append([]string{"list"}, rest...))
	case "session":
		err = a.cmdSession(rest)
	case "mem":
		err = a.cmdMem(rest)

	case "snapshot", "snapshots":
		err = a.cmdSnapshot(rest)

	case "update":
		err = a.cmdUpdate(rest)
	case "upgrade":
		err = a.cmdUpgrade(rest)
	case "uninstall":
		err = a.cmdUninstall(rest)
	case "ablate":
		err = a.cmdAblate(rest)
	case "restore":
		err = a.cmdRestore(rest)
	case "platforms":
		err = a.cmdPlatforms(rest)
	case "skills":
		err = a.cmdSkills(rest)
	case "doctor":
		err = a.cmdDoctor(rest)
	case "dispatch":
		err = a.cmdDispatch(rest)
	case "workflow":
		err = a.cmdWorkflow(rest)

	default:
		fmt.Fprintf(a.Stderr, "未知命令: %s\n\n", command)
		a.printHelp()
		return 2
	}

	if err == nil {
		return 0
	}
	if ue, ok := errors.AsType[*UsageError](err); ok {
		// req:cli-contract#cli-interaction-style 反馈行语法：错误 = 红✗ + 整行红 +「错误: 」前缀锚点。
		a.uiErr().ERR("%s", ue.Msg)
		return 2
	}
	// silentExit：结果已经输出过，只需要一个退出码。
	// 它不打印任何东西——把「没有活跃任务」渲染成一行红色错误，
	// 会让脚本里常见的 `if specrune task current >/dev/null` 噪声满屏。
	if se, ok := errors.AsType[*silentExit](err); ok {
		return se.code
	}
	a.uiErr().ERR("%s", err.Error())
	return 1
}

func (a *App) printHelp() {
	// req:cli-contract#root-help-contract：根帮助是 agent 从零起步的唯一入口，必须覆盖全部分发 switch
	// 里的命令与别名，并含意图路由段（位置：用法之后、分组清单之前）。
	// 一致性由 help_test.go 的根帮助测试锁死；req:cli-contract#cli-interaction-style 样式只叠加：
	// bold 节标题、muted 选项 token，文本逐字不变（TestRootHelpStylingKeepsContent）。
	a.ui().Print(a.ui().StyleHelp(rootHelpText))
}

// rootHelpText 是根帮助原文（req:cli-contract#cli-self-discovery-contract 契约文本）。样式器以它为唯一输入，
// 剥离 ANSI 后必须与本常量逐字节一致——内容改动只改这里，样式器不动。
const rootHelpText = `specrune — spec-driven workflow for AI coding agents

用法:
  specrune <命令> [参数]

常用意图速查（我想做 X → 用哪条命令）:
  看当前绑定的任务         task current
  开始/切换任务            task start <任务>
  建一个新任务             task create "<标题>" --slug <S> --description "<描述>"
  记录本轮会话             session record --title <标题>
  查历史会话               mem search <关键词>
  看会话上下文             context
  编译子代理上下文         context compile --role implement|check|research [--package <pkg,...>]
  看注入快照               snapshot list
  看当前工作流阶段          context --mode phase
  看运行时识别的宿主        platforms
  切工作流模板             workflow --template <id>

项目:
  init [--developer N] [--type T] [--package NAME=PATH]
                           在当前目录建立 .specrune/
                           --type: backend | frontend | fullstack，
                           留空按磁盘线索探测（探测不出按 fullstack）
                           平台适配已迁到独立 npm 包，init 不再装宿主文件；
                           用 npx specrune-opencode install（其它宿主同理：
                           specrune-pi / specrune-codex）
                           DSH 是标准组合包：在 DSH 的 Plugins 页安装/更新/卸载
                           specrune-dsh-host，不走 npx 安装器
                           对已初始化项目重跑时先给一屏预览（改一项就输序号），
                           回车即按屏上值执行
  安装模式（同一宿主二选一，避免每轮重复注入）:
    project（宿主安装器新装默认） 技能统一落 <项目>/.agents/skills，插件与技能都在项目内
    global（-g）    技能落各宿主原生用户目录，项目里只有 .specrune/
    opencode/pi/codex 的插件和技能都支持两种范围，dsh 插件仅 global、技能支持两种
    <adapter> 是宿主适配器（opencode/pi/codex/dsh），不是 OS
    （skills --adapter 四个都收；npx 宿主安装器只有前三个）
    Windows: npx specrune-opencode install --scope project
    （specrune-windows-* 是平台二进制包，不是安装器）
  skills install --adapter <adapter> [--scope global|project]
                 [--dir <路径>] [--dry-run] [--force] [--json]
                           安装技能（project 共享 .agents/skills；global 按宿主原生目录）
  skills remove --adapter <adapter> [--scope global|project] [--json]
                           移除该 adapter 的受管技能
  skills status --adapter <adapter> [--scope global|project] [--json]
                           报告技能清单、额外落点与漂移
  skills migrate --scope global|project [--dir <路径>] [--dry-run] [--force] [--json]
                           把技能整份清单从一个 scope 搬到另一个（先写后删）
                           .specrune-disabled 存在时宿主不自动激活该项目；
                           specrune-setup 只能由用户显式调用
  context [--mode MODE]    输出会话上下文（default / current / stable / volatile / split /
                             record / packages / phase；default 缺省）
                             stable/volatile/split 是逐轮注入真正使用的三个
  decide request-route --text-file <路径|-> [--has-active-task] [--json]
                           可选的语义判断建议：新请求分流建议（默认关闭；不改状态）
  decide review-risk --text-file <路径|-> [--json]
                           可选的语义判断建议：变更风险预筛建议（默认关闭；不改状态）
  decide review-finding --text-file <路径|-> [--json]
                           可选的语义判断建议：审查发现严重度与归因建议（默认关闭；不改状态）
  decide spec-conflict --left-file <路径|-> --right-file <路径|-> [--json]
                           可选的语义判断建议：规范冲突筛查建议（默认关闭；不改状态）
  decide acceptance-verifiability --text-file <路径|-> [--json]
                           可选的语义判断建议：验收条目可验证性建议（默认关闭；不改状态）
  context compile          编译子代理上下文，输出单行 JSON
                             --role implement|check|research [--task <ref>]
                             [--context-key <key>]（供扩展派发前调用）
  inject [--prompt TEXT]   输出逐轮状态面包屑（供钩子调用）
  hook-serve               注入桥：stdin/stdout 帧协议，每次调用现开一个进程（内部）
  codex-hook               Codex 原生事件适配：单事件 JSON 输入输出（内部）
  goal pin --ref <任务>     在当前工作树绑定 Codex Goal
  goal status [--ref <任务>] 核对当前线程的回执
  goal release --ref <任务> 解除原生守卫
  goal finish --ref <任务>  核对评审后完成任务
  goal archive --ref <任务> 归档已完成的任务并核对提交
  goal recover --ref <任务> 核实中断前的结果
  goal hook                Codex Bash 前置检查（内部）
  packages                 输出包与规范目录信息
  specs [--package PKG] [--check] [--fix] [--verbose]
                          列出规范文件（默认路径+标题，--verbose 看字节/密度）/
                          校验规格内引用 / 自愈引用类腐化
  workflow [--list] [--template ID]
                           列出/切换 .specrune/workflow.md 模板（native / tdd）
  workflow sync [--check] [--dry-run]
                           把模板里缺失的状态块追加到 workflow.md（幂等）
  import [<路径>]          迁移存量上游项目：备份后结构化搬迁（旧根
                            → .specrune）或幂等补缺，随迁改写规则/平台/指针
  import --restore         从迁移备份（.backup-*）回拷，撤销改动

任务:
  task create <标题> --slug <S> --description <描述>
             [--parent P] [--depends-on T]
  task start <任务> [--allow-empty-context]
  task current [--source] [--json]
  task finish [--force] [--json]
  task next [<父任务>] [--json]
  task list [--mine] [--status S] [--all] [--json]
  task list-archive [YYYY-MM]
  task show <任务>
  task archive <任务> [--skip-branch-validation] [--no-commit]
  task rename <任务> <新slug> [--dry-run]
  task add-context <任务> <implement|check> <文件> [原因]
  task list-context <任务>
  task validate <任务>
  task goal-input <criteria|scope|workflow|review> --stdin [--json]
  task add-subtask <父> <子>
  task remove-subtask <父> <子>
  task set-branch <任务> <分支>
  task set-base-branch <任务> <分支>
  task set-scope <任务> <scope>
  task set-meta <任务> <键> <值>
  task set-status <任务> <状态> [--note <文本>]
  task set-decompose <任务> "<理由>"
  task doc <任务> [prd|design|implement] [--show|--set --stdin|--refresh]
                    读写任务正文（在线模式下写 issue body 的分节）
  task tracker <init|link|push|pull|adopt> [参数]
                    把本地任务与外部平台 issue 关联（GitHub/GitLab/Azure DevOps）

会话:
  session record --title <标题>  把本轮会话写成逐会话记录
                    [--summary S] [--commit oid,...] [--change X] [--test Y]
                    [--next-step Z] [--package P] [--branch B] [--no-commit]
  session log [-n <条数>]        读回会话时间线（最近会话摘要，默认 3 条）
                    [--grep <关键词>] [--session <编号>] [--json]

历史会话检索:
  mem list                 列出各平台的历史会话（裸调用 specrune mem 等价于此）
  mem search <关键词>       按关键词检索历史会话内容（默认 brief，前 3 条/200 字；
                           --full 看全部）
  mem context <会话 id>     下钻：命中密度最高的若干轮 + 上下文
  mem extract <会话 id>     导出清洗后的完整对话（--phase / --grep 过滤）
  mem projects             列出有活动的项目目录
  mem help                 查看 mem 的完整选项说明

生命周期:
  upgrade [--check]         自更新：独立二进制走 GitHub Release；npm 安装走 npm，并经 npx 把已装宿主插件升到同一版本（DSH 组合包归 DSH 插件管理器，不在此列）
                            --check: 只查询不安装
  update [--dry-run]        把模板更新到当前版本（三向合并：你改过的文件会问）
             [-f|--force]      全部覆盖
             [-s|--skip-all]   全部跳过
             [-n|--create-new] 全部另存为 .new
             [--allow-downgrade] 允许降级
             [-y|--yes]        非交互 shell 里明确同意，跳过「继续？」确认
                               待处理的路径迁移默认一并执行
  uninstall [-y] [--dry-run]  移除本工具写入的全部文件与 .specrune/
  ablate [-y] [--dry-run]     临时抹掉全部痕迹（可精确还原，用于对照实验）
  restore [-y] [--dry-run]    从 ablate 事务精确还原

观察:
  snapshot list            列出注入快照
  snapshot show <id>        查看一份快照
  snapshot diff <from> <to> 比较两份快照（前缀缓存友好性）
  doctor [--json] [--fix]  校验 research 证据卡、manifest 引用与安装物（.agents/skills frontmatter/冒号陷阱）；--fix 补 INCONCLUSIVE 卡
  dispatch <slug> [--codex] research 派发前落底单（.dispatch/，记录塞给调查员什么）
                           [--package <pkg,...>] 主题优先装配（req:injection-chain#research-package-priority，吞吐×2）
  platforms [--json]       报告运行时探测到的宿主（未知时明确说未知）

通用:
  --json                   以 JSON 输出（在支持的子命令上）
  --repo <路径>             指定仓库根（默认从当前目录向上寻找）
  输出预算                 检索/列表类命令超过 4KB 时，全文写入
                            .specrune/.runtime/reports/<命令>-<时间戳>.txt，
                            屏幕只留摘要与路径；--json / --full /
                            task list --all / specs --verbose 不受限制
  version                  打印版本
  help                     显示本帮助

别名:
  tasks                    等价 task list
  spec                     等价 specs
  snapshots                等价 snapshot
`

type argSet struct {
	positional []string
	flags      map[string]string
	bools      map[string]bool
	// sawDashDash 记录是否出现过 `--`：其后的 token 都是数据，不得再当帮助请求
	// （req:cli-contract#cli-discovery-contract）。
	sawDashDash bool
	// multis 保留可重复选项的全部取值（如 `--meta a=1 --meta b=2`）。
	// flags 只留最后一个——对单选选项，那是自然语义；对 --meta，
	// 静默丢掉前面几个会让用户以为设置成功了。
	multis map[string][]string
}

// parseArgs 解析参数。
//
// 手写而不是用 flag 包：这里需要「子命令 + 位置参数 + 可出现在任意位置的
// 长选项」这一组合，而 flag 包在遇到第一个位置参数后就会停止解析选项，
// `task create <title> --slug x` 这种最自然的写法会直接失败。
func parseArgs(args []string, boolFlags ...string) *argSet {
	boolSet := map[string]bool{}
	for _, b := range boolFlags {
		boolSet[b] = true
	}
	out := &argSet{flags: map[string]string{}, bools: map[string]bool{}, multis: map[string][]string{}}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			out.sawDashDash = true
			out.positional = append(out.positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			out.positional = append(out.positional, arg)
			continue
		}
		name := strings.TrimLeft(arg, "-")
		if before, after, ok := strings.Cut(name, "="); ok {
			key, val := before, after
			out.flags[key] = val
			out.multis[key] = append(out.multis[key], val)
			continue
		}
		if boolSet[name] {
			out.bools[name] = true
			continue
		}
		// 短选项聚合：`-abc` 等价于 -a -b -c（仅当全是布尔）
		if len(name) > 1 && !strings.HasPrefix(arg, "--") {
			allBool := true
			for _, r := range name {
				if !boolSet[string(r)] {
					allBool = false
					break
				}
			}
			if allBool {
				for _, r := range name {
					out.bools[string(r)] = true
				}
				continue
			}
		}
		if i+1 < len(args) && !looksLikeFlag(args[i+1]) {
			out.flags[name] = args[i+1]
			out.multis[name] = append(out.multis[name], args[i+1])
			i++
			continue
		}
		out.bools[name] = true
	}
	return out
}

// looksLikeFlag 判断一个 token 该不该被当成旗标（取值回退的止步条件）。
//
// 三条同时成立才算旗标，第三条是给负数值留的口子：`--offset -5`、
// `--turns -1` 这类选项的取值本身就是负数，只看 `-` 前缀会把它们判成旗标
// 而静默失去取值——那是用一个回归换另一个。
//
// 裸 `-`（长度 1）不判为旗标，与 :328 把它当位置参数（留给 stdin 之类）
// 的处理一致。但全是横杠的 `--`/`---` 判为旗标：它是 :324 的终止符，若被
// 吞成取值，规则 1 就失效——`--repo -- -x` 会把 `--` 当 repo 的值，`-x`
// 随即被当选项解析而不是位置参数。
func looksLikeFlag(tok string) bool {
	if len(tok) < 2 || !strings.HasPrefix(tok, "-") {
		return false
	}
	name := strings.TrimLeft(tok, "-")
	if name == "" {
		// 全是横杠：终止符，绝不能被取值回退吞掉。
		return true
	}
	for _, r := range name {
		if r < '0' || r > '9' {
			return true
		}
	}
	return false
}

func (s *argSet) flag(names ...string) string {
	for _, n := range names {
		if v, ok := s.flags[n]; ok {
			return v
		}
	}
	return ""
}

// raw 返回选项的原始取值，以及它**是否出现过**。
//
// flag 把「没写」和「写成了空串」都折叠成 ""，对多数选项没问题；但当空串
// 与非空串语义不同时（`--grep ""` 是「切不出 token 的关键词」，不是「没写
// 关键词」），必须能区分这两者。
func (s *argSet) raw(name string) (string, bool) {
	v, ok := s.flags[name]
	return v, ok
}

func (s *argSet) boolFlag(names ...string) bool {
	for _, n := range names {
		if s.bools[n] {
			return true
		}
		if v, ok := s.flags[n]; ok {
			switch strings.ToLower(v) {
			case "true", "yes", "1", "on":
				return true
			}
		}
	}
	return false
}

func (s *argSet) multi(names ...string) []string {
	for _, n := range names {
		if v, ok := s.multis[n]; ok {
			return v
		}
	}
	return nil
}

func (s *argSet) arg(i int) string {
	if i < len(s.positional) {
		return s.positional[i]
	}
	return ""
}

// parseFlagSet 跑 stdlib flag 解析，并把它的三种出口接到本仓的契约上。
//
// flag 遇 -h/--help 会自己打印用法并返回 flag.ErrHelp；原样 return 会落到
// `Run` 的第 8 条判定（其他任意 error → 退出码 1），把「问帮助」报成
// 「执行失败」。
//
// 帮助路径返回 `&silentExit{code: 0}` 而不是 nil，**这一点是本函数的关键**：
// nil 与「解析成功」同形，命令会继续执行命令本体——实测 `upgrade --help`
// 于是先打印用法、再真的去 GitHub 查版本（404 → 退出码 1）。silentExit 的
// 语义正是「结果已输出，只需一个退出码」（req:core/cli-command-surface#exit-code-table），由它把
// 「打印帮助」与「执行完毕」区分开。
//
// 用法文本经缓冲区中转而不是直接交给 fs 的 writer：flag 把**帮助**与**解析
// 错误**写到同一个出口，而两者的正确去向不同（stdout / stderr）。顺带修掉
// flag 默认写 os.Stderr 绕过 App 的问题——嵌入调用方与测试都看不到内容。
func (a *App) parseFlagSet(fs *flag.FlagSet, args []string) error {
	var usage bytes.Buffer
	fs.SetOutput(&usage)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(a.Stdout, usage.String())
		return &silentExit{code: 0}
	}
	if err != nil {
		fmt.Fprint(a.Stderr, usage.String())
		return err
	}
	// 裸 `help`（不带横杠）不是 flag 包认的东西，会被当成位置参数：`platforms
	// help` 会去列平台、`upgrade help` 会报「不接受位置参数」——同一个帮助
	// 令牌在两条命令上给出两种结果，与其余命令的 help/-h/--help 三选一不一致。
	if fs.NArg() > 0 && fs.Arg(0) == "help" {
		fmt.Fprint(a.Stdout, flagUsage(fs))
		return &silentExit{code: 0}
	}
	return nil
}

// flagUsage 按 flag 包自己的形状拼出用法文本（供裸 `help` 复用；-h/--help
// 那条路上 flag 已经写过一份，不走这里）。
func flagUsage(fs *flag.FlagSet) string {
	var b bytes.Buffer
	fs.SetOutput(&b)
	fmt.Fprintf(&b, "Usage of %s:\n", fs.Name())
	fs.PrintDefaults()
	return b.String()
}

// repoRoot 解析仓库根。
//
// 顺序：显式 --repo → 环境变量 → 从当前目录向上找 `.specrune/`。
// 找不到时返回当前目录（而不是报错），让具体命令给出更贴切的提示——
// 「没有 .specrune」和「任务不存在」是两个不同的诊断。
// 出口统一过 NormalizeRepoRoot（req:sessions-memory#read-side-single-generation）：三个来源都归一到真实形态
// （symlink 解析 + 大小写归一），落盘路径不携带进入形态。
func (a *App) repoRoot(flags *argSet) string {
	// 不留 --root 别名（req:cli-commands#option-registration-cleanup）：别名是隐藏面，帮助/规格零登记，单一正名让误用可自纠（req:cli-contract#cli-discovery-contract）
	return a.repoRootFrom(flags.flag("repo"))
}

// repoRootFrom 是仓库根解析链的唯一实现：显式 --repo → SPECRUNE_REPO → 从 Cwd 向上寻找。
//
// 抽出来给 stdlib flag 命令（workflow / platforms）复用：它们此前直接写 a.Cwd，
// 既不走仓库根也不认 --repo，与「--repo 影响全部命令」的契约
// （req:cli-commands#spec-side-options-registered）相悖。
func (a *App) repoRootFrom(explicit string) string {
	if v := strings.TrimSpace(explicit); v != "" {
		abs, err := filepath.Abs(v)
		if err == nil {
			return specrune.NormalizeRepoRoot(abs)
		}
		return specrune.NormalizeRepoRoot(v)
	}
	if v := strings.TrimSpace(os.Getenv("SPECRUNE_REPO")); v != "" {
		if abs, err := filepath.Abs(v); err == nil {
			return specrune.NormalizeRepoRoot(abs)
		}
		return specrune.NormalizeRepoRoot(v)
	}
	return specrune.NormalizeRepoRoot(specrune.FindRepoRoot(a.Cwd))
}

func (a *App) requireRepo(flags *argSet) (string, error) {
	root := a.repoRoot(flags)
	if info, err := os.Stat(specrune.WorkflowDir(root)); err != nil || !info.IsDir() {
		return root, fmt.Errorf("当前目录不是一个 SpecRune 项目：%s 不存在。\n  在仓库根目录运行 specrune init 初始化。",
			specrune.WorkflowDir(root))
	}
	return root, nil
}

func (a *App) session(flags *argSet) (platform, contextKey string, err error) {
	// 不留 --contextKey 别名（req:cli-commands#option-registration-cleanup）：与正名 --context-key 二选一登记，不留隐藏面。
	return specrune.ResolveSession(flags.flag("context-key"))
}

// sessionWithTicket 解析会话身份，并把「本轮将要执行的会话敏感命令」告诉解析器。
//
// 多出来的这两个参数是给 shell 票据用的。宿主把会话 id 交给钩子、却不交给
// 钩子派生出的 shell 子进程，所以钩子在 shell 命令执行前写一张 30 秒的票据，
// 命令侧再读回来。票据只有在「新鲜 + 属于本仓库 + 匹配正在执行的子命令」
// 三条同时成立时才算数——因此必须把命令名与任务引用传下去，否则票据通道
// 要么用不上，要么会被一条不相干的命令误用。
//
// 命令名不是 task 专属：`session record` 同样要认票据（记录头的 session /
// platform / task 全靠会话身份），只是它没有任务引用。
func (a *App) sessionWithTicket(command, taskRef string, flags *argSet) (platform, contextKey string, err error) {
	return specrune.ResolveSessionFor(specrune.ResolveOptions{
		ContextKeyOverride: flags.flag("context-key"), // 不留 --contextKey 别名（req:cli-commands#option-registration-cleanup）
		TicketCommand:      command,
		TicketTaskRef:      taskRef,
		Cwd:                a.Cwd,
	})
}

func (a *App) printJSON(v any) error {
	enc, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.Stdout, string(enc))
	return err
}

func statusLabel(status string) string {
	switch status {
	case specrune.StatusPlanning:
		return "planning"
	case specrune.StatusInProgress:
		return "in_progress"
	case specrune.StatusCompleted, specrune.StatusDone:
		return "completed"
	case "active":
		return "active"
	case "":
		return "unknown"
	}
	return status
}
