package specrune

import (
	"strings"
	"testing"

	"specrune/internal/config"
)

// TestRenderSessionTextPathsLockArchiveLine 钉住 req:sessions-memory#archive-path-self-discovery 契约：注入文本的
// PATHS 段必须同时给出 Workspace / Tasks / Spec / Archive 四条路径，且
// Archive 行逐字符等于契约文本。
//
// Archive 行是相对上游 get_context.py 的登记偏差，存在的意义就是让 agent
// 不必猜归档位置；哪天被当「对齐缺口」删掉，这条测试负责变红拦下。
func TestRenderSessionTextPathsLockArchiveLine(t *testing.T) {
	out := RenderSessionText(&SessionContext{
		Developer: "tester",
		RepoRoot:  t.TempDir(),
	}, &config.Config{})

	for _, want := range []string{
		"Workspace: .specrune/workspace/tester/",
		"Tasks: .specrune/tasks/",
		"Spec: .specrune/spec/",
		"Archive: .specrune/tasks/archive/<YYYY-MM>/",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("PATHS 段缺行 %q\n渲染全文:\n%s", want, out)
		}
	}
}
