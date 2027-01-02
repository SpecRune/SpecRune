package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"specrune/internal/config"
	"specrune/internal/project"
	"specrune/internal/specrune"
	"specrune/internal/task"
	"specrune/internal/tracker"
)

// bodyFixture 是一个可变的 GitHub 桩：GET 返回当前 body，PATCH 直接改它，
// 用来观察 `task doc --set` / `--refresh` / `tracker adopt` 究竟写了什么。
type bodyFixture struct {
	t     *testing.T
	srv   *httptest.Server
	mu    sync.Mutex
	body  string
	state string
	got   []string // 每次 PATCH 收到的 body
	// notes 记录每个号码收到的评论（号码"5" 是 issue，"9" 是 PR——
	// GitHub 的 issue 与 PR 评论同一端点，所以只能靠号码区分）。
	notes map[string][]string
}

func newBodyFixture(t *testing.T, body string) *bodyFixture {
	t.Helper()
	fx := &bodyFixture{t: t, body: body, state: "open", notes: map[string][]string{}}
	mux := http.NewServeMux()
	// GitHub：issue 与 PR 的评论走同一路径 /issues/{n}/comments。
	mux.HandleFunc("POST /repos/o/r/issues/{n}/comments", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		text, _ := in["body"].(string)
		fx.mu.Lock()
		fx.notes[r.PathValue("n")] = append(fx.notes[r.PathValue("n")], text)
		n := len(fx.notes[r.PathValue("n")])
		fx.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": 1000 + n, "body": text, "created_at": "2026-12-01T10:00:00Z",
			"user": map[string]any{"login": "alice"},
		})
	})
	mux.HandleFunc("GET /repos/o/r/issues/{n}/comments", func(w http.ResponseWriter, r *http.Request) {
		fx.mu.Lock()
		texts := append([]string(nil), fx.notes[r.PathValue("n")]...)
		fx.mu.Unlock()
		items := make([]map[string]any, 0, len(texts))
		for i, text := range texts {
			items = append(items, map[string]any{
				"id": 1000 + i + 1, "body": text, "created_at": "2026-12-01T10:00:00Z",
				"user": map[string]any{"login": "alice"},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
	})
	mux.HandleFunc("GET /repos/o/r", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"r"}`)
	})
	mux.HandleFunc("GET /repos/o/r/issues/5", func(w http.ResponseWriter, r *http.Request) {
		fx.mu.Lock()
		defer fx.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number": 5, "title": "t", "body": fx.body, "state": fx.state,
			"html_url": "https://github.com/o/r/issues/5",
		})
	})
	mux.HandleFunc("PATCH /repos/o/r/issues/5", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		fx.mu.Lock()
		if b, ok := in["body"].(string); ok {
			fx.body = b
			fx.got = append(fx.got, b)
		}
		if s, ok := in["state"].(string); ok {
			fx.state = s
		}
		current, state := fx.body, fx.state
		fx.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number": 5, "title": "t", "body": current, "state": state,
			"html_url": "https://github.com/o/r/issues/5",
		})
	})
	fx.srv = httptest.NewServer(mux)
	t.Cleanup(fx.srv.Close)
	return fx
}

func (fx *bodyFixture) current() string {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return fx.body
}

func (fx *bodyFixture) setBody(body string) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.body = body
}

func (fx *bodyFixture) stateOf() string {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return fx.state
}

func (fx *bodyFixture) commentsOn(number string) []string {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return append([]string(nil), fx.notes[number]...)
}

// writeCount 是桩收到的评论总数：用法错的用例断言它为 0，
// 证明「报错且一个请求都没发」而不是先发后报错。
func (fx *bodyFixture) writeCount() int {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	n := 0
	for _, texts := range fx.notes {
		n += len(texts)
	}
	return n
}

// onlineProject 初始化一个在线模式的项目，并建一个已关联 issue #5 的任务。
func onlineProject(t *testing.T, fx *bodyFixture) (root string, app *App, ref string, taskDir string) {
	t.Helper()
	t.Setenv("TRACKER_TEST_TOKEN", "s3cr3t-value-xyz")
	root = t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfg := tracker.Config{
		Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: fx.srv.URL,
	}
	if err := config.SetExternalTracker(root, cfg); err != nil {
		t.Fatal(err)
	}
	res, err := specrune.CreateTask(root, task.CreateParams{Title: "在线任务", Description: "描述", Slug: "online-task"})
	if err != nil {
		t.Fatal(err)
	}
	if err := task.SetTaskMeta(res.TaskDir, "tracker", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}
	app = &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
		Stdin: strings.NewReader(""), Cwd: root}
	return root, app, time.Now().Format("01-02") + "-online-task", res.TaskDir
}

func (a *App) out() string { return a.Stdout.(*strings.Builder).String() }

// TestTrackerCommentPrefersPRWhenLinked：review 台账属于 PR，所以有 meta.pr_ref
// 时默认发到 PR，而不是发到 task issue 上（发错位置没人看得见）。
func TestTrackerCommentPrefersPRWhenLinked(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, taskDir := onlineProject(t, fx)
	if err := task.SetTaskMeta(taskDir, "pr_ref", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	app.Stdin = strings.NewReader("## Round 1\n\n绿灯\n")
	if err := app.cmdTask([]string{"tracker", "comment", ref, "--stdin"}); err != nil {
		t.Fatalf("tracker comment 失败: %v", err)
	}
	if got := fx.commentsOn("9"); len(got) != 1 || got[0] != "## Round 1\n\n绿灯" {
		t.Errorf("PR #9 评论 = %q", got)
	}
	if got := fx.commentsOn("5"); len(got) != 0 {
		t.Errorf("issue #5 不应收到评论: %q", got)
	}
}

// TestTrackerCommentExplicitAndListFlags：显式 --issue 改发 issue，--list 读回来。
func TestTrackerCommentExplicitAndListFlags(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, taskDir := onlineProject(t, fx)
	if err := task.SetTaskMeta(taskDir, "pr_ref", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	app.Stdin = strings.NewReader("台账")
	if err := app.cmdTask([]string{"tracker", "comment", ref, "--issue", "--stdin"}); err != nil {
		t.Fatalf("tracker comment --issue 失败: %v", err)
	}
	if got := fx.commentsOn("5"); len(got) != 1 || got[0] != "台账" {
		t.Errorf("issue #5 评论 = %q", got)
	}

	app.Stdout = &strings.Builder{}
	app.uiOut = nil // ui.Env 缓存了旧 writer，不重置会继续写旧缓冲
	if err := app.cmdTask([]string{"tracker", "comment", ref, "--issue", "--list"}); err != nil {
		t.Fatalf("tracker comment --list 失败: %v", err)
	}
	if !strings.Contains(app.out(), "台账") {
		t.Errorf("--list 输出 = %q", app.out())
	}
}

// TestTrackerCommentFallsBackToIssue：只关联了 issue 的任务，评论落到 issue。
func TestTrackerCommentFallsBackToIssue(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, _ := onlineProject(t, fx)
	app.Stdin = strings.NewReader("只有 issue")
	if err := app.cmdTask([]string{"tracker", "comment", ref, "--stdin"}); err != nil {
		t.Fatalf("tracker comment 失败: %v", err)
	}
	if got := fx.commentsOn("5"); len(got) != 1 || got[0] != "只有 issue" {
		t.Errorf("issue #5 评论 = %q", got)
	}
}

// TestTrackerCommentRejectsEmptyAndUnlinked：空正文与无关联都不能变成
// 「安全地什么都不发」的成功退出（否则台账会静默缺失）。
func TestTrackerCommentRejectsEmptyAndUnlinked(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, _ := onlineProject(t, fx)
	app.Stdin = strings.NewReader("   \n\t")
	if err := app.cmdTask([]string{"tracker", "comment", ref, "--stdin"}); err == nil {
		t.Error("空正文应报错")
	} else if _, ok := errors.AsType[*UsageError](err); !ok {
		// prd 写的是「空正文是 UsageError」：普通 error 退出码从 2 掉到 1，
		// 只断言 err != nil 的旧用例抓不到这个回归。
		t.Errorf("空正文应为 *UsageError（退出码 2），实际 %T %v", err, err)
	}
	if err := app.cmdTask([]string{"tracker", "comment", ref}); err == nil {
		t.Error("缺正文来源应报错")
	}
	if fx.writeCount() != 0 {
		t.Errorf("空正文不得发请求，桩收到 %d 条", fx.writeCount())
	}

	localRoot, localApp := initProject(t)
	_, localRef := writeTaskJSON(t, localRoot, "unlinked", "planning")
	if err := localApp.cmdTask([]string{"tracker", "comment", localRef, "--stdin"}); err == nil {
		t.Error("任务没有关联 issue/PR 时应报错")
	}
}

// TestTrackerCommentWithoutTrackerConfig：config 里没有 external_tracker 段时
// 必须报 trackerLoadConfig 那条可执行提示，而不是在别处绕出一个含糊错误。
func TestTrackerCommentWithoutTrackerConfig(t *testing.T) {
	root, app := initProject(t)
	_, ref := writeTaskJSON(t, root, "no-config", "planning")
	app.Stdin = strings.NewReader("正文")
	err := app.cmdTask([]string{"tracker", "comment", ref, "--stdin"})
	if err == nil {
		t.Fatal("未配置 external_tracker 时应报错")
	}
	if !strings.Contains(err.Error(), "缺少 external_tracker 段") {
		t.Errorf("错误应指路 task tracker init，实际: %v", err)
	}
}

// TestTrackerCommentExplicitPRNumber：`--pr 12` 的号码必须真的被 parseArgs 当取值
// 消费（它不是布尔旗标），且压过 meta.pr_ref——PR 号走错会把台账贴到另一个 PR 上。
func TestTrackerCommentExplicitPRNumber(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, taskDir := onlineProject(t, fx)
	if err := task.SetTaskMeta(taskDir, "pr_ref", "github:o/r#9"); err != nil {
		t.Fatal(err)
	}
	app.Stdin = strings.NewReader("## Round 2\n\n复审")
	if err := app.cmdTask([]string{"tracker", "comment", ref, "--pr", "12", "--stdin"}); err != nil {
		t.Fatalf("tracker comment --pr 12 失败: %v", err)
	}
	if got := fx.commentsOn("12"); len(got) != 1 || got[0] != "## Round 2\n\n复审" {
		t.Errorf("PR #12 评论 = %q", got)
	}
	if got := fx.commentsOn("9"); len(got) != 0 {
		t.Errorf("meta.pr_ref 的 PR #9 不应收到评论: %q", got)
	}
	if got := fx.commentsOn("5"); len(got) != 0 {
		t.Errorf("issue #5 不应收到评论: %q", got)
	}
}

// TestTrackerCommentPRFlagUsageErrors：--pr 出现过但取不到正整数一律用法错，
// 且不向任何落点发请求——静默退回 issue 比报错更难发现（评论已发出去）。
func TestTrackerCommentPRFlagUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "缺值", args: []string{"--pr", "--stdin"}},
		{name: "空值", args: []string{"--pr=", "--stdin"}},
		{name: "非数字", args: []string{"--pr", "abc", "--stdin"}},
		{name: "零", args: []string{"--pr", "0", "--stdin"}},
		{name: "负数", args: []string{"--pr", "-3", "--stdin"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx := newBodyFixture(t, "body")
			_, app, ref, _ := onlineProject(t, fx)
			app.Stdin = strings.NewReader("正文")
			args := append([]string{"tracker", "comment", ref}, c.args...)
			err := app.cmdTask(args)
			if _, ok := errors.AsType[*UsageError](err); !ok {
				t.Fatalf("args %v 应为 *UsageError（退出码 2），实际 %T %v", args, err, err)
			}
			if n := fx.writeCount(); n != 0 {
				t.Errorf("用法错不得发请求，桩收到 %d 条", n)
			}
		})
	}
}

// TestTrackerCommentPRAndIssueAreExclusive：两个落点旗标同时给出是用法错，
// 不能静默取一个（那会把评论发到另一处）。
func TestTrackerCommentPRAndIssueAreExclusive(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, _ := onlineProject(t, fx)
	app.Stdin = strings.NewReader("正文")
	err := app.cmdTask([]string{"tracker", "comment", ref, "--pr", "9", "--issue", "--stdin"})
	if _, ok := errors.AsType[*UsageError](err); !ok {
		t.Fatalf("--pr 与 --issue 同时给出应为 *UsageError，实际 %T %v", err, err)
	}
	if n := fx.writeCount(); n != 0 {
		t.Errorf("用法错不得发请求，桩收到 %d 条", n)
	}
}

// TestTrackerCommentPRFlagHitsMREndpointOnGitLab：`--pr 7` 必须打到
// merge_requests/7/notes，而不是同号 issue 的 notes。
//
// GitHub 的 issue 与 PR 评论是同一个端点（`/repos/{o}/{r}/issues/{n}/comments`），
// CLI 级 `--pr` 用例在那里只能看号码，看不出落点翻转；GitLab 把两者拆成两条
// 路径，才真正钉得住 `commentTarget` 的 PR 标志。
func TestTrackerCommentPRFlagHitsMREndpointOnGitLab(t *testing.T) {
	fx := newGitLabCommentsFixture(t)
	_, app, ref := gitlabOnlineProject(t, fx)
	app.Stdin = strings.NewReader("## Round 2\n\n复审")
	if err := app.cmdTask([]string{"tracker", "comment", ref, "--pr", "7", "--stdin"}); err != nil {
		t.Fatalf("tracker comment --pr 7 失败: %v", err)
	}
	if mr, issue := fx.hits(); mr != 1 || issue != 0 {
		t.Errorf("--pr 7 应命中 MR 端点 1 次、issue 端点 0 次，实际 MR=%d issue=%d", mr, issue)
	}

	// 反向断言：不带 --pr 时走 meta.tracker 的 issue，证明这个夹具确实能分辨两条路径。
	fx2 := newGitLabCommentsFixture(t)
	_, app2, ref2 := gitlabOnlineProject(t, fx2)
	app2.Stdin = strings.NewReader("发给 issue")
	if err := app2.cmdTask([]string{"tracker", "comment", ref2, "--stdin"}); err != nil {
		t.Fatalf("tracker comment 失败: %v", err)
	}
	if mr, issue := fx2.hits(); mr != 0 || issue != 1 {
		t.Errorf("不带 --pr 应命中 issue 端点 1 次、MR 端点 0 次，实际 MR=%d issue=%d", mr, issue)
	}
}

// gitlabCommentsFixture 是一个只记评论落点的 GitLab 桩：MR 的 notes 与 issue 的
// notes 是两条不同路径，因此「评论打到了哪个端点」在这里可观察（GitHub 桩做不到）。
type gitlabCommentsFixture struct {
	srv       *httptest.Server
	mu        sync.Mutex
	mrHits    int
	issueHits int
}

func newGitLabCommentsFixture(t *testing.T) *gitlabCommentsFixture {
	t.Helper()
	fx := &gitlabCommentsFixture{}
	post := func(counter *int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			text, _ := in["body"].(string)
			fx.mu.Lock()
			*counter = *counter + 1
			fx.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 1, "body": text, "created_at": "2026-12-01T10:00:00Z",
				"author": map[string]any{"username": "alice"},
			})
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v4/projects/g%2Fp/merge_requests/7/notes", post(&fx.mrHits))
	mux.HandleFunc("POST /api/v4/projects/g%2Fp/issues/7/notes", post(&fx.issueHits))
	// 不带 --pr 时落点是 meta.tracker 的 issue #5（同号 7 的 issue 端点另记一处）。
	mux.HandleFunc("POST /api/v4/projects/g%2Fp/issues/5/notes", post(&fx.issueHits))
	fx.srv = httptest.NewServer(mux)
	t.Cleanup(fx.srv.Close)
	return fx
}

func (fx *gitlabCommentsFixture) hits() (mr, issue int) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return fx.mrHits, fx.issueHits
}

// gitlabOnlineProject 与 onlineProject 同形，只是把平台换成 GitLab（group 路径做
// owner、单段做 project），任务关联 gitlab:g/p#5 的 issue。
func gitlabOnlineProject(t *testing.T, fx *gitlabCommentsFixture) (root string, app *App, ref string) {
	t.Helper()
	t.Setenv("TRACKER_TEST_TOKEN", "s3cr3t-value-xyz")
	root = t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfg := tracker.Config{
		Mode: tracker.ModeOnline, Type: "gitlab", Owner: "g", Project: "p",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: fx.srv.URL,
	}
	if err := config.SetExternalTracker(root, cfg); err != nil {
		t.Fatal(err)
	}
	res, err := specrune.CreateTask(root, task.CreateParams{Title: "在线任务", Description: "描述", Slug: "gitlab-task"})
	if err != nil {
		t.Fatal(err)
	}
	if err := task.SetTaskMeta(res.TaskDir, "tracker", "gitlab:g/p#5"); err != nil {
		t.Fatal(err)
	}
	app = &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
		Stdin: strings.NewReader(""), Cwd: root}
	return root, app, time.Now().Format("01-02") + "-gitlab-task"
}

// TestTrackerCommentListRejectsFileArg：--list 与「发评论」互斥，
// 文件参数不能被静默忽略（用户会以为发出去了）。
func TestTrackerCommentListRejectsFileArg(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, _ := onlineProject(t, fx)
	err := app.cmdTask([]string{"tracker", "comment", ref, "somefile.md", "--list"})
	if _, ok := errors.AsType[*UsageError](err); !ok {
		t.Fatalf("--list 带文件参数应为 *UsageError，实际 %T %v", err, err)
	}
}

// TestTrackerCommentRejectsForeignPRRef：meta.pr_ref 的平台/仓库与 config 不一致时
// 必须报错（与 link-pr 同一纪律），否则号码会把评论发到另一个仓库里同号的 PR。
func TestTrackerCommentRejectsForeignPRRef(t *testing.T) {
	for _, prRef := range []string{"github:other/repo#9", "gitlab:o/r#9"} {
		t.Run(prRef, func(t *testing.T) {
			fx := newBodyFixture(t, "body")
			_, app, ref, taskDir := onlineProject(t, fx)
			if err := task.SetTaskMeta(taskDir, "pr_ref", prRef); err != nil {
				t.Fatal(err)
			}
			app.Stdin = strings.NewReader("正文")
			err := app.cmdTask([]string{"tracker", "comment", ref, "--stdin"})
			if err == nil {
				t.Fatal("异仓/异平台的 meta.pr_ref 应报错")
			}
			if !strings.Contains(err.Error(), "link-pr") {
				t.Errorf("错误应给出可执行提示（重跑 link-pr），实际: %v", err)
			}
			if n := fx.writeCount(); n != 0 {
				t.Errorf("报错不得发请求，桩收到 %d 条", n)
			}
		})
	}
}

// TestPrintCommentsKeepsLatestWindowAndDashesZeroTime：超限时保留最新几轮
// （台账最该看最近），零值时间打 `-` 而不是 0001-01-01。
func TestPrintCommentsKeepsLatestWindowAndDashesZeroTime(t *testing.T) {
	comments := make([]tracker.Comment, 0, commentListLimit+5)
	for i := range commentListLimit + 5 {
		comments = append(comments, tracker.Comment{ID: fmt.Sprintf("%d", i), Author: "alice", Body: fmt.Sprintf("c%d", i)})
	}
	app := &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}}
	if err := app.printComments(tracker.CommentRef{Number: 5}, comments, false); err != nil {
		t.Fatal(err)
	}
	out := app.out()
	if !strings.Contains(out, "已省略更早的 5 条") {
		t.Errorf("截断应报出被省略的较早条数，实际:\n%s", out)
	}
	if !strings.Contains(out, " c24") {
		t.Errorf("应保留最新一条（c24），实际:\n%s", out)
	}
	if strings.Contains(out, " c4\n") || strings.Contains(out, " c0") {
		t.Errorf("不应展示被省略的最旧几条，实际:\n%s", out)
	}
	if !strings.Contains(out, " - ") {
		t.Errorf("零值时间应打 `-`，实际:\n%s", out)
	}

	app.Stdout = &strings.Builder{}
	app.uiOut = nil // ui.Env 缓存了旧 writer
	if err := app.printComments(tracker.CommentRef{Number: 5}, comments[:1], true); err != nil {
		t.Fatal(err)
	}
	if got := app.out(); !strings.Contains(got, `"created_at": "-"`) || strings.Contains(got, "0001-01-01") {
		t.Errorf("--json 也应把零值时间打成 `-`，实际: %s", got)
	}
}

func TestFirstLineHandlesCRLF(t *testing.T) {
	cases := map[string]string{
		"a\nb":       "a",
		"a\r\nb":     "a",
		"a\rb":       "a",
		"a":          "a",
		"\r\nsecond": "",
	}
	for in, want := range cases {
		if got := firstLine(in); got != want {
			t.Errorf("firstLine(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestTrackerLinkPRWritesMetaAndRejectsForeignRepo：link-pr 只接受与 config
// 同仓的 URL（否则评论会发到另一个仓的号码上）。
func TestTrackerLinkPRWritesMetaAndRejectsForeignRepo(t *testing.T) {
	fx := newBodyFixture(t, "body")
	_, app, ref, taskDir := onlineProject(t, fx)
	if err := app.cmdTask([]string{"tracker", "link-pr", ref, "https://github.com/o/r/pull/9"}); err != nil {
		t.Fatalf("link-pr 失败: %v", err)
	}
	ti, err := task.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := ti.Meta()["pr_ref"].(string); got != "github:o/r#9" {
		t.Errorf("meta.pr_ref = %q", got)
	}
	if err := app.cmdTask([]string{"tracker", "link-pr", ref, "https://github.com/other/repo/pull/3"}); err == nil {
		t.Error("异仓 PR URL 应报错")
	}
	if err := app.cmdTask([]string{"tracker", "link-pr", ref, "https://dev.azure.com/o/p/_git/r/pullrequest/3"}); err == nil {
		t.Error("Azure PR URL 应报错（无评论端点）")
	}
}

func TestParsePullURL(t *testing.T) {
	cases := []struct {
		url                   string
		platform, owner, proj string
		number                int
		wantErr               bool
	}{
		{url: "https://github.com/o/r/pull/9", platform: "github", owner: "o", proj: "r", number: 9},
		{url: "https://github.com/o/r/pull/9/files", wantErr: true},
		{url: "https://github.com/o/pull/9", wantErr: true},
		{url: "https://gitlab.com/g/p/-/merge_requests/7", platform: "gitlab", owner: "g", proj: "p", number: 7},
		{url: "https://gitlab.com/g/sub/p/-/merge_requests/7/", platform: "gitlab", owner: "g/sub", proj: "p", number: 7},
		{url: "https://dev.azure.com/o/p/_git/r/pullrequest/3", wantErr: true},
		{url: "https://example.com/o/r/pull/9", platform: "github", owner: "o", proj: "r", number: 9}, // GHE 域名任意
		{url: "https://github.com/o/r/pulls", wantErr: true},
		{url: "https://example.com/fix/pull/request", wantErr: true},
		{url: "https://github.com/o/r/issues/9", wantErr: true},
	}
	for _, c := range cases {
		platform, owner, proj, number, err := parsePullURL(c.url)
		if c.wantErr {
			if err == nil {
				t.Errorf("parsePullURL(%q) 应报错，得到 %s/%s/%s#%d", c.url, platform, owner, proj, number)
			}
			continue
		}
		if err != nil {
			t.Errorf("parsePullURL(%q) 错误: %v", c.url, err)
			continue
		}
		if platform != c.platform || owner != c.owner || proj != c.proj || number != c.number {
			t.Errorf("parsePullURL(%q) = %s/%s/%s#%d", c.url, platform, owner, proj, number)
		}
	}
}
