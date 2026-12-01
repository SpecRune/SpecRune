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
}

func TestNewUnknownPlatform(t *testing.T) {
	cfg := Config{Type: "jira", Owner: "o", Project: "p", TokenEnv: "T"}
	if _, err := New(cfg, "tok", nil); err == nil {
		t.Error("unknown platform type accepted")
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

// --- GitHub ---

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

// --- GitLab ---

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

// --- Azure DevOps ---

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

// --- error handling ---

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
