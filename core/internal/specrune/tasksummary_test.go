package specrune

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestTaskSummaryOfSpecRefs：implement/check manifest 里指向 .specrune/spec/
// 的条目进入 specRefs（去重、字典序），其余形态（普通文件行、_example
// 种子行、跨两文件重复引用）不影响结果；无引用不设键；contextCnt 只数
// 生效行（坏行不计，种子行照旧计入）。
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
{bad json
{"reason": "没有 file/path"}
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
		t.Fatalf("contextCnt = %d，want 6（implement 4 生效行 + check 2 行，含种子行；2 条坏行不计）", got)
	}

	// 无引用任务：键不设（omitempty 语义在装配层，map 层面即不出现）。
	plain := t.TempDir()
	ti2 := &TaskInfo{DirName: "t2", Directory: plain, Title: "T2", Status: "plan", Raw: map[string]any{}}
	if _, ok := TaskSummaryOf(ti2, nil, "")["specRefs"]; ok {
		t.Fatal("无 spec 引用的任务不应出现 specRefs 键")
	}
}

// TestCountChecklist：勾选行计数——三种列表符、大小写 x、缩进都认；
// ``` 围栏内不计数；非勾选列表行不算 total。
func TestCountChecklist(t *testing.T) {
	md := "" +
		"# 标题\n" +
		"- [ ] 未完成\n" +
		"  - [x] 缩进的已完成\n" +
		"* [X] 大写 X\n" +
		"+ [ ] 加号列表\n" +
		"- 普通列表行（不算勾选项）\n" +
		"```\n" +
		"- [ ] 围栏内不算\n" +
		"- [x] 围栏内已完成也不算\n" +
		"```\n" +
		"- [x] 围栏外的已完成\n"
	done, total := CountChecklist(md)
	if done != 3 || total != 5 {
		t.Fatalf("CountChecklist = (%d, %d)，want (3, 5)", done, total)
	}
	if d, n := CountChecklist(""); d != 0 || n != 0 {
		t.Fatalf("空文应得 (0,0)，got (%d,%d)", d, n)
	}
}

// TestTaskSummaryOfImplProgress：implement.md 的勾选进度进 implDone/implTotal；
// 无 implement.md 的任务是 (0, 0)——消费方据 total==0 判「无进度数据」。
func TestTaskSummaryOfImplProgress(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "implement.md"), []byte("- [x] a\n- [ ] b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ti := &TaskInfo{DirName: "t1", Directory: dir, Title: "T", Status: "execute", Raw: map[string]any{}}
	s := TaskSummaryOf(ti, nil, "")
	if s["implDone"].(int) != 1 || s["implTotal"].(int) != 2 {
		t.Fatalf("impl 进度 = (%v, %v)，want (1, 2)", s["implDone"], s["implTotal"])
	}
	plain := t.TempDir()
	ti2 := &TaskInfo{DirName: "t2", Directory: plain, Title: "T2", Status: "plan", Raw: map[string]any{}}
	if s2 := TaskSummaryOf(ti2, nil, ""); s2["implTotal"].(int) != 0 {
		t.Fatalf("无 implement.md 应得 total=0，got %v", s2["implTotal"])
	}
}
