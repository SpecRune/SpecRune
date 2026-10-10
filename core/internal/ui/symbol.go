package ui

// 符号系统：unicode 安全集 + ASCII 回退（design.md §2）。
//
// 表是唯一事实来源：新增符号在这里加一行，两列都必须非空——
// 回退表完整性由 TestSymbolTableCompleteness 锁死。

// Symbol 标识一个语义符号。
type Symbol int

const (
	SymOK       Symbol = iota // 成功/完成 ✓  +  反馈行、completed
	SymErr                    // 错误     ✗  x  错误行
	SymCurrent                // 选中/当前 >  >  光标、活跃任务指示
	SymRunning                // 进行中   ●  *  in_progress 状态点
	SymPlanning               // 规划中   ○  o  planning 状态点
	SymCellDone               // 阵列完成 ■  #  进度阵列已刻度
	SymCellTodo               // 阵列待办 □  -  进度阵列空刻度
)

// symbolTable 的下标即 Symbol 值；两列一一对应，禁止留空。
var symbolTable = [...]struct{ uni, ascii string }{
	{"✓", "+"},
	{"✗", "x"},
	{">", ">"},
	{"●", "*"},
	{"○", "o"},
	{"■", "#"},
	{"□", "-"},
}

// Sym 返回当前符号集下的符号字面量。零 ANSI 档不影响符号选择：
// NO_COLOR 下层级由符号形状承载（req:cli-contract#cli-interaction-style），非 TTY 才退到 ASCII 列。
func (e *Env) Sym(s Symbol) string {
	if s < 0 || int(s) >= len(symbolTable) {
		return ""
	}
	if e.unicode {
		return symbolTable[s].uni
	}
	return symbolTable[s].ascii
}
