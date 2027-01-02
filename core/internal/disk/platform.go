package disk

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"specrune/internal/jscompat"
)

// PlatformProjectEnv 是各平台用来声明「项目根在哪」的环境变量。
//
// 顺序即优先级；共享兼容别名不在这里登记，只认各平台自己的变量。
var PlatformProjectEnv = []struct {
	Env      string
	Platform string
}{
	{"PI_PROJECT_DIR", "pi"},
	{"CURSOR_PROJECT_DIR", "cursor"},
	{"CODEBUDDY_PROJECT_DIR", "codebuddy"},
	{"FACTORY_PROJECT_DIR", "droid"},
	{"GEMINI_PROJECT_DIR", "gemini"},
	{"QODER_PROJECT_DIR", "qoder"},
	{"KIRO_PROJECT_DIR", "kiro"},
	{"COPILOT_PROJECT_DIR", "copilot"},
	{"TRAE_PROJECT_DIR", "trae"},
	{"OPENCODE_PROJECT_DIR", "opencode"},
	{"KIMI_CODE_PROJECT_DIR", "kimi"},
}

// DetectPlatform 推断当前进程运行在哪个平台里。
//
// 返回空串表示「认不出来」。调用方应当把这个空串当成一等结果处理——
// 本实现不做「猜平台」的兜底，因为猜错平台的代价（会话键不匹配、
// 活跃任务凭空消失）远高于承认不知道。
func DetectPlatform() string {
	// 大小写走 jscompat.LowerCase（完整映射）而非 strings.ToLower（简单映射）。
	//
	// 这两个环境变量是**任意用户输入**，不受下方 PlatformProjectEnv 那张 ASCII
	// 字面量表约束——`SPECRUNE_PLATFORM=İstanbul` 在简单映射下折叠成 `istanbul`、
	// 完整映射下折叠成 `i_stanbul`。而本函数的结果会进平台键与**会话键**
	// （`.specrune/.runtime/sessions/<key>.json`），是落盘格式的一部分，
	// 走简单映射就等于读不懂别的实现写下的同名键（同 io.go 的 Slugify，
	// req:architecture#disk-key-case-mapping 的同一条纪律）。SanitizeKey 掩不住差异：它的正则
	// [^A-Za-z0-9._-]+ 只把 U+0307 换成 `_`，`i_stanbul` 与 `istanbul` 照样不同。
	if p := strings.TrimSpace(os.Getenv(EnvPlatform)); p != "" {
		return SanitizeKey(jscompat.LowerCase(p))
	}
	for _, entry := range PlatformProjectEnv {
		if strings.TrimSpace(os.Getenv(entry.Env)) != "" {
			return entry.Platform
		}
	}
	// 退一步：从可执行文件路径里认目录名（`.pi/` 等）。
	if exe, err := os.Executable(); err == nil {
		parts := strings.Split(filepath.ToSlash(exe), "/")
		for _, name := range slices.Backward(parts) {
			if !strings.HasPrefix(name, ".") {
				continue
			}
			key := strings.TrimPrefix(name, ".")
			switch key {
			case "pi", "cursor", "gemini", "qoder", "codebuddy",
				"factory", "kiro", "trae", "opencode", "kimi-code":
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

// KeySanitizeMaxLen 是会话标识片段的最大长度（对齐上游 `[:160]`）。
const KeySanitizeMaxLen = 160

// KnownPlatforms 是会被认作上下文键前缀的平台名：钩子没报平台时从 `<platform>_` 前缀反推，
// 使会话文件的 platform 字段不退化成 "session"。
var KnownPlatforms = map[string]bool{
	"codex": true, "cursor": true, "opencode": true,
	"gemini": true, "droid": true, "qoder": true, "codebuddy": true,
	"kiro": true, "copilot": true, "pi": true, "trae": true,
	"kimi": true, "snow": true, "dsh": true,
}

// EnvKeyTable 是「平台 → 该平台导出的环境变量名」的有序表。
//
// 只保留实测验证过的名字：绝大多数猜测出来的 `<PLATFORM>_SESSION_ID` 从未存在，
// 未验证的平台在表里没有条目，只能经由 SPECRUNE_CONTEXT_ID 或 shell 票据解析。
// 顺序有语义：表按序扫描，可能被别的宿主继承的条目不能排在前面。
type EnvKeyTable []struct {
	Platform string
	Keys     []string
}

// EnvSessionKeys 是会话标识环境变量表。
//
// 表序保留既有兼容行为；环境变量可能被外层宿主继承，静态顺序无法判定嵌套方向。
// 已知当前会话身份的调用方应显式传 ContextKeyOverride，而不是依赖表序。
var EnvSessionKeys = EnvKeyTable{
	{"dsh", []string{"DSH_SESSION_ID"}},
	// codex-cli 注入到 shell 子进程；原生 Codex Hook 由事件 session_id 定位，不回退到此表。
	{"codex", []string{"CODEX_THREAD_ID"}},
	// 只有钩子作用域可见：钩子运行器会设置，shell 工具不会带进子进程。
	{"gemini", []string{"GEMINI_SESSION_ID"}},
	// 同上：Qoder IDE 插件的钩子执行期间注入。
	{"qoder", []string{"QODER_SESSION_ID"}},
	// 未经证实（文档里没有），保留历史名作为兜底。
	{"kiro", []string{"KIRO_SESSION_ID"}},
	// 未经证实，保留历史名作为兜底。
	{"copilot", []string{"COPILOT_SESSION_ID", "COPILOT_SESSIONID"}},
	// Snow 按设计导出（它的 sessionIdentityEnv.ts 明确为上游准备）。
	{"snow", []string{"SNOW_SESSION_ID"}},
}

// EnvConversationKeys 是会话「对话 id」环境变量表。
var EnvConversationKeys = EnvKeyTable{
	// cursor-agent（CLI）真实导出但未进文档，Cursor IDE 侧未证实。
	{"cursor", []string{"CURSOR_CONVERSATION_ID", "CURSOR_CONVERSATIONID"}},
}

// EnvTranscriptKeys 是 transcript 路径环境变量表。
var EnvTranscriptKeys = EnvKeyTable{
	// 只有钩子作用域可见。
	{"cursor", []string{"CURSOR_TRANSCRIPT_PATH"}},
	// 以下几项只做过会话表的审计，不要把「未研究」读成「已证实为假」。
	{"gemini", []string{"GEMINI_TRANSCRIPT_PATH"}},
	{"droid", []string{"FACTORY_TRANSCRIPT_PATH", "DROID_TRANSCRIPT_PATH"}},
	{"qoder", []string{"QODER_TRANSCRIPT_PATH"}},
	{"codebuddy", []string{"CODEBUDDY_TRANSCRIPT_PATH"}},
}

var EnvPlatformAliases = map[string]string{
	"factory":        "droid",
	"factory-ai":     "droid",
	"github-copilot": "copilot",
}

// ContextKeyPlatformAliases 把上下文键里的平台名归一。
var ContextKeyPlatformAliases = map[string]string{
	// Factory Droid 的配置目录是 `.factory/`，按安装目录自称的平台会报 factory，兄弟钩子报 droid。
	"factory": "droid",
}

var KeySanitizer = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// SanitizeKey 把任意字符串压成可安全用作文件名的键。
func SanitizeKey(raw string) string {
	// 前缀归一（10-31 实录）：新宿主 env 的 DSH_SESSION_ID 是裸 uuid，旧版带
	// session- 前缀，assemble 侧 session.id 恒带前缀——plugin.js 的
	// sanitizeDshSessionKey 同步剥 session- 前缀，Go 侧在此对齐，两种宿主
	// 形态归一到同一键（只剥 JS 侧会在旧宿主下互指不上，fork f65b3939 的
	// 回归修正）。
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "session-")
	out := KeySanitizer.ReplaceAllString(raw, "_")
	out = strings.Trim(out, "._-")
	if len(out) > KeySanitizeMaxLen {
		out = out[:KeySanitizeMaxLen]
	}
	return out
}

// HashValue 返回 sha256 前 24 个十六进制字符（对齐上游 _hash_value）：
// 标识 sanitize 后留不下可用字符时（全中文、全符号），也要有稳定且不冲突的文件名。
func HashValue(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])[:24]
}

// StringValue 只在值是非空字符串时返回它。
func StringValue(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// ContextKeyFor 组装上下文键。transcript 走哈希因为它是长文件路径，会得到不可读的文件名；
// 会话 id 是短标识，保留原值让 `ls .specrune/.runtime/sessions/` 直接可读。
func ContextKeyFor(platformName, kind, value string) string {
	if alias, ok := ContextKeyPlatformAliases[platformName]; ok {
		platformName = alias
	}
	if kind == "transcript" {
		return platformName + "_transcript_" + HashValue(value)
	}
	if safe := SanitizeKey(value); safe != "" {
		return platformName + "_" + safe
	}
	return platformName + "_" + HashValue(value)
}
