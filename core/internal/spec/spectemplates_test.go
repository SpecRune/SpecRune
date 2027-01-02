package spec

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// 本文件锁定规范模板本身（spectemplates.go）：项目类型分派、包名归一化、
// index 落点与模板正文的护栏。
//
// 模板**如何被 init 落盘**（不覆盖用户编辑、config.yaml 只追加、换行与跳过说明）
// 由 specrune 包的 init 集成测试覆盖——那是 InitProject 的契约，不属于本包。

// TestSpecIndexLinksResolve 检查 index 里的相对链接都指向真实文件。
//
// 这条在真实项目里很容易悄悄坏掉：index 是唯一入口，链接指向一个不存在的
// 文件时，读者（人或子代理）得出的结论是「这份规范不存在」，而不是
// 「链接写错了」。初铺的 index 只有一张空表，故零链接是合法状态；此时真正
// 该断言的不是链接，而是那张空表壳仍可被 `specs --fix` 认成唯一落点。
func TestSpecIndexLinksResolve(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string, perm os.FileMode) error {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		return os.WriteFile(full, []byte(content), perm)
	}
	mkdir := func(rel string) error {
		return os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755)
	}
	if err := WriteSpecDocs(SpecTypeFullstack, "", write, mkdir); err != nil {
		t.Fatal(err)
	}

	linkRe := regexp.MustCompile(`\]\(\./([^)]+)\)`)
	for _, layer := range SpecLayersForType(SpecTypeFullstack) {
		rel := layer + "/index.md"
		p := filepath.Join(root, disk.DirWorkflow, disk.DirSpec, filepath.FromSlash(rel))
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", rel, err)
		}
		if anchor, cands := indexAppendAnchor(filepath.ToSlash(filepath.Join(disk.DirWorkflow, disk.DirSpec, rel)), string(raw)); anchor == 0 || len(cands) != 1 {
			t.Errorf("%s 没有唯一的文件表落点（anchor=%d, 候选=%d）：specs --fix 无法自动收录", rel, anchor, len(cands))
		}
		links := linkRe.FindAllStringSubmatch(string(raw), -1)
		for _, m := range links {
			target := filepath.Join(filepath.Dir(p), filepath.FromSlash(m[1]))
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s 链接指向不存在的文件: %s", rel, m[1])
			}
		}
	}
}

// TestSpecDocsContainNoSpliceJunk 锁死模板拼接事故：fence/tick 必须在原始字符串
// 字面量外拼接。拼接表达式一旦写进字面量，就会原样落盘到用户仓库（2026-09-26
// 事故：当时的三份 guides 文档与两个 directory 模板的代码围栏全部损坏）。
func TestSpecDocsContainNoSpliceJunk(t *testing.T) {
	var docs []SpecDoc
	for _, layer := range SpecLayersForType(SpecTypeFullstack) {
		docs = append(docs, specDocsForLayer(layer, "")...)
		docs = append(docs, specDocsForLayer(layer, "api/")...)
	}
	for _, doc := range docs {
		for _, junk := range []string{"+ tick +", "+ fence +"} {
			if strings.Contains(doc.Content, junk) {
				t.Errorf("%s 含拼接残渣 %q——fence/tick 必须在字面量外拼接",
					filepath.ToSlash(doc.Rel), junk)
			}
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

// TestSpecTemplatesCarryGuards 锁定「下游起步即有护栏」：生成的规范必须带
// 锚点、可求值的断言，以及至少一条 req: 引用（能否解析由 specrune 包的
// TestFreshInitPassesSpecCheck 覆盖）。
//
// 这不是文档完整性测试。模板里没有锚点与断言时，下游项目拿到的是一份无法被
// specs --check 校验的裸文档：代码一动，规范里的说法就静默变成错的，而错法
// 没有任何输出。req: 引用同理——没有它，锚点只是装饰，anchor-ref 无物可解。
func TestSpecTemplatesCarryGuards(t *testing.T) {
	for _, typ := range []SpecProjectType{SpecTypeBackend, SpecTypeFrontend, SpecTypeFullstack} {
		t.Run(string(typ), func(t *testing.T) {
			anchors, asserts, reqs := 0, 0, 0
			for _, layer := range SpecLayersForType(typ) {
				for _, doc := range SpecDocsForLayer(typ, layer, "") {
					for line := range strings.SplitSeq(doc.Content, "\n") {
						trimmed := strings.TrimSpace(line)
						if headingLevel(trimmed) > 0 && headingAnchorRe.MatchString(trimmed) {
							anchors++
						}
						if trimmed == assertFenceTag {
							asserts++
						}
						if ReqMarkerRe.MatchString(trimmed) {
							reqs++
						}
					}
				}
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
