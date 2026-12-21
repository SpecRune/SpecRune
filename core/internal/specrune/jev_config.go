package specrune

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Jev 配置默认值与边界（decisions.jev）。
const (
	DefaultJevEnabled               = false
	DefaultJevModel                 = "jev-1.16.0"
	DefaultJevTimeoutMS             = 3000
	DefaultJevRequestRouteThreshold = 0.80

	MinJevTimeoutMS = 100
	MaxJevTimeoutMS = 30000
)

// JevSettings 是 decisions.jev 的有效配置。只有 Enabled 为 true 时才可能联网。
type JevSettings struct {
	Enabled               bool
	Model                 string
	TimeoutMS             int
	RequestRouteThreshold float64
}

// JevConfigError 说明 decisions.jev 的哪一项不合法；不携带原始值。
type JevConfigError struct {
	Field   string
	Problem string
}

func (e *JevConfigError) Error() string {
	return "decisions.jev." + e.Field + " 无效：" + e.Problem
}

var jevModelIDPattern = regexp.MustCompile(`^jev-[0-9]+\.[0-9]+\.[0-9]+$`)

// JevSettings 读取 decisions.jev 配置并应用缺省值。
//
// 整块缺失即默认关闭；enabled 不为 true 时不解析其余字段。配置非法时返回
// *JevConfigError（不泄漏值），调用方应以 fallback/invalid_config 失效关闭。
func (c *Config) JevSettings() (JevSettings, error) {
	out := JevSettings{
		Enabled:               DefaultJevEnabled,
		Model:                 DefaultJevModel,
		TimeoutMS:             DefaultJevTimeoutMS,
		RequestRouteThreshold: DefaultJevRequestRouteThreshold,
	}
	if c == nil {
		return out, nil
	}
	v, ok := c.lookup("decisions")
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
		if !ok || !jevModelIDPattern.MatchString(s) {
			return out, &JevConfigError{Field: "model", Problem: "必须是 jev-x.y.z 形式的固定版本 ID"}
		}
		out.Model = s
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
		if raw, exists := thresholds["request_route"]; exists {
			n, ok := jevConfigNumber(raw)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1 {
				return out, &JevConfigError{Field: "thresholds.request_route", Problem: "必须是 [0,1] 的有限数"}
			}
			out.RequestRouteThreshold = n
		}
	}
	return out, nil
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
