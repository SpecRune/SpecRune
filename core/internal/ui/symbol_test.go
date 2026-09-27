package ui

import (
	"strings"
	"testing"
)

// TestSymbolTableCompleteness：回退表完整性——每个符号的 unicode 与
// ASCII 两列都必须非空；ASCII 列必须是纯 ASCII 字节（老 conhost 的
// 硬边界，混进多字节字符回退就失效了）。
func TestSymbolTableCompleteness(t *testing.T) {
	for s, row := range symbolTable {
		if row.uni == "" {
			t.Errorf("符号 %d 的 unicode 列为空（回退表有洞）", s)
		}
		if row.ascii == "" {
			t.Errorf("符号 %d 的 ASCII 列为空（回退表有洞）", s)
		}
		if strings.ContainsFunc(row.ascii, func(r rune) bool { return r > 0x7f }) {
			t.Errorf("符号 %d 的 ASCII 列混入非 ASCII 字节: %q", s, row.ascii)
		}
	}
	if len(symbolTable) != int(SymCellTodo)+1 {
		t.Fatalf("符号表与 Symbol 常量数不一致: %d vs %d", len(symbolTable), SymCellTodo+1)
	}
}

// TestSymFallbackSelection：unicode 档取 unicode 列，ASCII 档取 ASCII 列；
// 越界访问安全返回空串。
func TestSymFallbackSelection(t *testing.T) {
	uni := NewEnvWith(nil, true, true, true)
	ascii := NewEnvWith(nil, true, false, true)
	for s, row := range symbolTable {
		if got := uni.Sym(Symbol(s)); got != row.uni {
			t.Errorf("Sym(%d) unicode 档 = %q, want %q", s, got, row.uni)
		}
		if got := ascii.Sym(Symbol(s)); got != row.ascii {
			t.Errorf("Sym(%d) ASCII 档 = %q, want %q", s, got, row.ascii)
		}
	}
	if got := uni.Sym(Symbol(99)); got != "" {
		t.Errorf("越界符号应返回空串, got %q", got)
	}
}
