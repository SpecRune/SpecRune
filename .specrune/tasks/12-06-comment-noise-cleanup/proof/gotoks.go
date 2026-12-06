// gotoks 从 stdin 读 Go 源码，输出一行 JSON：
//
//	gotoks           → [["package","package"],["IDENT","main"],…]   注释以外的 token 序列
//	gotoks comments  → [{"start":1,"end":3,"text":"// …"},…]        注释及其起止行
//
// 扫描出错时退出码 3，stderr 给出错位置。
package main

import (
	"encoding/json"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"os"
)

type comment struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

func main() {
	src, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read stdin:", err)
		os.Exit(2)
	}
	wantComments := len(os.Args) > 1 && os.Args[1] == "comments"

	fset := token.NewFileSet()
	file := fset.AddFile("src.go", -1, len(src))
	var s scanner.Scanner
	var scanErrs []string
	s.Init(file, src, func(pos token.Position, msg string) {
		scanErrs = append(scanErrs, pos.String()+": "+msg)
	}, scanner.ScanComments)

	comments := []comment{}
	toks := [][2]string{}
	for {
		pos, tk, lit := s.Scan()
		if tk == token.EOF {
			break
		}
		if tk == token.COMMENT {
			if wantComments {
				comments = append(comments, comment{
					Start: file.Line(pos),
					End:   file.Line(pos + token.Pos(len(lit)) - 1),
					Text:  lit,
				})
			}
			continue
		}
		toks = append(toks, [2]string{tk.String(), lit})
	}
	if len(scanErrs) > 0 {
		fmt.Fprintln(os.Stderr, "scan errors:")
		for _, e := range scanErrs {
			fmt.Fprintln(os.Stderr, e)
		}
		os.Exit(3)
	}

	enc := json.NewEncoder(os.Stdout)
	if wantComments {
		err = enc.Encode(comments)
	} else {
		err = enc.Encode(toks)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode:", err)
		os.Exit(2)
	}
}
