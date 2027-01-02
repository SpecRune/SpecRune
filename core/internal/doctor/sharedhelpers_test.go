package doctor

// 本文件是 doctor 侧测试自备的小夹具（不建 testutil 包，各包按需自持）：
// 从 specrune / install 侧测试复制过来的同源助手，行为与来源一致。

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/install/assets"
	"specrune/internal/project"
)

type agentDoc struct {
	Rel     string
	Content string
}

func normWS(s string) string { return strings.Join(strings.Fields(s), " ") }

func assetContent(t *testing.T, skill, rel string) string {
	t.Helper()
	for _, s := range assets.Skills() {
		if s.Name == skill && s.Rel == rel {
			return s.Content
		}
	}
	t.Fatalf("测试前提失败：资产里没有 %s/%s", skill, rel)
	return ""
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

// hasNorm 断言 body 含 needle，**忽略折行**。
//
// 为什么所有内容断言都要走它：块正文是硬折行的散文，needle 只要跨过一次折行
// 就会被换行符劈成两半，于是「把同一句话重新折行」这种零信息改动会让断言误报。
// 本文件已经踩过一次这个坑（抄 delegated 块时把换行抄在 `Do` / `not invent`
// 之间，测试报「delegated 被改」，实际一字未改）。折行不是契约，逐字比对才是。
func hasNorm(body, needle string) bool { return strings.Contains(normWS(body), normWS(needle)) }

// projectGateRule 是除 specrune-setup 外全部执行型技能的统一起始门禁。
// 改动措辞必须同批改 9 个技能。
const projectGateRule = "> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill."

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读文件失败 %s: %v", path, err)
	}
	return string(raw)
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return string(raw)
}

func repoRootT(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	if info, err := os.Stat(filepath.Join(root, "core", "go.mod")); err != nil || info.IsDir() {
		t.Fatalf("仓库根锚点缺失: core/go.mod 不存在（%v）", err)
	}
	return root
}

func skillsTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	return home
}

func skillsTestProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if _, err := project.InitProject(root, project.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败 %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败 %s: %v", path, err)
	}
}

func writeManifest(t *testing.T, root, taskDir, agent string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(disk.TasksDir(root), taskDir, agent+".jsonl"),
		[]byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
