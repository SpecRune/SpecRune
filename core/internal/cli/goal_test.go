package cli

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGoalUsageBeforeRepositoryAccess(t *testing.T) {
	const ref = ".specrune/tasks/12-01-demo"
	cases := [][]string{
		{"pin"}, {"finish"}, {"recover"}, {"release"}, {"archive"}, {"status", "--ref"},
		{"finish", "--ref", "demo"}, {"pin", "--ref", "../outside"}, {"pin", "--ref", ref, "--ref", ref},
		{"status", "--ref", ""}, {"pin", "--ref", ref, "--force"}, {"archive", "--no-commit", "--ref", ref},
		{"pin", "--ref", "help"}, {"archive", "--", "help"}, {"hook", "invalid"},
		{"_install-lock", "--ref", ref}, {"_stage", "--ref", ref}, {"_stage", "--", "hidden"}, {"unknown"},
	}
	for _, args := range cases {
		app := newHelpApp(t)
		var usage *UsageError
		if err := app.cmdGoal(args); !errors.As(err, &usage) {
			t.Errorf("goal %v: expected usage error, got %v", args, err)
		}
		if code := app.Run(slices.Concat([]string{"goal"}, args)); code != 2 || app.Stdout.(*bytes.Buffer).Len() != 0 {
			t.Errorf("goal %v: expected exit 2 and empty stdout, got %d %q", args, code, app.Stdout)
		}
	}
}

func TestGoalHookIgnoresUnrelatedInput(t *testing.T) {
	for _, raw := range []string{"", "{", "[]", `{"hook_event_name":"SessionStart"}`} {
		app := newHelpApp(t)
		app.Stdin = strings.NewReader(raw)
		if code := app.Run([]string{"goal", "hook"}); code != 0 || app.Stdout.(*bytes.Buffer).Len() != 0 || app.Stderr.(*bytes.Buffer).Len() != 0 {
			t.Errorf("unexpected hook output %d, %q %q", code, app.Stdout, app.Stderr)
		}
	}
}

func TestGoalHookDoesNotWaitForeverForInput(t *testing.T) {
	app := newHelpApp(t)
	input, writer := io.Pipe()
	defer func() { _ = writer.Close(); _ = input.Close() }()
	app.Stdin = input
	done := make(chan int, 1)
	go func() { done <- app.Run([]string{"goal", "hook"}) }()
	select {
	case code := <-done:
		if code != 0 || app.Stdout.(*bytes.Buffer).Len() != 0 || app.Stderr.(*bytes.Buffer).Len() != 0 {
			t.Errorf("stalled input should exit silently, got %d, %q %q", code, app.Stdout, app.Stderr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("goal hook waited indefinitely for stdin")
	}
}
