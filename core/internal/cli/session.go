package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/ipc"
	"specrune/internal/trellis"
)

// `session` 是「会话收尾」这一族命令的入口。
//
// 目前只有 `record` 一个子命令，但独立成族是有意的：上游把「记一笔会话」
// 与「开启一次会话」分在两个脚本里，而后者（上下文注入）已经由 `context`
// 承担。把它挂到 `context` 下面会让「读」和「写」挤进同一条命令，
// 而这两件事的失败后果完全不同——读失败只是没显示，写失败会留下半条记录。
func (a *App) cmdSession(args []string) error {
	sub := ""
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "record", "add":
		return a.cmdSessionRecord(args)
	case "", "help", "-h", "--help":
		fmt.Fprint(a.Stdout, `用法: specrune session record --title <标题> [选项]

把一次会话追加到 workspace 的 journal 并更新 index.md。
重复执行同一条命令不会产生第二条记录：它会定位到自己上次写下的那条
（靠条目里的指纹标记），从被打断的那一步接着做。

选项:
  --title <标题>              会话标题（必填）
  --summary <摘要>            摘要段落正文
  --commit <oid[,oid...]>     提交 OID（7-40 位十六进制，逗号分隔）；用 - 表示无提交
  --commit-subject <oid=主题> 本地解析不了的提交要显式给出主题（可重复，
                              必须与 --commit 一对一）
  --change <条目>             Main Changes 的一条（可重复）
  --test <条目>               Testing 的一条（可重复）
  --next-step <条目>          Next Steps 的一条（可重复）
  --content-file <路径>       用文件内容作为 Main Changes 正文
  --stdin                     从标准输入读 Main Changes 正文
  --package <包名>            monorepo 里标注归属包
  --branch <分支名>           显式指定分支（默认从任务/当前分支推断）
  --idempotency-key <键>      幂等键：让一条已提交的相同记录变成空操作
  --no-commit                 不自动提交（journal/index 仍会写盘）
`)
		return nil
	}
	return usagef("未知的 session 子命令: %s", sub)
}

func (a *App) cmdSessionRecord(args []string) error {
	flags := parseArgs(args, "no-commit", "stdin", "json")

	title := strings.TrimSpace(flags.flag("title"))
	if title == "" {
		return usagef("session record 需要 --title")
	}

	root, err := a.requireRepo(flags)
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
		ContextKey:     flags.flag("context-key", "contextKey"),
	}

	var res ipc.SessionRecordResult
	var localRes trellis.SessionRecordResult
	err = a.call(ipc.MethodSessionRecord, params, &res, func() error {
		var lerr error
		localRes, lerr = trellis.AddSession(root, params.Options())
		return lerr
	})
	if err != nil {
		return err
	}
	// 降级到进程内直调时，返回结构不在 IPC 的 out 参数上，而在闭包手里。
	// 两条路径必须汇成一份结果再输出，否则「守护进程在跑」与「守护进程没跑」
	// 会打印出不同的东西。
	if res.Journal == "" && localRes.Journal != "" {
		res = localRes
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
	if res.Noop {
		return nil
	}
	fmt.Fprintf(a.Stdout, "会话 %d 已记录到 %s（index: %s，提交: %s）\n",
		res.Session, res.Journal, filepath.Base(res.IndexPath), commitOutcomeLabel(res.Commit))
	return nil
}

func commitOutcomeLabel(outcome string) string {
	switch outcome {
	case trellis.CommitOutcomeDone:
		return "已提交"
	case trellis.CommitOutcomeSkipped:
		return "跳过"
	case trellis.CommitOutcomeBlocked:
		return "被 gitignore 挡住"
	case trellis.CommitOutcomeFailed:
		return "失败"
	case "":
		return "未尝试"
	}
	return outcome
}
