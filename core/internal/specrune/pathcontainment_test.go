package specrune

import (
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
)

// R1 归并的等价性证据。
//
// `within` 与 `withinPath` **不是同一个规则**，差分实测（160 组绝对路径对）
// 找到三类分歧，其中只有一类在真实调用形态下真实存在：某段名以 `..` 开头
// 但并不是 `..`（如 `..foo`）。两条实现对它的结论**方向相反**：
// 前缀判定认为它在根之内，Rel 判定认为它越界。
//
// 把这个分歧钉成断言，是为了让「两个判定标准」从隐患变成**记录在案的裁决**：
// `managedremoval.go` 的删除授权闸门依赖 `withinPath` 的严格语义，
// 谁把它「统一」成 `within`，谁就悄悄放宽了一条删除授权。
func TestWithinAndWithinPathDifferOnDotDotPrefixedSegment(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "repo")
	dotDotNamed := filepath.Join(root, "..foo")

	if !disk.Within(dotDotNamed, root) {
		t.Error("within 是纯前缀判定，..foo 应判在 root 之内")
	}
	if withinPath(dotDotNamed, root) {
		t.Error("withinPath 按 rel 前缀判越界，..foo 必须判越界")
	}

	// 真正的越界路径两边都必须拒绝——分歧不能蔓延到真越界上。
	escape := filepath.Join(root, "..", "elsewhere")
	if disk.Within(escape, root) {
		t.Error("within 必须拒绝真实越界")
	}
	if withinPath(escape, root) {
		t.Error("withinPath 必须拒绝真实越界")
	}
}

// 上面那条分歧不是纯理论的：清单是**数据文件**，`..foo` 能通过
// `ValidateManagedRelativePath` 的校验（它只拒绝 `.` 与 `..` 两个段名）。
//
// 分歧只在 `..foo` 位于**首段**时咬人：`Rel` 的结果以 `..` 开头才会被判越界，
// 嵌在 `.specrune/..foo` 这种位置时不咬。所以夹具用顶层 `..foo/x`。
//
// 注意 `withinPath` 这一侧其实**偏严**——`/repo/..foo` 并没真的逃出仓库。
// 保留它是「行为不随归并而变」，不是认可它更正确；改动闸门的严格度
// 是另一次有后果的裁决。
func TestAssertSafeManagedPathRejectsDotDotPrefixedSegment(t *testing.T) {
	if err := ValidateManagedRelativePath("..foo/x"); err != nil {
		t.Fatalf("前提不成立：..foo 应能通过清单路径校验，实际 %v", err)
	}
	root := t.TempDir()
	if _, err := AssertSafeManagedPath(root, "..foo/x"); err == nil {
		t.Fatal("顶层 ..foo 受管路径必须被判越界，否则外来清单可据此获得删除授权")
	}
	// 对照：正常受管路径必须仍然放行，证明上一条不是被「一律拒绝」骗过去的。
	if _, err := AssertSafeManagedPath(root, ".specrune/tasks/10-05-x"); err != nil {
		t.Fatalf("正常受管路径不该被拒：%v", err)
	}
}

// 无符号链接时，「解析后再判定」必须与词法判定一致——这是把
// pathWithin / relWithin 收敛到同一份解析规则的前提。
func TestResolvedContainmentMatchesLexicalWithoutSymlinks(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	inside := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	// 前缀相近的兄弟目录：`root-sibling` 与 `root` 只差一个 `-`。
	// 纯前缀判定最容易在这里出错，必须钉住。
	sibling := filepath.Join(base, "root-sibling")
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		path string
		want bool
	}{
		{"本身", root, true},
		{"子目录", inside, true},
		{"前缀相近的兄弟目录", sibling, false},
		{"根之外", outside, false},
		{"根的父目录", base, false},
	} {
		if got := session.PathWithin(tc.path, root); got != tc.want {
			t.Errorf("%s：session.PathWithin(%q) = %v，期望 %v", tc.name, tc.path, got, tc.want)
		}
		if got := disk.Within(tc.path, root); got != tc.want {
			t.Errorf("%s：within(%q) = %v，期望 %v", tc.name, tc.path, got, tc.want)
		}
	}

	rel, err := disk.RelWithin(inside, root)
	if err != nil {
		t.Fatalf("relWithin 应当成功：%v", err)
	}
	if filepath.FromSlash(rel) != filepath.Join("a", "b") {
		t.Errorf("relWithin 相对路径不对：%q", rel)
	}
	if _, err := disk.RelWithin(outside, root); err == nil {
		t.Error("relWithin 对越界路径必须报错")
	}
}

// 「解析之后再判定」这条语义必须被锁住：`.specrune` 是指向仓库外的符号链接时
// （上游 #567），词法判定会说「在内」，真实位置判定要说「在真实位置」。
//
// **这里刻意不用真实符号链接。** 造一个真符号链接在本机根本做不到：Windows
// 上 `os.Symlink` 要 `SeCreateSymbolicLinkPrivilege`（未开开发者模式即失败，
// 非管理员也开不了），WSL 不可用，而目录联接（junction）建得出来却**不被
// `filepath.EvalSymlinks` 解析**——实测 `EvalSymlinks(junction)` 原样返回。
// 于是「用真链接」写出来的用例在本机只能 `t.Skip`，断言一次都没执行过，
// 给出「已覆盖」的错觉。
//
// 改用**相对路径**：它同样让「解析过」与「没解析」在结论上分岔，且**任何
// 平台都不需要特权**——本用例因此在每个平台都真跑。
//
// 为什么相对路径能分岔（这就是 Abs 必须先于 Eval 的原因）：
// `filepath.EvalSymlinks("root/sub")` 返回**相对**结果 `"root\sub"`，
// 只有先 `Abs` 才能与绝对形态的 root 比。反过来，调换顺序后
// `session.PathWithin("root/sub", <绝对 root>)` 会从 true 变成 false——把仓库内的
// 路径判成越界。2026-10-06 差分实测确认过这个方向。
func TestPathWithinResolvesBeforeComparing(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 改 CWD 是全进程级的；`within` 系列不做仓库查找，因此不受「向上命中
	// 真实 .specrune/」影响。本包整包无 `t.Parallel`，满足 `t.Chdir` 的硬约束。
	t.Chdir(base)

	const relInside = "root/sub"

	// 对照：纯词法判定看得见相对形态，判不出包含关系。
	if disk.Within(relInside, root) {
		t.Fatalf("前提不成立：未解析的 %q 不应与绝对 root %q 构成包含关系", relInside, root)
	}
	// 解析之后必须判在内——这就是「先解析再判定」的可观测后果。
	if !session.PathWithin(relInside, root) {
		t.Errorf("pathWithin 必须先解析 %q 再判定，它确实在 %q 之内", relInside, root)
	}
	rel, err := disk.RelWithin(relInside, root)
	if err != nil {
		t.Fatalf("relWithin 解析后应当成功：%v", err)
	}
	if filepath.FromSlash(rel) != filepath.Join("sub") {
		t.Errorf("relWithin 相对路径不对：%q", rel)
	}
}

// 「解析不了就退化成绝对路径」这条退路必须被锁住，且退路形态同样要绝对。
//
// 创建任务时目标路径还没建出来，`EvalSymlinks` 必然报错——这是**常态**
// 而非异常。退化成相对形态的话，两侧一旦一存在一不存在就会一边判在内、
// 一边判在外，结论随「路径碰巧建出来没有」翻转。
func TestResolveForContainmentFallsBackToAbsolute(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)

	missing := filepath.Join("root", "not-created-yet")
	if got := disk.ResolveForContainment(missing); !filepath.IsAbs(got) {
		t.Errorf("解析失败时的退路必须仍是绝对路径，得到 %q", got)
	}
	// 存在的路径走 Eval 分支，结果同样必须绝对。
	real := filepath.Join("root", "sub")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := disk.ResolveForContainment(real); !filepath.IsAbs(got) {
		t.Errorf("解析成功时的结果必须仍是绝对路径，得到 %q", got)
	}
}

// 退路必须落在**物理形态**上：尾段不存在的路径解析最深存在祖先 + 尾段。
//
// 整段退回词法 Abs 时，「两侧都退才自洽」的前提在「一侧存在、一侧不存在」
// 下破裂——rename 的 newDir 还没建而 repoRoot 已在，词法退路与已物理化的
// root 分叉，Rel 拼出向上穿越的乱串并落盘进 jsonl（2026-10-07 实证）。
// macOS 的 t.TempDir 即原病环境：/var → /private/var。
func TestResolveForContainmentFallbackStaysPhysical(t *testing.T) {
	root := t.TempDir()
	absent := filepath.Join(disk.TasksDir(root), "09-25-new")
	got := disk.ResolveForContainment(absent)
	want := filepath.Join(disk.ResolveForContainment(root), ".specrune", "tasks", "09-25-new")
	if got != want {
		t.Errorf("退路 = %q, want 物理化前缀 + 尾段 %q", got, want)
	}
}
