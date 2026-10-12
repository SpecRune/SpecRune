package trellis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// import 的老 trellis 装配清理（10-04-import-assemble-legacy-cleanup）。
//
// 语义前提：CreateFullBackup 已把受管面全量快照——trellis-* 原件与
// .claude/settings.json 原文都在备份里，这里只负责删现场，restore =
// RestoreBackup 天然回拷。两个例外走单独通道：
//   - ~/AGENTS.md 是跨根文件，不在项目备份面里——先拷进备份（约定子
//     路径 ~/AGENTS.md，RestoreBackup 见 ~ 前缀展开到家目录）再修剪；
//   - settings.json 是混合所有权文件，只摘老条目不删文件（哲学对齐
//     ScrubClaudeSettings：解析不了就一字不动）。
//
// 老装配识别（npm 包 @mindfoldhq/trellis 模板实证）：受管四面里名字以
// trellis 开头的文件/目录；.claude/hooks/*.py 脚本不带前缀，但只有
// settings 里的老条目会引用它们——按引用删，不按目录扫（hooks/ 目录
// 可能混用户自己的脚本）。

// legacyManagedFaces 是清理扫描的受管面（与 import 报告的装配面一致）。
var legacyManagedFaces = []string{".claude", ".pi", ".opencode", ".agents"}

// AssembledManifestRel 记录 import 装配写入清单，restore 据此移除装配
// 产物（「恢复 = 回到导入前」要求 undo 装配）。放 .state/ 自写命名
// 空间——restore 读取在前、整目录移除在后，顺序由 RestoreBackup 保证。
const AssembledManifestRel = DirWorkflow + "/" + DirState + "/import-assembled.txt"

// BackupHomePrefix 是备份树里家目录文件的约定前缀（~/AGENTS.md 恢复时
// 展开到家目录下）。~ 是合法目录名，与项目相对路径天然不冲突。
const BackupHomePrefix = "~/"

// LegacyCleanupResult 是一次老装配清理的产物（Removed 相对项目根，POSIX）。
type LegacyCleanupResult struct {
	// Removed 删除的 trellis 前缀文件/目录 + 被老 hook 引用的脚本。
	Removed []string
	// SettingsPruned：.claude/settings.json 摘掉了老 hook 条目。
	SettingsPruned bool
	// HomeAgentsPruned：~/AGENTS.md 的 TRELLIS 全局块已修剪。
	HomeAgentsPruned bool
}

// LegacyTrellisCleanup 删受管四面内的老 trellis 装配、摘 settings 老
// hook 条目、修剪 ~/AGENTS.md 的 TRELLIS 块。幂等：无残留时全空转。
func LegacyTrellisCleanup(root, backupDir string) *LegacyCleanupResult {
	res := &LegacyCleanupResult{}
	for _, face := range legacyManagedFaces {
		res.Removed = append(res.Removed, removeTrellisPrefixed(filepath.Join(root, face), root, 0)...)
	}
	scripts, pruned := pruneLegacyClaudeSettings(root)
	res.SettingsPruned = pruned
	res.Removed = append(res.Removed, scripts...)
	sort.Strings(res.Removed)
	res.HomeAgentsPruned = trimHomeAgentsBlock(backupDir)
	return res
}

// removeTrellisPrefixed 删除 dir 下名字以 trellis 开头的文件/目录，
// 返回相对 root 的已删清单。目录命中即整删不再下钻；深度限 2——老装配
// 形态最深是「面/容器/trellis-*」（.claude/skills/trellis-*），更深的
// 已随目录整删，无限递归只会把扫描面无谓放大。
func removeTrellisPrefixed(dir, root string, depth int) []string {
	if depth > 2 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var removed []string
	for _, e := range entries {
		abs := filepath.Join(dir, e.Name())
		if strings.HasPrefix(e.Name(), "trellis") {
			if err := os.RemoveAll(abs); err != nil {
				continue
			}
			if rel, rerr := filepath.Rel(root, abs); rerr == nil {
				removed = append(removed, filepath.ToSlash(rel))
			}
			continue
		}
		if e.IsDir() {
			removed = append(removed, removeTrellisPrefixed(abs, root, depth+1)...)
		}
	}
	return removed
}

// legacyHookScripts 是老 trellis 装到 .claude/hooks/ 的脚本名（npm 包
// 模板实证）。判据用白名单而非裸路径：hooks/ 目录用户也可能自装脚本，
// 「指向 .claude/hooks/」一律摘会误伤。
var legacyHookScripts = []string{
	"session-start.py",
	"inject-spec-context.py",
	"inject-subagent-context.py",
	"inject-workflow-state.py",
	"statusline.py",
}

// isLegacyHookCommand 判定 hook command 是否老 trellis 痕迹：**命令位**是
// trellis（裸名或 basename 为 trellis 的绝对路径），或指向 .claude/hooks/
// 下的已知老脚本。specrune 的 HookCommand 是 "specrune hook-claude"
// （ccplatform/embed.go），两条判据都不命中。
//
// 判据收紧到命令位而不是裸子串：项目目录叫 trellis / my-trellis 时（导入
// 存量 Trellis 项目的场景很常见），用户 hook 里的绝对路径也含这串字——
// /home/u/trellis-app/.claude/hooks/mine.sh——裸子串会把它当老痕迹摘除，
// 连带引用的脚本被删，静默丢掉用户自己的 hook。
func isLegacyHookCommand(cmd string) bool {
	if toks := strings.Fields(cmd); len(toks) > 0 {
		name := strings.ToLower(filepath.Base(filepath.ToSlash(toks[0])))
		if name == "trellis" || name == "trellis.exe" {
			return true
		}
	}
	c := strings.ToLower(cmd)
	for _, s := range legacyHookScripts {
		if strings.Contains(c, ".claude/hooks/"+s) {
			return true
		}
	}
	return false
}

// legacyHookScriptRef 从 command 提取 .claude/hooks/*.py 引用（相对根）。
// 形如 "python3 .claude/hooks/session-start.py"；提不出返回空串。
func legacyHookScriptRef(cmd string) string {
	i := strings.Index(strings.ToLower(cmd), ".claude/hooks/")
	if i < 0 {
		return ""
	}
	rest := cmd[i:]
	if j := strings.IndexAny(rest, " \t'\""); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// pruneLegacyClaudeSettings 摘 .claude/settings.json 里指向老 trellis
// hook 的条目（分组 hooks 空了删分组、事件数组空了删事件键、hooks 对象
// 空了删 hooks 键），statusLine 含老痕迹同样摘键；返回被引用脚本的相对
// 路径（调用方删文件）与是否动过。env 一律不动——
// CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR 我们自己也写（uninstall 的
// ScrubClaudeSettings 已管它的生命周期）。
func pruneLegacyClaudeSettings(root string) ([]string, bool) {
	abs := filepath.Join(root, filepath.FromSlash(".claude/settings.json"))
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, false
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		return nil, false // 解析不了就不动（对齐 ScrubClaudeSettings 哲学）
	}
	var scripts []string
	pruned := false

	if hooks, ok := doc["hooks"].(map[string]any); ok {
		// 全事件扫而非白名单：老 trellis 用 SessionStart/PreToolUse/
		// PostToolUse/UserPromptSubmit 四种，匹配器是 command 内容，
		// 白名单只会漏不会更准。
		for event, groupsAny := range hooks {
			groups, ok := groupsAny.([]any)
			if !ok {
				continue
			}
			kept := make([]any, 0, len(groups))
			for _, g := range groups {
				obj, isObj := g.(map[string]any)
				inner, hasInner := obj["hooks"].([]any)
				if !isObj || !hasInner {
					kept = append(kept, g) // 非常规分组不是我们的形状，保留
					continue
				}
				keptInner := make([]any, 0, len(inner))
				for _, e := range inner {
					// 非对象元素（null / 字符串 / 数字）不是老条目，也不是
					// 我们的条目：单值断言会 panic，而这份文件是用户自己
					// 手写的。原值保留，不摘不改。
					cmd := ""
					if obj, isObj := e.(map[string]any); isObj {
						cmd, _ = obj["command"].(string)
					}
					if isLegacyHookCommand(cmd) {
						if ref := legacyHookScriptRef(cmd); ref != "" {
							scripts = append(scripts, ref)
						}
						pruned = true
						continue
					}
					keptInner = append(keptInner, e)
				}
				if len(keptInner) == 0 {
					continue // 分组只剩老条目：整个分组删
				}
				obj["hooks"] = keptInner
				kept = append(kept, obj)
			}
			if len(kept) == 0 {
				delete(hooks, event)
			} else {
				hooks[event] = kept
			}
		}
		if len(hooks) == 0 {
			delete(doc, "hooks")
		}
	}
	if sl, ok := doc["statusLine"].(map[string]any); ok {
		if cmd, _ := sl["command"].(string); isLegacyHookCommand(cmd) {
			delete(doc, "statusLine")
			pruned = true
		}
	}
	if !pruned {
		return nil, false
	}
	out, merr := json.MarshalIndent(doc, "", "  ")
	if merr != nil {
		return nil, false
	}
	if werr := os.WriteFile(abs, append(out, '\n'), 0o644); werr != nil {
		return nil, false
	}
	// settings 已摘干净，被引用脚本失去引用方，删除（备份里有原件）。
	// 排序定序：scripts 的收集序跟着 hooks map 遍历序走，不定。
	sort.Strings(scripts)
	var removed []string
	for _, ref := range scripts {
		if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(ref))); serr != nil {
			continue
		}
		if rerr := os.Remove(filepath.Join(root, filepath.FromSlash(ref))); rerr == nil {
			removed = append(removed, ref)
		}
	}
	return removed, true
}

// trimHomeAgentsBlock 修剪 ~/AGENTS.md 的 TRELLIS 全局块。原文件先拷进
// 备份（跨根约定路径）；没有备份目录（本项目无可备份内容）就不动——
// 没有备份就没有恢复，家目录文件一律不裸改。
func trimHomeAgentsBlock(backupDir string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	abs := filepath.Join(home, "AGENTS.md")
	raw, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	trimmed, found := trimTrellisBlock(string(raw))
	if !found {
		return false
	}
	if backupDir == "" {
		return false
	}
	if cerr := copyFileToBackup(abs, filepath.Join(backupDir, BackupHomePrefix, "AGENTS.md")); cerr != nil {
		return false
	}
	return os.WriteFile(abs, []byte(trimmed), 0o644) == nil
}

// trimTrellisBlock 删 <!-- TRELLIS:START -->…<!-- TRELLIS:END --> 整段
// （含包裹行）。有 START 无 END 的残缺块按「删到文件尾」处理——半块
// 指引比没有更糟。
func trimTrellisBlock(s string) (string, bool) {
	lines := strings.Split(s, "\n")
	var out []string
	skipping := false
	found := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if !skipping && strings.Contains(t, "TRELLIS:START") {
			skipping = true
			found = true
			continue
		}
		if skipping {
			if strings.Contains(t, "TRELLIS:END") {
				skipping = false
			}
			continue
		}
		out = append(out, line)
	}
	if !found {
		return s, false
	}
	return strings.Join(out, "\n"), true
}

// AppendAssembledManifest 把本次装配写入并进 import-assembled 清单
// （累积并集：重复 import 各写各的产物，restore 一次撤净）。
func AppendAssembledManifest(root string, rels []string) {
	set := map[string]bool{}
	for _, r := range append(ReadAssembledManifest(root), rels...) {
		if r != "" {
			set[r] = true
		}
	}
	if len(set) == 0 {
		return
	}
	out := make([]string, 0, len(set))
	for r := range set {
		out = append(out, r)
	}
	sort.Strings(out)
	path := filepath.Join(root, filepath.FromSlash(AssembledManifestRel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}

// ReadAssembledManifest 读装配清单（缺失/空 = 无装配记录）。
func ReadAssembledManifest(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(AssembledManifestRel)))
	if err != nil {
		return nil
	}
	var out []string
	for l := range strings.SplitSeq(string(raw), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// AssembledManifestUndo 把装配清单转成 restore 的移除面。清单是数据
// 文件，行内容不可信：路径闸门（ValidateManagedRelativePath）+ 受管面
// 前缀双重校验，任何一行不合格整行丢弃——宁可漏撤一个文件让用户手删，
// 不多删一个清单外路径。
func AssembledManifestUndo(root string) []string {
	var out []string
	for _, rel := range ReadAssembledManifest(root) {
		if ValidateManagedRelativePath(rel) != nil {
			continue
		}
		ok := false
		for _, face := range legacyManagedFaces {
			if strings.HasPrefix(rel, face+"/") {
				ok = true
				break
			}
		}
		if ok {
			out = append(out, rel)
		}
	}
	return out
}
