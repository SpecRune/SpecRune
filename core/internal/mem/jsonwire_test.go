package mem

import (
	"encoding/json"
	"testing"
)

// =============================================================================
// JSON 线上格式
// =============================================================================
//
// `--json` 的输出与 IPC 载荷都是给外部消费的，字段名与「某个字段在什么情况下
// 出现」都属于接口。这几条断言把接口钉住：上游的 `DialogueTurn` 用
// `kind: "marker"` 表达压缩边界（非标记轮次里整个字段不出现），
// `MemDialogueGroup.label` 在无标签时是 `null` 而不是空串。
//
// 用 bool 直接序列化会多出 `"Marker": false`，用 string 会多出 `"label": ""`。
// 两者都不破坏 funcionality，但都会让消费方多一个必须容忍的形状。

func TestTurnJSONWire(t *testing.T) {
	t.Run("普通轮次没有 kind 字段", func(t *testing.T) {
		raw, err := json.Marshal(Turn{Role: RoleUser, Text: "hi"})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"role":"user","text":"hi"}`
		if string(raw) != want {
			t.Fatalf("= %s, want %s", raw, want)
		}
	})

	t.Run("压缩边界标记带 kind=marker", func(t *testing.T) {
		raw, err := json.Marshal(Turn{Role: RoleUser, Text: "x", Marker: true})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"role":"user","text":"x","kind":"marker"}`
		if string(raw) != want {
			t.Fatalf("= %s, want %s", raw, want)
		}
	})

	t.Run("能读回自己写出去的东西", func(t *testing.T) {
		original := Turn{Role: RoleAssistant, Text: "body", Marker: true}
		raw, _ := json.Marshal(original)
		var back Turn
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatal(err)
		}
		if back != original {
			t.Fatalf("往返后 = %+v, want %+v", back, original)
		}
	})
}

func TestGroupJSONWire(t *testing.T) {
	t.Run("无标签分组是 label:null", func(t *testing.T) {
		raw, err := json.Marshal(Group{Turns: []Turn{}})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"label":null,"turns":[]}`
		if string(raw) != want {
			t.Fatalf("= %s, want %s", raw, want)
		}
	})

	t.Run("有标签分组带标签", func(t *testing.T) {
		raw, err := json.Marshal(Group{
			Label: "demo",
			Turns: []Turn{{Role: RoleUser, Text: "hi"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"label":"demo","turns":[{"role":"user","text":"hi"}]}`
		if string(raw) != want {
			t.Fatalf("= %s, want %s", raw, want)
		}
	})

	t.Run("nil 轮次输出成空数组而不是 null", func(t *testing.T) {
		raw, err := json.Marshal(Group{Label: "demo"})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"label":"demo","turns":[]}`
		if string(raw) != want {
			t.Fatalf("= %s, want %s", raw, want)
		}
	})

	t.Run("能读回 label:null", func(t *testing.T) {
		var g Group
		if err := json.Unmarshal([]byte(`{"label":null,"turns":[]}`), &g); err != nil {
			t.Fatal(err)
		}
		if g.Label != "" {
			t.Fatalf("label = %q, want 空", g.Label)
		}
	})
}

// TestSessionJSONFieldNames 钉住对外字段名。
//
// `filePath` 是驼峰、`parent_id` 是下划线——这个混搭不是笔误，是上游为
// 「用户可见输出保持稳定」而刻意保留的形状。统一成一种风格看起来更整洁，
// 但会让按这些键取值的消费方全部失效。
func TestSessionJSONFieldNames(t *testing.T) {
	raw, err := json.Marshal(Session{
		Platform: SourceOpencode, ID: "s1", Title: "t", Cwd: "/c",
		Created: "2026-01-01T00:00:00.000Z", Updated: "2026-01-02T00:00:00.000Z",
		FilePath: "/f", ParentID: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"platform", "id", "title", "cwd", "created", "updated", "filePath", "parent_id"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("缺少字段 %q，得到 %v", key, got)
		}
	}
	if len(got) != 8 {
		t.Fatalf("字段数 = %d, want 8：%v", len(got), got)
	}
}

// TestHitJSONFieldNames 钉住检索统计的对外字段名。
func TestHitJSONFieldNames(t *testing.T) {
	raw, err := json.Marshal(Hit{Count: 1, UserCount: 1, AsstCount: 0, TotalTurns: 3, Excerpts: []Excerpt{}})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"count", "userCount", "asstCount", "totalTurns", "excerpts"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("缺少字段 %q，得到 %v", key, got)
		}
	}
}
