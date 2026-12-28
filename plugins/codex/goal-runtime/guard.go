package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	activeRef      = regexp.MustCompile(`^\.specrune/tasks/[\p{L}\p{N}_][\p{L}\p{N}_.-]*$`)
	onlineMode     = regexp.MustCompile(`(?m)^\s*mode:\s*["']?online\b`)
	checkBox       = regexp.MustCompile(`(?m)^([ \t]*[-*+] )\[[ xX]\] `)
	workflowBlock  = regexp.MustCompile(`(?s)\[workflow-state:[^\]]+\](.*?)\[/workflow-state:[^\]]+\]`)
	stepMention    = regexp.MustCompile(`(?i)\bstep\s+(\d+\.\d+)\b`)
	stepTitle      = regexp.MustCompile(`(?m)^####\s+(\d+\.\d+)\s+\S`)
	reviewFence    = regexp.MustCompile(`^ {0,3}(\x60{3,}|~{3,})`)
	reviewDecision = regexp.MustCompile(`(?i)\b(?:verdict|candidate)\b\s*\**\s*[:：]`)
	finalGreen     = regexp.MustCompile(`(?i)^\s*(?:[-*] )?(?:\*\*)?verdict(?:\*\*)?\s*[:：]\s*(?:\*\*)?green(?:\*\*)?\s*$`)
)

func validateRef(ref string) string {
	require(activeRef.MatchString(ref) && filepath.Base(ref) != "archive", "expected full active taskRef")
	return safe(filepath.Join(root, ref))
}

func bound(ref, status string) {
	obj := taskAt(root, 0, "current")
	p, ok := obj["taskPath"]
	require(obj["contextKey"] == key && obj["source"] == "session:"+key &&
		obj["taskRef"] == ref && (!ok || p == ref) && obj["status"] == status && empty(obj["stale"]),
		"binding, session or lifecycle state changed")
}

func unbound() {
	obj := taskAt(root, 1, "current")
	require(obj["contextKey"] == key && obj["source"] == "none" && empty(obj["taskRef"]),
		"expected cleared session after archive")
}

func metadata(folder, status string) doc {
	obj := decode(read(filepath.Join(folder, "task.json")))
	require(obj["status"] == status, "unexpected task status")
	require(str(obj["createdAt"]) != "" && str(obj["id"]) != "" && empty(obj["children"]), "need identifiable leaf task")
	require(str(obj["branch"]) != "" && str(obj["base_branch"]) != "" && obj["branch"] != obj["base_branch"],
		"need a recorded, dedicated work branch and base branch")
	return obj
}

// Keep the version-one pin fields stable across upgrades and between processes.
// The directory identity distinguishes a copied task that reuses the same name.
func identity(folder string, obj doc) doc {
	info := must(os.Stat(safe(folder)))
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

func documents(ref string, tracker any, config []byte) doc {
	slug := filepath.Base(ref)
	prd := safe(filepath.Join(root, ref, "prd.md"))
	safe(filepath.Join(runtimeDir, "tasks", slug, "body.md"))
	info := taskAt(root, 0, "doc", ref)
	docs, _ := info["docs"].(doc)
	require(info["ok"] == true && info["task"] == slug && docs["prd"] == true, "no authoritative PRD")
	mode := str(info["mode"])
	if onlineMode.Match(config) {
		require(mode == "online", "online tracker silently fell back to local")
	}
	if mode == "online" {
		require(!empty(tracker) && equal(info["source"], tracker) && !empty(info["fetched"]),
			"online cache lacks a matching source and fetch time")
	} else {
		require(mode == "local" && len(bytes.TrimSpace(read(prd))) > 0, "missing local PRD")
	}
	response := taskAt(root, 0, "doc", ref, "prd")
	require(response["ok"] == true && response["task"] == slug && response["doc"] == "prd", "wrong PRD response")
	body := str(response["body"])
	require(strings.TrimSpace(body) != "" && !strings.ContainsAny(body, "\ufffd\x00"), "empty or invalid PRD")
	return doc{"mode": mode, "prd": sha([]byte(normalizedPRD(body))), "fetched": info["fetched"]}
}

// Checking off a criterion is allowed. Editing its description changes scope.
func normalizedPRD(body string) string {
	return checkBox.ReplaceAllString(body, "$1[ ] ")
}

// Enumerate literal names instead of globbing the worktree path. Repositories
// and parent directories may legitimately contain wildcard characters.
func archiveCandidates(ref string) []string {
	dir := safe(filepath.Join(tasks, "archive"))
	if !exists(dir) {
		return nil
	}
	var choices []string
	for _, month := range must(os.ReadDir(dir)) {
		parent := safe(filepath.Join(dir, month.Name()))
		if !month.IsDir() {
			continue
		}
		path := safe(filepath.Join(parent, filepath.Base(ref)))
		if exists(path) {
			choices = append(choices, path)
		}
	}
	return choices
}

func readWorkflow() []byte {
	return read(filepath.Join(spec, "workflow.md"))
}

func checkWorkflow(workflow []byte) {
	require(utf8.Valid(workflow), "invalid workflow encoding")
	titles := map[string]bool{}
	for _, title := range stepTitle.FindAllStringSubmatch(string(workflow), -1) {
		titles[title[1]] = true
	}
	for _, block := range workflowBlock.FindAllStringSubmatch(string(workflow), -1) {
		for _, step := range stepMention.FindAllStringSubmatch(block[1], -1) {
			require(titles[step[1]], "missing workflow step "+step[1])
		}
	}
}

func readPinConfig() ([]byte, any) {
	path := safe(filepath.Join(spec, "config.yaml"))
	if !exists(path) {
		return nil, nil
	}
	config := read(path)
	require(utf8.Valid(config), "invalid config encoding")
	return config, sha(config)
}

func inspect(ref, status string) (doc, doc) {
	folder := validateRef(ref)
	bound(ref, status)
	obj := metadata(folder, status)
	require(branch() == obj["branch"], "branch does not match the task")
	ident := identity(folder, obj)
	workflow := readWorkflow()
	checkWorkflow(workflow)
	for _, dep := range ident["dependencies"].([]any) {
		prior := validateRef(".specrune/tasks/" + str(dep))
		choices := archiveCandidates(prior)
		if exists(prior) {
			choices = append(choices, prior)
		}
		require(len(choices) == 1 && decode(read(filepath.Join(choices[0], "task.json")))["status"] == "completed",
			"missing, ambiguous or unfinished dependency")
	}
	config, configDigest := readPinConfig()
	return doc{
		"root": root, "identity": ident, "binary": must(filepath.EvalSymlinks(sr)),
		"workflow": sha(workflow), "config": configDigest, "documents": documents(ref, ident["tracker"], config),
	}, obj
}

// Comments can conceal examples, but joining text across one must never
// manufacture a green verdict. A split decision still invalidates older ones.
func reviewLine(line string, comment bool) (open, decision, green bool) {
	var text strings.Builder
	parts := 0
	ambiguous := false
	leadingComment := comment || strings.HasPrefix(strings.TrimSpace(line), "<!--")
	for {
		if comment {
			_, rest, closed := strings.Cut(line, "-->")
			if !closed {
				// A multiline comment must start on its own line. After
				// prose the delimiter may be a literal Markdown example.
				ambiguous = ambiguous || parts > 0
				break
			}
			line = rest
		}
		head, rest, opened := strings.Cut(line, "<!--")
		if strings.TrimSpace(head) != "" {
			parts++
			decision = decision || reviewDecision.MatchString(head)
		}
		// A quoted or escaped opener must never conceal a newer
		// decision. Invalidate prior approval until a fresh verdict.
		if opened && strings.ContainsAny(head, "`\\") {
			ambiguous = true
		}
		text.WriteString(head)
		comment = opened
		if !comment {
			break
		}
		line = rest
	}
	if ambiguous {
		return comment, true, false
	}
	if parts > 1 {
		return comment, decision || reviewDecision.MatchString(text.String()), false
	}
	return comment, decision, decision && !leadingComment && finalGreen.MatchString(text.String())
}

// Only a final standalone verdict is authoritative. A newer candidate, even a
// green one, still needs the coordinator's decision. Ignore Markdown examples.
func review(folder string) string {
	raw := read(filepath.Join(folder, "review.md"))
	require(utf8.Valid(raw), "invalid review encoding")
	body := strings.ReplaceAll(string(raw), "\r\n", "\n")
	var fence string
	var comment, green bool
	for line := range strings.SplitSeq(strings.ReplaceAll(body, "\r", "\n"), "\n") {
		if !comment {
			if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
				continue
			}
			if marker := reviewFence.FindStringSubmatch(line); marker != nil {
				if fence == "" {
					fence = marker[1]
				} else if strings.HasPrefix(marker[1], fence) && strings.TrimSpace(line[len(marker[0]):]) == "" {
					fence = ""
				}
				continue
			}
			if fence != "" {
				continue
			}
		}
		open, decision, approved := reviewLine(line, comment)
		comment = open
		if decision {
			green = approved
		}
	}
	require(fence == "" && !comment && green, "need an unambiguous final Verdict: green")
	return sha(raw)
}

func active(s doc, finished bool) doc {
	ref := str(s["taskRef"])
	status := "in_progress"
	if finished {
		status = "completed"
	}
	pinned, obj := inspect(ref, status)
	require(equal(pinned, s["pin"]), "task instance, scope, CLI, config or workflow changed")
	if finished {
		require(str(obj["completedAt"]) != "" && s["completedAt"] == obj["completedAt"] && s["review"] == review(filepath.Join(root, ref)),
			"completion date or review changed")
	} else {
		require(empty(obj["completedAt"]), "inconsistent completion date")
	}
	return obj
}

func pin(ref string) doc {
	dir := dirIdentity(must(os.Stat(validateRef(ref))))
	for _, file := range must(os.ReadDir(stateDir)) {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		entry := decode(read(filepath.Join(stateDir, file.Name())))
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
	s := pinRecord(ref, dir)
	save(s)
	return s
}

func pinRecord(ref string, dir []any) doc {
	pinned, obj := inspect(ref, "in_progress")
	require(equal(pinned["identity"].(doc)["dir"], dir), "task directory changed during pin")
	require(empty(obj["completedAt"]), "inconsistent completion date")
	return doc{"version": 1, "contextKey": key, "taskRef": ref, "pin": pinned, "phase": "running"}
}

// prepare has already acquired the worktree lock. Never replay a transition
// that may have published changes before the previous process exited.
func execute(action, ref string) doc {
	path := safe(receipt(thread))
	if !exists(path) {
		require(action == "pin", "no pin for this thread")
		return pin(ref)
	}
	s := decode(read(path))
	pinned, _ := s["pin"].(doc)
	require(equal(s["version"], 1) && s["contextKey"] == key && pinned["root"] == root, "foreign guard state")
	phase := str(s["phase"])
	if action == "pin" && (phase == "released" || phase == "archived" && ref != s["taskRef"]) {
		return pin(ref)
	}
	require((action == "status" && ref == "") || s["taskRef"] == ref, "expected original full taskRef")
	folder := validateRef(str(s["taskRef"]))
	switch phase {
	case "uncertain", "finishing", "archiving":
		if action == "recover" {
			reconcile(s)
			return s
		}
	case "archived":
		if action == "archive" || action == "status" || action == "recover" {
			verifyArchive(s)
			return s
		}
	case "running", "finished":
		active(s, phase == "finished")
		switch {
		case action == "finish" && phase == "running":
			denyCustomHooks()
			s["review"] = review(folder)
			transition(s, "finishing", finish)
		case action == "archive" && phase == "finished":
			denyCustomHooks()
			preArchive(s)
			transition(s, "archiving", archive)
		case action == "release":
			s["phase"] = "released"
			save(s)
		default:
			require(action == "status" || action == "pin" && phase == "running" || action == "finish" && phase == "finished",
				"wrong guard phase")
		}
		return s
	}
	panic(fmt.Errorf("state is %s. Inspect the receipt and Git history read-only. Do not retry writes", phase))
}
