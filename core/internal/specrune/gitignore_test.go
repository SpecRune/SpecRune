package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitignore 匹配器是对着**真实 git 行为**写的，每一条断言都对照过
// `git check-ignore` / `git ls-files --others --ignored --exclude-standard`。
//
// 这里的用例不是「我以为 git 怎么工作」，而是「我验过 git 就是这么工作」。
// 手写匹配器最容易出的错是**读成自己以为的语义**：本文件修掉的三个缺陷
// （前导斜杠锚定丢失、嵌套 .gitignore 的基准取错、目录型规则误圈同名文件）
// 在纯单元视角下全部「看起来对」，只有对拍才现形。

// writeIgnoreFixture 造一个带多层 .gitignore 的仓库根。
func writeIgnoreFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		writeSpecFile(t, root, rel, body)
	}
	return root
}

func TestGitIgnoreMatchFollowsGitSemantics(t *testing.T) {
	root := writeIgnoreFixture(t, map[string]string{
		".gitignore": strings.Join([]string{
			"/anchored",      // 前导斜杠：只在根层
			"dironly/",       // 目录型规则
			"plainfile",      // 文件型规则
			"docs/*.md",      // 中间有斜杠：相对本文件目录锚定
			"!docs/keep.md",  // 反选
			"any/**/leaf.md", // `**` 跨零层或多层目录
			"q[a-z]tmp",      // 字符类
			"q[!a-z]tmp",     // 反选字符类
			`sp\ ace`,        // 转义空格
			"",
		}, "\n"),
		"core/.gitignore": strings.Join([]string{
			"nested/rel.md", // 相对 **core/** 而非仓库根
			"/core-only.md", // 相对 core/ 锚定
			"only-here.md",  // 不该作用到 core/ 之外
			"",
		}, "\n"),
		"sub/deep/.gitignore": "leaf.md\n",
	})
	c := newGitIgnoreChecker(root)

	cases := []struct {
		rel       string
		dirShaped bool
		want      bool
		why       string
	}{
		// 前导斜杠 = 锚定。原先裁掉前导斜杠再判断「还含不含斜杠」，
		// 于是 `/anchored` 降级成无锚点的 `anchored`，`sub/anchored` 被误豁免。
		{"anchored", false, true, "`/anchored` 命中根层的同名项"},
		{"sub/anchored", false, false, "`/anchored` 已锚定，子层同名项不该命中"},

		// 目录型规则只圈目录。同名的**文件** git 不忽略（实测把 `dironly` 建成
		// 文件后 `git check-ignore` 退出码为 1）。
		{"dironly/x.md", false, true, "目录型规则圈住其下的一切"},
		{"dironly", false, false, "目录型规则不圈同名的文件"},
		{"dironly/", true, true, "token 写成目录形态时目录型规则成立"},

		{"plainfile", false, true, "文件型规则命中文件"},
		{"sub/plainfile", false, true, "无锚点规则匹配任意层级"},
		{"sub/plainfile/x.md", false, true, "祖先被忽略则整条路径被忽略"},

		{"docs/a.md", false, true, "锚定模式命中"},
		{"sub/docs/a.md", false, false, "锚定模式不该命中其他目录下的同名路径"},
		{"docs/keep.md", false, false, "`!docs/keep.md` 反选生效"},

		{"any/leaf.md", false, true, "`**/` 匹配零层"},
		{"any/m/n/leaf.md", false, true, "`**/` 匹配多层"},
		{"sub/deep/leaf.md", false, true, "更深层的 .gitignore 参与判定"},
		{"core/deep/leaf.md", false, false, "该规则不在 core/ 之下"},

		{"qatmp", false, true, "`[a-z]` 命中"},
		{"q9tmp", false, true, "`[!a-z]` 命中"},
		{"sp ace", false, true, "`\\ ` 转义空格后按字面量匹配"},

		// 嵌套 .gitignore 的基准是**它自己所在的目录**。原先拿仓库相对路径
		// 去比，于是这两个方向同时错：既漏（`core/nested/rel.md` 不命中），
		// 又凭空豁免（`sub/only-here.md` 被命中）。
		{"core/nested/rel.md", false, true, "规则相对 core/ 解释"},
		{"sub/nested/rel.md", false, false, "core/ 的规则不该管到 sub/"},
		{"core/core-only.md", false, true, "core/ 的 `/` 锚定"},
		{"core/x/core-only.md", false, false, "core/ 的锚定规则不下沉"},
		{"core/only-here.md", false, true, "core/ 的无锚点规则"},
		{"sub/only-here.md", false, false, "core/ 的规则不该管到 sub/"},
	}
	for _, tc := range cases {
		got := c.match(tc.rel, tc.dirShaped)
		if got.ignored != tc.want {
			t.Errorf("%s：%q 应 ignored=%v，实际 %v（viaDir=%v，命中 %s:%d %s）",
				tc.why, tc.rel, tc.want, got.ignored, got.viaDir, got.source, got.line, got.rule)
		}
	}
}

// 父目录被排除后子文件无法反选回来——git 的规则，`!` 只对**父目录未被排除**的
// 路径生效。少了祖先优先这一段，`dironly/keep.md` 会被判成「未忽略」。
func TestGitIgnoreParentExclusionBeatsNegation(t *testing.T) {
	root := writeIgnoreFixture(t, map[string]string{
		".gitignore": "build/\n!build/keep.json\n",
	})
	if v := newGitIgnoreChecker(root).match("build/keep.json", false); !v.ignored {
		t.Errorf("父目录被排除时子文件仍应被忽略，实际 ignored=%v", v.ignored)
	}
}

// viaDir 是判据⑤「只认目录型规则」的唯一依据，分错就会把被 `.gitignore`
// 误收的**源文件**当成运行期命名空间放过。
func TestGitIgnoreViaDirTracksRuleForm(t *testing.T) {
	root := writeIgnoreFixture(t, map[string]string{
		".gitignore": "ns/\nplain\n",
	})
	c := newGitIgnoreChecker(root)
	if v := c.match("ns/x.md", false); !v.ignored || !v.viaDir {
		t.Errorf("目录型规则圈出的路径：ignored=%v viaDir=%v，应为 true true", v.ignored, v.viaDir)
	}
	if v := c.match("plain", false); !v.ignored || v.viaDir {
		t.Errorf("文件型规则圈出的路径：ignored=%v viaDir=%v，应为 true false", v.ignored, v.viaDir)
	}
	// 祖先由**文件型**规则命中时不冒充目录型：判据宁可漏豁免，也不得放过
	// 源文件引用。git 在这种情况下确实也判为忽略，但「被 gitignore 忽略的
	// 某个具体文件」与「一整片运行时命名空间」是两回事，豁免只给后者。
	if v := c.match("plain/x.md", false); !v.ignored || v.viaDir {
		t.Errorf("祖先由文件型规则命中：ignored=%v viaDir=%v，应为 true false", v.ignored, v.viaDir)
	}
	if v := c.match("ns/x.md", false); v.source != ".gitignore" || v.line != 1 {
		t.Errorf("message 的出处应为 .gitignore:1，实际 %s:%d", v.source, v.line)
	}
}

// 每个目录只读一次 `.gitignore`：判据在每个 token 上问一次，一次判定会走完整条
// 目录链。不缓存就是同一批文件被反复读。
func TestGitIgnoreReadsEachFileOnce(t *testing.T) {
	root := writeIgnoreFixture(t, map[string]string{".gitignore": "ns/\n"})
	c := newGitIgnoreChecker(root)
	for range 3 {
		c.match("a/b/ns/x.md", false)
	}
	// 走过的目录链是 `a/b/ns` 与 `a/b/ns/x.md` 两圈的并集。某目录自己的
	// .gitignore 不适用于它自己，所以 `a/b/ns` 那层不会被查——它在祖先循环里
	// 就已返回。
	for _, dir := range []string{"", "a", "a/b"} {
		if !c.loaded[dir] {
			t.Errorf("目录 %q 走过却没标记为已加载", dir)
		}
	}
	// 缺失的 .gitignore 同样要记为已尝试，否则每次判定都重新 stat 一遍
	c.match("no/such/dir/x.md", false)
	if !c.loaded["no/such/dir"] {
		t.Error("缺失的 .gitignore 也应记为已尝试")
	}
	// 二次查询返回同一份规则，不重新读盘
	if len(c.rulesIn("")) != 1 {
		t.Errorf("根 .gitignore 应只解析出 1 条规则，实际 %d", len(c.rulesIn("")))
	}
}

// 仓库根缺失时判定器必须安静退化，而不是崩或乱豁免。
func TestGitIgnoreMissingRootDegrades(t *testing.T) {
	c := newGitIgnoreChecker(filepath.Join(t.TempDir(), "nosuchrepo"))
	if v := c.match("ns/x.md", false); v.ignored {
		t.Error("仓库不存在时不该判为已忽略")
	}
	if v := c.match("", true); v.ignored {
		t.Error("空路径不该判为已忽略")
	}
	var nilChecker *gitIgnoreChecker
	if v := nilChecker.match("ns/x.md", false); v.ignored {
		t.Error("nil 判定器不该判为已忽略")
	}
	if r := nilChecker.rulesIn(""); r != nil {
		t.Error("nil 判定器不该返回规则")
	}
}

// 行尾空白裁剪规则：git 裁掉尾空白，除非空白前面是反斜杠。
func TestIgnoreLineTrimming(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"foo   ", "foo"},
		{"foo\t", "foo"},
		{"foo\\ ", "foo\\ "},
		{"  foo", "  foo"},
	} {
		if got := trimIgnoreLine(tc.in); got != tc.want {
			t.Errorf("trimIgnoreLine(%q) = %q，应为 %q", tc.in, got, tc.want)
		}
	}
}

// 编译不出正则的形态宁可不忽略：读错的方向是放过真错误。
func TestParseIgnoreRuleRejectsUnbuildable(t *testing.T) {
	// 注意「`/`」与「`!`」单独成行属于无主体，不进规则表；而孤立的 `\`
	// 是合法模式（匹配名为 `\` 的文件），不该被当成解析失败。
	for _, line := range []string{"", "# 注释", "/", "!"} {
		if _, ok := parseIgnoreRule(line, "", ".gitignore", 1); ok {
			t.Errorf("%q 应被拒绝", line)
		}
	}
	r, ok := parseIgnoreRule("!ns/", "", ".gitignore", 7)
	if !ok || !r.negate || !r.dirOnly {
		t.Errorf("`!ns/` 应解析为反选目录型规则，实际 %+v", r)
	}
	if r.line != 7 {
		t.Errorf("行号应为 7，实际 %d", r.line)
	}
}

// 分隔符出现在开头或中间即锚定到本文件目录（git 原文语义）。
func TestParseIgnoreRuleAnchoring(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"/foo", true},
		{"a/b", true},
		{"foo", false},
		{"foo/", false},
		{"**/foo", true},
	} {
		r, ok := parseIgnoreRule(tc.line, "", ".gitignore", 1)
		if !ok {
			t.Fatalf("%q 解析失败", tc.line)
		}
		if r.anchored != tc.want {
			t.Errorf("%q 的 anchored 应为 %v，实际 %v", tc.line, tc.want, r.anchored)
		}
	}
}

// 目录名本身就是规则所在目录时，规则不该越过该目录的边界。
func TestGitIgnoreDoesNotEscapeItsDirectory(t *testing.T) {
	root := writeIgnoreFixture(t, map[string]string{
		".specrune/.gitignore": "*.tmp\n",
	})
	c := newGitIgnoreChecker(root)
	if v := c.match(".specrune/x.tmp", false); !v.ignored {
		t.Error(".specrune/x.tmp 应被 .specrune/.gitignore 忽略")
	}
	if v := c.match("docs/x.tmp", false); v.ignored {
		t.Error(".specrune/.gitignore 的规则不该作用到 docs/")
	}
}

// 磁盘上真实存在但 token 带尾斜杠时，不该因 stat 而改变判定——本匹配器只读规则。
func TestGitIgnoreIgnoresDiskState(t *testing.T) {
	root := writeIgnoreFixture(t, map[string]string{".gitignore": "ns/\n"})
	if err := os.MkdirAll(filepath.Join(root, "ns"), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := newGitIgnoreChecker(root).match("ns/x.md", false); !v.ignored {
		t.Error("规则命中与否不应取决于磁盘上有无该目录")
	}
}
