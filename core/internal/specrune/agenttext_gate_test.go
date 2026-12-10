package specrune

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// agenttext_gate_test.go 守的是「进上下文窗口的文本」自身的形状（任务
// 12-08-agent-text-audit）：体积棘轮、裸行号、占位符、空标题。规格里引用的
// 文件是否存在归 speccheck；这里只管所有面向 agent 的 markdown 共有的、
// 机器判得定的那几条。判断性的内容取舍不在这里——那由 eval 证据决定。

// agentDoc 是一份面向 agent 的文本，Rel 是仓库相对路径（正斜杠）。
type agentDoc struct {
	Rel     string
	Content string
}

// agentTextClasses 是体积棘轮的分组：组内每个文件、以及组内总量都不得超限。
// 上限按「当前占用向上取整」定，只允许往下收紧。
var agentTextClasses = map[string]struct {
	dirs     []string
	perFile  int
	total    int
	required bool
}{
	"root":    {dirs: []string{"AGENTS.md"}, perFile: 1024, total: 1024, required: true},
	"agents":  {dirs: []string{".pi/agents", "plugins/pi/agents"}, perFile: 4096, total: 20480},
	"prompts": {dirs: []string{".pi/prompts", "plugins/pi/prompts"}, perFile: 2048, total: 7168},
	"skills":  {dirs: []string{".agents/skills"}, perFile: 12288, total: 112640},
	"spec":    {dirs: []string{".specrune/spec"}, perFile: 28672, total: 819200},
}

func repoRootT(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	if info, err := os.Stat(filepath.Join(root, "core", "go.mod")); err != nil || info.IsDir() {
		t.Fatalf("仓库根锚点缺失: core/go.mod 不存在（%v）", err)
	}
	return root
}

// classDocs 收集若干目录下全部 markdown（单文件路径原样读入）。目录缺失时跳过。
func classDocs(t *testing.T, root string, dirs []string) []agentDoc {
	t.Helper()
	var out []agentDoc
	for _, dir := range dirs {
		abs := filepath.Join(root, filepath.FromSlash(dir))
		info, err := os.Stat(abs)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			b, err := os.ReadFile(abs)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, agentDoc{dir, string(b)})
			continue
		}
		err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			out = append(out, agentDoc{filepath.ToSlash(rel), string(b)})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestAgentTextBudgets(t *testing.T) {
	root := repoRootT(t)
	for _, name := range slices.Sorted(maps.Keys(agentTextClasses)) {
		class := agentTextClasses[name]
		t.Run(name, func(t *testing.T) {
			docs := classDocs(t, root, class.dirs)
			if len(docs) == 0 && class.required {
				t.Fatalf("%v 一个文件都没检查到——棘轮必须失败而非跳过", class.dirs)
			}
			total := 0
			for _, d := range docs {
				n := len(d.Content)
				total += n
				if n > class.perFile {
					t.Errorf("%s %d 字节，超出单文件上限 %d", d.Rel, n, class.perFile)
				}
			}
			if total > class.total {
				t.Errorf("%v 合计 %d 字节，超出总量上限 %d", class.dirs, total, class.total)
			}
		})
	}
}

var (
	agentAnchorTokRe = regexp.MustCompile("(^|[\\s(（=|\"'`])([\\w./-]+\\.[a-z0-9]+):(\\d+(?:-\\d+)*)")
	agentExtRe       = regexp.MustCompile(`\.(go|mjs|cjs|js|ts|tsx|json|md|yml|yaml|sh|ps1|py)$`)

	agentCommentRe     = regexp.MustCompile(`<!--[\s\S]*?-->`)
	agentPlaceholderRe = regexp.MustCompile(`\b(TODO|TBD|FIXME)\b|待补充|待填写`)
	agentHeadingRe     = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*$`)
	agentItemPrefixRe  = regexp.MustCompile(`^\s*(?:[-*+]|>|\||\d+[.)])?\s*`)
)

// agentPlaceholderItem 判定一行是不是「只剩占位符的条目」。行内提到 TODO（状态词表、
// 写作规则的例句）不算，条目本身以它开头才算。
func agentPlaceholderItem(line string) bool {
	s := agentItemPrefixRe.ReplaceAllString(line, "")
	loc := agentPlaceholderRe.FindStringIndex(s)
	return loc != nil && loc[0] <= 2
}

// liveLineAnchors 报告正文里指向真实文件的行号引用。
//
// 正文反引号与围栏代码块都扫：speccheck 只扫反引号、把围栏当作「引用原文」放过，
// 而围栏里的 `cli/context.go:461` 同样改一行就指错，没有任何东西校验它。
// resolve 报告（可按仓库相对后缀匹配的）基路径是否真实存在；不存在的示例路径
// （`path.go:123`）不算。
func liveLineAnchors(content string, resolve func(base string) bool) []string {
	var out []string
	for line := range strings.SplitSeq(content, "\n") {
		for _, m := range agentAnchorTokRe.FindAllStringSubmatch(line, -1) {
			base := m[2]
			if agentExtRe.MatchString(base) && resolve(base) {
				out = append(out, base+":"+m[3])
			}
		}
	}
	return out
}

// repoFileResolver 返回按「等于或以 /base 结尾」匹配仓库文件的判定，索引只收
// 带已知扩展名的文件。
func repoFileResolver(t *testing.T, root string) func(string) bool {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "node_modules" || name == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if agentExtRe.MatchString(name) {
			rel, _ := filepath.Rel(root, p)
			files = append(files, "/"+filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return func(base string) bool {
		return slices.ContainsFunc(files, func(f string) bool {
			return f == "/"+base || strings.HasSuffix(f, "/"+base)
		})
	}
}

// fenceMark 标记围栏标记行：算标题下的正文，但不参与占位符匹配。
const fenceMark = "\x00"

// agentDocBody 去掉 HTML 注释后按行返回正文；空串表示该行不是正文（空行或围栏内）。
func agentDocBody(content string) []string {
	content = agentCommentRe.ReplaceAllString(content, "")
	body := make([]string, strings.Count(content, "\n")+1)
	var f fenceState
	for i, line := range strings.Split(content, "\n") {
		switch {
		case f.fenceLine(line):
			body[i] = fenceMark
		case f.length == 0:
			body[i] = line
		}
	}
	return body
}

// agentDocProblems 报告一份文本的占位符条目与空标题，每条带行号。
func agentDocProblems(content string) []string {
	var out []string
	body := agentDocBody(content)
	for i, line := range body {
		if line != fenceMark && agentPlaceholderItem(line) {
			out = append(out, "(第 "+strconv.Itoa(i+1)+" 行) 占位符条目 "+strings.TrimSpace(line))
		}
		h := agentHeadingRe.FindStringSubmatch(line)
		if h == nil {
			continue
		}
		empty := true
		for _, next := range body[i+1:] {
			if strings.TrimSpace(next) == "" {
				continue
			}
			if n := agentHeadingRe.FindStringSubmatch(next); n != nil && len(n[1]) <= len(h[1]) {
				break
			}
			empty = false
			break
		}
		if empty {
			out = append(out, "(第 "+strconv.Itoa(i+1)+" 行) 空标题 "+h[2])
		}
	}
	return out
}

func TestAgentTextHasNoLiveLineAnchors(t *testing.T) {
	root := repoRootT(t)
	resolve := repoFileResolver(t, root)
	var dirs []string
	for _, class := range agentTextClasses {
		dirs = append(dirs, class.dirs...)
	}
	for _, d := range classDocs(t, root, dirs) {
		for _, a := range liveLineAnchors(d.Content, resolve) {
			t.Errorf("%s 裸行号 %s：改一行代码就指错，写「文件 + 符号」", d.Rel, a)
		}
	}
}

// agentQuotedRe 覆盖「引用别人的说法」：双引号、「」与反引号内的文本不算自述。
// 写作规则本身要把禁用话术引起来作反例，不排除就会自己抓自己。
var (
	agentQuotedRe  = regexp.MustCompile(`"[^"\n]*"|「[^」\n]*」|` + "`[^`\n]*`")
	agentAbsenceRe = regexp.MustCompile(`(?i)^not yet (reviewed|checked)|^to be (completed|filled|done)( later| in)?$|^尚未(复核|实现)`)
)

// agentAbsenceReports 报告缺席自述。只算「条目本身就是一句缺席声明」的行：
// 状态图例、写作规则的反例列表里话术出现在句子中间，不是自述。
func agentAbsenceReports(content string) []string {
	var out []string
	for i, line := range agentDocBody(content) {
		if line == fenceMark {
			continue
		}
		s := strings.TrimSpace(agentItemPrefixRe.ReplaceAllString(agentQuotedRe.ReplaceAllString(line, ""), ""))
		s = strings.Trim(s, "。.；;，,：:")
		if agentAbsenceRe.MatchString(s) {
			out = append(out, "(第 "+strconv.Itoa(i+1)+" 行) 缺席自述 "+strings.TrimSpace(line))
		}
	}
	return out
}

func TestAgentTextHasNoAbsenceSelfReports(t *testing.T) {
	root := repoRootT(t)
	var dirs []string
	for _, class := range agentTextClasses {
		dirs = append(dirs, class.dirs...)
	}
	// 嵌入资产是 .agents/skills 的副本，同样会随二进制进宿主上下文。
	dirs = append(dirs, "core/internal/specrune/assets/skills")
	for _, d := range classDocs(t, root, dirs) {
		for _, p := range agentAbsenceReports(d.Content) {
			t.Errorf("%s %s：只写验证过的事实，不写「尚未」", d.Rel, p)
		}
	}
}

func TestAgentAbsenceReportsSkipsQuotedExamples(t *testing.T) {
	yes := []string{"## A\n\nnot yet reviewed\n", "## A\n尚未复核\n", "## A\n\n- to be filled later\n", "## A\n\n- to be completed\n"}
	for _, c := range yes {
		if len(agentAbsenceReports(c)) == 0 {
			t.Errorf("应抓到的缺席自述: %q", c)
		}
	}
	no := []string{
		"## A\n\n- Self-reports of absence (\"not yet reviewed\", \"to be filled\"). State what you verified.\n",
		"## A\n\n- 禁「尚未复核」，只写实测结果\n",
		"## A\n\n```text\nnot yet reviewed\n```\n",
		"## A\n\n- Self-reports of absence (\"not yet\n  reviewed\", \"to be filled\") are not contracts.\n",
		"## A\n  `open` → `fixed` (edited, not yet verified) → `verified`.\n",
		"## A\n\nThe spec is verified; to be filled in by the author is banned.\n",
	}
	for _, c := range no {
		if got := agentAbsenceReports(c); len(got) != 0 {
			t.Errorf("引用/围栏内的示例不应报，%q → %v", c, got)
		}
	}
}

func TestAgentTextHasNoPlaceholders(t *testing.T) {
	root := repoRootT(t)
	var dirs []string
	checked := 0
	for _, class := range agentTextClasses {
		dirs = append(dirs, class.dirs...)
	}
	for _, d := range classDocs(t, root, dirs) {
		checked++
		for _, p := range agentDocProblems(d.Content) {
			t.Errorf("%s %s", d.Rel, p)
		}
	}
	if checked == 0 {
		t.Fatal("一个文件都没检查到——闸门必须失败而非跳过")
	}
}

// TestAgentDocProblemsDetectsViolations 是闸门自身的反例：每条规则至少有一个
// 必须被抓到的样本和一个必须放过的样本。
func TestAgentDocProblemsDetectsViolations(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "todo 条目", content: "# A\n\n- TODO\n", want: []string{"占位符条目"}},
		{name: "表格里的 TBD", content: "# A\n\n| x |\n| --- |\n| TBD |\n", want: []string{"占位符条目"}},
		{name: "文末空标题", content: "# A\n\n正文\n\n## B\n", want: []string{"空标题 B"}},
		{name: "同级标题紧挨", content: "# A\n\n## B\n## C\n\n正文\n", want: []string{"空标题 B"}},
		{name: "总标题下接小节不算", content: "# A\n## B\n\n正文\n", want: nil},
		{name: "提到 TODO 不算", content: "# A\n\nstatus (TODO / DONE). \"Add more tests\" is not an action.\n- No placeholders, empty headings or \"TODO: fill this in\".\n", want: nil},
		{name: "围栏算正文", content: "## B\n\n```bash\ngit status\n```\n", want: nil},
		{name: "高级标题不算空壳", content: "# A\n## B\n正文\n", want: nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := agentDocProblems(c.content)
			for _, w := range c.want {
				if !slices.ContainsFunc(got, func(g string) bool { return strings.Contains(g, w) }) {
					t.Errorf("漏报 %q，实际 %v", w, got)
				}
			}
			if len(got) != len(c.want) {
				t.Errorf("问题数 %d，期望 %d：%v", len(got), len(c.want), got)
			}
		})
	}
}

func TestLiveLineAnchorsDetectsFencedAnchors(t *testing.T) {
	yes := func(base string) bool { return base != "path.go" }
	content := "```go\nResolveActiveTask(root) // cli/context.go:461\n```\n正文 `internal/cli/task.go:17` 与示例 `path.go:123`，端口 `localhost:8080`。\n"
	if got := liveLineAnchors(content, yes); len(got) != 2 {
		t.Errorf("围栏内与反引号内的真实行号都要抓，实际 %v", got)
	}
	if got := liveLineAnchors(content, func(string) bool { return false }); len(got) != 0 {
		t.Errorf("基路径不存在时不应报，实际 %v", got)
	}
}

// sourceOnlyFragments 列出只存在于「构建 SpecRune 自身的那个仓库」的路径片段（任务
// 12-10-agent-text-budget-generic）。技能随二进制进任何仓库，点名这些路径只会让下游
// agent 去找不存在的文件。清单以嵌入源零误报为准：每条都要说得出「为什么只在本仓库
// 存在」才能进表；下游合法的路径（`.specrune/tasks/`、`.specrune/spec/`、
// `.agents/skills/`、用户自己项目的源码路径）不在表内。
var sourceOnlyFragments = []struct {
	re  *regexp.Regexp
	why string
	fix string
}{
	{
		re:  regexp.MustCompile(`core/internal/`),
		why: "SpecRune 自己的 Go 源码树",
		fix: "写下发后仍能定位的东西：命令用法、文档页或技能名",
	},
	{
		// 路径 token：`_test.go` 之前至少一个标识符字符。具体测试文件名一律算
		// （`x_test.go` 这类示意写法同样命中）；要示意就写裸后缀 `_test.go` 或
		// 通配符 `*_test.go`，这两个不算。
		re:  regexp.MustCompile(`[\w./-]*\w_test\.go\b`),
		why: "SpecRune 自己的测试文件",
		fix: "写「由哪条检查守住」；测试名写进规范页，不写进下发的技能文本",
	},
	{
		re:  regexp.MustCompile(`cmd/specrune/`),
		why: "SpecRune 命令的源码目录",
		fix: "写 CLI 用法（`specrune <子命令>`），不写它的源码目录",
	},
	{
		re:  regexp.MustCompile(`\.specrune-ablation\b`),
		why: "SpecRune 仓库之外的实验装置目录",
		fix: "写实验方法，不写装置放在哪台机器的哪里",
	},
}

// sourceOnlyPaths 报告一份文本里点名的、只存在于 SpecRune 源仓库的路径，每条带
// 行号、片段与修法。反引号与围栏一视同仁：围栏里的示例路径同样会让下游 agent 去找。
func sourceOnlyPaths(content string) []string {
	var out []string
	n := 0
	for line := range strings.SplitSeq(content, "\n") {
		n++
		for _, f := range sourceOnlyFragments {
			for _, m := range f.re.FindAllString(line, -1) {
				out = append(out, fmt.Sprintf("(第 %d 行) %q——%s；改成：%s", n, m, f.why, f.fix))
			}
		}
	}
	return out
}

// TestAgentTextHasNoSourceRepoPaths 守嵌入技能的分发面：扫随二进制下发的嵌入源，
// 不是仓库里的安装副本（副本与嵌入源逐字节一致由别的闸门守）。
func TestAgentTextHasNoSourceRepoPaths(t *testing.T) {
	checked := 0
	for _, s := range assets.Skills() {
		if !strings.HasSuffix(s.Rel, ".md") {
			continue
		}
		checked++
		for _, p := range sourceOnlyPaths(s.Content) {
			t.Errorf("技能 %s/%s 点名了只存在于 SpecRune 源仓库的路径：%s", s.Name, s.Rel, p)
		}
	}
	if checked == 0 {
		t.Fatal("一个嵌入技能文档都没检查到——闸门必须失败而非跳过")
	}
}

// TestAgentTextSourceRepoPathsDetectsViolations 是闸门自身的反例：每个片段都有一个
// 必须被抓到的样本（含围栏内的），报告要带行号与修法；下游合法的路径必须放过。
func TestAgentTextSourceRepoPathsDetectsViolations(t *testing.T) {
	catch := []struct {
		want    string
		line    string
		content string
	}{
		{"core/internal/", "第 3 行", "# A\n\n见 `core/internal/specrune/speccheck.go`。\n"},
		{"skilldocs_gate_test.go", "第 3 行", "# A\n\n由 `skilldocs_gate_test.go` 守住。\n"},
		{"cmd/specrune/", "第 4 行", "# A\n\n```text\ncmd/specrune/main.go\n```\n"},
		{".specrune-ablation", "第 3 行", "# A\n\n装置在仓库外的 `.specrune-ablation/`。\n"},
	}
	for _, c := range catch {
		got := sourceOnlyPaths(c.content)
		if len(got) != 1 || !strings.Contains(got[0], c.want) {
			t.Errorf("应抓到 %q，实际 %v", c.want, got)
			continue
		}
		for _, part := range []string{"(" + c.line + ")", "改成："} {
			if !strings.Contains(got[0], part) {
				t.Errorf("报告缺 %q：%s", part, got[0])
			}
		}
	}
	pass := []string{
		"# A\n\n证据在 `.specrune/tasks/<slug>/eval/scorecard-final.md`。\n",
		"# A\n\n规范页在 `.specrune/spec/<layer>/<file>.md`，技能落在 `.agents/skills/<name>/SKILL.md`。\n",
		"# A\n\n| `internal/service/store.go` | 函数签名 |\n",
		"# A\n\n以 `_test.go` 结尾的文件；跑 `*_test.go` 里的用例。\n",
		"# A\n\n```bash\nspecrune update --dry-run\n```\n",
	}
	for _, content := range pass {
		if got := sourceOnlyPaths(content); len(got) != 0 {
			t.Errorf("下游合法的路径不应报，%q → %v", content, got)
		}
	}
}
