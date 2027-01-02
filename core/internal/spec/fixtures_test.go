package spec

import (
	"os"
	"path/filepath"
	"testing"
)

// writeSpecFile / writeFileT 是 spec 包测试自备的落盘夹具。
//
// 它们原先定义在 specrune 包的测试文件里（compile_admission_test.go / monorepo_test.go）。
// 跨包测试夹具不新建共享 testutil 包：真实重复只有这两个小函数，复制十行比新增一个
// 包便宜（design 决策 7）。
func writeSpecFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeFileT(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
