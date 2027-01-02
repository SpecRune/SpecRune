package archtest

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
//
// 待拆出的上下文包在这里一次性预登记目标方向；测试只遍历磁盘上已存在的目录，
// 所以未创建的包不报错，创建后立即受表约束。
var internalAllowedImports = map[string][]string{
	"archtest":  nil,
	"cli":       {"config", "decisions", "disk", "doctor", "fslock", "install", "ipc", "jscompat", "mem", "project", "session", "spec", "specrune", "task", "tracker", "ui", "workflow"},
	"config":    {"disk", "tracker"},
	"decisions": {"disk", "specrune"},
	"disk":      {"fslock", "jscompat"},
	"doctor":    {"config", "disk", "install", "session", "task", "workflow"},
	"fslock":    nil,
	"install":   {"config", "disk", "workflow"},
	"ipc":       {"session", "workflow"},
	"jscompat":  nil,
	"mem":       {"jscompat", "session"},
	"project":   {"config", "disk", "fslock", "install", "session", "spec", "task", "workflow"},
	"session":   {"config", "disk", "fslock", "jscompat", "spec", "task", "workflow"},
	"spec":      {"config", "disk"},
	"specrune":  {"config", "disk", "session", "task", "workflow"},
	"task":      {"config", "disk"},
	"tracker":   nil,
	"ui":        nil,
	"workflow":  {"config", "disk", "fslock", "task"},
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
