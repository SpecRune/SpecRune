package specrune

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// 大小写不敏感卷上的路径形态归一（req:sessions-memory#read-side-single-generation）：进入形态 ≠ 真实形态时
// NormalizeRepoRoot 必须返回真实形态。卷不敏感是前提而不是假设——
// 先探测自证（testing-guidelines），敏感卷（linux 常见形态）上形态
// 不会漂移，归一用例跳过。

// volumeCaseInsensitive 探测 dir 所在卷是否大小写不敏感：造 probe 目录，
// 换形态 stat 能命中即不敏感。
func volumeCaseInsensitive(t *testing.T, dir string) bool {
	t.Helper()
	probe := filepath.Join(dir, "CaseProbe")
	if err := os.MkdirAll(probe, 0o755); err != nil {
		t.Fatalf("造探测目录失败: %v", err)
	}
	_, err := os.Stat(filepath.Join(dir, "caseprobe"))
	return err == nil
}

func TestNormalizeRepoRootCaseForm(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "SpecRune", ".specrune")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Dir(real)
	// t.TempDir 在 macOS 上返回 /var/... 字面形态，NormalizeRepoRoot 的
	// EvalSymlinks 会解析成 /private/var/...——断言基准先对齐（同
	// dispatch_test 的做法）。
	canonical, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("真实形态幂等", func(t *testing.T) {
		if got := disk.NormalizeRepoRoot(repo); got != canonical {
			t.Fatalf("真实形态应原样返回（仅 symlink 解析），want %q，得到 %q", canonical, got)
		}
	})

	t.Run("别名形态归一", func(t *testing.T) {
		if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
			t.Skip("大小写归一只在 darwin/windows 生效")
		}
		if !volumeCaseInsensitive(t, base) {
			t.Skip("卷大小写敏感：进入形态无法命中真实目录，无归一对象")
		}
		alias := filepath.Join(base, "specrune")
		if got := disk.NormalizeRepoRoot(alias); got != canonical {
			t.Fatalf("别名形态 %q 应归一到 %q，得到 %q", alias, canonical, got)
		}
	})

	t.Run("不存在路径容忍", func(t *testing.T) {
		missing := filepath.Join(base, "NoRepo", "Never")
		if got := disk.NormalizeRepoRoot(missing); got != missing {
			// EvalSymlinks 失败退字面：段不存在时保留输入形态。
			t.Fatalf("不存在的路径应退回字面 %q，得到 %q", missing, got)
		}
	})

	t.Run("深层段大小写", func(t *testing.T) {
		if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
			t.Skip("大小写归一只在 darwin/windows 生效")
		}
		if !volumeCaseInsensitive(t, base) {
			t.Skip("卷大小写敏感：进入形态无法命中真实目录，无归一对象")
		}
		// 只有末段错形态：前缀真实、尾部小写，逐段归一必须补齐。
		mixed := strings.ToLower(repo)
		if got := disk.NormalizeRepoRoot(mixed); got != canonical {
			t.Fatalf("深层别名形态 %q 应归一到 %q，得到 %q", mixed, canonical, got)
		}
	})
}
