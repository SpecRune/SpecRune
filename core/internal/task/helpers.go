package task

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"specrune/internal/disk"
)

// BlankChars 是判定 title / description 是否为空时要剔除的字符集合。
//
// 取 Python str.strip() 与 ECMAScript String.trim() 的并集：Python 剥 U+0085/U+001C-U+001F
// 而 JS 不剥，JS 剥 U+FEFF 而 Python 不剥；取并集才能保证在这里被接受的字符串不会被
// 另一侧 trim 成空标题。
const BlankChars = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680" +
	"\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
	"\u2028\u2029\u202f\u205f\u3000\ufeff"

// StripBlank 剥离首尾的空白类字符。
func StripBlank(v string) string { return strings.Trim(v, BlankChars) }

// PyBlankChars 是 Python str.strip() 会剥离的字符集合，唯一差别是不含 U+FEFF。
// 需要与 Python 产物逐字节比对的地方（workflow.md 章节切分）必须用这一份。
const PyBlankChars = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680" +
	"\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
	"\u2028\u2029\u202f\u205f\u3000"

// SubagentConfigDirs 是「会消费 jsonl 清单」的平台配置目录。不在此列的平台
// （Kilo / Antigravity）通过 skill 加载规范。
//
// 判据只看目录存在，不看 dispatch 配置：`.codex` 在 inline 模式下仍由主会话
// 按 manifest 规划上下文，任务创建时照常生成 implement.jsonl / check.jsonl。
var SubagentConfigDirs = []string{
	".codex", // Codex
	".cursor",
	".kiro",
	".gemini",
	".opencode",
	".qoder",
	".codebuddy",
	".factory", // Factory Droid
	".github/copilot",
	".pi",        // Pi Agent
	".trae",      // Trae IDE
	".omp",       // Oh My Pi
	".kimi-code", // Kimi Code
}

// HasSubagentPlatform 判断仓库是否配置了子代理平台。
//
// dispatch.mode 不影响本判定：inline 只是不派子代理，jsonl 清单仍是规划与
// 交接的载体。
func HasSubagentPlatform(repoRoot string) bool {
	for _, d := range SubagentConfigDirs {
		if info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(d))); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

var taskDirNameRe = regexp.MustCompile(`^(\d{2})-(\d{2})-(.+)$`)

// CuratedEntryCount 统计 jsonl 清单里的真实条目数。第二个返回值表示文件是否存在：
// create 只在子代理平台上播种清单，文件不存在意味着没有子代理会读它，调用方不应据此拦人。
func CuratedEntryCount(path string) (count int, exists bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0, false
	}
	rows, err := ReadContextFile(path)
	if err != nil {
		return 0, true
	}
	return len(RealEntries(rows)), true
}

// normalizeTaskRefs 去空白、去空项、去重，保持首次出现顺序。
//
// 依赖表是集合语义：同一项写两遍不表达任何额外含义，而去重让「依赖是否满足」的
// 判定与展示都不必处理重复。
func normalizeTaskRefs(refs []string) []string {
	out := make([]string, 0, len(refs))
	seen := map[string]bool{}
	for _, r := range refs {
		r = strings.TrimSpace(r)
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// RefsToAny 把字符串引用列表转成 task.json 里的 []any 形态。
func RefsToAny(refs []string) []any {
	out := make([]any, 0, len(refs))
	for _, r := range refs {
		out = append(out, r)
	}
	return out
}

func nilIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func priorityOrDefault(p string) string {
	p = strings.TrimSpace(p)
	switch p {
	case "P0", "P1", "P2", "P3":
		return p
	case "":
		return "P2"
	default:
		return p
	}
}

func toAnyMap(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func parseIntSafe(s string) (int, bool) {
	n := 0
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}

// ensureChildrenList 返回任务的 children 列表，并在它不是列表时就地修复。
//
// `map[key]` 只在该键**缺失**时给出零值；一个携带 `"children": null` 的
// task.json（旧格式，或手工编辑过）会给出 nil，而下面每个调用方都把它
// 当列表用。在 create 里，那会发生在新的 task.json 已经写完之后，
// 留下一个父任务并不引用的任务。
func ensureChildrenList(data map[string]any) []any {
	children, ok := data["children"].([]any)
	if !ok {
		children = []any{}
		data["children"] = children
	}
	return children
}

func findArchivedByName(tasksDir, dirName string) string {
	archiveDir := filepath.Join(tasksDir, disk.DirArchive)
	months, err := os.ReadDir(archiveDir)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(months))
	for _, m := range months {
		if m.IsDir() {
			names = append(names, m.Name())
		}
	}
	sort.Strings(names)
	for _, month := range names {
		candidate := filepath.Join(archiveDir, month, dirName)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

// truncateRunes 按 rune 截断，超长补省略号。按 rune 不按字节：字节切片会把 UTF-8 汉字切成
// 乱码，而标题与任务名多是中文。
func truncateRunes(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return strings.TrimRight(string(r[:limit]), " ") + "…"
}

// repoFileExists 判断路径存在且非目录：相对路径按仓库根解析，绝对路径按原样。
func repoFileExists(repoRoot, p string) bool {
	if filepath.IsAbs(p) {
		return disk.FileExists(p)
	}
	return disk.FileExists(filepath.Join(repoRoot, p))
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ToStringSlice 把 task.json 里的列表字段转成字符串切片，非字符串项丢弃。
func ToStringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		if ss, ok := v.([]string); ok {
			return ss
		}
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
