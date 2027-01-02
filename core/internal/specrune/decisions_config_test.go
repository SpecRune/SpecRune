package specrune

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/config"
)

func TestDecisionsSettingsDefaults(t *testing.T) {
	var nilConfig *config.UserConfig
	for name, cfg := range map[string]*config.UserConfig{
		"nil":    nilConfig,
		"empty":  {Raw: map[string]any{}},
		"absent": {Raw: map[string]any{"other": map[string]any{"x": true}}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := cfg.DecisionsSettings()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Enabled {
				t.Fatal("enabled should default to false")
			}
			if got.Model != config.DefaultDecisionsModel || got.BaseURL != config.DefaultDecisionsBaseURL || got.APIKey != "" || got.APIKeyRequired != config.DefaultDecisionsAPIKeyRequired || got.TimeoutMS != config.DefaultDecisionsTimeoutMS || got.RequestRouteThreshold != config.DefaultDecisionsRequestRouteThreshold || got.ReviewRiskThreshold != config.DefaultDecisionsReviewRiskThreshold || got.SpecConflictThreshold != config.DefaultDecisionsSpecConflictThreshold {
				t.Fatalf("unexpected defaults: %+v", got)
			}
		})
	}
}

func TestDecisionsSettingsExplicit(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{

			"enabled":          true,
			"model":            "typesafe/jev-latest",
			"base_url":         "https://gateway.example.com/proxy/",
			"api_key":          "  gateway-test-key  ",
			"api_key_required": false,
			"timeout_ms":       1200,
			"thresholds":       map[string]any{"request_route": 0.9, "review_risk": 0.7, "spec_conflict": 0.6},
		},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Enabled || got.Model != "typesafe/jev-latest" || got.BaseURL != "https://gateway.example.com/proxy" || got.APIKey != "gateway-test-key" || got.APIKeyRequired || got.TimeoutMS != 1200 || got.RequestRouteThreshold != 0.9 || got.ReviewRiskThreshold != 0.7 || got.SpecConflictThreshold != 0.6 {
		t.Fatalf("unexpected settings: %+v", got)
	}
}

func TestDecisionsSettingsEnabledOnlyUsesDefaults(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{"enabled": true},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Model != config.DefaultDecisionsModel || got.BaseURL != config.DefaultDecisionsBaseURL || got.APIKey != "" || got.APIKeyRequired != config.DefaultDecisionsAPIKeyRequired || got.TimeoutMS != config.DefaultDecisionsTimeoutMS || got.RequestRouteThreshold != config.DefaultDecisionsRequestRouteThreshold || got.ReviewRiskThreshold != config.DefaultDecisionsReviewRiskThreshold || got.SpecConflictThreshold != config.DefaultDecisionsSpecConflictThreshold {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestDecisionsSettingsReadsAPIKeyFromConfig(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled": true,
			"api_key": "  global-test-key  ",
		},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.APIKey != "global-test-key" {
		t.Fatalf("APIKey = %q, want trimmed configured key", got.APIKey)
	}
}

func TestDecisionsSettingsRejectsNonStringAPIKeyWithoutLeakingValue(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled": true,
			"api_key": map[string]any{"value": "secret-api-key-value"},
		},
	}}
	_, err := cfg.DecisionsSettings()
	if err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(err.Error(), "api_key") {
		t.Fatalf("error %q should name api_key", err)
	}
	if strings.Contains(err.Error(), "secret-api-key-value") {
		t.Fatalf("error must not leak the invalid value: %q", err)
	}
}

func TestDecisionsSettingsModelIDs(t *testing.T) {
	for _, model := range []string{
		"jev-1.16.0",
		"typesafe/jev-latest",
		"typesafe/jev-1.14.0",
		"my-gateway.internal/jev-2.0.1",
	} {
		cfg := &config.UserConfig{Raw: map[string]any{"decisions": map[string]any{
			"enabled": true, "model": model,
		}}}
		got, err := cfg.DecisionsSettings()
		if err != nil {
			t.Fatalf("model %q should be accepted: %v", model, err)
		}
		if got.Model != model {
			t.Fatalf("Model = %q, want %q", got.Model, model)
		}
	}
}

func TestDecisionsSettingsBaseURL(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		want string
	}{
		{"https origin", "https://gateway.example.com", "https://gateway.example.com"},
		{"trailing slash", "https://gateway.example.com/", "https://gateway.example.com"},
		{"path prefix", "https://gateway.example.com/proxy/prefix/", "https://gateway.example.com/proxy/prefix"},
		{"local http and port", "http://127.0.0.1:8080/v1", "http://127.0.0.1:8080/v1"},
		{"full endpoint", "https://gateway.example.com/v1/systemone/", "https://gateway.example.com/v1/systemone"},
		{"surrounding whitespace", "  https://gateway.example.com/prefix  ", "https://gateway.example.com/prefix"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.UserConfig{Raw: map[string]any{"decisions": map[string]any{
				"enabled": true, "base_url": tc.raw,
			}}}
			got, err := cfg.DecisionsSettings()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.BaseURL != tc.want {
				t.Fatalf("BaseURL = %q, want %q", got.BaseURL, tc.want)
			}
		})
	}
}

func TestDecisionsSettingsYAMLDecimalIsAccepted(t *testing.T) {
	tree, err := config.ParseYAMLSubset("decisions:\n  enabled: true\n  thresholds:\n    request_route: 0.80\n    review_risk: 0.75\n    spec_conflict: 0.85\n")
	if err != nil {
		t.Fatal(err)
	}
	got, err := (&config.UserConfig{Raw: tree}).DecisionsSettings()
	if err != nil {
		t.Fatalf("0.80 should be accepted as a number: %v", err)
	}
	if got.RequestRouteThreshold != 0.80 || got.ReviewRiskThreshold != 0.75 || got.SpecConflictThreshold != 0.85 {
		t.Fatalf("thresholds = %+v", got)
	}
}

func TestDecisionsSettingsNewThresholdsDefaultIndependently(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled":    true,
			"thresholds": map[string]any{"request_route": 0.55},
		},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestRouteThreshold != 0.55 || got.ReviewRiskThreshold != config.DefaultDecisionsReviewRiskThreshold || got.SpecConflictThreshold != config.DefaultDecisionsSpecConflictThreshold {
		t.Fatalf("thresholds = %+v", got)
	}
	cfg = &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled":    true,
			"thresholds": map[string]any{"review_risk": 0.66},
		},
	}}
	got, err = cfg.DecisionsSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestRouteThreshold != config.DefaultDecisionsRequestRouteThreshold || got.ReviewRiskThreshold != 0.66 || got.SpecConflictThreshold != config.DefaultDecisionsSpecConflictThreshold {
		t.Fatalf("thresholds = %+v", got)
	}
}

func TestDecisionsSettingsInvalid(t *testing.T) {
	tests := []struct {
		name string
		raw  map[string]any
		want string
	}{
		{"decisions not map", map[string]any{"decisions": "x"}, "decisions"},
		{"enabled not bool", map[string]any{"decisions": map[string]any{"enabled": "true"}}, "enabled"},
		{"model not string", map[string]any{"decisions": map[string]any{"enabled": true, "model": 12}}, "model"},
		{"model alias latest", map[string]any{"decisions": map[string]any{"enabled": true, "model": "jev-latest"}}, "model"},
		{"model alias preview", map[string]any{"decisions": map[string]any{"enabled": true, "model": "jev-preview"}}, "model"},
		{"model missing patch", map[string]any{"decisions": map[string]any{"enabled": true, "model": "jev-1.16"}}, "model"},
		{"model provider alias preview", map[string]any{"decisions": map[string]any{"enabled": true, "model": "typesafe/jev-preview"}}, "model"},
		{"model provider missing name", map[string]any{"decisions": map[string]any{"enabled": true, "model": "typesafe/"}}, "model"},
		{"model empty provider", map[string]any{"decisions": map[string]any{"enabled": true, "model": "/jev-latest"}}, "model"},
		{"model multiple slashes", map[string]any{"decisions": map[string]any{"enabled": true, "model": "a/b/jev-latest"}}, "model"},
		{"model uppercase provider", map[string]any{"decisions": map[string]any{"enabled": true, "model": "TypeSafe/jev-latest"}}, "model"},
		{"base_url not string", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": 42}}, "base_url"},
		{"base_url empty", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": ""}}, "base_url"},
		{"base_url relative", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": "gateway.example.com"}}, "base_url"},
		{"base_url unsupported scheme", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": "ftp://gateway.example.com"}}, "base_url"},
		{"base_url missing host", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": "https:///v1"}}, "base_url"},
		{"base_url credentials", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": "https://user:hunter2@gateway.example.com"}}, "base_url"},
		{"base_url query", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": "https://gateway.example.com/?tenant=secret"}}, "base_url"},
		{"base_url fragment", map[string]any{"decisions": map[string]any{"enabled": true, "base_url": "https://gateway.example.com/#secret"}}, "base_url"},
		{"api_key not string", map[string]any{"decisions": map[string]any{"enabled": true, "api_key": 123}}, "api_key"},
		{"api_key_required not bool", map[string]any{"decisions": map[string]any{"enabled": true, "api_key_required": "false"}}, "api_key_required"},
		{"timeout too low", map[string]any{"decisions": map[string]any{"enabled": true, "timeout_ms": 99}}, "timeout_ms"},
		{"timeout too high", map[string]any{"decisions": map[string]any{"enabled": true, "timeout_ms": 30001}}, "timeout_ms"},
		{"timeout string", map[string]any{"decisions": map[string]any{"enabled": true, "timeout_ms": "3000"}}, "timeout_ms"},
		{"timeout fractional", map[string]any{"decisions": map[string]any{"enabled": true, "timeout_ms": 3000.5}}, "timeout_ms"},
		{"threshold negative", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": -0.01}}}, "thresholds.request_route"},
		{"threshold above one", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": 1.01}}}, "thresholds.request_route"},
		{"threshold not number", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": "abc"}}}, "thresholds.request_route"},
		{"threshold NaN", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": math.NaN()}}}, "thresholds.request_route"},
		{"threshold inf", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": math.Inf(1)}}}, "thresholds.request_route"},
		{"review_risk negative", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": -0.01}}}, "thresholds.review_risk"},
		{"review_risk above one", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": 1.01}}}, "thresholds.review_risk"},
		{"review_risk not number", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": "bad-review"}}}, "thresholds.review_risk"},
		{"review_risk bool", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": true}}}, "thresholds.review_risk"},
		{"review_risk NaN", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": math.NaN()}}}, "thresholds.review_risk"},
		{"spec_conflict negative", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": -0.01}}}, "thresholds.spec_conflict"},
		{"spec_conflict above one", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": 1.01}}}, "thresholds.spec_conflict"},
		{"spec_conflict not number", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": "bad-conflict"}}}, "thresholds.spec_conflict"},
		{"spec_conflict bool", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": false}}}, "thresholds.spec_conflict"},
		{"spec_conflict inf", map[string]any{"decisions": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": math.Inf(1)}}}, "thresholds.spec_conflict"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&config.UserConfig{Raw: tc.raw}).DecisionsSettings()
			if err == nil {
				t.Fatal("want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q should name %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "jev-latest") || strings.Contains(err.Error(), "abc") || strings.Contains(err.Error(), "30001") || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "hunter2") {
				t.Fatalf("error must not leak the invalid value: %q", err)
			}
		})
	}
}

func TestDecisionsSettingsDisabledIgnoresInvalidRest(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled": false, "model": "jev-latest", "base_url": "not a url", "timeout_ms": -1,
			"api_key": map[string]any{"value": "ignored"}, "api_key_required": "no",
			"thresholds": map[string]any{"request_route": "bad", "review_risk": true, "spec_conflict": -1},
		},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatalf("disabled block must not fail: %v", err)
	}
	if got.Enabled {
		t.Fatal("enabled should be false")
	}
}

func TestDecisionsSettingsAcceptBoundaryNumbers(t *testing.T) {
	for _, key := range []string{"request_route", "review_risk", "spec_conflict"} {
		for _, raw := range []any{0, 1, float64(0), float64(1), "0", "1"} {
			cfg := &config.UserConfig{Raw: map[string]any{"decisions": map[string]any{
				"enabled": true, "thresholds": map[string]any{key: raw},
			}}}
			if _, err := cfg.DecisionsSettings(); err != nil {
				t.Fatalf("threshold %s=%#v should be accepted: %v", key, raw, err)
			}
		}
	}
	for _, raw := range []any{100, 30000, int64(100), float64(30000)} {
		cfg := &config.UserConfig{Raw: map[string]any{"decisions": map[string]any{
			"enabled": true, "timeout_ms": raw,
		}}}
		if _, err := cfg.DecisionsSettings(); err != nil {
			t.Fatalf("timeout %#v should be accepted: %v", raw, err)
		}
	}
}

func TestDecisionsSettingsRejectsUnknownKeysOnlyWhenEnabled(t *testing.T) {
	const secret = "sk-not-a-config-value"
	tests := []struct {
		name  string
		raw   map[string]any
		field string
	}{
		{"block key", map[string]any{"decisions": map[string]any{"enabled": true, "api_keys": secret}}, "api_keys"},
		{"threshold key", map[string]any{"decisions": map[string]any{
			"enabled": true, "thresholds": map[string]any{"review_risks": 0.5},
		}}, "thresholds.review_risks"},
		{"lowest unknown key wins", map[string]any{"decisions": map[string]any{"enabled": true, "zzz": 1, "aaa": 2}}, "aaa"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&config.UserConfig{Raw: tc.raw}).DecisionsSettings()
			cfgErr, ok := errors.AsType[*config.DecisionsConfigError](err)
			if !ok {
				t.Fatalf("want *DecisionsConfigError, got %T: %v", err, err)
			}
			if cfgErr.Field != tc.field {
				t.Fatalf("Field = %q, want %q", cfgErr.Field, tc.field)
			}
			if !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("error %q should name %q", err, tc.field)
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "0.5") {
				t.Fatalf("error must not leak the unknown key's value: %q", err)
			}
		})
	}
	// 未启用时不解析其余字段：未知键与不合法的值都不报错。
	cfg := &config.UserConfig{Raw: map[string]any{"decisions": map[string]any{
		"enabled": false, "api_keys": secret, "thresholds": map[string]any{"review_risks": "bad"},
	}}}
	got, err := cfg.DecisionsSettings()
	if err != nil || got.Enabled {
		t.Fatalf("disabled block must ignore unknown keys: enabled=%t err=%v", got.Enabled, err)
	}
}

func TestDecisionsConfigDiagnosisNamesWithoutValues(t *testing.T) {
	cfgErr := &config.DecisionsConfigError{Field: "thresholds.review_risks", Problem: "不是支持的阈值项"}
	if got := config.DecisionsConfigDiagnosis(fmt.Errorf("wrap: %w", cfgErr)); got != "decisions.thresholds.review_risks 无效：不是支持的阈值项" {
		t.Fatalf("config error diagnosis = %q", got)
	}
	if got := (&config.DecisionsConfigError{Field: config.DecisionsConfigKey, Problem: "必须是映射"}).Error(); got != "decisions 无效：必须是映射" {
		t.Fatalf("block-level error = %q", got)
	}

	home := isolateUserHome(t)
	path := filepath.Join(home, ".specrune", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"tag echoes the line": "decisions:\n  enabled: true\n  api_key: !!str sk-live-secret-value\n",
		"not a mapping item":  "decisions:\n  enabled: true\n  api_key sk-live-secret-value\n",
		"unexpected indent":   "decisions:\n  enabled: true\n    model: some-model\n",
		"top level is a list": "- decisions\n",
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := config.LoadUserConfig()
			if err == nil {
				t.Fatal("want parse error")
			}
			diag := config.DecisionsConfigDiagnosis(err)
			if strings.Contains(diag, "sk-live-secret-value") {
				t.Fatalf("diagnosis echoes a config value: %q", diag)
			}
			if !strings.Contains(diag, "用户配置") {
				t.Fatalf("diagnosis should name the user config: %q", diag)
			}
			if strings.ContainsAny(diag, "\n") {
				t.Fatalf("diagnosis must be one line: %q", diag)
			}
			if !strings.HasPrefix(content, "- ") && !strings.Contains(diag, "第 3 行") {
				t.Fatalf("syntax diagnosis should carry the line number: %q", diag)
			}
		})
	}
}
