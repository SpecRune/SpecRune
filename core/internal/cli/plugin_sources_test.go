package cli

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// pluginSourceDir 是 plugins/ 相对本包测试工作目录（core/internal/cli）的根。
const pluginSourceDir = "../../../plugins"

// readPluginFile 读取仓库内插件资产。平台适配迁出 CLI 后，宿主源码的权威
// 副本在 plugins/；这些文本断言直接读文件，不再经过已删除的 go:embed 包。
func readPluginFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pluginSourceDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("读插件资产 %s 失败: %v", rel, err)
	}
	return string(raw)
}

// readPluginCommandDocs 读取各宿主插件包里的命令/提示模板。命令模板随插件
// 分发（OpenCode `commands/`、Pi `prompts/`、Claude `commands/`），CLI 不再
// embed 副本；命令面一致性断言因此直接读这些文件，避免「Go 里的旧副本全绿、
// 真正安装的插件模板引用已删除命令」。
func readPluginCommandDocs(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range []string{
		"opencode/commands",
		"pi/prompts",
		"claude/commands",
	} {
		entries, err := os.ReadDir(filepath.Join(pluginSourceDir, filepath.FromSlash(dir)))
		if err != nil {
			t.Fatalf("读 %s 失败: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			out[dir+"/"+e.Name()] = readPluginFile(t, dir+"/"+e.Name())
		}
	}
	return out
}

// readPluginAgentFiles 读取某宿主插件包里的全部 agent 定义（按文件名排序）。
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
