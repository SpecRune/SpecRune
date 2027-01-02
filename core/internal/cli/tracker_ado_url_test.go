package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// TestDetectTrackerFromRemoteAzureServer 钉住自托管 ADO 的 remote 形态：
// base_url 到 collection 之前为止（通常只有 tfs 虚拟目录），owner 是 collection。
func TestDetectTrackerFromRemoteAzureServer(t *testing.T) {
	cases := []struct {
		name    string
		remote  string
		owner   string
		project string
		base    string
	}{
		{"带 tfs 与 collection", "https://tfs.company.com/tfs/DefaultCollection/project/_git/repo",
			"DefaultCollection", "project", "https://tfs.company.com/tfs"},
		{"内网 http 带端口", "http://127.0.0.1:8080/tfs/DefaultCollection/project/_git/repo",
			"DefaultCollection", "project", "http://127.0.0.1:8080/tfs"},
		{"无 tfs 虚拟目录", "https://ado.company.com/DefaultCollection/project/_git/repo",
			"DefaultCollection", "project", "https://ado.company.com"},
		{"scp 形态（无 scheme 按 https）", "git@tfs.company.com:tfs/DefaultCollection/project/_git/repo",
			"DefaultCollection", "project", "https://tfs.company.com/tfs"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, ok := DetectTrackerFromRemote(c.remote)
			if !ok {
				t.Fatalf("%s 应被认成 azure-devops", c.remote)
			}
			if cfg.Type != "azure-devops" || cfg.Owner != c.owner || cfg.Project != c.project || cfg.BaseURL != c.base {
				t.Fatalf("探测结果 = %+v，想要 owner=%s project=%s base=%s", cfg, c.owner, c.project, c.base)
			}
		})
	}

	// `_git` 前只有一段（没有 collection）时无法确定 owner，宁可退回交互问答。
	if _, ok := DetectTrackerFromRemote("https://git.company.com/project/_git/repo"); ok {
		t.Error("缺 collection 一段时不该猜出 owner")
	}
	// 品牌 host 仍按品牌走，不被 Server 分支抢走。
	if cfg, ok := DetectTrackerFromRemote("https://gitlab.corp/g/sub/p.git"); !ok || cfg.Type != "gitlab" {
		t.Errorf("自托管 GitLab 不该被认成 ADO Server: %+v ok=%v", cfg, ok)
	}
}

// TestParseADOWorkItemURLShapes：同一段 URL 在不同 config 下含义不同，判据只能来自
// config（`/tfs/{project}` 与 `/{collection}/{project}` 同形）。
func TestParseADOWorkItemURLShapes(t *testing.T) {
	cases := []struct {
		name    string
		cfg     tracker.Config
		url     string
		owner   string
		project string
		number  int
	}{
		{"云", tracker.Config{Type: "azure-devops", Owner: "org", Project: "proj"},
			"https://dev.azure.com/org/proj/_workitems/edit/42", "org", "proj", 42},
		{"旧域名 org 在 host", tracker.Config{Type: "azure-devops", Owner: "org", Project: "proj",
			BaseURL: "https://org.visualstudio.com"},
			"https://org.visualstudio.com/proj/_workitems/edit/42", "org", "proj", 42},
		{"Server 带 tfs", tracker.Config{Type: "azure-devops", Owner: "DefaultCollection", Project: "proj",
			BaseURL: "https://tfs.corp/tfs"},
			"https://tfs.corp/tfs/DefaultCollection/proj/_workitems/edit/42", "DefaultCollection", "proj", 42},
		{"Server 无 tfs", tracker.Config{Type: "azure-devops", Owner: "DefaultCollection", Project: "proj",
			BaseURL: "https://ado.corp"},
			"https://ado.corp/DefaultCollection/proj/_workitems/edit/42", "DefaultCollection", "proj", 42},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := c.cfg
			owner, project, number, err := parseADOWorkItemURL(c.url, &cfg)
			if err != nil {
				t.Fatalf("%s 应能解析: %v", c.url, err)
			}
			if owner != c.owner || project != c.project || number != c.number {
				t.Fatalf("解析 = %s/%s #%d，想要 %s/%s #%d", owner, project, number, c.owner, c.project, c.number)
			}
		})
	}
}

// TestParseADOWorkItemURLRejectsMismatch：错位时给「按当前 config 期望的形态」，
// 不猜 owner——猜错会打到别的路径上。
func TestParseADOWorkItemURLRejectsMismatch(t *testing.T) {
	server := tracker.Config{Type: "azure-devops", Owner: "DefaultCollection", Project: "proj",
		BaseURL: "https://tfs.corp/tfs"}

	// 少了 collection 一层：以前会被读成 owner=tfs。
	if _, _, _, err := parseADOWorkItemURL("https://tfs.corp/tfs/proj/_workitems/edit/42", &server); err == nil {
		t.Fatal("少 collection 一层时应报错")
	} else if !strings.Contains(err.Error(), "https://tfs.corp/tfs/DefaultCollection/proj/_workitems/edit/{id}") {
		t.Errorf("错误应给出按 config 期望的形态，实际: %v", err)
	}

	// project 对不上。
	wrongProject := "https://tfs.corp/tfs/DefaultCollection/other/_workitems/edit/42"
	if _, _, _, err := parseADOWorkItemURL(wrongProject, &server); err == nil {
		t.Fatal("project 不一致时应报错")
	}

	// host 不同源：URL 指向另一个站点。
	cloud := tracker.Config{Type: "azure-devops", Owner: "org", Project: "proj"}
	if _, _, _, err := parseADOWorkItemURL("https://tfs.corp/tfs/org/proj/_workitems/edit/42", &cloud); err == nil ||
		!strings.Contains(err.Error(), "主机") {
		t.Fatalf("异源 host 应报错并点名，实际: %v", err)
	}

	// 旧域名路径里不能重复 org。
	legacy := tracker.Config{Type: "azure-devops", Owner: "org", Project: "proj", BaseURL: "https://org.visualstudio.com"}
	if _, _, _, err := parseADOWorkItemURL("https://org.visualstudio.com/org/proj/_workitems/edit/42", &legacy); err == nil {
		t.Fatal("旧域名路径里重复 org 时应报错")
	}
}

// TestShouldAskTrackerBaseURL：只对 azure 的空 base_url 问；给了旗标、云上、其它平台都不问。
func TestShouldAskTrackerBaseURL(t *testing.T) {
	cases := []struct {
		name        string
		cfg         tracker.Config
		interactive bool
		want        bool
	}{
		{"自托管 azure + 交互", tracker.Config{Type: "azure-devops"}, true, true},
		{"已给 base_url", tracker.Config{Type: "azure-devops", BaseURL: "https://tfs.corp/tfs"}, true, false},
		{"非交互", tracker.Config{Type: "azure-devops"}, false, false},
		{"github 不问", tracker.Config{Type: "github"}, true, false},
	}
	for _, c := range cases {
		if got := shouldAskTrackerBaseURL(c.cfg, c.interactive); got != c.want {
			t.Errorf("%s: = %v，想要 %v", c.name, got, c.want)
		}
	}
}

// TestAskTrackerBaseURL：空输入 = 云；非法 URL 报用法错而不是落进配置。
func TestAskTrackerBaseURL(t *testing.T) {
	newApp := func(stdin string) *App {
		return &App{Version: "test", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
			Stdin: strings.NewReader(stdin), Cwd: t.TempDir()}
	}

	app := newApp("https://tfs.corp/tfs\n")
	if got, err := app.askTrackerBaseURL(); err != nil || got != "https://tfs.corp/tfs" {
		t.Fatalf("ask = %q, err=%v", got, err)
	}

	app = newApp("\n")
	if got, err := app.askTrackerBaseURL(); err != nil || got != "" {
		t.Fatalf("回车应为云（空），实际 %q err=%v", got, err)
	}

	app = newApp("tfs.corp\n")
	if _, err := app.askTrackerBaseURL(); err == nil || !strings.Contains(err.Error(), "scheme") {
		t.Fatalf("缺 scheme 应报用法错，实际: %v", err)
	}
}

// TestTrackerLinkAzureServerWorkItemURL：整条 link 路径（config 判据 + 落库）。
func TestTrackerLinkAzureServerWorkItemURL(t *testing.T) {
	root, app := initProject(t)
	cfgPath := filepath.Join(disk.WorkflowDir(root), "config.yaml")
	body := "# SpecRune Configuration\n\nexternal_tracker:\n" +
		"  mode: online\n  type: azure-devops\n  owner: DefaultCollection\n  project: proj\n" +
		"  token_env: TRACKER_TEST_TOKEN\n  base_url: https://tfs.corp/tfs\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	taskDir, ref := writeTaskJSON(t, root, "ado-link", "planning")

	url := "https://tfs.corp/tfs/DefaultCollection/proj/_workitems/edit/42"
	if err := app.cmdTask([]string{"tracker", "link", ref, url}); err != nil {
		t.Fatalf("link: %v", err)
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := task.Meta()["tracker"]; got != "azure-devops:DefaultCollection/proj#42" {
		t.Errorf("meta.tracker = %v", got)
	}

	// 少 collection 一层的 URL 必须被拒，而且说明期望形态。
	err = app.cmdTask([]string{"tracker", "link", ref, "https://tfs.corp/tfs/proj/_workitems/edit/42"})
	if err == nil || !strings.Contains(err.Error(), "DefaultCollection") {
		t.Fatalf("错位 URL 应被拒并点明配置期望，实际: %v", err)
	}
}
