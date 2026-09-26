package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 锁住 `specs --check` 的 CLI 契约（§12.2）：
//
//	悬空引用 → 退出码 1，正文按「路径:行号 [类型] 引用」逐行输出；
//	干净 → 退出码 0，输出「校验通过」；
//	--json → 单行 JSON，problems 键恒在。
//
// 消费方是 CI 闸门与 finish 阶段自检，退出码漂移等于闸门失效。
func TestSpecsCheckReportsDanglingWithExitOne(t *testing.T) {
	root, app := initProject(t)
	// init 脚手架的模板规格不保证零悬空，清掉换成已知内容的夹具
	if err := os.RemoveAll(filepath.Join(root, ".trellis", "spec")); err != nil {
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
	writeFile(".trellis/spec/backend/index.md", "# Backend\n\n## Guidelines Index\n\n"+
		"| 文件 | 覆盖 |\n|------|------|\n| [err](./err.md) | 错误 |\n")
	writeFile(".trellis/spec/backend/err.md", "# 错误\n\n见 `ipc/frame.go`；依据 §3 与 §9。\n")
	writeFile("core/ipc/frame.go", "package ipc\n")
	writeFile("docs/需求规格.md", "# 规格\n\n## 3. 系统架构\n")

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
	if len(parsed.Problems) != 1 || parsed.Problems[0].Kind != "section-ref" || parsed.Problems[0].Ref != "§9" {
		t.Fatalf("应只报 §9 悬空（ipc/frame.go 可解析），实际: %+v", parsed.Problems)
	}

	// 补上 §3 → §9 的缺失后重跑：干净路径退出码 0
	writeFile("docs/需求规格.md", "# 规格\n\n## 3. 系统架构\n\n## 9. 附则\n")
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
