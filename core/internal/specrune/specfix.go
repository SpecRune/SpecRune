package specrune

// 规格自愈（req:consistency 规格引用校验的自愈层）：specs --check 只暴露腐化，
// 本文件把其中**机械可判**的三类修掉——index-ref、path-ref、index-orphan。
//
// 三条不可逾越的边界（任务 prd.md 已确认，不可更改）：
//  1. **assert 围栏内容逐字不可触碰**。断言是人声明的意图，改它等于让
//     「代码与 spec 一起改错」合法化——那是挡两边一起错的唯一机制
//     （req:spec-assertion#spec-assertion）。本文件不进入任何 assert 围栏。
//  2. **只有代码动过 → 不改 spec**，报告「疑似代码 bug」。冲突判定用 git：
//     分别查 spec 文件与被引用目标的最后改动 commit，只有目标侧动过而 spec
//     侧未动时，悬空大概率是代码侧删错/改错文件，自动改 spec 会把代码 bug
//     固化成「规格追认了错误」。
//  3. anchor-ref 不修：悬空锚点无法机械判定正确目标，猜一个就是造语义。
//
// 修复直接改文件并默认产生独立 commit（chore(spec): 自愈 N 处腐化），
// spec_check.auto_commit: false 时只报告不提交，供 CI 使用。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// specFixConfig 是一次自愈运行的配置。
type specFixConfig struct {
	AutoCommit bool
}

// loadSpecFixConfig 从 config.yaml 读自愈开关，风格与 SessionAutoCommit 一致。
func loadSpecFixConfig(repoRoot string) *specFixConfig {
	cfg, _ := LoadConfig(repoRoot)
	auto := true
	if v, ok := cfg.lookup("spec_check", "auto_commit"); ok {
		auto = IsTrueConfigValue(v)
	}
	return &specFixConfig{AutoCommit: auto}
}

// FixAction 是一条已执行（或被拒）的修复记录，报告逐条输出它。
type FixAction struct {
	SpecPath string // 仓库相对的 spec 文件
	Line     int    // 1 基行号；0 表示无法定位（index 级操作）
	Kind     string // index-ref / path-ref / index-orphan
	Old      string // 原值
	New      string // 新值；空串表示删除该行
	Applied  bool   // false = 未修（疑似代码 bug 或无依据）
	Basis    string // 依据：git 证据或判定理由
}

// FixReport 是一次自愈的汇总结果。
type FixReport struct {
	Actions []FixAction
	// Committed 只有在 git commit 真实成功时才为 true（req:cli-contract#ipc-payload-contract
	// 的诚实性契约：「✓ 已自动提交」保留给真实提交）。
	Committed bool
	// CommitHash 是自愈 commit 的 hash；Committed 为 false 时为空。
	CommitHash string
}

// FixedCount 返回已应用的修复数。
func (r *FixReport) FixedCount() int {
	n := 0
	for _, a := range r.Actions {
		if a.Applied {
			n++
		}
	}
	return n
}

// SkippedCount 返回未修复（只报告）的条数。
func (r *FixReport) SkippedCount() int {
	n := 0
	for _, a := range r.Actions {
		if !a.Applied {
			n++
		}
	}
	return n
}

// gitLastCommit 返回 path 的最后一次改动 commit（hash + 时间）；从未被跟踪时 ok=false。
//
// 走 ProbeTimeout 而不是默认 2 秒：`git log -- <path>` 在大仓库上与仓库历史
// 体量成正比，2 秒会把「仓库大了」变成「功能随机失灵」（ProbeTimeout 的既有注释）。
func gitLastCommit(repoRoot, rel string) (hash, when string, ok bool) {
	rel = filepath.ToSlash(rel)
	code, out, _, err := RunGitFull([]string{"log", "-1", "--format=%h %cI", "--", rel}, repoRoot, ProbeTimeout)
	if err != nil || code != 0 {
		return "", "", false
	}
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) < 2 {
		return "", "", false
	}
	return fields[0], fields[1], true
}

// gitRenameTarget 找「曾经位于 rel 的文件被改名到了哪里」。
//
// 方向说明：spec 引用的旧路径 X 在 HEAD 上已不存在，`git log --follow -- X`
// 从 HEAD 起步时路径不存在、返回空——必须反着查：扫全部改名记录（R 行是
// `R100\t旧\t新`），取旧路径等于 X 的那条的**新路径** Y。找不到时返回 ""，
// 调用方降级为只报告，不猜。
func gitRenameTarget(repoRoot, rel string) string {
	rel = filepath.ToSlash(rel)
	code, out, _, err := RunGitFull([]string{
		"log", "--diff-filter=R", "--format=", "--name-status",
	}, repoRoot, ProbeTimeout)
	if err != nil || code != 0 {
		return ""
	}
	for _, line := range nonEmptyLines(out) {
		parts := strings.Split(line, "\t")
		if len(parts) >= 3 && parts[0][0] == 'R' && strings.TrimSpace(parts[1]) == rel {
			return strings.TrimSpace(parts[2])
		}
	}
	return ""
}

// gitFileChangedAfter 判断「目标侧是否动得比 spec 侧晚」。
//
// 返回 (specCommit, targetCommit, targetOnly)。targetOnly 为 true 表示
// 只有目标（代码/文件）侧动过、spec 侧未动——该点判「疑似代码 bug」，
// 绝不改 spec。
//
// 判据用 `git merge-base --is-ancestor` 而不是比较时间戳：两次提交落在同一秒
// 时 %cI 相等，字符串比较判不出先后，测试与真实快节奏开发都会踩中。祖先关系
// 「spec 的最后 commit 是目标最后 commit 的祖先且二者不同」与秒级精度无关。
// 任一侧查不到 commit（文件未跟踪 / 非 git 仓库）时返回 targetOnly=false，
// 走「无 git 证据」分支照常修。
func gitFileChangedAfter(repoRoot, specRel, targetRel string) (string, string, bool) {
	sHash, _, sOK := gitLastCommit(repoRoot, specRel)
	tHash, _, tOK := gitLastCommit(repoRoot, targetRel)
	if !sOK || !tOK {
		return sHash, tHash, false
	}
	if sHash == tHash {
		// 同一笔提交同时动了 spec 与目标：两边都动过，按「spec 侧也动过」处置。
		return sHash, tHash, false
	}
	code, _, _, err := RunGitFull([]string{"merge-base", "--is-ancestor", sHash, tHash}, repoRoot, gitTimeout)
	if err != nil || code != 0 {
		return sHash, tHash, false
	}
	return sHash, tHash, true
}

// specFixAction 是一次自愈运行收集到的待修点（尚未执行）。
type specFixAction struct {
	spec      SpecFile
	problem   RefProblem
	kind      string // fix-remove / fix-rewrite / fix-append
	appendRef string // fix-append 的待收录文件（仓库相对）
	rename    string // 找到的 git 改名前身（fix-rewrite 的新值来源）
}

// CollectSpecFixes 跑一遍检查并收集全部可修点，不做任何修改。
// 与执行分开是为了让测试能先审清单再动手。
func CollectSpecFixes(repoRoot string) ([]specFixAction, []RefProblem, error) {
	problems, err := CheckSpecRefs(repoRoot)
	if err != nil {
		return nil, nil, err
	}
	cfg, _ := LoadConfig(repoRoot)
	specs := ListSpecs(repoRoot, cfg, "")
	byPath := map[string]SpecFile{}
	for _, sf := range specs {
		byPath[sf.Path] = sf
	}

	var fixable, skipped []RefProblem
	for _, p := range problems {
		if p.Kind == RefKindPath && p.Prose {
			// 散文 markdown 链接不进自动修复：链接 Ref 按所在文件目录解析，而本文件的
			// 改名前身查找（gitRenameTarget）与 findLineContaining 都按仓库根解释它——
			// 基准错位会把「已修」写进报告、复检仍然红，还会改错行。只报告，手工修。
			skipped = append(skipped, p)
			continue
		}
		switch p.Kind {
		case RefKindIndex, RefKindPath, RefKindIndexOrphan:
			fixable = append(fixable, p)
		default:
			// anchor-ref / assertion / path-example / line-anchor /
			// anchor-duplicate / retired-budget 都不在自愈范围：
			// 前两类机械判不出正确目标（锚点、代码事实），后四类是
			// 警告级或重复声明，改它们等于越权。
			skipped = append(skipped, p)
		}
	}

	var actions []specFixAction
	for _, p := range fixable {
		sf, ok := byPath[p.SpecPath]
		if !ok {
			continue
		}
		switch p.Kind {
		case RefKindIndex:
			actions = append(actions, specFixAction{spec: sf, problem: p, kind: "fix-remove"})
		case RefKindPath:
			actions = append(actions, specFixAction{spec: sf, problem: p, kind: "fix-rewrite"})
		case RefKindIndexOrphan:
			actions = append(actions, specFixAction{spec: sf, problem: p, kind: "fix-append", appendRef: p.Ref})
		}
	}
	return actions, skipped, nil
}

// RunSpecFix 是自愈的对外入口：读配置开关后执行一轮自愈，输出写进 out。
// CLI 与未来的调用方都走这一个入口，保证「报告 + commit」口径只有一份。
func RunSpecFix(repoRoot string, out *strings.Builder) (*FixReport, error) {
	return runSpecFix(repoRoot, loadSpecFixConfig(repoRoot), out)
}

// runSpecFix 是自愈主入口：收集 → git 证据判定 → 改文件 → 报告 → 可选 commit。
func runSpecFix(repoRoot string, fcfg *specFixConfig, stdout *strings.Builder) (*FixReport, error) {
	report := &FixReport{}

	// 无 git 仓库降级为只报告：改动没有 commit 兜底、git 证据也拿不到，
	// 自动改文件的风险大于收益。这是 prd 的硬性边界，不是优化。
	hasGit := IsGitWorktree(repoRoot)
	if !hasGit {
		stdout.WriteString("未检测到 git 仓库：降级为只报告，不做任何修改。\n\n")
	}

	actions, skipped, err := CollectSpecFixes(repoRoot)
	if err != nil {
		return nil, err
	}

	// 改动按文件分组执行，行号从大到小应用，避免前面删行让后面行号失效。
	edits := map[string][]lineEdit{}
	for _, act := range actions {
		specRel := act.spec.Path
		ref := act.problem.Ref

		// git 证据：spec 侧与目标侧的最后改动。目标已删时查其改名前身的历史路径。
		evidence := ""
		targetOnly := false
		// 孤儿不走时序判据（req:consistency#index-orphan）：索引漏收是**索引过期**，
		// 与该文件新旧无关。要求 spec 比被收录文件更晚才收录，方向是反的——旧文件
		// 没被收录同样该补，所以这里无条件收录，连证据都不查。
		skipTiming := act.kind == "fix-append"
		if !hasGit {
			evidence = "无 git 仓库"
		} else if skipTiming {
			evidence = "孤儿收录不看时序：索引过期与文件新旧无关"
		} else {
			specHash, _, sOK := gitLastCommit(repoRoot, specRel)
			tRel := ref
			if !pathExists(filepath.Join(repoRoot, filepath.FromSlash(tRel))) {
				// 目标不在盘上 ≠ 历史里没有：改名（删旧建新）后 `git log -1 -- 旧路径`
				// 仍命中删除那次 commit，所以不能拿「查得到 commit」当触发条件——
				// 那会让改名分支永远走不到。触发条件是**目标当前不存在**：先查
				// 「这个路径被改名到了哪」，查到就记为新路径并沿新路径取证据。
				if next := gitRenameTarget(repoRoot, tRel); next != "" {
					tRel = next
					act.rename = next
				}
			}
			tHash, _, tOK := gitLastCommit(repoRoot, tRel)
			if sOK && tOK {
				_, _, only := gitFileChangedAfter(repoRoot, specRel, tRel)
				targetOnly = only
				evidence = fmt.Sprintf("spec 侧最后改动 %s，目标侧最后改动 %s", specHash, tHash)
			} else {
				evidence = "git 证据不全（一侧未被跟踪），按可修处理"
			}
		}

		// 无 git 仓库：一律降级为只报告，不改文件（prd 硬性边界）。
		if !hasGit {
			report.Actions = append(report.Actions, FixAction{
				SpecPath: specRel, Line: act.problem.Line, Kind: act.problem.Kind,
				Old: ref, Applied: false,
				Basis: "无 git 仓库，降级为只报告",
			})
			continue
		}

		switch {
		case targetOnly:
			// 只有代码/目标侧动过：疑似代码 bug，绝不改 spec（prd 确认的冲突处置）。
			report.Actions = append(report.Actions, FixAction{
				SpecPath: specRel, Line: act.problem.Line, Kind: act.problem.Kind,
				Old: ref, Applied: false,
				Basis: "疑似代码 bug：" + evidence + "——只有目标侧动过，spec 未动，请人工核对代码侧改动",
			})
		case act.kind == "fix-remove":
			// index 表里写的是 `./norm.md` 这类同层相对链接，而 Ref 是仓库相对路径
			// （parseIndexRefs join 过），按整串找行必然落空——按链接目标反推。
			line, old, ok := findIndexRowToRemove(act.spec, ref)
			if !ok {
				report.Actions = append(report.Actions, FixAction{
					SpecPath: specRel, Kind: act.problem.Kind, Old: ref, Applied: false,
					Basis: "在文件里找不到含该引用的行，无法机械移除",
				})
				continue
			}
			edits[specRel] = append(edits[specRel], lineEdit{lineNo: line, remove: true, old: old})
			report.Actions = append(report.Actions, FixAction{
				SpecPath: specRel, Line: line, Kind: act.problem.Kind,
				Old: ref, New: "", Applied: true,
				Basis: "index 清单指向已删除文件，git 证据：" + evidence + "；从清单移除该行",
			})
		case act.kind == "fix-rewrite":
			if act.rename == "" {
				// git 找不到改名前身：悬空可能来自任何原因（手滑、外部删除），
				// 机械判不出新值，只报告不改——宁漏修不误修。
				report.Actions = append(report.Actions, FixAction{
					SpecPath: specRel, Line: act.problem.Line, Kind: act.problem.Kind,
					Old: ref, Applied: false,
					Basis: "找不到 git 改名前身，无法机械判定新路径，仅报告",
				})
				continue
			}
			line, old, ok := findLineContaining(act.spec, ref)
			if !ok {
				report.Actions = append(report.Actions, FixAction{
					SpecPath: specRel, Kind: act.problem.Kind, Old: ref, Applied: false,
					Basis: "在文件里找不到含该引用的行，无法机械改写",
				})
				continue
			}
			newLine := strings.ReplaceAll(old, ref, act.rename)
			edits[specRel] = append(edits[specRel], lineEdit{lineNo: line, remove: false, old: old, new: newLine})
			report.Actions = append(report.Actions, FixAction{
				SpecPath: specRel, Line: line, Kind: act.problem.Kind,
				Old: ref, New: act.rename, Applied: true,
				Basis: "git log --follow 找到改名前身，改写为新路径；git 证据：" + evidence,
			})
		case act.kind == "fix-append":
			if !hasGit {
				report.Actions = append(report.Actions, FixAction{
					SpecPath: specRel, Kind: act.problem.Kind,
					Old: ref, Applied: false,
					Basis: "无 git 仓库，降级为只报告",
				})
				continue
			}
			edits[specRel] = append(edits[specRel], lineEdit{appendRef: ref})
			report.Actions = append(report.Actions, FixAction{
				SpecPath: specRel, Kind: act.problem.Kind,
				Old: "", New: ref, Applied: true,
				Basis: "本层规范文件未被 index 收录，无条件追加进清单表（" + evidence + "）",
			})
		}
	}

	// 跳过的（不在自愈范围的问题）逐条进报告，让「没修」也有可见性。
	for _, p := range skipped {
		basis := "不在自愈范围：" + p.Kind + " 只报告不修（" + p.Message + "）"
		if p.Prose {
			basis = "散文链接需手工修：markdown 链接按所在文件目录解析，自动改写的基准是仓库根，" +
				"二者错位会改错行（" + p.Message + "）"
		}
		report.Actions = append(report.Actions, FixAction{
			SpecPath: p.SpecPath, Line: p.Line, Kind: p.Kind,
			Old: p.Ref, Applied: false,
			Basis: basis,
		})
	}

	sort.Slice(report.Actions, func(i, j int) bool {
		if report.Actions[i].SpecPath != report.Actions[j].SpecPath {
			return report.Actions[i].SpecPath < report.Actions[j].SpecPath
		}
		return report.Actions[i].Line < report.Actions[j].Line
	})

	// 应用编辑。逐文件读原始字节、按行改、写回——assert 围栏内容不进入任何
	// 编辑路径（行匹配按整行内容替换，围栏内的行不会被 index-ref / path-ref
	// 的判定命中，因为检查层本来就跳过围栏内 token）。
	changed := []string{}
	for rel, list := range edits {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		content, ok := applySpecEdits(string(raw), list)
		if !ok {
			continue
		}
		// 诚实性回核（req:cli-contract#ipc-payload-contract）：fix-append 的
		// 「已修」在落盘前就写进了报告，而 appendIndexRow 可能找不到落点静默跳过
		// ——落盘后逐条回核，没真正写进去的改判「未修」，不让 FixedCount 虚增。
		for i := range list {
			if list[i].appendRef == "" {
				continue
			}
			want := "](./" + filepath.Base(list[i].appendRef) + ")"
			if !strings.Contains(content, want) {
				for j := range report.Actions {
					a := &report.Actions[j]
					if a.SpecPath == rel && a.Kind == RefKindIndexOrphan && a.Applied && a.New == list[i].appendRef {
						a.Applied = false
						a.Basis = "落盘时找不到清单表落点，未收录；请人工核对 index 清单结构"
					}
				}
				continue
			}
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			return nil, err
		}
		changed = append(changed, rel)
	}
	sort.Strings(changed)

	// 报告输出：逐条 + 汇总。格式跟随 specs --check 的「路径:行 [类型]」列形态。
	for _, a := range report.Actions {
		loc := a.SpecPath
		if a.Line > 0 {
			loc += fmt.Sprintf(":L%d", a.Line)
		}
		if a.Applied {
			newv := a.New
			if newv == "" {
				newv = "(移除该行)"
			}
			fmt.Fprintf(stdout, "[已修] %s  [%s] %s → %s\n  依据: %s\n", loc, a.Kind, a.Old, newv, a.Basis)
		} else {
			fmt.Fprintf(stdout, "[未修] %s  [%s] %s\n  依据: %s\n", loc, a.Kind, a.Old, a.Basis)
		}
	}
	fmt.Fprintf(stdout, "\n自愈汇总：%d 处修复 / %d 处跳过。\n", report.FixedCount(), report.SkippedCount())

	if len(changed) == 0 || !fcfg.AutoCommit || !hasGit {
		if len(changed) > 0 && !fcfg.AutoCommit {
			fmt.Fprintln(stdout, "spec_check.auto_commit: false —— 变更已落盘但未提交，请自行 review 后提交。")
		}
		return report, nil
	}

	// 独立 commit（req: 任务 prd R3/R9）：只 add 本次改动的 spec 文件，
	// 不用 add -A，把用户工作区里的无关脏改动挡在这次 chore 之外。
	n := report.FixedCount()
	msg := fmt.Sprintf("chore(spec): 自愈 %d 处腐化", n)
	addArgs := append([]string{"add", "--"}, changed...)
	if code, _, err := RunGit(addArgs, repoRoot); err != nil || code != 0 {
		return report, fmt.Errorf("git add 自愈文件失败")
	}
	// pathspec 逐个传参：`-- a,b` 会被 git 当成一个叫 "a,b" 的路径，逗号连接
	// 从来不是 pathspec 语法。commit 带显式 pathspec 时，即使工作区里还有
	// 别的已暂存改动，这次提交也只含本清单内的文件。
	commitArgs := append([]string{"commit", "-m", msg, "--"}, changed...)
	code, _, stderr, err := RunGitFull(commitArgs, repoRoot, gitTimeout)
	if err != nil || code != 0 {
		return report, fmt.Errorf("git commit 自愈失败: %s", strings.TrimSpace(stderr))
	}
	// hash 从 rev-parse HEAD 取，不从 commit 的 stdout 解析——后者的首 token 是
	// `[<branch>` 前缀（如 `[main abc1234] ...`），拿它当 hash 曾把 "[main" 写进
	// 报告。commit 已成功，HEAD 就是刚才那笔，二者等价且无解析歧义。
	report.Committed = true
	_, hashOut, _, herr := RunGitFull([]string{"rev-parse", "--short", "HEAD"}, repoRoot, gitTimeout)
	if herr == nil {
		report.CommitHash = strings.TrimSpace(hashOut)
	}
	fmt.Fprintf(stdout, "已提交独立 commit %s %s（可用 git revert 单独回滚）。\n", report.CommitHash, msg)
	return report, nil
}

// lineEdit 是对单个 spec 文件的一处编辑：删行 / 改行 / index 表追加。
type lineEdit struct {
	lineNo    int    // 1 基行号（fix-remove / fix-rewrite）
	remove    bool   // true = 删除该行
	old       string // 该行原文（含前导空白），用于一致性校验
	new       string // 改写后的行（fix-rewrite）
	appendRef string // 非 "" = 向 Guidelines Index 表追加一行（fix-append）
}

// findLineContaining 找 spec 里第一条包含 ref 的非围栏行，返回 1 基行号与行原文。
// 围栏内的代码片段是引用的原文示例，不是活引用，不进编辑路径。
func findLineContaining(sf SpecFile, ref string) (int, string, bool) {
	inFence := false
	for i, raw := range strings.Split(sf.Content, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.Contains(raw, ref) {
			return i + 1, raw, true
		}
	}
	return 0, "", false
}

// findIndexRowToRemove 定位 index 清单里指向 ref 的表行，返回 1 基行号与行原文。
//
// 只在清单表行（`| [` 开头，与 parseIndexRefs / appendIndexRow 同一口径）里找，
// 不扫正文：正文里可能出现同名文件的其它引用（`src/norm.md`、子目录里的
// `./sub/norm.md`），按文件名全文找会删错行。
// 匹配分两轮：先精确——Join(index 目录, 链接目标) == Ref（表里写 `./norm.md`、
// `norm.md`、`sub/x.md` 都归一到仓库相对路径比对）；精确命中不存在才退回按
// base 匹配（容忍解析口径差异），且 base 匹配发生在同目录表格内、误删面已收窄。
func findIndexRowToRemove(sf SpecFile, ref string) (int, string, bool) {
	base := filepath.Base(ref)
	specDir := filepath.Dir(sf.Path)
	inSection := false
	fallback := 0
	var fallbackRaw string
	for i, raw := range strings.Split(sf.Content, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			lower := strings.ToLower(line)
			inSection = strings.Contains(lower, "index") || strings.Contains(lower, "指南") ||
				strings.Contains(lower, "guidelines") || strings.Contains(line, "文件清单")
			continue
		}
		if !inSection || !strings.HasPrefix(line, "| [") {
			continue
		}
		for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
			target := strings.TrimSpace(m[1])
			if filepath.ToSlash(filepath.Join(specDir, target)) == filepath.ToSlash(ref) {
				return i + 1, raw, true
			}
			if fallback == 0 && filepath.Base(target) == base {
				fallback, fallbackRaw = i+1, raw
			}
		}
	}
	if fallback > 0 {
		return fallback, fallbackRaw, true
	}
	return 0, "", false
}

// applySpecEdits 把一组行编辑应用到一个 spec 文件的内容上。
// 返回应用后的全文与是否发生了变化。
func applySpecEdits(content string, edits []lineEdit) (string, bool) {
	lines := strings.Split(content, "\n")
	changed := false

	// 删行 / 改行：行号从大到小应用，前面的编辑不会挪动后面的行号。
	var idxEdits []lineEdit
	var appends []lineEdit
	for _, e := range edits {
		if e.appendRef != "" {
			appends = append(appends, e)
		} else {
			idxEdits = append(idxEdits, e)
		}
	}
	sort.Slice(idxEdits, func(i, j int) bool { return idxEdits[i].lineNo > idxEdits[j].lineNo })
	for _, e := range idxEdits {
		i := e.lineNo - 1
		if i < 0 || i >= len(lines) {
			continue
		}
		if lines[i] != e.old {
			// 行内容与收集时不一致（文件在收集中途被改）：放弃这一处，
			// 不猜。宁可少修一处，不可改错一行。
			continue
		}
		if e.remove {
			lines = append(lines[:i], lines[i+1:]...)
		} else {
			lines[i] = e.new
		}
		changed = true
	}
	content = strings.Join(lines, "\n")

	// index 表追加：插进 Guidelines Index / 文件清单 表的最后一条数据行之后。
	// 没找到表就不动——有清单才判（req:consistency#index-orphan），能走到
	// fix-append 说明解析出过清单，这里找不到只可能是收集与执行之间文件变了。
	for _, e := range appends {
		newContent, ok := appendIndexRow(content, e.appendRef)
		if !ok {
			continue
		}
		content = newContent
		changed = true
	}
	return content, changed
}

// appendIndexRow 向 index 正文清单表的末尾数据行后追加一行。
// 表行以 `| [` 开头（与 parseIndexRefs 的 skipTableRe 同一口径）。
//
// 兜底认表分隔行（`|---|`）：index-ref 先把清单里唯一的数据行删掉后，
// 表只剩表头与分隔行——孤儿追加仍要有落点，否则「修完断链再收孤儿」这个
// 组合场景会静默丢一条修复。
func appendIndexRow(content, ref string) (string, bool) {
	lines := strings.Split(content, "\n")
	inSection := false
	lastRow := -1
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			lower := strings.ToLower(line)
			inSection = strings.Contains(lower, "index") || strings.Contains(lower, "指南") ||
				strings.Contains(lower, "guidelines") || strings.Contains(line, "文件清单")
			continue
		}
		if !inSection {
			continue
		}
		if strings.HasPrefix(line, "| [") {
			lastRow = i
			continue
		}
		// 分隔行：只在还没见到数据行时当锚点（有数据行时数据行更靠后）。
		if lastRow < 0 && strings.HasPrefix(line, "|") && strings.Contains(line, "---") {
			lastRow = i
		}
	}
	if lastRow < 0 {
		return content, false
	}
	name := strings.TrimSuffix(filepath.Base(ref), ".md")
	row := fmt.Sprintf("| [%s](./%s) | (由 specs --fix 自动收录) | To fill |", name, filepath.Base(ref))
	// 插在 lastRow 之后；若紧随其后的是表尾分隔行（不会）或空行，仍插在数据行后。
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:lastRow+1]...)
	out = append(out, row)
	out = append(out, lines[lastRow+1:]...)
	return strings.Join(out, "\n"), true
}
