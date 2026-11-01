package piplatform

// specrune_subagent 派发链路的端到端回归（harness 在 testdata/e2e/harness.mjs）。
//
// 为什么已有的一堆 extension 文本断言不够：那些钉的是「某段代码在不在」，钉不住
// 「它们合起来跑起来对不对」。派发链路跨了四段接线——CLI 编译、运输层选择、事件
// 订阅、等待收敛——每一段单独看都在，四段之间错开一格仍然全绿。这套 harness 补的
// 正是后者：它把扩展装进一套假宿主里真跑一遍。
//
// 它已经抓住过的回归（这就是它作为回归资产的价值，也是删不掉它的理由）：
//   - 超时丢部分产出：pollOnce 只回传**终态**记录，于是跑到一半被超时打断时，
//     模型的半截产出整个消失。症状是「子代理白跑一轮」，静默，且只在超时这条
//     路径上出现——按「跑完的用例」写的测试全都看不见。
//   - steered 假守卫：GG 终态集合漏 steered 时，事件路径照常收敛、纯轮询路径
//     悬挂到超时；只在「事件丢失」这个分支炸。
//   - NB 载荷形状错位（实机冒烟）与「无证据收敛」不变量：见 harness.mjs 头部
//     的完整清单（前者让整套断言为不存在的接口全绿，后者退化成与合法超时
//     不可区分的干等）。
//
// 跳过条件（前提不可表达，不是失败）：
//   - PATH 上没有 node；
//   - node 主版本低于 22.6（type stripping 的最低版本，更早的 node 加载不了 .ts 资产）；
//   - Windows：假 CLI 是 POSIX sh 脚本，而 Node 的 execFile 在 Windows 上不能直接
//     执行 .sh/.cmd（.bat/.cmd 必须经 shell）。要覆盖 Windows 得把假 CLI 换成
//     「用环境变量标记重执行测试二进制」那套，那是另一笔账，不在本文件里藏。
//
// 失败诊断：harness 的 stdout/stderr 全量进 t.Log——它逐例打印 ok/FAIL 与失败时的
// 实参（details、终态文本、事件方法序列），排查不需要复现。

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

// minE2EChecks 是断言条数的下限：原 16 条一条都不能少，2026-09-30 NB 形状对齐
// 新增的 19/20 两条、以及 21 号（进程已退出但读不出成败词）那条也计入。防止
// 「删用例让测试变绿」——删掉失败的那条也算一种「让它好跑」，所以条数本身要被钉住。
// 2026-10-02 req:injection-runtime#workflow-state-consistency 回补 22 号（子会话 before_agent_start 返回 undefined）再抬到 25。
const minE2EChecks = 25

// harnessRel 是 harness 相对本包目录的路径（go test 的工作目录就是包目录）。
var harnessRel = filepath.Join("testdata", "e2e", "harness.mjs")

func TestSubagentE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过 Node 宿主扩展 E2E：需要启动 Node 与真实跨进程宿主 harness")
	}
	if runtime.GOOS == "windows" {
		t.Skip("假 CLI 是 POSIX sh 脚本，Node 的 execFile 在 Windows 上无法直接执行它")
	}
	node := nodeForStripTypes(t)
	bin := writeFakeSpecruneCLI(t)
	proj := writeFakeProject(t)
	logPath := filepath.Join(filepath.Dir(bin), "cli-calls.log")

	cmd := exec.Command(node, "--experimental-strip-types", harnessRel)
	// PATH 只留假 CLI 所在目录：扩展若哪天不再读 SPECRUNE_BIN 而退回裸名
	// "specrune"，会直接 ENOENT 报「Failed to compile context」，而不是悄悄调用
	// 开发者本机上的真 specrune 让断言随机地红绿。前提靠「让错误提前爆掉」来守，
	// 不靠信任。
	cmd.Env = mergeEnv(os.Environ(), map[string]string{
		"PATH":                 filepath.Dir(bin),
		"SPECRUNE_BIN":         bin,
		"SPECRUNE_E2E_PROJ":    proj,
		"SPECRUNE_E2E_CLI_LOG": logPath,
	})
	out, err := cmd.CombinedOutput()
	reportE2E(t, out, err)
}

// nodeForStripTypes 找一条能加载 .ts 资产的 node；找不到或版本不够就跳过。
//
// 版本下限 22.6 是硬事实：--experimental-strip-types 在此之前不存在，届时
// 「加载失败」会被误读成扩展坏了。安静跳过比红一个假失败好。
func nodeForStripTypes(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("PATH 上没有 node——端到端 harness 需要 node 才能加载 TS 扩展资产")
	}
	out, err := exec.Command(node, "-p", "process.versions.node").Output()
	if err != nil {
		t.Skipf("node 版本查询失败（%s 不可用）: %v", node, err)
	}
	major, minor, ok := parseMajorMinor(strings.TrimSpace(string(out)))
	if !ok {
		t.Skipf("无法解析 node 版本 %q", strings.TrimSpace(string(out)))
	}
	if major < 22 || (major == 22 && minor < 6) {
		t.Skipf("node %d.%d 不支持 type stripping（需 ≥ 22.6）", major, minor)
	}
	return node
}

func parseMajorMinor(v string) (major, minor int, ok bool) {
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

// TestNodeVersionGate 钉住 node 版本闸门。
//
// 这条闸门决定 CI 里这套回归到底跑不跑：写宽了（当成都能跑），没装新 node 的
// 环境会红一个「扩展加载失败」的假故障，久而久之就被人加个跳过或改断言盖掉；
// 写窄了，刚够用的 node 被白白跳过，资产静默失效。两者都不会报错，只会慢慢
// 烂掉——所以这里把它当纯函数测。
func TestNodeVersionGate(t *testing.T) {
	for _, c := range []struct {
		version string
		want    bool // 能否加载 TS 资产（true = 允许跑 harness）
	}{
		{"v26.10.0", false}, // 带 v 的形态（node --version 的输出）解析不了 → 跳过
		{"20.11.0", false},
		{"22.5.1", false}, // 22.6 之前没有 --experimental-strip-types
		{"22.6.0", true},
		{"22.18.3", true},
		{"23.5.0", true},
		{"24.0.0", true},
		{"26.10.0", true},
		{"", false},
		{"garbage", false},
	} {
		major, minor, ok := parseMajorMinor(c.version)
		got := ok && (major > 22 || (major == 22 && minor >= 6))
		if got != c.want {
			t.Errorf("node %q 的闸门判定 = %v，期望 %v", c.version, got, c.want)
		}
	}
}

// writeFakeSpecruneCLI 写一份只实现派发链路上唯一被调用子命令的假 CLI。
//
// 名字故意不叫 specrune：配合 PATH 只留本目录，「扩展没读 SPECRUNE_BIN 而退回
// 裸名」这条退路就彻底走不通，而不是变成一次真调用。
//
// 每次调用先往 SPECRUNE_E2E_CLI_LOG 追加一行「cwd \t argv…」，供 harness 核对
// CLI 注入前提（真被调到了、在假工程根下、会话键真的传了过去）。用制表符分隔而
// 不是 JSON：Windows 路径里的反斜杠会让手写的 JSON 立刻不合法。
func writeFakeSpecruneCLI(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "specrune-e2e-fake")
	script := `#!/bin/sh
# 假 specrune：派发链路上只调 context compile 一个子命令，回一份固定 JSON。
# 固定 snapshotId=CTX-BLOCK/snap-1 是 harness 的断言锚点——真 CLI 永远不会
# 产出这个值，所以「断言红」与「调错了二进制」能被区分开。
if [ -n "$SPECRUNE_E2E_CLI_LOG" ]; then
  TAB=$(printf '\t')
  line="$PWD"
  for a in "$@"; do
    line="$line$TAB$a"
  done
  printf '%s\n' "$line" >>"$SPECRUNE_E2E_CLI_LOG"
fi
printf '%s\n' '{"role":"research","task":"t","context":"CTX-BLOCK","snapshotId":"snap-1"}'
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatalf("写假 CLI 失败: %v", err)
	}
	return path
}

// writeFakeProject 造一个最小的 SpecRune 假工程：扩展只认两个标记——根目录下的
// .specrune/（项目标记，找不到就整条链路不启动）与 .pi/agents/<name>.md（工作流
// 代理定义，缺了报「No agent definition」）。两个都是目录/文件真实存在即可，
// 内容不参与判定。
func writeFakeProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	agent := filepath.Join(root, ".pi", "agents", "specrune-research.md")
	if err := os.MkdirAll(filepath.Dir(agent), 0o700); err != nil {
		t.Fatalf("建 .pi/agents 失败: %v", err)
	}
	if err := os.WriteFile(agent, []byte("---\nname: specrune-research\n---\n"), 0o600); err != nil {
		t.Fatalf("写代理定义失败: %v", err)
	}
	return root
}

// mergeEnv 用 kv 覆盖 base：先滤掉同名项，再追加。
//
// 不用「直接追加、靠 os/exec 去重」：那套语义随 Go 版本变过，且重复项一旦漏过
// 去重落到子进程，赢的是哪个取决于平台 getenv。父进程里恰好有 SPECRUNE_BIN
// （本机装过 specrune 的环境常有）时，假注入被真值吃掉的症状是「断言随机地
// 红绿」——这类故障比直接报错难查得多。
func mergeEnv(base []string, kv map[string]string) []string {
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

var (
	summaryRe = regexp.MustCompile(`(?m)^(\d+)/(\d+) passed$`)
	extRe     = regexp.MustCompile(`(?m)^# ext (.+)$`)
)

// reportE2E 判定 harness 的结果。除退出码外独立核四件事：零 FAIL、条数下限、
// 汇总行自洽、加载的扩展源与 embed 源同源。最后一项防的是「harness 测了另一份
// 扩展」——那份文件可以是过期的落盘副本，于是测试全绿而线上跑的是另一份代码。
func reportE2E(t *testing.T, out []byte, runErr error) {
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
	if okCount < minE2EChecks {
		t.Errorf("通过 %d 条断言，低于下限 %d——用例被删了？\n--- harness 输出 ---\n%s", okCount, minE2EChecks, out)
	}
	m := summaryRe.FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("harness 没输出「N/M passed」汇总行:\n%s", out)
	}
	passed, err1 := strconv.Atoi(m[1])
	total, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		t.Fatalf("汇总行不是两个数字: %s", m[0])
	}
	if passed != total || total < minE2EChecks {
		t.Errorf("汇总行不自洽或低于下限: %s\n--- harness 输出 ---\n%s", m[0], out)
	}
	t.Logf("harness 全部通过: %s", m[0])

	// harness 解析出的扩展源必须就是本包 embed 的那份。
	em := extRe.FindStringSubmatch(s)
	if em == nil {
		t.Fatalf("harness 没报告扩展源路径（# ext 行）:\n%s", out)
	}
	assertSameExtension(t, strings.TrimSpace(em[1]))
}

// assertSameExtension 比对「harness 加载的文件」与「embed 进二进制的资产」。
//
// 相对路径（testdata/e2e/ ../../extension.ts）是对的选择——仓库可以整体移动、
// 可以克隆到别的盘符——但它带来一个前提：harness 与扩展源必须同步搬家。这里用
// os.SameFile 钉住这个前提：文件被移动/改名而 harness 没跟上时，测试会在这里
// 报「harness 加载的不是 embed 源」，而不是让整套断言去测一份野副本。
func assertSameExtension(t *testing.T, harnessExt string) {
	t.Helper()
	got, err := os.Stat(harnessExt)
	if err != nil {
		t.Fatalf("harness 报告的扩展源不存在: %s: %v", harnessExt, err)
	}
	want, err := os.Stat("extension.ts")
	if err != nil {
		t.Fatalf("包目录下的扩展源不存在: %v", err)
	}
	if !os.SameFile(got, want) {
		t.Fatalf("harness 加载的扩展源(%s)与本包 embed 的 extension.ts 不是同一个文件", harnessExt)
	}
	src, err := os.ReadFile("extension.ts")
	if err != nil {
		t.Fatalf("读扩展源失败: %v", err)
	}
	if string(src) != ExtensionSource() {
		t.Error("包目录下的 extension.ts 与 embed 资产内容不一致——harness 测的将是 embed 之外的那份")
	}
}
