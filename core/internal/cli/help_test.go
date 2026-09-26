package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// 本文件锁死需求规格 §14（CLI 用法自发现契约）：四个多子命令组的帮助路径
// 与未知子命令报错。agent 靠「试一下 + 看报错」自我纠错，帮助路径缺失或
// 报错不给清单都会把这条通道堵死（§14.1 的 task record 实录）。
//
// 一致性用「清单驱动」保证：帮助输出逐一与 xxxSubcommands 比对，清单加项
// 而帮助漏改时这里先红，而不是等用户撞上。

// helpGroups 覆盖四个多子命令组；新增组在表里加一行即可同时被下述测试覆盖。
var helpGroups = []struct {
	name string
	list []string
	run  func(*App, []string) error
}{
	{"task", taskSubcommands, (*App).cmdTask},
	{"channel", channelSubcommands, (*App).cmdChannel},
	{"daemon", daemonSubcommands, (*App).cmdDaemon},
	{"mem", memSubcommands, (*App).cmdMem},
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
				out := app.Stdout.(*bytes.Buffer).String()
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

// TestUnknownSubcommandErrorListsAll：未知子命令报错必须附完整清单，
// 一次报错即可完成自我纠正。task record 是 §14.1 记录的真实误用，保留作锚点；
// daemon 用清单外的 bogus 断言同一契约。
func TestUnknownSubcommandErrorListsAll(t *testing.T) {
	for _, g := range []struct {
		name string
		list []string
		run  func(*App, []string) error
		call string
	}{
		{"task", taskSubcommands, (*App).cmdTask, "record"},
		{"daemon", daemonSubcommands, (*App).cmdDaemon, "bogus"},
	} {
		t.Run(g.name+" "+g.call, func(t *testing.T) {
			app := newHelpApp(t)
			err := g.run(app, []string{g.call})
			var ue *UsageError
			if !errors.As(err, &ue) {
				t.Fatalf("specrune %s %s 应返回 UsageError: %v", g.name, g.call, err)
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
// 退出码 2）。channel 裸调用打印帮助、mem 裸调用默认 list，语义不同，不进本表。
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
			var ue *UsageError
			if !errors.As(err, &ue) {
				t.Fatalf("裸 specrune %s 应返回 UsageError: %v", g.name, err)
			}
		})
	}
}
