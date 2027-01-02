package specrune

import (
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
)

func writeWorkflowProject(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, disk.DirWorkflow)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, disk.FileWorkflowMD), []byte("# workflow\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func isolateHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestFindRepoRootFindsInitializedAncestor(t *testing.T) {
	root := t.TempDir()
	isolateHome(t, t.TempDir())
	writeWorkflowProject(t, root)
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := disk.FindRepoRoot(nested); got != root {
		t.Fatalf("FindRepoRoot() = %q, want %q", got, root)
	}
}

func TestFindRepoRootIgnoresSpecruneDirWithoutWorkflow(t *testing.T) {
	root := t.TempDir()
	isolateHome(t, t.TempDir())
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileConfig), []byte("decisions: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "work")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := disk.FindRepoRoot(nested); got != nested {
		t.Fatalf("FindRepoRoot() = %q, want %q", got, nested)
	}
}

func TestFindRepoRootSkipsHomeAsAncestor(t *testing.T) {
	home := t.TempDir()
	isolateHome(t, home)
	writeWorkflowProject(t, home)
	nested := filepath.Join(home, "work")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := disk.FindRepoRoot(nested); got != nested {
		t.Fatalf("FindRepoRoot() = %q, want %q", got, nested)
	}
	if got := disk.FindRepoRoot(home); got != home {
		t.Fatalf("FindRepoRoot(home) = %q, want %q", got, home)
	}
}
