package trellis

// 归档回写决策到 `decisions/` 分区（上游 #597 / req:task-workflow#decision-writeback）的用例。
//
// 本文件锁的是**不会报错的出错方式**：抽取器无输入时静默零产出、层推断把
// 规范树外的条目（`research/*.md`、任务 `prd.md`、历史期的 `docs/需求规格.md`）
// 当成 spec 引用、 decisions 文件进了工作区却没进提交、回写失败把归档卡死。
// 它们都不抛异常。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// initGitRepo 建一个可提交的仓库。自动提交默认开启（DefaultSessionAutoCommit），
// 所以留痕路径必须真的走 git 才能验到「新文件没留在工作区」。
func initGitRepo(t *testing.T, root string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"config", "commit.gpgsign", "false"},
		{"add", "-A"},
		{"commit", "-q", "-m", "init"},
	} {
		if code, out, err := RunGit(args, root); err != nil || code != 0 {
			t.Fatalf("git %v 失败: code=%d err=%v out=%s", args, code, err, out)
		}
	}
}

// newDecisionRepo 造一个带 git 的最小 trellis 项目。
func newDecisionRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, DirWorkflow, FileWorkflowMD), DefaultWorkflowMD())
	initGitRepo(t, root)
	return root
}

// writeDecisionTask 写一个任务，返回任务目录。
func writeDecisionTask(t *testing.T, root, name, design, implementJL string) string {
	t.Helper()
	dir := filepath.Join(TasksDir(root), name)
	writeFile(t, filepath.Join(dir, FileTaskJSON),
		`{"title":"留痕","description":"d","status":"planning"}`)
	if design != "" {
		writeFile(t, filepath.Join(dir, FileDesign), design)
	}
	if implementJL != "" {
		writeFile(t, filepath.Join(dir, FileImplementJL), implementJL)
	}
	return dir
}

const designWithBoth = "# design\n\n## 1. 边界\n\n背景章节不该被搬进规范树。\n\n" +
	"## 决策\n\n用 decisions/ 分区，不复活 notes。\n\n" +
	"## 备选方案\n\n| 方案 | 否决理由 |\n|---|---|\n| 只做 C 不做 B | 抽取器无输入 |\n"

// ---------------------------------------------------------------------------
// C1 提取器
// ---------------------------------------------------------------------------

func TestExtractDecision(t *testing.T) {
	root := t.TempDir()

	cases := []struct {
		name    string
		design  string
		wantOK  bool
		wantDec string
		wantAlt string
	}{
		{"决策段与备选段都在", designWithBoth, true, "用 decisions/ 分区", "| 方案 | 否决理由 |"},
		{"只有备选段也不阻断", "# design\n\n## 备选方案\n\n否决了 B。\n", true, "", "否决了 B。"},
		{"章节编号与英文别名", "# design\n\n## 6. Alternatives Considered\n\nRejected B.\n", true, "", "Rejected B."},
		{"没有备选段", "# design\n\n## 1. 权衡\n\n当年的取舍。\n", false, "", ""},
		{"没有 design.md", "", false, "", ""},
		{"备选章节为空", "# design\n\n## 备选方案\n\n\n", false, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(root, strings.ReplaceAll(c.name, "/", "_"))
			if c.design != "" {
				writeFile(t, filepath.Join(dir, FileDesign), c.design)
			}
			dec, alt, ok := extractDecision(dir)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v", ok, c.wantOK)
			}
			if ok {
				if !strings.Contains(alt, c.wantAlt) {
					t.Errorf("备选段 = %q, want 含 %q", alt, c.wantAlt)
				}
				if c.wantDec != "" && !strings.Contains(dec, c.wantDec) {
					t.Errorf("决策段 = %q, want 含 %q", dec, c.wantDec)
				}
			}
		})
	}
}

// 背景章节不该被搬进规范树：整篇搬进去会污染它，而下一个会话要的是
// 「为什么不是别的做法」，那才是留痕的目的。
func TestExtractDecisionSkipsBackgroundSections(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "t")
	writeFile(t, filepath.Join(dir, FileDesign), designWithBoth)
	dec, alt, ok := extractDecision(dir)
	if !ok {
		t.Fatalf("应抽取成功")
	}
	if strings.Contains(dec+alt, "背景章节") {
		t.Errorf("抽取器把非决策章节也搬了进来: %q / %q", dec, alt)
	}
}

// ---------------------------------------------------------------------------
// C2 层推断
// ---------------------------------------------------------------------------

func TestInferLayer(t *testing.T) {
	cases := []struct {
		name      string
		implement string
		check     string
		wantLayer string
		wantOK    bool
	}{
		{
			name:      "backend 占多数",
			implement: `{"file":".specrune/spec/backend/disk-format.md","reason":"a"}` + "\n" + `{"file":".specrune/spec/backend/storage-guidelines.md","reason":"b"}`,
			check:     `{"file":".specrune/spec/backend/error-handling.md","reason":"c"}`,
			wantLayer: "backend", wantOK: true,
		},
		{
			// 权威层（requirements/）自 2026-10-10 起在规范树内，与 backend 一视同仁参与
			// 计数（本任务 design.md 决策五）：显式钉住这条定义性后果，防止后续被当特例改掉。
			name:      "requirements 层参与层推断",
			implement: `{"file":".specrune/spec/requirements/consistency.md","reason":"a"}` + "\n" + `{"file":".specrune/spec/requirements/index.md","reason":"b"}`,
			wantLayer: "requirements", wantOK: true,
		},
		{
			// 并列取字典序首，保证两次运行产出一致、diff 干净。
			name:      "并列取字典序首",
			implement: `{"file":".specrune/spec/backend/x.md","reason":"a"}`,
			check:     `{"file":".specrune/spec/api/y.md","reason":"b"}`,
			wantLayer: "api", wantOK: true,
		},
		{
			// 四类异质 file 取值都不该被算成 spec 引用。
			name: "四类异质取值都不算 spec 引用",
			implement: `{"file":"docs/需求规格.md","reason":"a"}` + "\n" +
				`{"file":".specrune/tasks/10-05-x/research/01-note.md","reason":"b"}` + "\n" +
				`{"file":".specrune/tasks/10-05-x/prd.md","reason":"c"}` + "\n" +
				`{"file":"core/internal/trellis/store.go","reason":"d"}`,
			wantOK: false,
		},
		{
			name:      "种子行不算条目",
			implement: `{"_example":{"file":".specrune/spec/backend/x.md"}}`,
			wantOK:    false,
		},
		{
			name:      "只指向目录不算引用",
			implement: `{"file":".specrune/spec/backend","reason":"a"}`,
			wantOK:    false,
		},
		{
			// ContainsContextEntry 的归一化是不对称的（清单侧不裁空白），
			// 照抄那个形态会漏配带尾随空白的条目。
			name:      "条目带尾随空白仍能命中",
			implement: "{\"file\":\"  .specrune/spec/backend/disk-format.md  \",\"reason\":\"a\"}\n",
			wantLayer: "backend", wantOK: true,
		},
		{name: "两个清单都不存在", wantOK: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "t")
			if c.implement != "" {
				writeFile(t, filepath.Join(dir, FileImplementJL), c.implement)
			}
			if c.check != "" {
				writeFile(t, filepath.Join(dir, FileCheckJL), c.check)
			}
			layer, ok := inferLayer(dir)
			if ok != c.wantOK {
				t.Fatalf("ok = %v (layer=%q), want %v", ok, layer, c.wantOK)
			}
			if ok && layer != c.wantLayer {
				t.Errorf("layer = %q, want %q", layer, c.wantLayer)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// C3 / C4 ArchiveTask 级
// ---------------------------------------------------------------------------

func TestArchiveTaskWritesDecisionRecord(t *testing.T) {
	root := newDecisionRepo(t)
	writeDecisionTask(t, root, "10-05-writeback", designWithBoth,
		`{"file":".specrune/spec/backend/disk-format.md","reason":"a"}`)

	res, err := ArchiveTask(root, ArchiveParams{Ref: "10-05-writeback"})
	if err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("不该有告警，实际: %v", res.Warnings)
	}

	// 落点：.specrune/spec/decisions/<slug>-<YYYY-MM-DD>.md（跨层分区，不带层段）
	want := filepath.Join(SpecDir(root, ""), "decisions", "10-05-writeback-"+Today()+".md")
	raw, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("决策文件未生成 %s: %v", want, err)
	}
	body := string(raw)
	for _, want := range []string{"用 decisions/ 分区", "只做 C 不做 B", "10-05-writeback"} {
		if !strings.Contains(body, want) {
			t.Errorf("决策文件缺 %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "背景章节") {
		t.Errorf("决策文件混进了非决策章节:\n%s", body)
	}
	// 不得创建 index.md：一旦创建就会被解析成 Guidelines Index 表。
	if _, err := os.Stat(filepath.Join(SpecDir(root, ""), "decisions", "index.md")); err == nil {
		t.Errorf("不应创建 decisions/index.md")
	}
	// 它必须被 specs 收录（WalkDir 递归不限层数，无需注册），且标题可读、
	// 没有 frontmatter（生成文件不该以权威规范的身份被 glob 注入）。
	sf := LoadSpecFile(root, want)
	if sf.HasFrontmatter {
		t.Errorf("决策文件不应带 frontmatter")
	}
	if sf.Title == "" {
		t.Errorf("决策文件缺少一级标题，specrune specs 会显示 (无标题)")
	}
	found := false
	for _, sf := range ListSpecs(root, nil, "") {
		if sf.Path == ".specrune/spec/decisions/10-05-writeback-"+Today()+".md" {
			found = true
			// 4 段路径（`.specrune/spec/decisions/x.md`）解出 Layer=""：分区名不是层。
			if sf.Layer != "" {
				t.Errorf("Layer = %q, want 空（跨层分区）", sf.Layer)
			}
			if sf.IsIndex {
				t.Errorf("decisions 文件不该被当成 index")
			}
		}
	}
	if !found {
		t.Errorf("specrune specs 未能列出决策文件")
	}

	// C4：新文件必须随归档一起提交，不留在工作区。
	if !res.Committed {
		t.Fatalf("自动提交未发生（Warnings: %v）", res.Warnings)
	}
	code, out, err := RunGit([]string{"status", "--porcelain", "--", filepath.ToSlash(want)}, root)
	if err != nil || code != 0 {
		t.Fatalf("git status: %v %s", err, out)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("决策文件仍留在工作区（未进提交）: %s", out)
	}
}

// 反例：没有备选段 → 零文件 + 一条告警，但**归档仍然成功**（req:task-workflow#decision-writeback D4）。
//
// 归档是更重要的动作；摘要写不进去不该把任务卡在活跃态。
func TestArchiveTaskWithoutAlternativesStillArchives(t *testing.T) {
	root := newDecisionRepo(t)
	dir := writeDecisionTask(t, root, "10-05-noalt",
		"# design\n\n## 1. 权衡\n\n当年的取舍。\n", "")

	res, err := ArchiveTask(root, ArchiveParams{Ref: "10-05-noalt", NoCommit: true})
	if err != nil {
		t.Fatalf("归档不应因缺备选段而失败: %v", err)
	}
	if len(res.Warnings) != 1 {
		t.Errorf("应有 1 条告警，实际 %d 条: %v", len(res.Warnings), res.Warnings)
	} else if !strings.Contains(res.Warnings[0], "备选方案") {
		t.Errorf("告警未说明缺备选方案: %v", res.Warnings[0])
	}
	if _, serr := os.Stat(ArchiveDestinationFor(dir)); serr != nil {
		t.Errorf("任务未移入 archive/: %v", serr)
	}
	if _, serr := os.Stat(filepath.Join(SpecDir(root, ""), "decisions")); serr == nil {
		t.Errorf("无备选段时不应生成 decisions 文件")
	}
}

// 层推断零命中 → 降级落点 + 告警，**不猜层**。
//
// 这个用例刻意**不**设 NoCommit：降级路径带告警，而带告警的产出同样必须进提交。
// 曾经这里是 NoCommit: true，于是「降级 + 提交」这个交叉格子零覆盖——调用点把
// 「有告警」当成「没有产出文件」，降级时文件永远留在工作区，全套测试照样全绿。
func TestArchiveTaskDegradesWhenNoSpecEntries(t *testing.T) {
	root := newDecisionRepo(t)
	writeDecisionTask(t, root, "10-05-nolayer", designWithBoth,
		`{"file":"docs/需求规格.md","reason":"a"}`)

	res, err := ArchiveTask(root, ArchiveParams{Ref: "10-05-nolayer"})
	if err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "没有 .specrune/spec/ 条目") {
		t.Errorf("应有降级告警，实际: %v", res.Warnings)
	}
	// 降级落点不声称任何层。
	want := filepath.Join(SpecDir(root, ""), "decisions", "10-05-nolayer-"+Today()+".md")
	raw, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("降级决策文件未生成 %s: %v", want, err)
	}
	if !strings.Contains(string(raw), "归属层：未归属") {
		t.Errorf("降级文件未诚实标注未归属:\n%s", raw)
	}
	// 关键断言：带告警 ≠ 没有产出。降级文件同样必须随归档提交，否则它只是留在
	// 工作区的一份草稿——正是本用例原来漏掉的那条路径。
	if !res.Committed {
		t.Fatalf("降级路径的自动提交未发生（Warnings: %v）", res.Warnings)
	}
	code, out, err := RunGit([]string{"status", "--porcelain", "--", filepath.ToSlash(want)}, root)
	if err != nil || code != 0 {
		t.Fatalf("git status: %v %s", err, out)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("降级决策文件仍留在工作区（未进提交）: %s", out)
	}
}

// task.json 坏掉 / 缺失的任务**仍然要留痕**。
//
// 「task.json 坏掉的任务仍然应该被归档」是既有刻意支持（store.go 的 ArchiveTask
// 注释原话）。若把抽取关在 `task.json` 分支的 else 里，这类任务就会静默零留痕、
// 且连一条「决策未回写」的告警都没有——层推断不到会写「归属层：未归属」、备选段
// 缺失会告警，唯独这条全哑，与本改动其余部分的诚实降级纪律自相矛盾。
func TestArchiveWritesDecisionRecordDespiteBrokenTaskJSON(t *testing.T) {
	for _, tc := range []struct {
		name     string
		taskJSON string // 空 = 不写该文件
	}{
		{"缺失", ""},
		{"坏掉", "{这不是合法 JSON"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newDecisionRepo(t)
			dir := writeDecisionTask(t, root, "10-05-broken-"+tc.name[:2], designWithBoth,
				`{"file":".specrune/spec/backend/disk-format.md","reason":"a"}`)
			if tc.taskJSON == "" {
				if err := os.Remove(filepath.Join(dir, FileTaskJSON)); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFile(t, filepath.Join(dir, FileTaskJSON), tc.taskJSON)
			}

			res, err := ArchiveTask(root, ArchiveParams{Ref: "10-05-broken-" + tc.name[:2]})
			if err != nil {
				t.Fatalf("ArchiveTask: %v", err)
			}
			if _, serr := os.Stat(ArchiveDestinationFor(dir)); serr != nil {
				t.Errorf("任务未移入 archive/: %v", serr)
			}
			want := filepath.Join(SpecDir(root, ""), "decisions",
				"10-05-broken-"+tc.name[:2]+"-"+Today()+".md")
			if _, serr := os.Stat(want); serr != nil {
				t.Errorf("task.json %s 时决策仍未回写：%v", tc.name, serr)
			}
			if !res.Committed {
				t.Errorf("task.json %s 时自动提交未发生（Warnings: %v）", tc.name, res.Warnings)
			}
		})
	}
}

// 回写是有副作用的写盘：必须排在所有硬校验之后。
//
// 一次被 validateBranchMetadata 拒绝的归档若已经写了 decisions 文件，
// 规范树里就留下一个指向「从未归档过的任务」的孤儿记录，且没有任何东西会
// 回头清理它。
func TestArchiveRejectionLeavesNoOrphanDecision(t *testing.T) {
	root := newDecisionRepo(t)
	dir := writeDecisionTask(t, root, "10-05-rejected", designWithBoth, "")
	// branch == base_branch 且都有值 → validateBranchMetadata 拒绝。
	writeFile(t, filepath.Join(dir, FileTaskJSON),
		`{"title":"留痕","description":"d","status":"planning","branch":"main","base_branch":"main"}`)

	if _, err := ArchiveTask(root, ArchiveParams{Ref: "10-05-rejected", NoCommit: true}); err == nil {
		t.Fatalf("branch==base_branch 应当拒绝归档")
	}
	if _, serr := os.Stat(filepath.Join(SpecDir(root, ""), "decisions")); serr == nil {
		t.Errorf("被拒绝的归档留下了孤儿 decisions 文件")
	}
}

// ---------------------------------------------------------------------------
// C5 speccheck 豁免
// ---------------------------------------------------------------------------

// 豁免必须**窄**：decisions/ 内的历史路径引用放过，同一个不存在的路径写在
// 别的规范文件里仍要报红。豁免写成路径匹配过宽就会误豁免全部规范文件。
func TestCheckSpecRefsExemptsDecisionsOnly(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, DirWorkflow, FileConfig), "session_auto_commit: false\n")
	const ghost = "internal/daemon/worker.go"
	writeFile(t, filepath.Join(SpecDir(root, ""), "decisions", "10-05-x.md"),
		"# 决策记录\n\n当时把逻辑放在 `"+ghost+"`，后来删了。\n")
	writeFile(t, filepath.Join(SpecDir(root, ""), "backend", "error-handling.md"),
		"# 错误处理\n\n帧错误见 `"+ghost+"`。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatalf("CheckSpecRefs: %v", err)
	}
	if got := findProblems(problems, RefKindPath, ghost); len(got) != 1 {
		t.Fatalf("非 decisions 文件仍应报 1 条 path-ref，实际 %d 条: %+v", len(got), got)
	}
	if got := findProblems(problems, RefKindPath, ghost); got[0].SpecPath != ".specrune/spec/backend/error-handling.md" {
		t.Errorf("豁免过宽：报给了 %s", got[0].SpecPath)
	}
}

// req: 引用同样豁免：抽取源 design.md 通篇引用当时的行为契约，而契约块往往在
// 归档之后才落笔。只豁免 path-ref 会让每条指向未来契约的决策记录变成永久红条。
func TestCheckSpecRefsExemptsDecisionsFromAnchorRefs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, DirWorkflow, FileConfig), "session_auto_commit: false\n")
	writeFile(t, filepath.Join(SpecDir(root, ""), "requirements", "scope.md"),
		"# 行为权威\n\n## 其他 {#other}\n")
	writeFile(t, filepath.Join(SpecDir(root, ""), "decisions", "10-05-y.md"),
		"# 决策记录\n\n这一节将来会写成 req:scope#milestones。\n")
	writeFile(t, filepath.Join(SpecDir(root, ""), "backend", "error-handling.md"),
		"# 错误处理\n\n依据 req:scope#milestones（尚不存在）。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatalf("CheckSpecRefs: %v", err)
	}
	got := findProblems(problems, RefKindAnchor, "req:scope#milestones")
	if len(got) != 1 {
		t.Fatalf("非 decisions 文件仍应报 1 条 anchor-ref，实际 %d 条: %+v", len(got), got)
	}
	if got[0].SpecPath != ".specrune/spec/backend/error-handling.md" {
		t.Errorf("anchor-ref 豁免过宽：报给了 %s", got[0].SpecPath)
	}
}
