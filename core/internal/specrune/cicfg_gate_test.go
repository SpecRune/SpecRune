package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 本文件的闸门读 module 外的仓库文件（.github/**、CONTRIBUTING.md），go test 的结果缓存
// 不复核它们——函数名都带 gateTestPrefix，吃 Taskfile test 首行
// `-run '^TestSpecCheckGate' -count=1` 的恒新鲜跑（契约见 speccheck_gate_test.go 头注）。

func ciGateReadRepoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("读 %s 失败: %v", rel, err)
	}
	return string(raw)
}

// ciGateYAMLCode 返回 YAML 去掉注释后的非空行（已 trim），供「配置里不得出现某命令」这类断言使用。
func ciGateYAMLCode(raw string) []string {
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestSpecCheckGateWorkflowsDelegateToTaskPr：PR 门禁与 tag 发布流水线共用 `task pr`，
// 命令清单只在 Taskfile 的 pr 任务里出现一次——两份 workflow 都必须且只能经
// `run: task pr` 进门禁，YAML 配置里不得再出现 go test / golangci-lint 之类的门禁命令。
func TestSpecCheckGateWorkflowsDelegateToTaskPr(t *testing.T) {
	gateTaskPr := regexp.MustCompile(`(?m)^run: task pr$`)
	for _, wf := range []string{".github/workflows/ci.yml", ".github/workflows/release.yml"} {
		code := strings.Join(ciGateYAMLCode(ciGateReadRepoFile(t, wf)), "\n")
		if n := len(gateTaskPr.FindAllString(code, -1)); n != 1 {
			t.Errorf("%s 里 `run: task pr` 出现 %d 次，应为 1：门禁必须且只能经 task pr 进", wf, n)
		}
		for _, cmd := range []string{"go test", "go build", "go vet", "go fix", "golangci-lint", "npm test", "node --test"} {
			if strings.Contains(code, cmd) {
				t.Errorf("%s 的配置里出现门禁命令 %q：命令清单只在 Taskfile 的 pr 任务里维护", wf, cmd)
			}
		}
	}
	release := strings.Join(ciGateYAMLCode(ciGateReadRepoFile(t, ".github/workflows/release.yml")), "\n")
	if !strings.Contains(release, "fetch-depth: 0") {
		t.Errorf(".github/workflows/release.yml 的 checkout 缺 fetch-depth: 0：Taskfile 的 VERSION 取自 git describe --tags，浅克隆会退化成 0.0.0-dev")
	}
}

// TestSpecCheckGateToolchainPinnedOnce：复合 action 是工具链版本的唯一钉点——
// Go 版本取 core/go.mod、go-task 与 Node 各只写一次、golangci-lint 版本字面量只出现一次
// 且与 CONTRIBUTING.md 环境表一致。
func TestSpecCheckGateToolchainPinnedOnce(t *testing.T) {
	const action = ".github/actions/setup/action.yml"
	raw := ciGateReadRepoFile(t, action)
	for _, pin := range []string{"go-version-file: core/go.mod", "version: 3.x", "node-version: 24"} {
		if n := strings.Count(raw, pin); n != 1 {
			t.Errorf("%s 里 %q 出现 %d 次，应为 1", action, pin, n)
		}
	}
	if strings.Contains(raw, "go-version:") {
		t.Errorf("%s 里不得写 go-version:——Go 版本只在 core/go.mod 里", action)
	}
	lint := regexp.MustCompile(`(?m)^GOLANGCI_LINT_VERSION: *(v\d+\.\d+\.\d+)$`)
	pins := lint.FindAllStringSubmatch(strings.Join(ciGateYAMLCode(raw), "\n"), -1)
	if len(pins) != 1 {
		t.Fatalf("%s 里 GOLANGCI_LINT_VERSION 的钉点出现 %d 次，应为 1", action, len(pins))
	}
	ver := pins[0][1]
	if n := strings.Count(raw, ver); n != 1 {
		t.Errorf("%s 里 golangci-lint 版本 %s 出现 %d 次，应为 1：版本只钉在环境变量那一行", action, ver, n)
	}
	contrib := ciGateReadRepoFile(t, "CONTRIBUTING.md")
	docVer := regexp.MustCompile("\\| golangci-lint \\| `?" + regexp.QuoteMeta(ver) + "`? \\|")
	if !docVer.MatchString(contrib) {
		t.Errorf("CONTRIBUTING.md 环境表里的 golangci-lint 版本与 %s 钉的 %s 不一致", action, ver)
	}
}
