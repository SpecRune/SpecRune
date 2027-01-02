package workflow

import (
	"crypto/rand"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/fslock"
)

const (
	workflowFile = "workflow-v1.json"
	EventLimit   = 256
	EventTTL     = 24 * time.Hour
	ReceiptLimit = 512 << 10
)

// 评审只暂存旧账本的长度和摘要，不把正文或摘要交给读者。
type Store struct {
	WorkflowWindow
	workflowLinks
	// progress 保持未导出：它只落在 workflow-progress.json 附属文件里，
	// 不能随 v1 主账本序列化（导出字段会被 encoding/json 写进主文件，破坏磁盘格式）。
	progress Evidence
}

// ProgressEvidence 返回主账本当前挂的进度元数据（只读副本）。
func (s *Store) ProgressEvidence() Evidence { return s.progress }

type workflowLinks struct {
	Baselines   map[uint64]ReviewBaseline `json:"baselines,omitempty"`
	Generations map[string]string         `json:"generations,omitempty"`
	Bindings    map[string]string         `json:"bindings,omitempty"` // run → 原始绑定，不随快照交付
}

// 根目录与主检出都以物理目录为准。路径比较用的大小写折叠在
// Windows 的大小写敏感目录中也可能合并两个独立项目，不能用于生成 ID。
func physicalWorkflowRoot(root string) (string, string, error) {
	before, err := os.Stat(root)
	if err != nil || !before.IsDir() {
		return "", "", errWorkflow
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", errWorkflow
	}
	after, err := os.Stat(resolved)
	if err != nil || !os.SameFile(before, after) || disk.IsFilesystemRoot(resolved) {
		return "", "", errWorkflow
	}
	id := FileID(resolved, after)
	if id == "" {
		return "", "", errWorkflow
	}
	return resolved, disk.HashValue(id), nil
}

func workflowRoot(root string) (string, string, error) {
	if !filepath.IsAbs(root) || disk.IsFilesystemRoot(root) || config.ProjectDisabled(root) {
		return "", "", errWorkflow
	}
	root, id, err := physicalWorkflowRoot(root)
	if err != nil {
		return "", "", err
	}
	// 工作树间共享 .specrune 或 .runtime 会把两个序列写进同一个文件。
	if info, err := os.Lstat(disk.WorkflowDir(root)); err != nil || !info.IsDir() {
		return "", "", errWorkflow
	}
	if info, err := os.Lstat(filepath.Join(disk.WorkflowDir(root), disk.FileWorkflowMD)); err != nil || !info.Mode().IsRegular() {
		return "", "", errWorkflow
	}
	info, err := os.Lstat(filepath.Join(disk.WorkflowDir(root), disk.DirRuntime))
	if err != nil && !os.IsNotExist(err) || err == nil && !info.IsDir() {
		return "", "", errWorkflow
	}
	return root, id, nil
}

func StorePath(root string) string {
	return filepath.Join(disk.WorkflowDir(root), disk.DirRuntime, workflowFile)
}

// 除常规文件外一律拒绝，避免一个指向仓库外的 session/账本或阻塞式管道
// 被可选观察路径当作可信来源。所有读取都有硬上限。
func workflowBytes(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > ReceiptLimit {
		return nil, errWorkflow
	}
	actual, err := filepath.EvalSymlinks(path)
	if err != nil || disk.NormForCompare(actual) != disk.NormForCompare(path) {
		return nil, errWorkflow
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, ReceiptLimit+1))
	if err != nil || len(b) > ReceiptLimit {
		return nil, errWorkflow
	}
	return b, nil
}

func loadWorkflowStore(root, worktree string) (*Store, error) {
	repo := worktree
	if info, err := os.Lstat(filepath.Join(root, ".git")); err == nil && info.Mode().IsRegular() && info.Size() <= 4096 {
		if primary := disk.MainWorktreeRoot(root); primary != "" {
			_, repo, err = physicalWorkflowRoot(primary)
			if err != nil {
				return nil, err
			}
		}
	}
	raw, err := workflowBytes(StorePath(root))
	if os.IsNotExist(err) {
		return &Store{Schema: WorkflowSchema, Repo: repo, Worktree: worktree, First: 1, Events: []WorkflowEvent{}}, nil
	}
	var s Store
	now := time.Now().UTC() // 无锁读以实际取到完整窗口之后的时间为准。
	// 版本和嵌套事件均要求字段唯一且拼写精确，不能把歧义窗口当成可写的旧版本。
	if err != nil || jsonv2.Unmarshal(raw, &s, jsonv2.RejectUnknownMembers(true)) != nil {
		return nil, errWorkflow
	}
	if s.Schema != WorkflowSchema || !workflowEpoch.MatchString(s.Epoch) || s.Repo != repo || s.Worktree != worktree ||
		s.Reset || s.First == 0 || s.First > s.Seq || s.Seq > (1<<53)-3 || s.Seq != s.First+uint64(len(s.Events))-1 ||
		len(s.Baselines) > EventLimit || len(s.Generations) > EventLimit || len(s.Bindings) > EventLimit || len(s.Events) > EventLimit {
		return nil, errWorkflow
	}
	for i, e := range s.Events {
		if e.Seq != s.First+uint64(i) || e.At.IsZero() || e.At.After(now) || i > 0 && s.Events[i-1].At.After(e.At) || !e.valid() {
			return nil, errWorkflow
		}
	}
	if !s.validLinks() {
		return nil, errWorkflow
	}
	for id, gen := range s.Generations {
		if !ReceiptID.MatchString(id) || !ReceiptID.MatchString(gen) {
			return nil, errWorkflow
		}
	}
	for run, binding := range s.Bindings {
		if !ReceiptID.MatchString(run) || !ReceiptID.MatchString(binding) {
			return nil, errWorkflow
		}
	}
	for k, base := range s.Baselines {
		if k < s.First || k > s.Seq || base.Size < 0 || base.Size > ReceiptLimit || !ReceiptID.MatchString(base.Digest) {
			return nil, errWorkflow
		}
		req := s.Events[k-s.First]
		if req.Kind != "begin" || req.Action != "review" {
			return nil, errWorkflow
		}
	}
	s.trim(now)
	s.loadEvidence(root, raw, now)
	return &s, nil
}

func (s *Store) trim(now time.Time) {
	cut := max(0, len(s.Events)-EventLimit)
	for cut < len(s.Events) && !s.Events[cut].At.Add(EventTTL).After(now) {
		cut++
	}
	if cut != 0 || len(s.progress.Pending)+len(s.progress.Reserved) != 0 {
		s.retainPending(now, s.First+uint64(cut))
	}
	s.Events = s.Events[cut:]
	s.First = s.Seq - uint64(len(s.Events)) + 1
	s.workflowLinks = s.linksFor(s.Events, nil, now)
}

func (m workflowLinks) linksFor(events []WorkflowEvent, reserved []workflowReservation, now time.Time) workflowLinks {
	links := workflowLinks{Baselines: map[uint64]ReviewBaseline{}, Generations: map[string]string{}, Bindings: map[string]string{}}
	seen := map[string]bool{}
	// 任务更名后仍需按原代次防止复用评审号，失效的操作不再保留绑定或账本基线。
	for _, r := range reserved {
		if r.Generation != "" {
			seen[r.Generation] = true
		}
	}
	for _, e := range events {
		seen[e.Generation] = true
		if binding := m.Bindings[e.Run]; e.TaskRef != "" && binding != "" {
			links.Bindings[e.Run] = binding
		}
		if base, ok := m.Baselines[e.Seq]; ok && e.ExpiresAt.After(now) {
			links.Baselines[e.Seq] = base
		}
	}
	for id, gen := range m.Generations {
		if seen[gen] {
			links.Generations[id] = gen
		}
	}
	return links
}

// ReadWorkflowEvents 不建目录、不加写锁、不修坏文件。窗口是原子替换的，
// 游标丢失时重新交付完整窗口，不能从过期时间推断动作的终态。
func ReadWorkflowEvents(root, epoch string, after uint64) (*WorkflowWindow, error) {
	s, err := readWorkflowStore(root, epoch, after)
	if err != nil {
		return nil, err
	}
	return &s.WorkflowWindow, nil
}

func readWorkflowStore(root, epoch string, after uint64) (*Store, error) {
	root, worktree, err := workflowRoot(root)
	if err != nil {
		return nil, err
	}
	s, err := loadWorkflowStore(root, worktree)
	if err != nil {
		return nil, err
	}
	if epoch == "" || epoch != s.Epoch || after < s.First-1 || after > s.Seq {
		s.Reset = true
	} else {
		s.Events = s.Events[after-(s.First-1):]
	}
	return s, nil
}

// 可选窗口使用独立锁，等待时间短于桥的默认预算。锁文件不写入任何内容。
func lockWorkflow(path string) (*disk.KernelLock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, errWorkflow
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errWorkflow
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errWorkflow
	}
	until := time.Now().Add(120 * time.Millisecond)
	for {
		err = disk.TryLockFile(f)
		if err == nil {
			return disk.NewKernelLock(f), nil
		}
		if !errors.Is(err, fslock.ErrBusy) || time.Now().After(until) {
			_ = f.Close()
			return nil, errWorkflow
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func UpdateWorkflow(root string, record func(string, *Store, time.Time) error) error {
	root, worktree, err := workflowRoot(root)
	if err != nil {
		return err
	}
	lock, err := lockWorkflow(StorePath(root) + ".lock")
	if err != nil {
		return errWorkflow
	}
	defer lock.Release()
	s, err := loadWorkflowStore(root, worktree)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	prev := s.Seq
	if err = record(root, s, now); err != nil || prev == s.Seq {
		return err
	}
	if s.Epoch == "" {
		s.Epoch = rand.Text()
	}
	s.trim(now)
	raw, err := json.Marshal(s)
	if err != nil || len(raw) > ReceiptLimit || disk.WriteFileAtomic(StorePath(root), raw, 0o600) != nil {
		return errWorkflow
	}
	s.saveEvidence(root, raw)
	return nil
}

func (s *Store) Add(e WorkflowEvent) {
	s.Seq++
	e.Seq = s.Seq
	if e.BeginSeq != 0 {
		s.SetRevision(e.Seq, s.progress.Revisions[e.BeginSeq])
	}
	s.Events = append(s.Events, e)
}

func validTaskReference(ref string) bool {
	name, ok := strings.CutPrefix(ref, disk.DirWorkflow+"/"+disk.DirTasks+"/")
	return ok && name != disk.DirArchive && len(name) <= 255 && filepath.IsLocal(name) && !strings.ContainsAny(name, "/\\") && name != "." && !disk.KeySanitizer.MatchString(name)
}

// 工作树内同一目录的多个会话共享代次。归档后即便系统复用了 inode，
// 原来的代次也不再可用。窗口内已没有该任务的证据时一并淘汰映射。
func (s *Store) generation(id string) string {
	if id == "" {
		return ""
	}
	if gen := s.Generations[id]; gen != "" {
		return gen
	}
	if s.Generations == nil {
		s.Generations = map[string]string{}
	}
	gen := disk.HashValue(rand.Text())
	s.Generations[id] = gen
	return gen
}
