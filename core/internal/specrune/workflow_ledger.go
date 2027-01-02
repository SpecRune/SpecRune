package specrune

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"specrune/internal/disk"
)

// 显式评审回执只认技能示例的严格子集。逐行消费整份账本，
// 不跳过无法判断的正文或示例。
type workflowLedger struct {
	lines []string
	index int
	cut   int // 本轮新评审可接受的最早行号，回放旧轮时为 0
}

func (l *workflowLedger) peek() string {
	if l.index == len(l.lines) {
		return ""
	}
	return l.lines[l.index]
}

func (l *workflowLedger) take(line string) bool {
	if l.peek() != line {
		return false
	}
	l.index++
	return true
}

func (l *workflowLedger) field(prefix string) string {
	if value, ok := strings.CutPrefix(l.peek(), prefix); ok && strings.TrimSpace(value) != "" {
		l.index++
		return value
	}
	return ""
}

type workflowFinding struct {
	severity string
	state    string
}

func (f workflowFinding) canDefer() bool {
	return f.severity == "minor" || f.severity == "nit"
}

func workflowFindingsClosed(all map[string]workflowFinding) bool {
	for _, f := range all {
		if f.state != "verified" && f.state != "deferred" {
			return false
		}
	}
	return true
}

const workflowSeverity = `(blocker|major|minor|nit)`

// 保留旧账本的无空格路径。含空格的路径只允许段内空格，首个冒号后是行号。
const workflowPathPart = `[\pL\pN_(\[-](?:[\pL\pN_.()\[\] -]*[\pL\pN_()\[\]-])?`
const workflowLocation = `(?:\S+|` + workflowPathPart + `(?:/` + workflowPathPart + `)*):[1-9][0-9]*`

var (
	workflowFindingTitle = regexp.MustCompile(`^### (F[1-9][0-9]*)(?: · ` + workflowSeverity + ` · ` + workflowLocation + `)?$`)
	workflowProof        = regexp.MustCompile(`^` + workflowLocation + ` +\S+ +\S.*$`)
	workflowRoundTitle   = regexp.MustCompile(`^### Round ([1-9][0-9]*)(?: — [0-9]{4}-[0-9]{2}-[0-9]{2})?$`)
)

// 旧问题以 "### F1" 续写，不允许再次声明级别。FixN 指第 N 轮后的
// 修复，可以先于复审请求落盘。R(N+1) 的复验必须来自该请求之后。
func (l *workflowLedger) findings(all map[string]workflowFinding, round int) (added, checked []string, ok bool) {
	l.take("## Findings")
	seen := make(map[string]bool)
	prefix := "- R" + strconv.Itoa(round) + " "
	for strings.HasPrefix(l.peek(), "### F") {
		m := workflowFindingTitle.FindStringSubmatch(l.peek())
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
			f = workflowFinding{severity: m[2], state: "open"}
			added = append(added, id)
		} else if m[2] != "" {
			return nil, nil, false
		}
		if exists && f.state == "open" && l.field("- Fix"+strconv.Itoa(round-1)+" fixed: ") != "" {
			proof := l.field("  Proof: ")
			if (!f.canDefer() || proof != "") && !workflowProof.MatchString(proof) {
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
		case f.canDefer() && (f.state == "open" || f.state == "fixed") &&
			(l.field(prefix+"deferred: ") != "" || l.field(prefix+"rejected: ") != ""):
			f.state = "deferred"
		case exists:
			return nil, nil, false
		}
		all[id] = f
	}
	return added, checked, true
}

func (l *workflowLedger) summary(prefix string, ids []string) bool {
	if !strings.HasPrefix(l.peek(), prefix) {
		return true
	}
	if len(ids) == 0 {
		return l.take(prefix + "none")
	}
	return l.take(prefix + strings.Join(ids, ", "))
}

func (l *workflowLedger) result(round int, added, checked []string) (string, string) {
	l.take("## Rounds")
	m := workflowRoundTitle.FindStringSubmatch(l.peek())
	if l.index < l.cut || m == nil || m[1] != strconv.Itoa(round) {
		return "", ""
	}
	l.index++
	l.field("Diff: ")
	if !l.take("Reviewer: specrune-check") {
		return "", ""
	}
	op := l.field("Operation: ")
	merged := ""
	if l.take("Mode: fan-out (requirements, engineering)") {
		merged = "green"
		for _, lens := range []string{"requirements", "engineering"} {
			switch l.field("LensCandidate: " + lens + " ") {
			case "green":
			case "red":
				merged = "red"
			default:
				return "", ""
			}
		}
		if op == "" {
			op = l.field("Operation: ")
		}
	}
	v := l.field("Candidate: ")
	if !operationID.MatchString(op) || (v != "green" && v != "red") || merged != "" && merged != v || !l.take("Verdict: "+v) ||
		!l.summary("New: ", added) || !l.summary("Verified: ", checked) {
		return "", ""
	}
	return op, v
}

func workflowReview(raw []byte, base reviewBaseline, operation string) (round int, verdict string, ok bool) {
	if base.Size < 0 || base.Size >= len(raw) ||
		!utf8.Valid(raw) || disk.HashValue(string(raw[:base.Size])) != base.Digest ||
		(base.Size > 0 && raw[base.Size-1] != '\n' && raw[base.Size] != '\n') {
		return 0, "", false
	}
	var ledger workflowLedger
	offset, cut, nextRound := 0, 0, 1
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
			// 基线可能含上轮修复，不能只解析前缀。轮号和每轮的完整性在下方一并核实。
			if workflowRoundTitle.MatchString(line) {
				nextRound++
			}
		}
	}
	ledger.take("# Review ledger")
	all := make(map[string]workflowFinding)
	seen := make(map[string]bool)
	for n := 1; ; n++ {
		if n == nextRound {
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
		if ledger.index < len(ledger.lines) {
			if v != "red" || n >= nextRound || ledger.index > cut {
				return 0, "", false
			}
			continue
		}
		if n != nextRound || op != operation {
			return 0, "", false
		}
		if v == "green" && !workflowFindingsClosed(all) {
			return 0, "", false
		}
		return n, v, true
	}
}
