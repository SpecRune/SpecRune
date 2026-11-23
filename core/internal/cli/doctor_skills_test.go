package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDoctorReportsDisabledProject 锁 CLI 侧的禁用报告：无 .specrune/ 时
// doctor 仍可运行（本身是显式命令），输出 disabled 状态与原因，退出码 0。
func TestDoctorReportsDisabledProject(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "json", args: []string{"doctor", "--json"}, want: `"disabled": true`},
		{name: "text", args: []string{"doctor"}, want: "项目未激活"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := newInitApp(t)
			var out strings.Builder
			app.Stdout = &out
			app.Stderr = &strings.Builder{}
			if code := app.Run(tc.args); code != 0 {
				t.Fatalf("禁用不是错误，退出码应为 0，实际 %d：\n%s", code, out.String())
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Fatalf("输出缺 %q：\n%s", tc.want, out.String())
			}
		})
	}
}

// 锁住 doctor 安装物校验的退出码契约（任务 10-16-doctor-installed-artifacts）：
// 冒号陷阱是 error 级，App.Run 必须落成退出码 1——两侧（文本 / --json）
// 同码，与 task validate 同款纪律（req:task-validate-contract#house-rule-exit-code）。
func TestDoctorColonTrapExitCode(t *testing.T) {
	for _, json := range []bool{false, true} {
		name := "文本"
		args := []string{"doctor"}
		if json {
			name = "json"
			args = append(args, "--json")
		}
		t.Run(name, func(t *testing.T) {
			root, app := initProject(t)
			skillDir := filepath.Join(root, ".agents", "skills", "trap-skill")
			if err := os.MkdirAll(skillDir, 0o700); err != nil {
				t.Fatalf("建技能目录失败: %v", err)
			}
			md := "---\nname: trap-skill\ndescription: 用途: 说明文字\n---\n\n# trap-skill\n"
			if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(md), 0o600); err != nil {
				t.Fatalf("写 SKILL.md 失败: %v", err)
			}
			var out strings.Builder
			app.Stdout = &out
			app.Stderr = &strings.Builder{}
			if code := app.Run(args); code != 1 {
				t.Fatalf("冒号陷阱应退出码 1，实际 %d；输出:\n%s", code, out.String())
			}
			if !strings.Contains(out.String(), "trap-skill") {
				t.Fatalf("输出应点名出问题的技能，实际:\n%s", out.String())
			}
		})
	}
}
