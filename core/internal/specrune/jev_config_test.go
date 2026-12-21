package specrune

import (
	"math"
	"strings"
	"testing"
)

func TestJevSettingsDefaults(t *testing.T) {
	var nilConfig *Config
	for name, cfg := range map[string]*Config{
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
			if got.Model != DefaultJevModel || got.TimeoutMS != DefaultJevTimeoutMS || got.RequestRouteThreshold != DefaultJevRequestRouteThreshold {
				t.Fatalf("unexpected defaults: %+v", got)
			}
		})
	}
}

func TestJevSettingsExplicit(t *testing.T) {
	cfg := &Config{Raw: map[string]any{
		"decisions": map[string]any{
			"jev": map[string]any{
				"enabled":    true,
				"model":      "jev-1.17.0",
				"timeout_ms": 1200,
				"thresholds": map[string]any{"request_route": 0.9},
			},
		},
	}}
	got, err := cfg.JevSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Enabled || got.Model != "jev-1.17.0" || got.TimeoutMS != 1200 || got.RequestRouteThreshold != 0.9 {
		t.Fatalf("unexpected settings: %+v", got)
	}
}

func TestJevSettingsEnabledOnlyUsesDefaults(t *testing.T) {
	cfg := &Config{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{"enabled": true}},
	}}
	got, err := cfg.JevSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Model != DefaultJevModel || got.TimeoutMS != DefaultJevTimeoutMS || got.RequestRouteThreshold != DefaultJevRequestRouteThreshold {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestJevSettingsYAMLDecimalIsAccepted(t *testing.T) {
	tree, err := ParseYAMLSubset("decisions:\n  jev:\n    enabled: true\n    thresholds:\n      request_route: 0.80\n")
	if err != nil {
		t.Fatal(err)
	}
	got, err := (&Config{Raw: tree}).JevSettings()
	if err != nil {
		t.Fatalf("0.80 should be accepted as a number: %v", err)
	}
	if got.RequestRouteThreshold != 0.80 {
		t.Fatalf("threshold = %v", got.RequestRouteThreshold)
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
		{"timeout too low", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": 99}}}, "timeout_ms"},
		{"timeout too high", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": 30001}}}, "timeout_ms"},
		{"timeout string", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": "3000"}}}, "timeout_ms"},
		{"timeout fractional", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "timeout_ms": 3000.5}}}, "timeout_ms"},
		{"threshold negative", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": -0.01}}}}, "thresholds.request_route"},
		{"threshold above one", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": 1.01}}}}, "thresholds.request_route"},
		{"threshold not number", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": "abc"}}}}, "thresholds.request_route"},
		{"threshold NaN", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": math.NaN()}}}}, "thresholds.request_route"},
		{"threshold inf", map[string]any{"decisions": map[string]any{"jev": map[string]any{"enabled": true, "thresholds": map[string]any{"request_route": math.Inf(1)}}}}, "thresholds.request_route"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&Config{Raw: tc.raw}).JevSettings()
			if err == nil {
				t.Fatal("want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q should name %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "jev-latest") || strings.Contains(err.Error(), "abc") || strings.Contains(err.Error(), "30001") {
				t.Fatalf("error must not leak the invalid value: %q", err)
			}
		})
	}
}

func TestJevSettingsDisabledIgnoresInvalidRest(t *testing.T) {
	cfg := &Config{Raw: map[string]any{
		"decisions": map[string]any{"jev": map[string]any{
			"enabled": false, "model": "jev-latest", "timeout_ms": -1,
			"thresholds": map[string]any{"request_route": "bad"},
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
	for _, raw := range []any{0, 1, float64(0), float64(1), "0", "1"} {
		cfg := &Config{Raw: map[string]any{"decisions": map[string]any{"jev": map[string]any{
			"enabled": true, "thresholds": map[string]any{"request_route": raw},
		}}}}
		if _, err := cfg.JevSettings(); err != nil {
			t.Fatalf("threshold %#v should be accepted: %v", raw, err)
		}
	}
	for _, raw := range []any{100, 30000, int64(100), float64(30000)} {
		cfg := &Config{Raw: map[string]any{"decisions": map[string]any{"jev": map[string]any{
			"enabled": true, "timeout_ms": raw,
		}}}}
		if _, err := cfg.JevSettings(); err != nil {
			t.Fatalf("timeout %#v should be accepted: %v", raw, err)
		}
	}
}
