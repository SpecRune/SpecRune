package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/dshplatform"
)

// newDshTestEnv 建一个临时仓库根 + 临时 HOME，返回两者。
//
// HOME 必须换掉：profile patch 在家目录，测试往真实 ~/.dsh 读写是事故。
// Windows 上 os.UserHomeDir 只认 USERPROFILE，两个都要设。
func newDshTestEnv(t *testing.T) (repoRoot, home string) {
	t.Helper()
	repoRoot = t.TempDir()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_PROFILE", "")
	// DSH 会把 DSH_HOME 导出进会话 shell（在 DSH 里跑 go test 时环境带着
	// 真实值），不清掉的话清理会落进开发机真实的 DSH 领地。
	t.Setenv("DSH_HOME", "")
	return repoRoot, home
}

func dshProfilePathFor(home string) string {
	return filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
}

// dshLegacyBlock 返回旧版 init --dsh 写入的 managed 块形态。
func dshLegacyBlock() string {
	return dshBlockStart + "\n" +
		"- insert:\n" +
		"    - id: specrune\n      name: \"/old/home/.dsh/specrune/plugin.js\"\n      config: {}\n" +
		dshBlockEnd + "\n"
}

// seedDshLegacyProfile 在临时 HOME 下写一份带旧 managed 块的 profile patch。
func seedDshLegacyProfile(t *testing.T, home, content string) string {
	t.Helper()
	path := dshProfilePathFor(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// seedDshNeutralDir 铺一份旧版机器级中立目录（plugin.js + agents）。
func seedDshNeutralDir(t *testing.T, home string) string {
	t.Helper()
	neutral := filepath.Join(home, ".dsh", "specrune")
	files := map[string]string{"plugin.js": dshplatform.PluginSource()}
	for _, agent := range dshplatform.Agents() {
		files["agents/"+agent.Name] = agent.Content
	}
	for rel, content := range files {
		abs := filepath.Join(neutral, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return neutral
}

// seedLegacyProjectDsh 在项目里铺一份旧形态的 .dsh/（平台迁出前的落位）。
func seedLegacyProjectDsh(t *testing.T, repoRoot string, mutate bool) {
	t.Helper()
	files := map[string]string{
		dshplatform.PluginRelPath: dshplatform.PluginSource(),
	}
	for _, agent := range dshplatform.Agents() {
		files[dshplatform.AgentDir+"/"+agent.Name] = agent.Content
	}
	for rel, content := range files {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if mutate && rel == dshplatform.PluginRelPath {
			content = "// user edited legacy copy"
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDshPlatformInstallDeprecated：安装路径已下线——registry 的 Install 返回
// 明确弃用错误，且磁盘零改动。
func TestDshPlatformInstallDeprecated(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	res, err := (dshPlatform{}).Install(repoRoot, false, NewWriteRecorder())
	if err == nil {
		t.Fatal("dshPlatform.Install 应返回弃用错误")
	}
	if !strings.Contains(err.Error(), "npx specrune-dsh install") {
		t.Fatalf("错误应给出安装指引，实际：%v", err)
	}
	if res != nil {
		t.Fatalf("弃用路径不应返回安装结果，实际 %+v", res)
	}
	if _, serr := os.Stat(filepath.Join(home, ".dsh")); !os.IsNotExist(serr) {
		t.Fatal("弃用路径不得写 ~/.dsh")
	}
	if entries, rerr := os.ReadDir(repoRoot); rerr != nil || len(entries) != 0 {
		t.Fatalf("弃用路径不得写项目文件，实际 %v（%v）", entries, rerr)
	}
}

// TestScrubDshProfile：删块即卸载——块外保留；只剩注释时 FullyEmpty。
func TestScrubDshProfile(t *testing.T) {
	withUser := "- id: mine\n  name: \"x\"\n" + dshLegacyBlock()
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

	ours := "# Your patch layer for this dsh profile.\n" + dshLegacyBlock()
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

// TestDshHomeEnvOverride：DSH_HOME 本身就是数据根（整体替换 ~/.dsh，不是
// 再叠一层 .dsh）。清理路径必须跟着 dsh 实际在用的根走。
func TestDshHomeEnvOverride(t *testing.T) {
	_, home := newDshTestEnv(t)
	root := t.TempDir()
	t.Setenv("DSH_HOME", root)
	if want := filepath.Join(root, "profiles", "desktop", "cordis.patch.yml"); DshProfilePath() != want {
		t.Fatalf("DshProfilePath() = %s, want %s", DshProfilePath(), want)
	}
	files := HomeManagedFiles()
	if len(files) != 2 {
		t.Fatalf("HomeManagedFiles = %d 条，想要 2 条", len(files))
	}
	if files[1].AbsPath != filepath.Join(root, "specrune") {
		t.Fatalf("中立目录应落在 DSH_HOME/specrune，实际 %s", files[1].AbsPath)
	}
	if strings.HasPrefix(files[1].AbsPath, filepath.Join(home, ".dsh")) {
		t.Fatal("DSH_HOME 语义下不应再往 HOME 叠 .dsh 目录")
	}
}

// TestHomeManagedFilesOnlyDsh：能力接口的分发面——注册表里只有 dsh 申报
// 家目录受管文件（变异性守护：删掉 dsh 的 HomeManagedFiles 实现，此测试红）。
func TestHomeManagedFilesOnlyDsh(t *testing.T) {
	_, home := newDshTestEnv(t)
	files := HomeManagedFiles()
	if len(files) != 2 {
		t.Fatalf("HomeManagedFiles = %d 条，想要恰 2 条（dsh profile + 中立目录）： %+v", len(files), files)
	}
	profile, neutral := files[0], files[1]
	if !strings.HasSuffix(profile.AbsPath, filepath.Join(".dsh", "profiles", "desktop", "cordis.patch.yml")) {
		t.Errorf("第一条 AbsPath 应指向默认 profile 的 patch 文件，实际 %s", profile.AbsPath)
	}
	if profile.Scrub == nil || profile.WholeDir || profile.Reason == "" {
		t.Errorf("profile 条目应走 Scrub 且非 WholeDir：%+v", profile)
	}
	if neutral.AbsPath != filepath.Join(home, ".dsh", "specrune") {
		t.Errorf("第二条 AbsPath 应指向中立目录，实际 %s", neutral.AbsPath)
	}
	if !neutral.WholeDir || neutral.Scrub != nil || neutral.Reason == "" {
		t.Errorf("中立目录条目应为 WholeDir 且无 Scrub：%+v", neutral)
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "~/") {
			t.Errorf("展示路径应是 ~/ 前缀形态，实际 %s", f.Path)
		}
	}
}

// TestScrubHomeManagedFilesWiresProfile：旧卸载链路端到端——擦掉 managed
// 块、块外用户内容**逐字**保留。
func TestScrubHomeManagedFilesWiresProfile(t *testing.T) {
	_, home := newDshTestEnv(t)
	userEntry := "- id: mine\n  name: \"my-own-loader\"\n"
	profile := seedDshLegacyProfile(t, home, userEntry+dshLegacyBlock())
	seedDshNeutralDir(t, home)

	done, failed := ScrubHomeManagedFiles()
	if len(failed) != 0 {
		t.Fatalf("不应有失败条目：%v", failed)
	}
	if len(done) != 2 {
		t.Fatalf("应执行 2 条家目录擦除（profile 块 + 中立目录），实际 %+v", done)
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

	// 幂等：再跑一遍无事可做（用户条目原样，无块无目录可删）。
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
	_, home := newDshTestEnv(t)
	profile := seedDshLegacyProfile(t, home, "# Your patch layer for this dsh profile.\n"+dshLegacyBlock())
	seedDshNeutralDir(t, home)
	if got, rf := ScrubHomeManagedFiles(); len(got) != 2 || len(rf) != 0 {
		t.Fatalf("应执行 2 条家目录擦除，实际 %+v（失败 %v）", got, rf)
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatal("只剩注释/空行的 profile 应被整个删除（FullyEmpty 语义）")
	}
}

// TestScrubHomeManagedFilesRemovesNeutralDir：旧中立目录随卸载整目录删除。
func TestScrubHomeManagedFilesRemovesNeutralDir(t *testing.T) {
	_, home := newDshTestEnv(t)
	neutral := seedDshNeutralDir(t, home)
	done, failed := ScrubHomeManagedFiles()
	if len(failed) != 0 {
		t.Fatalf("不应有失败条目：%v", failed)
	}
	sawDir := false
	for _, d := range done {
		if d.AbsPath == neutral {
			sawDir = true
		}
	}
	if !sawDir {
		t.Fatalf("中立目录删除未进 done 清单：%+v", done)
	}
	if _, err := os.Stat(neutral); !os.IsNotExist(err) {
		t.Fatal("中立目录应被整目录删除")
	}
	// ~/.dsh 本身（宿主领地）不删。
	if _, err := os.Stat(filepath.Join(home, ".dsh")); err != nil {
		t.Fatalf("~/.dsh 本身不应被删: %v", err)
	}
}

// TestDshLegacyManifestKeysStillClaimed：弃用窗口内 Templates 仍认领存量
// 项目内的旧 .dsh/ 键——否则 prune 会把这些键当孤儿剪掉，uninstall 失去
// 删除授权，旧文件永远留在项目里。
func TestDshLegacyManifestKeysStillClaimed(t *testing.T) {
	repoRoot, _ := newDshTestEnv(t)
	legacyKeys := []string{dshplatform.PluginRelPath}
	for _, agent := range dshplatform.Agents() {
		legacyKeys = append(legacyKeys, dshplatform.AgentDir+"/"+agent.Name)
	}
	seedLegacyProjectDsh(t, repoRoot, false)
	hashes := TemplateHashes{}
	for _, k := range legacyKeys {
		hashes[k] = "stale"
	}
	if err := SaveHashes(repoRoot, hashes); err != nil {
		t.Fatal(err)
	}
	if !ConfiguredPlatforms(repoRoot)["dsh"] {
		t.Fatal("存量清单键在时 dsh 应被视为已装配（uninstall/prune 认领链）")
	}
	set := UpdateTemplateSet(repoRoot)
	for _, k := range legacyKeys {
		if _, ok := set[k]; !ok {
			t.Fatalf("未迁移项目的模板集缺少存量键 %s（prune 会误剪、uninstall 漏删）", k)
		}
	}
}
