package specrune

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeImpactTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyzeSpecImpactMatchesPathsDirsAndStripsLineAnchors(t *testing.T) {
	root := t.TempDir()
	writeImpactTestFile(t, root, ".specrune/spec/core/decision.md", "# 决策\n\n## 日志契约 {#log-contract}\n规则见 `core/log/logger.go` 和目录 `core/log/`。\n\n```text\n`core/fenced.go`\n```\n\n## 无路径\n普通文本。\n")
	writeImpactTestFile(t, root, ".specrune/spec/guides/other.md", "# 其他\n\n## 行号 {#line-anchor}\n见 `core/other.go:12`。\n")

	report, err := AnalyzeSpecImpact(root, []string{
		"core/log/logger.go",
		"core/log/sub/file.go",
		"core/other.go",
		"core/fenced.go",
		"core/none.go",
		".specrune/spec/core/decision.md",
	})
	if err != nil {
		t.Fatalf("AnalyzeSpecImpact: %v", err)
	}
	if !slices.Equal(report.Unreferenced, []string{"core/fenced.go", "core/none.go"}) {
		t.Fatalf("unreferenced = %v, want [core/fenced.go core/none.go]", report.Unreferenced)
	}
	if slices.Contains(report.ChangedFiles, ".specrune/spec/core/decision.md") {
		t.Fatalf("changed spec itself should not be an impact candidate: %v", report.ChangedFiles)
	}
	found := map[string]SpecImpact{}
	for _, im := range report.Impacts {
		found[im.ChangedFile+"|"+im.Ref] = im
	}
	for _, key := range []string{
		"core/log/logger.go|core/log/logger.go",
		"core/log/sub/file.go|core/log/",
		"core/other.go|core/other.go:12",
	} {
		im, ok := found[key]
		if !ok {
			t.Fatalf("missing impact %q in %+v", key, report.Impacts)
		}
		if im.Anchor == "" || im.Heading == "" || im.Line == 0 || im.SpecPath == "" {
			t.Errorf("impact missing block metadata: %+v", im)
		}
	}
	if found["core/log/logger.go|core/log/logger.go"].Anchor != "log-contract" {
		t.Errorf("logger impact should point to #log-contract: %+v", found["core/log/logger.go|core/log/logger.go"])
	}
}
