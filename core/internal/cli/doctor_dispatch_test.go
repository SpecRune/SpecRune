package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// TestDoctorUnknownDispatchPhaseWarnsWithoutFailing 钉住 Phase 3 边界的 CLI 侧：
// dispatch.finish 是无效开关，doctor 必须告警，但仅 warnings 不拦退出码。
func TestDoctorUnknownDispatchPhaseWarnsWithoutFailing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	root, app := initProject(t)

	path := filepath.Join(specrune.WorkflowDir(root), specrune.FileConfig)
	if err := os.WriteFile(path, []byte("dispatch:\n  finish: inline\n"), 0o600); err != nil {
		t.Fatalf("写 config.yaml 失败: %v", err)
	}

	var out strings.Builder
	app.Stdout = &out
	app.Stderr = &strings.Builder{}
	if code := app.Run([]string{"doctor"}); code != 0 {
		t.Fatalf("未知 dispatch 键只是 warning，退出码应为 0，实际 %d：\n%s", code, out.String())
	}
	for _, want := range []string{"dispatch.finish", "Phase 3"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("doctor 输出缺 %q：\n%s", want, out.String())
		}
	}
}
