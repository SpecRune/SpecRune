package tracker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseCommentTimestamp(t *testing.T) {
	cases := []string{
		"2026-12-01T10:00:00Z",
		"2026-12-01T10:00:00.123Z",
		"2026-12-01T10:00:00.1234567Z",
		"2026-12-01T10:00:00+08:00",
	}
	for _, raw := range cases {
		if got := ParseCommentTimestamp(raw); got.IsZero() {
			t.Errorf("ParseCommentTimestamp(%q) = zero", raw)
		}
	}
	if got := ParseCommentTimestamp("not a time"); !got.IsZero() {
		t.Errorf("ParseCommentTimestamp(garbage) = %v, want zero", got)
	}
}

func TestParseReference(t *testing.T) {
	cases := []struct {
		in      string
		want    string // expected String()
		wantErr bool
	}{
		{"github:my-org/my-repo#12", "github:my-org/my-repo#12", false},
		{"gitlab:my-group/my-project#3", "gitlab:my-group/my-project#3", false},
		{"gitlab:my-group/subgroup/my-project#7", "gitlab:my-group/subgroup/my-project#7", false},
		{"azure-devops:my-org/my-project#42", "azure-devops:my-org/my-project#42", false},
		{"github:my-org/my-repo", "", true},   // 缺 #number
		{"github:my-org/my-repo#0", "", true}, // number 必须 > 0
		{"", "", true},
		{"no-platform", "", true},
		{"github:my-org/my-repo#abc", "", true},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			ref, err := ParseReference(c.in)
			if c.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %+v", c.in, ref)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", c.in, err)
			}
			if ref.String() != c.want {
				t.Errorf("round-trip: got %q, want %q", ref.String(), c.want)
			}
		})
	}
}

func TestRepoReference(t *testing.T) {
	ref := RepoReference("github", "my-org", "my-repo")
	if ref.String() != "github:my-org/my-repo" {
		t.Errorf("got %q", ref.String())
	}
	if ref.Number != 0 {
		t.Errorf("Number = %d, want 0", ref.Number)
	}
}

func TestConfigValidate(t *testing.T) {
	good := Config{Type: "github", Owner: "o", Project: "p", TokenEnv: "GITHUB_TOKEN"}
	if err := good.Validate(); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
	bad := Config{Type: "unknown", Owner: "o", Project: "p", TokenEnv: "T"}
	if err := bad.Validate(); err == nil {
		t.Error("unknown type accepted")
	}
	missing := Config{Type: "github", Owner: "", Project: "p", TokenEnv: "T"}
	if err := missing.Validate(); err == nil {
		t.Error("missing owner accepted")
	}
	az := Config{Type: "azure", Owner: "o", Project: "p", TokenEnv: "T", WorkItemType: "User Story"}
	if err := az.Validate(); err != nil {
		t.Errorf("Azure 项目工单类型应可用: %v", err)
	}
	ghWithType := Config{Type: "github", Owner: "o", Project: "p", TokenEnv: "T", WorkItemType: "User Story"}
	if err := ghWithType.Validate(); err == nil {
		t.Error("非 Azure 平台接受 work_item_type")
	}
}

func TestNewUnknownPlatform(t *testing.T) {
	cfg := Config{Type: "jira", Owner: "o", Project: "p", TokenEnv: "T"}
	if _, err := New(cfg, Credential{Token: "tok"}, nil); err == nil {
		t.Error("unknown platform type accepted")
	}
}

// AAD 只跟平台绑定，不跟 host 后缀绑定：base_url 不是云域也可能是云 ADO 走公司
// 网关，那是不是云由端点回答（401/403），不是由 host 名字推定。
func TestNewAllowsAADOnAnyAzureBaseURL(t *testing.T) {
	onprem := Config{Type: "azure-devops", Owner: "o", Project: "p", TokenEnv: "T", BaseURL: "https://tfs.example.com"}
	if _, err := New(onprem, Credential{Token: "tok", Scheme: SchemeAAD}, nil); err != nil {
		t.Errorf("AAD 令牌不该被 host 后缀拒绝: %v", err)
	}
	gh := Config{Type: "github", Owner: "o", Project: "p", TokenEnv: "T"}
	if _, err := New(gh, Credential{Token: "tok", Scheme: SchemeAAD}, nil); err == nil {
		t.Error("AAD token accepted for GitHub")
	}
	cloud := Config{Type: "azure-devops", Owner: "o", Project: "p", TokenEnv: "T"}
	if _, err := New(cloud, Credential{Token: "tok", Scheme: SchemeAAD}, nil); err != nil {
		t.Errorf("AAD token rejected for Azure DevOps cloud: %v", err)
	}
}

func TestNewRejectsEmptyToken(t *testing.T) {
	cfg := Config{Type: "github", Owner: "o", Project: "p", TokenEnv: "T"}
	if _, err := New(cfg, Credential{}, nil); err == nil {
		t.Error("empty token accepted")
	}
}

func TestIsAzureCloudBaseURL(t *testing.T) {
	cases := []struct {
		baseURL string
		want    bool
	}{
		{"", true},
		{"https://dev.azure.com", true},
		{"https://contoso.visualstudio.com", true},
		{"https://example.azure.com", true},
		{"https://tfs.example.com", false},
		{"not a url", false},
	}
	for _, c := range cases {
		if got := IsAzureCloudBaseURL(c.baseURL); got != c.want {
			t.Errorf("IsAzureCloudBaseURL(%q) = %v, want %v", c.baseURL, got, c.want)
		}
	}
}

func TestDefaultTokenEnv(t *testing.T) {
	if DefaultTokenEnv("github") != "GITHUB_TOKEN" {
		t.Error("github default")
	}
	if DefaultTokenEnv("gitlab") != "GITLAB_TOKEN" {
		t.Error("gitlab default")
	}
	if DefaultTokenEnv("azure-devops") != "AZURE_DEVOPS_TOKEN" {
		t.Error("azure default")
	}
}

func githubFixture(t *testing.T) (*httptest.Server, *bool, *string, *string) {
	t.Helper()
	gotAuth := false
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("missing Bearer token")
		}
		gotAuth = true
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
		gotBody = fmt.Sprintf("%v", in["title"])
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"number":99,"title":"t","body":"b","state":"open","html_url":"https://github.com/o/r/issues/99"}`)
	})
	mux.HandleFunc("PATCH /repos/o/r/issues/5", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["state"] != "closed" {
			t.Errorf("PATCH did not carry state=closed: %v", in)
		}
		if in["state_reason"] != "completed" {
			t.Errorf("PATCH did not carry state_reason=completed: %v", in)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"number":5,"title":"t","body":"b","state":"closed","html_url":"https://github.com/o/r/issues/5"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &gotAuth, &gotBody, nil
}

func TestGitHubProbeAndGetCreateUpdate(t *testing.T) {
	srv, _, _, _ := githubFixture(t)
	cfg := Config{Type: "github", Owner: "o", Project: "r", TokenEnv: "T", BaseURL: srv.URL}
	gh := &GitHub{cfg: cfg, token: "tok", client: srv.Client()}

	if err := gh.Probe(context.Background()); err != nil {
		t.Fatalf("probe failed: %v", err)
	}

	iss, err := gh.Get(context.Background(), 5)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if iss.Number != 5 || iss.State != "open" {
		t.Errorf("get: got %+v", iss)
	}

	created, err := gh.Create(context.Background(), CreateInput{Title: "t", Body: "b"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.Number != 99 {
		t.Errorf("create: got number %d", created.Number)
	}

	updated, err := gh.Update(context.Background(), 5, UpdateInput{Title: "t", Body: "b", State: "closed", StateReason: "completed"})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if updated.State != "closed" {
		t.Errorf("update: got state %s", updated.State)
	}
}

func gitlabFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v4/projects/g%2Fp", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "tok" {
			t.Errorf("missing PRIVATE-TOKEN")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":1}`)
	})
	mux.HandleFunc("GET /api/v4/projects/g%2Fp/issues/3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"iid":3,"title":"t","description":"b","state":"opened","web_url":"https://gitlab.com/g/p/-/issues/3"}`)
	})
	mux.HandleFunc("POST /api/v4/projects/g%2Fp/issues", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"iid":8,"title":"t","description":"b","state":"opened","web_url":"https://gitlab.com/g/p/-/issues/8"}`)
	})
	mux.HandleFunc("PUT /api/v4/projects/g%2Fp/issues/3", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["state_event"] != "close" {
			t.Errorf("update did not carry state_event=close: %v", in)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"iid":3,"title":"t","description":"b","state":"closed","web_url":"https://gitlab.com/g/p/-/issues/3"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestGitLabProbeGetCreateUpdate(t *testing.T) {
	srv := gitlabFixture(t)
	cfg := Config{Type: "gitlab", Owner: "g", Project: "p", TokenEnv: "T", BaseURL: srv.URL}
	gl := &GitLab{cfg: cfg, token: "tok", client: srv.Client()}

	if err := gl.Probe(context.Background()); err != nil {
		t.Fatalf("probe failed: %v", err)
	}
	iss, err := gl.Get(context.Background(), 3)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if iss.State != "opened" {
		t.Errorf("get state: %s", iss.State)
	}
	created, err := gl.Create(context.Background(), CreateInput{Title: "t", Body: "b"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.Number != 8 {
		t.Errorf("create: number %d", created.Number)
	}
	updated, err := gl.Update(context.Background(), 3, UpdateInput{Title: "t", Body: "b", State: "closed"})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if updated.State != "closed" {
		t.Errorf("update state: %s", updated.State)
	}
}

func TestGitHubAddAndListComments(t *testing.T) {
	posted := false
	mux := http.NewServeMux()
	mux.HandleFunc("POST /repos/o/r/issues/5/comments", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["body"] != "## Round 1\n绿" {
			t.Errorf("comment body: %v", in["body"])
		}
		posted = true
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":71,"body":"## Round 1","created_at":"2026-12-01T10:00:00Z","user":{"login":"alice"}}`)
	})
	mux.HandleFunc("GET /repos/o/r/issues/5/comments", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("per_page"); got != "100" {
			t.Errorf("list comments per_page = %q, want 100（默认 30 条会静默丢台账）", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":71,"body":"a","created_at":"2026-12-01T10:00:00Z","user":{"login":"alice"}},{"id":72,"body":"b","created_at":"2026-12-01T11:00:00Z","user":{"login":"bob"}}]`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	gh := &GitHub{cfg: Config{Type: "github", Owner: "o", Project: "r", TokenEnv: "T", BaseURL: srv.URL}, token: "tok", client: srv.Client()}

	c, err := gh.AddComment(context.Background(), CommentInput{
		Number: 5, PR: true, Body: "## Round 1\n绿",
	})
	if err != nil {
		t.Fatalf("add comment: %v", err)
	}
	if !posted || c.ID != "71" || c.Author != "alice" || c.CreatedAt.IsZero() {
		t.Errorf("add comment: posted=%v got %+v", posted, c)
	}

	list, err := gh.ListComments(context.Background(), CommentRef{Number: 5})
	if err != nil {
		t.Fatalf("list comments: %v", err)
	}
	if len(list) != 2 || list[1].Author != "bob" {
		t.Errorf("list comments: %+v", list)
	}
}

func TestGitLabAddAndListCommentsOnMR(t *testing.T) {
	issuePosted, issueListed := false, false
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v4/projects/g%2Fp/merge_requests/7/notes", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["body"] != "note" {
			t.Errorf("note body: %v", in["body"])
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":31,"body":"note","created_at":"2026-12-01T10:00:00.123Z","author":{"username":"alice"}}`)
	})
	mux.HandleFunc("GET /api/v4/projects/g%2Fp/merge_requests/7/notes", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("per_page") != "100" || q.Get("sort") != "asc" {
			t.Errorf("list notes query = %v（需要 per_page=100 与 sort=asc，否则台账顺序错）", q)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":31,"body":"a","created_at":"2026-12-01T10:00:00Z","author":{"username":"alice"}}]`)
	})
	// issue 与 MR 是两套端点（不像 GitHub 的 issue/PR 同路径），issue 落点
	// 必须打到 issues/{iid}/notes——MR 用例覆盖不到这里。
	mux.HandleFunc("POST /api/v4/projects/g%2Fp/issues/7/notes", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["body"] != "issue note" {
			t.Errorf("issue note body: %v", in["body"])
		}
		issuePosted = true
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":41,"body":"issue note","created_at":"2026-12-01T10:00:00Z","author":{"username":"bob"}}`)
	})
	mux.HandleFunc("GET /api/v4/projects/g%2Fp/issues/7/notes", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("per_page") != "100" || q.Get("sort") != "asc" {
			t.Errorf("list issue notes query = %v（需要 per_page=100 与 sort=asc）", q)
		}
		issueListed = true
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":41,"body":"issue-a","created_at":"2026-12-01T10:00:00Z","author":{"username":"bob"}}]`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	gl := &GitLab{cfg: Config{Type: "gitlab", Owner: "g", Project: "p", TokenEnv: "T", BaseURL: srv.URL}, token: "tok", client: srv.Client()}

	c, err := gl.AddComment(context.Background(), CommentInput{Number: 7, PR: true, Body: "note"})
	if err != nil {
		t.Fatalf("add note: %v", err)
	}
	if c.ID != "31" || c.Author != "alice" {
		t.Errorf("add note: %+v", c)
	}
	list, err := gl.ListComments(context.Background(), CommentRef{Number: 7, PR: true})
	if err != nil {
		t.Fatalf("list notes: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("list notes: %+v", list)
	}

	// issue（非 MR）路径：POST 与 GET 都要落在 issues/{iid}/notes 上。
	if _, err := gl.AddComment(context.Background(), CommentInput{Number: 7, Body: "issue note"}); err != nil {
		t.Fatalf("add issue note: %v", err)
	}
	issueList, err := gl.ListComments(context.Background(), CommentRef{Number: 7})
	if err != nil {
		t.Fatalf("list issue notes: %v", err)
	}
	if len(issueList) != 1 || issueList[0].Body != "issue-a" || issueList[0].Author != "bob" {
		t.Errorf("list issue notes: %+v", issueList)
	}
	if !issuePosted || !issueListed {
		t.Errorf("issue notes 端点未被调用（posted=%v listed=%v）", issuePosted, issueListed)
	}
}

func TestAzureCommentsOnWorkItemAndPRAttempt(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /o/p/_apis/wit/workItems/9/comments", func(w http.ResponseWriter, r *http.Request) {
		if v := r.URL.Query().Get("api-version"); v != azureCommentAPIVersion {
			t.Errorf("comment api-version = %q", v)
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["text"] != "hi" {
			t.Errorf("comment text: %v", in["text"])
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":2,"text":"hi","createdDate":"2026-12-01T10:00:00Z","createdBy":{"displayName":"alice"}}`)
	})
	mux.HandleFunc("GET /o/p/_apis/wit/workItems/9/comments", func(w http.ResponseWriter, r *http.Request) {
		if v := r.URL.Query().Get("$top"); v != "100" {
			t.Errorf("list comments $top = %q, want 100（默认分页会静默截短台账）", v)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"totalCount":2,"comments":[{"id":1,"text":"a","createdDate":"2026-12-01T09:00:00Z","createdBy":{"displayName":"alice"}},{"id":2,"text":"b","createdDate":"2026-12-01T10:00:00Z","createdBy":{"displayName":"bob"}}]}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	az := &Azure{cfg: Config{Type: "azure", Owner: "o", Project: "p", TokenEnv: "T", BaseURL: srv.URL}, token: "tok", client: srv.Client()}

	c, err := az.AddComment(context.Background(), CommentInput{Number: 9, Body: "hi"})
	if err != nil {
		t.Fatalf("add work item comment: %v", err)
	}
	if c.ID != "2" || c.Author != "alice" {
		t.Errorf("add work item comment: %+v", c)
	}
	list, err := az.ListComments(context.Background(), CommentRef{Number: 9})
	if err != nil {
		t.Fatalf("list work item comments: %v", err)
	}
	if len(list) != 2 || list[1].Body != "b" {
		t.Errorf("list work item comments: %+v", list)
	}

	// PR 没有对应端点：必须报错，而不是默默发到 work item 上。
	if _, err := az.AddComment(context.Background(), CommentInput{Number: 9, PR: true, Body: "x"}); err == nil {
		t.Error("azure PR comment should fail")
	}
	if _, err := az.ListComments(context.Background(), CommentRef{Number: 9, PR: true}); err == nil {
		t.Error("azure PR comment list should fail")
	}
}

func azureCommentJSON(id int, text string) string {
	return fmt.Sprintf(`{"id":%d,"text":%q,"createdDate":"2026-12-01T10:00:00Z","createdBy":{"displayName":"alice"}}`, id, text)
}

// TestAzureListCommentsPaginates：totalCount 大于本页条数时紧接
// X-MS-ContinuationToken 追页，不能只拿第一页就当全量。
func TestAzureListCommentsPaginates(t *testing.T) {
	pages := 0
	mux := http.NewServeMux()
	mux.HandleFunc("GET /o/p/_apis/wit/workItems/9/comments", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := q.Get("$top"); got != "100" {
			t.Errorf("$top = %q, want 100", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("continuationToken") {
		case "":
			pages++
			w.Header().Set("X-MS-ContinuationToken", "page-2")
			fmt.Fprintf(w, `{"totalCount":3,"comments":[%s,%s]}`, azureCommentJSON(1, "a"), azureCommentJSON(2, "b"))
		case "page-2":
			pages++
			fmt.Fprintf(w, `{"totalCount":3,"comments":[%s]}`, azureCommentJSON(3, "c"))
		default:
			t.Errorf("unexpected continuationToken %q", q.Get("continuationToken"))
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	az := &Azure{cfg: Config{Type: "azure", Owner: "o", Project: "p", TokenEnv: "T", BaseURL: srv.URL}, token: "tok", client: srv.Client()}

	list, err := az.ListComments(context.Background(), CommentRef{Number: 9})
	if err != nil {
		t.Fatalf("list comments: %v", err)
	}
	if len(list) != 3 || list[2].Body != "c" {
		t.Errorf("分页后应拿到全部 3 条: %+v", list)
	}
	if pages != 2 {
		t.Errorf("应追两页，实际 %d 页", pages)
	}
}

// TestAzureListCommentsRefusesPartialWithoutToken：totalCount 说还有，但又没有
// continuation token——必须报错说明只拿到多少，不能假装全量。
func TestAzureCreateUsesConfiguredWorkItemType(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /o/p/_apis/wit/workitems/{type}", func(w http.ResponseWriter, r *http.Request) {
		if got := r.PathValue("type"); got != "User Story" {
			t.Errorf("work item type = %q, want User Story", got)
		}
		if !strings.Contains(r.URL.EscapedPath(), "User%20Story") {
			t.Errorf("类型名未转义: %s", r.URL.EscapedPath())
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":12,"fields":{"System.Title":"t","System.Description":"b"},"_links":{"html":{"href":"https://dev.azure.com/o/p/_workitems/edit/12"}}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := Config{Type: "azure-devops", Owner: "o", Project: "p", TokenEnv: "T", BaseURL: srv.URL, WorkItemType: "User Story"}
	az := &Azure{cfg: cfg, token: "tok", client: srv.Client()}
	if _, err := az.Create(context.Background(), CreateInput{Title: "t", Body: "b"}); err != nil {
		t.Fatalf("create failed: %v", err)
	}
}

func TestAzureListCommentsRefusesPartialWithoutToken(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /o/p/_apis/wit/workItems/9/comments", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"totalCount":5,"comments":[%s,%s]}`, azureCommentJSON(1, "a"), azureCommentJSON(2, "b"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	az := &Azure{cfg: Config{Type: "azure", Owner: "o", Project: "p", TokenEnv: "T", BaseURL: srv.URL}, token: "tok", client: srv.Client()}

	_, err := az.ListComments(context.Background(), CommentRef{Number: 9})
	if err == nil {
		t.Fatal("缺 continuation token 时应报错，而不是返回半份台账")
	}
	if !strings.Contains(err.Error(), "2/5") {
		t.Errorf("错误应说明实际只拿到多少条，实际: %v", err)
	}
}

func azureFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /o/p/_apis/wit/workitemtypes", func(w http.ResponseWriter, r *http.Request) {
		// Basic auth with empty username
		u, p, ok := r.BasicAuth()
		if !ok || u != "" || p != "tok" {
			t.Errorf("bad Basic auth: %q %q %v", u, p, ok)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"count":1,"value":[{"name":"Task"}]}`)
	})
	mux.HandleFunc("GET /o/p/_apis/wit/workitems/9", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":9,"fields":{"System.Title":"t","System.Description":"b","System.State":"New"},"_links":{"html":{"href":"https://dev.azure.com/o/p/_workitems/edit/9"}}}`)
	})
	mux.HandleFunc("POST /o/p/_apis/wit/workitems/Task", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Content-Type"), "json-patch") {
			t.Errorf("create did not use JSON Patch: %s", r.Header.Get("Content-Type"))
		}
		var ops []map[string]any
		_ = json.NewDecoder(r.Body).Decode(&ops)
		if len(ops) != 2 {
			t.Errorf("expected 2 patch ops, got %d", len(ops))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":11,"fields":{"System.Title":"t","System.Description":"b","System.State":"New"},"_links":{"html":{"href":"https://dev.azure.com/o/p/_workitems/edit/11"}}}`)
	})
	mux.HandleFunc("PATCH /o/p/_apis/wit/workitems/9", func(w http.ResponseWriter, r *http.Request) {
		var ops []map[string]any
		_ = json.NewDecoder(r.Body).Decode(&ops)
		if len(ops) != 2 {
			t.Errorf("expected 2 patch ops, got %d", len(ops))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":9,"fields":{"System.Title":"t","System.Description":"b","System.State":"Active"},"_links":{"html":{"href":"https://dev.azure.com/o/p/_workitems/edit/9"}}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestAzureProbeGetCreateUpdate(t *testing.T) {
	srv := azureFixture(t)
	cfg := Config{Type: "azure-devops", Owner: "o", Project: "p", TokenEnv: "T", BaseURL: srv.URL}
	az := &Azure{cfg: cfg, token: "tok", client: srv.Client()}

	if err := az.Probe(context.Background()); err != nil {
		t.Fatalf("probe failed: %v", err)
	}
	iss, err := az.Get(context.Background(), 9)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if iss.Title != "t" || iss.State != "New" {
		t.Errorf("get: %+v", iss)
	}
	created, err := az.Create(context.Background(), CreateInput{Title: "t", Body: "b"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.Number != 11 {
		t.Errorf("create: number %d", created.Number)
	}
	updated, err := az.Update(context.Background(), 9, UpdateInput{Title: "t", Body: "b"})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if updated.State != "Active" {
		t.Errorf("update state: %s", updated.State)
	}
}

func TestAzureAADSendsBearer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /o/p/_apis/wit/workitems/9", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer entra-token" {
			t.Errorf("AAD token must be sent as Bearer, got %q", got)
		}
		if _, _, ok := r.BasicAuth(); ok {
			t.Error("AAD request must not also carry Basic auth")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":9,"fields":{"System.Title":"t"}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := Config{Type: "azure-devops", Owner: "o", Project: "p", TokenEnv: "T", BaseURL: srv.URL}
	az := &Azure{cfg: cfg, token: "entra-token", scheme: SchemeAAD, client: srv.Client()}
	if _, err := az.Get(context.Background(), 9); err != nil {
		t.Fatalf("get failed: %v", err)
	}
}

func TestGitLabOAuthSendsBearer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v4/projects/g%2Fp/issues/3", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer oauth-tok" {
			t.Errorf("oauth token must be sent as Bearer, got %q", got)
		}
		if got := r.Header.Get("PRIVATE-TOKEN"); got != "" {
			t.Errorf("oauth request must not carry PRIVATE-TOKEN, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"iid":3,"title":"t","description":"b","state":"opened","web_url":"https://gitlab.com/g/p/-/issues/3"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := Config{Type: "gitlab", Owner: "g", Project: "p", TokenEnv: "T", BaseURL: srv.URL}
	gl := &GitLab{cfg: cfg, token: "oauth-tok", scheme: SchemeOAuth, client: srv.Client()}
	if _, err := gl.Get(context.Background(), 3); err != nil {
		t.Fatalf("get failed: %v", err)
	}
}

func TestNewRejectsOAuthForNonGitLab(t *testing.T) {
	gl := Config{Type: "gitlab", Owner: "g", Project: "p", TokenEnv: "T"}
	if _, err := New(gl, Credential{Token: "tok", Scheme: SchemeOAuth}, nil); err != nil {
		t.Errorf("oauth 对 GitLab 应可用: %v", err)
	}
	gh := Config{Type: "github", Owner: "o", Project: "r", TokenEnv: "T"}
	if _, err := New(gh, Credential{Token: "tok", Scheme: SchemeOAuth}, nil); err == nil {
		t.Error("oauth token accepted for GitHub")
	}
}

func TestGitHubErrorResponse(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"Forbidden"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := Config{Type: "github", Owner: "o", Project: "r", TokenEnv: "T", BaseURL: srv.URL}
	gh := &GitHub{cfg: cfg, token: "tok", client: srv.Client()}
	err := gh.Probe(context.Background())
	if err == nil {
		t.Fatal("probe should fail on 403")
	}
	if !strings.Contains(err.Error(), "403") {
		t.Errorf("error should carry status: %v", err)
	}
}
