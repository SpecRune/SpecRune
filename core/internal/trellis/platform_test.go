package trellis

import "testing"

// TestDetectPlatformFullCaseMapping 钉住 DetectPlatform 的平台键大小写折叠
// 走**完整**映射（req:architecture#disk-key-case-mapping 的同一条纪律，io.go 的 Slugify 是另一半）。
//
// 为什么这一处需要测试：`platformProjectEnv` 那张表全是 ASCII 字面量，
// 容易让人以为「平台值必然是 ASCII、大小写映射不可能分叉」。**那张表只管回退路径**——
// `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM` 是任意用户输入，且结果会进
// `.specrune/.runtime/sessions/<key>.json`，是落盘格式的一部分。
func TestDetectPlatformFullCaseMapping(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want string
	}{
		// ASCII 快路径
		{"ASCII 原样", "Claude", "claude"},
		{"ASCII 混合大小写", "OpenCode", "opencode"},

		// 唯一可观测分叉：U+0130 展开成多码点。
		// 简单映射给 "istanbul"，完整映射给 "i" + U+0307，
		// 后者经 SanitizeKey（正则 [^A-Za-z0-9._-]+ 把 U+0307 换 "_"）
		// 得到 "i_stanbul" —— SanitizeKey 掩不住这个差异。
		{"U+0130 展开成多码点", "İstanbul", "i_stanbul"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("SPECRUNE_PLATFORM", c.env)
			t.Setenv("TRELLIS_PLATFORM", "") // 排除回退路径抢先命中
			if got := DetectPlatform(); got != c.want {
				t.Errorf("SPECRUNE_PLATFORM=%q → %q，期望 %q", c.env, got, c.want)
			}
		})
	}
}

// TestDetectPlatformEnvPrecedence 环境变量优先于自动探测，且两个变量值域相同。
func TestDetectPlatformEnvPrecedence(t *testing.T) {
	t.Setenv("SPECRUNE_PLATFORM", "İstanbul")
	t.Setenv("TRELLIS_PLATFORM", "Zcode")

	// SPECRUNE_PLATFORM 写在 TRELLIS_PLATFORM 之前，故优先——
	// 这只是代码里 if 的先后，没有注释专门论证过这个优先级
	// （platform.go:14 那段注释讲的是 platformProjectEnv 表内 CLAUDE_PROJECT_DIR
	//  排最后，与此无关）。断言它是为了锁住「谁赢」，不宣称它是刻意设计。
	if got := DetectPlatform(); got != "i_stanbul" {
		t.Fatalf("SPECRUNE_PLATFORM 应优先，得到 %q", got)
	}

	// 清掉它，TRELLIS_PLATFORM 顶上，同样走完整映射
	t.Setenv("SPECRUNE_PLATFORM", "")
	if got := DetectPlatform(); got != "zcode" {
		t.Fatalf("TRELLIS_PLATFORM 应生效，得到 %q", got)
	}
}
