package trellis

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"specrune/internal/jscompat"
)

// 这棵目录树里有两个写入器，换行行为不同。这不是风格差异，而是必须保留的
// 磁盘格式契约：
//
//   - **宿主换行**（`HostLinesep`）：内容里的 `\n` 在 Windows 上翻译成 CRLF。
//     task.json / prd.md / *.jsonl / workspace index / journal / session json /
//     .developer 走这条。
//   - **字面 LF**：字符串按字面写出，任何平台上都是 `\n`。workflow.md /
//     config.yaml / .gitignore / .gitattributes / spec / 平台目录走这条。
//
// 分界是按「谁写的」划的，因为 Trellis 的历史实现由两个运行时分别产出这两组
// 文件，而它们对换行的处理不同。SpecRune 不引入那个运行时，但必须写出同样的
// 字节：老仓库里已经有成千上万份这些文件，格式不一致意味着切换工具时整篇重写，
// git diff 从「改了几行」变成「整个文件都变了」。上游自己被这件事咬过一次——
// 他们的 `.gitattributes` 里就记着一次 2159 行的噪音 diff，起因只是换行符。

// HostLinesep 返回宿主平台的换行符，模拟文本模式写入的行终止符翻译。
func HostLinesep() string {
	if runtime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
}

// HostNewlineText 把内容里的换行翻译成宿主换行符。
//
// 先把已有的 `\r\n` 归一成 `\n` 再翻译，否则在 Windows 上重复处理同一份
// 内容会累积出 `\r\r\n`。
func HostNewlineText(s string) string {
	sep := HostLinesep()
	if sep == "\n" {
		return strings.ReplaceAll(s, "\r\n", "\n")
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", sep)
}

// WriteTextHostNewline 以宿主换行语义原子写入文本。
//
// 凡是要与历史文件保持逐字节一致的都走它；不要直接调 WriteFileAtomic——
// 后者按字面写字节，是另一组文件的语义。
func WriteTextHostNewline(path, text string, perm os.FileMode) error {
	return WriteFileAtomic(path, []byte(HostNewlineText(text)), perm)
}

// WriteFileAtomic 以「临时文件 + rename」的方式原子写入。
//
// 上游把这条写进了 filesystem-safety 规范：Trellis 跑在真实 git 仓库里，
// 一次截断的写入就是用户数据丢失，不是转瞬即逝的 bug。
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		cleanup()
		return err
	}
	// Windows 上 rename 到已存在的文件会失败，所以先删目标。
	// 这一步让「原子」打了折：窗口极短，且是本项目唯一可行的写法。
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(path)
		if err2 := os.Rename(tmpName, path); err2 != nil {
			cleanup()
			return fmt.Errorf("原子写入失败 %s: %w", path, err2)
		}
	}
	return nil
}

// WriteJSONAtomic 以原子方式写入 JSON。
func WriteJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return WriteFileAtomic(path, data, 0o644)
}

// ReadJSONMap 读取 JSON 对象，保留未知字段。
//
// 上游明确要求：写回时必须使用原始 dict，否则会丢掉未知字段。
// 因此本函数返回 map[string]any 而不是结构化类型。
func ReadJSONMap(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%s 不是合法 JSON: %w", path, err)
	}
	return out, nil
}

// Slugify 把标题转成 slug（仅对 ASCII 生效，非 ASCII 会被压成连字符）。
//
// 中文标题会得到空串——这与上游一致，调用方必须提供 -slug 或
// 用日期前缀兜底。
//
// 大小写走 jscompat.LowerCase（完整映射）而非 strings.ToLower（简单映射），
// 因为 slug 是磁盘格式的一部分，读不懂上游写下的目录名就等于读不懂老仓库
// （需求规格 §28）。可观测的分叉只在 U+0130 这类「完整映射展开成多码点」的
// 字符上：`İstanbul 功能` 用简单映射得 `istanbul`，用完整映射得 `i-stanbul`
// ——与上游一致。同族的 SlugifyDeveloperName 早就是完整映射，这里是同一条
// 纪律的另一半，不跟着走就会出现「开发者名对、任务名不对」的分裂。
func Slugify(title string) string {
	var b strings.Builder
	for _, r := range jscompat.LowerCase(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := b.String()
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	return strings.Trim(out, "-")
}

// DatePrefix 返回任务目录的日期前缀（MM-DD）。
func DatePrefix() string { return time.Now().Format("01-02") }

// ArchiveMonth 返回归档月份目录名（YYYY-MM）。
func ArchiveMonth() string { return time.Now().Format("2006-01") }

// Today 返回 YYYY-MM-DD。
func Today() string { return time.Now().Format("2006-01-02") }

// DefaultPRDContent 返回与上游逐字一致的新建任务 prd.md 骨架。
//
// 逐字对齐很重要：用户拿同一套模板去对比两个工具的输出时，
// 差异应当只出现在功能上，不出现在模板文案上。
func DefaultPRDContent(title, description string) string {
	goal := strings.TrimSpace(description)
	if goal == "" {
		goal = "TBD."
	}
	heading := strings.TrimSpace(title)
	if heading == "" {
		heading = "Untitled task"
	}
	return fmt.Sprintf(`# %s

## Goal

%s

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Notes

- Keep `+"`prd.md`"+` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `+"`design.md`"+` for technical design and `+"`implement.md`"+` for execution planning before `+"`specrune task start`"+`.
`, heading, goal)
}

// EnsureSpecruneDirs 建立自有命名空间目录。
func EnsureSpecruneDirs(repoRoot string) error {
	for _, d := range []string{
		SpecruneDir(repoRoot),
		filepath.Join(SpecruneDir(repoRoot), DirSnapshots),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
