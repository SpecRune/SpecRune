package specrune

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/project"
	"specrune/internal/session"
	"specrune/internal/task"
	"specrune/internal/tracker"
)

func TestSplitDocSectionsTreatsPreambleAsPRD(t *testing.T) {
	body := "手写的开头\n\n" +
		task.DocSectionMarker(task.DocDesign) + "\n设计正文\n"
	got := task.SplitDocSections(body)
	if got[task.DocPRD] != "手写的开头" {
		t.Errorf("首个 marker 之前的文本应算 prd，得到 %q", got[task.DocPRD])
	}
	if got[task.DocDesign] != "设计正文" {
		t.Errorf("design 分节 = %q", got[task.DocDesign])
	}
	if _, ok := got[task.DocImplement]; ok {
		t.Error("没有 implement 标记时不该出现该分节")
	}
}

func TestUpsertDocSectionPreservesUnknownAndOrder(t *testing.T) {
	body := "前言\n" +
		task.DocSectionMarker(task.DocImplement) + "\n旧计划\n" +
		task.DocSectionMarker(task.DocPRD) + "\n旧需求\n" +
		"<!-- specrune:note -->\n别人的分节\n"

	out, err := task.UpsertDocSection(body, task.DocDesign, "新设计")
	if err != nil {
		t.Fatal(err)
	}
	// 顺序固定 前言 → prd → design → implement；未知名 marker 不单独切节，
	// 但它的文本必须原样留在 body 里。
	prdAt := strings.Index(out, task.DocSectionMarker(task.DocPRD))
	designAt := strings.Index(out, task.DocSectionMarker(task.DocDesign))
	implAt := strings.Index(out, task.DocSectionMarker(task.DocImplement))
	prefaceAt := strings.Index(out, "前言")
	found := strings.Contains(out, "<!-- specrune:note -->")
	if prefaceAt >= prdAt || prdAt >= designAt || designAt >= implAt {
		t.Fatalf("分节顺序不对:\n%s", out)
	}
	if !found {
		t.Errorf("未知名 marker 被吞了:\n%s", out)
	}
	if !strings.Contains(out, "别人的分节") {
		t.Error("未知分节被吞掉了")
	}
	if !strings.Contains(out, "旧需求") || !strings.Contains(out, "旧计划") {
		t.Error("未改动的分节内容被覆盖")
	}
	// 再写一次同一节是替换而不是追加。
	again, err := task.UpsertDocSection(out, task.DocDesign, "更新后的设计")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(again, task.DocSectionMarker(task.DocDesign)) != 1 {
		t.Errorf("design 标记应只有一个:\n%s", again)
	}
	if strings.Contains(again, "新设计") {
		t.Error("旧内容没被替换")
	}
}

func TestUpsertDocSectionRejectsUnknownName(t *testing.T) {
	if _, err := task.UpsertDocSection("", "prdx", "x"); err == nil {
		t.Fatal("未知文档名应报错")
	}
}

func TestBodyHashIgnoresLineEndingsAndTrailingSpace(t *testing.T) {
	a := task.BodyHash("line1\nline2")
	b := task.BodyHash("line1  \r\nline2\r\n")
	if a != b {
		t.Errorf("规范化后应同指纹: %s vs %s", a, b)
	}
	if a == task.BodyHash("line1\nline3") {
		t.Error("内容变化应改变指纹")
	}
	if !strings.HasPrefix(a, "sha256:") {
		t.Errorf("指纹前缀 = %q", a)
	}
}

func TestCachedBodyRoundTrip(t *testing.T) {
	root := t.TempDir()
	if _, ok := task.ReadCachedBody(root, "01-01-demo"); ok {
		t.Fatal("没写过时不该读到缓存")
	}
	if err := task.WriteCachedBody(root, "01-01-demo", "正文\n", "github:o/r#7"); err != nil {
		t.Fatal(err)
	}
	cached, ok := task.ReadCachedBody(root, "01-01-demo")
	if !ok {
		t.Fatal("写过的缓存读不到")
	}
	if cached.Body != "正文" {
		t.Errorf("body = %q", cached.Body)
	}
	if cached.Source != "github:o/r#7" || cached.Fetched == "" {
		t.Errorf("front matter 不完整: %+v", cached)
	}
	if cached.Hash != task.BodyHash("正文") {
		t.Errorf("hash = %q", cached.Hash)
	}
	if rel := task.TaskDocCacheRel(root, "01-01-demo"); !strings.HasPrefix(rel, ".specrune/.runtime/tasks/") {
		t.Errorf("缓存路径应在 .runtime 下: %q", rel)
	}
	if err := task.RemoveCachedBody(root, "01-01-demo"); err != nil {
		t.Fatal(err)
	}
	if _, ok := task.ReadCachedBody(root, "01-01-demo"); ok {
		t.Fatal("删除后还能读到")
	}
	if err := task.RemoveCachedBody(root, "01-01-demo"); err != nil {
		t.Errorf("删除不存在的缓存不该报错: %v", err)
	}
}

func TestCachedBodyToleratesMissingHeader(t *testing.T) {
	root := t.TempDir()
	path := task.TaskDocCachePath(root, "01-01-demo")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("裸正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cached, ok := task.ReadCachedBody(root, "01-01-demo")
	if !ok || cached.Body != "裸正文" {
		t.Fatalf("没有头的缓存应整份当正文: %+v ok=%v", cached, ok)
	}
}

func writeOnlineTrackerConfig(t *testing.T, root, mode string) {
	t.Helper()
	cfg := tracker.Config{Mode: mode, Type: "github", Owner: "o", Project: "r", TokenEnv: "TRACKER_TEST_TOKEN"}
	if err := config.SetExternalTracker(root, cfg); err != nil {
		t.Fatal(err)
	}
}

func TestCreateTaskOnlineSkipsMarkdown(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	writeOnlineTrackerConfig(t, root, tracker.ModeOnline)

	res, err := CreateTask(root, task.CreateParams{Title: "在线任务", Description: "描述", Slug: "online-task"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Online {
		t.Error("CreateResult.Online 应为 true")
	}
	for _, name := range []string{"prd.md", "design.md", "implement.md"} {
		if disk.FileExists(filepath.Join(res.TaskDir, name)) {
			t.Errorf("在线模式不该生成 %s", name)
		}
	}
	if !disk.FileExists(filepath.Join(res.TaskDir, "task.json")) {
		t.Error("task.json 必须存在（身份文件）")
	}
}

func TestCreateTaskLocalModeKeepsMarkdown(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	res, err := CreateTask(root, task.CreateParams{Title: "本地任务", Description: "描述", Slug: "local-task"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Online {
		t.Error("缺省应为本地模式")
	}
	if !disk.FileExists(filepath.Join(res.TaskDir, "prd.md")) {
		t.Error("本地模式必须生成 prd.md")
	}
	// 逐文件锁死产物集：验收标准是「本地模式产物与引入模式前逐文件相同」，
	// 只断言 prd.md 存在锁不住多出或少掉的文件（R1-10）。
	entries, err := os.ReadDir(res.TaskDir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	sort.Strings(got)
	want := []string{"prd.md", "task.json"}
	if task.HasSubagentPlatform(root) {
		want = []string{"check.jsonl", "implement.jsonl", "prd.md", "task.json"}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("本地模式产物集 = %v，应为 %v", got, want)
	}
}

func TestArtifactCandidatesFallBackToCache(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	writeOnlineTrackerConfig(t, root, tracker.ModeOnline)
	res, err := CreateTask(root, task.CreateParams{Title: "在线任务", Description: "描述", Slug: "cache-task"})
	if err != nil {
		t.Fatal(err)
	}
	slug := filepath.Base(res.TaskDir)

	if got := session.ArtifactCandidates(root, res.TaskDir); len(got) != 0 {
		t.Fatalf("没有缓存时不该有产物候选: %+v", got)
	}
	body := task.DocSectionMarker(task.DocPRD) + "\n需求正文\n" + task.DocSectionMarker(task.DocDesign) + "\n设计正文\n"
	if err := task.WriteCachedBody(root, slug, body, "github:o/r#7"); err != nil {
		t.Fatal(err)
	}
	got := session.ArtifactCandidates(root, res.TaskDir)
	if len(got) != 1 {
		t.Fatalf("在线模式应注入一个缓存块，得到 %+v", got)
	}
	if got[0].Rel != task.TaskDocCacheRel(root, slug) {
		t.Errorf("候选路径 = %q", got[0].Rel)
	}
	if !got[0].IsArtifact || got[0].Source != "artifact" {
		t.Errorf("候选元数据不对: %+v", got[0])
	}
	// 缓存相对路径必须能被注入读取（readContained 走 repoRoot + rel）。
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(got[0].Rel))); err != nil {
		t.Errorf("候选路径指向的文件不存在: %v", err)
	}
}

func TestTaskComplexityForUsesCachedPRD(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	writeOnlineTrackerConfig(t, root, tracker.ModeOnline)
	res, err := CreateTask(root, task.CreateParams{Title: "在线任务", Description: "描述", Slug: "complex-task"})
	if err != nil {
		t.Fatal(err)
	}
	slug := filepath.Base(res.TaskDir)
	ti, err := task.LoadTask(res.TaskDir)
	if err != nil {
		t.Fatal(err)
	}
	if c := task.TaskComplexityFor(ti); c.Acceptance != 0 {
		t.Fatalf("缓存缺失时应计 0，得到 %d", c.Acceptance)
	}

	prd := "## 验收标准\n\n- [ ] 一\n- [ ] 二\n- [ ] 三\n\n## 交付物\n\n- a\n- b\n"
	if err := task.WriteCachedBody(root, slug, task.DocSectionMarker(task.DocPRD)+"\n"+prd, "github:o/r#7"); err != nil {
		t.Fatal(err)
	}
	if c := task.TaskComplexityFor(ti); c.Acceptance != 3 {
		t.Errorf("应从缓存 prd 分节数出 3 条验收，得到 %d", c.Acceptance)
	}
}

func TestTrackerModeDefaultsToLocal(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	if got := config.TrackerMode(root); got != tracker.ModeLocal {
		t.Errorf("没有 external_tracker 段时 = %q，应为 local", got)
	}
	if config.IsOnlineTracker(root) {
		t.Error("缺省不是在线模式")
	}
	writeOnlineTrackerConfig(t, root, tracker.ModeOnline)
	if !config.IsOnlineTracker(root) {
		t.Error("写了 mode: online 后应是在线模式")
	}
}

// TestTrackerModeCheckedRejectsBadValue：手改 config 写成非法值时，交互命令要报错
// 而不是静默按 local 跑（R1-17）。
func TestTrackerModeCheckedRejectsBadValue(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(root, disk.DirWorkflow, disk.FileConfig)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, append(raw, []byte("\nexternal_tracker:\n  mode: onlin\n  type: github\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.TrackerModeChecked(root); err == nil {
		t.Fatal("mode: onlin 应报错")
	}
	// 注入路径必须 fail-open：仍然按 local 跑，不能把编译整个打断。
	if got := config.TrackerMode(root); got != tracker.ModeLocal {
		t.Errorf("TrackerMode 应 fail-open 回 local，得到 %q", got)
	}
}

// TestSetTrackerModeOnlyRewritesModeLine：切换模式不能重写整段（用户的注释与
// 字段要逐字保留），段不存在时报错指向 init（R1-01）。
func TestSetTrackerModeOnlyRewritesModeLine(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	if err := config.SetTrackerMode(root, tracker.ModeOnline); err == nil {
		t.Fatal("没有 external_tracker 段时应报错")
	}
	if err := config.SetExternalTracker(root, tracker.Config{Mode: tracker.ModeOnline, Type: "github",
		Owner: "o", Project: "r", TokenEnv: "GITHUB_TOKEN"}); err != nil {
		t.Fatal(err)
	}
	if err := config.SetTrackerMode(root, tracker.ModeLocal); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段不该消失")
	}
	if ext.IsOnline() {
		t.Error("mode 未改成 local")
	}
	if ext.Type != "github" || ext.Owner != "o" || ext.Project != "r" {
		t.Errorf("平台字段被动了: %+v", ext)
	}
	if err := config.SetTrackerMode(root, "cloud"); err == nil {
		t.Error("非法 mode 应报错")
	}
}

// TestSplitDocSectionsKeepsPreambleOutOfPRDWhenMarked：已有 prd marker 时，marker 之前的
// 文本只是 issue 自己的描述，不能算进 prd 分节——否则 `--set prd` 会吞掉它（R1-08）。
func TestSplitDocSectionsKeepsPreambleOutOfPRDWhenMarked(t *testing.T) {
	body := "issue 描述\n\n" + task.DocSectionMarker(task.DocPRD) + "\n真正的 prd\n"
	got := task.SplitDocSections(body)
	if strings.TrimSpace(got[task.DocPRD]) != "真正的 prd" {
		t.Errorf("prd 分节 = %q", got[task.DocPRD])
	}
	if strings.Contains(got[task.DocPRD], "issue 描述") {
		t.Error("marker 之前的描述不该并进 prd 分节")
	}
}

// TestArtifactCandidatesRespectMode：本地模式不读缓存（残留缓存不得污染），
// 在线模式不被残留 md 压过权威（R1-02）。
func TestArtifactCandidatesRespectMode(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	res, err := CreateTask(root, task.CreateParams{Title: "本地任务", Description: "描述", Slug: "local-cache"})
	if err != nil {
		t.Fatal(err)
	}
	slug := filepath.Base(res.TaskDir)
	// 本地模式下存在一份陈旧缓存（例如从在线模式回滚过来）。
	if err := task.WriteCachedBody(root, slug, task.DocSectionMarker(task.DocPRD)+"\n旧缓存\n", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	for _, c := range session.ArtifactCandidates(root, res.TaskDir) {
		if c.Rel == task.TaskDocCacheRel(root, slug) {
			t.Error("本地模式不该注入缓存")
		}
	}

	// 反过来：在线模式 + 残留 prd.md → 只注入缓存，不让残留 md 压过权威。
	root2 := t.TempDir()
	if _, err := project.InitProject(root2, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	writeOnlineTrackerConfig(t, root2, tracker.ModeOnline)
	res2, err := CreateTask(root2, task.CreateParams{Title: "在线任务", Description: "描述", Slug: "online-residue"})
	if err != nil {
		t.Fatal(err)
	}
	slug2 := filepath.Base(res2.TaskDir)
	if err := os.WriteFile(filepath.Join(res2.TaskDir, "prd.md"), []byte("残留\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := task.WriteCachedBody(root2, slug2, task.DocSectionMarker(task.DocPRD)+"\n权威\n", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	cands := session.ArtifactCandidates(root2, res2.TaskDir)
	if len(cands) != 1 || cands[0].Rel != task.TaskDocCacheRel(root2, slug2) {
		t.Errorf("在线模式应只注入缓存块，得到 %+v", cands)
	}
}

// TestTaskHasPRDLooksAtRemoteBody：在线任务的 prd.md 本来就不存在，判据必须看缓存
// 分节，否则注入的 SESSION CONTEXT 会告诉 agent「这个任务没有 PRD」。
func TestTaskHasPRDLooksAtRemoteBody(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	writeOnlineTrackerConfig(t, root, tracker.ModeOnline)
	res, err := CreateTask(root, task.CreateParams{Title: "在线", Description: "描述", Slug: "has-prd"})
	if err != nil {
		t.Fatal(err)
	}
	slug := filepath.Base(res.TaskDir)
	// 只有已关联 issue 的任务才把正文交给远端（未关联的老任务仍看本地 md）。
	if err := task.SetTaskMeta(res.TaskDir, "tracker", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	ti, err := task.LoadTask(res.TaskDir)
	if err != nil {
		t.Fatal(err)
	}
	if task.TaskHasPRD(root, ti) {
		t.Error("没有缓存时不该认为有 PRD")
	}
	if err := task.WriteCachedBody(root, slug, task.DocSectionMarker(task.DocDesign)+"\n只有设计\n", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	if task.TaskHasPRD(root, ti) {
		t.Error("缓存里没有 prd 分节时不该认为有 PRD")
	}
	if err := task.WriteCachedBody(root, slug, task.DocSectionMarker(task.DocPRD)+"\n需求\n", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	if !task.TaskHasPRD(root, ti) {
		t.Error("缓存里有 prd 分节应认为有 PRD")
	}
	// 缓存来自另一个 issue（re-link 过）→ 不算。
	if err := task.SetTaskMeta(res.TaskDir, "tracker", "github:o/r#10"); err != nil {
		t.Fatal(err)
	}
	ti, err = task.LoadTask(res.TaskDir)
	if err != nil {
		t.Fatal(err)
	}
	if task.TaskHasPRD(root, ti) {
		t.Error("缓存来源与关联 issue 不符时不该认为有 PRD")
	}
}

// TestCurrentTaskSectionPointsAtRemotePRD：在线模式下那句提示必须给出读正文的命令，
// 而不是叫人去 cat 一个不存在的 prd.md。
func TestCurrentTaskSectionPointsAtRemotePRD(t *testing.T) {
	online := &session.SessionContext{CurrentTask: &session.CurrentTask{Name: "12-01-demo", Status: "in_progress", HasPRD: true, Online: true}}
	lines := strings.Join(session.AppendCurrentTaskSection(nil, online, false), "\n")
	if !strings.Contains(lines, "specrune task doc 12-01-demo prd") {
		t.Errorf("在线模式的提示应给出 task doc 命令，得到:\n%s", lines)
	}

	missing := &session.SessionContext{CurrentTask: &session.CurrentTask{Name: "12-01-demo", Status: "in_progress", Online: true}}
	lines = strings.Join(session.AppendCurrentTaskSection(nil, missing, false), "\n")
	if !strings.Contains(lines, "--refresh") {
		t.Errorf("缓存缺失时应提示 --refresh，得到:\n%s", lines)
	}

	local := &session.SessionContext{CurrentTask: &session.CurrentTask{Name: "12-01-demo", Status: "in_progress", HasPRD: true}}
	lines = strings.Join(session.AppendCurrentTaskSection(nil, local, false), "\n")
	if !strings.Contains(lines, "has prd.md") {
		t.Errorf("本地模式提示应逐字不变，得到:\n%s", lines)
	}
}

// TestTaskDocCacheIsGitignored：验收标准③的后半句「缓存不进 git」不是靠口头约定，
// 靠 `.specrune/.gitignore` 的 `.runtime/` 规则；这里用仓库自己的匹配器对拍。
func TestTaskDocCacheIsGitignored(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	rel := task.TaskDocCacheRel(root, "12-01-demo")
	if !strings.HasPrefix(rel, ".specrune/.runtime/") {
		t.Fatalf("缓存路径 = %q，应落在 .specrune/.runtime/ 下", rel)
	}
	if v := disk.NewGitIgnoreChecker(root).Match(rel, false); !v.Ignored {
		t.Errorf("缓存路径 %q 应被 .specrune/.gitignore 忽略", rel)
	}
}

// TestReadCachedBodyAcceptsEmptyBody：空 body 也是有效缓存（远端确实为空），
// 当成「没缓存」会让 --refresh 永远「缺失」（R1-14）。
func TestReadCachedBodyAcceptsEmptyBody(t *testing.T) {
	root := t.TempDir()
	if err := task.WriteCachedBody(root, "t", "", "github:o/r#1"); err != nil {
		t.Fatal(err)
	}
	cached, ok := task.ReadCachedBody(root, "t")
	if !ok {
		t.Fatal("空 body 也应算有缓存")
	}
	if cached.Body != "" || cached.Source != "github:o/r#1" {
		t.Errorf("缓存 = %+v", cached)
	}
}

// onlineTaskFixture 造一个真实的在线模式任务（有 task.json、没有 md），
// 给下面的「残留 md」用例共用。
func onlineTaskFixture(t *testing.T, slug string) (root, taskDir string) {
	t.Helper()
	root = t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	writeOnlineTrackerConfig(t, root, tracker.ModeOnline)
	res, err := CreateTask(root, task.CreateParams{Title: "在线任务", Description: "描述", Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	return root, res.TaskDir
}

// TestTaskHasPRDOnlyForTrackerTask：SESSION CONTEXT 的「有 PRD」判据要与注入一致——
// 已关联 issue 的任务看缓存分节，未关联 issue 的老任务看本地 md（否则会一边注入 md
// 一边说「缓存缺失，跑 --refresh」）。
func TestTaskHasPRDOnlyForTrackerTask(t *testing.T) {
	root, taskDir := onlineTaskFixture(t, "has-prd")
	if err := os.WriteFile(filepath.Join(taskDir, disk.FilePRD), []byte("## 验收标准\n\n- [ ] 一\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ti, err := task.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if !task.TaskHasPRD(root, ti) {
		t.Error("未关联 issue 的在线任务应把本地 prd.md 算作正文")
	}
	if err := task.SetTaskMeta(taskDir, "tracker", "github:o/r#7"); err != nil {
		t.Fatal(err)
	}
	ti, err = task.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if task.TaskHasPRD(root, ti) {
		t.Error("已关联 issue 但缓存缺失时不得把残留 md 算作正文")
	}
}

// TestInjectionRejectsResidueMarkdownForTrackerTask：已关联 issue 的在线任务，正文
// 只在远端；缓存缺失时残留的 prd.md 不得顶上（否则陈旧内容冒充权威）。未关联
// issue 的老任务仍以本地 md 为正文，不能一起封杀。
func TestInjectionRejectsResidueMarkdownForTrackerTask(t *testing.T) {
	root, taskDir := onlineTaskFixture(t, "residue-online")
	if err := os.WriteFile(filepath.Join(taskDir, disk.FilePRD), []byte("# PRD\n残留\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := session.ArtifactCandidates(root, taskDir); len(got) == 0 {
		t.Fatal("还没关联 issue 的在线任务仍应注入本地 md，得到空")
	}
	if err := task.SetTaskMeta(taskDir, "tracker", "github:o/r#7"); err != nil {
		t.Fatal(err)
	}
	if got := session.ArtifactCandidates(root, taskDir); len(got) != 0 {
		t.Errorf("缓存缺失时不该注入残留 md，得到 %+v", got)
	}
}

// TestOnlineBodyNoticeOnlyForTrackerTask：缓存缺失的说明只说给「正文真在远端」的
// 任务听。未关联 issue 的在线任务照旧注入本地 md，再说「本次没有注入」就是谎话。
func TestOnlineBodyNoticeOnlyForTrackerTask(t *testing.T) {
	root, taskDir := onlineTaskFixture(t, "notice-gate")
	if err := os.WriteFile(filepath.Join(taskDir, disk.FilePRD), []byte("# PRD\n本地正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := compileFor(t, root, taskDir, "implement")
	if strings.Contains(res.Block, "正文缓存缺失") {
		t.Errorf("已注入本地 md 时不该说缓存缺失:\n%s", res.Block)
	}

	if err := task.SetTaskMeta(taskDir, "tracker", "github:o/r#7"); err != nil {
		t.Fatal(err)
	}
	res = compileFor(t, root, taskDir, "implement")
	// 清单为空时前面还有一条通用告警，所以断言的是「在块开头、不埋在产品里」。
	if !strings.Contains(res.Block, "[SpecRune] 在线模式的任务正文缓存缺失") {
		t.Errorf("缓存缺失时应在注入块里说明:\n%.300s", res.Block)
	}
	if at := strings.Index(res.Block, "在线模式的任务正文缓存缺失"); at < 0 || at > 500 {
		t.Errorf("说明应在注入块开头，实际位置 %d:\n%.600s", at, res.Block)
	}
	if !strings.Contains(res.Block, "--refresh") {
		t.Errorf("说明应给出恢复命令:\n%.300s", res.Block)
	}
}

// TestTaskComplexityForIgnoresResidueMarkdown：已关联 issue 的任务计 0（缓存缺失），
// 不让残留 md 的验收条目参与拆分判据。
func TestTaskComplexityForIgnoresResidueMarkdown(t *testing.T) {
	_, taskDir := onlineTaskFixture(t, "complex-residue")
	prd := "## 验收标准\n\n- [ ] 一\n- [ ] 二\n- [ ] 三\n"
	if err := os.WriteFile(filepath.Join(taskDir, disk.FilePRD), []byte(prd), 0o644); err != nil {
		t.Fatal(err)
	}
	ti, err := task.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if c := task.TaskComplexityFor(ti); c.Acceptance != 3 {
		t.Fatalf("未关联 issue 时应数本地 md，得到 %d", c.Acceptance)
	}
	if err := task.SetTaskMeta(taskDir, "tracker", "github:o/r#7"); err != nil {
		t.Fatal(err)
	}
	if ti, err = task.LoadTask(taskDir); err != nil {
		t.Fatal(err)
	}
	if c := task.TaskComplexityFor(ti); c.Acceptance != 0 {
		t.Errorf("已关联 issue 且缓存缺失时应计 0，得到 %d", c.Acceptance)
	}
}

// TestSetTrackerModeKeepsCRLF：config.yaml 是入库文件，只改一行不能把整份换成 LF。
func TestSetTrackerModeKeepsCRLF(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(disk.WorkflowDir(root), disk.FileConfig)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# SpecRune Configuration\r\n\r\nexternal_tracker:\r\n  type: github\r\n  owner: o\r\n" +
		"  project: r\r\n  token_env: GITHUB_TOKEN\r\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SetTrackerMode(root, tracker.ModeOnline); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Errorf("CRLF 文件里不应出现裸 LF:\n%q", got)
	}
	if !strings.Contains(got, "  mode: online\r\n") {
		t.Errorf("mode 行没写对:\n%q", got)
	}
	if got := config.TrackerMode(root); got != tracker.ModeOnline {
		t.Errorf("TrackerMode = %q", got)
	}
}

// TestArchiveTaskDropsBodyCache：缓存是活跃任务的派生物，归档后没人再读它，
// 留着只会和复用同一 slug 的新任务相撞。
func TestArchiveTaskDropsBodyCache(t *testing.T) {
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	res, err := CreateTask(root, task.CreateParams{Title: "归档任务", Description: "描述", Slug: "archive-cache"})
	if err != nil {
		t.Fatal(err)
	}
	slug := filepath.Base(res.TaskDir)
	if err := task.WriteCachedBody(root, slug, "正文\n", "github:o/r#1"); err != nil {
		t.Fatal(err)
	}
	if _, err := ArchiveTask(root, task.ArchiveParams{Ref: slug, SkipBranchValidation: true, NoCommit: true}); err != nil {
		t.Fatal(err)
	}
	if _, ok := task.ReadCachedBody(root, slug); ok {
		t.Error("归档后应清掉正文缓存")
	}
}
