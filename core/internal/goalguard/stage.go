//go:build darwin || linux

package goalguard

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"specrune/internal/specrune"
)

// The child owns its temporary checkout and shares the parent's lock. If the
// coordinator dies while the CLI is running, this child can still clean up.
// The parent waits for cleanup before publishing anything in the live checkout.
func (g *guard) stageTask(s doc) (string, []byte) {
	cmd := exec.Command(g.exe, "goal", "_stage")
	cmd.Dir = g.root
	cmd.ExtraFiles = []*os.File{g.lock, g.lease}
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Git operations have their own deadlines. Killing the stage worker on
	// the same deadline would cancel its deferred worktree removal.
	raw, err := cmd.Output()
	if err != nil {
		panic(fmt.Errorf("isolated operation: %w %.400s", err, stderr.String()))
	}
	reply := decode(raw)
	for _, field := range []string{"taskRef", "phase", "beforeDigest"} {
		require(reply[field] == s[field], "isolated operation mismatch")
	}
	return str(reply["archivedRef"]), must(base64.StdEncoding.DecodeString(str(reply["metadata"])))
}

// _stage accepts no directory, executable or arbitrary command arguments.
// Read only this thread's in-flight receipt, after checking both inherited locks.
func RunStage(out io.Writer) (err error) {
	g := &guard{}
	defer g.close()
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("isolated Goal operation: %v", failure)
		}
	}()
	g.prepare("stage", "")
	s := decode(g.read(g.receipt(g.thread)))
	pinned, ok := s["pin"].(doc)
	require(ok && equal(s["version"], receiptVersion) && specrune.ValidGoalBindingID(str(s["binding"])) && s["contextKey"] == g.key && pinned["root"] == g.root &&
		pinned["binary"] == g.exe, "foreign stage receipt")
	ref, phase := str(s["taskRef"]), str(s["phase"])
	g.validateRef(ref)
	require(phase == "finishing" || phase == "archiving", "expected an in-flight operation")
	g.active(s, phase == "archiving")
	g.denyCustomHooks()
	reply := doc{"taskRef": ref, "phase": phase, "beforeDigest": s["beforeDigest"]}
	g.isolatedTask(ref, func(work string) {
		workRoot := must(os.OpenRoot(work))
		defer func() { _ = workRoot.Close() }()
		readMetadata := func(path string) []byte {
			return must(workRoot.ReadFile(filepath.Join(path, "task.json")))
		}
		require(sha(readMetadata(ref)) == s["beforeDigest"], "source changed while copying")
		if phase == "finishing" {
			require(specrune.ResolveActiveTask(work, g.key).TaskRef == ref, "isolated task binding changed")
			result := must(specrune.FinishTask(work, g.key, false))
			require(result.Completed && result.PreviousRef == ref && len(result.Bypassed) == 0 && len(result.Warnings) == 0, "unexpected finish receipt")
			reply["metadata"] = readMetadata(ref)
			return
		}
		result := must(specrune.ArchiveTask(work, specrune.ArchiveParams{Ref: ref, NoCommit: true}))
		dest := result.ArchivedRef
		validateDestination(ref, dest)
		require(!exists(filepath.Join(work, ref)), "isolated archive left active task")
		archived := must(specrune.LoadTask(filepath.Join(work, dest)))
		require(!result.Committed && len(result.Warnings) == 0 && specrune.RemoteStateHint(archived) == "", "unexpected archive receipt")
		reply["archivedRef"] = dest
		reply["metadata"] = readMetadata(dest)
	})
	// The parent's stdout pipe may have vanished. At this point the private
	// checkout and its Git registration have already been removed.
	return json.NewEncoder(out).Encode(reply)
}

func (g *guard) isolatedTask(ref string, action func(string)) {
	temp := must(os.MkdirTemp("", "specrune-goal-"))
	defer func() { check(os.RemoveAll(temp)) }()
	work := filepath.Join(must(filepath.EvalSymlinks(temp)), "work")
	// --no-checkout avoids checkout filters and keeps the operation independent
	// of project size. Never use the live task as the CLI's mutation target.
	g.git("worktree", "add", "--quiet", "--detach", "--no-checkout", work, "HEAD")
	defer g.git("worktree", "remove", "--force", work)
	copyFile := func(path string) {
		raw := g.read(path)
		dst := filepath.Join(work, must(filepath.Rel(g.root, path)))
		check(os.MkdirAll(filepath.Dir(dst), 0700))
		check(os.WriteFile(dst, raw, 0600))
	}
	copyFile(filepath.Join(g.spec, "workflow.md"))
	copyFile(g.sessionPointer())
	for _, path := range []string{g.safe(filepath.Join(g.spec, "config.yaml")), g.taskCache(ref)} {
		if exists(path) {
			copyFile(path)
		}
	}
	g.walkTask(filepath.Join(g.root, ref), copyFile)
	cfg := must(specrune.LoadConfig(work))
	require(len(cfg.Hooks("after_finish")) == 0 && len(cfg.Hooks("after_archive")) == 0, "custom lifecycle hooks require project-specific review")
	action(work)
}
