package specrune

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 移动前只保留属于源目录的指针版本。原子重写即使内容相同也会换文件；
// 旧版或外部写入者还可能在原地改写内容。保留原文供中途失败时恢复。
type sessionPointer struct {
	path, fileID string
	modified     time.Time
	mode         os.FileMode
	raw          string
}

func readSessionPointer(path string) (sessionPointer, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return sessionPointer{}, err
	}
	if !info.Mode().IsRegular() {
		return sessionPointer{}, fmt.Errorf("会话指针不是普通文件: %s", path)
	}
	id := workflowFileID(path, info)
	if id == "" {
		return sessionPointer{}, fmt.Errorf("无法确认会话指针身份: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return sessionPointer{}, err
	}
	return sessionPointer{path, id, info.ModTime(), info.Mode().Perm(), string(raw)}, nil
}

// 正常移动必须在旧目录还存在时查证物理身份，不能在事后猜测别名。
// movedTo 仅供已经在外部完成了改名的 RepointTaskInSessions 使用。
func planTaskSessions(root, ref, movedTo string, original os.FileInfo) ([]sessionPointer, error) {
	dir, err := ResolveTaskRef(ref, root)
	if err != nil {
		return nil, err
	}
	source, err := os.Stat(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if source != nil && !source.IsDir() || original != nil && !os.SameFile(original, source) {
		return nil, fmt.Errorf("任务目录已变更: %s", dir)
	}
	target := workflowTarget(root, ref)
	if movedTo != "" {
		if source != nil {
			// 旧名已经被复用。不能把新任务的指针转交给先前移走的任务。
			return nil, nil
		}
		target = workflowTarget(root, movedTo)
	}

	entries, err := os.ReadDir(SessionsDir(root))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var plan []sessionPointer
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") || entry.IsDir() {
			continue
		}
		p, err := readSessionPointer(filepath.Join(SessionsDir(root), entry.Name()))
		if err != nil {
			return nil, err
		}
		var ctx map[string]any
		// 和 readSessionRaw 一样，坏 JSON 不构成绑定。读不到则无法做这个判断。
		if json.Unmarshal([]byte(p.raw), &ctx) != nil {
			continue
		}
		current := stringValue(ctx[keyCurrentTask])
		if current == "" {
			continue
		}
		stamp, stamped := ctx[keyWorkflowTaskHash]
		if stamped && stamp != "" && target.id != "" && stamp != target.id {
			continue
		}
		if source != nil {
			path, err := ResolveTaskRef(current, root)
			if err != nil {
				continue
			}
			actual, err := os.Stat(path)
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			if !os.SameFile(source, actual) {
				continue
			}
		} else if old := RelativeTaskRef(current, root); old != ref {
			// 旧目录已不存在时，只有与新目录匹配的物理摘要能证明别名。
			if target.id == "" || stamp != target.id || !strings.EqualFold(old, ref) {
				continue
			}
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(old))); !os.IsNotExist(err) {
				continue
			}
		}
		plan = append(plan, p)
	}
	if len(plan) != 0 {
		// 仅在确实需要删改指针时验证目录可写。不能靠权限位推断 ACL。
		probe, err := os.CreateTemp(SessionsDir(root), ".check-*.tmp")
		if err != nil {
			return nil, err
		}
		if err := errors.Join(probe.Close(), os.Remove(probe.Name())); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

type reboundSession struct {
	key, binding string
}

// 取消、归档和改名都要在首次写任务之前取得会话锁并完成预检。
// 锁内保留已写文件的原文，只有本次操作写出的版本才允许回滚。
type sessionChange struct {
	root       string
	lock       *kernelLock
	plan       []sessionPointer
	undo       []func() error
	links      []string
	rebound    []reboundSession
	incomplete bool
}

func beginSessionChange(root, ref, movedTo string, original os.FileInfo) (*sessionChange, error) {
	return beginGoalSessionChange(root, ref, movedTo, original, nil)
}

func beginGoalSessionChange(root, ref, movedTo string, original os.FileInfo, goal *GoalWrite) (*sessionChange, error) {
	lock, err := lockSessions(root)
	if err != nil {
		return nil, err
	}
	// savePendingSessions 会使旧指针暂时不可读，必须先在同一把锁内核对。
	if err := goal.checkLocked(root, lock, "archive", ref); err != nil {
		lock.release()
		return nil, err
	}
	plan, err := planTaskSessions(root, ref, movedTo, original)
	if err != nil {
		lock.release()
		return nil, fmt.Errorf("无法核对会话指针，请检查 %s 后重试: %w", SessionsDir(root), err)
	}
	if err := savePendingSessions(SessionsDir(root), plan); err != nil {
		lock.release()
		return nil, fmt.Errorf("无法保存会话变更记录: %w", err)
	}
	return &sessionChange{root: root, lock: lock, plan: plan}, nil
}

func (c *sessionChange) release() {
	for _, link := range c.links {
		_ = os.Remove(link)
	}
	c.links = nil
	if len(c.plan) != 0 && !c.incomplete {
		// 清理失败可由下次持锁者按版本重试。延迟执行的第二次 release
		// 不能清掉随后另一条命令的记录。
		_ = os.Remove(SessionsDir(c.root) + pendingSuffix)
	}
	c.plan = nil
	c.lock.release()
	c.lock = nil
}

func (c *sessionChange) rollback(cause error) error {
	complete := true
	for _, undo := range slices.Backward(c.undo) {
		if err := undo(); err != nil {
			complete = false
			cause = errors.Join(cause, fmt.Errorf("回滚失败，请核对文件: %w", err))
		}
	}
	c.incomplete = !complete
	return cause
}

func (c *sessionChange) writeTaskJSON(path string, data map[string]any) error {
	raw, err := MarshalTaskJSON(data)
	if err != nil {
		return err
	}
	return c.writeText(path, string(raw))
}

func (c *sessionChange) writeText(path, content string) error {
	before, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := WriteTextHostNewline(path, content, 0o644); err != nil {
		return err
	}
	c.incomplete = true
	c.undo = append(c.undo, func() error {
		current, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(current) != HostNewlineText(content) {
			return fmt.Errorf("文件已变更: %s", path)
		}
		return WriteFileAtomic(path, before, 0o644)
	})
	return nil
}

// 允许测试在多个指针之间注入真实文件系统难以稳定制造的中途错误。
var applySessionPointer = (*sessionChange).updatePointer

func (c *sessionChange) updatePointer(p sessionPointer, replacement string) error {
	var ctx map[string]any
	if err := json.Unmarshal([]byte(p.raw), &ctx); err != nil {
		return err
	}
	// 旧版指针以文件身份标识连续绑定。多个指针可能只处理了一部分，
	// 支持硬链接时给旧文件留一个临时名字，回滚时保留原文件身份。
	link := ""
	if _, stamped := ctx[keyWorkflowBinding]; !stamped && len(c.plan) > 1 {
		tmp := filepath.Join(filepath.Dir(p.path), sessionBackupName(p.version()))
		if os.Link(p.path, tmp) == nil {
			link = tmp
			c.links = append(c.links, link)
		}
	}
	var written string
	if replacement == "" {
		if err := os.Remove(p.path); err != nil {
			return err
		}
	} else {
		// 改名不重签旧的会话或任务摘要。DSH 回退文件不代表另一个会话。
		ctx[keyCurrentTask] = replacement
		binding := HashValue(rand.Text())
		ctx[keyWorkflowBinding] = binding
		raw, err := json.MarshalIndent(ctx, "", "  ")
		if err != nil {
			return err
		}
		written = HostNewlineText(string(raw) + "\n")
		if err := WriteFileAtomic(p.path, []byte(written), 0o644); err != nil {
			return err
		}
		key := strings.TrimSuffix(filepath.Base(p.path), ".json")
		if !strings.HasPrefix(key, "dsh_session-") {
			c.rebound = append(c.rebound, reboundSession{key, binding})
		}
	}
	c.undo = append(c.undo, func() error {
		current, err := readSessionPointer(p.path)
		if replacement == "" && !os.IsNotExist(err) || replacement != "" && (err != nil || current.raw != written) {
			return fmt.Errorf("会话指针已变更: %s", p.path)
		}
		if link != "" {
			return os.Rename(link, p.path)
		}
		return WriteFileAtomic(p.path, []byte(p.raw), p.mode)
	})
	return nil
}

// apply 只在任务写入（以及需要时的目录移动）成功之后执行。
func (c *sessionChange) apply(replacement string) (int, error) {
	c.incomplete = true
	var target workflowObservation
	if replacement != "" {
		target = observeWorkflow(c.root)
		target.workflowTask = workflowTarget(c.root, replacement)
	}
	changed := 0
	for _, p := range c.plan {
		version, err := readSessionPointer(p.path)
		if os.IsNotExist(err) {
			continue
		}
		if err == nil {
			// 单独改变文件权限不构成改绑，仍要处理原指针。
			if version.fileID != p.fileID || version.modified != p.modified || version.raw != p.raw {
				continue
			}
			err = applySessionPointer(c, version, replacement)
		}
		if err != nil {
			return 0, fmt.Errorf("更新会话指针 %s 失败: %w", p.path, err)
		}
		changed++
	}
	c.incomplete = false
	c.release()
	for _, session := range c.rebound {
		target.binding = session.binding
		recordWorkflowTask(c.root, session.key, target, "bind")
	}
	return changed, nil
}

func (c *sessionChange) moveTaskDir(src, dst, replacement string, original os.FileInfo) (int, error) {
	if info, err := os.Stat(src); err != nil || !os.SameFile(original, info) {
		return 0, fmt.Errorf("任务目录已变更: %s", src)
	}
	if err := moveDir(src, dst); err != nil {
		return 0, c.rollback(err)
	}
	n, err := c.apply(replacement)
	if err == nil {
		return n, nil
	}
	// 只把刚移动的原目录放回空出的路径，不能覆盖已复用的名字或删除跨卷副本。
	info, statErr := os.Stat(dst)
	if _, srcErr := os.Lstat(src); !os.IsNotExist(srcErr) || statErr != nil || !os.SameFile(original, info) {
		return 0, fmt.Errorf("%w\n无法安全移回任务，请核对 %s 和 %s", err, src, dst)
	}
	if undoErr := os.Rename(dst, src); undoErr != nil {
		return 0, errors.Join(err, fmt.Errorf("移回任务目录失败: %w", undoErr))
	}
	return 0, c.rollback(err)
}

// 兼容仅清理或事后改指的独立调用。任务操作直接在首次写入前预检。
func updateTaskSessions(root, ref, replacement string) (int, error) {
	c, err := beginSessionChange(root, ref, replacement, nil)
	if err != nil {
		return 0, err
	}
	defer c.release()
	n, err := c.apply(replacement)
	if err != nil {
		return 0, c.rollback(err)
	}
	return n, nil
}

// ClearTaskFromSessions 删除所有指向该任务的会话文件，返回删除数量。
func ClearTaskFromSessions(repoRoot, taskRef string) int {
	ref := RelativeTaskRef(taskRef, repoRoot)
	if ref == "" {
		return 0
	}
	n, _ := updateTaskSessions(repoRoot, ref, "")
	return n
}

// RepointTaskInSessions 为已经移动的任务改指，返回改写数量。
func RepointTaskInSessions(repoRoot, oldRef, newRef string) int {
	ref, replacement := RelativeTaskRef(oldRef, repoRoot), RelativeTaskRef(newRef, repoRoot)
	if ref == "" || replacement == "" {
		return 0
	}
	n, _ := updateTaskSessions(repoRoot, ref, replacement)
	return n
}
