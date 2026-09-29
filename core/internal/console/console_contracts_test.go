package console

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"specrune/internal/trellis"
)

// console-api.md 第 6 节「尚未覆盖」清单的实现。
//
// 这批用例守护的都是**已经写在 spec 里、但此前没有任何测试守着**的契约。
// 它们的共同形状：实现是对的，但下一次重构可以让它悄悄坏掉而全套测试仍绿。
// 所以每条断言都钉在具体契约上（状态码、头值、键的原始 JSON 形态），
// 不断言整份响应快照——快照在无关字段变动时假红，只会教人养成改快照的坏习惯。

// newEmptyRepo 造一个「什么任务都没有」但确实是 SpecRune 项目的仓库：
// 只有 .trellis/ 目录。这是空集合归一的前置条件。
func newEmptyRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".trellis"), 0o755); err != nil {
		t.Fatalf("创建 .trellis 失败: %v", err)
	}
	return root
}

// firstEmbeddedAsset 从内嵌 FS 取一个真实资产名。
//
// 刻意不硬编码 index-XXXX.js 这类带内容哈希的文件名：前端重构建一次哈希就变，
// 硬编码的测试会假红，而它守护的契约（路径层级）与哈希毫无关系。
func firstEmbeddedAsset(t *testing.T) string {
	t.Helper()
	var name string
	err := fs.WalkDir(webrootFS, "webroot/assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			name = strings.TrimPrefix(p, "webroot/assets/")
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatalf("枚举内嵌资源失败: %v", err)
	}
	if name == "" {
		t.Skip("webroot/assets 为空：前端尚未构建，本用例无从断言")
	}
	return name
}

// TestAssetsServeEmbeddedBuild 内嵌静态资源的路径层级。
//
// 这是本文件里最贵的一条回归：New() 里那行 fs.Sub(webrootFS, "webroot/assets")
// 一旦被删或改错层级，资源路径就多一层 /assets，**页面照样能打开**（内联的
// index.html 还在），只是没有 JS/CSS——一个纯观感损坏、没有任何报错通道的故障。
// 断言 200 + 与内嵌字节逐字节一致，两者缺一都不够。
//
// 比长度更严也比长度更稳：want 是**测试当刻从 webrootFS 读出来的**，不是写死的
// 数字，所以前端重新构建一次两边一起变，不会假红；而只比长度会让「内容不同、
// 长度相同」蒙混过关。
func TestAssetsServeEmbeddedBuild(t *testing.T) {
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	name := firstEmbeddedAsset(t)
	want, err := fs.ReadFile(webrootFS, "webroot/assets/"+name)
	if err != nil {
		t.Fatalf("读取内嵌资源失败: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/"+name, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/assets/%s 应为 200，实际 %d（fs.Sub 层级错会让全部资源 404）", name, rec.Code)
	}
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Fatalf("资源内容应与内嵌字节一致（%d 字节），实际 %d 字节", len(want), rec.Body.Len())
	}

	// 穿越：ServeMux 先 cleanPath，/assets/../../x 会被 301 重定向走。
	// 断言落在「没放行」这个区间，而不是钉死 301 或 404——钉死某个码只会让
	// 测试跟着 ServeMux 的实现细节抖。5xx 单列出来：那是 handler 崩了，
	// 与「没放行」是两回事。
	rec = httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/../../go.mod", nil))
	if rec.Code == http.StatusOK || rec.Code >= 500 {
		t.Fatalf("穿越路径不应被放行（也不应是 5xx），实际 %d: %s", rec.Code, clip(rec.Body.String()))
	}
}

// TestMissingParamsReturn400 缺参一律 400 且带可读文案。
//
// 参数改名后最典型的症状是「400 变成 500」——前端拿到空 error，
// 界面上只剩「加载失败」，没有任何可排查的信息。
func TestMissingParamsReturn400(t *testing.T) {
	root := newFixtureRepo(t)
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	cases := []struct {
		name string
		path string
	}{
		{"tasks 缺 root", "/api/tasks"},
		{"snapshots 缺 root", "/api/snapshots"},
		{"specs 缺 root", "/api/specs"},
		{"sessions 缺 root", "/api/sessions"},
		{"snapshot 缺 id", "/api/snapshot?root=" + queryEscape(root)},
		{"task 缺 ref", "/api/task?root=" + queryEscape(root)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("应为 400，实际 %d: %s", rec.Code, clip(rec.Body.String()))
			}
			var body struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("400 响应不是合法 JSON: %v", err)
			}
			if body.Error == "" {
				t.Fatalf("400 必须带可读的 error 文案，实际: %s", clip(rec.Body.String()))
			}
		})
	}
}

// TestEmptyCollectionsAreArraysNotNull 空集合归一：空仓库下集合字段是 [] 不是 null。
//
// 这些端点都显式把 nil slice 换成空切片（console.go 的 collect / handleTasks /
// handleSnapshots / handleSpecs / handleSessions）。归一代码一旦被删，JSON 里
// 就会出现 null，前端 .map() 直接炸在 null 上，而**测试如果解成 []any 是测不出来的**
// ——null 也能解成 nil slice。所以这里断言原始字节。
//
// /api/status 不在本表：它是唯一不接受 root 参数的端点，见下面单独一个测试。
func TestEmptyCollectionsAreArraysNotNull(t *testing.T) {
	root := newEmptyRepo(t)
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	cases := []struct {
		name string
		path string
		keys []string
	}{
		{"tasks", "/api/tasks?root=" + queryEscape(root), []string{"tasks", "archive"}},
		{"snapshots", "/api/snapshots?root=" + queryEscape(root), []string{"snapshots"}},
		{"specs", "/api/specs?root=" + queryEscape(root), []string{"specs"}},
		{"sessions", "/api/sessions?root=" + queryEscape(root), []string{"sessions"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("空仓库也应是 200，实际 %d: %s", rec.Code, clip(rec.Body.String()))
			}
			assertJSONArray(t, rec.Body.Bytes(), tc.keys...)
		})
	}
}

// TestStatusEmptyCollectionsAreArraysNotNull /api/status 的空集合归一，单独拆出。
//
// 为什么必须单独：这个端点不接受 root 参数，collect() 用
// trellis.FindRepoRoot("") 从**进程 CWD 往上找** .trellis/。测试进程的工作目录
// 是包目录，向上走几步就是**本仓真实仓库**——不隔离的话，本用例会读到跑测试
// 机器上的真实任务数与规范数。同一类事故本仓吃过一次（quality-guidelines.md
// 记录的 SPECRUNE_REPO 事故：测试对真实仓库执行 uninstall）。
//
// 所以这里 t.Chdir 到一个**没有 .trellis/** 的目录，模拟「不在任何项目里」，
// 正好命中 collect() 里 out.Repos 保持 nil 的那一条归一分支。
// t.Chdir 是全进程级的，因此本包不得有 t.Parallel 的用例。
func TestStatusEmptyCollectionsAreArraysNotNull(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// 前提自证（与下面符号链接用例同一纪律）：collect() 用的 FindRepoRoot("")
	// 从 CWD **逐级向上**找 .trellis/，而 t.TempDir() 的祖先不受本用例控制。
	// 跑测试的机器上 home 或盘根恰好是个 SpecRune 仓库时，「不在任何项目里」
	// 这个场景根本不成立，断言会报出一个看着像契约违约、实则环境问题的假失败。
	if found := trellis.FindRepoRoot(""); isDir(trellis.WorkflowDir(found)) {
		t.Skipf("临时目录 %s 的祖先 %s 下存在 .trellis/，空集合分支在本机无法表达", dir, found)
	}

	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	rec := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("应为 200，实际 %d: %s", rec.Code, clip(rec.Body.String()))
	}
	assertJSONArray(t, rec.Body.Bytes(), "repos", "snapshots")
}

// TestTaskPathHasNoDotDotWhenRootIsSymlink 仓库根是链接时 Path 不得带 .. 段。
//
// 要防的故障：ResolveTaskRef 走 EvalSymlinks 后拿到的是**真实路径**，而 Path 的
// 基准若仍用传入的链接路径，filepath.Rel 就会算出 ../../.. 。前端拿这个 Path
// 拼 URL 必然失败。真实触发场景：Windows 目录联接、macOS /var → /private/var、
// /home 软链用户目录、CI 上 /tmp 指向 /private/tmp 的系统。
//
// **前提可表达性由本测试自证**：必须先确认 filepath.EvalSymlinks 真的解析了
// 造出来的链接，否则两侧基准同样未被解析、场景不成立，测试会假绿。
// 实测 filepath.EvalSymlinks 在 Windows 上**不解析目录联接**
// （2026-09-29 探针确认：junction 建得出来，EvalSymlinks 原样返回），
// 故该平台上只能跳过并说明原因；Linux/macOS 走 os.Symlink 正常表达。
func TestTaskPathHasNoDotDotWhenRootIsSymlink(t *testing.T) {
	real := newFixtureRepo(t)
	link := filepath.Join(t.TempDir(), "repo-link")
	if err := makeDirLink(real, link); err != nil {
		t.Skipf("无法创建目录链接: %v", err)
	}
	// 自证前提：链接造出来了，但解析不解析得动，决定这个场景能不能表达。
	// 不检查这一条的话，Windows 上本用例会永远绿——绿得毫无意义。
	// 判不出来（EvalSymlinks 报错）同样是不能表达：那就当没解析处理，
	// 绝不能「解析不了就先跑跑看」——那正是假绿的来源。
	resolved, rerr := filepath.EvalSymlinks(link)
	if rerr != nil {
		t.Skipf("filepath.EvalSymlinks 无法判定该目录链接（前提不可表达）: %v", rerr)
	}
	// Windows 上文件系统大小写不敏感，EvalSymlinks 可能只改了大小写没改层级；
	// 那同样是「没解析」，按字面比较会误判成已解析、在 Windows 上假红。
	if samePathStr(resolved, link) {
		t.Skip("filepath.EvalSymlinks 未解析该目录链接，混用基准的场景在本平台无法表达")
	}

	rec := taskAPI(t, link, "09-26-demo")
	if rec.Code != http.StatusOK {
		t.Fatalf("经链接访问应为 200，实际 %d: %s", rec.Code, clip(rec.Body.String()))
	}
	var got TaskDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	// 断言**完整相对路径**而不是「不含 .. 且以任务名结尾」：后者太松，
	// 一旦有人把 Path 改成 spec 里写的兜底值 task.DirName，输出就是
	// "09-26-demo"——既没有 .. 也以任务名结尾，两条弱断言都过得去，
	// 而「仓库内 POSIX 相对路径」这条契约已经破了。
	if want := ".trellis/tasks/09-26-demo"; got.Path != want {
		t.Fatalf("Path 应为仓库内相对路径 %q（任务路径与仓库根必须同用真实路径作基准），实际 %q", want, got.Path)
	}
	if got.Ref != "09-26-demo" {
		t.Fatalf("Ref 应归一化为目录名，实际 %q", got.Ref)
	}
}

// samePathStr 判断两个路径字面量是否指向同一处。
//
// Windows 上文件系统大小写不敏感，EvalSymlinks 可能只把大小写改对而没解析
// 联接——那仍然是「没解析」，按字面 == 比较会把它误判成已解析。
func samePathStr(a, b string) bool {
	if a == b {
		return true
	}
	return runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// makeDirLink 建一个指向 target 的目录链接。
//
// Windows 上用 mklink /J（junction）而不是 os.Symlink：junction 不需要
// SeCreateSymbolicLinkPrivilege，普通开发者机器与 CI 都能建，而 os.Symlink
// 会在绝大多数 Windows 环境直接失败——这正是让用例从「跳过：没权限」变成
// 「跳过：前提不可表达」的关键，让跳过原因指向真正的事实。
func makeDirLink(target, link string) error {
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
		if err != nil {
			return fmt.Errorf("mklink /J 失败: %w: %s", err, out)
		}
		return nil
	}
	return os.Symlink(target, link)
}

// TestIndexServesEmbeddedBuild GET / 优先服务 web/ 的构建产物。
//
// 走完整 handler 链而不是直接调 serveIndex：serveIndex 是从 handleIndex 抽出来
// 的，只测它等于放过了「抽取时把接线接错」这种改坏方式（比如 mux 仍指向
// 旧路径、或 handleIndex 忘了调 serveIndex）。顺带把 handleIndex 自己剩下的
// 那个 `r.URL.Path != "/"` 分支钉住。
func TestIndexServesEmbeddedBuild(t *testing.T) {
	want, err := fs.ReadFile(webrootFS, "webroot/index.html")
	if err != nil || len(want) == 0 {
		t.Fatalf("内嵌构建产物缺失或为空，本用例无从断言: %v", err)
	}
	srv, err := New(Options{Version: "v0.0.0-test"})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	rec := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("应为 200，实际 %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type 应为 text/html，实际 %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control 应为 no-store，实际 %q", got)
	}
	// 逐字节等于内嵌 index.html：这条同时证明「服务了构建产物」与
	// 「没有落进内联回退」，且不依赖打包器把 base 配成 "./" 还是 "/"。
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Fatalf("GET / 应原样服务 webroot/index.html（%d 字节），实际 %d 字节: %s",
			len(want), rec.Body.Len(), clip(rec.Body.String()))
	}
	// 非 "/" 路径仍归 handleIndex 的 404：抽取时这条判断必须留在 handleIndex。
	rec = httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/not-the-index", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("非 / 路径应为 404，实际 %d", rec.Code)
	}
}

// TestIndexFallsBackToInlinePage 构建产物缺失时回退到内联 pageHTML。
//
// //go:embed 在编译期固化，真实场景下「产物缺失」几乎无法复现——
// 硬要用真实缺失去构造就只能写成假测试。因此 serveIndex 把文件系统作为
// 参数注入，这条回退路径才被真正走到。
//
// 守护的故障是「二进制吐出一个坏页面」：回退页里的 {{VERSION}} 没被替换，
// 或者干脆返回空白，症状是用户看到一个没有版本号的页面，且没有任何报错。
func TestIndexFallsBackToInlinePage(t *testing.T) {
	rec := httptest.NewRecorder()
	serveIndex(rec, "v9.9.9-probe", fstest.MapFS{}) // 空 FS == 构建产物缺失
	if rec.Code != http.StatusOK {
		t.Fatalf("回退也应是 200，实际 %d", rec.Code)
	}
	// 回退分支与正常分支共用同一段响应头，头在这里同样必须成立。
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type 应为 text/html，实际 %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control 应为 no-store，实际 %q", got)
	}
	body := rec.Body.String()
	if body == "" {
		t.Fatalf("回退页不得为空")
	}
	if strings.Contains(body, "{{VERSION}}") {
		t.Fatalf("版本占位符未被替换: %s", clip(body))
	}
	if !strings.Contains(body, "v9.9.9-probe") {
		t.Fatalf("内联页应带上注入的版本号，实际: %s", clip(body))
	}
	// 逐字节等于「pageHTML 替换掉占位符」的结果：这同时钉住「走的是内联
	// 页」与「没有多写/少写任何东西」。比断言某个 CSS 类名稳——改一次样式
	// 就会假红，而它守护的契约跟样式毫无关系。
	want := strings.ReplaceAll(pageHTML, "{{VERSION}}", "v9.9.9-probe")
	if body != want {
		t.Fatalf("回退页应逐字节等于内联 pageHTML（占位符已替换，%d 字节），实际 %d 字节",
			len(want), len(body))
	}
}

// assertJSONArray 断言若干键存在，且其原始 JSON 是数组而不是 null。
func assertJSONArray(t *testing.T, body []byte, keys ...string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("响应不是合法 JSON 对象: %v", err)
	}
	for _, key := range keys {
		raw, ok := m[key]
		if !ok {
			t.Fatalf("缺少键 %q，实际键: %v", key, rawKeys(m))
		}
		if got := strings.TrimSpace(string(raw)); got != "[]" {
			t.Fatalf("键 %q 应为 []（空集合归一），实际 %s；null 会让前端 .map() 直接炸", key, got)
		}
	}
}

func rawKeys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// clip 截断响应体，避免断言失败时把整页 HTML 刷进测试输出。
func clip(s string) string {
	const limit = 200
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}
