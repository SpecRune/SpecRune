package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSingleBinaryEntrypoint 锁住「只有一个可执行入口」。
//
// 曾经有一个独立的 cmd/specrune-daemon，两个二进制链接了几乎相同的依赖、
// 各占十几 MB，也意味着用户可以升级其中一个而不升级另一个，症状是随机的
// 协议解析失败。守护进程本身已删除（见 req:architecture#injection-bridge-process-shape），这条护栏继续
// 防的是同一种病：再加一个入口就重新引入「版本不对齐」这类故障。
//
// 把它写成测试而不是文档段落，是因为这类决定最容易被半年后一句「再加个
// 单独的 XX 入口吧」悄悄推翻。
func TestSingleBinaryEntrypoint(t *testing.T) {
	cmdRoot := filepath.Join("..", "..", "cmd")

	var mains []string
	err := fs.WalkDir(os.DirFS(cmdRoot), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(p) != ".go" {
			return nil
		}
		raw, rerr := os.ReadFile(filepath.Join(cmdRoot, p))
		if rerr != nil {
			return rerr
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			if strings.TrimSpace(line) == "package main" {
				// 统一成斜杠：fs.WalkDir 给的是斜杠，filepath.Join 在 Windows
				// 上给反斜杠，直接比会在这台机器上通过、在 CI 上失败。
				mains = append(mains, filepath.ToSlash(p))
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 %s 失败: %v", cmdRoot, err)
	}

	const want = "specrune/main.go"
	if len(mains) != 1 || mains[0] != want {
		t.Fatalf(
			"cmd/ 下应当只有一个 main 包（%s），实际 %d 个: %v\n"+
				"  再加第二个可执行文件会把「两个版本不对齐」这类故障重新请回来。",
			want, len(mains), mains)
	}
}
