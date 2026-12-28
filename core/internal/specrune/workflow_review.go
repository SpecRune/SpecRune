package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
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

var roundHeader = regexp.MustCompile(`^### Round ([1-9][0-9]*)( .*)?$`)

// 账本只追加。必须在这次操作原有正文之后出现一个新回合，且候选与
// 最终裁决均已落盘。工作流里的示例、过期裁决、编辑旧回合一概不采纳。
func (base reviewBaseline) verdict(root string, end WorkflowEvent) (WorkflowEvent, bool) {
	raw, err := readReview(root, end.TaskRef)
	if err != nil || base.Size < 0 || base.Size >= len(raw) || HashValue(string(raw[:base.Size])) != base.Digest {
		return end, false
	}
	var highest, round int
	var candidate, verdict string
	var reviewed, associated, comment bool
	var fence fenceState
	offset := 0
	for line := range strings.SplitSeq(string(raw), "\n") {
		fresh := offset >= base.Size
		offset += len(line) + 1
		line = strings.TrimRight(line, " \r\t")
		if !comment && (fence.fenceLine(line) || fence.length > 0) {
			continue
		}
		if comment || strings.Contains(line, "<!--") {
			comment = strings.LastIndex(line, "<!--") > strings.LastIndex(line, "-->") || comment && !strings.Contains(line, "-->")
			continue
		}
		if m := roundHeader.FindStringSubmatch(line); len(m) > 0 {
			n, err := strconv.Atoi(m[1])
			if err != nil || round != 0 || n <= highest {
				return end, false
			}
			highest = n
			if fresh {
				round = n
			}
			continue
		}
		if !fresh || round == 0 {
			if line == "Operation: "+end.Operation {
				return end, false
			}
			continue
		}
		// 只认这个新增回合中唯一的独占行；不能按“碰巧在此时写入”
		// 推断结论的归属，尤其不能接收已停止会话迟到的评审。
		if strings.HasPrefix(line, "Operation:") {
			if associated || line != "Operation: "+end.Operation {
				return end, false
			}
			associated = true
		}
		if strings.HasPrefix(line, "#") {
			return end, false
		}
		if r, ok := strings.CutPrefix(line, "Reviewer: "); ok {
			if reviewed || r != "specrune-check" || candidate != "" {
				return end, false
			}
			reviewed = true
		}
		if c, ok := strings.CutPrefix(line, "Candidate: "); ok {
			if candidate != "" {
				return end, false
			}
			candidate = c
		}
		if v, ok := strings.CutPrefix(line, "Verdict: "); ok {
			if candidate == "" || verdict != "" {
				return end, false
			}
			verdict = v
		}
	}
	if !reviewed || !associated || round == 0 || candidate != verdict || verdict != "red" && verdict != "green" {
		return end, false
	}
	end.Kind, end.Source, end.Round, end.Verdict = "review", "ledger", round, verdict
	return end, true
}
