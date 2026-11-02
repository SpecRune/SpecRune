package specrune

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"specrune/internal/specrune/codexplatform"
)

// InstallCodexPlatform installs Codex hooks and task agents without replacing user hooks.
func InstallCodexPlatform(root string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	res := &PlatformInstallResult{}
	for _, agent := range codexplatform.Agents() {
		rel := codexplatform.AgentDir + "/" + agent.Name
		abs := filepath.Join(root, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			// Only an exact template may be (re)claimed: re-recording the hash of a
			// modified file would poison the baseline and a later update would
			// silently auto-update over the user's edit.
			if raw, err := os.ReadFile(abs); err == nil && ComputeHash(string(raw)) == ComputeHash(agent.Content) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
		} else {
			if err := WriteFileAtomic(abs, []byte(agent.Content), 0o644); err != nil {
				return nil, fmt.Errorf("写入 %s 失败: %w", rel, err)
			}
			if existed {
				res.Updated = append(res.Updated, rel)
			} else {
				res.Created = append(res.Created, rel)
			}
			recorder.Record(rel)
		}
	}
	rel, action, note, err := mergeCodexHooks(root)
	if err != nil {
		return nil, err
	}
	if note != "" {
		res.Notes = append(res.Notes, note)
	}
	// A skipped file is ours only when it already contains our command groups.
	// Invalid or purely user-owned configs must never enter the removal manifest.
	owned := action != "skipped"
	if !owned {
		if raw, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); readErr == nil {
			owned = hasSpecRuneCodexHook(raw)
		}
	}
	if owned {
		recorder.Record(rel)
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

// CodexHooksUpdateTemplate keeps user-owned groups in the update target while
// replacing only SpecRune commands with the current embedded version. The bool
// reports whether the file can safely participate in update and hash repairs.
func CodexHooksUpdateTemplate(current string) (string, bool) {
	var doc, generated map[string]any
	if json.Unmarshal([]byte(current), &doc) != nil || doc == nil ||
		json.Unmarshal([]byte(codexplatform.HooksJSON()), &generated) != nil {
		return current, false
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		return current, false
	}
	ours := generated["hooks"].(map[string]any)
	for event := range ours {
		if _, ok := hooks[event].([]any); !ok && hooks[event] != nil {
			return current, false
		}
	}
	changed := false
	for event, value := range ours {
		groups, _ := hooks[event].([]any)
		expected := value.([]any)
		kept := make([]any, 0, len(groups)+len(expected))
		for _, group := range groups {
			if remaining := withoutSpecRuneCodexCommands(group); remaining != nil || !isSpecRuneCodexHook(group) {
				kept = append(kept, remaining)
			}
		}
		next := append(kept, expected...)
		if reflect.DeepEqual(groups, next) {
			continue
		}
		hooks[event] = next
		changed = true
	}
	if !changed {
		return current, true
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return current, false
	}
	return string(append(out, '\n')), true
}

func hasSpecRuneCodexHook(raw []byte) bool {
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return false
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		return false
	}
	for _, value := range hooks {
		groups, _ := value.([]any)
		if slices.ContainsFunc(groups, isSpecRuneCodexHook) {
			return true
		}
	}
	return false
}

// mergeCodexHooks owns only entries whose command is exactly specrune codex-hook.
func mergeCodexHooks(root string) (string, string, string, error) {
	rel := codexplatform.HooksPath
	abs := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(abs)
	if os.IsNotExist(err) {
		if err := WriteFileAtomic(abs, []byte(codexplatform.HooksJSON()), 0o644); err != nil {
			return rel, "", "", err
		}
		return rel, "created", "", nil
	}
	if err != nil {
		return rel, "", "", err
	}
	var doc, generated map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return rel, "skipped", rel + " 不是合法 JSON 对象，已保留原文件；请手工加入 SpecRune hooks", nil
	}
	if err := json.Unmarshal([]byte(codexplatform.HooksJSON()), &generated); err != nil {
		return rel, "", "", err
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok && doc["hooks"] != nil {
		return rel, "skipped", rel + " 的 hooks 不是对象，已保留原文件；请手工加入 SpecRune hooks", nil
	}
	if hooks == nil {
		hooks = map[string]any{}
	}
	ours := generated["hooks"].(map[string]any)
	changed := false
	for event, value := range ours {
		groups, ok := hooks[event].([]any)
		if !ok && hooks[event] != nil {
			return rel, "skipped", fmt.Sprintf("%s 的 %s 不是数组，已保留原文件", rel, event), nil
		}
		expected := value.([]any)
		// Presence under another matcher does not cover this event's intended scope.
		found := slices.ContainsFunc(groups, func(group any) bool {
			entry, ok := group.(map[string]any)
			return ok && isSpecRuneCodexHook(group) && reflect.DeepEqual(entry["matcher"], expected[0].(map[string]any)["matcher"])
		})
		if !found {
			kept := make([]any, 0, len(groups)+len(expected))
			for _, group := range groups {
				if remaining := withoutSpecRuneCodexCommands(group); remaining != nil || !isSpecRuneCodexHook(group) {
					kept = append(kept, remaining)
				}
			}
			hooks[event] = append(kept, expected...)
			changed = true
		}
	}
	if !changed {
		return rel, "skipped", "", nil
	}
	doc["hooks"] = hooks
	if _, ok := doc["description"]; !ok {
		doc["description"] = generated["description"]
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return rel, "", "", err
	}
	if err := WriteFileAtomic(abs, append(out, '\n'), 0o644); err != nil {
		return rel, "", "", err
	}
	return rel, "updated", "", nil
}

func isSpecRuneCodexHook(group any) bool {
	entry, ok := group.(map[string]any)
	if !ok {
		return false
	}
	commands, _ := entry["hooks"].([]any)
	return slices.ContainsFunc(commands, isSpecRuneCodexCommand)
}

func isSpecRuneCodexCommand(value any) bool {
	command, ok := value.(map[string]any)
	if !ok {
		return false
	}
	return strings.TrimSpace(fmt.Sprint(command["command"])) == "specrune codex-hook"
}

// Preserve group metadata and neighboring commands; discard an owned-only group.
func withoutSpecRuneCodexCommands(group any) any {
	if !isSpecRuneCodexHook(group) {
		return group
	}
	entry := group.(map[string]any)
	commands := entry["hooks"].([]any)
	kept := make([]any, 0, len(commands))
	for _, command := range commands {
		if !isSpecRuneCodexCommand(command) {
			kept = append(kept, command)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	remaining := maps.Clone(entry)
	remaining["hooks"] = kept
	return remaining
}

// ---- 平台注册（platform.go registry） ----

// codexPlatform 把 Codex 的接线收进平台 registry。
type codexPlatform struct{}

func (codexPlatform) ID() string          { return "codex" }
func (codexPlatform) Desc() string        { return "Codex 项目 hooks 与子代理（.codex/）" }
func (codexPlatform) DefaultOn() bool     { return false }
func (codexPlatform) DisplayName() string { return "Codex" }
func (codexPlatform) ConfigDir() string   { return codexplatform.PlatformDir }

// InstalledByMarker 认两种只有本工具会留下的痕迹（req:backend/storage-guidelines#platform-detection）：
// hooks.json 里的 `specrune codex-hook`，或我们登记过的子代理 TOML 落位。
//
// `.codex/` 目录不算证据——Codex 自己也建它。子代理只按 codexplatform.Agents() 登记的
// 文件名逐个查，用户自建的 agent TOML 不参与判定。
func (codexPlatform) InstalledByMarker(cwd string) bool {
	if raw, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(codexplatform.HooksPath))); err == nil {
		if hasSpecRuneCodexHook(raw) {
			return true
		}
	}
	for _, a := range codexplatform.Agents() {
		if fileExists(filepath.Join(cwd, filepath.FromSlash(codexplatform.AgentDir), a.Name)) {
			return true
		}
	}
	return false
}

func (codexPlatform) Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	res, err := InstallCodexPlatform(repoRoot, force, recorder)
	if err != nil {
		return nil, err
	}
	// hooks 是混合所有权文件，装完还要用户去 Codex 里确认信任；这条提示不能
	// 落在 scaffold 的 switch 里，否则以后加平台又会漏。
	res.Notes = append(res.Notes,
		"Codex 项目 hooks 首次运行需在 Codex 的 /hooks 中审阅并信任；命令 specrune 需在 PATH 中。")
	return res, nil
}

// Templates 登记 Codex 的落位：项目 hooks 与三个子代理 TOML。
func (codexPlatform) Templates() map[string]string {
	out := map[string]string{codexplatform.HooksPath: codexplatform.HooksJSON()}
	for _, a := range codexplatform.Agents() {
		out[codexplatform.AgentDir+"/"+a.Name] = a.Content
	}
	return out
}

func (codexPlatform) StructuredFileSpec() *StructuredFileSpec {
	return &StructuredFileSpec{
		PosixPath: codexplatform.HooksPath,
		Reason:    "移除 specrune 的 Codex hooks，保留用户的其它配置",
		Scrub:     ScrubCodexHooks,
	}
}

func init() { RegisterPlatform(codexPlatform{}) }
