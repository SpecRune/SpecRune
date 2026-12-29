// Package goalguard coordinates Codex Goal requests within the current worktree.
package goalguard

import (
	"regexp"
	"strings"

	"specrune/internal/specrune"
)

// Native receipts bind one literal, unarchived directory, including Unicode names.
var activeName = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}_.-]*$`)

func ValidRef(ref string) bool {
	name, ok := strings.CutPrefix(ref, specrune.DirWorkflow+"/"+specrune.DirTasks+"/")
	return ok && name != specrune.DirArchive && activeName.MatchString(name)
}
