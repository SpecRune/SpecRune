package trellis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 这些测试锁定的是与上游 `.trellis/scripts/add_session.py` 的**字节级**契约。
//
// 期望值不是「照着实现写出来的」，而是拿上游 Python 实现算出来再抄进来的：
// 它们是同一条命令在两种实现下运行的结果比对（见下方注释里逐个标注的
// 上游调用）。任何一条断言失败都意味着两个工具会互相认不出对方的记录——
// 而那种失配的症状是「重试变成重复追加」，只在跨工具或跨天时才出现。

// TestFingerprintMatchesUpstream 锁定指纹与上游逐字节一致。
//
// 上游算这些值的调用：
//
//	p = _fingerprint_payload(developer, title, summary, package, branch,
//	    evidence, changes, extra, tests, next_steps, idem)
//	json.dumps(p, sort_keys=True, ensure_ascii=False)
//	compute_record_fingerprint(p)      # v2，无日期
//	compute_legacy_fingerprint(p, d)   # v1，含日期
//
// 最容易写错的地方是分隔符：Python 的默认是 `", "` / `": "`（带空格），
// Go `encoding/json` 不带。差一个空格，指纹就完全是另一个值。
func TestFingerprintMatchesUpstream(t *testing.T) {
	cases := []struct {
		name      string
		developer string
		title     string
		summary   string
		pkg       string
		branch    string
		evidence  []CommitEvidence
		changes   []string
		extra     string
		tests     []string
		nextSteps []string
		idemKey   string

		wantJSON   string
		wantFP     string
		wantLegacy string
	}{
		{
			name: "plain", developer: "alice", title: "Fix login", summary: "Did the thing.",
			pkg: "cli", branch: "feat/x",
			evidence:  []CommitEvidence{{OID: "abc1234", Subject: "fix(cli): stop truncating"}},
			changes:   []string{"did X", "did Y"},
			tests:     []string{"ran T"},
			nextSteps: []string{"do Z"},
			wantJSON:  `{"branch": "feat/x", "changes": ["did X", "did Y"], "commits": [["abc1234", "fix(cli): stop truncating"]], "developer": "alice", "extra": "", "idempotency_key": "", "next_steps": ["do Z"], "package": "cli", "summary": "Did the thing.", "tests": ["ran T"], "title": "Fix login"}`,
			wantFP:    "e626b1494e218898", wantLegacy: "6b57161ea36ab838",
		},
		{
			// 折叠空白、非 ASCII、以及反斜杠：分别是 `" ".join(x.split())`、
			// `ensure_ascii=False`、以及 JSON 转义三处规则的交叉点。
			name: "unicode-and-ws", developer: "张三", title: "修复 阈值 解析",
			summary:  "多  空格\n换行\t制表",
			changes:  []string{"处理 中文 | 竖线", `back\slash`},
			wantJSON: `{"branch": "", "changes": ["处理 中文 | 竖线", "back\\slash"], "commits": [], "developer": "张三", "extra": "", "idempotency_key": "", "next_steps": [], "package": "", "summary": "多 空格 换行 制表", "tests": [], "title": "修复 阈值 解析"}`,
			wantFP:   "ece5510aea3e3607", wantLegacy: "e224719e92e3e02f",
		},
		{
			name: "extra-content", developer: "bob", title: "T", summary: "S",
			extra: "freeform\nbody", idemKey: "k-1.2_3",
			wantJSON: `{"branch": "", "changes": [], "commits": [], "developer": "bob", "extra": "freeform body", "idempotency_key": "k-1.2_3", "next_steps": [], "package": "", "summary": "S", "tests": [], "title": "T"}`,
			wantFP:   "135976ee96e8377c", wantLegacy: "cdfc43cd92d0417a",
		},
		{
			name: "empty", developer: "carol",
			wantJSON: `{"branch": "", "changes": [], "commits": [], "developer": "carol", "extra": "", "idempotency_key": "", "next_steps": [], "package": "", "summary": "", "tests": [], "title": ""}`,
			wantFP:   "d0deb77e387eebee", wantLegacy: "48b65474ab942330",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			payload := fingerprintPayload(
				c.developer, c.title, c.summary, c.pkg, c.branch, c.evidence,
				c.changes, c.extra, c.tests, c.nextSteps, c.idemKey)

			if got := pyJSONDumps(payload); got != c.wantJSON {
				t.Errorf("JSON 不一致\n got: %s\nwant: %s", got, c.wantJSON)
			}
			if got := computeRecordFingerprint(payload); got != c.wantFP {
				t.Errorf("v2 指纹不一致: got %s want %s", got, c.wantFP)
			}
			if got := computeLegacyFingerprint(payload, "2026-09-24"); got != c.wantLegacy {
				t.Errorf("v1 指纹不一致: got %s want %s", got, c.wantLegacy)
			}
		})
	}
}

// TestRenderSessionContentMatchesUpstream 锁定条目渲染与上游逐字节一致。
//
// 期望值是上游 `generate_session_content` 的输出原文。条目的形状是契约：
// `## Session N:` 供编号推导，标记供重试收敛，三个段落供人和 model 阅读。
const wantRenderA = "\n\n## Session 7: Session title\n" +
	"<!-- trellis-session: v=2 fp=0123456789abcdef -->\n" +
	"\n" +
	"**Date**: 2026-09-24\n" +
	"**Task**: Session title\n" +
	"**Package**: cli\n" +
	"**Branch**: `feat/x`\n" +
	"\n" +
	"### Summary\n" +
	"\n" +
	"Did the thing.\n" +
	"\n" +
	"### Main Changes\n" +
	"\n" +
	"- did X\n" +
	"- did Y\n" +
	"\n" +
	"### Git Commits\n" +
	"\n" +
	"| Hash | Message |\n" +
	"|------|---------|\n" +
	"| `abc1234` | fix(cli): stop truncating the manifest |\n" +
	"| `def5678` | chore: bump \\| table\\\\safe |\n" +
	"\n" +
	"### Testing\n" +
	"\n" +
	"- [OK] ran T\n" +
	"\n" +
	"### Status\n" +
	"\n" +
	"[OK] **Completed**\n" +
	"\n" +
	"### Next Steps\n" +
	"\n" +
	"- do Z\n"

// wantRenderB 覆盖「没有提交的规划会话」与「自由格式正文」两条分支。
const wantRenderB = "\n\n## Session 1: Planning\n" +
	"<!-- trellis-session: v=2 fp=fedcba9876543210 -->\n" +
	"\n" +
	"**Date**: 2026-09-24\n" +
	"**Task**: Planning\n" +
	"\n" +
	"### Summary\n" +
	"\n" +
	"No commits yet.\n" +
	"\n" +
	"### Main Changes\n" +
	"\n" +
	"freeform\nbody line\n" +
	"\n" +
	"### Git Commits\n" +
	"\n" +
	"(No commits - planning session)\n" +
	"\n" +
	"### Status\n" +
	"\n" +
	"[OK] **Completed**\n"

func TestRenderSessionContentMatchesUpstream(t *testing.T) {
	evidence := []CommitEvidence{
		{OID: "abc1234", Subject: "fix(cli): stop truncating the manifest"},
		{OID: "def5678", Subject: "chore: bump | table\\safe"},
	}
	gotA := generateSessionContent(7, "Session title", evidence, "Did the thing.",
		"2026-09-24", renderMarker("0123456789abcdef"), "cli", "feat/x",
		[]string{"did X", "did Y"}, "", []string{"ran T"}, []string{"do Z"})
	if gotA != wantRenderA {
		t.Errorf("带提交的条目与上游不一致\n got: %q\nwant: %q", gotA, wantRenderA)
	}

	gotB := generateSessionContent(1, "Planning", nil, "No commits yet.",
		"2026-09-24", renderMarker("fedcba9876543210"), "", "",
		nil, "freeform\nbody line", nil, nil)
	if gotB != wantRenderB {
		t.Errorf("规划会话条目与上游不一致\n got: %q\nwant: %q", gotB, wantRenderB)
	}
}

// TestPyJSONDumpsEscaping 逐条覆盖 Python `ensure_ascii=False` 的转义集合。
//
// Go 的 `encoding/json` 会额外转义 `<`、`>`、`&`（HTML 安全）与
// U+2028/U+2029。多转一个字符就会让指纹与上游对不上，所以这里是手写的
// 编码器，而它的正确性必须被钉住。
func TestPyJSONDumpsEscaping(t *testing.T) {
	cases := []struct{ in, want string }{
		{`a"b`, `"a\"b"`},
		{`a\b`, `"a\\b"`},
		{"a\nb", `"a\nb"`},
		{"a\rb", `"a\rb"`},
		{"a\tb", `"a\tb"`},
		{"a\bb", `"a\bb"`},
		{"a\fb", `"a\fb"`},
		{"a\x01b", `"a\u0001b"`},
		{"a\x1fb", `"a\u001fb"`},
		// 这些是 Go 会多转、Python 不会转的字符。
		{"<>&", `"<>&"`},
		{"\u2028\u2029", "\"\u2028\u2029\""},
		{"中文", `"中文"`},
		{"\x7f", "\"\x7f\""},
	}
	for _, c := range cases {
		if got := pyJSONString(c.in); got != c.want {
			t.Errorf("pyJSONString(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

// TestPyJSONDumpsSeparators 钉住分隔符与键序（sort_keys）。
func TestPyJSONDumpsSeparators(t *testing.T) {
	got := pyJSONDumps(map[string]any{"b": []any{"1", "2"}, "a": "x"})
	want := `{"a": "x", "b": ["1", "2"]}`
	if got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

// TestPyReadLines 钉住 `read_text().splitlines()` 的两条语义。
func TestPyReadLines(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},         // 结尾换行不产生空行
		{"a\n\n", []string{"a", ""}},   // 但中间的空行要保留
		{"a\r\nb", []string{"a", "b"}}, // 通用换行：CRLF 折成 LF
		{"a\rb", []string{"a", "b"}},   // 孤立 CR 也算换行
		{"\n", []string{""}},
		{"a\r\nb\r\n", []string{"a", "b"}},
	}
	for _, c := range cases {
		got := PyReadLines(c.in)
		if len(got) != len(c.want) {
			t.Errorf("PyReadLines(%q) = %q, want %q", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("PyReadLines(%q)[%d] = %q, want %q", c.in, i, got[i], c.want[i])
			}
		}
	}
}

// TestParseCommitTokens 覆盖 OID 的边界与去重。
func TestParseCommitTokens(t *testing.T) {
	if toks, err := parseCommitTokens("-"); err != nil || len(toks) != 0 {
		t.Errorf("`-` 应当表示无提交，得到 %v / %v", toks, err)
	}
	if toks, err := parseCommitTokens(""); err != nil || len(toks) != 0 {
		t.Errorf("空值应当表示无提交，得到 %v / %v", toks, err)
	}
	toks, err := parseCommitTokens("ABCDEF1, abcdef1 ,deadbeefdeadbeefdeadbeefdeadbeefdeadbeef")
	if err != nil {
		t.Fatalf("不该失败: %v", err)
	}
	// 大小写归一后的重复项要被去掉。
	if len(toks) != 2 || toks[0] != "abcdef1" {
		t.Errorf("去重/小写化失败: %v", toks)
	}
	// 6 位太短、41 位太长、含非法字符都要拒绝。
	for _, bad := range []string{"abcde", strings.Repeat("a", 41), "0xZZZZZZ", "abcdefg"} {
		if _, err := parseCommitTokens(bad); err == nil {
			t.Errorf("%q 应当被拒绝", bad)
		}
	}
}

// TestResolveEffectiveMarkerAcceptsLegacy 确认 v1 标记仍能被认出。
//
// v1 的指纹把日历日期混进了输入，所以读取时必须从条目自己的
// `**Date**:` 行把那个日期恢复出来再重算。若这条路径坏了，一条「用旧版
// 工具写下、还没提交」的记录会被当成不存在，于是重试变成重复追加。
func TestResolveEffectiveMarkerAcceptsLegacy(t *testing.T) {
	devDir := t.TempDir()
	payload := fingerprintPayload("alice", "T", "S", "", "", nil, nil, "", nil, nil, "")
	legacyFP := computeLegacyFingerprint(payload, "2026-09-24")
	legacyMarker := sessionMarkerPrefix + " fp=" + legacyFP + " -->"

	body := "## Session 1: T\n" + legacyMarker + "\n\n**Date**: 2026-09-24\n**Task**: T\n"
	if err := WriteTextHostNewline(devDir+"/"+FileJournal+"1.md", body, 0o644); err != nil {
		t.Fatal(err)
	}

	v2 := renderMarker(computeRecordFingerprint(payload))
	got, err := ResolveEffectiveMarker(devDir, payload, v2)
	if err != nil {
		t.Fatalf("不该失败: %v", err)
	}
	if got != legacyMarker {
		t.Errorf("应当认出 v1 标记 %q，实际得到 %q", legacyMarker, got)
	}

	// 日期对不上时不该被认领：那是别人的记录。
	other := fingerprintPayload("alice", "T", "S", "", "", nil, nil, "", nil, nil, "")
	otherFP := computeLegacyFingerprint(other, "2020-01-01")
	otherMarker := sessionMarkerPrefix + " fp=" + otherFP + " -->"
	if err := WriteTextHostNewline(devDir+"/"+FileJournal+"2.md",
		"## Session 2: T\n"+otherMarker+"\n\n**Date**: 2026-09-24\n", 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveEffectiveMarker(devDir, payload, v2)
	if err != nil {
		t.Fatalf("不该失败: %v", err)
	}
	if got != legacyMarker {
		t.Errorf("只有指纹真的匹配才该被认领，实际得到 %q", got)
	}
}

// TestSafeTrellisPathsScope 确认自动提交不会越界 stage。
//
// 这是上游 #303 的核心约束：并行窗口里别的任务目录的脏改动不该被卷进
// 当前会话的 commit。传了 taskName 时只能出现那一个任务目录。
func TestSafeTrellisPathsScope(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{
		DirWorkflow + "/workspace/alice",
		DirWorkflow + "/tasks/01-01-mine",
		DirWorkflow + "/tasks/02-02-other",
		DirWorkflow + "/tasks/archive/2026-09/shipped",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{
		DirWorkflow + "/.developer",
		DirWorkflow + "/workspace/alice/index.md",
		DirWorkflow + "/workspace/alice/journal-1.md",
	} {
		full := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "x"
		if strings.HasSuffix(f, FileDeveloper) {
			body = "name=alice\ninitialized_at=2026-09-24T00:00:00\n"
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	narrow := SafeTrellisPathsToAdd(root, "01-01-mine")
	joined := strings.Join(narrow, " ")
	if !strings.Contains(joined, ".trellis/workspace/alice/journal-1.md") ||
		!strings.Contains(joined, ".trellis/workspace/alice/index.md") {
		t.Errorf("应当 stage 开发者的 journal 与 index: %v", narrow)
	}
	if !strings.Contains(joined, ".trellis/tasks/01-01-mine") {
		t.Errorf("应当 stage 当前任务目录: %v", narrow)
	}
	if strings.Contains(joined, "02-02-other") {
		t.Errorf("绝不能 stage 别的任务目录（上游 #303）: %v", narrow)
	}
}
