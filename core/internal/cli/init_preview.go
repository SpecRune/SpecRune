package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
	"specrune/internal/ui"
)

// init 的一屏预览（req:scope#cli-init-interaction）。
//
// 推导（deriveInitFacts）与渲染（renderInitFacts）是纯函数：只读盘、不碰
// stdin、不写盘，因此能在单测里逐项断言。终端读入（resolveInitFacts）按本仓库
// 惯例不进单测——交互路径需要真 TTY（见 init_test.go 顶部注释）。

// initFacts 是一屏上全部行的推导结果。字段为零值表示「没推导出来」，
// 渲染层据此显示「需填写」而不是编一个值。
type initFacts struct {
	Developer    string // git config user.name → .developer → env，全空则空
	DeveloperSrc string // 该值的来源标签
	ProjectType  string // NormalizedSpecType 的取值，探测不出是 fullstack
	TypeSource   string // "磁盘线索" / "缺省" / "旗标" / "输入"
	Packages     map[string]string
	PackagesSrc  string
	Tracker      tracker.Config // Mode 已归一（online / local）
	TrackerSrc   string         // "git-remote:origin" / "config.yaml" / "未识别 git remote"
	// TrackerFrozen 记 config.yaml 追踪段里已有非空值的字段名（type / owner / project /
	// token_env / base_url）。这些行不进屏上序号：init 不改已有值，做成可编辑只会让
	// 用户改完看着变了、回车却什么都不发生。空位仍可补（Fill 路径）。
	TrackerFrozen map[string]bool
	Host          string // DetectPlatform()，认不出是 ""
	SkillsReady   bool   // 当前 Host 是否出现在任一清单的 Adapters 里
	Reinit        bool   // 已初始化且任务目录非空 → 屏上标「将重初始化」
	// Rewrites 列出重初始化时真会被改写的项。重初始化只补缺失文件，已有内容不动；
	// 唯一两个例外是这次确实改了的身份与追踪坐标，屏上得把它们点名。
	Rewrites []string
}

// previewLine 是一屏的一行。Key 是单项修改的分派键，空表示只读行。
type previewLine struct {
	Key      string
	Label    string
	Value    string
	Source   string
	Editable bool
}

// deriveInitFacts 推导一屏上的全部值。纯读盘：不碰 stdin、不写盘。
func deriveInitFacts(root string, flags *argSet) initFacts {
	facts := initFacts{}
	facts.Developer, facts.DeveloperSrc = deriveInitDeveloper(root, flags)
	facts.ProjectType, facts.TypeSource = deriveInitProjectType(root, flags)
	facts.Packages, facts.PackagesSrc = deriveInitPackages(root)
	facts.Tracker, facts.TrackerSrc = deriveInitTracker(root)
	facts.TrackerFrozen = frozenTrackerFields(root)
	facts.Host = specrune.DetectPlatform()
	if facts.Host != "" {
		facts.SkillsReady = slices.Contains(specrune.InstalledSkillsAdapters(root), facts.Host)
	}
	return facts
}

// deriveInitDeveloper 推导开发者身份：git config → .developer / 环境变量 → 空。
//
// git config 排在最前是本任务的确认边界（身份默认取 git config），与老路径
// 「env → .developer → 询问」的顺序不同——老路径只在非交互时使用，那半句
// 判据（显式旗标 / 非 TTY）在本屏之前就已把它们分流出去了。
func deriveInitDeveloper(root string, flags *argSet) (string, string) {
	if v := strings.TrimSpace(flags.flag("developer")); v != "" {
		return v, "旗标"
	}
	if v := gitUserName(root); v != "" {
		return v, "git config user.name"
	}
	if v := strings.TrimSpace(os.Getenv(specrune.EnvDeveloper)); v != "" {
		return v, "环境变量 " + specrune.EnvDeveloper
	}
	if v := specrune.Developer(root); v != "" {
		return v, ".developer"
	}
	return "", ""
}

// developerNeedsOverwrite 判断屏上的身份是否需要覆写 `.developer`。
//
// 屏上的值来自 git config，可能与文件里记的不一样（换了机器、改了 git 配置）。
// `.developer` 是机器本地身份（写在 .specrune/.gitignore 里），屏上写谁就得落
// 谁：不覆写的话用户在屏上看见自己的名字，回车后文件里还是上一个名字，工作区
// 目录也跟着对不上。同值时不覆写，保住 initialized_at 不被无意义地刷新。
func developerNeedsOverwrite(root, want string) bool {
	path := filepath.Join(specrune.WorkflowDir(root), specrune.FileDeveloper)
	have := specrune.ReadDeveloperFile(path)
	return have != "" && strings.TrimSpace(have) != strings.TrimSpace(want)
}

// deriveInitProjectType 推导规范类型：旗标 → 磁盘线索 → 缺省 fullstack。
func deriveInitProjectType(root string, flags *argSet) (string, string) {
	if t, ok := specrune.ParseSpecProjectType(flags.flag("type")); ok && t != "" {
		return string(specrune.NormalizedSpecType(t)), "旗标"
	}
	if detected := specrune.DetectSpecProjectType(root); detected != specrune.SpecTypeUnknown {
		return string(specrune.NormalizedSpecType(detected)), "磁盘线索"
	}
	return string(specrune.SpecTypeFullstack), "缺省"
}

// deriveInitPackages 推导 monorepo 包声明：config.yaml 已声明优先，否则探测。
//
// 已声明时以声明为准与 InitProject 的判据一致（它不回写同样的数据，避免格式抖动）。
func deriveInitPackages(root string) (map[string]string, string) {
	if cfg, err := specrune.LoadConfig(root); err == nil && cfg != nil {
		if declared := cfg.Packages(); len(declared) > 0 {
			out := make(map[string]string, len(declared))
			for name, pc := range declared {
				out[name] = pc.Path
			}
			return out, "config.yaml"
		}
	}
	if detected := specrune.DetectMonorepoPackages(root); len(detected) > 0 {
		return detected, "磁盘线索"
	}
	return nil, ""
}

// deriveInitTracker 推导任务追踪：config.yaml 已有段 → remote → 本地缺省。
//
// remote 认不出时按 local 推导，来源写「未识别 git remote」——空着会让用户
// 以为屏上那行配置凭空出现。
func deriveInitTracker(root string) (tracker.Config, string) {
	if cfg, err := specrune.LoadConfig(root); err == nil && cfg != nil {
		if ext, ok := cfg.ExternalTrackerSection(); ok {
			c := ext.Normalize()
			if c.Mode == "" {
				c.Mode = tracker.ModeLocal
			}
			return c, "config.yaml"
		}
	}
	if probed, src, ok := probeTrackerRemote(root); ok {
		return probed, src
	}
	return tracker.Config{Mode: tracker.ModeLocal}, "未识别 git remote"
}

// renderInitFacts 把推导结果渲染成行切片。纯函数：不碰 ui、不碰 stdout，
// 因此单测可以逐字比对。
func renderInitFacts(facts initFacts) []previewLine {
	lines := []previewLine{
		{Key: "developer", Label: "开发者", Value: orPlaceholder(facts.Developer, "需填写"), Source: facts.DeveloperSrc, Editable: true},
		{Key: "type", Label: "规范类型", Value: facts.ProjectType, Source: facts.TypeSource, Editable: true},
	}
	if len(facts.Packages) > 0 {
		names := make([]string, 0, len(facts.Packages))
		for _, p := range sortedDetectedPackages(facts.Packages) {
			names = append(names, fmt.Sprintf("%s(%s)", p.name, p.path))
		}
		lines = append(lines, previewLine{
			Label: "工作区包", Value: strings.Join(names, " "), Source: facts.PackagesSrc,
		})
	}
	if facts.Tracker.IsOnline() {
		// 坐标缺一项就写「需填写」而不是拼出 `github:/`：同一屏里「任务追踪」行与
		// 下面三行说的是同一件事，空值拼进去等于自己跟自己矛盾。
		coord := "需填写（平台 / owner / project）"
		if facts.Tracker.Type != "" && facts.Tracker.Owner != "" && facts.Tracker.Project != "" {
			coord = fmt.Sprintf("%s:%s/%s", facts.Tracker.Type, facts.Tracker.Owner, facts.Tracker.Project)
		}
		lines = append(lines,
			previewLine{Key: "tracker-mode", Label: "任务追踪", Value: "online —— " + coord, Source: facts.TrackerSrc, Editable: true},
			previewLine{
				Key: "tracker-platform", Label: "追踪平台", Value: facts.Tracker.Type,
				Source: trackerFieldSource(facts, "type"), Editable: !facts.TrackerFrozen["type"],
			},
			previewLine{
				Key: "tracker-owner", Label: "owner", Value: facts.Tracker.Owner,
				Source: trackerFieldSource(facts, "owner"), Editable: !facts.TrackerFrozen["owner"],
			},
			previewLine{
				Key: "tracker-project", Label: "project", Value: facts.Tracker.Project,
				Source: trackerFieldSource(facts, "project"), Editable: !facts.TrackerFrozen["project"],
			},
		)
	} else {
		lines = append(lines, previewLine{
			Key: "tracker-mode", Label: "任务追踪", Value: "本地文件（local）—— md 是正文权威",
			Source: facts.TrackerSrc, Editable: true,
		})
	}
	hostLine := previewLine{Label: "宿主 / 技能"}
	switch {
	case facts.Host == "":
		hostLine.Value = "未识别宿主，技能可稍后单独安装"
		hostLine.Source = "specrune skills install --adapter <宿主> / npx specrune-<host> install"
	case facts.SkillsReady:
		hostLine.Value = facts.Host + " —— 技能已安装"
	default:
		hostLine.Value = facts.Host + " —— 技能未安装"
		hostLine.Source = "specrune skills install --adapter " + facts.Host
	}
	lines = append(lines, hostLine)
	if facts.Reinit {
		value := "将重初始化（补齐缺失文件，已有内容不动）"
		if len(facts.Rewrites) > 0 {
			value = "将重初始化（补齐缺失文件；改写 " + strings.Join(facts.Rewrites, "、") + "）"
		}
		lines = append(lines, previewLine{Label: "模式", Value: value})
	}
	return lines
}

// frozenTrackerFields 返回 config.yaml 追踪段里已有非空值的字段名。
func frozenTrackerFields(root string) map[string]bool {
	out := map[string]bool{}
	cfg, err := specrune.LoadConfig(root)
	if err != nil || cfg == nil {
		return out
	}
	ext, ok := cfg.ExternalTrackerSection()
	if !ok {
		return out
	}
	for _, f := range []struct{ name, value string }{
		{"type", ext.Type},
		{"owner", ext.Owner},
		{"project", ext.Project},
		{"token_env", ext.TokenEnv},
		{"base_url", ext.BaseURL},
	} {
		if strings.TrimSpace(f.value) != "" {
			out[f.name] = true
		}
	}
	return out
}

// trackerFieldSource 给冻结字段补一句「改它请手改文件」：屏上不能改是契约，
// 不写清楚就像一个 bug。
func trackerFieldSource(facts initFacts, field string) string {
	if facts.TrackerFrozen[field] {
		return facts.TrackerSrc + "，init 不改已有值"
	}
	return facts.TrackerSrc
}

// deriveInitRewrites 列出重初始化时真会被改写的项。
//
// 重初始化只补缺失文件、不改已有内容，所以「改写」只有两个来源：屏上的身份与
// `.developer` 里记的不同，以及追踪值能把段里的空位 / mode 真地推进一步。
// 笼统一句「已有内容不动」会误导：用户改了第 3 项的 owner，那就是要改。
func deriveInitRewrites(root string, facts initFacts) []string {
	var out []string
	if developerNeedsOverwrite(root, facts.Developer) {
		out = append(out, "`.developer` 的身份（改为 "+facts.Developer+"）")
	}
	var current tracker.Config
	hasSection := false
	if cfg, err := specrune.LoadConfig(root); err == nil && cfg != nil {
		if ext, ok := cfg.ExternalTrackerSection(); ok {
			current, hasSection = *ext, true
		}
	}
	switch {
	case !hasSection && facts.Tracker.IsOnline():
		out = append(out, "`.specrune/config.yaml`（新增 external_tracker 段）")
	case hasSection && !facts.Tracker.IsOnline():
		// online → local 也是一次真改写（SetTrackerMode 改 mode 行），不能报「不动」。
		if cur := strings.ToLower(strings.TrimSpace(current.Mode)); cur != "" && cur != tracker.ModeLocal {
			out = append(out, "`.specrune/config.yaml` 的 external_tracker（mode 改 local）")
		}
	case hasSection && facts.Tracker.IsOnline():
		var what []string
		cur := current.Normalize()
		if strings.ToLower(strings.TrimSpace(cur.Mode)) != facts.Tracker.Mode {
			what = append(what, "mode")
		}
		for _, f := range []struct{ name, cur, want string }{
			{"type", cur.Type, facts.Tracker.Type},
			{"owner", cur.Owner, facts.Tracker.Owner},
			{"project", cur.Project, facts.Tracker.Project},
			{"token_env", cur.TokenEnv, facts.Tracker.TokenEnv},
			{"base_url", cur.BaseURL, facts.Tracker.BaseURL},
		} {
			if strings.TrimSpace(f.cur) == "" && strings.TrimSpace(f.want) != "" {
				what = append(what, f.name)
			}
		}
		if len(what) > 0 {
			out = append(out, "`.specrune/config.yaml` 的 external_tracker（"+strings.Join(what, " / ")+"）")
		}
	}
	return out
}

func orPlaceholder(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// editableLines 取出可修改的行，顺序即屏上的序号。
func editableLines(lines []previewLine) []previewLine {
	out := make([]previewLine, 0, len(lines))
	for _, ln := range lines {
		if ln.Editable {
			out = append(out, ln)
		}
	}
	return out
}

// printInitFacts 打印一屏。样式只走 ui 的 Muted / Bold，不手写 ANSI。
func (a *App) printInitFacts(lines []previewLine) {
	u := a.ui()
	u.Println()
	u.Println(u.Bold("将按以下推导值初始化"))
	n := 0
	for _, ln := range lines {
		head := "   "
		if ln.Editable {
			n++
			head = fmt.Sprintf("%2d) ", n)
		}
		row := head + u.Muted(ln.Label+":") + " " + u.Bold(ln.Value)
		if ln.Source != "" {
			row += " " + u.Muted("（"+ln.Source+"）")
		}
		u.Println(row)
	}
}

// resolveInitFacts 是一屏的读入循环：回车接受、q 取消、输序号改单项后重绘。
//
// 终端读入不进单测（仓库惯例）：纯逻辑都在 deriveInitFacts / renderInitFacts 里。
func (a *App) resolveInitFacts(root string, flags *argSet) (initFacts, error) {
	facts := deriveInitFacts(root, flags)
	facts.Reinit = a.initializedWithTasks(root)
	reader := a.lineReader()
	u := a.ui()
	for {
		if facts.Reinit {
			// 每次重绘都重算：用户刚改完第 1 项，改写清单就该跟着变。
			facts.Rewrites = deriveInitRewrites(root, facts)
		}
		lines := renderInitFacts(facts)
		a.printInitFacts(lines)
		fmt.Fprintf(a.Stdout, "%s: ", u.Muted("回车接受 / 输序号改单项 / q 取消"))
		raw, err := reader.ReadString('\n')
		if err != nil && strings.TrimSpace(raw) == "" {
			return facts, ui.ErrCanceled
		}
		choice := strings.TrimSpace(raw)
		if strings.EqualFold(choice, "q") {
			return facts, ui.ErrCanceled
		}
		if choice == "" {
			if strings.TrimSpace(facts.Developer) == "" {
				// 建议名按 root 取：带 `--dir` 时 `a.Cwd` 是执行目录，那里的 git 配置不是
				// 目标项目的身份。
				name, nerr := a.askDeveloperNameSuggested(gitUserName(root))
				if nerr != nil {
					return facts, nerr
				}
				facts.Developer, facts.DeveloperSrc = name, "输入"
				continue
			}
			return facts, nil
		}
		editable := editableLines(lines)
		n, cerr := strconv.Atoi(choice)
		if cerr != nil || n < 1 || n > len(editable) {
			fmt.Fprintln(a.Stdout, u.Muted("输序号改单项，回车接受，q 取消"))
			continue
		}
		if err := a.editInitFact(&facts, editable[n-1].Key); err != nil {
			// 子提示里 Ctrl-D / 管道断流：屏还没落盘任何东西，取消是唯一诚实的
			// 解释。退出码 0 + 零写入，与屏提示符上的 `q` 同义（否则取消会被
			// 报成错误，用户以为 init 失败了）。
			if errors.Is(err, errNoInput) {
				return facts, ui.ErrCanceled
			}
			return facts, err
		}
	}
}

// editInitFact 按行键改一项，改完由调用方重绘。
//
// 原语沿用老路径：平台 / 类型 / 模式走 chooseOption，名字 / owner / project 走
// askValue。取消（非交互或 Ctrl-C）时原样返回，不把空值写进 facts。
func (a *App) editInitFact(facts *initFacts, key string) error {
	switch key {
	case "developer":
		v, err := a.askValue("开发者姓名（写入 .developer 与 workspace 目录）", facts.Developer, true)
		if err != nil {
			return err
		}
		facts.Developer, facts.DeveloperSrc = v, "输入"
	case "type":
		choice := a.chooseOption("规范类型？", []ui.Option{
			{Label: "backend —— 服务端 / CLI", Value: string(specrune.SpecTypeBackend)},
			{Label: "frontend —— 浏览器 / 移动端", Value: string(specrune.SpecTypeFrontend)},
			{Label: "fullstack —— 两者都有（缺省）", Value: string(specrune.SpecTypeFullstack)},
		}, specTypeIndex(facts.ProjectType))
		if choice == "" {
			return nil
		}
		facts.ProjectType, facts.TypeSource = choice, "输入"
	case "tracker-mode":
		prev, prevSrc := facts.Tracker, facts.TrackerSrc
		choice := a.chooseOption("任务追踪用本地文件还是在线平台？", []ui.Option{
			{Label: "本地文件（缺省）—— 任务正文就是任务目录下的 md", Value: tracker.ModeLocal},
			{Label: "在线平台 —— issue 是正文权威，本地只留身份文件", Value: tracker.ModeOnline},
		}, boolIndex(facts.Tracker.IsOnline()))
		switch choice {
		case tracker.ModeLocal:
			// 只改 Mode：段里/remote 推导出的坐标留在 facts 里，用户反悔切回 online 时
			// 不用再把三个字段重问一遍。
			facts.Tracker.Mode = tracker.ModeLocal
			facts.TrackerSrc = "输入"
		case tracker.ModeOnline:
			facts.Tracker.Mode = tracker.ModeOnline
			facts.TrackerSrc = "输入"
			if err := a.completeTrackerCoords(facts); err != nil {
				return err
			}
			// 坐标没问齐（在平台菜单里按了取消）就把模式回滚：留着 online 会让屏上
			// 出现 `online —— :/` 这种空坐标，回车才报 Validate 错，等于把错误推到
			// 最后一步。
			if err := facts.Tracker.Validate(); err != nil {
				facts.Tracker, facts.TrackerSrc = prev, prevSrc
			}
		}
	case "tracker-platform":
		choice := a.chooseOption("用哪个平台？", []ui.Option{
			{Label: "GitHub", Value: "github"},
			{Label: "GitLab", Value: "gitlab"},
			{Label: "Azure DevOps", Value: "azure-devops"},
		}, trackerTypeIndex(facts.Tracker.Type))
		if choice == "" {
			return nil
		}
		facts.Tracker.Type = choice
		facts.Tracker.TokenEnv = tracker.DefaultTokenEnv(choice)
		facts.TrackerSrc = "输入"
	case "tracker-owner":
		v, err := a.askValue("owner / group / organization", facts.Tracker.Owner, true)
		if err != nil {
			return err
		}
		facts.Tracker.Owner, facts.TrackerSrc = v, "输入"
	case "tracker-project":
		v, err := a.askValue("repo / project", facts.Tracker.Project, true)
		if err != nil {
			return err
		}
		facts.Tracker.Project, facts.TrackerSrc = v, "输入"
	}
	return nil
}

// completeTrackerCoords 在切到 online 后补齐必填坐标：缺哪项问哪项。
//
// 与老路径的落盘校验同源：三项缺一过不了 Config.Validate，所以这里必须问齐，
// 而不是把半截配置交给 init。
func (a *App) completeTrackerCoords(facts *initFacts) error {
	if facts.Tracker.Type == "" {
		choice := a.chooseOption("用哪个平台？", []ui.Option{
			{Label: "GitHub", Value: "github"},
			{Label: "GitLab", Value: "gitlab"},
			{Label: "Azure DevOps", Value: "azure-devops"},
		}, 0)
		if choice == "" {
			return nil
		}
		facts.Tracker.Type = choice
		facts.Tracker.TokenEnv = tracker.DefaultTokenEnv(choice)
	}
	if facts.Tracker.Owner == "" {
		// 回车不放值 = 放弃这次切 online：调用方用 Validate 失败把模式回滚，屏上回到改前。
		v, err := a.askValue("owner / group / organization（回车放弃切 online）", "", false)
		if err != nil {
			return err
		}
		facts.Tracker.Owner = v
	}
	if facts.Tracker.Project == "" {
		v, err := a.askValue("repo / project（回车放弃切 online）", "", false)
		if err != nil {
			return err
		}
		facts.Tracker.Project = v
	}
	if facts.Tracker.TokenEnv == "" {
		facts.Tracker.TokenEnv = tracker.DefaultTokenEnv(facts.Tracker.Type)
	}
	return nil
}

// specTypeIndex 把规范类型映射到选项表下标（选错只影响默认高亮）。
func specTypeIndex(current string) int {
	switch specrune.SpecProjectType(current) {
	case specrune.SpecTypeBackend:
		return 0
	case specrune.SpecTypeFrontend:
		return 1
	}
	return 2
}

// trackerTypeIndex 把平台映射到选项表下标。
func trackerTypeIndex(current string) int {
	switch strings.ToLower(strings.TrimSpace(current)) {
	case "gitlab":
		return 1
	case "azure-devops", "azure":
		return 2
	}
	return 0
}

func boolIndex(v bool) int {
	if v {
		return 1
	}
	return 0
}

// hostHasSkills 判断当前宿主是否已装技能（只读两个清单，不探测网络）。
func hostHasSkills(root string) bool {
	host := specrune.DetectPlatform()
	if host == "" {
		return false
	}
	return slices.Contains(specrune.InstalledSkillsAdapters(root), host)
}

// initNextHint 选那一条下一步（req:scope#cli-init-interaction 需求 13）。
//
// 顺序即优先级：缺技能时先装技能——没技能的话任务开了也没人接管；
// 技能就绪就推第一件真活（初始任务）；连初始任务都没有则回到搭流程。
// 模板命令带 `--list`：先看有哪些模板再选，不让用户猜 id，也不替人挑。
func initNextHint(host string, skillsReady bool, initTask string) string {
	if host != "" && !skillsReady {
		return "specrune skills install --adapter " + host
	}
	if initTask != "" {
		return "specrune task start " + initTask
	}
	if host != "" {
		// 技能就绪，但引导任务已经被处理过了（重初始化场景）：回到流程本身。
		// 只给「列模板」，不替人选：init 默认铺的就是 native（
		// core/internal/specrune/workflowtemplates.go 的 NativeWorkflowID），
		// 建议切到别的模板是需要理由的建议，不是缺省动作。
		return "specrune workflow --list"
	}
	// 认不出宿主就不提技能：编一个宿主编出来的命令是假话。给第一件真活。
	return `specrune task create "<标题>"`
}
