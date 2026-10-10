package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// compile_research_interleave_test.go 锁住 req:sessions-memory#journal-to-session-conversion：research 装配
// 跨包轮转，预算截断时每包入口 index.md 必进 Entries。曾经的包级先到
// 先得让字典序靠前的包吃光预算、其余包整包降级索引行——装配供给与
// 调研对象错位（dropped 仍如实记录）。

func TestCompileResearchInterleavesPackages(t *testing.T) {
	root, taskDir := compileFixture(t, "research-interleave")

	// 预算压力要落在「块级 HasRoom」上：HasRoom 判的是「这个块装不装得
	// 下剩余预算」，不是「预算尽即全拒」——小文件总能挤进残额。所以
	// 每个文件都造成中量级（超过残额），让旧实现的包级先到先得真正
	// 挤掉后续包：backend 的 index + 两个大文件就能吃掉大半预算。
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
	// 轮转保底：四个包的入口 index.md 都必须真正进注入块。
	for _, pkg := range pkgs {
		rel := ".specrune/spec/" + pkg + "/index.md"
		if !inlined[rel] {
			t.Fatalf("包 %s 的入口 index.md 应进 Entries（req:engineering#import-unified-migration 轮转保底）\nEntries: %v\nDropped: %v",
				pkg, entryFiles(res), dropFiles(res))
		}
	}
	// 预算耗尽的牺牲品可以是任何正文文件，但入口 index.md 一个都不许裁
	// ——它们是调查员的仓库地图。旧实现下同样的预算让 desktop/
	// frontend/guides 整包降级（连 index 都不剩）。
	dropped := dropFiles(res)
	if len(dropped) == 0 {
		t.Fatal("预算压力下应有条目被裁（fixture 应让正文文件超预算）")
	}
	for _, d := range dropped {
		if strings.HasSuffix(d, "/index.md") {
			t.Fatalf("入口 index.md 不得被裁，实际裁了 %q", d)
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
