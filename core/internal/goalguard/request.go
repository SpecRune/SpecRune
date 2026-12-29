//go:build darwin || linux

package goalguard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"specrune/internal/fslock"
	"specrune/internal/specrune"
)

type guard struct {
	root, spec, tasks, runtimeDir, stateDir string
	thread, key, exe                        string
	lock, lease                             *os.File
}

var threadID = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,160}$`)

func exists(path string) bool {
	_, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false
	}
	check(err)
	return true
}

func (g *guard) safe(path string) string {
	relative := must(filepath.Rel(g.root, path))
	require(filepath.IsLocal(relative) && filepath.Clean(path) == path, "invalid relative path")
	current := g.root
	for part := range strings.SplitSeq(relative, string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		stat, err := os.Lstat(current)
		if os.IsNotExist(err) {
			break
		}
		check(err)
		require(stat.Mode()&os.ModeSymlink == 0, "unsafe path: "+part)
	}
	return path
}

func (g *guard) read(path string) []byte {
	info, err := os.Lstat(g.safe(path))
	require(err == nil && info.Mode().IsRegular(), "missing file: "+filepath.Base(path))
	file := must(os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0))
	defer func() { _ = file.Close() }()
	require(os.SameFile(info, must(file.Stat())), "file replaced during read")
	return must(io.ReadAll(file))
}

func (g *guard) git(args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	// check-ignore rejects the literal pathspec mode. Its only argument is
	// the fixed receipt directory plus a hex filename.
	command := args[0]
	if command == "status" {
		// A read-only check must not refresh the index or run its write hooks.
		args = append([]string{"--no-optional-locks"}, args...)
	}
	if command != "check-ignore" {
		args = append([]string{"--literal-pathspecs"}, args...)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = g.root
	cmd.WaitDelay = 2 * time.Second
	// A live commit must keep the flock if the coordinator dies in a Git hook.
	if g.lock != nil {
		cmd.ExtraFiles = []*os.File{g.lock, g.lease}
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	check(ctx.Err())
	if err != nil {
		panic(fmt.Errorf("git %s: %w %.400s", command, err, strings.TrimSpace(stderr.String())))
	}
	return strings.TrimRight(string(out), "\n")
}

func (g *guard) branch() string           { return g.git("symbolic-ref", "--quiet", "--short", "HEAD") }
func (g *guard) receipt(id string) string { return filepath.Join(g.stateDir, sha([]byte(id))+".json") }
func (g *guard) save(s doc)               { g.writeReceipt(g.receipt(g.thread), s) }

func (g *guard) writeReceipt(target string, s doc) {
	g.writeReceiptBytes(target, append(must(json.Marshal(s)), '\n'))
}

func (g *guard) writeReceiptBytes(target string, data []byte) {
	dir := filepath.Dir(g.safe(target))
	require(os.SameFile(must(g.lock.Stat()), must(os.Stat(dir))), "guard directory replaced")
	file := must(os.CreateTemp(dir, ".state-*"))
	defer func() { _ = os.Remove(file.Name()) }()
	defer func() { _ = file.Close() }()
	must(file.Write(data))
	check(file.Sync())
	check(file.Close())
	check(os.Rename(file.Name(), target))
	check(g.lock.Sync())
}

// Never publish an empty journal. The locked directory and its first
// receipt become visible together, even if the coordinator is killed.
func (g *guard) publishFirstPin(s doc) {
	parent := must(os.Open(g.safe(g.runtimeDir)))
	defer func() { _ = parent.Close() }()
	dir := must(os.MkdirTemp(g.runtimeDir, ".codex-pin-*"))
	g.lock = must(os.OpenFile(g.safe(dir), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0))
	held := must(g.lock.Stat())
	target := filepath.Join(dir, filepath.Base(g.receipt(g.thread)))
	defer func() {
		if fi, err := os.Lstat(dir); err == nil && os.SameFile(held, fi) {
			_ = os.Remove(target)
			_ = os.Remove(dir)
		}
	}()
	waitLock(g.lock, 0)
	g.writeReceipt(target, s)
	require(os.SameFile(held, must(os.Stat(g.safe(dir)))), "guard directory replaced")
	check(os.Rename(dir, g.safe(g.stateDir)))
	check(parent.Sync())
}

// Order: worktree lease, existing journal (if any), sessions.lock. The first
// pin may lock a new private directory, but never waits on a visible journal
// while holding sessions.lock.
func (g *guard) lockSessions() func() {
	g.safe(specrune.SessionsDir(g.root) + ".lock")
	return must(specrune.LockNativeGoalSessions(g.root))
}

func (g *guard) requireEnabled() {
	require(!exists(filepath.Join(g.root, specrune.FileProjectDisabled)), "SpecRune disabled")
}

func (g *guard) requireIgnoredReceipt() {
	g.git("check-ignore", "-q", "--", must(filepath.Rel(g.root, g.receipt(g.thread))))
}

// Under sessions.lock, finish all Git queries before re-reading the live
// project and task. The ignore rule can change while symbolic-ref is blocked.
func (g *guard) publicationBranch() string {
	branch := g.branch()
	g.requireIgnoredReceipt()
	g.requireEnabled()
	return branch
}

func (g *guard) registerPin(ref string, dir []any, first bool) doc {
	pointer := g.safe(g.sessionPointer())
	binding := must(os.Lstat(pointer))
	before := g.read(pointer)
	_, id := specrune.NativeGoalBinding(g.root, g.key)
	require(specrune.ValidGoalBindingID(id), "missing or invalid session binding")
	s := doc{"version": receiptVersion, "binding": id, "contextKey": g.key, "taskRef": ref, "phase": "running"}
	pinned, obj := g.inspectFiles(s, "in_progress")
	require(g.branch() == obj["branch"], "branch does not match the task")
	require(equal(pinned["identity"].(doc)["dir"], dir), "task directory changed during pin")
	require(empty(obj["completedAt"]), "inconsistent completion date")
	s["pin"] = pinned

	defer g.lockSessions()()
	require(!exists(filepath.Join(g.runtimeDir, "goal-v1.json")), "shared Goal record exists, use a separate worktree")
	if first && exists(g.safe(g.stateDir)) {
		return nil // Re-enter via the winning journal after dropping sessions.lock.
	}
	again, obj := g.inspect(s, "in_progress", g.publicationBranch())
	current := must(os.Lstat(g.safe(pointer)))
	require(os.SameFile(binding, current) && binding.ModTime().Equal(current.ModTime()) &&
		bytes.Equal(before, g.read(pointer)), "session binding changed during pin")
	require(equal(again["documents"], pinned["documents"]), "PRD changed during inspection")
	require(empty(obj["completedAt"]) && equal(again, pinned), "task, config or workflow changed during pin")
	if first {
		g.publishFirstPin(s)
	} else {
		g.save(s)
	}
	return s
}

func (g *guard) prepare(action, ref string) doc {
	g.root = must(filepath.EvalSymlinks(must(os.Getwd())))
	g.spec = specrune.WorkflowDir(g.root)
	g.tasks = specrune.TasksDir(g.root)
	g.runtimeDir = filepath.Join(g.spec, specrune.DirRuntime)
	g.stateDir = filepath.Join(g.runtimeDir, "codex-goal")
	g.thread = os.Getenv("CODEX_THREAD_ID")
	require(threadID.MatchString(g.thread), "missing or invalid CODEX_THREAD_ID")
	g.key = "codex_" + g.thread
	g.exe = must(filepath.EvalSymlinks(must(os.Executable())))
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "SPECRUNE_CONTEXT_ID", "SPECRUNE_REPO"} {
		require(os.Getenv(name) == "", "unexpected override: "+name)
	}
	if action == "stage" || action == "finish" || action == "archive" {
		_, managed := os.LookupEnv("SPECRUNE_GOAL_OPERATION")
		require(!managed, "unexpected override: SPECRUNE_GOAL_OPERATION")
	}
	platform, resolved, err := specrune.ResolveSession("")
	check(err)
	require(platform == "codex" && resolved == g.key, "unexpected Codex session identity")
	g.requireEnabled()
	require(len(bytes.TrimSpace(g.readWorkflow())) > 0, "empty workflow")
	require(must(filepath.EvalSymlinks(g.git("rev-parse", "--show-toplevel"))) == g.root, "run from Git worktree root")
	g.safe(g.sessionPointer())
	g.safe(g.stateDir)
	g.requireIgnoredReceipt()
	if action == "pin" && !exists(g.stateDir) {
		require(!exists(filepath.Join(g.runtimeDir, "goal-v1.json")), "shared Goal record exists, use a separate worktree")
		dir := dirIdentity(must(os.Stat(g.validateRef(ref))))
		if first := g.registerPin(ref, dir, true); first != nil {
			return first
		}
	}
	require(exists(g.stateDir), "no guard state in this worktree")
	if action == "stage" {
		g.lock = os.NewFile(3, "inherited goal lock")
		require(g.lock != nil && os.SameFile(must(g.lock.Stat()), must(os.Stat(g.safe(g.stateDir)))), "expected inherited worktree lock")
		check(fslock.TryLockExclusive(g.lock))
		g.lease = os.NewFile(4, "inherited worktree lease")
		require(g.lease != nil && os.SameFile(must(g.lease.Stat()), must(os.Stat(g.root))), "expected inherited Goal lease")
		check(syscall.Flock(int(g.lease.Fd()), syscall.LOCK_SH|syscall.LOCK_NB))
	} else {
		g.lock = must(os.OpenFile(g.safe(g.stateDir), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0))
		waitLock(g.lock, 90*time.Second)
	}
	require(os.SameFile(must(g.lock.Stat()), must(os.Stat(g.safe(g.stateDir)))), "guard directory replaced while waiting")
	return nil
}

// Never remove the lock or supersede an owner when a subprocess is stuck.
func waitLock(file *os.File, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		err := fslock.TryLockExclusive(file)
		if !errors.Is(err, fslock.ErrBusy) && !errors.Is(err, syscall.EINTR) {
			check(err)
			return
		}
		require(time.Now().Before(deadline), "worktree busy: timed out waiting for Goal lock")
		time.Sleep(25 * time.Millisecond)
	}
}

// Guard the first pin before its receipt directory exists. Runtime requests
// share this lock and still serialize on stateDir, including inherited stages.
func worktreeLease() *os.File {
	dir := must(os.Open("."))
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		_ = dir.Close()
		panic(fmt.Errorf("worktree busy: cannot acquire Goal lock: %w", err))
	}
	return dir
}

func (g *guard) close() {
	if g.lock != nil {
		_ = g.lock.Close()
	}
	if g.lease != nil {
		_ = g.lease.Close()
	}
}

// Request handles one native operation, returning a machine-readable receipt
// on refusal as well as success. Never retry an interrupted write here.
func Request(action, ref string) (output doc) {
	g := &guard{}
	defer g.close()
	defer func() {
		if err := recover(); err != nil {
			output = doc{"ok": false, "reason": fmt.Sprint(err)}
			if g.stateDir != "" {
				output["receipt"] = g.receipt(g.thread)
			}
		}
	}()
	g.lease = worktreeLease()
	state := g.prepare(action, ref)
	if state == nil {
		state = g.execute(action, ref)
	}
	output = doc{"ok": true}
	for _, k := range []string{"phase", "taskRef", "completedAt", "archivedRef", "commit"} {
		if value, ok := state[k]; ok {
			output[k] = value
		}
	}
	return output
}
