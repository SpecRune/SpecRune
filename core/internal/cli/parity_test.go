package cli

// 嵌入资产 ↔ 命令面 的一致性护栏。
//
// 缘起（2026-09-25 上游对齐检查）：channel 派发工作流模板引用了不存在的
// `specrune channel read` 与 `specrune channel ablate`——workflow 模板、
// skills、扩展脚本与 Go 命令分发表分散在不同文件里，靠人记是对不住的，
// 模板改了命令没改（或反过来）必然复发。这里把「资产里出现的每一条
// `specrune <组> <子命令>`」钉在测试上：引用不存在的子命令直接红。

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/trellis"
	trellisassets "specrune/internal/trellis/assets"
	trellisoc "specrune/internal/trellis/ocplatform"
	trellispi "specrune/internal/trellis/piplatform"
)

// assetDocs 收集所有可能引用命令行的嵌入文本，键为来源标识（报错时定位用）。
func assetDocs(t *testing.T) map[string]string {
	t.Helper()
	docs := map[string]string{}
	for _, tpl := range trellis.WorkflowTemplates() {
		docs["workflow/"+tpl.ID] = tpl.Content
	}
	for _, c := range trellisassets.Commands() {
		docs["command/"+c.Name] = c.Content
	}
	for _, s := range trellisassets.Skills() {
		docs["skill/"+s.Name+"/"+s.Rel] = s.Content
	}
	docs["pi/extension.ts"] = trellispi.ExtensionSource()
	docs["oc/plugin.ts"] = trellisoc.PluginSource()
	if len(docs) < 20 {
		t.Fatalf("嵌入资产收集异常：只拿到 %d 份文档，embed 指令可能出了问题", len(docs))
	}
	return docs
}

func toSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		out[it] = true
	}
	return out
}

func TestEmbeddedAssetsOnlyReferenceExistingSubcommands(t *testing.T) {
	// help 是每个命令组都有的隐式子命令，不算进各组清单。
	known := map[string]map[string]bool{
		"channel": toSet(channelSubcommands),
		"task":    toSet(taskSubcommands),
		"daemon":  toSet(daemonSubcommands),
		"mem":     toSet(memSubcommands),
	}
	for _, m := range known {
		m["help"] = true
	}

	// 只匹配 `specrune <组> <单词>`；`--flag`、`<占位符>` 起始的都不是子命令。
	re := regexp.MustCompile(`specrune (channel|task|daemon|mem) ([a-z][a-z0-9-]*)`)

	for name, content := range assetDocs(t) {
		for _, m := range re.FindAllStringSubmatch(content, -1) {
			group, sub := m[1], m[2]
			if known[group][sub] {
				continue
			}
			t.Errorf("%s 引用了不存在的子命令: specrune %s %s", name, group, sub)
		}
	}
}

// TestPlatformInfoJSONFieldNames 锁定 `platforms --json` 的输出字段名。
// 上游 Trellis 输出 id / displayName / configDir；字段名一变，切平台
// 的脚本就得跟着改。struct 没有 tag 时 encoding/json 会用 Go 字段名
// （ID/DisplayName/ConfigDir），这个坑已经踩过一次。
func TestPlatformInfoJSONFieldNames(t *testing.T) {
	data, err := json.Marshal(trellis.PlatformInfo{ID: "pi", DisplayName: "Pi Agent", ConfigDir: ".pi/"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{`"id":`, `"displayName":`, `"configDir":`} {
		if !strings.Contains(got, want) {
			t.Fatalf("JSON 输出缺字段 %s: %s", want, got)
		}
	}
}
