package project

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/install"
)

// import 的老上游装配清理（10-04-import-assemble-legacy-cleanup）。
//
// 语义前提：CreateFullBackup 已把受管面全量快照——上游前缀原件都在备份里，
// 这里只负责删现场，restore = RestoreBackup 天然回拷。一个例外走单独通道：
//   - ~/AGENTS.md 是跨根文件，不在项目备份面里——先拷进备份（约定子
//     路径 ~/AGENTS.md，RestoreBackup 见 ~ 前缀展开到家目录）再修剪。
//
// 老装配识别（上游 npm 包模板实证）：受管面里名字以上游前缀开头的
// 文件/目录。

// legacyManagedFaces 是清理扫描的受管面（与 import 报告的装配面一致）。
var legacyManagedFaces = []string{".pi", ".opencode", ".agents"}

// AssembledManifestRel 记录 import 装配写入清单，restore 据此移除装配
// 产物（「恢复 = 回到导入前」要求 undo 装配）。放 .state/ 自写命名
// 空间——restore 读取在前、整目录移除在后，顺序由 RestoreBackup 保证。
const AssembledManifestRel = disk.DirWorkflow + "/" + disk.DirState + "/import-assembled.txt"

// BackupHomePrefix 是备份树里家目录文件的约定前缀（~/AGENTS.md 恢复时
// 展开到家目录下）。~ 是合法目录名，与项目相对路径天然不冲突。
const BackupHomePrefix = "~/"

// LegacyCleanupResult 是一次老装配清理的产物（Removed 相对项目根，POSIX）。
type LegacyCleanupResult struct {
	// Removed 删除的上游前缀文件/目录。
	Removed []string
	// HomeAgentsPruned：~/AGENTS.md 的上游全局块已修剪。
	HomeAgentsPruned bool
}

// LegacyCleanup 删受管面内的老上游装配、修剪 ~/AGENTS.md 的上游块。
// 幂等：无残留时全空转。
func LegacyCleanup(root, backupDir string) *LegacyCleanupResult {
	res := &LegacyCleanupResult{}
	for _, face := range legacyManagedFaces {
		res.Removed = append(res.Removed, removeUpstreamPrefixed(filepath.Join(root, face), root, 0)...)
	}
	sort.Strings(res.Removed)
	res.HomeAgentsPruned = trimHomeAgentsBlock(backupDir)
	return res
}

// removeUpstreamPrefixed 删除 dir 下名字以上游前缀开头的文件/目录，
// 返回相对 root 的已删清单。目录命中即整删不再下钻；深度限 2——老装配
// 形态最深是「面/容器/<前缀>-*」（如 .pi/skills/<前缀>-*），更深的
// 已随目录整删，无限递归只会把扫描面无谓放大。
func removeUpstreamPrefixed(dir, root string, depth int) []string {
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
		if strings.HasPrefix(e.Name(), disk.LegacyUpstreamPrefix) {
			if err := os.RemoveAll(abs); err != nil {
				continue
			}
			if rel, rerr := filepath.Rel(root, abs); rerr == nil {
				removed = append(removed, filepath.ToSlash(rel))
			}
			continue
		}
		if e.IsDir() {
			removed = append(removed, removeUpstreamPrefixed(abs, root, depth+1)...)
		}
	}
	return removed
}

// trimHomeAgentsBlock 修剪 ~/AGENTS.md 的上游全局块。原文件先拷进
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
	trimmed, found := trimUpstreamBlock(string(raw))
	if !found {
		return false
	}
	if backupDir == "" {
		return false
	}
	if cerr := install.CopyFileToBackup(abs, filepath.Join(backupDir, BackupHomePrefix, "AGENTS.md")); cerr != nil {
		return false
	}
	return os.WriteFile(abs, []byte(trimmed), 0o644) == nil
}

// trimUpstreamBlock 删上游全局块整段（起始/结束标记含包裹行）。有
// 起始标记无结束标记的残缺块按「删到文件尾」处理——半块指引比没有更糟。
func trimUpstreamBlock(s string) (string, bool) {
	lines := strings.Split(s, "\n")
	var out []string
	skipping := false
	found := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if !skipping && strings.Contains(t, disk.LegacyBlockStart) {
			skipping = true
			found = true
			continue
		}
		if skipping {
			if strings.Contains(t, disk.LegacyBlockEnd) {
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
		if install.ValidateManagedRelativePath(rel) != nil {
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
