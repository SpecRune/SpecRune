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

// projectdisabled_test.go 锁住项目级禁用的统一判据：
// !isDir(root/.specrune) || exists(root/.specrune-disabled)。
//
// 四宿主入口与 Codex hook 都消费这一个判据；分开实现时最容易出现的
// 失效形态是某个入口只查了 `.specrune/`、忘了标记文件（或反过来）。

func TestProjectDisabledBySpecruneDir(t *testing.T) {
	root := t.TempDir()
	if !config.ProjectDisabled(root) {
		t.Fatal("没有 .specrune/ 时必须禁用")
	}
	if reason := config.ProjectDisabledReason(root); !strings.Contains(reason, disk.DirWorkflow) {
		t.Fatalf("禁用原因应点名缺少的目录，got %q", reason)
	}

	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !config.ProjectDisabled(root) {
		t.Fatal(".specrune 是文件而不是目录时必须禁用")
	}
	if err := os.Remove(filepath.Join(root, disk.DirWorkflow)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	if config.ProjectDisabled(root) {
		t.Fatal("存在 .specrune/ 且无标记时必须启用")
	}
	if reason := config.ProjectDisabledReason(root); reason != "" {
		t.Fatalf("启用状态下原因必须为空，got %q", reason)
	}
}

func TestProjectDisabledByMarker(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, disk.FileProjectDisabled)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !config.ProjectDisabled(root) {
		t.Fatalf("存在 %s 时必须禁用", disk.FileProjectDisabled)
	}
	if reason := config.ProjectDisabledReason(root); !strings.Contains(reason, disk.FileProjectDisabled) {
		t.Fatalf("禁用原因应点名标记文件，got %q", reason)
	}

	// 删除标记即恢复；不需要重启任何东西才能通过判据。
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if config.ProjectDisabled(root) {
		t.Fatal("删除标记后必须恢复")
	}
}
