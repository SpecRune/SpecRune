package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func guardFixture(t *testing.T) {
	t.Helper()
	oldRoot, oldTasks, oldState := root, tasks, stateDir
	t.Cleanup(func() {
		root, tasks, stateDir = oldRoot, oldTasks, oldState
	})
	root = must(filepath.EvalSymlinks(t.TempDir()))
	tasks = filepath.Join(root, ".specrune", "tasks")
	stateDir = filepath.Join(root, ".specrune", ".runtime", "codex-goal")
	check(os.MkdirAll(tasks, 0700))
	check(os.MkdirAll(stateDir, 0700))
}

func expectGuardRefusal(t *testing.T, want string, run func()) {
	t.Helper()
	defer func() {
		failure := recover()
		if err, ok := failure.(error); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("wanted refusal containing %q, got %v", want, failure)
		}
	}()
	run()
}

func TestGuardArchivedReceiptCannotRepinSameName(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-reused"
	// Previous Python receipts used the JSON number 1, not a version string.
	data := must(json.Marshal(doc{
		"version": 1, "contextKey": key, "taskRef": ref, "phase": "archived",
		"pin": doc{"root": root},
	}))
	path := receipt(thread)
	check(os.WriteFile(path, data, 0600))
	check(os.MkdirAll(filepath.Join(root, ref), 0700))
	expectGuardRefusal(t, "state is archived", func() { execute("pin", ref) })
	if string(read(path)) != string(data) {
		t.Fatal("reused name overwrote the original receipt")
	}
}

func TestGuardInterruptedWritesNeverRepeat(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-item"
	for _, phase := range []string{"archiving", "finishing", "uncertain"} {
		data := must(json.Marshal(doc{
			"version": 1, "contextKey": key, "taskRef": ref, "phase": phase,
			"pin": doc{"root": root},
		}))
		path := receipt(thread)
		check(os.WriteFile(path, data, 0600))
		for _, action := range []string{"pin", "finish", "archive", "release"} {
			expectGuardRefusal(t, "state is "+phase, func() { execute(action, ref) })
			if string(read(path)) != string(data) {
				t.Fatalf("unexpected write during %s in %s", action, phase)
			}
		}
	}
}

func TestGuardTaskReferencesAndOtherReservations(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-工作"
	check(os.Mkdir(filepath.Join(root, ref), 0700))
	if validateRef(ref) != filepath.Join(root, ref) {
		t.Fatal("Unicode task names must resolve literally")
	}
	for _, invalid := range []string{
		"", "item", ".specrune/tasks/archive", ".specrune/tasks/../config.yaml",
		ref + "/child", ref + "\n", ".specrune/tasks/*", ".specrune/tasks/./item",
	} {
		expectGuardRefusal(t, "expected full active taskRef", func() { validateRef(invalid) })
	}
	check(os.WriteFile(filepath.Join(stateDir, "other.json"),
		[]byte(`{"taskRef":".specrune/tasks/01-02-工作","phase":"uncertain"}`), 0600))
	expectGuardRefusal(t, "already guarded", func() { pin(ref) })
}

func TestGuardReservationFollowsTaskDirectory(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-renamed"
	folder := filepath.Join(root, ref)
	check(os.Mkdir(folder, 0700))
	pinned := identity(folder, doc{})
	for _, phase := range []string{"running", "finished", "finishing", "archiving", "uncertain"} {
		t.Run(phase, func(t *testing.T) {
			data := must(json.Marshal(doc{
				"taskRef": ".specrune/tasks/01-02-original", "phase": phase,
				"pin": doc{"root": root, "identity": pinned},
			}))
			check(os.WriteFile(filepath.Join(stateDir, "other.json"), data, 0600))
			expectGuardRefusal(t, "already guarded", func() { pin(ref) })
		})
	}
}

func TestGuardTaskIdentityRoundTrip(t *testing.T) {
	guardFixture(t)
	folder := filepath.Join(tasks, "01-02-item")
	check(os.Mkdir(folder, 0700))
	payload := []byte(`{"id":"item","title":"Item","createdAt":"2026-01-02","branch":"work",
"base_branch":"main","status":"in_progress","children":[],"meta":{"tracker":"test:repo#1"}}`)
	check(os.WriteFile(filepath.Join(folder, "task.json"), payload, 0600))
	id := identity(folder, metadata(folder, "in_progress"))
	receiptID := decode(must(json.Marshal(id)))
	if !equal(id, receiptID) || !equal(receiptID["dependencies"], []any{}) || receiptID["tracker"] != "test:repo#1" {
		t.Fatal("JSON round-trip lost the version-one identity")
	}
	// A fresh directory with byte-identical metadata must still be a new task.
	check(os.Rename(folder, folder+"-old"))
	check(os.Mkdir(folder, 0700))
	check(os.WriteFile(filepath.Join(folder, "task.json"), payload, 0600))
	replacement := identity(folder, metadata(folder, "in_progress"))
	if equal(replacement, receiptID) {
		t.Fatal("same-path replacement was treated as the pinned task")
	}
}

func TestFirstPinPublishesOnlyLockedCompleteJournal(t *testing.T) {
	guardFixture(t)
	oldRuntime, oldLock := runtimeDir, lock
	t.Cleanup(func() {
		if lock != nil {
			_ = lock.Close()
		}
		runtimeDir, lock = oldRuntime, oldLock
	})
	runtimeDir = filepath.Dir(stateDir)
	check(os.Remove(stateDir)) // This fixture starts before the first pin.

	// Fail serialization after opening the private staging directory.
	expectGuardRefusal(t, "unsupported type", func() {
		publishFirstPin(doc{"bad": make(chan int)})
	})
	if len(must(os.ReadDir(runtimeDir))) != 0 {
		t.Fatal("failed pin left a journal or staging files")
	}
	check(lock.Close())

	state := doc{"contextKey": key, "phase": "running"}
	publishFirstPin(state)
	if !equal(decode(read(receipt(thread))), state) {
		t.Fatal("first receipt not published intact")
	}
	observer := must(os.Open(stateDir))
	defer func() { _ = observer.Close() }()
	if syscall.Flock(int(observer.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != syscall.EWOULDBLOCK {
		t.Fatal("published journal not locked")
	}
}

func TestGuardGoalInput(t *testing.T) {
	guardFixture(t)
	old := sr
	t.Cleanup(func() { sr = old })
	sr = filepath.Join(root, "fixture cli")
	check(os.WriteFile(sr, []byte(`#!/bin/sh
set -eu
test "$*" = "task goal-input $TEST_KIND --stdin --json"
cat > received
printf '%s\n' "$TEST_REPLY"
exit "$TEST_EXIT"
`), 0700))
	t.Setenv("TEST_EXIT", "0")
	raw := []byte("- [X] 条目\r\n")
	digest := sha(raw)
	scope := sha([]byte("- [ ] 条目\r\n"))
	for _, tc := range []struct {
		kind, field string
		value       any
		want        string
	}{
		{"scope", "scope", scope, scope},
		{"workflow", "valid", true, digest},
		{"review", "approved", true, digest},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			t.Setenv("TEST_KIND", tc.kind)
			reply := doc{"version": 1, "kind": tc.kind, "digest": digest, tc.field: tc.value}
			call := func() string {
				t.Setenv("TEST_REPLY", string(must(json.Marshal(reply))))
				return goalInput(tc.kind, raw)
			}
			if got := call(); got != tc.want || string(read(filepath.Join(root, "received"))) != string(raw) {
				t.Fatalf("input or digest mismatch: %q", got)
			}
			for _, bad := range []struct {
				key   string
				value any
			}{
				{"version", "1"}, {"version", 2}, {"kind", "other"}, {"digest", scope},
				{tc.field, "true"}, {tc.field, false}, {tc.field, nil},
			} {
				original := reply[bad.key]
				reply[bad.key] = bad.value
				expectGuardRefusal(t, "", func() { call() })
				reply[bad.key] = original
			}
			t.Setenv("TEST_EXIT", "2")
			expectGuardRefusal(t, "goal-input", func() { call() })
		})
	}
}
