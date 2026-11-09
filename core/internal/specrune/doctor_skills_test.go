package specrune

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// doctor_skills_test.go 覆盖 doctor 安装物校验组（任务 10-16-doctor-installed-artifacts）：
// 正常 / 缺 name / 缺 description / 冒号陷阱（error）/ 漂移（warning）五形态，
// 外加目录缺席静默跳过与目录在场缺 SKILL.md。

// isolateDoctorHome 把全局技能根与宿主私有技能目录隔离到临时 HOME。
//
// doctorInstalledSkills 现在会读 ~/.agents/skills 的全局清单和 ~/.codex 等私有
// 目录；不隔离时，开发机上真实装过技能就会让这些单测因环境而红。
func isolateDoctorHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

// assetSkillMD 取权威源里一个真实技能的 SKILL.md 正文：正常形态不手造，
// 直接用会被安装的那一份，权威源改了测试跟着走。
func assetSkillMD(t *testing.T) (name, content string) {
	t.Helper()
	for _, s := range assets.Skills() {
		if s.Rel == "SKILL.md" {
			return s.Name, s.Content
		}
	}
	t.Fatal("assets.Skills() 为空，测试前提不成立")
	return "", ""
}

func writeSkillMD(t *testing.T, root, skillDir, content string) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(SharedSkillDir), skillDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("建技能目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o600); err != nil {
		t.Fatalf("写 SKILL.md 失败: %v", err)
	}
}

func TestDoctorInstalledSkillsFiveForms(t *testing.T) {
	isolateDoctorHome(t)
	authName, authMD := assetSkillMD(t)
	cases := []struct {
		name        string
		skillDir    string // 安装目录名（漂移用例须与权威源同名）
		content     string
		wantErrSub  string // 空 = 不允许任何 error
		wantWarnSub string // 空 = 不允许任何 warning
	}{
		{
			name:     "正常：与权威源逐字一致",
			skillDir: "my-skill",
			content:  "---\nname: my-skill\ndescription: A normal skill without colon trap.\n---\n\n# my-skill\n正文。\n",
		},
		{
			name:       "缺 name",
			skillDir:   "my-skill",
			content:    "---\ndescription: 缺 name。\n---\n正文。\n",
			wantErrSub: "name",
		},
		{
			name:       "缺 description",
			skillDir:   "my-skill",
			content:    "---\nname: my-skill\n---\n正文。\n",
			wantErrSub: "description",
		},
		{
			name:       "冒号陷阱：description 含未加引号冒号",
			skillDir:   "my-skill",
			content:    "---\nname: my-skill\ndescription: 用途: 说明文字\n---\n正文。\n",
			wantErrSub: "静默丢弃",
		},
		{
			name:        "漂移：与权威源同名不同文",
			skillDir:    authName,
			content:     strings.Replace(authMD, "description: ", "description: 漂移后的", 1),
			wantWarnSub: "漂移",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeSkillMD(t, root, tc.skillDir, tc.content)
			var res DoctorResult
			doctorInstalledSkills(root, &res)
			if tc.wantErrSub == "" && len(res.Errors) > 0 {
				t.Fatalf("不应有 error，实际: %v", res.Errors)
			}
			if tc.wantErrSub != "" && !hasPrefixIn(res.Errors, tc.wantErrSub) && !containsIn(res.Errors, tc.wantErrSub) {
				t.Fatalf("error 应提及 %q，实际: %v", tc.wantErrSub, res.Errors)
			}
			if tc.wantWarnSub == "" && len(res.Warnings) > 0 {
				t.Fatalf("不应有 warning，实际: %v", res.Warnings)
			}
			if tc.wantWarnSub != "" && !containsIn(res.Warnings, tc.wantWarnSub) {
				t.Fatalf("warning 应提及 %q，实际: %v", tc.wantWarnSub, res.Warnings)
			}
			// 漂移是 warning：不得影响退出码语义（OK 只看 errors）。
			if tc.wantWarnSub != "" && !res.OK() {
				t.Fatalf("漂移应为 warning 级，不应产生 error: %v", res.Errors)
			}
		})
	}
}

func containsIn(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// 权威源自身必须全过：12 技能零 error 零 warning——安装物的合法基线
// 就是这批内嵌资产，它们自己踩陷阱等于 doctor 一上线就红。
func TestDoctorInstalledSkillsAuthorityIsClean(t *testing.T) {
	isolateDoctorHome(t)
	root := t.TempDir()
	for _, s := range assets.Skills() {
		if s.Rel == "SKILL.md" {
			writeSkillMD(t, root, s.Name, s.Content)
		}
	}
	var res DoctorResult
	doctorInstalledSkills(root, &res)
	if len(res.Errors) > 0 || len(res.Warnings) > 0 {
		t.Fatalf("权威源应零 error 零 warning，errors=%v warnings=%v", res.Errors, res.Warnings)
	}
}

// 无 .agents/skills/ 的项目静默跳过：`none` 平台初始化是合法空缺。
func TestDoctorInstalledSkillsSkipsAbsentDir(t *testing.T) {
	isolateDoctorHome(t)
	var res DoctorResult
	doctorInstalledSkills(t.TempDir(), &res)
	if len(res.Errors) > 0 || len(res.Warnings) > 0 {
		t.Fatalf("目录缺席应静默跳过，实际: %v / %v", res.Errors, res.Warnings)
	}
}

// 目录在场但缺 SKILL.md：宿主按目录发现技能，缺文件即整技能不可见。
func TestDoctorInstalledSkillsMissingFile(t *testing.T) {
	isolateDoctorHome(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(SharedSkillDir), "hollow"), 0o700); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	var res DoctorResult
	doctorInstalledSkills(root, &res)
	if !hasPrefixIn(res.Errors, SharedSkillDir+"/hollow/SKILL.md") {
		t.Fatalf("缺 SKILL.md 应报 error，实际: %v", res.Errors)
	}
}

// TestDoctorWarnsLegacyBootstrapCopies：旧 .claude/skills / .pi/skills 里的
// specrune-spec-bootstrap 副本由 doctor 告警（未改动的副本由 update 的迁移清理）。
func TestDoctorWarnsLegacyBootstrapCopies(t *testing.T) {
	isolateDoctorHome(t)
	root := t.TempDir()
	for _, dir := range []string{
		filepath.Join(root, ".claude", "skills", "specrune-spec-bootstrap"),
		filepath.Join(root, ".pi", "skills", "specrune-spec-bootstrap"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("legacy"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var res DoctorResult
	doctorInstalledSkills(root, &res)
	count := 0
	for _, warning := range res.Warnings {
		if strings.Contains(warning, "旧技能副本") && strings.Contains(warning, "specrune-spec-bootstrap") {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("应报告两条旧副本告警，实际 %d：%v", count, res.Warnings)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "specrune-spec-bootstrap")); err != nil {
		t.Fatal("doctor 不得自动删除旧副本")
	}
}

// D1 判据的边界：引号包裹不算陷阱（宿主按带引号标量读完整值）。
func TestUnquotedColonTrap(t *testing.T) {
	if !unquotedColonTrap("用途: 说明") {
		t.Fatal("未加引号的冒号应判陷阱")
	}
	if unquotedColonTrap("\"用途: 说明\"") || unquotedColonTrap("'用途: 说明'") {
		t.Fatal("引号包裹不应判陷阱")
	}
	if unquotedColonTrap("没有冒号") {
		t.Fatal("无冒号不应判陷阱")
	}
}

// TestDoctorInstalledSkillsGlobalScopeAndDuplicate 锁住 doctor 的两 scope 检查：
// 全局清单里的缺失文件必须报 error，哈希漂移报 warning，两 scope 同名技能告警。
func TestDoctorInstalledSkillsGlobalScopeAndDuplicate(t *testing.T) {
	home := skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeGlobal}); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	globalRoot := filepath.Join(home, ".agents", "skills")
	if err := os.Remove(filepath.Join(globalRoot, "specrune-next", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(globalRoot, "specrune-review", "SKILL.md"), []byte("drifted"), 0o644); err != nil {
		t.Fatal(err)
	}

	var res DoctorResult
	doctorInstalledSkills(root, &res)
	if !containsIn(res.Errors, "specrune-next/SKILL.md: 技能清单里的文件缺失") {
		t.Fatalf("全局清单缺失文件应报 error，实际 errors=%v", res.Errors)
	}
	if !containsIn(res.Warnings, "specrune-review/SKILL.md: 副本哈希漂移") {
		t.Fatalf("全局清单哈希漂移应报 warning，实际 warnings=%v", res.Warnings)
	}
	if !containsIn(res.Warnings, "同时装在 global 与 project") {
		t.Fatalf("两 scope 同名技能应告警，实际 warnings=%v", res.Warnings)
	}
}

// TestDoctorInstalledSkillsCopyDriftAndDanglingLink 锁住额外落点的两种失效：
// 副本漂移是 warning（可能是用户定制），链接目标失效是 error（宿主看不到技能）。
func TestDoctorInstalledSkillsCopyDriftAndDanglingLink(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)

	old := skillSymlink
	t.Cleanup(func() { skillSymlink = old })
	skillSymlink = func(oldname, newname string) error { return errors.New("no symlink privilege") }
	if _, err := InstallSkills(SkillsOptions{Adapter: "claude", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}

	extraRoot := filepath.Join(root, ".claude", "skills")
	if err := os.WriteFile(filepath.Join(extraRoot, "specrune-next", "SKILL.md"), []byte("custom"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkTarget := filepath.Join(extraRoot, "specrune-board")
	if err := os.RemoveAll(linkTarget); err != nil {
		t.Fatal(err)
	}
	linkCreated := os.Symlink(filepath.Join(root, "missing-location"), linkTarget) == nil

	var res DoctorResult
	doctorInstalledSkills(root, &res)
	if !containsIn(res.Warnings, "副本漂移") {
		t.Fatalf("副本漂移应报 warning，实际 warnings=%v", res.Warnings)
	}
	if linkCreated && !containsIn(res.Errors, "链接目标已失效") {
		t.Fatalf("失效链接应报 error，实际 errors=%v", res.Errors)
	}
}
