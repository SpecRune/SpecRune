package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 这些测试锁定的是「init 铺出来的规范目录」与上游 init 的**文件集合**契约。
//
// 期望值来自上游的模板清单
// （`packages/cli/src/templates/markdown/` 与 configurators/workflow.ts 的
// `createSpecTemplates`），不是照着实现抄的。文件少一个的后果不是「少写一份
// 文档」：`.specrune/spec/` 是被 `implement.jsonl` 按路径引用、由子代理按路径
// 读取的目录，缺文件的症状是子代理报告「规范不存在」，而不是 init 失败。

// wantSpecFiles 是三种项目类型应落盘的文件集合。
//
// 注意 guides 只有三份：`cross-platform-thinking-guide.md` 在上游的模板目录里
// 存在，但 init 从不写它（上游为此留了一条回归测试断言 index 不引用它），
// 所以它不在下面的期望里。
var wantSpecFiles = map[SpecProjectType][]string{
	SpecTypeBackend: {
		"backend/database-guidelines.md",
		"backend/directory-structure.md",
		"backend/error-handling.md",
		"backend/index.md",
		"backend/logging-guidelines.md",
		"backend/quality-guidelines.md",
		"guides/code-reuse-thinking-guide.md",
		"guides/cross-layer-thinking-guide.md",
		"guides/index.md",
	},
	SpecTypeFrontend: {
		"frontend/component-guidelines.md",
		"frontend/directory-structure.md",
		"frontend/hook-guidelines.md",
		"frontend/index.md",
		"frontend/quality-guidelines.md",
		"frontend/state-management.md",
		"frontend/type-safety.md",
		"guides/code-reuse-thinking-guide.md",
		"guides/cross-layer-thinking-guide.md",
		"guides/index.md",
	},
}

func fullstackSpecFiles() []string {
	out := append([]string{}, wantSpecFiles[SpecTypeBackend]...)
	out = append(out, wantSpecFiles[SpecTypeFrontend]...)
	return dedupeSorted(out)
}

func dedupeSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// listSpecFiles 列出 `<root>/.specrune/spec` 下的全部文件，路径用 `/` 分隔并
// 相对 spec 根。
func listSpecFiles(t *testing.T, root string) []string {
	t.Helper()
	base := filepath.Join(root, DirWorkflow, DirSpec)
	var out []string
	err := filepath.Walk(base, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(base, p)
		if rerr != nil {
			return rerr
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 spec 目录失败: %v", err)
	}
	sort.Strings(out)
	return out
}

func initInto(t *testing.T, files map[string]string, p InitParams) (*InitResult, string) {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if p.Developer == "" {
		p.Developer = "alice"
	}
	if p.Platform == "" {
		p.Platform = "none"
	}
	res, err := InitProject(root, p)
	if err != nil {
		t.Fatalf("InitProject 失败: %v", err)
	}
	return res, root
}

func eqStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestSpecFileSetPerProjectType 锁定三种项目类型的落盘文件集合。
//
// 分派规则本身也是契约：前端项目不该收到 `backend/` 一整套「(To be filled
// by the team)」的文件——那些文件的存在会让「规范目录还空着」看起来像
// 「规范已经写过了」，而这正是规范目录最容易被忽略的时机。
func TestSpecFileSetPerProjectType(t *testing.T) {
	cases := []struct {
		name        string
		files       map[string]string
		explicit    SpecProjectType
		wantType    SpecProjectType
		wantSpecSet []string
	}{
		{
			name:        "backend-only: go.mod",
			files:       map[string]string{"go.mod": "module demo\n"},
			wantType:    SpecTypeBackend,
			wantSpecSet: dedupeSorted(wantSpecFiles[SpecTypeBackend]),
		},
		{
			name:        "frontend-only: vite config",
			files:       map[string]string{"vite.config.ts": "export default {}\n"},
			wantType:    SpecTypeFrontend,
			wantSpecSet: dedupeSorted(wantSpecFiles[SpecTypeFrontend]),
		},
		{
			name: "fullstack: go.mod + react dep",
			files: map[string]string{
				"go.mod":       "module demo\n",
				"package.json": `{"dependencies":{"react":"^19.0.0"}}`,
			},
			wantType:    SpecTypeFullstack,
			wantSpecSet: fullstackSpecFiles(),
		},
		{
			name:        "unknown falls back to fullstack",
			files:       map[string]string{"README.md": "# nothing to go on\n"},
			wantType:    SpecTypeFullstack,
			wantSpecSet: fullstackSpecFiles(),
		},
		{
			name:        "explicit --type wins over detection",
			files:       map[string]string{"go.mod": "module demo\n"},
			explicit:    SpecTypeFrontend,
			wantType:    SpecTypeFrontend,
			wantSpecSet: dedupeSorted(wantSpecFiles[SpecTypeFrontend]),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, root := initInto(t, c.files, InitParams{ProjectType: c.explicit})
			if res.ProjectType != string(c.wantType) {
				t.Fatalf("项目类型 = %q，期望 %q", res.ProjectType, c.wantType)
			}
			got := listSpecFiles(t, root)
			if !eqStrings(got, c.wantSpecSet) {
				t.Fatalf("规范文件集合不符\n  实际: %v\n  期望: %v", got, c.wantSpecSet)
			}
		})
	}
}

// TestSpecIndexLinksResolve 检查三种 index 里的相对链接都指向真实文件。
//
// 这条在真实项目里很容易悄悄坏掉：index 是唯一入口，链接指向一个不存在的
// 文件时，读者（人或子代理）得出的结论是「这份规范不存在」，而不是
// 「链接写错了」。
func TestSpecIndexLinksResolve(t *testing.T) {
	_, root := initInto(t, map[string]string{
		"go.mod":       "module demo\n",
		"package.json": `{"dependencies":{"react":"^19.0.0"}}`,
	}, InitParams{})

	linkRe := regexp.MustCompile(`\]\(\./([^)]+)\)`)
	for _, rel := range []string{"backend/index.md", "frontend/index.md", "guides/index.md"} {
		p := filepath.Join(root, DirWorkflow, DirSpec, filepath.FromSlash(rel))
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", rel, err)
		}
		links := linkRe.FindAllStringSubmatch(string(raw), -1)
		if len(links) == 0 {
			t.Fatalf("%s 没有任何 Guidelines Index 链接", rel)
		}
		for _, m := range links {
			target := filepath.Join(filepath.Dir(p), filepath.FromSlash(m[1]))
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s 链接指向不存在的文件: %s", rel, m[1])
			}
		}
	}
}

// TestGuidesIndexDoesNotReferenceCrossPlatform 锁定上游 0.3.1 修掉的那条回归。
//
// 上游模板目录里留着 `cross-platform-thinking-guide.md.txt`，但 init 与 update
// 都不写它——于是 index 曾长期引用一个永远不会落盘的文件。上游为此加了断言
// （`guidesIndexContent` 不得包含该文件名）。这里复刻同一条断言：SpecRune 也
// 不写那份文件，所以 index 也不许引用它。
func TestGuidesIndexDoesNotReferenceCrossPlatform(t *testing.T) {
	for _, d := range GuidesSpecDocs() {
		if strings.Contains(d.Content, "cross-platform-thinking-guide") {
			t.Errorf("guides/%s 引用了 cross-platform-thinking-guide.md，但该文件不会被写盘", d.Rel)
		}
	}
	// 文件集合同样不许包含它。
	for _, d := range GuidesSpecDocs() {
		if d.Rel == "cross-platform-thinking-guide.md" {
			t.Error("GuidesSpecDocs 不应包含 cross-platform-thinking-guide.md")
		}
	}
}

// TestSpecDocsAreLF 锁定规范文档按字面写出（LF）。
//
// 这组文件与 task.json / 会话记录分属两个写入器，换行行为不同。用错了不会
// 报错，只会在每次工具切换时把整篇文档重写一遍。
func TestSpecDocsAreLF(t *testing.T) {
	_, root := initInto(t, map[string]string{
		"go.mod":       "module demo\n",
		"package.json": `{"dependencies":{"react":"^19.0.0"}}`,
	}, InitParams{})
	base := filepath.Join(root, DirWorkflow, DirSpec)
	err := filepath.Walk(base, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(base, p)
		if idx := strings.IndexByte(string(raw), '\r'); idx >= 0 {
			t.Errorf("%s 含 CR（偏移 %d）——规范文档应为纯 LF", filepath.ToSlash(rel), idx)
		}
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			t.Errorf("%s 没有以换行结尾", filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestSpecDocsContainNoSpliceJunk 锁死模板拼接事故：fence/tick 必须在原始字符串
// 字面量外拼接。拼接表达式一旦写进字面量，就会原样落盘到用户仓库（2026-09-26
// 事故：三份 guides 文档与两个 directory 模板的代码围栏全部损坏）。
func TestSpecDocsContainNoSpliceJunk(t *testing.T) {
	var docs []SpecDoc
	docs = append(docs, backendSpecDocs()...)
	docs = append(docs, frontendSpecDocs()...)
	docs = append(docs, GuidesSpecDocs()...)
	for _, doc := range docs {
		for _, junk := range []string{"+ tick +", "+ fence +"} {
			if strings.Contains(doc.Content, junk) {
				t.Errorf("%s 含拼接残渣 %q——fence/tick 必须在字面量外拼接",
					filepath.ToSlash(doc.Rel), junk)
			}
		}
	}
}

// TestSpecDocsNeverOverwriteUserEdits 检查重跑 init 不会覆盖用户填过的规范。
//
// 这是 init 的核心承诺：规范目录的内容是用户写的，一次重跑就把它换回模板，
// 等于让所有人不敢再重跑 init。spec 目录已存在时走的是「整块跳过」而非
// 逐文件跳过，所以也不会再往 Skipped/Created 里塞 spec 条目。
func TestSpecDocsNeverOverwriteUserEdits(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "none"}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, DirWorkflow, DirSpec, "backend", "index.md")
	mine := "# my own index\n\nhand written\n"
	if err := os.WriteFile(target, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "alice", Platform: "none"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != mine {
		t.Fatalf("重跑 init 覆盖了用户内容\n 实际: %q", string(raw))
	}
	if len(res.Updated) != 0 {
		t.Errorf("非 Force 运行时不该有覆写: %v", res.Updated)
	}
	specPrefix := DirWorkflow + "/" + DirSpec
	for _, entry := range append(append([]string{}, res.Skipped...), res.Created...) {
		if strings.HasPrefix(filepath.ToSlash(entry), specPrefix) {
			t.Errorf("spec 目录已存在时不应出现 spec 条目: %q", entry)
		}
	}
	found := false
	for _, note := range res.Notes {
		if strings.Contains(note, "spec") {
			found = true
		}
	}
	if !found {
		t.Errorf("spec 跳过时应有 Notes 说明: %v", res.Notes)
	}
}

// TestMonorepoPerPackageSpecType 检查 monorepo 里每个包按**自己**的目录探测类型。
//
// 用仓库根的类型给所有包铺同一套文件，等于给一半的包铺错——一个仓库里前端包
// 与后端包并存是常态。
func TestMonorepoPerPackageSpecType(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, content string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("packages/api/go.mod", "module api\n")
	mustWrite("packages/web/vite.config.ts", "export default {}\n")
	mustWrite("packages/plain/README.md", "# no clue\n")

	if _, err := InitProject(root, InitParams{
		Developer: "alice",
		Platform:  "none",
		Packages: map[string]string{
			"api":          "packages/api",
			"web":          "packages/web",
			"plain":        "packages/plain",
			"@acme/scoped": "packages/api",
		},
	}); err != nil {
		t.Fatal(err)
	}

	specRoot := filepath.Join(root, DirWorkflow, DirSpec)
	has := func(rel string) bool {
		_, err := os.Stat(filepath.Join(specRoot, filepath.FromSlash(rel)))
		return err == nil
	}
	for _, want := range []string{
		// guides 只写一次，位于 spec 根（用 scope 名时会落在 acme 之外）
		"guides/index.md",
		"api/backend/index.md",
		"web/frontend/index.md",
		// 探测不出结果的包按 fullstack
		"plain/backend/index.md",
		"plain/frontend/index.md",
		// scope 前缀被剥掉：@acme/scoped 写到 spec/scoped/
		"scoped/backend/index.md",
	} {
		if !has(want) {
			t.Errorf("缺少 %s", want)
		}
	}
	for _, bad := range []string{
		"api/frontend/index.md", // 后端包不该有前端规范
		"web/backend/index.md",  // 前端包不该有后端规范
		"acme/scoped/index.md",  // scope 不该变成一层目录
		"web/guides/index.md",   // guides 不在包内重复
	} {
		if has(bad) {
			t.Errorf("不应存在 %s", bad)
		}
	}
}

// TestParseSpecProjectType 锁定 --type 的取值面。
func TestParseSpecProjectType(t *testing.T) {
	cases := []struct {
		in   string
		want SpecProjectType
		ok   bool
	}{
		{"", "", true},
		{"auto", "", true},
		{"backend", SpecTypeBackend, true},
		{"Backend", SpecTypeBackend, true},
		{" frontend ", SpecTypeFrontend, true},
		{"fullstack", SpecTypeFullstack, true},
		{"both", SpecTypeFullstack, true},
		{"unknown", "", false},
		{"web", "", false},
	}
	for _, c := range cases {
		got, ok := ParseSpecProjectType(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseSpecProjectType(%q) = (%q, %v)，期望 (%q, %v)",
				c.in, got, ok, c.want, c.ok)
		}
	}
}

// TestSanitizePkgName 锁定包名到目录名的映射。
func TestSanitizePkgName(t *testing.T) {
	cases := map[string]string{
		"api":            "api",
		"@acme/desktop":  "desktop",
		"@acme/cli-core": "cli-core",
		"  plain  ":      "plain",
	}
	for in, want := range cases {
		if got := SanitizePkgName(in); got != want {
			t.Errorf("SanitizePkgName(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestMonorepoConfigIsAppendedNotRewritten 锁定包声明的落盘方式。
//
// 三条都不变量：
//  1. 只追加——config.yaml 是用户的文件，他们写进去的注释与取值都要保住；
//  2. 已经声明过就什么都不做——用户手写的包声明比探测结果准确；
//  3. 落盘的路径是归一化的（无 `./` 前缀、无结尾斜杠），因为读取侧按字面
//     拼路径去找规范目录。
func TestMonorepoConfigIsAppendedNotRewritten(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "none"}); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(root, DirWorkflow, FileConfig)

	// 用户自己的取值必须活下来。
	before, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	marker := "# my own note\nsession_commit_message: \"mine: keep me\"\n"
	if err := os.WriteFile(cfgPath, append(before, []byte(marker)...), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := EnsureMonorepoConfig(root, map[string]string{
		"@acme/api": "packages/api",
		"web":       "./packages/web/",
	}); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, want := range []string{
		"session_commit_message: \"mine: keep me\"",
		"# Auto-detected monorepo packages",
		"packages:",
		"  api:", // scope 前缀被剥掉
		"    path: packages/api",
		"  web:",
		"    path: packages/web", // `./` 与结尾斜杠被归一化
		"default_package: api",   // 排序后第一个
	} {
		if !strings.Contains(text, want) {
			t.Errorf("config.yaml 缺少 %q\n%s", want, text)
		}
	}
	if strings.Contains(text, "./packages/web") {
		t.Error("包路径没有被归一化（仍含 ./ 前缀）")
	}

	// 幂等：第二次调用不得再追加一段。
	if err := EnsureMonorepoConfig(root, map[string]string{"other": "packages/other"}); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(again), "packages/other") {
		t.Error("已声明过 packages: 时不应再追加")
	}
	// 只数顶层声明行：模板里本来就有一行注释掉的 `# packages:`。
	decl := 0
	for line := range strings.SplitSeq(string(again), "\n") {
		if strings.HasPrefix(line, "packages:") {
			decl++
		}
	}
	if decl != 1 {
		t.Errorf("顶层 packages: 声明出现 %d 次，期望 1 次", decl)
	}
}

// TestSpecTemplatesCarryGuards 锁定「下游起步即有护栏」：生成的规范必须带
// 锚点、可求值的断言，以及至少一条 req: 引用（能否解析由
// TestFreshInitPassesSpecCheck 覆盖）。
//
// 这不是文档完整性测试。模板里没有锚点与断言时，下游项目拿到的是一份无法被
// specs --check 校验的裸文档：代码一动，规范里的说法就静默变成错的，而错法
// 没有任何输出。req: 引用同理——没有它，锚点只是装饰，anchor-ref 无物可解。
func TestSpecTemplatesCarryGuards(t *testing.T) {
	for _, typ := range []SpecProjectType{SpecTypeBackend, SpecTypeFrontend, SpecTypeFullstack} {
		t.Run(string(typ), func(t *testing.T) {
			_, root := initInto(t, nil, InitParams{ProjectType: typ})
			anchors, asserts, reqs := 0, 0, 0
			base := filepath.Join(root, DirWorkflow, DirSpec)
			err := filepath.Walk(base, func(p string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() {
					return err
				}
				raw, rerr := os.ReadFile(p)
				if rerr != nil {
					return rerr
				}
				for line := range strings.SplitSeq(string(raw), "\n") {
					trimmed := strings.TrimSpace(line)
					if headingLevel(trimmed) > 0 && headingAnchorRe.MatchString(trimmed) {
						anchors++
					}
					if trimmed == assertFenceTag {
						asserts++
					}
					if reqMarkerRe.MatchString(trimmed) {
						reqs++
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if anchors == 0 {
				t.Error("生成的规范里没有任何 {#slug} 锚点——下游无法建立可校验的引用")
			}
			if asserts == 0 {
				t.Error("生成的规范里没有 assert 围栏——下游起步就没有事实断言")
			}
			if reqs == 0 {
				t.Error("生成的规范里没有任何 req: 引用——锚点无法被 anchor-ref 解析，下游看不到跨文件引用的活样例")
			}
		})
	}
}

// TestFreshInitPassesSpecCheck 是模板层的验收闸门：全新项目 init 完就能过
// specs --check，且断言真的被求值。
//
// 断言计数必须 > 0：只有「没有错误」还不够——一份零断言的规范树同样零错误，
// 但它对代码漂移没有任何防御。
func TestFreshInitPassesSpecCheck(t *testing.T) {
	cases := []struct {
		name string
		p    InitParams
	}{
		{name: "backend", p: InitParams{ProjectType: SpecTypeBackend}},
		{name: "frontend", p: InitParams{ProjectType: SpecTypeFrontend}},
		{name: "fullstack", p: InitParams{ProjectType: SpecTypeFullstack}},
		{name: "monorepo", p: InitParams{Packages: map[string]string{"api": "services/api"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, root := initInto(t, nil, tc.p)
			problems, err := CheckSpecRefs(root)
			if err != nil {
				t.Fatalf("CheckSpecRefs 失败: %v", err)
			}
			for _, p := range problems {
				if !IsExampleRef(p) {
					t.Errorf("全新项目出现真错误: %s:%d [%s] %s", p.SpecPath, p.Line, p.Kind, p.Ref)
				}
			}
			if n := CountSpecAssertions(root); n == 0 {
				t.Error("assertionCount = 0：模板没有可求值的断言，下游对事实漂移没有防御")
			}
		})
	}
}
