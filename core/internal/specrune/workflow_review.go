package specrune

import (
	"os"
	"path/filepath"
)

type reviewBaseline struct {
	Size   int    `json:"size"`
	Digest string `json:"digest"`
}

func readReview(root, ref string) ([]byte, error) {
	b, err := workflowBytes(filepath.Join(root, filepath.FromSlash(ref), "review.md"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, errWorkflow
	}
	return b, nil
}

func (base reviewBaseline) verdict(root string, end WorkflowEvent) (WorkflowEvent, bool) {
	raw, err := readReview(root, end.TaskRef)
	if err != nil {
		return end, false
	}
	round, verdict, ok := workflowReview(raw, base, end.Operation)
	if !ok {
		return end, false
	}
	end.Kind, end.Source, end.Round, end.Verdict = "review", "ledger", round, verdict
	return end, true
}
