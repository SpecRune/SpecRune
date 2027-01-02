package spec

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// SpecImpact is one path reference in a living spec that points at a changed file.
type SpecImpact struct {
	ChangedFile string `json:"changedFile"`
	SpecPath    string `json:"specPath"`
	Line        int    `json:"line"`
	Heading     string `json:"heading,omitempty"`
	Anchor      string `json:"anchor,omitempty"`
	Ref         string `json:"ref"`
}

// SpecImpactReport is the deterministic, read-only result of matching changed files
// against path references in the living spec tree.
type SpecImpactReport struct {
	Since        string       `json:"since,omitempty"`
	ChangedFiles []string     `json:"changedFiles"`
	Impacts      []SpecImpact `json:"impacts"`
	Unreferenced []string     `json:"unreferencedFiles"`
}

// ChangedFilesSince returns files changed relative to since (default HEAD),
// including untracked files. Paths are repo-relative POSIX paths.
func ChangedFilesSince(repoRoot, since string) ([]string, error) {
	if strings.TrimSpace(since) == "" {
		since = "HEAD"
	}
	code, out, stderr, err := disk.RunGitFull([]string{"diff", "--name-only", since, "--"}, repoRoot, disk.ProbeTimeout)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("git diff --name-only %s 失败: %s", since, strings.TrimSpace(stderr))
	}
	files := splitChangedPaths(out)
	code, untracked, stderr, err := disk.RunGitFull([]string{"ls-files", "--others", "--exclude-standard"}, repoRoot, disk.ProbeTimeout)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("git ls-files 失败: %s", strings.TrimSpace(stderr))
	}
	files = append(files, splitChangedPaths(untracked)...)
	return normalizeChangedFiles(files), nil
}

func splitChangedPaths(raw string) []string {
	var out []string
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func normalizeChangedFiles(files []string) []string {
	set := map[string]bool{}
	for _, f := range files {
		f = strings.TrimSpace(strings.ReplaceAll(f, "\\", "/"))
		f = strings.TrimPrefix(f, "./")
		if f == "" || f == "." {
			continue
		}
		set[f] = true
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// AnalyzeSpecImpact matches changed files against path references in living specs.
// It never modifies files; callers decide whether to report, warn, or gate.
func AnalyzeSpecImpact(repoRoot string, changedFiles []string) (SpecImpactReport, error) {
	cfg, err := config.LoadConfig(repoRoot)
	if err != nil {
		return SpecImpactReport{}, err
	}
	changed := make([]string, 0, len(changedFiles))
	for _, f := range normalizeChangedFiles(changedFiles) {
		if strings.HasPrefix(f, disk.DirWorkflow+"/"+disk.DirSpec+"/") || strings.HasPrefix(f, disk.DirWorkflow+"/"+disk.DirTasks+"/") {
			continue
		}
		changed = append(changed, f)
	}
	changedSet := make(map[string]bool, len(changed))
	for _, f := range changed {
		changedSet[f] = true
	}
	report := SpecImpactReport{
		ChangedFiles: changed,
		Impacts:      []SpecImpact{},
		Unreferenced: []string{},
	}
	matched := map[string]bool{}
	for _, sf := range ListSpecs(repoRoot, cfg, "") {
		if IsGateExcluded(sf.Path) {
			continue
		}
		specDir := filepath.Dir(sf.AbsPath)
		heading, anchor := "", ""
		fencedLines(sf.Content, func(lineNo int, line string) {
			if headingLevel(line) > 0 || strings.HasPrefix(line, "# ") {
				heading = strings.TrimSpace(strings.TrimLeft(line, "#"))
				heading = strings.TrimSpace(headingAnchorRe.ReplaceAllString(heading, ""))
				anchor = ""
				if m := headingAnchorRe.FindStringSubmatch(line); m != nil {
					anchor = m[1]
				}
				return
			}
			for _, tok := range impactTokensInLine(line) {
				base := tok
				if b, _, ok := strings.Cut(tok, ":"); ok && lineAnchorRe.MatchString(tok[len(b)+1:]) {
					base = b
				}
				for _, baseDir := range refBases(repoRoot, specDir) {
					abs := filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(base)))
					rel := disk.RepoRelative(repoRoot, abs)
					if rel == "" {
						continue
					}
					info, statErr := os.Stat(abs)
					isDir := strings.HasSuffix(base, "/") || (statErr == nil && info.IsDir())
					for _, cf := range changed {
						hit := rel == cf || (isDir && strings.HasPrefix(cf, rel+"/"))
						if !hit {
							continue
						}
						matched[cf] = true
						report.Impacts = append(report.Impacts, SpecImpact{
							ChangedFile: cf,
							SpecPath:    sf.Path,
							Line:        lineNo,
							Heading:     heading,
							Anchor:      anchor,
							Ref:         tok,
						})
					}
				}
			}
		})
	}
	for _, cf := range changed {
		if !matched[cf] {
			report.Unreferenced = append(report.Unreferenced, cf)
		}
	}
	slices.SortFunc(report.Impacts, func(a, b SpecImpact) int {
		return cmp.Or(
			cmp.Compare(a.ChangedFile, b.ChangedFile),
			cmp.Compare(a.SpecPath, b.SpecPath),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Ref, b.Ref),
		)
	})
	return report, nil
}

func impactTokensInLine(line string) []string {
	tokens := pathTokensInLine(line)
	for _, m := range backtickRe.FindAllStringSubmatch(line, -1) {
		tok := strings.TrimSpace(m[1])
		base, _, ok := strings.Cut(tok, ":")
		if ok && bareLineAnchorRe.MatchString(tok) && pathLikeToken(base) && !slices.Contains(tokens, tok) {
			tokens = append(tokens, tok)
		}
	}
	return tokens
}
