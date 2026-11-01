package trellis

import (
	"encoding/json"
	"fmt"
	"testing"
)

// hostRuntimeMatrixRow is deliberately a report type, rather than a test-name
// convention.  The latter made it too easy to mistake an installed asset for
// a host run.  Keep the evidence vocabulary in sync with design.md.
type hostRuntimeMatrixRow struct {
	Host     string   `json:"host"`
	Scenario string   `json:"scenario"`
	Level    string   `json:"level"`
	State    string   `json:"state"`
	Reason   string   `json:"reason"`
	Evidence []string `json:"evidence"`
}

// TestHostRuntimeSmokeMatrix is the reviewable, machine-readable inventory of
// host evidence.  The existing Node harnesses remain the behaviour tests; this
// test gives CI one stable place to see what they prove and what the current
// environment cannot express.  In particular, DSH installation tests are not
// upgraded to host-e2e merely because they write a profile.
func TestHostRuntimeSmokeMatrix(t *testing.T) {
	rows := []hostRuntimeMatrixRow{
		{"pi", "no-task", "harness", "passed", "fake host harness observes the no-agent/degradation boundary; real Pi is not launched", []string{"internal/trellis/piplatform/extension_e2e_test.go", "internal/trellis/piplatform/testdata/e2e/harness.mjs"}},
		{"pi", "active-task", "harness", "passed", "dispatch harness observes compiled context entering the child prompt", []string{"internal/trellis/piplatform/extension_e2e_test.go", "internal/trellis/piplatform/testdata/e2e/harness.mjs"}},
		{"pi", "identity/ticket", "harness", "passed", "CLI call log assertion covers the injected session key", []string{"internal/trellis/piplatform/extension_e2e_test.go"}},
		{"pi", "degradation", "harness", "passed", "fake host observes missing transport, revoked GG service and unsupported Lite diagnostics", []string{"internal/trellis/piplatform/testdata/e2e/harness.mjs"}},
		{"opencode", "no-task", "harness", "passed", "fresh main session observes no_task guidance", []string{"internal/trellis/ocplatform/plugin_e2e_test.go", "internal/trellis/ocplatform/testdata/e2e/harness.mjs"}},
		{"opencode", "active-task", "harness", "passed", "main/child session assertions distinguish active task from delegated scope", []string{"internal/trellis/ocplatform/testdata/e2e/harness.mjs"}},
		{"opencode", "identity/ticket", "harness", "passed", "bridge parity harness observes prompt/session payload", []string{"internal/cli/bridge_parity_e2e_test.go"}},
		{"opencode", "degradation", "harness", "passed", "session.get failure is observed as non-blocking no_task degradation", []string{"internal/trellis/ocplatform/testdata/e2e/harness.mjs", "internal/cli/bridge_parity_e2e_test.go"}},
		{"dsh", "no-task", "skip", "skipped", "no DSH desktop event loop is available in this test process; installation cannot prove host behaviour", []string{"internal/trellis/dshplatform_install_test.go", ".specrune/spec/subagents.md:323"}},
		{"dsh", "active-task", "skip", "skipped", "no DSH desktop event loop is available; use the isolated adapter/install evidence below", []string{"internal/trellis/dshplatform_install_test.go", "internal/trellis/dshplatform/plugin.js"}},
		{"dsh", "identity/ticket", "static", "passed", "DSH_SESSION_ID/context-key contract and isolated profile paths are checked; this is not a host run", []string{"internal/trellis/dshplatform/plugin.js", "internal/trellis/dshplatform_install_test.go"}},
		{"dsh", "degradation", "static", "passed", "plugin source contains observable bridge warning/cache degradation contract; no desktop event is claimed", []string{"internal/trellis/dshplatform/plugin.js"}},
	}

	seen := map[string]bool{}
	for _, row := range rows {
		key := row.Host + "/" + row.Scenario
		if seen[key] {
			t.Fatalf("duplicate matrix cell %s", key)
		}
		seen[key] = true
		if row.State != "passed" && row.State != "failed" && row.State != "skipped" {
			t.Fatalf("%s has invalid state %q", key, row.State)
		}
		if row.Level != "host-e2e" && row.Level != "adapter-e2e" && row.Level != "harness" && row.Level != "static" && row.Level != "skip" {
			t.Fatalf("%s has invalid evidence level %q", key, row.Level)
		}
		if row.State == "skipped" && row.Level != "skip" {
			t.Fatalf("%s skipped without skip evidence level", key)
		}
		if row.Level == "skip" && row.State != "skipped" {
			t.Fatalf("%s skip evidence is not explicitly skipped", key)
		}
		payload, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("HOST_MATRIX " + string(payload))
	}
	for _, host := range []string{"pi", "opencode", "dsh"} {
		for _, scenario := range []string{"no-task", "active-task", "identity/ticket", "degradation"} {
			if !seen[host+"/"+scenario] {
				t.Fatal(fmt.Sprintf("missing matrix cell %s/%s", host, scenario))
			}
		}
	}
}
