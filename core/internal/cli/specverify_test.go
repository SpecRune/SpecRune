package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecsVerifyIsAdvisoryByDefaultAndStrictReturnsOne(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/core/contract.md", "# 契约\n\n## 有断言 {#asserted}\n规则。\n\n```assert\nhas-count core/contract.md 规则 1\n```\n\n## 缺失 {#missing}\n普通规则。\n")

	if err := app.cmdSpecs([]string{"--verify", "--json"}); err != nil {
		t.Fatalf("default verify should be advisory: %v", err)
	}
	var report struct {
		Total   int `json:"total"`
		Guarded int `json:"guarded"`
		Missing []struct {
			Anchor string `json:"anchor"`
		} `json:"missing"`
	}
	if err := json.Unmarshal([]byte(app.Stdout.(*strings.Builder).String()), &report); err != nil {
		t.Fatal(err)
	}
	if report.Total != 2 || report.Guarded != 1 || len(report.Missing) != 1 || report.Missing[0].Anchor != "missing" {
		t.Fatalf("unexpected report: %+v", report)
	}
	root2, app2 := initProject(t)
	if err := os.RemoveAll(filepath.Join(root2, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root2, ".specrune/spec/core/contract.md", "# 契约\n\n## 缺失 {#missing}\n普通规则。\n")
	err := app2.cmdSpecs([]string{"--verify", "--strict"})
	se, ok := errors.AsType[*silentExit](err)
	if !ok || se.code != 1 {
		t.Fatalf("strict verify want silentExit{1}, got %T %v", err, err)
	}
}
