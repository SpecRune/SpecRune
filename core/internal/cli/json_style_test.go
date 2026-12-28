package cli

// `--json` 路径永不触碰样式层（req:core/cli-command-surface#exit-code-table）的测试锁。
//
// 背景：这条纪律**没有运行时强制**——`internal/ui` 不知道 `--json` 存在，
// 每个命令全靠自己记得在 `boolFlag("json")` 分支里 `return`。漏掉那一行，
// 输出就变成「JSON + 一行带 ANSI 的话」，而消费方（CI、agent）不会报错，
// 只会静默解析失败（机器输出与人类输出混排）。
//
// 本文件锁两件事：
//
//  1. **逐条覆盖**——`jsonCheckpoints` 把生产代码里每一处 `boolFlag("json")`
//     逐一列全（不是抽一两个代表），每条真跑命令、看真实输出字节。
//  2. **清单不与代码分叉**——`TestJSONCheckpointTableMatchesSource` 用 AST
//     扫生产源码与表逐条比对。下一个人加了检查点却没进表，这里先红。
//
// **为什么必须强推 styled 档**：测试注入的 Stdout 是 buffer（非 TTY），
// `ui.resolve` 因此给 styled=false，样式层在降级档压根不渲染——那样的
// `--json` 用例即使分支漏了 `return` 也照样全绿，是**空转**的。所以下面用
// CLICOLOR_FORCE=1 把 styled 档强推起来（req:core/ui-guidelines#degradation-matrix）：
//
//	CLICOLOR_FORCE=1     resolve: (tty || force) → styled=true
//
// 16 色固定码之后不再需要钉 COLORTERM：序列是常量，出口不按环境推导 profile，
// 同一句断言在 Windows / Linux / CI 结论一致（req:core/ui-guidelines#test-assertions）。

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"specrune/internal/specrune"
)

// jsonKind 区分一处 `boolFlag("json")` 是「输出出口检查点」还是「别的读法」。
type jsonKind int

const (
	// jsonGate：`if flags.boolFlag("json")` 且分支以 `return` 收尾——
	// 纪律要求的那种形态，也是本表真正要跑命令的那些。
	jsonGate jsonKind = iota
	// jsonRead：同一 token 的其他读法（取反守卫、参数传递）。
	// 它们不产生输出出口，但同样在本表里点名，免得这个数被悄悄改小。
	jsonRead
)

func (k jsonKind) String() string {
	if k == jsonGate {
		return "gate"
	}
	return "read"
}

type jsonRun struct {
	stdout, stderr string
	code           int
}

// jsonCheckpointCase 是检查点表的一行。锚点 `file.go:func#n` 里的 n 是该函数
// 内第几处 `boolFlag("json")`（按源码位置）——比行号耐改，改上面的代码
// 不会让这张表失效，而新增/删除检查点一定让 n 或集合变样。
type jsonCheckpointCase struct {
	anchor string
	kind   jsonKind
	note   string
	run    func(t *testing.T) jsonRun
}

// 每一行都必须真跑出一条恰好一个 JSON 值的 stdout，因此**不设 wantJSON 开关**：
// 曾有过这样一个字段，而 33 行全是 true——一个永远为真的开关只会诱导下一个人
// 把它翻成 false，那样单值 JSON 断言就无声消失，且没有任何东西会红。
// read 行同样断言：那处读法所在命令的 --json 输出本就该是一个 JSON 值
// （载荷由同一命令里的 gate 分支或它喂给的那个函数产出）。

// jsonCheckpoints 覆盖生产代码里全部 `boolFlag("json")`。
// 总数由
// TestJSONCheckpointTableMatchesSource 与源码双向比对锁死。
var jsonCheckpoints = []jsonCheckpointCase{
	// task.go：16 处，全部 gate
	{anchor: "task.go:taskCreate#1", kind: jsonGate, note: "建任务（--no-start：不碰会话指针）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "task", "create", "契约", "--slug", "js1", "--description", "d", "--no-start", "--json")
		}},
	{anchor: "task.go:taskStart#1", kind: jsonGate, note: "启动任务",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js2")
			return jsonCLI(app, "task", "start", ref, "--context-key", "json-ck", "--json")
		}},
	{anchor: "task.go:taskCurrent#1", kind: jsonGate, note: "查当前任务（有活跃任务）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js3")
			jsonCLI(app, "task", "start", ref, "--context-key", "json-ck")
			return jsonCLI(app, "task", "current", "--context-key", "json-ck", "--json")
		}},
	{anchor: "task.go:taskFinish#1", kind: jsonGate, note: "收尾（有活跃任务才有 PreviousRef）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js4")
			jsonCLI(app, "task", "start", ref, "--context-key", "json-ck")
			return jsonCLI(app, "task", "finish", "--context-key", "json-ck", "--json")
		}},
	{anchor: "task.go:taskList#1", kind: jsonGate, note: "列活跃与归档任务",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			jsonTask(t, app, "js5")
			return jsonCLI(app, "task", "list", "--json")
		}},
	{anchor: "task.go:taskShow#1", kind: jsonGate, note: "任务详情",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js6")
			return jsonCLI(app, "task", "show", ref, "--json")
		}},
	{anchor: "task.go:taskArchive#1", kind: jsonGate, note: "归档（--no-commit：测试不产生提交）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js7")
			return jsonCLI(app, "task", "archive", ref, "--no-commit", "--json")
		}},
	{anchor: "task.go:taskRename#1", kind: jsonGate, note: "改名",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js8")
			return jsonCLI(app, "task", "rename", ref, "js8b", "--json")
		}},
	{anchor: "task.go:taskAddContext#1", kind: jsonGate, note: "追加上下文条目",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js9")
			return jsonCLI(app, "task", "add-context", ref, "implement", "docs/需求规格.md", "契约依据", "--json")
		}},
	{anchor: "task.go:taskAddContextBatch#1", kind: jsonGate, note: "批量追加上下文条目（--file 形态）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js9b")
			return jsonCLI(app, "task", "add-context", ref, "implement",
				"--file", "docs/一.md", "--file", "docs/二.md", "--reason", "契约依据", "--json")
		}},
	{anchor: "task.go:taskListContext#1", kind: jsonGate, note: "列上下文条目",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js10")
			return jsonCLI(app, "task", "list-context", ref, "--json")
		}},
	{anchor: "task.go:taskValidate#1", kind: jsonGate, note: "校验（载荷先出，退出码后判）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js11")
			return jsonCLI(app, "task", "validate", ref, "--json")
		}},
	{anchor: "task.go:taskLinkSubtask#1", kind: jsonGate, note: "链接子任务（remove-subtask 走同一处检查点）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			parent := jsonTask(t, app, "js12p")
			child := jsonTask(t, app, "js12c")
			return jsonCLI(app, "task", "add-subtask", parent, child, "--json")
		}},
	{anchor: "task.go:taskSetStatus#1", kind: jsonGate, note: "写状态",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js13")
			return jsonCLI(app, "task", "set-status", ref, "in_progress", "--json")
		}},
	{anchor: "task.go:taskNext#1", kind: jsonGate, note: "列可开工子任务",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			parent := jsonTask(t, app, "js14p")
			child := jsonTask(t, app, "js14c")
			jsonCLI(app, "task", "add-subtask", parent, child)
			return jsonCLI(app, "task", "next", parent, "--json")
		}},
	{anchor: "task.go:taskSetDecompose#1", kind: jsonGate, note: "写不拆理由",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "js15")
			return jsonCLI(app, "task", "set-decompose", ref, "单文件改动", "--json")
		}},

	{anchor: "context.go:cmdContext#1", kind: jsonRead,
		note: "读法不是出口：把 json 传给 localSessionContext，让它直接产出载荷",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "context", "--json")
		}},
	{anchor: "context.go:cmdContext#2", kind: jsonGate, note: "会话上下文输出",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "context", "--json")
		}},
	{anchor: "context.go:specsCheck#1", kind: jsonGate, note: "规格引用校验（--check）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "specs", "--check", "--json")
		}},
	{anchor: "context.go:specsTerms#1", kind: jsonGate, note: "术语块投影（--terms，空表也是合法载荷）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "specs", "--terms", "--json")
		}},
	{anchor: "context.go:specsImpact#1", kind: jsonGate, note: "变更影响报告（--impact，恒 0 只报告）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "specs", "--impact", "--files", "core/demo.go", "--json")
		}},
	{anchor: "context.go:specsVerify#1", kind: jsonGate, note: "验证关联报告（--verify，默认只报告）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "specs", "--verify", "--json")
		}},
	{anchor: "doctor.go:cmdDoctor#1", kind: jsonGate, note: "research 校验（载荷先出，退出码后判）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "doctor", "--json")
		}},
	{anchor: "skills.go:cmdSkills#1", kind: jsonGate, note: "技能安装状态（项目 scope）",
		run: func(t *testing.T) jsonRun {
			app, root := jsonProject(t)
			isolateSkillsHome(t)
			return jsonCLI(app, "skills", "status", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")
		}},
	{anchor: "context.go:cmdInject#1", kind: jsonGate, note: "逐轮状态面包屑",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "inject", "--json")
		}},
	{anchor: "context.go:cmdPackages#1", kind: jsonGate, note: "包与规范目录信息",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "packages", "--json")
		}},
	{anchor: "context.go:cmdSpecs#1", kind: jsonGate, note: "列规范文件",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "specs", "--json")
		}},

	// mem.go：5 处，全部 gate
	{anchor: "mem.go:memList#1", kind: jsonGate, note: "列会话",
		run: func(t *testing.T) jsonRun {
			return jsonMemCLI(t, "list")
		}},
	{anchor: "mem.go:memSearch#1", kind: jsonGate, note: "检索会话",
		run: func(t *testing.T) jsonRun {
			return jsonMemCLI(t, "search", "memory")
		}},
	{anchor: "mem.go:memProjects#1", kind: jsonGate, note: "按项目聚合",
		run: func(t *testing.T) jsonRun {
			return jsonMemCLI(t, "projects")
		}},
	{anchor: "mem.go:memContext#1", kind: jsonGate, note: "下钻单会话",
		run: func(t *testing.T) jsonRun {
			return jsonMemCLI(t, "context")
		}},
	{anchor: "mem.go:memExtract#1", kind: jsonGate, note: "抽取对话",
		run: func(t *testing.T) jsonRun {
			return jsonMemCLI(t, "extract")
		}},

	// misc.go：3 处 gate + 1 处 read
	{anchor: "misc.go:cmdInit#1", kind: jsonRead,
		note: "读法不是出口：取反守卫—给了 --json 就既不进预览屏也不弹重初始化菜单，同一个值再传给 runInit",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonFreshApp(t)
			return jsonCLI(app, "init", "--json")
		}},
	{anchor: "misc.go:cmdSnapshot#1", kind: jsonGate, note: "列注入快照",
		run: func(t *testing.T) jsonRun {
			app, root := jsonProject(t)
			jsonSnapshot(t, root, "块一")
			return jsonCLI(app, "snapshot", "list", "--json")
		}},
	{anchor: "misc.go:cmdSnapshot#2", kind: jsonGate, note: "看单条快照",
		run: func(t *testing.T) jsonRun {
			app, root := jsonProject(t)
			id := jsonSnapshot(t, root, "块一")
			return jsonCLI(app, "snapshot", "show", id, "--json")
		}},
	{anchor: "misc.go:cmdSnapshot#3", kind: jsonGate, note: "两份快照对比",
		run: func(t *testing.T) jsonRun {
			app, root := jsonProject(t)
			from := jsonSnapshot(t, root, "块一")
			to := jsonSnapshot(t, root, "块二（多一行）\n第二行")
			return jsonCLI(app, "snapshot", "diff", from, to, "--json")
		}},

	// session.go：4 处，全部 gate
	{anchor: "session.go:cmdSessionLog#1", kind: jsonGate, note: "按关键词检索会话",
		run: func(t *testing.T) jsonRun {
			return jsonCLI(jsonJournalApp(t), "session", "log", "--grep", "会话1", "--json")
		}},
	{anchor: "session.go:cmdSessionLog#2", kind: jsonGate, note: "取单条会话全文",
		run: func(t *testing.T) jsonRun {
			return jsonCLI(jsonJournalApp(t), "session", "log", "--session", "1", "--json")
		}},
	{anchor: "session.go:cmdSessionLog#3", kind: jsonGate, note: "列最近会话",
		run: func(t *testing.T) jsonRun {
			return jsonCLI(jsonJournalApp(t), "session", "log", "--json")
		}},
	{anchor: "session.go:cmdSessionRecord#1", kind: jsonGate, note: "记录会话（--no-commit：测试不产生提交）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "session", "record", "--title", "json 契约", "--no-commit", "--json")
		}},

	// tracker.go：init 一处 read（读 json 压制样式层）+ 一处 gate（JSON 出口），
	// push/pull 各一处 gate。全部读 token 走 env、走假 GitHub 服务器。
	{anchor: "tracker.go:trackerInit#1", kind: jsonRead,
		note: "读法不是出口：读 json 以压制样式层输出",
		run: func(t *testing.T) jsonRun {
			app, _, _ := trackerJSONFixture(t, "json-tracker-init")
			return jsonCLI(app, "task", "tracker", "init", "--json")
		}},
	{anchor: "tracker.go:trackerInit#2", kind: jsonGate, note: "读配置+探测（无旗标）",
		run: func(t *testing.T) jsonRun {
			app, _, _ := trackerJSONFixture(t, "json-tracker-init")
			return jsonCLI(app, "task", "tracker", "init", "--json")
		}},
	{anchor: "tracker_pr.go:trackerLink#1", kind: jsonGate, note: "链接 issue URL",
		run: func(t *testing.T) jsonRun {
			app, ref, _ := trackerJSONFixture(t, "json-tracker-link")
			return jsonCLI(app, "task", "tracker", "link", ref, "https://github.com/o/r/issues/5", "--json")
		}},
	{anchor: "tracker_pr.go:trackerPush#1", kind: jsonGate, note: "创建 issue（无关联）",
		run: func(t *testing.T) jsonRun {
			app, ref, _ := trackerJSONFixture(t, "json-tracker-push")
			return jsonCLI(app, "task", "tracker", "push", ref, "--json")
		}},
	{anchor: "tracker_pr.go:trackerPull#1", kind: jsonGate, note: "读远端状态",
		run: func(t *testing.T) jsonRun {
			app, ref, taskDir := trackerJSONFixture2(t, "json-tracker-pull")
			if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
				t.Fatalf("SetTaskMeta: %v", err)
			}
			return jsonCLI(app, "task", "tracker", "pull", ref, "--json")
		}},
	{anchor: "tracker_pr.go:trackerLinkPR#1", kind: jsonGate, note: "记下 PR 身份（评论落点）",
		run: func(t *testing.T) jsonRun {
			app, ref, _ := trackerJSONFixture(t, "json-tracker-link-pr")
			return jsonCLI(app, "task", "tracker", "link-pr", ref, "https://github.com/o/r/pull/9", "--json")
		}},
	{anchor: "tracker_pr.go:trackerComment#1", kind: jsonRead, note: "读法不是出口：--list 与退出共用一个 json 开关",
		run: func(t *testing.T) jsonRun {
			app, ref, taskDir := trackerJSONFixture2(t, "json-tracker-comment-list")
			if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
				t.Fatalf("SetTaskMeta: %v", err)
			}
			return jsonCLI(app, "task", "tracker", "comment", ref, "--issue", "--list", "--json")
		}},
	{anchor: "tracker_pr.go:trackerComment#2", kind: jsonGate, note: "追加一条评论",
		run: func(t *testing.T) jsonRun {
			app, ref, taskDir := trackerJSONFixture2(t, "json-tracker-comment")
			if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
				t.Fatalf("SetTaskMeta: %v", err)
			}
			app.Stdin = strings.NewReader("台账正文")
			return jsonCLI(app, "task", "tracker", "comment", ref, "--stdin", "--json")
		}},

	{anchor: "goal_input.go:taskGoalInput#1", kind: jsonGate, note: "从标准输入解析验收项，不访问任务目录",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonFreshApp(t)
			app.Stdin = strings.NewReader("## 验收标准\n- [ ] 修改说明\n")
			return jsonCLI(app, "task", "goal-input", "criteria", "--stdin", "--json")
		}},

	// 12-01 tracker 模式：正文读写、迁移、init 选择（req:external-tracker#tracker-body-sections）。
	{anchor: "taskdoc.go:taskDoc#1", kind: jsonRead,
		note: "读法不是出口：状态/读正文分支共用一个 json 开关",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			ref := jsonTask(t, app, "jsdoc")
			return jsonCLI(app, "task", "doc", ref, "--json")
		}},
	{anchor: "taskdoc.go:trackerAdopt#1", kind: jsonGate, note: "在线模式迁移本地正文（无本地文件也出 JSON）",
		run: func(t *testing.T) jsonRun {
			_, app, ref, _ := onlineProject(t, newBodyFixture(t, "描述"))
			return jsonCLI(app, "task", "tracker", "adopt", ref, "--json")
		}},
	{anchor: "tracker_mode.go:resolveTrackerInit#1", kind: jsonGate,
		note: "init 的 --json：给了就不弹交互询问",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "init", "--json", "--tracker", "online", "--tracker-type", "github",
				"--tracker-owner", "o", "--tracker-project", "r", "--tracker-token-env", "TRACKER_TEST_TOKEN")
		}},
	{anchor: "tracker_mode.go:resolveTrackerInit#2", kind: jsonRead,
		note: "同一处旗标的第二读法：--json 也关掉 owner/project 的弹问",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "init", "--json", "--tracker", "online", "--tracker-type", "github",
				"--tracker-owner", "o", "--tracker-project", "r", "--tracker-token-env", "TRACKER_TEST_TOKEN")
		}},
	{anchor: "decide.go:cmdDecideRequestRoute#1", kind: jsonGate, note: "decide request-route（默认配置关闭，返回 fallback/disabled）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "decide", "request-route", "--text-file", "-", "--json")
		}},
	{anchor: "decide.go:cmdDecideReviewRisk#1", kind: jsonGate, note: "decide review-risk（默认配置关闭，返回 fallback/disabled）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "decide", "review-risk", "--text-file", "-", "--json")
		}},
	{anchor: "decide.go:cmdDecideReviewFinding#1", kind: jsonGate, note: "decide review-finding（默认配置关闭，返回 fallback/disabled）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "decide", "review-finding", "--text-file", "-", "--json")
		}},
	{anchor: "decide.go:cmdDecideSpecConflict#1", kind: jsonGate, note: "decide spec-conflict（默认配置关闭，返回 fallback/disabled）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json")
		}},
	{anchor: "decide.go:cmdDecideAcceptanceVerifiability#1", kind: jsonGate, note: "decide acceptance-verifiability（默认配置关闭，返回 fallback/disabled）",
		run: func(t *testing.T) jsonRun {
			app, _ := jsonProject(t)
			return jsonCLI(app, "decide", "acceptance-verifiability", "--text-file", "-", "--json")
		}},
}

// jsonFreshApp 造一个还没初始化过的项目 App（`init` 的前置）。
func jsonFreshApp(t *testing.T) (*App, string) {
	t.Helper()
	return newInitApp(t)
}

// jsonProject 造一个已 init 且已 git init 的项目 App。git 是 create / archive
// 的前置：base_branch 解析与归档校验都要碰 git，少了它行为会偏离真实使用
// （与 newGapTestApp 同一条理由）。
func jsonProject(t *testing.T) (*App, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	app, root, _ := newGapTestApp(t)
	return app, root
}

func jsonJournalApp(t *testing.T) *App {
	t.Helper()
	root := sessionLogFixture(t, "alice", 2)
	return &App{
		Version: "test", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
		Stdin: strings.NewReader(""), Cwd: root,
	}
}

// jsonTask 建一个任务，返回它的引用（MM-DD-slug）。
//
// 顺手写一条不拆理由：这些用例关心的是 `--json` 出口纪律，不是拆分闸门；
// 不写的话 `task start` 会在闸门处被拒，测的就不是它要测的东西了。
func jsonTask(t *testing.T, app *App, slug string) string {
	t.Helper()
	if err := app.cmdTask([]string{"create", "标题", "--slug", slug, "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create %s: %v", slug, err)
	}
	ref := time.Now().Format("01-02") + "-" + slug
	jsonDecompose(t, app, ref)
	return ref
}

// jsonDecompose 给任务写一条不拆理由，让 `task start` 的拆分闸门放行。
func jsonDecompose(t *testing.T, app *App, ref string) {
	t.Helper()
	if err := app.cmdTask([]string{"set-decompose", ref, "测试夹具：单点改动，不拆分"}); err != nil {
		t.Fatalf("set-decompose %s: %v", ref, err)
	}
}

func jsonSnapshot(t *testing.T, root, block string) string {
	t.Helper()
	rec := &specrune.SnapshotRecord{
		Meta: specrune.SnapshotMeta{
			ID: specrune.NewSnapshotID(), TaskRef: "json-ck", TaskName: "契约任务",
			Agent: "implement", CreatedAt: "2026-10-06T00:00:00Z",
		},
		Block: block,
	}
	if err := specrune.SaveSnapshot(root, rec); err != nil {
		t.Fatalf("落快照失败: %v", err)
	}
	return rec.Meta.ID
}

// 任务状态 planning（不写不拆理由——本检查点关心的是 --json 出口纪律，不是拆分闸门）。
func trackerJSONFixture(t *testing.T, slug string) (*App, string, *trackerFixture) {
	t.Helper()
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	_, ref := writeTaskJSON(t, root, slug, "planning")
	return app, ref, fixture
}

// trackerJSONFixture2 同 trackerJSONFixture，但额外返回 taskDir（pull 需要写 meta.tracker）。
func trackerJSONFixture2(t *testing.T, slug string) (*App, string, string) {
	t.Helper()
	root, app := initTrackerTestProject(t)
	fixture := newTrackerFixture(t)
	writeTrackerConfig(t, root, fixture.server.URL)
	taskDir, ref := writeTaskJSON(t, root, slug, "planning")
	return app, ref, taskDir
}

// jsonReset 清空两个流。夹具（init、建任务）留在同一个 buffer 里的输出必须先
// 清掉——否则被检的就不是被测命令的输出了。
func jsonReset(app *App) {
	if b, ok := app.Stdout.(*strings.Builder); ok {
		b.Reset()
	}
	if b, ok := app.Stderr.(*strings.Builder); ok {
		b.Reset()
	}
}

// jsonCLI 走 `App.Run`（真实入口，含分发）跑一条命令，返回两个流与退出码。
//
// 走 Run 而不是直调 cmdXxx：直调时即使分发 switch 少了一个 case，这里照样
// 通过——`help_test.go` 的 TestEveryCommandShortCircuitsHelp 已记过这条教训。
func jsonCLI(app *App, args ...string) jsonRun {
	jsonReset(app)
	res := jsonRun{code: app.Run(args)}
	if b, ok := app.Stdout.(*strings.Builder); ok {
		res.stdout = b.String()
	}
	if b, ok := app.Stderr.(*strings.Builder); ok {
		res.stderr = b.String()
	}
	return res
}

// jsonMemCLI 造一份隔离的会话库与一个只服务本次调用的 App。
//
// mem 族不落在 SpecRune 仓库里（它读宿主的会话库），所以这里不建项目；
// `--cwd` 显式给出，免得作用域退化成 global。`context` / `extract` 的第一个
// 位置参数是会话 id，其余子命令不是。
func jsonMemCLI(t *testing.T, sub string, rest ...string) jsonRun {
	t.Helper()
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIPi(t, cwd)
	app := &App{
		Version: "test", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
		Stdin: strings.NewReader(""), Cwd: cwd,
	}
	argv := []string{"mem", sub}
	if sub == "context" || sub == "extract" {
		argv = append(argv, id)
	}
	argv = append(argv, rest...)
	return jsonCLI(app, append(argv, "--cwd", cwd, "--json")...)
}

// TestJSONCheckpointsNeverTouchStyle 逐条跑全部检查点，断言**实际输出字节**
// 里没有 ANSI 转义序列，且 stdout 恰好是一个 JSON 值。
//
// 断言点选输出而非「某分支调用了 printJSON」：后者锁不住纪律——
// printJSON 之后补一行 `a.ui().OK(...)` 的破坏形态照样全绿，而这正是
// req:core/cli-command-surface#usage-error-reporting 点名的反例。
func TestJSONCheckpointsNeverTouchStyle(t *testing.T) {
	// 断言能成立的前提，见文件头：让样式层真的渲染转义序列。
	t.Setenv("CLICOLOR_FORCE", "1")

	for _, tc := range jsonCheckpoints {
		t.Run(tc.anchor, func(t *testing.T) {
			got := tc.run(t)
			if res := got.stdout; strings.Contains(res, "\x1b") {
				t.Errorf("stdout 混入 ANSI 转义序列（--json 分支碰了样式层）:\n%q", res)
			}
			if res := got.stderr; strings.Contains(res, "\x1b") {
				t.Errorf("stderr 混入 ANSI 转义序列:\n%q", res)
			}
			assertSingleJSON(t, got)
		})
	}
}

// assertSingleJSON 断言 stdout 恰好是一个 JSON 值——不只是「里面有一段能解析」。
//
// 用 Unmarshal 而不是 json.Compact 比对：printJSON 走 MarshalIndent（缩进是
// 有意的），Compact 会把它压掉再比，逐条误报。Unmarshal 自己就拒绝顶层值之后
// 的非空白内容（"after top-level value"），尾部混排照样抓得到。
func assertSingleJSON(t *testing.T, got jsonRun) {
	t.Helper()
	var probe any
	if err := json.Unmarshal([]byte(got.stdout), &probe); err != nil {
		t.Fatalf("stdout 不是恰好一个 JSON 值（命令多半没走到 --json 检查点，退出码 %d）: %v\nstdout=%q\nstderr=%q",
			got.code, err, got.stdout, got.stderr)
	}
}

// TestStyledPathIsObservable 防「断言空转」：同一批环境变量下，文本路径**必须**
// 能吐出转义序列。少了这一条，上面那些用例可能在样式层压根不渲染的环境里
// 全绿——那时它们锁的是「输出里没有本来就不会有的东西」。
func TestStyledPathIsObservable(t *testing.T) {
	t.Setenv("CLICOLOR_FORCE", "1")
	// 宿主 NO_COLOR 一票否决且优先于 CLICOLOR_FORCE（ui/env.go 的
	// no-color.org 惯例）——不隔离的话本哨兵在 NO_COLOR 宿主上必红
	//（强制失效→无转义），而它要守护的「样式层活着」结论就环境相关了。
	t.Setenv("NO_COLOR", "")
	// TERM=dumb 同为一票否决（styled = (tty||force) && !noColor && !dumb）。
	// 代理宿主常注入 TERM=dumb——不钉死 TERM，CLICOLOR_FORCE 也白设，
	// 断言照样空转。
	t.Setenv("TERM", "xterm-256color")

	app, _ := jsonProject(t)
	jsonTask(t, app, "obs")
	got := jsonCLI(app, "task", "list")
	if !strings.Contains(got.stdout, "\x1b") {
		t.Fatalf("文本路径在强制 styled 下仍无转义序列，--json 断言将空转:\n%q", got.stdout)
	}
}

type jsonSite struct {
	anchor string
	kind   jsonKind
}

// TestJSONCheckpointTableMatchesSource 锁「表与代码不分叉」。
//
// 这是 R2 的守护断言：漏掉的检查点等于没锁，而**清单漏登记**比漏测试更隐蔽
// ——新加一处 `--json` 分支、忘了往表里加一行，用例照样全绿。这里用 AST 扫
// 生产源码（AST 而非正则：`flags.boolFlag("json")` 在注释与字符串里出现不算数），
// 与表双向比对：
//
//	源码有、表里没有 → 报错（新检查点漏登记）
//	表里有、源码没有 → 报错（检查点已删，表该跟着删）
//	两边都在但 kind 不同 → 报错（出口被改成读法，或反过来）
//
// kind 的判据是「调用是否落在某个 if 的条件里，且那个 if 以 return 收尾」：
// 取反守卫（misc.go:cmdInit#1，条件里取反、body 是 switch）与参数传递
// （context.go:cmdContext#1，落在 if 的 init 语句里）都不是输出出口；
// 而 spec 点名的反例——漏掉 return ——正是「body 不以 return 收尾」。
func TestJSONCheckpointTableMatchesSource(t *testing.T) {
	found := scanJSONCheckpoints(t)

	declared := map[string]jsonKind{}
	for _, tc := range jsonCheckpoints {
		if prev, dup := declared[tc.anchor]; dup {
			t.Errorf("表里锚点重复: %s（已登记的 kind=%s）", tc.anchor, prev)
		}
		declared[tc.anchor] = tc.kind
	}

	for anchor, site := range found {
		gotKind, ok := declared[anchor]
		switch {
		case !ok:
			t.Errorf("源码新增了检查点 %s（%s），但没登记进 jsonCheckpoints 表——"+
				"请补一行并真跑命令断言它的输出", anchor, site.kind)
		case gotKind != site.kind:
			t.Errorf("检查点 %s 的形态变了：源码是 %s，表里写的是 %s。"+
				"漏掉 return 或改了判据都在这里露出来", anchor, site.kind, gotKind)
		}
	}
	for anchor, kind := range declared {
		if _, ok := found[anchor]; !ok {
			t.Errorf("表里的 %s（%s）在生产源码里已不存在，请删掉这一行", anchor, kind)
		}
	}

	if len(jsonCheckpoints) != len(found) {
		t.Errorf("检查点总数：表 %d / 源码 %d，两者不等即有一处漏登记。"+
			"spec §3 的计数，改动它必须同时改 spec", len(jsonCheckpoints), len(found))
	}
}

// TestJSONCheckpointCountsMatchSpec 钉住 req:core/cli-command-surface#json-bypass-discipline
// 写明的两个计数。上一条只锁「表 = 源码」：源码与表同涨同跌时它全绿，spec 里的
// 数字却已经过时——agent 据它判断「覆盖面有多大」就被误导。
func TestJSONCheckpointCountsMatchSpec(t *testing.T) {
	var gates, reads int
	for _, tc := range jsonCheckpoints {
		if tc.kind == jsonGate {
			gates++
		} else {
			reads++
		}
	}
	if gates != 52 || reads != 6 {
		t.Errorf("--json 检查点计数：gate %d（spec 写 52）/ read %d（spec 写 6）；改动检查点时必须同步 spec", gates, reads)
	}
}

// scanJSONCheckpoints 用 AST 扫出生产代码里全部 `boolFlag("json")`，锚点为
// `文件.go:函数名#该函数内第几处`。
// 用 os.ReadDir + ParseFile 而不是 parser.ParseDir：后者已废弃（且它按**包名**
// 分组、忽略 build tag），而本表要的恰恰是「逐个 .go 文件」。
func scanJSONCheckpoints(t *testing.T) map[string]jsonSite {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读取包目录失败: %v", err)
	}
	fset := token.NewFileSet()
	out := map[string]jsonSite{}
	for _, e := range entries {
		name := e.Name()
		// 测试文件里的同名调用不是检查点。
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, perr := parser.ParseFile(fset, name, nil, 0)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", name, perr)
		}
		for _, site := range scanJSONFile(t, fset, file, name) {
			out[site.anchor] = site
		}
	}
	return out
}

// scanJSONFile 扫一个文件里的全部 `boolFlag("json")` 调用点。
//
// 除了返回检查点，它还会就地报错两类「不属于检查点」的问题（直读 bools 的
// 绕过写法、落不到具名函数的调用点）——它们同样只有扫源码才看得见，而按
// 检查点登记只会把问题藏进表里。
func scanJSONFile(t *testing.T, fset *token.FileSet, file *ast.File, name string) []jsonSite {
	// 绕过 boolFlag 直读 bools 的形态不是「另一种检查点」，是错误：记进表里
	// 等于在 spec §3 的 53 处之外承认它合法，而它漏掉 `--json=true`。
	checkRawJSONBoolReads(t, fset, file, name)

	// 先收集函数与 if，后面靠「谁最小且包含它」判断归属。
	var funcDecls []*ast.FuncDecl
	var ifs []*ast.IfStmt
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.FuncDecl:
			funcDecls = append(funcDecls, v)
		case *ast.IfStmt:
			ifs = append(ifs, v)
		}
		return true
	})
	inner := func(from, to token.Pos) int {
		best, bestWidth := -1, token.Pos(0)
		for i := range ifs {
			if ifs[i].Pos() <= from && to <= ifs[i].End() {
				if width := ifs[i].End() - ifs[i].Pos(); best < 0 || width < bestWidth {
					best, bestWidth = i, width
				}
			}
		}
		return best
	}

	type hit struct {
		pos  token.Pos
		kind jsonKind
		fn   string
	}
	var hits []hit
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !isBoolFlagJSON(call) {
			return true
		}
		var fn string
		for _, fd := range funcDecls {
			if fd.Pos() <= call.Pos() && call.End() <= fd.End() {
				fn = fd.Name.Name
				break
			}
		}
		if fn == "" {
			// 兜底而非放行：调用点不属于任何具名函数（顶层 var 初始化、闭包、
			// 方法值……）时没有锚点，若在此静默跳过，就多出一条「加检查点却
			// 既不进表也不报错」的后门——那正是本测试存在的理由要防的形态。
			t.Errorf("%s:%d 有 boolFlag(\"json\") 不落在任何具名函数内"+
				"（顶层 var 初始化或闭包），本表无法给它锚点。"+
				"请把它挪进具名函数，或在 jsonCheckpoints 里补一行",
				name, fset.Position(call.Pos()).Line)
			return true
		}
		kind := jsonRead
		if i := inner(call.Pos(), call.End()); i >= 0 {
			v := ifs[i]
			inCond := v.Cond.Pos() <= call.Pos() && call.End() <= v.Cond.End()
			body := v.Body.List
			endsInReturn := len(body) > 0 && isReturnStmt(body[len(body)-1])
			if inCond && endsInReturn {
				kind = jsonGate
			}
		}
		hits = append(hits, hit{pos: call.Pos(), kind: kind, fn: fn})
		return true
	})

	sort.SliceStable(hits, func(i, j int) bool { return hits[i].pos < hits[j].pos })
	seen := map[string]int{}
	out := make([]jsonSite, 0, len(hits))
	for _, h := range hits {
		seen[h.fn]++
		out = append(out, jsonSite{
			anchor: name + ":" + h.fn + "#" + strconv.Itoa(seen[h.fn]),
			kind:   h.kind,
		})
	}
	return out
}

func isReturnStmt(s ast.Stmt) bool {
	_, ok := s.(*ast.ReturnStmt)
	return ok
}

func isBoolFlagJSON(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "boolFlag" || len(call.Args) == 0 {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && strings.Trim(lit.Value, `"`) == "json"
}

// checkRawJSONBoolReads 报错「绕过 boolFlag 碰 `bools["json"]`」的写法（读与写）。
//
// **为什么这是 bug 而不是另一种合法写法**：`boolFlag` 同时认裸标志与带值
// 形态（`--json` / `--json=true|yes|1|on`，cli.go:471-484），而 `bools["json"]`
// 只认前者。直读会让 `--json=true` 被**静默**忽略、命令退回文本输出路径，
// 而 `--json` 的消费方是 agent 与 CI——它们不报错，只解析失败。所以这种
// 写法必须当场报错，而不是当成「另一种检查点」收进表里：进了表就等于在
// spec §3 记的 53 处之外承认一种合法形态，而它不是。
//
// 读法与写进去（`bools["json"] = true`）都报，但**两条文案必须分开**：赋值左侧
// 在 AST 里同样是 IndexExpr，两者的后果是**相反**的——读法是带值形态被静默忽略、
// 命令退回文本路径，写法是 `--json` 恒真、命令一律走 JSON 出口。共用一条文案
// 等于让写入方照着一条反着的因果去排查（改法也不同，见下）。
func checkRawJSONBoolReads(t *testing.T, fset *token.FileSet, file *ast.File, name string) {
	t.Helper()
	// 先标出哪些 IndexExpr 是赋值左侧：判据只能来自 AST 的父节点关系，
	// 而 ast.Inspect 不回传父节点，所以先扫一遍 AssignStmt 收集位置。
	writes := map[token.Pos]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, lhs := range as.Lhs {
			if idx, ok := lhs.(*ast.IndexExpr); ok && isRawJSONBoolRead(idx) {
				writes[idx.Pos()] = true
			}
		}
		return true
	})

	ast.Inspect(file, func(n ast.Node) bool {
		idx, ok := n.(*ast.IndexExpr)
		if !ok || !isRawJSONBoolRead(idx) {
			return true
		}
		line := fset.Position(idx.Pos()).Line
		if writes[idx.Pos()] {
			t.Errorf("%s:%d 往 bools[\"json\"] 写值绕过了 boolFlag："+
				"bools 是 parseArgs 的解析结果，不是命令该改的状态——改写它等于伪造标志，"+
				"没给 --json 的调用也会走 JSON 出口。"+
				"要让下游同样走 JSON 路径，请把 json 布尔当参数传下去；"+
				"读它只能用 boolFlag(\"json\")", name, line)
			return true
		}
		t.Errorf("%s:%d 直读 bools[\"json\"] 绕过了 boolFlag："+
			"bools 只记裸 --json，--json=true/yes/1/on 会被静默忽略、命令退回文本路径"+
			"（--json 的消费方是 agent 与 CI，解析失败不会有人拦）。"+
			"请改用 boolFlag(\"json\")", name, line)
		return true
	})
}

// isRawJSONBoolRead 认 `<任意>.bools["json"]` 的索引表达式。
//
// **下标必须恰为一个字符串字面量 `"json"`**，两种相邻形态都不算：
//   - 变量下标 `flags.bools[name]`——`mem.go` 的 `parseCountFlag` 就是这种
//     形态，处理的是 `--limit` 一类数字选项，与 `--json` 无关。
//   - 字面量但不是 "json"：`task.go:1857` 的 `flags.bools["note"]` 是
//     `--note` 的取反守卫，同样与 `--json` 无关。
//
// 误报有代价：门禁一旦变成噪音源就会被忽略（quality-guidelines.md
// 「测试纪律」），那时连真的绕过也一起看不见了。
//
// 用 `strconv.Unquote` 而不是像 `isBoolFlagJSON` 那样 Trim 双引号：raw
// string 形态（反引号包着的 json）Trim 不掉反引号，会漏检。
func isRawJSONBoolRead(idx *ast.IndexExpr) bool {
	sel, ok := idx.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "bools" {
		return false
	}
	lit, ok := idx.Index.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	v, err := strconv.Unquote(lit.Value)
	return err == nil && v == "json"
}

// TestJSONFlagDeclarationsHaveReaders 锁 json 纪律的另一半。读点护栏
// （jsonCheckpoints 表）只锁「用了 json 必须 return」；本测试锁「声明了
// json 必须用」——2026-10-06 清掉的六处死声明（update / uninstall /
// taskSetField 族）靠读点表天然失明，活了多个审计周期。
//
// 判据：parseArgs 参数列表出现字符串字面量 `"json"` 的外层函数，函数体内
// 必须存在 boolFlag("json")（或 flag("json")）读点。同函数而非同文件：
// A 命令的读点不能给 B 命令的声明作证。真出现 flags 原样下传的
// pass-through 模式时，进 jsonPassThroughDeclarations 豁免名单并写理由。
//
// 无静默跳过路径（与 scanJSONFile 同一条纪律）：字面量经 strconv.Unquote
// 折叠，反引号/转义写法的 `json` 一样算数；落不到任何具名函数的声明
// （顶层 var 初始化 / FuncLit）直接报错而不是跳过——跳过就是给下一处
// 「声明即死」留后门。
func TestJSONFlagDeclarationsHaveReaders(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读取包目录失败: %v", err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		// 测试文件里的 parseArgs 调用不是声明点，与 scanJSONCheckpoints 同一约定。
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, perr := parser.ParseFile(fset, name, nil, 0)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", name, perr)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				// 顶层 var 初始化 / FuncLit 里的 parseArgs json 声明没有外层
				// 函数可归属读点，无法进入下面的同函数判定——报错而不是跳过，
				// 与 scanJSONFile 对落不到具名函数的读点同一条规则。
				if gd, isGen := decl.(*ast.GenDecl); isGen {
					ast.Inspect(gd, func(n ast.Node) bool {
						call, isCall := n.(*ast.CallExpr)
						if !isCall {
							return true
						}
						if _, declares := parseArgsJSONDeclaration(call); declares {
							t.Errorf("%s 顶层初始化里的 json 声明没有外层函数——护栏无法定位读点，落不进任何命令函数的 parseArgs 调用应当删除", fset.Position(call.Pos()))
						}
						return true
					})
				}
				continue
			}
			declAt := token.NoPos
			ast.Inspect(fn, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if at, declares := parseArgsJSONDeclaration(call); declares {
					declAt = at
				}
				return true
			})
			if declAt == token.NoPos {
				continue
			}
			hasRead := false
			ast.Inspect(fn, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "boolFlag" && sel.Sel.Name != "flag") {
					return true
				}
				if len(call.Args) == 0 {
					return true
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				v, err := strconv.Unquote(lit.Value)
				if err == nil && v == "json" {
					hasRead = true
				}
				return true
			})
			if !hasRead {
				key := name + ":" + fn.Name.Name
				if reason, exempt := jsonPassThroughDeclarations[key]; exempt {
					_ = reason // 豁免名单的值是给人读的理由；机制上命中即放行
					continue
				}
				pos := fset.Position(declAt)
				t.Errorf("%s:%d %s 声明了 --json 却没有任何读点——声明即死是静默说谎。"+
					"修复二选一：删掉声明；或真加 boolFlag(\"json\") 分支（须以 return 收尾，"+
					"并登记进 jsonCheckpoints 表）。flag(\"json\") 只在读字符串参数时合法，"+
					"bool 选项用 boolFlag。flags 原样下传的路由器进 "+
					"jsonPassThroughDeclarations 豁免名单。",
					pos.Filename, pos.Line, fn.Name.Name)
			}
		}
	}
}

// parseArgsJSONDeclaration 判定一次调用是不是 `parseArgs(..., "json", ...)`，
// 命中时返回调用位置。字面量经 strconv.Unquote 折叠（与 isRawJSONBoolRead
// 同法）：反引号与转义写法的 json 一样算声明，裸比对 `lit.Value == "\"json\""`
// 会漏掉它们——读点侧折叠而声明侧裸比对，等于给换写法的死声明留口子。
func parseArgsJSONDeclaration(call *ast.CallExpr) (token.Pos, bool) {
	id, ok := call.Fun.(*ast.Ident)
	if !ok || id.Name != "parseArgs" {
		return token.NoPos, false
	}
	for _, arg := range call.Args {
		lit, ok := arg.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		if v, err := strconv.Unquote(lit.Value); err == nil && v == "json" {
			return call.Pos(), true
		}
	}
	return token.NoPos, false
}

// jsonPassThroughDeclarations 豁免名单：flags 原样下传的路由器函数。
// 声明发生在路由器的 parseArgs，读点在接收同一 argSet 的子命令 handler 里
// （那些读点本身仍受 jsonCheckpoints 表逐条覆盖，handler 删读点会让表测试
// 先红）。豁免必须具名 + 写理由，不做「同文件即可」式的模糊放宽——那会让
// A 命令的读点给 B 命令的声明作证。
var jsonPassThroughDeclarations = map[string]string{
	"mem.go:cmdMem": "路由器：flags 解析一次后原样传给 memList/memSearch/memContext/" +
		"memExtract/memProjects，--json 的读点在各 handler（已进 jsonCheckpoints 表）",
	"tracker.go:cmdTracker": "路由器：flags 解析一次后原样传给 trackerInit/trackerLink/trackerPush/" +
		"trackerPull，--json 的读点在各 handler（已进 jsonCheckpoints 表）",
}
