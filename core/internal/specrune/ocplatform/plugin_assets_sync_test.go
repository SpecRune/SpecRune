package ocplatform

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"testing"

	specruneassets "specrune/internal/specrune/assets"
)

// 迁移期防漂移闸门：`plugins/opencode/` 是新的分发源，Go embed 仍是旧 CLI
// 的安装源。两边必须逐字节一致，否则「装全局插件」与「init 装项目插件」
// 会 quietly 跑成两份不同的实现。
//
// P5 删除 embed 后本文件一并删除——届时分发源只剩插件包一份，漂移在结构上
// 不再可能。
func TestPluginPackageMirrorsEmbed(t *testing.T) {
	root := pluginPackageRoot(t)

	t.Run("plugin.ts", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(root, "src", "plugin.ts"))
		if err != nil {
			t.Fatalf("读插件包源失败: %v", err)
		}
		if string(raw) != PluginSource() {
			t.Fatal("plugins/opencode/src/plugin.ts 与 ocplatform 的 embed 源不一致")
		}
	})

	t.Run("agents", func(t *testing.T) {
		want := map[string]string{}
		for _, a := range Agents() {
			want[a.Name] = a.Content
		}
		assertPackageMarkdown(t, filepath.Join(root, "agents"), want)
	})

	t.Run("commands", func(t *testing.T) {
		want := map[string]string{}
		for _, c := range specruneassets.Commands() {
			want[c.Name+".md"] = c.Content
		}
		assertPackageMarkdown(t, filepath.Join(root, "commands"), want)
	})
}

func pluginPackageRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 拿不到本测试文件路径")
	}
	// core/internal/specrune/ocplatform → 仓库根
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "plugins", "opencode")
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
