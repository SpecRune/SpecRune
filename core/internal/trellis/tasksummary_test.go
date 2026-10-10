package trellis

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestTaskSummaryOfSpecRefs：implement/check manifest 里指向 .specrune/spec/
// 的条目进入 specRefs（去重、字典序），其余形态（普通文件行、_example
// 种子行、跨两文件重复引用）不影响结果；无引用不设键；contextCnt 口径
// 不变（全条目数，含种子行）。
func TestTaskSummaryOfSpecRefs(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("implement.jsonl",
		`{"file":".specrune/spec/frontend/architecture.md","reason":"分层纪律"}
{"file":".specrune/spec/desktop/index.md","reason":"parity 防线"}
{"file":"docs/research/x.md","reason":"非规范层不进 specRefs"}
{"_example":"seed"}
`)
	write("check.jsonl",
		`{"file":".specrune/spec/frontend/architecture.md","reason":"两文件重复引用去重"}
{"file":".specrune/spec/backend/index.md","reason":"check 侧引用"}
`)
	ti := &TaskInfo{DirName: "t1", Directory: dir, Title: "T", Status: "execute", Raw: map[string]any{}}

	summary := TaskSummaryOf(ti, nil, "")
	refs, ok := summary["specRefs"].([]string)
	if !ok {
		t.Fatalf("specRefs 应为 []string，got %T", summary["specRefs"])
	}
	want := []string{
		".specrune/spec/backend/index.md",
		".specrune/spec/desktop/index.md",
		".specrune/spec/frontend/architecture.md",
	}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("specRefs 去重+字典序不符：got %v want %v", refs, want)
	}
	if got := summary["contextCnt"].(int); got != 6 {
		t.Fatalf("contextCnt = %d，want 6（implement 4 行 + check 2 行，含种子行）", got)
	}

	// 无引用任务：键不设（omitempty 语义在装配层，map 层面即不出现）。
	plain := t.TempDir()
	ti2 := &TaskInfo{DirName: "t2", Directory: plain, Title: "T2", Status: "plan", Raw: map[string]any{}}
	if _, ok := TaskSummaryOf(ti2, nil, "")["specRefs"]; ok {
		t.Fatal("无 spec 引用的任务不应出现 specRefs 键")
	}
}
