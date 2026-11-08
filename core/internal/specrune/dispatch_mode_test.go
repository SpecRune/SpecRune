package specrune

// 宿主无关 dispatch 配置的守护：全局模式、按阶段覆盖、面包屑路由与平台标记。
//
// 覆盖矩阵刻意逐格列举：planning 两格、in_progress 四格。只测「全局 inline」
// 会让两个混合块的接线永远不被断言——它们正是本次新增的块。

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func dispatchConfig(entries map[string]any) *Config {
	return &Config{Raw: map[string]any{"dispatch": entries}}
}

func legacyCodexInlineConfig() *Config {
	return &Config{Raw: map[string]any{
		"codex": map[string]any{"dispatch_mode": "inline"},
	}}
}

func TestDispatchModeReadsOnlyDispatchKey(t *testing.T) {
	cases := []struct {
		name string
		cfg  *Config
		want string
	}{
		{"nil config defaults to auto", nil, "auto"},
		{"missing key defaults to auto", &Config{}, "auto"},
		{"explicit auto", dispatchConfig(map[string]any{"mode": "auto"}), "auto"},
		{"explicit inline", dispatchConfig(map[string]any{"mode": "inline"}), "inline"},
		{"case and whitespace insensitive", dispatchConfig(map[string]any{"mode": "  InLine  "}), "inline"},
		{"invalid value degrades to inline", dispatchConfig(map[string]any{"mode": "bogus"}), "inline"},
		// 旧键不再读取：只设 codex.dispatch_mode 时必须回到默认 auto。
		{"legacy codex key is ignored", legacyCodexInlineConfig(), "auto"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.cfg.DispatchMode(); got != c.want {
				t.Errorf("DispatchMode() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestDispatchPhaseOverridesAndFallbacks(t *testing.T) {
	cases := []struct {
		name  string
		cfg   *Config
		phase string
		want  string
	}{
		{"missing phase follows auto", dispatchConfig(map[string]any{"mode": "auto"}), "research", "subagent"},
		{"missing phase follows inline", dispatchConfig(map[string]any{"mode": "inline"}), "research", "inline"},
		{"phase auto follows auto", dispatchConfig(map[string]any{"mode": "auto", "research": "auto"}), "research", "subagent"},
		{"phase auto follows inline", dispatchConfig(map[string]any{"mode": "inline", "research": "auto"}), "research", "inline"},
		{"explicit inline overrides auto", dispatchConfig(map[string]any{"implement": "inline"}), "implement", "inline"},
		{"explicit subagent overrides inline", dispatchConfig(map[string]any{"mode": "inline", "check": "subagent"}), "check", "subagent"},
		{"invalid phase falls back to auto", dispatchConfig(map[string]any{"implement": "bogus"}), "implement", "subagent"},
		{"invalid phase falls back to inline", dispatchConfig(map[string]any{"mode": "inline", "implement": "bogus"}), "implement", "inline"},
		{"legacy codex key does not change phases", legacyCodexInlineConfig(), "check", "subagent"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.cfg.DispatchPhase(c.phase); got != c.want {
				t.Errorf("DispatchPhase(%q) = %q, want %q", c.phase, got, c.want)
			}
		})
	}
}

func TestUnknownDispatchPhases(t *testing.T) {
	cases := []struct {
		name string
		cfg  *Config
		want []string
	}{
		{"nil config", nil, nil},
		{"missing dispatch", &Config{}, nil},
		{"allowed keys only", dispatchConfig(map[string]any{
			"mode": "auto", "research": "auto", "implement": "inline", "check": "subagent",
		}), nil},
		{"empty dispatch", dispatchConfig(map[string]any{}), nil},
		{"unknown keys sorted", dispatchConfig(map[string]any{
			"finish": "inline", "plan": "auto", "mode": "auto",
		}), []string{"finish", "plan"}},
		{"non-map dispatch", &Config{Raw: map[string]any{"dispatch": "inline"}}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.cfg.UnknownDispatchPhases(); !slices.Equal(got, c.want) {
				t.Errorf("UnknownDispatchPhases() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestResolveBreadcrumbKeyDispatchMatrix(t *testing.T) {
	cases := []struct {
		name   string
		status string
		cfg    *Config
		want   string
	}{
		{"planning default", StatusPlanning, nil, StatusPlanning},
		{"planning research inline", StatusPlanning, dispatchConfig(map[string]any{"research": "inline"}), StatusPlanningInline},
		{"planning research subagent overrides inline global", StatusPlanning,
			dispatchConfig(map[string]any{"mode": "inline", "research": "subagent"}), StatusPlanning},
		{"in_progress all subagent", StatusInProgress, nil, StatusInProgress},
		{"in_progress all inline", StatusInProgress, dispatchConfig(map[string]any{"mode": "inline"}), StatusInProgressInline},
		{"in_progress implement inline only", StatusInProgress,
			dispatchConfig(map[string]any{"implement": "inline"}), StatusInProgressImplementInline},
		{"in_progress check inline only", StatusInProgress,
			dispatchConfig(map[string]any{"check": "inline"}), StatusInProgressCheckInline},
		{"completed ignores dispatch", StatusCompleted, dispatchConfig(map[string]any{"mode": "inline"}), StatusCompleted},
		{"canceled ignores dispatch", StatusCanceled, dispatchConfig(map[string]any{"mode": "inline"}), StatusCanceled},
		{"legacy codex key does not route", StatusInProgress, legacyCodexInlineConfig(), StatusInProgress},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ResolveBreadcrumbKey(c.status, c.cfg); got != c.want {
				t.Errorf("ResolveBreadcrumbKey(%q) = %q, want %q", c.status, got, c.want)
			}
		})
	}
}

// TestBreadcrumbDispatchRoutesEveryBlock 走完整渲染：只断言 key 会漏掉
// 「key 选对了但块没被取到」这类接线错误。
func TestBreadcrumbDispatchRoutesEveryBlock(t *testing.T) {
	_, w := writeSlotWorkflowMD(t, DefaultWorkflowMD())
	const taskID = "11-08-dispatch-demo"

	cases := []struct {
		name   string
		status string
		cfg    *Config
		want   string
		absent string
	}{
		{"planning subagent", StatusPlanning, nil, "Phase 1 — Plan. Active task:", "(inline mode)"},
		{"planning inline", StatusPlanning,
			dispatchConfig(map[string]any{"research": "inline"}), "Phase 1 — Plan (inline mode)", "specrune-before-dev"},
		{"in_progress subagent", StatusInProgress, nil, "dispatch specrune-implement", "no sub-agents"},
		{"in_progress legacy codex key", StatusInProgress, legacyCodexInlineConfig(), "dispatch specrune-implement", "no sub-agents"},
		{"in_progress inline", StatusInProgress,
			dispatchConfig(map[string]any{"mode": "inline"}), "no sub-agents", "dispatch specrune-check"},
		{"in_progress implement inline", StatusInProgress,
			dispatchConfig(map[string]any{"implement": "inline"}), "implement inline", "no sub-agents"},
		{"in_progress check inline", StatusInProgress,
			dispatchConfig(map[string]any{"check": "inline"}), "check inline", "no sub-agents"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			crumb, ok := BuildBreadcrumb(w, BreadcrumbInput{TaskID: taskID, Status: c.status}, c.cfg)
			if !ok {
				t.Fatal("BuildBreadcrumb 未产出")
			}
			if !strings.Contains(crumb, c.want) {
				t.Errorf("面包屑缺少预期块特征 %q：\n%s", c.want, crumb)
			}
			if strings.Contains(crumb, c.absent) {
				t.Errorf("面包屑命中了错误块（不应含 %q）：\n%s", c.absent, crumb)
			}
			if !strings.Contains(crumb, taskID) {
				t.Errorf("面包屑未填任务槽位：\n%s", crumb)
			}
		})
	}
}

// TestInlineDispatchRoutesAllHosts 钉 AC1：全局 inline 时任何宿主的面包屑
// 都命中 `*-inline` 块——路由与平台解耦，其余平台不会再落回基础块。
func TestInlineDispatchRoutesAllHosts(t *testing.T) {
	_, w := writeSlotWorkflowMD(t, DefaultWorkflowMD())
	inline := dispatchConfig(map[string]any{"mode": "inline"})

	for _, platform := range []string{"claude", "opencode", "codex"} {
		t.Run(platform, func(t *testing.T) {
			for status, want := range map[string]string{
				StatusPlanning:   "Phase 1 — Plan (inline mode)",
				StatusInProgress: "no sub-agents",
			} {
				crumb, ok := BuildBreadcrumb(w, BreadcrumbInput{
					TaskID: "11-08-dispatch-demo", Status: status, Platform: platform,
				}, inline)
				if !ok {
					t.Fatalf("%s: BuildBreadcrumb 未产出", status)
				}
				if !strings.Contains(crumb, want) {
					t.Errorf("%s / %s 未命中 inline 块（缺 %q）：\n%s", platform, status, want, crumb)
				}
			}
		})
	}
}

func TestResolveEffectivePlatformDispatchMatrix(t *testing.T) {
	auto := dispatchConfig(map[string]any{"mode": "auto"})
	inline := dispatchConfig(map[string]any{"mode": "inline"})
	implementInline := dispatchConfig(map[string]any{"mode": "auto", "implement": "inline"})
	researchInline := dispatchConfig(map[string]any{"mode": "auto", "research": "inline"})

	cases := []struct {
		name     string
		platform string
		status   string
		cfg      *Config
		want     string
	}{
		{"codex subagent", "codex", StatusInProgress, auto, "codex-sub-agent"},
		{"codex default", "codex", StatusInProgress, nil, "codex-sub-agent"},
		{"codex inline", "codex", StatusInProgress, inline, "codex-inline"},
		{"codex legacy key ignored", "codex", StatusInProgress, legacyCodexInlineConfig(), "codex-sub-agent"},
		{"claude subagent keeps existing marker", "claude", StatusInProgress, auto, "Claude Code"},
		{"claude inline adds suffix", "claude", StatusInProgress, inline, "Claude Code-inline"},
		{"other platform subagent", "opencode", StatusInProgress, auto, "opencode"},
		{"other platform inline", "OpenCode", StatusInProgress, inline, "OpenCode-inline"},
		{"mapped label inline", "kimi", StatusInProgress, inline, "Kimi Code-inline"},
		{"empty platform stays empty", "", StatusInProgress, inline, ""},
		{"planning follows research inline", "claude", StatusPlanning, researchInline, "Claude Code-inline"},
		{"planning subagent ignores implement", "claude", StatusPlanning, implementInline, "Claude Code"},
		{"mixed in_progress keeps base label", "claude", StatusInProgress, implementInline, "Claude Code"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ResolveEffectivePlatform(c.platform, c.status, c.cfg); got != c.want {
				t.Errorf("ResolveEffectivePlatform(%q, %q) = %q, want %q", c.platform, c.status, got, c.want)
			}
		})
	}
}

// TestBuildBreadcrumbFiltersInlinePlatformMarkers 钉住平台标记按 inline 形态
// 切块：subagent 用 `[Claude Code]`，inline 用 `[Claude Code-inline]`。
//
// 只测 ResolveEffectivePlatform 的返回值不够——FilterPlatform 的选择错了，
// 返回值照样对，模型拿到的却是另一条分支的正文。
func TestBuildBreadcrumbFiltersInlinePlatformMarkers(t *testing.T) {
	w := &Workflow{Text: `[workflow-state:in_progress]
[Claude Code]
subagent route
[/Claude Code]
[Claude Code-inline]
inline route
[/Claude Code-inline]
[/workflow-state:in_progress]
`}

	t.Run("subagent", func(t *testing.T) {
		crumb, ok := BuildBreadcrumb(w, BreadcrumbInput{Status: StatusInProgress, Platform: "claude"}, dispatchConfig(map[string]any{"mode": "auto"}))
		if !ok {
			t.Fatal("BuildBreadcrumb 未产出")
		}
		if !strings.Contains(crumb, "subagent route") || strings.Contains(crumb, "inline route") {
			t.Errorf("subagent 形态取错了平台分支：\n%s", crumb)
		}
	})
	t.Run("inline", func(t *testing.T) {
		crumb, ok := BuildBreadcrumb(w, BreadcrumbInput{Status: StatusInProgress, Platform: "claude"}, dispatchConfig(map[string]any{"mode": "inline"}))
		if !ok {
			t.Fatal("BuildBreadcrumb 未产出")
		}
		if !strings.Contains(crumb, "inline route") || strings.Contains(crumb, "subagent route") {
			t.Errorf("inline 形态取错了平台分支：\n%s", crumb)
		}
	})
}

// TestDefaultConfigTemplateUsesDispatchSection 钉 AC8：init 模板含 dispatch 段
// 与按阶段注释，且不含旧键。
func TestDefaultConfigTemplateUsesDispatchSection(t *testing.T) {
	cfg := DefaultConfigYAML()
	for _, want := range []string{
		"dispatch:", "dispatch.mode", "mode: auto",
		"research: auto", "implement: auto", "check: auto",
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("config 模板缺 %q：\n%s", want, cfg)
		}
	}
	for _, banned := range []string{"codex.dispatch_mode", "codex:"} {
		if strings.Contains(cfg, banned) {
			t.Errorf("config 模板仍含旧键 %q：\n%s", banned, cfg)
		}
	}
}

func TestInitWritesDispatchConfigWithoutLegacyKey(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "tester"}); err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, DirWorkflow, FileConfig))
	if err != nil {
		t.Fatalf("读 config.yaml: %v", err)
	}
	cfg := string(raw)
	if !strings.Contains(cfg, "dispatch:") || !strings.Contains(cfg, "mode: auto") {
		t.Errorf("init 生成的 config 缺 dispatch 段：\n%s", cfg)
	}
	if strings.Contains(cfg, "codex.dispatch_mode") {
		t.Errorf("init 生成的 config 仍含旧键：\n%s", cfg)
	}
}

func TestWorkflowTemplateCommentsUseDispatchMode(t *testing.T) {
	content := DefaultWorkflowMD()
	if !strings.Contains(content, "dispatch.mode=inline") {
		t.Error("workflow 模板的 inline 块注释应写 dispatch.mode=inline")
	}
	if strings.Contains(content, "codex.dispatch_mode") {
		t.Error("workflow 模板仍含旧键 codex.dispatch_mode")
	}
}

// TestHasSubagentPlatformIgnoresDispatchMode 钉 AC9：`.codex` 目录在 inline
// 配置下仍是宿主平台，任务创建照常播种两个 jsonl 清单。
func TestHasSubagentPlatformIgnoresDispatchMode(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "tester"}); err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".codex"), 0o700); err != nil {
		t.Fatalf("建 .codex: %v", err)
	}
	cfgPath := filepath.Join(root, DirWorkflow, FileConfig)
	if err := os.WriteFile(cfgPath, []byte("dispatch:\n  mode: inline\n"), 0o644); err != nil {
		t.Fatalf("写 config: %v", err)
	}

	if !HasSubagentPlatform(root) {
		t.Fatal("HasSubagentPlatform 在 dispatch.mode=inline 下仍应认出 .codex")
	}

	res, err := CreateTask(root, CreateParams{
		Title:       "codex inline 清单",
		Description: "清单仍应生成",
		Slug:        "codex-inline-manifests",
		Assignee:    "tester",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	taskDir := filepath.Join(root, filepath.FromSlash(res.TaskRef))
	for _, name := range []string{FileImplementJL, FileCheckJL} {
		if _, err := os.Stat(filepath.Join(taskDir, name)); err != nil {
			t.Errorf("dispatch.mode=inline 下仍应生成 %s: %v", name, err)
		}
	}
}
