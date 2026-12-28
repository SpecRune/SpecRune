package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// io_test.go 覆盖 WriteFileAtomic 的失败方向（req:core/storage-guidelines#atomic-write 的原子写纪律）：
// 原子替换失败时不得销毁既有目标——旧实现「先删目标再改名」会在二次失败时净丢失原内容。

// TestWriteFileAtomicReplaceFailureKeepsTarget 钉住 D2 的核心不变量：替换失败后
// 既有目标**分毫未动**、临时文件被清理、返回错误。
//
// 为什么用「目标是一个已存在的目录」构造可移植的替换失败：rename 到已存在的目录
// （file→dir）在两个平台都失败（Unix EISDIR；Windows Access is denied），而旧实现
// 的 `os.Remove(path)` 对**空**目录会成功——于是旧实现会删掉目录、第二次 rename
// 随即成功、返回 nil。把实现改回「失败即删目标」，本用例必红在「必须返回错误」与
// 「目标仍在」两条断言上。
//
// 不注入替换原语、不 mock os.Rename：断言的是行为（失败不销毁目标），与实现用哪个
// 替换原语无关——生产路径直接调 os.Rename（它在两平台都是替换语义）。
func TestWriteFileAtomicReplaceFailureKeepsTarget(t *testing.T) {
	t.Run("durable", func(t *testing.T) { checkFailedAtomicReplace(t, WriteFileAtomic) })
	t.Run("disposable", func(t *testing.T) {
		checkFailedAtomicReplace(t, func(path string, data []byte, perm os.FileMode) error {
			return writeFileAtomic(path, data, perm, false)
		})
	})
}

func checkFailedAtomicReplace(t *testing.T, write func(string, []byte, os.FileMode) error) {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "target-dir")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	err := write(target, []byte("新内容"), 0o644)
	if err == nil {
		t.Fatal("替换到已存在的目录必须失败并返回错误")
	}
	// 既有目标（目录）必须原样还在——旧实现会 os.Remove 掉它再重试成功。
	info, serr := os.Stat(target)
	if serr != nil {
		t.Fatalf("替换失败后既有目标必须仍在: %v", serr)
	}
	if !info.IsDir() {
		t.Fatalf("替换失败后既有目标被替换成了非目录（数据被销毁）: mode=%v", info.Mode())
	}
	entries, rerr := os.ReadDir(dir)
	if rerr != nil {
		t.Fatal(rerr)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("替换失败后临时文件未清理: %s", e.Name())
		}
	}
}

// TestWriteFileAtomicOverwritesExisting 钉住成功路径：替换语义下目标已存在
// 也能原子覆盖（Unix rename(2) / Windows MoveFileEx REPLACE_EXISTING）。
func TestWriteFileAtomicOverwritesExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(path, []byte("旧"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("新"), 0o644); err != nil {
		t.Fatalf("覆盖既有文件应成功: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "新" {
		t.Fatalf("覆盖后内容错: %q", got)
	}
}

// TestWriteFileAtomicCreatesNew 钉住目标不存在时也能落盘。
func TestWriteFileAtomicCreatesNew(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "new.txt")
	if err := WriteFileAtomic(path, []byte("内容"), 0o644); err != nil {
		t.Fatalf("新建文件应成功: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "内容" {
		t.Fatalf("新建后内容错: %q", got)
	}
}
