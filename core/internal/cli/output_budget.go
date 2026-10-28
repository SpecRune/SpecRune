package cli

// 检索/列表类命令的通用输出预算（PRD R5）。
//
// 背景：命令输出会被宿主逐轮上下文缓存放大，长尾（p90/max）是主要成本。
// 预算只约束**默认的文本展示**：超过 4KB 时把全文落到
// `.specrune/.runtime/reports/`，stdout 只留紧凑摘要与报告路径。
//
// 三条边界：
//   - `--json` 与 `--full` 完全绕过（机器载荷与用户显式要的全文不截断）；
//   - 退出码与输出形态无关：helper 只搬字节，不碰返回的 error；
//   - 不是项目目录时不落盘（不能为一条 mem 检索在任意 cwd 造 `.specrune/`），
//     此时退化为直接输出全文，宁可不省字节也不丢内容。

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"specrune/internal/trellis"
)

// outputBudgetBytes 是文本输出的落盘阈值。
const outputBudgetBytes = 4096

// boundedTextOutput 缓冲 fn 写到 a.Stdout 的文本，超过预算时落盘并打印摘要。
//
// bypass 为真（`--json` / `--full`）时直接执行 fn，输出逐字节走原路径。
// fn 返回的 error 原样上抛——`silentExit` 的退出码语义不受影响。
//
// 缓冲区替换的是 a.Stdout 与 uiOut：样式环境惰性绑定 writer，不清空就会把
// 缓冲前的旧绑定带进来，转义序列直接漏过预算。
func (a *App) boundedTextOutput(root, command, summary string, bypass bool, fn func() error) error {
	if bypass {
		return fn()
	}
	prevOut, prevUI, prevProbe := a.Stdout, a.uiOut, a.uiProbe
	var buf strings.Builder
	// 清空 uiOut 并指定探测流：命令若调用 a.ui()，样式能力在真实 stdout 上判定，
	// 渲染写进缓冲；不调用 a.ui() 的命令（specs/mem/context）完全不做终端探测。
	a.Stdout, a.uiOut, a.uiProbe = &buf, nil, prevOut
	err := fn()
	a.Stdout, a.uiOut, a.uiProbe = prevOut, prevUI, prevProbe

	text := buf.String()
	if len(text) <= outputBudgetBytes {
		_, _ = io.WriteString(prevOut, text)
		return err
	}

	path, werr := writeOutputReport(root, command, text)
	if werr != nil {
		// 落盘失败不吞内容：全文照旧输出，只把失败原因写到 stderr。
		fmt.Fprintf(a.Stderr, "warning: 输出报告落盘失败，已直接输出全文: %v\n", werr)
		_, _ = io.WriteString(prevOut, text)
		return err
	}
	fmt.Fprintln(prevOut, summary)
	fmt.Fprintf(prevOut, "输出 %d 字节，超过 %d 字节预算；完整内容: %s\n",
		len(text), outputBudgetBytes, reportDisplayPath(root, path))
	return err
}

// writeOutputReport 把全文原子写入 `.specrune/.runtime/reports/<command>-<timestamp>.txt`。
//
// 仓库根下没有 `.specrune/` 时返回 errNoReports：调用方据此退化为直接输出。
// 时间戳用 UTC（与快照 id / 会话记录同一时间坐标），同秒重名时追加序号——
// 报告是排障证据，后一次覆盖前一次会让「刚才那份长输出」无声消失。
func writeOutputReport(root, command, text string) (string, error) {
	if info, err := os.Stat(trellis.WorkflowDir(root)); err != nil || !info.IsDir() {
		return "", errNoReports
	}
	dir := trellis.ReportsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stem := reportFileStem(command)
	stamp := time.Now().UTC().Format("20060102T150405Z")
	for i := 0; i < 100; i++ {
		name := stem + "-" + stamp + ".txt"
		if i > 0 {
			name = fmt.Sprintf("%s-%s-%d.txt", stem, stamp, i)
		}
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if err := trellis.WriteFileAtomic(path, []byte(text), 0o644); err != nil {
			return "", err
		}
		return path, nil
	}
	return "", fmt.Errorf("报告文件名冲突过多: %s", stem)
}

// errNoReports 表示当前目录不是 SpecRune 项目，没有可落盘的报告命名空间。
var errNoReports = fmt.Errorf("不是 SpecRune 项目，无法落盘输出报告")

// reportFileStem 把命令名收窄成文件名安全形态：`mem search` → `mem-search`。
func reportFileStem(command string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(command) {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	stem := strings.Trim(b.String(), "-")
	if stem == "" {
		return "output"
	}
	return stem
}

// reportDisplayPath 把报告路径缩成仓库相对形态（斜杠统一），便于直接复制。
func reportDisplayPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
