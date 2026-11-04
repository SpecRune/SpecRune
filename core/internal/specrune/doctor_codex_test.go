package specrune

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"specrune/internal/specrune/codexplatform"
)

// markCodexPluginManaged 声明「这个项目的 Codex 适配归新插件管」。
// 这些用例测的是当前安装的静态预检；没有状态文件时 doctor 会按旧 CLI
// 落位报告 legacy，额外告警会污染 install-check 的断言。
func markCodexPluginManaged(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, DirWorkflow, ".state", "plugins", "codex.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"protocol":1,"version":"test","files":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeDoctorCodexFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The sentinel is runnable on both platforms, but doctor must only look it up.
func doctorCodexPATH(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	marker := filepath.Join(bin, "executed")
	t.Setenv("SPECRUNE_DOCTOR_TEST_MARKER", marker)
	name, body := "specrune", "#!/bin/sh\nprintf executed > \"$SPECRUNE_DOCTOR_TEST_MARKER\"\n"
	if runtime.GOOS == "windows" {
		name, body = "specrune.cmd", "@echo executed > \"%SPECRUNE_DOCTOR_TEST_MARKER%\"\r\n"
		t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if _, err := exec.LookPath("specrune"); err != nil {
		t.Fatalf("sentinel must be discoverable: %v", err)
	}
	return marker
}

func doctorCodexJSON(t *testing.T, edit func(map[string]any)) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(codexplatform.HooksJSON()), &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc["hooks"].(map[string]any))
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func doctorCodexGroup(hooks map[string]any, event string) map[string]any {
	return hooks[event].([]any)[0].(map[string]any)
}

func TestDoctorCodexMissingHooksWithoutTasks(t *testing.T) {
	doctorCodexPATH(t)
	root := t.TempDir()
	if err := SaveHashes(root, TemplateHashes{codexplatform.HooksPath: "installed"}); err != nil {
		t.Fatal(err)
	}
	res, err := Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK() || !strings.Contains(strings.Join(res.Errors, "\n"), ".codex/hooks.json: 文件缺失") {
		t.Fatalf("无 tasks 仍须检查已安装 Codex: %+v", res)
	}
}

func TestDoctorCodexInstallationErrors(t *testing.T) {
	doctorCodexPATH(t)
	cases := []struct {
		name, raw, want string
	}{
		{"bad-json", "{", "合法 JSON 对象"},
		{"null-document", "null", "合法 JSON 对象"},
		{"array-document", "[]", "合法 JSON 对象"},
		{"missing-hooks", "{}", "hooks: 必须是对象"},
		{"null-hooks", `{"hooks":null}`, "hooks: 必须是对象"},
		{"array-hooks", `{"hooks":[]}`, "hooks: 必须是对象"},
	}
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "SubagentStart"} {
		for _, variant := range []string{"missing", "null", "object", "empty", "user-only", "wrong-type", "missing-type"} {
			raw := doctorCodexJSON(t, func(hooks map[string]any) {
				switch variant {
				case "missing":
					delete(hooks, event)
				case "null":
					hooks[event] = nil
				case "object":
					hooks[event] = map[string]any{}
				case "empty":
					hooks[event] = []any{}
				case "user-only":
					doctorCodexGroup(hooks, event)["hooks"] = []any{map[string]any{"type": "command", "command": "specrune codex-hook --custom"}}
				case "wrong-type", "missing-type":
					handler := doctorCodexGroup(hooks, event)["hooks"].([]any)[0].(map[string]any)
					if variant == "wrong-type" {
						handler["type"] = "prompt"
					} else {
						delete(handler, "type")
					}
				}
			})
			want := "缺少自有命令"
			switch variant {
			case "missing", "null", "object":
				want = "事件缺失或必须是数组"
			case "wrong-type", "missing-type":
				want = "type 必须是 command"
			}
			cases = append(cases, struct{ name, raw, want string }{event + "/" + variant, raw, want})
		}
	}
	for _, variant := range []string{"null-group", "scalar-group", "missing-handlers", "null-handlers", "object-handlers", "null-handler", "scalar-handler"} {
		raw := doctorCodexJSON(t, func(hooks map[string]any) {
			group := doctorCodexGroup(hooks, "SessionStart")
			switch variant {
			case "null-group":
				hooks["SessionStart"] = []any{nil}
			case "scalar-group":
				hooks["SessionStart"] = []any{"bad"}
			case "missing-handlers":
				delete(group, "hooks")
			case "null-handlers":
				group["hooks"] = nil
			case "object-handlers":
				group["hooks"] = map[string]any{}
			case "null-handler":
				group["hooks"] = []any{nil}
			case "scalar-handler":
				group["hooks"] = []any{"bad"}
			}
		})
		want := "必须是数组"
		if strings.HasSuffix(variant, "-group") {
			want = "Hook 组必须是对象"
		} else if strings.HasSuffix(variant, "-handler") {
			want = "handler 必须是对象"
		}
		cases = append(cases, struct{ name, raw, want string }{variant, raw, want})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			markCodexPluginManaged(t, root)
			if err := SaveHashes(root, TemplateHashes{codexplatform.HooksPath: "installed"}); err != nil {
				t.Fatal(err)
			}
			writeDoctorCodexFile(t, root, codexplatform.HooksPath, tc.raw)
			res, err := Doctor(root, false)
			if err != nil || res.OK() || !strings.Contains(strings.Join(res.Errors, "\n"), tc.want) {
				t.Fatalf("want %q; result=%+v err=%v", tc.want, res, err)
			}
			if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "Codex /hooks") {
				t.Fatalf("失败分支也必须说明静态/信任边界: %+v", res)
			}
		})
	}
	t.Run("unreadable-file", func(t *testing.T) {
		root := t.TempDir()
		if err := SaveHashes(root, TemplateHashes{codexplatform.HooksPath: "installed"}); err != nil {
			t.Fatal(err)
		}
		// A directory causes a read error even when the test runner is root.
		if err := os.MkdirAll(filepath.Join(root, codexplatform.HooksPath), 0o700); err != nil {
			t.Fatal(err)
		}
		res, err := Doctor(root, false)
		if err != nil || !strings.Contains(strings.Join(res.Errors, "\n"), "读取失败") {
			t.Fatalf("read failure missing: %+v %v", res, err)
		}
	})
}

func TestDoctorCodexWarningsAndUserOwnership(t *testing.T) {
	doctorCodexPATH(t)
	cases := []struct {
		name string
		edit func(map[string]any)
		want string
	}{
		{"healthy", func(map[string]any) {}, ""},
		{"duplicate-group", func(h map[string]any) {
			h["SessionStart"] = append(h["SessionStart"].([]any), doctorCodexGroup(h, "SessionStart"))
		}, "SessionStart: 重复注册 2"},
		{"duplicate-handler", func(h map[string]any) {
			g := doctorCodexGroup(h, "SubagentStart")
			g["hooks"] = append(g["hooks"].([]any), g["hooks"].([]any)[0])
		}, "SubagentStart: 重复注册 2"},
		{"unexpected-event", func(h map[string]any) { h["Stop"] = h["SessionStart"] }, "Stop: 非预期事件"},
		{"mixed-user-hooks", func(h map[string]any) {
			g := doctorCodexGroup(h, "SessionStart")
			g["hooks"] = append(g["hooks"].([]any), map[string]any{"type": "command", "command": "echo user"}, map[string]any{"command": "specrune codex-hook --custom"})
			g["hooks"].([]any)[0].(map[string]any)["command"] = " \t specrune codex-hook \n"
			h["SessionStart"] = append(h["SessionStart"].([]any), map[string]any{"matcher": "custom", "hooks": []any{map[string]any{"command": "wrapper specrune codex-hook"}}})
			h["UserEvent"] = map[string]any{"custom": true}
		}, ""},
	}
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "SubagentStart"} {
		cases = append(cases, struct {
			name string
			edit func(map[string]any)
			want string
		}{event + "-matcher", func(h map[string]any) { doctorCodexGroup(h, event)["matcher"] = ".*" }, event + "[0]: 自有 Hook 的 matcher 与模板不同"})
	}
	cases = append(cases, struct {
		name string
		edit func(map[string]any)
		want string
	}{"missing-matcher", func(h map[string]any) { delete(doctorCodexGroup(h, "SubagentStart"), "matcher") }, "SubagentStart[0]: 自有 Hook 的 matcher 与模板不同"})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			markCodexPluginManaged(t, root)
			writeDoctorCodexFile(t, root, codexplatform.HooksPath, doctorCodexJSON(t, tc.edit))
			res, err := Doctor(root, false)
			wantWarnings := 1
			if tc.want != "" {
				wantWarnings++
			}
			if err != nil || !res.OK() || len(res.Warnings) != wantWarnings || !strings.Contains(strings.Join(res.Warnings, "\n"), tc.want) {
				t.Fatalf("want warning %q, result=%+v err=%v", tc.want, res, err)
			}
		})
	}
}

func TestDoctorCodexDetection(t *testing.T) {
	doctorCodexPATH(t)
	for _, manifest := range []string{"missing", "invalid", "legacy", "hook-key", "agent-key"} {
		t.Run(manifest, func(t *testing.T) {
			root := t.TempDir()
			markCodexPluginManaged(t, root)
			writeDoctorCodexFile(t, root, codexplatform.HooksPath, codexplatform.HooksJSON())
			switch manifest {
			case "invalid":
				writeDoctorCodexFile(t, root, DirWorkflow+"/"+FileHashes, "{")
			case "legacy":
				writeDoctorCodexFile(t, root, DirWorkflow+"/"+FileHashes, `{".codex/hooks.json":"legacy"}`)
			case "hook-key", "agent-key":
				key := codexplatform.HooksPath
				if manifest == "agent-key" {
					key = codexplatform.AgentDir + "/" + codexplatform.Agents()[0].Name
					if err := os.Remove(filepath.Join(root, codexplatform.HooksPath)); err != nil {
						t.Fatal(err)
					}
				}
				if err := SaveHashes(root, TemplateHashes{key: "installed"}); err != nil {
					t.Fatal(err)
				}
			}
			res, err := Doctor(root, false)
			if err != nil || len(res.Warnings) != 1 || res.OK() != (manifest != "agent-key") {
				t.Fatalf("detection failed: %+v %v", res, err)
			}
		})
	}
	// 本例考察的是 doctor 的静态检查，不是装配判定：用户手里的 hooks.json 可能整份是
	// 他自己的内容，当前一例甚至不是合法 JSON，判不出我方痕迹。所以要进「已安装」分支，
	// 装配证据必须由别处提供——清单里登记 codex 键（与
	// TestDoctorCodexMissingHooksWithoutTasks 同一入口），否则 ConfiguredPlatforms 认不出 Codex，doctor 会按
	// req:subagents#codex-install-preflight 静默跳过，什么也测不到。
	for _, raw := range []string{"", "{", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo user"}]}]}}`, `{"hooks":{"SessionStart":[{"hooks":[{"command":"/bin/specrune codex-hook"}]}]}}`} {
		t.Run("user-only/"+raw, func(t *testing.T) {
			root := t.TempDir()
			markCodexPluginManaged(t, root)
			// 用清单登记 codex 键提供「已安装」证据：旧的下划线 agent 落位
			// 文件本身会被新的 legacy 检查命中，那是另一条断言，不该混进来。
			if err := SaveHashes(root, TemplateHashes{codexplatform.HooksPath: "installed"}); err != nil {
				t.Fatal(err)
			}
			writeDoctorCodexFile(t, root, codexplatform.HooksPath, raw)
			t.Setenv("PATH", t.TempDir())
			res, err := Doctor(root, false)
			if err != nil || res.OK() || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "Codex /hooks") {
				t.Fatalf("installed but user-shaped hooks must report statically: %+v %v", res, err)
			}
			if !strings.Contains(strings.Join(res.Errors, "\n"), "当前 PATH 找不到可执行的 specrune") {
				t.Fatalf("PATH failure missing: %+v", res)
			}
		})
	}
}

func TestDoctorCodexPATHAndReadOnly(t *testing.T) {
	marker := doctorCodexPATH(t)
	root := t.TempDir()
	markCodexPluginManaged(t, root)
	writeDoctorCodexFile(t, root, codexplatform.HooksPath, codexplatform.HooksJSON())
	if err := SaveHashes(root, TemplateHashes{codexplatform.HooksPath: "installed"}); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, path := range []string{filepath.Join(root, codexplatform.HooksPath), HashesPath(root)} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = string(raw)
	}
	for _, fix := range []bool{false, true} {
		res, err := Doctor(root, fix)
		if err != nil || !res.OK() || len(res.Fixed) != 0 || len(res.Warnings) != 1 {
			t.Fatalf("healthy static preflight: %+v %v", res, err)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("doctor must not execute PATH binary: %v", err)
	}
	for path, want := range before {
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != want {
			t.Fatalf("doctor modified %s: %v", path, err)
		}
	}
	for _, mode := range []string{"missing", "non-executable"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "non-executable" && runtime.GOOS == "windows" {
				t.Skip("Windows LookPath uses PATHEXT, not POSIX execute permission")
			}
			bin := t.TempDir()
			if mode == "non-executable" {
				if err := os.WriteFile(filepath.Join(bin, "specrune"), []byte("not executable"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin)
			res, err := Doctor(root, true)
			if err != nil || res.OK() || len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "当前 PATH 找不到可执行的 specrune") {
				t.Fatalf("PATH failure missing: %+v %v", res, err)
			}
		})
	}
}

func TestDoctorCodexDiagnosticsStableOrder(t *testing.T) {
	doctorCodexPATH(t)
	root := t.TempDir()
	markCodexPluginManaged(t, root)
	writeDoctorCodexFile(t, root, codexplatform.HooksPath, doctorCodexJSON(t, func(h map[string]any) {
		h["Zulu"] = h["SessionStart"]
		h["Alpha"] = h["SessionStart"]
		delete(h, "SubagentStart")
		delete(h, "UserPromptSubmit")
	}))
	first, err := Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Errors) != 2 || !strings.Contains(first.Errors[0], "SubagentStart") || !strings.Contains(first.Errors[1], "UserPromptSubmit") || len(first.Warnings) != 3 || !strings.Contains(first.Warnings[1], "Alpha") || !strings.Contains(first.Warnings[2], "Zulu") {
		t.Fatalf("diagnostics not sorted: %+v", first)
	}
	for range 10 {
		got, err := Doctor(root, false)
		if err != nil || !reflect.DeepEqual(first, got) {
			t.Fatalf("unstable diagnostics: %+v %v", got, err)
		}
	}
}
