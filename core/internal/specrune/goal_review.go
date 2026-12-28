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
	severity string
	state    string
	round    int // 手动账本中该编号最近一次明确的评审或修复轮次。
}

func (f goalFinding) canDefer() bool {
	return f.severity == "minor" || f.severity == "nit"
}

func goalFindingsClosed(all map[string]goalFinding) bool {
	for _, f := range all {
		if f.state != "verified" && f.state != "deferred" {
			return false
		}
	}
	return true
}

const goalSeverity = `(blocker|major|minor|nit)`

// 保留旧账本的无空格路径。含空格的路径只允许段内空格，首个冒号后是行号。
const goalPathPart = `[\pL\pN_(\[-](?:[\pL\pN_.()\[\] -]*[\pL\pN_()\[\]-])?`
const goalLocation = `(?:\S+|` + goalPathPart + `(?:/` + goalPathPart + `)*):[1-9][0-9]*`

var (
	goalFindingTitle = regexp.MustCompile(`^### (F[1-9][0-9]*)(?: · ` + goalSeverity + ` · ` + goalLocation + `)?$`)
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
			f = goalFinding{severity: m[2], state: "open"}
			added = append(added, id)
		} else if m[2] != "" {
			return nil, nil, false
		}
		if exists && f.state == "open" && l.field("- Fix"+strconv.Itoa(round-1)+" fixed: ") != "" {
			proof := l.field("  Proof: ")
			if (!f.canDefer() || proof != "") && !goalProof.MatchString(proof) {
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
	return parseGoalLedger(string(raw), &goalAppend{base.Size, operation, prevRound + 1})
}

type goalAppend struct {
	offset    int
	operation string
	round     int
}

// 只读查询重放整份账本。执行确认还要核对原基线、本次操作号及新增回合边界。
func parseGoalLedger(text string, expected *goalAppend) (round int, verdict string, ok bool) {
	var ledger goalLedger
	offset, cut := 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		fresh := expected == nil || offset >= expected.offset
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
	for n := 1; ; n++ {
		if expected != nil && n == expected.round {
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
			if v != "red" || expected != nil && (n >= expected.round || ledger.index > cut) {
				return 0, "", false
			}
			continue
		}
		if expected != nil && (n != expected.round || op != expected.operation) {
			return 0, "", false
		}
		if v == "green" && !goalFindingsClosed(all) {
			return 0, "", false
		}
		return n, v, true
	}
}

var (
	goalOperationField = regexp.MustCompile(`(?im)^[ \t]*(?:[-*+] )?(?:\*\*)?operation\b[ \t]*\**[ \t]*[:：]`)
	reviewDecision     = regexp.MustCompile(`(?i)\b(verdict|candidate)\b\s*\**\s*[:：]`)
	manualGreen        = regexp.MustCompile(`(?i)^\s*(?:[-*] )?(?:\*\*)?(?:verdict|candidate)(?:\*\*)?\s*[:：]\s*(?:\*\*)?green(?:\*\*)?\s*$`)
	manualRound        = regexp.MustCompile(`(?i)^#{1,4}\s+Round\s+\d+\b`)
	manualFinding      = regexp.MustCompile(`^#{2,4}\s+(F[1-9]\d*)\b(?:\s+·\s+(\S+))?`)
	manualEvent        = regexp.MustCompile(`^(?:[-*] )?(?:(F[1-9]\d*)\s+)?((?:R|Fix|F)[1-9]\d*)\s+(?:` + goalSeverity + `\s+(?:.*?\s+)?)?(open|reopened|fixed|verified|rejected|deferred)\b(.*)$`)
	manualEventTarget  = regexp.MustCompile(`^[:：]\s*(F[1-9]\d*)\b([^。.：:]?)`)
)

// GoalReviewApproved 仅读取账本，不授予本轮执行许可。有操作号的账本
// 必须完整通过自动回合协议，不能在失败后回退到手动裁决。
func GoalReviewApproved(text string) bool {
	if !utf8.ValidString(text) || strings.ContainsRune(text, '\x00') {
		return false
	}
	lines := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	// 发现可以先于操作号。先选协议，不能拿手动格式校验自动账本的前半段。
	if goalOperationField.MatchString(lines) {
		var md goalMarkdown
		for raw := range strings.SplitSeq(lines, "\n") {
			if md.blocks.fence.length == 0 && md.blocks.html.end == "" && !md.comment && goalOperationField.MatchString(raw) {
				_, v, ok := parseGoalLedger(text, nil)
				return ok && v == "green"
			}
			md.visible(raw)
		}
	}
	return manualReviewApproved(lines)
}

// 旧账本可在标题、事件前缀（F1 R2 verified）或说明开头（verified: F1。）
// 标明归属。多处给出的编号必须一致，不能把一轮中不同的问题合并成 R2。
func manualFindingID(heading, prefix, marker, detail string) string {
	if strings.HasPrefix(marker, "F") && !strings.HasPrefix(marker, "Fix") {
		if prefix != "" {
			return ""
		}
		prefix = marker
	}
	if prefix != "" {
		if heading != "" && heading != prefix {
			return ""
		}
		heading = prefix
	}
	if m := manualEventTarget.FindStringSubmatch(detail); m != nil {
		if m[2] != "" || heading != "" && heading != m[1] {
			return ""
		}
		return m[1]
	}
	if heading != "" {
		return heading
	}
	return marker // 原生短式以 R1 标明问题，后续仍以 R1 复验。
}

// 标题和事件都能补充级别，不能用后一次声明覆盖先前的严重问题。
func (f *goalFinding) declare(severity string) bool {
	if f.severity == "" {
		f.severity = severity
	}
	return severity == "" || f.severity == severity
}

func (f *goalFinding) record(id, marker, state, detail string) bool {
	if state == "deferred" || state == "rejected" {
		if !f.canDefer() || strings.TrimSpace(strings.TrimLeft(detail, ":：. ")) == "" {
			return false
		}
		state = "deferred"
	}
	if state == "verified" && !f.canDefer() && f.state != "fixed" && f.state != "verified" {
		return false
	}
	if strings.HasPrefix(id, "R") {
		// 原生短式中的 R1 是问题代号，不是复验轮次。
		if f.state != "" && state == "open" {
			return false
		}
	} else if !f.canDefer() {
		round := 0
		if marker != id {
			n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(marker, "Fix"), "R"))
			if err != nil {
				return false
			}
			round = n
		}
		if state == "verified" && f.round > 0 && (!strings.HasPrefix(marker, "R") || round <= f.round) {
			return false
		}
		f.round = max(f.round, round)
	}
	f.state = state
	return true
}

func manualReviewApproved(lines string) bool {
	var md goalMarkdown
	var green, conflict bool
	var current string
	all := make(map[string]goalFinding)
	for raw := range strings.SplitSeq(lines, "\n") {
		line := md.visible(raw)
		body := strings.TrimSpace(line.text)
		if goalOperationField.MatchString(body) {
			return false
		}
		if line.ambiguous {
			// 正文后的跨行注释可能是示例。原行和可见部分都不能漏掉发现事件。
			for _, part := range []string{strings.TrimSpace(raw), body} {
				if manualFinding.MatchString(part) || manualEvent.MatchString(part) {
					return false
				}
			}
			green = false
			continue
		}
		if body == "" {
			continue
		}
		if manualRound.MatchString(body) {
			green, conflict, current = false, false, ""
		}
		if m := reviewDecision.FindStringSubmatch(body); m != nil {
			ok := !line.split && manualGreen.MatchString(body)
			if strings.EqualFold(m[1], "candidate") {
				green, conflict = false, !ok
			} else {
				green, conflict = ok && !conflict, false
			}
		}
		if m := manualFinding.FindStringSubmatch(body); m != nil {
			green, current = false, m[1]
			f := all[current]
			if line.split || !f.declare(m[2]) {
				return false
			}
			all[current] = f
		}
		if m := manualEvent.FindStringSubmatch(body); m != nil {
			id := manualFindingID(current, m[1], m[2], m[5])
			if line.split || id == "" {
				return false
			}
			green = false
			f := all[id]
			if !f.declare(m[3]) || !f.record(id, m[2], m[4], m[5]) {
				return false
			}
			all[id] = f
		}
	}
	return md.complete() && green && goalFindingsClosed(all)
}
