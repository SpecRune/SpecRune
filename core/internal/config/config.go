package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"specrune/internal/tracker"
	"strconv"
	"strings"

	"specrune/internal/disk"
)

// 配置默认值（与上游 config.py 逐项对齐）。
const (
	DefaultSessionCommitMessage = "chore: record session"
	DefaultSessionAutoCommit    = true
	DefaultDispatchMode         = "auto"

	DefaultContextInjectionMaxFileBytes     = 24576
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
	path := filepath.Join(disk.WorkflowDir(repoRoot), disk.FileConfig)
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

func (c *Config) Lookup(path ...string) (any, bool) {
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
	if v, ok := c.Lookup("session_commit_message"); ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return DefaultSessionCommitMessage
}

// SessionAutoCommit 返回是否对会话记录 / 任务归档做自动提交。
func (c *Config) SessionAutoCommit() bool {
	if v, ok := c.Lookup("session_auto_commit"); ok {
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
	v, ok := c.Lookup("dispatch", "mode")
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

// SpecCheckStrict reports whether new advisory spec quality checks should gate.
// Existing deterministic checks keep their own exit-code contract; this switch
// only affects opt-in reports such as `specs --verify`.
func (c *Config) SpecCheckStrict() bool {
	if c == nil {
		return false
	}
	v, ok := c.Lookup("spec_check", "strict")
	return ok && IsTrueConfigValue(v)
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
	v, ok := c.Lookup("dispatch", phase)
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
// Phase 3（收尾 / commit /
// archive）没有派发行为，`dispatch.finish` 之类不会被任何取值函数读取；
// doctor 用它把这类无效开关报成 warning。`dispatch` 不是映射时返回 nil——
// 非映射形态由各取值函数静默忽略，判定未知键没有意义。
func (c *Config) UnknownDispatchPhases() []string {
	if c == nil {
		return nil
	}
	raw, ok := c.Lookup("dispatch")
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
	if v, ok := c.Lookup("context_injection", "max_file_bytes"); ok {
		if n, ok := ToInt(v); ok {
			maxFile = n
		}
	}
	if v, ok := c.Lookup("context_injection", "max_artifact_bytes"); ok {
		if n, ok := ToInt(v); ok {
			maxArtifact = n
		}
	}
	if v, ok := c.Lookup("context_injection", "max_total_bytes"); ok {
		if n, ok := ToInt(v); ok {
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
	if v, ok := c.Lookup("prompt_injection", "skip_keyword"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return DefaultPromptInjectionSkipKeyword
}

// Packages 返回 monorepo 的包定义；单仓库模式返回 nil。
func (c *Config) Packages() map[string]PackageConfig {
	raw, ok := c.Lookup("packages")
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
	if v, ok := c.Lookup("default_package"); ok {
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
	v, ok := c.Lookup("spec_scope")
	if !ok {
		return nil
	}
	return v
}

// Hooks 返回某类生命周期钩子命令列表。
func (c *Config) Hooks(event string) []string {
	v, ok := c.Lookup("hooks", event)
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
	raw, err := os.ReadFile(filepath.Join(disk.WorkflowDir(repoRoot), disk.FileVersion))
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

func ToInt(v any) (int, bool) {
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

// ExternalTracker 返回可用的 external_tracker 段。
//
// Type 为空视为「未配置」：只有 mode 的段（手写、迁移来的半成品）过不了 Validate，
// 拿它当已配追踪会让 online 模式直接不可用。需要「段在不在磁盘上」的判断请用
// ExternalTrackerSection——两者不是一个问题，混淆会让 init 对半成品段报
// 「段已存在，拒绝覆盖」。
func (c *Config) ExternalTracker() (*tracker.Config, bool) {
	cfg, ok := c.ExternalTrackerSection()
	if !ok || cfg.Type == "" {
		return nil, false
	}
	return cfg, true
}

// ExternalTrackerSection 读取 external_tracker 配置段，不做字段完整性判断——
// 面向「段已存在，只允许补空位」的写入路径。
//
// 配置段形态（mode 可选，缺省 local；type/owner/project/token_env 必填）：
//
//	external_tracker:
//	  mode: local | online
//	  type: github | gitlab | azure-devops
//	  owner: <github owner | gitlab group | azure organization>
//	  project: <github repo | gitlab project path | azure project>
//	  token_env: <env var 名>
//	  base_url: <可选，自托管 GitLab/Azure Server>
//	  work_item_type: <可选，Azure DevOps 建单工单类型，缺省 Task>
func (c *Config) ExternalTrackerSection() (*tracker.Config, bool) {
	if c == nil {
		return nil, false
	}
	raw, ok := c.Lookup("external_tracker")
	if !ok {
		return nil, false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	return &tracker.Config{
		Mode:         disk.StringValue(m["mode"]),
		Type:         disk.StringValue(m["type"]),
		Owner:        disk.StringValue(m["owner"]),
		Project:      disk.StringValue(m["project"]),
		TokenEnv:     disk.StringValue(m["token_env"]),
		BaseURL:      disk.StringValue(m["base_url"]),
		WorkItemType: disk.StringValue(m["work_item_type"]),
	}, true
}

// SetExternalTracker 把 external_tracker 段追加进 `.specrune/config.yaml`。
//
// 与 EnsureMonorepoConfig 同纪律：只追加不重写——用户写进 config.yaml
// 的内容逐字保留。段已存在时拒绝覆盖（用户手动编辑），而不是猜测如何
// 合并——YAML 合并靠手写 line-based 解析很容易把用户注释吞掉。
// token 值绝不写入 config（只存 token_env 指向的 env var 名）。
func SetExternalTracker(repoRoot string, cfg tracker.Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	cfg = cfg.Normalize()
	path := filepath.Join(disk.WorkflowDir(repoRoot), disk.FileConfig)
	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		raw = []byte("# SpecRune Configuration\n")
	}
	content := string(raw)
	if hasTopLevelKey(content, "external_tracker") {
		return fmt.Errorf("config.yaml 已有 external_tracker 段，拒绝覆盖：请手动编辑 %s（或先删除该段后重试 init）", path)
	}
	eol := FileEOL(content)
	section := withEOL(formatExternalTrackerSection(cfg), eol)
	content = strings.TrimRight(content, " \t\r\n") + eol + eol + section
	return disk.WriteFileAtomic(path, []byte(content), 0o644)
}

// SetTrackerMode 改写已存在的 external_tracker 段的 mode 行。
//
// 为什么不复用 SetExternalTracker：它「段已存在即拒绝覆盖」，而「已配镜像的
// 老仓库切到 online」和「回滚回 local」必须各一条命令完成。这里只动 mode 一行，
// 用户写进去的注释、字段逐字保留；段不存在就报错指向 init——不凭空造段。
func SetTrackerMode(repoRoot, mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != tracker.ModeLocal && mode != tracker.ModeOnline {
		return fmt.Errorf("external_tracker.mode 不支持: %q（local | online）", mode)
	}
	path := filepath.Join(disk.WorkflowDir(repoRoot), disk.FileConfig)
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读不到 %s: %w", path, err)
	}
	// 只改 mode 一行，行尾形式必须原样保留：CRLF 的 config.yaml 上插入 LF 会
	// 让整份文件变成混排，diff 里看不出哪行是真的改了。
	eol := FileEOL(string(raw))
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	start, end, indent, found := externalTrackerSection(lines)
	if !found {
		return fmt.Errorf("config.yaml 没有 external_tracker 段——先运行 specrune init --tracker <local|online>")
	}
	indented := func(l string) bool { return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") }
	modeIdx := -1
	for i := start + 1; i < end; i++ {
		if indented(lines[i]) && strings.HasPrefix(strings.TrimSpace(lines[i]), "mode:") {
			modeIdx = i
			break
		}
	}
	if modeIdx >= 0 {
		lines[modeIdx] = indent + "mode: " + yamlScalar(mode)
	} else {
		lines = append(lines[:start+1], append([]string{indent + "mode: " + yamlScalar(mode)}, lines[start+1:]...)...)
	}
	return disk.WriteFileAtomic(path, []byte(strings.Join(lines, eol)), 0o644)
}

// FillExternalTrackerFields 把 cfg 里非空的字段补进已有段的空位。
//
// 与 SetTrackerMode 是并列关系而不是复用 SetExternalTracker：后者的语义是
// 「段已存在即拒绝覆盖」，而「老仓库切 online」必须在只改 mode 之后补齐
// type/owner/project/token_env——缺字段的段过不了 Validate，online 模式会直接
// 不可用。这里只写空位：用户手写的值、注释、base_url 逐字不动，键已在且有
// 值时连该行都不碰。
//
// 返回 changed 让调用方决定提示语：什么都没补时保持「只改 mode 一行」的现状。
func FillExternalTrackerFields(repoRoot string, cfg tracker.Config) (changed bool, err error) {
	cfg = cfg.Normalize()
	path := filepath.Join(disk.WorkflowDir(repoRoot), disk.FileConfig)
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("读不到 %s: %w", path, err)
	}
	eol := FileEOL(string(raw))
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	start, end, indent, found := externalTrackerSection(lines)
	if !found {
		return false, fmt.Errorf("config.yaml 没有 external_tracker 段——先运行 specrune init --tracker <local|online>")
	}

	keyLine := map[string]int{}
	for i := start + 1; i < end; i++ {
		if leadingIndent(lines[i]) != indent {
			continue // 段内更深层级（嵌套映射、序列）不属于顶层字段
		}
		key, _, hasValue := strings.Cut(strings.TrimSpace(lines[i]), ":")
		if !hasValue {
			continue
		}
		if _, seen := keyLine[strings.TrimSpace(key)]; !seen {
			keyLine[strings.TrimSpace(key)] = i
		}
	}

	want := []struct{ key, value string }{
		{"type", cfg.Type},
		{"owner", cfg.Owner},
		{"project", cfg.Project},
		{"token_env", cfg.TokenEnv},
		{"base_url", cfg.BaseURL},
		{"work_item_type", cfg.WorkItemType},
	}
	var missing []string
	for _, w := range want {
		if w.value == "" {
			continue
		}
		i, present := keyLine[w.key]
		if present {
			// 键在但值是空的（`owner:`、`owner: ''`、`owner: null`）也算空位，就地补上；
			// 已有值一律不动。就地替换保留该行原缩进与行尾注释：只改「值」是这一步
			// 的语义，把缩进或注释抹掉会让 diff 看上去改了两件不相干的事。
			if yamlValueIsEmpty(strings.TrimPrefix(strings.TrimSpace(lines[i]), w.key+":")) {
				lines[i] = leadingIndent(lines[i]) + w.key + ": " + yamlScalar(w.value) + trailingComment(lines[i])
				changed = true
			}
			continue
		}
		missing = append(missing, indent+w.key+": "+yamlScalar(w.value))
		changed = true
	}
	if !changed {
		return false, nil
	}
	// 追加在段尾：mode 必须继续是段内第一条，追加顺序与 formatExternalTrackerSection 一致。
	// 段尾的尾随空行要留在后面（文件末尾的换行、段间空行），否则新键会被塞到
	// 一个空行块的下一行，看上去像两段。
	at := end
	for at > start+1 && strings.TrimSpace(lines[at-1]) == "" {
		at--
	}
	lines = slices.Insert(lines, at, missing...)
	return true, disk.WriteFileAtomic(path, []byte(strings.Join(lines, eol)), 0o644)
}

// externalTrackerSection 定位 external_tracker 段的行范围 [start, end) 与子键缩进。
//
// 段结束 = 下一个顶格非空非注释行。两个写函数共用它，避免各扫一遍把边界判歪
// （SetTrackerMode 漏了 mode 行、FillExternalTrackerFields 把后面的段当成本段）。
//
// indent 是段内第一个子键的前导空白，写回时必须用它而不是写死两个空格：手写或
// 工具生成的 4 空格缩进文件里插一行 2 空格会造出缩进不一致，YAML 子集解析器
// 直接报「缩进意外加深」，整份 config.yaml 从此读不出来。
func externalTrackerSection(lines []string) (start, end int, indent string, ok bool) {
	for i, line := range lines {
		if strings.TrimRight(line, " \t") != "external_tracker:" {
			continue
		}
		start, end = i, len(lines)
		for j := i + 1; j < len(lines); j++ {
			trimmed := strings.TrimSpace(lines[j])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if lines[j] == trimmed { // 顶格 → 段结束
				end = j
				break
			}
			if indent == "" {
				indent = leadingIndent(lines[j])
			}
		}
		if indent == "" {
			indent = "  "
		}
		return start, end, indent, true
	}
	return 0, 0, "", false
}

// leadingIndent 返回行的前导空白（空格或制表符），没有则返回空串。
func leadingIndent(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	return line[:len(line)-len(trimmed)]
}

// yamlValueIsEmpty 判断 `key:` 后面的取值是不是空的。
//
// 空行尾、两个单引号、双引号、`null`、`~` 解析出来都是空，只认字面空串会让
// `owner: <两个单引号>` 被当成已有值——段于是永远过不了 Validate，而没有任何入口
// 能把那个空引号改掉。
func yamlValueIsEmpty(raw string) bool {
	s := strings.TrimSpace(stripYAMLComment(raw))
	switch strings.ToLower(s) {
	case "", "''", `""`, "null", "~":
		return true
	}
	return false
}

// trailingComment 返回行尾注释（含前面原有的空白），没有则返回空串。
//
// 用 stripYAMLComment 的长度差定位：那个函数已经处理了引号里的 `#`，再写一遍
// 扫描会得到两套判据。它停在自己找到的那个 `#` 上，所以先去掉尾空白再切，才能
// 把值前面的空白留在注释前缀里——少了这个空格，拼回来就是 `owner: o# 注释`，
// 而 stripYAMLComment 只在 `#` 前是空白时认注释，解析结果于是成了 `o# 注释`。
func trailingComment(line string) string {
	stripped := strings.TrimRight(stripYAMLComment(line), " \t")
	if len(stripped) >= len(line) {
		return ""
	}
	rest := line[len(stripped):]
	if strings.TrimSpace(rest) == "" {
		// 只有尾随空白，不是注释；保留它只会凭空造出 diff。
		return ""
	}
	return rest
}

// FileEOL 返回文件的主导行尾。CRLF 文件里插入 LF 会得到混排 diff，而
// config.yaml 是入库文件——换行形式变了等于整份文件被改。
func FileEOL(s string) string {
	if strings.Contains(s, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// withEOL 把按 \n 拼出来的文本换成目标行尾。
func withEOL(s, eol string) string {
	if eol == "\n" {
		return s
	}
	return strings.ReplaceAll(s, "\n", eol)
}

func formatExternalTrackerSection(cfg tracker.Config) string {
	var b strings.Builder
	b.WriteString("#-------------------------------------------------------------------------------\n")
	b.WriteString("# External Task Tracker\n")
	b.WriteString("#-------------------------------------------------------------------------------\n")
	b.WriteString("# 把本地任务与外部平台 issue/work item 关联（git-host / agent-native 追踪器）。\n")
	b.WriteString("# mode: local（缺省）= 本地 md 权威、issue 是镜像；online = issue 权威、本地只留身份文件。\n")
	b.WriteString("# token 只从 env 读（token_env 指向的变量），绝不写入本文件。\n")
	b.WriteString("external_tracker:\n")
	if cfg.Mode != "" {
		b.WriteString("  mode: " + yamlScalar(cfg.Mode) + "\n")
	}
	b.WriteString("  type: " + yamlScalar(cfg.Type) + "\n")
	b.WriteString("  owner: " + yamlScalar(cfg.Owner) + "\n")
	b.WriteString("  project: " + yamlScalar(cfg.Project) + "\n")
	b.WriteString("  token_env: " + yamlScalar(cfg.TokenEnv) + "\n")
	if cfg.BaseURL != "" {
		b.WriteString("  base_url: " + yamlScalar(cfg.BaseURL) + "\n")
	}
	if cfg.WorkItemType != "" {
		b.WriteString("  work_item_type: " + yamlScalar(cfg.WorkItemType) + "\n")
	}
	return b.String()
}

// yamlScalar 生成解析器可读的 YAML 标量。
func yamlScalar(s string) string {
	if s == "" {
		return "''"
	}
	if strings.ContainsAny(s, " :#'\"") {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
}

// hasTopLevelKey 判断顶层键是否存在（只认行首、无缩进、非注释的 key: 行）。
func hasTopLevelKey(content, key string) bool {
	prefix := key + ":"
	for line := range strings.SplitSeq(content, "\n") {
		trimmed := strings.TrimRight(line, "\r")
		if strings.TrimSpace(trimmed) == "" {
			continue
		}
		if strings.HasPrefix(trimmed, " ") || strings.HasPrefix(trimmed, "\t") {
			continue
		}
		t := strings.TrimSpace(trimmed)
		if strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}
