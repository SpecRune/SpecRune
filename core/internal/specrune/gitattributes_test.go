package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRemoveJournalMergeRule 钉已废弃 journal 归并规则的撤除：连同工具注释块
// 一起删、只剩空白则删文件、无文件/无规则空转、保留用户其它规则。
//
// journal 已由 import 迁移为记录、不再追加写入，该规则指向的文件不再产生，
// 故 import/update 都会撤除它（req:engineering#legacy-merge-union-removed）。
func TestRemoveJournalMergeRule(t *testing.T) {
	block := "# SpecRune: append-only developer journals should merge cleanly across\n" +
		"# parallel sessions and worktrees\n" +
		".specrune/workspace/*/journal-*.md merge=union\n"

	t.Run("只含规则块则删文件", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, ".gitattributes"), block)

		rel, err := RemoveJournalMergeRule(dir)
		if err != nil || rel != ".gitattributes" {
			t.Fatalf("rel=%q err=%v", rel, err)
		}
		if _, err := os.Stat(filepath.Join(dir, ".gitattributes")); !os.IsNotExist(err) {
			t.Fatal("只含已废弃规则的 .gitattributes 应被删除")
		}
	})

	t.Run("保留用户其它规则", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, ".gitattributes"), "*.md text\n"+block)

		if rel, err := RemoveJournalMergeRule(dir); err != nil || rel != ".gitattributes" {
			t.Fatalf("rel=%q err=%v", rel, err)
		}
		got, _ := os.ReadFile(filepath.Join(dir, ".gitattributes"))
		if strings.TrimSpace(string(got)) != "*.md text" {
			t.Fatalf("用户其它规则应保留:\n%s", got)
		}
	})

	t.Run("无文件空转", func(t *testing.T) {
		dir := t.TempDir()
		if rel, err := RemoveJournalMergeRule(dir); err != nil || rel != "" {
			t.Fatalf("rel=%q err=%v", rel, err)
		}
	})

	t.Run("无规则空转", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, ".gitattributes"), "*.md text\n")
		if rel, err := RemoveJournalMergeRule(dir); err != nil || rel != "" {
			t.Fatalf("rel=%q err=%v", rel, err)
		}
	})
}
