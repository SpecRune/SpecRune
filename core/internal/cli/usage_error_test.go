package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// 本文件锁住两处「用法有误须一次自我纠正」的纪律（req:cli-contract#cli-discovery-contract）：
//
//	`context --mode <未知值>` → 退出码 2，报错列出全部合法 mode；
//	`session <未知子命令>`    → 退出码 2，报错列出全部子命令。
//
// 两处的合法值清单都从生产代码派生（sessionModes / sessionSubcommands），
// 测试读同一份来源而非另抄字面量——另抄一份的话，生产侧加项漏改这里就是
// 静默盲区（与 help_test.go:40-45 记的是同一条纪律）。

// runContextCLI 跑一次 context 命令并收集退出码与输出。
func runContextCLI(t *testing.T, cwd string, args ...string) cliResult {
	t.Helper()
	var out, errBuf strings.Builder
	app := &App{Version: "test", Stdout: &out, Stderr: &errBuf, Stdin: strings.NewReader(""), Cwd: cwd}
	code := app.Run(append([]string{"context"}, args...))
	return cliResult{Stdout: out.String(), Stderr: errBuf.String(), Code: code}
}

// TestContextUnknownModeIsUsageError：`--mode` 未知值必须报用法错并列出全部
// 合法值。改判据的依据是它原先静默落 default 分支——白付一次 git 采集
// （约 372ms），还交回一个「看似正常实则错误」的结果并退出码 0（req:cli-contract#ipc-payload-contract
// 反对的谎报成功）。
func TestContextUnknownModeIsUsageError(t *testing.T) {
	root, _ := initProject(t)

	res := runContextCLI(t, root, "--mode", "bogus")
	// 退出码是本工具对 agent 的唯一机器可读契约：这条是本用例的主断言，
	// 少了它「文案写对了但码是 0」的回归照样全绿。
	if res.Code != 2 {
		t.Fatalf("未知 --mode 应退出码 2，实际 %d（stderr: %s）", res.Code, res.Stderr)
	}
	for _, m := range sessionModeNames() {
		if !strings.Contains(res.Stderr, m) {
			t.Errorf("报错未列出合法 mode %q: %s", m, res.Stderr)
		}
	}
	// 收到的值要点名，否则 agent 不知道是哪个参数错了。
	if !strings.Contains(res.Stderr, "bogus") {
		t.Errorf("报错未回显收到的值: %s", res.Stderr)
	}
}

// TestContextValidModesAccepted：逐值实测全部合法 mode 都退出 0。
//
// 逐值而不是抽样：合法值清单派生自 sessionModes 表，新加 mode 时清单自动
// 跟着变、而渲染分支要另行补——两处都补对了才退 0，漏补任一处都会在这里变红。
func TestContextValidModesAccepted(t *testing.T) {
	root, _ := initProject(t)

	for _, mode := range sessionModeNames() {
		t.Run(mode, func(t *testing.T) {
			res := runContextCLI(t, root, "--mode", mode)
			if res.Code != 0 {
				t.Fatalf("--mode %s 应退出码 0，实际 %d（stderr: %s）", mode, res.Code, res.Stderr)
			}
		})
	}

	// 不带 --mode 仍落 default、退出 0（缺省路径没被新校验改坏）。
	if res := runContextCLI(t, root); res.Code != 0 {
		t.Fatalf("不带 --mode 应退出码 0，实际 %d（stderr: %s）", res.Code, res.Stderr)
	}
}

// TestContextModeValidatedBeforeRequireRepo：用法校验必须早于环境校验。
//
// 判据是**在无 .specrune/ 的目录里**跑 `--mode bogus`：漏掉这条位置纪律时，
// requireRepo 抢答「当前目录不是一个 SpecRune 项目」，退出码 1 而非 2，
// agent 拿到的是环境诊断而不是用法纠正。
func TestContextModeValidatedBeforeRequireRepo(t *testing.T) {
	res := runContextCLI(t, t.TempDir(), "--mode", "bogus")
	if res.Code != 2 {
		t.Fatalf("无 .specrune/ 时未知 --mode 仍应报用法错（退出码 2），实际 %d: %s", res.Code, res.Stderr)
	}
	if strings.Contains(res.Stderr, "不是一个 SpecRune 项目") {
		t.Fatalf("用法校验必须早于 requireRepo，实际先报了环境错: %s", res.Stderr)
	}
}

// TestSessionUnknownSubcommandIsUsageError：`session` 未知子命令必须附清单。
func TestSessionUnknownSubcommandIsUsageError(t *testing.T) {
	res := runSessionCLI(t, t.TempDir(), "bogus")
	if res.Code != 2 {
		t.Fatalf("未知 session 子命令应退出码 2，实际 %d（stderr: %s）", res.Code, res.Stderr)
	}
	for _, sub := range sessionSubcommandNames() {
		if !strings.Contains(res.Stderr, sub) {
			t.Errorf("报错未列出子命令 %q: %s", sub, res.Stderr)
		}
	}
}

// TestBridgeUnknownModeFallsBackToDefault：渲染层的 default 兜底是**刻意保留**的第二道闸。
//
// 为什么这条值得锁：CLI 路径已经由 validateSessionMode 挡住未知 mode，于是这段
// 兜底从 CLI 看是死代码——不锁的话，下一个清理死代码的人会顺手删掉它，而删除在
// CLI 上完全看不出后果（那条路早被校验拦住了）。它真正的调用方是 hook-serve 桥：
// 桥直调 localSessionContext、**不经 CLI 校验**，那里报错等于把一个拼错的 mode
// 变成整帧失败（resp 带 error、宿主本轮拿不到 STABLE，且不进微缓存回退）。
//
// 判据是**帧应答本身**：既要有 error 字段（桥不能失败），也要有非空 text（宿主
// 拿得到上下文）。只断言「不报错」会放过「回一个空串」——那正是 req:cli-contract#ipc-payload-contract 反对的谎报成功。
func TestBridgeUnknownModeFallsBackToDefault(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)

	resps := serveHook(t, root, []map[string]any{ctxReq(1, root, "bogus", "hooktest")})
	if len(resps) != 1 {
		t.Fatalf("应回一帧，实际 %d 帧", len(resps))
	}
	if msg, ok := resps[0]["error"].(string); ok && msg != "" {
		t.Fatalf("桥侧未知 mode 不该让整帧失败: %s", msg)
	}
	if text, _ := resps[0]["text"].(string); text == "" {
		t.Fatalf("桥侧未知 mode 应回退到 default 渲染（空文本 = 宿主本轮丢上下文）: %+v", resps[0])
	}
}

// TestSessionAliasStillAccepted：`add` 作为 `record` 的别名仍可输入。
//
// 裁决是「别名可输入但不进清单」，这一条锁前半句：清单纪律不该顺手把兼容别名
// 也删掉，那样老脚本与宿主扩展会一起断。
func TestSessionAliasStillAccepted(t *testing.T) {
	for alias, target := range sessionAliasSubcommands {
		found := false
		for _, c := range sessionSubcommands {
			if c.name == target {
				found = true
			}
		}
		if !found {
			t.Fatalf("别名 %q 指向的 %q 不在子命令表里（拼错会让别名静默失效）", alias, target)
		}
	}

	app := newHelpApp(t)
	// 不给 --title：record 的必填校验在任何写盘之前停住。于是「报的是
	// `session record 需要 --title`」即证明别名确实分发到了 cmdSessionRecord，
	// 而不是撞未知子命令（后者报的是「未知的 session 子命令」）。
	err := app.cmdSession([]string{"add"})
	if _, ok := errors.AsType[*UsageError](err); !ok {
		t.Fatalf("session add 应分发到 record（缺 --title 时报用法错），实际: %v", err)
	}
	if !strings.Contains(err.Error(), "--title") {
		t.Fatalf("session add 应落到 record 的必填校验，实际: %v", err)
	}
}

// TestSessionAliasNotInUserFacingList：裁决的后半句——别名不进用户可见清单。
//
// 结构断言比文本子串断言强：它直接锁「清单里没有别名」这条纪律，
// 文本（sessionHelp / 报错）由 sessionSubcommandNames 派生，别名不在其中。
func TestSessionAliasNotInUserFacingList(t *testing.T) {
	names := sessionSubcommandNames()
	for alias := range sessionAliasSubcommands {
		for _, n := range names {
			if alias == n {
				t.Errorf("别名 %q 不应出现在清单 %v 里", alias, names)
			}
		}
	}

	// 帮助文本同样不得把别名写成正式子命令：agent 照帮助敲才是被支持的那条路。
	app := newHelpApp(t)
	if err := app.cmdSession([]string{"help"}); err != nil {
		t.Fatalf("session help 应成功: %v", err)
	}
	help := stripANSI(app.Stdout.(*bytes.Buffer).String())
	if strings.Contains(help, "add") {
		t.Errorf("sessionHelp 不应把别名 add 写成正式子命令:\n%s", help)
	}
	// 反向：清单里的规范名必须在帮助里出现（清单与帮助的一致性）。
	for _, n := range names {
		if !strings.Contains(help, n) {
			t.Errorf("sessionHelp 缺少清单条目 %q:\n%s", n, help)
		}
	}
}
