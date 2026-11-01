package specrune

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/piplatform"
)

// 本文件锁定 `.pi/settings.json` 的 update 合并目标与安装器跳过分支的认领门禁：
// 混合所有权文件不能因为「跳过」或「模板升级」被出厂模板整体替换/重记基线。

// TestPiSettingsUpdateTemplateMergesUserKeys 锁定 update 的合并目标：
// 目标必须从当前磁盘内容出发（保留用户键、补齐挂载点），而不是出厂模板
// ——直接取模板会在 update 判成 auto-update 的那一刻把用户配置冲掉。
func TestPiSettingsUpdateTemplateMergesUserKeys(t *testing.T) {
	current := `{
  "mine": 1,
  "extensions": ["user-ext.ts"]
}`
	target, ok := PiSettingsUpdateTemplate(current)
	if !ok {
		t.Fatal("合法 JSON 应可合并")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(target), &doc); err != nil {
		t.Fatalf("合并目标不是合法 JSON: %v", err)
	}
	if v, ok := doc["mine"].(float64); !ok || v != 1 {
		t.Error("用户键丢失")
	}
	exts, _ := doc["extensions"].([]any)
	if len(exts) != 2 || exts[0] != piplatform.ExtensionMount || exts[1] != "user-ext.ts" {
		t.Errorf("扩展挂载应前插且保留用户扩展: %v", exts)
	}
	prompts, _ := doc["prompts"].([]any)
	if len(prompts) != 1 || prompts[0] != PromptsMount {
		t.Errorf("prompts 挂载未补齐: %v", prompts)
	}
	// 目标必须是规范字节形态（与 init 写出形态一致），否则「无变化」会被
	// 判成差量。
	if !strings.HasSuffix(target, "}\n") {
		t.Errorf("合并目标应以规范 JSON + 换行收尾: %q", target)
	}
	// 幂等：对目标再算一次必须逐字节不变。
	if twice, ok := PiSettingsUpdateTemplate(target); !ok || twice != target {
		t.Error("合并目标应幂等")
	}
}

// TestPiSettingsUpdateTemplateUnchangedKeepsBytes 锁定「无需改动」路径：
// 目标逐字节等于磁盘原文（含用户自己的格式），AnalyzeChanges 才能判 Unchanged、
// 零写入；换成重新序列化会在用户改过格式时产生假差量。
func TestPiSettingsUpdateTemplateUnchangedKeepsBytes(t *testing.T) {
	if target, ok := PiSettingsUpdateTemplate(piplatform.SettingsJSON()); !ok || target != piplatform.SettingsJSON() {
		t.Error("默认 settings 的目标应逐字节等于磁盘原文")
	}
}

// TestPiSettingsUpdateTemplateRefusesUnmergeable 锁定不可合并的拒绝路径：
// 非法 JSON 与结构不可控（extensions / prompts 不是数组）必须原样返回 ok=false，
// 调用方（UpdateTemplateSet）据此把该路径排除出模板集——本次不写不删它。
func TestPiSettingsUpdateTemplateRefusesUnmergeable(t *testing.T) {
	cases := map[string]string{
		"非法 JSON":         `{broken`,
		"extensions 不是数组": `{"extensions": "wrong"}`,
		"prompts 不是数组":    `{"extensions": ["./extensions/specrune/index.ts"], "prompts": "mine"}`,
	}
	for name, current := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := PiSettingsUpdateTemplate(current)
			if ok || got != current {
				t.Fatalf("不可合并的输入必须原样返回且 ok=false（ok=%v）", ok)
			}
		})
	}
}

// TestUpdateTemplateSetKeepsPiUserKeys 是 prd 验收的包内形态：用户往
// `.pi/settings.json` 加了自己的键、又缺了 prompts 挂载，update 的目标内容
// 必须同时保留用户键、补齐挂载——而不是拿纯净出厂模板整体替换。
func TestUpdateTemplateSetKeepsPiUserKeys(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"pi"}}); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath))
	var doc map[string]any
	if err := json.Unmarshal([]byte(readFile(t, abs)), &doc); err != nil {
		t.Fatal(err)
	}
	doc["mine"] = 1
	delete(doc, "prompts")
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, abs, string(out))

	target, ok := UpdateTemplateSet(root)[piplatform.SettingsPath]
	if !ok {
		t.Fatal("已配置平台的 settings.json 必须进模板集")
	}
	var merged map[string]any
	if err := json.Unmarshal([]byte(target), &merged); err != nil {
		t.Fatalf("合并目标不是合法 JSON: %v", err)
	}
	if v, ok := merged["mine"].(float64); !ok || v != 1 {
		t.Error("用户键在 update 目标里丢失")
	}
	prompts, _ := merged["prompts"].([]any)
	if len(prompts) != 1 || prompts[0] != PromptsMount {
		t.Errorf("我方缺失的 prompts 挂载未补齐: %v", prompts)
	}
}

// TestPiSkippedGeneratedFilesRespectOwnership 锁定认领门禁：跳过分支只在磁盘
// 内容与本次模板逐字节一致时认领；改过的文件不得重记哈希（那会把改动刷成
// update 的基线，让后续 update 静默覆盖）。
func TestPiSkippedGeneratedFilesRespectOwnership(t *testing.T) {
	root := t.TempDir()
	if _, err := InstallPiPlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	agent := piplatform.AgentDir + "/" + piplatform.Agents()[0].Name
	writeFile(t, filepath.Join(root, filepath.FromSlash(agent)), "user edit")

	rec := NewWriteRecorder()
	if _, err := InstallPiPlatform(root, false, rec); err != nil {
		t.Fatal(err)
	}
	if rec.Tracked()[agent] {
		t.Error("改过的生成文件不得在跳过分支被认领")
	}
	untouched := piplatform.AgentDir + "/" + piplatform.Agents()[1].Name
	if !rec.Tracked()[untouched] {
		t.Error("未改动的跳过分支仍应认领（保留所有权）")
	}
	if got := readFile(t, filepath.Join(root, filepath.FromSlash(agent))); got != "user edit" {
		t.Error("跳过分支不得改动磁盘")
	}
}

// TestPiSettingsBadJSONNotClaimed 锁定混合所有权文件的结构不可控跳过：
// 非法 JSON 时安装器保留原文件并给出指引，但不得把该路径记入清单——那会把
// 一份我们没写过的内容记成基线。
func TestPiSettingsBadJSONNotClaimed(t *testing.T) {
	root := t.TempDir()
	abs := filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath))
	writeFile(t, abs, "{broken")

	rec := NewWriteRecorder()
	res, err := InstallPiPlatform(root, false, rec)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Tracked()[piplatform.SettingsPath] {
		t.Error("结构不可控的跳过不得认领")
	}
	if got := readFile(t, abs); got != "{broken" {
		t.Error("坏 JSON 应保留原文件未改动")
	}
	noted := false
	for _, n := range res.Notes {
		if strings.Contains(n, "不是合法 JSON") {
			noted = true
		}
	}
	if !noted {
		t.Errorf("应给出可执行备注，got %v", res.Notes)
	}
}

// TestPiInstalledByMarker 锁定痕迹判据（req:backend/storage-guidelines#platform-detection）：
// 目录存在与用户自建内容都不算装过，只有本工具独占的落位才算。每种痕迹单独一例，
// 另加「坏 JSON 不得 panic / 不得报错」的容错要求。
func TestPiInstalledByMarker(t *testing.T) {
	configDir := filepath.Dir(piplatform.SettingsPath)
	dir := func(paths ...string) string {
		t.Helper()
		root := t.TempDir()
		for _, p := range paths {
			writeFile(t, filepath.Join(root, filepath.FromSlash(p)), "x")
		}
		return root
	}
	cmd := piplatform.CommandDir + "/specrune-" + assets.Commands()[0].Name + ".md"

	cases := []struct {
		name string
		root string
		want bool
	}{
		{"空仓库", t.TempDir(), false},
		{"只有 .pi 目录", dir(configDir + "/placeholder"), false},
		{"只有用户自建代理", dir(piplatform.AgentDir + "/mine.md"), false},
		{"只有用户自建 prompt", dir(piplatform.CommandDir + "/mine.md"), false},
		{"只有用户自建 settings", dir(piplatform.SettingsPath), false},
		{"扩展本体", dir(piplatform.ExtensionPath), true},
		{"命令模板", dir(cmd), true},
		// `./prompts` 是 Pi 的约定俗成名，用户手工挂自己的 prompts 目录完全可能写成
		// 同一个值。它因此**不是**装配证据——否则一次 update 就铺进别人的 .pi/，
		// 正是 req:backend/storage-guidelines#platform-detection 要消灭的误装。
		{"settings 挂载 prompts 不算证据", func() string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath)),
				`{"prompts":["./prompts"]}`)
			return root
		}(), false},
		{"settings 挂载扩展不算证据", func() string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath)),
				`{"extensions":["./`+strings.TrimPrefix(piplatform.ExtensionMount, "./")+`"]}`)
			return root
		}(), false},
		{"settings 只有别人的挂载", func() string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath)),
				`{"extensions":["./extensions/mine.ts"],"prompts":["./other"]}`)
			return root
		}(), false},
		{"settings 非法 JSON", func() string {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath)), "{broken")
			return root
		}(), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (piPlatform{}).InstalledByMarker(tc.root); got != tc.want {
				t.Fatalf("InstalledByMarker=%v，期望 %v", got, tc.want)
			}
		})
	}
}
