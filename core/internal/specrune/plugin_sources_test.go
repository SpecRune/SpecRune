package specrune

import (
	"os"
	"path/filepath"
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
