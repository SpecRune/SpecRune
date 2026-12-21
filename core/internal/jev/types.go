// Package jev 是 SpecRune 对 TypeSafe Jev System One 的可选语义判断适配。
//
// 这里的返回值只是建议：不写任务状态、不改 workflow.md、不参与机械门禁。
package jev

// 结果、原因枚举是公开 JSON / 审计的稳定词汇。
const (
	OutcomeAccepted  = "accepted"
	OutcomeEscalated = "escalated"
	OutcomeFallback  = "fallback"

	ReasonThresholdMet         = "threshold_met"
	ReasonBelowThreshold       = "below_threshold"
	ReasonContextConflict      = "context_conflict"
	ReasonInsufficientEvidence = "insufficient_evidence"
	ReasonInvalidResponse      = "invalid_response"
	ReasonTimeout              = "timeout"
	ReasonNetworkError         = "network_error"
	ReasonHTTPError            = "http_error"
	ReasonResponseTooLarge     = "response_too_large"
	ReasonDisabled             = "disabled"
	ReasonMissingCredentials   = "missing_credentials"
	ReasonInvalidConfig        = "invalid_config"
	ReasonInvalidInput         = "invalid_input"
	ReasonAuditError           = "audit_error"
)

const (
	// DefaultBaseURL 是 TypeSafe 托管服务的根地址；兼容部署可配置自己的根地址。
	DefaultBaseURL = "https://api.typesafe.ai"
	// DefaultEndpoint 是 TypeSafe System One 的固定 HTTP 入口。
	DefaultEndpoint = DefaultBaseURL + "/v1/systemone"
	// MaxResponseBytes 是允许读取的响应体上限（含等于）。
	MaxResponseBytes = 64 * 1024
)
