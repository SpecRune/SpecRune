package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 锁住 doctor 安装物校验的退出码契约（任务 10-16-doctor-installed-artifacts）：
// 冒号陷阱是 error 级，App.Run 必须落成退出码 1——两侧（文本 / --json）
// 同码，与 task validate 同款纪律（req:cli-contract#house-rule-exit-code）。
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
