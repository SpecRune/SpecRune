package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// doctor_skills_test.go 覆盖 doctor 安装物校验组（任务 10-16-doctor-installed-artifacts）：
// 正常 / 缺 name / 缺 description / 冒号陷阱（error）/ 漂移（warning）五形态，
// 外加目录缺席静默跳过与目录在场缺 SKILL.md。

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
	var res DoctorResult
	doctorInstalledSkills(t.TempDir(), &res)
	if len(res.Errors) > 0 || len(res.Warnings) > 0 {
		t.Fatalf("目录缺席应静默跳过，实际: %v / %v", res.Errors, res.Warnings)
	}
}

// 目录在场但缺 SKILL.md：宿主按目录发现技能，缺文件即整技能不可见。
func TestDoctorInstalledSkillsMissingFile(t *testing.T) {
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
