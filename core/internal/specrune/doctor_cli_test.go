package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	jsonv2 "encoding/json/v2"

	"specrune/internal/disk"
)

func writePluginRecord(t *testing.T, repoRoot, adapter, body string) {
	t.Helper()
	// 故意写死真实布局：用 SpecruneDir 拼会让测试跟着实现的拼接错误一起错。
	dir := filepath.Join(repoRoot, ".specrune", disk.DirState, "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, adapter+".json"), []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", adapter, err)
	}
}

// cliPath 要经 Marshal 落盘：手拼 JSON 字符串时 Windows 路径里的反斜杠
// 会变成非法转义，记录解析失败，后面的断言就什么都测不到。
func mustRecord(t *testing.T, rec map[string]string) string {
	t.Helper()
	body, err := jsonv2.Marshal(rec)
	if err != nil {
		t.Fatalf("marshal %+v: %v", rec, err)
	}
	return string(body)
}

func writeCLIRecord(t *testing.T, repoRoot, adapter, cliPath string) {
	t.Helper()
	writePluginRecord(t, repoRoot, adapter, mustRecord(t, map[string]string{"version": "1.0.0", "cliPath": cliPath}))
}

func TestReadPluginCLIRecordsSortsAndSkipsJunk(t *testing.T) {
	root := t.TempDir()
	writeCLIRecord(t, root, "pi", "/opt/specrune")
	writeCLIRecord(t, root, "opencode", "/opt/specrune")
	// 坏 JSON、非适配器名（备份文件）、缺 cliPath 的旧记录都要能读下去。
	writePluginRecord(t, root, "codex", `{ not json`)
	writePluginRecord(t, root, "opencode.json.bak", `{"cliPath":"/x"}`)
	writePluginRecord(t, root, "dsh", `{"version":"1.0.0"}`)

	records := ReadPluginCLIRecords(root)
	if len(records) != 3 {
		t.Fatalf("期望 3 条记录，得到 %d: %+v", len(records), records)
	}
	if records[0].Adapter != "dsh" || records[1].Adapter != "opencode" || records[2].Adapter != "pi" {
		t.Fatalf("应按 adapter 名排序，得到 %+v", records)
	}
	if records[0].CLIPath != "" {
		t.Fatalf("缺 cliPath 应原样留空，得到 %q", records[1].CLIPath)
	}
}

func TestDoctorSharedCLIReportsMismatchAndLegacyLeftover(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(t.TempDir(), "specrune")
	if err := os.WriteFile(shared, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write shared: %v", err)
	}
	// 旧版把 CLI 装在插件包的嵌套依赖里，删依赖后这里会留下空壳。
	pkgModules := filepath.Join(root, "node_modules", "specrune-opencode", "node_modules")
	legacyCLI := filepath.Join(pkgModules, "specrune-linux-x64", "bin", "specrune")
	if err := os.MkdirAll(pkgModules, 0o755); err != nil {
		t.Fatalf("mkdir modules: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(pkgModules, "specrune"), 0o755); err != nil {
		t.Fatalf("mkdir leftover: %v", err)
	}

	writePluginRecord(t, root, "opencode", mustRecord(t, map[string]string{"version": "0.9.0", "cliPath": legacyCLI}))
	writeCLIRecord(t, root, "pi", shared)
	writePluginRecord(t, root, "codex", `{"version":"1.0.0"}`)

	var res DoctorResult
	DoctorSharedCLI(root, &res)

	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "各宿主指向的 CLI 不一致（") {
		t.Fatalf("应报告跨宿主落点分歧，得到 %q", joined)
	}
	if !strings.Contains(joined, "opencode→"+legacyCLI) || !strings.Contains(joined, "pi→"+shared) {
		t.Fatalf("不一致提示要点名谁指向哪里，得到 %q", joined)
	}
	if !strings.Contains(joined, "遗留的旧版 CLI 副本: "+filepath.Join(pkgModules, "specrune")) {
		t.Fatalf("应提示可删的旧依赖空壳，得到 %q", joined)
	}
	if !strings.Contains(joined, "宿主 codex 没有记录 CLI 路径") {
		t.Fatalf("应报告缺 cliPath 的旧记录，得到 %q", joined)
	}
}

// 落点一致时不该有 noise——这是 npm 全局安装的常态：进程是平台二进制，
// 记录是启动器 shim，两者路径字符串永远不同，但不应因此告警。
func TestDoctorSharedCLISilentWhenHostsAgree(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(t.TempDir(), "specrune")
	if err := os.WriteFile(shared, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write shared: %v", err)
	}
	link := filepath.Join(t.TempDir(), "specrune-link")
	if err := os.Symlink(shared, link); err != nil {
		t.Skipf("symlink 不可用: %v", err)
	}
	writeCLIRecord(t, root, "opencode", shared)
	// 同一个文件换个写法（symlink）也算一致。
	writeCLIRecord(t, root, "pi", link)

	var res DoctorResult
	DoctorSharedCLI(root, &res)
	if len(res.Warnings) != 0 {
		t.Fatalf("落点一致时不该告警，得到 %v", res.Warnings)
	}
}

// 落点一致时也要能提旧依赖空壳：这是 F9 挡住的回归——提示曾经挂在
// 「路径不一致」分支下，路径一修好就永远提不到了。
func TestDoctorSharedCLIHintsLeftoverEvenWhenHostsAgree(t *testing.T) {
	root := t.TempDir()
	pkgModules := filepath.Join(root, "node_modules", "specrune-dsh", "node_modules")
	recorded := filepath.Join(pkgModules, "specrune-linux-x64", "bin", "specrune")
	if err := os.MkdirAll(pkgModules, 0o755); err != nil {
		t.Fatalf("mkdir modules: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(pkgModules, "specrune"), 0o755); err != nil {
		t.Fatalf("mkdir leftover: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(recorded), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(recorded, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write recorded: %v", err)
	}
	writeCLIRecord(t, root, "dsh", recorded)

	var res DoctorResult
	DoctorSharedCLI(root, &res)
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "遗留的旧版 CLI 副本: "+filepath.Join(pkgModules, "specrune")) {
		t.Fatalf("单宿主、落点一致时也要提示旧空壳，得到 %q", joined)
	}
	if strings.Contains(joined, "各宿主指向的 CLI 不一致") {
		t.Fatalf("只有一个宿主时不该报不一致，得到 %q", joined)
	}
}

func TestDoctorSharedCLIWarnsWhenRecordedCLIGone(t *testing.T) {
	root := t.TempDir()
	gone := filepath.Join(t.TempDir(), "specrune")
	writeCLIRecord(t, root, "dsh", gone)

	var res DoctorResult
	DoctorSharedCLI(root, &res)
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "记录的 CLI "+gone+" 不存在") {
		t.Fatalf("记录的文件已删除时应告警，得到 %q", joined)
	}
}

func TestDoctorSharedCLISilentWhenNothingRecorded(t *testing.T) {
	root := t.TempDir()
	var res DoctorResult
	DoctorSharedCLI(root, &res)
	if len(res.Warnings) != 0 {
		t.Fatalf("没有插件记录时不该告警，得到 %v", res.Warnings)
	}
}

func TestLegacyNestedCLIHintsIgnoresNonNestedPaths(t *testing.T) {
	// 全局安装形态：<prefix>/specrune-linux-x64/bin/specrune，父目录不是 node_modules。
	cases := []string{
		filepath.Join("/opt", "npm", "specrune-linux-x64", "bin", "specrune"),
		filepath.Join("/opt", "specrune"),
	}
	for _, recorded := range cases {
		if hints := legacyNestedCLIHints(recorded); len(hints) != 0 {
			t.Fatalf("%s 不该给出遗留提示，得到 %v", recorded, hints)
		}
	}
}
