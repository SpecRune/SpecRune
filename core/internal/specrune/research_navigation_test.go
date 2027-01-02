package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

func TestResearchNavigationCoversRootAndNestedWithoutBodies(t *testing.T) {
	root, task := compileFixture(t, "navigation")
	paths := []string{"index.md", "behavior.md", "backend/index.md", "backend/deep/topic.md", "without-index/topic.md"}
	for _, p := range paths {
		writeSpecFile(t, root, ".specrune/spec/"+p, "# Topic "+p+"\n"+strings.Repeat("PRIVATE_BODY_SENTINEL\n", 2000))
	}
	res := compileFor(t, root, task, "research")
	if len(res.Entries) != len(paths) || len(res.Dropped) != 0 || len(res.Warnings) != 0 {
		t.Fatalf("all navigation should be delivered without body drops: entries=%v dropped=%v warnings=%v", entryFiles(res), res.Dropped, res.Warnings)
	}
	if res.Entries[0].File != ".specrune/spec/index.md" || strings.Contains(res.Block, "PRIVATE_BODY_SENTINEL") {
		t.Fatalf("root index must lead and ordinary bodies must stay out: %s", res.Block)
	}
	for _, e := range res.Entries {
		raw, _ := json.Marshal(e)
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if fields["kind"] != "navigation" || e.Bytes >= 1000 || e.Truncated {
			t.Fatalf("navigation metadata must describe the delivered row, not the body: %s", raw)
		}
	}
	first := res
	writeSpecFile(t, root, ".specrune/spec/behavior.md", "# Topic behavior.md\nchanged body\n")
	second := compileFor(t, root, task, "research")
	if second.Hash != first.Hash || !second.Stable {
		t.Fatal("body-only changes must not change the navigation block")
	}
}

func TestResearchNavigationBudgetSummaryAndTinyFailure(t *testing.T) {
	root, task := compileFixture(t, "navigation-budget")
	for i := range 100 {
		writeSpecFile(t, root, fmt.Sprintf(".specrune/spec/backend/topic-%03d.md", i), "# Topic\nbody\n")
	}
	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: task, Agent: "research", Budget: 1024})
	if err != nil {
		t.Fatal(err)
	}
	if res.Bytes > 1024 || len(res.Dropped) == 0 || len(res.Warnings) != 1 || !strings.Contains(res.Block, "omitted=") {
		t.Fatalf("navigation omission must be bounded and visible once: bytes=%d dropped=%d warnings=%v block=%s", res.Bytes, len(res.Dropped), res.Warnings, res.Block)
	}
	if _, err := CompileContext(CompileParams{RepoRoot: root, Agent: "research", Budget: 1}); err == nil {
		t.Fatal("budget too small for the required navigation protocol must fail")
	}
}

func TestResearchNavigationEmptyAndContainedReads(t *testing.T) {
	root, task := compileFixture(t, "navigation-empty")
	empty := compileFor(t, root, task, "research")
	if empty.Block == "" || !strings.Contains(empty.Block, "No specification files") {
		t.Fatalf("empty tree needs an explicit notice: %s", empty.Block)
	}
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(secret, []byte("# OUTSIDE_SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeSpecFile(t, root, ".specrune/spec/safe.md", "# Safe\n")
	if err := os.Symlink(secret, filepath.Join(root, ".specrune/spec/escape.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	res := compileFor(t, root, task, "research")
	if strings.Contains(res.Block, "OUTSIDE_SECRET") || len(res.Warnings) != 1 || len(res.Dropped) != 1 || !strings.Contains(res.Block, "unavailable=1") {
		t.Fatalf("outside title must not be read and failure must be visible: %+v %s", res, res.Block)
	}
}

func TestResearchNavigationDanglingRootIsUnavailable(t *testing.T) {
	root, task := compileFixture(t, "navigation-dangling-root")
	writeSpecFile(t, root, ".specrune/workflow.md", "# WORKFLOW_BODY_SENTINEL\n")
	missing := compileFor(t, root, task, "research")
	if len(missing.Warnings) != 0 || len(missing.Dropped) != 0 || !strings.Contains(missing.Block, "No specification files") {
		t.Fatalf("a genuinely absent spec root should be an ordinary empty map: warnings=%v dropped=%v block=%s", missing.Warnings, missing.Dropped, missing.Block)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing-directory"), disk.SpecDir(root, "")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	res := compileFor(t, root, task, "research")
	if len(res.Entries) != 0 || len(res.Dropped) != 1 || len(res.Warnings) != 1 || !strings.Contains(res.Block, "unavailable=1") {
		t.Fatalf("an existing dangling root must be an unavailable navigation entry: entries=%v dropped=%v warnings=%v block=%s", res.Entries, res.Dropped, res.Warnings, res.Block)
	}
	if res.Dropped[0].File != ".specrune/spec" || res.Dropped[0].Kind != EntryKindNavigation || strings.Contains(res.Block, "No specification files") || strings.Contains(res.Block, "WORKFLOW_BODY_SENTINEL") {
		t.Fatalf("broken navigation must not masquerade as empty or leak bodies: dropped=%v block=%s", res.Dropped, res.Block)
	}
}

func TestResearchNavigationExternalWorkflowRoot(t *testing.T) {
	root, task := compileFixture(t, "navigation-external")
	writeSpecFile(t, root, ".specrune/spec/deep/topic.md", "# External workflow title\nbody\n")
	storage := filepath.Join(t.TempDir(), "workflow")
	if err := os.Rename(disk.WorkflowDir(root), storage); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(storage, disk.WorkflowDir(root)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	res := compileFor(t, root, task, "research")
	if len(res.Entries) != 1 || len(res.Warnings) != 0 || !strings.Contains(res.Block, "External workflow title") {
		t.Fatalf("external .specrune is a legal containment base: entries=%v warnings=%v block=%s", res.Entries, res.Warnings, res.Block)
	}
}

func TestResearchNavigationDirectoryEscapeAndCycle(t *testing.T) {
	root, task := compileFixture(t, "navigation-links")
	writeSpecFile(t, root, ".specrune/spec/safe.md", "# Safe\n")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("# OUTSIDE_DIRECTORY_SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(disk.SpecDir(root, ""), "escape")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(disk.SpecDir(root, ""), filepath.Join(disk.SpecDir(root, ""), "cycle")); err != nil {
		t.Fatal(err)
	}
	res := compileFor(t, root, task, "research")
	if len(res.Entries) != 1 || len(res.Dropped) != 2 || len(res.Warnings) != 1 || !strings.Contains(res.Block, "unavailable=2") || strings.Contains(res.Block, "OUTSIDE_DIRECTORY_SECRET") {
		t.Fatalf("escaping directories and recursion must be visible without reading outside: %+v %s", res.Dropped, res.Block)
	}
}

func TestResearchNavigationMissingTitleAndUnreadableEntry(t *testing.T) {
	root, task := compileFixture(t, "navigation-unreadable")
	writeSpecFile(t, root, ".specrune/spec/no-title.md", "ordinary body without title\n")
	writeSpecFile(t, root, ".specrune/spec/unreadable.md", "# Hidden\n")
	path := filepath.Join(disk.SpecDir(root, ""), "unreadable.md")
	if err := os.Chmod(path, 0); err != nil {
		t.Skipf("cannot restrict file: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("file permissions do not prevent reads on this host")
	}
	res := compileFor(t, root, task, "research")
	if len(res.Entries) != 1 || len(res.Dropped) != 1 || !strings.Contains(res.Block, "no-title.md") || !strings.Contains(res.Block, "unavailable=1") || strings.Contains(res.Block, "Hidden") {
		t.Fatalf("fallback title and unreadable navigation must remain distinguishable: %+v %s", res.Dropped, res.Block)
	}
}

func TestResearchNavigationSnapshotAndDispatchKinds(t *testing.T) {
	root, task := compileFixture(t, "navigation-kinds")
	writeSpecFile(t, root, ".specrune/spec/root.md", "# Root\nbody\n")
	res := compileFor(t, root, task, "research")
	stored, err := LoadSnapshot(root, res.Snapshot.Meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Entries) != 1 || stored.Entries[0].Kind != EntryKindNavigation {
		t.Fatalf("snapshot lost navigation kind: %+v", stored.Entries)
	}
	dispatch, err := Dispatch(root, task, "navigation-kinds", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dispatch.Path)
	if err != nil {
		t.Fatal(err)
	}
	var rec DispatchRecord
	if err = json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Context.Entries) != 1 || rec.Context.Entries[0].Kind != EntryKindNavigation {
		t.Fatalf("dispatch lost navigation kind: %s", raw)
	}
	// Read a real legacy file without kind, rather than only unmarshalling a new struct.
	legacy := `{"meta":{"id":"legacy"},"block":"body","entries":[{"file":"old.md","reason":"old","source":"manifest","bytes":4}]}`
	if err = os.WriteFile(snapshotPath(root, "legacy"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := LoadSnapshot(root, "legacy")
	if err != nil {
		t.Fatal(err)
	}
	if len(old.Entries) != 1 || old.Entries[0].Kind != "" || old.Entries[0].File != "old.md" {
		t.Fatalf("legacy body entry changed meaning: %+v", old.Entries)
	}
	// True navigation omissions keep the same discriminator in the ledger.
	for i := range 50 {
		writeSpecFile(t, root, fmt.Sprintf(".specrune/spec/topic-%03d.md", i), "# Topic\n")
	}
	writeSpecFile(t, root, ".specrune/config.yaml", "context_injection:\n  max_total_bytes: 1024\n")
	dispatch, err = Dispatch(root, task, "navigation-budget", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(dispatch.Context.Dropped) == 0 {
		t.Fatal("fixture must omit navigation")
	}
	for _, d := range dispatch.Context.Dropped {
		if d.Kind != EntryKindNavigation {
			t.Fatalf("dropped kind lost: %+v", d)
		}
	}
}
