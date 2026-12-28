package specrune

import (
	"fmt"
	"strings"
	"testing"
)

func goalRoundFixture(round int, verdict string) string {
	return fmt.Sprintf("### Round %d\nReviewer: specrune-check\nOperation: %032x\nCandidate: %s\nVerdict: %s\n", round, round, verdict, verdict)
}

func expectGoalReview(t *testing.T, base, raw string, next int, want string) {
	t.Helper()
	n, verdict, ok := goalReview([]byte(raw), reviewBaseline{len(base), HashValue(base)}, fmt.Sprintf("%032x", next), next-1)
	if ok != (want != "") || verdict != want || (ok && n != next) {
		t.Fatalf("round=%d verdict=%q ok=%v, want round %d verdict %q", n, verdict, ok, next, want)
	}
}

func TestGoalReviewAppend(t *testing.T) {
	g := goalRoundFixture(1, "green")
	expectGoalReview(t, "", g, 1, "green")
	expectGoalReview(t, "", strings.ReplaceAll(g, "\n", "\r\n"), 1, "green")
	header := "# Review ledger\n\n## Findings\n\n## Rounds\n"
	full := header + strings.Replace(g, "Round 1", "Round 1 — 2026-12-27\nDiff: vs HEAD", 1) + "New: none\nVerified: none\n"
	expectGoalReview(t, header, full, 1, "green")
	for name, bad := range map[string]string{
		"empty": "", "candidate-only": strings.TrimSuffix(g, "Verdict: green\n"),
		"stale": g + g, "extra": g + goalRoundFixture(2, "green"), "gap": goalRoundFixture(2, "green"),
		"quote": "> " + g, "example": "```md\n" + g + "```\n", "comment": "<!--\n" + g + "-->",
		"hidden": "Diff: <!--\n" + g, "nest": strings.Replace(g, "Reviewer:", "    Reviewer:", 1),
		"trailing": g + "Verdict: red\n", "conflicting": strings.Replace(g, "Candidate: green", "Candidate: red", 1),
		"dup":     strings.Replace(g, "Reviewer:", "Reviewer: specrune-check\nReviewer:", 1),
		"unknown": g + "New: F1\n", "broken": g + "\x00", "invalid": g + "\xff",
		"reviewer":   strings.Replace(g, "specrune-check", "main", 1),
		"operation":  strings.Replace(g, "0001\n", "0002\n", 1),
		"forged-op":  strings.Replace(g, "Operation:", "Operation: bad\nOperation:", 1),
		"incomplete": strings.TrimSuffix(g, "green\n"),
	} {
		t.Run(name, func(t *testing.T) { expectGoalReview(t, "", bad, 1, "") })
	}
	for _, base := range []string{g, "# Re", "### Round 1\n", "### Round 1\nRev", "# changed\n"} {
		expectGoalReview(t, base, g, 1, "")
	}
}

func TestGoalReviewFindings(t *testing.T) {
	open := "### F1 · major · foo.go:12\nEvidence: mismatch\n- R1 open: unexpected result\n"
	r1 := open + "## Rounds\n" + goalRoundFixture(1, "red") + "New: F1\nVerified: none\n"
	fix := "### F1\n- Fix1 fixed: corrected result\n  Proof: foo.go:12 TestResult got true before fix\n"
	check := "- R2 verified: independently checked\n"
	r2 := goalRoundFixture(2, "green") + "New: none\nVerified: F1\n"
	ledger := r1 + fix + check + r2
	expectGoalReview(t, "", r1, 1, "red")
	expectGoalReview(t, r1, ledger, 2, "green")
	expectGoalReview(t, r1+fix, ledger, 2, "green")
	expectGoalReview(t, r1+fix+check, ledger, 2, "")
	expectGoalReview(t, r1, strings.Replace(ledger, "mismatch", "changed!", 1), 2, "")
	expectGoalReview(t, "", strings.Replace(open, "major", "blocker", 1)+goalRoundFixture(1, "green"), 1, "")
	for name, modified := range map[string]string{
		"open": "", "unverified": fix, "no-fix": "### F1\n" + check,
		"wrong-round": fix + strings.Replace(check, "R2", "R1", 1),
		"no-proof":    strings.Split(fix, "  Proof:")[0] + check,
		"weak-proof":  strings.Replace(fix, "foo.go:12 TestResult got true before fix", "trust me", 1) + check,
		"rejected":    "### F1\n- R2 rejected: ignore\n", "deferred": "### F1\n- R2 deferred: later\n",
		"typo":        fix + strings.Replace(check, "verified", "verify", 1),
		"downgrade":   "### F1 · nit · foo.go:12\n- R2 deferred: later\n",
		"fixed-again": fix + fix + check, "double-verification": fix + check + check,
		"new-major": fix + check + "### F2 · blocker · bar.go:2\nEvidence: found\n- R2 open: crash\n",
	} {
		t.Run(name, func(t *testing.T) { expectGoalReview(t, r1, r1+modified+goalRoundFixture(2, "green"), 2, "") })
	}
	expectGoalReview(t, r1, strings.Replace(ledger, "Verified: F1", "Verified: none", 1), 2, "")
	expectGoalReview(t, r1, strings.Replace(ledger, "0002\n", "0001\n", 1), 2, "")
	for _, minor := range []string{"minor", "nit"} {
		low := strings.Replace(open, "major", minor, 1)
		expectGoalReview(t, "", low+goalRoundFixture(1, "green"), 1, "")
		expectGoalReview(t, "", low+"- R1 deferred: cosmetic\n"+goalRoundFixture(1, "green"), 1, "green")
	}
}

func TestGoalReviewReopened(t *testing.T) {
	open := "### F1 · blocker · a.go:2\nEvidence: data loss\n- R1 open: error\n"
	r1 := open + goalRoundFixture(1, "red")
	fix := "### F1\n- Fix1 fixed: retry\n  Proof: a.go:2 TestRetry loses data\n"
	r2 := r1 + fix + "- R2 reopened: still broken\n" + goalRoundFixture(2, "red")
	expectGoalReview(t, r1+fix, r2, 2, "red")
	check := "- R3 verified: OK\n" + goalRoundFixture(3, "green")
	expectGoalReview(t, r2, r2+"### F1\n"+check, 3, "")
	expectGoalReview(t, r2, r2+strings.Replace(fix, "Fix1", "Fix2", 1)+check, 3, "green")
}

func TestGoalReviewSeveralFixesBeforeCheck(t *testing.T) {
	open := func(id string) string {
		return "### " + id + " · blocker · foo.go:1\nEvidence: fails\n- R1 open: failure\n"
	}
	fix := func(id string) string {
		return "### " + id + "\n- Fix1 fixed: corrected\n  Proof: foo.go:1 TestBug failed on count\n"
	}
	check := func(id string) string {
		return "### " + id + "\n- R2 verified: retested\n"
	}
	r1 := open("F1") + open("F2") + goalRoundFixture(1, "red")
	base := r1 + fix("F1") + fix("F2")
	r2 := base + check("F1") + check("F2") + goalRoundFixture(2, "green")
	expectGoalReview(t, base, r2, 2, "green")
	expectGoalReview(t, base+check("F1"), r2, 2, "")
	expectGoalReview(t, base, strings.Replace(r2, check("F1"), "", 1), 2, "")
	expectGoalReview(t, base, strings.Replace(r2, check("F1"), check("F2"), 1), 2, "")
	expectGoalReview(t, r1, r1+fix("F1")+check("F1")+goalRoundFixture(2, "red"), 2, "red")
}

func TestGoalReviewContinuity(t *testing.T) {
	first, second := goalRoundFixture(1, "red"), goalRoundFixture(2, "green")
	expectGoalReview(t, first, first+second, 2, "green")
	expectGoalReview(t, "", first+second, 2, "")
	expectGoalReview(t, first, first+second, 1, "")
	duplicate := strings.Replace(first, "0001\n", "0002\n", 1)
	expectGoalReview(t, duplicate, duplicate+second, 2, "")
	previousGreen := goalRoundFixture(1, "green")
	expectGoalReview(t, previousGreen, previousGreen+second, 2, "")
	stale := first + "### Round 2\n"
	expectGoalReview(t, stale, first+second, 2, "")
	reused := strings.Replace(first, "0001\n", "ABC1\n", 1)
	expectGoalReview(t, reused, reused+second, 2, "")
}
