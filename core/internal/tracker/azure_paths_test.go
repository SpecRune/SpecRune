package tracker

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAzureProjectPathBySiteShape 钉住「owner 在哪儿」这条唯一约定：
// 云与 Server 拼 /{owner}，旧域名（`{org}.visualstudio.com`）不拼。
func TestAzureProjectPathBySiteShape(t *testing.T) {
	cases := []struct {
		name    string
		baseURL string
		owner   string
		want    string
	}{
		{"云（空 base_url）", "", "org", "/org/proj"},
		{"旧域名 org 在 host", "https://org.visualstudio.com", "org", "/proj"},
		{"Server 带 tfs", "https://tfs.corp/tfs", "DefaultCollection", "/DefaultCollection/proj"},
	}
	for _, c := range cases {
		az := &Azure{cfg: Config{Type: "azure-devops", Owner: c.owner, Project: "proj", TokenEnv: "T", BaseURL: c.baseURL}}
		if got := az.projectPath(); got != c.want {
			t.Errorf("%s: projectPath = %q，想要 %q", c.name, got, c.want)
		}
	}
}

// rewritingTransport 记录请求的 host+path，再把请求改投到本地夹具。
//
// 云与旧域名的 base_url 指向真实主机，不能真发出去；被测的是**请求长什么样**，
// 记录后改写目标主机是等价替换。
type rewritingTransport struct {
	paths []string
	host  string
}

func (rt *rewritingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.paths = append(rt.paths, r.URL.Host+r.URL.Path)
	clone := r.Clone(r.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = rt.host
	clone.Host = rt.host
	return http.DefaultTransport.RoundTrip(clone)
}

func azureOKBody() string {
	return `{"id":1,"fields":{"System.Title":"t"},"count":0,"value":[]}`
}

// TestAzureRequestPathsBySiteShape 用真实端点方法断言三种站点形态的请求路径：
// 旧域名下 org 只能出现一次（主机名那次），否则必 404。
func TestAzureRequestPathsBySiteShape(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, azureOKBody())
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvHost := strings.TrimPrefix(srv.URL, "http://")

	cloud := &Azure{cfg: Config{Type: "azure-devops", Owner: "org", Project: "proj", TokenEnv: "T"},
		token: "tok", client: &http.Client{Transport: &rewritingTransport{host: srvHost}}}
	cloudRT := cloud.client.Transport.(*rewritingTransport)
	exerciseAzureEndpoints(t, cloud)
	comparePaths(t, "cloud", cloudRT.paths, []string{
		"dev.azure.com/org/proj/_apis/wit/workitemtypes",
		"dev.azure.com/org/proj/_apis/wit/workitems/7",
		"dev.azure.com/org/proj/_apis/wit/workItems/7/comments",
	})

	legacy := &Azure{cfg: Config{Type: "azure-devops", Owner: "org", Project: "proj", TokenEnv: "T",
		BaseURL: "https://org.visualstudio.com"},
		token: "tok", client: &http.Client{Transport: &rewritingTransport{host: srvHost}}}
	legacyRT := legacy.client.Transport.(*rewritingTransport)
	exerciseAzureEndpoints(t, legacy)
	comparePaths(t, "legacy", legacyRT.paths, []string{
		"org.visualstudio.com/proj/_apis/wit/workitemtypes",
		"org.visualstudio.com/proj/_apis/wit/workitems/7",
		"org.visualstudio.com/proj/_apis/wit/workItems/7/comments",
	})

	// Server：base_url 承担 /tfs，collection 走 owner 段，路径里各出现一次。
	var serverPaths []string
	serverMux := http.NewServeMux()
	serverMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		serverPaths = append(serverPaths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, azureOKBody())
	})
	serverSrv := httptest.NewServer(serverMux)
	defer serverSrv.Close()
	server := &Azure{cfg: Config{Type: "azure-devops", Owner: "DefaultCollection", Project: "proj", TokenEnv: "T",
		BaseURL: serverSrv.URL + "/tfs"}, token: "tok", client: serverSrv.Client()}
	exerciseAzureEndpoints(t, server)
	comparePaths(t, "server", serverPaths, []string{
		"/tfs/DefaultCollection/proj/_apis/wit/workitemtypes",
		"/tfs/DefaultCollection/proj/_apis/wit/workitems/7",
		"/tfs/DefaultCollection/proj/_apis/wit/workItems/7/comments",
	})
}

// exerciseAzureEndpoints 跑 Probe / Get / ListComments 三条读路径（写路径用同一份
// projectPath，覆盖不到第二条前缀逻辑）。
func exerciseAzureEndpoints(t *testing.T, az *Azure) {
	t.Helper()
	if err := az.Probe(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
	if _, err := az.Get(context.Background(), 7); err != nil {
		t.Fatalf("get: %v", err)
	}
	if _, err := az.ListComments(context.Background(), CommentRef{Number: 7}); err != nil {
		t.Fatalf("comments: %v", err)
	}
}

func comparePaths(t *testing.T, label string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: 请求 %d 条，想要 %d 条：%v", label, len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: 第 %d 条请求是 %q，想要 %q", label, i+1, got[i], want[i])
		}
	}
}

// TestNewRejectsBaseURLWithCollection 钉住 base_url 契约：写到 collection 之前为止。
//
// 双写 collection 会拼出 `/{c}/{c}/{project}/_apis/…`，打到同名前缀的另一条路径上；
// 而此前没有任何 Server 配置能真正工作，不存在需要兼容的存量。
func TestNewRejectsBaseURLWithCollection(t *testing.T) {
	cfg := Config{Type: "azure-devops", Owner: "DefaultCollection", Project: "proj", TokenEnv: "T",
		BaseURL: "https://tfs.corp/tfs/DefaultCollection"}
	if _, err := New(cfg, Credential{Token: "tok", Scheme: SchemePAT}, nil); err == nil {
		t.Fatal("base_url 含 collection 时应报错，而不是静默双写")
	} else if !strings.Contains(err.Error(), "不能包含 collection") {
		t.Errorf("错误应点明契约，实际: %v", err)
	}

	// 恰好叫 tfs 的 collection 用 `https://server/tfs` 写：路径只有一段，不该误判。
	ok := Config{Type: "azure-devops", Owner: "tfs", Project: "proj", TokenEnv: "T", BaseURL: "https://tfs.corp/tfs"}
	if _, err := New(ok, Credential{Token: "tok", Scheme: SchemePAT}, nil); err != nil {
		t.Errorf("单段路径不该被误判为含 collection: %v", err)
	}
}
