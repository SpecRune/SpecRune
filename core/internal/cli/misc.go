package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"specrune/internal/specrune"
	"specrune/internal/ui"
)

// runningFromNpxCache 判定本进程是否从 npx 的缓存目录运行。包级变量是测试接缝：
// 测试没法让 os.Executable 落进 _npx 目录。
var runningFromNpxCache = func() bool {
	return specrune.InstallChannel() == specrune.InstallChannelNPM &&
		specrune.IsNpxTempPath(specrune.ExecutablePath())
}

// statPath 返回路径是否存在且是目录。
func statPath(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// cmdInit 建立 `.specrune/`。平台适配已迁到 plugins/，技能安装由
// `specrune skills` 管理；init 不再识别任何平台旗标或弹平台勾选。
func (a *App) cmdInit(args []string) error {
	flags := parseArgs(args, "force", "json", "verbose", "help", "h")

	// req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」：init 会写整棵脚手架，短路必须在解析任何
	// 目标目录之前。非交互环境下没给 --pi/--opencode 时原本会报「非交互环境
	// 下必须显式选择平台」，而 `--help` 的用户要的是用法。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.initHelp()
		return nil
	}

	// 平台旗标在 P5 已删除（宿主适配随 plugins/ 走）。parseArgs 对未知旗标一律
	// 静默吞掉，那会让 `init --opencode` 建出 core-only 项目却退出 0——脚本以为
	// 宿主集成装好了，实际什么也没发生。弃用窗口内它们是退出码 2 + 安装指引，
	// 现在改为明确报错，保住同一份可观测性。
	if removed := removedPlatformInitFlags(flags); len(removed) > 0 {
		return usagef("init 不再安装宿主适配（收到 %s）。平台适配已迁到独立 npm 包："+
			"用 `specrune init` 建核心，再运行 `npx specrune-<host> install`（host 取 "+
			"opencode / pi / dsh / claude / codex）。", strings.Join(removed, " "))
	}

	// 经 npx 运行时启动器已在命令之前把这份副本落成 npm 全局安装，结果记在
	// SPECRUNE_NPX_BOOTSTRAP，这里不再重复提示。绕过启动器直接执行 _npx 缓存里的
	// 二进制时没人引导：补一行提示但不拒绝——宿主钩子与安装器各自解析稳定副本，
	// 不依赖当前进程的位置（req:npm/npm-distribution#launcher-contract）。
	if runningFromNpxCache() && os.Getenv(specrune.NpxBootstrapEnv) == "" {
		fmt.Fprintln(a.Stderr, "提示：正在从 npx 临时目录运行 specrune；宿主钩子需要一份稳定的 specrune：npm i -g specrune。")
	}

	// init 的目标目录是**当前目录**，不做向上查找。
	//
	// 这与其它子命令不同，而且必须不同：`task` / `context` 这些命令用
	// FindRepoRoot 逐级向上找 `.specrune/`（对齐上游 Python 脚本的
	// `get_repo_root`），因为它们的任务是在已有项目里读数据。init 的任务是
	// 创建一个项目，若也向上找，在一个尚未初始化的子目录里执行就会命中祖先
	// 项目的 `.specrune/`，然后把整棵脚手架写进**祖先仓库**——上游 init.ts 用的
	// 就是 `process.cwd()`，没有路径选项。
	//
	// SPECRUNE_REPO 也不参与：它是读命令的定位辅助，让它改变 init 的写入位置
	// 只会让「我明明在这个目录执行」和「文件写到别处去了」同时成立。
	root := a.Cwd
	if root == "" {
		abs, err := os.Getwd()
		if err != nil {
			return err
		}
		root = abs
	}
	// flag() 把「没写 --dir」与「写了但没给值」都折叠成 ""，于是 init --dir
	// 静默回退 cwd——用户以为指定了目录，脚手架实际落在别处。
	//
	// 两种「写了但没给值」的形态都要接住，判据照 mem.go parseCountFlag：
	//   - 裸 `--dir`（后面是别的选项或已到末尾）→ 落在 bools，flags 里没有；
	//   - `--dir=` / `--dir ""` → 落在 flags，值是空串。
	// 用法错误必须以退出码 2 报出（req:core/error-handling#error-layering）。
	if v, ok := flags.raw("dir"); ok {
		if strings.TrimSpace(v) == "" {
			return usagef("--dir 需要一个目录路径（没给值）")
		}
		abs, err := filepath.Abs(v)
		if err != nil {
			return err
		}
		root = abs
	} else if flags.bools["dir"] {
		return usagef("--dir 需要一个目录路径（没给值）")
	}

	packages := map[string]string{}
	for _, pair := range flags.multi("package") {
		name, path, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(name) == "" {
			// 也接受 `--package api:services/api` 这种写法
			name, path, ok = strings.Cut(pair, ":")
		}
		if !ok || strings.TrimSpace(name) == "" {
			return usagef("--package 格式错误 %q（应为 name=path）", pair)
		}
		packages[strings.TrimSpace(name)] = strings.TrimSpace(path)
	}

	// --type 决定规范目录里铺哪套模板。留空表示按磁盘线索探测——一个 go.mod
	// 已经把答案写在磁盘上了，让人再回答一遍只会多一个可能答错的地方。
	projectType, ok := specrune.ParseSpecProjectType(flags.flag("type"))
	if !ok {
		return usagef("--type 取值无效 %q（可选 backend / frontend / fullstack / auto）",
			flags.flag("type"))
	}

	forceFlag := flags.boolFlag("force")
	// --json 的读法提前：预览屏放行判据与 runInit 都要看它，提一次共用。
	jsonOut := flags.boolFlag("json")
	// 不留 --dev/--assignee 别名（req:cli-commands#option-registration-cleanup）：未文档别名是隐藏面，帮助与规格都不
	// 登记，误用只会被 parseArgs 静默吞掉；单一正名让报错与帮助指向同一形态。
	developerFlag := flags.flag("developer")

	// 一屏预览（req:scope#cli-init-interaction）：交互终端、没给 --json / --force、
	// 也没给任何显式旗标时才进。任一条不满足就走下面的老路径，行为一个字节不改。
	//
	// 先把全部能自己算出来的事实推导完，连同来源列成一屏，回车即接受；要改就
	// 输序号改一项再重绘；q 取消且零写入。追踪值仍交给 resolveTrackerInitFrom
	// 构造 plan，落盘路径与老路径完全相同（InitProject + applyTrackerInit）。
	if initPreviewGate(a.stdinInteractive(), jsonOut, forceFlag, flags, developerFlag, flags.flag("type"), packages) {
		facts, ferr := a.resolveInitFacts(root, flags)
		if ferr != nil {
			if errors.Is(ferr, ui.ErrCanceled) {
				// 取消是正常出口：退出码 0，磁盘一个字节都没动。
				fmt.Fprintln(a.Stdout, "已取消，未写入任何文件。")
				return nil
			}
			return ferr
		}
		plan, perr := a.resolveTrackerInitFrom(root, flags, &facts.Tracker, facts.TrackerSrc)
		if perr != nil {
			return perr
		}
		return a.runInit(root, specrune.InitParams{
			Developer:   facts.Developer,
			Packages:    facts.Packages,
			ProjectType: specrune.SpecProjectType(facts.ProjectType),
			Force:       forceFlag,
			// 屏上的身份可能与 `.developer` 里记的不同：屏上写谁就落谁。
			OverwriteDeveloper: developerNeedsOverwrite(root, facts.Developer),
		}, false, plan, initOutputOptions{
			Verbose:     flags.boolFlag("verbose"),
			Host:        facts.Host,
			SkillsReady: facts.SkillsReady,
		})
	}

	// 重初始化场景不再单开菜单：预览屏上的「模式」行已经说明「将重初始化」，
	// 身份要改就改第 1 项。两条交互路径并存的话，旗标放行条件一旦分叉，
	// 就会出现「给了旗标却先被拦一道」的老毛病。

	// 开发者身份
	// 解析顺序：旗标 → 环境变量 → 既有 .developer → 交互询问（必答）。
	// git config user.name 只在询问里作回车默认建议，不静默采用：共享机器
	// 的全局配置经常不是本项目身份，写错会进 .developer 与 workspace 目录。
	developer := developerFlag
	if developer == "" {
		developer = strings.TrimSpace(os.Getenv(specrune.EnvDeveloper))
	}
	if developer == "" {
		developer = specrune.Developer(root)
	}
	if developer == "" && a.stdinInteractive() {
		name, nerr := a.askDeveloperName()
		if nerr != nil {
			return nerr
		}
		developer = name
	}

	// monorepo 探测
	// --package 显式声明优先；config.yaml 已声明包的重跑不再问（InitProject
	// 会以声明为准铺各包目录）。探测到线索但非交互时不自动启用：CI 里
	// 悄悄改变 spec 目录布局是惊吓，stderr 提示即可。
	if len(packages) == 0 {
		alreadyDeclared := false
		if cfg, cfgErr := specrune.LoadConfig(root); cfgErr == nil && cfg != nil {
			alreadyDeclared = cfg.IsMonorepo()
		}
		if detected := specrune.DetectMonorepoPackages(root); !alreadyDeclared && len(detected) > 0 {
			if a.stdinInteractive() {
				fmt.Fprintln(a.Stdout, "检测到 monorepo 包：")
				for _, pair := range sortedDetectedPackages(detected) {
					fmt.Fprintf(a.Stdout, "  - %s (%s)\n", pair.name, pair.path)
				}
				if a.confirmPrompt("启用 monorepo 模式？（按包铺规范目录）") {
					packages = detected
				}
			} else {
				fmt.Fprintf(a.Stderr, "! 检测到 monorepo 线索（go.work / workspace 清单等）。"+
					"非交互未启用；需要时用 --package <name>=<path> 显式声明。\n")
			}
		}
	}

	// 追踪模式：首次 setup 时一次问清（本地 / 在线），之后只读 config.yaml。
	// 解析放在 InitProject 之前：交互提问必须发生在脚手架清单与「下一步」之前，
	// 否则用户会以为流程已结束又被拽回来答题。
	trackerCfg, err := a.resolveTrackerInit(root, flags)
	if err != nil {
		return err
	}

	return a.runInit(root, specrune.InitParams{
		Developer:   developer,
		Packages:    packages,
		ProjectType: projectType,
		Force:       forceFlag,
	}, jsonOut, trackerCfg, initOutputOptions{
		Verbose:     flags.boolFlag("verbose"),
		Host:        specrune.DetectPlatform(),
		SkillsReady: hostHasSkills(root),
	})
}

// initPreviewGate 判断这次 init 要不要进一屏预览。
//
// 四个条件缺一不可，且必须只有这一处：判据写散在调用点，测试就只能把它抄一遍，
// 抄件永远不会红——删掉哪一项都没人拦（"给了 --json 却先进屏" 就是这么洩进去的）。
// 终端判定留在 App 上（它读 Stdin），其余三个纯参数，所以能在单测里逐项枚举。
func initPreviewGate(interactive, jsonOut, force bool, flags *argSet, developer, typeFlag string,
	packages map[string]string) bool {
	return interactive && !jsonOut && !force &&
		!hasAnyExplicitInitIntent(flags, developer, typeFlag, packages)
}

// hasAnyExplicitInitIntent 判断用户是否已经用旗标说清了自己要什么。
//
// 预览屏是「再问一遍」的形态，所以判据要宽：--developer / --type /
// --package / 任意 --tracker* 任一给出，用户就已经回答过了，屏不该重问。
// 漏一个就是「给了旗标却先弹一屏」——--tracker* 最容易漏，它的落盘在
// resolveTrackerInit 里，屏在它之前跑。
func hasAnyExplicitInitIntent(flags *argSet, developer, typeFlag string, packages map[string]string) bool {
	return developer != "" || typeFlag != "" || len(packages) > 0 || hasTrackerInitFlags(flags)
}

// removedPlatformInitFlags 返回命令行里出现的已删除平台选项（`--pi` 等五个
// 宿主旗标与 `--platform`）。
//
// parseArgs 不校验未知旗标——这是全 CLI 一致的宽容行为，但平台旗标曾在弃用
// 窗口里带真实语义（打印安装指引并退出 2）。窗口结束后若继续静默吞掉，
// `init --opencode` 会成功建出没有任何宿主集成的项目，且脚本无法从退出码
// 察觉。这里只针对这六个名字收紧，不改变 parseArgs 的全局策略。
func removedPlatformInitFlags(flags *argSet) []string {
	var out []string
	for _, name := range []string{"platform", "opencode", "pi", "dsh", "claude", "codex"} {
		_, hasValue := flags.raw(name)
		if hasValue || flags.bools[name] {
			out = append(out, "--"+name)
		}
	}
	return out
}

// initHelp 打印 init 的完整用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
func (a *App) initHelp() {
	fmt.Fprint(a.Stdout, `specrune init — 在当前目录建立 .specrune/

用法:
  specrune init [--developer N] [--type T] [--package NAME=PATH]
                [--tracker local|online [--tracker-type T --tracker-owner O --tracker-project P]]
                [--dir <路径>] [--json] [--force] [--verbose]

选项:
  --developer <姓名>       本机开发者身份（写进 .developer 与 workspace 目录）
  --type <类型>           backend / frontend / fullstack；留空按磁盘线索探测
  --package <名=路径>      monorepo 包声明（可重复），决定规范目录的铺法
  --dir <路径>            目标目录（缺省当前目录）
  --json                  结果以 JSON 输出；给出时不进预览屏（脚本化重初始化用）
  --force                 覆盖已有文件；给出时不进预览屏
  --verbose               打印全部写入清单与四条下一步（默认只给一行结果加一
                          条下一步）
  -h, --help              显示本帮助

交互终端里 init 先给一屏预览：身份 / 规范类型 / monorepo 包 / 任务追踪 / 宿主与
技能状态全部推导好并列出来源，回车全接受，输序号改单项，q 取消且零写入。
非交互终端（管道 / CI）、--json、--force 或任一显式旗标（--developer / --type /
--package / --tracker*）跳过预览屏，按旗标直接执行。屏幕上的宿主 / 技能那一行
只读：init 不安装技能也不写宿主文件，需要时自己跑下一步那条命令。

平台适配（OpenCode / Pi / DSH / Claude Code / Codex）已迁到独立 npm 包，
init 只建平台无关的核心，不再识别平台旗标。需要宿主集成时运行对应插件：
  npm i -g specrune-opencode && specrune-opencode install
  npm i -g specrune-pi && specrune-pi install
  npm i -g specrune-claude && specrune-claude install
  npm i -g specrune-codex && specrune-codex install
  npm i -g specrune-dsh-host && specrune-dsh install
    （也可以经 npx 运行安装器：交互终端里它会在装完后把自己落成 npm 全局安装）

宿主安装器默认按 project 安装（dsh 仍 global），缺 .specrune/ 时会自动调用本命令，
因此通常不需要先手动 init；单独运行 init 用于 core-only 项目、CI 或其它不经安装器
的场景。

两种安装模式（同一宿主二选一，避免每轮重复注入）：
  project（插件安装器默认） 技能落 <项目>/.agents/skills；插件与技能都在项目内
  global（用 -g；skills 子命令仍默认 global） 技能落 ~/.agents/skills；项目里只有 .specrune/
    切换用 specrune-opencode install -g 切到 global，或用 install --scope project
    切到 project（适配器取 opencode / pi / claude / codex / dsh）；技能也可用
    specrune skills install --scope global|project 单独切换。
  插件安装能力：opencode / pi / claude 支持两种；codex 仅 project；dsh 仅 global。
  技能 scope 能力：除 dsh 只有 global（project 纠正为 global）外都支持两种，
  包括 codex（它的插件只能 project，但技能可全局共享）。

目标目录默认当前目录（--dir 可显式指定），不向上寻找祖先的 .specrune/——否则在
未初始化的子目录里执行会把脚手架写进祖先仓库。

技能安装不在 init 里：用 specrune skills install --adapter <adapter>
[--scope global|project] 安装；init 只建平台无关的核心。
`)
	a.trackerModeHelp()
}

// runInit 调 InitProject 并打印结果，是 cmdInit 与重设身份动作共用的
// 收尾通道：两者最终都走同一条落盘与报告路径，保证输出形状一致。
func (a *App) runInit(root string, params specrune.InitParams, jsonOut bool, tracker *trackerInitPlan,
	opts initOutputOptions) error {
	res, err := specrune.InitProject(root, params)
	if err != nil {
		return err
	}
	// init 不会替用户删除禁用标记：放开项目是用户的决定。但必须明确告诉
	// 用户「初始化完成 ≠ 已激活」，否则症状是「明明 init 了，宿主还是不理我」。
	if _, serr := os.Lstat(filepath.Join(root, specrune.FileProjectDisabled)); serr == nil {
		res.Notes = append(res.Notes, "初始化完成，但项目仍处于禁用状态：根目录存在 "+
			specrune.FileProjectDisabled+"。删除该文件后宿主才会自动激活。")
	}
	// --json 下追踪段必须先落盘再出文档：探测结果的 source 是这份 JSON 的一部分，
	// 分两次打印会得到两个文档，管道里的 json 解析直接失败。行式输出保持旧顺序
	// （报告在前、追踪提示在后），先前的脚本早已习惯那个形状。
	if jsonOut {
		if err := a.applyTrackerInit(root, tracker, true); err != nil {
			return err
		}
		return a.printJSON(initJSONWithTracker{InitResult: res, Tracker: trackerJSONOf(tracker)})
	}
	// 下一步只能在那里算：InitTask 是 InitProject 的产物，调用方传入时还不知道。
	opts.NextHint = initNextHint(opts.Host, opts.SkillsReady, res.InitTask)
	a.printInitResult(res, opts)
	return a.applyTrackerInit(root, tracker, false)
}

// initOutputOptions 控制 init 收尾输出的详略。
//
// 默认只剩一行结果加至多一条下一步（req:scope#cli-init-interaction 需求 12）；
// Verbose 退回今日的全量清单（+ / ~ / = 与四条下一步）。Host / SkillsReady
// 由调用方从一屏（或现场探测）拿过来，只用于选那一条下一步，不参与落盘。
type initOutputOptions struct {
	Verbose     bool
	Host        string
	SkillsReady bool
	NextHint    string
}

// initJSONWithTracker 在 init 结果后面拼一个 tracker 字段。
//
// 用嵌入而不是 map：map 会按字母序重排全部键，把已发布的 JSON 字段顺序改掉；
// 嵌入只追加一个键，其余字段原样保留。
type initJSONWithTracker struct {
	*specrune.InitResult
	Tracker *trackerJSON `json:"tracker,omitempty"`
}

type trackerJSON struct {
	Source  string `json:"source"`
	Type    string `json:"type"`
	Owner   string `json:"owner"`
	Project string `json:"project"`
}

// trackerJSONOf 把计划压成 --json 的 tracker 对象；没动追踪段时返回 nil，
// 让 omitempty 把键整个去掉（而不是糊一个空对象谎称有了配置）。
//
// applyTrackerInit 可能把 Config 落成 nil（探测与旗标都没补出东西），那时也返回
// nil——`"source": ""` 这种半截对象比没有更令人困惑。
func trackerJSONOf(plan *trackerInitPlan) *trackerJSON {
	if plan == nil || plan.Config == nil {
		return nil
	}
	return &trackerJSON{
		Source:  plan.Source,
		Type:    plan.Config.Type,
		Owner:   plan.Config.Owner,
		Project: plan.Config.Project,
	}
}

// printInitResult 打印 init 结果。默认一行结果加至多一条下一步：五组清单是
// 「可以查」的信息，不是「必须看」的信息，脚本要读的话 --verbose 还在。
//
// --verbose 保留今天的形状：脚本读 stdout 的行式输出（+ / ~ / =），
// 所以「需要知道但不构成失败」的提示一直走 stderr。
// 视觉层次（req:cli-contract#cli-interaction-style）：✓ 行走统一反馈语法，分组标题 bold；文件清单标记是
// 结构性符号，保持素面不落语义色。
func (a *App) printInitResult(res *specrune.InitResult, opts initOutputOptions) {
	u := a.ui()
	u.OK(res.RepoRoot, "已初始化")
	if !opts.Verbose {
		// 提示走 stderr：它们是「你需要知道但没让它失败」的事，
		// 混进 stdout 会让脚本里的 init 输出多出无法解析的行。
		for _, n := range res.Notes {
			a.uiErr().Warn("! %s", n)
		}
		if opts.NextHint != "" {
			u.Printf("%s %s\n", u.Muted("下一步:"), opts.NextHint)
		}
		return
	}
	u.Printf("%s %s\n", u.Muted("  开发者:"), res.Developer)
	u.Printf("%s %s\n", u.Muted("  规范类型:"), res.ProjectType)
	u.Println()
	if len(res.Created) > 0 {
		u.Println(u.Bold(fmt.Sprintf("新建 %d 项:", len(res.Created))))
		for _, c := range res.Created {
			u.Println("  + " + c)
		}
	}
	if len(res.Updated) > 0 {
		u.Println()
		u.Println(u.Bold(fmt.Sprintf("覆写 %d 项:", len(res.Updated))))
		for _, c := range res.Updated {
			u.Println("  ~ " + c)
		}
	}
	if len(res.Skipped) > 0 {
		u.Println()
		u.Println(u.Bold(fmt.Sprintf("保留 %d 项已有内容（未覆盖）:", len(res.Skipped))))
		for _, c := range res.Skipped {
			u.Println("  = " + c)
		}
		u.Println()
		u.Println("要覆盖请显式传 --force。")
	}
	// 提示走 stderr：它们是「你需要知道但没让它失败」的事，
	// 混进 stdout 会让脚本里的 init 输出多出无法解析的行。
	for _, n := range res.Notes {
		a.uiErr().Warn("! %s", n)
	}
	u.Println()
	u.Println(u.Bold("下一步:"))
	if res.InitTask != "" {
		u.Printf("  - 规范目录现在是空骨架，任务 %s 负责把它填成本项目真实的约定：\n"+
			"      specrune task start %s\n", u.Bold(res.InitTask), res.InitTask)
	}
	u.Println("  - 编辑 .specrune/workflow.md，让它描述你们真实的工作方式")
	u.Println("  - 在 .specrune/spec/<层>/index.md 下写入本层的约定")
	u.Println("  - specrune task create \"<标题>\" --slug <S> --description \"<描述>\"")
}

// cmdSnapshot 查看注入快照。
func (a *App) cmdSnapshot(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	// req:cli-contract#cli-self-discovery-contract：帮助路径与 task 同构——不能是死胡同。
	switch args[0] {
	case "help", "-h", "--help":
		a.snapshotHelp()
		return nil
	}
	flags := parseArgs(args, "json", "full", "help", "h")
	sub := flags.arg(0)
	known := slices.Contains(snapshotSubcommands, sub) || sub == "ls" || sub == "get"
	if known && (flags.boolFlag("help", "h") || (len(args) == 2 && args[1] == "help")) {
		a.snapshotHelp()
		return nil
	}

	switch sub {
	case "list", "ls":
		root, err := a.requireRepo(flags)
		if err != nil {
			return err
		}
		var out struct {
			Snapshots []specrune.SnapshotMeta `json:"snapshots"`
		}
		out.Snapshots = specrune.ListSnapshots(root)
		if flags.boolFlag("json") {
			return a.printJSON(out)
		}
		if len(out.Snapshots) == 0 {
			fmt.Fprintln(a.Stdout, "还没有注入快照。")
			return nil
		}
		fmt.Fprintf(a.Stdout, "%-24s %-6s %-11s %-28s %9s %6s %6s %s\n",
			"ID", "类型", "角色", "任务", "字节", "条目", "裁掉", "稳定")
		for _, s := range out.Snapshots {
			stable := "变化"
			if s.Stable {
				stable = "稳定"
			}
			task := s.TaskName
			if task == "" {
				task = s.TaskRef
			}
			fmt.Fprintf(a.Stdout, "%-24s %-6s %-11s %-28s %9d %6d %6d %s\n",
				s.ID, snapshotKindLabel(s.Kind), s.Agent, truncate(task, 28), s.Bytes, s.EntryCount, s.DroppedCount, stable)
		}
		return nil

	case "show", "get":
		root, err := a.requireRepo(flags)
		if err != nil {
			return err
		}
		id := flags.arg(1)
		if id == "" {
			return usagef("用法: specrune snapshot show <id>")
		}
		rec, err := specrune.LoadSnapshot(root, id)
		if err != nil {
			return err
		}
		if flags.boolFlag("json") {
			return a.printJSON(rec)
		}
		fmt.Fprintf(a.Stdout, "快照 %s\n", rec.Meta.ID)
		fmt.Fprintf(a.Stdout, "  类型:   %s\n", snapshotKindLabel(rec.Meta.Kind))
		fmt.Fprintf(a.Stdout, "  任务:   %s (%s)\n", rec.Meta.TaskName, rec.Meta.TaskRef)
		fmt.Fprintf(a.Stdout, "  角色:   %s\n", rec.Meta.Agent)
		fmt.Fprintf(a.Stdout, "  会话:   %s\n", dashIfEmpty(rec.Meta.ContextKey))
		fmt.Fprintf(a.Stdout, "  时间:   %s\n", rec.Meta.CreatedAt)
		fmt.Fprintf(a.Stdout, "  字节:   %d\n", rec.Meta.Bytes)
		fmt.Fprintf(a.Stdout, "  哈希:   %s\n", rec.Meta.Hash)
		fmt.Fprintf(a.Stdout, "  稳定:   %v\n", rec.Meta.Stable)

		if len(rec.Limits) > 0 {
			fmt.Fprintln(a.Stdout, "  预算:")
			for _, k := range []string{"maxFileBytes", "maxArtifactBytes", "maxTotalBytes"} {
				if v, ok := rec.Limits[k]; ok {
					fmt.Fprintf(a.Stdout, "    %-18s %d\n", k, v)
				}
			}
		}
		fmt.Fprintf(a.Stdout, "\n注入条目 (%d):\n", len(rec.Entries))
		for _, e := range rec.Entries {
			flag := ""
			if e.Kind == specrune.EntryKindNavigation {
				flag = " [导航，正文按需读取]"
			} else if e.Truncated {
				flag = " [已截断]"
			}
			fmt.Fprintf(a.Stdout, "  %-52s %8d  %-9s %s%s\n",
				e.File, e.Bytes, e.Source, e.Reason, flag)
		}
		if len(rec.Dropped) > 0 {
			fmt.Fprintf(a.Stdout, "\n被裁掉的候选 (%d) —— 这就是「为什么没注入」:\n", len(rec.Dropped))
			for _, d := range rec.Dropped {
				fmt.Fprintf(a.Stdout, "  %-52s %-9s %s\n", d.File, d.Source, d.Reason)
			}
		}
		if flags.boolFlag("full") {
			fmt.Fprintln(a.Stdout, "\n--- 注入块 ---")
			fmt.Fprintln(a.Stdout, rec.Block)
		}
		return nil

	case "diff":
		root, err := a.requireRepo(flags)
		if err != nil {
			return err
		}
		fromID, toID := flags.arg(1), flags.arg(2)
		if fromID == "" || toID == "" {
			return usagef("用法: specrune snapshot diff <旧id> <新id>")
		}
		from, err := specrune.LoadSnapshot(root, fromID)
		if err != nil {
			return err
		}
		to, err := specrune.LoadSnapshot(root, toID)
		if err != nil {
			return err
		}
		diff := specrune.DiffSnapshots(from, to)
		if flags.boolFlag("json") {
			return a.printJSON(diff)
		}
		if diff.Identical {
			fmt.Fprintln(a.Stdout, "两份快照的注入块逐字节相同（前缀缓存未失效）。")
			return nil
		}
		fmt.Fprintf(a.Stdout, "%s -> %s\n", diff.From.ID, diff.To.ID)
		if len(diff.AddedFiles) > 0 {
			fmt.Fprintf(a.Stdout, "新增文件: %s\n", strings.Join(diff.AddedFiles, ", "))
		}
		if len(diff.RemovedFls) > 0 {
			fmt.Fprintf(a.Stdout, "移除文件: %s\n", strings.Join(diff.RemovedFls, ", "))
		}
		fmt.Fprintf(a.Stdout, "首个差异行: %d\n\n", diff.FirstDiffAt)
		for i, l := range diff.Lines {
			switch l.Kind {
			case "add":
				fmt.Fprintf(a.Stdout, "+ %s\n", l.Text)
			case "del":
				fmt.Fprintf(a.Stdout, "- %s\n", l.Text)
			default:
				if i >= diff.FirstDiffAt-3 && i <= diff.FirstDiffAt+40 {
					fmt.Fprintf(a.Stdout, "  %s\n", l.Text)
				}
			}
		}
		return nil
	}
	return usagef("未知的 snapshot 子命令: %s（可用：%s）", sub, strings.Join(snapshotSubcommands, " / "))
}

// snapshotSubcommands 是 snapshot 子命令清单（usage 提示与一致性测试共用）。
var snapshotSubcommands = []string{"list", "show", "diff"}

// snapshotHelp 打印 snapshot 子命令的完整用法（req:cli-contract#cli-self-discovery-contract）。文本与
// snapshotSubcommands 的一致性由 help_test.go 锁死。
func (a *App) snapshotHelp() {
	fmt.Fprint(a.Stdout, `specrune snapshot — 注入快照回放与比较（可观测性，req:injection-chain#injection-snapshot）

用法:
  specrune snapshot <子命令> [参数]

子命令:
  list [--json]            列出注入快照（每仓库保留最近 50 份；裸调用时的默认）
  show <id> [--json] [--full]
                           查看一份快照：命中清单、被裁原因、注入条目
                           （--full 附注入块全文）
  diff <旧id> <新id> [--json]
                           比较两份快照的注入块（诊断前缀缓存失效）

通用参数:
  --repo <路径>            指定仓库根（默认从当前目录向上寻找）
  help, -h, --help         显示本帮助
`)
}

// snapshotKindLabel 把快照来源渲染成人读标签（req:injection-runtime#per-round-session-snapshot）：会话快照与会话内逐轮注入
// 对应，子代理快照对应 context.compile；升级前的旧记录无 Kind，按子代理处理。
func snapshotKindLabel(kind string) string {
	if kind == specrune.SnapshotKindSession {
		return "会话"
	}
	return "子代理"
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n <= 1 {
		return string(runes[:n])
	}
	return string(runes[:n-1]) + "…"
}
