package trellis

import (
	"fmt"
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
	// （`.specrune/.runtime/sessions/<key>.json`），是落盘格式的一部分，
	// 走简单映射就等于读不懂别的实现写下的同名键（同 io.go 的 Slugify，
	// req:architecture#disk-key-case-mapping 的同一条纪律）。SanitizeKey 掩不住差异：它的正则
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

// ResolveSession 解析 CLI 会话身份；环境里有多个不同身份时拒绝猜测（req:subagents#codex-session-injection）。
func ResolveSession(explicitContextKey string) (platform, contextKey string, err error) {
	return ResolveSessionFor(ResolveOptions{ContextKeyOverride: explicitContextKey})
}

// ResolveSessionFor 在检查环境身份后允许无环境身份的 CLI 查询既有 shell 票据。
// 显式参数及 TRELLIS_CONTEXT_ID 优先；仅无显式覆盖时检查原生身份冲突。
// 冲突必须在票据查找（可能清理过期文件）之前返回。
// Hook / 插件显式载荷使用 ResolveContextKeyFull，不经过此 CLI 边界。
func ResolveSessionFor(o ResolveOptions) (platform, contextKey string, err error) {
	if SanitizeKey(o.ContextKeyOverride) == "" && strings.TrimSpace(o.env()(EnvContextID)) == "" {
		if err := checkSessionEnvironment(o.env()); err != nil {
			return "", "", err
		}
	}
	o.AllowEnvironmentContext = true
	contextKey = ResolveContextKeyFull(o)
	if p := platformFromContextKey(contextKey); p != "" {
		return p, contextKey, nil
	}
	return DetectPlatform(), contextKey, nil
}

// checkSessionEnvironment 比较规范化后的最终键，而不是变量值或平台目录。
// 同一个变量可能有多个平台映射（Claude / ZCode）；沿用其首个映射，
// 同平台别名变量则分别检查，避免旧顺序静默隐藏冲突。
func checkSessionEnvironment(env func(string) string) error {
	keys := make(map[string]bool)
	seen := make(map[string]bool)
	platformKinds := make(map[string]string)
	var sources []string
	add := func(name, key string) {
		keys[key] = true
		sources = append(sources, name+"="+key)
	}
	for _, group := range []struct {
		table envKeyTable
		kind  string
	}{
		{envSessionKeys, "session"},
		{envConversationKeys, "conversation"},
		{envTranscriptKeys, "transcript"},
	} {
		for _, entry := range group.table {
			platform := entry.Platform
			if alias, ok := contextKeyPlatformAliases[platform]; ok {
				platform = alias
			}
			// 同宿主保留 session > conversation > transcript 的降级语义。
			if kind := platformKinds[platform]; kind != "" && kind != group.kind {
				continue
			}
			for _, name := range entry.Keys {
				if seen[name] {
					continue
				}
				seen[name] = true
				if v := strings.TrimSpace(env(name)); v != "" {
					platformKinds[platform] = group.kind
					add(name, contextKeyFor(entry.Platform, group.kind, v))
				}
			}
		}
	}
	if len(keys) > 1 {
		return fmt.Errorf("会话身份冲突：%s。请清理继承的会话环境变量，或显式传入 --context-key <key>", strings.Join(sources, ", "))
	}
	return nil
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
