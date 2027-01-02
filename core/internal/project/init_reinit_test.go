package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/install"
	"specrune/internal/session"
	"specrune/internal/workflow"
)

// specFileSnap 记录一个 spec 文件的对照样本：mtime 与内容是「零写入」的
// 直接证据——只要 init 碰过文件，两者至少一个会变。
type specFileSnap struct {
	mod     time.Time
	content string
}

func snapshotSpecFiles(t *testing.T, specRoot string) map[string]specFileSnap {
	t.Helper()
	out := map[string]specFileSnap{}
	err := filepath.Walk(specRoot, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(specRoot, p)
		if rerr != nil {
			return rerr
		}
		out[filepath.ToSlash(rel)] = specFileSnap{info.ModTime(), string(raw)}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 spec 目录失败: %v", err)
	}
	return out
}

func assertSpecUntouched(t *testing.T, before, after map[string]specFileSnap) {
	t.Helper()
	if len(before) == 0 {
		t.Fatal("对照样本为空：spec 目录没被铺设，测试自身失效")
	}
	if len(before) != len(after) {
		t.Fatalf("spec 文件集合变了: %d -> %d", len(before), len(after))
	}
	for rel, b := range before {
		a, ok := after[rel]
		if !ok {
			t.Errorf("spec 文件 %s 消失了", rel)
			continue
		}
		if !b.mod.Equal(a.mod) {
			t.Errorf("spec 文件 %s 的 mtime 变了——spec 目录被写入", rel)
		}
		if b.content != a.content {
			t.Errorf("spec 文件 %s 的内容变了", rel)
		}
	}
}

// assertNoSpecTracked 断言本次运行的 Recorder 没有认领任何 spec 路径：
// 跳过时不得往 `.template-hashes.json` 的所有权边界里塞条目。
func assertNoSpecTracked(t *testing.T, res *InitResult) {
	t.Helper()
	specPrefix := disk.DirWorkflow + "/" + disk.DirSpec
	for path := range res.Recorder.Tracked() {
		if strings.HasPrefix(path, specPrefix) {
			t.Errorf("Recorder 认领了 spec 路径: %s", path)
		}
	}
}

// TestInitSkipsExistingSpecDir 锁定「spec 是用户领地」契约：init 开始前
// `.specrune/spec/` 已存在 → 本次对 spec 零操作（不写文件、不建目录、不认领
// 清单条目），Force 也不例外。重初始化菜单三个动作都走这里覆盖的 InitProject
// 入口，因此无需逐个入口验证。
func TestInitSkipsExistingSpecDir(t *testing.T) {
	root := t.TempDir()
	// 首次 init：spec 照常铺设，这是后续对照的基线（验收项「首次 init」）。
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	specRoot := filepath.Join(root, disk.DirWorkflow, disk.DirSpec)
	before := snapshotSpecFiles(t, specRoot)
	beforeManifest := install.LoadHashes(root)

	// 重跑（非 Force，等同补平台/重设身份走的路径）。
	res, err := InitProject(root, InitParams{Developer: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	assertSpecUntouched(t, before, snapshotSpecFiles(t, specRoot))
	assertNoSpecTracked(t, res)

	// 清单条目数不变（合并语义）。（spec 路径本身按 hashExcludePatterns
	// 的既有契约从不进清单，这里锁的是清单整体不被本次重跑扰动。）
	afterManifest := install.LoadHashes(root)
	if len(afterManifest) != len(beforeManifest) {
		t.Errorf("清单条目数变了: %d -> %d", len(beforeManifest), len(afterManifest))
	}

	found := false
	for _, note := range res.Notes {
		if strings.Contains(note, "已跳过 spec") && strings.Contains(note, "重新铺设") {
			found = true
		}
	}
	if !found {
		t.Errorf("Notes 缺少含恢复方式的 spec 跳过说明: %v", res.Notes)
	}

	// Force 也不例外：覆写脚手架的语义不延伸到用户规范。
	if _, err := InitProject(root, InitParams{Developer: "alice", Force: true}); err != nil {
		t.Fatal(err)
	}
	assertSpecUntouched(t, before, snapshotSpecFiles(t, specRoot))
}

// TestInitSkipsExistingSpecDirMonorepo 锁定 monorepo 分支：spec/<pkg>/ 同样
// 被顶层判据覆盖，重跑 init（含显式 Packages）不改包规范目录。
func TestInitSkipsExistingSpecDirMonorepo(t *testing.T) {
	root := t.TempDir()
	pkgs := map[string]string{"api": "services/api", "web": "apps/web"}
	if _, err := InitProject(root, InitParams{Developer: "alice", Packages: pkgs}); err != nil {
		t.Fatal(err)
	}
	specRoot := filepath.Join(root, disk.DirWorkflow, disk.DirSpec)
	before := snapshotSpecFiles(t, specRoot)

	res, err := InitProject(root, InitParams{Developer: "alice", Packages: pkgs})
	if err != nil {
		t.Fatal(err)
	}
	assertSpecUntouched(t, before, snapshotSpecFiles(t, specRoot))
	assertNoSpecTracked(t, res)
}

// TestInitRecreatesMissingSpecDir 锁定补齐语义：spec 目录缺失（用户删过 /
// 上次中断）但 .specrune 已存在的项目重跑 init，spec 被重新铺设，不报跳过。
func TestInitRecreatesMissingSpecDir(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	specRoot := filepath.Join(root, disk.DirWorkflow, disk.DirSpec)
	if err := os.RemoveAll(specRoot); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"backend/index.md", "frontend/index.md"} {
		if _, err := os.Stat(filepath.Join(specRoot, filepath.FromSlash(rel))); err != nil {
			t.Errorf("spec 缺失时重跑 init 应补铺 %s: %v", rel, err)
		}
	}
	for _, note := range res.Notes {
		if strings.Contains(note, "已跳过 spec") {
			t.Errorf("spec 被重新铺设时不应报跳过: %v", res.Notes)
		}
	}
}

// 本文件锁定 init 重初始化路径的两个行为契约（配套 req:scope#what-is-in-scope 的交互补齐）：
//
//  1. OverwriteDeveloper 只豁免 `.developer` 一个文件的跳过规则；
//  2. `p.Packages` 为空时以 config.yaml 的包声明为准铺各包规范目录，
//     不往仓库根铺单仓规范目录——这是「可重复执行且幂等」的一部分，
//     也是重初始化菜单三个动作的共同前提。

func TestInitOverwriteDeveloperReplacesIdentity(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	devFile := filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper)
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
		if strings.HasSuffix(s, disk.FileDeveloper) {
			found = true
		}
	}
	if !found {
		t.Errorf(".developer 应记入 Skipped，实际 %v", res.Skipped)
	}

	res, err = InitProject(root, InitParams{Developer: "bob", OverwriteDeveloper: true})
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
		if strings.HasSuffix(u, disk.FileDeveloper) {
			found = true
		}
	}
	if !found {
		t.Errorf(".developer 应记入 Updated，实际 %v", res.Updated)
	}

	// req:sessions-memory#record-init-migration：fresh init 不再铺设 workspace 工作区与逐会话记录目录。
	// 记录目录在首次写入时 MkdirAll，workspace 仅作旧仓库历史、由 import 迁移（req:sessions-memory#journal-to-session-conversion）。
	if _, err := os.Stat(filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace)); !os.IsNotExist(err) {
		t.Errorf("fresh init 不该建 workspace 目录（err=%v）", err)
	}
	if _, err := os.Stat(session.SessionRecordsDir(root)); !os.IsNotExist(err) {
		t.Errorf("fresh init 不该预建 sessions 目录（err=%v）", err)
	}
}

func TestInitFallsBackToConfigPackages(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{
		Developer: "alice",
		Packages:  map[string]string{"api": "services/api"},
	}); err != nil {
		t.Fatal(err)
	}

	// 裸跑重 init：不传 Packages。config.yaml 里声明了 api → 各包规范目录
	// 保留；仓库根不得铺出单仓的层目录（那是幂等破坏）。
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, disk.DirWorkflow, disk.DirSpec, "api", "backend", "index.md")); err != nil {
		t.Errorf("config 声明的包规范目录应被保留: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, disk.DirWorkflow, disk.DirSpec, "backend")); err == nil {
		t.Error("重 init 不该在仓库根铺出 spec/backend（单仓目录）")
	}
}

// TestInitForceMergesConfigPreservingUserSections 锁定 `init --force` 对 config.yaml 的
// 合并语义：用户段与自定义键逐字保留，模板缺键补回；同一批里 workflow.md 等模板产物
// 仍然整份覆盖——只有 config.yaml 特殊。
func TestInitForceMergesConfigPreservingUserSections(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(root, disk.DirWorkflow, disk.FileConfig)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	onDisk := strings.Replace(string(raw), "max_journal_lines: 2000\n", "", 1)
	onDisk += "\nexternal_tracker:\n  mode: online\n  type: github\n  owner: acme\n  project: widget\n  token_env: GH_TOKEN\n\nsession_auto_commit: false\n"
	writeFile(t, cfgPath, onDisk)

	// 同一批 --force 里模板产物仍然整份覆盖：只有 config.yaml 特殊。
	wfPath := filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD)
	writeFile(t, wfPath, "user edited workflow\n")

	res, err := InitProject(root, InitParams{Developer: "alice", Force: true})
	if err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(after), onDisk) {
		t.Errorf("config.yaml 的磁盘内容必须逐字保留:\n%s", after)
	}
	for _, want := range []string{"external_tracker:", "session_auto_commit: false", "max_journal_lines: 2000"} {
		if !strings.Contains(string(after), want) {
			t.Errorf("init --force 后 config.yaml 缺少 %q:\n%s", want, after)
		}
	}

	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok || ext.Owner != "acme" || ext.Project != "widget" {
		t.Errorf("LoadConfig 读不出 external_tracker: %+v ok=%v", ext, ok)
	}
	if cfg.SessionAutoCommit() {
		t.Error("session_auto_commit: false 必须被保留")
	}

	if _, ok := res.Recorder.Tracked()[disk.DirWorkflow+"/"+disk.FileConfig]; !ok {
		t.Errorf("合并后必须认领 config.yaml，实际 %v", res.Recorder.Tracked())
	}
	// 基线必须是落盘后的内容，不能留着模板的哈希：留着的话紧接着一次
	// `update` 就会把用户改过的值当成「模板升级」的候选。
	if got := install.LoadHashes(root)[disk.DirWorkflow+"/"+disk.FileConfig]; got != install.ComputeHash(string(after)) {
		t.Errorf("哈希基线应等于落盘内容，got %q want %q", got, install.ComputeHash(string(after)))
	}
	updated := false
	for _, u := range res.Updated {
		if u == disk.DirWorkflow+"/"+disk.FileConfig {
			updated = true
		}
	}
	if !updated {
		t.Errorf("有追加时应记入 Updated，实际 %v", res.Updated)
	}

	wf, err := os.ReadFile(wfPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(wf) != workflow.DefaultWorkflowMD() {
		t.Error("workflow.md 的 --force 覆盖语义不得改变")
	}
}

// TestInitForceLeavesCompleteConfigAlone 锁定第三条分支：模板键已齐时 `--force`
// 不重写 config.yaml（不碰 mtime、不制造 diff），但必须在 Notes 里说明，并且
// 认领哈希基线——否则 update 会把用户改过的内容判成模板升级覆盖。
func TestInitForceLeavesCompleteConfigAlone(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(root, disk.DirWorkflow, disk.FileConfig)
	before, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	rawBefore, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "alice", Force: true})
	if err != nil {
		t.Fatal(err)
	}

	rawAfter, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawAfter) != string(rawBefore) {
		t.Errorf("模板键已齐时不得改写 config.yaml:\n%s", rawAfter)
	}
	after, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("无变化时不应重写文件（mtime 变了）")
	}
	noted := false
	for _, n := range res.Notes {
		if strings.Contains(n, disk.FileConfig) {
			noted = true
		}
	}
	if !noted {
		t.Errorf("无变化也要在 Notes 里说明（--force 会让人以为文件被覆写了），实际 %v", res.Notes)
	}
	for _, u := range res.Updated {
		if u == disk.DirWorkflow+"/"+disk.FileConfig {
			t.Errorf("未改动的文件不应出现在 Updated，实际 %v", res.Updated)
		}
	}
	if _, ok := res.Recorder.Tracked()[disk.DirWorkflow+"/"+disk.FileConfig]; !ok {
		t.Errorf("必须认领 config.yaml 的哈希基线，实际 %v", res.Recorder.Tracked())
	}
}

// TestInitForceKeepsInvalidConfigUntouched 锁定失败语义：config.yaml 无法解析时
// init --force 报错指向该文件，且原文件一个字节都不动。
func TestInitForceKeepsInvalidConfigUntouched(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(root, disk.DirWorkflow, disk.FileConfig)
	bad := "session_commit_message: \"x\"\ngarbage line without colon\n"
	writeFile(t, cfgPath, bad)

	_, err := InitProject(root, InitParams{Developer: "alice", Force: true})
	if err == nil {
		t.Fatal("坏 config.yaml 上 init --force 必须报错")
	}
	if !strings.Contains(err.Error(), disk.FileConfig) {
		t.Fatalf("错误应指向 config.yaml，实际: %v", err)
	}
	after, rerr := os.ReadFile(cfgPath)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(after) != bad {
		t.Errorf("报错时原文件必须逐字不变:\n%s", after)
	}
}
