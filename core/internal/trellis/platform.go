package trellis

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"specrune/internal/jscompat"
)

// platformProjectEnv 是各平台用来声明「项目根在哪」的环境变量。
//
// 顺序是有意的：`CLAUDE_PROJECT_DIR` 被好几个宿主当作兼容别名一起设置
// （CodeBuddy、ZCode、Trae 都这么做），所以它必须排在**最后**检查。
// 否则这些平台全部会被识别成 claude，会话键变成 `claude_<它们的会话id>`，
// 既不匹配 `task start` 按真实平台名写下的会话文件，也让子代理在
// 「指针明明在磁盘上」的情况下拿到空任务上下文。
var platformProjectEnv = []struct {
	Env      string
	Platform string
}{
	{"PI_PROJECT_DIR", "pi"},
	{"ZCODE_PROJECT_DIR", "zcode"},
	{"CURSOR_PROJECT_DIR", "cursor"},
	{"CODEBUDDY_PROJECT_DIR", "codebuddy"},
	{"FACTORY_PROJECT_DIR", "droid"},
	{"GEMINI_PROJECT_DIR", "gemini"},
	{"QODER_PROJECT_DIR", "qoder"},
	{"KIRO_PROJECT_DIR", "kiro"},
	{"COPILOT_PROJECT_DIR", "copilot"},
	{"TRAE_PROJECT_DIR", "trae"},
	{"OPENCODE_PROJECT_DIR", "opencode"},
	{"GROK_PROJECT_DIR", "grok"},
	{"KIMI_CODE_PROJECT_DIR", "kimi"},
	// 最后：共享兼容别名，只有在没有任何厂商变量命中时才有意义。
	{"CLAUDE_PROJECT_DIR", "claude"},
}

// DetectPlatform 推断当前进程运行在哪个平台里。
//
// 返回空串表示「认不出来」。调用方应当把这个空串当成一等结果处理——
// 本实现不做「猜平台」的兜底，因为猜错平台的代价（会话键不匹配、
// 活跃任务凭空消失）远高于承认不知道。
func DetectPlatform() string {
	// 大小写走 jscompat.LowerCase（完整映射）而非 strings.ToLower（简单映射）。
	//
	// 这两个环境变量是**任意用户输入**，不受下方 platformProjectEnv 那张 ASCII
	// 字面量表约束——`SPECRUNE_PLATFORM=İstanbul` 在简单映射下折叠成 `istanbul`、
	// 完整映射下折叠成 `i_stanbul`。而本函数的结果会进平台键与**会话键**
	// （`.trellis/.runtime/sessions/<key>.json`），是落盘格式的一部分，
	// 走简单映射就等于读不懂别的实现写下的同名键（同 io.go 的 Slugify，
	// 需求规格 §28 的同一条纪律）。SanitizeKey 掩不住差异：它的正则
	// [^A-Za-z0-9._-]+ 只把 U+0307 换成 `_`，`i_stanbul` 与 `istanbul` 照样不同。
	if p := strings.TrimSpace(os.Getenv("SPECRUNE_PLATFORM")); p != "" {
		return SanitizeKey(jscompat.LowerCase(p))
	}
	if p := strings.TrimSpace(os.Getenv("TRELLIS_PLATFORM")); p != "" {
		return SanitizeKey(jscompat.LowerCase(p))
	}
	for _, entry := range platformProjectEnv {
		if strings.TrimSpace(os.Getenv(entry.Env)) != "" {
			return entry.Platform
		}
	}
	// 退一步：从可执行文件路径里认目录名（`.claude/`、`.pi/` 等）。
	if exe, err := os.Executable(); err == nil {
		parts := strings.Split(filepath.ToSlash(exe), "/")
		for _, name := range slices.Backward(parts) {
			if !strings.HasPrefix(name, ".") {
				continue
			}
			key := strings.TrimPrefix(name, ".")
			switch key {
			case "claude", "pi", "cursor", "gemini", "qoder", "codebuddy",
				"factory", "kiro", "zcode", "trae", "opencode", "grok", "kimi-code":
				if key == "factory" {
					key = "droid"
				}
				if key == "kimi-code" {
					key = "kimi"
				}
				return key
			}
		}
	}
	return ""
}

// ResolveSession 解析当前会话的平台与上下文键，从进程环境自动读取。
//
// 这是 CLI 侧唯一需要调用的入口：它把「平台探测」与「上下文键解析」
// 这两步捆在一起，避免调用方只做前一半而拿到一个平台为空的键。
//
// 有一处刻意的不对称：**上下文键的解析不带平台收窄**。上游的 CLI
// （task.py）等价于 `resolve_context_key(None, None)`，平台未知时会把
// 三张环境变量表整张扫一遍。若在此处带上探测到的平台，那些「没有经过
// 验证的会话变量名」的平台就永远解析不出身份——而这正是最常见的宿主
// （例如 CodeBuddy 会同时设置 CLAUDE_PROJECT_DIR 兼容别名，探测到的是
// codebuddy，而它导出的会话变量名是 Claude 那一套）。
//
// 平台标签仍然照常探测：它用于面包屑的平台标记块选择，那里必须知道
// 真实宿主；而身份只认「哪个变量真的有值」。
func ResolveSession(explicitContextKey string) (platform, contextKey string) {
	return ResolveSessionFor(ResolveOptions{ContextKeyOverride: explicitContextKey})
}

// ResolveSessionFor 在 ResolveSession 的基础上允许调用方补充票据线索。
//
// 需要票据的只有 task start / current / finish 三条命令：只有它们的
// 结果依赖「是哪个会话发起的」。
func ResolveSessionFor(o ResolveOptions) (platform, contextKey string) {
	o.AllowEnvironmentContext = true
	contextKey = ResolveContextKeyFull(o)

	// 上下文键的前缀优先于环境探测：前缀指出的是「哪个平台的变量真的
	// 提供了这个身份」。这两者会分叉——CodeBuddy 会顺手设置 Claude 的
	// 项目目录兼容别名，于是探测到 codebuddy，而会话 id 其实来自 Claude
	// 那一套变量。会话文件里的 platform 字段是用来解释「这是谁的会话」的，
	// 答案是 Claude。
	if p := platformFromContextKey(contextKey); p != "" {
		return p, contextKey
	}
	platform = DetectPlatform()
	return platform, contextKey
}

// platformFromContextKey 从上下文键的 `<platform>_` 前缀反推平台。
//
// 这是上游 `_context_metadata` 的兜底：钩子没报平台时，键前缀是唯一的
// 线索；不这么做的话会话文件里的 platform 会退化成 "session"。
func platformFromContextKey(contextKey string) string {
	if contextKey == "" {
		return ""
	}
	prefix := contextKey
	if before, _, ok := strings.Cut(contextKey, "_"); ok {
		prefix = before
	}
	if knownPlatforms[prefix] {
		return prefix
	}
	return ""
}
