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
// 交互实现是 internal/ui 的 huh 表单（req:cli-contract#cli-style-contract）；这里只管 init 的语义：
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
	items := make([]ui.CheckItem, 0)
	for _, p := range specrune.Platforms() {
		// OpenCode / Pi / DSH / Claude Code / Codex 已迁到独立 npm 包，不再由 init
		// 落盘；列在勾选框里等于给用户一个必然失败的选项。已迁移宿主的弃用
		// 单独提示一句，避免用户以为它只是被漏掉。
		if p.ID() == "opencode" || p.ID() == "pi" || p.ID() == "dsh" || p.ID() == "claude" || p.ID() == "codex" {
			continue
		}
		items = append(items, ui.CheckItem{Label: p.ID(), Desc: p.Desc(), On: p.DefaultOn()})
	}
	if slices.Contains(specrune.PlatformIDs(), "dsh") {
		fmt.Fprintln(a.Stdout, "DSH 集成已弃用（改用 npx specrune-dsh install），不在勾选列表。")
	}
	if slices.Contains(specrune.PlatformIDs(), "claude") {
		fmt.Fprintln(a.Stdout, "Claude Code 集成已改用 npx specrune-claude install，不在勾选列表。")
	}
	if slices.Contains(specrune.PlatformIDs(), "codex") {
		fmt.Fprintln(a.Stdout, "Codex 集成已改用 npx specrune-codex install（项目级），不在勾选列表。")
	}
	picked, err := a.ui().Checkbox(f, "选择要初始化的平台", items)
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

// platformInitFlagNames 是 cmdInit 的 bool 旗标清单：固定项 + 各平台
// `--<ID>` 多选旗标（平台从 specrune registry 派生，加平台自动获得旗标）。
func platformInitFlagNames() []string {
	return append([]string{"force", "json", "help", "h"}, specrune.PlatformIDs()...)
}

// platformFlagList 报 "--pi/--opencode/--claude" 形态的旗标清单（文案用）。
func platformFlagList() string {
	return "--" + strings.Join(specrune.PlatformIDs(), "/--")
}

// platformChoiceList 报 "pi|opencode|claude" 形态的取值清单（文案用）。
func platformChoiceList() string {
	return strings.Join(specrune.PlatformIDs(), "|")
}

// platformInstallList 是 init 仍能落盘的平台清单：已迁到独立 npm 包的宿主
// 只保留旗标识别（打印指引并退出 2），不再出现在「补装平台」这类安装动作里。
func platformInstallList() []string {
	out := make([]string, 0, len(specrune.PlatformIDs()))
	for _, id := range specrune.PlatformIDs() {
		switch id {
		case "opencode", "pi", "dsh", "claude", "codex":
			continue
		}
		out = append(out, id)
	}
	return out
}

// cmdInit 建立 `.specrune/` 结构。
func (a *App) cmdInit(args []string) error {
	flags := parseArgs(args, platformInitFlagNames()...)

	// req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」：init 会写整棵脚手架，短路必须在解析任何
	// 目标目录之前。非交互环境下没给 --pi/--opencode 时原本会报「非交互环境
	// 下必须显式选择平台」，而 `--help` 的用户要的是用法。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.initHelp()
		return nil
	}

	// npx 把包解到临时的 _npx 目录，退出即清。此时 init 写下的宿主钩子会指向
	// 一个很快消失的 specrune；全局安装是唯一能让钩子长期可用的形态
	// （req:backend/npm-distribution#launcher-contract）。
	if specrune.InstallChannel() == specrune.InstallChannelNPM && specrune.IsNpxTempPath(specrune.ExecutablePath()) {
		return fmt.Errorf("npx 安装是临时的：退出后宿主钩子找不到 specrune。请先 npm i -g specrune，再重跑 init。")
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
	// 用法错误必须以退出码 2 报出（req:backend/error-handling#error-layering）。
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

	// 平台选择。独立旗标是显式多选（可同给 = 都装）；--platform 是
	// 存量单选（pi|opencode|claude|codex|none，extension.ts 的提示语在用它）。两者同时
	// 出现意味着意图不明确，报错而不是替用户挑一个。
	wantPlatforms := make(map[string]bool)
	for _, id := range specrune.PlatformIDs() {
		if flags.boolFlag(id) {
			wantPlatforms[id] = true
		}
	}
	platformFlag := strings.TrimSpace(flags.flag("platform"))
	if platformFlag != "" && len(wantPlatforms) > 0 {
		return usagef("%s 与 --platform 不能同时给（用多选旗标，或 --platform %s|none 单选）",
			platformFlagList(), platformChoiceList())
	}
	// OpenCode / Pi 已迁到独立 npm 包：CLI 不再写 `.opencode/` 与 `.pi/`。
	// 保留旗标只为给出可行动的安装指引（弃用窗口一个 minor），而不是静默回到
	// 旧行为。退出码 2 是用法错误：脚本里把 `init --pi` 当成功继续跑会更糟。
	// 放在互斥校验之后：`--pi --platform opencode` 的「意图不明确」比弃用
	// 提示更具体，先报前者。
	if wantPlatforms["opencode"] || platformFlag == "opencode" {
		fmt.Fprint(a.Stdout, opencodeInstallGuide())
		return &silentExit{code: 2}
	}
	if wantPlatforms["pi"] || platformFlag == "pi" {
		fmt.Fprint(a.Stdout, piInstallGuide())
		return &silentExit{code: 2}
	}
	if wantPlatforms["claude"] || platformFlag == "claude" {
		fmt.Fprint(a.Stdout, claudeInstallGuide())
		return &silentExit{code: 2}
	}
	if wantPlatforms["dsh"] || platformFlag == "dsh" {
		fmt.Fprint(a.Stdout, dshInstallGuide())
		return &silentExit{code: 2}
	}
	if wantPlatforms["codex"] || platformFlag == "codex" {
		fmt.Fprint(a.Stdout, codexInstallGuide())
		return &silentExit{code: 2}
	}
	forceFlag := flags.boolFlag("force")
	// 不留 --dev/--assignee 别名（req:cli-commands#option-registration-cleanup）：未文档别名是隐藏面，帮助与规格都不
	// 登记，误用只会被 parseArgs 静默吞掉；单一正名让报错与帮助指向同一形态。
	developerFlag := flags.flag("developer")

	// 重初始化菜单。条件全部满足才弹：项目已初始化且任务目录非空（非空
	// 说明项目确实在用，弹菜单才有意义；空目录直接走完整流程，但这不再是
	// 「中断补建引导任务」的语义——引导任务只在首次 init 创建）、交互终端、
	// 没给任何显式旗标——给了旗标就是明确意图，不该被菜单拦一道。
	if a.initializedWithTasks(root) && a.stdinInteractive() &&
		!forceFlag && len(wantPlatforms) == 0 && platformFlag == "" &&
		developerFlag == "" && len(packages) == 0 &&
		flags.flag("type") == "" && !flags.boolFlag("json") {
		// 所有宿主平台都迁到独立 npm 包后，platformInstallList 可能为空；
		// 留一个「补装平台适配（）」的死选项只会让人以为这里有东西可装。
		menu := make([]ui.Option, 0, 3)
		if installable := platformInstallList(); len(installable) > 0 {
			menu = append(menu, ui.Option{
				Label: "补装平台适配（" + strings.Join(installable, " / ") + "）",
				Value: "add-platform",
			})
		}
		menu = append(menu,
			ui.Option{Label: "重设本机开发者身份", Value: "add-developer"},
			ui.Option{Label: "完整重初始化（补齐缺失文件，不改已有内容）", Value: "full"},
		)
		switch a.chooseOption("该项目已初始化。要做什么？", menu, len(menu)-1) {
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

	// ---- monorepo 探测 ----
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

	var platforms []string
	if len(wantPlatforms) > 0 {
		// 注册序保证旗标组合的落盘顺序稳定（与勾选框一致）。
		for _, id := range specrune.PlatformIDs() {
			if wantPlatforms[id] {
				platforms = append(platforms, id)
			}
		}
	} else if platformFlag != "" {
		platforms = []string{platformFlag} // 取值合法性由 scaffold 校验并报错
	} else {
		// 一个平台都没指定：交互终端弹勾选框；非交互环境（CI、管道、测试）
		// 只建核心。平台已迁到独立 npm 包后，「不选平台」不再是缺失输入，
		// 而是默认形态——脚本产出的仓库本来就不该被悄悄装上一个宿主适配。
		if !isTerminal(a.Stdin) || !isTerminalWriter(a.Stdout) {
			platforms = []string{}
		} else {
			picked, perr := a.pickPlatforms()
			if perr != nil {
				return perr
			}
			// 全不勾也是合法选择：core-only（`.specrune/` + `.agents/skills`）。
			// 不再折叠成 "none"——那会跳过共享技能，与「只建核心」的语义不符。
			platforms = picked
			if platforms == nil {
				platforms = []string{}
			}
		}
	}

	return a.runInit(root, specrune.InitParams{
		Developer:   developer,
		Packages:    packages,
		ProjectType: projectType,
		Platforms:   platforms,
		Force:       forceFlag,
	}, flags.boolFlag("json"))
}

// opencodeInstallGuide 是 `init --opencode` 的唯一输出。
//
// 弃用窗口内保留旗标识别，但绝不回写项目文件：全局插件与项目级同名插件
// 同时存在会重复挂 hook，而迁移只能由项目内的 doctor 完成。
func opencodeInstallGuide() string {
	return `OpenCode 插件已改为独立 npm 包，` + "`specrune init --opencode`" + ` 不再写项目文件。

安装（默认全局，装到 ~/.config/opencode/）:
  npx specrune-opencode install

已装过旧版的项目请清理项目级文件（避免重复加载）:
  specrune doctor --fix
`
}

// piInstallGuide 是 `init --pi` 的唯一输出。
//
// 与 opencodeInstallGuide 同一理由：弃用窗口内保留旗标识别，但绝不回写项目
// 文件——Pi 会同时加载全局与项目级扩展，两处都在就是每轮注入两次。
func piInstallGuide() string {
	return `Pi 扩展已改为独立 npm 包，` + "`specrune init --pi`" + ` 不再写项目文件。

安装（默认全局，装到 ~/.pi/agent/）:
  npx specrune-pi install

已装过旧版的项目请清理项目级文件（避免重复加载）:
  specrune doctor --fix
`
}

// claudeInstallGuide 是 `init --claude` 的唯一输出。
//
// 与 opencodeInstallGuide 同一理由：弃用窗口内保留旗标识别，但绝不回写项目
// 文件——Claude Code 同时加载全局与项目级配置，两处都在会重复挂 hook。
func claudeInstallGuide() string {
	return `Claude Code 适配已改为独立 npm 包，` + "`specrune init --claude`" + ` 不再写项目文件。

安装（默认全局，装到 ~/.claude/）:
  npx specrune-claude install

已装过旧版的项目请清理项目级文件（避免重复加载）:
  specrune doctor --fix
`
}

// dshInstallGuide 是 `init --dsh` 的唯一输出。
//
// 同 opencode / pi 的弃用模式：识别旗标只为给出可行动的安装指引并退出 2，
// 绝不回写 `~/.dsh` 或项目文件。旧安装的 profile 块与中立目录仍由 uninstall
// 清理一个窗口；跨 profile 的情况只能按块标记手工删。
func dshInstallGuide() string {
	return `DSH 集成已改为独立 npm 包，` + "`specrune init --dsh`" + ` 不再写任何文件。

安装（机器级 profile + 中立目录，由安装器负责）:
  npx specrune-dsh install

清理旧版安装（profile 受管块、中立目录、项目内 .dsh 清单）:
  specrune uninstall

若卸载环境与安装时不是同一个 profile，请按 profile patch 里的
"specrune managed" 标记行手工删除该块。
`
}

// codexInstallGuide 是 `init --codex` 的唯一输出。
//
// Codex 只支持项目级：安装器写 `<项目>/.codex/`，不写全局 `~/.codex/config.toml`，
// 也不推断 hooks 的信任状态。识别旗标只为给出可行动的安装指引并退出 2。
func codexInstallGuide() string {
	return `Codex 适配已改为独立 npm 包，` + "`specrune init --codex`" + ` 不再写项目文件。

安装（在项目根执行，只写 .codex/）:
  npx specrune-codex install

安装器只合并 .codex/hooks.json 里本工具的 hook 组，用户配置保留；
不写 ~/.codex/config.toml，首次运行请在 Codex 的 /hooks 中审阅并信任。

已装过旧版的项目请先清理旧项目级文件（避免重复定义子代理）:
  specrune doctor --fix
`
}

// initHelp 打印 init 的完整用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
func (a *App) initHelp() {
	var platformFlags []string
	for _, id := range specrune.PlatformIDs() {
		platformFlags = append(platformFlags, "[--"+id+"]")
	}
	fmt.Fprintf(a.Stdout, `specrune init — 在当前目录建立 .specrune/ 结构

用法:
  specrune init [--developer N] [--type T] [--package NAME=PATH]
                %s
                [--platform %s|none] [--dir <路径>] [--json] [--force]

选项:
  --developer <姓名>       本机开发者身份（写进 .developer 与 workspace 目录）
  --type <类型>           backend / frontend / fullstack；留空按磁盘线索探测
  --package <名=路径>      monorepo 包声明（可重复），决定规范目录的铺法
`, strings.Join(platformFlags, " "), platformChoiceList())
	for _, platform := range specrune.Platforms() {
		suffix := ""
		switch platform.ID() {
		case "opencode":
			suffix = "（已弃用：改用 npx specrune-opencode install）"
		case "pi":
			suffix = "（已弃用：改用 npx specrune-pi install）"
		case "dsh":
			suffix = "：改用 npx specrune-dsh install"
		case "claude":
			suffix = "（已弃用：改用 npx specrune-claude install）"
		case "codex":
			suffix = "（已弃用：改用 npx specrune-codex install，只装项目级）"
		}
		fmt.Fprintf(a.Stdout, "  --%-21s %s%s\n", platform.ID(), platform.Desc(), suffix)
	}
	fmt.Fprintf(a.Stdout, `  --platform <p>          存量单选：%s / none；与平台多选旗标互斥
  --dir <路径>            目标目录（缺省当前目录）
  --json                  结果以 JSON 输出；给出时不弹重初始化菜单（脚本化重
                          初始化用）
  --force                 覆盖已有文件；对已初始化项目重跑时不弹菜单
  -h, --help              显示本帮助

  --opencode / --platform opencode 已弃用：只打印安装指引并退出 2，不再写
  .opencode/。OpenCode 改为全局 npm 包：npx specrune-opencode install。
  --pi / --platform pi 同样已弃用：改由 npx specrune-pi install 装全局扩展。
  --claude / --platform claude 也已弃用：只打印指引并退出 2，不再写
  .claude/。Claude Code 改为全局 npm 包：npx specrune-claude install；旧项目
  清理用 specrune doctor --fix。
  --dsh / --platform dsh 也已弃用：只打印指引并退出 2，不再写 ~/.dsh 或项目
  文件。DSH 改为独立 npm 包：npx specrune-dsh install；旧安装清理用
  specrune uninstall（或按 profile 里的 "specrune managed" 标记手工删除）。
  --codex / --platform codex 也已弃用：只打印指引并退出 2，不再写 .codex/。
  Codex 改为项目级 npm 包：npx specrune-codex install；它只合并
  .codex/hooks.json 的本工具 hook 组，不写全局 ~/.codex/config.toml；旧项目
  清理用 specrune doctor --fix。

目标目录默认当前目录（--dir 可显式指定），不向上寻找祖先的 .specrune/——否则在
未初始化的子目录里执行会把脚手架写进祖先仓库。
平台一个都没给时：交互终端弹勾选框（已迁移的 opencode / pi / dsh / claude /
codex 不再列出）；非交互环境只建核心（.specrune/ 与 .agents/skills），不装任何
宿主适配。
`, strings.Join(specrune.PlatformIDs(), " / "))
}

// runInit 调 InitProject 并打印结果，是 cmdInit 与重初始化菜单动作共用的
// 收尾通道：菜单三个动作最终也走同一条落盘与报告路径，保证输出形状一致。
func (a *App) runInit(root string, params specrune.InitParams, jsonOut bool) error {
	res, err := specrune.InitProject(root, params)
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
// 视觉层次（req:cli-contract#cli-interaction-style）：✓ 行走统一反馈语法，分组标题 bold；文件清单标记是
// 结构性符号，保持素面不落语义色。
func (a *App) printInitResult(res *specrune.InitResult) {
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
