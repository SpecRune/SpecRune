package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// specs 的厚度列是「标题多、内容薄」的唯一发现手段（R4）。它**不是闸门**：
// 既不进 --check，也不该改变退出码。本文件同时钉住这两件事——只要有人把它挪进
// 退出码判定，第二条测试就会红。

func writeSpecFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// thinSpec 是「每节一句话」的空壳：5 个标题、5 行正文，厚度 1 行/标题。
const thinSpec = `# 空壳

## 甲
一句。

## 乙
一句。

## 丙
一句。

## 丁
一句。

## 戊
一句。
`

// thickSpec 是同标题数但每节有实质内容：厚度远高于阈值。
const thickSpec = `# 厚文件

## 甲
规则一。
规则二。
规则三。
规则四。
规则五。

## 乙
规则一。
规则二。
规则三。
规则四。
规则五。
`

func TestSpecsPrintsDensityColumn(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/backend/thick.md", thickSpec)

	if err := app.cmdSpecs([]string{"--verbose"}); err != nil {
		t.Fatalf("specs 失败: %v", err)
	}
	out := app.Stdout.(*strings.Builder).String()

	// 厚度列形如正文行/标题数；10 行正文、2 个标题。
	if !strings.Contains(out, "10/2") {
		t.Errorf("输出缺厚度列 10/2：\n%s", out)
	}
	if strings.Contains(out, "标题多于内容") {
		t.Errorf("厚文件不应触发薄提示：\n%s", out)
	}
}

func TestSpecsFlagsThinFileWithoutChangingExitCode(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/backend/thin.md", thinSpec)

	if err := app.cmdSpecs([]string{"--verbose"}); err != nil {
		t.Fatalf("薄文件不得让 specs 失败（不是闸门）: %v", err)
	}
	out := app.Stdout.(*strings.Builder).String()
	if !strings.Contains(out, "标题多于内容") {
		t.Errorf("空壳文件应触发薄提示：\n%s", out)
	}
}

// 少于 3 个标题的短文件不判——一两个小节的裁决记录本来就该短，判它只制造噪音。
func TestSpecsDensityIgnoresTinyFiles(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/backend/tiny.md",
		"# 小文件\n\n## 甲\n一句。\n")

	if err := app.cmdSpecs([]string{"--verbose"}); err != nil {
		t.Fatalf("specs 失败: %v", err)
	}
	out := app.Stdout.(*strings.Builder).String()
	if strings.Contains(out, "标题多于内容") {
		t.Errorf("两个标题以内的文件不该被判薄：\n%s", out)
	}
}

func TestSpecsJSONCarriesDensity(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/backend/thick.md", thickSpec)

	if err := app.cmdSpecs([]string{"--json"}); err != nil {
		t.Fatalf("specs --json 失败: %v", err)
	}
	var got struct {
		Entries []struct {
			Path      string `json:"path"`
			BodyLines int    `json:"bodyLines"`
			Headings  int    `json:"headings"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(app.Stdout.(*strings.Builder).String()), &got); err != nil {
		t.Fatalf("输出不是合法 JSON: %v", err)
	}
	if len(got.Entries) != 1 {
		t.Fatalf("条目数 = %d，期望 1", len(got.Entries))
	}
	if got.Entries[0].BodyLines != 10 || got.Entries[0].Headings != 2 {
		t.Errorf("厚度字段 = %d/%d，期望 10/2", got.Entries[0].BodyLines, got.Entries[0].Headings)
	}
}
