package specrune

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 本文件把「规范页的行为由谁证明」变成可执行的检查。散文里写「由 X 测试锁死」时，
// 那个名字一旦改名就静默变成谎言——没有任何东西会红。这里改成机器核对：
//
//  1. 规范页里点名的测试函数 / 测试文件必须真实存在；
//  2. 每一页至少被一处代码或测试 `req:` 引用，或者点名了一个存在的测试；
//  3. 两条都不满足的页面必须进 specPagesWithoutEnforcement 名单，且名单只许缩小。
//
// 退役记录（删除、改名、不复存在）允许提到已经不存在的名字：那是在记历史，不是在声称覆盖。

var (
	testNameTokRe = regexp.MustCompile(`\b(Test[A-Z]\w*)\b`)
	funcDeclTokRe = regexp.MustCompile(`(?m)^func (Test\w+)`)
	testFileTokRe = regexp.MustCompile("`([\\w./-]+_test\\.go)`|`([\\w./-]+\\.test\\.mjs)`")
	reqTokRe      = regexp.MustCompile(`req:([\w/.-]+)#`)
	retirementRe  = regexp.MustCompile(`~~|删除|退役|不复存在|随平台包|已消失|已改写|不是 `)
	srcFileExtRe  = regexp.MustCompile(`\.(go|mjs|cjs|js|ts|yml|yaml|sh|ps1)$`)
)

// specPagesWithoutEnforcement 是「当前没有任何机器强制点」的规范页。只许减少：
// 某一页被测试引用后，本名单必须同步删掉该行，否则 TestSpecPagesHaveMachineEnforcement 会红。
var specPagesWithoutEnforcement = map[string]string{
	"naming-review.md":            "历史核查记录，不是契约",
	"runtime-artifact-example.md": "判据示例页；行为由 speccheck 的 path-example 用例锁死",
}

// specSourceFiles 收集会被规范页引用的代码与测试（含仓库根的任务/CI 配置）。
func specSourceFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, top := range []string{"core", "plugins", "npm"} {
		base := filepath.Join(root, top)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if name := d.Name(); name == "node_modules" || name == "dist" || name == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if srcFileExtRe.MatchString(p) {
				out = append(out, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() && srcFileExtRe.MatchString(e.Name()) {
			out = append(out, filepath.Join(root, e.Name()))
		}
	}
	return out
}

type specTree struct {
	pages     []string          // 仓库相对路径的 .specrune/spec/*.md
	bodies    map[string]string // 页 → 正文
	testFuncs map[string]bool
	testFiles map[string]bool
	cited     map[string]bool // 被 req: 引用的页面（去 .md、去层前缀两种写法都记）
}

func loadSpecTree(t *testing.T, root string) specTree {
	t.Helper()
	st := specTree{bodies: map[string]string{}, testFuncs: map[string]bool{}, testFiles: map[string]bool{}, cited: map[string]bool{}}

	specDir := filepath.Join(root, ".specrune", "spec")
	err := filepath.WalkDir(specDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		rel, _ := filepath.Rel(specDir, p)
		rel = path.Clean(filepath.ToSlash(rel))
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		st.pages = append(st.pages, rel)
		st.bodies[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(st.pages)

	for _, f := range specSourceFiles(t, root) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		st.testFiles[filepath.Base(f)] = true
		if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, ".test.mjs") {
			for _, m := range funcDeclTokRe.FindAllStringSubmatch(src, -1) {
				st.testFuncs[m[1]] = true
			}
		}
		for _, m := range reqTokRe.FindAllStringSubmatch(src, -1) {
			st.cited[m[1]] = true
			st.cited[path.Base(m[1])] = true
		}
	}
	return st
}

// lineBefore 返回 token 所在行的开头到 token 之前的部分，用来区分「定义」与「提到」。
func lineBefore(src, tok string) string {
	i := strings.Index(src, tok)
	if i < 0 {
		return ""
	}
	start := strings.LastIndexByte(src[:i], '\n') + 1
	return src[start:i]
}

// deadTestRefs 返回页里点名但仓库中已不存在的测试名 / 测试文件（跳过退役记录行）。
func deadTestRefs(page, body string, st specTree) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if retirementRe.MatchString(line) {
			continue
		}
		for _, m := range testNameTokRe.FindAllStringSubmatch(line, -1) {
			if !st.testFuncs[m[1]] && !hasTestPrefix(m[1], st) {
				out = append(out, m[1])
			}
		}
		for _, m := range testFileTokRe.FindAllStringSubmatch(line, -1) {
			name := m[1]
			if name == "" {
				name = m[2]
			}
			if !st.testFiles[path.Base(name)] {
				out = append(out, name)
			}
		}
	}
	return out
}

// hasTestPrefix 放行「闸门测试名前缀」这类引用：TestSpecCheckGate 是若干真实测试的公共前缀，
// 规范确实按前缀约定 `go test -run`。
func hasTestPrefix(name string, st specTree) bool {
	for f := range st.testFuncs {
		if f != name && strings.HasPrefix(f, name) {
			return true
		}
	}
	return false
}

func TestSpecDocsNameLiveTests(t *testing.T) {
	root := repoRootT(t)
	st := loadSpecTree(t, root)
	for _, page := range st.pages {
		for _, tok := range deadTestRefs(page, st.bodies[page], st) {
			t.Errorf(".specrune/spec/%s 点名了不存在的测试 %s——改名后没同步，或该改写成退役记录", page, tok)
		}
	}
}

func TestSpecPagesHaveMachineEnforcement(t *testing.T) {
	root := repoRootT(t)
	st := loadSpecTree(t, root)
	for _, page := range st.pages {
		if path.Base(page) == "index.md" {
			continue
		}
		key := strings.TrimSuffix(page, ".md")
		if st.cited[key] {
			if reason, ok := specPagesWithoutEnforcement[page]; ok {
				t.Errorf(".specrune/spec/%s 已被代码 req: 引用，从 specPagesWithoutEnforcement 删掉（原记：%s）", page, reason)
			}
			continue
		}
		if namesLiveTest(st.bodies[page], st) {
			continue
		}
		if _, ok := specPagesWithoutEnforcement[page]; !ok {
			t.Errorf(".specrune/spec/%s 没有任何机器强制点：让一处代码或测试 req: 引用它，或在 specPagesWithoutEnforcement 里写明为什么只能靠人", page)
		}
	}
}

func namesLiveTest(body string, st specTree) bool {
	for _, line := range strings.Split(body, "\n") {
		if retirementRe.MatchString(line) {
			continue
		}
		for _, m := range testNameTokRe.FindAllStringSubmatch(line, -1) {
			if st.testFuncs[m[1]] || hasTestPrefix(m[1], st) {
				return true
			}
		}
		for _, m := range testFileTokRe.FindAllStringSubmatch(line, -1) {
			name := m[1]
			if name == "" {
				name = m[2]
			}
			if st.testFiles[path.Base(name)] {
				return true
			}
		}
	}
	return false
}

// 日志契约（req:guides/logging-guidelines#two-output-streams）：Go 侧只有 App.Stdout / App.Stderr
// 两个输出流，不存在日志层。规范页这么写，就由这条测试兑现——加 log 包会让它红。
func TestCoreHasNoLogPackage(t *testing.T) {
	root := repoRootT(t)
	logImportRe := regexp.MustCompile(`^\s*(?:\w+\s+)?"log(?:/[^"]*)?"\s*$`)
	err := filepath.WalkDir(filepath.Join(root, "core"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(b), "\n") {
			if logImportRe.MatchString(line) {
				rel, _ := filepath.Rel(root, p)
				t.Errorf("%s 引入了 log 包：Go 侧只有 App.Stdout / App.Stderr（req:guides/logging-guidelines#two-output-streams）", filepath.ToSlash(rel))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
