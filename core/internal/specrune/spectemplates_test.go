package specrune

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/spec"
)

// 本文件锁定 init 铺出来的规范目录与其**文件集合**契约（InitProject 的落盘行为）：
// 项目类型分派、不覆盖用户编辑、config.yaml 只追加、换行与跳过说明。
//
// 规范模板本身（正文护栏、类型解析、包名归一化）由 internal/spec 的测试覆盖。

// wantSpecFiles 是层目录名对应的落盘文件（每层只有一份 index.md）。
//
// 用层名而不是项目类型作键：层集合已由 spec.SpecLayersForType 决定，这张表只锁
// 「某个层目录下应有什么文件」，不必为 fullstack 再重复一遍加法。
var wantSpecFiles = map[string][]string{
	"backend":  {"backend/index.md"},
	"frontend": {"frontend/index.md"},
}

func specFilesForType(t spec.SpecProjectType) []string {
	var out []string
	for _, layer := range spec.SpecLayersForType(t) {
		out = append(out, wantSpecFiles[layer]...)
	}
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
	base := filepath.Join(root, disk.DirWorkflow, disk.DirSpec)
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
		explicit    spec.SpecProjectType
		wantType    spec.SpecProjectType
		wantSpecSet []string
	}{
		{
			name:        "backend-only: go.mod",
			files:       map[string]string{"go.mod": "module demo\n"},
			wantType:    spec.SpecTypeBackend,
			wantSpecSet: specFilesForType(spec.SpecTypeBackend),
		},
		{
			name:        "frontend-only: vite config",
			files:       map[string]string{"vite.config.ts": "export default {}\n"},
			wantType:    spec.SpecTypeFrontend,
			wantSpecSet: specFilesForType(spec.SpecTypeFrontend),
		},
		{
			name: "fullstack: go.mod + react dep",
			files: map[string]string{
				"go.mod":       "module demo\n",
				"package.json": `{"dependencies":{"react":"^19.0.0"}}`,
			},
			wantType:    spec.SpecTypeFullstack,
			wantSpecSet: specFilesForType(spec.SpecTypeFullstack),
		},
		{
			name:        "unknown falls back to fullstack",
			files:       map[string]string{"README.md": "# nothing to go on\n"},
			wantType:    spec.SpecTypeFullstack,
			wantSpecSet: specFilesForType(spec.SpecTypeFullstack),
		},
		{
			name:        "explicit --type wins over detection",
			files:       map[string]string{"go.mod": "module demo\n"},
			explicit:    spec.SpecTypeFrontend,
			wantType:    spec.SpecTypeFrontend,
			wantSpecSet: specFilesForType(spec.SpecTypeFrontend),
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

// TestSpecDocsAreLF 锁定规范文档按字面写出（LF）。
//
// 这组文件与 task.json / 会话记录分属两个写入器，换行行为不同。用错了不会
// 报错，只会在每次工具切换时把整篇文档重写一遍。
func TestSpecDocsAreLF(t *testing.T) {
	_, root := initInto(t, map[string]string{
		"go.mod":       "module demo\n",
		"package.json": `{"dependencies":{"react":"^19.0.0"}}`,
	}, InitParams{})
	base := filepath.Join(root, disk.DirWorkflow, disk.DirSpec)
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

// TestSpecDocsNeverOverwriteUserEdits 检查重跑 init 不会覆盖用户填过的规范。
//
// 这是 init 的核心承诺：规范目录的内容是用户写的，一次重跑就把它换回模板，
// 等于让所有人不敢再重跑 init。spec 目录已存在时走的是「整块跳过」而非
// 逐文件跳过，所以也不会再往 Skipped/Created 里塞 spec 条目。
func TestSpecDocsNeverOverwriteUserEdits(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, disk.DirWorkflow, disk.DirSpec, "backend", "index.md")
	mine := "# my own index\n\nhand written\n"
	if err := os.WriteFile(target, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "alice"})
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
	specPrefix := disk.DirWorkflow + "/" + disk.DirSpec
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
		Packages: map[string]string{
			"api":          "packages/api",
			"web":          "packages/web",
			"plain":        "packages/plain",
			"@acme/scoped": "packages/api",
		},
	}); err != nil {
		t.Fatal(err)
	}

	specRoot := filepath.Join(root, disk.DirWorkflow, disk.DirSpec)
	has := func(rel string) bool {
		_, err := os.Stat(filepath.Join(specRoot, filepath.FromSlash(rel)))
		return err == nil
	}
	for _, want := range []string{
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
		"guides/index.md",       // init 不再铺跨层指南
		"web/guides/index.md",   // 也不在包内重复
	} {
		if has(bad) {
			t.Errorf("不应存在 %s", bad)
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
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(root, disk.DirWorkflow, disk.FileConfig)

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
		{name: "backend", p: InitParams{ProjectType: spec.SpecTypeBackend}},
		{name: "frontend", p: InitParams{ProjectType: spec.SpecTypeFrontend}},
		{name: "fullstack", p: InitParams{ProjectType: spec.SpecTypeFullstack}},
		{name: "monorepo", p: InitParams{Packages: map[string]string{"api": "services/api"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, root := initInto(t, nil, tc.p)
			problems, err := spec.CheckSpecRefs(root)
			if err != nil {
				t.Fatalf("CheckSpecRefs 失败: %v", err)
			}
			for _, p := range problems {
				if !spec.IsExampleRef(p) {
					t.Errorf("全新项目出现真错误: %s:%d [%s] %s", p.SpecPath, p.Line, p.Kind, p.Ref)
				}
			}
			if n := spec.CountSpecAssertions(root); n == 0 {
				t.Error("assertionCount = 0：模板没有可求值的断言，下游对事实漂移没有防御")
			}
		})
	}
}
