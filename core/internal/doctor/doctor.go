package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/install"
	"specrune/internal/session"
	"specrune/internal/task"
)

// doctor.go 实现 `specrune doctor`（req:codex-host#codex-scope-assets）：把 req:cli-commands#option-registration-cleanup 的提示词层
// 契约升级为 core 可校验。manifest 引用与 research 报告证据卡的漏写、
// 写坏、引用悬空显式报出；漏卡可 --fix 自动补——只往保守方向补，
// 永不替宿主猜结论（req:cli-commands#option-registration-cleanup 附表裁决）。

// legacyRootResearchRe 匹配任务根历史旧命名 research-<slug>.md（扩展名大小写不敏感）。
// 它是面板的兼容读取面，不是新产物形态；doctor 只对活跃任务提示迁移。
var legacyRootResearchRe = regexp.MustCompile(`(?i)^research-([^/]+)\.md$`)

// DoctorResult 是一次 doctor 运行的产物。条目全部带相对仓库根的文件
// 定位，人读直接可行动；JSON 消费方按 Errors/Warnings/Fixed 三组取。
type DoctorResult struct {
	// InstallChannel 是当前 CLI 的安装渠道：npm / standalone（req:npm/npm-distribution#launcher-contract）。
	InstallChannel string
	// Disabled 表示项目未激活：缺少 .specrune/ 或存在 .specrune-disabled。
	// 禁用不是错误，DoctorResult.OK 仍为 true。
	Disabled bool
	// DisabledReason 是禁用的原因（人读）；未禁用时为空。
	DisabledReason string
	// SkillsScopes 是检测到受管技能清单的 scope（global / project），
	// 按 global、project 顺序排列。没有清单时为空。
	SkillsScopes []string
	// SharedCLI 是当前进程自己的可执行文件路径：插件不再自带二进制之后，
	// 这就是四个宿主共用的那一份 CLI。
	SharedCLI string
	// SharedCLIVersion 是当前 CLI 版本，doctor 信息行用；各宿主记录的
	// `version` 是插件版本，两者不可比，所以不做版本一致性比对。
	SharedCLIVersion string
	// PromptSurface 是面向模型的提示面体量；禁用项目为 nil。
	PromptSurface *PromptSurface
	Errors        []string
	Warnings      []string
	Fixed         []string
}

// OK 仅看 errors：无卡是 fail-soft 的 warning（req:cli-commands#init-options-documented 旧格式合法），
// 不拦退出码。
func (r *DoctorResult) OK() bool { return len(r.Errors) == 0 }

// Doctor 扫描全部活跃任务的 manifest 与 research 报告。
// archive/ 豁免——历史档案不改写、不追责（req:codex-host#codex-scope-assets）。
func Doctor(repoRoot string, fix bool) (DoctorResult, error) {
	res := DoctorResult{InstallChannel: install.InstallChannel()}
	// 禁用项目没有任何自动激活面可查：先报告状态与原因，不再制造任务/技能
	// 安装物的噪音。缺 .specrune/ 也走这条路径——doctor 本身是显式命令，
	// 用户可以借此确认「这个目录为什么没被激活」。
	if reason := config.ProjectDisabledReason(repoRoot); reason != "" {
		res.Disabled = true
		res.DisabledReason = reason
		return res, nil
	}
	res.PromptSurface = BuildPromptSurface(repoRoot)
	// dispatch 配置只认 mode / research / implement / check。Phase 3 没有派发行为，
	// 未知键（如 finish）是无效开关：不拦退出码，但必须让用户看到。
	cfg, cerr := config.LoadConfig(repoRoot)
	if cerr != nil {
		res.Errors = append(res.Errors, cerr.Error())
	} else if unknown := cfg.UnknownDispatchPhases(); len(unknown) > 0 {
		for _, phase := range unknown {
			res.Warnings = append(res.Warnings, fmt.Sprintf(
				"dispatch.%s: 未知派发阶段（允许 mode / research / implement / check）；Phase 3 没有派发行为，该键被忽略", phase))
		}
	}
	entries, err := os.ReadDir(disk.TasksDir(repoRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return res, nil
		}
		return res, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != disk.DirArchive {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		doctorTask(repoRoot, name, fix, &res)
	}
	doctorInstalledSkills(repoRoot, &res)
	return res, nil
}

func doctorTask(repoRoot, name string, fix bool, res *DoctorResult) {
	taskDir := filepath.Join(disk.TasksDir(repoRoot), name)

	// manifest 引用悬空（req:codex-host#codex-session-injection）：jsonl 里的 file 指向不存在的文件。
	// context compile 会把缺失文件记进 Warnings / Dropped，但那只在子代理一侧的输出里——
	// 子代理拿到的上下文比清单薄，派发前没人知道少了什么，这正是 doctor 要堵的静默。
	//
	// 坏行同级：读取时就被跳过，清单看起来比子代理实际拿到的多一条。
	for _, jf := range []string{disk.FileImplementJL, disk.FileCheckJL} {
		rows, err := task.ReadContextFile(filepath.Join(taskDir, jf))
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s/%s/%s: 读取失败: %v", disk.DirWorkflow, disk.DirTasks, name, err))
			continue
		}
		for _, row := range task.SkippedEntries(rows) {
			res.Errors = append(res.Errors, fmt.Sprintf("%s/%s/%s/%s: 第 %d 行格式坏了，没有生效：%s",
				disk.DirWorkflow, disk.DirTasks, name, jf, row.Line, row.Skipped))
		}
		for _, row := range task.RealEntries(rows) {
			if !repoFileExists(repoRoot, row.File) {
				res.Errors = append(res.Errors, fmt.Sprintf("%s/%s/%s/%s: manifest 引用悬空: %s", disk.DirWorkflow, disk.DirTasks, name, jf, row.File))
			}
		}
	}

	// 任务根 research-<slug>.md 是历史旧命名：面板为存量兼容仍读取展示，但新任务
	// 统一写 research/<slug>.md。活跃任务给 warning 提示迁移，不升 error、不代改
	// 文件；research.md 是合法的单报告兼容形态，不告警。
	if rootEntries, err := os.ReadDir(taskDir); err == nil {
		for _, f := range rootEntries {
			if f.IsDir() {
				continue
			}
			m := legacyRootResearchRe.FindStringSubmatch(f.Name())
			if m == nil {
				continue
			}
			rel := fmt.Sprintf("%s/%s/%s/%s", disk.DirWorkflow, disk.DirTasks, name, f.Name())
			res.Warnings = append(res.Warnings, fmt.Sprintf(
				"%s: 历史旧命名（任务根 research-<slug>.md，面板兼容读取）；请移到 %s/%s.md",
				rel, disk.DirResearch, m[1]))
		}
	}

	researchDir := filepath.Join(taskDir, disk.DirResearch)
	rdEntries, err := os.ReadDir(researchDir)
	if err != nil {
		return // 无 research/ 目录：任务可以没有调查产物
	}
	for _, f := range rdEntries {
		rel := fmt.Sprintf("%s/%s/%s/%s/%s", disk.DirWorkflow, disk.DirTasks, name, disk.DirResearch, f.Name())
		// research/ 是报告车道：只准平铺的 .md，子目录与非 .md 条目都是越界产物
		// （req:codex-host#codex-scope-assets）。与坏卡同级记 errors，机器不删内容
		// （--fix 不改此判定）。
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			res.Errors = append(res.Errors, rel+": 车道越界（research 只放报告 .md；参考代码用证据卡 file:line + revision 溯源）")
			continue
		}
		path := filepath.Join(researchDir, f.Name())
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			res.Errors = append(res.Errors, rel+": 读取失败: "+rerr.Error())
			continue
		}
		card := session.ParseEvidenceCard(string(raw))
		if !card.Has {
			if !fix {
				res.Warnings = append(res.Warnings, rel+": 无证据卡（旧格式；doctor --fix 可自动补 INCONCLUSIVE 卡）")
				continue
			}
			if werr := prependEvidenceCard(path, repoRoot); werr != nil {
				res.Errors = append(res.Errors, rel+": 补卡失败: "+werr.Error())
				continue
			}
			res.Fixed = append(res.Fixed, rel)
			continue
		}
		validateCard(repoRoot, rel, card, res)
	}
}

// validateCard 按 req:codex-host#codex-session-injection 校验一张已存在的卡。坏卡只报不修：内容性
// 错误是人的判断，机器修卡等于替宿主编证据。
func validateCard(repoRoot, rel string, card session.EvidenceCard, res *DoctorResult) {
	// status：三选一必声明其一（req:cli-commands#option-registration-background）。缺键与非三值同罪——都意味着
	// 这份报告没说清「查到了、没查到、还是没查清」。
	switch card.Status {
	case "VERIFIED", "INCONCLUSIVE", "NOT_FOUND":
	default:
		res.Errors = append(res.Errors, fmt.Sprintf("%s: 坏卡: status %q 非三值（VERIFIED/INCONCLUSIVE/NOT_FOUND）", rel, card.Status))
	}
	// revision：缺失即无版本锚点，过期检测无从谈起（req:cli-commands#option-registration-background）。
	if strings.TrimSpace(card.Revision) == "" {
		res.Errors = append(res.Errors, rel+": 坏卡: revision 缺失")
	}
	// VERIFIED 的结论必须有据可查；空列表与缺键同罪（req:codex-host#codex-session-injection 末条）。
	if card.Status == "VERIFIED" && len(card.Paths) == 0 {
		res.Errors = append(res.Errors, rel+": 坏卡: status 为 VERIFIED 但 sources 为空")
	}
	if card.BadEntry {
		res.Errors = append(res.Errors, rel+": 坏卡: sources 条目缺 path")
	}
	// 证据悬空：来源文件不存在即结论无据可查。相对路径按仓库根解析，
	// 绝对路径按文件系统（research 可能引用仓库外文档，req:cli-commands#option-registration-background）。
	// URL 形态（req:sessions-memory#session-record-authoritative）指向外部仓库/外部文档：远端存在性核验不可靠也不
	// 必要——可重放性由 revision + 含 rev 的 permalink 承诺，跳过悬空
	// 判定；坏卡判定（path 必填等）不受此豁免影响。
	for _, p := range card.Paths {
		if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
			continue
		}
		if !repoFileExists(repoRoot, p) {
			res.Errors = append(res.Errors, rel+": 证据悬空: "+p)
		}
	}
}

// repoFileExists 判断路径存在且非目录：相对路径按仓库根解析，绝对路径按
// 文件系统（research 可能引用仓库外文档，req:cli-commands#option-registration-background）。
func repoFileExists(repoRoot, p string) bool {
	if filepath.IsAbs(p) {
		return disk.FileExists(p)
	}
	return disk.FileExists(filepath.Join(repoRoot, p))
}

// prependEvidenceCard 给无卡报告补一张保守卡（req:codex-host#codex-input-execution-output）：INCONCLUSIVE
// 是唯一允许机器代填的状态；sources 恒空——没有 .dispatch/ 底单
// （req:cli-commands#undocumented-aliases-removed 第三条）之前机器不编造来源；auto: true 让后续运行把补的
// 卡当合法卡校验，不重复补。
func prependEvidenceCard(path, repoRoot string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	card := fmt.Sprintf("---\nstatus: INCONCLUSIVE\nsources: []\nrevision: %s\nauto: true\n---\n", session.DoctorRevision(repoRoot))
	return disk.WriteFileAtomic(path, append([]byte(card), raw...), 0o644)
}
