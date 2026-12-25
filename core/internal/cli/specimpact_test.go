package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecsImpactReportsJSONAndNeverFailsOnFindings(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/core/foo.md", "# Foo\n\n## 契约 {#foo-contract}\n见 `core/foo.go`。\n")

	if err := app.cmdSpecs([]string{"--impact", "--files", "core/foo.go,core/none.go", "--json"}); err != nil {
		t.Fatalf("impact should be advisory and exit nil: %v", err)
	}
	var got struct {
		ChangedFiles []string `json:"changedFiles"`
		Impacts      []struct {
			ChangedFile string `json:"changedFile"`
			SpecPath    string `json:"specPath"`
			Anchor      string `json:"anchor"`
			Ref         string `json:"ref"`
		} `json:"impacts"`
		Unreferenced []string `json:"unreferencedFiles"`
	}
	if err := json.Unmarshal([]byte(app.Stdout.(*strings.Builder).String()), &got); err != nil {
		t.Fatalf("impact json: %v", err)
	}
	if len(got.Impacts) != 1 || got.Impacts[0].ChangedFile != "core/foo.go" ||
		got.Impacts[0].SpecPath != ".specrune/spec/core/foo.md" || got.Impacts[0].Anchor != "foo-contract" {
		t.Fatalf("unexpected impacts: %+v", got.Impacts)
	}
	if len(got.Unreferenced) != 1 || got.Unreferenced[0] != "core/none.go" {
		t.Fatalf("unexpected unreferenced: %v", got.Unreferenced)
	}
}

func TestSpecsImpactTextNamesBlocksAndUnmappedFiles(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/core/foo.md", "# Foo\n\n## 契约 {#foo-contract}\n见 `core/foo.go`。\n")
	if err := app.cmdSpecs([]string{"--impact", "--files", "core/foo.go,core/none.go"}); err != nil {
		t.Fatalf("impact text: %v", err)
	}
	out := app.Stdout.(*strings.Builder).String()
	for _, want := range []string{"spec 影响：2 个变更文件", "core/foo.go -> .specrune/spec/core/foo.md:L4 #foo-contract", "未被任何活规格引用", "core/none.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}
