package cli

import (
	"fmt"
	"strings"

	"specrune/internal/specrune"
)

// skills.go 实现 `specrune skills`：技能安装 / 移除 / 状态 / 迁移。
//
// 技能正文由 CLI 统一分发；宿主插件安装器只负责调用本命令，不再各自复制
// 技能。scope 默认 global，与插件安装器默认一致；project 时 --dir 缺省当前
// 目录。migrate 的 --scope 是目标 scope，源是另一侧。

var skillsSubcommands = []string{"install", "remove", "status", "migrate"}

func (a *App) cmdSkills(args []string) error {
	if len(args) == 0 {
		return usagef("用法: specrune skills <%s> [参数]（见 specrune skills --help）",
			strings.Join(skillsSubcommands, "|"))
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.skillsHelp()
		return nil
	}

	sub := args[0]
	flags := parseArgs(args, "dry-run", "force", "json", "help", "h")
	if flags.boolFlag("help", "h") || flags.arg(1) == "help" {
		a.skillsHelp()
		return nil
	}
	if !stringsContained(skillsSubcommands, sub) {
		return usagef("未知的 skills 子命令: %s（可用：%s）", sub, strings.Join(skillsSubcommands, " / "))
	}

	scope := flags.flag("scope")
	if flags.bools["scope"] {
		return usagef("--scope 需要一个取值（global / project）")
	}
	if v, ok := flags.raw("scope"); ok && strings.TrimSpace(v) == "" {
		return usagef("--scope 需要一个取值（global / project）")
	}
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope != "" && scope != specrune.SkillsScopeGlobal && scope != specrune.SkillsScopeProject {
		return usagef("未知的 --scope %q（可选：%s / %s）", scope, specrune.SkillsScopeGlobal, specrune.SkillsScopeProject)
	}

	dir := flags.flag("dir")
	if v, ok := flags.raw("dir"); ok && strings.TrimSpace(v) == "" {
		return usagef("--dir 需要一个目录路径（没给值）")
	}
	if flags.bools["dir"] {
		return usagef("--dir 需要一个目录路径（没给值）")
	}

	skillsDir := flags.flag("skills-dir")
	if v, ok := flags.raw("skills-dir"); ok && strings.TrimSpace(v) == "" {
		return usagef("--skills-dir 需要一个目录路径（没给值）")
	}
	if flags.bools["skills-dir"] {
		return usagef("--skills-dir 需要一个目录路径（没给值）")
	}

	opts := specrune.SkillsOptions{
		Scope:     scope,
		Dir:       dir,
		SkillsDir: skillsDir,
		DryRun:    flags.boolFlag("dry-run"),
		Force:     flags.boolFlag("force"),
	}
	if opts.Dir == "" {
		opts.Dir = a.Cwd
	}

	var (
		res *specrune.SkillsResult
		err error
	)
	if sub == "migrate" {
		// migrate 搬的是整份清单，没有单个 adapter 的概念；显式给了 --adapter
		// 说明用户想做的是 install/remove，直接报用法错误而不是静默忽略。
		if strings.TrimSpace(flags.flag("adapter")) != "" {
			return usagef("skills migrate 不使用 --adapter：它会把源 scope 清单里的全部 adapter 一起搬走")
		}
		res, err = specrune.MigrateSkills(opts)
	} else {
		adapter := flags.flag("adapter")
		if strings.TrimSpace(adapter) == "" {
			return usagef("skills %s 需要 --adapter <adapter>（可选：%s）",
				sub, strings.Join(specrune.SkillsAdapters, " / "))
		}
		if _, aerr := specrune.NormalizeSkillsAdapter(adapter); aerr != nil {
			return usagef("%s", aerr.Error())
		}
		opts.Adapter = adapter
		switch sub {
		case "install":
			res, err = specrune.InstallSkills(opts)
		case "remove":
			res, err = specrune.RemoveSkills(opts)
		case "status":
			res, err = specrune.StatusSkills(opts)
		}
	}
	if err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}
	a.printSkillsResult(sub, res)
	return nil
}

func (a *App) printSkillsResult(sub string, res *specrune.SkillsResult) {
	label := map[string]string{
		"install": "安装",
		"remove":  "移除",
		"status":  "状态",
		"migrate": "迁移",
	}[sub]
	if sub == "migrate" {
		fmt.Fprintf(a.Stdout, "\nSpecRune 技能%s\n", label)
		fmt.Fprintf(a.Stdout, "  目标范围: %s\n", res.Scope)
		fmt.Fprintf(a.Stdout, "  共享根:   %s\n", res.SharedRoot)
		if len(res.ExtraRoots) > 0 {
			fmt.Fprintln(a.Stdout, "  额外落点:")
			for _, extra := range res.ExtraRoots {
				mode := extra.Mode
				if mode == "" {
					mode = "未安装"
				}
				fmt.Fprintf(a.Stdout, "    - %s (%s)\n", extra.Root, mode)
			}
		}
		if res.DryRun {
			fmt.Fprintln(a.Stdout, "  [dry-run] 未写盘")
		}
		summarize := func(name string, n int) {
			if n > 0 {
				fmt.Fprintf(a.Stdout, "  %s: %d 项\n", name, n)
			}
		}
		summarize("写入目标", len(res.Created)+len(res.Updated))
		summarize("目标已一致", len(res.Skipped))
		summarize("从源删除", len(res.Moved))
		summarize("源内保留", len(res.Kept))
		if len(res.Warnings) > 0 {
			fmt.Fprintf(a.Stdout, "  警告 %d 条:\n", len(res.Warnings))
			for _, w := range res.Warnings {
				fmt.Fprintf(a.Stdout, "    ! %s\n", w)
			}
		}
		fmt.Fprintln(a.Stdout)
		return
	}
	fmt.Fprintf(a.Stdout, "\nSpecRune 技能%s\n", label)
	fmt.Fprintf(a.Stdout, "  适配器:   %s\n", res.Adapter)
	fmt.Fprintf(a.Stdout, "  范围:     %s\n", res.Scope)
	fmt.Fprintf(a.Stdout, "  共享根:   %s\n", res.SharedRoot)
	if len(res.ExtraRoots) > 0 {
		fmt.Fprintln(a.Stdout, "  额外落点:")
		for _, extra := range res.ExtraRoots {
			mode := extra.Mode
			if mode == "" {
				mode = "未安装"
			}
			fmt.Fprintf(a.Stdout, "    - %s (%s)\n", extra.Root, mode)
		}
	}
	if res.DryRun {
		fmt.Fprintln(a.Stdout, "  [dry-run] 未写盘")
	}
	if sub == "status" {
		state := "未受管（没有清单）"
		if res.Managed {
			state = fmt.Sprintf("受管（%d 个文件）", res.Files)
		}
		fmt.Fprintf(a.Stdout, "  状态:     %s\n", state)
		if len(res.Missing) > 0 {
			fmt.Fprintf(a.Stdout, "  缺失 %d 项:\n", len(res.Missing))
			for _, p := range res.Missing {
				fmt.Fprintf(a.Stdout, "    - %s\n", p)
			}
		}
		if len(res.Drifted) > 0 {
			fmt.Fprintf(a.Stdout, "  副本漂移 %d 项:\n", len(res.Drifted))
			for _, p := range res.Drifted {
				fmt.Fprintf(a.Stdout, "    - %s\n", p)
			}
		}
	} else {
		summarize := func(name string, n int) {
			if n > 0 {
				fmt.Fprintf(a.Stdout, "  %s: %d 项\n", name, n)
			}
		}
		summarize("新建", len(res.Created))
		summarize("更新", len(res.Updated))
		summarize("跳过", len(res.Skipped))
		summarize("删除", len(res.Removed))
	}
	if len(res.Warnings) > 0 {
		fmt.Fprintf(a.Stdout, "  警告 %d 条:\n", len(res.Warnings))
		for _, w := range res.Warnings {
			fmt.Fprintf(a.Stdout, "    ! %s\n", w)
		}
	}
	fmt.Fprintln(a.Stdout)
}

func (a *App) skillsHelp() {
	fmt.Fprint(a.Stdout, `specrune skills — 安装/移除/检查跨宿主共享技能

用法:
  specrune skills install --adapter <adapter> [--scope global|project]
                          [--dir <路径>] [--skills-dir <路径>]
                          [--dry-run] [--force] [--json]
  specrune skills remove  --adapter <adapter> [--scope global|project]
                          [--dir <路径>] [--skills-dir <路径>]
                          [--dry-run] [--force] [--json]
  specrune skills status  --adapter <adapter> [--scope global|project]
                          [--dir <路径>] [--skills-dir <路径>] [--json]
  specrune skills migrate --scope global|project [--dir <路径>]
                          [--skills-dir <路径>] [--dry-run] [--force] [--json]

子命令:
  install                  安装技能资产；内容一致的文件跳过
  remove                   移除该 adapter 的受管技能；用户改过的文件默认保留
  status                   报告清单、额外落点、缺失与漂移
  migrate                  把源 scope 的整份清单搬到 --scope 指定的目标；先写目标后删源

选项:
  --adapter <adapter>      宿主适配器：opencode / pi / claude / codex / dsh
                           （是宿主适配器标识，不是 OS / 机器名）
  --scope global|project   安装范围，默认 global；migrate 时是目标 scope
  --dir <路径>             项目根（project scope 用；缺省当前目录）
  --skills-dir <路径>      DSH 额外技能目录，覆盖 DSH_HOME/skills
  --dry-run                只输出计划，不写任何文件
  --force                  覆盖用户改过的文件 / 删除用户改过的受管文件
  --json                   稳定 JSON 输出（adapter / scope / sharedRoot /
                           extraRoots / created / updated / skipped / removed /
                           warnings；migrate 另有 moved / kept）
  help, -h, --help         显示本帮助

两种安装模式（同一宿主二选一，避免逐轮重复注入）:
  global（默认）  技能落 ~/.agents/skills；项目里只有 .specrune/
  project         技能落 <项目>/.agents/skills；宿主文件与 .specrune/ 都在项目内

  技能 scope 能力：opencode / pi / claude / codex 支持两种；dsh 只有 global
  （project 纠正为 global）。宿主安装器的能力另算：codex 插件只能 project，
  dsh 插件只能 global；技能本身不受插件 scope 限制。

落点:
  opencode / pi / codex    共享根（global: ~/.agents/skills；project: <dir>/.agents/skills）
  claude                   共享根 + ~/.claude/skills 或 <dir>/.claude/skills（链接优先，复制回退）
  dsh                      共享根 + <DSH_HOME>/skills（project scope 纠正为 global）

切换示例:
  specrune skills migrate --scope project   # 从 global 切到当前项目
  specrune skills migrate --scope global    # 从当前项目切回全局
  用户改过的文件会留在源 scope 并告警；--force 才删除。
  源 scope 没有清单且目标也未受管时会报「没有可迁移的受管技能」，不会写盘；
  同方向重跑时目标已受管，按成功报告无需迁移（幂等，可安全重试）。

Windows 完整示例（PowerShell；适配器不是 OS）:
  npm i --global specrune-opencode
  cd C:\path\to\project
  specrune init --developer "你的名字"
  specrune-opencode install --scope project
  （specrune-windows-* 是平台二进制包，不是安装器）

注意:
  .specrune-disabled 存在（或缺少 .specrune/）时宿主不自动激活该项目；
  显式 CLI 命令（task / context / session）仍可用。
  specrune-setup 只能由用户显式调用（disable-model-invocation；
  Codex 用 agents/openai.yaml 的 policy.allow_implicit_invocation: false）。
`)
}

func stringsContained(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
