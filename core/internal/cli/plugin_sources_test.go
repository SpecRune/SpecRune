package cli

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// pluginSourceDir 是 plugins/ 相对本包测试工作目录（core/internal/cli）的根。
const pluginSourceDir = "../../../plugins"

// 平台适配迁出 CLI 后，宿主源码的权威
// 副本在 plugins/；这些文本断言直接读文件，不再经过已删除的 go:embed 包。
func readPluginFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pluginSourceDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("读插件资产 %s 失败: %v", rel, err)
	}
	return string(raw)
}

func readPluginAgentFiles(t *testing.T, host string) map[string]string {
	t.Helper()
	dir := filepath.Join(pluginSourceDir, host, "agents")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读 %s/agents 失败: %v", host, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	out := make(map[string]string, len(names))
	for _, name := range names {
		out[name] = readPluginFile(t, host+"/agents/"+name)
	}
	return out
}
