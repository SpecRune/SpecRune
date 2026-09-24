package channel

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// =============================================================================
// 测试脚手架
// =============================================================================

// newStoreFixture 把 channel 根目录指到一个临时目录，并固定项目桶。
//
// 环境变量而不是包级配置：ChannelRoot / CurrentProjectKey 每次调用都读环境，
// 这正是上游的语义（supervisor 靠环境把桶传给子进程），测试沿用同一条路径
// 才不会测出一个只在测试里成立的布局。
func newStoreFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(envChannelRoot, root)
	t.Setenv(envChannelProject, "-tmp-project")
	return root
}

func mustRef(t *testing.T, name string) Ref {
	t.Helper()
	ref, err := ResolveRefForCreate(name, ResolveOptions{Scope: ScopeProject})
	if err != nil {
		t.Fatalf("解析 %q: %v", name, err)
	}
	return ref
}

func mustCreate(t *testing.T, name string, opts ...func(*CreateOptions)) Ref {
	t.Helper()
	ref := mustRef(t, name)
	if fileExists(ref.EventsPath()) {
		return ref
	}
	o := CreateOptions{Address: Address{Channel: name, ProjectKey: ref.Project}, Mutation: Mutation{By: "main"}}
	for _, f := range opts {
		f(&o)
	}
	if _, err := CreateChannel(o); err != nil {
		t.Fatalf("创建 %q: %v", name, err)
	}
	return ref
}

func eventsSeqs(t *testing.T, ref Ref) []Seq {
	t.Helper()
	events, err := ReadEvents(ref, nil)
	if err != nil {
		t.Fatalf("读取事件: %v", err)
	}
	out := make([]Seq, 0, len(events))
	for _, ev := range events {
		out = append(out, ev.SeqOr0())
	}
	return out
}

func wantSeqs(t *testing.T, got []Seq, want ...Seq) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("seq 数量 = %v，期望 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("seq = %v，期望 %v", got, want)
		}
	}
}

// =============================================================================
// seq 与侧车
// =============================================================================

// TestSidecarTracksAppends 对应上游「writes sidecar in lock-step」。
func TestSidecarTracksAppends(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "ch1")
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "ch1", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "hi",
	}); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, eventsSeqs(t, ref), 1, 2)

	raw, err := os.ReadFile(ref.SeqPath())
	if err != nil {
		t.Fatalf("读侧车: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != "2" {
		t.Fatalf("侧车 = %q，期望 \"2\"", got)
	}
}

// TestConcurrentAppendsStrictlyMonotonic 对应上游「strictly monotonic seqs
// under concurrent appends」。
func TestConcurrentAppendsStrictlyMonotonic(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "race")

	const n = 32
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := SendMessage(SendOptions{
				Address:  Address{Channel: "race", ProjectKey: ref.Project, Scope: ScopeProject},
				Mutation: Mutation{By: "main"},
				Text:     "m" + strconv.Itoa(i),
			})
			errs[i] = err
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("第 %d 次并发写入失败: %v", i, err)
		}
	}

	seqs := eventsSeqs(t, ref)
	if len(seqs) != n+1 {
		t.Fatalf("事件数 = %d，期望 %d", len(seqs), n+1)
	}
	for i, s := range seqs {
		if s != Seq(i+1) {
			t.Fatalf("第 %d 个 seq = %v，期望 %d（seq 必须严格单调无空洞）", i, s, i+1)
		}
	}
}

func TestSidecarRebuildWhenMissing(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "lazy")
	for _, text := range []string{"one", "two"} {
		if _, err := SendMessage(SendOptions{
			Address:  Address{Channel: "lazy", ProjectKey: ref.Project, Scope: ScopeProject},
			Mutation: Mutation{By: "main"}, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(ref.SeqPath()); err != nil {
		t.Fatal(err)
	}
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "lazy", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "three"}); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, eventsSeqs(t, ref), 1, 2, 3, 4)
	raw, err := os.ReadFile(ref.SeqPath())
	if err != nil {
		t.Fatalf("侧车应被重建: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != "4" {
		t.Fatalf("侧车 = %q，期望 \"4\"", got)
	}
}

func TestSidecarRebuildWhenCorrupted(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "corrupt")
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "corrupt", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ref.SeqPath(), []byte("not-a-number\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "corrupt", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "two"}); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, eventsSeqs(t, ref), 1, 2, 3)
	raw, _ := os.ReadFile(ref.SeqPath())
	if got := strings.TrimSpace(string(raw)); got != "3" {
		t.Fatalf("侧车 = %q，期望 \"3\"", got)
	}
}

func TestSidecarRepairedWhenBehind(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "behind")
	for _, text := range []string{"one", "two"} {
		if _, err := SendMessage(SendOptions{
			Address:  Address{Channel: "behind", ProjectKey: ref.Project, Scope: ScopeProject},
			Mutation: Mutation{By: "main"}, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(ref.SeqPath(), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "behind", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "three"}); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, eventsSeqs(t, ref), 1, 2, 3, 4)
	raw, _ := os.ReadFile(ref.SeqPath())
	if got := strings.TrimSpace(string(raw)); got != "4" {
		t.Fatalf("侧车 = %q，期望 \"4\"", got)
	}
}

// TestSidecarRewoundWhenAhead 覆盖「侧车超前」这条容易写错的规则：
// 必须回退到 JSONL 尾部，而不是尊重那个未来的 seq。尊重它会留出空洞，
// 而空洞会让「按 seq 连续拉取」的消费方永远等一个不会出现的事件。
func TestSidecarRewoundWhenAhead(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "ahead")
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "ahead", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ref.SeqPath(), []byte("99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "ahead", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "two"}); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, eventsSeqs(t, ref), 1, 2, 3)
	raw, _ := os.ReadFile(ref.SeqPath())
	if got := strings.TrimSpace(string(raw)); got != "3" {
		t.Fatalf("侧车 = %q，期望 \"3\"", got)
	}
}

func TestTornTailTruncated(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "torn")
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "torn", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "one"}); err != nil {
		t.Fatal(err)
	}
	file := ref.EventsPath()
	prefix, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	appendRaw(t, file, []byte(`{"seq":99,"kind":"progress","by":"w","text":"cut`))

	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "torn", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "two"}); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, eventsSeqs(t, ref), 1, 2, 3)

	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(after), string(prefix)) {
		t.Fatalf("截断必须只动尾部，不能改写已有前缀")
	}
	if strings.Contains(string(after), `"seq":99`) {
		t.Fatalf("撕裂的半条事件必须被截掉，实际内容:\n%s", after)
	}
}

// TestTornTailMidMultibyte 覆盖尾部被切在多字节字符中间的情形：截断按**字节**
// 找最后一个换行，不能先把这一截当文本处理（那样会先产生一个替换字符，
// 再拿它去找边界）。
func TestTornTailMidMultibyte(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "utf8-torn")
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "utf8-torn", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "one"}); err != nil {
		t.Fatal(err)
	}
	file := ref.EventsPath()
	prefix, _ := os.ReadFile(file)
	// 「中」的前两个字节，序列被切断。
	appendRaw(t, file, []byte{0xe4, 0xb8})

	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "utf8-torn", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "two"}); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, eventsSeqs(t, ref), 1, 2, 3)
	after, _ := os.ReadFile(file)
	if !strings.HasPrefix(string(after), string(prefix)) {
		t.Fatalf("截断必须只动尾部")
	}
}

func TestSeqRecoveryFailsOnUnrecoverableJSONL(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "bad-jsonl")
	if err := os.WriteFile(ref.EventsPath(), []byte("not-json\n{\"kind\":\"message\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := SendMessage(SendOptions{
		Address:  Address{Channel: "bad-jsonl", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Text: "two"})
	if err == nil {
		t.Fatal("取不出 seq 时必须报错，而不是猜一个值")
	}
	if !strings.Contains(err.Error(), "Unable to recover channel seq") {
		t.Fatalf("错误信息 = %q", err)
	}
}

func appendRaw(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
}

// =============================================================================
// 名字安全
// =============================================================================

// TestNameSafetyRejectsTraversal 对应上游 name-safety.test.ts。
//
// 这组输入不是假想的：channel 名会变成路径段，`../../x` 让一次
// `channel create --force` 删掉存储目录之外的任意目录。
func TestNameSafetyRejectsTraversal(t *testing.T) {
	bad := []string{"..", ".", "../x", "../../x", "a/b", `a\b`, "x/../y"}
	for _, name := range bad {
		if err := AssertSafeName(name, "channel"); err == nil {
			t.Errorf("应拒绝 %q", name)
		} else if !strings.Contains(err.Error(), "Invalid channel name") {
			t.Errorf("%q 的错误信息 = %q", name, err)
		}
	}
}

func TestNameSafetyAcceptsRealNames(t *testing.T) {
	good := []string{"a", "chat-only", "ch1", "legacy_thread", "a.b", "R"}
	for _, name := range good {
		if err := AssertSafeName(name, "channel"); err != nil {
			t.Errorf("应接受 %q: %v", name, err)
		}
	}
}

func TestChannelDirRejectsTraversal(t *testing.T) {
	newStoreFixture(t)
	if _, err := ChannelDir("../../escape", "-tmp-project"); err == nil {
		t.Fatal("channelDir 必须拒绝逃逸名字，而不是解析到存储之外")
	}
}

// TestListChannelNamesSkipsUnsafeDirs 对应上游
// 「listChannelNamesInProject skips legacy dirs with pre-validation names」。
func TestListChannelNamesSkipsUnsafeDirs(t *testing.T) {
	newStoreFixture(t)
	mustCreate(t, "good-one")

	bucket := ProjectDir("-tmp-project")
	legacy := filepath.Join(bucket, "坏 名字")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "events.jsonl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	names := ListChannelNamesInProject("-tmp-project")
	if !containsString(names, "good-one") {
		t.Fatalf("应含 good-one，实际 %v", names)
	}
	if containsString(names, "坏 名字") {
		t.Fatalf("名字非法的目录必须被跳过，实际 %v", names)
	}
	for _, name := range names {
		if !IsSafeName(name) {
			t.Fatalf("扫描结果里出现了非法名字 %q", name)
		}
	}
}

// TestCreateForceCannotDeleteOutsideStore 是上面那条闸门的**后果**测试：
// 只断言「抛错」不足以保证安全，要断言「受害目录还在」。
func TestCreateForceCannotDeleteOutsideStore(t *testing.T) {
	root := newStoreFixture(t)
	victim := filepath.Join(filepath.Dir(root), "victim")
	if err := os.MkdirAll(victim, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(victim, "keep.txt")
	if err := os.WriteFile(marker, []byte("important"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := CreateChannel(CreateOptions{
		Address:  Address{Channel: "../../victim", ProjectKey: "-tmp-project", Scope: ScopeProject},
		Mutation: Mutation{By: "main"},
		Force:    true,
	})
	if err == nil {
		t.Fatal("逃逸名字必须被拒绝")
	}
	if !strings.Contains(err.Error(), "Invalid channel name") {
		t.Fatalf("错误信息 = %q", err)
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "important" {
		t.Fatalf("存储之外的目录被删了: %v", err)
	}
}

// =============================================================================
// 幂等键
// =============================================================================

func TestIdempotencyKeyReturnsExistingEvent(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "idem")

	first, err := SendMessage(SendOptions{
		Address:  Address{Channel: "idem", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main", IdempotencyKey: "k1"},
		Text:     "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := SendMessage(SendOptions{
		Address:  Address{Channel: "idem", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main", IdempotencyKey: "k1"},
		Text:     "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 返回的必须是**那次真正写入的结果**（含它分配到的 seq），否则调用方
	// 拿不到自己消息的 seq，也就没法引用它。
	if first.SeqOr0() != second.SeqOr0() {
		t.Fatalf("重复键应返回同一条事件: %v vs %v", first.SeqOr0(), second.SeqOr0())
	}
	if got := len(eventsSeqs(t, ref)); got != 2 {
		t.Fatalf("事件数 = %d，期望 2（create + 一条 message）", got)
	}
}

func TestIdempotencyKeyKindConflict(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "idem-conflict")
	if _, err := SendMessage(SendOptions{
		Address:  Address{Channel: "idem-conflict", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main", IdempotencyKey: "dup"},
		Text:     "hi",
	}); err != nil {
		t.Fatal(err)
	}
	_, err := SetChannelTitle(
		Address{Channel: "idem-conflict", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation{By: "main", IdempotencyKey: "dup"}, "T")
	if err == nil || !strings.Contains(err.Error(), "cannot reuse it for channel") {
		t.Fatalf("同一个键换一种 kind 必须报错，实际: %v", err)
	}
}

func TestIdempotencyKeyMustBeNonEmpty(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "idem-empty")
	_, err := SendMessage(SendOptions{
		Address:  Address{Channel: "idem-empty", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation: Mutation{By: "main", IdempotencyKey: "   "},
		Text:     "hi",
	})
	if err == nil || !strings.Contains(err.Error(), "idempotencyKey must be a non-empty string") {
		t.Fatalf("纯空白键必须被拒绝，实际: %v", err)
	}
}

// =============================================================================
// 事件基础字段校验
// =============================================================================

func TestValidateOriginAndMeta(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "base-validation")
	addr := Address{Channel: "base-validation", ProjectKey: ref.Project, Scope: ScopeProject}

	if _, err := SendMessage(SendOptions{
		Address: addr, Mutation: Mutation{By: "main", Origin: "bad-origin"}, Text: "x"}); err == nil ||
		!strings.Contains(err.Error(), "Invalid origin") {
		t.Fatalf("非法 origin 必须被拒绝，实际: %v", err)
	}

	for _, meta := range []any{"x", 1.0, []any{"a"}} {
		_, err := SendMessage(SendOptions{
			Address: addr, Mutation: Mutation{By: "main", Meta: map[string]any{"x": meta}}, Text: "x"})
		// 这里的元数据本身是合法对象，套一层只是为了确认它被接受。
		if err != nil {
			t.Fatalf("合法 meta 不该被拒绝: %v", err)
		}
	}

	// meta 不是对象：Go 的类型系统已经挡掉大部分，用 Partial 直接构造来测
	// 存储层的校验。
	if _, err := AppendEvent(ref, Partial{"kind": "message", "by": "main", "meta": []any{}}); err == nil ||
		!strings.Contains(err.Error(), "meta must be a plain JSON object") {
		t.Fatalf("数组 meta 必须被拒绝，实际: %v", err)
	}
	if _, err := AppendEvent(ref, Partial{"kind": "message", "by": "main", "meta": nil}); err == nil ||
		!strings.Contains(err.Error(), "meta must be a plain JSON object") {
		t.Fatalf("null meta 必须被拒绝，实际: %v", err)
	}
}

// =============================================================================
// 元数据投影
// =============================================================================

func TestMetadataFromCreateEvent(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "meta", func(o *CreateOptions) {
		o.Type = TypeForum
		o.Description = "Test feed"
		o.Labels = []string{"x", "y"}
		o.Context = []ContextEntry{
			FileEntry("/abs/a.md"),
			RawEntry("note"),
		}
	})

	md, err := Address{Channel: "meta", ProjectKey: ref.Project, Scope: ScopeProject}.ReadMetadata()
	if err != nil {
		t.Fatal(err)
	}
	if md.Type != TypeForum || md.DescriptionOr("") != "Test feed" {
		t.Fatalf("投影 = %+v", md)
	}
	if strings.Join(md.Labels, ",") != "x,y" {
		t.Fatalf("labels = %v", md.Labels)
	}
	if len(md.Context) != 2 {
		t.Fatalf("context = %v", md.Context)
	}
	if md.Title != nil {
		t.Fatalf("未设置标题时 title 必须缺席，实际 %q", *md.Title)
	}
}

// TestLegacyThreadTypeNotNormalized 是一条**反直觉**的规则：历史取值不升级。
// 升级看起来更「友好」，但后果是一个时间线 channel 突然开始按话题分组。
func TestLegacyThreadTypeNotNormalized(t *testing.T) {
	for _, legacy := range []string{"thread", "threads"} {
		md := ReduceChannelMetadata([]Event{{
			"seq": 1.0, "ts": "2026-05-13T00:00:00.000Z",
			"kind": "create", "by": "main", "type": legacy,
		}})
		if md.Type != TypeChat {
			t.Fatalf("type=%q 应投影成 chat，实际 %q", legacy, md.Type)
		}
	}
}

func TestLegacyLinkedContext(t *testing.T) {
	md := ReduceChannelMetadata([]Event{{
		"seq": 1.0, "ts": "2026-05-13T00:00:00.000Z",
		"kind": "create", "by": "main", "type": "forum",
		"linkedContext": []any{
			map[string]any{"type": "file", "path": "/abs/legacy.md"},
			map[string]any{"type": "raw", "text": "legacy"},
		},
	}})
	want := []ContextEntry{FileEntry("/abs/legacy.md"), RawEntry("legacy")}
	if len(md.Context) != len(want) {
		t.Fatalf("context = %v", md.Context)
	}
	for i := range want {
		if md.Context[i] != want[i] {
			t.Fatalf("context[%d] = %+v，期望 %+v", i, md.Context[i], want[i])
		}
	}
}

func TestParseTypeLegacyHelpfulError(t *testing.T) {
	for _, legacy := range []string{"thread", "threads"} {
		_, err := ParseType(legacy)
		if err == nil || !strings.Contains(err.Error(), "Use '--type forum'") {
			t.Fatalf("type=%q 的错误信息 = %v", legacy, err)
		}
	}
	// 核心 create 边界也要拦住，不能只在 CLI 那一层拦。
	newStoreFixture(t)
	_, err := CreateChannel(CreateOptions{
		Address:  Address{Channel: "legacy-thread", ProjectKey: "-tmp-project", Scope: ScopeProject},
		Mutation: Mutation{By: "main"}, Type: Type("thread"),
	})
	if err == nil || !strings.Contains(err.Error(), "Use '--type forum'") {
		t.Fatalf("create 边界必须拒绝历史 type，实际: %v", err)
	}
}

func TestChannelContextAddDeleteProjection(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "ctx", func(o *CreateOptions) { o.Type = TypeForum })
	addr := Address{Channel: "ctx", ProjectKey: ref.Project, Scope: ScopeProject}
	m := Mutation{By: "main"}

	if _, err := AddChannelContext(ContextMutation{
		Address: addr, Mutation: m, Context: []ContextEntry{RawEntry("first")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddChannelContext(ContextMutation{
		Address: addr, Mutation: m, Context: []ContextEntry{FileEntry("/abs/two.md")}}); err != nil {
		t.Fatal(err)
	}
	listed, err := addr.ListContext()
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 {
		t.Fatalf("context = %v", listed)
	}

	if _, err := DeleteChannelContext(ContextMutation{
		Address: addr, Mutation: m, Context: []ContextEntry{RawEntry("first")}}); err != nil {
		t.Fatal(err)
	}
	listed, _ = addr.ListContext()
	if len(listed) != 1 || listed[0] != FileEntry("/abs/two.md") {
		t.Fatalf("删除后 context = %v", listed)
	}

	// 原始日志保留全部历史——投影是有损的，日志不是。
	events, _ := ReadEvents(ref, nil)
	contextEvents := 0
	for _, ev := range events {
		if ev.Kind() == KindContext {
			contextEvents++
		}
	}
	if contextEvents != 3 {
		t.Fatalf("context 事件数 = %d，期望 3", contextEvents)
	}
}

func TestChannelTitleSetClear(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "named", func(o *CreateOptions) { o.Type = TypeForum })
	addr := Address{Channel: "named", ProjectKey: ref.Project, Scope: ScopeProject}

	if _, err := SetChannelTitle(addr, Mutation{By: "main"}, "Readable Title"); err != nil {
		t.Fatal(err)
	}
	md, _ := addr.ReadMetadata()
	if md.Title == nil || *md.Title != "Readable Title" {
		t.Fatalf("title = %v", md.Title)
	}

	if _, err := ClearChannelTitle(addr, Mutation{By: "main"}); err != nil {
		t.Fatal(err)
	}
	md, _ = addr.ReadMetadata()
	if md.Title != nil {
		t.Fatalf("清除后 title 应为空，实际 %q", *md.Title)
	}
}

// TestTitleEventWithoutFieldKeepsValue 覆盖「缺字段 ≠ null」这条分不开就容易
// 写错的规则：`{action:"title"}` 没有 title 字段时必须保持原值。
func TestTitleEventWithoutFieldKeepsValue(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "keeptitle")
	if _, err := SetChannelTitle(
		Address{Channel: "keeptitle", ProjectKey: ref.Project, Scope: ScopeProject},
		Mutation{By: "main"}, "Keep Me"); err != nil {
		t.Fatal(err)
	}
	// 手写一条只有 action 的 title 事件。
	if _, err := AppendEvent(ref, Partial{
		"kind": "channel", "action": "title", "by": "main"}); err != nil {
		t.Fatal(err)
	}
	md, _ := Address{Channel: "keeptitle", ProjectKey: ref.Project, Scope: ScopeProject}.ReadMetadata()
	if md.Title == nil || *md.Title != "Keep Me" {
		t.Fatalf("缺 title 字段不应清除标题，实际 %v", md.Title)
	}
}

func TestEmptyLabelsArrayIsPreserved(t *testing.T) {
	newStoreFixture(t)
	ref := mustCreate(t, "emptylabels")
	// 注意 createChannel 自己会跳过空数组（`labels.length > 0` 才写字段），
	// 所以这条规则只能通过手写事件来验证：`asStringArray([]) ?? labels`
	// 里空数组**不是** undefined，它会覆盖成 []，而且会出现在输出里。
	if _, err := AppendEvent(ref, Partial{
		"kind": "create", "by": "main", "labels": []string{}}); err != nil {
		t.Fatal(err)
	}
	md, _ := Address{Channel: "emptylabels", ProjectKey: ref.Project, Scope: ScopeProject}.ReadMetadata()
	if md.Labels == nil {
		t.Fatal("显式空数组应保留为空切片，而不是缺席")
	}
	raw, err := json.Marshal(md)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"labels":[]`) {
		t.Fatalf("输出应含 \"labels\":[]，实际 %s", raw)
	}
}

// =============================================================================
// 定位
// =============================================================================

func TestResolveNotFound(t *testing.T) {
	newStoreFixture(t)
	_, err := ResolveExistingRef("nope", ResolveOptions{Scope: ScopeProject})
	if err == nil {
		t.Fatal("应报找不到")
	}
	if !IsNotFound(err) {
		t.Fatalf("应可分类为 not-found，实际 %v", err)
	}
	var re *ResolveError
	if !errors.As(err, &re) {
		t.Fatalf("错误类型 = %T", err)
	}
	if !strings.Contains(re.Message, "not found in project scope") {
		t.Fatalf("消息 = %q", re.Message)
	}
}

func TestResolveAmbiguousAcrossBuckets(t *testing.T) {
	newStoreFixture(t)
	// 在两个桶里各建一个同名 channel。
	for _, project := range []string{"-bucket-a", "-bucket-b"} {
		if err := EnsureBucketMarker(project); err != nil {
			t.Fatal(err)
		}
		ref, err := ChannelDir("dup", project)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(ref, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ref, "events.jsonl"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(envChannelProject, "-bucket-c")
	_, err := ResolveExistingRef("dup", ResolveOptions{})
	if err == nil || !IsAmbiguous(err) {
		t.Fatalf("多桶同名必须报歧义，实际: %v", err)
	}
}

func TestResolveGlobalScope(t *testing.T) {
	newStoreFixture(t)
	ref, err := ResolveRefForCreate("g", ResolveOptions{Scope: ScopeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	if ref.Project != GlobalProjectKey {
		t.Fatalf("全局桶 = %q", ref.Project)
	}
}
