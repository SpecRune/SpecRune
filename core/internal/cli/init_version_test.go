package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/install"
	"specrune/internal/project"
)

// TestInitWritesScaffoldVersion 钉「init 写 ScaffoldVersion 常量」
// （req:core/disk-format#version-stamp）：CLI 版本号再高，新项目的起点也是脚手架版本，
// 且不带结尾换行。
func TestInitWritesScaffoldVersion(t *testing.T) {
	app, root := newInitApp(t)
	app.Version = "9.9.9" // 与 ScaffoldVersion 不同，才能分辨写的是哪一个
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	if got := install.ReadInstalledVersion(root); got != project.ScaffoldVersion {
		t.Errorf(".version 应为脚手架版本 %q，实际 %q", project.ScaffoldVersion, got)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".specrune", ".version"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != project.ScaffoldVersion {
		t.Errorf(".version 应恰为 %q（不带结尾换行），实际 %q", project.ScaffoldVersion, raw)
	}
}
