package archtest

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 尺寸门禁：core 下的非测试 .go 源文件 ≤1200 行、单包（目录）≤7000 行。
// 防止拆包后又长出新的巨包；测试文件不设上限（本轮口径）。
//
// 存量豁免表是给拆包完成前的既有代码用的。豁免项回到限内、或文件/包已不存在
// 都必须失败——豁免不能变成永久后门，拆完就要从表里删掉。

const (
	maxFileLines    = 1200
	maxPackageLines = 7000
)

// 豁免表用仓库相对 POSIX 路径作键。
var (
	exemptFileLines = map[string]bool{
		"core/internal/specrune/skillsinstall.go": true,
		"core/internal/specrune/store.go":         true,
		"core/internal/specrune/updater.go":       true,
		"core/internal/specrune/scaffold.go":      true,
		"core/internal/cli/task.go":               true,
		"core/internal/cli/lifecycle.go":          true,
	}
	exemptPackageLines = map[string]bool{
		"core/internal/specrune": true,
		"core/internal/cli":      true,
	}
)

func TestSourceFileSizeLimit(t *testing.T) {
	lines := coreSourceLines(t)

	for file, n := range lines {
		if exemptFileLines[file] {
			continue
		}
		if n > maxFileLines {
			t.Errorf("%s 有 %d 行，超过单文件上限 %d：拆文件后再提交", file, n, maxFileLines)
		}
	}

	for file := range exemptFileLines {
		n, ok := lines[file]
		if !ok {
			t.Errorf("豁免表里的 %s 已不存在：从 exemptFileLines 删除", file)
			continue
		}
		if n <= maxFileLines {
			t.Errorf("豁免表里的 %s 只有 %d 行，已回到上限 %d 内：从 exemptFileLines 删除", file, n, maxFileLines)
		}
	}
}

func TestPackageSizeLimit(t *testing.T) {
	lines := coreSourceLines(t)

	packages := map[string]int{}
	for file, n := range lines {
		pkg := filepath.ToSlash(filepath.Dir(file))
		packages[pkg] += n
	}

	for pkg, n := range packages {
		if exemptPackageLines[pkg] {
			continue
		}
		if n > maxPackageLines {
			t.Errorf("%s 有 %d 行，超过单包上限 %d：拆包后再提交", pkg, n, maxPackageLines)
		}
	}

	for pkg := range exemptPackageLines {
		n, ok := packages[pkg]
		if !ok {
			t.Errorf("豁免表里的 %s 已不存在：从 exemptPackageLines 删除", pkg)
			continue
		}
		if n <= maxPackageLines {
			t.Errorf("豁免表里的 %s 只有 %d 行，已回到上限 %d 内：从 exemptPackageLines 删除", pkg, n, maxPackageLines)
		}
	}
}

// coreSourceLines 返回 core/ 下每个非测试 .go 源文件的行数，键是仓库相对 POSIX 路径。
func coreSourceLines(t *testing.T) map[string]int {
	t.Helper()
	repoRoot := filepath.Join("..", "..", "..")
	coreRoot := filepath.Join(repoRoot, "core")
	out := map[string]int{}
	err := filepath.WalkDir(coreRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(repoRoot, path)
		if rerr != nil {
			return rerr
		}
		out[filepath.ToSlash(rel)] = bytes.Count(raw, []byte{'\n'})
		return nil
	})
	if err != nil {
		t.Fatalf("walk core: %v", err)
	}
	return out
}
