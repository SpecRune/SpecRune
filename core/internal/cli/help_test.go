package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
	"specrune/internal/task"
)

// 本文件锁死 req:cli-contract#cli-self-discovery-contract（CLI 用法自发现契约）：各多子命令组的帮助路径、
// 未知子命令报错，以及根帮助覆盖（req:cli-contract#root-help-contract）。agent 靠「试一下 + 看报错」
// 自我纠错，帮助路径缺失或报错不给清单都会把这条通道堵死（req:cli-contract#cli-discovery-background 的
// task record 实录）。
//
// 一致性用「清单驱动」保证：帮助输出逐一与 xxxSubcommands 比对，清单加项
// 而帮助漏改时这里先红，而不是等用户撞上。
//
// （channel 组已随 req:scope#what-is-in-scope 墓碑化移除，不再进本表；req:cli-contract#cli-discovery-contract 的组清单同步收窄。）

// helpGroups 覆盖现存多子命令组；新增组在表里加一行即可同时被下述测试覆盖。
var helpGroups = []struct {
	name string
	list []string
	run  func(*App, []string) error
}{
	{"task", taskSubcommands, (*App).cmdTask},
	{"mem", memSubcommands, (*App).cmdMem},
	{"snapshot", snapshotSubcommands, (*App).cmdSnapshot},
	{"skills", skillsSubcommands, (*App).cmdSkills},
	{"decide", decideSubcommands, (*App).cmdDecide},
}

// rootCommands 是根帮助必须覆盖的全部根命令名，人工对齐 cli.go Run 的分发
// switch（req:cli-contract#root-help-contract）。测试只锁「清单里的名字必须出现在根帮助」这一个方向：
// 清单加项而根帮助漏改会先红；switch 加命令而清单漏更是盲区，靠评审把关。
//
// ponytail: 根治盲区需分发与帮助共用的命令注册表（加命令时编译期即被两处
// 消费），属根帮助结构重构，本任务明确不做。
var rootCommands = []string{
	"init", "context", "decide", "inject", "hook-serve", "codex-hook", "packages", "specs",
	"task", "session", "mem", "snapshot", "import",
	"update", "uninstall", "ablate", "restore", "upgrade",
	"platforms", "skills", "doctor", "dispatch", "workflow", "version", "help",
}

// rootSubcommandGroups 是根帮助必须以**前缀精确形态**（"session log" 而不是
// 子串 "log"）覆盖的子命令组（R4/R5）。
//
// 为什么必须是前缀而不是子串：只断言组名（"session"）时，"session record"
// 一行就让断言为真，于是「根帮助漏了 session log」全绿通过——2026-10-05
// 实测的正是这个形态（`cli.go:222-225` 只写了 session record）。
//
// task / session / mem / snapshot 都用**生产清单**（taskSubcommands /
// sessionSubcommandNames / memSubcommands / snapshotSubcommands）。session 组
// 原先在此处另抄一份 test 侧字面量，只因为 session.go 没有子命令清单；
// 那份清单已随「未知子命令报错附清单」的修复补上，字面量随之退役——留着它
// 的后果是生产侧加子命令、根帮助漏改时这里照样全绿。
var rootSubcommandGroups = []struct {
	group string
	list  []string
}{
	{"task", taskSubcommands},
	{"session", sessionSubcommandNames()},
	{"mem", memSubcommands},
	{"snapshot", snapshotSubcommands},
	{"skills", skillsSubcommands},
	{"decide", decideSubcommands},
}

// rootAliases 是根级别名 → 实际命令（req:cli-contract#root-help-contract）：别名未文档化，agent 就永远
// 用不上它。
var rootAliases = []struct{ alias, target string }{
	{"tasks", "task list"},
	{"spec", "specs"},
	{"snapshots", "snapshot"},
}

// rootIntents 是意图路由段必须覆盖的最小条目集（req:cli-contract#root-help-contract：每条映射指向真实
// 命令形态）。
var rootIntents = []struct{ intent, command string }{
	{"看当前绑定的任务", "task current"},
	{"开始/切换任务", "task start"},
	{"建一个新任务", "task create"},
	{"记录本轮会话", "session record"},
	{"查历史会话", "mem search"},
	{"看会话上下文", "context"},
	{"编译子代理上下文", "context compile"},
	{"看注入快照", "snapshot list"},
	{"看当前工作流阶段", "context --mode phase"},
	{"看运行时识别的宿主", "platforms"},
	{"切工作流模板", "workflow --template"},
}

// newHelpApp 构造只走纯打印路径的 App：帮助与 usage 报错都不触仓库
func newHelpApp(t *testing.T) *App {
	t.Helper()
	return &App{
		Version: "test",
		Stdout:  &bytes.Buffer{},
		Stderr:  &bytes.Buffer{},
		Stdin:   strings.NewReader(""),
		Cwd:     t.TempDir(),
	}
}

// stripANSI 剥离 ANSI 转义序列（req:cli-contract#cli-interaction-style：帮助一致性测试断言前剥离后比对）。
// 这是本文件相对 req:cli-contract#cli-discovery-guard 原口径的唯一变更：内容锁死不变，只是允许输出
// 携带纯视觉叠加的转义序列。
func stripANSI(s string) string {
	var b strings.Builder
	inSeq := false
	for _, r := range s {
		switch {
		case inSeq:
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
				inSeq = false
			}
		case r == 0x1b:
			inSeq = true
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// TestGroupHelpCoversSubcommandList：help/-h/--help 位于子命令位时打印该组
// 用法（err == nil，经 Run 映射即退出码 0），且输出覆盖清单全部条目。
func TestGroupHelpCoversSubcommandList(t *testing.T) {
	for _, g := range helpGroups {
		for _, h := range []string{"help", "-h", "--help"} {
			t.Run(g.name+" "+h, func(t *testing.T) {
				app := newHelpApp(t)
				if err := g.run(app, []string{h}); err != nil {
					t.Fatalf("specrune %s %s 应成功: %v", g.name, h, err)
				}
				out := stripANSI(app.Stdout.(*bytes.Buffer).String())
				for _, sub := range g.list {
					if !strings.Contains(out, sub) {
						t.Errorf("specrune %s %s 的输出缺少清单条目 %q（帮助文本与清单失去一致性）",
							g.name, h, sub)
					}
				}
			})
		}
	}
}

// TestUnknownSubcommandErrorListsAll：任一组用清单外的名字调用，报错必须附
// 完整清单，一次报错即可完成自我纠正。task record 是 req:cli-contract#cli-discovery-background 记录的真实误用，
// 所有组共用它作锚点。
func TestUnknownSubcommandErrorListsAll(t *testing.T) {
	for _, g := range helpGroups {
		t.Run(g.name, func(t *testing.T) {
			app := newHelpApp(t)
			err := g.run(app, []string{"record"})
			var ue *UsageError
			if !errors.As(err, &ue) {
				t.Fatalf("specrune %s record 应返回 UsageError: %v", g.name, err)
			}
			for _, sub := range g.list {
				if !strings.Contains(ue.Msg, sub) {
					t.Errorf("报错文本缺少清单条目 %q: %s", sub, ue.Msg)
				}
			}
		})
	}
}

// TestBareGroupStaysUsageError：裸调用组名保持既有行为（usagef 列清单，
// 退出码 2）。mem / snapshot 裸调用默认 list，是既有高频捷径而非帮助路径
// （req:cli-contract#cli-discovery-contract），不进本表。
func TestBareGroupStaysUsageError(t *testing.T) {
	for _, g := range []struct {
		name string
		run  func(*App, []string) error
	}{
		{"task", (*App).cmdTask},
	} {
		t.Run(g.name, func(t *testing.T) {
			app := newHelpApp(t)
			err := g.run(app, nil)
			if _, ok := errors.AsType[*UsageError](err); !ok {
				t.Fatalf("裸 specrune %s 应返回 UsageError: %v", g.name, err)
			}
		})
	}
}

// TestRootHelpCoversCommands：根帮助必须覆盖全部根命令名与根级别名（req:cli-contract#root-help-contract）。
// 清单驱动：cli.go 的分发 switch 加命令时，先在这里补清单再补帮助文本。
func TestRootHelpCoversCommands(t *testing.T) {
	app := newHelpApp(t)
	app.printHelp()
	out := stripANSI(app.Stdout.(*bytes.Buffer).String())
	for _, name := range rootCommands {
		if !strings.Contains(out, name) {
			t.Errorf("根帮助缺少根命令 %q（req:cli-contract#root-help-contract：根帮助必须覆盖全部分发命令）", name)
		}
	}
	// 子命令组段落逐组前缀精确比对——实录：任务组曾漏 set-base-branch、
	// 会话组曾漏 session log，而当时会话组只断言了组名子串（req:cli-contract#root-help-contract）。
	// 同一盲区不许无测试地复发。
	for _, g := range rootSubcommandGroups {
		for _, sub := range g.list {
			if !strings.Contains(out, g.group+" "+sub) {
				t.Errorf("根帮助%s组缺少 %s %s（req:cli-contract#root-help-contract：子命令组段落须覆盖全部子命令）",
					g.group, g.group, sub)
			}
		}
	}
	for _, a := range rootAliases {
		if !strings.Contains(out, a.alias) || !strings.Contains(out, a.target) {
			t.Errorf("根帮助缺少别名说明 %q → %q（req:cli-contract#root-help-contract：别名必须文档化）", a.alias, a.target)
		}
	}
}

// TestRootHelpIntentRouting：意图路由段存在，且每条映射指向真实命令形态
// （req:cli-contract#root-help-contract：位置在用法之后、分组清单之前，这里锚定条目本身防漂移）。
func TestRootHelpIntentRouting(t *testing.T) {
	app := newHelpApp(t)
	app.printHelp()
	out := stripANSI(app.Stdout.(*bytes.Buffer).String())
	if !strings.Contains(out, "常用意图速查") {
		t.Fatal("根帮助缺少意图路由段（req:cli-contract#root-help-contract）")
	}
	if strings.Index(out, "常用意图速查") > strings.Index(out, "\n项目:") {
		t.Fatal("意图路由段应在分组清单之前（req:cli-contract#root-help-contract）")
	}
	for _, it := range rootIntents {
		if !strings.Contains(out, it.intent) || !strings.Contains(out, it.command) {
			t.Errorf("意图路由缺少条目 %q → %q", it.intent, it.command)
		}
	}
}

// TestSessionHelpPathAlignedWithGroups：session 裸调用与帮助令牌打印用法、
// 成功返回（Run 映射即退出码 0），与组帮助对齐（req:cli-contract#cli-discovery-contract 单子命令族条款）。
func TestSessionHelpPathAlignedWithGroups(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}} {
		app := newHelpApp(t)
		if err := app.cmdSession(args); err != nil {
			t.Fatalf("specrune session %v 应打印用法且成功: %v", args, err)
		}
		out := app.Stdout.(*bytes.Buffer).String()
		if !strings.Contains(out, "record") || !strings.Contains(out, "--title") {
			t.Errorf("session 帮助应覆盖 record 用法与必填项，得到: %s", out)
		}
	}
}

// TestContextHelpDoesNotExecute：context 的帮助令牌只打印用法，绝不执行
// 命令本体（req:cli-contract#cli-discovery-contract「帮助路径不得触发执行」）。Cwd 是无 .specrune 的临时目录：
// 若实现漏了短路，命令会先撞 requireRepo 报错，测试随即红。
func TestContextHelpDoesNotExecute(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}} {
		app := newHelpApp(t)
		if err := app.cmdContext(args); err != nil {
			t.Fatalf("specrune context %v 应打印用法且成功: %v", args, err)
		}
		out := app.Stdout.(*bytes.Buffer).String()
		if !strings.Contains(out, "--mode") || !strings.Contains(out, "compile") {
			t.Errorf("context 帮助应覆盖模式与 compile 子命令，得到: %s", out)
		}
	}
}

// helpShortCircuit 是「根命令 + 帮助令牌 → 用法里必须出现什么」的完整表（R5）。
//
// 表必须**全**：只补一组正是本轮实测的复发形态——session 组漏了 session log，
// 而当时 help_test.go 对 session 组只断言组名子串，`session record` 一行就让
// 断言为真。新增 help 短路时在这里加一行，三种令牌一次覆盖。
//
// tail 是帮助令牌**之后**的参数：parseArgs 保证选项可出现在任意位置
// （req:core/cli-command-surface#parse-args），所以 `update --help --dry-run` 必须同样短路——那正是本轮
// 实测时敲的那条命令。
//
// sub 非空时令牌落在**子命令之后**（`task list-archive --help`）：多子命令组
// 里「组帮助」与「子命令自己的帮助」是两条独立路径，后者最容易漏。
type helpShortCircuitCase struct {
	name string // 根命令名（cli.go 分发 switch 里的那个名字）
	sub  string // 子命令名；根级命令留空
	tail []string
	want []string
}

var helpShortCircuit = []helpShortCircuitCase{
	{name: "task", want: []string{"specrune task", "--slug", "--no-start"}},
	{name: "mem", want: []string{"specrune mem", "--platform", "--include-children"}},
	{name: "snapshot", want: []string{"specrune snapshot", "--repo", "--full"}},
	{name: "skills", want: []string{"specrune skills", "--adapter", "--scope"}},
	{name: "session", want: []string{"specrune session", "session record", "session log"}},
	// 子命令级：令牌在子命令之后。前两条打各自的组帮助（taskHelp /
	// sessionHelp），故 want 里断言的是组帮助的锚点而非子命令专有文案。
	// session record 的 tail 带 --title：**带着必填参数**再问帮助才是真问题
	// ——parseArgs 会把 --help 记成未知 bool 而把 --title 解析成标题，短路若
	// 落在 --title 校验之后，这条命令会真的写会话记录并提交。
	{name: "task", sub: "list-archive", want: []string{"specrune task", "list-archive"}},
	{name: "session", sub: "record", tail: []string{"--title", "收口 help 短路"},
		want: []string{"specrune session record", "--title"}},
	{name: "init", want: []string{"specrune init", "--developer", "--dir"}},
	{name: "context", want: []string{"specrune context", "--mode", "compile"}},
	{name: "decide", want: []string{"specrune decide", "request-route", "review-risk", "review-finding", "spec-conflict", "acceptance-verifiability", "--text-file", "--left-file", "--right-file"}},
	// decide 的入口令牌打的也是同一份组帮助（decide_help.go，入口契约以节的形式住在里面）；
	// want 是这份帮助必须带着的入口契约锚点，令牌落在入口之后也必须短路。
	{name: "decide", sub: "request-route", tail: []string{"--text-file", "x.txt"}, want: []string{"specrune decide request-route", "用途：", "宿主处理：", "decisions:"}},
	{name: "decide", sub: "review-risk", tail: []string{"--text-file", "x.txt"}, want: []string{"specrune decide review-risk", "用途：", "宿主处理：", "decisions:"}},
	{name: "decide", sub: "review-finding", tail: []string{"--text-file", "x.txt"}, want: []string{"specrune decide review-finding", "用途：", "宿主处理：", "decisions:"}},
	{name: "decide", sub: "spec-conflict", tail: []string{"--left-file", "a.txt"}, want: []string{"specrune decide spec-conflict", "用途：", "宿主处理：", "decisions:"}},
	{name: "decide", sub: "acceptance-verifiability", tail: []string{"--text-file", "x.txt"}, want: []string{"specrune decide acceptance-verifiability", "用途：", "宿主处理：", "decisions:"}},
	{name: "inject", want: []string{"specrune inject", "--prompt", "--quiet"}},
	{name: "codex-hook", want: []string{"specrune codex-hook", "stdin", "session_id"}},
	{name: "hook-serve", want: []string{"specrune hook-serve", "stdin", "session.context"}},
	{name: "packages", want: []string{"specrune packages", "--json"}},
	{name: "specs", tail: []string{"--check"}, want: []string{"specrune specs", "--check", "--package"}},
	{name: "update", tail: []string{"--dry-run"}, want: []string{"specrune update", "--dry-run", "--allow-downgrade"}},
	{name: "uninstall", tail: []string{"--dry-run"}, want: []string{"specrune uninstall", "--dry-run"}},
	{name: "ablate", tail: []string{"--dry-run"}, want: []string{"specrune ablate", "specrune restore"}},
	{name: "restore", tail: []string{"--dry-run"}, want: []string{"specrune restore", "--dry-run"}},
	// 三条 stdlib flag 命令：帮助文本由 flag 包自己打印（经 parseFlagSet
	// 中转到 stdout），-h/--help 返回 flag.ErrHelp 而非普通错误（R2）。
	{name: "upgrade", want: []string{"upgrade", "-check"}},
	{name: "platforms", want: []string{"platforms", "-json"}},
	{name: "doctor", want: []string{"specrune doctor", "--fix"}},
	{name: "dispatch", want: []string{"specrune dispatch", "--task", "--codex", "激活"}},
	{name: "workflow", tail: []string{"--list"}, want: []string{"workflow", "-list", "-template", "describe --json"}},
	{name: "workflow", sub: "describe", tail: []string{"--json"}, want: []string{"workflow describe --json", "--repo"}},
}

// TestEveryCommandShortCircuitsHelp：每条实现了 help 短路的命令，三个帮助
// 令牌都必须打印用法并退出码 0（req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」）。
//
// 走 app.Run 而不是直接调 cmdXxx：分发 switch 里删掉一个 case 时，直接调用
// 仍然会通过——那样的「通过」什么也不证明（R4/R5 的反向验证就是靠这一层）。
// App 的 Cwd 是无 .specrune 的临时目录，漏掉短路时命令会撞 requireRepo 报错。
func TestEveryCommandShortCircuitsHelp(t *testing.T) {
	for _, c := range helpShortCircuit {
		for _, token := range []string{"help", "-h", "--help"} {
			label := c.name
			if c.sub != "" {
				label += " " + c.sub
			}
			t.Run(label+" "+token, func(t *testing.T) {
				app := newHelpApp(t)
				args := []string{c.name}
				if c.sub != "" {
					args = append(args, c.sub)
				}
				args = append(append(args, token), c.tail...)
				if code := app.Run(args); code != 0 {
					t.Fatalf("specrune %v 应打印用法并退出码 0，实际退出码 %d", args, code)
				}
				out := stripANSI(app.Stdout.(*bytes.Buffer).String())
				for _, w := range c.want {
					if !strings.Contains(out, w) {
						t.Errorf("specrune %v 的输出缺少用法片段 %q，得到:\n%s", args, w, out)
					}
				}
			})
		}
	}
}

// TestHelpOmitsMigrateFlag：`--migrate` 已废弃，迁移默认执行。
//
// 帮助里再出现它会让 agent 以为迁移仍需显式开启；而 `--migrate` 本身按
// parseArgs 的未知长选项落成布尔 no-op，不报错也不改变行为。
func TestHelpOmitsMigrateFlag(t *testing.T) {
	app := newHelpApp(t)
	if code := app.Run([]string{"update", "--help"}); code != 0 {
		t.Fatalf("update --help 应退出码 0，实际 %d", code)
	}
	updateHelp := stripANSI(app.Stdout.(*bytes.Buffer).String())
	if strings.Contains(updateHelp, "--migrate") {
		t.Fatalf("update 帮助不应再出现 --migrate（迁移已默认执行）:\n%s", updateHelp)
	}

	rootApp := newHelpApp(t)
	if code := rootApp.Run(nil); code != 0 {
		t.Fatalf("根帮助应退出码 0，实际 %d", code)
	}
	rootHelp := stripANSI(rootApp.Stdout.(*bytes.Buffer).String())
	if strings.Contains(rootHelp, "--migrate") {
		t.Fatalf("根帮助不应再出现 --migrate（迁移已默认执行）:\n%s", rootHelp)
	}
}

// TestHelpTokensHaveNoSideEffects：帮助令牌必须在任何写盘之前返回。
//
// 断言点是**磁盘**而不是退出码：本轮那条实测（`specrune update --help` 直接
// 进入扫描）的退出码同样是 0，只断言退出码的用例会全绿通过。update /
// uninstall / ablate / restore / init 都会真动用户文件，所以这里比对目录树指纹。
func TestHelpTokensHaveNoSideEffects(t *testing.T) {
	// 三条「不带 --repo 就会向上找 .specrune/」的命令一律显式锚定仓库根：
	// 开发机上任意上级都可能存在真实 .specrune/，短路一旦失效就会命中它。
	for _, c := range []struct {
		name string
		args []string // 已按 --repo 锚定
	}{
		{"update", []string{"update", "--help", "--force"}},
		{"uninstall", []string{"uninstall", "--help", "--yes"}},
		{"ablate", []string{"ablate", "--help", "--yes"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _ := initProject(t)
			t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
			// 把受管文件改成「用户改过」的样子：update 少了短路就会走
			// --force 把它覆盖回去（与 TestUpdateDetectsUserModification 同夹具）。
			wf := filepath.Join(root, ".specrune", "workflow.md")
			raw, err := os.ReadFile(wf)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(wf, append(raw, []byte("\n\n# my own note\n")...), 0o644); err != nil {
				t.Fatal(err)
			}
			before := treeFingerprint(t, root)

			app := &App{
				Version: "0.1.0", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
				Stdin: strings.NewReader(""), Cwd: root,
			}
			args := append(append([]string{}, c.args...), "--repo", root)
			if code := app.Run(args); code != 0 {
				t.Fatalf("specrune %v 应退出码 0，实际 %d", args, code)
			}
			if got := treeFingerprint(t, root); got != before {
				t.Fatalf("specrune %v 有写盘副作用：help 必须先于一切副作用返回", args)
			}
		})
	}

	// restore：先真的消融出一个事务，「短路没生效」才有东西可还原。
	t.Run("restore", func(t *testing.T) {
		root, _ := initProject(t)
		t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
		app := &App{
			Version: "0.1.0", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
			Stdin: strings.NewReader(""), Cwd: root,
		}
		if err := app.cmdAblate([]string{"--yes", "--repo", root}); err != nil {
			t.Fatalf("消融失败: %v", err)
		}
		ablated := treeFingerprint(t, root)
		if code := app.Run([]string{"restore", "--help", "--yes", "--repo", root}); code != 0 {
			t.Fatalf("restore --help 应退出码 0，实际 %d", code)
		}
		if got := treeFingerprint(t, root); got != ablated {
			t.Fatal("restore --help 有写盘副作用：help 必须先于一切副作用返回")
		}
		// 反证：短路没有把还原「顺手做掉」——真跑一次 restore 仍能拿回项目。
		if err := app.cmdRestore([]string{"--yes", "--repo", root}); err != nil {
			t.Fatalf("还原失败: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, ".specrune", "workflow.md")); err != nil {
			t.Fatalf("真还原之后 workflow.md 应回来: %v", err)
		}
	})

	// init：目标目录是当前目录，所以给一个空目录——少了短路，init 会把整棵
	// 脚手架写进去。
	t.Run("init", func(t *testing.T) {
		dir := t.TempDir()
		app := &App{
			Version: "0.1.0", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
			Stdin: strings.NewReader(""), Cwd: dir,
		}
		before := treeFingerprint(t, dir)
		args := []string{"init", "--help", "--force", "--developer", "bob"}
		if code := app.Run(args); code != 0 {
			t.Fatalf("specrune %v 应退出码 0，实际 %d", args, code)
		}
		if got := treeFingerprint(t, dir); got != before {
			t.Fatalf("specrune %v 有写盘副作用：help 必须先于一切副作用返回", args)
		}
	})

	// session record：会写逐会话记录 **并 git commit**，是全仓最贵的一处失控，
	// 所以这一条必须**带 --title**。
	//
	// 只测 `session record --help` 是测不出真问题的：没有 --title 时
	// flags.flag("title") 为空，命令在 usage 校验那里就退出了（退出码 2），
	// 短路有没有生效根本走不到同一段代码。带上 --title 后，title 校验这道
	// 门槛被满足，短路若落在它之后就一路走到 AddSession——真写盘、真提交。
	// 那正是 parseArgs 兜底分支把 --help 记成 bools["help"] 造成的
	// （req:core/cli-command-surface#parse-args：位置之后的未知 flag 记为真）。
	t.Run("session record", func(t *testing.T) {
		root, _ := initProject(t)
		app := &App{
			Version: "0.1.0", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
			Stdin: strings.NewReader(""), Cwd: root,
		}
		before := treeFingerprint(t, root)
		recordsBefore := len(specrune.RecentTimeline(root, 0))
		args := []string{"session", "record", "--title", "ask for help", "--help", "--repo", root}
		if code := app.Run(args); code != 0 {
			t.Fatalf("specrune %v 应退出码 0，实际 %d", args, code)
		}
		if got := treeFingerprint(t, root); got != before {
			t.Fatalf("specrune %v 有写盘副作用：help 必须先于 --title 校验与 requireRepo 返回", args)
		}
		// 反证：短路没有把「记一笔」顺手做掉——时间线条目数没有前进，
		// 而真跑一次 record 会立刻写下 .specrune/sessions/<id>.md。
		if got := len(specrune.RecentTimeline(root, 0)); got != recordsBefore {
			t.Fatalf("session record --help 不该留下会话记录：%d → %d 条", recordsBefore, got)
		}
	})

	// hook-serve：这里没有磁盘可断言——它的副作用是**对管道读一帧、写一帧响应**。
	// 少了短路时人直接跑它会读到 EOF 然后 return nil：退出码 0、零输出，
	// 正是 req:cli-contract#ipc-payload-contract 反对的「谎报成功」。所以断言点是 stdout 上「没写出响应帧」。
	t.Run("hook-serve", func(t *testing.T) {
		var stdin bytes.Buffer
		// 一条合法请求帧：真进了 serve 循环就必定回一帧带 Content-Length 的响应。
		if err := ipc.WriteMessage(&stdin, []byte(`{"id":7,"method":"workflow.state","params":{}}`)); err != nil {
			t.Fatal(err)
		}
		app := &App{
			Version: "0.1.0", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
			Stdin: &stdin, Cwd: t.TempDir(),
		}
		if code := app.Run([]string{"hook-serve", "--help"}); code != 0 {
			t.Fatalf("hook-serve --help 应退出码 0，实际 %d", code)
		}
		out := stripANSI(app.Stdout.(*bytes.Buffer).String())
		if !strings.HasPrefix(out, "specrune hook-serve") {
			t.Fatalf("hook-serve --help 应先打用法（没进 serve 循环），实际输出:\n%s", out)
		}
	})

	// task list-archive：纯读命令，磁盘指纹不变，所以断言点是**没真的去列归档**。
	// 少了短路时 `--help` 落进 arg(0) 被当月份，撞 archiveMonthRe 报
	// 「月份格式应为 YYYY-MM」；裸 `help` 同样撞——两个令牌两种报错，都是把
	// 帮助令牌当成用户输入。
	t.Run("task list-archive", func(t *testing.T) {
		root, _ := initProject(t)
		for _, token := range []string{"help", "-h", "--help"} {
			app := &App{
				Version: "0.1.0", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
				Stdin: strings.NewReader(""), Cwd: root,
			}
			args := []string{"task", "list-archive", token, "--repo", root}
			if code := app.Run(args); code != 0 {
				t.Fatalf("specrune %v 应退出码 0，实际 %d", args, code)
			}
			out := stripANSI(app.Stdout.(*bytes.Buffer).String())
			// 判据是「打头那行」而不是某个词：`已归档任务` 同时出现在
			// taskHelp 的 `list-archive [YYYY-MM]  列出已归档任务` 一行里，
			// 拿它当子串断言只会恒真。
			if !strings.HasPrefix(out, "specrune task") {
				t.Fatalf("specrune %v 真去列归档了（应先打用法）：\n%s", args, out)
			}
			if !strings.Contains(out, "list-archive") {
				t.Fatalf("specrune %v 的输出应含用法，得到:\n%s", args, out)
			}
			if stderr := app.Stderr.(*bytes.Buffer).String(); strings.Contains(stderr, "月份格式") {
				t.Fatalf("specrune %v 把帮助令牌当月份校验了：%s", args, stderr)
			}
		}
	})
}

// TestTaskHelpStatusVocabulary：task help 的状态词表必须与写白名单一致，且
// 历史撒谎词 done 不得再现（req:task-lifecycle#terminal-state-done-merge）。帮助照抄即报错的值，比不写更坏。
//
// 正向从 TaskStatusValues() 派生：白名单将来扩充时帮助不同步会先红，不硬编码
// 四值。负向必须显式：done 不在白名单里，「白名单值都出现」推不出「done 不
// 出现」，它是被 req:task-lifecycle#terminal-state-done-merge 移出的历史词，要单独点名。
//
// 扫描全文而非单行（design D2）：三处失真分布在词表、描述、示例三行，逐行
// 定位会把断言焊死在排版上。
func TestTaskHelpStatusVocabulary(t *testing.T) {
	app := newHelpApp(t)
	if err := app.cmdTask([]string{"help"}); err != nil {
		t.Fatalf("specrune task help 应成功: %v", err)
	}
	out := stripANSI(app.Stdout.(*bytes.Buffer).String())

	for _, status := range task.TaskStatusValues() {
		if !strings.Contains(out, status) {
			t.Errorf("task help 缺少写白名单状态值 %q（帮助词表与 TaskStatusValues 失去一致性）", status)
		}
	}
	if taskHelpDoneRe.MatchString(out) {
		t.Errorf("task help 不应再出现状态词 done（req:task-lifecycle#terminal-state-done-merge 已把它移出写白名单，照抄帮助写 done 会报错）")
	}
}

// taskHelpDoneRe 用词边界匹配 done：黑名单只锁这个词本身，不误伤恰好包含
// 这四个字母的其他词。
var taskHelpDoneRe = regexp.MustCompile(`\bdone\b`)

// TestInitHelpListsImplementedFlags：initHelp 必须列出已实现的选项
// --dir / --json / --verbose（req:cli-commands#option-registration-cleanup）。帮助不列 = req:cli-contract#cli-self-discovery-contract 自发现契约的盲区：
// agent 敲 help 查不到的选项等于不存在，而它们都有真读点。
//
// 断言按**选项条目行**锚定，不做全文 Contains：全文层面旗标名还会出现在
// 用法梗概（`[--json]`）、语义词还会出现在别的选项行（「不进预览屏」也在
// --force 行）——只查 Contains 的话删掉选项条目行照样全绿（变异验证
// 实测过）。锚定后每个选项都必须有自己的条目行，且关键语义落在同一行。
func TestInitHelpListsImplementedFlags(t *testing.T) {
	app := newHelpApp(t)
	if err := app.cmdInit([]string{"--help"}); err != nil {
		t.Fatalf("specrune init --help 应成功: %v", err)
	}
	out := stripANSI(app.Stdout.(*bytes.Buffer).String())
	lines := strings.Split(out, "\n")

	for _, tc := range []struct{ flag, semantic string }{
		{"--dir", "缺省当前目录"},
		{"--json", "不进预览屏"},
		{"--verbose", "全部写入清单"},
	} {
		entry := -1
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), tc.flag) {
				entry = i
				break
			}
		}
		if entry < 0 {
			t.Errorf("init help 缺少已实现选项 %q 的条目行（req:cli-contract#cli-self-discovery-contract：帮助是 agent 自发现的唯一入口；req:cli-commands#option-registration-cleanup：登记的不只是旗标名）", tc.flag)
			continue
		}
		if !strings.Contains(lines[entry], tc.semantic) {
			t.Errorf("init help 的 %q 条目行缺关键语义 %q：\n%s", tc.flag, tc.semantic, lines[entry])
		}
	}
}

// treeFingerprint 汇总一棵目录树的指纹：相对路径 + 目录/文件标记 + 内容哈希。
//
// 用**内容**而不是 mtime：文件系统的 mtime 精度不一，mtime 会把「内容没变的
// 一次重写」误报成副作用；而真正的写盘一定会改内容或增删条目。
func treeFingerprint(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			fmt.Fprintf(&b, "d %s\n", rel)
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		fmt.Fprintf(&b, "f %s %x\n", rel, sha256.Sum256(raw))
		return nil
	})
	if err != nil {
		t.Fatalf("扫描目录树失败: %v", err)
	}
	return b.String()
}
