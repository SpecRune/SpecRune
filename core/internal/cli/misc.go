package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/daemon"
	"specrune/internal/ipc"
	"specrune/internal/platform"
	"specrune/internal/trellis"
	"specrune/internal/ui"
)

// statPath 返回路径是否存在且是目录。
func statPath(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// pickPlatforms 弹一个勾选框选择要初始化的平台，返回勾选项（顺序固定）。
//
// 交互实现是 internal/ui 的 huh 表单（§20.2）；这里只管 init 的语义：
// 全不勾 = 不安装，取消 = 未写入任何文件。
//
// 非终端的判定放在这里（而不是 ui 层），因为「弹不出勾选框」对 init 意味着
// 必须改用显式旗标——这句提示是 init 专有的。
func (a *App) pickPlatforms() ([]string, error) {
	f, ok := a.Stdin.(*os.File)
	if !ok || !a.stdinInteractive() {
		return nil, fmt.Errorf("stdin 不是终端，无法弹出平台勾选框")
	}
	// 标题只写「选什么」，按键提示由 huh 自己渲染帮助行（空格/回车/Esc），
	// 手写在标题里会和真实键位漂移。
	picked, err := a.ui().Checkbox(f, "选择要初始化的平台",
		[]ui.CheckItem{
			{Label: "pi", Desc: "Pi 扩展 + 代理/技能资产（.pi/）", On: true},
			{Label: "opencode", Desc: "OpenCode 插件（.opencode/plugins/specrune.ts）", On: true},
		})
	if errors.Is(err, ui.ErrCanceled) {
		return nil, fmt.Errorf("已取消 init（未写入任何文件）")
	}
	if err != nil {
		return nil, err
	}
	labels := strings.Join(picked, ", ")
	if labels == "" {
		labels = "不安装"
	}
	a.ui().Printf("已选平台: %s\n", labels)
	return picked, nil
}

// cmdInit 建立 `.trellis/` 结构。
func (a *App) cmdInit(args []string) error {
	flags := parseArgs(args, "force", "json", "pi", "opencode")

	// init 的目标目录是**当前目录**，不做向上查找。
	//
	// 这与其它子命令不同，而且必须不同：`task` / `context` 这些命令用
	// FindRepoRoot 逐级向上找 `.trellis/`（对齐上游 Python 脚本的
	// `get_repo_root`），因为它们的任务是在已有项目里读数据。init 的任务是
	// 创建一个项目，若也向上找，在一个尚未初始化的子目录里执行就会命中祖先
	// 项目的 `.trellis/`，然后把整棵脚手架写进**祖先仓库**——上游 init.ts 用的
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
	if v := flags.flag("dir"); v != "" {
		abs, err := filepath.Abs(v)
		if err != nil {
			return err
		}
		root = abs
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
	projectType, ok := trellis.ParseSpecProjectType(flags.flag("type"))
	if !ok {
		return usagef("--type 取值无效 %q（可选 backend / frontend / fullstack / auto）",
			flags.flag("type"))
	}

	// 平台选择。--pi/--opencode 是显式多选（可同给 = 都装）；--platform 是
	// 存量单选（pi|opencode|none，extension.ts 的提示语在用它）。两者同时
	// 出现意味着意图不明确，报错而不是替用户挑一个。
	wantPi := flags.boolFlag("pi")
	wantOC := flags.boolFlag("opencode")
	platformFlag := strings.TrimSpace(flags.flag("platform"))
	if platformFlag != "" && (wantPi || wantOC) {
		return usagef("--pi/--opencode 与 --platform 不能同时给（用 --pi/--opencode 多选，或 --platform pi|opencode|none 单选）")
	}
	forceFlag := flags.boolFlag("force")
	developerFlag := flags.flag("developer", "dev", "assignee")

	// 重初始化菜单。条件全部满足才弹：项目已初始化且任务目录非空（非空
	// 说明项目确实在用，弹菜单才有意义；空目录直接走完整流程，但这不再是
	// 「中断补建引导任务」的语义——引导任务只在首次 init 创建）、交互终端、
	// 没给任何显式旗标——给了旗标就是明确意图，不该被菜单拦一道。
	if a.initializedWithTasks(root) && a.stdinInteractive() &&
		!forceFlag && !wantPi && !wantOC && platformFlag == "" &&
		developerFlag == "" && len(packages) == 0 &&
		flags.flag("type") == "" && !flags.boolFlag("json") {
		switch a.chooseOption("该项目已初始化。要做什么？", []ui.Option{
			{Label: "补装平台适配（pi / opencode）", Value: "add-platform"},
			{Label: "重设本机开发者身份", Value: "add-developer"},
			{Label: "完整重初始化（补齐缺失文件，不改已有内容）", Value: "full"},
		}, 2) {
		case "add-platform":
			return a.reinitAddPlatforms(root)
		case "add-developer":
			return a.reinitAddDeveloper(root)
		case "full":
			// 落到下面的正常流程。
		default:
			fmt.Fprintln(a.Stdout, "已取消。")
			return nil
		}
	}

	// ---- 开发者身份 ----
	// 解析顺序：旗标 → 环境变量 → 既有 .developer → 交互询问（必答）。
	// git config user.name 只在询问里作回车默认建议，不静默采用：共享机器
	// 的全局配置经常不是本项目身份，写错会进 .developer 与 workspace 目录。
	developer := developerFlag
	if developer == "" {
		developer = os.Getenv(trellis.EnvDeveloper)
	}
	if developer == "" {
		developer = trellis.Developer(root)
	}
	if developer == "" && a.stdinInteractive() {
		name, nerr := a.askDeveloperName()
		if nerr != nil {
			return nerr
		}
		developer = name
	}

	// ---- monorepo 探测 ----
	// --package 显式声明优先；config.yaml 已声明包的重跑不再问（InitProject
	// 会以声明为准铺各包目录）。探测到线索但非交互时不自动启用：CI 里
	// 悄悄改变 spec 目录布局是惊吓，stderr 提示即可。
	if len(packages) == 0 {
		alreadyDeclared := false
		if cfg, cfgErr := trellis.LoadConfig(root); cfgErr == nil && cfg != nil {
			alreadyDeclared = cfg.IsMonorepo()
		}
		if detected := trellis.DetectMonorepoPackages(root); !alreadyDeclared && len(detected) > 0 {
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

	var platforms []string
	switch {
	case wantPi && wantOC:
		platforms = []string{"pi", "opencode"}
	case wantPi:
		platforms = []string{"pi"}
	case wantOC:
		platforms = []string{"opencode"}
	case platformFlag != "":
		platforms = []string{platformFlag} // 取值合法性由 scaffold 校验并报错
	default:
		// 一个平台都没指定：交互终端弹勾选框；非交互环境（CI、管道、测试）
		// 报错要求显式指定——静默挑个默认平台会让脚本产出的仓库和终端里
		// 跑出来的不一致，而这种不一致只会在很久以后被发现。
		if !isTerminal(a.Stdin) || !isTerminalWriter(a.Stdout) {
			return fmt.Errorf("非交互环境下必须显式选择平台：\n" +
				"  --pi 装 Pi 扩展；--opencode 装 OpenCode 插件；两者可同给。\n" +
				"  或沿用 --platform pi|opencode|none。交互式终端里裸跑会弹勾选框。")
		}
		picked, perr := a.pickPlatforms()
		if perr != nil {
			return perr
		}
		if len(picked) == 0 {
			picked = []string{"none"} // 全不勾 = 显式跳过，scaffold 会打警告
		}
		platforms = picked
	}

	return a.runInit(root, trellis.InitParams{
		Developer:   developer,
		Packages:    packages,
		ProjectType: projectType,
		Platforms:   platforms,
		Force:       forceFlag,
	}, flags.boolFlag("json"))
}

// runInit 调 InitProject 并打印结果，是 cmdInit 与重初始化菜单动作共用的
// 收尾通道：菜单三个动作最终也走同一条落盘与报告路径，保证输出形状一致。
func (a *App) runInit(root string, params trellis.InitParams, jsonOut bool) error {
	res, err := trellis.InitProject(root, params)
	if err != nil {
		return err
	}
	if jsonOut {
		return a.printJSON(res)
	}
	a.printInitResult(res)
	return nil
}

// printInitResult 打印 init 结果。脚本读 stdout 的行式输出（+ / ~ / =），
// 所以「需要知道但不构成失败」的提示必须留在 stderr。
// 视觉层次（§20）：✓ 行走统一反馈语法，分组标题 bold；文件清单标记是
// 结构性符号，保持素面不落语义色。
func (a *App) printInitResult(res *trellis.InitResult) {
	u := a.ui()
	u.OK(res.RepoRoot, "已初始化")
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
	u.Println("  - 编辑 .trellis/workflow.md，让它描述你们真实的工作方式")
	u.Println("  - 在 .trellis/spec/<层>/index.md 下写入本层的约定")
	u.Println("  - specrune task create \"<标题>\" --description \"<描述>\"")
}

// repoSubcommands 是 repo 子命令清单（usage 提示与一致性测试共用）。
var repoSubcommands = []string{"list", "register", "unregister", "prune"}

// cmdRepo 管理仓库注册表。
func (a *App) cmdRepo(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	// §14：帮助路径与 task/daemon 同构——不能是死胡同。
	switch args[0] {
	case "help", "-h", "--help":
		a.repoHelp()
		return nil
	}
	flags := parseArgs(args, "json")
	sub := flags.arg(0)
	rest := args[1:]

	switch sub {
	case "list", "ls":
		var res ipc.RepoListResult
		err := a.call(ipc.MethodRepoList, map[string]any{}, &res, nil)
		if err != nil {
			// 守护进程不可用时退回读注册表文件本身
			path, perr := repoRegistryPath()
			if perr != nil {
				return err
			}
			if _, serr := os.Stat(path); serr != nil {
				fmt.Fprintln(a.Stdout, "还没有注册任何仓库（注册表不存在）。")
				return nil
			}
			fmt.Fprintf(a.Stdout, "守护进程未运行。注册表: %s\n", path)
			return nil
		}
		if flags.boolFlag("json") {
			return a.printJSON(res)
		}
		if len(res.Repos) == 0 {
			fmt.Fprintln(a.Stdout, "还没有注册任何仓库。")
			return nil
		}
		for _, r := range res.Repos {
			state := ""
			if r.Missing {
				state = "  [路径不存在]"
			}
			fmt.Fprintf(a.Stdout, "%s%s\n", r.Root, state)
			if r.ActiveTask != "" {
				fmt.Fprintf(a.Stdout, "    %s (%s) · %d 任务\n", r.ActiveTaskName, r.ActiveStatus, r.TaskCount)
			}
		}
		return nil

	case "register", "add":
		sub2 := parseArgs(rest, "json")
		target := sub2.arg(0)
		if target == "" {
			target = a.Cwd
		}
		abs, err := filepathAbs(target)
		if err != nil {
			return err
		}
		if _, err := os.Stat(trellis.WorkflowDir(abs)); err != nil {
			return fmt.Errorf("不是一个 SpecRune 项目：%s 不存在", trellis.WorkflowDir(abs))
		}
		var out map[string]any
		if err := a.call(ipc.MethodRepoRegister, map[string]any{
			"root": abs, "alias": sub2.flag("alias"),
		}, &out, nil); err != nil {
			return err
		}
		// §20 反馈行语法：repo 注册/移除也是 ✓ 反馈行，必须走 ui 出口。
		a.ui().OK(abs, "已注册")
		return nil

	case "unregister", "remove", "rm":
		sub2 := parseArgs(rest, "json")
		target := sub2.arg(0)
		if target == "" {
			return usagef("用法: specrune repo unregister <路径>")
		}
		abs, err := filepathAbs(target)
		if err != nil {
			return err
		}
		var out struct {
			Removed bool `json:"removed"`
		}
		if err := a.call(ipc.MethodRepoUnregister, map[string]any{"root": abs}, &out, nil); err != nil {
			return err
		}
		if !out.Removed {
			fmt.Fprintf(a.Stdout, "该仓库不在注册表里: %s\n", abs)
			return nil
		}
		a.ui().OK(abs, "已移除")
		return nil

	case "prune":
		// §22.2：本地兜底**只在守护进程不可达时**才允许。
		//
		// 这里刻意不用 a.call 的「远程失败即降级」：a.call 拿一个存活守护
		// 进程的拒绝（方法不存在 / 内部错误）也走文件兜底，而剪除是写操作
		// ——文件改完守护进程内存里的旧名单还在，下一次持久化就把死路径原样
		// 写回，用户却已经看到「已清理」（2026-09-27 实测：旧守护进程缺
		// repo.prune，命令报成功而 list 里条目依旧）。所以：连不上才降级，
		// 连上了但拒绝就是硬错误。
		var res ipc.RepoPruneResult
		client, cerr := daemon.ClientWithDaemon()
		if cerr != nil {
			if err := pruneRegistryFile(&res); err != nil {
				return err
			}
		} else {
			defer func() { _ = client.Close() }()
			if err := client.Call(ipc.MethodRepoPrune, map[string]any{}, &res); err != nil {
				return fmt.Errorf("守护进程拒绝了剪除请求：%w\n"+
					"  它的内存名单仍是权威，直接改注册表文件会被它下次持久化写回。\n"+
					"  守护进程版本比这个二进制旧时，先 `specrune daemon restart`。", err)
			}
		}
		// 空集在两条路径（守护进程 / 本地兜底）上都是空数组，`--json` 的
		// 字节因此一致（§22.2）。
		if res.Removed == nil {
			res.Removed = []string{}
		}
		if flags.boolFlag("json") {
			return a.printJSON(res)
		}
		if len(res.Removed) == 0 {
			fmt.Fprintln(a.Stdout, "没有失效的仓库条目。")
			return nil
		}
		// 一行汇总 + 逐条列出：条目数可能很多，逐条 ✓ 行会被噪声淹没，
		// 而删了哪些路径必须逐条可见。
		u := a.ui()
		u.Printf("%s 已清理 %d 个失效仓库条目:\n", u.OkMark(), len(res.Removed))
		for _, root := range res.Removed {
			u.Println("  " + u.Muted(root))
		}
		return nil
	}
	return usagef("未知的 repo 子命令: %s（可用：%s）", sub, strings.Join(repoSubcommands, " / "))
}

// repoHelp 打印 repo 子命令的完整用法（§14）。文本与 repoSubcommands 的
// 一致性由 help_test.go 锁死：清单加项漏改这里会先红。
func (a *App) repoHelp() {
	fmt.Fprint(a.Stdout, `specrune repo — 仓库注册表管理

用法:
  specrune repo <子命令> [参数]

子命令:
  list [--json]            列出已注册仓库（裸调用时的默认）
  register <路径> [--alias A]
                           登记一个仓库（缺省为当前目录；须已 specrune init）
  unregister <路径>        从注册表移除一个仓库
  prune [--json]           一次性剪除全部失效条目（路径已不在的仓库）

说明:
  注册表是用户级文件（不在任何仓库内），守护进程按它决定监听哪些仓库。
  守护进程未运行时 list 退为显示注册表文件的位置。
  prune 的失效判定与 list 的 [路径不存在] 同一口径；失效条目会在你下次
  进入该项目用 specrune 时自动重新注册，所以剪除不需要确认。

  help, -h, --help         显示本帮助
`)
}

// cmdSnapshot 查看注入快照。
func (a *App) cmdSnapshot(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	// §14：帮助路径与 task/daemon 同构——不能是死胡同。
	switch args[0] {
	case "help", "-h", "--help":
		a.snapshotHelp()
		return nil
	}
	flags := parseArgs(args, "json", "full")
	sub := flags.arg(0)

	switch sub {
	case "list", "ls":
		root, err := a.requireRepo(flags)
		if err != nil {
			return err
		}
		var out struct {
			Snapshots []trellis.SnapshotMeta `json:"snapshots"`
		}
		err = a.call(ipc.MethodSnapshotList, map[string]any{"repoRoot": root}, &out, func() error {
			out.Snapshots = trellis.ListSnapshots(root)
			return nil
		})
		if err != nil {
			return err
		}
		if flags.boolFlag("json") {
			return a.printJSON(out)
		}
		if len(out.Snapshots) == 0 {
			fmt.Fprintln(a.Stdout, "还没有注入快照。")
			return nil
		}
		fmt.Fprintf(a.Stdout, "%-24s %-11s %-28s %9s %6s %6s %s\n",
			"ID", "角色", "任务", "字节", "条目", "裁掉", "稳定")
		for _, s := range out.Snapshots {
			stable := "变化"
			if s.Stable {
				stable = "稳定"
			}
			task := s.TaskName
			if task == "" {
				task = s.TaskRef
			}
			fmt.Fprintf(a.Stdout, "%-24s %-11s %-28s %9d %6d %6d %s\n",
				s.ID, s.Agent, truncate(task, 28), s.Bytes, s.EntryCount, s.DroppedCount, stable)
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
		rec, err := trellis.LoadSnapshot(root, id)
		if err != nil {
			return err
		}
		if flags.boolFlag("json") {
			return a.printJSON(rec)
		}
		fmt.Fprintf(a.Stdout, "快照 %s\n", rec.Meta.ID)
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
			if e.Truncated {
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
		from, err := trellis.LoadSnapshot(root, fromID)
		if err != nil {
			return err
		}
		to, err := trellis.LoadSnapshot(root, toID)
		if err != nil {
			return err
		}
		diff := trellis.DiffSnapshots(from, to)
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

// snapshotHelp 打印 snapshot 子命令的完整用法（§14）。文本与
// snapshotSubcommands 的一致性由 help_test.go 锁死。
func (a *App) snapshotHelp() {
	fmt.Fprint(a.Stdout, `specrune snapshot — 注入快照回放与比较（可观测性，§4.4）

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

// cmdSubagent 查看子代理运行实例。
//
// 自研 spawn 链路删除后（§4.5：运输层在 pi-subagents 进程内），守护进程
// 不再持有子代理，这里只剩一个恒空的 list——保留它是为了命令面与看板
// 契约不随本裁决同步收缩。
func (a *App) cmdSubagent(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	// §14：帮助路径与 task/daemon 同构——不能是死胡同。
	switch args[0] {
	case "help", "-h", "--help":
		a.subagentHelp()
		return nil
	}
	flags := parseArgs(args, "json")
	sub := flags.arg(0)

	switch sub {
	case "list", "ls":
		var out struct {
			Subagents []ipc.SubagentEntry `json:"subagents"`
		}
		if err := a.call(ipc.MethodSubagentList, map[string]any{}, &out, nil); err != nil {
			return err
		}
		if flags.boolFlag("json") {
			return a.printJSON(out)
		}
		if len(out.Subagents) == 0 {
			fmt.Fprintln(a.Stdout, "没有子代理运行实例。")
			return nil
		}
		fmt.Fprintf(a.Stdout, "%-10s %-11s %-8s %-12s %s\n", "角色", "状态", "PID", "开始", "任务")
		for _, s := range out.Subagents {
			fmt.Fprintf(a.Stdout, "%-10s %-11s %-8d %-12s %s\n",
				s.Role, s.State, s.PID, s.StartedAt, s.TaskRef)
		}
		return nil
	}
	return usagef("未知的 subagent 子命令: %s（可用：%s）", sub, strings.Join(subagentSubcommands, " / "))
}

// subagentSubcommands 是 subagent 子命令清单（usage 提示与一致性测试共用）。
var subagentSubcommands = []string{"list"}

// subagentHelp 打印 subagent 子命令的完整用法（§14）。文本与
// subagentSubcommands 的一致性由 help_test.go 锁死。
func (a *App) subagentHelp() {
	fmt.Fprint(a.Stdout, `specrune subagent — 子代理运行实例查询

用法:
  specrune subagent <子命令>

子命令:
  list [--json]            列出子代理运行实例（裸调用时的默认）

说明:
  自研 spawn 链路已删除（§4.5：运输层在 pi-subagents 进程内），守护进程
  不再持有子代理，list 当前恒为空集——保留命令面是为了与看板契约同步，
  不是遗漏。

  help, -h, --help         显示本帮助
`)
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

func filepathAbs(p string) (string, error) { return filepath.Abs(p) }

func repoRegistryPath() (string, error) { return platform.RepoRegistryPath() }

// pruneRegistryFile 是 `repo prune` 的本地兜底：守护进程不可达时直接剪注册表
// 文件（§22.2）。
//
// 只有守护进程不可达才会走到这里——那时没有任何进程持有内存名单，文件就是最终
// 事实；可达时必须走 IPC，绕过内存名单改文件会被它下次持久化原样写回。
//
// 剪除判定与写回都复用 daemon.RepoRegistry：判定的单一来源在注册表实现里
// （RepoStatusOf 与剪除共用 repoMissing），格式知识也只有一份，CLI 侧不必再
// 复刻一遍 repos.json 的读写。
func pruneRegistryFile(out *ipc.RepoPruneResult) error {
	path, err := repoRegistryPath()
	if err != nil {
		return err
	}
	return pruneRegistryFileAt(path, out)
}

// pruneRegistryFileAt 是 pruneRegistryFile 的可测形态（测试用临时注册表文件，
// 不碰用户级注册表）。
func pruneRegistryFileAt(path string, out *ipc.RepoPruneResult) error {
	out.Removed = daemon.NewRepoRegistry(path, nil).PruneMissing()
	return nil
}

// ensureDaemonForConsole 让控制台启动时顺便把守护进程拉起来。
//
// 看板在守护进程没跑时也能工作（磁盘直读），但「能看到实时变化」和
// 「要手动刷新」的体验差别很大，所以顺手拉一次，失败也不拦着启动。
func ensureDaemonForConsole() {
	_ = daemon.EnsureDaemon()
}
