package specrune

import "strings"

// bq 给一段文本套上 markdown 行内代码的反引号。
//
// Go 的原始字符串字面量用反引号定界，两者无法共存，所以模板里凡是要输出
// “ `path` “ 的地方都走这个函数，而不是在字符串里拼反引号——后者会让整段
// 模板变得难以阅读，也就难以与上游逐节对照。
func bq(s string) string { return tick + s + tick }

// bootstrapPRDContent 生成引导任务的 prd.md。
//
// 结构（标题层级、表格列、清单项、命令）与上游对齐；说明性文字按本工具的
// 语境重写。这份文件是写给 AI 读的指令，不是给机器解析的数据，所以逐字复刻
// 没有收益，而把「上游脚本名」原样抄进来则是有害的——照着它执行的 AI 会在
// 一个没有 Python 运行时的项目里去找 `task.py`。
func bootstrapPRDContent(t SpecProjectType, packages []InitPackage) string {
	var b strings.Builder

	b.WriteString("# Bootstrap Task: Fill Project Development Guidelines\n\n")
	b.WriteString("**You (the AI) are running this task. The developer does not read this file.**\n\n")
	b.WriteString("The developer just ran " + bq("specrune init") + " on this project for the first time. ")
	b.WriteString(bq(DirWorkflow+"/") + " now exists with empty spec scaffolding, and this task sits under ")
	b.WriteString(bq(DirWorkflow+"/"+DirTasks+"/") + ".\n\n")
	b.WriteString("**Your job**: help them populate " + bq(DirWorkflow+"/"+DirSpec+"/") + " with the team's real ")
	b.WriteString("coding conventions. Every future AI session — this project's ")
	b.WriteString(bq("implement") + " and " + bq("check") + " sub-agents — auto-loads spec files listed in ")
	b.WriteString("per-task jsonl manifests. Empty spec = sub-agents write generic code. Real spec = ")
	b.WriteString("sub-agents match the team's actual patterns.\n\n")
	b.WriteString("Don't dump instructions. Open with a short greeting, figure out whether the repo already ")
	b.WriteString("has convention docs (CLAUDE.md, .cursorrules, CONTRIBUTING.md, …), and drive the rest ")
	b.WriteString("conversationally.\n\n")
	b.WriteString("---\n\n")
	b.WriteString("## Status (update the checkboxes as you complete each item)\n\n")

	for _, item := range bootstrapChecklistItems(t, packages) {
		b.WriteString("- [ ] " + item + "\n")
	}

	b.WriteString("\n---\n\n")
	b.WriteString("## Templates are a starting point, not a contract\n\n")
	b.WriteString("The scaffolded files listed below are a candidate set for a typical project of this type ")
	b.WriteString("— not a checklist. Delete every template that has no counterpart in this repository: a ")
	b.WriteString("backend with no database should not ship ")
	b.WriteString(bq(DirWorkflow+"/"+DirSpec+"/backend/database-guidelines.md") + ", a frontend with no ")
	b.WriteString("client state library should not ship ")
	b.WriteString(bq(DirWorkflow+"/"+DirSpec+"/frontend/state-management.md") + ". A spec file describing ")
	b.WriteString("something the project doesn't do is worse than a missing one — sub-agents read specs as ")
	b.WriteString("ground truth and will invent architecture to match.\n\n")
	b.WriteString("When you delete or rename a file, update that layer's ")
	b.WriteString(bq("index.md") + " (the Guidelines Index table) so it lists only files that actually exist.\n\n")
	b.WriteString("Exception: ")
	b.WriteString(bq(DirWorkflow+"/"+DirSpec+"/"+DirGuides+"/") + " ships pre-filled with general thinking ")
	b.WriteString("guides. Keep it unless a guide clearly doesn't fit this project — that one is ")
	b.WriteString("customize-or-remove, not fill.\n\n")
	b.WriteString("---\n\n")
	b.WriteString("## Spec files to populate (survivors of the step above)\n")

	if len(packages) > 0 {
		// monorepo：逐包列出，包的类型决定列哪几层。
		//
		// 用包自己的类型而不是仓库根的类型：一个仓库里前端包与后端包并存是常态，
		// 用根类型给所有包列同一套，会有一半的包被指向不存在的目录。
		for _, pkg := range packages {
			specName := SanitizePkgName(pkg.Name)
			pkgType := NormalizedSpecType(pkg.Type)
			b.WriteString("\n### Package: " + pkg.Name + " (" + bq(DirSpec+"/"+specName+"/") + ")\n")
			if pkgType != SpecTypeFrontend {
				b.WriteString("\n- Backend guidelines: " + bq(DirWorkflow+"/"+DirSpec+"/"+specName+"/backend/") + "\n")
			}
			if pkgType != SpecTypeBackend {
				b.WriteString("\n- Frontend guidelines: " + bq(DirWorkflow+"/"+DirSpec+"/"+specName+"/frontend/") + "\n")
			}
		}
	} else {
		switch NormalizedSpecType(t) {
		case SpecTypeFrontend:
			b.WriteString(frontendSpecSection())
		case SpecTypeBackend:
			b.WriteString(backendSpecSection())
		default:
			b.WriteString(backendSpecSection())
			b.WriteString(frontendSpecSection())
		}
	}

	b.WriteString("\n### Thinking guides (already populated)\n\n")
	b.WriteString(bq(DirWorkflow+"/"+DirSpec+"/"+DirGuides+"/") + " contains general thinking guides ")
	b.WriteString("pre-filled with best practices. Customize them to this project, or remove a guide that ")
	b.WriteString("clearly doesn't fit — then update ")
	b.WriteString(bq(DirWorkflow+"/"+DirSpec+"/"+DirGuides+"/index.md") + ".\n\n")
	b.WriteString("---\n\n")
	b.WriteString(bootstrapHowToSection())
	b.WriteString(bootstrapRuntimeSection())
	b.WriteString(bootstrapCompletionSection())

	return b.String()
}

func backendSpecSection() string {
	return "\n### Backend guidelines\n\n" +
		"| File | What to document |\n" +
		"|------|------------------|\n" +
		"| " + bq(".specrune/spec/backend/directory-structure.md") + " | Where different file types go (routes, services, utils) |\n" +
		"| " + bq(".specrune/spec/backend/database-guidelines.md") + " | ORM, migrations, query patterns, naming conventions |\n" +
		"| " + bq(".specrune/spec/backend/error-handling.md") + " | How errors are caught, logged, and returned |\n" +
		"| " + bq(".specrune/spec/backend/logging-guidelines.md") + " | Log levels, format, what to log |\n" +
		"| " + bq(".specrune/spec/backend/quality-guidelines.md") + " | Code review standards, testing requirements |\n"
}

func frontendSpecSection() string {
	return "\n### Frontend guidelines\n\n" +
		"| File | What to document |\n" +
		"|------|------------------|\n" +
		"| " + bq(".specrune/spec/frontend/directory-structure.md") + " | Component / page / hook organization |\n" +
		"| " + bq(".specrune/spec/frontend/component-guidelines.md") + " | Component patterns, props conventions |\n" +
		"| " + bq(".specrune/spec/frontend/hook-guidelines.md") + " | Custom hook naming and patterns |\n" +
		"| " + bq(".specrune/spec/frontend/state-management.md") + " | State library, patterns, what goes where |\n" +
		"| " + bq(".specrune/spec/frontend/type-safety.md") + " | Type conventions, type organization |\n" +
		"| " + bq(".specrune/spec/frontend/quality-guidelines.md") + " | Linting, testing, accessibility |\n"
}

func bootstrapHowToSection() string {
	var b strings.Builder
	b.WriteString("## How to fill the spec\n\n")
	// Step 0 是程序化入口：装了技能的平台由用户显式启动它端到端驱动，比
	// 对话式逐文件问答快且稳定。没装就落到 Step 1-3 的手工路径——两条路的
	// 交付物相同：被真实代码佐证撑起来的规范文件。不写死「运行某条命令」：
	// setup 是 explicit-only 技能，执行本任务的 AI 不能自动调用它，只能请
	// 开发者自己运行。
	b.WriteString("### Step 0: Ask the developer to run the setup skill (fastest path)\n\n")
	b.WriteString("If a skill named " + bq("specrune-setup") + " is installed in this ")
	b.WriteString("environment, ask the developer to run it explicitly and let it drive the whole population flow end to end — ")
	b.WriteString("it owns repository analysis, spec boundary choices, doc writing, and ")
	b.WriteString("verification against the real codebase. The steps below remain useful as the ")
	b.WriteString("manual fallback and explain the principles either way.\n\n")
	b.WriteString("### Step 1: Import from existing convention files first (preferred)\n\n")
	b.WriteString("Search the repo for convention docs that already exist. If any do, read them and extract ")
	b.WriteString("the relevant rules into the matching spec files — this is almost always faster, and more ")
	b.WriteString("accurate, than documenting from scratch.\n\n")
	b.WriteString("| File / Directory | Tool |\n")
	b.WriteString("|------|------|\n")
	for _, row := range [][2]string{
		{"CLAUDE.md / CLAUDE.local.md", "Claude Code"},
		{"AGENTS.md", "Codex / Claude Code / agent-compatible tools"},
		{".cursorrules", "Cursor"},
		{".cursor/rules/*.mdc", "Cursor (rules directory)"},
		{".windsurfrules", "Windsurf"},
		{".clinerules", "Cline"},
		{".github/copilot-instructions.md", "GitHub Copilot"},
		{".vscode/settings.json → github.copilot.chat.codeGeneration.instructions", "VS Code Copilot"},
		{"CONVENTIONS.md / .aider.conf.yml", "aider"},
		{"CONTRIBUTING.md", "General project conventions"},
		{".editorconfig", "Editor formatting rules"},
	} {
		b.WriteString("| " + bq(row[0]) + " | " + row[1] + " |\n")
	}
	b.WriteString("\n### Step 2: Analyze the codebase for anything not covered by existing docs\n\n")
	b.WriteString("Scan real code to discover patterns. Before writing each spec file:\n\n")
	b.WriteString("- Find 2-3 real examples of each pattern in the codebase.\n")
	b.WriteString("- Reference real file paths, not hypothetical ones.\n")
	b.WriteString("- Document the anti-patterns the team clearly avoids.\n")
	b.WriteString("\n### Step 3: Document reality, not ideals\n\n")
	b.WriteString("**Critical**: write what the code *actually does*, not what it should do. Sub-agents match ")
	b.WriteString("the spec, so aspirational patterns that don't exist in the codebase will cause sub-agents ")
	b.WriteString("to write code that looks out of place.\n\n")
	b.WriteString("If the team has known tech debt, document the current state. Improvement is a separate ")
	b.WriteString("conversation, not a bootstrap concern.\n\n")
	b.WriteString("---\n\n")
	return b.String()
}

func bootstrapRuntimeSection() string {
	var b strings.Builder
	b.WriteString("## Quick explainer of the runtime (share when they ask \"why do we need spec at all\")\n\n")
	b.WriteString("- Every AI coding task spawns two sub-agents: one that writes code and one that ")
	b.WriteString("verifies quality against the spec.\n")
	b.WriteString("- Each task carries " + bq(FileImplementJL) + " / " + bq(FileCheckJL) + " manifests listing ")
	b.WriteString("which spec files to load.\n")
	b.WriteString("- The platform hook auto-injects those spec files plus the task's " + bq(FilePRD) + " into ")
	b.WriteString("every sub-agent prompt, so the sub-agent codes and reviews per team conventions without ")
	b.WriteString("anyone pasting them manually.\n")
	b.WriteString("- Source of truth: " + bq(DirWorkflow+"/"+DirSpec+"/") + ". That's why filling it well now ")
	b.WriteString("pays off forever.\n\n")
	b.WriteString("---\n\n")
	return b.String()
}

func bootstrapCompletionSection() string {
	var b strings.Builder
	b.WriteString("## Completion\n\n")
	b.WriteString("When the developer confirms the checklist items above are done with real examples (not ")
	b.WriteString("placeholders), guide them to run:\n\n")
	b.WriteString(fence + "bash\n")
	b.WriteString("specrune task finish\n")
	b.WriteString("specrune task archive " + BootstrapTaskName + "\n")
	b.WriteString(fence + "\n\n")
	b.WriteString("After archive, every new developer who joins this project gets a ")
	b.WriteString(bq(JoinerTaskPrefix+"<slug>") + " onboarding task instead of this one.\n\n")
	b.WriteString("---\n\n")
	b.WriteString("## Suggested opening line\n\n")
	b.WriteString("\"Welcome! Your " + bq("specrune init") + " set me up to help you fill the project spec — a ")
	b.WriteString("one-time setup so every future AI session follows the team's conventions instead of writing ")
	b.WriteString("generic code. Before we start, do you have any existing convention docs (CLAUDE.md, ")
	b.WriteString(".cursorrules, CONTRIBUTING.md, …) I can pull from, or should I scan the codebase from ")
	b.WriteString("scratch?\"\n")
	return b.String()
}

// joinerPRDContent 生成「加入已有项目」任务的 prd.md。
//
// 与引导任务的区别是目标：引导任务面向「规范还是空的」，加入任务面向「人还是新的」。
// 所以这里讲的是工作流机制与这个项目已有的约定，不讲怎么填规范。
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
	b.WriteString("- **Three phases**: Plan (brainstorm → " + bq(FilePRD) + ") → Execute (code + check) → ")
	b.WriteString("Finish (capture + wrap). Full reference: " + bq(DirWorkflow+"/"+FileWorkflowMD) + ".\n")
	b.WriteString("- **Task lifecycle**: planning → in_progress → done → archive, under ")
	b.WriteString(bq(DirWorkflow+"/"+DirTasks+"/") + ".\n")
	b.WriteString("- **Session identity**: a session binds to a task; " + bq("specrune task current") + " shows ")
	b.WriteString("the binding, " + bq("specrune session record") + " writes the session record at the end.\n\n")
	b.WriteString("### 2. Runtime mechanics (explain when they ask \"how does it know what to do\")\n\n")
	b.WriteString("- **Session start** injects identity, git status, the session's active task, other active ")
	b.WriteString("tasks, and the current workflow phase into the conversation.\n")
	b.WriteString("- **The workflow-state tag** is attached to every user message, carrying the current task ")
	b.WriteString("and a phase hint.\n")
	b.WriteString("- **Task context manifests** (" + bq(FileImplementJL) + " / " + bq(FileCheckJL) + ") list the ")
	b.WriteString("spec files a sub-agent should load; the platform hook injects them automatically.\n\n")
	b.WriteString("File layout (mention when they ask \"where does what live\"):\n\n")
	for _, row := range [][2]string{
		{DirWorkflow + "/.runtime/sessions/<session>.json", "session active-task state (gitignored)"},
		{DirWorkflow + "/" + DirTasks + "/<task>/{implement,check}.jsonl", "per-task context manifests"},
		{DirWorkflow + "/" + DirSpec + "/", "project-wide conventions (source of truth)"},
		{DirWorkflow + "/" + DirSessions + "/<id>.md", "session records, one authoritative file per session"},
	} {
		b.WriteString("- " + bq(row[0]) + " — " + row[1] + "\n")
	}
	b.WriteString("\n### 3. This project's actual conventions\n\n")
	b.WriteString("- Summarize " + bq(DirWorkflow+"/"+DirSpec+"/") + " for them: what coding conventions this ")
	b.WriteString("team actually enforces.\n")
	b.WriteString("- Point at the last few entries in " + bq(DirWorkflow+"/"+DirTasks+"/"+DirArchive+"/") + " as a ")
	b.WriteString("rhythm example of how people work here. **If archive is empty** (the project is new), skip ")
	b.WriteString("this — don't invent examples.\n")
	b.WriteString("- Teaching them the business code is not your job in this onboarding; the README and their ")
	b.WriteString("teammates handle that.\n\n")
	b.WriteString("### 4. Their assigned work\n\n")
	b.WriteString("- Check whether " + bq(DirWorkflow+"/"+DirSessions+"/") + " already exists — if it ")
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
