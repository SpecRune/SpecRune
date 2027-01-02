package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOnlyOneGoModule 接管「module 只在 core/」的散文：唯一 go.mod、module 名、
// 顶层目录不得放 Go 文件。
func TestOnlyOneGoModule(t *testing.T) {
	repoRoot := filepath.Join("..", "..", "..")
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err == nil {
		t.Fatal("仓库根不应有 go.mod")
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, "core", "go.mod"))
	if err != nil {
		t.Fatalf("core/go.mod 必须存在: %v", err)
	}
	if !strings.HasPrefix(string(raw), "module specrune\n") {
		t.Fatalf("core/go.mod 的 module 名必须是 specrune")
	}
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".go") {
			t.Errorf("仓库根不得放 Go 文件（%s）：顶层目录不属于本 module", e.Name())
		}
	}
}
