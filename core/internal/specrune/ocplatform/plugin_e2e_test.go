package ocplatform

// OpenCode 插件（plugin.ts）逐轮注入链路的端到端回归（harness 在
// testdata/e2e/harness.mjs，假 CLI 在 testdata/e2e/fake-specrune-cli.sh）。
//
// 为什么 plugin_contract_test.go 的文本断言不够：那些钉的是「某段代码在不在」，
// 钉不住「子会话一轮到底收到什么块」。req:injection-runtime#workflow-state-consistency 的病灶是行为级的——子代理
// 会话收到「Status: no_task + 先 task create」建任务引导，而同一块注入里
// ACTIVE TASKS（全局口径）显示任务在册。两套口径同块矛盾，只有把插件装进假宿主
// 里真跑一轮才看得见。本文件补的正是这个。
//
// 结构照搬 piplatform/extension_e2e_test.go 的既有模式（假 CLI + SPECRUNE_BIN
// 指过去 + PATH 隔离 + node ≥22.6 type-stripping + 防野副本断言）；两份 TS 的
// 宿主 API 不同，harness 不能复用，驱动的骨架可以。
//
// 跳过条件（前提不可表达，不是失败）：
//   - PATH 上没有 node；
//   - node 主版本低于 22.6（type stripping 的最低版本，更早的 node 加载不了 .ts 资产）；
//   - Windows：假 CLI 是 POSIX 脚本，Node 的 spawn 在 Windows 上不能直接执行它
//     （.bat/.cmd 必须经 shell；要覆盖 Windows 得换「重执行测试二进制」那套，
//     不在本文件里藏）。CI 在 ubuntu + node22 上实跑。
//
// 失败诊断：harness 的 stdout/stderr 全量进 t.Log——它逐例打印 ok/FAIL 与失败时
// 的实参（实际收到的注入文本），排查不需要复现。

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// minPluginE2EChecks 是 harness 断言条数的下限，防「删用例让测试变绿」。
// 条数与 harness.mjs 的 check 数一一对应：主会话 2 + 子会话 3 + 判定 2 +
// 主会话无任务 2 + 降级 2 + prompt 暂存 1。
const minPluginE2EChecks = 12

var (
	pluginSummaryRe = regexp.MustCompile(`(?m)^(\d+)/(\d+) passed$`)
	pluginExtRe     = regexp.MustCompile(`(?m)^# ext (.+)$`)
)

func TestPluginE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过 Node 宿主插件 E2E：需要启动 Node 与真实跨进程宿主 harness")
	}
	if runtime.GOOS == "windows" {
		t.Skip("假 CLI 是 POSIX 脚本，Node 的 spawn 在 Windows 上无法直接执行它")
	}
	node := pluginNodeForStripTypes(t)
	bin := writeFakeSpecruneBridgeCLI(t)
	proj := writeFakePluginProject(t)
	logPath := filepath.Join(filepath.Dir(bin), "cli-calls.log")

	cmd := exec.Command(node, "--experimental-strip-types",
		filepath.Join("testdata", "e2e", "harness.mjs"))
	// PATH 只留假 CLI 所在目录：插件若哪天不再读 SPECRUNE_BIN 而退回裸名
	// "specrune"，会直接 ENOENT 让断言红掉，而不是悄悄调用开发者本机上的
	// 真 specrune 让断言随机地红绿。前提靠「让错误提前爆掉」来守，不靠信任。
	cmd.Env = pluginMergeEnv(os.Environ(), map[string]string{
		"PATH":                 filepath.Dir(bin),
		"SPECRUNE_BIN":         bin,
		"SPECRUNE_E2E_PROJ":    proj,
		"SPECRUNE_E2E_CLI_LOG": logPath,
	})
	out, err := cmd.CombinedOutput()
	reportPluginE2E(t, out, err)
}

// pluginNodeForStripTypes 找一条能加载 .ts 资产的 node；找不到或版本不够就跳过。
// 与 piplatform 同款：版本下限 22.6 是硬事实（--experimental-strip-types 在此
// 之前不存在）。
func pluginNodeForStripTypes(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("PATH 上没有 node——端到端 harness 需要 node 才能加载 TS 插件资产")
	}
	out, err := exec.Command(node, "-p", "process.versions.node").Output()
	if err != nil {
		t.Skipf("node 版本查询失败（%s 不可用）: %v", node, err)
	}
	major, minor, ok := pluginParseMajorMinor(strings.TrimSpace(string(out)))
	if !ok {
		t.Skipf("无法解析 node 版本 %q", strings.TrimSpace(string(out)))
	}
	if major < 22 || (major == 22 && minor < 6) {
		t.Skipf("node %d.%d 不支持 type stripping（需 ≥ 22.6）", major, minor)
	}
	return node
}

// pluginParseMajorMinor 与 piplatform 的 parseMajorMinor 同款：_test.go 不跨包，
// 各自持有一份（闸门纯函数本体在 piplatform 另有表测）。
func pluginParseMajorMinor(v string) (major, minor int, ok bool) {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	minor, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// writeFakeSpecruneBridgeCLI 落一份假 CLI（POSIX sh）并给它可执行位。
//
// 名字故意不叫 specrune：配合 PATH 只留本目录，「插件没读 SPECRUNE_BIN 而退回
// 裸名」这条退路就彻底走不通，而不是变成一次真调用。
func writeFakeSpecruneBridgeCLI(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "e2e", "fake-specrune-cli.sh"))
	if err != nil {
		t.Fatalf("读假 CLI 源失败: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "specrune-oc-e2e-fake")
	if err := os.WriteFile(path, src, 0o700); err != nil {
		t.Fatalf("写假 CLI 失败: %v", err)
	}
	return path
}

// writeFakePluginProject 造一个最小的 SpecRune 假工程。插件自己只认一个标记：
// repoRoot 向上找 .specrune/（找不到注入静默消失）。workflow.md 由假 CLI 的
// 应答替代（假 CLI 按契约伪造块），假工程里无需真实内容。
func writeFakePluginProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	return root
}

// pluginMergeEnv 用 kv 覆盖 base：先滤掉同名项，再追加。与 piplatform 同款——
// 「直接追加靠 os/exec 去重」的语义随 Go 版本变过，且重复项落到子进程时赢家
// 取决于平台 getenv；父进程里恰好有 SPECRUNE_BIN 时，假注入被真值吃掉的症状
// 是「断言随机地红绿」。
func pluginMergeEnv(base []string, kv map[string]string) []string {
	out := make([]string, 0, len(base)+len(kv))
	for _, kvPair := range base {
		key, _, _ := strings.Cut(kvPair, "=")
		if _, ok := kv[key]; !ok {
			out = append(out, kvPair)
		}
	}
	for k, v := range kv {
		out = append(out, k+"="+v)
	}
	return out
}

// reportPluginE2E 判定 harness 的结果。除退出码外独立核四件事：零 FAIL、条数
// 下限、汇总行自洽、加载的插件源与 embed 源同源。最后一项防的是「harness 测了
// 另一份插件」——那份文件可以是过期的落盘副本，于是测试全绿而线上跑的是另一份。
func reportPluginE2E(t *testing.T, out []byte, runErr error) {
	t.Helper()
	if runErr != nil {
		t.Fatalf("harness 执行失败: %v\n--- harness 输出 ---\n%s", runErr, out)
	}
	s := string(out)

	var okCount int
	for line := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(line, "FAIL ") {
			t.Errorf("harness 断言失败: %s\n--- harness 输出 ---\n%s", line, out)
		}
		if strings.HasPrefix(line, "ok   ") {
			okCount++
		}
	}
	if okCount < minPluginE2EChecks {
		t.Errorf("通过 %d 条断言，低于下限 %d——用例被删了？\n--- harness 输出 ---\n%s", okCount, minPluginE2EChecks, out)
	}
	m := pluginSummaryRe.FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("harness 没输出「N/M passed」汇总行:\n%s", out)
	}
	passed, err1 := strconv.Atoi(m[1])
	total, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		t.Fatalf("汇总行不是两个数字: %s", m[0])
	}
	if passed != total || total < minPluginE2EChecks {
		t.Errorf("汇总行不自洽或低于下限: %s\n--- harness 输出 ---\n%s", m[0], out)
	}
	t.Logf("harness 全部通过: %s", m[0])

	// harness 解析出的插件源必须就是本包 embed 的那份。
	em := pluginExtRe.FindStringSubmatch(s)
	if em == nil {
		t.Fatalf("harness 没报告插件源路径（# ext 行）:\n%s", out)
	}
	assertSamePlugin(t, strings.TrimSpace(em[1]))
}

// assertSamePlugin 比对「harness 加载的文件」与「embed 进二进制的资产」。
// 思路与 piplatform 的 assertSameExtension 同款：文件被移动/改名而 harness
// 没跟上时，在这里报「harness 加载的不是 embed 源」，而不是让整套断言去测
// 一份野副本。
func assertSamePlugin(t *testing.T, harnessPlugin string) {
	t.Helper()
	got, err := os.Stat(harnessPlugin)
	if err != nil {
		t.Fatalf("harness 报告的插件源不存在: %s: %v", harnessPlugin, err)
	}
	want, err := os.Stat("plugin.ts")
	if err != nil {
		t.Fatalf("包目录下的插件源不存在: %v", err)
	}
	if !os.SameFile(got, want) {
		t.Fatalf("harness 加载的插件源(%s)与本包 embed 的 plugin.ts 不是同一个文件", harnessPlugin)
	}
	src, err := os.ReadFile("plugin.ts")
	if err != nil {
		t.Fatalf("读插件源失败: %v", err)
	}
	if string(src) != PluginSource() {
		t.Error("包目录下的 plugin.ts 与 embed 资产内容不一致——harness 测的将是 embed 之外的那份")
	}
}
