package specrune

import (
	"testing"

	"specrune/internal/config"
)

func TestAnalyzeSpecVerificationCountsAssertPointersAndMissingBlocks(t *testing.T) {
	root := t.TempDir()
	writeImpactTestFile(t, root, ".specrune/spec/core/contract.md", "# 契约\n\n## 有断言 {#asserted}\n规则。\n\n```assert\nhas-count core/a.go package 1\n```\n\n## 有指针 {#pointed}\n规则。\n验证：go test ./core/...\n\n## 缺失 {#missing}\n普通规则。\n")
	report, err := AnalyzeSpecVerification(root)
	if err != nil {
		t.Fatalf("AnalyzeSpecVerification: %v", err)
	}
	if report.Total != 3 || report.Guarded != 2 || len(report.Missing) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Missing[0].Anchor != "missing" || report.Missing[0].SpecPath != ".specrune/spec/core/contract.md" {
		t.Fatalf("unexpected missing block: %+v", report.Missing[0])
	}
}

func TestSpecCheckStrictConfig(t *testing.T) {
	root := t.TempDir()
	writeImpactTestFile(t, root, ".specrune/config.yaml", "spec_check:\n  strict: true\n")
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.SpecCheckStrict() {
		t.Fatal("spec_check.strict: true should enable strict checks")
	}
}
