package specrune

// 本文件锁住 req:injection-chain#injection-pipeline-hard-constraints「注入块前缀逐字节稳定」在子代理编译路径上的自动化闸门。
//
// 逐轮路径已由 req:injection-runtime#per-round-session-snapshot 的会话快照测试覆盖；这里补的是 CompileContext 的
// Stable / PreviousSnapshotID（context.go 的比较逻辑）。它们决定「本次注入能否
// 命中宿主的前缀缓存」——坏了的表现是成本上升而不是任何报错，没有断言就永远
// 无人看见。四条行为：首次基线、同段两次、内容变化段、角色隔离。
//
// 断言纪律：变化段与角色隔离用例都必须证明「比较真的发生了」（PreviousSnapshotID
// 指向预期基准），否则 Stable=false 与「首次编译没有基准」在返回值上无法区分，
// 比较逻辑本身的回归抓不住。

import (
	"encoding/hex"
	"testing"
)

// 被清单引用的规范文件与两版正文。变化段用例改的就是它，两版正文的差异
// 就是哈希差异的全部来源——用常量钉住，注释里的「改了正文」才有确切所指。
const (
	stableSpecRel = ".specrune/spec/backend/stable-target.md"
	stableBodyV1  = "# 规范\nSTABLE-BODY-V1\n"
	stableBodyV2  = "# 规范\nSTABLE-BODY-V2 — bytes differ\n"
)

// writeStableFixture 造「清单引用一份规范文件」的完整夹具，正文用 V1。
func writeStableFixture(t *testing.T, root, taskDir, agent string) {
	t.Helper()
	writeSpecFile(t, root, stableSpecRel, stableBodyV1)
	writeManifest(t, root, taskDir, agent,
		`{"file": "`+stableSpecRel+`", "reason": "字节稳定闸门的目标文件"}`)
}

// requireStableConsistent 钉「产物与结果对 Stable 的说法必须一致」：CompileResult.Stable
// 与落盘 Snapshot.Meta.Stable 各是各的赋值点，两者漂移时调用方（读结果）与读侧
// （读快照）会对同一次编译得出相反结论——产物说谎与结果说谎同罪。
func requireStableConsistent(t *testing.T, res *CompileResult) {
	t.Helper()
	if res.Snapshot == nil {
		t.Fatal("快照未落盘，无法核对产物与结果的一致性")
	}
	if res.Snapshot.Meta.Stable != res.Stable {
		t.Fatalf("产物与结果对 Stable 的说法不一致：CompileResult.Stable=%v，Snapshot.Meta.Stable=%v",
			res.Stable, res.Snapshot.Meta.Stable)
	}
}

// 首次编译没有前一次可比：Stable=false 且无比较基准。没有这条基线断言，
// Stable=false 分支坏了（比如恒 false）会与「首次编译」混同，真值分支的证明力打折。
func TestCompileStableFirstCompileHasNoBaseline(t *testing.T) {
	root, taskDir := compileFixture(t, "stable-first")
	writeStableFixture(t, root, taskDir, "implement")

	res := compileFor(t, root, taskDir, "implement")

	if res.Stable {
		t.Error("首次编译没有前一次可比，Stable 应为 false——没有基线就谈不上「稳定」")
	}
	if res.PreviousSnapshotID != "" {
		t.Errorf("首次编译不应有比较基准，PreviousSnapshotID 实际为 %q", res.PreviousSnapshotID)
	}
	// Hash 是 Stable 的比较载体，顺带钉格式：64 位 sha256 hex，不另立用例。
	if len(res.Hash) != 64 {
		t.Errorf("Hash 应为 64 位 sha256 hex，实际长度 %d：%q", len(res.Hash), res.Hash)
	} else if _, err := hex.DecodeString(res.Hash); err != nil {
		t.Errorf("Hash 应为合法 hex，实际 %q：%v", res.Hash, err)
	}
	requireStableConsistent(t, res)
}

// 同内容二次编译应标 stable，且比较基准指向上一次落盘的快照 ID。
func TestCompileStableUnchangedContentMarksStable(t *testing.T) {
	root, taskDir := compileFixture(t, "stable-unchanged")
	writeStableFixture(t, root, taskDir, "implement")

	first := compileFor(t, root, taskDir, "implement")
	// 前置条件自证：基线不成立时后面的「Stable=true」没有证明力。
	if first.Stable || first.PreviousSnapshotID != "" {
		t.Fatalf("前置不成立：首次编译应 Stable=false 且无基准，实际 Stable=%v PreviousSnapshotID=%q",
			first.Stable, first.PreviousSnapshotID)
	}

	second := compileFor(t, root, taskDir, "implement")

	if !second.Stable {
		t.Error("同内容二次编译 Stable 应为 true——注入块逐字节相同，前缀缓存应仍命中")
	}
	if second.PreviousSnapshotID != first.Snapshot.Meta.ID {
		t.Errorf("比较基准应指向第一次落盘的快照 %q，实际 %q",
			first.Snapshot.Meta.ID, second.PreviousSnapshotID)
	}
	if second.Hash != first.Hash {
		t.Errorf("同内容两次编译 Hash 应相同：%s vs %s", first.Hash, second.Hash)
	}
	requireStableConsistent(t, second)
}

// 被引用规范文件的正文变化后 stable 必须断开。走完整路径：
// 文件更新 → 拼进 Block → 哈希变化 → 比较失败，而不是只改字段。
func TestCompileStableContentChangeBreaksStability(t *testing.T) {
	root, taskDir := compileFixture(t, "stable-changed")
	writeStableFixture(t, root, taskDir, "implement")

	prev := compileFor(t, root, taskDir, "implement")

	writeSpecFile(t, root, stableSpecRel, stableBodyV2)
	changed := compileFor(t, root, taskDir, "implement")

	if changed.Stable {
		t.Error("正文变化后 Stable 应为 false——任何一个字节的变化都要让上层看见")
	}
	// 本用例的支点：基准非空证明比较真的发生了，Stable=false 是哈希失配的结论，
	// 不是「没有基准」时的默认值——否则这条断言与首次编译无法区分。
	if changed.PreviousSnapshotID == "" {
		t.Fatal("变化段没有比较基准：无法区分「比较失败」与「首次编译」，断言失去证明力")
	}
	if changed.PreviousSnapshotID != prev.Snapshot.Meta.ID {
		t.Errorf("比较基准应指向上一次快照 %q，实际 %q", prev.Snapshot.Meta.ID, changed.PreviousSnapshotID)
	}
	if changed.Hash == prev.Hash {
		t.Error("正文变化后 Hash 应不同——不变说明改动根本没进注入块")
	}
	requireStableConsistent(t, changed)
}

// 同任务换角色首次编译不得继承 stable：Latest 键按 taskRef|agent 分桶。
//
// 对照角色刻意选 check 而非 research，且两侧清单引用同一文件、同一声明理由：
// 清单候选的 Block 由「文件相对路径 + 正文」构成、不含角色名，因此 implement
// 与 check 的注入正文逐字节相同。这样若分桶坏了（比如误读 implement 的快照当
// 基准），同内容会让 Stable=true、基准非空，两条断言立刻红；换成 research 则
// 候选来源不同、正文本就不同，Stable=false 会被「内容变化」解释掉，抓不住分桶回归。
func TestCompileStableAgentBucketsAreIsolated(t *testing.T) {
	root, taskDir := compileFixture(t, "stable-roles")
	writeStableFixture(t, root, taskDir, "implement")
	writeManifest(t, root, taskDir, "check",
		`{"file": "`+stableSpecRel+`", "reason": "字节稳定闸门的目标文件"}`)

	// 先让 implement 落一份快照，给「跨角色继承」制造可乘之机。
	compileFor(t, root, taskDir, "implement")

	firstCheck := compileFor(t, root, taskDir, "check")
	if firstCheck.Stable {
		t.Error("同任务换角色首次编译 Stable 应为 false——stable 不跨角色继承")
	}
	if firstCheck.PreviousSnapshotID != "" {
		t.Errorf("check 首次编译不应有任何比较基准，实际 %q——Latest 键没有按角色分桶",
			firstCheck.PreviousSnapshotID)
	}
	requireStableConsistent(t, firstCheck)

	// 对照面：角色隔离不等于角色永远拿不到基线——check 自己的桶第二次
	// 同内容编译应能标 stable，且基准指向自己的首次快照。
	secondCheck := compileFor(t, root, taskDir, "check")
	if !secondCheck.Stable {
		t.Error("check 第二次同内容编译 Stable 应为 true——自己的桶应能建立基线")
	}
	if secondCheck.PreviousSnapshotID != firstCheck.Snapshot.Meta.ID {
		t.Errorf("check 的比较基准应指向自己首次的快照 %q，实际 %q",
			firstCheck.Snapshot.Meta.ID, secondCheck.PreviousSnapshotID)
	}
	requireStableConsistent(t, secondCheck)
}
