package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// 配置默认值（与上游 config.py 逐项对齐）。
const (
	DefaultSessionCommitMessage = "chore: record session"
	DefaultSessionAutoCommit    = true
	DefaultDispatchMode         = "auto"

	DefaultContextInjectionMaxFileBytes     = 32768
	DefaultContextInjectionMaxArtifactBytes = 65536
	DefaultContextInjectionMaxTotalBytes    = 131072

	DefaultPromptInjectionSkipKeyword = "no-specrune"
)

// PackageConfig 是 config.yaml 里 packages.<name> 的一项。
type PackageConfig struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Type      string `json:"type"`
	Git       bool   `json:"git"`
	IsDefault bool   `json:"isDefault"`
}

// Config 是 `.specrune/config.yaml` 的解析结果。
type Config struct {
	Root string
	Raw  map[string]any
}

// LoadConfig 读取并解析 `.specrune/config.yaml`。
//
// 文件不存在时返回空配置（所有取值走默认），不报错——上游同样如此。
func LoadConfig(repoRoot string) (*Config, error) {
	path := filepath.Join(WorkflowDir(repoRoot), FileConfig)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{Root: repoRoot, Raw: map[string]any{}}, nil
		}
		return nil, err
	}
	tree, err := ParseYAMLSubset(string(raw))
	if err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	return &Config{Root: repoRoot, Raw: tree}, nil
}

func (c *Config) lookup(path ...string) (any, bool) {
	var cur any = c.Raw
	for _, key := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[key]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// SessionCommitMessage 返回会话记录自动提交用的消息。
func (c *Config) SessionCommitMessage() string {
	if v, ok := c.lookup("session_commit_message"); ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return DefaultSessionCommitMessage
}

// SessionAutoCommit 返回是否对会话记录 / 任务归档做自动提交。
func (c *Config) SessionAutoCommit() bool {
	if v, ok := c.lookup("session_auto_commit"); ok {
		return IsTrueConfigValue(v)
	}
	return DefaultSessionAutoCommit
}

// DispatchMode 返回全局派发模式（auto / inline）。
//
// 只读 `dispatch.mode`；旧键 `codex.dispatch_mode` 不再读取。非法显式值安全
// 退化为 inline（对齐既有行为）。
func (c *Config) DispatchMode() string {
	if c == nil {
		return DefaultDispatchMode
	}
	v, ok := c.lookup("dispatch", "mode")
	if !ok {
		return DefaultDispatchMode
	}
	switch strings.ToLower(strings.TrimSpace(fmt.Sprint(v))) {
	case "inline":
		return "inline"
	case "auto":
		return "auto"
	default:
		return "inline"
	}
}

// DispatchPhase 返回某阶段的派发方式（inline / subagent）。
//
// phase 取 research / implement / check。阶段缺省、auto 或非法值都跟随全局
// `dispatch.mode`；显式 inline / subagent 覆盖全局。
func (c *Config) DispatchPhase(phase string) string {
	global := dispatchPhaseFromMode(c.DispatchMode())
	if c == nil {
		return global
	}
	v, ok := c.lookup("dispatch", phase)
	if !ok {
		return global
	}
	switch strings.ToLower(strings.TrimSpace(fmt.Sprint(v))) {
	case "inline":
		return "inline"
	case "subagent", "sub-agent":
		return "subagent"
	case "auto":
		return global
	default:
		// 阶段非法值回退全局：比全局的 inline 退化更安全。
		return global
	}
}

func dispatchPhaseFromMode(mode string) string {
	if mode == "inline" {
		return "inline"
	}
	return "subagent"
}

// UnknownDispatchPhases 返回 `dispatch` 下不在允许集中的键，按字典序排序。
//
// 允许集只有 mode / research / implement / check。Phase 3（收尾 / commit /
// archive）没有派发行为，`dispatch.finish` 之类不会被任何取值函数读取；
// doctor 用它把这类无效开关报成 warning。`dispatch` 不是映射时返回 nil——
// 非映射形态由各取值函数静默忽略，判定未知键没有意义。
func (c *Config) UnknownDispatchPhases() []string {
	if c == nil {
		return nil
	}
	raw, ok := c.lookup("dispatch")
	if !ok {
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	var unknown []string
	for key := range m {
		switch key {
		case "mode", "research", "implement", "check":
		default:
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	return unknown
}

// ContextInjectionLimits 返回子代理上下文注入的字节上限。
func (c *Config) ContextInjectionLimits() (maxFile, maxArtifact, maxTotal int) {
	maxFile, maxArtifact, maxTotal = DefaultContextInjectionMaxFileBytes,
		DefaultContextInjectionMaxArtifactBytes, DefaultContextInjectionMaxTotalBytes
	if v, ok := c.lookup("context_injection", "max_file_bytes"); ok {
		if n, ok := toInt(v); ok {
			maxFile = n
		}
	}
	if v, ok := c.lookup("context_injection", "max_artifact_bytes"); ok {
		if n, ok := toInt(v); ok {
			maxArtifact = n
		}
	}
	if v, ok := c.lookup("context_injection", "max_total_bytes"); ok {
		if n, ok := toInt(v); ok {
			maxTotal = n
		}
	}
	return
}

// PromptInjectionSkipKeywords 返回本轮生效的跳过关键字集合。
//
// 生效词只有一个：配置值（未配置时为默认词）。显式配置空串表示禁用逃生口。
func (c *Config) PromptInjectionSkipKeywords() []string {
	keyword := strings.TrimSpace(c.PromptInjectionSkipKeyword())
	if keyword == "" {
		return nil
	}
	return []string{keyword}
}

// PromptInjectionSkipKeyword 返回配置里的主跳过关键字（未配置时为默认词）。
// 空串表示禁用该逃生口；判定请用 PromptInjectionSkipKeywords。
func (c *Config) PromptInjectionSkipKeyword() string {
	if v, ok := c.lookup("prompt_injection", "skip_keyword"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return DefaultPromptInjectionSkipKeyword
}

// SpecCheckSourceRoots 返回 Go 注释扫描面的源码根列表（仓库相对路径）。
//
// 下游项目可能根本没有 core/ 目录——扫描面写死一个路径，对非 Go 项目就是一项
// 永远空转的检查。键名取 `spec_check.source_roots`；未配置时回退 GoSourceRootRel，
// 让本仓库这类默认布局不需要写配置文件就有与改动前完全一致的行为。
// 配置成空列表表示显式关闭该扫描面，而不是回退默认值——关闭必须是显式的。
func (c *Config) SpecCheckSourceRoots() []string {
	v, ok := c.lookup("spec_check", "source_roots")
	if !ok {
		return []string{GoSourceRootRel}
	}
	list, ok := v.([]any)
	if !ok {
		return []string{GoSourceRootRel}
	}
	var out []string
	for _, item := range list {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, filepath.ToSlash(filepath.Clean(strings.TrimSpace(s))))
		}
	}
	return out
}

// Packages 返回 monorepo 的包定义；单仓库模式返回 nil。
func (c *Config) Packages() map[string]PackageConfig {
	raw, ok := c.lookup("packages")
	if !ok {
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	def := c.DefaultPackage()
	out := make(map[string]PackageConfig, len(m))
	for name, v := range m {
		pc := PackageConfig{Name: name, Path: name, Type: "local"}
		if sub, ok := v.(map[string]any); ok {
			if p, ok := sub["path"].(string); ok && p != "" {
				pc.Path = p
			}
			if t, ok := sub["type"].(string); ok && t != "" {
				pc.Type = t
			}
			if g, ok := sub["git"]; ok {
				pc.Git = IsTrueConfigValue(g)
			}
		} else if s, ok := v.(string); ok && s != "" {
			pc.Path = s
		}
		pc.IsDefault = name == def
		out[name] = pc
	}
	return out
}

// DefaultPackage 返回默认包名。
func (c *Config) DefaultPackage() string {
	if v, ok := c.lookup("default_package"); ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// GitPackages 返回标记了 `git: true` 的包（多仓库/聚仓布局）。
func (c *Config) GitPackages() map[string]string {
	pkgs := c.Packages()
	out := map[string]string{}
	for name, pc := range pkgs {
		if pc.Git {
			out[name] = pc.Path
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// IsMonorepo 表示是否配置了 packages。
func (c *Config) IsMonorepo() bool { return c.Packages() != nil }

// SpecScope 返回规范注入的包范围，可为 "active_task"、包名列表或 nil。
func (c *Config) SpecScope() any {
	v, ok := c.lookup("spec_scope")
	if !ok {
		return nil
	}
	return v
}

// Hooks 返回某类生命周期钩子命令列表。
func (c *Config) Hooks(event string) []string {
	v, ok := c.lookup("hooks", event)
	if !ok {
		return nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// ReadProjectVersion 读取 `.specrune/.version`。
func ReadProjectVersion(repoRoot string) string {
	raw, err := os.ReadFile(filepath.Join(WorkflowDir(repoRoot), FileVersion))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// IsTrueConfigValue 判断配置里的真值。
//
// 接受 true / yes / 1 / on（大小写不敏感），与上游一致。
func IsTrueConfigValue(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "true", "yes", "1", "on":
			return true
		}
		return false
	case int:
		return t != 0
	case float64:
		return t != 0
	}
	return false
}

func toInt(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	}
	return 0, false
}
