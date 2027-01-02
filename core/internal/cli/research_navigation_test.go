package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/specrune"
)

func TestSnapshotShowDistinguishesNavigationFromLegacyBody(t *testing.T) {
	root, app := initProject(t)
	// Absence of entry kind is a legacy body; the second row is an explicit pointer.
	raw := `{"meta":{"id":"navigation-show","agent":"research"},"block":"navigation","entries":[{"file":"legacy.md","source":"manifest","bytes":4},{"file":"pointer.md","source":"scope","bytes":20,"kind":"navigation"}]}`
	dir := filepath.Join(root, disk.DirWorkflow, disk.DirState, disk.DirSnapshots)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "navigation-show.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdSnapshot([]string{"show", "navigation-show"}); err != nil {
		t.Fatal(err)
	}
	var legacy, pointer string
	for line := range strings.SplitSeq(out.String(), "\n") {
		if strings.Contains(line, "legacy.md") {
			legacy = line
		}
		if strings.Contains(line, "pointer.md") {
			pointer = line
		}
	}
	if legacy == "" || strings.Contains(legacy, "导航") || !strings.Contains(pointer, "[导航，正文按需读取]") {
		t.Fatalf("body and pointer must have different visible meanings: %s", out.String())
	}
}

func TestCodexResearchNavigationDeliveryMetadata(t *testing.T) {
	result := &specrune.CompileResult{Agent: "research", Block: "navigation-block", Entries: []specrune.SnapshotEntry{{File: "topic.md", Kind: specrune.EntryKindNavigation}}}
	text := renderCodexCompiledContext(result)
	for _, want := range []string{"Navigation entries: 1", "not specification bodies already read", "Select relevant originals on demand", "navigation-block"} {
		if !strings.Contains(text, want) {
			t.Fatalf("research hook lost progressive disclosure metadata %q: %s", want, text)
		}
	}
	if strings.Contains(text, "Truncated: topic.md") || strings.Contains(text, "Dropped: topic.md") {
		t.Fatalf("normal navigation must not look truncated or dropped: %s", text)
	}
}
