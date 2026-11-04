package specrune

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// pluginSourceDir 是 plugins/ 相对本包测试工作目录（core/internal/specrune）的根。
const pluginSourceDir = "../../../plugins"

// readPluginFile 读取仓库内插件资产。平台适配迁出 CLI 后，宿主源码与 agent
// 定义的权威副本在 plugins/，Go 测试直接读那些文件，不再经过 go:embed。
func readPluginFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pluginSourceDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("读插件资产 %s 失败: %v", rel, err)
	}
	return string(raw)
}

// pluginAgent 是 plugins/<host>/agents/ 下的一份代理定义。
type pluginAgent struct {
	Name    string
	Content string
}

// readPluginAgents 读取某宿主插件包里的全部 agent 定义（按文件名排序）。
func readPluginAgents(t *testing.T, host string) []pluginAgent {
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
	out := make([]pluginAgent, 0, len(names))
	for _, name := range names {
		out = append(out, pluginAgent{Name: name, Content: readPluginFile(t, host+"/agents/"+name)})
	}
	return out
}
