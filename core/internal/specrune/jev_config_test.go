package specrune

import (
	"math"
	"strings"
	"testing"
)

func TestJevSettingsDefaults(t *testing.T) {
	var nilConfig *UserConfig
	for name, cfg := range map[string]*UserConfig{
		"nil":    nilConfig,
		"empty":  {Raw: map[string]any{}},
		"absent": {Raw: map[string]any{"other": map[string]any{"x": true}}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := cfg.JevSettings()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Enabled {
				t.Fatal("enabled should default to false")
			}
			if got.Model != DefaultJevModel || got.BaseURL != DefaultJevBaseURL || got.APIKey != "" || got.APIKeyRequired != DefaultJevAPIKeyRequired || got.TimeoutMS != DefaultJevTimeoutMS || got.RequestRouteThreshold != DefaultJevRequestRouteThreshold || got.ReviewRiskThreshold != DefaultJevReviewRiskThreshold || got.SpecConflictThreshold != DefaultJevSpecConflictThreshold {
				t.Fatalf("unexpected defaults: %+v", got)
			}
		})
	}
}

func TestJevSettingsExplicit(t *testing.T) {
	cfg := &UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"jev": map[string]any{
				"enabled":          true,
				"model":            "typesafe/jev-latest",
				"base_url":         "https://gateway.example.com/jev/",
				"api_key":          "  gateway-test-key  ",
				"api_key_required": false,
				"timeout_ms":       1200,
				"thresholds":       map[string]any{"request_route": 0.9, "review_risk": 0.7, "spec_conflict": 0.6},
			},
		},
	}}
	got, err := cfg.JevSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Enabled || got.Model != "typesafe/jev-latest" || got.BaseURL != "https://gateway.example.com/jev" || got.APIKey != "gateway-test-key" || got.APIKeyRequired || got.TimeoutMS != 1200 || got.RequestRouteThreshold != 0.9 || got.ReviewRiskThreshold != 0.7 || got.SpecConflictThreshold != 0.6 {
		t.Fatalf("unexpected settings: %+v", got)
	}
}

func TestJevSettingsEnabledOnlyUsesDefaults(t *testing.T) {
	cfg := &UserConfig{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{"enabled": true}},
	}}
	got, err := cfg.JevSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Model != DefaultJevModel || got.BaseURL != DefaultJevBaseURL || got.APIKey != "" || got.APIKeyRequired != DefaultJevAPIKeyRequired || got.TimeoutMS != DefaultJevTimeoutMS || got.RequestRouteThreshold != DefaultJevRequestRouteThreshold || got.ReviewRiskThreshold != DefaultJevReviewRiskThreshold || got.SpecConflictThreshold != DefaultJevSpecConflictThreshold {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestJevSettingsReadsAPIKeyFromConfig(t *testing.T) {
	cfg := &UserConfig{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{
			"enabled": true,
			"api_key": "  global-test-key  ",
		}},
	}}
	got, err := cfg.JevSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.APIKey != "global-test-key" {
		t.Fatalf("APIKey = %q, want trimmed configured key", got.APIKey)
	}
}

func TestJevSettingsRejectsNonStringAPIKeyWithoutLeakingValue(t *testing.T) {
	cfg := &UserConfig{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{
			"enabled": true,
			"api_key": map[string]any{"value": "secret-api-key-value"},
		}},
	}}
	_, err := cfg.JevSettings()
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

func TestJevSettingsModelIDs(t *testing.T) {
	for _, model := range []string{
		"jev-1.16.0",
		"typesafe/jev-latest",
		"typesafe/jev-1.14.0",
		"my-gateway.internal/jev-2.0.1",
	} {
		cfg := &UserConfig{Raw: map[string]any{"decisions": map[string]any{"jev": map[string]any{
			"enabled": true, "model": model,
		}}}}
		got, err := cfg.JevSettings()
		if err != nil {
			t.Fatalf("model %q should be accepted: %v", model, err)
		}
		if got.Model != model {
			t.Fatalf("Model = %q, want %q", got.Model, model)
		}
	}
}

func TestJevSettingsBaseURL(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		want string
	}{
		{"https origin", "https://gateway.example.com", "https://gateway.example.com"},
		{"trailing slash", "https://gateway.example.com/", "https://gateway.example.com"},
		{"path prefix", "https://gateway.example.com/proxy/jev/", "https://gateway.example.com/proxy/jev"},
		{"local http and port", "http://127.0.0.1:8080/v1", "http://127.0.0.1:8080/v1"},
		{"full endpoint", "https://gateway.example.com/v1/systemone/", "https://gateway.example.com/v1/systemone"},
		{"surrounding whitespace", "  https://gateway.example.com/prefix  ", "https://gateway.example.com/prefix"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &UserConfig{Raw: map[string]any{"decisions": map[string]any{"jev": map[string]any{
				"enabled": true, "base_url": tc.raw,
			}}}}
			got, err := cfg.JevSettings()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.BaseURL != tc.want {
				t.Fatalf("BaseURL = %q, want %q", got.BaseURL, tc.want)
			}
		})
	}
}

func TestJevSettingsYAMLDecimalIsAccepted(t *testing.T) {
	tree, err := ParseYAMLSubset("decisions:\n  jev:\n    enabled: true\n    thresholds:\n      request_route: 0.80\n      review_risk: 0.75\n      spec_conflict: 0.85\n")
	if err != nil {
		t.Fatal(err)
	}
	got, err := (&UserConfig{Raw: tree}).JevSettings()
	if err != nil {
		t.Fatalf("0.80 should be accepted as a number: %v", err)
	}
	if got.RequestRouteThreshold != 0.80 || got.ReviewRiskThreshold != 0.75 || got.SpecConflictThreshold != 0.85 {
		t.Fatalf("thresholds = %+v", got)
	}
}

func TestJevSettingsNewThresholdsDefaultIndependently(t *testing.T) {
	cfg := &UserConfig{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{
			"enabled":    true,
			"thresholds": map[string]any{"request_route": 0.55},
		}},
	}}
	got, err := cfg.JevSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestRouteThreshold != 0.55 || got.ReviewRiskThreshold != DefaultJevReviewRiskThreshold || got.SpecConflictThreshold != DefaultJevSpecConflictThreshold {
		t.Fatalf("thresholds = %+v", got)
	}
	cfg = &UserConfig{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{
			"enabled":    true,
			"thresholds": map[string]any{"review_risk": 0.66},
		}},
	}}
	got, err = cfg.JevSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestRouteThreshold != DefaultJevRequestRouteThreshold || got.ReviewRiskThreshold != 0.66 || got.SpecConflictThreshold != DefaultJevSpecConflictThreshold {
		t.Fatalf("thresholds = %+v", got)
	}
}

func TestJevSettingsInvalid(t *testing.T) {
	tests := []struct {
		name string
		raw  map[string]any
		want string
	}{
		{"decisions not map", map[string]any{"decisions": "x"}, "decisions"},
		{"jev not map", map[string]any{"decisions": map[string]any{"jev": "x"}}, "decisions.jev"},
		{"enabled not bool", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": "true"}}}, "enabled"},
		{"model not string", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": 12}}}, "model"},
		{"model alias latest", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "jev-latest"}}}, "model"},
		{"model alias preview", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "jev-preview"}}}, "model"},
		{"model missing patch", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "jev-1.16"}}}, "model"},
		{"model provider alias preview", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "typesafe/jev-preview"}}}, "model"},
		{"model provider missing name", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "typesafe/"}}}, "model"},
		{"model empty provider", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "/jev-latest"}}}, "model"},
		{"model multiple slashes", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "a/b/jev-latest"}}}, "model"},
		{"model uppercase provider", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "model": "TypeSafe/jev-latest"}}}, "model"},
		{"base_url not string", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": 42}}}, "base_url"},
		{"base_url empty", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": ""}}}, "base_url"},
		{"base_url relative", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": "gateway.example.com"}}}, "base_url"},
		{"base_url unsupported scheme", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": "ftp://gateway.example.com"}}}, "base_url"},
		{"base_url missing host", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": "https:///v1"}}}, "base_url"},
		{"base_url credentials", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": "https://user:hunter2@gateway.example.com"}}}, "base_url"},
		{"base_url query", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": "https://gateway.example.com/?tenant=secret"}}}, "base_url"},
		{"base_url fragment", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "base_url": "https://gateway.example.com/#secret"}}}, "base_url"},
		{"api_key not string", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "api_key": 123}}}, "api_key"},
		{"api_key_required not bool", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "api_key_required": "false"}}}, "api_key_required"},
		{"timeout too low", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": 99}}}, "timeout_ms"},
		{"timeout too high", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": 30001}}}, "timeout_ms"},
		{"timeout string", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": "3000"}}}, "timeout_ms"},
		{"timeout fractional", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": 3000.5}}}, "timeout_ms"},
		{"threshold negative", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": -0.01}}}}, "thresholds.request_route"},
		{"threshold above one", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": 1.01}}}}, "thresholds.request_route"},
		{"threshold not number", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": "abc"}}}}, "thresholds.request_route"},
		{"threshold NaN", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": math.NaN()}}}}, "thresholds.request_route"},
		{"threshold inf", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": math.Inf(1)}}}}, "thresholds.request_route"},
		{"review_risk negative", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": -0.01}}}}, "thresholds.review_risk"},
		{"review_risk above one", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": 1.01}}}}, "thresholds.review_risk"},
		{"review_risk not number", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": "bad-review"}}}}, "thresholds.review_risk"},
		{"review_risk bool", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": true}}}}, "thresholds.review_risk"},
		{"review_risk NaN", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"review_risk": math.NaN()}}}}, "thresholds.review_risk"},
		{"spec_conflict negative", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": -0.01}}}}, "thresholds.spec_conflict"},
		{"spec_conflict above one", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": 1.01}}}}, "thresholds.spec_conflict"},
		{"spec_conflict not number", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": "bad-conflict"}}}}, "thresholds.spec_conflict"},
		{"spec_conflict bool", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": false}}}}, "thresholds.spec_conflict"},
		{"spec_conflict inf", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"spec_conflict": math.Inf(1)}}}}, "thresholds.spec_conflict"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&UserConfig{Raw: tc.raw}).JevSettings()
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

func TestJevSettingsDisabledIgnoresInvalidRest(t *testing.T) {
	cfg := &UserConfig{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{
			"enabled": false, "model": "jev-latest", "base_url": "not a url", "timeout_ms": -1,
			"api_key": map[string]any{"value": "ignored"}, "api_key_required": "no",
			"thresholds": map[string]any{"request_route": "bad", "review_risk": true, "spec_conflict": -1},
		}},
	}}
	got, err := cfg.JevSettings()
	if err != nil {
		t.Fatalf("disabled block must not fail: %v", err)
	}
	if got.Enabled {
		t.Fatal("enabled should be false")
	}
}

func TestJevSettingsAcceptBoundaryNumbers(t *testing.T) {
	for _, key := range []string{"request_route", "review_risk", "spec_conflict"} {
		for _, raw := range []any{0, 1, float64(0), float64(1), "0", "1"} {
			cfg := &UserConfig{Raw: map[string]any{"decisions": map[string]any{"jev": map[string]any{
				"enabled": true, "thresholds": map[string]any{key: raw},
			}}}}
			if _, err := cfg.JevSettings(); err != nil {
				t.Fatalf("threshold %s=%#v should be accepted: %v", key, raw, err)
			}
		}
	}
	for _, raw := range []any{100, 30000, int64(100), float64(30000)} {
		cfg := &UserConfig{Raw: map[string]any{"decisions": map[string]any{"jev": map[string]any{
			"enabled": true, "timeout_ms": raw,
		}}}}
		if _, err := cfg.JevSettings(); err != nil {
			t.Fatalf("timeout %#v should be accepted: %v", raw, err)
		}
	}
}
