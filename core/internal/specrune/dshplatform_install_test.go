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
// HOME 必须换掉：中立目录与 profile patch 都写在家目录，测试往真实
// ~/.dsh 写是事故。Windows 上 os.UserHomeDir 只认 USERPROFILE，两个都要设。
func newDshTestEnv(t *testing.T) (repoRoot, home string) {
	t.Helper()
	repoRoot = t.TempDir()
	home = t.TempDir()
	t.Setenv("HOME", home)
	// Windows 上 os.UserHomeDir 只认 USERPROFILE；不设它，沙箱会被忽略，
	// 中立目录与 profile patch 会落到开发者真实的 ~/.dsh 下。
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_PROFILE", "")
	// DSH 会把 DSH_HOME 导出进会话 shell（在 DSH 里跑 go test 时环境带着
	// 真实值），不清掉的话中立目录会落进开发机真实的 DSH 领地。
	t.Setenv("DSH_HOME", "")
	// PATH 收紧到系统目录：排除 /opt/homebrew/bin 上的 pnpm（corepack shim
	// 会解析到 native 变体并在无 stdin 环境挂死，pnpm 12.9.1 实录）。link
	// 步骤据此走 LookPath 失败的 Notes 分支——本测试面只验中立目录与
	// patch，pnpm 环节从不真测。
	t.Setenv("PATH", "/usr/bin:/bin")
	return repoRoot, home
}

// dshNeutralRels 读中立目录里实际落盘的文件（目录内相对路径 → 内容）。
func dshNeutralRels(t *testing.T, home string) map[string]string {
	t.Helper()
	out := map[string]string{}
	root := filepath.Join(home, ".dsh", "specrune")
	if raw, err := os.ReadFile(filepath.Join(root, "plugin.js")); err == nil {
		out["plugin.js"] = string(raw)
	}
	// plugin.js 的 fork 自有模块：与 plugin.js 同目录，缺了 import 就断。
	for _, name := range []string{"locate.js", "panel_follow.js"} {
		if raw, rerr := os.ReadFile(filepath.Join(root, name)); rerr == nil {
			out[name] = string(raw)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "agents"))
	if err == nil {
		for _, e := range entries {
			if raw, rerr := os.ReadFile(filepath.Join(root, "agents", e.Name())); rerr == nil {
				out["agents/"+e.Name()] = string(raw)
			}
		}
	}
	// 根 package.json：plugin manager 的插件名/描述来源（与 plugin.js 同级）。
	if raw, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil {
		out["package.json"] = string(raw)
	}
	// 宿主桥 locale 词条：插件列表的本地化标题/描述来源。
	if entries, err := os.ReadDir(filepath.Join(root, "locale")); err == nil {
		for _, e := range entries {
			if raw, rerr := os.ReadFile(filepath.Join(root, "locale", e.Name())); rerr == nil {
				out["locale/"+e.Name()] = string(raw)
			}
		}
	}
	// 面板是嵌套包（package.json + lib/），递归收进相对路径表。
	_ = filepath.WalkDir(filepath.Join(root, "panel"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if raw, rerr := os.ReadFile(p); rerr == nil {
			rel, _ := filepath.Rel(root, p)
			out[filepath.ToSlash(rel)] = string(raw)
		}
		return nil
	})
	return out
}

// seedLegacyProjectDsh 在项目里铺一份旧形态的 .dsh/（中立化前的落位）。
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

func dshProfilePathFor(home string) string {
	return filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
}

// TestDshInstallCleanDir：干净目录首装——中立目录四件落位，项目内无 .dsh/，
// profile 建块并指向中立路径（design D1/D2）。
func TestDshInstallCleanDir(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	files := dshNeutralRels(t, home)
	want := []string{"plugin.js", "locate.js", "panel_follow.js", "agents/specrune-check.md", "agents/specrune-implement.md", "agents/specrune-research.md", "package.json", "locale/en.json", "locale/zh.json", "panel/lib/client.js", "panel/lib/index.js", "panel/locale/en.json", "panel/locale/zh.json", "panel/package.json"}
	for _, w := range want {
		if _, ok := files[w]; !ok {
			t.Fatalf("中立目录缺少 %s（实际 %v）", w, dshRelKeys(files))
		}
	}
	if len(files) != len(want) {
		t.Fatalf("中立目录文件 = %v，想要恰好 %v", dshRelKeys(files), want)
	}
	if len(res.Created) != len(want) {
		t.Fatalf("Created = %v，想要 %d 条", res.Created, len(want))
	}
	if files["plugin.js"] != dshplatform.PluginSource() {
		t.Fatal("plugin.js 与嵌入资产不一致")
	}
	// 项目足迹为零：.dsh/ 不该出现。
	if _, err := os.Stat(filepath.Join(repoRoot, ".dsh")); !os.IsNotExist(err) {
		t.Fatal("新装不应写项目内 .dsh/")
	}
	// profile patch：新建，含 managed 块与中立绝对路径。
	raw, err := os.ReadFile(dshProfilePathFor(home))
	if err != nil {
		t.Fatalf("profile patch 未创建: %v", err)
	}
	if !strings.Contains(string(raw), dshBlockStart) || !strings.Contains(string(raw), dshBlockEnd) {
		t.Fatal("profile patch 缺 managed 块标记")
	}
	if !strings.Contains(string(raw), `name: "specrune-dsh-host"`) {
		t.Fatal("profile patch 未挂中立目录绝对路径")
	}
	if strings.Contains(string(raw), repoRoot) {
		t.Fatal("profile patch 不应再含项目路径（指针与项目解耦）")
	}
}

// TestDshInstallIdempotent：重跑——中立目录全跳过、profile 字节不变。
func TestDshInstallIdempotent(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("首装: %v", err)
	}
	profile := dshProfilePathFor(home)
	before, _ := os.ReadFile(profile)

	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("重跑: %v", err)
	}
	if len(res.Created) != 0 || len(res.Updated) != 0 || len(res.Skipped) != 14 {
		t.Fatalf("重跑结果 Created=%v Updated=%v Skipped=%v，想要全 Skipped", res.Created, res.Updated, res.Skipped)
	}
	after, _ := os.ReadFile(profile)
	if string(before) != string(after) {
		t.Fatal("重跑后 profile patch 发生变化（幂等被破坏）")
	}
}

// TestDshInstallNeutralUserEditPreserved：用户改过中立目录文件——不覆盖、
// 点名告警（不覆盖用户改动的既有纪律延伸到家目录）。
func TestDshInstallNeutralUserEditPreserved(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("首装: %v", err)
	}
	target := filepath.Join(home, ".dsh", "specrune", "plugin.js")
	if err := os.WriteFile(target, []byte("// user edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("重跑: %v", err)
	}
	raw, _ := os.ReadFile(target)
	if string(raw) != "// user edited" {
		t.Fatal("用户改过的中立文件被覆盖")
	}
	warned := false
	for _, n := range res.Notes {
		if strings.Contains(n, "保留被改过") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("未对被改文件出告警注记：%v", res.Notes)
	}
}

// TestDshInstallRecognizesExistingBlock：已有手工块（标记行一致、注释不同）
// 被认领并整体替换，块外内容一字不动。
func TestDshInstallRecognizesExistingBlock(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	profile := dshProfilePathFor(home)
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
	if !strings.Contains(s, `name: "specrune-dsh-host"`) {
		t.Fatal("新块未挂中立路径")
	}
	// 块外用户条目保留。
	if !strings.Contains(s, "ui-settings-general") {
		t.Fatal("块外用户条目被改动")
	}
	if strings.Count(s, dshBlockStart) != 1 {
		t.Fatal("出现了多个 managed 块")
	}
}

// TestDshInstallLegacyMigrationMatching：存量项目 .dsh/ 内容一致——清理
// + 清单键摘除 + 空目录收走 + profile 重指中立路径（design D2）。
func TestDshInstallLegacyMigrationMatching(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	seedLegacyProjectDsh(t, repoRoot, false)
	// 旧形态清单：项目内 .dsh/ 四件的授权条目。
	hashes := TemplateHashes{}
	for rel := range map[string]string{
		dshplatform.PluginRelPath: "",
	} {
		hashes[rel] = "stale"
	}
	for _, agent := range dshplatform.Agents() {
		hashes[dshplatform.AgentDir+"/"+agent.Name] = "stale"
	}
	if err := SaveHashes(repoRoot, hashes); err != nil {
		t.Fatal(err)
	}

	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	// 项目内四件全被清理。
	for _, rel := range []string{dshplatform.PluginRelPath, dshplatform.AgentDir + "/specrune-check.md"} {
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("存量 %s 未被清理", rel)
		}
	}
	// 清单键摘除（留着 update 会把文件铺回来）。
	if after := LoadHashes(repoRoot); len(after) != 0 {
		t.Fatalf("清单应已清空 dsh 键，实际 %v", after)
	}
	// 注记报告了清理动作。
	noted := false
	for _, n := range res.Notes {
		if strings.Contains(n, "已清理存量") {
			noted = true
		}
	}
	if !noted {
		t.Fatalf("未报告迁移清理：%v", res.Notes)
	}
	// profile 指中立路径。
	raw, _ := os.ReadFile(dshProfilePathFor(home))
	if !strings.Contains(string(raw), `name: "specrune-dsh-host"`) {
		t.Fatal("profile 未重指中立路径")
	}
	// 中立目录就位。
	if files := dshNeutralRels(t, home); len(files) != 14 {
		t.Fatalf("中立目录应十四件，实际 %v", dshRelKeys(files))
	}
}

// TestDshMissingHintFollowsDshHome：提示文案跟着 dshBaseDir 走——DSH_HOME 指到
// 不存在的路径时，文案带出的是那个路径，不是写死的 ~/.dsh。
func TestDshMissingHintFollowsDshHome(t *testing.T) {
	repoRoot, _ := newDshTestEnv(t)
	typo := filepath.Join(t.TempDir(), "typo-home") // 不存在
	t.Setenv("DSH_HOME", typo)
	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	hinted := false
	for _, n := range res.Notes {
		if strings.Contains(n, "未检测到 "+typo) {
			hinted = true
		}
		if strings.Contains(n, "未检测到 ~/.dsh") {
			t.Fatalf("DSH_HOME 场景不该点名 ~/.dsh：%v", res.Notes)
		}
	}
	if !hinted {
		t.Fatalf("应点名 DSH_HOME 路径，Notes=%v", res.Notes)
	}
}

// TestDshInstallLegacyMigrationModified：存量被改——保留文件 + 告警 + 重指；
// 清单键同样摘除（文件不再归我们管）。
func TestDshInstallLegacyMigrationModified(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	seedLegacyProjectDsh(t, repoRoot, true)
	if err := SaveHashes(repoRoot, TemplateHashes{dshplatform.PluginRelPath: "stale"}); err != nil {
		t.Fatal(err)
	}

	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	target := filepath.Join(repoRoot, ".dsh", "plugin.js")
	raw, rerr := os.ReadFile(target)
	if rerr != nil || string(raw) != "// user edited legacy copy" {
		t.Fatal("被改过的存量文件应保留原样")
	}
	warned := false
	for _, n := range res.Notes {
		if strings.Contains(n, "保留被改过的") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("未对被改存量出告警：%v", res.Notes)
	}
	if after := LoadHashes(repoRoot); len(after) != 0 {
		t.Fatalf("被改存量的清单键也应摘除，实际 %v", after)
	}
	profile, _ := os.ReadFile(dshProfilePathFor(home))
	if !strings.Contains(string(profile), `name: "specrune-dsh-host"`) {
		t.Fatal("profile 未重指中立路径")
	}
}

// TestDshInstallMissingDshHomeHint：~/.dsh 缺失——一行提示（非闸门），
// 配置照写（design D3）。
func TestDshInstallMissingDshHomeHint(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	// home 是全新 TempDir：里面没有 .dsh。
	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	hinted := false
	for _, n := range res.Notes {
		if strings.Contains(n, "未检测到 ~/.dsh") {
			hinted = true
		}
	}
	if !hinted {
		t.Fatalf("缺 ~/.dsh 时应有一行提示，Notes=%v", res.Notes)
	}
	if files := dshNeutralRels(t, home); len(files) != 14 {
		t.Fatalf("提示不闸门：中立目录应照写十四件，实际 %v", dshRelKeys(files))
	}
	if _, err := os.Stat(dshProfilePathFor(home)); err != nil {
		t.Fatal("profile patch 应照写")
	}
}

// TestDshLegacyManifestKeySemantics：钉住存量清单键的两端语义（10-16 注记 1/2）：
//
//   - 迁移摘键后，update 不再认领 dsh——ConfiguredPlatforms 掉出 dsh，
//     UpdateTemplateSet 不含 .dsh/ 键，已迁走的文件不会被当 New 铺回项目；
//   - 未迁移的存量项目（清单键还在），Templates 保留的历史落位仍被认领——
//     UpdateTemplateSet 含 .dsh/ 键，prune 不会把这些键当孤儿剪掉，
//     uninstall 的 unlink 授权因此不丢。
func TestDshLegacyManifestKeySemantics(t *testing.T) {
	repoRoot, _ := newDshTestEnv(t)
	legacyKeys := []string{dshplatform.PluginRelPath}
	for _, agent := range dshplatform.Agents() {
		legacyKeys = append(legacyKeys, dshplatform.AgentDir+"/"+agent.Name)
	}

	// 未迁移：文件 + 清单键都在（迁移的摘键循环只认磁盘上存在的文件，
	// 只铺键不铺文件属于「用户手工删过文件」的另一语义——update 按 New
	// 铺回，与所有平台一致，不在本测试范围）。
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

	// 迁移：摘键后 → update 不再铺回。
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	if ConfiguredPlatforms(repoRoot)["dsh"] {
		t.Fatal("迁移摘键后 dsh 不应再被视为已装配（update 会把文件铺回项目）")
	}
	for k := range UpdateTemplateSet(repoRoot) {
		if strings.HasPrefix(k, dshplatform.PlatformDir+"/") {
			t.Fatalf("迁移后模板集不应再含 .dsh/ 键，实际有 %s", k)
		}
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

// TestScrubHomeManagedFilesWiresProfile：卸载链路端到端（10-16 验收项）——
// 装块 → ScrubHomeManagedFiles → 受管块消失、块外用户内容**逐字**保留。
func TestScrubHomeManagedFilesWiresProfile(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	profile := dshProfilePathFor(home)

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
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	profile := dshProfilePathFor(home)
	if got, rf := ScrubHomeManagedFiles(); len(got) != 2 || len(rf) != 0 {
		t.Fatal("应执行 2 条家目录擦除")
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatal("只剩注释/空行的 profile 应被整个删除（FullyEmpty 语义）")
	}
}

// TestScrubHomeManagedFilesRemovesNeutralDir：中立目录随卸载整目录删除
// （PRD R5：Scrub 后 ~/.dsh/specrune/ 整目录可删）。
func TestScrubHomeManagedFilesRemovesNeutralDir(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	neutral := filepath.Join(home, ".dsh", "specrune")
	if _, err := os.Stat(neutral); err != nil {
		t.Fatalf("前置：中立目录应存在: %v", err)
	}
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

func dshRelKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestDshHomeEnvOverride：DSH_HOME 本身就是数据根（dsh-home-paths 语义，
// 整体替换 ~/.dsh，不是再叠一层 .dsh）。DSH 把 DSH_HOME 导出到会话 shell，
// 在 DSH 会话里跑 init --dsh 时装配必须跟着 dsh 实际在用的根走，否则装进
// 另一个 home 的插件永远不加载。
func TestDshHomeEnvOverride(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	root := t.TempDir()
	t.Setenv("DSH_HOME", root)
	if want := filepath.Join(root, "profiles", "desktop", "cordis.patch.yml"); DshProfilePath() != want {
		t.Fatalf("DshProfilePath() = %s, want %s", DshProfilePath(), want)
	}
	res, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	// 存在性探测必须跟 dshBaseDir 走：DSH_HOME 存在而 HOME/.dsh 不存在时，
	// 探 HOME/.dsh 会误报「未检测到 DSH」。
	for _, note := range res.Notes {
		if strings.Contains(note, "未检测到") {
			t.Fatalf("DSH_HOME 已存在时不该报未检测到 DSH：%v", res.Notes)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "specrune", "plugin.js")); err != nil {
		t.Fatalf("plugin.js 应落 DSH_HOME/specrune：%v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".dsh")); !os.IsNotExist(err) {
		t.Fatal("DSH_HOME 语义下不应再往 HOME 叠 .dsh 目录")
	}
}
