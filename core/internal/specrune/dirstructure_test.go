package specrune

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// 本测试接管 .specrune/spec/core/directory-structure.md 里的导入方向散文：
// 依赖只允许自上而下，下层不得反向依赖上层，core 也不得 import plugins。

// internalAllowedImports 是 core/internal 下包的允许边（自 → 它可依赖的包）。
// ui 不反向依赖 cli：终端判定只有一份（ui.IsTerminal），cli 经 ui 调它，方向 cli→ui 在表里。
var internalAllowedImports = map[string][]string{
	"cli":       {"decisions", "fslock", "goalguard", "ipc", "jscompat", "mem", "specrune", "tracker", "ui"},
	"decisions": {"specrune"},
	"fslock":    nil,
	"goalguard": {"fslock", "specrune"},
	"ipc":       {"specrune"},
	"mem":       {"jscompat", "specrune"},
	"specrune":  {"fslock", "jscompat", "tracker"},
	"tracker":   nil,
	"ui":        nil,
	"jscompat":  nil,
}

func TestInternalImportDirection(t *testing.T) {
	root := filepath.Join("..")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read internal dir: %v", err)
	}
	var pkgs []string
	for _, e := range entries {
		if e.IsDir() {
			pkgs = append(pkgs, e.Name())
		}
	}
	sort.Strings(pkgs)

	allowed := map[string]bool{}
	for pkg, deps := range internalAllowedImports {
		for _, dep := range deps {
			allowed[pkg+"->"+dep] = true
		}
	}

	for _, pkg := range pkgs {
		if _, ok := internalAllowedImports[pkg]; !ok {
			t.Errorf("core/internal/%s 不在允许表内：新增包时先在这里登记依赖方向", pkg)
			continue
		}
		for _, imp := range packageImports(t, filepath.Join(root, pkg)) {
			rest, ok := strings.CutPrefix(imp, "specrune/internal/")
			if !ok {
				if strings.HasPrefix(imp, "specrune/plugins") {
					t.Errorf("core/internal/%s 不得 import plugins：%s", pkg, imp)
				}
				continue
			}
			dep, _, _ := strings.Cut(rest, "/")
			if dep == pkg || allowed[pkg+"->"+dep] {
				continue
			}
			t.Errorf("core/internal/%s import 了 core/internal/%s：方向不允许（%s）", pkg, dep, imp)
		}
	}
}

// TestOnlyOneGoModule 接管「module 只在 core/」的散文：唯一 go.mod、module 名、
// 顶层目录不得放 Go 文件。
func TestOnlyOneGoModule(t *testing.T) {
	repoRoot := filepath.Join("..", "..", "..")
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err == nil {
		t.Fatal("仓库根不应有 go.mod")
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, "core", "go.mod"))
	if err != nil {
		t.Fatalf("core/go.mod 必须存在: %v", err)
	}
	if !strings.HasPrefix(string(raw), "module specrune\n") {
		t.Fatalf("core/go.mod 的 module 名必须是 specrune")
	}
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".go") {
			t.Errorf("仓库根不得放 Go 文件（%s）：顶层目录不属于本 module", e.Name())
		}
	}
}

// go test ./... skips nested modules. Inspect the distribution sources too,
// so adding a new plugin runtime cannot silently bypass the core checks.
func TestOnlyOneGoEntrypoint(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	cli := filepath.Join(root, "core", "cmd", "specrune")
	found := false
	for _, tree := range []string{"core", "plugins", "npm"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				switch entry.Name() {
				case "node_modules", "vendor", "testdata":
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Name() == "go.mod" && path != filepath.Join(root, "core", "go.mod") {
				t.Errorf("发现独立 Go 模块 %s", path)
			}
			if filepath.Ext(path) != ".go" {
				return nil
			}
			if tree != "core" {
				t.Errorf("Go 代码必须进入 core 模块: %s", path)
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly)
			if err != nil {
				return err
			}
			if file.Name.Name == "main" {
				if filepath.Dir(path) != cli {
					t.Errorf("发现独立 Go 入口 %s", path)
				} else {
					found = true
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !found {
		t.Fatal("缺少 core/cmd/specrune 入口")
	}
}

func packageImports(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("glob %s: %v", dir, err)
	}
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		for _, spec := range af.Imports {
			p := strings.Trim(spec.Path.Value, `"`)
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}
