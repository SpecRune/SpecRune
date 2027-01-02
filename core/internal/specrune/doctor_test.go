package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
)

// doctor_test.go 覆盖 req:codex-host#codex-scope-assets：manifest 引用悬空、坏卡、证据悬空、
// 无卡 fail-soft 与 --fix 自动补卡、archive 豁免。

func newDoctorRepo(t *testing.T) string {
	t.Helper()
	isolateDoctorHome(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow, disk.DirTasks, "t-doc"), 0o700); err != nil {
		t.Fatalf("建任务目录失败: %v", err)
	}
	return root
}

func writeReport(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(disk.TasksDir(root), "t-doc", disk.DirResearch)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("建 research/ 失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("写报告失败: %v", err)
	}
}

// writeManifest 复用 compile_admission_test.go 的既有 helper。

func hasPrefixIn(list []string, prefix string) bool {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func TestDoctorHappyPath(t *testing.T) {
	root := newDoctorRepo(t)
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "spec.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeReport(t, root, "a.md", "---\nstatus: VERIFIED            # 三选一\nsources:\n  - path: docs/spec.md\n    lines: 1-2\n  - path: https://github.com/example/orca/blob/3268760/src/main/ssh/relay-protocol.ts\nrevision: a1b2c3d\n---\n\n# 结论\n")
	writeManifest(t, root, "t-doc", "implement", `{"file":".specrune/tasks/t-doc/research/a.md","reason":"r"}`)

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() || len(res.Warnings) != 0 || len(res.Fixed) != 0 {
		t.Fatalf("合法卡应全绿，实际 errors=%v warnings=%v fixed=%v", res.Errors, res.Warnings, res.Fixed)
	}
}

func TestDoctorNoCardWarnThenFix(t *testing.T) {
	root := newDoctorRepo(t)
	writeReport(t, root, "old.md", "# 旧格式报告\n没有卡。\n")

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() {
		t.Fatalf("无卡是 warning 不是 error: %v", res.Errors)
	}
	if !hasPrefixIn(res.Warnings, ".specrune/tasks/t-doc/research/old.md") {
		t.Fatalf("缺无卡警告: %v", res.Warnings)
	}

	res, err = Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if !res.OK() || len(res.Fixed) != 1 {
		t.Fatalf("应补 1 张卡: errors=%v fixed=%v", res.Errors, res.Fixed)
	}
	raw, err := os.ReadFile(filepath.Join(disk.TasksDir(root), "t-doc", disk.DirResearch, "old.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.HasPrefix(got, "---\nstatus: INCONCLUSIVE\nsources: []\nrevision: ") {
		t.Fatalf("补卡头不对: %q", got[:80])
	}
	if !strings.Contains(got, "auto: true\n---\n# 旧格式报告") {
		t.Fatalf("补卡应前置且保留原文: %q", got)
	}

	// 补出的卡必须被后续运行当作合法卡：不再警告、不重复补。
	res, err = Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() || len(res.Warnings) != 0 {
		t.Fatalf("auto 卡应合法: errors=%v warnings=%v", res.Errors, res.Warnings)
	}
}

func TestDoctorBadCards(t *testing.T) {
	root := newDoctorRepo(t)
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "spec.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		body   string
		errHas string
	}{
		{"status 非三值", "---\nstatus: FOUND\nsources: []\nrevision: abc\n---\nx", "非三值"},
		{"VERIFIED 空 sources 列表", "---\nstatus: VERIFIED\nsources: []\nrevision: abc\n---\nx", "sources 为空"},
		{"VERIFIED 缺 sources 键", "---\nstatus: VERIFIED\nrevision: abc\n---\nx", "sources 为空"},
		{"revision 缺失", "---\nstatus: NOT_FOUND\nsources: []\n---\nx", "revision 缺失"},
		{"条目缺 path", "---\nstatus: VERIFIED\nsources:\n  - file: docs/spec.md\nrevision: abc\n---\nx", "条目缺 path"},
		{"证据悬空", "---\nstatus: VERIFIED\nsources:\n  - path: docs/gone.md\nrevision: abc\n---\nx", "证据悬空"},
	}
	for _, tc := range cases {
		writeReport(t, root, tc.name+".md", tc.body)
	}
	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if res.OK() {
		t.Fatalf("坏卡应报 error: %v", res)
	}
	for _, tc := range cases {
		if !hasPrefixIn(res.Errors, ".specrune/tasks/t-doc/research/"+tc.name+".md") {
			t.Errorf("%s: 未报出（期望含 %q）: %v", tc.name, tc.errHas, res.Errors)
		}
	}
}

func TestDoctorManifestDangling(t *testing.T) {
	root := newDoctorRepo(t)
	writeManifest(t, root, "t-doc", "implement", `{"file":".specrune/tasks/t-doc/research/gone.md","reason":"r"}`)
	writeManifest(t, root, "t-doc", "check", `{"file":".specrune/spec/gone.md","reason":"r"}`)

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !hasPrefixIn(res.Errors, ".specrune/tasks/t-doc/implement.jsonl") || !hasPrefixIn(res.Errors, ".specrune/tasks/t-doc/check.jsonl") {
		t.Fatalf("两份 manifest 悬空都应报出: %v", res.Errors)
	}
}

// TestDoctorManifestBadRowIsError：坏行与引用悬空同级——清单比子代理实际拿到的上下文多，
// doctor 必须说出来，且点明是第几行。
func TestDoctorManifestBadRowIsError(t *testing.T) {
	root := newDoctorRepo(t)
	writeManifest(t, root, "t-doc", "implement", "{not json\n{\"reason\": \"没有 file\"}")

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	var hits []string
	for _, e := range res.Errors {
		if strings.HasPrefix(e, ".specrune/tasks/t-doc/implement.jsonl") {
			hits = append(hits, e)
		}
	}
	if len(hits) != 2 {
		t.Fatalf("每条坏行各报 1 条 implement.jsonl 的 error，实际 %v", res.Errors)
	}
	if !strings.Contains(hits[0], "第 1 行") || !strings.Contains(hits[1], "第 2 行") {
		t.Errorf("error 应逐条点明行号，实际 %q / %q", hits[0], hits[1])
	}
}

func TestDoctorArchiveAndEmptyExempt(t *testing.T) {
	root := newDoctorRepo(t)
	// archive 下的旧报告不改写、不追责（req:codex-host#codex-scope-assets）。
	archDir := filepath.Join(disk.ArchiveDir(root), "2026-10", "t-old", disk.DirResearch)
	if err := os.MkdirAll(archDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archDir, "old.md"), []byte("# 无卡旧档\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() || len(res.Warnings) != 0 {
		t.Fatalf("archive 应豁免: errors=%v warnings=%v", res.Errors, res.Warnings)
	}

	empty := t.TempDir()
	res, err = Doctor(empty, false)
	if err != nil {
		t.Fatalf("空项目 Doctor: %v", err)
	}
	if !res.OK() {
		t.Fatalf("空项目应恒绿: %v", res.Errors)
	}
}

// TestDoctorResearchLaneOutOfBounds：research/ 是报告车道，子目录与非 .md 条目都是
// 越界产物，记 errors（req:codex-host#codex-scope-assets）；--fix 只报不删。
func TestDoctorResearchLaneOutOfBounds(t *testing.T) {
	root := newDoctorRepo(t)
	researchDir := filepath.Join(disk.TasksDir(root), "t-doc", disk.DirResearch)
	if err := os.MkdirAll(filepath.Join(researchDir, "_refs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(researchDir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !hasPrefixIn(res.Errors, ".specrune/tasks/t-doc/research/_refs") {
		t.Errorf("research/ 子目录应报 error: %v", res.Errors)
	}
	if !hasPrefixIn(res.Errors, ".specrune/tasks/t-doc/research/notes.txt") {
		t.Errorf("research/ 非 .md 条目应报 error: %v", res.Errors)
	}
	if res.OK() {
		t.Fatal("越界产物应使 doctor 不 OK")
	}

	res, err = Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(researchDir, "_refs")); statErr != nil {
		t.Errorf("--fix 不得删除越界目录: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(researchDir, "notes.txt")); statErr != nil {
		t.Errorf("--fix 不得删除越界文件: %v", statErr)
	}
	if !hasPrefixIn(res.Errors, ".specrune/tasks/t-doc/research/notes.txt") {
		t.Errorf("--fix 后越界条目仍应报 error: %v", res.Errors)
	}
	if len(res.Fixed) != 0 {
		t.Errorf("--fix 不得修越界产物: %v", res.Fixed)
	}
}

// TestDoctorResearchLaneClean：干净的 .md-only research 车道零误报。
func TestDoctorResearchLaneClean(t *testing.T) {
	root := newDoctorRepo(t)
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "spec.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeReport(t, root, "clean.md", "---\nstatus: VERIFIED\nsources:\n  - path: docs/spec.md\nrevision: abc\n---\nx")

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() || len(res.Warnings) != 0 {
		t.Fatalf("干净 .md-only research 应无 error/warning: errors=%v warnings=%v", res.Errors, res.Warnings)
	}
}

// TestDoctorWarnsLegacyRootResearch：活跃任务根 research-<slug>.md 是历史兼容命名，
// 面板能读但不再是新产物形态；doctor 给 warning 提示迁移，不是 error。
func TestDoctorWarnsLegacyRootResearch(t *testing.T) {
	root := newDoctorRepo(t)
	taskDir := filepath.Join(disk.TasksDir(root), "t-doc")
	if err := os.WriteFile(filepath.Join(taskDir, "research-legacy.md"), []byte("# legacy\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() {
		t.Fatalf("旧根命名只是 warning，不应进 errors: %v", res.Errors)
	}
	if len(res.Warnings) != 1 {
		t.Fatalf("应恰好 1 条迁移警告: %v", res.Warnings)
	}
	w := res.Warnings[0]
	if !strings.HasPrefix(w, ".specrune/tasks/t-doc/research-legacy.md") {
		t.Fatalf("警告定位不对: %q", w)
	}
	if !strings.Contains(w, "research/legacy.md") {
		t.Fatalf("警告应给出迁移落点 research/legacy.md: %q", w)
	}
}

// TestDoctorRootResearchCompatibleNoWarn：research.md 是单报告兼容形态，任务根没有
// 旧命名时零告警。
func TestDoctorRootResearchCompatibleNoWarn(t *testing.T) {
	root := newDoctorRepo(t)
	if err := os.WriteFile(filepath.Join(disk.TasksDir(root), "t-doc", "research.md"), []byte("# report\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() || len(res.Warnings) != 0 {
		t.Fatalf("research.md 不应告警: errors=%v warnings=%v", res.Errors, res.Warnings)
	}
}

// TestDoctorArchiveIgnoresLegacyRootResearch：archive/ 豁免旧根命名的迁移提醒。
func TestDoctorArchiveIgnoresLegacyRootResearch(t *testing.T) {
	root := newDoctorRepo(t)
	archTask := filepath.Join(disk.ArchiveDir(root), "2026-10", "t-old")
	if err := os.MkdirAll(archTask, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archTask, "research-legacy.md"), []byte("# old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() || len(res.Warnings) != 0 {
		t.Fatalf("archive 应豁免旧根命名提醒: errors=%v warnings=%v", res.Errors, res.Warnings)
	}
}

func TestParseEvidenceCard(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want session.EvidenceCard
	}{
		{
			name: "模板示例卡（带行内注释）",
			in:   "---\nstatus: VERIFIED            # VERIFIED | INCONCLUSIVE | NOT_FOUND\nsources:                    # files\n  - path: core/x.go\n    lines: 654-682\nrevision: a1b2c3d           # git rev\n---\n",
			want: session.EvidenceCard{Has: true, Status: "VERIFIED", Revision: "a1b2c3d", Paths: []string{"core/x.go"}},
		},
		{
			name: "无 frontmatter",
			in:   "# 标题\n正文\n",
			want: session.EvidenceCard{},
		},
		{
			name: "未闭合 --- 不算卡",
			in:   "---\nstatus: VERIFIED\n正文没有闭合线\n",
			want: session.EvidenceCard{},
		},
		{
			name: "开头带 U+FEFF BOM 的卡",
			in:   "\uFEFF---\nstatus: VERIFIED\nsources:\n  - path: core/x.go\nrevision: a1b2c3d\n---\n",
			want: session.EvidenceCard{Has: true, Status: "VERIFIED", Revision: "a1b2c3d", Paths: []string{"core/x.go"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := session.ParseEvidenceCard(tc.in)
			if got.Has != tc.want.Has || got.Status != tc.want.Status || got.Revision != tc.want.Revision ||
				got.BadEntry != tc.want.BadEntry {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if len(got.Paths) != len(tc.want.Paths) {
				t.Fatalf("paths got %v, want %v", got.Paths, tc.want.Paths)
			}
			for i := range got.Paths {
				if got.Paths[i] != tc.want.Paths[i] {
					t.Fatalf("paths got %v, want %v", got.Paths, tc.want.Paths)
				}
			}
		})
	}
}

// TestDoctorReportsProjectDisabled 覆盖项目级禁用的 doctor 输出：
// 缺 .specrune/ 与标记文件都报告 disabled 状态与原因，且不算错误。
func TestDoctorReportsProjectDisabled(t *testing.T) {
	root := t.TempDir()
	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.Disabled || !strings.Contains(res.DisabledReason, disk.DirWorkflow) {
		t.Fatalf("缺 .specrune/ 应报告禁用与原因，got disabled=%v reason=%q", res.Disabled, res.DisabledReason)
	}
	if !res.OK() {
		t.Fatalf("禁用不是错误，errors=%v", res.Errors)
	}

	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err = Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Disabled {
		t.Fatalf("已初始化且无标记时不应禁用: %q", res.DisabledReason)
	}

	if err := os.WriteFile(filepath.Join(root, disk.FileProjectDisabled), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Disabled || !strings.Contains(res.DisabledReason, disk.FileProjectDisabled) {
		t.Fatalf("标记文件应报告禁用与原因，got disabled=%v reason=%q", res.Disabled, res.DisabledReason)
	}
	if !res.OK() {
		t.Fatalf("禁用不是错误，errors=%v", res.Errors)
	}
}

// TestDoctorWarnsUnknownDispatchPhases 钉住 Phase 3 边界：dispatch 下只认
// mode / research / implement / check，未知键（如 finish）是 warning 而非 error。
func TestDoctorWarnsUnknownDispatchPhases(t *testing.T) {
	root := newDoctorRepo(t)
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	cfg := "dispatch:\n  finish: inline\n  plan: auto\n"
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileConfig), []byte(cfg), 0o600); err != nil {
		t.Fatalf("写 config.yaml 失败: %v", err)
	}

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if !res.OK() {
		t.Fatalf("未知 dispatch 键只是 warning，不应进 errors: %v", res.Errors)
	}
	for _, key := range []string{"dispatch.finish", "dispatch.plan"} {
		if !hasPrefixIn(res.Warnings, key) {
			t.Errorf("缺 %s 的警告: %v", key, res.Warnings)
		}
	}
	for _, w := range res.Warnings {
		if strings.HasPrefix(w, "dispatch.") && !hasNorm(w, "Phase 3") {
			t.Errorf("dispatch 警告未提示 Phase 3 没有派发行为: %q", w)
		}
	}
}

// TestDoctorConfigParseErrorIsError 钉住解析失败的去向：配置读不出来时
// 用户必须看到 error（退出码 1），不能静默按默认配置继续。
func TestDoctorConfigParseErrorIsError(t *testing.T) {
	root := newDoctorRepo(t)
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileConfig), []byte("not a mapping\n"), 0o600); err != nil {
		t.Fatalf("写 config.yaml 失败: %v", err)
	}

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if res.OK() {
		t.Fatal("config 解析失败应进 errors")
	}
	if !hasPrefixIn(res.Errors, "解析 ") {
		t.Errorf("errors 未带解析失败原因: %v", res.Errors)
	}
}
