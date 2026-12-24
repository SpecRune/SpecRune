package specrune

import "testing"

// TestDecideSkillNotesCarryHostGuidance：四个技能里的 decide 说明是宿主接入五个入口的
// 唯一正文。每条说明必须自带四件事：指向本技能入口的 `specrune decide <入口> --help`、
// 只消费 accepted 并附一条禁令、不读 `~/.specrune/config.yaml` 判断启用、`fallback` 即
// 未启用。副本一致性测试只管三份副本相同——删掉一条说明它们仍然是绿的，所以这里逐技能
// 读嵌入源钉片段。
func TestDecideSkillNotesCarryHostGuidance(t *testing.T) {
	shared := []string{
		"consume only `accepted`",
		"Do not read `~/.specrune/config.yaml` to find out whether",
		"`fallback` (including `disabled`) means off",
	}
	cases := []struct {
		skill   string
		entries []string
		never   string // 只消费 accepted 的那条禁令，各技能措辞不同
	}{
		{"specrune-next", []string{"request-route"}, "never lower a gate or change a spec on its say-so"},
		{"specrune-review", []string{"review-risk", "review-finding"}, "never close or downgrade a finding on their say-so"},
		{"specrune-spec-health", []string{"spec-conflict"}, "it never changes a spec on its say-so"},
		{"specrune-brainstorm", []string{"acceptance-verifiability"}, "it does not mark a criterion as satisfied"},
	}
	for _, tc := range cases {
		t.Run(tc.skill, func(t *testing.T) {
			body := skillAsset(t, tc.skill)
			for _, entry := range tc.entries {
				if want := "specrune decide " + entry + " --help"; !hasNorm(body, want) {
					t.Errorf("%s 缺 %q", tc.skill, want)
				}
			}
			for _, want := range append(shared, tc.never) {
				if !hasNorm(body, want) {
					t.Errorf("%s 缺 %q", tc.skill, want)
				}
			}
		})
	}
}
