package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateUserHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestLoadUserConfigReadsHomeJevSettings(t *testing.T) {
	home := isolateUserHome(t)
	path := filepath.Join(home, ".specrune", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "decisions:\n  jev:\n    enabled: true\n    model: typesafe/jev-latest\n    base_url: http://127.0.0.1:3425/v1\n    api_key: global-file-test-key\n    api_key_required: false\n    thresholds:\n      review_finding: 0.65\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gotPath, err := UserConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != path {
		t.Fatalf("UserConfigPath() = %q, want %q", gotPath, path)
	}
	cfg, err := LoadUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.JevSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Enabled || settings.Model != "typesafe/jev-latest" || settings.APIKey != "global-file-test-key" || settings.APIKeyRequired ||
		settings.ReviewFindingThreshold != 0.65 || settings.RequestRouteThreshold != DefaultJevRequestRouteThreshold {
		t.Fatalf("unexpected settings: %+v", settings)
	}
}

func TestLoadUserConfigMissingUsesDisabledDefaults(t *testing.T) {
	isolateUserHome(t)
	cfg, err := LoadUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.JevSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Enabled || settings.Model != DefaultJevModel || settings.BaseURL != DefaultJevBaseURL {
		t.Fatalf("unexpected defaults: %+v", settings)
	}
}

func TestLoadUserConfigRejectsMalformedYAML(t *testing.T) {
	home := isolateUserHome(t)
	dir := filepath.Join(home, ".specrune")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("decisions:\n  jev: &broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadUserConfig()
	if err == nil {
		t.Fatal("want parse error")
	}
	if !strings.Contains(err.Error(), "用户配置") {
		t.Fatalf("error should identify user config: %v", err)
	}
}
