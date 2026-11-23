package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 锁住 `specs --check` 的 CLI 契约（req:consistency#check-command-surface）：
//
//	悬空引用 → 退出码 1，正文按「路径:行号 [类型] 引用」逐行输出；
//	干净 → 退出码 0，输出「校验通过」；
//	--json → 单行 JSON，problems 键恒在。
//
// 消费方是 CI 闸门与 finish 阶段自检，退出码漂移等于闸门失效。
func TestSpecsCheckReportsDanglingWithExitOne(t *testing.T) {
	root, app := initProject(t)
	// init 脚手架的模板规格不保证零悬空，清掉换成已知内容的夹具
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeFile := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(".specrune/spec/backend/index.md", "# Backend\n\n## Guidelines Index\n\n"+
		"| 文件 | 覆盖 |\n|------|------|\n| [err](./err.md) | 错误 |\n")
	writeFile(".specrune/spec/backend/err.md", "# 错误\n\n见 `ipc/frame.go`；依据 req:architecture#architecture 与 req:scope#milestones。\n")
	writeFile("core/ipc/frame.go", "package ipc\n")
	writeFile(".specrune/spec/architecture.md", "# 行为权威\n\n## 系统架构 {#architecture}\n")
	writeFile(".specrune/spec/scope.md", "# 行为权威\n\n## 其他 {#other}\n")

	var out strings.Builder
	app.Stdout = &out
	err := app.cmdSpecs([]string{"--check", "--json"})
	var se *silentExit
	if !errors.As(err, &se) || se.code != 1 {
		t.Fatalf("悬空引用应返回 silentExit(1)，实际 %v", err)
	}
	raw := strings.TrimSpace(out.String())
	var parsed struct {
		Problems []struct {
			SpecPath string `json:"specPath"`
			Kind     string `json:"kind"`
			Ref      string `json:"ref"`
		} `json:"problems"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("--json 应输出单行 JSON: %v\n%s", err, raw)
	}
	if len(parsed.Problems) != 1 || parsed.Problems[0].Kind != "anchor-ref" || parsed.Problems[0].Ref != "req:scope#milestones" {
		t.Fatalf("应只报 req:scope#milestones 悬空（ipc/frame.go 可解析），实际: %+v", parsed.Problems)
	}

	// 补上 req:scope#milestones 的缺失后重跑：干净路径退出码 0
	writeFile(".specrune/spec/scope.md", "# 行为权威\n\n## 其他 {#other}\n\n## 里程碑 {#milestones}\n")
	out.Reset()
	app.Stdout = &out
	if err := app.cmdSpecs([]string{"--check", "--json"}); err != nil {
		t.Fatalf("干净夹具不应报错: %v", err)
	}
	if !strings.Contains(out.String(), `"problems":[]`) && !strings.Contains(out.String(), `"problems": []`) {
		t.Fatalf("干净夹具 problems 应为空数组: %s", out.String())
	}

	// 文本模式给出一行式结论
	out.Reset()
	app.Stdout = &out
	if err := app.cmdSpecs([]string{"--check"}); err != nil {
		t.Fatalf("文本模式不应报错: %v", err)
	}
	if !strings.Contains(out.String(), "校验通过") {
		t.Fatalf("文本模式应输出校验通过: %s", out.String())
	}
}

// 断言判假在两条通道上得到**同一个答案**（req:task-validate-contract#house-rule-exit-code +
// req:spec-assertion#spec-assertion-reporting）：
//
//  1. 退出码：文本与 --json 都是 1。--json 只换载荷编码、不换判定内容——判假
//     在 --json 下返回 0 的话，CI 走 --json 就是绿灯，而矛盾的那条通道没有报错
//     会提醒任何人。
//  2. 汇总三分类：断言判假必须落在「真错误」桶并单独报出条数，绝不能被算进
//     「文档示例」——那个桶的语义是「解析不出是应该的」，断言判假是**判定为假**。
//
// 夹具刻意同时放一条 path-example 与一条判假断言：两条都出现时，三分类的三个数
// 才对得上（真错误 1 / 断言判假 1 / 文档示例 1）。只放判假断言的话，「文档示例」
// 恒为 0，减法与计数两条路线给出同一个数，判据就退化成摆设。
func TestSpecsCheckAssertionRefutedSameExitCodeInBothModes(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeFile := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 一条文档示例（归档占位）：它证明「文档示例」桶是独立的一类，不是残差。
	writeFile(".specrune/spec/backend/index.md", "# Backend\n\n## Guidelines Index\n\n"+
		"| 文件 | 覆盖 |\n|------|------|\n| [disk](./disk-format.md) | 磁盘 |\n")
	writeFile(".specrune/spec/backend/disk-format.md", "# 磁盘\n\n归档落在 `archive/<YYYY-MM>/`。\n")
	// 一条判假断言：目标里只有 1 处，断言写 2。
	writeFile(".specrune/spec/scope.md",
		"# 行为权威\n\n## 契约 {#contract}\n\n```assert\nhas-count core/a.go {task} 2\n```\n")
	writeFile("core/a.go", "package a\n\n// {task}\n")

	// 文本模式
	var out strings.Builder
	app.Stdout = &out
	err := app.cmdSpecs([]string{"--check"})
	var se *silentExit
	if !errors.As(err, &se) || se.code != 1 {
		t.Fatalf("断言判假在文本模式应返回 silentExit(1)，实际 %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "[assertion]") || !strings.Contains(text, "core/a.go") {
		t.Fatalf("断言判假必须逐条出现在输出里: %s", text)
	}
	for _, want := range []string{"真错误 1", "断言判假 1", "文档示例 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("汇总行缺 %q（判假落进「文档示例」桶即标签说谎）: %s", want, text)
		}
	}

	// --json 模式：退出码必须与文本模式**一致**（house rule），且总数可读（R1.2）。
	out.Reset()
	app.Stdout = &out
	err = app.cmdSpecs([]string{"--check", "--json"})
	if !errors.As(err, &se) || se.code != 1 {
		t.Fatalf("断言判假在 --json 下也必须 silentExit(1)，实际 %v", err)
	}
	var parsed struct {
		Problems []struct {
			Kind string `json:"kind"`
			Ref  string `json:"ref"`
		} `json:"problems"`
		AssertionCount int `json:"assertionCount"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out.String())), &parsed); err != nil {
		t.Fatalf("--json 应输出单行 JSON: %v\n%s", err, out.String())
	}
	if parsed.AssertionCount != 1 {
		t.Errorf("assertionCount 应为 1（审计「断言被批量删除」的分母），实际 %d", parsed.AssertionCount)
	}
	var sawAssertion bool
	for _, p := range parsed.Problems {
		if p.Kind == "assertion" && p.Ref == "core/a.go" {
			sawAssertion = true
		}
	}
	if !sawAssertion {
		t.Errorf("--json 的 problems 里应有 kind=assertion 的条目: %+v", parsed.Problems)
	}
}

// req:consistency#example-classification-exit-code 的退出码契约：真错误计入退出码，
// 文档示例只报计数、不逐条刷屏（`--verbose` 仍是审计通道——「已分类」不能退化成
// 「已隐藏」）。判据「默认输出含计数且不含示例行 + `--verbose` 含示例行 + 退出码 0」
// 缺一不可。
func TestSpecsCheckExamplesStayVisibleViaVerbose(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, ".specrune", "spec", "backend")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, body string) {
		fp := filepath.Join(p, rel)
		if err := os.WriteFile(fp, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.md", "# Backend\n\n## Guidelines Index\n\n| 文件 | 覆盖 |\n|------|------|\n"+
		"| [disk](./disk-format.md) | 磁盘 |\n")
	// 一条示例（归档占位）+ 一条真错误（指向不存在的文件）
	write("disk-format.md", "# 磁盘\n\n归档落在 `archive/<YYYY-MM>/`；缺失的是 `core/nope.go`。\n")

	var out strings.Builder
	app.Stdout = &out

	// 真错误在 → 退出码 1；默认只列真错误，示例只出现在汇总计数里
	err := app.cmdSpecs([]string{"--check"})
	var se *silentExit
	if !errors.As(err, &se) || se.code != 1 {
		t.Fatalf("存在真错误时应返回 silentExit(1)，实际 %v", err)
	}
	text := out.String()
	if strings.Contains(text, "path-example") || strings.Contains(text, "archive/<YYYY-MM>/") {
		t.Fatalf("默认输出不应逐条列出文档示例: %s", text)
	}
	if !strings.Contains(text, "文档示例 1") || !strings.Contains(text, "--verbose") {
		t.Fatalf("默认输出须在汇总里报出示例条数与 --verbose 提示: %s", text)
	}
	if !strings.Contains(text, "path-ref") || !strings.Contains(text, "core/nope.go") {
		t.Fatalf("真错误必须照常报出: %s", text)
	}

	// --verbose 保留全量：示例与真错误都在
	out.Reset()
	app.Stdout = &out
	err = app.cmdSpecs([]string{"--check", "--verbose"})
	if !errors.As(err, &se) || se.code != 1 {
		t.Fatalf("--verbose 下真错误仍应返回 silentExit(1)，实际 %v", err)
	}
	text = out.String()
	if !strings.Contains(text, "path-example") || !strings.Contains(text, "archive/<YYYY-MM>/") {
		t.Fatalf("--verbose 必须逐条列出示例: %s", text)
	}

	// 补上真错误 → 只剩示例 → 退出码 0；默认只报计数，--verbose 仍可审计
	if err := os.MkdirAll(filepath.Join(root, "core"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "core", "nope.go"), []byte("package core\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	app.Stdout = &out
	if err := app.cmdSpecs([]string{"--check"}); err != nil {
		t.Fatalf("只剩示例时不应报错（退出码须为 0）: %v", err)
	}
	text = out.String()
	if strings.Contains(text, "archive/<YYYY-MM>/") {
		t.Fatalf("只剩示例时默认输出不应逐条列出: %s", text)
	}
	if !strings.Contains(text, "文档示例 1") || !strings.Contains(text, "校验通过") {
		t.Fatalf("只剩示例时应给出通过结论与示例计数: %s", text)
	}
	if strings.Contains(text, "path-ref") {
		t.Fatalf("真错误已修好，不应再有 path-ref: %s", text)
	}
	out.Reset()
	app.Stdout = &out
	if err := app.cmdSpecs([]string{"--check", "--verbose"}); err != nil {
		t.Fatalf("--verbose 下只剩示例也不应报错: %v", err)
	}
	if !strings.Contains(out.String(), "archive/<YYYY-MM>/") {
		t.Fatalf("退出码转绿后示例仍须可审计（--verbose）: %s", out.String())
	}
}

// 默认输出必须紧凑：文档示例再多也只占一行计数，否则逐轮注入的成本随规格树线性上涨。
// 300 B 是「通过结论 + 示例计数 + 体积基线」三条短行加上余量的上限；
// `--verbose` 则必须逐条恢复，证明省略的是展示而不是数据。
func TestSpecsCheckDefaultOutputIsCompact(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, ".specrune", "spec", "backend")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "index.md"), []byte("# Backend\n\n## Guidelines Index\n\n"+
		"| 文件 | 覆盖 |\n|------|------|\n| [disk](./disk-format.md) | 磁盘 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 只有示例，没有真错误：干净态的常见形态。
	if err := os.WriteFile(filepath.Join(p, "disk-format.md"), []byte(
		"# 磁盘\n\n归档落在 `archive/<YYYY-MM>/`；机器本地 `~/.local/share/specrune`。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdSpecs([]string{"--check"}); err != nil {
		t.Fatalf("只剩示例时退出码应为 0: %v", err)
	}
	def := out.String()
	if len(def) > 300 {
		t.Fatalf("默认输出应 <=300 B，实际 %d B:\n%s", len(def), def)
	}
	if !strings.Contains(def, "文档示例 2") {
		t.Fatalf("默认输出须报示例计数: %s", def)
	}
	if !strings.Contains(def, "--verbose") {
		t.Fatalf("默认输出须提示 --verbose: %s", def)
	}
	if !strings.Contains(def, "spec 体积") {
		t.Fatalf("默认输出须保留体积基线: %s", def)
	}
	if strings.Contains(def, "archive/<YYYY-MM>/") || strings.Contains(def, "~/.local/share/specrune") {
		t.Fatalf("默认输出不应逐条列出示例: %s", def)
	}

	out.Reset()
	app.Stdout = &out
	if err := app.cmdSpecs([]string{"--check", "--verbose"}); err != nil {
		t.Fatalf("--verbose 下只剩示例时退出码应为 0: %v", err)
	}
	verbose := out.String()
	for _, want := range []string{"archive/<YYYY-MM>/", "~/.local/share/specrune", "path-example", "文档示例 2"} {
		if !strings.Contains(verbose, want) {
			t.Errorf("--verbose 输出缺 %q: %s", want, verbose)
		}
	}
}
