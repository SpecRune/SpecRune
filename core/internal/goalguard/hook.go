package goalguard

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const hookLimit = 1 << 20

// Hook events and receipts have independent size limits. A missing or malformed
// input must never interrupt unrelated tools or an unreserved session.
func hookObject(b []byte) (v doc) {
	if len(b) > hookLimit {
		return nil
	}
	// The strict decoder rejects duplicate fields. Ambiguous session or
	// phase values cannot authorize blocking another thread's command.
	defer func() {
		if recover() != nil {
			v = nil
		}
	}()
	return decode(b)
}

func hookActive(cwd, session string) bool {
	dir, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return false
	}
	// The nearest project owns the event. Never fall through to an outer
	// project's receipt if the nearest one has no active reservation.
	for {
		project := filepath.Join(dir, ".specrune")
		info, err := os.Lstat(project)
		if err == nil {
			if !info.IsDir() {
				return false
			}
			break
		}
		parent := filepath.Dir(dir)
		if !os.IsNotExist(err) || parent == dir {
			return false
		}
		dir = parent
	}
	base, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() { _ = base.Close() }()
	path := ""
	for _, name := range []string{".specrune", ".runtime", "codex-goal"} {
		path = filepath.Join(path, name)
		if info, err := base.Lstat(path); err != nil || !info.IsDir() {
			return false
		}
	}
	path = filepath.Join(path, sha([]byte(session))+".json")
	before, err := base.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() > hookLimit {
		return false
	}
	f, err := base.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !os.SameFile(before, info) {
		return false
	}
	// Files, unlike live events, must be checked through EOF.
	raw, err := io.ReadAll(io.LimitReader(f, hookLimit+1))
	if err != nil {
		return false
	}
	record := hookObject(raw)
	if str(record["contextKey"]) != "codex_"+session {
		return false
	}
	switch str(record["phase"]) {
	case "running", "finishing", "finished", "archiving", "uncertain":
		return true
	}
	return false
}

var hookAssignment = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*=")

func hookDirect(words []string, exe, entry string) string {
	for len(words) >= 3 {
		name := filepath.Base(words[0])
		if words[0] != exe && words[0] != entry {
			if hookAssignment.MatchString(words[0]) || name == "env" || name == "command" || name == "exec" {
				words = words[1:]
				continue
			}
			if name != "specrune" && name != "specrune.exe" && name != "specrune.js" {
				return ""
			}
		}
		if words[1] != "task" {
			return ""
		}
		switch words[2] {
		case "finish", "archive", "start", "create", "set-status", "rebind", "rename", "set-branch", "set-base-branch":
			if len(words) == 4 && words[3] == "help" {
				return ""
			}
			for _, arg := range words[3:] {
				if arg == "--" {
					break
				}
				if arg == "--help" || arg == "-h" {
					return ""
				}
			}
			return words[2]
		}
		break
	}
	return ""
}

// Inspect literal command positions only. Never expand variables, invoke a
// shell, or treat pasted examples in a here-document as shell commands.
func hookAction(command, exe, entry string) string {
	var words []string
	var word strings.Builder
	var quote byte
	inWord := false
	flush := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'':
			i++
			if i == len(command) {
				return ""
			}
			next := command[i]
			if next == '\n' {
				continue
			}
			if quote == '"' && !strings.ContainsRune("$`\\\"", rune(next)) {
				word.WriteByte('\\')
			}
			word.WriteByte(next)
			inWord = true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '"' || c == '\'':
			inWord, quote = true, c
		case c == '#' && !inWord:
			end := strings.IndexByte(command[i:], '\n')
			if end < 0 {
				return hookDirect(words, exe, entry)
			}
			i += end - 1
		case c == '<' && strings.HasPrefix(command[i:], "<<"):
			flush()
			return hookDirect(words, exe, entry)
		case c == '<' || c == '>':
			// Redirection operators delimit unquoted words even without spaces.
			flush()
			word.WriteByte(c)
			inWord = true
		case c == ' ' || c == '\t' || c == '\r':
			flush()
		case strings.ContainsRune(";&|()\n", rune(c)):
			flush()
			if action := hookDirect(words, exe, entry); action != "" {
				return action
			}
			words = words[:0]
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if quote != 0 {
		return ""
	}
	flush()
	return hookDirect(words, exe, entry)
}

func RunHook(raw []byte, w io.Writer) {
	event := hookObject(raw)
	if str(event["hook_event_name"]) != "PreToolUse" || str(event["tool_name"]) != "Bash" {
		return
	}
	session, cwd := str(event["session_id"]), str(event["cwd"])
	tool, _ := event["tool_input"].(doc)
	command := str(tool["command"])
	if strings.TrimSpace(session) == "" || !filepath.IsAbs(cwd) || command == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	// The npm launcher supplies its invoked path in argv[0]. Only match it
	// literally in the event. Keep using the executable for the status hint.
	action := hookAction(command, exe, os.Args[0])
	if action == "" || !hookActive(cwd, session) {
		return
	}
	helper := "'" + strings.ReplaceAll(exe, "'", "'\"'\"'") + "'"
	reason := fmt.Sprintf("SpecRune Goal is active in this thread. Direct task %s is blocked. "+
		"Check %s goal status --ref <pinned-ref>. Use goal finish or goal archive "+
		"only after the required checks and authorization. Do not change the binding.", action, helper)
	_ = json.NewEncoder(w).Encode(doc{"hookSpecificOutput": doc{
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason,
	}})
}
