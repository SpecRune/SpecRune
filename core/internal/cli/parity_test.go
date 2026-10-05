package cli

// 嵌入资产 ↔ 命令面 的一致性护栏。
//
// 缘起（2026-09-25 上游对齐检查）：一份 workflow 模板引用了不存在的
// 子命令——workflow 模板、skills、扩展脚本与 Go 命令分发
// 表分散在不同文件里，靠人记是对不住的，模板改了命令没改（或反过来）
// 必然复发。这里把「资产里出现的每一条 `specrune <组> <子命令>`」钉在
// 测试上：引用不存在的子命令直接红。

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"specrune/internal/trellis"
	trellisassets "specrune/internal/trellis/assets"
	trellisoc "specrune/internal/trellis/ocplatform"
	trellispi "specrune/internal/trellis/piplatform"
)

// assetDocs 收集所有可能引用命令行的嵌入文本，键为来源标识（报错时定位用）。
func assetDocs(t *testing.T) map[string]string {
	t.Helper()
	docs := map[string]string{}
	for _, tpl := range trellis.WorkflowTemplates() {
		docs["workflow/"+tpl.ID] = tpl.Content
	}
	for _, c := range trellisassets.Commands() {
		docs["command/"+c.Name] = c.Content
	}
	for _, s := range trellisassets.Skills() {
		docs["skill/"+s.Name+"/"+s.Rel] = s.Content
	}
	docs["pi/extension.ts"] = trellispi.ExtensionSource()
	docs["oc/plugin.ts"] = trellisoc.PluginSource()
	if len(docs) < 20 {
		t.Fatalf("嵌入资产收集异常：只拿到 %d 份文档，embed 指令可能出了问题", len(docs))
	}
	return docs
}

func toSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		out[it] = true
	}
	return out
}

// dispatchCommands 从 `Run` 的分发 switch 里**派生**全部根命令名
// （`cli.go:82-134`），而不是在测试里另抄一份清单。
//
// 为什么必须派生：这份清单此前硬编码 `task|mem` 两组（见
// TestEmbeddedAssetsOnlyReferenceExistingSubcommands 的历史形态），
// 于是根命令**零覆盖**——`specrune-meta/references/console.md` 教用户运行
// v0.4.0 已删除的 `specrune console`，整套测试全绿。硬编码清单的病根与
// `help_test.go` 的 `rootCommands` 同源：清单加漏一条就是静默盲区，而
// 「清单漂移」正是本测试要防的那类 bug 自己。
//
// 读源码而不是问运行时分发，是因为分发表只存在于 switch 的语法里，没有
// 可遍历的注册表；`help_test.go:44-45` 已把「重构出一份共享注册表」标为
// 本任务范围外。解析 switch 语法树是那份重构之前能拿到的最强派生。
//
// 解析不到任何 case 时必须失败而不是静默返回空集：空集会让下面每一条
// `specrune <组> <子命令>` 都变红，症状与「资产引用全错」无法区分。
func dispatchCommands(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "cli.go", nil, 0)
	if err != nil {
		t.Fatalf("解析 cli.go 失败: %v", err)
	}

	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		// switch command { case "init": ... }
		sw, ok := n.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		if tag, ok := sw.Tag.(*ast.Ident); !ok || tag.Name != "command" {
			return true
		}
		for _, stmt := range sw.Body.List {
			cc, ok := stmt.(*ast.CaseClause)
			if !ok {
				continue
			}
			for _, expr := range cc.List {
				lit, ok := expr.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				// 反引号原样解出；转义串走 strconv 以免 \n 之类失真。
				if name, err := strconv.Unquote(lit.Value); err == nil {
					names = append(names, name)
				}
			}
		}
		return false
	})

	slices.Sort(names)
	names = slices.Compact(names)
	if len(names) == 0 {
		t.Fatal("没从 Run 的分发 switch 里解析出任何根命令——" +
			"解析器失配会让下面的断言把每条引用都判成失效，症状与真实故障无法区分")
	}
	return names
}

// TestDispatchCoversEveryRootCommand 钉住派生本身：分发表加了命令而
// help_test.go 的 rootCommands 漏补时先红，而不是等 agent 撞上。
//
// 与 `rootCommands` 的自陈盲区（只锁「清单 → 帮助」一个方向）互补：本测试
// 锁「switch → 派生」，两条合起来才是双向闭环。
func TestDispatchCoversEveryRootCommand(t *testing.T) {
	// rootCommands 按设计只收「规范命令名 + help/version」，别名（rootAliases）
	// 与令牌（-h / --help 等）另有两张表——比较前先从派生集里剔除，否则
	// 三个方向各差一批，报错指向的却是「表该合并」而非「分发表漏了命令」。
	dispatched := dispatchCommands(t)
	var got []string
	for _, name := range dispatched {
		switch {
		case strings.HasPrefix(name, "-"): // 令牌别名
		case slices.ContainsFunc(rootAliases, func(a struct{ alias, target string }) bool {
			return a.alias == name
		}):
		default:
			got = append(got, name)
		}
	}

	for _, want := range rootCommands {
		if !slices.Contains(got, want) {
			t.Errorf("分发 switch 缺根命令 %q，而 help_test.go 的 rootCommands 列了它", want)
		}
	}
	for _, name := range got {
		if !slices.Contains(rootCommands, name) {
			t.Errorf("分发 switch 多了根命令 %q，help_test.go 的 rootCommands 未补", name)
		}
	}
}

func TestEmbeddedAssetsOnlyReferenceExistingSubcommands(t *testing.T) {
	// 根命令清单从分发表派生，覆盖全部根命令（`console` 这类死链正是
	// 漏在根命令上）。
	roots := toSet(dispatchCommands(t))

	// 多子命令组从 help_test.go 的 rootSubcommandGroups 取，而不是在这里另抄
	// 一份字面量：那份表已经指向 taskSubcommands / memSubcommands /
	// snapshotSubcommands 三个生产清单，只剩 session 组是 test 侧字面量
	// （help_test.go:60-63 说明为何生产代码里至今没有这份清单）。
	// 在此再写一遍 `[]string{"record", "log"}` 就是本文件开头描述的那种漂移
	// ——清单与实现分叉，而清单正是这份护栏要防的对象。
	known := map[string]map[string]bool{}
	for _, g := range rootSubcommandGroups {
		known[g.group] = toSet(g.list)
	}
	if len(known) == 0 {
		t.Fatal("rootSubcommandGroups 是空的——组清单失配会让每条组内引用都判成失效")
	}
	for name, subs := range known {
		// help/-h/--help 是每组都有的隐式子命令，不算进各组清单。
		subs["help"] = true
		// 分发 switch 里的组内别名，与清单不同源，逐个显式列出。
		switch name {
		case "task":
			subs["ls"], subs["get"] = true, true // task.go:45 / task.go:49
		case "session":
			subs["add"] = true // task.go → session.go:27 的 record 别名
		case "snapshot":
			subs["ls"], subs["get"] = true, true // misc.go:335 / misc.go:367
		}
	}

	// 匹配**任意** `specrune <词>`，再拿词去清单里查——而不是把已知组名
	// 编进正则。
	//
	// 方向反了这条测试就是空转：正则只认已知组名时，`specrune nosuchcmd x`
	// 与 `specrune console --open` 根本匹配不上，断言一次都不执行，全绿。
	// 而「已删除的根命令」正是本任务要根治的那一类（console 死在根命令上，
	// 此前的 `task|mem` 白名单对它 100% 漏网）。判据：正则必须能匹配到
	// 不存在的命令，否则护栏是装饰。
	re := regexp.MustCompile(`specrune ([a-z][a-z0-9-]*)(?:\s+([a-z][a-z0-9-]*))?`)

	for name, content := range assetDocs(t) {
		for _, m := range re.FindAllStringSubmatch(content, -1) {
			cmd, second := m[1], m[2]
			// 组名带子命令：第二个 token 必须是该组的真实子命令。
			if subs, isGroup := known[cmd]; isGroup {
				if second == "" {
					continue // 裸组调用合法（task 除外，见 help_test.go）
				}
				if !subs[second] {
					t.Errorf("%s 引用了不存在的子命令: specrune %s %s", name, cmd, second)
				}
				continue
			}
			// 根命令：清单外的词就是失效引用。第二个 token 在这里通常是
			// flag 或占位符，不参与断言。
			//
			// 报错带上「这可能是散文」的出口，是刻意维护护栏可用性：
			// 正则匹配任意 `specrune <词>`（上面解释过为什么不能收窄），
			// 于是「specrune install flow」这类**散文里恰好紧跟命令名的普通
			// 英文词**会误报。误报若没有出路，后人的第一反应是把这条测试关掉，
			// 那比误报本身更糟——护栏一旦被关，`console` 那类死链立刻复发。
			// 不给这条路：改写该行，让这个词不紧跟在 `specrune` 后面。
			if !roots[cmd] {
				t.Errorf("%s 引用了不存在的命令: specrune %s"+
					"（若这是散文里的普通英文词而非命令，改写该行让它不紧跟在"+
					"`specrune` 后面；不要关掉这条测试）", name, cmd)
			}
		}
	}
}

// TestPlatformInfoJSONFieldNames 锁定 `platforms --json` 的输出字段名。
// 上游 Trellis 输出 id / displayName / configDir；字段名一变，切平台
// 的脚本就得跟着改。struct 没有 tag 时 encoding/json 会用 Go 字段名
// （ID/DisplayName/ConfigDir），这个坑已经踩过一次。
func TestPlatformInfoJSONFieldNames(t *testing.T) {
	data, err := json.Marshal(trellis.PlatformInfo{ID: "pi", DisplayName: "Pi Agent", ConfigDir: ".pi/"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{`"id":`, `"displayName":`, `"configDir":`} {
		if !strings.Contains(got, want) {
			t.Fatalf("JSON 输出缺字段 %s: %s", want, got)
		}
	}
}
