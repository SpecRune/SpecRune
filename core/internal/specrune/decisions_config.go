package specrune

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// decisionsConfigKey 是用户级配置里语义判断块所在的键。
const decisionsConfigKey = "decisions"

// Decisions 配置默认值与边界（用户级 decisions 块）。
const (
	DefaultDecisionsEnabled                          = false
	DefaultDecisionsModel                            = "jev-1.16.0"
	DefaultDecisionsBaseURL                          = "https://api.typesafe.ai"
	DefaultDecisionsAPIKeyRequired                   = true
	DefaultDecisionsTimeoutMS                        = 3000
	DefaultDecisionsRequestRouteThreshold            = 0.80
	DefaultDecisionsReviewRiskThreshold              = 0.80
	DefaultDecisionsReviewFindingThreshold           = 0.80
	DefaultDecisionsSpecConflictThreshold            = 0.80
	DefaultDecisionsAcceptanceVerifiabilityThreshold = 0.80

	MinDecisionsTimeoutMS = 100
	MaxDecisionsTimeoutMS = 30000
)

// DecisionsSettings 是用户级 decisions 块的有效配置。只有 Enabled 为 true 时才可能联网。
type DecisionsSettings struct {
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

// DecisionsConfigError 说明 decisions 块的哪一项不合法；Field 是块内键路径
// （如 thresholds.request_route），不携带原始值。
type DecisionsConfigError struct {
	Field   string
	Problem string
}

func (e *DecisionsConfigError) Error() string {
	if e.Field == decisionsConfigKey {
		return e.Field + " 无效：" + e.Problem
	}
	return decisionsConfigKey + "." + e.Field + " 无效：" + e.Problem
}

// DecisionsConfigDiagnosis 把读取用户配置或解析 decisions 块的错误压成一行诊断：
// 只有文件路径、键路径、行号与问题，不含任何配置值。YAML 语法错只取行号与问题，
// 不带出错的原文行。
func DecisionsConfigDiagnosis(err error) string {
	if cfgErr, ok := errors.AsType[*DecisionsConfigError](err); ok {
		return cfgErr.Error()
	}
	if syntaxErr, ok := errors.AsType[*yamlSyntaxError](err); ok {
		if loadErr, ok := errors.AsType[*userConfigError](err); ok {
			return fmt.Sprintf("%s用户配置 %s 失败: %s", loadErr.op, loadErr.path, syntaxErr.Location())
		}
		return "用户配置语法错误：" + syntaxErr.Location()
	}
	// 其余错误（定位用户目录、读取文件、顶层不是映射）由本包生成，文本不含配置值。
	return err.Error()
}

var (
	decisionsFixedModelIDPattern   = regexp.MustCompile(`^jev-[0-9]+\.[0-9]+\.[0-9]+$`)
	decisionsProviderPrefixPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

// validDecisionsModelID 接受固定版本，以及网关路由用的 provider/固定版本 或 provider/最新版别名。
// 裸别名不稳定，仍拒绝；provider 与模型之间只允许一个斜杠。
func validDecisionsModelID(model string) bool {
	if decisionsFixedModelIDPattern.MatchString(model) {
		return true
	}
	provider, base, ok := strings.Cut(model, "/")
	if !ok || !decisionsProviderPrefixPattern.MatchString(provider) {
		return false
	}
	return base == "jev-latest" || decisionsFixedModelIDPattern.MatchString(base)
}

// decisionsConfigKeys 与 decisionsThresholdKeys 是封闭的键集合：启用状态下出现
// 集合外的键按 invalid_config 处理，拼错的 api_keys 不会被静默忽略成缺少凭据。
var (
	decisionsConfigKeys = []string{
		"enabled", "model", "base_url", "api_key", "api_key_required", "timeout_ms", "thresholds",
	}
	decisionsThresholdKeys = []string{
		"request_route", "review_risk", "review_finding", "spec_conflict", "acceptance_verifiability",
	}
)

// DecisionsSettings 读取用户级 decisions 配置并应用缺省值。
//
// 整块缺失即默认关闭；enabled 不为 true 时不解析其余字段。启用状态下出现未知键、
// 或任一字段不合法时返回 *DecisionsConfigError（不泄漏值），调用方应以
// fallback/invalid_config 失效关闭。
func (c *UserConfig) DecisionsSettings() (DecisionsSettings, error) {
	out := DecisionsSettings{
		Enabled:                          DefaultDecisionsEnabled,
		Model:                            DefaultDecisionsModel,
		BaseURL:                          DefaultDecisionsBaseURL,
		APIKeyRequired:                   DefaultDecisionsAPIKeyRequired,
		TimeoutMS:                        DefaultDecisionsTimeoutMS,
		RequestRouteThreshold:            DefaultDecisionsRequestRouteThreshold,
		ReviewRiskThreshold:              DefaultDecisionsReviewRiskThreshold,
		ReviewFindingThreshold:           DefaultDecisionsReviewFindingThreshold,
		SpecConflictThreshold:            DefaultDecisionsSpecConflictThreshold,
		AcceptanceVerifiabilityThreshold: DefaultDecisionsAcceptanceVerifiabilityThreshold,
	}
	if c == nil {
		return out, nil
	}
	v, ok := c.Raw[decisionsConfigKey]
	if !ok || v == nil {
		return out, nil
	}
	block, ok := v.(map[string]any)
	if !ok {
		return out, &DecisionsConfigError{Field: decisionsConfigKey, Problem: "必须是映射"}
	}
	if raw, exists := block["enabled"]; exists {
		b, ok := raw.(bool)
		if !ok {
			return out, &DecisionsConfigError{Field: "enabled", Problem: "必须是布尔值"}
		}
		out.Enabled = b
	}
	if !out.Enabled {
		return out, nil
	}
	if key, ok := firstUnknownConfigKey(block, decisionsConfigKeys); ok {
		return out, &DecisionsConfigError{Field: key, Problem: "不是支持的配置项"}
	}

	if raw, exists := block["model"]; exists {
		s, ok := raw.(string)
		if !ok || !validDecisionsModelID(s) {
			return out, &DecisionsConfigError{Field: "model", Problem: "必须是固定版本 ID，或带 provider 前缀的固定版本/最新版别名"}
		}
		out.Model = s
	}
	if raw, exists := block["base_url"]; exists {
		s, ok := raw.(string)
		if !ok {
			return out, &DecisionsConfigError{Field: "base_url", Problem: "必须是 http(s) 绝对 URL"}
		}
		normalized, ok := normalizeDecisionsBaseURL(s)
		if !ok {
			return out, &DecisionsConfigError{Field: "base_url", Problem: "必须是无凭据、query 或 fragment 的 http(s) 绝对 URL"}
		}
		out.BaseURL = normalized
	}
	if raw, exists := block["api_key"]; exists {
		s, ok := raw.(string)
		if !ok {
			return out, &DecisionsConfigError{Field: "api_key", Problem: "必须是字符串"}
		}
		out.APIKey = strings.TrimSpace(s)
	}
	if raw, exists := block["api_key_required"]; exists {
		b, ok := raw.(bool)
		if !ok {
			return out, &DecisionsConfigError{Field: "api_key_required", Problem: "必须是布尔值"}
		}
		out.APIKeyRequired = b
	}
	if raw, exists := block["timeout_ms"]; exists {
		n, ok := decisionsConfigInt(raw)
		if !ok || n < MinDecisionsTimeoutMS || n > MaxDecisionsTimeoutMS {
			return out, &DecisionsConfigError{Field: "timeout_ms", Problem: "必须是 100–30000 的整数"}
		}
		out.TimeoutMS = n
	}
	if raw, exists := block["thresholds"]; exists {
		thresholds, ok := raw.(map[string]any)
		if !ok {
			return out, &DecisionsConfigError{Field: "thresholds", Problem: "必须是映射"}
		}
		if key, ok := firstUnknownConfigKey(thresholds, decisionsThresholdKeys); ok {
			return out, &DecisionsConfigError{Field: "thresholds." + key, Problem: "不是支持的阈值项"}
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
			n, ok := decisionsConfigNumber(raw)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1 {
				return out, &DecisionsConfigError{Field: "thresholds." + entry.name, Problem: "必须是 [0,1] 的有限数"}
			}
			*entry.dst = n
		}
	}
	return out, nil
}

// firstUnknownConfigKey 按字典序返回 block 里第一个不在 allowed 内的键，多次拼错时报告稳定。
func firstUnknownConfigKey(block map[string]any, allowed []string) (string, bool) {
	for _, key := range slices.Sorted(maps.Keys(block)) {
		if !slices.Contains(allowed, key) {
			return key, true
		}
	}
	return "", false
}

// normalizeDecisionsBaseURL 接受带路径前缀的部署地址，并去掉末尾斜杠；
// 不接受内嵌凭据、query、fragment 或非 http(s) 的 scheme。
func normalizeDecisionsBaseURL(raw string) (string, bool) {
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

// decisionsConfigInt 只接受明确的整数（含整数值的 JSON number），不接受布尔或数字字符串。
func decisionsConfigInt(v any) (int, bool) {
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

// decisionsConfigNumber 接受 number；YAML 子集解析器不解析小数，因此也接受数字字符串。
func decisionsConfigNumber(v any) (float64, bool) {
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
