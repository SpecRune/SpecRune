package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"specrune/internal/trellis"
)

// =============================================================================
// agent 定义加载
// =============================================================================
//
// `.trellis/agents/<name>.md` = YAML frontmatter（被 `---` 夹住）+ markdown 正文。
// 正文就是注入 worker 的系统提示词。
//
//   ---
//   name: architect
//   description: System architect ...
//   provider: claude       # claude | codex；作为 --provider 的默认值
//   model: claude-opus-4-7 # CLI 特定的 model id；可选
//   labels: [design]       # 可选元数据
//   ---
//
//   You are a senior system architect ...
//
// frontmatter 里不认识的字段会被保留成元数据，但 channel 运行时忽略它们
// （别的 Trellis 层可能要读）。

// AgentDefinition 是一份 agent 定义。
type AgentDefinition struct {
	Name         string
	Description  string
	Provider     string
	Model        string
	Labels       []string
	SystemPrompt string
	Raw          map[string]string
	FilePath     string
}

var frontmatterFenceRe = regexp.MustCompile(`(?s)^---\s*\n(.*?)\n---\s*\n?(.*)$`)
var safeAgentNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// findAgentFile 定位 agent 文件，找不到返回 ("", nil)。
//
// 名字必须先过 `^[A-Za-z0-9._-]+$`。没有这道闸，`--agent ../../etc/passwd`
// 就能把宿主机上任意文件读进 worker 的系统提示词里——而系统提示词是我们唯一
// 完全信任、不会被当成人输入来审查的文本。
func findAgentFile(name, cwd string, trustedRoots []string) (string, error) {
	if !safeAgentNameRe.MatchString(name) {
		return "", fmt.Errorf("Agent name '%s' is not allowed (must match %s)", name, safeAgentNameRe.String())
	}
	agentsRoot := filepath.Join(cwd, trellis.DirWorkflow, "agents")
	candidates := []string{
		filepath.Join(agentsRoot, name+".md"),
		filepath.Join(agentsRoot, name, "AGENT.md"),
	}
	for _, p := range candidates {
		// 纵深防御：确认解析后的路径仍在 agentsRoot（或某个可信根）之下。
		// 这条兜底是为了容纳「`.trellis/agents` 本身是经过可信 `.trellis`
		// 符号链接到达的」这种情况。
		real := p
		if _, err := os.Stat(p); err == nil {
			if r, err := filepath.EvalSymlinks(p); err == nil {
				real = r
			}
		}
		if !isUnderRoot(real, agentsRoot) && !underAnyRoot(real, trustedRoots) {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", nil
}

// loadAgent 读一份 agent 定义。
func loadAgent(name, cwd string, trustedRoots []string) (AgentDefinition, error) {
	file, err := findAgentFile(name, cwd, trustedRoots)
	if err != nil {
		return AgentDefinition{}, err
	}
	if file == "" {
		return AgentDefinition{}, fmt.Errorf("Agent '%s' not found. Looked in:\n  %s\n  %s",
			name,
			filepath.Join(cwd, trellis.DirWorkflow, "agents", name+".md"),
			filepath.Join(cwd, trellis.DirWorkflow, "agents", name, "AGENT.md"))
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return AgentDefinition{}, err
	}
	m := frontmatterFenceRe.FindStringSubmatch(string(raw))
	if m == nil {
		return AgentDefinition{}, fmt.Errorf(
			"Agent '%s' at %s has no YAML frontmatter (expected --- ... --- block at top)", name, file)
	}
	fm := parseFrontmatter(m[1])
	body := strings.TrimSpace(m[2])

	def := AgentDefinition{
		Name:         name,
		SystemPrompt: body,
		Raw:          fm,
		FilePath:     file,
	}
	if v := strings.TrimSpace(fm["name"]); v != "" {
		def.Name = v
	}
	def.Description = strings.TrimSpace(fm["description"])
	def.Provider = normalizeProvider(fm["provider"])
	def.Model = strings.TrimSpace(fm["model"])
	if v := fm["labels"]; v != "" {
		v = strings.NewReplacer("[", "", "]", "").Replace(v)
		for _, part := range strings.Split(v, ",") {
			if s := strings.TrimSpace(part); s != "" {
				def.Labels = append(def.Labels, s)
			}
		}
	}
	return def, nil
}

func normalizeProvider(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "claude":
		return "claude"
	case "codex":
		return "codex"
	}
	return ""
}

// forbiddenFrontmatterKeys 是那些直接赋值会污染 Object.prototype 的键。
//
// Go 的 map 没有原型链，问题看起来不存在；但这段代码对齐的是一个**跨实现共享
// 的文件格式**，而别的读取方可能是 JS。把危险键挡在这里，等于替下游的所有
// 实现挡一次。
var forbiddenFrontmatterKeys = map[string]bool{"__proto__": true, "prototype": true, "constructor": true}

var frontmatterKeyRe = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*:\s*(.*)$`)
var blockContinuationRe = regexp.MustCompile(`^\S`)

// parseFrontmatter 解析我们预期的那种扁平 YAML 方言：
//
//	key: value
//	multiline_key: |
//	  line one
//	  line two
//
// 超出这个范围的列表 / 嵌套对象按原始字符串返回。
func parseFrontmatter(text string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(text, "\n")
	// 这里是 while 而不是 `for i++`：块标量分支在遇到第一个顶格行时要**停在
	// 那一行上**让外层重新解析它。写成自动自增的 for 会把紧跟在块标量后面的
	// 键整个吞掉——`description: |` 后面那行 `provider: codex` 就会消失，
	// 于是 worker 拿不到 provider，报错还是「缺 --provider」。
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			i++
			continue
		}
		m := frontmatterKeyRe.FindStringSubmatch(line)
		if m == nil {
			i++
			continue
		}
		key, inline := m[1], strings.TrimSpace(m[2])
		i++

		if forbiddenFrontmatterKeys[key] {
			fmt.Fprintf(os.Stderr, "[channel agent-loader] refusing dangerous frontmatter key '%s'\n", key)
			if inline == "|" || inline == ">" {
				for i < len(lines) && !blockContinuationRe.MatchString(lines[i]) {
					i++
				}
			}
			continue
		}

		if inline == "|" || inline == ">" {
			var block []string
			for i < len(lines) && !blockContinuationRe.MatchString(lines[i]) {
				block = append(block, strings.TrimPrefix(lines[i], "  "))
				i++
			}
			out[key] = strings.TrimSpace(strings.Join(block, "\n"))
			continue
		}
		out[key] = inline
	}
	return out
}

// =============================================================================
// 可信根
// =============================================================================
//
// 把 `.trellis/tasks` / `.trellis/workspace` 做成指向外部目录的符号链接是常见
// 用法，那样的话「必须在 cwd 之下」这条笼子会拒绝掉合法的上文文件。本模块
// 解出一组额外的可信 realpath 根——来自 `.trellis/config.yaml` 的
// `channel.trusted_context_dirs`，外加对 `.trellis/tasks` / `.trellis/workspace`
// 本身是顶层符号链接时的窄范围自动信任——从而在**不把笼子弱化成词法匹配**
// 的前提下接受那些路径。

var autoTrustEntries = []string{"tasks", "workspace"}

// channelTrustConfig 是 config.yaml 里的 channel 信任配置。
type channelTrustConfig struct {
	TrustedDirs       []string
	AutoTrustSymlinks *bool
}

// parseChannelTrustSection 解析 `channel.trusted_context_dirs` 与
// `channel.auto_trust_trellis_symlinks`。
func parseChannelTrustSection(content string) channelTrustConfig {
	var trusted []string
	var autoTrust *bool
	inChannel, inList := false, false

	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimRight(line, " \t")
		if strings.HasPrefix(strings.TrimSpace(trimmed), "#") {
			continue
		}
		if trimmed != "" {
			t := strings.TrimSpace(trimmed)
			if strings.HasPrefix(t, "channel:") && strings.TrimSpace(strings.TrimPrefix(t, "channel:")) == "" {
				inChannel, inList = true, false
				continue
			}
		}
		if !inChannel {
			continue
		}
		// 顶格（非空）结束 `channel:` 这一节。
		if strings.TrimSpace(trimmed) != "" && regexp.MustCompile(`^\S`).MatchString(line) {
			inChannel, inList = false, false
			continue
		}
		if strings.TrimSpace(trimmed) == "" {
			continue
		}
		if inList {
			if m := regexp.MustCompile(`^ {4}-\s*(.+)$`).FindStringSubmatch(trimmed); m != nil {
				if v := stripYAMLValue(m[1]); v != "" {
					trusted = append(trusted, v)
				}
				continue
			}
			inList = false
		}
		if regexp.MustCompile(`^ {2}trusted_context_dirs:\s*$`).MatchString(trimmed) {
			inList = true
			continue
		}
		if m := regexp.MustCompile(`^ {2}auto_trust_trellis_symlinks:\s*(.+)$`).FindStringSubmatch(trimmed); m != nil {
			switch strings.ToLower(stripYAMLValue(m[1])) {
			case "false":
				v := false
				autoTrust = &v
			case "true":
				v := true
				autoTrust = &v
			default:
				fmt.Fprintf(os.Stderr,
					"[channel] channel.auto_trust_trellis_symlinks: invalid value '%s', ignoring\n",
					stripYAMLValue(m[1]))
			}
			continue
		}
	}
	return channelTrustConfig{TrustedDirs: trusted, AutoTrustSymlinks: autoTrust}
}

// resolveTrustedRoots 解出全部可信 realpath 根（cwd 之外的补充）。
func resolveTrustedRoots(cwd string) []string {
	config := loadChannelTrustConfig(cwd)
	var roots []string
	for _, entry := range config.TrustedDirs {
		resolved, err := filepath.EvalSymlinks(filepath.Join(cwd, entry))
		if err != nil {
			fmt.Fprintf(os.Stderr,
				"[channel] channel.trusted_context_dirs: entry not found or invalid, skipping: %s\n", entry)
			continue
		}
		roots = append(roots, resolved)
	}
	if config.AutoTrustSymlinks == nil || *config.AutoTrustSymlinks {
		for _, entryName := range autoTrustEntries {
			entryPath := filepath.Join(cwd, trellis.DirWorkflow, entryName)
			info, err := os.Lstat(entryPath)
			if err != nil || info.Mode()&os.ModeSymlink == 0 {
				continue
			}
			if real, err := filepath.EvalSymlinks(entryPath); err == nil {
				roots = append(roots, real)
			}
		}
	}
	// 去重，保持首次出现顺序。
	seen := map[string]bool{}
	var out []string
	for _, r := range roots {
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

func loadChannelTrustConfig(cwd string) channelTrustConfig {
	data, err := os.ReadFile(filepath.Join(cwd, trellis.DirWorkflow, trellis.FileConfig))
	if err != nil {
		return channelTrustConfig{}
	}
	return parseChannelTrustSection(string(data))
}

// =============================================================================
// 上下文装配
// =============================================================================
//
// --file <path-or-glob>   直接把一个文件塞进 worker 的系统提示词
// --jsonl <path>          解析一个 Trellis jsonl 清单，每行是
//                         {"file": "<path>", "reason": "<why>"}，把引用到的每个
//                         文件都塞进去（reason 成为头部的一部分）
//
// 所有路径相对 `cwd`（spawn 调用方的工作目录）解析。缺失文件只在 stderr 上
// 警告，不致命。每个块都带一个头部，模型才能把内容归因到来源文件。

const (
	maxPerFileBytes  = 1_000_000
	warnPerFileBytes = 200_000
	warnTotalBytes   = 500_000
)

// isUnderRoot 判断 real 是不是 root 本身或其后代。
func isUnderRoot(real, root string) bool {
	return real == root || strings.HasPrefix(real, root+string(filepath.Separator))
}

func underAnyRoot(real string, roots []string) bool {
	for _, r := range roots {
		if isUnderRoot(real, r) {
			return true
		}
	}
	return false
}

// jailedRealpath 路径穿越闸：把 target 与 cwd 都解析成 realpath，确认 target
// 是 cwd（或某个可信根）的后代。
//
// 它会挡住 cwd 之外的绝对路径、`..` 逃逸、以及指向外部的符号链接。返回
// 解析后的 realpath；被挡住时返回 "" 并在 stderr 上警告。
func jailedRealpath(target, cwd string, trustedRoots []string) string {
	cwdReal, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		cwdReal = cwd
	}
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		// 目标不存在 —— 回落到词法解析。存在性检查在后面；这里只需要保证
		// 词法形式仍在笼子里。
		real, _ = filepath.Abs(target)
	}
	if !isUnderRoot(real, cwdReal) && !underAnyRoot(real, trustedRoots) {
		rel, _ := filepath.Rel(cwd, target)
		if rel == "" {
			rel = target
		}
		fmt.Fprintf(os.Stderr,
			"[channel spawn] context path escapes cwd, refusing: %s "+
				"(add its real directory to channel.trusted_context_dirs in .trellis/config.yaml to allow)\n", rel)
		return ""
	}
	return real
}

var controlCharRe = regexp.MustCompile("[\r\n\x00-\x08\x0b-\x1f\x7f]")

// safeHeader 去掉会破坏系统提示词头部行的控制字符。
func safeHeader(s string) string {
	return controlCharRe.ReplaceAllString(s, " ")
}

// AssembledContext 是装配好的上下文。
type AssembledContext struct {
	// Prompt 是 `# CONTEXT FILES` 的正文（没加载到东西时为空串）。
	Prompt string
	// Paths 是真正被注入的每个文件的相对路径，会挂到 `spawned` 上。
	Paths []string
	// Manifests 是被处理过的每个 --jsonl 清单的相对路径——**无论清单是否
	// 产生了条目**都记录，这样用户能看到「我传了 --jsonl X，但它里面没东西」。
	Manifests []string
}

type contextBlock struct {
	Path    string
	Source  string
	Reason  string
	Content string
}

// assembleContext 把 --file / --jsonl 解析成一个拼接好的上下文字符串。
func assembleContext(cwd string, files, jsonls, trustedRoots []string) AssembledContext {
	var blocks []contextBlock
	var manifests []string

	for _, spec := range files {
		for _, resolved := range expandGlob(cwd, spec) {
			jailed := jailedRealpath(resolved, cwd, trustedRoots)
			if jailed == "" {
				continue
			}
			if block, ok := readFileBlock(jailed, cwd, "file", "", trustedRoots); ok {
				blocks = append(blocks, block)
			}
		}
	}

	for _, jsonlPath := range jsonls {
		abs := jsonlPath
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, jsonlPath)
		}
		jailed := jailedRealpath(abs, cwd, trustedRoots)
		if jailed == "" {
			continue
		}
		if _, err := os.Stat(jailed); err != nil {
			fmt.Fprintf(os.Stderr, "[channel spawn] --jsonl: file not found, skipping: %s\n", jsonlPath)
			continue
		}
		// 在消费条目**之前**记录清单路径，这样即使清单是空的，spawned 事件
		// 也能反映「用户传了这个清单」。
		if rel, err := filepath.Rel(cwd, jailed); err == nil {
			manifests = append(manifests, rel)
		} else {
			manifests = append(manifests, jsonlPath)
		}
		lines, err := readFileLines(jailed)
		if err != nil {
			continue
		}
		for _, line := range lines {
			t := strings.TrimSpace(line)
			if t == "" {
				continue
			}
			var obj struct {
				File    string `json:"file"`
				Reason  string `json:"reason"`
				Example *any   `json:"_example"`
			}
			if err := json.Unmarshal([]byte(t), &obj); err != nil {
				fmt.Fprintf(os.Stderr, "[channel spawn] --jsonl: skipping unparseable line in %s\n", jsonlPath)
				continue
			}
			if obj.Example != nil {
				continue
			}
			if obj.File == "" {
				continue
			}
			target := obj.File
			if !filepath.IsAbs(target) {
				target = filepath.Join(cwd, target)
			}
			jailedTarget := jailedRealpath(target, cwd, trustedRoots)
			if jailedTarget == "" {
				continue
			}
			if block, ok := readFileBlock(jailedTarget, cwd, "jsonl", obj.Reason, trustedRoots); ok {
				blocks = append(blocks, block)
			}
		}
	}

	if len(blocks) == 0 {
		return AssembledContext{Manifests: manifests}
	}

	// 用字节数而不是字符数统计：用户是按字节付 token 的，按字符统计会在
	// CJK / emoji 上严重低估真实开销。
	total := 0
	for _, b := range blocks {
		total += len(b.Content)
	}
	if total > warnTotalBytes {
		fmt.Fprintf(os.Stderr,
			"[channel spawn] warning: context is %dKB across %d files — large system prompt may exceed model context\n",
			total/1024, len(blocks))
	}

	promptParts := make([]string, 0, len(blocks))
	paths := make([]string, 0, len(blocks))
	for _, b := range blocks {
		promptParts = append(promptParts, formatContextBlock(b))
		paths = append(paths, b.Path)
	}
	return AssembledContext{
		Prompt:    strings.Join(promptParts, "\n\n---\n\n"),
		Paths:     paths,
		Manifests: manifests,
	}
}

func formatContextBlock(b contextBlock) string {
	safePath := safeHeader(b.Path)
	header := "# Context: " + safePath
	if b.Source == "jsonl" && b.Reason != "" {
		header += "\n# Reason: " + safeHeader(b.Reason)
	}
	return header + "\n\n" + strings.TrimRight(b.Content, " \t\r\n")
}

// readFileLines 逐行读一个文件（带 \n 已在返回值里去掉）。
func readFileLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, line := range strings.Split(string(data), "\n") {
		out = append(out, strings.TrimSuffix(line, "\r"))
	}
	return out, nil
}

// readFileBlock 读一个已过笼子检查的文件，返回它的上下文块。
func readFileBlock(absPath, cwd, source, reason string, trustedRoots []string) (contextBlock, bool) {
	rel := relOrSelf(cwd, absPath)
	if _, err := os.Stat(absPath); err != nil {
		fmt.Fprintf(os.Stderr, "[channel spawn] --%s: file not found, skipping: %s\n", source, rel)
		return contextBlock{}, false
	}
	// 先 lstat：如果是符号链接，jailedRealpath 里的 realpath 已经验证过目标
	// 仍在 cwd 之内。下面这段是纵深防御——防 TOCTOU 竞态，重新验证一次，
	// 而不是盲信上一次的结果。
	if info, err := os.Lstat(absPath); err == nil && info.Mode()&os.ModeSymlink != 0 {
		real, err := filepath.EvalSymlinks(absPath)
		if err != nil {
			real = absPath
		}
		cwdReal, err := filepath.EvalSymlinks(cwd)
		if err != nil {
			cwdReal = cwd
		}
		if !isUnderRoot(real, cwdReal) && !underAnyRoot(real, trustedRoots) {
			fmt.Fprintf(os.Stderr, "[channel spawn] --%s: refusing unresolved symlink: %s\n", source, rel)
			return contextBlock{}, false
		}
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return contextBlock{}, false
	}
	if !info.Mode().IsRegular() {
		return contextBlock{}, false
	}
	if info.Size() > maxPerFileBytes {
		fmt.Fprintf(os.Stderr,
			"[channel spawn] --%s: file too large (%dKB > %dKB cap), skipping: %s\n",
			source, info.Size()/1024, maxPerFileBytes/1024, rel)
		return contextBlock{}, false
	}
	if info.Size() > warnPerFileBytes {
		fmt.Fprintf(os.Stderr, "[channel spawn] warning: large file (%dKB) included: %s\n", info.Size()/1024, rel)
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return contextBlock{}, false
	}
	return contextBlock{Path: rel, Source: source, Reason: reason, Content: string(data)}, true
}

func relOrSelf(cwd, abs string) string {
	rel, err := filepath.Rel(cwd, abs)
	if err != nil || rel == "" {
		return abs
	}
	return rel
}

// =============================================================================
// 最小 glob
// =============================================================================
//
// 支持：
//
//	foo/bar.md        — 字面路径
//	foo/*.md          — 单层通配
//	foo/**/*.md       — 递归子树
//
// 不追求完整 POSIX 语义——`?`、`{a,b}`、字符类都不在 MVP 范围内。

var globMetaRe = regexp.MustCompile(`[*?[]`)

func expandGlob(cwd, spec string) []string {
	if !globMetaRe.MatchString(spec) {
		abs := spec
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, spec)
		}
		return []string{abs}
	}
	segments := []string{}
	for _, s := range strings.Split(spec, "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}
	if len(strings.Split(spec, `\`)) > 1 {
		segments = []string{}
		for _, s := range strings.Split(spec, `\`) {
			if s != "" {
				segments = append(segments, s)
			}
		}
	}
	baseDir := cwd
	i := 0
	for i < len(segments) && !globMetaRe.MatchString(segments[i]) {
		baseDir = filepath.Join(baseDir, segments[i])
		i++
	}
	globSegs := segments[i:]
	if len(globSegs) == 0 {
		abs := spec
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, spec)
		}
		return []string{abs}
	}
	if _, err := os.Stat(baseDir); err != nil {
		rel, _ := filepath.Rel(cwd, baseDir)
		fmt.Fprintf(os.Stderr, "[channel spawn] --file: glob base not found: %s\n", rel)
		return nil
	}
	var matches []string
	walkGlob(baseDir, globSegs, &matches)
	if len(matches) == 0 {
		fmt.Fprintf(os.Stderr, "[channel spawn] --file: glob matched no files: %s\n", spec)
	}
	return matches
}

func walkGlob(dir string, segs []string, out *[]string) {
	if len(segs) == 0 {
		return
	}
	head, rest := segs[0], segs[1:]
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	if head == "**" {
		// ** 匹配零个或多个目录。
		// 零个的情况：试着从当前目录匹配 rest。
		if len(rest) > 0 {
			walkGlob(dir, rest, out)
		}
		for _, e := range entries {
			if e.IsDir() {
				walkGlob(filepath.Join(dir, e.Name()), segs, out)
			}
		}
		return
	}
	re := segmentToRegex(head)
	for _, e := range entries {
		if !re.MatchString(e.Name()) {
			continue
		}
		child := filepath.Join(dir, e.Name())
		if len(rest) == 0 {
			if !e.IsDir() {
				*out = append(*out, child)
			}
		} else if e.IsDir() {
			walkGlob(child, rest, out)
		}
	}
}

func segmentToRegex(seg string) *regexp.Regexp {
	var sb strings.Builder
	sb.WriteString("^")
	for _, ch := range seg {
		switch ch {
		case '*':
			sb.WriteString("[^/]*")
		case '?':
			sb.WriteString("[^/]")
		default:
			if strings.ContainsRune(".+()|^$\\{}[]", ch) {
				sb.WriteRune('\\')
			}
			sb.WriteRune(ch)
		}
	}
	sb.WriteString("$")
	return regexp.MustCompile(sb.String())
}
