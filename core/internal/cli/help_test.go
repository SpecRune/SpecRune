package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// 本文件锁死需求规格 §14（CLI 用法自发现契约）：各多子命令组的帮助路径、
// 未知子命令报错，以及根帮助覆盖（§14.5）。agent 靠「试一下 + 看报错」
// 自我纠错，帮助路径缺失或报错不给清单都会把这条通道堵死（§14.1 的
// task record 实录）。
//
// 一致性用「清单驱动」保证：帮助输出逐一与 xxxSubcommands 比对，清单加项
// 而帮助漏改时这里先红，而不是等用户撞上。
//
// （channel 组已随 §6.1-10 墓碑化移除，不再进本表；§14.2 的组清单同步收窄。）

// helpGroups 覆盖现存多子命令组；新增组在表里加一行即可同时被下述测试覆盖。
var helpGroups = []struct {
	name string
	list []string
	run  func(*App, []string) error
}{
	{"task", taskSubcommands, (*App).cmdTask},
	{"daemon", daemonSubcommands, (*App).cmdDaemon},
	{"mem", memSubcommands, (*App).cmdMem},
	{"snapshot", snapshotSubcommands, (*App).cmdSnapshot},
	{"repo", repoSubcommands, (*App).cmdRepo},
	{"subagent", subagentSubcommands, (*App).cmdSubagent},
}

// rootCommands 是根帮助必须覆盖的全部根命令名，人工对齐 cli.go Run 的分发
// switch（§14.5）。测试只锁「清单里的名字必须出现在根帮助」这一个方向：
// 清单加项而根帮助漏改会先红；switch 加命令而清单漏更是盲区，靠评审把关。
//
// ponytail: 根治盲区需分发与帮助共用的命令注册表（加命令时编译期即被两处
// 消费），属根帮助结构重构，本任务明确不做。
var rootCommands = []string{
	"init", "context", "inject", "hook-serve", "packages", "specs", "task",
	"session", "mem", "daemon", "console", "repo", "snapshot",
	"subagent", "update", "uninstall", "ablate", "restore",
	"platforms", "workflow", "version", "help",
}

// rootAliases 是根级别名 → 实际命令（§14.5）：别名未文档化，agent 就永远
// 用不上它。
var rootAliases = []struct{ alias, target string }{
	{"tasks", "task list"},
	{"spec", "specs"},
	{"snapshots", "snapshot"},
}

// rootIntents 是意图路由段必须覆盖的最小条目集（§14.5：每条映射指向真实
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
	{"看守护进程状态", "daemon status"},
	{"列已装配平台", "platforms"},
	{"切工作流模板", "workflow --list"},
}

// newHelpApp 构造只走纯打印路径的 App：帮助与 usage 报错都不触仓库、
// 不触守护进程，Cwd 用临时目录仅为满足字段非零。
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

// stripANSI 剥离 ANSI 转义序列（§20：帮助一致性测试断言前剥离后比对）。
// 这是本文件相对 §14.4 原口径的唯一变更：内容锁死不变，只是允许输出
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
// 完整清单，一次报错即可完成自我纠正。task record 是 §14.1 记录的真实误用，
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
// 退出码 2）。mem / snapshot / repo / subagent 裸调用默认 list，是既有高频
// 捷径而非帮助路径（§14.2），不进本表。
func TestBareGroupStaysUsageError(t *testing.T) {
	for _, g := range []struct {
		name string
		run  func(*App, []string) error
	}{
		{"task", (*App).cmdTask},
		{"daemon", (*App).cmdDaemon},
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

// TestRootHelpCoversCommands：根帮助必须覆盖全部根命令名与根级别名（§14.5）。
// 清单驱动：cli.go 的分发 switch 加命令时，先在这里补清单再补帮助文本。
func TestRootHelpCoversCommands(t *testing.T) {
	app := newHelpApp(t)
	app.printHelp()
	out := stripANSI(app.Stdout.(*bytes.Buffer).String())
	for _, name := range rootCommands {
		if !strings.Contains(out, name) {
			t.Errorf("根帮助缺少根命令 %q（§14.5：根帮助必须覆盖全部分发命令）", name)
		}
	}
	// 任务组段落与 taskSubcommands 同源比对——实录：该段落曾漏
	// set-base-branch（§14.5），同一盲区不许无测试地复发。
	for _, sub := range taskSubcommands {
		if !strings.Contains(out, "task "+sub) {
			t.Errorf("根帮助任务组缺少 task %s（§14.5：任务组段落须覆盖全部子命令）", sub)
		}
	}
	for _, a := range rootAliases {
		if !strings.Contains(out, a.alias) || !strings.Contains(out, a.target) {
			t.Errorf("根帮助缺少别名说明 %q → %q（§14.5：别名必须文档化）", a.alias, a.target)
		}
	}
}

// TestRootHelpIntentRouting：意图路由段存在，且每条映射指向真实命令形态
// （§14.5：位置在用法之后、分组清单之前，这里锚定条目本身防漂移）。
func TestRootHelpIntentRouting(t *testing.T) {
	app := newHelpApp(t)
	app.printHelp()
	out := stripANSI(app.Stdout.(*bytes.Buffer).String())
	if !strings.Contains(out, "常用意图速查") {
		t.Fatal("根帮助缺少意图路由段（§14.5）")
	}
	// 路由段必须在分组清单（「项目:」）之前。
	if strings.Index(out, "常用意图速查") > strings.Index(out, "\n项目:") {
		t.Fatal("意图路由段应在分组清单之前（§14.5）")
	}
	for _, it := range rootIntents {
		if !strings.Contains(out, it.intent) || !strings.Contains(out, it.command) {
			t.Errorf("意图路由缺少条目 %q → %q", it.intent, it.command)
		}
	}
}

// TestSessionHelpPathAlignedWithGroups：session 裸调用与帮助令牌打印用法、
// 成功返回（Run 映射即退出码 0），与组帮助对齐（§14.2 单子命令族条款）。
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
// 命令本体（§14.2「帮助路径不得触发执行」）。Cwd 是无 .trellis 的临时目录：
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
