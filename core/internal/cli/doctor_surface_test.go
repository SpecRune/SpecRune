package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/specrune"
)

// 锁 doctor 的提示面报告两条出口：--json 的 promptSurface 对象与文本摘要行，
// 以及禁用项目里 JSON 键仍存在且为 null（消费方按「键恒在、可能空」写代码）。
func TestDoctorHelpOmitsRemovedCapabilities(t *testing.T) {
	app := &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader("")}
	app.doctorHelp()
	out := app.Stdout.(*strings.Builder).String()
	for _, want := range []string{"--fix", "--json"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor 帮助缺少 %q", want)
		}
	}
	for _, stale := range []string{"项目级旧宿主插件", "键级擦除", "legacy 清单"} {
		if strings.Contains(out, stale) {
			t.Errorf("doctor 帮助仍描述已删除能力 %q：\n%s", stale, out)
		}
	}
}

func TestDoctorReportsPromptSurface(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(disk.EnvDeveloper, "")

	root, app := initProject(t)
	want := specrune.BuildPromptSurface(root)
	if want.Breadcrumbs.States == 0 {
		t.Fatal("夹具前提不成立：初始化后的 workflow.md 应含面包屑状态块")
	}

	var out, stderr strings.Builder
	app.Stdout = &out
	app.Stderr = &stderr
	if code := app.Run([]string{"doctor", "--json"}); code != 0 {
		t.Fatalf("doctor --json 退出码 = %d，stderr=%s", code, stderr.String())
	}
	var payload struct {
		PromptSurface *specrune.PromptSurface `json:"promptSurface"`
	}
	if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
		t.Fatalf("doctor --json 输出无法解析: %v\n%s", err, out.String())
	}
	if payload.PromptSurface == nil {
		t.Fatal("doctor --json 缺少 promptSurface 对象")
	}
	if !reflect.DeepEqual(payload.PromptSurface, want) {
		t.Fatalf("promptSurface = %+v，want %+v", *payload.PromptSurface, *want)
	}

	out.Reset()
	stderr.Reset()
	if code := app.Run([]string{"doctor"}); code != 0 {
		t.Fatalf("doctor 退出码 = %d，stderr=%s", code, stderr.String())
	}
	if !strings.Contains(out.String(), specrune.FormatPromptSurface(want)) {
		t.Fatalf("doctor 文本缺少提示面摘要行:\n%s", out.String())
	}

	disabled := t.TempDir()
	disabledApp := &App{Version: "test", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
		Stdin: strings.NewReader(""), Cwd: disabled}
	var disabledOut strings.Builder
	disabledApp.Stdout = &disabledOut
	if code := disabledApp.Run([]string{"doctor", "--json"}); code != 0 {
		t.Fatalf("禁用项目 doctor --json 退出码 = %d", code)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(disabledOut.String()), &raw); err != nil {
		t.Fatalf("禁用项目 JSON 无法解析: %v\n%s", err, disabledOut.String())
	}
	value, ok := raw["promptSurface"]
	if !ok {
		t.Fatalf("禁用项目 JSON 缺 promptSurface 键: %s", disabledOut.String())
	}
	if strings.TrimSpace(string(value)) != "null" {
		t.Fatalf("禁用项目 promptSurface = %s，want null", value)
	}
}
