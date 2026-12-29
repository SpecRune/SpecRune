package specrune

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// req:workflow-surface-consistency#contract 的守护：流程表面之间不许互相矛盾。
//
// req:consistency#breadcrumb-routing 的断言只测 native 一份——「只测一份正是 D1 漏掉的成因」（req:workflow-surface-consistency#guard）。
// 因此本文件把面包屑标准**按模板参数化**施加于每个内置模板，而不是把断言
// 复制成两份：复制的那份迟早只改一份，而没人会注意到哪份没跟。
//
// 另有一类断言是两份模板共有的跨表面契约：共享命令（start / next /
// finish-work）不得硬编码某一模板的 step 编号——那正是 req:workflow-surface-consistency#contract 的核心缺陷，
// 它让另一个模板下的 `[required]` 步骤被静默跳过（`--step` 对不存在的编号
// 返回空串且退出码 0）。

func allTemplates(t *testing.T) []WorkflowTemplate {
	t.Helper()
	tpls := WorkflowTemplates()
	if len(tpls) == 0 {
		t.Fatal("没有内置模板")
	}
	return tpls
}

// templateByID 取单个内置模板；按 ID 点名模板的断言用它，避免位置索引。
func templateByID(t *testing.T, id string) WorkflowTemplate {
	t.Helper()
	for _, tpl := range allTemplates(t) {
		if tpl.ID == id {
			return tpl
		}
	}
	t.Fatalf("没有内置模板 %s", id)
	return WorkflowTemplate{}
}

// skillAsset 读一个技能的 SKILL.md。
//
// 读真实文件而不是编译期副本：要守护的恰恰是**文件内容本身**，它会被装到
// 用户的宿主目录里。流程、闸门与提交边界的唯一正文都在技能，命令侧只做薄
// 指针（10-20 去重、11-21 三平台统一），所以本文件的断言一律读技能，读命令
// 会静默空转。
func skillAsset(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("assets", "skills", name, "SKILL.md"))
	if err != nil {
		t.Fatalf("读技能模板 %s 失败: %v", name, err)
	}
	return string(raw)
}

// TestEveryTemplateMeetsBreadcrumbStandard：req:workflow-surface-consistency#guard 的双向断言。
//
// 判据来自 req:consistency#breadcrumb-routing R1/R2，逐模板施加。`*-inline` 变体
// 不在必查集合里：它们随 dispatch 配置生成，块内容由 dispatch 路由测试与
// breadcrumb 内容测试覆盖；本测试只钉每个模板都必然存在的基础块。
func TestEveryTemplateMeetsBreadcrumbStandard(t *testing.T) {
	// 每块该点名的 skill。
	wantSkill := map[string]string{
		"no_task":     "specrune-brainstorm",
		"planning":    "specrune-brainstorm",
		"in_progress": "specrune-before-dev",
		"completed":   "specrune-update-spec",
	}
	// 三块豁免 step id，各有理由——豁免本身是设计的一部分（req:consistency#breadcrumb-routing 判据 5）。
	exempt := map[string]string{
		"delegated": "纯禁令，不对应 step",
		"no_task":   "Phase 1 之前，没有任务可对应",
		"canceled":  "已出流程，没有下一步可指向",
	}
	// completed 块必须带的判断规则：照字面执行要等于无条件改 spec，
	// 而正文明确禁止——块在教一件正文禁止的事，比没有块更糟。
	wantRule := []string{"Read the target spec", "typo-level changes"}

	stepRe := regexp.MustCompile(`\b[123]\.[1-5]\b`)

	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			blocks := blocksFrom(t, tpl.Content)

			for _, name := range []string{"no_task", "delegated", "planning", "in_progress", "completed", "canceled"} {
				body, ok := blocks[name]
				if !ok {
					t.Errorf("缺 %s 块", name)
					continue
				}
				if n := len(strings.Split(body, "\n")); n > 6 {
					t.Errorf("%s 块 %d 行，超过 6 行上限（逐轮注入，每轮都付成本）：\n%s", name, n, body)
				}
				if skill, ok := wantSkill[name]; ok && !hasNorm(body, skill) {
					t.Errorf("%s 块未点名 %s：\n%s", name, skill, body)
				}
				if _, skip := exempt[name]; skip {
					continue
				}
				if !stepRe.MatchString(body) {
					t.Errorf("%s 块没有 step id，模型无法据此决定调 --step N.N：\n%s", name, body)
				}
				if !hasNorm(body, "specrune context --mode phase --step N.N") {
					t.Errorf("%s 块未给出取 step 全文的命令：\n%s", name, body)
				}
			}

			// Phase 3 的唯一入口：task finish（req:task-lifecycle#terminal-state-done-merge 之后）。
			if !hasNorm(blocks["in_progress"], "specrune task finish") {
				t.Errorf("in_progress 块未点名 task finish（进 Phase 3 的唯一入口）：\n%s", blocks["in_progress"])
			}
			for _, rule := range wantRule {
				if !hasNorm(blocks["completed"], rule) {
					t.Errorf("completed 块丢了判断规则 %q（正文里有，块里必须有）：\n%s", rule, blocks["completed"])
				}
			}
			// canceled 的首要职责是阻止模型对已放弃的任务跑 finish。
			for _, must := range []string{"must not be flipped back to completed",
				"specrune task show", "specrune task start", "specrune task set-status"} {
				if !hasNorm(blocks["canceled"], must) {
					t.Errorf("canceled 块缺 %q：\n%s", must, blocks["canceled"])
				}
			}
			// req:task-workflow#task-start-revives-canceled 后「需要两条命令、任一顺序」是**主动有害**的指引：它把用户
			// 领去执行一条多余的命令。逐模板施加——只查一份正是 D1 漏掉的成因。
			for _, stale := range []string{"you need both", "either order"} {
				if strings.Contains(blocks["canceled"], stale) {
					t.Errorf("canceled 块仍要求两条命令 %q（req:task-workflow#task-start-revives-canceled 后多余且有害）：\n%s", stale, blocks["canceled"])
				}
			}
			// 翻回只改状态，不知道 Phase 内进度：不给 --note 入口，捡回就是
			// 静默从 Phase 起点重走（R3）。
			if !hasNorm(blocks["canceled"], "--note") {
				t.Errorf("canceled 块未提示用 --note 说明进度（req:task-workflow#task-start-revives-canceled R3）：\n%s", blocks["canceled"])
			}
		})
	}
}

// TestInstalledCanceledBlockMatchesTemplates：req:task-workflow#task-start-revives-canceled R4 的双份真值护栏。
//
// 模板与安装副本是两处独立的文本（新建走前者，存量走后者），改一处漏另一处
// 就是两种行为。三份块正文必须逐字一致。
func TestInstalledCanceledBlockMatchesTemplates(t *testing.T) {
	want := blocksFrom(t, DefaultWorkflowMD())["canceled"]
	if want == "" {
		t.Fatal("native 模板缺 canceled 块")
	}
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			if got := blocksFrom(t, tpl.Content)["canceled"]; got != want {
				t.Errorf("模板与 native 的 canceled 块正文不一致：\n got: %q\nwant: %q", got, want)
			}
		})
	}
	if got := installedBlocks(t)["canceled"]; got != want {
		t.Errorf("安装副本 .specrune/workflow.md 的 canceled 块与模板不一致：\n got: %q\nwant: %q", got, want)
	}
}

// headingRe 抓一个 `#### N.M Title` 步骤标题。
var headingRe = regexp.MustCompile(`(?m)^#### (\d)\.(\d+) (.+)$`)

// phaseSteps 收集正文里某一步的所有编号，按出现顺序返回。
//
// 解析失败即测试文件损坏（标题正则保证捕获组是纯数字），直接 Fatal 而不是
// 悄悄跳过——悄悄跳过会让「编号连续」这条断言在模板被改坏时空转。
func phaseSteps(t *testing.T, content string, phase int) []int {
	t.Helper()
	var out []int
	for _, m := range headingRe.FindAllStringSubmatch(content, -1) {
		if m[1] != strconv.Itoa(phase) {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil {
			t.Fatalf("步骤标题 %q 的编号不是数字: %v", m[0], err)
		}
		out = append(out, n)
	}
	return out
}

// TestEveryTemplatePhase3NumberingHasNoHoles：req:workflow-surface-consistency#guard。
//
// native 的 Phase 3 从首版就缺 3.1（它在 tdd 的 3.1/3.2/3.3 基础上插入了一个步骤
// 却没重排）。空洞不报错：`--step 3.1` 返回空串、退出码 0，谁也看不出少了步。
func TestEveryTemplatePhase3NumberingHasNoHoles(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			got := phaseSteps(t, tpl.Content, 3)
			if len(got) == 0 {
				t.Fatal("Phase 3 没有任何步骤标题")
			}
			for i, n := range got {
				if n != i+1 {
					t.Errorf("Phase 3 编号不连续：第 %d 个标题是 3.%d（want 3.%d）。\n"+
						"空洞会让 `--step 3.N` 静默返回空串，相关步骤被跳过且不报错。\n"+
						"实际序列：%v", i+1, n, i+1, got)
				}
			}
		})
	}
}

// stepBodyText 返回某步骤的正文（不含标题行）。
func stepBodyText(t *testing.T, content, id string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	from, to := stepBodyRange(t, lines, id)
	return strings.Join(lines[from:to], "\n")
}

// containsFold 是大小写与折行都不敏感的子串断言：模板与技能对同一概念的大小写
// 写法可以不同，块正文又是硬折行的散文，断言不该因为这两点误报。
func containsFold(body, needle string) bool {
	return strings.Contains(normWS(strings.ToLower(body)), normWS(strings.ToLower(needle)))
}

// TestPhase2ReviewLoopContract 守护 review 闭环的文案契约（req:phase2-review#phase2-review-contract）。
//
// 这个闭环只靠模板与技能文案落地：任一模板丢掉账本、fresh、green 或策略检查点，
// 模型就会退回「check 一次就 task finish」或「三轮仍红就交账本」的旧行为，
// 而代码里没有任何硬闸门会报错。
func TestPhase2ReviewLoopContract(t *testing.T) {
	steps := map[string]struct{ review, fix string }{
		NativeWorkflowID: {review: "2.2", fix: "2.3"},
		"tdd":            {review: "2.4", fix: "2.5"},
	}
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			spec, ok := steps[tpl.ID]
			if !ok {
				t.Fatalf("模板 %s 没有登记 review/fix 步骤；新增模板时同步本测试", tpl.ID)
			}
			review := stepBodyText(t, tpl.Content, spec.review)
			for _, must := range []string{
				"review.md",
				"fresh",
				"green",
				"only permitted write",
				"does not make the round red",
				"no new blocker/major",
				"strategy checkpoint",
				"never ask the user",
				"hard deadlock",
				"never rejected or deferred",
				"Candidate:",
				"Verdict:",
				"append-only",
				"earlier rounds",
				"open",
				"fixed",
				"verified",
				"rejected",
				"deferred",
				"Proof:",
				"fan-out",
				"requirements",
				"engineering",
				"frozen diff",
				"read-only",
				"LensCandidate: green|red",
				"sole writer",
				"single-check",
				"concurrently",
				"assign every existing open/fixed finding to exactly one lead lens",
				"invalidates the round",
				"discard the results",
				"never rescue it with a same-round single check",
				"missing, failed, timed-out or partial lens",
				"retry the missing lens",
				"fall back to one full single check",
			} {
				if !containsFold(review, must) {
					t.Errorf("步骤 %s 正文缺 %q（review 闭环失守）：\n%s", spec.review, must, review)
				}
			}
			if containsFold(review, "The round edited no files") {
				t.Errorf("步骤 %s 正文退回「edited no files」而无账本豁免：\n%s", spec.review, review)
			}
			for _, stale := range []string{"hands the ledger to the user", "needs the user's agreement", "stop and hand the ledger"} {
				if containsFold(review, stale) {
					t.Errorf("步骤 %s 正文仍保留旧人工停点 %q：\n%s", spec.review, stale, review)
				}
			}
			fix := stepBodyText(t, tpl.Content, spec.fix)
			for _, must := range []string{"review.md", "implement", "dispatch.implement", "inline", "does not close", "strategy checkpoint", "never hand the ledger to the user"} {
				if !containsFold(fix, must) {
					t.Errorf("步骤 %s 正文缺 %q（fix 轮契约失守）：\n%s", spec.fix, must, fix)
				}
			}
			for _, stale := range []string{"stop and hand the ledger", "needs the user's agreement"} {
				if containsFold(fix, stale) {
					t.Errorf("步骤 %s 正文仍保留旧人工停点 %q：\n%s", spec.fix, stale, fix)
				}
			}
		})
	}
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, ".specrune", "spec", "phase2-review.md"))
	if err != nil {
		t.Fatalf("读 phase2-review 规范失败: %v", err)
	}
	phase2 := string(raw)
	for _, want := range []string{
		"R8 并行只读 fan-out check",
		"`requirements`",
		"`engineering`",
		"冻结 diff",
		"只读",
		"LensCandidate: green|red",
		"唯一写",
		"直接走单 check",
		"不把两个视角顺序跑一遍冒充并行",
		"该轮无效",
		"不得在同轮改派单 check",
		"不能判绿",
		"重试缺失视角",
		"改派单 check 完成本轮",
	} {
		if !strings.Contains(phase2, want) {
			t.Errorf("phase2-review 规范缺并行只读 check 契约 %q", want)
		}
	}
	for _, stale := range []string{"双轴并行", "Spec/Standards"} {
		if strings.Contains(phase2, stale) {
			t.Errorf("phase2-review 规范仍保留旧双轴非目标文案 %q", stale)
		}
	}
}

// TestPhase2BreadcrumbsCarryReviewLoop 钉住 native 四个、tdd 三个 Phase 2 变体的
// 逐轮文案：fresh check → fix → repeat，green 条件与 task finish。
//
// 只改正文不改面包屑时，逐轮通道仍然把模型送回旧行为——正文要靠 --step 才会被读，
// 而模型可能根本不觉得自己需要读。
func TestPhase2BreadcrumbsCarryReviewLoop(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			blocks := blocksFrom(t, tpl.Content)
			names := []string{"in_progress", "in_progress-inline", "in_progress-check-inline"}
			if tpl.ID == NativeWorkflowID {
				names = append(names, "in_progress-implement-inline")
			}
			for _, name := range names {
				body, ok := blocks[name]
				if !ok {
					t.Errorf("缺 %s 块", name)
					continue
				}
				if n := len(strings.Split(body, "\n")); n > 6 {
					t.Errorf("%s 块 %d 行，超过 6 行上限：\n%s", name, n, body)
				}
				for _, must := range []string{
					"review.md", "fresh", "green", "no new blocker/major",
					"closed", "specrune task finish",
					"never ask the user", "change approach",
				} {
					if !containsFold(body, must) {
						t.Errorf("%s 块缺 %q（review 闭环在逐轮通道里丢了）：\n%s", name, must, body)
					}
				}
			}
		})
	}
}

// citedStepRe 抓面包屑块里对 Phase 3 步骤的引用：`Step 3.2 spec update ...`。
var citedStepRe = regexp.MustCompile(`Step (\d)\.(\d+)`)

// TestBreadcrumbStepIdsResolveInTheirOwnTemplate：req:workflow-surface-consistency#contract R2 的回归护栏。
//
// 编号由**各模板自己的面包屑**提供（per-template），所以每条引用必须在本模板
// 的正文里存在对应标题。R2 改号时改了一处漏一处，或日后有人在正文里插一个步骤
// 却没更新块，块就会把模型指向别的步骤——这与 req:workflow-surface-consistency#contract 修掉的 D3 是同一类缺陷，
// 只是从共享命令搬到了模板内部。
func TestBreadcrumbStepIdsResolveInTheirOwnTemplate(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			blocks := blocksFrom(t, tpl.Content)
			for name, body := range blocks {
				for _, m := range citedStepRe.FindAllStringSubmatch(body, -1) {
					id := m[1] + "." + m[2]
					if !stepIDExists(tpl.Content, id) {
						t.Errorf("%s 块引用了本模板不存在的 step %s：\n%s", name, id, body)
					}
				}
			}
		})
	}
}

func stepIDExists(content, id string) bool {
	for _, m := range headingRe.FindAllStringSubmatch(content, -1) {
		if m[1]+"."+m[2] == id {
			return true
		}
	}
	return false
}

// stepSection 返回某个 step 标题起、到下一个同级或更高级标题前的正文。
func stepSection(content, id string) (string, bool) {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		m := headingRe.FindStringSubmatch(line)
		if m == nil || m[1]+"."+m[2] != id {
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if headingRe.MatchString(lines[j]) || strings.HasPrefix(lines[j], "## ") || strings.HasPrefix(lines[j], "### ") {
				end = j
				break
			}
		}
		return strings.Join(lines[i:end], "\n"), true
	}
	return "", false
}

// TestAutonomousAfterStartContract：激活后自动闭环（req:task-workflow#autonomous-after-start-contract）。
//
// 停点文案是模型停止询问的唯一依据；任何一面把旧句式带回来，自动闭环就在那一面失守。
func TestAutonomousAfterStartContract(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			if !containsFold(tpl.Content, "After activation, run to archive") {
				t.Errorf("模板缺激活后自动闭环原则")
			}
			if !containsFold(tpl.Content, "last confirmation") {
				t.Errorf("模板缺「task start 是最后确认」的说明")
			}
			for _, stale := range []string{"hands the ledger to the user", "needs the user's agreement", "otherwise prompt"} {
				if containsFold(tpl.Content, stale) {
					t.Errorf("模板仍含旧停点 %q", stale)
				}
			}
		})
	}
	skills := map[string]struct {
		want   []string
		stales []string
	}{
		"specrune-review": {
			want:   []string{"strategy checkpoint", "never ask the user", "hard deadlock", "never rejected or deferred"},
			stales: []string{"needs the user's agreement", "hands the ledger to the user", "stop and hand the ledger"},
		},
		"specrune-finish-work": {
			want:   []string{"without asking the user", "do not ask", "session record"},
			stales: []string{"ask once", "and prompt"},
		},
		"specrune-update-spec": {
			want:   []string{"do not prompt", "session record"},
			stales: []string{"stop\n   and prompt"},
		},
		"specrune-brainstorm": {
			want:   []string{"session record"},
			stales: []string{"otherwise only prompt"},
		},
	}
	for name, spec := range skills {
		t.Run(name, func(t *testing.T) {
			body := skillAsset(t, name)
			for _, want := range spec.want {
				if !hasNorm(body, want) {
					t.Errorf("%s 缺自动闭环契约 %q", name, want)
				}
			}
			for _, stale := range spec.stales {
				if hasNorm(body, stale) {
					t.Errorf("%s 仍含旧人工停点 %q", name, stale)
				}
			}
		})
	}
	if !containsFold(installedWorkflowMD(t), "never ask the user") {
		t.Error("安装副本 .specrune/workflow.md 缺自动闭环规则")
	}
}

// TestCompletedBreadcrumbPointsAtSpecUpdateStep：completed 块引用的 step 必须是正文里的
// 「Spec update」步骤。
//
// TestBreadcrumbStepIdsResolveInTheirOwnTemplate 只校验编号在本模板存在，而编号是
// per-template 的：native 正文从 3.1 Debug retrospective 起头，照抄 tdd 的 3.1/3.2/3.3
// 后每条引用都「存在」，却各自错一格——模型按块取 `--step 3.1` 拿到复盘，提升指令落在
// commit 步上，而全部守护仍然绿。
func TestCompletedBreadcrumbPointsAtSpecUpdateStep(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			body := blocksFrom(t, tpl.Content)["completed"]
			m := citedStepRe.FindStringSubmatch(body)
			if m == nil {
				t.Fatalf("completed 块没有 step 引用：\n%s", body)
			}
			id := m[1] + "." + m[2]
			section, ok := stepSection(tpl.Content, id)
			if !ok {
				t.Fatalf("completed 块引用 step %s，本模板正文里没有该标题：\n%s", id, body)
			}
			if !containsFold(section, "Spec update") {
				t.Errorf("completed 块把提升挂在 step %s，但该步骤不是「Spec update」：\n步骤正文：\n%s\n块：\n%s", id, section, body)
			}
		})
	}
}

// TestFinishWorkRecordsBeforeArchive：会话记录必须早于任务归档。
//
// 失效模式是顺序而非内容：记录头要写 `task:`，取值靠活跃任务指针
// （ResolveActiveTaskFull），而 `task archive` 的语义包含清掉指向该任务的
// 会话指针。归档在前 → 指针没了 → 记录写出来 `task:` 为空，而归档提交照常
// 成功、命令退出码 0，没有任何报错。实测：2026-10-08 之后自己写的记录
// `task` 全空，此前迁移来的全有值——切换点正是新收尾顺序落地那天。
//
// 样本集是**按表面类别**枚举的受管文本（见 recapSurfaces）：14b02ad 只改了
// 文本没扩样本集，于是同一类漏法在技能、spec、生成物里各漏一处且全绿，
// 这正是本测试从「三份 finish-work」扩到全表面的原因。
//
// 收尾顺序的正文在 `specrune-finish-work` 技能里；命令已收成薄指针，
// 不再持有步骤（11-21），所以必读样本换成技能，安装副本仍只做可选样本。
func TestFinishWorkRecordsBeforeArchive(t *testing.T) {
	t.Run("技能", func(t *testing.T) {
		assertRecordsBeforeArchive(t, skillAsset(t, "specrune-finish-work"))
	})
	t.Run(".agents 安装副本", func(t *testing.T) {
		assertRecordsBeforeArchive(t, optionalSample(t, ".agents", "skills", "specrune-finish-work", "SKILL.md"))
	})
}

// assertRecordsBeforeArchive 是顺序不变量本身：record 下标必须小于 archive。
//
// 命令有两种写法：一条命令（`specrune session record` / `specrune task archive`）
// 或它提交的 chore 标题（`chore: record session` / `chore(task): archive …`）。
// 两种都接受，取先出现者——否则 spec 段落用 chore 写法时会被判成「找不到命令」。
//
// 只在调用方已把文本收窄到「确实在描述收尾顺序」的范围内时才适用——
// 全仓 grep 会把「归档清指针」这类**解释性讨论**误判成顺序声明。
func assertRecordsBeforeArchive(t *testing.T, body string) {
	t.Helper()
	record := firstIndex(body, "specrune session record", "chore: record session")
	archive := firstIndex(body, "specrune task archive", "chore(task): archive")
	if record < 0 || archive < 0 {
		t.Fatalf("找不到两条命令（record=%d archive=%d）:\n%s", record, archive, body)
	}
	if record > archive {
		t.Errorf("归档排在记录之前：archive@%d 早于 record@%d。\n"+
			"归档清掉指向该任务的会话指针，记录写入时已解析不到活跃任务，"+
			"落盘的 `task:` 恒为空且命令仍退出码 0。", archive, record)
	}
}

// firstIndex 返回 needles 中最先出现者的下标；全不出现返回 -1。
func firstIndex(body string, needles ...string) int {
	best := -1
	for _, n := range needles {
		if i := strings.Index(body, n); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	return best
}

// readRepoFileOrEmpty 读仓库根相对的文件；不存在时返回空串，由调用方决定是跳过还是判红。
//
// 不与「跳过」合并：跳过是对单个子测试的处置，而「样本集体消失」必须是红——
// 全部样本都缺席时，逐个 t.Skip 会让整个守护静默变绿，守护看起来还在、实际
// 从未跑过。空串让调用方保留这个区分。
func readRepoFileOrEmpty(parts ...string) (string, bool) {
	rel := filepath.Join(append([]string{"..", "..", ".."}, parts...)...)
	raw, err := os.ReadFile(rel)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

// requireSample 取一个样本；缺失即红（该样本是收尾顺序守护的必读面）。
func requireSample(t *testing.T, parts ...string) string {
	t.Helper()
	body, ok := readRepoFileOrEmpty(parts...)
	if !ok {
		t.Fatalf("收尾顺序守护的必读样本 %s 不存在：它一旦缺席，本守护就什么都验证不了。"+
			"若这是有意裁掉的表面，请同批删掉这里的断言，而不是让它静默跳过。",
			filepath.Join(parts...))
	}
	return body
}

// optionalSample 取一个安装副本；缺失时跳过本子测试。
//
// 只有**安装副本**走这条路：worktree 与浅检出里 `.agents/` 确实可能不存在，
// 那是环境的限制而非回归。assets 侧（真相源）一律走 requireSample。
func optionalSample(t *testing.T, parts ...string) string {
	t.Helper()
	body, ok := readRepoFileOrEmpty(parts...)
	if !ok {
		t.Skipf("安装副本 %s 不存在，跳过：本检出未安装该平台", filepath.Join(parts...))
	}
	return body
}

// recapParagraph 从 spec 文本里切出「收尾顺序」那一段：从含 `chore: record
// session` 与 `chore(task): archive` 的行起，到下一个列表项之前。
//
// 不能对全文取下标：quality-guidelines 里 `task archive` 在分支纪律、
// 任务生命周期等多处作为**讨论**出现，全文下标比的是别的段落。切段后比序，
// 把 record 挪到 archive 之后仍会变红（同一段落内两者都在），而讨论性文字
// 不会混进来。
func recapParagraph(t *testing.T, body string, from int) string {
	t.Helper()
	lines := strings.Split(body, "\n")
	if from >= len(lines) {
		t.Fatalf("段落起始行 %d 越界（共 %d 行）", from, len(lines))
	}
	end := from + 1
	for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "- **") {
		end++
	}
	return strings.Join(lines[from:end], "\n")
}

// recapFencedBlock 从 headingAt 那行起，取出第一个围栏代码块（```…```）的正文。
//
// 与 recapParagraph 同因：joiner PRD 在别处用散文提过 `specrune session record`，
// 只有 Completion 的代码块才是「照着敲」的顺序声明，判序必须落在这个块上。
func recapFencedBlock(t *testing.T, body string, headingAt int) string {
	t.Helper()
	lines := strings.Split(body, "\n")
	if headingAt >= len(lines) {
		t.Fatalf("段落起始行 %d 越界（共 %d 行）", headingAt, len(lines))
	}
	open := -1
	for i := headingAt; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
			open = i
			break
		}
	}
	if open < 0 {
		t.Fatalf("从第 %d 行起找不到围栏代码块", headingAt)
	}
	for i := open + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
			return strings.Join(lines[open+1:i], "\n")
		}
	}
	t.Fatalf("围栏代码块未闭合（起始行 %d）", open+1)
	return ""
}

// TestRecapOrderAcrossSurfaces：收尾顺序在全部受管文本里一致（req:workflow-surface-consistency#contract）。
//
// 覆盖四类表面：finish-work 三份（回归）、next 技能与它的 .agents 副本、
// 项目 spec 的收尾段落、init 生成的 joiner PRD。check 技能走另一分支——
// 它只把读者交回 finish-work，不列顺序，不该被逼着抄一遍命令序列。
func TestRecapOrderAcrossSurfaces(t *testing.T) {
	t.Run("quality-guidelines", func(t *testing.T) {
		body := requireSample(t, ".specrune", "spec", "guides", "quality-guidelines.md")
		// 定位「**顺序**」这一条：它给出 record → archive 的提交序，是该段唯一的顺序声明。
		// 命令名可能换行到下一行，所以先按行合并整段再判序（recapParagraph 负责）。
		lines := strings.Split(body, "\n")
		start := -1
		for i, line := range lines {
			if strings.Contains(line, "**顺序**") {
				start = i
				break
			}
		}
		if start < 0 {
			t.Fatalf("quality-guidelines 找不到收尾顺序那一条（需含 %q）", "**顺序**")
		}
		assertRecordsBeforeArchive(t, recapParagraph(t, body, start))
	})
	t.Run("joiner PRD", func(t *testing.T) {
		// 必须切到 Completion 段再判序：PRD 别处有「…`specrune session record` writes the
		// session record at the end」这句机制介绍，全文取下标会先命中它，于是
		// Completion 段里把 archive 挪到 record 之前也照样绿——本任务实施时实测到的盲区。
		body := joinerPRDContent("joiner")
		start := -1
		for i, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "## Completion") {
				start = i
				break
			}
		}
		if start < 0 {
			t.Fatal("joiner PRD 缺 ## Completion 段")
		}
		assertRecordsBeforeArchive(t, recapFencedBlock(t, body, start))
	})
	t.Run("check 技能交回 finish-work", func(t *testing.T) {
		for label, body := range map[string]string{
			"assets":  skillAsset(t, "specrune-review"),
			".agents": optionalSample(t, ".agents", "skills", "specrune-review", "SKILL.md"),
		} {
			if !strings.Contains(body, "specrune-finish-work") {
				t.Errorf("%s 的 check 技能没有把读者交回 specrune-finish-work（检查通过后无收尾入口）：\n%s", label, body)
			}
		}
	})
}

// TestFinishWorkExplainsRecordBeforeArchive：说明段是这道顺序的回归护栏。
//
// 没有它，读者会照直觉把 archive 挪回前面（那确实是更常见的收尾顺序）。
func TestFinishWorkExplainsRecordBeforeArchive(t *testing.T) {
	body := skillAsset(t, "specrune-finish-work")
	for _, must := range []string{"Record before archiving", "session pointers"} {
		if !hasNorm(body, must) {
			t.Errorf("specrune-finish-work 技能缺顺序理由 %q：\n%s", must, body)
		}
	}
}

// TestSharedCommandsDoNotHardcodeStepNumbers：req:workflow-surface-consistency#contract R3 —— 本任务的核心护栏。
//
// 回归的形态是**粗体绑定**（`→ step **3.3**`），不是说明文字：说明段必须举例
// 为什么去编号（native 与 tdd 的编号不同），否则读者无从理解这个反直觉的设计。
// 因此断言收窄到绑定式，不写成「全文不含 N.N」。
func TestSharedCommandsDoNotHardcodeStepNumbers(t *testing.T) {
	bindingRe := regexp.MustCompile(`→\s*step \*\*\d+\.\d+\*\*`)
	// 共享入口的正文现在只在技能里：start / next 归 `specrune-next`，
	// finish-work 归 `specrune-finish-work`。命令是薄指针，读命令会静默空转。
	for _, skill := range []string{"specrune-next", "specrune-finish-work"} {
		t.Run(skill, func(t *testing.T) {
			body := skillAsset(t, skill)
			if m := bindingRe.FindString(body); m != "" {
				t.Errorf("%s 含硬编码 step 绑定 %q：共享入口对每个模板都成立，"+
					"编号由各模板自己的面包屑提供。编号会指向别的模板的步骤，且静默生效"+
					"（`--step` 对不存在的编号返回空串、退出码 0）。", skill, m)
			}
		})
	}
}

// TestNextExplainsWhyNumbersAreAbsent：req:workflow-surface-consistency#contract R3 的说明段。
//
// 没有这段，读者会把「这里不写编号」当成疏漏，顺手补回去——而这正是回归的
// 触发路径。断言它指向 per-turn breadcrumb（编号的实际来源）。
//
// 读技能源码而非命令正文：路由（含这段说明）的唯一权威在 `specrune-next`
// 技能，命令侧只指路（10-20-continue-routing-dedupe）。
func TestNextExplainsWhyNumbersAreAbsent(t *testing.T) {
	body := skillAsset(t, "specrune-next")
	for _, must := range []string{"per-turn breadcrumb", "tdd", "native"} {
		if !strings.Contains(strings.ToLower(body), strings.ToLower(must)) {
			t.Errorf("specrune-next 的去编号说明缺 %q（说明段是回归护栏的一部分）：\n%s", must, body)
		}
	}
}

// TestSharedEntriesAreWorkflowOnly：入口只负责加载项目 workflow，不携带本仓库的路由表。
//
// 入口资产会被复制到外部项目；如果这里重新出现 native/tdd 的状态表，用户修改
// workflow.md 后仍会被旧规则路由。固定步骤绑定是另一个同样危险的形态：不存在的
// step 会被 CLI 静默接受。
func TestSharedEntriesAreWorkflowOnly(t *testing.T) {
	t.Run("specrune-next skill", func(t *testing.T) {
		assertGenericEntry(t, "specrune-next skill", skillAsset(t, "specrune-next"))
	})
	t.Run(".agents 安装副本", func(t *testing.T) {
		assertGenericEntry(t, ".agents 安装副本", optionalSample(t, ".agents", "skills", "specrune-next", "SKILL.md"))
	})
}

func assertGenericEntry(t *testing.T, name, body string) {
	t.Helper()
	if !hasNorm(body, ".specrune/workflow.md") {
		t.Errorf("%s 未指向项目 workflow.md：\n%s", name, body)
	}
	if strings.Contains(body, "| `planning`, no `prd.md` |") ||
		strings.Contains(body, "| `in_progress`, not started |") {
		t.Errorf("%s 携带固定状态路由表：\n%s", name, body)
	}
	if regexp.MustCompile(`→\s*step \*\*\d+\.\d+\*\*`).MatchString(body) {
		t.Errorf("%s 携带固定 step 绑定：\n%s", name, body)
	}
}

// TestSharedEntryGuardCatchesRealDrift：真实缺陷反例。
// 把 native 入口的路由表或固定 step 绑定抄回共享入口时，守护必须变红，不能只测
// 当前样本文本而永远通过。
func TestSharedEntryGuardCatchesRealDrift(t *testing.T) {
	for _, bad := range []string{
		".specrune/workflow.md\n| `planning`, no `prd.md` | requirement exploration |",
		".specrune/workflow.md\n→ step **3.3**",
	} {
		if sharedEntryDrift(bad) == "" {
			t.Errorf("缺陷反例未被识别：%q", bad)
		}
	}
}

func sharedEntryDrift(body string) string {
	if strings.Contains(body, "| `planning`, no `prd.md` |") {
		return "fixed state route"
	}
	if regexp.MustCompile(`→\s*step \*\*\d+\.\d+\*\*`).MatchString(body) {
		return "fixed step binding"
	}
	return ""
}

// TestLiveSurfacesDropContinueName 是 10-28 更名的回归断言：活资产与安装副本里
// 不再出现 `specrune-continue`。历史面（归档、会话、备份、退役技能正文）刻意不扫。
//
// 枚举活目录而不是逐个写死文件名：新增一条命令或一份平台副本时，漏改旧名的
// 症状是「用户敲到的还是旧手势」，而列举式断言不会自动覆盖新落位。
func TestLiveSurfacesDropContinueName(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	dirs := []string{
		filepath.Join(root, "core", "internal", "specrune", "assets"),
		filepath.Join(root, ".agents", "skills"),
		filepath.Join(root, "plugins"),
	}
	var files []string

	checked := 0
	seen := map[string]bool{}
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || seen[p] {
				return nil
			}
			seen[p] = true
			files = append(files, p)
			return nil
		})
	}
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		checked++
		if strings.Contains(string(raw), "specrune-continue") {
			rel, relErr := filepath.Rel(root, p)
			if relErr != nil {
				rel = p
			}
			t.Errorf("活资产 %s 仍含 `specrune-continue`：改名后只留 specrune-next，旧名不留别名",
				filepath.ToSlash(rel))
		}
	}
	if checked == 0 {
		t.Fatal("一个活资产都没读到——扫描锚点失效，本守护空转")
	}
}

// citedSeqRe 抓说明段里成串引用的 Phase 3 编号：`3.1/3.2/3.3`。
var citedSeqRe = regexp.MustCompile(`\b[123]\.\d(?:/[123]\.\d)+\b`)

// TestSharedCommandsCiteOnlyRealStepNumbering：说明段引用的编号必须是真的。
//
// 为什么单独一条：`TestNextExplainsWhyNumbersAreAbsent` 只断言「提到了 tdd 与
// native」，于是**编号本身写错了也照样绿**。而 R2 恰好把 native 从 `3.2–3.5` 重编
// 为 `3.1–3.4`——当时的命令说明段仍写着旧编号（`3.2/3.3/3.4/3.5`），并因此
// 把「路由表里的编号」论证成了一组**不存在的编号**。
//
// 这正是本任务自己修的那类缺陷，只是搬到了说明文字里：说明段举例是为了让读者
// 相信「编号因模板而异」，举例举错就变成误导。断言收窄到「出现的每串编号都必须
// 等于某个模板真实的 Phase 3 序列」——不关心措辞，只关心没有虚构的编号。
func TestSharedCommandsCiteOnlyRealStepNumbering(t *testing.T) {
	// 收集每个模板真实的 Phase 3 序列，形如 "3.1/3.2/3.3"。
	real := map[string]bool{}
	for _, tpl := range allTemplates(t) {
		nums := phaseSteps(t, tpl.Content, 3)
		parts := make([]string, 0, len(nums))
		for _, n := range nums {
			parts = append(parts, fmt.Sprintf("3.%d", n))
		}
		real[strings.Join(parts, "/")] = true
	}

	// 说明段只在 `specrune-next` 技能里（命令是薄指针，读命令会静默空转）。
	t.Run("specrune-next", func(t *testing.T) {
		body := skillAsset(t, "specrune-next")
		for _, cited := range citedSeqRe.FindAllString(body, -1) {
			if !real[cited] {
				t.Errorf("specrune-next 引用了不存在的编号序列 %q。\n"+
					"各模板真实的 Phase 3 序列：%v。\n"+
					"说明段举例是为了论证「编号因模板而异」，举例本身写错就成了误导——"+
					"R2 改号后说明段没跟上，正是本任务自己修的那类缺陷。",
					cited, real)
			}
		}
	})
}

// TestNextSkillHasNoDeadReferences：req:workflow-surface-consistency#contract R4。
//
// `:93` 原本指向 workflow.md 里不存在的 anti-rationalization 小节，而它是整张
// skill 路由表的**页脚**——一处死链污染 5/5 skill 的可信度。`:34` 原本声称
// `--mode phase` 给「step list」，而 PhaseIndex 输出段内 `####` 数为 0。
func TestNextSkillHasNoDeadReferences(t *testing.T) {
	// 路由正文的唯一权威是 `specrune-next` 技能：命令收成薄指针后，死链只可能
	// 出现在这里。`start` 与 `next` 共用它，所以这条同时覆盖两个入口。
	body := skillAsset(t, "specrune-next")
	for _, banned := range []string{"anti-rationalization", "step list"} {
		if strings.Contains(strings.ToLower(body), banned) {
			t.Errorf("specrune-next 仍含 %q（死链 / 半死引用）：\n%s", banned, body)
		}
	}
}

// TestConfirmationGateLivesInTruthLayer：req:workflow-surface-consistency#contract R6。
//
// 「激活前先问用户确认」此前只活在 next.md（原名 continue.md），只读 breadcrumb + workflow.md 的
// AI 永远学不到。门槛必须在**两份模板**的真值层里。
func TestConfirmationGateLivesInTruthLayer(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			if !strings.Contains(tpl.Content, "Ask the user before running") {
				t.Errorf("模板缺「激活前先问用户确认」门槛（req:workflow-surface-consistency#contract R6）")
			}
		})
	}
	// 安装副本与 native 模板逐字一致（req:consistency#breadcrumb-routing R7 的双份真值），门槛自然也在。
	if !strings.Contains(installedWorkflowMD(t), "Ask the user before running") {
		t.Error("安装副本 .specrune/workflow.md 缺确认门槛")
	}
}

// TestOverclaimedBehaviorIsNowStatedAccurately：req:workflow-surface-consistency#contract R7。
//
// 两条失实描述。初稿的判断依据是二手观察，实施时读一手代码后**两条前提都错**
// （`task create` 确实绑、archive 确实翻状态），详见 req:workflow-surface-consistency#background。
// 这里钉的是**纠正后**的事实：绑定是尽力而为；`canceled` 归档保持原状态。
func TestOverclaimedBehaviorIsNowStatedAccurately(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			if strings.Contains(tpl.Content, "activates it for this session") {
				t.Errorf("模板仍声称建任务必然绑定会话（裸 shell 无会话身份时不绑）：\n%s", tpl.Content)
			}
			if !strings.Contains(tpl.Content, "no session identity") {
				t.Error("模板未写明绑定在无会话身份时静默降级")
			}
			// 归档描述必须带 canceled 例外，否则等于教人把「放弃」改写成「完成」。
			//
			// 比较前剥掉反引号：native 的正文用 `canceled` 这样的行内代码，
			// 而 tdd 模板是 Go 原始字符串、**一个反引号都不能有**（文件头
			// 明写这条约束）。断言若写死反引号，就等于逼 tdd 违反它的字符串
			// 约束——断言不能反过来给实现设障。
			if !strings.Contains(strings.ReplaceAll(tpl.Content, "`", ""), "canceled task keeps its status") {
				t.Error("模板的归档描述缺 canceled 例外")
			}
		})
	}
}

// TestTemplatesCarryUserPriorityAndDestructiveGate：用户指令优先与破坏性操作确认
// 必须落在两份模板的真值层，安装副本同步；未验证报告与记忆优先级各在其技能正文里。
func TestTemplatesCarryUserPriorityAndDestructiveGate(t *testing.T) {
	want := []string{
		"User instructions win; conflicts get surfaced.",
		"Destructive actions are confirmed.",
	}
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			for _, phrase := range want {
				if !strings.Contains(tpl.Content, phrase) {
					t.Errorf("模板 %s 缺原则 %q", tpl.ID, phrase)
				}
			}
		})
	}
	for _, phrase := range want {
		if !strings.Contains(installedWorkflowMD(t), phrase) {
			t.Errorf("安装副本 .specrune/workflow.md 缺原则 %q", phrase)
		}
	}
	if !strings.Contains(skillAsset(t, "specrune-finish-work"), "unverified criterion is recorded as") {
		t.Error("specrune-finish-work 缺「未验证要写明原因」的规则")
	}
	recall := requireSample(t, "core", "internal", "specrune", "assets", "skills", "specrune-update-spec", "references", "recall.md")
	if !strings.Contains(recall, "Project files outrank memory") {
		t.Error("recall.md 缺「项目文件优先于记忆」的规则")
	}
}

func installedWorkflowMD(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".specrune", "workflow.md"))
	if err != nil {
		t.Fatalf("读安装副本失败: %v", err)
	}
	return string(raw)
}
