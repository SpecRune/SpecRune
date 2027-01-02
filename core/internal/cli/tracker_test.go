package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/specrune"
)

// trackerFixture 组装一个假的 GitHub：/repos/o/r 探测、/issues/{n} get/patch、/issues POST。
type trackerFixture struct {
	t        *testing.T
	server   *httptest.Server
	created  *map[string]any
	updated  *map[string]any
	createdN int
}

func newTrackerFixture(t *testing.T) *trackerFixture {
	t.Helper()
	fx := &trackerFixture{
		t:        t,
		created:  &map[string]any{},
		updated:  &map[string]any{},
		createdN: 42,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cr3t-value-xyz" {
			t.Errorf("missing Bearer: %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"name":"r"}`)
	})
	mux.HandleFunc("GET /repos/o/r/issues/5", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"number":5,"title":"t","body":"b","state":"open","html_url":"https://github.com/o/r/issues/5"}`)
	})
	mux.HandleFunc("POST /repos/o/r/issues", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		*fx.created = in
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"number":%d,"title":"t","body":"b","state":"open","html_url":"https://github.com/o/r/issues/%d"}`, fx.createdN, fx.createdN)
	})
	mux.HandleFunc("PATCH /repos/o/r/issues/5", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		*fx.updated = in
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"number":5,"title":"t","body":"b","state":"closed","html_url":"https://github.com/o/r/issues/5"}`)
	})
	// issue 与 PR 的评论在 GitHub 上是同一路径；json 检查点的清单/追加都打这里。
	mux.HandleFunc("GET /repos/o/r/issues/{n}/comments", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":71,"body":"台账","created_at":"2026-12-01T10:00:00Z","user":{"login":"alice"}}]`)
	})
	mux.HandleFunc("POST /repos/o/r/issues/{n}/comments", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":71,"body":%q,"created_at":"2026-12-01T10:00:00Z","user":{"login":"alice"}}`, in["body"])
	})
	fx.server = httptest.NewServer(mux)
	t.Cleanup(fx.server.Close)
	return fx
}

// writeTrackerConfig 把 external_tracker 段写进 config.yaml（测试直写，不经 init）。
func writeTrackerConfig(t *testing.T, root, baseURL string) {
	t.Helper()
	path := filepath.Join(disk.WorkflowDir(root), "config.yaml")
	body := "# SpecRune Configuration\n\n" +
		"external_tracker:\n" +
		"  type: github\n" +
		"  owner: o\n" +
		"  project: r\n" +
		"  token_env: TRACKER_TEST_TOKEN\n" +
		"  base_url: " + baseURL + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initTrackerTestProject(t *testing.T) (string, *App) {
	t.Helper()
	root, app := initProject(t)
	t.Setenv("TRACKER_TEST_TOKEN", "s3cr3t-value-xyz")
	return root, app
}

// writeTaskJSON 创建一个任务（slug 为主体，日期前缀由 create 用今天的日期补），
func writeTaskJSON(t *testing.T, root, slug, status string) (taskDir, ref string) {
	t.Helper()
	res, err := specrune.CreateTask(root, specrune.CreateParams{
		Title:       "测试任务",
		Description: "测试任务描述",
		Slug:        slug,
	})
	if err != nil {
		t.Fatalf("CreateTask failed: %v", err)
	}
	taskDir = res.TaskDir
	if status != "" {
		if _, err := specrune.SetTaskStatus(root, taskDir, status, ""); err != nil {
			t.Fatalf("SetTaskStatus failed: %v", err)
		}
	}
	ref = time.Now().Format("01-02") + "-" + slug
	return taskDir, ref
}

func TestTrackerInitWritesConfigAndProbes(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)

	// init 无旗标 → 读配置 + 探测 + 写 meta.tracker（需要任务）
	taskDir, ref := writeTaskJSON(t, root, "tracker-init", "planning")
	if err := app.cmdTask([]string{"tracker", "init", ref}); err != nil {
		t.Fatalf("tracker init failed: %v", err)
	}

	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := task.Meta()["tracker"]; got != "github:o/r" {
		t.Errorf("meta.tracker = %v, want github:o/r", got)
	}
}

// TestTaskTrackerInitNoProbeWritesWithoutToken：--no-probe 在 token 缺失、
// 网络不可达时也必须把配置段写进去。setup 阶段只落「选哪种追踪」这个项目级
// 决定，token 是机器级凭证。
func TestTaskTrackerInitNoProbeWritesWithoutToken(t *testing.T) {
	root, app := initProject(t)
	t.Setenv("TRACKER_TEST_TOKEN", "")
	// 平台字段指向一定拒绝连接的地址：真去探测就会失败。
	if err := app.cmdTask([]string{"tracker", "init", "--type", "github", "--owner", "o",
		"--project", "r", "--token-env", "TRACKER_TEST_TOKEN",
		"--base-url", "http://127.0.0.1:1", "--no-probe"}); err != nil {
		t.Fatalf("tracker init --no-probe 失败: %v", err)
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("--no-probe 应照常写入 external_tracker 段")
	}
	if ext.Type != "github" || ext.Owner != "o" || ext.Project != "r" {
		t.Errorf("段内容 = %+v", ext)
	}
	// 首次配置落下的段必须显式带 mode: online。缺 mode 会按 local 读，
	// `task tracker adopt` 随之拒绝，setup 的落盘动作等于零效果。
	if !ext.IsOnline() {
		t.Errorf("首写段应为 online，实际 %+v", ext)
	}
	// token 缺失仍不落值（config 是入库文件）。
	if strings.Contains(app.out(), "TRACKER_TEST_TOKEN=") {
		t.Errorf("输出不该带 token 值: %s", app.out())
	}
}

// TestTaskTrackerInitWithoutNoProbeStillRequiresToken：去掉 --no-probe 时
// 行为不变——token 缺失直接报错（同一处旧的契约，防止 --no-probe 把默认路径也改软）。
func TestTaskTrackerInitWithoutNoProbeStillRequiresToken(t *testing.T) {
	_, app := initProject(t)
	t.Setenv("TRACKER_TEST_TOKEN", "")
	err := app.cmdTask([]string{"tracker", "init", "--type", "github", "--owner", "o",
		"--project", "r", "--token-env", "TRACKER_TEST_TOKEN",
		"--base-url", "http://127.0.0.1:1"})
	if err == nil {
		t.Fatal("token 缺失且未给 --no-probe 应报错")
	}
	if !strings.Contains(err.Error(), "TRACKER_TEST_TOKEN") {
		t.Errorf("报错应点明环境变量名: %v", err)
	}
}

// TestTrackerInitNoProbeJSONReportsUnprobed：--json 载荷的 probed 必须
// 说真话，否则机器调用方会把「没探测」当成「探测通过」。
func TestTrackerInitNoProbeJSONReportsUnprobed(t *testing.T) {
	_, app := initProject(t)
	t.Setenv("TRACKER_TEST_TOKEN", "")
	if err := app.cmdTask([]string{"tracker", "init", "--type", "github", "--owner", "o",
		"--project", "r", "--token-env", "TRACKER_TEST_TOKEN",
		"--base-url", "http://127.0.0.1:1", "--no-probe", "--json"}); err != nil {
		t.Fatalf("tracker init --json --no-probe 失败: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(app.out()), &payload); err != nil {
		t.Fatalf("--json 输出不是合法 JSON: %v\n%s", err, app.out())
	}
	if got, _ := payload["probed"].(bool); got {
		t.Errorf("probed 应为 false，载荷 = %v", payload)
	}
}

func TestTrackerInitWithFlagsWritesConfigSection(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	// 不写 config.yaml：init 用旗标写段
	err := app.cmdTask([]string{"tracker", "init",
		"--type", "github", "--owner", "o", "--project", "r",
		"--token-env", "TRACKER_TEST_TOKEN", "--base-url", fixture.server.URL})
	if err != nil {
		t.Fatalf("tracker init with flags failed: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(disk.WorkflowDir(root), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if !strings.Contains(content, "external_tracker:") {
		t.Error("config.yaml missing external_tracker section")
	}
	if !strings.Contains(content, "type: github") {
		t.Errorf("config.yaml missing type: github:\n%s", content)
	}
	if strings.Contains(content, "s3cr3t-value-xyz") {
		t.Error("token value leaked into config.yaml")
	}
	if strings.Contains(content, "work_item_type") {
		t.Errorf("空 work_item_type 不应写盘:\n%s", content)
	}
}

func TestTrackerLinkWritesMetaAndPRURL(t *testing.T) {
	root, app := initTrackerTestProject(t)
	writeTrackerConfig(t, root, "http://127.0.0.1:1") // URL 解析不访问网络
	taskDir, ref := writeTaskJSON(t, root, "tracker-link", "planning")

	url := "https://github.com/o/r/issues/5"
	if err := app.cmdTask([]string{"tracker", "link", ref, url}); err != nil {
		t.Fatalf("tracker link failed: %v", err)
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := task.Meta()["tracker"]; got != "github:o/r#5" {
		t.Errorf("meta.tracker = %v, want github:o/r#5", got)
	}
	if got := task.Raw["pr_url"]; got != url {
		t.Errorf("pr_url = %v, want %s", got, url)
	}
}

func TestTrackerLinkRejectsMismatchedPlatform(t *testing.T) {
	root, app := initTrackerTestProject(t)
	writeTrackerConfig(t, root, "http://127.0.0.1:1")
	_, ref := writeTaskJSON(t, root, "tracker-mismatch", "planning")

	err := app.cmdTask([]string{"tracker", "link", ref,
		"https://gitlab.com/g/p/-/issues/3"})
	if err == nil {
		t.Fatal("link with mismatched platform should fail")
	}
	if !strings.Contains(err.Error(), "gitlab") {
		t.Errorf("error should name the URL platform: %v", err)
	}
}

func TestTrackerPushCreatesIssue(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	taskDir, ref := writeTaskJSON(t, root, "tracker-push", "in_progress")

	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("tracker push failed: %v", err)
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := task.Meta()["tracker"]; got != "github:o/r#42" {
		t.Errorf("meta.tracker = %v, want github:o/r#42", got)
	}
	if got := task.Raw["pr_url"]; got != "https://github.com/o/r/issues/42" {
		t.Errorf("pr_url = %v", got)
	}
	if *fixture.created == nil || (*fixture.created)["title"] != "测试任务" {
		t.Errorf("create body = %v", *fixture.created)
	}
}

func TestTrackerPushUpdatesExistingIssue(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	taskDir, ref := writeTaskJSON(t, root, "tracker-update", "completed")
	if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}

	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("tracker push failed: %v", err)
	}
	if (*fixture.updated)["state"] != "closed" {
		t.Errorf("push did not close issue: %v", *fixture.updated)
	}
	if (*fixture.updated)["state_reason"] != "completed" {
		t.Errorf("push did not set state_reason=completed: %v", *fixture.updated)
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := task.Meta()["tracker_remote_state"]; got != "closed" {
		t.Errorf("tracker_remote_state = %v, want closed", got)
	}
}

// TestTrackerPushPlanningKeepsOpen：planning/in_progress → open（不带 state_reason）。
func TestTrackerPushPlanningKeepsOpen(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	taskDir, ref := writeTaskJSON(t, root, "tracker-planning", "in_progress")
	if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}

	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("tracker push failed: %v", err)
	}
	if (*fixture.updated)["state"] != "open" {
		t.Errorf("in_progress push did not set state=open: %v", *fixture.updated)
	}
	if _, hasReason := (*fixture.updated)["state_reason"]; hasReason {
		t.Errorf("in_progress push 不应带 state_reason: %v", *fixture.updated)
	}
}

// TestTrackerPushCanceledMapsToClosedNotPlanned：canceled → closed + not_planned。
func TestTrackerPushCanceledMapsToClosedNotPlanned(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	taskDir, ref := writeTaskJSON(t, root, "tracker-canceled", "canceled")
	if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}

	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("tracker push failed: %v", err)
	}
	if (*fixture.updated)["state"] != "closed" {
		t.Errorf("canceled push did not close issue: %v", *fixture.updated)
	}
	if (*fixture.updated)["state_reason"] != "not_planned" {
		t.Errorf("canceled push did not set state_reason=not_planned: %v", *fixture.updated)
	}
}

func TestTrackerPullReadsRemoteState(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	taskDir, ref := writeTaskJSON(t, root, "tracker-pull", "in_progress")
	if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}

	if err := app.cmdTask([]string{"tracker", "pull", ref}); err != nil {
		t.Fatalf("tracker pull failed: %v", err)
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := task.Meta()["tracker_remote_state"]; got != "open" {
		t.Errorf("tracker_remote_state = %v, want open", got)
	}
	if task.Status != "in_progress" {
		t.Errorf("local status changed: %s", task.Status)
	}
}

func TestTrackerPullRequiresLink(t *testing.T) {
	root, app := initTrackerTestProject(t)
	writeTrackerConfig(t, root, "http://127.0.0.1:1")
	_, ref := writeTaskJSON(t, root, "tracker-nolink", "planning")

	err := app.cmdTask([]string{"tracker", "pull", ref})
	if err == nil {
		t.Fatal("pull without a linked issue should fail")
	}
}

func TestTrackerInitWorkItemTypeFlag(t *testing.T) {
	root, app := initProject(t)
	t.Setenv("TRACKER_TEST_TOKEN", "")
	if err := app.cmdTask([]string{"tracker", "init",
		"--type", "azure-devops", "--owner", "o", "--project", "p", "--token-env", "T",
		"--work-item-type", "User Story", "--no-probe"}); err != nil {
		t.Fatalf("init azure work item type failed: %v", err)
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok || ext.WorkItemType != "User Story" {
		t.Fatalf("work_item_type 未落盘: %+v", ext)
	}

	// 非 Azure 平台给了工单类型要报错，不能静默丢弃。
	_, app2 := initProject(t)
	err = app2.cmdTask([]string{"tracker", "init",
		"--type", "github", "--owner", "o", "--project", "p", "--token-env", "T",
		"--work-item-type", "User Story", "--no-probe"})
	if err == nil || !strings.Contains(err.Error(), "只用于 Azure DevOps") {
		t.Fatalf("非 Azure 平台应拒绝 work_item_type，实际: %v", err)
	}
}

func TestInitTrackerWorkItemTypeWritesAndFillsGap(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "azure-devops",
		"--tracker-owner", "o", "--tracker-project", "p", "--tracker-token-env", "T",
		"--tracker-work-item-type", "User Story", "--json"}); code != 0 {
		t.Fatalf("退出码 = %d：\n%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok || ext.WorkItemType != "User Story" {
		t.Fatalf("work_item_type 未落盘: %+v", ext)
	}
}

func TestInitTrackerWorkItemTypeFillsGapAndRejectsMismatch(t *testing.T) {
	app, root := newInitApp(t)
	// 已有 Azure 段缺 work_item_type：旗标补上。
	section := "external_tracker:\n  mode: online\n  type: azure-devops\n  owner: o\n  project: p\n  token_env: TRACKER_TEST_TOKEN\n"
	if err := os.MkdirAll(disk.WorkflowDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(disk.WorkflowDir(root), "config.yaml"), []byte("# SpecRune Configuration\n\n"+section), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init", "--tracker-work-item-type", "Bug", "--json"}); code != 0 {
		t.Fatalf("补空位失败，退出码 = %d：\n%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok || ext.WorkItemType != "Bug" {
		t.Fatalf("work_item_type 未补齐: %+v", ext)
	}
	// 已有值与旗标不一致：硬错不覆盖。
	if code := app.Run([]string{"init", "--tracker-work-item-type", "Task", "--json"}); code == 0 {
		t.Fatal("不一致应报错，实际退出码 0")
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "不一致") {
		t.Fatalf("不一致应报错: %s", app.Stderr.(*strings.Builder).String())
	}
}

func TestTrackerInitRefusesToOverwriteExistingSection(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)

	err := app.cmdTask([]string{"tracker", "init",
		"--type", "github", "--owner", "o", "--project", "r",
		"--token-env", "TRACKER_TEST_TOKEN", "--base-url", fixture.server.URL})
	if err != nil {
		t.Fatalf("first init failed: %v", err)
	}

	// 第二次 init（换 owner 模拟误写）：应拒绝覆盖，而不是悄悄改掉用户配置
	err = app.cmdTask([]string{"tracker", "init",
		"--type", "github", "--owner", "changed", "--project", "r",
		"--token-env", "TRACKER_TEST_TOKEN", "--base-url", fixture.server.URL})
	if err == nil {
		t.Fatal("init should refuse to overwrite an existing external_tracker section")
	}
	if !strings.Contains(err.Error(), "拒绝覆盖") {
		t.Errorf("error should name the refusal: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(disk.WorkflowDir(root), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "owner: o") {
		t.Errorf("owner was overwritten:\n%s", raw)
	}
}

func TestTrackerLinkRejectsMismatchedRepo(t *testing.T) {
	root, app := initTrackerTestProject(t)
	writeTrackerConfig(t, root, "http://127.0.0.1:1")
	_, ref := writeTaskJSON(t, root, "tracker-repo-mismatch", "planning")

	err := app.cmdTask([]string{"tracker", "link", ref,
		"https://github.com/o/other/issues/5"})
	if err == nil {
		t.Fatal("link with mismatched owner/project should fail")
	}
	if !strings.Contains(err.Error(), "不一致") {
		t.Errorf("error should name the mismatch: %v", err)
	}
}

func TestTrackerPushBodyUsesRepoRelativePRDPath(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	_, ref := writeTaskJSON(t, root, "tracker-relpath", "in_progress")

	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	body, _ := (*fixture.created)["body"].(string)
	if strings.Contains(body, "/mnt/c/") || strings.Contains(body, "C:\\") {
		t.Errorf("issue body leaks absolute local path: %q", body)
	}
	if !strings.Contains(body, ".specrune/tasks/") {
		t.Errorf("issue body should contain repo-relative PRD path: %q", body)
	}
}

// TestTrackerInitUsageBeatsEnvironmentError：用法错误必须以退出码 2 报出，
// 即使 Cwd 根本不是项目（Cwd 无 .specrune）。
func TestTrackerInitUsageBeatsEnvironmentError(t *testing.T) {
	app := newHelpApp(t) // Cwd 是无 .specrune 的临时目录

	for _, args := range [][]string{
		{"tracker", "init", "--owner", "o"},                       // 缺 --type/--project
		{"tracker", "init", "--type", "github"},                   // 缺 --owner/--project
		{"tracker", "init", "--type", "github", "--project", "r"}, // 缺 --owner
	} {
		err := app.cmdTask(args)
		var ue *UsageError
		if !errors.As(err, &ue) {
			t.Errorf("%v 应返回 UsageError，得到: %v", args, err)
			continue
		}
		if !strings.Contains(ue.Msg, "--type") {
			t.Errorf("%v 报错未给出参数形态: %s", args, ue.Msg)
		}
		if code := app.Run(append([]string{"task"}, args...)); code != 2 {
			t.Errorf("%v 退出码 = %d, want 2", args, code)
		}
	}
}
