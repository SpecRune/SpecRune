package specrune

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGoSourcesAreGofmtClean 是仓库唯一的 Go 格式门禁：`task lint` 只有 `go fix` 与
// golangci-lint，两者都不报未格式化的文件。被读的是 module 内的 core/**/*.go，任一文件
// 改动都进 go test 的缓存键，不需要恒新鲜跑。
func TestGoSourcesAreGofmtClean(t *testing.T) {
	root := filepath.Join("..", "..")
	var dirty []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out, err := format.Source(src)
		if err != nil {
			return fmt.Errorf("%s: %v", filepath.ToSlash(p), err)
		}
		if !bytes.Equal(src, out) {
			rel, _ := filepath.Rel(root, p)
			dirty = append(dirty, "core/"+filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 core/ 失败: %v", err)
	}
	if len(dirty) > 0 {
		t.Fatalf("以下 Go 源文件未经 gofmt，先跑 gofmt -w 再提交：\n%s", strings.Join(dirty, "\n"))
	}
}
