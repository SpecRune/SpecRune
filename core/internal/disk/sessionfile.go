package disk

import (
	"path/filepath"
	"strings"
)

// 会话文件 / 票据 JSON 里的字段名（磁盘契约）。
//
// 会话文件（`.specrune/.runtime/sessions/<key>.json`）由 session 与 workflow 两包
// 共读共写：键名是落盘格式，下沉到最底层作单一事实来源，避免两包各抄一份后漂移。
const (
	KeyCurrentTask      = "current_task"
	KeyCurrentRun       = "current_run"
	KeyContextHash      = "context_key_hash"
	KeyWorkflowTaskHash = "workflow_task_hash"
	KeyWorkflowBinding  = "workflow_binding_id"
	KeyPlatform         = "platform"
	KeySource           = "source"
	// 本工具自有的平台键（优先于宿主通用键）。
	KeySpecrunePlatformPrefixed = "_specrune_platform"
	KeySpecrunePlatform         = "specrune_platform"
	KeyLastSeenAt               = "last_seen_at"
	KeyContextKey               = "context_key"
	KeySubcommands              = "subcommands"
	KeyCreatedAt                = "created_at_epoch"
	KeyExpiresAt                = "expires_at_epoch"
	KeyCwd                      = "cwd"
)

// SessionPath 返回会话文件路径。
func SessionPath(repoRoot, contextKey string) string {
	return filepath.Join(SessionsDir(repoRoot), contextKey+".json")
}

// PlatformFromContextKey 从上下文键的 `<platform>_` 前缀反推平台。
//
// 这是上游 `_context_metadata` 的兜底：钩子没报平台时，键前缀是唯一的
// 线索；不这么做的话会话文件里的 platform 会退化成 "session"。
func PlatformFromContextKey(contextKey string) string {
	if contextKey == "" {
		return ""
	}
	prefix := contextKey
	if before, _, ok := strings.Cut(contextKey, "_"); ok {
		prefix = before
	}
	if KnownPlatforms[prefix] {
		return prefix
	}
	return ""
}

// FirstNonEmpty 返回第一个非空白（TrimSpace 后非空）的取值；全空返回空串。
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
