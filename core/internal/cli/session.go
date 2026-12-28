package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

// `session` 是「会话收尾」这一族命令的入口。
//
// 目前只有 `record` 一个子命令，但独立成族是有意的：上游把「记一笔会话」
// 与「开启一次会话」分在两个脚本里，而后者（上下文注入）已经由 `context`
// 承担。把它挂到 `context` 下面会让「读」和「写」挤进同一条命令，
// 而这两件事的失败后果完全不同——读失败只是没显示，写失败会留下半条记录。
type sessionSubcommand struct {
	name string
	run  func(*App, []string) error
}

// sessionSubcommands 是 session 子命令的**唯一来源**：分发与用法错清单读同一份
// 定义（照 taskSubcommands / snapshotSubcommands 的做法）。
//
// 裁决：**别名 `add` 不进清单**。它是 `record` 的历史别名，只作为可输入的
// 兼容形态保留；列进清单等于把「两种拼法都是一等公民」教给 agent，而 `add`
// 在 sessionHelp 里从未被文档化、也不在根帮助里——清单与帮助不一致时，agent
// 照清单敲 `add` 能跑通，却学不到帮助里那份措辞。task 族对 `ls`/`get` 别名的
// 处理是同一条纪律（`task.go:54,58` 收别名，`task.go:19-24` 的清单不收）。
var sessionSubcommands = []sessionSubcommand{
	{"record", (*App).cmdSessionRecord},
	{"log", (*App).cmdSessionLog},
}

func sessionSubcommandNames() []string {
	names := make([]string, 0, len(sessionSubcommands))
	for _, c := range sessionSubcommands {
		names = append(names, c.name)
	}
	return names
}

// sessionAliasSubcommands 是**只可输入、不进清单**的兼容别名。
//
// 单列而不是塞进上表的 aliases 字段：别名不进错误清单是这个族的既定取舍
// （见 sessionSubcommands 注释），而表里若有 aliases 字段，迟早有人把某个别名
// 顺手写进去——清单的纪律要靠「结构上只有一个入口」才守得住。
var sessionAliasSubcommands = map[string]string{
	"add": "record",
}

func (a *App) cmdSession(args []string) error {
	sub := ""
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "", "help", "-h", "--help":
		a.sessionHelp()
		return nil
	}
	for _, c := range sessionSubcommands {
		if sub == c.name {
			return c.run(a, args)
		}
	}
	if target, ok := sessionAliasSubcommands[sub]; ok {
		for _, c := range sessionSubcommands {
			if c.name == target {
				return c.run(a, args)
			}
		}
	}
	// req:cli-contract#cli-discovery-contract「一次报错完成自我纠正」：附完整清单，agent 不必再敲一次裸命令。
	return usagef("未知的 session 子命令: %s（可用：%s）", sub, strings.Join(sessionSubcommandNames(), " / "))
}

// sessionHelp 打印 session 族的用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
//
// 子命令级的帮助令牌也走这里（`session record --help`）：组帮助的 record 与
// log 两段本来就分开写，把 record 那一段再抄成一份独立文本只会让帮助与实现
// 分叉——而帮助文本一旦与实现对不上号就没人再核。task 族用 taskHelp() 同理。
func (a *App) sessionHelp() {
	fmt.Fprint(a.Stdout, `用法: specrune session <子命令> [选项]

子命令:
  record   把一次会话写成独立的逐会话记录文件（写）
  log      读回会话时间线：最近会话摘要 / 关键词检索 / 单条正文（读）

读与写分立是有意的：读失败只是没显示，写失败会留下半条记录。

── record ────────────────────────────────────────────────────────────
用法: specrune session record --title <标题> [选项]

每次收尾写一条独立记录 .specrune/sessions/<id>.md（权威记忆），不再追加
共享 journal、不再生成 index。重试收敛：同 session 已有 Pending 记录（已落盘但
提交未完成，多条取最新）时覆盖那一条并重试提交；已 Completed 的记录不动，另写一条。

选项:
  --title <标题>              会话标题（必填）
  --repo <路径>               项目根目录（受控 Goal 记录需显式指定）
  --context-key <键>          指定会话身份（受控 Goal 记录需使用原绑定）
  --summary <摘要>            摘要段落正文
  --commit <oid[,oid...]>     提交 OID（7-40 位十六进制，逗号分隔）；用 - 表示无提交
  --commit-subject <oid=主题> 本地解析不了的提交要显式给出主题（可重复，
                              必须与 --commit 一对一）
  --change <条目>             Main Changes 的一条（可重复）
  --test <条目>               Testing 的一条（可重复）
  --next-step <条目>          Next Steps 的一条（可重复）——给**下次**会话接续用
  --content-file <路径>       用文件内容作为 Main Changes 正文
  --stdin                     从标准输入读 Main Changes 正文
  --package <包名>            monorepo 里标注归属包
  --branch <分支名>           显式指定分支（默认从任务/当前分支推断）
  --idempotency-key <键>      幂等键：随记录持久化，不参与收敛（收敛只按 session，
                              且仅覆盖 Pending 记录）
  --no-commit                 不自动提交（记录文件仍会写盘）

── log ───────────────────────────────────────────────────────────────
用法: specrune session log [选项]

按投影序号倒序列出最近的会话（只读 .specrune/sessions/<id>.md 逐会话记录，按时间排序）。

选项:
  -n <条数>                   列出的条数（默认 3；--timeline 下默认全部）
  --grep <关键词>             跨全部会话检索，输出命中条目与上下文；与 --timeline 同用
                              则只保留命中条目
  --timeline                  按时间正序输出紧凑单行 <日期> <#编号> <状态> <标题>，
                              便于与 grep/tail 组合（--json 下输出升序结构化条目）
  --session <编号>            输出该条会话的完整正文
  --json                      结构化输出

本命令给的是「做过什么、属于哪个任务、结果如何、接到哪」；问「当初为什么
那么定」用 specrune mem（宿主原始对话记录，本机私有）。
`)
}

// cmdSessionLog 读回会话时间线（只读逐会话记录，残留 journal 已由 import 迁移；写侧是
// cmdSessionRecord）。
//
// 摘要行与注入 volatile 段走 specrune.RenderTimelineLines 同一份实现——两处各写一套
// 是同规则的两份副本，必然分叉成同一个仓库里两种「最近会话」长相。
//
// `--timeline` 是同一批条目的另一种视图：升序（旧→新）、一记录一行的紧凑形态，供
// grep/tail 消费（契约见 req:sessions-memory#timeline-view-contract）。它只换「选定条目 +
// 渲染」两件事，与默认列表**共用**同一个 --json 出口与「无记录」提示；既有三条路径
// （--grep / --session / 默认列表）的输出因此逐字节不变。
func (a *App) cmdSessionLog(args []string) error {
	flags := parseArgs(args, "json", "timeline", "help", "h")
	if flags.boolFlag("help", "h") || (len(args) > 0 && args[0] == "help") {
		a.sessionHelp()
		return nil
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	// 用法校验先于取数：两条互斥关系各自在取数前收口，避免「走完一半才发现用法错」。
	if flags.flag("grep") != "" && flags.flag("session") != "" {
		return usagef("--grep 与 --session 不能同时用")
	}
	compact := flags.boolFlag("timeline")
	if compact && flags.flag("session") != "" {
		return usagef("--timeline 与 --session 不能同时用")
	}

	// 非时间线的 --grep 走既有检索路径（富摘要行 + 上下文行）。
	if kw := flags.flag("grep"); kw != "" && !compact {
		hits := specrune.RenderTimelineSearch(specrune.AllTimelineEntries(root), kw)
		if flags.boolFlag("json") {
			if hits == nil {
				hits = []string{} // 空数组而非 null，与下面列表分支同一口径
			}
			return a.printJSON(map[string]any{"matches": hits})
		}
		if len(hits) == 0 {
			fmt.Fprintf(a.Stdout, "没有会话命中 %q\n", kw)
			return nil
		}
		for _, l := range hits {
			fmt.Fprintln(a.Stdout, l)
		}
		return nil
	}

	if raw := flags.flag("session"); raw != "" {
		num, cerr := strconv.Atoi(raw)
		if cerr != nil || num <= 0 {
			return usagef("--session 需要一个正整数编号，收到 %q", raw)
		}
		body, ok := specrune.TimelineEntryBody(root, num)
		if !ok {
			// 退出码 1（执行失败）而非 2（用法错误）：调用方式没错，是这条不存在。
			return fmt.Errorf("没有编号为 %d 的会话记录；先跑 specrune session log 看现有编号", num)
		}
		if flags.boolFlag("json") {
			return a.printJSON(map[string]any{"num": num, "body": body})
		}
		fmt.Fprintln(a.Stdout, body)
		return nil
	}

	limit, limitSet := specrune.TimelineDefaultLimit, false
	if raw := flags.flag("n"); raw != "" {
		n, cerr := strconv.Atoi(raw)
		if cerr != nil || n <= 0 {
			return usagef("-n 需要一个正整数，收到 %q", raw)
		}
		limit, limitSet = n, true
	}

	// 选定要显示的条目。时间线与默认列表是同一批条目的两种排布，共用一个 --json
	// 出口与「无记录」提示——分成两套出口会让空值形状与退出码各走各的。
	var entries []specrune.TimelineEntry
	if compact {
		// 默认全部：时间线的用途是被管道消费（grep/tail），默认 3 条会让 `| tail -5`
		// 至多拿到 3 行。显式 -n 时取**最近 N 条**（与默认列表 -n 同义，只是正序显示）。
		entries = specrune.FilterTimeline(specrune.AllTimelineEntries(root), flags.flag("grep"))
		if limitSet && limit < len(entries) {
			entries = entries[len(entries)-limit:]
		}
	} else {
		entries = specrune.RecentTimeline(root, limit)
	}

	if flags.boolFlag("json") {
		if entries == nil {
			entries = []specrune.TimelineEntry{} // 空数组而非 null，脚本少一个分支
		}
		return a.printJSON(entries)
	}
	if len(entries) == 0 {
		// 查询无结果是查询结果，不是失败：退出码 0。
		if kw := flags.flag("grep"); kw != "" {
			fmt.Fprintf(a.Stdout, "没有会话命中 %q\n", kw)
			return nil
		}
		fmt.Fprintf(a.Stdout, "还没有会话记录（记录目录：%s）\n",
			filepath.ToSlash(specrune.SessionRecordsDir(root)))
		return nil
	}
	lines := specrune.RenderTimelineLines(entries)
	if compact {
		lines = specrune.RenderTimelineCompactLines(entries)
	}
	for _, l := range lines {
		fmt.Fprintln(a.Stdout, l)
	}
	return nil
}

func (a *App) cmdSessionRecord(args []string) error {
	flags := parseArgs(args, "no-commit", "stdin", "json", "help", "h")

	// req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」，这里是全仓最危险的一处：record 会写
	// 逐会话记录 **并 git commit**，而写进去的东西不可撤销。
	//
	// 短路必须早于下面两行——既早于 --title 校验，也早于 requireRepo。理由
	// 不是顺序上的洁癖：parseArgs 的兜底分支把位置之后遇到的未知 flag 记成
	// bools[name]=true（req:core/cli-command-surface#parse-args），于是 `session record --title X --help`
	// 解析出 title="X" + help=true。短路若落在 title 校验**之后**，
	// `--help` 的用户会拿到一条真记录加一次真提交——与 `update --help` 同类的
	// 失控，且这里丢的是不可撤销的历史。
	if flags.boolFlag("help", "h") || (len(args) > 0 && args[0] == "help") {
		a.sessionHelp()
		return nil
	}

	title := strings.TrimSpace(flags.flag("title"))
	if title == "" {
		return usagef("session record 需要 --title")
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	// 走票据通道而不是 a.session(flags)：记录头的 session / platform / task 三项
	// 全靠会话身份，而 OpenCode 不注入 SPECRUNE_CONTEXT_ID、不把会话 id 交给
	// shell 子进程——它唯一的通道就是钩子写下的 30 秒票据。传 "record" 是让
	// 票据查找认得这条命令。
	platform, contextKey, err := a.sessionWithTicket("record", "", flags)
	if err != nil {
		return err
	}

	var content string
	if path := flags.flag("content-file"); path != "" {
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return fmt.Errorf("读取 --content-file 失败: %w", rerr)
		}
		content = string(raw)
	} else if flags.boolFlag("stdin") {
		raw, rerr := io.ReadAll(a.Stdin)
		if rerr != nil {
			return fmt.Errorf("读取标准输入失败: %w", rerr)
		}
		content = string(raw)
	}

	params := ipc.SessionRecordParams{
		RepoRoot:       root,
		Title:          title,
		Commit:         flags.flag("commit"),
		Summary:        flags.flag("summary"),
		Changes:        flags.multi("change"),
		Content:        content,
		Tests:          flags.multi("test"),
		NextSteps:      flags.multi("next-step"),
		NoCommit:       flags.boolFlag("no-commit"),
		Package:        flags.flag("package"),
		Branch:         flags.flag("branch"),
		CommitSubjects: flags.multi("commit-subject"),
		IdempotencyKey: flags.flag("idempotency-key"),
		ContextKey:     contextKey,
		// 传已解析的平台，不让数据层重算：这里算出来的值（contextKey 前缀
		// 兜底）在 OpenCode 的 bash 里是重算不出来的。
		Platform: platform,
	}

	var res ipc.SessionRecordResult
	opts := params.Options()
	opts.Goal = boundGoalWrite(flags)
	if opts.Goal != nil && flags.flag("repo") == "" {
		return usagef("Goal 会话记录需要显式 --repo")
	}
	res, err = specrune.AddSession(root, opts)
	if err != nil {
		return err
	}

	if flags.boolFlag("json") {
		return a.printJSON(res)
	}

	// 进度文本是上游打印到 stderr 的那一份，保持同样的去向：它是诊断信息，
	// 不是命令的产物。把它放到 stdout 会让 `session record > log` 之类的
	// 用法收到一堆人读的句子。
	if res.Log != "" {
		fmt.Fprint(a.Stderr, res.Log)
	}
	fmt.Fprintf(a.Stdout, "会话 #%d 已记录到 %s（提交: %s）\n",
		res.Session, res.Record, commitOutcomeLabel(res.Commit))
	return nil
}

func commitOutcomeLabel(outcome string) string {
	switch outcome {
	case specrune.CommitOutcomeDone:
		return "已提交"
	case specrune.CommitOutcomeSkipped:
		return "跳过"
	case specrune.CommitOutcomeBlocked:
		return "被 gitignore 挡住"
	case specrune.CommitOutcomeFailed:
		return "失败"
	case "":
		return "未尝试"
	}
	return outcome
}
