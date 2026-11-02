package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 三形态单测（任务 10-29-profile-target-explicit 验收标准）：
// 双 env / 单 env（非默认 profile）/ 全默认。env 经参数注入（纯函数），
// 不依赖进程环境。
func TestDshAssemblyTargetLine(t *testing.T) {
	t.Run("全默认", func(t *testing.T) {
		line, warned := dshAssemblyTargetLine("/h/.dsh", "", "")
		want := "装配 → /h/.dsh/profiles/desktop（来源：DSH_HOME 默认 ~/.dsh / DSH_PROFILE 默认 desktop）"
		if line != want {
			t.Fatalf("全默认形态：\n got %q\nwant %q", line, want)
		}
		if warned {
			t.Fatal("全默认不该高亮")
		}
	})
	t.Run("profile 带空格仍算默认", func(t *testing.T) {
		// 归一在 dshProfileName 里做，比较前已 trim——否则 " desktop " 会被
		// 当成非默认而误报。
		line, warned := dshAssemblyTargetLine("/h/.dsh", "", " desktop ")
		if warned {
			t.Fatalf("带空格的默认 profile 不该高亮：%q", line)
		}
		if !strings.Contains(line, "/profiles/desktop") {
			t.Fatalf("路径应落默认 profile：%q", line)
		}
	})
	t.Run("双 env", func(t *testing.T) {
		line, warned := dshAssemblyTargetLine("/h/.specrune-harness", "/h/.specrune-harness", "desktop")
		want := "装配 → /h/.specrune-harness/profiles/desktop（来源：DSH_HOME $DSH_HOME=/h/.specrune-harness / DSH_PROFILE $DSH_PROFILE=desktop）"
		if line != want {
			t.Fatalf("双 env 形态：\n got %q\nwant %q", line, want)
		}
		// DSH_HOME 被钉是双 home 工作流的正常形态，profile 仍是默认 → 不告警
		if warned {
			t.Fatal("默认 profile + 自定义 home 不该高亮")
		}
	})
	t.Run("非默认 profile 高亮", func(t *testing.T) {
		// 10-29 #4 实证形态：会话里 DSH_PROFILE=desktop1，init 装进非预期 profile
		line, warned := dshAssemblyTargetLine("/h/.dsh", "", "desktop1")
		if !warned {
			t.Fatal("非默认 profile 必须高亮")
		}
		wantPrefix := "⚠ 非默认 profile："
		if len(line) < len(wantPrefix) || line[:len(wantPrefix)] != wantPrefix {
			t.Fatalf("高亮形态缺 ⚠ 前缀: %q", line)
		}
		if !strings.Contains(line, "profiles/desktop1") || !strings.Contains(line, "$DSH_PROFILE=desktop1") {
			t.Fatalf("报告行缺落位或来源: %q", line)
		}
	})
}

// 两态单测（任务 10-29-symlink-health-check 验收标准）：断链 / 健康。
// 实体目录旧形态另覆盖一态。
func TestDshProfileLinkHealth(t *testing.T) {
	newFixture := func(t *testing.T, mode string) string {
		t.Helper()
		root := t.TempDir()
		nm := root + "/node_modules"
		mkdir := func(p string) {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		switch mode {
		case "ok": // symlink → 存在的中立目录
			mkdir(root + "/neutral/panel")
			if err := os.MkdirAll(nm, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../neutral", nm+"/specrune-dsh-host"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../neutral/panel", nm+"/specrune-panel"); err != nil {
				t.Fatal(err)
			}
		case "broken": // symlink → 不存在（10-28 ~/.dsh 实录形态）
			if err := os.MkdirAll(nm, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../../../gone", nm+"/specrune-dsh-host"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../../../gone/panel", nm+"/specrune-panel"); err != nil {
				t.Fatal(err)
			}
		case "dir": // 实体目录（旧装配直拷形态）
			mkdir(nm + "/specrune-dsh-host")
			mkdir(nm + "/specrune-panel")
		}
		return root
	}
	for _, tc := range []struct{ mode, wantSub string }{
		{"ok", "均健康"},
		{"broken", "⚠ 断链体检"},
		// 「实体目录」两分支文案都有，分不出形态；这里断言旧形态的独有措辞。
		{"dir", "旧装配直拷形态"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			lines := dshProfileLinkHealth(newFixture(t, tc.mode), false)
			if len(lines) != 1 || !strings.Contains(lines[0], tc.wantSub) {
				t.Fatalf("%s 形态报告不符： %v", tc.mode, lines)
			}
		})
	}
}

// 双 home 互查单测（任务 10-29-dual-home-install-ux）：对方存在同代/旧代/
// 未装三态 + 自定义 home 静默。
func TestDshOtherHomeHint(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	thisD := root + "/.dsh"
	thisH := root + "/.specrune-harness"
	mkPlugin := func(home, body string) {
		if err := os.MkdirAll(home+"/specrune", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(home+"/specrune/plugin.js", []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("对方未装", func(t *testing.T) {
		mkPlugin(thisD, "v-new")
		if got := dshOtherHomeHint(thisD); got != "" {
			t.Fatalf("对方未装应静默: %q", got)
		}
	})
	t.Run("同代", func(t *testing.T) {
		mkPlugin(thisH, "v-new")
		got := dshOtherHomeHint(thisD)
		if !strings.Contains(got, "同代") || strings.Contains(got, "⚠") {
			t.Fatalf("同代不该告警: %q", got)
		}
	})
	t.Run("旧代高亮", func(t *testing.T) {
		if err := os.WriteFile(thisH+"/specrune/plugin.js", []byte("v-old"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := dshOtherHomeHint(thisD)
		if !strings.Contains(got, "⚠") || !strings.Contains(got, "不同代") || !strings.Contains(got, thisH) {
			t.Fatalf("旧代必须 ⚠+落位+指引: %q", got)
		}
	})
	t.Run("自定义 home 静默", func(t *testing.T) {
		if got := dshOtherHomeHint(root + "/.custom"); got != "" {
			t.Fatalf("自定义 home 应静默: %q", got)
		}
	})
}

// stamp 写入两态（任务 10-29-version-parity-gate）：有注入写文件+报告；
// dev 构建（无注入）跳过并说明。
func TestDshWriteVersionStamp(t *testing.T) {
	t.Run("正式构建写入", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv("HOME", root)
		t.Setenv("DSH_HOME", root+"/h")
		if err := os.MkdirAll(root+"/h/specrune", 0o755); err != nil {
			t.Fatal(err)
		}
		old := DshBuildVersion
		DshBuildVersion = "v9.9.9-test"
		defer func() { DshBuildVersion = old }()
		res := &PlatformInstallResult{}
		dshWriteVersionStamp(res)
		got, err := os.ReadFile(root + "/h/specrune/.cli-version-stamp")
		if err != nil || string(got) != "v9.9.9-test" {
			t.Fatalf("stamp 应写入: %v %q", err, got)
		}
		if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "v9.9.9-test") {
			t.Fatalf("报告行不符: %v", res.Notes)
		}
	})
	t.Run("dev构建跳过", func(t *testing.T) {
		old := DshBuildVersion
		DshBuildVersion = ""
		defer func() { DshBuildVersion = old }()
		res := &PlatformInstallResult{}
		dshWriteVersionStamp(res)
		if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "跳过") {
			t.Fatalf("dev 应跳过: %v", res.Notes)
		}
	})
}

// TestDshLinkHealthMarketInstalled：市场实装形态下 node_modules 是实体目录，
// link 编排对它跳过（重跑 init 也变不成 symlink）——不告警，否则修复建议
// 与 init 实际行为自相矛盾。
func TestDshProfileLinkHealthMarketInstalled(t *testing.T) {
	newDshTestEnv(t)
	profileDir := filepath.Dir(DshProfilePath())
	nm := filepath.Join(profileDir, "node_modules")
	for _, name := range []string{"specrune-dsh-host", "specrune-panel"} {
		if err := os.MkdirAll(filepath.Join(nm, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lines := dshProfileLinkHealth(profileDir, true)
	if len(lines) != 1 {
		t.Fatalf("应只有一条结论：%v", lines)
	}
	if !strings.Contains(lines[0], "市场实装") {
		t.Fatalf("实目录 + 市场实装应判为正常形态，实际：%v", lines)
	}
	if strings.Contains(lines[0], "⚠") {
		t.Fatalf("不该告警：%v", lines)
	}
}

// TestDshVerifyProfileBlock：回读自检两态——块在位报在位，块缺失点名告警。
func TestDshVerifyProfileBlock(t *testing.T) {
	newDshTestEnv(t)
	path := DshProfilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	res := &PlatformInstallResult{}
	if err := os.WriteFile(path, []byte(dshBlockStart+"\n"+dshBlockEnd+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dshVerifyProfileBlock(res)
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "在位") {
		t.Fatalf("块在位应报在位：%v", res.Notes)
	}

	// 残块：只有首标记，等于没挂上（splice 也不知道边界）。
	res1b := &PlatformInstallResult{}
	if err := os.WriteFile(path, []byte(dshBlockStart+"\n- insert:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dshVerifyProfileBlock(res1b)
	if len(res1b.Notes) != 1 || !strings.Contains(res1b.Notes[0], "⚠") {
		t.Fatalf("残块应告警：%v", res1b.Notes)
	}

	res2 := &PlatformInstallResult{}
	if err := os.WriteFile(path, []byte("# 用户层\n- id: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dshVerifyProfileBlock(res2)
	if len(res2.Notes) != 1 || !strings.Contains(res2.Notes[0], "⚠") {
		t.Fatalf("块缺失应告警：%v", res2.Notes)
	}

	res3 := &PlatformInstallResult{}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	dshVerifyProfileBlock(res3)
	if len(res3.Notes) != 1 || !strings.Contains(res3.Notes[0], "回读失败") {
		t.Fatalf("文件缺失应报回读失败：%v", res3.Notes)
	}
}

// TestDshProfileName：空白落默认且合法；正常值 trim 后原样；非法名落默认并
// 标记不合法（合法性对齐 DSH 的 profileName 规则）。
func TestDshProfileName(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		valid    bool
	}{
		{"", dshDefaultProfile, true},
		{"   ", dshDefaultProfile, true},
		{"web", "web", true},
		{"  web  ", "web", true},
		{"a_b-1", "a_b-1", true},
		{"a/b", dshDefaultProfile, false},                   // 斜杠：拼路径会变嵌套
		{"../x", dshDefaultProfile, false},                  // 相对路径
		{"-lead", dshDefaultProfile, false},                 // 首字符非字母数字
		{"con", dshDefaultProfile, false},                   // 系统保留名
		{"CON", dshDefaultProfile, false},                   // 保留名大小写不敏感
		{strings.Repeat("a", 65), dshDefaultProfile, false}, // 超 64
	} {
		got, valid := dshProfileName(tc.in)
		if got != tc.want || valid != tc.valid {
			t.Fatalf("dshProfileName(%q) = (%q,%v)，want (%q,%v)", tc.in, got, valid, tc.want, tc.valid)
		}
	}
}

// TestDshAssemblyTargetLineInvalidProfile：非法 profile 名回退默认并高亮，
// 文案要点明 DSH 会拒绝启动。
func TestDshAssemblyTargetLineInvalidProfile(t *testing.T) {
	line, warned := dshAssemblyTargetLine("/h/.dsh", "", "a/b")
	if !warned {
		t.Fatalf("非法名应高亮：%q", line)
	}
	if !strings.Contains(line, "/profiles/desktop") {
		t.Fatalf("非法名应回退默认路径：%q", line)
	}
	if !strings.Contains(line, "非法名") || !strings.Contains(line, "拒绝启动") {
		t.Fatalf("文案要点明后果：%q", line)
	}
}
