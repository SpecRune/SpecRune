package cli

import (
	"fmt"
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
  --json                   给出时不弹交互询问，按旗标落盘

不给 --tracker 且处于交互环境时会问「本地文件还是在线平台」；
external_tracker 段已存在则不覆盖。
`)
}

// trackerInitPlan 是 init 的追踪落盘计划：要么追加新段，要么只改已有段的 mode。
type trackerInitPlan struct {
	Config *tracker.Config // 非 nil：追加新段
	Switch string          // 非空：已有段，只改 mode 行
}

// resolveTrackerInit 解析 init 的追踪模式参数，必要时交互询问。
// 返回 nil 表示不动配置。
func (a *App) resolveTrackerInit(root string, flags *argSet) (*trackerInitPlan, error) {
	mode := strings.ToLower(strings.TrimSpace(flags.flag("tracker")))
	switch mode {
	case "", tracker.ModeLocal, tracker.ModeOnline:
	default:
		return nil, usagef("--tracker 取值无效 %q（可选 local / online）", flags.flag("tracker"))
	}

	var current tracker.Config
	hasSection := false
	if cfg, err := specrune.LoadConfig(root); err == nil && cfg != nil {
		if ext, ok := cfg.ExternalTracker(); ok {
			current, hasSection = *ext, true
		}
	}

	if mode == "" {
		if hasSection || !a.stdinInteractive() || flags.boolFlag("json") {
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

	// 段已存在：只改 mode 行。这是「老仓库切 online」与「回滚 local」的唯一入口——
	// 靠 SetExternalTracker 的追加语义做不到（它拒绝覆盖已存在的段）。
	if hasSection {
		if err := trackerFlagsMatchSection(flags, current); err != nil {
			return nil, err
		}
		cur := strings.ToLower(strings.TrimSpace(current.Mode))
		if cur == "" {
			cur = tracker.ModeLocal
		}
		if cur == mode {
			return nil, nil
		}
		return &trackerInitPlan{Switch: mode}, nil
	}

	if mode == tracker.ModeLocal {
		return nil, nil
	}

	// 显式 --json 视为非交互：缺字段就报用法错，不弹问（弹问会吞掉脚本的 stdin）。
	interactive := a.stdinInteractive() && !flags.boolFlag("json")

	cfg := tracker.Config{
		Mode:     tracker.ModeOnline,
		Type:     strings.ToLower(strings.TrimSpace(flags.flag("tracker-type"))),
		Owner:    strings.TrimSpace(flags.flag("tracker-owner")),
		Project:  strings.TrimSpace(flags.flag("tracker-project")),
		TokenEnv: strings.TrimSpace(flags.flag("tracker-token-env", "tracker-token_env")),
		BaseURL:  strings.TrimSpace(flags.flag("tracker-base-url", "tracker-base_url")),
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

	cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &trackerInitPlan{Config: &cfg}, nil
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
	}
	for _, p := range pairs {
		got := strings.TrimSpace(flags.flag(p.flagName, strings.ReplaceAll(p.flagName, "-", "_")))
		if got == "" {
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
		if !jsonOut {
			a.ui().OKf("%s 追踪模式已切换为 %s（config.yaml 其余内容未动）", a.ui().OkMark(), plan.Switch)
		}
		return nil
	}
	if err := specrune.SetExternalTracker(root, *plan.Config); err != nil {
		return err
	}
	if !jsonOut {
		a.ui().OKf("%s 追踪模式: online（%s:%s/%s，token 读 $%s）",
			a.ui().OkMark(), plan.Config.Type, plan.Config.Owner, plan.Config.Project, plan.Config.TokenEnv)
	}
	return nil
}
