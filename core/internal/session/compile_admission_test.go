package session

// 本文件锁住「每个候选都有裁决、且裁决说真话」这组契约（W3 / W4 / W5 / W6 / W7）。
//
// 它们共享同一条主线：注入的**可解释性**。快照与 prompt 要能回答两类问题——
// 「这一轮注入了什么」与「为什么某条规范没被注入」。任何一条被静默丢弃、被
// 重复注入、或用「为什么选中它」冒充「为什么没注入」，都属于同一个失效：
// 子代理据此以为规范上下文是完整的（上游 #573）。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// compileFixture 造一个能跑 CompileContext 的最小仓库，返回仓库根与任务目录名。
//
// 只造 CompileContext 真正会碰的四样：.specrune 存在（缺了直接报「不是 SpecRune
// 项目」）、任务目录、清单、以及被清单引用的规范文件。config.yaml 故意不造——
// LoadConfig 对缺失是容忍的（返回空配置走默认预算），这样用例不必与默认值挂钩。
func compileFixture(t *testing.T, taskName string) (root, taskDir string) {
	t.Helper()
	root = t.TempDir()
	taskDir = filepath.Join(disk.TasksDir(root), taskName)
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatalf("建任务目录失败: %v", err)
	}
	// artifactCandidates 会收 prd.md；放一份让「清单缺失但仍有产物」的场景可构造。
	if err := os.WriteFile(filepath.Join(taskDir, disk.FilePRD),
		[]byte("# PRD\n任务需求正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, taskName
}

func writeManifest(t *testing.T, root, taskDir, agent string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(disk.TasksDir(root), taskDir, agent+".jsonl"),
		[]byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSpecFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func compileFor(t *testing.T, root, taskDir, agent string) *CompileResult {
	t.Helper()
	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: agent})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return res
}

// W6：同一路径在清单里出现两次只注入一次、只计费一次。
//
// 失效后果是钱：双份注入 = 双倍计费（上游 #532 实测过一次单次注入 1,015,618 字节）。
// 断言落在三处而不是一处：条目数、正文出现次数、以及**产物身份没被去重吃掉**
// （见 TestDedupeKeepsArtifactIdentity）。
func TestManifestDuplicatePathInjectedOnce(t *testing.T) {
	root, taskDir := compileFixture(t, "dupe")

	const marker = "DUPE-MARKER-7743"
	rel := ".specrune/spec/backend/dupe.md"
	writeSpecFile(t, root, rel, "# 规范\n"+marker+"\n")
	line := fmt.Sprintf(`{"file": %q, "reason": "重复收录"}`, rel)
	writeManifest(t, root, taskDir, "implement", line, line, line)

	res := compileFor(t, root, taskDir, "implement")

	n := 0
	for _, e := range res.Entries {
		if e.File == rel {
			n++
		}
	}
	if n != 1 {
		t.Errorf("同一路径出现 3 次时只应注入一次，Entries 里却有 %d 条：%+v", n, res.Entries)
	}
	if got := strings.Count(res.Block, marker); got != 1 {
		t.Errorf("正文里标记应恰好出现 1 次，实际 %d 次——重复注入仍在双倍计费", got)
	}
}

// TestDedupeKeepsArtifactIdentity 钉住去重**不得**顺带砍掉产物预算。
//
// 失效模式很隐蔽：清单里也写了 prd.md 时，清单条目排在 artifact 候选之前，
// 去重保留首条 → IsArtifact 丢失 → 单文件上限从 max_artifact_bytes（默认 64KB）
// 悄悄掉回 max_file_bytes（32KB）。条目数是对的、体积断言也是绿的，只有大 prd.md
// 被截断了没人知道。
func TestDedupeKeepsArtifactIdentity(t *testing.T) {
	const rel = ".specrune/tasks/x/prd.md"
	got := dedupeCandidates([]Candidate{
		{Rel: rel, Source: "manifest", Reason: "清单也写了它"},
		{Rel: rel, Source: "artifact", Reason: "需求文档", IsArtifact: true},
	})
	if len(got) != 1 {
		t.Fatalf("去重后应只剩 1 条，实际 %d", len(got))
	}
	if !got[0].IsArtifact {
		t.Error("去重丢了 IsArtifact：产物预算会被悄悄砍半，manifest 条目排在前面时必中")
	}
	if got[0].Source != "manifest" {
		t.Errorf("应保留清单条目（编排意图优先），实际 Source=%q", got[0].Source)
	}
}

// W5：清单声明了某文件但该文件不存在时，原因必须说「读不到」，不能沿用声明理由。
//
// 沿用 reason 会把一次路径故障显示成「精心挑选的
// 核心规范」，而 Dropped 的唯一用途就是回答「为什么没注入」。
// 同一事实还必须进 res.Warnings（与 Dropped 同一段原因文本）：Dropped 只落快照，
// stdout 的 warnings 键与快照 warnings 都从 res.Warnings 来——不记的话解析 stdout 的
// 一方（子代理；inline 模式下是主会话）只能翻快照文件才知道少了一条规范。
func TestDroppedReasonTellsTruthAboutMissingFile(t *testing.T) {
	root, taskDir := compileFixture(t, "ghost")

	const declared = "精心挑选的路径稳定性规范"
	missing := ".specrune/spec/backend/ghost.md"
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": %q}`, missing, declared))

	res := compileFor(t, root, taskDir, "implement")

	if len(res.Dropped) == 0 {
		t.Fatal("读不到的候选必须进 Dropped，而不是静默消失")
	}
	var got string
	for _, d := range res.Dropped {
		if d.File == missing {
			got = d.Reason
		}
	}
	if got == "" {
		t.Fatalf("Dropped 里没有 %s 的记录: %+v", missing, res.Dropped)
	}
	if !strings.Contains(got, "不存在") {
		t.Errorf("原因应说明路径不存在，实际 %q", got)
	}
	if got == declared {
		t.Errorf("原因原样沿用了清单声明的 reason（%q）——张冠李戴没修掉", declared)
	}

	if len(res.Warnings) != 1 {
		t.Fatalf("ghost 条目应恰好产出 1 条告警，实际 %d 条: %v", len(res.Warnings), res.Warnings)
	}
	warn := res.Warnings[0]
	if !strings.Contains(warn, missing) {
		t.Errorf("告警应点名未注入的路径 %s，实际 %q", missing, warn)
	}
	// 两处若各写各的原因，事后对账会出现两个版本的事实。
	if !strings.HasSuffix(warn, "："+got) {
		t.Errorf("告警的原因段应与 Dropped.Reason 是同一段文本，实际告警 %q、Dropped.Reason %q", warn, got)
	}
}

// TestGhostManifestEntryWarnsInSnapshot 锁住「清单条目指向不存在的文件」这条告警的落盘半边。
//
// 与 TestManifestMissingWarnsInResultBlockAndSnapshot 同一写法、不同场景：前者走
// readManifest 的告警，本用例走物化失败分支。只改返回值不落盘的话，事后唯一能回答
// 「那轮为什么少了一条规范」的地方仍是空的。
func TestGhostManifestEntryWarnsInSnapshot(t *testing.T) {
	root, taskDir := compileFixture(t, "ghostsnap")

	missing := ".specrune/spec/backend/ghost.md"
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "不存在的规范"}`, missing))

	res := compileFor(t, root, taskDir, "implement")

	if res.Snapshot == nil {
		t.Fatal("快照未落盘，无法核对「快照有对应记录」")
	}
	if len(res.Snapshot.Warnings) == 0 {
		t.Fatalf("告警必须随快照落盘（事后唯一可回答的地方），实际 warnings=%v", res.Snapshot.Warnings)
	}
	if !strings.Contains(res.Snapshot.Warnings[0], missing) {
		t.Errorf("快照告警应点名未注入的路径 %s，实际 %v", missing, res.Snapshot.Warnings)
	}
	// 告警不得借用 manifestWarnings 渠道：那条渠道会被冠以「规范清单未能读取」头，
	// 而清单读得好好的，是条目指向的文件不在。
	if strings.Contains(res.Block, "未能读取") {
		t.Errorf("清单本身可读，正文不该出现「未能读取」头：\n%s", res.Block)
	}

	// 落盘形态也要对上：键名是磁盘格式契约的一部分（req:core/disk-format#snapshot）。
	raw, err := os.ReadFile(snapshotPath(root, res.Snapshot.Meta.ID))
	if err != nil {
		t.Fatalf("读取快照文件失败: %v", err)
	}
	var probe struct {
		Dropped  []DroppedEntry `json:"dropped"`
		Warnings []string       `json:"warnings"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatalf("快照 JSON 非法: %v", err)
	}
	if len(probe.Warnings) == 0 {
		t.Error("磁盘上的快照没有 warnings 键的值——字段名漂了（契约键为 `warnings`）")
	}
	// 落盘的 dropped 与 warnings 说的是同一件事。
	if len(probe.Dropped) != 1 || probe.Dropped[0].File != missing {
		t.Fatalf("磁盘快照的 dropped 应恰有 %s 一条，实际 %+v", missing, probe.Dropped)
	}
	if !strings.Contains(probe.Warnings[0], probe.Dropped[0].Reason) {
		t.Errorf("磁盘快照的 warnings 应含 dropped 的原因文本，实际 warnings=%v dropped=%+v",
			probe.Warnings, probe.Dropped)
	}
}

// TestDroppedReasonDistinguishesDirectoryFailures 钉住 W5 的边界：目录型候选的失败
// 原因必须与文件型分开说。
//
// 三种边界此前都会说错话：空目录被报成「读取失败：is a directory」（目录好得很）、
// 声明成目录的路径其实是个文件被报成「未能物化」（真实原因是类型不符）、目录里的
// markdown 全部物化失败被报成笼统的「未能物化」。前两者是本用例要挡的。
func TestDroppedReasonDistinguishesDirectoryFailures(t *testing.T) {
	root, taskDir := compileFixture(t, "dirfail")

	empty := ".specrune/spec/emptypkg"
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(empty)), 0o755); err != nil {
		t.Fatal(err)
	}
	// 「声明成目录、实际是文件」必须用一个**真文件**当路径：拿真目录去试是
	// 测不到的——它是合法目录，会被正常展开，根本走不到失败分支。
	loose := ".specrune/spec/loose.md"
	writeSpecFile(t, root, loose, "# 我是文件\n")

	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "type": "directory", "reason": "规范包"}`, empty),
		fmt.Sprintf(`{"file": %q, "type": "directory", "reason": "被误当成目录的路径"}`, loose))

	res := compileFor(t, root, taskDir, "implement")

	byFile := map[string]string{}
	for _, d := range res.Dropped {
		byFile[d.File] = d.Reason
	}
	if got := byFile[empty]; !strings.Contains(got, "没有 markdown") {
		t.Errorf("空目录的原因应说明「目录下没有 markdown 文件」，实际 %q", got)
	}
	if got := byFile[loose]; !strings.Contains(got, "不是目录") {
		t.Errorf("把文件当目录时原因应说明「该路径不是目录」，实际 %q", got)
	}
}

// W7：目录扫描超出上限时，被截断项必须有裁决记录。
//
// 此前上限截断既不在 Entries 也不在 Dropped，读者无从区分「这个目录里就只有这么
// 多规范」与「还有，但被上限砍了」——后者是会随上限调整而变化的实质缺失。
func TestDirectoryOverflowLeavesVerdict(t *testing.T) {
	root, taskDir := compileFixture(t, "dirovf")

	pkg := ".specrune/spec/bigpkg"
	const total = maxDirectoryFiles + 3
	for i := range total {
		writeSpecFile(t, root, fmt.Sprintf("%s/spec-%02d.md", pkg, i),
			fmt.Sprintf("# 规范 %02d\n内容\n", i))
	}
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "type": "directory", "reason": "规范包 bigpkg"}`, pkg))

	res := compileFor(t, root, taskDir, "implement")

	var reason string
	for _, d := range res.Dropped {
		if d.File == pkg {
			reason = d.Reason
		}
	}
	if reason == "" {
		t.Fatalf("目录超限必须有裁决记录，Dropped 里没有 %s: %+v", pkg, res.Dropped)
	}
	if !strings.Contains(reason, fmt.Sprint(maxDirectoryFiles)) {
		t.Errorf("裁决原因应写明上限 %d，实际 %q", maxDirectoryFiles, reason)
	}
	// 模型也必须看得见：只在快照里记录的话，模型仍以为拿到了全部规范。
	if !strings.Contains(res.Block, "上限") {
		t.Errorf("截断裁决必须进 prompt 正文（模型看不见快照）：\n%s", res.Block)
	}
	// 上限内的文件仍要照常注入，否则这条裁决会把「没注入」和「没裁决」混为一谈。
	// 只数本包内的条目：fixture 还放了一份 prd.md，它作为 artifact 同样进 Entries。
	injected := 0
	for _, e := range res.Entries {
		if strings.HasPrefix(e.File, pkg+"/") {
			injected++
		}
	}
	if injected != maxDirectoryFiles {
		t.Errorf("上限内的 %d 个文件应照常注入，实际注入了 %d 个", maxDirectoryFiles, injected)
	}
}

// W4：清单缺失/读失败时，告警必须同时出现在三处——返回值、prompt 正文、快照记录。
//
// 只有返回值是不够的：告警走 stderr，而 stderr 进不了任何会话，子代理只会以为
// 拿到了完整的规范上下文（上游 #573）。本用例刻意保留 prd.md，所以 Entries 非空、
// 「清单为空」那条老分支不触发——正是它覆盖不到的场景。
func TestManifestMissingWarnsInResultBlockAndSnapshot(t *testing.T) {
	root, taskDir := compileFixture(t, "nomani") // 故意不写 implement.jsonl

	res := compileFor(t, root, taskDir, "implement")

	if len(res.Warnings) == 0 {
		t.Error("清单缺失必须产出告警（readManifest 刻意区分了「不存在」与「读取失败」）")
	}
	if len(res.Entries) == 0 {
		t.Fatal("本用例的前提是产物仍被注入（Entries 非空），否则会被「清单为空」分支代劳")
	}
	if !strings.Contains(res.Block, "未能读取") {
		t.Errorf("告警必须出现在模型可见的正文里，实际正文：\n%s", res.Block)
	}
	if res.Snapshot == nil {
		t.Fatal("快照未落盘，无法核对「快照有对应记录」")
	}
	if len(res.Snapshot.Warnings) == 0 {
		t.Errorf("告警必须随快照落盘（事后唯一可回答的地方），实际 warnings=%v", res.Snapshot.Warnings)
	}

	// 落盘形态也要对上：键名是磁盘格式契约的一部分（req:core/disk-format#snapshot）。
	raw, err := os.ReadFile(snapshotPath(root, res.Snapshot.Meta.ID))
	if err != nil {
		t.Fatalf("读取快照文件失败: %v", err)
	}
	var probe struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatalf("快照 JSON 非法: %v", err)
	}
	if len(probe.Warnings) == 0 {
		t.Error("磁盘上的快照没有 warnings 键的值——字段名漂了（契约键为 `warnings`）")
	}
}

// W3：淘汰后 index.json 的 latest 不得残留指向已删文件的键。
//
// 构造：60 个不同 contextKey 各落一份会话快照，超过 50 份额度，最早的 10 份
// 被淘汰。它们各自的 Latest 键若不清理，就指向已被 os.Remove 的文件，而
// loadLatestSnapshotMeta 读不到文件时返回 (nil, nil)——与「首次编译」无法区分，
// 稳定性比较于是静默从头开始。
func TestSnapshotEvictionPrunesLatestKeys(t *testing.T) {
	root := t.TempDir()

	const keys = MaxSnapshotIndex + 10
	for i := range keys {
		if _, err := SaveSessionSnapshot(root, fmt.Sprintf("ctx-%02d", i),
			fmt.Sprintf("block-%02d", i), "t", "任务 T"); err != nil {
			t.Fatalf("落第 %d 份会话快照失败: %v", i, err)
		}
	}

	idx := readSnapshotIndex(root)
	alive := map[string]struct{}{}
	for _, m := range idx.Items {
		alive[m.ID] = struct{}{}
	}
	for k, id := range idx.Latest {
		if _, ok := alive[id]; !ok {
			t.Errorf("latest[%q] 指向已淘汰的快照 %s——残留键会被读成「没有基准」", k, id)
		}
	}
	// 被淘汰的会话键必须真的读不到基准，而不是指向一个已被删掉的文件。
	first, err := LoadLatestSessionSnapshotMeta(root, "ctx-00")
	if err != nil {
		t.Fatalf("读被淘汰会话的上一份失败: %v", err)
	}
	if first != nil {
		t.Errorf("ctx-00 的记录早已淘汰，不该还能取到基准: %+v", first)
	}
	// 仍在额度内的会话必须照常可读——pruneLatestKeys 不能连有效键一起删。
	last, err := LoadLatestSessionSnapshotMeta(root, fmt.Sprintf("ctx-%02d", keys-1))
	if err != nil {
		t.Fatalf("读在额会话的上一份失败: %v", err)
	}
	if last == nil || last.Hash == "" {
		t.Errorf("额度内的会话基准被误删了: %+v", last)
	}
}

// TestManifestBadRowWarnsWithoutFailingHeader：清单里的坏行只进 res.Warnings，
// 不冒充「整份清单没读到」。
//
// 坏行此前在 readManifest 里直接 continue：prompt 里什么都不说，stdout / 快照里也没有
// 记录，子代理少拿一条规范而事后无从查起。走 manifestWarnings 又会过头——那条渠道
// 会被冠以「规范清单未能读取」头，而清单读得好好的，其余条目照常注入。
func TestManifestBadRowWarnsWithoutFailingHeader(t *testing.T) {
	root, taskDir := compileFixture(t, "badrow")
	rel := ".specrune/spec/ok.md"
	writeSpecFile(t, root, rel, "# 规范\n坏行之外的条目照常注入。\n")

	writeManifest(t, root, taskDir, "implement", fmt.Sprintf(`{"file": %q, "reason": "合法条目"}`, rel))
	baseline := compileFor(t, root, taskDir, "implement")

	// 加入坏行：第 1 行坏 JSON、第 3 行没有 file/path，合法条目挪到第 2 行。
	writeManifest(t, root, taskDir, "implement",
		`{"file": ".specrune/spec/ok.md" ,,,}`,
		fmt.Sprintf(`{"file": %q, "reason": "合法条目"}`, rel),
		`{"reason": "没有 file/path"}`)
	res := compileFor(t, root, taskDir, "implement")

	joined := strings.Join(res.Warnings, "\n")
	for _, want := range []string{"implement.jsonl 第 1 行未生效", "implement.jsonl 第 3 行未生效"} {
		if !strings.Contains(joined, want) {
			t.Errorf("坏行应逐行进 res.Warnings（缺 %q），实际 warnings=%v", want, res.Warnings)
		}
	}
	if strings.Contains(res.Block, "未能读取") {
		t.Errorf("清单本身可读，正文不该出现「未能读取」头：\n%s", res.Block)
	}
	injected := false
	for _, e := range res.Entries {
		if e.Source == "manifest" && filepath.ToSlash(e.File) == rel {
			injected = true
		}
	}
	if !injected {
		t.Errorf("合法条目 %s 应照常注入，实际 entries=%+v", rel, res.Entries)
	}
	if res.Block != baseline.Block {
		t.Errorf("坏行不改变注入内容，Block 应与无坏行时逐字节相同\n--- baseline ---\n%s\n--- got ---\n%s",
			baseline.Block, res.Block)
	}
	// 行级告警随快照落盘：事后唯一能回答「那轮为什么少了一条规范」的地方。
	if res.Snapshot == nil || len(res.Snapshot.Warnings) == 0 {
		t.Fatalf("行级告警应随快照落盘，实际 snapshot=%+v", res.Snapshot)
	}
}

// hasPrefixIn 报告 list 里是否有以 prefix 开头的项（会话侧自备小夹具）。
func hasPrefixIn(list []string, prefix string) bool {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}
