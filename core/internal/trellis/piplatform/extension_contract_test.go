package piplatform

import (
	"strings"
	"testing"
)

// extension_contract_test.go 把 npm 安装形态的 Windows 起桥路径钉在扩展源码上
// （req:backend/npm-distribution#launcher-contract）。
//
// 为什么只能做文本断言：扩展是 TS 资产，由 Pi 在宿主里加载，Go 侧没有能驱动
// 它的运行时；e2e harness 在 Windows 上也不好跑（假 CLI 是 POSIX 脚本）。
// 文本断言钉的是三个关键分支的存在与顺序，行为由 Windows 实机冒烟兜底。

func TestExtensionLaunchesNpmCmdShimOnWindows(t *testing.T) {
	src := ExtensionSource()
	for _, want := range []string{
		`"SPECRUNE_BIN"`,
		`"specrune.exe"`,
		`"specrune.cmd"`,
		`"cmd.exe"`,
		`"taskkill"`,
		"windowsVerbatimArguments: true",
		`"/d"`,
		`"/s"`,
		`"/c"`,
		`"/T"`,
		`"/F"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("扩展缺少 %s——npm 安装的 Windows 起桥路径不完整（req:backend/npm-distribution#launcher-contract）", want)
		}
	}
	if !strings.Contains(src, `/\.(?:cmd|bat)$/i`) {
		t.Error("SPECRUNE_BIN 未识别 .cmd/.bat 后缀——指向 shim 时仍会直接 spawn")
	}
	envIdx := strings.Index(src, `process.env["SPECRUNE_BIN"]`)
	exeIdx := strings.Index(src, `findOnPath("specrune.exe")`)
	cmdIdx := strings.Index(src, `findOnPath("specrune.cmd")`)
	if envIdx < 0 || exeIdx < 0 || cmdIdx < 0 || envIdx >= exeIdx || exeIdx >= cmdIdx {
		t.Errorf("定位顺序必须是 SPECRUNE_BIN → specrune.exe → specrune.cmd（index: env=%d exe=%d cmd=%d）", envIdx, exeIdx, cmdIdx)
	}
}

// TestExtensionRunCliHandlesCmdShim 钉住子代理 context compile 的 Windows 起法。
//
// 失效模式：逐轮桥已支持 .cmd，但 runCli 仍用 execFile(BIN) —— npm 全局安装的
// Windows bin 只有 specrune.cmd 时，execFile 不能直接执行它，subagent 派发在
// 编译第一步就失败。这与桥缺失不同：注入照常工作，只有子代理整条路径坏掉。
func TestExtensionRunCliHandlesCmdShim(t *testing.T) {
	src := ExtensionSource()
	start := strings.Index(src, "async function runCli")
	if start < 0 {
		t.Fatal("扩展缺少 runCli——子代理 context compile 需要它")
	}
	body := src[start:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	for _, want := range []string{"locateSpecruneBinary()", "spec.viaCmd", "windowsVerbatimArguments: true"} {
		if !strings.Contains(body, want) {
			t.Errorf("runCli 缺少 %q——npm 全局安装的 Windows .cmd shim 下 context compile 会失败", want)
		}
	}
}

// TestExtensionKeepsPerCallBridge 是 npm 定位改动的反向守卫：只换定位与终止，
// per-call 生命周期的收束动作必须原样在场（req:architecture#injection-bridge-process-shape）。
func TestExtensionKeepsPerCallBridge(t *testing.T) {
	src := ExtensionSource()
	for _, want := range []string{
		`child.stdin?.end()`,
		"killSpecrune(child, viaCmd)",
		"detached: false",
		"MAX_SPAWN_FAILURES",
		"RETRY_COOLDOWN_MS",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("npm 定位改动破坏了 per-call 桥契约：缺少 %q", want)
		}
	}
}
