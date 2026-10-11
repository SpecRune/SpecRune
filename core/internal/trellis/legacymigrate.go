package trellis

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 旧根（.trellis → .specrune）统一迁移（req:engineering#metadata-root-rename / req:engineering#import-unified-migration）。
//
// 本文件只承载「识别旧根 / 目录搬迁 / 随迁改写」三件事；备份与恢复在
// importbackup.go（CreateLegacyFullBackup / RestoreBackup 的 legacy 分支），
// 装配与补缺复用既有 import 流程。
//
// 硬约束：平台协议名（TRELLIS_DEVELOPER / TRELLIS_CONTEXT_ID 环境变量、
// <!-- trellis-hook-injected --> 哨兵、internal/trellis 包名）绝不改写。
// 本文件的替换目标一律是带点的路径 token `.trellis`，与该约束天然错开。

// HasLegacyWorkflow 报告 root 是否为旧根项目（存在 `.trellis/workflow.md`）。
func HasLegacyWorkflow(root string) bool {
	info, err := os.Stat(filepath.Join(root, LegacyDirWorkflow, FileWorkflowMD))
	return err == nil && info.Mode().IsRegular()
}

// HasWorkflow 报告 root 是否已是 `.specrune` 项目（存在 `.specrune/workflow.md`）。
func HasWorkflow(root string) bool {
	info, err := os.Stat(filepath.Join(root, DirWorkflow, FileWorkflowMD))
	return err == nil && info.Mode().IsRegular()
}

// LegacyMigrationResult 是一次结构化搬迁的产物（供 import 报告）。
type LegacyMigrationResult struct {
	// Mode 取 "rename"（目标不存在，整目录搬迁）或 "merge"（目标已存在，递归合并）。
	Mode string
	// Moved 是搬入 `.specrune` 的条目（相对 `.specrune` 的 POSIX 路径；rename 模式为根）。
	Moved []string
	// Conflicts 是因目标已存在而保留目标、丢弃来源的路径（来源原件只存于备份）。
	Conflicts []string
	// InternalDir 是内部状态子目录搬迁后的相对路径（未搬迁为空）。
	InternalDir string
}

// MigrateLegacyWorkflow 把 `.trellis/` 结构化搬迁为 `.specrune/`。
//
// 前置：调用方必须已建立全量备份（含 `.trellis` 整树）。
// `.specrune` 不存在 → git 仓库优先 `git mv`，否则 `os.Rename`。
// `.specrune` 已存在 → 递归合并，目标已有的条目不覆盖（记为冲突）。
// 随后把旧内部状态子目录 `.trellis/.specrune/` 改名 `.specrune/.state/`。
func MigrateLegacyWorkflow(root string) (*LegacyMigrationResult, error) {
	res := &LegacyMigrationResult{}
	src := filepath.Join(root, LegacyDirWorkflow)
	dst := filepath.Join(root, DirWorkflow)

	if _, err := os.Stat(src); err != nil {
		return res, nil // 没有旧根，空转
	}

	if info, err := os.Stat(dst); err != nil || !info.IsDir() {
		if err := movePath(root, src, dst); err != nil {
			return nil, err
		}
		res.Mode = "rename"
		res.Moved = append(res.Moved, DirWorkflow)
	} else {
		res.Mode = "merge"
		if err := mergeLegacyTree(root, src, dst, res); err != nil {
			return nil, err
		}
		// 合并后旧根应已空；残留（冲突项已删）兜底清掉。
		_ = os.RemoveAll(src)
	}

	if err := renameLegacyInternal(root, dst, res); err != nil {
		return nil, err
	}
	return res, nil
}

// renameLegacyInternal 把 `.specrune/.specrune/` 改名 `.specrune/.state/`。
func renameLegacyInternal(root, dst string, res *LegacyMigrationResult) error {
	src := filepath.Join(dst, LegacyDirInternal)
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return nil
	}
	target := filepath.Join(dst, DirState)
	if _, err := os.Stat(target); err == nil {
		// 目标已存在：递归合并，旧内部目录只作补充。
		if err := mergeLegacyTree(root, src, target, res); err != nil {
			return err
		}
		_ = os.RemoveAll(src)
	} else if err := movePath(root, src, target); err != nil {
		return err
	}
	res.InternalDir = DirWorkflow + "/" + DirState
	return nil
}

// mergeLegacyTree 递归合并 srcDir 到 dstDir：目标没有的搬过去，双方都是目录
// 的递归，目标已存在的记冲突并丢弃来源（来源原件已在全量备份中）。
func mergeLegacyTree(root, srcDir, dstDir string, res *LegacyMigrationResult) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(srcDir, e.Name())
		d := filepath.Join(dstDir, e.Name())
		switch {
		case !pathExists(d):
			if err := movePath(root, s, d); err != nil {
				return err
			}
			res.Moved = append(res.Moved, relPosix(root, d))
		case e.IsDir() && isDirPath(d):
			if err := mergeLegacyTree(root, s, d, res); err != nil {
				return err
			}
		default:
			res.Conflicts = append(res.Conflicts, relPosix(root, s))
			if err := os.RemoveAll(s); err != nil {
				return err
			}
		}
	}
	if rest, err := os.ReadDir(srcDir); err == nil && len(rest) == 0 {
		_ = os.Remove(srcDir)
	}
	return nil
}

// movePath 搬迁单个文件/目录。git 仓库优先 `git mv`（保留改名历史），失败或
// 非 git 退回 `os.Rename`。git mv 对未跟踪/被忽略条目可能报错，退回归正常态。
func movePath(root, srcAbs, dstAbs string) error {
	if IsGitWorktree(root) {
		if from, err1 := filepath.Rel(root, srcAbs); err1 == nil {
			if to, err2 := filepath.Rel(root, dstAbs); err2 == nil {
				code, _, _, err := RunGitFull(
					[]string{"mv", filepath.ToSlash(from), filepath.ToSlash(to)},
					root, ProbeTimeout)
				if err == nil && code == 0 && pathExists(dstAbs) {
					return nil
				}
			}
		}
	}
	return os.Rename(srcAbs, dstAbs)
}

// RewriteLegacyRules 改写根规则文件里的 `.trellis` 路径引用：根
// `.gitattributes` / `.gitignore` 的 `.trellis` → `.specrune`，内部
// `.specrune/.gitignore` 的旧内部目录行 `.specrune/` → `.state/`；根
// `.gitattributes` 里已废弃的 journal `merge=union` 规则一并撤除。
// 返回被改动的文件（仓库相对 POSIX 路径，已排序）。
func RewriteLegacyRules(root string) ([]string, error) {
	var changed []string
	// 根 .gitattributes：先改写 .trellis 引用，再撤除已废弃的 journal 归并规则。
	gaChanged := false
	if ok, err := rewriteFileToken(filepath.Join(root, ".gitattributes"), LegacyDirWorkflow, DirWorkflow); err != nil {
		return changed, err
	} else if ok {
		gaChanged = true
	}
	if rel, err := RemoveJournalMergeRule(root); err != nil {
		return changed, err
	} else if rel != "" {
		gaChanged = true
	}
	if gaChanged {
		changed = append(changed, ".gitattributes")
	}
	// 根 .gitignore：改写 .trellis 引用。
	if ok, err := rewriteFileToken(filepath.Join(root, ".gitignore"), LegacyDirWorkflow, DirWorkflow); err != nil {
		return changed, err
	} else if ok {
		changed = append(changed, ".gitignore")
	}
	internal := filepath.Join(root, DirWorkflow, ".gitignore")
	if ok, err := rewriteInternalStateRule(internal); err != nil {
		return changed, err
	} else if ok {
		changed = append(changed, DirWorkflow+"/.gitignore")
	}
	sort.Strings(changed)
	return changed, nil
}

// RewriteLegacyPlatformFiles 对已存在的受管平台文件（settings / agents /
// commands / skills / extension）就地改写 `.trellis` → `.specrune`。
//
// 只遍历 PlatformTemplates 登记的落位，因此不触碰用户自有文件与不受管平台目录。
func RewriteLegacyPlatformFiles(root string) ([]string, error) {
	var changed []string
	for rel := range PlatformTemplates() {
		ok, err := rewriteFileToken(filepath.Join(root, filepath.FromSlash(rel)), LegacyDirWorkflow, DirWorkflow)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, filepath.ToSlash(rel))
		}
	}
	sort.Strings(changed)
	return changed, nil
}

// RewriteLegacyRuntimeRefs 改写 `.specrune/.runtime/` 下的会话 JSON 与
// `.specrune/.current-task` 里的 `.trellis/` 前缀为 `.specrune/`。
//
// 这类指针在搬迁后若不修正会指向已不存在的旧根（本仓 Phase 1 曾因此绑定失配）。
// RewriteLegacyTaskManifests 改写任务清单（implement.jsonl / check.jsonl）内的
// `.trellis` 前缀引用：上下文注入按清单里的 file 路径找 spec 文件，旧根
// 前缀在搬迁后指向不存在的路径——子代理零规范上下文、UI 显示死路径，
// 且完全静默（fork 侧 525 处实测实证，2026-10-11）。只认 tasks 树下的
// .jsonl（与研究产物/归档 md 的叙述性旧路径无关：那些是历史文字）。
func RewriteLegacyTaskManifests(root string) ([]string, error) {
	var changed []string
	tasksDir := filepath.Join(root, DirWorkflow, DirTasks)
	walkErr := filepath.WalkDir(tasksDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 目录不存在等：空转
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		ok, rerr := rewriteFileToken(p, LegacyDirWorkflow, DirWorkflow)
		if rerr != nil {
			return rerr
		}
		if ok {
			changed = append(changed, relPosix(root, p))
		}
		return nil
	})
	if walkErr != nil {
		return changed, walkErr
	}
	sort.Strings(changed)
	return changed, nil
}

func RewriteLegacyRuntimeRefs(root string) ([]string, error) {
	var changed []string
	runtimeDir := filepath.Join(root, DirWorkflow, DirRuntime)
	walkErr := filepath.WalkDir(runtimeDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 目录不存在等：空转
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		ok, rerr := rewriteFileToken(p, LegacyDirWorkflow, DirWorkflow)
		if rerr != nil {
			return rerr
		}
		if ok {
			changed = append(changed, relPosix(root, p))
		}
		return nil
	})
	if walkErr != nil {
		return changed, walkErr
	}
	currentTask := filepath.Join(root, DirWorkflow, FileCurrentTask)
	if ok, err := rewriteFileToken(currentTask, LegacyDirWorkflow, DirWorkflow); err != nil {
		return changed, err
	} else if ok {
		changed = append(changed, DirWorkflow+"/"+FileCurrentTask)
	}
	sort.Strings(changed)
	return changed, nil
}

// rewriteFileToken 就地替换文件里的 old → new（字节级，保留原换行）。
// 文件不存在或无需替换时返回 false。
func rewriteFileToken(path, old, new string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if !bytes.Contains(raw, []byte(old)) {
		return false, nil
	}
	out := bytes.ReplaceAll(raw, []byte(old), []byte(new))
	if bytes.Equal(out, raw) {
		return false, nil
	}
	if err := WriteFileAtomic(path, out, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// rewriteInternalStateRule 把内部 `.gitignore` 里旧内部目录行（`.specrune/`）
// 改成新的 `.state/`。只匹配整行（trim 后），避免误伤含 `.specrune` 的其它规则。
func rewriteInternalStateRule(path string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	lines := strings.Split(string(raw), "\n")
	changed := false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == LegacyDirInternal || t == LegacyDirInternal+"/" {
			lines[i] = strings.Replace(line, LegacyDirInternal, DirState, 1)
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	if err := WriteFileAtomic(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func isDirPath(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// relPosix 返回 p 相对 root 的 POSIX 路径（出错时原样返回）。
func relPosix(root, p string) string {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}
