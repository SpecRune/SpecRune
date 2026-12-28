package main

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
	build := func(dir, name, pkg string) string {
		bin := filepath.Join(t.TempDir(), name)
		cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, pkg)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", name, err, out)
		}
		return bin
	}
	cli := os.Getenv("SPECRUNE_TEST_BIN")
	if cli == "" {
		cli = build("../../../core", "specrune", "./cmd/specrune")
	}
	cli = must(filepath.Abs(cli))
	guard := build(".", "specrune-goal", ".")
	t.Run("FirstPin", func(t *testing.T) {
		newGoalProject(t, cli, guard).firstPin()
	})
	t.Run("InterruptedLifecycle", func(t *testing.T) {
		newGoalProject(t, cli, guard).interruptedLifecycle()
	})
}

type goalProject struct {
	t                          *testing.T
	ctx                        context.Context
	dir, home, cli, guard, ref string
}

// The CLI shim and Git hook only provide rendezvous points. Every CLI request,
// including the ones in a private staging worktree, goes to the real binary.
const pauseScript = `
pwd -P > "$GATE/ready"
i=0
while [ ! -f "$GATE/resume" ]; do
    i=$((i+1))
    [ "$i" -lt 600 ] || exit 70
    sleep 0.05
done
`

func newGoalProject(t *testing.T, cli, guard string) *goalProject {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	p := &goalProject{t: t, ctx: ctx, cli: cli, guard: guard,
		dir: filepath.Join(t.TempDir(), "项目 (fixture)"), home: must(filepath.EvalSymlinks(t.TempDir()))}
	check(os.Mkdir(p.dir, 0700))
	p.dir = must(filepath.EvalSymlinks(p.dir))
	check(os.WriteFile(filepath.Join(p.home, "sr"), []byte(`#!/bin/sh
set -eu
case "$*" in
    "${STOP_AT:-} "*) "$REAL_CLI" "$@"
`+pauseScript+`    ;;
    *) exec "$REAL_CLI" "$@" ;;
esac
`), 0700))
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
		"PATH=" + os.Getenv("PATH"), "GOMAXPROCS=2", "HOME=" + p.home, "USERPROFILE=" + p.home, "CFFIXED_USER_HOME=" + p.home, "TMPDIR=" + p.home,
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file", "GIT_TERMINAL_PROMPT=0",
		"SPECRUNE_NO_UPDATE=1", "SPECRUNE_AUTO_UPDATE=0", "CODEX_THREAD_ID=fixture", "REAL_CLI=" + p.cli, "SPECRUNE_BIN=" + filepath.Join(p.home, "sr"),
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
	reply := decode([]byte(p.run(p.guard, action, "--ref", p.ref)))
	if reply["ok"] != true || reply["taskRef"] != p.ref || reply["phase"] != phase {
		p.t.Fatalf("%s: want %s, got %v", action, phase, reply)
	}
	return reply
}

func (p *goalProject) start(action string, env ...string) *exec.Cmd {
	p.t.Helper()
	cmd := p.command(p.guard, action, "--ref", p.ref)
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

func (p *goalProject) pause(action, at string) (*exec.Cmd, func()) {
	p.t.Helper()
	gate := p.t.TempDir()
	cmd := p.start(action, "STOP_AT="+at, "GATE="+gate)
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
			if action == "finish" {
				if !filepath.IsLocal(must(filepath.Rel(p.home, work))) ||
					decode(must(os.ReadFile(filepath.Join(work, p.ref, "task.json"))))["status"] != "completed" {
					p.t.Fatalf("finish did not complete in a private worktree: %s", work)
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

func (p *goalProject) firstPin() {
	prd := p.ref + "/prd.md"
	original := p.read(prd)
	pin, resume := p.pause("pin", "task goal-input scope")
	p.write(prd, original+"- [ ] Add another item\n")
	resume()
	p.expectRefusal(pin, "PRD changed during inspection")
	p.write(prd, original)
	if exists(filepath.Join(p.dir, journal)) {
		p.t.Fatal("stale PRD left a native reservation")
	}

	pin, resume = p.pause("pin", "task doc")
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
	p.interrupt("finish", "task finish", "finishing")
	p.expect("recover", "running")
	if p.read(meta) != before || p.git("worktree", "list", "--porcelain") != worktrees {
		p.t.Fatal("interrupted finish changed live task or leaked worktree")
	}
	p.expect("finish", "finished")
	p.git("add", p.ref)
	p.git("commit", "-qm", "Record completion evidence")
	parent := p.git("rev-parse", "HEAD")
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
}
