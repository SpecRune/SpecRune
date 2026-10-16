package mem

// =============================================================================
// 平台适配器表
// =============================================================================
//
// 每个平台一个描述符。sessions.go 遍历这张表，而不是长出第七个 if 链、switch
// 或者到处塞 prepare/release 的特例分支。
//
// 表里的函数字段签名一律带 `*Warnings`，即使某些平台从不写警告。这不是为了
// 统一好看——而是让「给这个平台加一条警告」不需要改表、不需要改调用方，只
// 改适配器自己。签名不齐的话，每次新增一个来源侧问题都要在三个文件里同步
// 改动。

// TurnsAndEvents 是一次「取对话 + 取任务事件」的联合结果。
//
// 两样东西必须一起取：事件里的轮次下标是相对于**同一次提取**得到的对话数组
// 的。分两次取、再拼起来，中间任何一次提取结果的差异都会让下标指向错的轮次。
type TurnsAndEvents struct {
	Turns  []Turn
	Events []TaskEvent
}

// PlatformAdapter 描述一个会话来源平台。
type PlatformAdapter struct {
	List    func(f Filter, w *Warnings) []Session
	Extract func(s Session, w *Warnings) []Turn
	Search  func(s Session, kw string, w *Warnings) Hit
	Collect func(s Session, w *Warnings) TurnsAndEvents

	// PhaseSupported 为 false 表示该平台取不到 task.py 边界事件，
	// 按 brainstorm / implement 切片会退化成「返回全量对话 + 一条警告」。
	// 目前只有 OpenCode 是 false。
	PhaseSupported bool

	// Prepare / Release 只有 SQLite 平台有。它们的会话与消息分散在多张表里，
	// 逐会话开库会把整库重复解析几十遍；预热一次、用完释放。
	//
	// 两者必须同时存在或同时缺席：只有 Prepare 而没有 Release 会把这个进程
	// 生命周期内的缓存变成永不回收的泄漏。
	Prepare func(dbPath string, w *Warnings)
	Release func()
}

// collectAdapter 把「返回两个值」的适配器函数装成 TurnsAndEvents。
//
// 不去改各适配器的签名：`([]Turn, []TaskEvent)` 是它们在包内的自然形态
// （若干内部调用点只要其中一个），让七个适配器都去认识一个编排层才需要的
// 结构体，是以适配器的可读性换表的一行对齐。
//
// nil 归一到空切片：这些值会直接进入 BuildBrainstormWindows 和 JSON 输出，
// nil 在那里是 `null`，而 `[]` 才是「边界没找到」的正确表达。
func collectAdapter(fn func(Session, *Warnings) ([]Turn, []TaskEvent)) func(Session, *Warnings) TurnsAndEvents {
	return func(s Session, w *Warnings) TurnsAndEvents {
		turns, events := fn(s, w)
		return TurnsAndEvents{Turns: nonNilTurns(turns), Events: nonNilEvents(events)}
	}
}

// nonNilTurns 把 nil 归一到空切片。
func nonNilTurns(items []Turn) []Turn {
	if items == nil {
		return []Turn{}
	}
	return items
}

// nonNilEvents 同上，针对任务事件。
func nonNilEvents(items []TaskEvent) []TaskEvent {
	if items == nil {
		return []TaskEvent{}
	}
	return items
}

// Platforms 是平台到适配器的映射。
var Platforms = map[SourceKind]PlatformAdapter{
	SourceClaude: {
		PhaseSupported: true,
		List:           func(f Filter, _ *Warnings) []Session { return ClaudeListSessions(f) },
		Extract:        func(s Session, _ *Warnings) []Turn { return ClaudeExtractDialogue(s) },
		Search:         func(s Session, kw string, _ *Warnings) Hit { return ClaudeSearch(s, kw) },
		Collect:        collectAdapter(func(s Session, _ *Warnings) ([]Turn, []TaskEvent) { return CollectClaudeTurnsAndEvents(s) }),
	},
	SourceCodex: {
		PhaseSupported: true,
		List:           func(f Filter, _ *Warnings) []Session { return CodexListSessions(f) },
		Extract:        CodexExtractDialogue,
		Search:         func(s Session, kw string, _ *Warnings) Hit { return CodexSearch(s, kw) },
		Collect:        collectAdapter(CollectCodexTurnsAndEvents),
	},
	SourceDsh: {
		// task.py 边界从 tool/call 事件里的 bash 命令取，与 Pi 同判据。
		PhaseSupported: true,
		List:           func(f Filter, _ *Warnings) []Session { return DshListSessions(f) },
		Extract:        func(s Session, _ *Warnings) []Turn { return DshExtractDialogue(s) },
		Search:         func(s Session, kw string, _ *Warnings) Hit { return DshSearch(s, kw) },
		Collect:        collectAdapter(func(s Session, _ *Warnings) ([]Turn, []TaskEvent) { return CollectDshTurnsAndEvents(s) }),
	},
	SourceGrok: {
		PhaseSupported: true,
		List:           func(f Filter, _ *Warnings) []Session { return GrokListSessions(f) },
		Extract:        GrokExtractDialogue,
		Search:         func(s Session, kw string, _ *Warnings) Hit { return GrokSearch(s, kw) },
		Collect:        collectAdapter(CollectGrokTurnsAndEvents),
	},
	SourceOpencode: {
		// OpenCode 的会话表里没有等价于 task.py 事件的东西，而它的 part 表
		// 记录的是子智能体内部工具调用。硬凑一组窗口只会给出看起来像
		// brainstorm 边界、实际不是的下标。
		PhaseSupported: false,
		List:           OpencodeListSessions,
		Extract:        OpencodeExtractDialogue,
		Search:         OpencodeSearch,
		Collect: func(s Session, w *Warnings) TurnsAndEvents {
			// 没有事件：取对话即可。
			return TurnsAndEvents{Turns: nonNilTurns(OpencodeExtractDialogue(s, w)), Events: []TaskEvent{}}
		},
		Prepare: PrepareOpencodeSessionStore,
		Release: ReleaseOpencodeSessionStore,
	},
	SourcePi: {
		PhaseSupported: true,
		List:           func(f Filter, _ *Warnings) []Session { return PiListSessions(f) },
		Extract:        func(s Session, _ *Warnings) []Turn { return PiExtractDialogue(s) },
		Search:         func(s Session, kw string, _ *Warnings) Hit { return PiSearch(s, kw) },
		Collect:        collectAdapter(func(s Session, _ *Warnings) ([]Turn, []TaskEvent) { return CollectPiTurnsAndEvents(s) }),
	},
	SourceZcode: {
		PhaseSupported: true,
		List:           ZcodeListSessions,
		Extract:        ZcodeExtractDialogue,
		Search:         ZcodeSearch,
		Collect:        collectAdapter(CollectZcodeTurnsAndEvents),
		Prepare:        PrepareZcodeSessionStore,
		Release:        ReleaseZcodeSessionStore,
	},
	SourceDevin: {
		PhaseSupported: true,
		List:           DevinListSessions,
		Extract:        DevinExtractDialogue,
		Search:         DevinSearch,
		Collect:        collectAdapter(CollectDevinTurnsAndEvents),
		Prepare:        PrepareDevinSessionStore,
		Release:        ReleaseDevinSessionStore,
	},
}

// platformOf 取平台适配器。
//
// 第二个返回值是可以忽略的：调用方手上拿着的是从适配器自己产出的 Session，
// 其 Platform 必然在表里。之所以仍然返回它，是为了让「表里缺一项」这类错误
// 在静态检查期之外还有一个明确的落点，而不是 nil 解引用。
func platformOf(kind SourceKind) (PlatformAdapter, bool) {
	p, ok := Platforms[kind]
	return p, ok
}
