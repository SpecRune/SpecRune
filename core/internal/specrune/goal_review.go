package specrune

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Goal 只认技能示例的严格子集。逐行消费整份账本，不跳过无法判断的
// 正文或示例。普通任务和观察回执仍按原有规则读取 review.md。
type goalLedger struct {
	lines []string
	index int
	cut   int // 本轮新评审可接受的最早行号，回放旧轮时为 0
}

func (l *goalLedger) peek() string {
	if l.index == len(l.lines) {
		return ""
	}
	return l.lines[l.index]
}

func (l *goalLedger) take(line string) bool {
	if l.peek() != line {
		return false
	}
	l.index++
	return true
}

func (l *goalLedger) field(prefix string) string {
	if value, ok := strings.CutPrefix(l.peek(), prefix); ok && strings.TrimSpace(value) != "" {
		l.index++
		return value
	}
	return ""
}

type goalFinding struct {
	major bool
	state string
}

// 保留旧账本的无空格路径。含空格的路径只允许段内空格，首个冒号后是行号。
const goalPathPart = `[\pL\pN_(\[-](?:[\pL\pN_.()\[\] -]*[\pL\pN_()\[\]-])?`
const goalLocation = `(?:\S+|` + goalPathPart + `(?:/` + goalPathPart + `)*):[1-9][0-9]*`

var (
	goalFindingTitle = regexp.MustCompile(`^### (F[1-9][0-9]*)(?: · (blocker|major|minor|nit) · ` + goalLocation + `)?$`)
	goalProof        = regexp.MustCompile(`^` + goalLocation + ` +\S+ +\S.*$`)
	goalRoundTitle   = regexp.MustCompile(`^### Round ([1-9][0-9]*)(?: — [0-9]{4}-[0-9]{2}-[0-9]{2})?$`)
)

// 旧问题以 "### F1" 续写，不允许再次声明级别。FixN 指第 N 轮后的
// 修复，可以先于复审请求落盘。R(N+1) 的复验必须来自该请求之后。
func (l *goalLedger) findings(all map[string]goalFinding, round int) (added, checked []string, ok bool) {
	l.take("## Findings")
	seen := make(map[string]bool)
	prefix := "- R" + strconv.Itoa(round) + " "
	for strings.HasPrefix(l.peek(), "### F") {
		m := goalFindingTitle.FindStringSubmatch(l.peek())
		if m == nil || seen[m[1]] {
			return nil, nil, false
		}
		l.index++
		id := m[1]
		f, exists := all[id]
		if !exists {
			if l.index-1 < l.cut || m[2] == "" || id != "F"+strconv.Itoa(len(all)+1) ||
				l.field("Evidence: ") == "" || l.field(prefix+"open: ") == "" {
				return nil, nil, false
			}
			f = goalFinding{major: m[2] == "major" || m[2] == "blocker", state: "open"}
			added = append(added, id)
		} else if m[2] != "" {
			return nil, nil, false
		}
		if exists && f.state == "open" && l.field("- Fix"+strconv.Itoa(round-1)+" fixed: ") != "" {
			proof := l.field("  Proof: ")
			if (f.major || proof != "") && !goalProof.MatchString(proof) {
				return nil, nil, false
			}
			f.state = "fixed"
			// 多个修复可集中在复审前追加，检查者再按 ID 分别续写。
			if !strings.HasPrefix(l.peek(), prefix) {
				all[id] = f
				continue
			}
		}
		if l.index < l.cut {
			return nil, nil, false
		}
		seen[id] = true
		switch {
		case f.state == "fixed" && l.field(prefix+"verified: ") != "":
			f.state = "verified"
			checked = append(checked, id)
		case exists && l.field(prefix+"reopened: ") != "":
			f.state = "open"
		case !f.major && (f.state == "open" || f.state == "fixed") &&
			(l.field(prefix+"deferred: ") != "" || l.field(prefix+"rejected: ") != ""):
			f.state = "deferred"
		case exists:
			return nil, nil, false
		}
		all[id] = f
	}
	return added, checked, true
}

func (l *goalLedger) summary(prefix string, ids []string) bool {
	if !strings.HasPrefix(l.peek(), prefix) {
		return true
	}
	if len(ids) == 0 {
		return l.take(prefix + "none")
	}
	return l.take(prefix + strings.Join(ids, ", "))
}

func (l *goalLedger) result(round int, added, checked []string) (string, string) {
	l.take("## Rounds")
	m := goalRoundTitle.FindStringSubmatch(l.peek())
	if l.index < l.cut || m == nil || m[1] != strconv.Itoa(round) {
		return "", ""
	}
	l.index++
	l.field("Diff: ")
	if !l.take("Reviewer: specrune-check") {
		return "", ""
	}
	op := l.field("Operation: ")
	v := l.field("Candidate: ")
	if !operationID.MatchString(op) || (v != "green" && v != "red") || !l.take("Verdict: "+v) ||
		!l.summary("New: ", added) || !l.summary("Verified: ", checked) {
		return "", ""
	}
	return op, v
}

func goalReview(raw []byte, base reviewBaseline, operation string, prevRound int) (round int, verdict string, ok bool) {
	if base.Size < 0 || base.Size >= len(raw) || prevRound < 0 || prevRound >= len(raw) ||
		!utf8.Valid(raw) || HashValue(string(raw[:base.Size])) != base.Digest ||
		(base.Size > 0 && raw[base.Size-1] != '\n' && raw[base.Size] != '\n') {
		return 0, "", false
	}
	var ledger goalLedger
	offset, cut := 0, 0
	for line := range strings.SplitSeq(string(raw), "\n") {
		fresh := offset >= base.Size
		offset += len(line) + 1
		line = strings.TrimRight(strings.TrimSuffix(line, "\r"), " \t")
		if line == "" {
			continue
		}
		if strings.ContainsAny(line, "\r\x00") || strings.Contains(line, "<!--") {
			return 0, "", false
		}
		ledger.lines = append(ledger.lines, line)
		if !fresh {
			cut++
		}
	}
	ledger.take("# Review ledger")
	all := make(map[string]goalFinding)
	seen := make(map[string]bool)
	for n := 1; n <= prevRound+1; n++ {
		if n > prevRound {
			ledger.cut = cut
		}
		added, checked, valid := ledger.findings(all, n)
		if !valid {
			return 0, "", false
		}
		op, v := ledger.result(n, added, checked)
		if op == "" || seen[op] {
			return 0, "", false
		}
		seen[op] = true
		if n <= prevRound {
			if ledger.index > cut || v != "red" {
				return 0, "", false
			}
			continue
		}
		if ledger.index != len(ledger.lines) || op != operation {
			return 0, "", false
		}
		if v == "green" {
			for _, f := range all {
				if f.state != "verified" && f.state != "deferred" {
					return 0, "", false
				}
			}
		}
		return n, v, true
	}
	return 0, "", false
}
