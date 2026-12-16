package cli

import (
	"fmt"
	"net/url"
	"strings"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
	"specrune/internal/ui"
)

// init 的追踪模式选择（req:external-tracker#tracker-modes）。
//
// 三种形态，输出必须可区分：
//   - 缺省 local：什么都不写（config.yaml 里没有 external_tracker 段），
//     老仓库重跑 init 的输出逐字节不变；
//   - online：写 external_tracker 段（mode: online + 平台字段）；
//   - 段已存在：不覆盖，只提示（SetExternalTracker 的纪律）。

// trackerInitFlagNames 是 init 追踪落盘的全部旗标主名（下划线别名按同一份清单派生）。
//
// 抽成一张表而不是散在判定里：菜单放行（misc.go）、online 意图推断、
// 段一致性校验三处都按同一份清单说话，漏一个名字就会让「给了旗标却被静默
// 忽略」在某一条入口上复现。
func trackerInitFlagNames() []string {
	return []string{
		"tracker",
		"tracker-type",
		"tracker-owner",
		"tracker-project",
		"tracker-token-env",
		"tracker-base-url",
		"tracker-work-item-type",
	}
}

// hasTrackerInitFlags 判断命令行里是否出现过任一追踪旗标（含 `--x=` 空值与裸布尔形态）。
//
// 判据是「出现过」而不是「取值非空」：`init --tracker=` 写错了也得算显式意图，
// 否则菜单会先抢在用法校验之前弹出来。
func hasTrackerInitFlags(flags *argSet) bool {
	for _, name := range trackerInitFlagNames() {
		for _, n := range []string{name, strings.ReplaceAll(name, "-", "_")} {
			if _, ok := flags.raw(n); ok || flags.bools[n] {
				return true
			}
		}
	}
	return false
}

func trackerFlagGiven(flags *argSet) bool {
	if _, ok := flags.raw("tracker"); ok {
		return true
	}
	return flags.bools["tracker"]
}

// trackerPlatformFlagGiven 判断平台字段旗标是否出现过，不看 `--tracker` 本体。
// 与 hasTrackerPlatformFlags 的区别：「是否给了平台字段」与「是否该据此推断 online」
// 是两件事，矛盾组合（`--tracker local` + 平台字段）要在推断之外单独拦住。
func trackerPlatformFlagGiven(flags *argSet) bool {
	for _, name := range trackerInitFlagNames() {
		if name == "tracker" {
			continue
		}
		for _, n := range []string{name, strings.ReplaceAll(name, "-", "_")} {
			if _, ok := flags.raw(n); ok || flags.bools[n] {
				return true
			}
		}
	}
	return false
}

// hasTrackerPlatformFlags 判断是否给了平台字段旗标（`--tracker` 本体不算）。
//
// `--tracker` 出现过一次就返回 false，哪怕取值是空串：`--tracker=` / 裸
// `--tracker` 是「写了但写错」，必须由 --tracker 的取值校验报错，不能被推断成
// online 意图吞掉。
func hasTrackerPlatformFlags(flags *argSet) bool {
	return !trackerFlagGiven(flags) && trackerPlatformFlagGiven(flags)
}

// trackerModeHelp 打印 init 的外部追踪选项。
//
// 为什么单独一个函数：help_flags_test.go 按**文件**对账旗标，这些旗标在
// 本文件解析，就必须在本文件的帮助文本里出现；initHelp 在 misc.go 里只调它。
func (a *App) trackerModeHelp() {
	fmt.Fprint(a.Stdout, `外部任务追踪（setup 时选择）:
  --tracker <模式>         local / online；online 时 issue 是任务正文权威
  --tracker-type <类型>    github / gitlab / azure-devops（online 必填）
  --tracker-owner <owner>  GitHub owner / GitLab group / Azure organization
  --tracker-project <名>   GitHub repo / GitLab project / Azure project
  --tracker-token-env <V>  读 token 的 env 变量名（缺省按平台）
  --tracker-base-url <URL> 自托管实例的 API base（缺省按平台）
                           自托管 Azure DevOps 写到 collection 之前，如 https://tfs.corp/tfs
  --tracker-work-item-type <T> Azure DevOps 建单工单类型（缺省 Task，如 'User Story'）
  --json                   给出时不弹交互询问，按旗标落盘

不给 --tracker 但给了平台字段（--tracker-type / -owner / -project）时视为
online，不弹问。两个都不给且处于交互环境时会问「本地文件还是在线平台」；
external_tracker 段已存在则不覆盖。
`)
}

// trackerInitPlan 是 init 的追踪落盘计划：要么追加新段，要么只改已有段的 mode
// （并在段内字段有空位时补齐）。
type trackerInitPlan struct {
	Config *tracker.Config // 非 nil：追加新段，或已有段要回填空字段
	Switch string          // 非空：已有段，只改 mode 行
	// Fill 标记「段已存在，只补空位」：此时不能调 SetExternalTracker（它拒绝覆盖
	// 已存在的段），只能走 FillExternalTrackerFields。
	Fill bool
	// Source 是探测来源，形如 `git-remote:origin`；`flags` 表示坐标全是用户给的旗标，
	// 空表示没动到任何来自旗标/探测的字段。输出靠它告知用户坐标出处。
	Source string
}

const trackerSourceFlags = "flags"

// trackerSourceDefault 是「既不是旗标也不是探测，而是按平台缺省补齐」的取值（目前只
// 可能是 token_env）。三种取值共同回答「这行配置凭什么长这样」。
const trackerSourceDefault = "default"

// resolveTrackerInitFrom 是 resolveTrackerInit 的可注入入口。
//
// previewed 非 nil 表示一屏预览屏已经把追踪值算好并让用户确认过：直接按它构造
// plan，不再问人、也不再探测 git remote——两个入口（屏 / 老路径）只能有一个说话。
// 值仍走 Config.Normalize() + Validate() 与既有落盘函数，不新增写入路径。
func (a *App) resolveTrackerInitFrom(root string, flags *argSet, previewed *tracker.Config,
	source string) (*trackerInitPlan, error) {
	if previewed == nil {
		return a.resolveTrackerInit(root, flags)
	}
	cfg := previewed.Normalize()
	if cfg.Mode == "" {
		cfg.Mode = tracker.ModeLocal
	}

	var current tracker.Config
	hasSection := false
	if c, err := specrune.LoadConfig(root); err == nil && c != nil {
		if ext, ok := c.ExternalTrackerSection(); ok {
			current, hasSection = *ext, true
		}
	}

	if !hasSection {
		if cfg.Mode == tracker.ModeLocal {
			// 本地模式不写 external_tracker 段（同 resolveTrackerInit 的判据）。
			return nil, nil
		}
		if err := cfg.Validate(); err != nil {
			return nil, err
		}
		return &trackerInitPlan{Config: &cfg, Source: source}, nil
	}

	// 段已存在时不能走「追加新段」那条路：SetExternalTracker 会拒绝覆盖，幂等的
	// 重初始化直接变成报错。判据与 resolveTrackerInit 的 hasSection 分支同源：
	// 只改 mode 行，缺字段才补空位，没有可写的就返回 nil。
	plan := &trackerInitPlan{Source: source}
	cur := strings.ToLower(strings.TrimSpace(current.Mode))
	if cur == "" {
		cur = tracker.ModeLocal
	}
	if cur != cfg.Mode {
		plan.Switch = cfg.Mode
	}
	// 切到 local 时不补平台字段：那三件套在本地模式下无处可落。
	if cfg.Mode == tracker.ModeOnline {
		if filled, src := trackerGapFill(root, current, cfg); filled != nil {
			plan.Config, plan.Fill = filled, true
			if plan.Source == "" {
				plan.Source = src
			}
		}
	}
	if plan.Switch == "" && plan.Config == nil {
		return nil, nil
	}
	return plan, nil
}

// resolveTrackerInit 解析 init 的追踪模式参数，必要时交互询问。
// 返回 nil 表示不动配置。
func (a *App) resolveTrackerInit(root string, flags *argSet) (*trackerInitPlan, error) {
	mode := strings.ToLower(strings.TrimSpace(flags.flag("tracker")))
	// `--tracker=` 与裸 `--tracker`（后面跟不了取值）都会被折叠成 ""，看起来像
	// 「没给」。显式写了一个空取值，是用法错，不是缺省——否则用户以为配了模式，
	// 实际什么都没发生。
	if trackerFlagGiven(flags) && mode == "" {
		return nil, usagef("--tracker 需要一个值（local / online）")
	}
	switch mode {
	case "", tracker.ModeLocal, tracker.ModeOnline:
	default:
		return nil, usagef("--tracker 取值无效 %q（可选 local / online）", flags.flag("tracker"))
	}

	// 平台字段写成空值（`--tracker-owner=`）同样是用例错：取值比较会把空值当
	// 「没给」跳过，于是退出 0、段里什么都没变。与 `--tracker=` 同一判据。
	for _, name := range trackerInitFlagNames() {
		if name == "tracker" {
			continue
		}
		for _, n := range []string{name, strings.ReplaceAll(name, "-", "_")} {
			if flags.bools[n] {
				return nil, usagef("--%s 需要一个值", n)
			}
			if raw, ok := flags.raw(n); ok && strings.TrimSpace(raw) == "" {
				return nil, usagef("--%s 需要一个值", n)
			}
		}
	}

	var current tracker.Config
	hasSection := false
	if cfg, err := specrune.LoadConfig(root); err == nil && cfg != nil {
		if ext, ok := cfg.ExternalTrackerSection(); ok {
			current, hasSection = *ext, true
		}
	}

	// 显式给出的平台旗标：段已存在时优先于探测值——用户手里的是目标仓库的坐标。
	// TokenEnv 也算进来：段里 token_env 空着时 `--tracker-token-env` 必须能落盘，
	// 否则补上的永远是平台缺省名，而用户明确指定的变量名被静默丢弃。
	given := tracker.Config{
		Type:         strings.TrimSpace(flags.flag("tracker-type")),
		Owner:        strings.TrimSpace(flags.flag("tracker-owner")),
		Project:      strings.TrimSpace(flags.flag("tracker-project")),
		TokenEnv:     strings.TrimSpace(flags.flag("tracker-token-env", "tracker-token_env")),
		BaseURL:      strings.TrimSpace(flags.flag("tracker-base-url", "tracker-base_url")),
		WorkItemType: strings.TrimSpace(flags.flag("tracker-work-item-type", "tracker_work_item_type")),
	}

	// 无段 + 只给了平台字段（`init --tracker-type github …`）同样是 online 意图。
	// 不认它的话，菜单放行之后这批旗标会被静默忽略——用户以为配了，config 里什么都没有。
	// 有段时不做这个推断：段已有平台，改 mode 只认 --tracker 本体。
	if mode == "" && !hasSection && hasTrackerPlatformFlags(flags) {
		mode = tracker.ModeOnline
	}

	// `--tracker local` 配上平台字段是自相矛盾：本地模式不写 external_tracker 段，
	// 平台三件套就无处可落，静默丢弃会让调用方拿着退出码 0 以为自己配了平台。
	if mode == tracker.ModeLocal && !hasSection && trackerPlatformFlagGiven(flags) {
		return nil, usagef("本地模式不写 external_tracker 段，不能同时给 --tracker-type / -owner / -project")
	}

	// 段已存在时，平台字段一律做一致性校验——即使没给 `--tracker`（那种情况下不改 mode）。
	// 校验必须排在下面「mode 为空就返回」之前：`init --tracker-owner WRONG` 走不到校验
	// 时退出码 0、段内什么都没变，正是本任务要消灭的静默忽略。
	if hasSection {
		if err := trackerFlagsMatchSection(flags, current); err != nil {
			return nil, err
		}
	}

	if mode == "" {
		if hasSection {
			// 未给 mode 就不推断（可能有意保持 local），但缺字段时补空位：
			// 否则 `init --tracker-owner o` 拿到退出码 0 却什么都没变。
			if cfg, src := trackerGapFill(root, current, given); cfg != nil {
				return &trackerInitPlan{Config: cfg, Fill: true, Source: src}, nil
			}
			return nil, nil
		}
		if !a.stdinInteractive() || flags.boolFlag("json") {
			return nil, nil
		}
		menu := []ui.Option{
			{Label: "本地文件（缺省）—— 任务正文就是任务目录下的 md", Value: "local"},
			{Label: "在线平台 —— issue 是正文权威，本地只留身份文件", Value: "online"},
		}
		if a.chooseOption("任务追踪用本地文件还是在线平台？", menu, 0) != "online" {
			return nil, nil
		}
		mode = tracker.ModeOnline
	}

	// 段已存在：只改 mode 行并补空位。这是「老仓库切 online」与「回滚 local」的唯一
	// 入口——靠 SetExternalTracker 的追加语义做不到（它拒绝覆盖已存在的段）。
	if hasSection {
		cur := strings.ToLower(strings.TrimSpace(current.Mode))
		if cur == "" {
			cur = tracker.ModeLocal
		}
		plan := &trackerInitPlan{}
		if cur != mode {
			plan.Switch = mode
		}
		// 补空位：只写 mode 的段（手写、迁移来的）会得到一条过不了 Validate 的配置，
		// local 段里的空 owner 也不会自己长出来。只回填空位，已有值逐字不动。
		if cfg, src := trackerGapFill(root, current, given); cfg != nil {
			plan.Config, plan.Fill, plan.Source = cfg, true, src
		}
		if plan.Switch == "" && plan.Config == nil {
			return nil, nil
		}
		return plan, nil
	}

	if mode == tracker.ModeLocal {
		return nil, nil
	}

	// 显式 --json 视为非交互：缺字段就报用法错，不弹问（弹问会吞掉脚本的 stdin）。
	interactive := a.stdinInteractive() && !flags.boolFlag("json")

	cfg := tracker.Config{
		Mode:         tracker.ModeOnline,
		Type:         strings.ToLower(strings.TrimSpace(flags.flag("tracker-type"))),
		Owner:        strings.TrimSpace(flags.flag("tracker-owner")),
		Project:      strings.TrimSpace(flags.flag("tracker-project")),
		TokenEnv:     strings.TrimSpace(flags.flag("tracker-token-env", "tracker-token_env")),
		BaseURL:      strings.TrimSpace(flags.flag("tracker-base-url", "tracker-base_url")),
		WorkItemType: strings.TrimSpace(flags.flag("tracker-work-item-type", "tracker_work_item_type")),
	}
	flagGaveAny := flagGavePosition(cfg)
	// 坐标三项全由旗标给出：来源就是旗标，不论探测有没有跑。放探测块外是因为
	// 三项齐全时探测块整体被跳过，写在块内会让 `source` 永远为空（与规格的三种
	// 取值不符，`--json` 会输出一个空来源）。
	source := ""
	if flagGaveAny && cfg.Type != "" && cfg.Owner != "" && cfg.Project != "" {
		source = trackerSourceFlags
	}

	// 新建段时先看一眼 git remote：平台/owner/repo 是仓库自带的坐标，例行
	// `init --tracker online` 不该逼用户再背一遍。旗标齐全时连 git 都不跑。
	// 交互与非交互同一套探测：探测解决的是「坐标已在仓库里」，不是「没人能回答」；
	// 区别只在探测落空之后——交互回到三问，非交互仍报用法错。
	// 上面那段字面量已在，这里再按「旗标存在与否」覆一遍看似重复，但两者判据不同：
	// 字面量不管旗标写没写、哪怕空串也把 cfg 覆盖成空；这里只认真正给了值的旗标，
	// 且不许探测把旗标值盖掉（旗标优先是本任务的硬约束）。
	if cfg.Type == "" || cfg.Owner == "" || cfg.Project == "" {
		probed, src, ok := probeTrackerRemote(root)
		if ok {
			if cfg.Type == "" {
				cfg.Type = probed.Type
				source = src
			}
			// 显式平台与 remote 不符时不混填：owner/repo 属于另一个平台，拼在一起
			// 过不了 Validate，用户还得自己发现哪项错了。
			if strings.EqualFold(cfg.Type, probed.Type) {
				if cfg.Owner == "" {
					cfg.Owner = probed.Owner
				}
				if cfg.Project == "" {
					cfg.Project = probed.Project
				}
				if cfg.BaseURL == "" {
					cfg.BaseURL = probed.BaseURL
				}
				if source == "" {
					source = src
				}
			}
		}
		// 没探到任何一项，但确实给了旗标：坐标仍不是「探测来的」，不能打 remote 提示。
		// 只给了部分坐标时也走到这里：探测落空但旗标已写进 cfg，来源只能报旗标。
		if source == "" && flagGaveAny && (cfg.Type != "" || cfg.Owner != "" || cfg.Project != "") {
			source = trackerSourceFlags
		}
		// 探测落空且还要问人：先说一句，不然用户不知道那几问为什么不按 remote 预填。
		// 不是错误，退出码不变。
		if !ok && interactive && (cfg.Type == "" || cfg.Owner == "" || cfg.Project == "") {
			a.ui().Println(a.ui().Muted("未从 git remote 自动探测到平台，下面几项需要手填："))
		}
	}

	if cfg.Type == "" {
		if !interactive {
			return nil, usagef("--tracker online 需要 --tracker-type / --tracker-owner / --tracker-project（都要填）")
		}
		choice := a.chooseOption("用哪个平台？", []ui.Option{
			{Label: "GitHub", Value: "github"},
			{Label: "GitLab", Value: "gitlab"},
			{Label: "Azure DevOps", Value: "azure-devops"},
		}, 0)
		switch choice {
		case "github", "gitlab", "azure-devops":
			cfg.Type = choice
		default:
			return nil, fmt.Errorf("没有选择平台，未写入追踪配置（重跑 init 或稍后运行 specrune task tracker init）")
		}
	}
	if cfg.Owner == "" {
		if !interactive {
			return nil, usagef("--tracker online 需要 --tracker-owner")
		}
		v, err := a.askValue("owner / group / organization", "", true)
		if err != nil {
			return nil, err
		}
		cfg.Owner = v
	}
	if cfg.Project == "" {
		if !interactive {
			return nil, usagef("--tracker online 需要 --tracker-project")
		}
		v, err := a.askValue("repo / project", "", true)
		if err != nil {
			return nil, err
		}
		cfg.Project = v
	}
	if cfg.TokenEnv == "" {
		cfg.TokenEnv = tracker.DefaultTokenEnv(cfg.Type)
	}

	// 自托管 ADO 的 base_url 必须问一句：选完平台不等于站点信息就在手里，而漏了它
	// 客户端会拿 dev.azure.com 去查一个内网项目。已给 --tracker-base-url 时
	// cfg.BaseURL 非空，这条不会触发。
	if shouldAskTrackerBaseURL(cfg, interactive) {
		v, err := a.askTrackerBaseURL()
		if err != nil {
			return nil, err
		}
		cfg.BaseURL = v
	}

	cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &trackerInitPlan{Config: &cfg, Source: source}, nil
}

// shouldAskTrackerBaseURL 报告是否该追问自托管实例的 API base。
//
// 只对 Azure DevOps 生效：其它平台没有自托管分支；云上（空 base_url）不需要问，
// 回车就是云。
func shouldAskTrackerBaseURL(cfg tracker.Config, interactive bool) bool {
	return interactive && strings.EqualFold(cfg.Type, "azure-devops") && strings.TrimSpace(cfg.BaseURL) == ""
}

// askTrackerBaseURL 问一句自托管实例的 API base；空输入 = 云。
//
// 示例写进提示：填到 collection 一层是常见错误（会拼出 /{c}/{c}/…），
// tracker.New 那边会拒，但提前给对形态更省一轮。
func (a *App) askTrackerBaseURL() (string, error) {
	v, err := a.askValue("自托管实例的 API base（云上留空直接回车；例 https://tfs.corp/tfs、https://ado.corp）", "", false)
	if err != nil {
		return "", err
	}
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	u, parseErr := url.Parse(v)
	if parseErr != nil || u.Scheme == "" || u.Host == "" {
		return "", usagef("base_url 需要一个带 scheme 与主机的 URL（收到 %q）", v)
	}
	return v, nil
}

// trackerGapFill 算出「段里缺的那些字段应该填什么」。
//
// 返回 nil 表示没有真正能填上的空位（字段齐全，或者缺的字段补不出来）——
// 不能把「没有任何变化」包装成一次成功，否则 `init` 在干净的 local 段上会报
// 「补了空位」而其实一个字节没动。
// 只算空位，已填的值原样带回——FillExternalTrackerFields 拿它当期望值逐键比对，
// 有值的键不动。探测补 type/owner/project/base_url；token_env 由平台默认变量名
// 补齐——让用户为「平台已经写在 remote 里」再背一遍变量名没有收益。
//
// given 是本轮显式给出的旗标：空位先由它填（旗标优先），用完再去探测。不这么做
// 的话 `init --tracker online --tracker-owner MINE` 在段内 owner 空着时会被 remote
// 里的 owner 盖掉——用户明确要求的值输给了猜测值。
func trackerGapFill(root string, current, given tracker.Config) (*tracker.Config, string) {
	fill := current
	fromFlags := false
	pick := func(dst *string, flagValue string) {
		if *dst == "" && flagValue != "" {
			*dst = flagValue
			fromFlags = true
		}
	}
	pick(&fill.Type, strings.ToLower(strings.TrimSpace(given.Type)))
	pick(&fill.Owner, strings.TrimSpace(given.Owner))
	pick(&fill.Project, strings.TrimSpace(given.Project))
	pick(&fill.BaseURL, strings.TrimSpace(given.BaseURL))
	pick(&fill.TokenEnv, strings.TrimSpace(given.TokenEnv))
	pick(&fill.WorkItemType, strings.TrimSpace(given.WorkItemType))
	// 完整的段也要接住显式给出的可选字段（如 work_item_type）：没有空位可补
	// 不等于旗标可以静默丢弃。
	if fill == current && !trackerHasGap(current) {
		return nil, ""
	}
	source := ""
	if trackerHasGap(fill) {
		if probed, src, ok := probeTrackerRemote(root); ok {
			if fill.Type == "" {
				fill.Type = probed.Type
				source = src
			}
			// 段内已有的平台与 remote 不同时，owner/repo 不属于该平台，拿探测值填
			// 会得到一条错位的配置（与旗标一致性校验同理）。
			if strings.EqualFold(fill.Type, probed.Type) {
				if fill.Owner == "" {
					fill.Owner = probed.Owner
				}
				if fill.Project == "" {
					fill.Project = probed.Project
				}
				if fill.BaseURL == "" {
					fill.BaseURL = probed.BaseURL
				}
				if source == "" {
					source = src
				}
			}
		}
	}
	if fill.TokenEnv == "" && fill.Type != "" {
		fill.TokenEnv = tracker.DefaultTokenEnv(fill.Type)
	}
	// 补齐不了（没 remote、认不出的 host、SaaS 的 base_url 本就该空）：与 current
	// 逐字相同就没有空位可填，不能报一次瞎成功。
	if fill == current {
		return nil, ""
	}
	if fromFlags {
		source = trackerSourceFlags
	}
	// 旗标与探测都没参与，只是把 token_env 按平台缺省名补齐：来源得有个明确取值，
	// 否则 --json 里 source: "" 与「坐标来自哪儿」这个问题的形状不符。
	if source == "" {
		source = trackerSourceDefault
	}
	return &fill, source
}

// flagGavePosition 判断平台坐标三项里是否有由旗标给出的值。
//
// 只看三项：`--tracker-token-env` / `--tracker-base-url` 是附属字段，单独给它们不算
// 「坐标来自旗标」，提示行说 remote 也不算错。
func flagGavePosition(cfg tracker.Config) bool {
	return cfg.Type != "" || cfg.Owner != "" || cfg.Project != ""
}

// trackerHasGap 判断段里是否还有「补得上的空位」。
//
// 五项全非空才算齐；base_url 必须算进来——自托管实例漏了它，客户端会拿起 SaaS
// 的 API 地址，报错信息与真实原因无关。空 base_url 在 SaaS 平台上是正常值，所以
// 这里只把「空位」当成还要再看一眼探测的理由，最终写不写由 FillExternalTrackerFields
// 决定（没有可填的值就不写）。
func trackerHasGap(cfg tracker.Config) bool {
	return cfg.Type == "" || cfg.Owner == "" || cfg.Project == "" || cfg.TokenEnv == "" || cfg.BaseURL == ""
}

// trackerFlagsMatchSection 校验显式给出的平台旗标与已有段一致。
//
// 不一致时报错而不是静默忽略：用户写 `init --tracker-type gitlab` 是期待改平台，
// 而 init 不重写已有段——静默成功会让人以为换成了 GitLab。
func trackerFlagsMatchSection(flags *argSet, current tracker.Config) error {
	type pair struct{ flagName, cur, label string }
	pairs := []pair{
		{"tracker-type", current.Type, "type"},
		{"tracker-owner", current.Owner, "owner"},
		{"tracker-project", current.Project, "project"},
		{"tracker-token-env", current.TokenEnv, "token_env"},
		{"tracker-base-url", current.BaseURL, "base_url"},
		{"tracker-work-item-type", current.WorkItemType, "work_item_type"},
	}
	for _, p := range pairs {
		got := strings.TrimSpace(flags.flag(p.flagName, strings.ReplaceAll(p.flagName, "-", "_")))
		// 段里该项为空时不算冲突：空位本来就是等这次来填的。
		if got == "" || p.cur == "" {
			continue
		}
		if !strings.EqualFold(got, p.cur) {
			return usagef("--%s=%s 与 config.yaml 的 external_tracker.%s（%s）不一致——init 不覆盖已有段，请手动编辑 .specrune/config.yaml", p.flagName, got, p.label, p.cur)
		}
	}
	return nil
}

// applyTrackerInit 在 init 落盘之后写追踪配置。init 的其余部分成功就不该
// 因为追踪段写失败而整体失败——但那也必须可见，所以错误照样返回。
func (a *App) applyTrackerInit(root string, plan *trackerInitPlan, jsonOut bool) error {
	if plan == nil {
		return nil
	}
	if plan.Switch != "" {
		if err := specrune.SetTrackerMode(root, plan.Switch); err != nil {
			return err
		}
	}
	if plan.Config != nil {
		if plan.Fill {
			// 段内空位回填与 mode 改写分两步：SetTrackerMode 只动 mode 一行是它的
			// 契约，回填不碰已有值（见 FillExternalTrackerFields）。补不出东西就不报
			// 成功行——退出码已经 0 了，再谎称改了什么比不说更贵。
			changed, err := specrune.FillExternalTrackerFields(root, *plan.Config)
			if err != nil {
				return err
			}
			if !changed {
				plan.Config = nil
			}
		} else if err := specrune.SetExternalTracker(root, *plan.Config); err != nil {
			return err
		}
	}
	if jsonOut {
		return nil
	}
	if plan.Config == nil && plan.Switch == "" {
		return nil
	}
	switch {
	case plan.Switch != "":
		// Switch 与 Fill 可以共存：段为 local、owner 空、`init --tracker online
		// --tracker-owner o` 两件事都做。文案不能担保「其余内容未动」，否则被补写
		// 的字段就无从解释。
		if plan.Config != nil {
			a.ui().OKf("%s 追踪模式已切换为 %s，并补齐了段内空位", a.ui().OkMark(), plan.Switch)
		} else {
			a.ui().OKf("%s 追踪模式已切换为 %s（config.yaml 其余内容未动）", a.ui().OkMark(), plan.Switch)
		}
	case plan.Fill:
		// Fill 不分模式：裸 `init` 也会给 local 段补空位，所以模式要按段内的实际值报，
		// 不能写死 online。
		a.ui().OKf("%s 追踪段补了空位（模式 %s，坐标 %s:%s/%s）",
			a.ui().OkMark(), trackerModeLabel(plan.Config), plan.Config.Type, plan.Config.Owner, plan.Config.Project)
	default:
		a.ui().OKf("%s 追踪模式: online（%s:%s/%s，token 读 $%s）",
			a.ui().OkMark(), plan.Config.Type, plan.Config.Owner, plan.Config.Project, plan.Config.TokenEnv)
	}
	writeTrackerSourceHint(a, root, plan)
	return nil
}

// trackerModeLabel 把段的模式归一到 local / online：空值是历史段，按 local 报。
func trackerModeLabel(cfg *tracker.Config) string {
	if cfg.IsOnline() {
		return tracker.ModeOnline
	}
	return tracker.ModeLocal
}

// writeTrackerSourceHint 补一行坐标来源：探测静默生效，不说明的话用户看到
// `github:o/r` 会以为是自己刚敲进去的。顺带说明 insteadOf 改写：setup 阶段
// 说一次，后面所有 host 报错才看得懂。
func writeTrackerSourceHint(a *App, root string, plan *trackerInitPlan) {
	if note := trackerRemoteRewriteNote(root); note != "" {
		a.ui().Println(a.ui().Muted("注意: " + note))
	}
	if plan.Source == "" || plan.Config == nil {
		return
	}
	repo := fmt.Sprintf("（%s:%s/%s）", plan.Config.Type, plan.Config.Owner, plan.Config.Project)
	switch plan.Source {
	case trackerSourceFlags:
		a.ui().Println(a.ui().Muted("追踪配置来自命令行旗标" + repo))
	case trackerSourceDefault:
		a.ui().Println(a.ui().Muted("追踪段只补了按平台缺省的 token 变量名，坐标与其余字段未动"))
	default:
		a.ui().Println(a.ui().Muted(fmt.Sprintf("追踪配置来自 git remote %s%s", strings.TrimPrefix(plan.Source, "git-remote:"), repo)))
	}
}
