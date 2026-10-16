package trellis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis/dshplatform"
)

// newDshTestEnv 建一个临时仓库根 + 临时 HOME，返回两者。
//
// HOME 必须换掉：profile patch 写在家目录，测试往真实 ~/.dsh 写是事故。
func newDshTestEnv(t *testing.T) (repoRoot, home string) {
	t.Helper()
	repoRoot = t.TempDir()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_PROFILE", "")
	return repoRoot, home
}

func dshInstalledRels(t *testing.T, repoRoot string) map[string]string {
	t.Helper()
	out := map[string]string{}
	rel := ".dsh/plugin.js"
	raw, err := os.ReadFile(filepath.Join(repoRoot, rel))
	if err == nil {
		out[rel] = string(raw)
	}
	entries, err := os.ReadDir(filepath.Join(repoRoot, ".dsh", "agents"))
	if err == nil {
		for _, e := range entries {
			raw, rerr := os.ReadFile(filepath.Join(repoRoot, ".dsh", "agents", e.Name()))
			if rerr == nil {
				out[".dsh/agents/"+e.Name()] = string(raw)
			}
		}
	}
	return out
}

// TestDshInstallCleanDir：干净目录首装——项目内四件 + profile patch 建块。
func TestDshInstallCleanDir(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	rec := NewWriteRecorder()
	res, err := InstallDshPlatform(repoRoot, false, rec)
	if err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	files := dshInstalledRels(t, repoRoot)
	want := []string{".dsh/plugin.js", ".dsh/agents/specrune-check.md", ".dsh/agents/specrune-implement.md", ".dsh/agents/specrune-research.md"}
	if len(files) != len(want) {
		t.Fatalf("落盘文件 = %v，想要恰好 %v", dshRelKeys(files), want)
	}
	for _, w := range want {
		if _, ok := files[w]; !ok {
			t.Fatalf("缺少落盘文件 %s（实际 %v）", w, dshRelKeys(files))
		}
	}
	if len(res.Created) != len(want) {
		t.Fatalf("Created = %v，想要 %d 条", res.Created, len(want))
	}
	// 插件逐字节等于嵌入资产（canonical 源）。
	if files[".dsh/plugin.js"] != dshplatform.PluginSource() {
		t.Fatal("plugin.js 与嵌入资产不一致")
	}
	// profile patch：新建，含 managed 块与本项目绝对路径。
	profile := filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
	raw, err := os.ReadFile(profile)
	if err != nil {
		t.Fatalf("profile patch 未创建: %v", err)
	}
	if !strings.Contains(string(raw), dshBlockStart) || !strings.Contains(string(raw), dshBlockEnd) {
		t.Fatal("profile patch 缺 managed 块标记")
	}
	if !strings.Contains(string(raw), filepath.Join(repoRoot, ".dsh", "plugin.js")) {
		t.Fatal("profile patch 未挂本项目绝对路径")
	}
}

// TestDshInstallIdempotent：重跑——项目内文件全跳过、profile 字节不变。
func TestDshInstallIdempotent(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	rec := NewWriteRecorder()
	if _, err := InstallDshPlatform(repoRoot, false, rec); err != nil {
		t.Fatalf("首装: %v", err)
	}
	profile := filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
	before, _ := os.ReadFile(profile)

	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("重跑: %v", err)
	}
	if len(res.Created) != 0 || len(res.Updated) != 0 || len(res.Skipped) != 4 {
		t.Fatalf("重跑结果 Created=%v Updated=%v Skipped=%v，想要全 Skipped", res.Created, res.Updated, res.Skipped)
	}
	after, _ := os.ReadFile(profile)
	if string(before) != string(after) {
		t.Fatal("重跑后 profile patch 发生变化（幂等被破坏）")
	}
}

// TestDshInstallRecognizesExistingBlock：已有手工块（标记行一致、注释不同）
// 被认领并整体替换，块外内容一字不动。
func TestDshInstallRecognizesExistingBlock(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	profile := filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
	if err := os.MkdirAll(filepath.Dir(profile), 0o755); err != nil {
		t.Fatal(err)
	}
	manual := dshDefaultProfileHeader + "\n" +
		dshBlockStart + "\n# 旧版手工块注释\n- insert:\n    - id: specrune\n      name: \"/old/path/.dsh/plugin.js\"\n      config: {}\n" +
		dshBlockEnd + "\n\n- id: ui-settings-general\n  name: \"@deepseek-ai/dsh-client-ui-settings-general\"\n  config: {}\n"
	if err := os.WriteFile(profile, []byte(manual), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("安装: %v", err)
	}
	after, _ := os.ReadFile(profile)
	s := string(after)
	if strings.Contains(s, "/old/path") || strings.Contains(s, "旧版手工块注释") {
		t.Fatal("旧块未被整体替换")
	}
	if !strings.Contains(s, filepath.Join(repoRoot, ".dsh", "plugin.js")) {
		t.Fatal("新块未挂本项目路径")
	}
	// 块外用户条目保留。
	if !strings.Contains(s, "ui-settings-general") {
		t.Fatal("块外用户条目被改动")
	}
	if strings.Count(s, dshBlockStart) != 1 {
		t.Fatal("出现了多个 managed 块")
	}
}

// TestDshInstallModifiedFileNotReclaimed：用户改过的项目文件不覆盖、不认领。
func TestDshInstallModifiedFileNotReclaimed(t *testing.T) {
	repoRoot, _ := newDshTestEnv(t)
	target := filepath.Join(repoRoot, ".dsh", "plugin.js")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("// user edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := NewWriteRecorder()
	res, err := InstallDshPlatform(repoRoot, false, rec)
	if err != nil {
		t.Fatalf("安装: %v", err)
	}
	raw, _ := os.ReadFile(target)
	if string(raw) != "// user edited" {
		t.Fatal("用户改过的文件被覆盖")
	}
	if len(res.Skipped) != 1 || res.Skipped[0] != ".dsh/plugin.js" {
		t.Fatalf("Skipped = %v，想要仅 .dsh/plugin.js", res.Skipped)
	}
	if len(res.Created) != 3 {
		t.Fatalf("Created = %v，想要 3 条 agents", res.Created)
	}
}

// TestScrubDshProfile：删块即卸载——块外保留；只剩注释时 FullyEmpty。
func TestScrubDshProfile(t *testing.T) {
	withUser := dshDefaultProfileHeader + "\n" + dshBlockStart + "\n- insert: []\n" + dshBlockEnd + "\n\n- id: mine\n  name: \"x\"\n"
	res := ScrubDshProfile(withUser)
	if res.FullyEmpty {
		t.Fatal("还有用户条目却判 FullyEmpty")
	}
	if !strings.Contains(res.Content, "- id: mine") {
		t.Fatal("块外用户条目被删")
	}
	if strings.Contains(res.Content, dshBlockStart) {
		t.Fatal("managed 块未删净")
	}

	ours := dshDefaultProfileHeader + "\n" + dshBlockStart + "\n- insert: []\n" + dshBlockEnd + "\n"
	if res := ScrubDshProfile(ours); !res.FullyEmpty {
		t.Fatalf("只剩注释与空行应判 FullyEmpty，得到 %q", res.Content)
	}
	// 残块（只有首标记）：不动。
	broken := dshBlockStart + "\n- id: mine\n"
	if res := ScrubDshProfile(broken); res.Content != broken || res.FullyEmpty {
		t.Fatal("残块应原样返回")
	}
}

// TestDshProfileEnvOverride：DSH_PROFILE 覆盖默认 profile 名。
func TestDshProfileEnvOverride(t *testing.T) {
	_, home := newDshTestEnv(t)
	t.Setenv("DSH_PROFILE", "web")
	want := filepath.Join(home, ".dsh", "profiles", "web", "cordis.patch.yml")
	if got := DshProfilePath(); got != want {
		t.Fatalf("DshProfilePath() = %s, want %s", got, want)
	}
}

// TestHomeManagedFilesOnlyDsh：能力接口的分发面——注册表里只有 dsh 申报
// 家目录受管文件（变异性守护：删掉 dsh 的 HomeManagedFiles 实现，此测试红；
// 别的平台误实现它，此测试也红——能力面是单实现者的契约）。
func TestHomeManagedFilesOnlyDsh(t *testing.T) {
	files := HomeManagedFiles()
	if len(files) != 1 {
		t.Fatalf("HomeManagedFiles = %d 条，想要恰 1 条（dsh profile）： %+v", len(files), files)
	}
	f := files[0]
	if !strings.HasSuffix(f.AbsPath, filepath.Join(".dsh", "profiles", "desktop", "cordis.patch.yml")) {
		t.Errorf("AbsPath 应指向默认 profile 的 patch 文件，实际 %s", f.AbsPath)
	}
	if !strings.HasPrefix(f.Path, "~/") {
		t.Errorf("展示路径应是 ~/ 前缀形态，实际 %s", f.Path)
	}
	if f.Scrub == nil || f.Reason == "" {
		t.Errorf("Scrub 与 Reason 必须完整： %+v", f)
	}
}

// TestScrubHomeManagedFilesWiresProfile：卸载链路端到端（10-16 验收项）——
// 装块 → ScrubHomeManagedFiles → 受管块消失、块外用户内容**逐字**保留。
func TestScrubHomeManagedFilesWiresProfile(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	profile := filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")

	// 在块**之前**注入一段用户自有条目：擦除后必须逐字保留。
	userEntry := "- id: mine\n  name: \"my-own-loader\"\n"
	raw, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	if werr := os.WriteFile(profile, []byte(userEntry+string(raw)), 0o644); werr != nil {
		t.Fatal(werr)
	}

	done, failed := ScrubHomeManagedFiles()
	if len(failed) != 0 {
		t.Fatalf("不应有失败条目：%v", failed)
	}
	if len(done) != 1 {
		t.Fatalf("应执行 1 条家目录擦除，实际 %+v", done)
	}
	after, err := os.ReadFile(profile)
	if err != nil {
		t.Fatalf("profile 文件不应被整体删除（还有用户条目）: %v", err)
	}
	if !strings.HasPrefix(string(after), userEntry) {
		t.Fatalf("块外用户条目未逐字保留：\n%q", string(after))
	}
	if strings.Contains(string(after), dshBlockStart) || strings.Contains(string(after), dshBlockEnd) {
		t.Fatalf("managed 块未删净：\n%q", string(after))
	}

	// 幂等：再跑一遍无事可做（用户条目原样，无块可删）。
	if re, rf := ScrubHomeManagedFiles(); len(re) != 0 || len(rf) != 0 {
		t.Fatalf("无块时再次擦除应为空操作，实际 %+v", re)
	}
	after2, _ := os.ReadFile(profile)
	if string(after2) != string(after) {
		t.Fatal("第二次擦除动了用户内容")
	}
}

// TestScrubHomeManagedFilesRemovesEmptyProfile：块删完后只剩注释与空行
// （FullyEmpty 语义）——整个文件删掉，不残留只有头注释的空配置。
func TestScrubHomeManagedFilesRemovesEmptyProfile(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	profile := filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
	if got, rf := ScrubHomeManagedFiles(); len(got) != 1 || len(rf) != 0 {
		t.Fatal("应执行 1 条家目录擦除")
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatal("只剩注释/空行的 profile 应被整个删除（FullyEmpty 语义）")
	}
}

func dshRelKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
