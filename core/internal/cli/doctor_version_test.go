package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// TestDoctorReportsProjectVersionSkew 锁死 doctor 的版本差报告：
// 当前 CLI 与项目 .specrune/.version 不一致时要进 warnings，并且 --json
// 的 projectVersion 与实际文件一致。开发构建（-dev）不参与比较。
func TestDoctorReportsProjectVersionSkew(t *testing.T) {
	root, app := initProject(t)
	versionPath := filepath.Join(root, specrune.DirWorkflow, specrune.FileVersion)
	if err := os.WriteFile(versionPath, []byte("0.8.0"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Version = "0.8.4"

	var out, stderr strings.Builder
	app.Stdout = &out
	app.Stderr = &stderr
	app.Run([]string{"doctor", "--json"})

	var payload struct {
		ProjectVersion string   `json:"projectVersion"`
		Version        string   `json:"version"`
		Warnings       []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
		t.Fatalf("--json 输出无法解析: %v\n%s", err, out.String())
	}
	if payload.ProjectVersion != "0.8.0" {
		t.Fatalf("projectVersion = %q, want 0.8.0", payload.ProjectVersion)
	}
	if payload.Version != "0.8.4" {
		t.Fatalf("version = %q, want 0.8.4", payload.Version)
	}
	if !strings.Contains(strings.Join(payload.Warnings, "\n"), "不一致") {
		t.Fatalf("warnings 未报告版本差: %v", payload.Warnings)
	}
}

// TestDoctorSkipsPlaceholderVersionSkew 锁定开发构建不因占位符版本刷警告。
func TestDoctorSkipsPlaceholderVersionSkew(t *testing.T) {
	root, app := initProject(t)
	versionPath := filepath.Join(root, specrune.DirWorkflow, specrune.FileVersion)
	if err := os.WriteFile(versionPath, []byte("0.8.0"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Version = "0.1.0-dev"

	var out, stderr strings.Builder
	app.Stdout = &out
	app.Stderr = &stderr
	app.Run([]string{"doctor", "--json"})

	var payload struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
		t.Fatalf("--json 输出无法解析: %v\n%s", err, out.String())
	}
	if strings.Contains(strings.Join(payload.Warnings, "\n"), "与当前 CLI") {
		t.Fatalf("开发构建不应报告版本差: %v", payload.Warnings)
	}
}
