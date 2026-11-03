package piplatform

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"testing"

	specruneassets "specrune/internal/specrune/assets"
)

// 迁移期防漂移闸门：`plugins/pi/` 是新的分发源，Go embed 仍是旧 CLI 的安装源
// 与 doctor 的 legacy 哈希基准。两边必须逐字节一致，否则「装全局插件」与
// 「doctor 判断旧文件」会基于两份不同的实现。
//
// P5 删除 embed 后本文件一并删除——届时分发源只剩插件包一份。
func TestPiPluginPackageMirrorsEmbed(t *testing.T) {
	root := pluginPackageRoot(t)

	t.Run("extension.ts", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(root, "src", "extension.ts"))
		if err != nil {
			t.Fatalf("读插件包源失败: %v", err)
		}
		if string(raw) != ExtensionSource() {
			t.Fatal("plugins/pi/src/extension.ts 与 piplatform 的 embed 源不一致")
		}
	})

	t.Run("agents", func(t *testing.T) {
		want := map[string]string{}
		for _, a := range Agents() {
			want[a.Name] = a.Content
		}
		assertPackageMarkdown(t, filepath.Join(root, "agents"), want)
	})

	t.Run("prompts", func(t *testing.T) {
		// 包内 prompts 保持源文件名（start.md），安装器负责加 specrune- 前缀；
		// Go 侧的命令模板同样以 name.md 为源。
		want := map[string]string{}
		for _, c := range specruneassets.Commands() {
			want[c.Name+".md"] = c.Content
		}
		assertPackageMarkdown(t, filepath.Join(root, "prompts"), want)
	})
}

func pluginPackageRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 拿不到本测试文件路径")
	}
	// core/internal/specrune/piplatform → 仓库根
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "plugins", "pi")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		t.Fatalf("插件包目录不存在: %s: %v", root, err)
	}
	return root
}

// assertPackageMarkdown 同时核对文件名集合与正文：
//   - 缺文件 → embed 有的模板没搬过去；
//   - 多文件 → 安装器会多装一份 Go 侧不知道的文件，等于新的漂移源。
func assertPackageMarkdown(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读目录 %s 失败: %v", dir, err)
	}
	var got []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
			continue
		}
		got = append(got, e.Name())
	}
	wantNames := make([]string, 0, len(want))
	for name := range want {
		wantNames = append(wantNames, name)
	}
	sort.Strings(got)
	sort.Strings(wantNames)
	if !slices.Equal(got, wantNames) {
		t.Fatalf("%s 文件集合 = %v，want %v", dir, got, wantNames)
	}
	for _, name := range got {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("读 %s 失败: %v", name, err)
		}
		if string(raw) != want[name] {
			t.Errorf("%s 与 embed 源不一致", name)
		}
	}
}
