package ccplatform

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	specruneassets "specrune/internal/specrune/assets"
)

// 迁移期防漂移闸门：`plugins/claude/` 是新的分发源，Go embed 仍是旧 CLI 的
// 安装源与 doctor 的 legacy 哈希基准。两边必须逐字节一致，否则「装全局插件」
// 与「doctor 判断旧文件」会基于两份不同的实现。
//
// P5 删除 embed 后本文件一并删除——届时分发源只剩插件包一份。
func TestClaudePluginPackageMirrorsEmbed(t *testing.T) {
	root := claudePluginPackageRoot(t)

	t.Run("agents", func(t *testing.T) {
		want := map[string]string{}
		for _, a := range Agents() {
			want[a.Name] = a.Content
		}
		assertPackageFiles(t, filepath.Join(root, "agents"), want)
	})

	t.Run("commands", func(t *testing.T) {
		// 包内命令已带 `specrune-` 前缀与 description frontmatter：Claude Code
		// 里子目录不构成命名空间，落盘与模板同走 CommandFile。
		want := map[string]string{}
		for _, c := range specruneassets.Commands() {
			want["specrune-"+c.Name+".md"] = CommandFile(c.Name, c.Content)
		}
		assertPackageFiles(t, filepath.Join(root, "commands"), want)
	})

	t.Run("skills", func(t *testing.T) {
		want := map[string]string{}
		for _, s := range specruneassets.Skills() {
			want[s.Name+"/"+s.Rel] = s.Content
		}
		assertPackageTree(t, filepath.Join(root, "skills"), want)
	})

	t.Run("settings.json", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(root, "settings.json"))
		if err != nil {
			t.Fatalf("读插件包 settings.json 失败: %v", err)
		}
		if string(raw) != SettingsJSON() {
			t.Fatal("plugins/claude/settings.json 与 ccplatform 的 embed 源不一致")
		}
	})
}

func claudePluginPackageRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 拿不到本测试文件路径")
	}
	// core/internal/specrune/ccplatform → 仓库根
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "plugins", "claude")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		t.Fatalf("插件包目录不存在: %s: %v", root, err)
	}
	return root
}

// assertPackageFiles 核对一层目录的文件集合与正文：缺文件说明 embed 有的
// 模板没搬过去；多文件说明安装器会多装一份 Go 侧不知道的文件，等于新的漂移源。
func assertPackageFiles(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读目录 %s 失败: %v", dir, err)
	}
	var got []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		got = append(got, e.Name())
	}
	assertNames(t, dir, got, want)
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

// assertPackageTree 核对整棵技能树（相对路径含子目录）。
func assertPackageTree(t *testing.T, root string, want map[string]string) {
	t.Helper()
	var got []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		got = append(got, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败: %v", root, err)
	}
	assertNames(t, root, got, want)
	for _, rel := range got {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("读 %s 失败: %v", rel, err)
		}
		if string(raw) != want[rel] {
			t.Errorf("%s 与 embed 源不一致", rel)
		}
	}
}

func assertNames(t *testing.T, dir string, got []string, want map[string]string) {
	t.Helper()
	wantNames := make([]string, 0, len(want))
	for name := range want {
		wantNames = append(wantNames, name)
	}
	sort.Strings(got)
	sort.Strings(wantNames)
	if len(got) != len(wantNames) {
		t.Fatalf("%s 文件集合 = %v，want %v", dir, got, wantNames)
	}
	for i := range got {
		if got[i] != wantNames[i] {
			t.Fatalf("%s 文件集合 = %v，want %v", dir, got, wantNames)
		}
	}
}
