package specrune

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// 写入辅助：建目录 + 落文件，路径相对 root。
func writeFileT(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetectGoWorkUses(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, "go.work", `go 1.27

use (
	./services/api
	./web
)
use ./tools/cli
`)
	// 探测只认仓库内真实布局：目录不存在的 use 项会被丢弃。
	writeFileT(t, root, "services/api/go.mod", "module api\n")
	writeFileT(t, root, "web/index.html", "x")
	writeFileT(t, root, "tools/cli/main.go", "package main\n")
	got := DetectMonorepoPackages(root)
	if len(got) != 3 {
		t.Fatalf("探测到 %d 个包，期望 3: %v", len(got), got)
	}
	if got["api"] != "services/api" || got["web"] != "web" || got["cli"] != "tools/cli" {
		t.Errorf("探测结果不符: %v", got)
	}
}

func TestDetectGitmodulesPaths(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".gitmodules", `[submodule "libs/answer"]
	path = libs/answer
	url = https://example.com/answer.git
[submodule "other"]
	path = vendor/other
	url = https://example.com/other.git
`)
	got := DetectMonorepoPackages(root)
	// 目录不存在 → 探测不认（探测只对仓库内真实布局有意义）。
	if got != nil {
		t.Errorf("目录不存在的包不该被采纳: %v", got)
	}
	writeFileT(t, root, "libs/answer/go.mod", "module answer\n")
	got = DetectMonorepoPackages(root)
	if got["answer"] != "libs/answer" {
		t.Errorf("探测结果不符: %v", got)
	}
}

func TestDetectPnpmWorkspaceGlob(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, "pnpm-workspace.yaml", `packages:
  - "packages/*"
  - "apps/site"
`)
	writeFileT(t, root, "packages/cli/package.json", `{"name":"cli"}`)
	writeFileT(t, root, "apps/site/index.html", "hi")
	got := DetectMonorepoPackages(root)
	if len(got) != 2 {
		t.Fatalf("探测到 %d 个包，期望 2: %v", len(got), got)
	}
	if got["cli"] != "packages/cli" || got["site"] != "apps/site" {
		t.Errorf("glob 展开结果不符: %v", got)
	}
}

func TestDetectNpmWorkspaces(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, "package.json", `{
  "name": "root",
  "workspaces": ["packages/*"]
}`)
	writeFileT(t, root, "packages/a/package.json", `{"name":"a"}`)
	got := DetectMonorepoPackages(root)
	if got["a"] != "packages/a" {
		t.Errorf("探测结果不符: %v", got)
	}
}

func TestDetectNameCollisionFallsBackToFullPath(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, "go.work", "use ./services/api\nuse ./ui/api\n")
	writeFileT(t, root, "services/api/go.mod", "module api\n")
	writeFileT(t, root, "ui/api/go.mod", "module uiapi\n")
	got := DetectMonorepoPackages(root)
	if len(got) != 2 {
		t.Fatalf("探测到 %d 个包，期望 2: %v", len(got), got)
	}
	// 基名撞车：按路径排序先到的 services/api 保住 "api"，ui/api 退化为
	// 整条路径换 '-'，保证 config.yaml 键唯一。
	if got["api"] != "services/api" || got["ui-api"] != "ui/api" {
		t.Errorf("撞名回退不符: %v", got)
	}
}

func TestDetectStableOrdering(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, "go.work", "use ./zeta\nuse ./alpha\nuse ./mid\n")
	for _, d := range []string{"zeta", "alpha", "mid"} {
		writeFileT(t, root, d+"/go.mod", "module "+d+"\n")
	}
	got := DetectMonorepoPackages(root)
	var paths []string
	for _, p := range got {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if len(paths) != 3 || paths[0] != "alpha" || paths[2] != "zeta" {
		t.Errorf("探测结果排序异常: %v", got)
	}
}

func TestDetectNothingReturnsNil(t *testing.T) {
	root := t.TempDir()
	if got := DetectMonorepoPackages(root); got != nil {
		t.Errorf("空仓库应返回 nil，得到 %v", got)
	}
}
