package console

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// /api/task 与 /api/specs 的端点契约测试（需求规格 §18.4）。
//
// fixture 手摆 .trellis 结构，不走 specrune init：init 的产物面太大，
// 这里只摆端点真正读取的那几个文件，测试意图更直接。
// 全部请求走 New() 里的完整 handler 链（含 readOnly 中间件），
// 不单独调用 handler 函数——「中间件生效」本身就是被测行为。

// newFixtureRepo 造一个最小 Trellis 仓库：一个活跃任务、一个归档任务、
// 一个无 task.json 的目录、一个 tasks 之外的仓库文件、一组规范文件。
func newFixtureRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mk := func(rel string, content string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("创建目录失败: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("写文件失败: %v", err)
		}
	}

	mk(".trellis/tasks/09-26-demo/task.json",
		`{"id":"09-26-demo","title":"演示任务","status":"in_progress","customField":{"keep":"me"}}`)
	mk(".trellis/tasks/09-26-demo/prd.md", "# 演示 PRD\n\n正文第一段。\n")
	mk(".trellis/tasks/09-26-demo/implement.jsonl",
		`{"file":".trellis/spec/backend/error-handling.md","reason":"错误处理契约"}`+"\n"+
			`{"_example":"删除本行并填入真实清单"}`+"\n")
	mk(".trellis/tasks/09-26-demo/check.jsonl",
		`{"file":".trellis/spec/backend/quality-guidelines.md","reason":"质量规范"}`+"\n")
	// 有目录但没有 task.json：「不是任务」的 404 案例
	if err := os.MkdirAll(filepath.Join(root, ".trellis", "tasks", "09-26-bare"), 0o755); err != nil {
		t.Fatalf("创建裸目录失败: %v", err)
	}

	mk(".trellis/tasks/archive/2026-08/08-01-old/task.json",
		`{"id":"08-01-old","title":"归档任务","status":"done"}`)
	mk(".trellis/tasks/archive/2026-08/08-01-old/design.md", "# 设计\n\n归档正文。\n")

	mk(".trellis/spec/backend/index.md", "# Backend 指南\n\n索引正文。\n")
	mk(".trellis/spec/backend/error-handling.md", "# 错误处理\n\n降级契约正文。\n")

	// tasks 之外的仓库内文件：越界 ref 的探测目标，内容足以识别泄露
	mk("secret-notes.md", "SECRET-CONTENT-MUST-NOT-LEAK")
	return root
}

// taskAPI 走完整 handler 链发一次 GET /api/task。
func taskAPI(t *testing.T, root, ref string) *httptest.ResponseRecorder {
	t.Helper()
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/task?root="+queryEscape(root)+"&ref="+queryEscape(ref), nil)
	rec := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, req)
	return rec
}

func queryEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(
		strings.ReplaceAll(s, "%", "%25"), " ", "%20"), `\`, "/")
	// 反斜杠换成正斜杠：filepath 在 Windows 上两种都认，URL 里更省事
}

// TestTaskDetailActive 活跃任务详情：meta / files / docs / context 齐全，
// task.json 的未知字段原样透出（meta 是观测面，不挑拣）。
func TestTaskDetailActive(t *testing.T) {
	root := newFixtureRepo(t)
	rec := taskAPI(t, root, "09-26-demo")
	if rec.Code != http.StatusOK {
		t.Fatalf("活跃任务应为 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var got TaskDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if got.Ref != "09-26-demo" || got.Dir != "09-26-demo" {
		t.Fatalf("ref/dir 应为 09-26-demo，实际 %q / %q", got.Ref, got.Dir)
	}
	if got.Meta["customField"] == nil {
		t.Fatalf("task.json 的未知字段应原样透出，实际 meta: %v", got.Meta)
	}
	for _, k := range []string{"prd", "design", "implement", "record"} {
		if _, ok := got.Files[k]; !ok {
			t.Fatalf("files 缺少键 %q: %v", k, got.Files)
		}
	}
	if !got.Files["prd"] || got.Files["design"] {
		t.Fatalf("files 存在性不符: %v", got.Files)
	}
	if !strings.Contains(got.Docs["prd"].Content, "正文第一段") {
		t.Fatalf("prd 正文应包含原文，实际 %q", got.Docs["prd"].Content)
	}
	if len(got.Context.Implement) != 2 {
		t.Fatalf("implement 清单应为 2 行（含示例行），实际 %d", len(got.Context.Implement))
	}
	if got.Context.Implement[0].File != ".trellis/spec/backend/error-handling.md" {
		t.Fatalf("清单条目 file 不符: %+v", got.Context.Implement[0])
	}
	if !got.Context.Implement[1].Example {
		t.Fatalf("示例行应标注 example，实际 %+v", got.Context.Implement[1])
	}
	if len(got.Context.Check) != 1 {
		t.Fatalf("check 清单应为 1 行，实际 %d", len(got.Context.Check))
	}
}

// TestTaskDetailArchived 归档任务以 archive/<月>/<目录> 引用，同样可读。
func TestTaskDetailArchived(t *testing.T) {
	root := newFixtureRepo(t)
	rec := taskAPI(t, root, "archive/2026-08/08-01-old")
	if rec.Code != http.StatusOK {
		t.Fatalf("归档任务应为 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var got TaskDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if got.Ref != "archive/2026-08/08-01-old" {
		t.Fatalf("ref 应为归档引用，实际 %q", got.Ref)
	}
	if !strings.Contains(got.Docs["design"].Content, "归档正文") {
		t.Fatalf("design 正文应包含原文，实际 %q", got.Docs["design"].Content)
	}
}

// TestTaskDetailNotFound 不存在的任务 404；有目录但没有 task.json 也不是任务。
func TestTaskDetailNotFound(t *testing.T) {
	root := newFixtureRepo(t)
	for _, ref := range []string{"no-such-task", "09-26-bare"} {
		rec := taskAPI(t, root, ref)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("ref %q 应为 404，实际 %d: %s", ref, rec.Code, rec.Body.String())
		}
	}
}

// TestTaskDetailRejectsEscape 穿越（tasks 之外但仓库之内）与逃出仓库的 ref
// 都必须拒绝；仓库内文件的内容不得出现在响应里（不向无鉴权的访问者泄露）。
func TestTaskDetailRejectsEscape(t *testing.T) {
	root := newFixtureRepo(t)
	cases := []struct {
		name string
		ref  string
		// wantStatus 只断言 4xx 区间：具体 400 还是 404 取决于失败发生在
		// 哪一层（解析收窄 vs 任务目录收窄），但都不得放行
		wantStatus int
	}{
		{"仓库内 tasks 之外", "../secret-notes.md", 404},
		{"多级穿越", "../../secret-notes.md", 400},
		{"逃出仓库", "../../../elsewhere/task", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := taskAPI(t, root, tc.ref)
			if rec.Code < 400 || rec.Code >= 500 {
				t.Fatalf("应为 4xx，实际 %d: %s", rec.Code, rec.Body.String())
			}
			if tc.wantStatus == 404 && rec.Code != http.StatusNotFound {
				t.Fatalf("仓库内越界应统一 404，实际 %d", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "SECRET-CONTENT-MUST-NOT-LEAK") {
				t.Fatalf("响应泄露了 tasks 之外的文件内容: %s", rec.Body.String())
			}
		})
	}
}

// TestTaskDetailReadOnly POST 被 readOnly 中间件挡下（405）。
//
// Allow 头一并断言：它告诉调用方「这里只接什么」，被删掉时没有症状——
// 405 照样是 405，只是客户端拿不到该改用哪个方法。头是有契约的。
func TestTaskDetailReadOnly(t *testing.T) {
	root := newFixtureRepo(t)
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/task?root="+queryEscape(root)+"&ref=09-26-demo", nil)
	rec := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST 应为 405，实际 %d", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
		t.Fatalf("405 响应应带 Allow: GET, HEAD，实际 %q", got)
	}
	// 文案要指向 CLI——只读是设计约束，报错得说清状态变更去哪做。
	if !strings.Contains(rec.Body.String(), "specrune CLI") {
		t.Fatalf("405 响应应指向 CLI 作为写入口，实际: %s", rec.Body.String())
	}
	// 只读边界不止 POST：PUT/DELETE/PATCH 走的是同一条中间件，
	// 只测一个方法等于没测「这是路由层的统一拦截」。这几次请求故意不带
	// root/ref —— 参数校验在路由之后，读参数只会在中间件失效时把 405
	// 换成 400，反而让「统一拦截」这件事测不出来。
	for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch} {
		sub := httptest.NewRecorder()
		srv.http.Handler.ServeHTTP(sub, httptest.NewRequest(method, "/api/task", nil))
		if sub.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s 应为 405，实际 %d", method, sub.Code)
		}
		if got := sub.Header().Get("Allow"); got != "GET, HEAD" {
			t.Fatalf("%s 的 Allow 头应为 GET, HEAD，实际 %q", method, got)
		}
	}
	// Allow 头承诺了 HEAD，HEAD 就必须真的通：只测「写方法被挡」的话，
	// 「HEAD 也被一起挡了」这种改坏方式没有任何症状。
	head := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(head,
		httptest.NewRequest(http.MethodHead, "/api/task?root="+queryEscape(root)+"&ref=09-26-demo", nil))
	if head.Code != http.StatusOK {
		t.Fatalf("HEAD 应与 GET 同为 200，实际 %d: %s", head.Code, head.Body.String())
	}
}

// TestSpecsJSONKeys /api/specs 序列化契约：键为小写驼峰、无 absPath、
// content 有值——键名漂移的表现是「规范表格显示空白」，必须由测试锁死。
func TestSpecsJSONKeys(t *testing.T) {
	root := newFixtureRepo(t)
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/specs?root="+queryEscape(root), nil)
	rec := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("应为 200，实际 %d", rec.Code)
	}
	var raw struct {
		Specs []map[string]any `json:"specs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(raw.Specs) == 0 {
		t.Fatalf("应返回规范文件列表")
	}
	for _, sp := range raw.Specs {
		for _, key := range []string{"path", "isIndex", "bytes", "content", "hasFrontmatter"} {
			if _, ok := sp[key]; !ok {
				t.Fatalf("规范条目缺少小写驼峰键 %q，实际键: %v", key, keysOf(sp))
			}
		}
		if _, leaked := sp["absPath"]; leaked {
			t.Fatalf("absPath 不应出现在响应里，实际键: %v", keysOf(sp))
		}
		if _, leaked := sp["AbsPath"]; leaked {
			t.Fatalf("AbsPath（大写键）不应出现在响应里，实际键: %v", keysOf(sp))
		}
	}
	// 挑非 index 的那份验证 content 非空
	for _, sp := range raw.Specs {
		if sp["path"] == ".trellis/spec/backend/error-handling.md" {
			if c, _ := sp["content"].(string); !strings.Contains(c, "降级契约正文") {
				t.Fatalf("content 应为正文，实际 %q", c)
			}
			return
		}
	}
	t.Fatalf("未找到 error-handling.md，实际: %v", raw.Specs)
}

// TestTaskDetailTruncation 超过 1MB 的产物截断并标注 truncated。
func TestTaskDetailTruncation(t *testing.T) {
	root := newFixtureRepo(t)
	big := strings.Repeat("a", maxDocBytes+10)
	if err := os.WriteFile(filepath.Join(root, ".trellis", "tasks", "09-26-demo", "prd.md"),
		[]byte(big), 0o644); err != nil {
		t.Fatalf("写大文件失败: %v", err)
	}
	rec := taskAPI(t, root, "09-26-demo")
	if rec.Code != http.StatusOK {
		t.Fatalf("应为 200，实际 %d", rec.Code)
	}
	var got TaskDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	doc := got.Docs["prd"]
	if !doc.Truncated {
		t.Fatalf("超限产物应标注 truncated")
	}
	if len(doc.Content) != maxDocBytes {
		t.Fatalf("截断后应为 %d 字节，实际 %d", maxDocBytes, len(doc.Content))
	}
	if doc.Bytes != maxDocBytes+10 {
		t.Fatalf("Bytes 应为原始大小 %d，实际 %d", maxDocBytes+10, doc.Bytes)
	}
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
