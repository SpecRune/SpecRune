package specrune

// 本文件锁住附录切分在 `materializeFile` 里的接线形状（design「输出形状」「账本」）。
//
// 三条不变式：附录正文不进块、指针行含 `path:start-end`、不含附录的文件逐字节不变。
// 第三条是这次改动的核心风险——`materializeFile` 是所有注入的必经之路，切分逻辑
// 一旦对普通文件也有副作用，整条注入链的字节稳定性（prefix cache）就没了。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/spec"
)

// 附录正文不进块，块尾换成一行指针；账本随快照落盘。
func TestAppendixNotInjectedBodyGetsPointer(t *testing.T) {
	root, taskDir := compileFixture(t, "appendix")
	const rel = ".specrune/spec/backend/with-appendix.md"
	const marker = "APPENDIX-MARKER-9911"
	body := "# 规范\n\n正文内容\n\n"
	writeSpecFile(t, root, rel, body+"## 附录\n\n"+marker+"\n")
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "带附录的规范"}`, rel))

	res := compileFor(t, root, taskDir, "implement")

	if strings.Contains(res.Block, marker) {
		t.Fatalf("附录正文不得进块（附录是史料，正文才是可执行契约）：\n%s", res.Block)
	}
	if !strings.Contains(res.Block, "正文内容") {
		t.Fatalf("正文必须照旧注入：\n%s", res.Block)
	}
	// 指针必须能直接喂给 `read <path>:start-end`，且行号是全文 1-based。
	pointer := fmt.Sprintf("[SpecRune: appendix omitted (lines 5-7, %d bytes) — read %s:5-7 when needed]",
		len("## 附录\n\n"+marker+"\n"), rel)
	if !strings.Contains(res.Block, pointer) {
		t.Fatalf("块尾缺少指针行 %q：\n%s", pointer, res.Block)
	}
	// 截断提示与附录指针的先后顺序在 TestAppendixPointerAfterTruncateNotice 里钉住：
	// 该用例需要正文超上限才触发，本用例正文只有几十字节。

	entry := entryFor(t, res, rel)
	if entry.Appendix == nil {
		t.Fatalf("附录事实必须进账本，实际 %+v", entry)
	}
	if entry.Appendix.StartLine != 5 || entry.Appendix.EndLine != 7 ||
		entry.Appendix.Reason != spec.AppendixDeferred || entry.Appendix.Bytes == 0 {
		t.Fatalf("附录段级字段不符：%+v", entry.Appendix)
	}
	if entry.Truncated {
		t.Errorf("切分不是截断：正文完整注入时 Truncated 必须为 false")
	}

	// 落盘形态也是契约：键名 `appendix` + startLine/endLine/bytes/reason。
	raw, err := os.ReadFile(snapshotPath(root, res.Snapshot.Meta.ID))
	if err != nil {
		t.Fatalf("读取快照失败: %v", err)
	}
	var probe struct {
		Entries []struct {
			File     string `json:"file"`
			Appendix *struct {
				StartLine int    `json:"startLine"`
				EndLine   int    `json:"endLine"`
				Bytes     int    `json:"bytes"`
				Reason    string `json:"reason"`
			} `json:"appendix"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatalf("快照 JSON 非法: %v", err)
	}
	found := false
	for _, e := range probe.Entries {
		if e.File != rel {
			continue
		}
		found = true
		if e.Appendix == nil || e.Appendix.StartLine != 5 || e.Appendix.Reason != spec.AppendixDeferred {
			t.Fatalf("磁盘快照里的 appendix 键不符：%+v", e.Appendix)
		}
	}
	if !found {
		t.Fatalf("快照里没有 %s 的条目：%+v", rel, probe.Entries)
	}
}

// 任务产物不切：作者与读者是同一批人，切了会找不到自己刚写的验收标准（design「适用范围」）。
func TestAppendixSkippedForArtifact(t *testing.T) {
	root, taskDir := compileFixture(t, "artifact")
	const marker = "ARTIFACT-APPENDIX-7731"
	if err := os.WriteFile(filepath.Join(disk.TasksDir(root), taskDir, disk.FilePRD),
		[]byte("# PRD\n\n需求\n\n## 附录\n\n"+marker+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := ".specrune/spec/backend/plain.md"
	writeSpecFile(t, root, plain, "# 规范\n\n正文\n")
	writeManifest(t, root, taskDir, "implement", fmt.Sprintf(`{"file": %q, "reason": "陪跑"}`, plain))

	res := compileFor(t, root, taskDir, "implement")

	if !strings.Contains(res.Block, marker) {
		t.Fatalf("任务产物不该被切分，附录应原样注入：\n%s", res.Block)
	}
	if strings.Contains(res.Block, "appendix omitted") {
		t.Fatalf("任务产物不该产生附录指针：\n%s", res.Block)
	}
	entry := entryFor(t, res, ".specrune/tasks/"+taskDir+"/"+disk.FilePRD)
	if entry == nil {
		t.Fatalf("产物条目缺失：%+v", res.Entries)
	}
	if entry.Appendix != nil {
		t.Fatalf("产物条目不该带 appendix：%+v", entry.Appendix)
	}
}

// 中段附录：不切分、整文件照旧注入、告警说进 Warnings（切了就把后面的正文丢了）。
func TestAppendixNotTrailingWarnsAndInjectsWhole(t *testing.T) {
	root, taskDir := compileFixture(t, "midappendix")
	const rel = ".specrune/spec/backend/mid.md"
	const marker = "MID-APPENDIX-5521"
	writeSpecFile(t, root, rel, "# 规范\n\n## 附录\n\n"+marker+"\n\n## 后续\n\n更重要\n")
	writeManifest(t, root, taskDir, "implement", fmt.Sprintf(`{"file": %q, "reason": "中段附录"}`, rel))

	res := compileFor(t, root, taskDir, "implement")

	if !strings.Contains(res.Block, marker) || !strings.Contains(res.Block, "更重要") {
		t.Fatalf("未切分时整文件都要注入：\n%s", res.Block)
	}
	if !hasPrefixIn(res.Warnings, "appendix-not-trailing: "+rel) {
		t.Fatalf("未切分必须告警 %q，实际 %v", "appendix-not-trailing: "+rel, res.Warnings)
	}
	if entry := entryFor(t, res, rel); entry != nil && entry.Appendix != nil {
		t.Fatalf("未切分时不该挂附录账本：%+v", entry.Appendix)
	}
}

// R5：不含附录的文件注入逐字节不变。
func TestNoAppendixBytesUnchanged(t *testing.T) {
	root, taskDir := compileFixture(t, "noappendix")
	const rel = ".specrune/spec/backend/plain.md"
	const body = "# 规范\n\n正文\n\n### 子标题\n\n细节\n"
	writeSpecFile(t, root, rel, body)
	writeManifest(t, root, taskDir, "implement", fmt.Sprintf(`{"file": %q, "reason": "无附录"}`, rel))

	res := compileFor(t, root, taskDir, "implement")

	want := "=== " + rel + " ===\n" + body
	if !strings.Contains(res.Block, want) {
		t.Fatalf("不含附录的文件必须逐字节不变\n块内容:\n%q\n期望包含:\n%q", res.Block, want)
	}
	if entry := entryFor(t, res, rel); entry == nil || entry.Appendix != nil {
		t.Fatalf("无附录时账本不该有 appendix 键：%+v", entry)
	}
}

// 指针行放不下预算：正文照旧注入，附录事实降级 Warnings（fail-visible 但不破顶）。
func TestAppendixPointerDegradesWhenBudgetTight(t *testing.T) {
	root, taskDir := compileFixture(t, "appxbudget")
	const rel = ".specrune/spec/backend/big.md"
	writeSpecFile(t, root, rel, "# 规范\n\n"+strings.Repeat("正文", 40)+"\n\n## 附录\n\n"+strings.Repeat("史料", 40)+"\n")
	writeManifest(t, root, taskDir, "implement", fmt.Sprintf(`{"file": %q, "reason": "切分"}`, rel))

	// 先用默认预算量出「含指针」的总字节，再把预算收到指针差一点放不下为止。
	// 直接算块长要对齐 artifact 条目的 HeaderLabel 与分隔符，两段式量法不靠猜。
	full := compileFor(t, root, taskDir, "implement")
	i := strings.Index(full.Block, "[SpecRune: appendix omitted")
	if i < 0 {
		t.Fatalf("前提不成立：默认预算下应有附录指针：\n%s", full.Block)
	}
	// 指针行本身的字节数（不含分隔符）：从块里量，不手写文案。
	end := strings.Index(full.Block[i:], "]")
	budget := len(full.Block) - (end + 1)

	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: "implement", Budget: budget})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if res.Bytes > budget {
		t.Fatalf("预算硬顶被顶穿：res.Bytes=%d > %d", res.Bytes, budget)
	}
	if strings.Contains(res.Block, "appendix omitted") {
		t.Fatalf("预算放不下时指针不该进块：\n%s", res.Block)
	}
	if !strings.Contains(res.Block, "正文正文") {
		t.Fatalf("正文仍必须注入（降级的是指针，不是文件）：\n%s", res.Block)
	}
	if !hasPrefixIn(res.Warnings, "appendix pointer dropped: budget exhausted: "+rel) {
		t.Fatalf("指针被弃必须说进 Warnings，实际 %v", res.Warnings)
	}
	if entry := entryFor(t, res, rel); entry == nil || entry.Appendix != nil {
		t.Fatalf("指针没进块时账本不该声称附录已汇报：%+v", entry)
	}
}

// 正文本身超单文件上限、同时又带附录时，块尾顺序必须是「截断提示 → 换行 → 指针」，
// 且指针自成一行——子代理要把它当 `read <path>:start-end` 直接跑，粘在 `]` 后面就废了。
func TestAppendixPointerAfterTruncateNotice(t *testing.T) {
	root, taskDir := compileFixture(t, "appxtrunc")
	const rel = ".specrune/spec/backend/long.md"
	long := strings.Repeat("正文一行。\n", 4000) // 远超 max_file_bytes 24576
	writeSpecFile(t, root, rel, "# 规范\n\n"+long+"\n## 附录\n\n史料\n")
	writeManifest(t, root, taskDir, "implement", fmt.Sprintf(`{"file": %q, "reason": "长正文带附录"}`, rel))

	res := compileFor(t, root, taskDir, "implement")

	tIdx := strings.Index(res.Block, "[SpecRune: truncated at")
	pIdx := strings.Index(res.Block, "[SpecRune: appendix omitted")
	if tIdx < 0 {
		t.Fatalf("前提不成立：长正文应被截断：\n%s", res.Block[len(res.Block)-200:])
	}
	if pIdx < 0 {
		t.Fatalf("附录指针必须在场：\n%s", res.Block[len(res.Block)-200:])
	}
	if pIdx < tIdx {
		t.Fatalf("指针排在截断提示之前（截断提示要贴着被截断处）")
	}
	before := res.Block[:pIdx]
	if !strings.HasSuffix(before, "\n") {
		t.Fatalf("指针必须自成一行，实际前缀尾部 %q", before[len(before)-20:])
	}
	if strings.Contains(res.Block, "附录\n\n史料") {
		t.Fatalf("附录正文不得进块")
	}
	if entry := entryFor(t, res, rel); entry == nil || entry.Appendix == nil || !entry.Truncated {
		t.Fatalf("账本要同时记「截断」与「附录切出」：%+v", entry)
	}
}

func entryFor(t *testing.T, res *CompileResult, rel string) *SnapshotEntry {
	t.Helper()
	for i := range res.Entries {
		if res.Entries[i].File == rel {
			return &res.Entries[i]
		}
	}
	return nil
}
