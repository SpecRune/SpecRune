package specrune

import (
	"regexp"
	"strings"

	"specrune/internal/config"
)

// SpecBlockVerification is one anchored living-spec block and how it is guarded.
type SpecBlockVerification struct {
	SpecPath  string `json:"specPath"`
	Line      int    `json:"line"`
	Heading   string `json:"heading"`
	Anchor    string `json:"anchor"`
	HasAssert bool   `json:"hasAssert"`
	Pointer   string `json:"pointer,omitempty"`
}

// SpecVerificationReport is the advisory coverage report for anchored contract blocks.
type SpecVerificationReport struct {
	Total   int                     `json:"total"`
	Guarded int                     `json:"guarded"`
	Missing []SpecBlockVerification `json:"missing"`
}

type headingEvent struct {
	line, level  int
	text, anchor string
}

var verificationPointerRe = regexp.MustCompile(`(?i)(验证(方式)?|verified\s+by)\s*[:：]`)

// AnalyzeSpecVerification reports anchored contract blocks that have neither an
// assert fence nor an explicit verification pointer. Missing verification is a
// review prompt, not proof the block is wrong.
func AnalyzeSpecVerification(repoRoot string) (SpecVerificationReport, error) {
	cfg, err := config.LoadConfig(repoRoot)
	if err != nil {
		return SpecVerificationReport{}, err
	}
	report := SpecVerificationReport{Missing: []SpecBlockVerification{}}
	for _, sf := range ListSpecs(repoRoot, cfg, "") {
		if sf.IsIndex || isGateExcluded(sf.Path) {
			continue
		}
		lines := strings.Split(strings.ReplaceAll(sf.Content, "\r\n", "\n"), "\n")
		var heads []headingEvent
		fencedLines(sf.Content, func(lineNo int, line string) {
			if headingLevel(line) == 0 {
				return
			}
			heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
			anchor := ""
			if m := headingAnchorRe.FindStringSubmatch(line); m != nil {
				anchor = m[1]
				heading = strings.TrimSpace(headingAnchorRe.ReplaceAllString(heading, ""))
			}
			heads = append(heads, headingEvent{line: lineNo, level: headingLevel(line), text: heading, anchor: anchor})
		})
		asserts, _ := parseAssertFences(sf)
		assertLines := make([]int, 0, len(asserts))
		for _, a := range asserts {
			assertLines = append(assertLines, a.Line)
		}
		for i, h := range heads {
			if h.anchor == "" {
				continue
			}
			end := len(lines)
			for _, next := range heads[i+1:] {
				if next.level <= h.level {
					end = next.line - 1
					break
				}
			}
			hasAssert := false
			for _, ln := range assertLines {
				if ln >= h.line && ln <= end {
					hasAssert = true
					break
				}
			}
			pointer := ""
			for ln := h.line; ln <= end && ln <= len(lines); ln++ {
				if verificationPointerRe.MatchString(lines[ln-1]) {
					pointer = strings.TrimSpace(lines[ln-1])
					break
				}
			}
			report.Total++
			if hasAssert || pointer != "" {
				report.Guarded++
				continue
			}
			report.Missing = append(report.Missing, SpecBlockVerification{
				SpecPath: sf.Path, Line: h.line, Heading: h.text, Anchor: h.anchor,
			})
		}
	}
	return report, nil
}
