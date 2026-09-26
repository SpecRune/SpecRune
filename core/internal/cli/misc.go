package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/term"

	"specrune/internal/daemon"
	"specrune/internal/ipc"
	"specrune/internal/platform"
	"specrune/internal/trellis"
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
// 只应在 isTerminal 校验通过后调用。raw 模式用 x/term，按键自己解析：
// x/term 只管模式切换，方向键序列（ESC [ A/B）是 VT 标准、数字是普通
// 字节——两条路都支持，于是没有方向键输入的老 Windows 控制台也能靠数字
// 完成选择。全不勾返回空切片（调用方解释为 none）；Esc/Ctrl-C/q 返回错误，
// 此时 init 尚未写入任何文件。
func (a *App) pickPlatforms() ([]string, error) {
	f, ok := a.Stdin.(*os.File)
	if !ok {
		return nil, fmt.Errorf("stdin 不是终端，无法弹出平台勾选框")
	}
	state, err := term.MakeRaw(int(f.Fd()))
	if err != nil {
		return nil, fmt.Errorf("进入 raw 模式失败: %w", err)
	}
	defer func() { _ = term.Restore(int(f.Fd()), state) }()

	items := []struct {
		label string
		desc  string
		on    bool
	}{
		{"pi", "Pi 扩展 + 代理/技能资产（.pi/）", true},
		{"opencode", "OpenCode 插件（.opencode/plugins/specrune.ts）", true},
	}
	const header = "选择要初始化的平台（空格或数字切换，↑↓ 移动，回车确认，Esc 取消）："
	cursor := 0
	drawn := 0

	// render 全量重绘：先把上一次画的行原地清掉，再写一遍。终端里看到的
	// 是同一个位置的原地刷新，而不是每次按键刷一屏。
	render := func() {
		if drawn > 0 {
			fmt.Fprintf(a.Stdout, "\x1b[%dA\r\x1b[J", drawn)
		}
		var b strings.Builder
		b.WriteString(header + "\n")
		for i, it := range items {
			mark, cur := " ", "  "
			if it.on {
				mark = "x"
			}
			if i == cursor {
				cur = "> "
			}
			fmt.Fprintf(&b, "%s[%s] %-9s %s\n", cur, mark, it.label, it.desc)
		}
		fmt.Fprint(a.Stdout, b.String())
		drawn = 1 + len(items)
	}
	clearFrame := func() {
		if drawn > 0 {
			fmt.Fprintf(a.Stdout, "\x1b[%dA\r\x1b[J", drawn)
			drawn = 0
		}
	}

	render()
	buf := make([]byte, 16)
	for {
		n, rerr := f.Read(buf)
		if n == 0 || rerr != nil {
			clearFrame()
			return nil, fmt.Errorf("读取勾选输入失败，已取消（未写入任何文件）")
		}
		// 逐字节走完整个缓冲区：管道喂进来的 pty 会把 "1\r" 合并成一次
		// read，只看首字节会把回车吞掉——表现是回车确认没反应、EOF 报错。
		key := buf[:n]
		for i := 0; i < len(key); {
			b := key[i]
			switch {
			case b == 0x1b && i+2 < len(key) && key[i+1] == '[' && (key[i+2] == 'A' || key[i+2] == 'B'):
				if key[i+2] == 'A' && cursor > 0 { // ↑
					cursor--
				}
				if key[i+2] == 'B' && cursor < len(items)-1 { // ↓
					cursor++
				}
				i += 3
				continue
			case b == ' ' || (b >= '1' && b <= '9'):
				// 空格切光标项；数字直接切对应项（并把光标移过去）。
				idx := cursor
				if b != ' ' {
					idx = int(b - '1')
				}
				if idx >= 0 && idx < len(items) {
					cursor = idx
					items[idx].on = !items[idx].on
				}
			case b == '\r' || b == '\n':
				var picked []string
				for _, it := range items {
					if it.on {
						picked = append(picked, it.label)
					}
				}
				clearFrame()
				labels := strings.Join(picked, ", ")
				if labels == "" {
					labels = "不安装"
				}
				fmt.Fprintf(a.Stdout, "已选平台: %s\n", labels)
				return picked, nil
			case b == 0x03 || b == 'q' || b == 'Q':
				clearFrame()
				return nil, fmt.Errorf("已取消 init（未写入任何文件）")
			case b == 0x1b:
				// 单独的 Esc = 取消；带尾巴的是转义序列，整段跳过——
				// 尤其是修饰过的方向键（Shift+↑ 形如 ESC[1;2A），跳不干净
				// 会让里面的 '1' 落进数字分支误触切换。
				if i+1 == len(key) {
					clearFrame()
					return nil, fmt.Errorf("已取消 init（未写入任何文件）")
				}
				i += 2 // 跳过 ESC 与紧跟的字节
				if key[i-1] == '[' {
					// CSI：读到终止字节（0x40–0x7E）为止。
					for i < len(key) && (key[i] < 0x40 || key[i] > 0x7e) {
						i++
					}
					if i < len(key) {
						i++
					}
				}
				continue
			}
			i++
		}
		render()
	}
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
		switch a.chooseOption("该项目已初始化。要做什么？", []optionItem{
			{label: "补装平台适配（pi / opencode）", value: "add-platform"},
			{label: "重设本机开发者身份", value: "add-developer"},
			{label: "完整重初始化（补齐缺失文件，不改已有内容）", value: "full"},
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
func (a *App) printInitResult(res *trellis.InitResult) {
	fmt.Fprintf(a.Stdout, "✓ 已初始化: %s\n  开发者: %s\n  规范类型: %s\n\n",
		res.RepoRoot, res.Developer, res.ProjectType)
	if len(res.Created) > 0 {
		fmt.Fprintf(a.Stdout, "新建 %d 项:\n", len(res.Created))
		for _, c := range res.Created {
			fmt.Fprintln(a.Stdout, "  + "+c)
		}
	}
	if len(res.Updated) > 0 {
		fmt.Fprintf(a.Stdout, "\n覆写 %d 项:\n", len(res.Updated))
		for _, c := range res.Updated {
			fmt.Fprintln(a.Stdout, "  ~ "+c)
		}
	}
	if len(res.Skipped) > 0 {
		fmt.Fprintf(a.Stdout, "\n保留 %d 项已有内容（未覆盖）:\n", len(res.Skipped))
		for _, c := range res.Skipped {
			fmt.Fprintln(a.Stdout, "  = "+c)
		}
		fmt.Fprintln(a.Stdout, "\n要覆盖请显式传 --force。")
	}
	// 提示走 stderr：它们是「你需要知道但没让它失败」的事，
	// 混进 stdout 会让脚本里的 init 输出多出无法解析的行。
	for _, n := range res.Notes {
		fmt.Fprintln(a.Stderr, "! "+n)
	}
	fmt.Fprintln(a.Stdout, "\n下一步:")
	if res.InitTask != "" {
		fmt.Fprintf(a.Stdout,
			"  - 规范目录现在是空骨架，任务 %s 负责把它填成本项目真实的约定：\n"+
				"      specrune task start %s\n", res.InitTask, res.InitTask)
	}
	fmt.Fprintln(a.Stdout, "  - 编辑 .trellis/workflow.md，让它描述你们真实的工作方式")
	fmt.Fprintln(a.Stdout, "  - 在 .trellis/spec/<层>/index.md 下写入本层的约定")
	fmt.Fprintln(a.Stdout, "  - specrune task create \"<标题>\" --description \"<描述>\"")
}

// cmdRepo 管理仓库注册表。
func (a *App) cmdRepo(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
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
		fmt.Fprintf(a.Stdout, "✓ 已注册: %s\n", abs)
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
		fmt.Fprintf(a.Stdout, "✓ 已移除: %s\n", abs)
		return nil
	}
	return usagef("未知的 repo 子命令: %s", sub)
}

// cmdSnapshot 查看注入快照。
func (a *App) cmdSnapshot(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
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
	return usagef("未知的 snapshot 子命令: %s", sub)
}

// cmdSubagent 查看子代理。
func (a *App) cmdSubagent(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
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
	case "spawn":
		return a.subagentSpawn(flags)
	case "events":
		id := flags.arg(1)
		if id == "" {
			return usagef("用法: specrune subagent events <id>")
		}
		events, err := fetchSubagentEvents(id)
		if err != nil {
			return err
		}
		if flags.boolFlag("json") {
			return a.printJSON(map[string]any{"events": events})
		}
		for _, e := range events {
			fmt.Fprintf(a.Stdout, "%-10s %-10s %s\n", e.Event, e.Tool, e.Detail)
		}
		return nil
	}
	return usagef("未知的 subagent 子命令: %s", sub)
}

// subagentSpawn 派发一个子代理。
//
// 默认**同步等待**并打印子代理的回复。这不是为了省事：派发子代理的主要
// 调用方是编辑器扩展里的一次工具调用，模型需要拿到结果才能继续推理。
// 「返回一个还在跑的 id」对模型没有意义——它没法用这个 id 做任何事。
// 需要拿到句柄就走的场景（脚本、批量派发）用 --detach。
func (a *App) subagentSpawn(flags *argSet) error {
	role := strings.TrimSpace(flags.flag("role"))
	if role == "" {
		return usagef("用法: specrune subagent spawn --role implement|check|research [--task <ref>] [--prompt <text>] [--detach] [--json]")
	}
	switch role {
	case "implement", "check", "research":
	default:
		return usagef("--role 只能是 implement / check / research，收到 %q", role)
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	prompt := flags.flag("prompt")
	if prompt == "" {
		if pf := flags.flag("prompt-file"); pf != "" {
			var b []byte
			var rerr error
			if pf == "-" {
				// 从 stdin 读：调用方（编辑器扩展）拿到的派发说明可能很长，
				// 而 Windows 的命令行上限是 32767 字符。走 argv 会在那里
				// 静默截断，走 stdin 不会。
				b, rerr = io.ReadAll(a.Stdin)
			} else {
				b, rerr = os.ReadFile(pf)
			}
			if rerr != nil {
				return fmt.Errorf("读取 prompt 失败: %w", rerr)
			}
			prompt = string(b)
		}
	}

	timeoutMS := 0
	if v := strings.TrimSpace(flags.flag("timeout")); v != "" {
		n, cerr := strconv.Atoi(v)
		if cerr != nil || n < 0 {
			return usagef("--timeout 需要一个非负的毫秒数，收到 %q", v)
		}
		timeoutMS = n
	}

	detach := flags.boolFlag("detach", "async")
	params := map[string]any{
		"repoRoot":  root,
		"role":      role,
		"taskRef":   flags.flag("task"),
		"prompt":    prompt,
		"timeoutMs": timeoutMS,
		"wait":      !detach,
		// 等待上限与运行上限分开传：Spawn 用 timeoutMs 给子进程设 deadline，
		// 而 Await 的等待窗口要略宽一点，否则子进程在最后一刻被杀掉时，
		// 等待方会先超时返回，永远看不到那个「超时失败」的真实结论。
		"waitTimeoutMs": waitWindow(timeoutMS),
	}

	var out map[string]any
	if err := a.call(ipc.MethodSubagentSpawn, params, &out, nil); err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	return a.printSpawnOutcome(out, detach)
}

// waitWindow 给出比运行超时略宽的等待窗口。
func waitWindow(timeoutMS int) int {
	if timeoutMS <= 0 {
		return 0
	}
	return timeoutMS + 5000
}

func (a *App) printSpawnOutcome(out map[string]any, detach bool) error {
	id, _ := out["id"].(string)
	role, _ := out["role"].(string)

	if detach {
		fmt.Fprintf(a.Stdout, "已派发 %s（%s）\n", id, role)
		if snap, _ := out["snapshotId"].(string); snap != "" {
			fmt.Fprintf(a.Stdout, "注入快照 %s\n", snap)
		}
		return nil
	}

	entry, _ := out["entry"].(map[string]any)
	state, _ := entry["state"].(string)
	message, _ := entry["message"].(string)
	if output, _ := out["output"].(string); output != "" {
		if _, err := fmt.Fprintln(a.Stdout, output); err != nil {
			return err
		}
	}

	// 状态行走 stderr：stdout 只留给子代理的正文，这样
	// `specrune subagent spawn ... > result.md` 拿到的是一份干净的文件。
	line := "子代理 " + id + " 结束：" + state
	if message != "" {
		line += "（" + message + "）"
	}
	fmt.Fprintln(a.Stderr, line)

	if state == "failed" || state == "cancelled" {
		return &silentExit{code: 1}
	}
	return nil
}

func fetchSubagentEvents(id string) ([]ipc.SubagentEvent, error) {
	// 事件是连接级推送，没有独立的查询方法；这里返回空集合并说明，
	// 而不是假装查到了——一个「永远返回空」的接口比没有这个接口更误导。
	_ = id
	return nil, fmt.Errorf("子代理事件通过 %s 通知实时推送，不提供历史查询。\n"+
		"  看板（specrune console）会实时展示这些事件。", ipc.NotifySubagentEvent)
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

// ensureDaemonForConsole 让控制台启动时顺便把守护进程拉起来。
//
// 看板在守护进程没跑时也能工作（磁盘直读），但「能看到实时变化」和
// 「要手动刷新」的体验差别很大，所以顺手拉一次，失败也不拦着启动。
func ensureDaemonForConsole() {
	_ = daemon.EnsureDaemon()
}
