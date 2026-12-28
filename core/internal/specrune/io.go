package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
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
// 分界是按「谁写的」划的，因为上游的历史实现由两个运行时分别产出这两组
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

// WriteFileAtomic 以「临时文件 + 原子替换」的方式原子写入。
//
// 上游把这条写进了 filesystem-safety 规范：它跑在真实 git 仓库里，
// 一次截断的写入就是用户数据丢失，不是转瞬即逝的 bug。
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	return writeFileAtomic(path, data, perm, true)
}

// 只有可丢弃的回执窗口可以不等待设备刷盘。两条路径共享关闭、清理
// 和同目录原子替换，读者即使在写入过程中也只会读到完整文件。
func writeFileAtomic(path string, data []byte, perm os.FileMode, syncData bool) error {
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
	if syncData {
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			cleanup()
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		cleanup()
		return err
	}
	// 用 os.Rename 覆盖目标，**不再「先删目标再改名」**。
	//
	// os.Rename 在两个平台上都是替换语义（Unix 的 rename(2)；Windows 的
	// syscall.Rename 就是 MoveFileEx(..., MOVEFILE_REPLACE_EXISTING)，覆盖已存在
	// 目标返回 nil），所以「目标已存在」不需要任何删除动作。旧实现以为 Windows
	// 上 rename 到已存在文件会失败而先 os.Remove(path)：首次 rename 失败的常见
	// 原因（目标被占用、权限不足、跨卷）恰恰说明目标存在且可能完好，无条件删除
	// + 二次失败就把完好内容永久销毁——与该函数自己声明的「一次截断的写入就是
	// 用户数据丢失」直接矛盾。替换失败只清临时文件，原文件分毫未动。
	//
	// 不自己拼 windows.MoveFileEx：os.Rename 自带 Go 的 `\\?\` 长路径处理，裸
	// MoveFileEx 反而会让 >MAX_PATH 的路径从可用变失败。
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("原子写入失败 %s: %w", path, err)
	}
	return nil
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

// DatePrefix 返回任务目录的日期前缀（MM-DD）。
func DatePrefix() string { return time.Now().Format("01-02") }

// ArchiveMonth 返回归档月份目录名（YYYY-MM）。
func ArchiveMonth() string { return time.Now().Format("2006-01") }

// Today 返回 YYYY-MM-DD。
func Today() string { return time.Now().Format("2006-01-02") }

// DefaultPRDContent 返回新建任务 prd.md 的章节骨架。
//
// 章节集以 brainstorm skill 的 Artifact rules 为唯一权威（req:task-workflow#prd-skeleton-alignment）：它声明
// prd.md 含 goal and value / confirmed facts / requirements / checkable acceptance
// criteria / out of scope / blocking open questions。骨架必须与之一致——否则每份
// 新 prd.md 都会在 Phase 1 被重排格式，这正是此前那个版本的问题：它多出一个
// `## Notes`（内容是给作者的写作说明）又缺三个章节。三处（骨架 / workflow §1.1 /
// skill）现由 prdskeleton_test.go 钉在一起。
//
// 不再声称与上游逐字一致：需求规格 §1.2 是 clean-room，不复制上游模板内容。
//
// 换行走宿主语义（Windows 上 CRLF），与 task.json 同组，见本文件头注。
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

## Confirmed Facts

- TBD

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Out of Scope

- TBD

## Open Questions

- TBD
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
