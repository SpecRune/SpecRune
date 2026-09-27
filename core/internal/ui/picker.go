package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

// ErrCanceled 表示用户在交互组件里主动取消（Esc / q / Ctrl-C / EOF）。
// 各调用点把它翻译成自己的文案——组件不预设取消的语义（init 是「未写入
// 任何文件」，别的调用点可能是「保留现状」）。
var ErrCanceled = errors.New("交互已取消")

// CheckItem 是勾选框的一项：Label 是返回标识，Desc 是说明，On 是初值。
type CheckItem struct {
	Label string
	Desc  string
	On    bool
}

// Checkbox 在 raw 终端里弹一个勾选框，返回被勾选项的 Label（保持 items 顺序）。
//
// 键位（与迁入前逐字一致，§20.2「按键约定不变」）：空格切换光标项、数字
// 1..9 直切对应项、↑↓ 移动、回车确认、Esc/q/Q/Ctrl-C 取消。没有方向键输入的
// 老 Windows 控制台靠数字完成选择。
//
// in 必须是终端文件——非终端的判定与报错文案留在调用方（§20.2 非交互
// stdin 的降级语义由调用方负责）。原地重绘（光标上移 + 清屏）用的是终端
// 能力而非颜色，NO_COLOR 下照常工作。
func (e *Env) Checkbox(in *os.File, header string, items []CheckItem) ([]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return nil, fmt.Errorf("进入 raw 模式失败: %w", err)
	}
	defer func() { _ = term.Restore(int(in.Fd()), state) }()

	cursor := 0
	drawn := 0

	// render 全量重绘：先把上一次画的行原地清掉，再写一遍。终端里看到的
	// 是同一个位置的原地刷新，而不是每次按键刷一屏。着色分层在重绘内做，
	// 降级档（NO_COLOR/能力不足）token 原样返回，行结构不变。
	render := func() {
		if drawn > 0 {
			fmt.Fprintf(e.w, "\x1b[%dA\r\x1b[J", drawn) //nolint:errcheck // 交互重绘失败无补救动作
		}
		var b strings.Builder
		b.WriteString(e.Bold(header) + "\n")
		for i, it := range items {
			cur := "  "
			if i == cursor {
				cur = e.Accent("> ")
			}
			box := e.Muted("[ ]")
			if it.On {
				box = e.Accent("[x]")
			}
			// 补齐在着色前做：着色后的串混入 ANSI，pad 会数错。
			fmt.Fprintf(&b, "%s%s %s %s\n", cur, box, e.Bold(fmt.Sprintf("%-9s", it.Label)), e.Muted(it.Desc))
		}
		fmt.Fprint(e.w, b.String()) //nolint:errcheck // 同上
		drawn = 1 + len(items)
	}
	clearFrame := func() {
		if drawn > 0 {
			fmt.Fprintf(e.w, "\x1b[%dA\r\x1b[J", drawn) //nolint:errcheck
			drawn = 0
		}
	}

	render()
	buf := make([]byte, 16)
	for {
		n, rerr := in.Read(buf)
		if n == 0 || rerr != nil {
			clearFrame()
			return nil, fmt.Errorf("读取勾选输入失败，已取消（未写入任何文件）")
		}
		// 逐字节走完整个缓冲区：管道喂进来的 pty 会把 "1\r" 合并成一次
		// read，只看首字节会把回车吞掉——表现是回车确认没反应、EOF 报错。
		key := buf[:n]
		for i := 0; i < len(key); {
			b := key[i]
			switch {
			case b == 0x1b && i+2 < len(key) && key[i+1] == '[' && (key[i+2] == 'A' || key[i+2] == 'B'):
				if key[i+2] == 'A' && cursor > 0 { // ↑
					cursor--
				}
				if key[i+2] == 'B' && cursor < len(items)-1 { // ↓
					cursor++
				}
				i += 3
				continue
			case b == ' ' || (b >= '1' && b <= '9'):
				// 空格切光标项；数字直接切对应项（并把光标移过去）。
				idx := cursor
				if b != ' ' {
					idx = int(b - '1')
				}
				if idx >= 0 && idx < len(items) {
					cursor = idx
					items[idx].On = !items[idx].On
				}
			case b == '\r' || b == '\n':
				var picked []string
				for _, it := range items {
					if it.On {
						picked = append(picked, it.Label)
					}
				}
				clearFrame()
				return picked, nil
			case b == 0x03 || b == 'q' || b == 'Q':
				clearFrame()
				return nil, ErrCanceled
			case b == 0x1b:
				// 单独的 Esc = 取消；带尾巴的是转义序列，整段跳过——
				// 尤其是修饰过的方向键（Shift+↑ 形如 ESC[1;2A），跳不干净
				// 会让里面的 '1' 落进数字分支误触切换。
				if i+1 == len(key) {
					clearFrame()
					return nil, ErrCanceled
				}
				i += 2 // 跳过 ESC 与紧跟的字节
				if key[i-1] == '[' {
					// CSI：读到终止字节（0x40–0x7E）为止。
					for i < len(key) && (key[i] < 0x40 || key[i] > 0x7e) {
						i++
					}
					if i < len(key) {
						i++
					}
				}
				continue
			}
			i++
		}
		render()
	}
}
