//go:build darwin || linux

package goalguard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestGuardProcessIsolation(t *testing.T) {
	cli := filepath.Join(must(filepath.EvalSymlinks(t.TempDir())), "CLI with spaces", "selected tool")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", cli, "./cmd/specrune")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build specrune: %v\n%s", err, out)
	}
	t.Run("Ownership", func(t *testing.T) {
		newGoalProject(t, cli).ownership()
	})
	t.Run("FirstPin", func(t *testing.T) {
		newGoalProject(t, cli).firstPin()
	})
	t.Run("InterruptedLifecycle", func(t *testing.T) {
		newGoalProject(t, cli).interruptedLifecycle()
	})
	for _, action := range []string{"finish", "archive"} {
		t.Run("SessionsLock/"+action, func(t *testing.T) {
			newGoalProject(t, cli).sessionsLock(action)
		})
	}
	t.Run("PendingSessions", func(t *testing.T) {
		newGoalProject(t, cli).pendingSessions()
	})
	t.Run("Rebind", func(t *testing.T) {
		newGoalProject(t, cli).rebind()
	})
	t.Run("OpenPipe", func(t *testing.T) {
		newGoalProject(t, cli).openPipe()
	})
	for _, at := range []string{"inspect", "recheck", "ignore"} {
		t.Run("ReleasedPin/"+at, func(t *testing.T) {
			newGoalProject(t, cli).releasedPin(at)
		})
	}
	t.Run("LegacyReceipt", func(t *testing.T) {
		newGoalProject(t, cli).legacyReceipt()
	})
	t.Run("PublicationLock", func(t *testing.T) {
		newGoalProject(t, cli).publicationLock()
	})
	t.Run("PublicationBinding", func(t *testing.T) {
		newGoalProject(t, cli).publicationBinding()
	})
	t.Run("PublicationSession", func(t *testing.T) {
		newGoalProject(t, cli).publicationSession()
	})
	t.Run("ProjectChange/afterCommit", func(t *testing.T) {
		newGoalProject(t, cli).projectChangeAfterCommit()
	})
	for _, tc := range []struct{ action, stage, at string }{
		{"pin", "first", "recheck"}, {"pin", "released", "recheck"},
		{"finish", "reserve", "recheck"}, {"archive", "reserve", "recheck"},
		{"finish", "publish", "cleanup"}, {"archive", "publish", "cleanup"},
		{"release", "write", "inspect"}, {"recover", "write", "inspect"},
	} {
		for _, change := range []string{"disabled", "unignored"} {
			t.Run("ProjectChange/"+tc.action+"/"+tc.stage+"/"+change, func(t *testing.T) {
				newGoalProject(t, cli).projectChange(tc.action, tc.stage, tc.at, change)
			})
		}
	}
	for _, variant := range []string{"copied", "case", "legacy", "owner"} {
		t.Run("UnicodeSession/"+variant, func(t *testing.T) {
			newGoalProject(t, cli).unicodeSession(variant)
		})
	}
}

type goalProject struct {
	t                            *testing.T
	ctx                          context.Context
	dir, home, cli, realGit, ref string
}

// Pause real Git at the branch check after PRD inspection, before removing
// the private checkout, or in the live post-commit hook. The CLI is unmodified.
const pauseScript = `
pwd -P > "$GATE/ready"
i=0
while [ ! -f "$GATE/resume" ]; do
    i=$((i+1))
    [ "$i" -lt 600 ] || exit 70
    sleep 0.05
done
`

func newGoalProject(t *testing.T, cli string) *goalProject {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	p := &goalProject{t: t, ctx: ctx, cli: cli, realGit: must(exec.LookPath("git")),
		dir: filepath.Join(t.TempDir(), "项目 (fixture)"), home: must(filepath.EvalSymlinks(t.TempDir()))}
	check(os.Mkdir(p.dir, 0700))
	p.dir = must(filepath.EvalSymlinks(p.dir))
	check(os.WriteFile(filepath.Join(p.home, "git"), []byte(`#!/bin/sh
set -eu
case "${STOP_AT:-}:$*" in
    "inspect:--literal-pathspecs symbolic-ref "*|"recheck:--literal-pathspecs symbolic-ref "*|"ignore:check-ignore "*)
        if [ "$STOP_AT" = inspect ] || [ -e "$GATE/seen" ]; then
`+pauseScript+`        fi
        : > "$GATE/seen"
        ;;
    "cleanup:--literal-pathspecs worktree remove --force "*)
        (cd "$5"
`+pauseScript+`        )
        ;;
esac
exec "$REAL_GIT" "$@"
`), 0700))
	check(os.WriteFile(filepath.Join(p.home, "specrune"), []byte("#!/bin/sh\nexit 72\n"), 0700))
	p.git("init", "-qb", "main")
	p.git("config", "user.name", "Fixture")
	p.git("config", "user.email", "fixture@example.invalid")
	p.git("config", "core.hooksPath", p.home)
	p.run(cli, "init", "--tracker", "local", "--developer", "fixture", "--json")
	p.git("add", ".specrune")
	p.git("commit", "-qm", "Initialize")
	p.git("switch", "-qc", "feature/item")
	task := p.run(cli, "task", "create", "Item", "--slug", "item", "--description", "Add one item", "--base-branch", "main", "--json")
	p.ref = str(decode([]byte(task))["taskRef"])
	p.run(cli, "task", "set-decompose", p.ref, "One isolated change")
	p.write(p.ref+"/prd.md", "## Acceptance Criteria\n- [ ] Add one item\n")
	p.run(cli, "task", "start", p.ref, "--allow-empty-context", "--json")
	p.git("add", p.ref)
	p.git("commit", "-qm", "Prepare item")
	return p
}

func (p *goalProject) command(name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(p.ctx, name, args...)
	cmd.Dir = p.dir
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = []string{
		"PATH=" + p.home + ":/usr/bin:/bin", "GOMAXPROCS=2", "HOME=" + p.home, "USERPROFILE=" + p.home, "CFFIXED_USER_HOME=" + p.home, "TMPDIR=" + p.home,
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file", "GIT_TERMINAL_PROMPT=0",
		"SPECRUNE_NO_UPDATE=1", "SPECRUNE_AUTO_UPDATE=0", "CODEX_THREAD_ID=fixture", "REAL_GIT=" + p.realGit, "SPECRUNE_BIN=" + filepath.Join(p.home, "specrune"),
	}
	return cmd
}

func (p *goalProject) run(name string, args ...string) string {
	p.t.Helper()
	cmd := p.command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		p.t.Fatalf("%v: %v\n%s%s", cmd.Args, err, out, &stderr)
	}
	return strings.TrimSuffix(string(out), "\n")
}

func (p *goalProject) git(args ...string) string { return p.run("git", args...) }
func (p *goalProject) write(name, body string) {
	check(os.WriteFile(filepath.Join(p.dir, name), []byte(body), 0600))
}
func (p *goalProject) read(name string) string {
	return string(must(os.ReadFile(filepath.Join(p.dir, name))))
}

func (p *goalProject) expect(action, phase string) doc {
	p.t.Helper()
	reply := decode([]byte(p.run(p.cli, "goal", action, "--ref", p.ref)))
	if reply["ok"] != true || reply["taskRef"] != p.ref || reply["phase"] != phase {
		p.t.Fatalf("%s: want %s, got %v", action, phase, reply)
	}
	return reply
}

func (p *goalProject) start(action string, env ...string) *exec.Cmd {
	p.t.Helper()
	cmd := p.command(p.cli, "goal", action, "--ref", p.ref)
	cmd.Env = append(cmd.Env, env...)
	cmd.Stdout, cmd.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
	check(cmd.Start())
	return cmd
}

func (p *goalProject) expectRefusal(cmd *exec.Cmd, reason string) {
	p.t.Helper()
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 1 {
		p.t.Fatalf("%v: want refusal containing %q, got %v %s %s", cmd.Args, reason, err, cmd.Stdout, cmd.Stderr)
	}
	reply := decode(cmd.Stdout.(*bytes.Buffer).Bytes())
	if reply["ok"] != false || !strings.Contains(str(reply["reason"]), reason) {
		p.t.Fatalf("%v: want refusal containing %q, got %v", cmd.Args, reason, reply)
	}
}

func (p *goalProject) pause(action, at string, env ...string) (*exec.Cmd, func()) {
	p.t.Helper()
	gate := p.t.TempDir()
	cmd := p.start(action, append(env, "STOP_AT="+at, "GATE="+gate)...)
	resume := func() { check(os.WriteFile(filepath.Join(gate, "resume"), nil, 0600)) }
	p.t.Cleanup(func() {
		resume()
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		ready, _ := os.ReadFile(filepath.Join(gate, "ready"))
		if work, ok := strings.CutSuffix(string(ready), "\n"); ok {
			if at == "cleanup" {
				if !filepath.IsLocal(must(filepath.Rel(p.home, work))) ||
					action == "finish" && decode(must(os.ReadFile(filepath.Join(work, p.ref, "task.json"))))["status"] != "completed" ||
					action == "archive" && exists(filepath.Join(work, p.ref)) {
					p.t.Fatalf("%s did not complete in a private worktree: %s", action, work)
				}
			} else if work != p.dir {
				p.t.Fatalf("%s paused in wrong worktree %s", action, work)
			}
			return cmd, resume
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			p.t.Fatalf("timeout waiting for %s: %v %s %s", action, cmd.Wait(), cmd.Stdout, cmd.Stderr)
		}
	}
}

const journal = ".specrune/.runtime/codex-goal"

func (p *goalProject) installLock(dir *os.File, want bool) {
	p.t.Helper()
	cmd := p.command(p.cli, "goal", "_install-lock")
	if dir != nil {
		cmd.ExtraFiles = []*os.File{dir}
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if want && (err != nil || string(out) != "locked\n" || stderr.Len() != 0) ||
		!want && (err == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || stderr.Len() == 0) {
		p.t.Fatalf("install-lock want success %t: %v %q %q", want, err, out, stderr.String())
	}
}

func (p *goalProject) ownership() {
	installer := must(os.Open(p.dir))
	defer func() { _ = installer.Close() }()
	competitor := must(os.Open(p.dir))
	defer func() { _ = competitor.Close() }()
	regular := must(os.Open(filepath.Join(p.dir, p.ref, "task.json")))
	defer func() { _ = regular.Close() }()
	p.installLock(nil, false)
	p.installLock(regular, false)
	p.installLock(installer, true)
	p.installLock(competitor, false)
	p.expectRefusal(p.start("pin"), "worktree busy")
	if exists(filepath.Join(p.dir, journal)) {
		p.t.Fatal("installer lost ownership before first pin")
	}
	check(installer.Close())
	p.expectRefusal(p.start("pin", "CODEX_THREAD_ID="), "CODEX_THREAD_ID")
	p.expectRefusal(p.start("pin", "SPECRUNE_CONTEXT_ID=codex_fixture"), "unexpected override")
	p.expectRefusal(p.start("pin", "DSH_SESSION_ID=other"), "会话身份冲突")
	p.run(p.cli, "task", "start", p.ref, "--allow-empty-context", "--context-key", "codex_other", "--json")
	first, resume := p.pause("pin", "inspect", "CODEX_THREAD_ID=other")
	// Installation must wait. A competing native pin can win before publication.
	p.installLock(competitor, false)
	p.expect("pin", "running")
	resume()
	p.expectRefusal(first, "already guarded")
	path := journal + "/" + sha([]byte("fixture")) + ".json"
	before := p.read(path)
	record := decode([]byte(before))
	if !equal(record["version"], 2) || record["pin"].(doc)["binary"] != p.cli ||
		record["binding"] != decode([]byte(p.read(fixturePointer)))["workflow_binding_id"] {
		p.t.Fatalf("receipt did not bind the running CLI: %s", before)
	}
	p.expectRefusal(p.start("finish", "CODEX_THREAD_ID=other"), "no pin")
	p.expectRefusal(p.start("finish", "SPECRUNE_GOAL_OPERATION="), "unexpected override")
	event := must(json.Marshal(doc{
		"hook_event_name": "PreToolUse", "tool_name": "Bash", "session_id": "fixture",
		"cwd": p.dir, "tool_input": doc{"command": "'" + p.cli + "' task finish"},
	}))
	hook := p.command(p.cli, "goal", "hook")
	hook.Env = []string{}
	hook.Stdin = bytes.NewReader(event)
	response := decode(must(hook.Output()))["hookSpecificOutput"].(doc)
	if response["permissionDecision"] != "deny" || !strings.Contains(str(response["permissionDecisionReason"]), "'"+p.cli+"' goal status --ref") {
		p.t.Fatalf("empty-environment hook did not use the running CLI: %v", response)
	}
	p.expectRefusal(p.start("pin", "CODEX_THREAD_ID=other"), "already guarded")
	originalRef := p.ref
	p.ref = ".specrune/tasks/01-02-foreign"
	p.expectRefusal(p.start("release"), "expected original full taskRef")
	p.ref = originalRef
	if p.read(path) != before {
		p.t.Fatal("foreign request changed the original receipt")
	}
	stage := p.command(p.cli, "goal", "_stage")
	stage.ExtraFiles = []*os.File{competitor}
	if out, err := stage.CombinedOutput(); err == nil || !strings.Contains(string(out), "expected inherited worktree lock") {
		p.t.Fatalf("accepted a lock on the wrong directory: %v %s", err, out)
	}
	metadata := p.read(p.ref + "/task.json")
	pointer := p.read(".specrune/.runtime/sessions/codex_fixture.json")
	p.expect("status", "running")
	p.expect("release", "released")
	if p.read(p.ref+"/task.json") != metadata || p.read(".specrune/.runtime/sessions/codex_fixture.json") != pointer {
		p.t.Fatal("release changed the task or session pointer")
	}
	p.installLock(competitor, true)
}

func (p *goalProject) firstPin() {
	prd := p.ref + "/prd.md"
	original := p.read(prd)
	pin, resume := p.pause("pin", "inspect")
	p.write(prd, original+"- [ ] Add another item\n")
	resume()
	p.expectRefusal(pin, "PRD changed during inspection")
	p.write(prd, original)
	if exists(filepath.Join(p.dir, journal)) {
		p.t.Fatal("stale PRD left a native reservation")
	}

	pin, resume = p.pause("pin", "inspect")
	if exists(filepath.Join(p.dir, journal)) {
		p.t.Fatal("native reservation published before inspection")
	}
	req := must(json.Marshal(doc{"id": 1, "method": "goal.guard", "params": doc{
		"repoRoot": p.dir, "contextKey": "codex_fixture", "taskRef": p.ref, "command": "inspect",
	}}))
	shared := p.command(p.cli, "hook-serve")
	shared.Stdin = strings.NewReader(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(req), req))
	response := must(shared.Output())
	_, frame, ok := bytes.Cut(response, []byte("\r\n\r\n"))
	if !ok {
		p.t.Fatalf("missing hook-serve frame: %s", response)
	}
	decision, _ := decode(frame)["decision"].(doc)
	if decision["allow"] != false {
		p.t.Fatalf("shared guard unexpectedly authorized: %s", frame)
	}
	const record = ".specrune/.runtime/goal-v1.json"
	before := p.read(record)
	resume()
	p.expectRefusal(pin, "shared Goal")
	if exists(filepath.Join(p.dir, journal)) || p.read(record) != before {
		p.t.Fatal("native pin changed shared ownership")
	}
}

func (p *goalProject) interrupt(action, at, phase string) {
	p.t.Helper()
	cmd, resume := p.pause(action, at)
	if action == "archive" {
		// The live post-commit hook may need to acquire the same session lock.
		check(p.takeSessionsLock().Close())
	}
	receiptPath := journal + "/" + sha([]byte("fixture")) + ".json"
	before := p.read(receiptPath)
	if decode([]byte(before))["phase"] != phase {
		p.t.Fatalf("%s: wrong phase before kill: %s", action, before)
	}
	check(cmd.Process.Kill())
	if err := cmd.Wait(); err == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		p.t.Fatalf("expected SIGKILL, got %v", err)
	}
	// Only the coordinator was killed. The live child must still own the lock.
	dir := must(os.Open(filepath.Join(p.dir, journal)))
	if action == "finish" && !errors.Is(syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK) {
		_ = dir.Close()
		p.t.Fatal("stage lost the inherited lock")
	}
	if action == "finish" {
		candidate := must(os.Open(p.dir))
		defer func() { _ = candidate.Close() }()
		p.installLock(candidate, false)
	}
	resume()
	waitLock(dir, 20*time.Second)
	check(dir.Close())
	p.expectRefusal(p.start(action), "state is "+phase)
	if p.read(receiptPath) != before {
		p.t.Fatalf("%s replay changed receipt", action)
	}
}

func (p *goalProject) interruptedLifecycle() {
	p.expect("pin", "running")
	meta := p.ref + "/task.json"
	before := p.read(meta)
	worktrees := p.git("worktree", "list", "--porcelain")
	const open = "### F1 · blocker · item.go:1\nEvidence: missing item\n- R1 open: missing item\n"
	p.write(p.ref+"/review.md", open+"Verdict: green\n")
	p.expectRefusal(p.start("finish"), "Verdict: green")
	p.write(p.ref+"/review.md", open+"- Fix1 fixed: add item\nProof: failed before fix\n- R2 verified: item present\nVerdict: green\n")
	p.write(p.ref+"/prd.md", "## Acceptance Criteria\n- [x] Add a different item\n")
	p.expectRefusal(p.start("finish"), "scope")
	p.write(p.ref+"/prd.md", "## Acceptance Criteria\n- [x] Add one item\n")
	p.interrupt("finish", "cleanup", "finishing")
	p.expect("recover", "running")
	if p.read(meta) != before || p.git("worktree", "list", "--porcelain") != worktrees {
		p.t.Fatal("interrupted finish changed live task or leaked worktree")
	}
	if reply := p.expect("finish", "finished"); !equal(reply, p.expect("finish", "finished")) {
		p.t.Fatal("completed finish was replayed")
	}
	p.git("add", p.ref)
	p.git("commit", "-qm", "Record completion evidence")
	parent := p.git("rev-parse", "HEAD")
	const other = ".specrune/.runtime/sessions/codex_other.json"
	for _, ref := range []string{"./" + filepath.Base(p.ref), "tasks/" + filepath.Base(p.ref),
		strings.ReplaceAll(p.ref, "/", "\\"), filepath.Join(p.dir, p.ref)} {
		p.write(other, string(must(json.Marshal(doc{"current_task": ref}))))
		p.expectRefusal(p.start("archive"), "another session still points")
		if p.git("rev-parse", "HEAD") != parent || decode([]byte(p.read(other)))["current_task"] != ref {
			p.t.Fatalf("archive changed the other session or HEAD for alias %q", ref)
		}
	}
	check(os.Remove(filepath.Join(p.dir, other)))
	const note = "user file.txt"
	p.write(note, "staged\n")
	p.git("add", "--", note)
	staged := p.git("rev-parse", ":"+note)
	p.write(note, "unstaged\n")
	check(os.WriteFile(filepath.Join(p.home, "post-commit"), []byte("#!/bin/sh\nset -eu\n"+pauseScript), 0700))
	p.interrupt("archive", "", "archiving")
	commit := p.git("rev-parse", "HEAD")
	reply := p.expect("recover", "archived")
	dest := str(reply["archivedRef"])
	if reply["commit"] != commit || !equal(reply, p.expect("recover", "archived")) || !equal(reply, p.expect("archive", "archived")) {
		p.t.Fatalf("did not reconcile original archive: %v", reply)
	}
	if p.git("rev-parse", "HEAD") != commit || p.git("rev-parse", "HEAD^") != parent ||
		p.git("rev-parse", "HEAD:"+dest) != p.git("rev-parse", parent+":"+p.ref) {
		p.t.Fatal("archive changed history or task contents")
	}
	if p.git("diff", parent, "HEAD", "--", ".", ":!"+p.ref, ":!"+dest) != "" ||
		p.git("rev-parse", ":"+note) != staged || p.read(note) != "unstaged\n" {
		p.t.Fatal("archive altered unrelated staged or unstaged work")
	}
	if exists(filepath.Join(p.dir, ".specrune/.runtime/sessions/codex_fixture.json")) ||
		strings.Contains(p.git("worktree", "list", "--porcelain"), "\nworktree ") {
		p.t.Fatal("archive left a stale session or staging worktree")
	}
	archived := decode([]byte(p.read(fixtureReceipt)))
	delete(archived, "binding")
	p.write(fixtureReceipt, string(must(json.Marshal(archived))))
	for _, action := range []string{"status", "recover", "archive"} {
		p.expectRefusal(p.start(action), "binding")
	}
}

const fixturePointer = ".specrune/.runtime/sessions/codex_fixture.json"

var fixtureReceipt = journal + "/" + sha([]byte("fixture")) + ".json"

func (p *goalProject) unchangedAfter() func() {
	var receipt string
	hasJournal := exists(filepath.Join(p.dir, journal))
	if hasJournal {
		receipt = p.read(fixtureReceipt)
	}
	pointer := p.read(fixturePointer)
	meta := p.read(p.ref + "/task.json")
	head, index := p.git("rev-parse", "HEAD"), p.read(".git/index")
	return func() {
		p.t.Helper()
		if hasJournal != exists(filepath.Join(p.dir, journal)) || hasJournal && receipt != p.read(fixtureReceipt) ||
			pointer != p.read(fixturePointer) || meta != p.read(p.ref+"/task.json") ||
			head != p.git("rev-parse", "HEAD") || index != p.read(".git/index") {
			p.t.Fatal("refusal changed receipt, pointer, task, HEAD or index")
		}
	}
}

func (p *goalProject) takeSessionsLock() *os.File {
	p.t.Helper()
	lock := must(os.Open(filepath.Join(p.dir, ".specrune/.runtime/sessions.lock")))
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		p.t.Fatalf("session lock held across an external operation: %v", err)
	}
	return lock
}

func (p *goalProject) sessionsLock(action string) {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	if action == "archive" {
		p.expect("finish", "finished")
		p.git("add", p.ref)
		p.git("commit", "-qm", "Complete item")
	}
	unchanged := p.unchangedAfter()
	lock := p.takeSessionsLock()
	defer func() { _ = lock.Close() }()
	p.expectRefusal(p.start(action), "session lock")
	unchanged()
}

func (p *goalProject) pendingSessions() {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	// An unrelated pending version must neither be recovered nor ignored.
	const path = ".specrune/.runtime/sessions.pending.json"
	pending := fmt.Sprintf(`{"schema":1,"versions":{"%s":true}}`, sha([]byte("other"))[:24])
	p.write(path, pending)
	unchanged := p.unchangedAfter()
	p.expectRefusal(p.start("finish"), "pending")
	unchanged()
	if p.read(path) != pending {
		p.t.Fatal("Goal changed the pending session record")
	}
}

func (p *goalProject) switchBack() {
	binding := decode([]byte(p.read(fixturePointer)))["workflow_binding_id"]
	other := decode([]byte(p.run(p.cli, "task", "create", "Other", "--slug", "other", "--description", "Another item", "--json")))
	p.run(p.cli, "task", "set-decompose", str(other["taskRef"]), "One other item")
	for _, ref := range []string{str(other["taskRef"]), p.ref} {
		p.run(p.cli, "task", "start", ref, "--allow-empty-context", "--json")
	}
	if binding == nil || binding == decode([]byte(p.read(fixturePointer)))["workflow_binding_id"] {
		p.t.Fatal("test did not change the workflow binding")
	}
}

func (p *goalProject) rebind() {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	p.switchBack()
	unchanged := p.unchangedAfter()
	for _, action := range []string{"status", "pin", "release", "finish"} {
		p.expectRefusal(p.start(action), "binding")
	}
	unchanged()
}

func (p *goalProject) openPipe() {
	p.expect("pin", "running")
	event := must(json.Marshal(doc{
		"hook_event_name": "PreToolUse", "tool_name": "Bash", "session_id": "fixture",
		"cwd": p.dir, "tool_input": doc{"command": "specrune task finish"},
	}))
	cmd := p.command(p.cli, "goal", "hook")
	var out bytes.Buffer
	cmd.Stdout = &out
	in := must(cmd.StdinPipe())
	defer func() { _ = in.Close() }()
	check(cmd.Start())
	must(in.Write(append(event, '\n')))
	check(cmd.Wait())
	if out.Len() == 0 || decode(out.Bytes())["hookSpecificOutput"].(doc)["permissionDecision"] != "deny" {
		p.t.Fatalf("open stdin: want deny, got %q", out.String())
	}
}

func (p *goalProject) releasedPin(at string) {
	p.expect("pin", "running")
	p.expect("release", "released")
	unchanged := p.unchangedAfter()
	prd := p.ref + "/prd.md"
	pin, resume := p.pause("pin", at)
	p.write(prd, p.read(prd)+"- [ ] Add another item\n")
	resume()
	p.expectRefusal(pin, "PRD changed during inspection")
	unchanged()
}

func (p *goalProject) legacyReceipt() {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	receipt := decode([]byte(p.read(fixtureReceipt)))
	delete(receipt, "binding")
	p.write(fixtureReceipt, string(must(json.Marshal(receipt))))
	unchanged := p.unchangedAfter()
	for _, action := range []string{"status", "pin", "finish", "release"} {
		p.expectRefusal(p.start(action), "binding")
	}
	unchanged()

	receipt["version"] = 1
	p.write(fixtureReceipt, string(must(json.Marshal(receipt))))
	unchanged = p.unchangedAfter()
	p.expect("status", "running")
	for _, action := range []string{"pin", "finish"} {
		p.expectRefusal(p.start(action), "legacy receipt")
	}
	unchanged()

	receipt["phase"] = "finishing"
	receipt["beforeDigest"] = sha([]byte(p.read(p.ref + "/task.json")))
	receipt["review"] = sha([]byte(p.read(p.ref + "/review.md")))
	p.write(fixtureReceipt, string(must(json.Marshal(receipt))))
	p.expect("recover", "running")
	p.expect("release", "released")
	receipt["phase"] = "released"
	if !equal(receipt, decode([]byte(p.read(fixtureReceipt)))) {
		p.t.Fatal("recovery or release manufactured a binding on a legacy receipt")
	}
	p.expect("pin", "running")
	p.expect("finish", "finished")
	receipt = decode([]byte(p.read(fixtureReceipt)))
	receipt["version"] = 1
	delete(receipt, "binding")
	p.write(fixtureReceipt, string(must(json.Marshal(receipt))))
	unchanged = p.unchangedAfter()
	p.expect("status", "finished")
	p.expectRefusal(p.start("archive"), "legacy receipt")
	unchanged()
}

func (p *goalProject) publicationLock() {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	unchanged := p.unchangedAfter()
	cmd, resume := p.pause("finish", "cleanup")
	lock := p.takeSessionsLock()
	defer func() { _ = lock.Close() }()
	resume()
	p.expectRefusal(cmd, "session lock")
	unchanged()
}

func (p *goalProject) publicationBinding() {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	before := p.read(fixtureReceipt)
	cmd, resume := p.pause("finish", "cleanup")
	p.switchBack()
	pointer, meta := p.read(fixturePointer), p.read(p.ref+"/task.json")
	resume()
	p.expectRefusal(cmd, "binding")
	if before != p.read(fixtureReceipt) || pointer != p.read(fixturePointer) || meta != p.read(p.ref+"/task.json") {
		p.t.Fatal("stale isolated result changed the live task or binding")
	}
}

func (p *goalProject) publicationSession() {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	p.expect("finish", "finished")
	p.git("add", p.ref)
	p.git("commit", "-qm", "Complete item")
	unchanged := p.unchangedAfter()
	cmd, resume := p.pause("archive", "cleanup")
	const other = ".specrune/.runtime/sessions/codex_other.json"
	p.write(other, string(must(json.Marshal(doc{"current_task": p.ref}))))
	resume()
	p.expectRefusal(cmd, "another session still points")
	unchanged()
	if decode([]byte(p.read(other)))["current_task"] != p.ref {
		p.t.Fatal("archive changed the new session")
	}
}

func (p *goalProject) projectChange(action, stage, at, change string) {
	if stage != "first" {
		p.expect("pin", "running")
	}
	if stage == "released" {
		p.expect("release", "released")
	}
	if action == "finish" || action == "archive" || action == "recover" {
		p.write(p.ref+"/review.md", "Verdict: green\n")
	}
	if action == "archive" {
		p.expect("finish", "finished")
		p.git("add", p.ref)
		p.git("commit", "-qm", "Complete item")
	}
	if action == "recover" {
		p.interrupt("finish", "cleanup", "finishing")
	}
	unchanged := p.unchangedAfter()
	var original *os.File
	path := filepath.Join(p.dir, fixtureReceipt)
	if stage == "reserve" {
		original = must(os.Open(path))
		defer func() { _ = original.Close() }()
	}
	cmd, resume := p.pause(action, at)
	reason := "SpecRune disabled"
	if change == "disabled" {
		p.write(".specrune-disabled", "")
	} else {
		const ignore = ".specrune/.gitignore"
		p.write(ignore, strings.Replace(p.read(ignore), ".runtime/\n", "", 1))
		reason = "git check-ignore"
	}
	resume()
	p.expectRefusal(cmd, reason)
	unchanged()
	// A stage worker can also refuse. Rewriting and then rolling back a
	// progress marker would leave identical bytes but a different inode.
	if original != nil && !os.SameFile(must(original.Stat()), must(os.Stat(path))) {
		p.t.Fatal("invalid project wrote a transition marker")
	}
}

func (p *goalProject) projectChangeAfterCommit() {
	p.expect("pin", "running")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	p.expect("finish", "finished")
	p.git("add", p.ref)
	p.git("commit", "-qm", "Complete item")
	check(os.WriteFile(filepath.Join(p.home, "post-commit"), []byte("#!/bin/sh\nset -eu\n"+pauseScript), 0700))
	cmd, resume := p.pause("archive", "")
	check(p.takeSessionsLock().Close())
	commit := p.git("rev-parse", "HEAD")
	p.write(".specrune-disabled", "")
	resume()
	p.expectRefusal(cmd, "SpecRune disabled")
	check(os.Remove(filepath.Join(p.dir, ".specrune-disabled")))
	before := p.read(fixtureReceipt)
	if decode([]byte(before))["phase"] != "uncertain" {
		p.t.Fatal("archive did not retain the interrupted commit for recovery")
	}
	cmd, resume = p.pause("recover", "inspect")
	const ignore = ".specrune/.gitignore"
	rules := p.read(ignore)
	p.write(ignore, strings.Replace(rules, ".runtime/\n", "", 1))
	resume()
	p.expectRefusal(cmd, "git check-ignore")
	if p.read(fixtureReceipt) != before {
		p.t.Fatal("failed recovery changed the archive receipt")
	}
	p.write(ignore, rules)
	if p.expect("recover", "archived")["commit"] != commit || p.git("rev-parse", "HEAD") != commit {
		p.t.Fatal("recovery did not confirm the original archive commit")
	}
}

func (p *goalProject) unicodeSession(variant string) {
	old := p.ref
	p.ref = strings.TrimSuffix(old, "-item") + "-验收"
	check(os.Rename(filepath.Join(p.dir, old), filepath.Join(p.dir, p.ref)))
	p.run(p.cli, "task", "start", p.ref, "--allow-empty-context", "--json")
	p.write(p.ref+"/review.md", "Verdict: green\n")
	p.git("add", "-A", "--", old, p.ref)
	p.git("commit", "-qm", "Use a Unicode task directory")
	pointer := p.read(fixturePointer)
	if empty(decode([]byte(pointer))["context_key_hash"]) {
		p.t.Fatal("missing owner in test session")
	}

	switch variant {
	case "owner":
		p.expect("pin", "running")
		p.expect("status", "running")
		p.expect("finish", "finished")
		p.git("add", p.ref)
		p.git("commit", "-qm", "Complete item")
		archive := p.expect("archive", "archived")
		if archive["commit"] != p.git("rev-parse", "HEAD") || exists(filepath.Join(p.dir, fixturePointer)) {
			p.t.Fatal("original thread did not archive the Unicode task")
		}
		return
	case "legacy":
		p.expect("pin", "running")
		receipt := decode([]byte(p.read(fixtureReceipt)))
		receipt["version"] = 1
		delete(receipt, "binding")
		p.write(fixtureReceipt, string(must(json.Marshal(receipt))))
		p.expect("status", "running")
		p.write(fixturePointer, string(must(json.Marshal(doc{"current_task": p.ref}))))
		p.expect("status", "running")
		p.run(p.cli, "task", "start", p.ref, "--allow-empty-context", "--context-key", "codex_other", "--json")
		p.write(fixturePointer, p.read(".specrune/.runtime/sessions/codex_other.json"))
		unchanged := p.unchangedAfter()
		for _, action := range []string{"status", "release"} {
			p.expectRefusal(p.start(action), "binding")
		}
		unchanged()
		return
	}

	other := "other"
	if variant == "case" {
		other = "Fixture"
	}
	alias := ".specrune/.runtime/sessions/codex_" + other + ".json"
	if variant == "copied" {
		p.write(alias, pointer)
	} else if !exists(filepath.Join(p.dir, alias)) {
		// Give both spellings the same inode on a case-sensitive test volume.
		check(os.Link(filepath.Join(p.dir, fixturePointer), filepath.Join(p.dir, alias)))
	}
	meta := p.read(p.ref + "/task.json")
	head, index := p.git("rev-parse", "HEAD"), p.read(".git/index")
	p.expectRefusal(p.start("pin", "CODEX_THREAD_ID="+other), "binding")
	p.expectRefusal(p.start("finish", "CODEX_THREAD_ID="+other), "no guard state")
	if exists(filepath.Join(p.dir, journal)) || p.read(fixturePointer) != pointer || p.read(alias) != pointer ||
		meta != p.read(p.ref+"/task.json") || head != p.git("rev-parse", "HEAD") || index != p.read(".git/index") {
		p.t.Fatal("foreign thread created a receipt or changed the project")
	}
}
