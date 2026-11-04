package codexplatform

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// 迁移期防漂移闸门：`plugins/codex/` 是新的分发源，Go embed 仍是旧 CLI 的
// 安装源与 doctor 的 legacy 哈希基准。两边必须逐字节一致，否则「装项目插件」
// 与「doctor 判断旧文件」会基于两份不同的实现。
//
// P5 删除 embed 后本文件一并删除——届时分发源只剩插件包一份。
func TestCodexPluginPackageMirrorsEmbed(t *testing.T) {
	root := codexPluginPackageRoot(t)

	t.Run("hooks.json", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(root, "hooks.json"))
		if err != nil {
			t.Fatalf("读插件包 hooks.json 失败: %v", err)
		}
		if string(raw) != HooksJSON() {
			t.Fatal("plugins/codex/hooks.json 与 codexplatform 的 embed 源不一致")
		}
	})

	t.Run("agents", func(t *testing.T) {
		dir := filepath.Join(root, "agents")
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("读插件包 agents 失败: %v", err)
		}
		var got []string
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".toml") {
				got = append(got, entry.Name())
			}
		}
		sort.Strings(got)
		want := []string{
			"specrune-check.toml",
			"specrune-implement.toml",
			"specrune-research.toml",
		}
		if len(got) != len(want) {
			t.Fatalf("plugins/codex/agents 文件集合 = %v，want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("plugins/codex/agents 文件集合 = %v，want %v", got, want)
			}
		}

		// 文件名用连字符，embed 里的 AgentFile.Name 是下划线：同步按正文匹配
		// 身份，再校验「下划线 name 对应连字符文件名」这条约定。
		byContent := map[string]string{}
		for _, agent := range Agents() {
			byContent[agent.Content] = agent.Name
		}
		for _, name := range got {
			raw, rerr := os.ReadFile(filepath.Join(dir, name))
			if rerr != nil {
				t.Fatalf("读 %s 失败: %v", name, rerr)
			}
			embedName, ok := byContent[string(raw)]
			if !ok {
				t.Errorf("%s 正文与 embed 源不一致", name)
				continue
			}
			wantFile := strings.Replace(strings.TrimSuffix(embedName, ".toml"), "_", "-", 1) + ".toml"
			if name != wantFile {
				t.Errorf("%s 应命名为 %s（embed 文件 = %q）", name, wantFile, embedName)
			}
		}
	})
}

func codexPluginPackageRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 拿不到本测试文件路径")
	}
	// core/internal/specrune/codexplatform → 仓库根
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "plugins", "codex")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		t.Fatalf("插件包目录不存在: %s: %v", root, err)
	}
	return root
}
