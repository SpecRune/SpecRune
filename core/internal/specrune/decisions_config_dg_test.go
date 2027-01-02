package specrune

import (
	"math"
	"strings"
	"testing"

	"specrune/internal/config"
)

func TestDecisionsSettingsReviewFindingAndAcceptanceThresholds(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled": true,
			"thresholds": map[string]any{
				"review_finding":           0.65,
				"acceptance_verifiability": 0.72,
			},
		},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ReviewFindingThreshold != 0.65 || got.AcceptanceVerifiabilityThreshold != 0.72 {
		t.Fatalf("new thresholds = %+v", got)
	}
	if got.RequestRouteThreshold != config.DefaultDecisionsRequestRouteThreshold ||
		got.ReviewRiskThreshold != config.DefaultDecisionsReviewRiskThreshold ||
		got.SpecConflictThreshold != config.DefaultDecisionsSpecConflictThreshold {
		t.Fatalf("existing thresholds changed: %+v", got)
	}
}

func TestDecisionsSettingsReviewFindingAndAcceptanceThresholdsDefaultIndependently(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled":    true,
			"thresholds": map[string]any{"request_route": 0.5},
		},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.ReviewFindingThreshold != config.DefaultDecisionsReviewFindingThreshold ||
		got.AcceptanceVerifiabilityThreshold != config.DefaultDecisionsAcceptanceVerifiabilityThreshold {
		t.Fatalf("new thresholds should default independently: %+v", got)
	}
}

func TestDecisionsSettingsReviewFindingAndAcceptanceThresholdsInvalid(t *testing.T) {
	tests := []struct {
		key  string
		raw  any
		leak string
	}{
		{"review_finding", -0.01, "-0.01"},
		{"review_finding", 1.01, "1.01"},
		{"review_finding", "bad-finding-threshold", "bad-finding-threshold"},
		{"review_finding", true, "true"},
		{"review_finding", math.NaN(), "NaN"},
		{"acceptance_verifiability", -0.01, "-0.01"},
		{"acceptance_verifiability", 1.01, "1.01"},
		{"acceptance_verifiability", "bad-acceptance-threshold", "bad-acceptance-threshold"},
		{"acceptance_verifiability", false, "false"},
		{"acceptance_verifiability", math.Inf(1), "Inf"},
	}
	for _, tc := range tests {
		t.Run(tc.key+"="+tc.leak, func(t *testing.T) {
			cfg := &config.UserConfig{Raw: map[string]any{
				"decisions": map[string]any{
					"enabled":    true,
					"thresholds": map[string]any{tc.key: tc.raw},
				},
			}}
			_, err := cfg.DecisionsSettings()
			if err == nil {
				t.Fatal("want error")
			}
			wantField := "thresholds." + tc.key
			if !strings.Contains(err.Error(), wantField) {
				t.Fatalf("error %q should name %q", err, wantField)
			}
			if strings.Contains(err.Error(), tc.leak) {
				t.Fatalf("error must not leak invalid value %q: %q", tc.leak, err)
			}
		})
	}
}

func TestDecisionsSettingsReviewFindingAndAcceptanceThresholdsDisabled(t *testing.T) {
	cfg := &config.UserConfig{Raw: map[string]any{
		"decisions": map[string]any{
			"enabled":    false,
			"thresholds": map[string]any{"review_finding": "bad", "acceptance_verifiability": -1},
		},
	}}
	got, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatalf("disabled block must ignore invalid new thresholds: %v", err)
	}
	if got.Enabled {
		t.Fatal("enabled should be false")
	}
}

func TestDecisionsSettingsReviewFindingAndAcceptanceThresholdsBoundaries(t *testing.T) {
	for _, key := range []string{"review_finding", "acceptance_verifiability"} {
		for _, raw := range []any{0, 1, float64(0), float64(1), "0", "1"} {
			cfg := &config.UserConfig{Raw: map[string]any{
				"decisions": map[string]any{
					"enabled":    true,
					"thresholds": map[string]any{key: raw},
				},
			}}
			if _, err := cfg.DecisionsSettings(); err != nil {
				t.Fatalf("threshold %s=%#v should be accepted: %v", key, raw, err)
			}
		}
	}
}
