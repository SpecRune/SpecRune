//go:build darwin || linux

package goalguard

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"specrune/internal/specrune"
)

var onlineMode = regexp.MustCompile(`(?m)^\s*mode:\s*["']?online\b`)

func (g *guard) validateRef(ref string) string {
	require(ValidRef(ref), "expected full active taskRef")
	folder := g.safe(filepath.Join(g.root, ref))
	require(must(specrune.ResolveTaskDir(ref, g.root)) == folder, "unexpected task directory")
	return folder
}

const receiptVersion = 2

func (g *guard) bound(s doc, status string) {
	current, id := specrune.NativeGoalBinding(g.root, g.key)
	require(current.ContextKey == g.key && current.Source == specrune.SourceSession &&
		current.TaskRef == s["taskRef"] && current.StatusHint == status && !current.Stale,
		"binding, session or lifecycle state changed")
	if equal(s["version"], receiptVersion) {
		require(id != "" && id == s["binding"], "session binding changed. Inspect the receipt and task read-only. Rebinding cannot restore authorization")
	}
}

func (g *guard) unbound() {
	current := specrune.ResolveActiveTask(g.root, g.key)
	require(current.ContextKey == g.key && current.Source == specrune.SourceNone && !current.HasTask() && !exists(g.sessionPointer()),
		"expected cleared session after archive")
}

func (g *guard) metadata(folder, status string) doc {
	obj := decode(g.read(filepath.Join(folder, "task.json")))
	require(obj["status"] == status, "unexpected task status")
	require(str(obj["createdAt"]) != "" && str(obj["id"]) != "" && empty(obj["children"]), "need identifiable leaf task")
	require(str(obj["branch"]) != "" && str(obj["base_branch"]) != "" && obj["branch"] != obj["base_branch"],
		"need a recorded, dedicated work branch and base branch")
	return obj
}

// Keep the version-one pin fields stable across upgrades and between processes.
// The directory identity distinguishes a copied task that reuses the same name.
func (g *guard) identity(folder string, obj doc) doc {
	info := must(os.Stat(g.safe(folder)))
	require(info.IsDir(), "expected task directory")
	task := doc{}
	for _, field := range []string{"id", "name", "title", "createdAt", "branch", "base_branch", "parent", "worktree_path"} {
		task[field] = obj[field]
	}
	meta, ok := obj["meta"].(doc)
	require(ok || obj["meta"] == nil, "invalid task metadata")
	deps, ok := obj["depends_on"].([]any)
	require(ok || obj["depends_on"] == nil, "invalid task dependencies")
	if deps == nil {
		deps = []any{}
	}
	return doc{"dir": dirIdentity(info), "task": task, "tracker": meta["tracker"], "dependencies": deps}
}

func (g *guard) documents(ref string, tracker any, config []byte) doc {
	slug := filepath.Base(ref)
	mode := must(specrune.TrackerModeChecked(g.root))
	if onlineMode.Match(config) {
		require(mode == "online", "online tracker silently fell back to local")
	}
	source := g.safe(specrune.TaskDocLocalPath(g.root, slug, specrune.DocPRD))
	if mode == "online" {
		source = g.taskCache(ref)
	}
	before := g.read(source)
	require(len(bytes.TrimSpace(before)) > 0, "missing PRD")
	var fetched any
	// task doc reports normalized line endings for local documents.
	body := strings.ReplaceAll(string(before), "\r\n", "\n")
	if mode == "online" {
		cache := specrune.ParseCachedBody(string(before))
		require(!empty(tracker) && cache.Source == tracker && cache.Fetched != "",
			"online cache lacks a matching source and fetch time")
		fetched = cache.Fetched
		var ok bool
		body, ok = specrune.DocSection(cache.Body, specrune.DocPRD)
		require(ok, "no authoritative PRD")
	}
	require(strings.TrimSpace(body) != "" && !strings.ContainsAny(body, "\ufffd\x00"), "empty or invalid PRD")
	scope := goalInput("scope", []byte(body))
	require(bytes.Equal(before, g.read(source)), "PRD changed during inspection")
	return doc{"mode": mode, "prd": scope, "fetched": fetched}
}

func goalInput(kind string, raw []byte) string {
	check(specrune.ValidateGoalInput(raw))
	text := string(raw)
	switch kind {
	case "scope":
		return sha([]byte(specrune.GoalPRDScope(text)))
	case "workflow":
		check(specrune.ValidateGoalWorkflow(text))
	case "review":
		require(specrune.GoalReviewApproved(text), "need an unambiguous final Verdict: green")
	default:
		panic(fmt.Errorf("unknown goal-input kind %q", kind))
	}
	return sha(raw)
}

func (g *guard) goalFile(kind, path string) string {
	raw := g.read(path)
	digest := goalInput(kind, raw)
	require(bytes.Equal(raw, g.read(path)), kind+" changed during inspection")
	return digest
}

// Enumerate literal names instead of globbing the worktree path. Repositories
// and parent directories may legitimately contain wildcard characters.
func (g *guard) archiveCandidates(ref string) []string {
	dir := g.safe(specrune.ArchiveDir(g.root))
	if !exists(dir) {
		return nil
	}
	var choices []string
	for _, month := range must(os.ReadDir(dir)) {
		parent := g.safe(filepath.Join(dir, month.Name()))
		if !month.IsDir() {
			continue
		}
		path := g.safe(filepath.Join(parent, filepath.Base(ref)))
		if exists(path) {
			choices = append(choices, path)
		}
	}
	return choices
}

func (g *guard) readWorkflow() []byte {
	return g.read(filepath.Join(g.spec, specrune.FileWorkflowMD))
}

func (g *guard) readPinConfig() ([]byte, any) {
	path := g.safe(filepath.Join(g.spec, specrune.FileConfig))
	if !exists(path) {
		return nil, nil
	}
	config := g.read(path)
	require(utf8.Valid(config), "invalid config encoding")
	return config, sha(config)
}

func (g *guard) inspect(s doc, status, branch string) (doc, doc) {
	pinned, obj := g.inspectFiles(s, status)
	require(branch == obj["branch"], "branch does not match the task")
	return pinned, obj
}

func (g *guard) inspectFiles(s doc, status string) (doc, doc) {
	ref := str(s["taskRef"])
	folder := g.validateRef(ref)
	g.bound(s, status)
	obj := g.metadata(folder, status)
	ident := g.identity(folder, obj)
	workflow := g.goalFile("workflow", filepath.Join(g.spec, specrune.FileWorkflowMD))
	for _, dep := range ident["dependencies"].([]any) {
		prior := g.validateRef(specrune.DirWorkflow + "/" + specrune.DirTasks + "/" + str(dep))
		choices := g.archiveCandidates(prior)
		if exists(prior) {
			choices = append(choices, prior)
		}
		require(len(choices) == 1 && decode(g.read(filepath.Join(choices[0], "task.json")))["status"] == "completed",
			"missing, ambiguous or unfinished dependency")
	}
	config, configDigest := g.readPinConfig()
	docs := g.documents(ref, ident["tracker"], config)
	return doc{
		"root": g.root, "identity": ident, "binary": g.exe,
		"workflow": workflow, "config": configDigest, "documents": docs,
	}, obj
}

func (g *guard) review(folder string) string {
	return g.goalFile("review", filepath.Join(folder, "review.md"))
}

func (g *guard) active(s doc, finished bool) {
	g.activeAt(s, finished, g.branch())
}

func (g *guard) activeAt(s doc, finished bool, branch string) {
	ref := str(s["taskRef"])
	status := "in_progress"
	if finished {
		status = "completed"
	}
	pinned, obj := g.inspect(s, status, branch)
	require(equal(pinned, s["pin"]), "task instance, scope, CLI, config or workflow changed")
	if finished {
		require(str(obj["completedAt"]) != "" && s["completedAt"] == obj["completedAt"] && s["review"] == g.review(filepath.Join(g.root, ref)),
			"completion date or review changed")
	} else {
		require(empty(obj["completedAt"]), "inconsistent completion date")
	}
}

func (g *guard) pin(ref string) doc {
	dir := dirIdentity(must(os.Stat(g.validateRef(ref))))
	for _, file := range must(os.ReadDir(g.stateDir)) {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		entry := decode(g.read(filepath.Join(g.stateDir, file.Name())))
		require(str(entry["taskRef"]) != "" && str(entry["phase"]) != "", "invalid guard state")
		if entry["phase"] == "archived" || entry["phase"] == "released" {
			continue
		}
		// Different spellings can refer to one directory on case-insensitive
		// volumes. Compare the persisted identity under the same worktree lock.
		pinned, _ := entry["pin"].(doc)
		ident, _ := pinned["identity"].(doc)
		require(entry["taskRef"] != ref && !equal(ident["dir"], dir), "already guarded by another session")
		require(!empty(ident["dir"]), "invalid guard state")
	}
	return g.registerPin(ref, dir, false)
}

// prepare has already acquired the worktree lock. Never replay a transition
// that may have published changes before the previous process exited.
func (g *guard) execute(action, ref string) doc {
	path := g.safe(g.receipt(g.thread))
	if !exists(path) {
		require(action == "pin", "no pin for this thread")
		return g.pin(ref)
	}
	s := decode(g.read(path))
	pinned, _ := s["pin"].(doc)
	require(s["contextKey"] == g.key && pinned["root"] == g.root, "foreign guard state")
	_, stamped := s["binding"]
	legacy := equal(s["version"], 1) && !stamped
	require(legacy || equal(s["version"], receiptVersion) && specrune.ValidGoalBindingID(str(s["binding"])), "invalid receipt version or binding")
	phase := str(s["phase"])
	if action == "pin" && (phase == "released" || phase == "archived" && ref != s["taskRef"]) {
		return g.pin(ref)
	}
	require((action == "status" && ref == "") || s["taskRef"] == ref, "expected original full taskRef")
	folder := g.validateRef(str(s["taskRef"]))
	switch phase {
	case "uncertain", "finishing", "archiving":
		if action == "recover" {
			g.reconcile(s)
			return s
		}
	case "archived":
		if action == "archive" || action == "status" || action == "recover" {
			g.checkMove(s, g.branch())
			g.verifyArchiveCommit(s)
			return s
		}
	case "running", "finished":
		require(!legacy || action == "status" || action == "release",
			"legacy receipt lacks binding evidence. Check goal status, then use goal release only if authorized. A new pin requires fresh authorization")
		if action == "release" {
			defer g.lockSessions()()
			g.activeAt(s, phase == "finished", g.publicationBranch())
			s["phase"] = "released"
			g.save(s)
			return s
		}
		g.active(s, phase == "finished")
		switch {
		case action == "finish" && phase == "running":
			g.denyCustomHooks()
			s["review"] = g.review(folder)
			g.transition(s, "finishing", g.finish)
		case action == "archive" && phase == "finished":
			g.denyCustomHooks()
			g.preArchive(s)
			g.transition(s, "archiving", g.archive)
		default:
			require(action == "status" || action == "pin" && phase == "running" || action == "finish" && phase == "finished",
				"wrong guard phase")
		}
		return s
	}
	panic(fmt.Errorf("state is %s. Inspect the receipt and Git history read-only. Do not retry writes", phase))
}
