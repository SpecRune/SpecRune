package specrune

import (
	"testing"

	"specrune/internal/disk"
)

// TestDetectPlatformFullCaseMapping 钉住 DetectPlatform 的平台键大小写折叠
// 走**完整**映射（req:architecture#disk-key-case-mapping 的同一条纪律，io.go 的 Slugify 是另一半）。
//
// 为什么这一处需要测试：`platformProjectEnv` 那张表全是 ASCII 字面量，
// 容易让人以为「平台值必然是 ASCII、大小写映射不可能分叉」。**那张表只管回退路径**——
// `SPECRUNE_PLATFORM` 是任意用户输入，且结果会进
// `.specrune/.runtime/sessions/<key>.json`，是落盘格式的一部分。
func TestDetectPlatformFullCaseMapping(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want string
	}{
		{"ASCII 原样", "Codex", "codex"},
		{"ASCII 混合大小写", "OpenCode", "opencode"},

		// 唯一可观测分叉：U+0130 展开成多码点。
		// 简单映射给 "istanbul"，完整映射给 "i" + U+0307，
		// 后者经 SanitizeKey（正则 [^A-Za-z0-9._-]+ 把 U+0307 换 "_"）
		// 得到 "i_stanbul" —— SanitizeKey 掩不住这个差异。
		{"U+0130 展开成多码点", "İstanbul", "i_stanbul"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(disk.EnvPlatform, c.env)
			if got := disk.DetectPlatform(); got != c.want {
				t.Errorf("SPECRUNE_PLATFORM=%q → %q，期望 %q", c.env, got, c.want)
			}
		})
	}
}

// TestDetectPlatformEnvPrecedence 环境变量优先于自动探测。
func TestDetectPlatformEnvPrecedence(t *testing.T) {
	t.Setenv(disk.EnvPlatform, "Kimi")
	t.Setenv("PI_PROJECT_DIR", t.TempDir()) // 探测路径本会命中的信号

	if got := disk.DetectPlatform(); got != "kimi" {
		t.Fatalf("SPECRUNE_PLATFORM 应优先于 *_PROJECT_DIR 探测，得到 %q", got)
	}
}
