package specrune

import (
	"strings"

	"specrune/internal/disk"
)

// markdown 代码围栏与行内代码反引号：Go 原始字符串字面量用反引号定界，模板里
// 要输出它们只能拼。与 internal/spec 的模板常量同值——那边归规范模板，这边归
// 加入任务文案，包边界已不允许共享一个未导出常量。
const (
	fence = "```"
	tick  = "`"
)

// bq 给一段文本套上 markdown 行内代码的反引号。
//
// Go 的原始字符串字面量用反引号定界，两者无法共存，所以模板里凡是要输出
// “ `path` “ 的地方都走这个函数，而不是在字符串里拼反引号——后者会让整段
// 模板变得难以阅读，也就难以与上游逐节对照。
func bq(s string) string { return tick + s + tick }

// joinerPRDContent 生成「加入已有项目」任务的 prd.md。
//
// 加入任务面向「人还是新的」，讲的是工作流机制与这个项目已有的约定，不讲怎么填规范。
func joinerPRDContent(developer string) string {
	slug := SlugifyDeveloperName(developer)
	var b strings.Builder

	b.WriteString("# Joiner Onboarding Task\n\n")
	b.WriteString("**You (the AI) are running this task. The developer does not read this file.**\n\n")
	b.WriteString(bq(developer) + " just ran " + bq("specrune init") + " on a fresh clone and will now start ")
	b.WriteString("asking you questions in chat. Your job is to orient them to this project's workflow. Don't ")
	b.WriteString("dump all of it at them — open with a short greeting, ask where they want to start, and fill ")
	b.WriteString("in the rest as they engage.\n\n")
	b.WriteString("---\n\n")
	b.WriteString("## Topics to cover (adapt order to their questions)\n\n")
	b.WriteString("### 1. The workflow\n\n")
	b.WriteString("- **Three phases**: Plan (brainstorm → " + bq(disk.FilePRD) + ") → Execute (code + check) → ")
	b.WriteString("Finish (capture + wrap). Full reference: " + bq(disk.DirWorkflow+"/"+disk.FileWorkflowMD) + ".\n")
	b.WriteString("- **Task lifecycle**: planning → in_progress → done → archive, under ")
	b.WriteString(bq(disk.DirWorkflow+"/"+disk.DirTasks+"/") + ".\n")
	b.WriteString("- **Session identity**: a session binds to a task; " + bq("specrune task current") + " shows ")
	b.WriteString("the binding, " + bq("specrune session record") + " writes the session record at the end.\n\n")
	b.WriteString("### 2. Runtime mechanics (explain when they ask \"how does it know what to do\")\n\n")
	b.WriteString("- **Session start** injects identity, git status, the session's active task, other active ")
	b.WriteString("tasks, and the current workflow phase into the conversation.\n")
	b.WriteString("- **The workflow-state tag** is attached to every user message, carrying the current task ")
	b.WriteString("and a phase hint.\n")
	b.WriteString("- **Task context manifests** (" + bq(disk.FileImplementJL) + " / " + bq(disk.FileCheckJL) + ") list the ")
	b.WriteString("spec files a sub-agent should load; the platform hook injects them automatically.\n\n")
	b.WriteString("File layout (mention when they ask \"where does what live\"):\n\n")
	for _, row := range [][2]string{
		{disk.DirWorkflow + "/.runtime/sessions/<session>.json", "session active-task state (gitignored)"},
		{disk.DirWorkflow + "/" + disk.DirTasks + "/<task>/{implement,check}.jsonl", "per-task context manifests"},
		{disk.DirWorkflow + "/" + disk.DirSpec + "/", "project-wide conventions (source of truth)"},
		{disk.DirWorkflow + "/" + disk.DirSessions + "/<id>.md", "session records, one authoritative file per session"},
	} {
		b.WriteString("- " + bq(row[0]) + " — " + row[1] + "\n")
	}
	b.WriteString("\n### 3. This project's actual conventions\n\n")
	b.WriteString("- Summarize " + bq(disk.DirWorkflow+"/"+disk.DirSpec+"/") + " for them: what coding conventions this ")
	b.WriteString("team actually enforces.\n")
	b.WriteString("- Point at the last few entries in " + bq(disk.DirWorkflow+"/"+disk.DirTasks+"/"+disk.DirArchive+"/") + " as a ")
	b.WriteString("rhythm example of how people work here. **If archive is empty** (the project is new), skip ")
	b.WriteString("this — don't invent examples.\n")
	b.WriteString("- Teaching them the business code is not your job in this onboarding; the README and their ")
	b.WriteString("teammates handle that.\n\n")
	b.WriteString("### 4. Their assigned work\n\n")
	b.WriteString("- Check whether " + bq(disk.DirWorkflow+"/"+disk.DirSessions+"/") + " already exists — if it ")
	b.WriteString("does, that's their session history from another machine, which is worth mentioning.\n")
	b.WriteString("- Run " + bq("specrune task list --assignee "+developer) + " to show tasks assigned to them.\n")
	b.WriteString("- Remind them that the \"My Tasks\" section appears in the session-start context on every ")
	b.WriteString("new session.\n\n")
	b.WriteString("---\n\n")
	b.WriteString("## Optional: walk through a small task end-to-end\n\n")
	b.WriteString("If they want to practice before touching real work, offer to pick a tiny task or a typo fix ")
	b.WriteString("and run the full cycle together: brainstorm → implement → check → record.\n\n")
	b.WriteString("---\n\n")
	b.WriteString("## Completion\n\n")
	b.WriteString("When they feel oriented, guide them to run:\n\n")
	b.WriteString(fence + "bash\n")
	b.WriteString("specrune task finish\n")
	b.WriteString("specrune session record --title \"...\" --summary \"...\"\n")
	b.WriteString("specrune task archive " + JoinerTaskPrefix + slug + "\n")
	b.WriteString(fence + "\n\n")
	b.WriteString("---\n\n")
	b.WriteString("## Suggested opening line\n\n")
	b.WriteString("\"Welcome! Your " + bq("specrune init") + " set me up to onboard you to this project. I can ")
	b.WriteString("walk you through the workflow, show you the runtime mechanics under the hood, summarize the ")
	b.WriteString("team's spec, or jump straight to what you're already curious about — which would you ")
	b.WriteString("prefer?\"\n")

	return b.String()
}
