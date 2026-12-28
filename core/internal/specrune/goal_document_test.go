package specrune

import (
	"fmt"
	"strings"
	"testing"
)

func TestGoalReviewApproved(t *testing.T) {
	green := "Verdict: green\n"
	for _, text := range []string{
		"", "Candidate: green", "Candidate Verdict: green", green + "Verdict: red",
		green + "Candidate: green", green + "Candidate: red", green + "**Verdict**：red",
		"Verdict: red\n    Verdict: green", "<!--\n" + green + "-->",
		"~~~example\n" + green + "~~~", "````\n```\n" + green + "````",
		"Verdict: green (pending)",
	} {
		if GoalReviewApproved(text) {
			t.Fatalf("approved %q", text)
		}
	}
	for _, text := range []string{
		green, "Verdict: red\r\nCandidate: green\r\n- **Verdict**：**green**\r\n",
		green + "~~~\nVerdict: red\n~~~\n", "  ```txt\nCandidate: red\n  ```\n" + green,
	} {
		if !GoalReviewApproved(text) {
			t.Fatalf("rejected %q", text)
		}
	}
}

func TestGoalReviewApprovedComments(t *testing.T) {
	const green = "Verdict: green\n"
	for _, tc := range []struct {
		name, text string
		allow      bool
	}{
		{"comment inside fence", green + "~~~html\n<!--\n~~~\nCandidate: red\n", false},
		{"comment cannot span fence", green + "~~~html\n<!--\n~~~\nCandidate: red\n-->\n", false},
		{"comment in fence info", green + "~~~html <!--\n~~~\nCandidate: red\n", false},
		{"fence inside comment", green + "<!--\n~~~\n-->\nCandidate: red\n", false},
		{"hidden verdict", "<!--\n~~~\n" + green + "-->\n", false},
		{"unclosed comment", green + "<!--\nCandidate: red\n", false},
		{"unclosed fence", green + "~~~\nCandidate: red\n", false},
		{"non-ASCII fence suffix", "~~~\n~~~　\n" + green, false},
		{"split verdict", "Ver<!-- -->dict: green", false},
		{"split color", "Verdict: gr<!-- -->een", false},
		{"split decision", "Verdict: <!-- -->green", false},
		{"split candidate", green + "Candidate<!-- -->: red", false},
		{"visible candidate", green + "<!-- note --> Candidate: red", false},
		{"candidate after text", green + "note<!-- -->Candidate: red", false},
		{"inline example", green + "\nEvidence: Markdown opening delimiter `<!--`.\n\nCandidate: red\n\nEvidence: closing delimiter `-->`.\n", false},
		{"double backtick example", green + "Example: ``<!--``\nCandidate: red\n``-->``", false},
		{"escaped example", green + "Note: \\<!--\nCandidate: red\n-->", false},
		{"ambiguous inline comment", green + "Note: `<!--` Candidate: red `-->`", false},
		{"ambiguous after text", green + "Example: <!--\nCandidate: red\n-->", false},
		{"closing example cannot create verdict", "Example: `<!--`\nCandidate: red\nExample: --> Verdict: green", false},
		{"unbalanced quote", "Example: `<!--\n" + green + "-->", false},
		{"multiline inline code", green + "Example: `text\nstart <!--\nCandidate: red\n--> end`", false},
		{"visible fresh verdict", green + "Example: `<!--`\nCandidate: red\n`-->`\n" + green, true},
		{"multiline comment", green + "  <!-- note\nCandidate: red\n-->", true},
		{"after example", "~~~html\n<!--\n~~~\n" + green, true},
		{"strict example", "~~~\n" + goalRoundFixture(1, "red") + "~~~\n" + green, true},
		{"hidden fence", "<!--\n~~~\n-->\n" + green, true},
		{"hidden candidate", green + "<!-- Candidate: red -->", true},
		{"inline hidden candidate", green + "a<!-- Candidate: red -->b", true},
		{"trailing comment", "Verdict: green <!-- note -->", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := GoalReviewApproved(tc.text); got != tc.allow {
				t.Fatalf("approved = %t, want %t", got, tc.allow)
			}
		})
	}
}

func TestGoalWorkflowAndScope(t *testing.T) {
	const block = "[workflow-state:in_progress]\nStep 2.2 load review\n[/workflow-state:in_progress]\n"
	if err := ValidateGoalWorkflow(block + "#### 2.2 Review\n"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateGoalWorkflow(block + "#### 2.20 Review\n"); err == nil || !strings.Contains(err.Error(), "missing workflow step 2.2") {
		t.Fatalf("wrong step: %v", err)
	}
	v := "- [x] tested\n  * [X] tested\n- [ ] testing\n[f] note\r\n\t+ [x] 详情\r\n1. [X] keep\n-  [X] keep\n- [\t] keep"
	want := "- [ ] tested\n  * [ ] tested\n- [ ] testing\n[f] note\r\n\t+ [ ] 详情\r\n1. [X] keep\n-  [X] keep\n- [\t] keep"
	if got := GoalPRDScope(v); got != want {
		t.Fatalf("unexpected normalized document %q", got)
	}
}

func TestGoalHTMLExamples(t *testing.T) {
	const green = "Verdict: green\n"
	const block = "[workflow-state:build]\nStep 2.1\n[/workflow-state:build]\n"
	const step = "#### 2.1 Build\n"
	for _, tag := range []string{"pre", "script", "style", "textarea", "div"} {
		sample := func(body string) string { return "\n<" + tag + ">\n" + body + "</" + tag + ">\n\n" }
		if GoalReviewApproved("Verdict: red\n" + sample(green)) {
			t.Errorf("%s example approved review", tag)
		}
		if err := ValidateGoalWorkflow(block + sample(step)); err == nil {
			t.Errorf("%s example supplied step 2.1", tag)
		}
		if !GoalReviewApproved(sample("~~~\n<!--\n"+goalRoundFixture(1, "red"))+green) ||
			ValidateGoalWorkflow(block+sample(step)+step) != nil {
			t.Errorf("%s example hid real verdict or step", tag)
		}
	}
	if GoalReviewApproved(green+"\n<pre>\n") || ValidateGoalWorkflow(block+step+"\n<pre>\n") == nil {
		t.Error("accepted unclosed example")
	}
}

func TestGoalReviewApprovedFindings(t *testing.T) {
	const green = "Candidate: green\nVerdict: green\n"
	const open = "### F1 · blocker · file.go:8\nEvidence: wrong result\n- R1 open: fails\n"
	const fixed = open + "- Fix1 fixed: corrected\n  Proof: file.go:8 TestCase failed on value\n"
	const verified = fixed + "- R2 verified: confirmed\n"
	const reopened = verified + "- R3 reopened: still fails with `<!--` and `-->`\n"
	const tagged = "- F1 R1 open: broken\n"
	const short = "## Round 1\nR1 major calc.py:2 open. Wrong sign\nCandidate: red\nVerdict: red\nR1 fixed at calc.py:2\nProof: wrong sum\n## Round 2\n"
	for name, raw := range map[string]string{
		"open":                 open + green,
		"fixed":                fixed + green,
		"reopened":             verified + "- R3 reopened: failed again\n" + green,
		"reopened literal":     reopened + green,
		"between literals":     verified + "Note: `<!--`\n- R3 reopened: failed\nNote: `-->`\n" + green,
		"ambiguous event":      verified + "- R3 reopened: failure <!--\n-->\n" + green,
		"deferred blocker":     open + "- R1 deferred: later\n" + green,
		"event severity":       "### F1\n- R1 major calc.py:2 open. Wrong sign\n- R1 deferred: later\n" + green,
		"later severity":       tagged + "### F1 · blocker · file.go:8\n- R1 deferred: later\n" + green,
		"unknown severity":     tagged + "- F1 R1 rejected: later\n" + green,
		"conflicting severity": "### F1 · minor · file.go:8\n- R1 major calc.py:2 open. Wrong sign\n- R1 deferred: later\n" + green,
		"same round major":     open + "- R1 verified: too soon\n" + green,
		"no fix":               open + "- R2 verified: missing change\n" + green,
		"same round fix":       fixed + "- R1 verified: too soon\n" + green,
		"short missing fix":    "R1 major calc.py:2 open. Wrong sign\nR1 verified. no fix\n" + green,
		"reopened no fix":      verified + "- R3 reopened: failed again\n- R4 verified: missing change\n" + green,
		"HTML verification":    fixed + "\n<pre>\n- R2 verified: example\n</pre>\n" + green,
		"changed id":           fixed + "### F2\n- R2 verified: other\n" + green,
		"tagged open":          tagged + "Verdict: green\n",
		"wrong finding":        open + "- R2 verified: F2。done\nVerdict: green\n",
		"same round":           tagged + "- F2 R1 open: other\n- F2 R2 verified: confirmed\n" + green,
		"ambiguous":            tagged + "- F1 R2 verified: F2。confirmed\n" + green,
		"multiple targets":     open + "- R2 verified: F1、F2。done\n" + green,
		"duplicate shorthand":  "R1 open: A\nR1 open: B\nR1 verified: A\n" + green,
		"short finding":        short + green,
		"conflict":             "Candidate: red\nVerdict: green\n",
		"unfinished round":     green + "### Round 2\n",
		"hidden verification":  fixed + "<!--\n- R2 verified: hidden\n-->\n" + green,
		"example verification": fixed + "~~~\n- R2 verified: example\n~~~\n" + green,
		"split event":          verified + "- R3 re<!-- -->opened: again\n" + green,
		"stale terminal":       green + verified,
		"indented example":     "  \tVerdict: green\n",
	} {
		t.Run(name, func(t *testing.T) {
			if GoalReviewApproved(raw) {
				t.Fatalf("approved %q", raw)
			}
		})
	}
	for _, raw := range []string{
		verified + green, strings.Replace(open, "blocker", "minor", 1) + "- R1 deferred: cosmetic\n" + green,
		short + "R1 verified. confirmed\n" + green,
		reopened + "- Fix3 fixed: corrected\n- R4 verified: checked\n" + green,
		"### F1\n- R1 minor calc.py:2 open. cosmetic\n- R1 deferred: later\n" + green,
		fixed + "### Round 2\n- R2 verified: F1。confirmed\n" + green,
		tagged + "- F1 Fix1 fixed: changed\n- F1 R2 verified: confirmed\n" + green,
	} {
		if !GoalReviewApproved(raw) {
			t.Fatalf("rejected %q", raw)
		}
	}
}

func TestGoalReviewApprovedRequiresStrictOperations(t *testing.T) {
	red, green := goalRoundFixture(1, "red"), goalRoundFixture(2, "green")
	if !GoalReviewApproved(red + green) {
		t.Fatal("valid replay refused")
	}
	finding := "### F1 · minor · file.go:1\nEvidence: format\n- R1 open: typo\n- R1 deferred: .\n"
	strict := finding + goalRoundFixture(1, "green")
	_, v, ok := goalReview([]byte(strict), goalBaseline(nil), fmt.Sprintf("%032x", 1), 0)
	if GoalReviewApproved(strict) != (ok && v == "green") {
		t.Fatal("the manual shorthand parser overrode the operation ledger")
	}
	for _, text := range []string{
		green, green + "Verdict: green\n", red + strings.Replace(green, "0002\n", "0001\n", 1),
		red + strings.Replace(green, "Candidate: green", "Candidate: red", 1),
		red + strings.Replace(green, "Operation: ", "Operation: unknown\nOperation: ", 1),
		red + strings.Replace(green, "Reviewer: specrune-check\n", "", 1),
		red + "Verdict: green\n", "Operation: bad\nVerdict: green\n",
		"Oper<!-- -->ation: bad\nVerdict: green\n",
		"### F1 · major · f:1\nEvidence: failure\n- R1 open: broken\n" + red +
			"### F1\n- Fix1 fixed: changed\n- R2 verified: now good\n" + green,
	} {
		if GoalReviewApproved(text) {
			t.Fatalf("strict replay accepted %q", text)
		}
	}
	expectGoalReview(t, "", "Verdict: green\n", 1, "")
}

func TestGoalWorkflowReferences(t *testing.T) {
	if err := ValidateGoalWorkflow("# Local workflow\n"); err != nil {
		t.Fatalf("legacy project without state blocks: %v", err)
	}
	for _, template := range WorkflowTemplates() {
		if err := ValidateGoalWorkflow(template.Content); err != nil {
			t.Errorf("%s: %v", template.ID, err)
		}
	}
	const block = "[workflow-state:build]\nSteps 7.4-7.6 and 9.2\n[/workflow-state:build]\n"
	const headings = "#### 7.4 First\n#### 7.5 Middle\n#### 7.6 Last\n#### 9.2 Wrap\n"
	if err := ValidateGoalWorkflow(block + headings); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"range":             block + strings.Replace(headings, "#### 7.5", "#### 7.50", 1),
		"list":              block + strings.Replace(headings, "#### 9.2", "#### 9.20", 1),
		"comment":           block + "<!--\n" + headings + "-->\n",
		"fence":             block + "~~~\n" + headings + "~~~\n",
		"mismatched labels": strings.Replace(block, "[/workflow-state:build]", "[/workflow-state:ship]", 1),
		"duplicate":         block + headings + "#### 7.4 Duplicate\n",
		"no title":          block + strings.Replace(headings, "7.4 First", "7.4", 1),
		"huge":              strings.Replace(block, "7.6", "7.999999999999999999999999", 1) + headings,
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateGoalWorkflow(text); err == nil {
				t.Fatalf("accepted %q", text)
			}
		})
	}
}
