package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"specrune/internal/disk"
	"specrune/internal/spec"
)

// EntryKindNavigation marks a delivered pointer, never a delivered file body.
// An absent kind preserves the meaning of pre-navigation snapshot entries.
const EntryKindNavigation = "navigation"

const researchNavigationHeader = "Research specification navigation (progressive disclosure)\n" +
	"Root: .specrune/spec/\n" +
	"Navigation only: specification bodies are NOT preloaded. Choose relevant paths for the assigned question, then read their original files and follow required contracts before investigating code/tests.\n" +
	"Keep task identity, read the confirmed task requirements, and obey the role's write/evidence rules. Report sources actually used; listed paths do not mean files were read.\n\n"

// compileResearchNavigation assembles only paths and bounded titles. Its budget
// includes the protocol and a reserved summary, so omissions stay visible even
// on hosts which consume context but ignore the separate warnings field.
//
// omitted is also returned by value (not left to Reason text matching): the CLI's
// over-budget warning needs the count, and reasons are prose that may be reworded.
func compileResearchNavigation(repoRoot string, priority map[string]bool, maxTotal int) (string, []SnapshotEntry, []DroppedEntry, []string, int, error) {
	cands, unavailable := researchNavigationCandidates(repoRoot, priority)
	type row struct {
		candidate
		text string
	}
	rows := make([]row, 0, len(cands))
	for _, c := range cands {
		data, err := readContained(repoRoot, filepath.Join(repoRoot, filepath.FromSlash(c.Rel)))
		if err != nil {
			unavailable = append(unavailable, navigationFailure(c.Rel, err))
			continue
		}
		title := spec.FirstHeading(string(data))
		if title == "" {
			title = filepath.Base(c.Rel)
		}
		title = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, title)
		title = strings.Join(strings.Fields(title), " ")
		title = string(TruncateUTF8([]byte(title), 160))
		rows = append(rows, row{candidate: c, text: fmt.Sprintf("- %q: %s\n", c.Rel, title)})
	}
	total := len(rows)
	summary := func(included, omitted int) string {
		text := fmt.Sprintf("\nNavigation: delivered=%d/%d; omitted=%d; unavailable=%d.\n", included, total, omitted, len(unavailable))
		if total == 0 && len(unavailable) == 0 {
			text += "No specification files: .specrune/spec/ is absent or empty.\n"
		}
		text += "For omitted/unavailable navigation, inspect .specrune/spec/ with file/search tools; do not assume it is a complete map.\n"
		return text
	}
	// All counts have at most as many digits as total; this reserves the largest
	// possible footer before admitting rows. Zero/negative budgets remain unlimited.
	reserved := len(researchNavigationHeader) + len(summary(total, total))
	if maxTotal > 0 && reserved > maxTotal {
		return "", nil, nil, nil, 0, fmt.Errorf("research 规范导航预算不足：必需说明及摘要需要 %d 字节，预算 %d", reserved, maxTotal)
	}
	used := reserved
	var content strings.Builder
	content.WriteString(researchNavigationHeader)
	entries := make([]SnapshotEntry, 0, total)
	dropped := append([]DroppedEntry(nil), unavailable...)
	omitted := 0
	for _, r := range rows {
		if maxTotal > 0 && len(r.text) > maxTotal-used {
			omitted++
			dropped = append(dropped, DroppedEntry{File: r.Rel, Reason: "导航因总预算不足未交付", Source: "scope", Bytes: len(r.text), Kind: EntryKindNavigation})
			continue
		}
		content.WriteString(r.text)
		used += len(r.text)
		entries = append(entries, SnapshotEntry{File: r.Rel, Reason: "规范导航，正文按需读取", Source: "scope", Bytes: len(r.text), Kind: EntryKindNavigation})
	}
	content.WriteString(summary(len(entries), omitted))
	var warnings []string
	if omitted > 0 || len(unavailable) > 0 {
		warnings = append(warnings, fmt.Sprintf("research 规范导航不完整：预算遗漏 %d，读取失败 %d；请按需检查 .specrune/spec/", omitted, len(unavailable)))
	}
	return content.String(), entries, dropped, warnings, omitted, nil
}

func navigationFailure(rel string, err error) DroppedEntry {
	return DroppedEntry{File: rel, Reason: fmt.Sprintf("导航不可读取: %v", err), Source: "scope", Kind: EntryKindNavigation}
}

// researchNavigationCandidates visits the entire spec tree. Each directory is
// resolved using the same containment guard as file reads, including an external
// .specrune root. A recursion stack rejects symlink cycles without hiding errors.
func researchNavigationCandidates(repoRoot string, priority map[string]bool) ([]candidate, []DroppedEntry) {
	specRoot := disk.SpecDir(repoRoot, "")
	var roots []candidate
	groups := map[string][]candidate{}
	var unavailable []DroppedEntry
	stack := map[string]bool{}
	var visit func(string)
	visit = func(rel string) {
		full := filepath.Join(specRoot, filepath.FromSlash(rel))
		resolved, err := resolveContained(repoRoot, full)
		logical := disk.DirWorkflow + "/" + disk.DirSpec
		if rel != "" {
			logical += "/" + rel
		}
		if err != nil {
			if rel == "" && os.IsNotExist(err) {
				// EvalSymlinks also returns ENOENT for a dangling link. Only a
				// genuinely absent directory is an ordinary empty spec tree.
				if _, statErr := os.Lstat(full); os.IsNotExist(statErr) {
					return
				}
			}
			unavailable = append(unavailable, navigationFailure(logical, err))
			return
		}
		if stack[resolved] {
			unavailable = append(unavailable, navigationFailure(logical, fmt.Errorf("目录符号链接形成循环")))
			return
		}
		stack[resolved] = true
		defer delete(stack, resolved)
		entries, err := os.ReadDir(resolved)
		if err != nil {
			unavailable = append(unavailable, navigationFailure(logical, err))
			return
		}
		for _, entry := range entries {
			child := entry.Name()
			if rel != "" {
				child = rel + "/" + child
			}
			childFull := filepath.Join(specRoot, filepath.FromSlash(child))
			info, err := os.Stat(childFull)
			if err != nil {
				unavailable = append(unavailable, navigationFailure(disk.DirWorkflow+"/"+disk.DirSpec+"/"+child, err))
				continue
			}
			if info.IsDir() {
				visit(child)
				continue
			}
			if !info.Mode().IsRegular() || strings.ToLower(filepath.Ext(entry.Name())) != ".md" {
				continue
			}
			c := candidate{Rel: disk.DirWorkflow + "/" + disk.DirSpec + "/" + child, Source: "scope", Kind: "file"}
			if group, _, nested := strings.Cut(child, "/"); nested {
				groups[group] = append(groups[group], c)
			} else {
				roots = append(roots, c)
			}
		}
	}
	visit("")
	sortFiles := func(files []candidate) {
		sort.SliceStable(files, func(i, j int) bool {
			a, b := files[i].Rel, files[j].Rel
			ai, bi := filepath.Base(a) == "index.md", filepath.Base(b) == "index.md"
			if ai != bi {
				return ai
			}
			if ai && strings.Count(a, "/") != strings.Count(b, "/") {
				return strings.Count(a, "/") < strings.Count(b, "/")
			}
			return a < b
		})
	}
	sortFiles(roots)
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	ordered := make([]pkgGroup, 0, len(names))
	for _, name := range names {
		sortFiles(groups[name])
		ordered = append(ordered, pkgGroup{files: groups[name], priority: priority[name]})
	}
	return append(roots, interleaveGroups(ordered)...), unavailable
}
