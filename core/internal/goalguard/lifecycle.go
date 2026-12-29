//go:build darwin || linux

package goalguard

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"specrune/internal/specrune"
)

// Reserve the transition under the live session lock before touching the
// receipt. Private checkout preparation never holds that lock. Publication
// reacquires it and repeats the checks against the then-current task.
func (g *guard) markTransition(s doc, progress string) {
	defer g.lockSessions()()
	folder := filepath.Join(g.root, str(s["taskRef"]))
	g.activeAt(s, progress == "archiving", g.publicationBranch())
	if progress == "archiving" {
		g.checkOtherSessions(folder)
	} else {
		require(g.review(folder) == s["review"], "review changed before finish")
	}
	s["beforeDigest"] = sha(g.read(filepath.Join(folder, "task.json")))
	delete(s, "candidateDigest")
	s["phase"] = progress
	g.save(s)
}

func (g *guard) transition(s doc, progress string, action func(doc, func())) {
	path := g.receipt(g.thread)
	before := g.read(path)
	g.markTransition(s, progress)
	publishing := false
	defer func() {
		if failure := recover(); failure != nil {
			if publishing {
				s["phase"], s["interrupted"] = "uncertain", progress
				g.save(s)
			} else {
				// The live task is untouched and the journal is still locked.
				// A killed coordinator instead leaves its marker for recover.
				g.writeReceiptBytes(path, before)
			}
			panic(failure)
		}
	}()
	action(s, func() { publishing = true })
	if progress == "archiving" {
		// Git hooks may themselves need sessions.lock. Only the journal and
		// worktree lease remain held and inherited by the commit process.
		g.commitArchive(s)
		g.recordArchive(s)
	}
}

var (
	lifecycleKey  = regexp.MustCompile(`\b(after_finish|after_archive)\b`)
	emptyHooks    = regexp.MustCompile(`^\s*(after_finish|after_archive):\s*\[\s*\]\s*(#.*)?$`)
	commitKey     = regexp.MustCompile(`\bsession_auto_commit\b`)
	autoCommit    = regexp.MustCompile(`(?i)^\s*["']?session_auto_commit["']?\s*:\s*["']?true["']?\s*(#.*)?$`)
	archivePrefix = regexp.MustCompile(`^\.specrune/tasks/archive/\d{4}-\d{2}/$`)
	gitObjectID   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

func (g *guard) checkConfigPolicy(name, allowed *regexp.Regexp, reason string) {
	config := g.safe(filepath.Join(g.spec, specrune.FileConfig))
	if !exists(config) {
		return
	}
	for line := range strings.SplitSeq(string(g.read(config)), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && name.MatchString(line) {
			require(allowed.MatchString(line), reason)
		}
	}
}

func (g *guard) denyCustomHooks() {
	// A partial worktree cannot safely run arbitrary project lifecycle hooks.
	g.checkConfigPolicy(lifecycleKey, emptyHooks, "custom lifecycle hooks require project-specific review")
}

func (g *guard) sessionPointer() string {
	return specrune.SessionPath(g.root, g.key)
}

func (g *guard) taskCache(ref string) string {
	return g.safe(specrune.TaskDocCachePath(g.root, filepath.Base(ref)))
}

// Validate every path, including ignored files and empty directories. A
// symlink below the task must not become an input to the staging worktree.
func (g *guard) walkTask(folder string, visit func(string)) {
	check(filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		g.safe(path)
		if !entry.IsDir() {
			require(entry.Type().IsRegular(), "unsafe task file")
			if visit != nil {
				visit(path)
			}
		}
		return nil
	}))
}

// Keep publication anchored to the inspected directory. A renamed or
// substituted pathname cannot redirect the atomic rename into another task.
func (g *guard) publishMetadata(folder string, instance any, before, after []byte) {
	dir := must(os.OpenRoot(g.safe(folder)))
	defer func() { _ = dir.Close() }()
	fd := must(dir.Open("."))
	defer func() { _ = fd.Close() }()
	require(equal(dirIdentity(must(fd.Stat())), instance), "task directory replaced during finish")
	const task = "task.json"
	old := must(dir.Lstat(task))
	require(old.Mode().IsRegular() && bytes.Equal(must(dir.ReadFile(task)), before), "task metadata changed during finish")

	var token [12]byte
	must(rand.Read(token[:]))
	name := ".goal-" + hex.EncodeToString(token[:]) + ".tmp"
	file := must(dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600))
	defer func() { _ = dir.Remove(name) }()
	defer func() { _ = file.Close() }()
	must(file.Write(after))
	check(file.Chmod(old.Mode().Perm()))
	check(file.Sync())
	check(file.Close())
	require(os.SameFile(old, must(dir.Lstat(task))) && bytes.Equal(must(dir.ReadFile(task)), before),
		"task metadata replaced during publication")
	check(dir.Rename(name, task))
	check(fd.Sync())
}

func (g *guard) finish(s doc, publishing func()) {
	ref := str(s["taskRef"])
	g.bound(s, "in_progress")
	folder := filepath.Join(g.root, ref)
	original := g.read(filepath.Join(folder, "task.json"))
	require(sha(original) == s["beforeDigest"], "source changed before finish")
	g.denyCustomHooks()
	pinnedID := s["pin"].(doc)["identity"].(doc)
	_, candidate := g.stageTask(s)
	defer g.lockSessions()()
	g.activeAt(s, false, g.publicationBranch())
	obj := decode(candidate)
	require(obj["status"] == "completed" && !empty(obj["completedAt"]) && equal(g.identity(folder, obj), pinnedID),
		"unexpected task in isolated finish result")
	require(g.review(folder) == s["review"], "review changed while finishing")
	s["candidateDigest"] = sha(candidate)
	g.save(s)
	g.bound(s, "in_progress")
	publishing()
	g.publishMetadata(folder, pinnedID["dir"], original, candidate)
	pinned, obj := g.inspect(s, "completed", g.publicationBranch())
	require(equal(pinned, s["pin"]) && !empty(obj["completedAt"]) && g.review(folder) == s["review"], "cannot verify finish")
	s["phase"], s["completedAt"] = "finished", obj["completedAt"]
	g.save(s)
}

// Compare physical identity too, for aliases and case-insensitive filesystems.
func (g *guard) sessionReferences(target any, folder string, current os.FileInfo) bool {
	require(strings.TrimSpace(str(target)) != "", "invalid session task reference")
	name := must(specrune.ResolveTaskRef(str(target), g.root))
	if filepath.Clean(name) == folder {
		return true
	}
	other, err := os.Stat(name)
	if os.IsNotExist(err) {
		return false
	}
	check(err)
	return os.SameFile(current, other)
}

func (g *guard) checkOtherSessions(folder string) {
	// Archiving a shared task would silently detach another session.
	sessions := g.safe(specrune.SessionsDir(g.root))
	current := must(os.Stat(g.safe(folder)))
	for _, entry := range must(os.ReadDir(sessions)) {
		if entry.Name() == g.key+".json" || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		target := decode(g.read(filepath.Join(sessions, entry.Name())))["current_task"]
		if empty(target) {
			continue
		}
		require(!g.sessionReferences(target, folder, current), "another session still points at this task")
	}
}

func (g *guard) preArchive(s doc) {
	ref := str(s["taskRef"])
	folder := filepath.Join(g.root, ref)
	g.checkConfigPolicy(commitKey, autoCommit, "session_auto_commit does not allow an automatic archive commit")

	// A prior move can be awaiting a user-authorized commit or reconciliation.
	// Advancing HEAD here would consume the first-parent edge it must prove.
	own := filepath.Base(g.receipt(g.thread))
	for _, entry := range must(os.ReadDir(g.safe(g.stateDir))) {
		if entry.Name() == own || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		other := decode(g.read(filepath.Join(g.stateDir, entry.Name())))
		pending := other["phase"] == "archiving" ||
			(other["phase"] == "uncertain" && other["interrupted"] == "archiving")
		require(!pending, "another archive requires recovery before advancing HEAD")
	}

	dest := specrune.RelativeTaskRef(specrune.ArchiveDestinationFor(folder), g.root)
	g.safe(filepath.Join(g.root, dest))
	require(g.git("status", "--porcelain", "--untracked-files=all", "--", dest) == "", "archive destination has pending Git changes")
	require(len(g.archiveCandidates(ref)) == 0, "existing archive for this task directory")
	require(g.git("status", "--porcelain", "--untracked-files=all", "--", ref) == "", "commit task evidence first")
	require(g.git("ls-files", "-u") == "", "unresolved index conflicts")
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		require(!exists(g.git("rev-parse", "--git-path", marker)), "Git operation in progress")
	}
	g.walkTask(folder, nil)
	head := g.git("rev-parse", "HEAD")
	files := []string{"review.md", "task.json"}
	if s["pin"].(doc)["documents"].(doc)["mode"] == "local" {
		files = append(files, "prd.md")
	}
	for _, name := range files {
		g.git("cat-file", "-e", head+":"+ref+"/"+name)
	}
	s["parentCommit"] = head
	s["tree"] = g.git("rev-parse", head+":"+ref)
}

func validateDestination(ref, dest string) {
	name := filepath.Base(ref)
	prefix, ok := strings.CutSuffix(dest, name)
	require(ok && archivePrefix.MatchString(prefix), "invalid archive destination")
}

func (g *guard) checkMove(s doc, branch string) {
	ref, dest := str(s["taskRef"]), str(s["archivedRef"])
	validateDestination(ref, dest)
	folder := g.safe(filepath.Join(g.root, dest))
	require(!exists(filepath.Join(g.root, ref)) && slices.Equal(g.archiveCandidates(ref), []string{folder}), "missing or ambiguous archive")
	obj := g.metadata(folder, "completed")
	require(equal(g.identity(folder, obj), s["pin"].(doc)["identity"]) && obj["completedAt"] == s["completedAt"] &&
		g.review(folder) == s["review"] && branch == obj["branch"], "archive identity or review mismatch")
}

func (g *guard) verifyArchiveCommit(s doc) {
	ref, dest := str(s["taskRef"]), str(s["archivedRef"])
	validateDestination(ref, dest)
	g.safe(filepath.Join(g.root, dest))
	parent, commit := str(s["parentCommit"]), str(s["commit"])
	require(gitObjectID.MatchString(parent) && gitObjectID.MatchString(commit), "invalid archive commits")
	g.git("merge-base", "--is-ancestor", commit, "HEAD")
	require(g.git("rev-list", "--parents", "-1", commit) == commit+" "+parent, "unexpected archive parent")
	paths := strings.Split(strings.TrimSuffix(g.git("diff", "--name-only", "--no-renames", "-z", parent, commit), "\x00"), "\x00")
	for _, path := range paths {
		require(strings.HasPrefix(path, ref+"/") || strings.HasPrefix(path, dest+"/"), "archive diff includes unexpected paths")
	}
	require(slices.Contains(paths, ref+"/task.json") && slices.Contains(paths, dest+"/task.json"), "archive diff missing task metadata")
	require(g.git("rev-parse", parent+":"+ref) == s["tree"] && g.git("rev-parse", commit+":"+dest) == s["tree"] &&
		g.git("rev-parse", "HEAD:"+dest) == s["tree"], "archived tree differs from the completed task")
	require(g.git("status", "--porcelain", "--untracked-files=all", "--", ref, dest) == "", "archive not clean")
}

// Only name files tracked by the original tree. In particular, a concurrent
// untracked file in the destination must never be included in this commit.
func (g *guard) commitArchive(s doc) {
	ref, dest := str(s["taskRef"]), str(s["archivedRef"])
	require(g.git("rev-parse", "HEAD") == s["parentCommit"], "HEAD changed before commit")
	tree := g.git("ls-tree", "-rz", str(s["tree"]))
	var files, hashes []string
	for entry := range strings.SplitSeq(strings.TrimSuffix(tree, "\x00"), "\x00") {
		info, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(info)
		require(ok && len(fields) == 3 && fields[1] == "blob" && filepath.IsLocal(name), "invalid archive file")
		path := dest + "/" + name
		stat := must(os.Lstat(g.safe(filepath.Join(g.root, path))))
		require(stat.Mode().IsRegular(), "missing or unsafe archive file")
		files = append(files, path)
		hashes = append(hashes, fields[2])
	}
	got := g.git(append([]string{"hash-object", "--"}, files...)...)
	require(slices.Equal(strings.Fields(got), hashes), "archive content changed before commit")
	g.git(append([]string{"add", "--intent-to-add", "--"}, files...)...)
	g.git(append([]string{"commit", "--only", "-m", "chore(task): archive " + filepath.Base(ref), "--", ref}, files...)...)
	s["commit"] = g.git("rev-parse", "HEAD")
}

func (g *guard) recordArchive(s doc) {
	g.verifyArchiveCommit(s)
	defer g.lockSessions()()
	g.checkMove(s, g.publicationBranch())
	g.unbound()
	delete(s, "interrupted")
	s["phase"] = "archived"
	g.save(s)
}

func (g *guard) archive(s doc, publishing func()) {
	ref := str(s["taskRef"])
	folder := filepath.Join(g.root, ref)
	g.denyCustomHooks()
	pointer := g.sessionPointer()
	originalPointer := g.read(pointer)
	cache := g.taskCache(ref)
	hasCache := exists(cache)
	var cached []byte
	if hasCache {
		cached = g.read(cache)
	}
	dest, candidate := g.stageTask(s)
	validateDestination(ref, dest)
	validated := maps.Clone(s)
	g.preArchive(validated)
	defer g.lockSessions()()
	g.activeAt(s, true, g.publicationBranch())
	g.checkOtherSessions(folder)
	require(bytes.Equal(candidate, g.read(filepath.Join(folder, "task.json"))), "unexpected changes to archived task")
	require(equal(validated, s) && bytes.Equal(g.read(pointer), originalPointer), "workspace changed before archive publication")
	target := g.safe(filepath.Join(g.root, dest))
	require(!exists(target), "archive destination occupied")
	check(os.MkdirAll(filepath.Dir(target), 0755))
	s["archivedRef"] = dest
	g.save(s)
	g.bound(s, "completed")
	obj := g.metadata(folder, "completed")
	require(equal(g.identity(folder, obj), s["pin"].(doc)["identity"]) &&
		sha(g.read(filepath.Join(folder, "task.json"))) == s["beforeDigest"], "task replaced before archive")
	require(g.review(folder) == s["review"] && bytes.Equal(g.read(pointer), originalPointer), "review or session changed before move")

	// Scope the rename to the project's task root even if its path is moved.
	taskRoot := must(os.OpenRoot(g.safe(g.tasks)))
	defer func() { _ = taskRoot.Close() }()
	require(!exists(g.safe(target)), "archive destination occupied")
	publishing()
	check(taskRoot.Rename(filepath.Base(ref), filepath.FromSlash(strings.TrimPrefix(dest, ".specrune/tasks/"))))
	g.checkMove(s, g.publicationBranch())
	require(bytes.Equal(g.read(pointer), originalPointer), "session changed during move")
	check(os.Remove(pointer))
	if hasCache {
		require(bytes.Equal(g.read(cache), cached), "cache changed during move")
		check(os.Remove(cache))
	}
	g.unbound()
	g.save(s)
}

// Reconcile only provable state. Never replay an interrupted command or
// synthesize a commit from a partially published archive.
func (g *guard) reconcile(s doc) {
	interrupted := str(s["interrupted"])
	if interrupted == "" {
		interrupted = str(s["phase"])
	}
	ref := str(s["taskRef"])
	folder := filepath.Join(g.root, ref)
	if exists(folder) && (interrupted == "finishing" || interrupted == "archiving") {
		defer g.lockSessions()()
		if interrupted == "archiving" {
			require(g.git("rev-parse", "HEAD") == s["parentCommit"], "conflicting archive evidence")
		}
		branch := g.publicationBranch()
		digest := sha(g.read(filepath.Join(folder, "task.json")))
		require(g.review(folder) == s["review"], "review changed during recovery")
		if interrupted == "finishing" && digest == s["candidateDigest"] {
			pinned, obj := g.inspect(s, "completed", branch)
			require(equal(pinned, s["pin"]) && !empty(obj["completedAt"]), "finish evidence differs")
			s["completedAt"], s["phase"] = obj["completedAt"], "finished"
		} else {
			require(digest == s["beforeDigest"], "task bytes changed during recovery")
			g.activeAt(s, interrupted == "archiving", branch)
			if interrupted == "archiving" {
				require(len(g.archiveCandidates(ref)) == 0, "conflicting archive evidence")
				s["phase"] = "finished"
			} else {
				s["phase"] = "running"
			}
		}
	} else {
		parent := str(s["parentCommit"])
		require(interrupted == "archiving" && str(s["archivedRef"]) != "" && gitObjectID.MatchString(parent),
			"no published archive to reconcile")
		history := strings.Fields(g.git("rev-list", "--first-parent", "--reverse", parent+"..HEAD"))
		require(len(history) > 0, "no archive commit found. Inspect the move and index without repeating archive")
		s["commit"] = history[0]
		g.recordArchive(s)
		return
	}
	delete(s, "interrupted")
	g.save(s)
}
