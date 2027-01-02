package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/config"
)

func isolateUserHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	return home
}

func expectedUserConfigPath(t *testing.T) string {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "specrune", "config.yaml")
}

func TestLoadUserConfigReadsHomeDecisionsSettings(t *testing.T) {
	home := isolateUserHome(t)
	path := expectedUserConfigPath(t)
	if strings.HasPrefix(path, filepath.Join(home, ".specrune")) {
		t.Fatalf("user config should leave ~/.specrune: %q", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "decisions:\n  enabled: true\n  model: typesafe/jev-latest\n  base_url: http://127.0.0.1:3425/v1\n  api_key: global-file-test-key\n  api_key_required: false\n  thresholds:\n    review_finding: 0.65\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gotPath, err := config.UserConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != path {
		t.Fatalf("UserConfigPath() = %q, want %q", gotPath, path)
	}
	cfg, err := config.LoadUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Enabled || settings.Model != "typesafe/jev-latest" || settings.APIKey != "global-file-test-key" || settings.APIKeyRequired ||
		settings.ReviewFindingThreshold != 0.65 || settings.RequestRouteThreshold != config.DefaultDecisionsRequestRouteThreshold {
		t.Fatalf("unexpected settings: %+v", settings)
	}
}

func TestLoadUserConfigMissingUsesDisabledDefaults(t *testing.T) {
	isolateUserHome(t)
	cfg, err := config.LoadUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Enabled || settings.Model != config.DefaultDecisionsModel || settings.BaseURL != config.DefaultDecisionsBaseURL {
		t.Fatalf("unexpected defaults: %+v", settings)
	}
}

func TestLoadUserConfigRejectsMalformedYAML(t *testing.T) {
	isolateUserHome(t)
	dir := filepath.Dir(expectedUserConfigPath(t))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("decisions:\n  api_key: &broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadUserConfig()
	if err == nil {
		t.Fatal("want parse error")
	}
	if !strings.Contains(err.Error(), "用户配置") {
		t.Fatalf("error should identify user config: %v", err)
	}
}

// TestLoadUserConfigErrorCarriesNoConfigValue：用户级配置的错误对象会被调用方记录或再包装，
// 所以它自己就不能带配置值——解析器给项目级配置的语法错误带着出错原文行，到这里只能留下
// 行号与问题。解析器能报的四种语法错误各一例（出错行上放着密钥标记），外加顶层不是映射
// 与读取失败。
func TestLoadUserConfigErrorCarriesNoConfigValue(t *testing.T) {
	const secret = "SUPERSECRET-api-key"
	cases := []struct {
		name    string
		content string
		want    string // 错误文本必须带上的定位：行号加问题
	}{
		{"anchor alias tag", "decisions:\n  enabled: true\n  api_key: !!str " + secret + "\n", "第 3 行用了不支持的 YAML 形态（锚点/别名/标签）"},
		{"not a mapping item", "decisions:\n  enabled: true\n  api_key " + secret + "\n", "第 3 行不是合法映射项"},
		{"inconsistent sequence indent", "decisions:\n  thresholds:\n    - " + secret + "\n     - x\n", "第 4 行缩进不一致"},
		{"unexpected deeper indent", "decisions:\n  enabled: true\n    api_key: " + secret + "\n", "第 3 行缩进意外加深（期望 2，实际 4）"},
		{"top level is a list", "- " + secret + "\n", "顶层结构必须是映射"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateUserHome(t)
			path := expectedUserConfigPath(t)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := config.LoadUserConfig()
			if err == nil {
				t.Fatal("want parse error")
			}
			msg := err.Error()
			if strings.Contains(msg, secret) {
				t.Fatalf("error object echoes a config value: %q", msg)
			}
			if !strings.Contains(msg, path) || !strings.Contains(msg, tc.want) {
				t.Fatalf("error should carry the path and %q: %q", tc.want, msg)
			}
		})
	}
	t.Run("read failure", func(t *testing.T) {
		isolateUserHome(t)
		path := expectedUserConfigPath(t)
		// 用目录占住配置文件的位置：读它必然失败。
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := config.LoadUserConfig()
		if err == nil {
			t.Fatal("want read error")
		}
		if got := err.Error(); !strings.HasPrefix(got, "读取用户配置 "+path+" 失败: ") {
			t.Fatalf("read error should carry the path: %q", got)
		}
	})
}

func TestLoadUserConfigFallsBackToLegacyHomePath(t *testing.T) {
	home := isolateUserHome(t)
	path := filepath.Join(home, ".specrune", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("decisions:\n  enabled: true\n  api_key: legacy-key\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Enabled || settings.APIKey != "legacy-key" {
		t.Fatalf("legacy config not loaded: %+v", settings)
	}
}

func TestLoadUserConfigPrefersConfigDirOverLegacy(t *testing.T) {
	home := isolateUserHome(t)
	legacy := filepath.Join(home, ".specrune", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("decisions:\n  enabled: true\n  api_key: legacy-key\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	current := expectedUserConfigPath(t)
	if err := os.MkdirAll(filepath.Dir(current), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(current, []byte("decisions:\n  enabled: true\n  api_key: current-key\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.DecisionsSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.APIKey != "current-key" {
		t.Fatalf("current config should win over legacy: %+v", settings)
	}
}
