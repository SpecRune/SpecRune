package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// TestProjectDisabledMarkerDoesNotBlockExplicitCommands 锁住项目级禁用的边界：
// `.specrune-disabled` 只关闭自动注入与宿主插件。task / context / session 是
// 用户主动调用的显式命令，不能被这个标记拦住。
func TestProjectDisabledMarkerDoesNotBlockExplicitCommands(t *testing.T) {
	root, app := initProject(t)
	marker := filepath.Join(root, disk.FileProjectDisabled)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !config.ProjectDisabled(root) {
		t.Fatal("前置：标记存在时判据必须为禁用")
	}

	for _, args := range [][]string{
		{"task", "create", "禁用仍可用", "--slug", "disabled-ok", "--description", "d", "--no-start"},
		{"context", "--mode", "current"},
		{"session", "log"},
	} {
		var out, errOut strings.Builder
		app.Stdout, app.Stderr = &out, &errOut
		if code := app.Run(args); code != 0 {
			t.Fatalf("显式命令 %v 在禁用标记下应可用，退出码 = %d\nstdout=%s\nstderr=%s",
				args, code, out.String(), errOut.String())
		}
	}
}
