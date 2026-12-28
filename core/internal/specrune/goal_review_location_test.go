package specrune

import (
	"strings"
	"testing"
)

func TestGoalReviewLiteralLocation(t *testing.T) {
	const at = "app/(tabs)/[id]/User  Guide.md:2"
	open := "### F1 · major · " + at + "\nEvidence: no sample\n- R1 open: missing example\n"
	r1 := open + goalRoundFixture(1, "red")
	fix := "### F1\n- Fix1 fixed: add example\n  Proof: " + at + " TestGuide expected sample at guide.md:1\n"
	check := "### F1\n- R2 verified: example found\n" + goalRoundFixture(2, "green")
	expectGoalReview(t, "", r1, 1, "red")
	expectGoalReview(t, r1+fix, r1+fix+check, 2, "green")
	expectGoalReview(t, "", strings.Replace(r1, at, "foo:1 bar:2", 1), 1, "")
	for _, bad := range []string{"file:0", "file:01", "file", " file:1", "file :1", "a\tb:1", "foo:bad bar:2",
		"dir/ secret:1", "dir/)secret path:1", "../User Guide.md:1", ".hidden/User Guide.md:1"} {
		expectGoalReview(t, "", strings.Replace(r1, at, bad, 1), 1, "")
		expectGoalReview(t, r1, r1+strings.Replace(fix, at, bad, 1)+check, 2, "")
	}
}
