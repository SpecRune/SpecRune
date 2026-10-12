package trellis

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"specrune/internal/trellis/assets"
	"specrune/internal/trellis/ccplatform"
)

// InstallClaudePlatform 把 Claude Code 平台的适配资产落到仓库里。
//
// 落四样东西：
//   - `.claude/agents/specrune-*.md`        子代理定义（pull 指令版，见 ccplatform 包注释）
//   - `.claude/commands/specrune-*.md`      命令（正文在 assets 包，包 description frontmatter）
//   - `.claude/skills/<name>/…`             技能副本（宿主不扫共享根，见下）
//   - `.claude/settings.json`               事件 hook 与 env 键（键级合并）
//
// 技能要单独落一份：Claude Code 只扫 `.claude/skills/`，不像 OpenCode 那样
// 兼容共享根 `.agents/skills/`。正文仍是 assets 单源，这里只是拷贝落位——
// 与命令「按平台各落一份、登记落位不复制内容」同一先例（任务 prd D5）。
//
// 与 Pi 同款的两段式：生成物按 force 覆盖；settings.json 是**用户的文件**，
// 只做合并。一个 init 把用户自己配的 hooks 冲掉，是那种「跑完看起来成功
// 了、损失要等两天后才被发现」的破坏。
func InstallClaudePlatform(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	res := &PlatformInstallResult{}

	writeGenerated := func(rel, content string) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			// 跳过分支只在磁盘内容与本次模板逐字节一致时认领：内容不同说明
			// 用户改过它，重记哈希会把那份改动刷成基线，后续 update 判成
			// auto-update 静默覆盖。已有的旧基线条目由 InitializeHashes 的
			// Merge 保留，不因这里不认领而丢失。
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(content) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if err := WriteFileAtomic(abs, []byte(content), 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		if existed {
			res.Updated = append(res.Updated, rel)
		} else {
			res.Created = append(res.Created, rel)
		}
		return nil
	}

	for _, a := range ccplatform.Agents() {
		if err := writeGenerated(ccplatform.AgentDir+"/"+a.Name, a.Content); err != nil {
			return nil, err
		}
	}
	// 文件名加 `specrune-` 前缀做命名空间：Claude Code 里子目录不构成命令
	// 前缀（commands/trellis/start.md 注册的是 /start），裸名会与用户自有
	// 命令撞名。`/specrune-start` 与 Pi 侧同名命令指向同一份正文。
	for _, c := range assets.Commands() {
		rel := ccplatform.CommandDir + "/specrune-" + c.Name + ".md"
		if err := writeGenerated(rel, ccplatform.CommandFile(c.Name, c.Content)); err != nil {
			return nil, err
		}
	}
	for _, s := range assets.Skills() {
		rel := ccplatform.SkillsDir + "/" + s.Name + "/" + s.Rel
		if err := writeGenerated(rel, s.Content); err != nil {
			return nil, err
		}
	}

	// `.claude/settings.json` 是混合所有权文件：我们在里面追加自己的 hook
	// 条目与 env 键，用户的其它配置必须留着。它因此**必须**进清单——
	// uninstall 走的是「摘除」而不是「删除」，而没有清单条目时规划器根本
	// 看不到这个文件，我们装的 hooks 就永远留着了。
	rel, action, note, err := mergeClaudeSettings(repoRoot)
	if err != nil {
		return nil, err
	}
	// 认领门禁：只有「我们写了它」（created / updated）或「磁盘已等于合并
	// 目标、无需改动」（skipped 且无备注）才记入清单。结构不可控的跳过
	// （skipped 且有备注，如非法 JSON）不得认领——那会把一份我们没写过的
	// 内容记成基线；已有的旧条目由 InitializeHashes 的 Merge 保留。
	if action != "skipped" || note == "" {
		recorder.Record(rel)
	}
	if note != "" {
		res.Notes = append(res.Notes, note)
	}
	switch action {
	case "created":
		res.Created = append(res.Created, rel)
	case "updated":
		res.Updated = append(res.Updated, rel)
	default:
		res.Skipped = append(res.Skipped, rel)
	}

	return res, nil
}

// claudeSessionMatchers 是 SessionStart 事件要确保存在的 matcher 集合。
//
// 不含 resume：resume 时对话上下文已经带着上一场的注入块，再注一遍只会
// 重复；clear / compact 之后上下文被清空，需要重新注入（任务 design §2）。
var claudeSessionMatchers = []string{"startup", "clear", "compact"}

// mergeClaudeSettings 把 specrune 的 hook 条目与 env 键并进
// `.claude/settings.json`。
//
// 返回 (相对路径, 动作, 备注, 错误)，动作取 created / updated / skipped，
// 与 mergePiSettings 同一契约：备注非空而动作是 skipped 时，备注就是
// 「为什么没动这个文件」的可执行指引。
func mergeClaudeSettings(repoRoot string) (string, string, string, error) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(ccplatform.SettingsPath))
	rel := ccplatform.SettingsPath

	raw, err := os.ReadFile(abs)
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		if err := WriteFileAtomic(abs, []byte(ccplatform.SettingsJSON()), 0o644); err != nil {
			return rel, "", "", fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		return rel, "created", "", nil
	}

	var doc map[string]any
	if jerr := json.Unmarshal(raw, &doc); jerr != nil {
		// 解析不了就不能动它。此时我们不知道要保留哪些键，任何写入
		// 都可能是丢掉用户配置——宁可留原文件并给出可执行的指引。
		return rel, "skipped", fmt.Sprintf(
			"%s 不是合法 JSON，已保留原文件未改动；请手工把 %q 加进 hooks（解析错误：%v）",
			rel, ccplatform.HookCommand, jerr,
		), nil
	}
	if doc == nil {
		doc = map[string]any{}
	}

	note, changed, ok := mergeClaudeSettingsDoc(doc)
	if !ok {
		return rel, "skipped", note, nil
	}
	if !changed {
		return rel, "skipped", "", nil
	}
	out, merr := json.MarshalIndent(doc, "", "  ")
	if merr != nil {
		return rel, "skipped", "", fmt.Errorf("序列化 %s 失败: %w", rel, merr)
	}
	out = append(out, '\n')
	if werr := WriteFileAtomic(abs, out, 0o644); werr != nil {
		return rel, "", "", fmt.Errorf("写入 %s 失败: %w", rel, werr)
	}
	return rel, "updated", "", nil
}

// mergeClaudeSettingsDoc 是 settings.json 的键级合并内核（纯函数，doc 进）。
//
// init 的写盘合并（mergeClaudeSettings）与 update 的目标计算
// （ClaudeSettingsUpdateTemplate）必须共用它：两处各写一遍合并语义，症状就是
// 「init 保住了用户键、update 用出厂模板把它冲掉」——那正是本内核要消灭的缺陷。
//
// 返回 (备注, 是否改动, 是否可合并)。备注非空且 ok=false 时说明结构不可控的
// 原因，写盘包装据此拼出可执行指引。
func mergeClaudeSettingsDoc(doc map[string]any) (string, bool, bool) {
	hooks, hooksOK := ensureMap(doc, "hooks")
	if !hooksOK {
		return fmt.Sprintf(
			"%s 里的 hooks 不是对象，已保留原文件未改动；请手工把 %q 加进 hooks",
			ccplatform.SettingsPath, ccplatform.HookCommand,
		), false, false
	}
	env, envOK := ensureMap(doc, "env")
	if !envOK {
		return fmt.Sprintf(
			"%s 里的 env 不是对象，已保留原文件未改动；请手工加入 CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR",
			ccplatform.SettingsPath,
		), false, false
	}

	changed := false

	// SessionStart 按 matcher 确保三条分组各含一条我们的命令；
	// UserPromptSubmit 无 matcher 概念，确保任一分组里有一条即可。
	for _, matcher := range claudeSessionMatchers {
		if c := ensureHookEntry(hooks, "SessionStart", matcher, 30); c {
			changed = true
		}
	}
	if ensureHookEntry(hooks, "UserPromptSubmit", "", 15) {
		changed = true
	}

	// env 键只在用户未设时补：用户显式关掉（设成别的值）是他们的决定，
	// 覆盖它等于替用户改主意。
	const envKey = "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR"
	if _, set := env[envKey]; !set {
		env[envKey] = "1"
		changed = true
	}
	return "", changed, true
}

// ClaudeSettingsUpdateTemplate 计算 update 场景下 `.claude/settings.json` 的目标内容。
//
// 与 CodexHooksUpdateTemplate 同一契约：从**当前磁盘内容**出发做键级合并
// （保留用户键、补齐我方条目），而不是拿出厂模板——出厂模板会把用户配置冲掉，
// 而 update 一旦把差异判成「模板升级」就静默覆盖。合并内核与 init 侧同源。
//
// 返回 (目标内容, 是否可合并)。不可合并（非法 JSON / hooks、env 结构不可控）时
// 返回 (current, false)，调用方不得把该路径放进模板集。
func ClaudeSettingsUpdateTemplate(current string) (string, bool) {
	var doc map[string]any
	if json.Unmarshal([]byte(current), &doc) != nil {
		return current, false
	}
	if doc == nil {
		doc = map[string]any{}
	}
	if _, changed, ok := mergeClaudeSettingsDoc(doc); !ok {
		return current, false
	} else if !changed {
		// 无需改动时目标就是磁盘原文：字节形态原样返回，AnalyzeChanges 判
		// Unchanged、零写入（用户自己的格式也一并保留）。
		return current, true
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return current, false
	}
	return string(append(out, '\n')), true
}

// ensureMap 取 doc[key] 为 map[string]any，缺失则建空表。
//
// 返回 false 表示键存在但不是对象——那是用户的结构，动它等于丢配置，
// 调用方应跳过整个文件。
func ensureMap(doc map[string]any, key string) (map[string]any, bool) {
	if v, ok := doc[key]; ok && v != nil {
		m, isMap := v.(map[string]any)
		if !isMap {
			return nil, false
		}
		return m, true
	}
	m := map[string]any{}
	doc[key] = m
	return m, true
}

// ensureHookEntry 确保事件里有一条我们的命令，返回是否改动。
//
// 结构是 Claude Code 的 matcher 分组：[{matcher, hooks: [{command…}]}]。
// 幂等判据与分组方式有关，分两支：
//   - 带 matcher 的事件（SessionStart）：每个 matcher 各自判——同 matcher
//     分组里已有我们的命令就不动，缺分组建分组、缺条目往该分组补。判据
//     是 command 等于 HookCommand 而不是整个条目相等，用户改过 timeout
//     不该导致重复追加。用户把条目挪进别的 matcher 分组是他们的结构，
//     不动它，只补齐我们自己那几个。
//   - 无 matcher 的事件（UserPromptSubmit）：该事件不分 matcher，任一
//     分组里已有即视为已装，避免重复追加裸分组。
func ensureHookEntry(hooks map[string]any, event, matcher string, timeout int) bool {
	groups, ok := hooks[event].([]any)
	if !ok {
		groups = []any{}
	}

	entry := map[string]any{
		"type":    "command",
		"command": ccplatform.HookCommand,
		"timeout": timeout,
	}

	if matcher == "" {
		if slices.ContainsFunc(groups, hasHookCommand) {
			return false
		}
		hooks[event] = append(groups, map[string]any{"hooks": []any{entry}})
		return true
	}

	idx := -1
	for i, g := range groups {
		// 非对象元素（用户手写的畸形结构）不是我们的分组：跳过继续找。
		// 单值断言会 panic——而 update/ablate 的剪枝路径现在也会走到这里。
		group, isMap := g.(map[string]any)
		if !isMap {
			continue
		}
		if m, _ := group["matcher"].(string); m == matcher {
			idx = i
			break
		}
	}
	if idx >= 0 {
		g := groups[idx].(map[string]any)
		if hasHookCommand(g) {
			return false
		}
		inner, ok := g["hooks"].([]any)
		if !ok {
			inner = []any{}
		}
		g["hooks"] = append(inner, entry)
	} else {
		groups = append(groups, map[string]any{
			"matcher": matcher,
			"hooks":   []any{entry},
		})
	}
	hooks[event] = groups
	return true
}

// hasHookCommand 判断一个 matcher 分组里是否已有我们的命令条目。
func hasHookCommand(group any) bool {
	g, ok := group.(map[string]any)
	if !ok {
		return false
	}
	inner, ok := g["hooks"].([]any)
	if !ok {
		return false
	}
	for _, e := range inner {
		// 非对象条目同样不是我们的命令：跳过，不得单值断言 panic。
		entry, isMap := e.(map[string]any)
		if !isMap {
			continue
		}
		if cmd, _ := entry["command"].(string); cmd == ccplatform.HookCommand {
			return true
		}
	}
	return false
}

// ---- 平台注册（platform.go registry） ----

// ccPlatform 把 Claude Code 的接线收进平台 registry。
type ccPlatform struct{}

func (ccPlatform) ID() string          { return "claude" }
func (ccPlatform) Desc() string        { return "Claude Code 事件 hooks（.claude/）" }
func (ccPlatform) DefaultOn() bool     { return true }
func (ccPlatform) DisplayName() string { return "Claude Code" }
func (ccPlatform) ConfigDir() string   { return ccplatform.PlatformDir }

func (ccPlatform) Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	return InstallClaudePlatform(repoRoot, force, recorder)
}

// Templates 落位由 ccplatform 自描述（fork 自有平台注册点）。
func (ccPlatform) Templates() map[string]string { return ccplatform.TemplateEntries() }

func (ccPlatform) StructuredFileSpec() *StructuredFileSpec {
	return &StructuredFileSpec{
		PosixPath: ccplatform.SettingsPath,
		Reason:    "移除 specrune 的 hook 条目与 env 键，保留用户的其它配置",
		Scrub:     ScrubClaudeSettings,
	}
}

func init() { RegisterPlatform(ccPlatform{}) }
