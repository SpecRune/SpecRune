package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"specrune/internal/specrune"
	"specrune/internal/specrune/codexplatform"
)

func markCLICodexPluginManaged(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, specrune.DirWorkflow, ".state", "plugins", "codex.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"protocol":1,"version":"test","files":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorCodexCLIExitCodeAndReadOnly(t *testing.T) {
	for _, tc := range []struct {
		name, raw, want string
		missingPATH     bool
		code            int
	}{
		{"healthy", codexplatform.HooksJSON(), "仅静态检查", false, 0},
		{"matcher-warning", strings.ReplaceAll(codexplatform.HooksJSON(), "^specrune_(implement|check|research)$", ".*"), "模板漂移", false, 0},
		{"missing-file", "", "文件缺失", false, 1},
		{"bad-json", "{", "合法 JSON 对象", false, 1},
		{"bad-handler", strings.ReplaceAll(codexplatform.HooksJSON(), `"type": "command"`, `"type": "prompt"`), "type 必须是 command", false, 1},
		{"missing-path", codexplatform.HooksJSON(), "当前 PATH 找不到可执行的 specrune", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, bin := t.TempDir(), t.TempDir()
			// 这些用例测当前安装的静态预检；标记为插件管理，避免 doctor 把
			// 同一份 hooks 当成旧 CLI 落位再报一条 legacy。
			markCLICodexPluginManaged(t, root)
			// No tasks directory: CLI must still expose installation diagnostics.
			if err := specrune.SaveHashes(root, specrune.TemplateHashes{codexplatform.HooksPath: "installed"}); err != nil {
				t.Fatal(err)
			}
			hookPath := filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath))
			if tc.raw != "" {
				if err := os.MkdirAll(filepath.Dir(hookPath), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(hookPath, []byte(tc.raw), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			marker := filepath.Join(bin, "executed")
			t.Setenv("SPECRUNE_DOCTOR_TEST_MARKER", marker)
			if !tc.missingPATH {
				name, body := "specrune", "#!/bin/sh\nprintf executed > \"$SPECRUNE_DOCTOR_TEST_MARKER\"\n"
				if runtime.GOOS == "windows" {
					name, body = "specrune.cmd", "@echo executed > \"%SPECRUNE_DOCTOR_TEST_MARKER%\"\r\n"
					t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
				}
				if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin)
			before := map[string]os.FileInfo{}
			contents := map[string]string{}
			for _, path := range []string{hookPath, specrune.HashesPath(root)} {
				info, err := os.Stat(path)
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				before[path], contents[path] = info, string(raw)
			}
			for _, fix := range []bool{false, true} {
				var textOutput string
				for _, asJSON := range []bool{false, true} {
					var out, stderr strings.Builder
					app := &App{Cwd: root, Stdout: &out, Stderr: &stderr, Stdin: strings.NewReader("")}
					args := []string{"doctor"}
					if fix {
						args = append(args, "--fix")
					}
					if asJSON {
						args = append(args, "--json")
					}
					if code := app.Run(args); code != tc.code || !strings.Contains(out.String(), tc.want) {
						t.Fatalf("%v: code=%d want=%d; stdout=%s stderr=%s", args, code, tc.code, out.String(), stderr.String())
					}
					if !asJSON {
						textOutput = out.String()
						continue
					}
					var payload struct {
						OK                      bool `json:"ok"`
						Errors, Warnings, Fixed []string
					}
					if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
						t.Fatal(err)
					}
					if payload.OK != (tc.code == 0) || len(payload.Fixed) != 0 || len(payload.Warnings) == 0 {
						t.Fatalf("wrong JSON result: %+v", payload)
					}
					for _, diagnostic := range append(payload.Errors, payload.Warnings...) {
						if !strings.Contains(textOutput, diagnostic) {
							t.Fatalf("text/JSON diagnostics differ: missing %q in %s", diagnostic, textOutput)
						}
					}
				}
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("doctor executed the sentinel: %v", err)
			}
			for path, original := range before {
				raw, err := os.ReadFile(path)
				if err != nil || string(raw) != contents[path] {
					t.Fatalf("doctor changed %s: %v", path, err)
				}
				info, err := os.Stat(path)
				if err != nil || !info.ModTime().Equal(original.ModTime()) || info.Mode() != original.Mode() {
					t.Fatalf("doctor rewrote %s: %v", path, err)
				}
			}
			if tc.raw == "" {
				if _, err := os.Stat(hookPath); !os.IsNotExist(err) {
					t.Fatalf("doctor --fix created hooks: %v", err)
				}
			}
		})
	}
}
