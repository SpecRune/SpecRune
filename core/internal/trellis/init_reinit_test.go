package trellis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 本文件锁定 init 重初始化路径的两个行为契约（配套 §6.1-1 的交互补齐）：
//
//  1. OverwriteDeveloper 只豁免 `.developer` 一个文件的跳过规则；
//  2. `p.Packages` 为空时以 config.yaml 的包声明为准铺各包规范目录，
//     不往仓库根铺单仓规范目录——这是「可重复执行且幂等」的一部分，
//     也是重初始化菜单三个动作的共同前提。

func TestInitOverwriteDeveloperReplacesIdentity(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "none"}); err != nil {
		t.Fatal(err)
	}

	// 无豁免的重跑：身份不变，.developer 记入 Skipped。
	res, err := InitProject(root, InitParams{Developer: "bob", Platform: "none"})
	if err != nil {
		t.Fatal(err)
	}
	devFile := filepath.Join(root, DirWorkflow, FileDeveloper)
	raw, err := os.ReadFile(devFile)
	if err != nil {
		t.Fatal(err)
	}
	// .developer 归宿主换行组（io.go 磁盘格式契约），Windows 上是 CRLF；
	// 断言只锁身份内容，对换行符归一后比较。
	norm := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(norm, "name=alice\n") {
		t.Errorf("无豁免时身份被改动: %q", string(raw))
	}
	found := false
	for _, s := range res.Skipped {
		if strings.HasSuffix(s, FileDeveloper) {
			found = true
		}
	}
	if !found {
		t.Errorf(".developer 应记入 Skipped，实际 %v", res.Skipped)
	}

	// 带豁免的重跑：身份覆写，记入 Updated。
	res, err = InitProject(root, InitParams{Developer: "bob", Platform: "none", OverwriteDeveloper: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(devFile)
	if err != nil {
		t.Fatal(err)
	}
	norm = strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(norm, "name=bob\n") {
		t.Errorf("豁免后身份未覆写: %q", string(raw))
	}
	found = false
	for _, u := range res.Updated {
		if strings.HasSuffix(u, FileDeveloper) {
			found = true
		}
	}
	if !found {
		t.Errorf(".developer 应记入 Updated，实际 %v", res.Updated)
	}

	// bob 的 workspace 目录被建出来（上游 init_developer.py 的语义）。
	if _, err := os.Stat(filepath.Join(root, DirWorkflow, DirWorkspace, "bob")); err != nil {
		t.Errorf("bob 的 workspace 目录缺失: %v", err)
	}
}

func TestInitFallsBackToConfigPackages(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{
		Developer: "alice",
		Platform:  "none",
		Packages:  map[string]string{"api": "services/api"},
	}); err != nil {
		t.Fatal(err)
	}

	// 裸跑重 init：不传 Packages。config.yaml 里声明了 api → 各包规范目录
	// 保留；仓库根不得铺出单仓的层目录（那是幂等破坏）。
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "none"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, DirWorkflow, DirSpec, "api", "backend", "index.md")); err != nil {
		t.Errorf("config 声明的包规范目录应被保留: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, DirWorkflow, DirSpec, "backend")); err == nil {
		t.Error("重 init 不该在仓库根铺出 spec/backend（单仓目录）")
	}
}
