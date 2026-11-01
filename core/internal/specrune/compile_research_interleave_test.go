package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Research navigation keeps cross-package round-robin ordering while large file
// bodies no longer consume the initial delivery budget.

func TestCompileResearchInterleavesPackages(t *testing.T) {
	root, taskDir := compileFixture(t, "research-interleave")

	// Bodies exceed the shared cap; their small navigation rows should still fit.
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "context_injection:\n  max_file_bytes: 4096\n  max_total_bytes: 6144\n"
	if err := os.WriteFile(filepath.Join(root, DirWorkflow, "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	mid := func(title string) string { return strings.Repeat(title+" 内容行\n", 50) }
	pkgs := []string{"backend", "desktop", "frontend", "guides"}
	for _, pkg := range pkgs {
		writeSpecFile(t, root, ".specrune/spec/"+pkg+"/index.md", mid("# "+pkg+" index"))
	}
	for i := 1; i <= 3; i++ {
		writeSpecFile(t, root, fmt.Sprintf(".specrune/spec/backend/b%02d.md", i), mid(fmt.Sprintf("# backend b%02d", i)))
	}
	for _, pkg := range pkgs[1:] {
		writeSpecFile(t, root, ".specrune/spec/"+pkg+"/topic.md", mid("# "+pkg+" topic"))
	}

	res := compileFor(t, root, taskDir, "research")

	inlined := map[string]bool{}
	for _, e := range res.Entries {
		inlined[e.File] = true
	}
	// Each package entry must be present as navigation in this bounded fixture.
	for _, pkg := range pkgs {
		rel := ".specrune/spec/" + pkg + "/index.md"
		if !inlined[rel] {
			t.Fatalf("包 %s 的入口 index.md 应进 Entries（req:engineering#import-unified-migration 轮转保底）\nEntries: %v\nDropped: %v",
				pkg, entryFiles(res), dropFiles(res))
		}
	}
	// 正文体积不再消耗导航预算；全部路径应交付，正文不预加载也不算淘汰。
	if len(res.Dropped) != 0 || len(res.Warnings) != 0 || len(res.Entries) != 10 {
		t.Fatalf("紧预算应容纳精简导航: entries=%d dropped=%v warnings=%v", len(res.Entries), res.Dropped, res.Warnings)
	}
	for _, e := range res.Entries {
		if e.Kind != EntryKindNavigation {
			t.Fatalf("expected navigation, got %+v", e)
		}
	}
}

func entryFiles(res *CompileResult) []string {
	out := make([]string, 0, len(res.Entries))
	for _, e := range res.Entries {
		out = append(out, e.File)
	}
	return out
}

func dropFiles(res *CompileResult) []string {
	out := make([]string, 0, len(res.Dropped))
	for _, d := range res.Dropped {
		out = append(out, d.File)
	}
	return out
}
