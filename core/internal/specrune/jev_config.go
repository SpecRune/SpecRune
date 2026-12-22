package specrune

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Jev 配置默认值与边界（decisions.jev）。
const (
	DefaultJevEnabled                          = false
	DefaultJevModel                            = "jev-1.16.0"
	DefaultJevBaseURL                          = "https://api.typesafe.ai"
	DefaultJevAPIKeyRequired                   = true
	DefaultJevTimeoutMS                        = 3000
	DefaultJevRequestRouteThreshold            = 0.80
	DefaultJevReviewRiskThreshold              = 0.80
	DefaultJevReviewFindingThreshold           = 0.80
	DefaultJevSpecConflictThreshold            = 0.80
	DefaultJevAcceptanceVerifiabilityThreshold = 0.80

	MinJevTimeoutMS = 100
	MaxJevTimeoutMS = 30000
)

// JevSettings 是用户级 decisions.jev 的有效配置。只有 Enabled 为 true 时才可能联网。
type JevSettings struct {
	Enabled                          bool
	Model                            string
	BaseURL                          string
	APIKey                           string
	APIKeyRequired                   bool
	TimeoutMS                        int
	RequestRouteThreshold            float64
	ReviewRiskThreshold              float64
	ReviewFindingThreshold           float64
	SpecConflictThreshold            float64
	AcceptanceVerifiabilityThreshold float64
}

// JevConfigError 说明 decisions.jev 的哪一项不合法；不携带原始值。
type JevConfigError struct {
	Field   string
	Problem string
}

func (e *JevConfigError) Error() string {
	return "decisions.jev." + e.Field + " 无效：" + e.Problem
}

var (
	jevFixedModelIDPattern   = regexp.MustCompile(`^jev-[0-9]+\.[0-9]+\.[0-9]+$`)
	jevProviderPrefixPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

// validJevModelID 接受固定版本，以及网关路由用的 provider/固定版本 或 provider/最新版别名。
// 裸别名不稳定，仍拒绝；provider 与模型之间只允许一个斜杠。
func validJevModelID(model string) bool {
	if jevFixedModelIDPattern.MatchString(model) {
		return true
	}
	provider, base, ok := strings.Cut(model, "/")
	if !ok || !jevProviderPrefixPattern.MatchString(provider) {
		return false
	}
	return base == "jev-latest" || jevFixedModelIDPattern.MatchString(base)
}

// JevSettings 读取用户级 decisions.jev 配置并应用缺省值。
//
// 整块缺失即默认关闭；enabled 不为 true 时不解析其余字段。配置非法时返回
// *JevConfigError（不泄漏值），调用方应以 fallback/invalid_config 失效关闭。
func (c *UserConfig) JevSettings() (JevSettings, error) {
	out := JevSettings{
		Enabled:                          DefaultJevEnabled,
		Model:                            DefaultJevModel,
		BaseURL:                          DefaultJevBaseURL,
		APIKeyRequired:                   DefaultJevAPIKeyRequired,
		TimeoutMS:                        DefaultJevTimeoutMS,
		RequestRouteThreshold:            DefaultJevRequestRouteThreshold,
		ReviewRiskThreshold:              DefaultJevReviewRiskThreshold,
		ReviewFindingThreshold:           DefaultJevReviewFindingThreshold,
		SpecConflictThreshold:            DefaultJevSpecConflictThreshold,
		AcceptanceVerifiabilityThreshold: DefaultJevAcceptanceVerifiabilityThreshold,
	}
	if c == nil {
		return out, nil
	}
	v, ok := c.Raw["decisions"]
	if !ok || v == nil {
		return out, nil
	}
	decisions, ok := v.(map[string]any)
	if !ok {
		return out, &JevConfigError{Field: "decisions", Problem: "必须是映射"}
	}
	v, ok = decisions["jev"]
	if !ok || v == nil {
		return out, nil
	}
	jevMap, ok := v.(map[string]any)
	if !ok {
		return out, &JevConfigError{Field: "decisions.jev", Problem: "必须是映射"}
	}
	if raw, exists := jevMap["enabled"]; exists {
		b, ok := raw.(bool)
		if !ok {
			return out, &JevConfigError{Field: "enabled", Problem: "必须是布尔值"}
		}
		out.Enabled = b
	}
	if !out.Enabled {
		return out, nil
	}

	if raw, exists := jevMap["model"]; exists {
		s, ok := raw.(string)
		if !ok || !validJevModelID(s) {
			return out, &JevConfigError{Field: "model", Problem: "必须是固定版本 ID，或带 provider 前缀的固定版本/最新版别名"}
		}
		out.Model = s
	}
	if raw, exists := jevMap["base_url"]; exists {
		s, ok := raw.(string)
		if !ok {
			return out, &JevConfigError{Field: "base_url", Problem: "必须是 http(s) 绝对 URL"}
		}
		normalized, ok := normalizeJevBaseURL(s)
		if !ok {
			return out, &JevConfigError{Field: "base_url", Problem: "必须是无凭据、query 或 fragment 的 http(s) 绝对 URL"}
		}
		out.BaseURL = normalized
	}
	if raw, exists := jevMap["api_key"]; exists {
		s, ok := raw.(string)
		if !ok {
			return out, &JevConfigError{Field: "api_key", Problem: "必须是字符串"}
		}
		out.APIKey = strings.TrimSpace(s)
	}
	if raw, exists := jevMap["api_key_required"]; exists {
		b, ok := raw.(bool)
		if !ok {
			return out, &JevConfigError{Field: "api_key_required", Problem: "必须是布尔值"}
		}
		out.APIKeyRequired = b
	}
	if raw, exists := jevMap["timeout_ms"]; exists {
		n, ok := jevConfigInt(raw)
		if !ok || n < MinJevTimeoutMS || n > MaxJevTimeoutMS {
			return out, &JevConfigError{Field: "timeout_ms", Problem: "必须是 100–30000 的整数"}
		}
		out.TimeoutMS = n
	}
	if raw, exists := jevMap["thresholds"]; exists {
		thresholds, ok := raw.(map[string]any)
		if !ok {
			return out, &JevConfigError{Field: "thresholds", Problem: "必须是映射"}
		}
		entries := []struct {
			name string
			dst  *float64
		}{
			{"request_route", &out.RequestRouteThreshold},
			{"review_risk", &out.ReviewRiskThreshold},
			{"review_finding", &out.ReviewFindingThreshold},
			{"spec_conflict", &out.SpecConflictThreshold},
			{"acceptance_verifiability", &out.AcceptanceVerifiabilityThreshold},
		}
		for _, entry := range entries {
			raw, exists := thresholds[entry.name]
			if !exists {
				continue
			}
			n, ok := jevConfigNumber(raw)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1 {
				return out, &JevConfigError{Field: "thresholds." + entry.name, Problem: "必须是 [0,1] 的有限数"}
			}
			*entry.dst = n
		}
	}
	return out, nil
}

// normalizeJevBaseURL 接受带路径前缀的部署地址，并去掉末尾斜杠；
// 不接受内嵌凭据、query、fragment 或非 http(s) 的 scheme。
func normalizeJevBaseURL(raw string) (string, bool) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if s == "" {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Opaque != "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", false
	}
	return u.String(), true
}

// jevConfigInt 只接受明确的整数（含整数值的 JSON number），不接受布尔或数字字符串。
func jevConfigInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		if int64(int(n)) != n {
			return 0, false
		}
		return int(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < math.MinInt32 || n > math.MaxInt32 {
			return 0, false
		}
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		if err != nil || int64(int(i)) != i {
			return 0, false
		}
		return int(i), true
	}
	return 0, false
}

// jevConfigNumber 接受 number；YAML 子集解析器不解析小数，因此也接受数字字符串。
func jevConfigNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	}
	return 0, false
}
