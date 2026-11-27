package cli

// 两侧注入桥的**行为**一致性回归（req:architecture#bridge-degradation-contract 熔断契约 + req:injection-chain#injection-pipeline-hard-constraints 注入链）。
//
// 承继 `pi_extension_bridge_test.go` 的同一件事，但断言层次往上一级。那批断言读 TS
// 源码文本，钉的是「某段代码在不在」；本次修的三处漂移里有两处恰恰是**调用点缺一行**
// ——超时那一路没调 `noteFailure()`、成功那一路没调 `noteSuccess()`。两个函数名在
// Pi 侧源码里都存在，文本断言全绿，而行为是错的。所以这里必须真跑。
//
// 手段：把两份 TS 资产装进假宿主，用假桥接管 `workflow.state` / `session.context`
// 的往返，断言**外部可观测的事实**——桥被 spawn 了几次、冷却告警打了几次、
// `workflow.state` 的 params 里 prompt 是不是本轮原文。这些不是「代码里有这个函数」。
//
// 为什么两侧能在同一个测试里比：两侧的 `HookBridge` 是同一套实现的两个副本，宿主
// API 不同但驱动骨架同款。R5 要的就是「一侧有、一侧无时红」——本文件对两侧跑
// **同一批场景、同一套断言**，任一侧退化成只 spawn 不熔断、或成功后不清零，
// 对应断言立刻红在那一侧。
//
// 跨平台（与既有两个 e2e 的差别）：那两个 harness 的假 CLI 是 POSIX `sh` 脚本，
// Node 的 spawn 在 Windows 上不能直接执行，所以它们在 Windows 上 skip。本文件
// 的假桥是**无扩展名 CommonJS 文件**，靠 `SPECRUNE_BIN=<node.exe>` 让
// `spawn(bin, ["hook-serve"])` 变成 `node hook-serve`，Windows / POSIX 通用。
//
// 跳过条件（前提不可表达，不是失败）：PATH 上没有 node；node < 22.6（type
// stripping 的最低版本，更早的 node 加载不了 .ts 资产）。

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

// parityHarnessRel 是 harness 相对本包目录的路径（go test 的工作目录就是包目录）。
var parityHarnessRel = filepath.Join("testdata", "e2e", "bridge_parity.mjs")

var paritySummaryRe = regexp.MustCompile(`(?m)^(\d+)/(\d+) passed$`)

// parityCase 是一次「某侧某场景」的实跑。minChecks 是断言条数下限，防「删用例让
// 测试变绿」——和既有两个 e2e 同一个道理：删掉失败的那条也算一种「让它好跑」。
var parityCases = []struct {
	side        string
	scenario    string
	minChecks   int
	windowsOnly bool
	whatItPins  string
}{
	{"pi", "cooldown", 3, false, "超时计入熔断 + 达阈值冷却 + 告警文案覆盖超时"},
	{"pi", "reset", 2, false, "成功一次往返后熔断计数归零（不误入冷却）"},
	{"pi", "prompt", 2, false, "workflow.state 带上本轮 prompt（skip_keyword 的数据链）"},
	{"pi", "promptshape", 3, false, "三种宿主形态（字符串 / {text} / 缺失）都取对，缺失时不传空串充数"},
	{"pi", "identity", 5, false, "会话标识只从 ctx.sessionManager.getSessionId() 取、带 pi_ 前缀、桥收到同一值、无身份才退化、宿主优先于环境变量"},
	{"oc", "cooldown", 3, false, "同上，作为对照侧"},
	{"oc", "reset", 2, false, "同上，作为对照侧"},
	{"oc", "prompt", 2, false, "同上，作为对照侧"},
	{"pi", "autoupdate", 18, false, "真跑提示分支：started（含混合/全跳过）/completed 重启提醒、failed、skipped、disabled、env 关闭、子代理、坏 JSON、桥不可用不标记 seen"},
	{"oc", "autoupdate", 18, false, "同上，作为对照侧"},
	{"pi", "autoupdate-kill", 2, true, "Windows 成功收尾不杀进程树：升级进程仍存活并完成"},
	{"oc", "autoupdate-kill", 2, true, "同上，作为对照侧"},
	{"pi", "autoupdate-error", 2, true, "Windows error 收尾不杀进程树：升级进程仍存活并完成"},
	{"oc", "autoupdate-error", 2, true, "同上，作为对照侧"},
	{"pi", "e2e", 2, false, "skip_keyword 真桥实测：含关键字不注入、否则照常注入"},
	{"oc", "e2e", 2, false, "同上，作为对照侧"},
}

// TestInjectionBridgeParityE2E 是本文件的主体。
//
// 六个子用例并行跑：每个都要真等 BRIDGE_FALLBACK_MS（1.5s）若干次来把熔断计数
// 推到阈值，串行会让这条测试白等十几秒。
func TestInjectionBridgeParityE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过桥接行为级 E2E：需要构建真实 specrune 进程并等待跨进程熔断场景")
	}
	node := bridgeParityNode(t)

	// 两侧资产从插件包读取：平台适配迁出 CLI 后，plugins/ 是宿主源码的权威
	// 副本；测的必须是宿主实际分发的那份。
	src := t.TempDir()
	writeParityAsset(t, filepath.Join(src, "extension.ts"), readPluginFile(t, "pi/src/extension.ts"))
	writeParityAsset(t, filepath.Join(src, "plugin.ts"), readPluginFile(t, "opencode/src/plugin.ts"))

	// 真二进制只给 e2e 场景用：skip_keyword 的判定在 Go 侧，假桥证明不了
	// 「关键字命中就不注入」。构建约 1s，代价可接受。
	realBin := buildRealSpecrune(t)

	for _, tc := range parityCases {
		if tc.windowsOnly && runtime.GOOS != "windows" {
			continue
		}
		t.Run(tc.side+"/"+tc.scenario, func(t *testing.T) {
			t.Parallel() // 见上：每个子用例自带多次超时等待，串行白等
			runParityCase(t, node, src, realBin, tc.side, tc.scenario, tc.minChecks)
		})
	}
}

// buildRealSpecrune 构建真 specrune 二进制，供 e2e 场景当桥用。
//
// 为什么值得：AC1 要的是「实测」——只有真桥才会读 config.yaml、真调
// ShouldSkipBreadcrumb。假桥只能证明「prompt 被送到了」，证明不了「送到之后
// 关键字真的生效」。
func buildRealSpecrune(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "specrune-parity")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, "specrune/cmd/specrune")
	cmd.Env = bridgeParityEnv(os.Environ(), nil)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("构建真 specrune 失败: %v\n%s", err, combined)
	}
	return out
}

func writeParityAsset(t *testing.T, path, src string) {
	t.Helper()
	if src == "" {
		t.Fatal("embed 资产为空——扩展/插件源码缺失")
	}
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatalf("写 %s 失败: %v", path, err)
	}
}

func runParityCase(t *testing.T, node, src, realBin, side, scenario string, minChecks int) {
	t.Helper()
	cmd := exec.Command(node, "--experimental-strip-types", parityHarnessRel, scenario, side)
	// SPECRUNE_REPO 必须剥掉（quality-guidelines 的测试纪律）：它在父进程里存在时
	// 会经扩展的 childEnv 全量透传进假桥，让「桥服务哪个仓库」这件事被环境污染。
	env := map[string]string{"PARITY_SRC": src}
	// PARITY_BIN **只给 e2e 场景**：真二进制要读 config.yaml、真跑
	// ShouldSkipBreadcrumb，而熔断计数那些场景需要的是「能精确编排每次往返成败」的
	// 假桥（真二进制只会回固定应答，排不出「失败、失败、成功」这种顺序）。
	//
	// 无条件下发会静默换掉桥：假桥场景会拿真二进制去跑，假工程里没有 config.yaml，
	// 于是每次都失败、spawn 日志一条不写，断言读到 spawns=0。这条已经踩过一次。
	if scenario == "e2e" {
		env["PARITY_BIN"] = realBin
	}
	cmd.Env = bridgeParityEnv(os.Environ(), env)
	out, err := cmd.CombinedOutput()
	s := string(out)

	if err != nil {
		t.Fatalf("harness 执行失败(%s/%s): %v\n--- harness 输出 ---\n%s", side, scenario, err, out)
	}
	for line := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(line, "FAIL ") {
			t.Errorf("行为断言失败(%s/%s): %s\n--- harness 输出 ---\n%s", side, scenario, line, out)
		}
	}
	m := paritySummaryRe.FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("harness 没输出「N/M passed」汇总行(%s/%s):\n%s", side, scenario, out)
	}
	passed, err1 := strconv.Atoi(m[1])
	total, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		t.Fatalf("汇总行不是两个数字: %s", m[0])
	}
	if passed != total {
		t.Errorf("汇总行不自洽(%s/%s): %s", side, scenario, m[0])
	}
	if total < minChecks {
		t.Errorf("通过 %d 条断言，低于下限 %d(%s/%s)——用例被删了？\n%s",
			total, minChecks, side, scenario, out)
	}
	t.Logf("%s/%s %s", side, scenario, m[0])
}

// bridgeParityNode 找一条能加载 .ts 资产的 node；找不到或版本不够就跳过。
//
// 版本下限 22.6 是硬事实：--experimental-strip-types 在此之前不存在，届时「加载失败」
// 会被误读成「扩展坏了」。安静跳过比红一个假失败好。与两个既有 e2e 各自持有一份
// 同款实现——_test.go 不跨包。
func bridgeParityNode(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("PATH 上没有 node——行为级 harness 需要 node 才能加载 TS 资产")
	}
	out, err := exec.Command(node, "-p", "process.versions.node").Output()
	if err != nil {
		t.Skipf("node 版本查询失败（%s 不可用）: %v", node, err)
	}
	major, minor, ok := bridgeParityParseVersion(strings.TrimSpace(string(out)))
	if !ok {
		t.Skipf("无法解析 node 版本 %q", strings.TrimSpace(string(out)))
	}
	if major < 22 || (major == 22 && minor < 6) {
		t.Skipf("node %d.%d 不支持 type stripping（需 ≥ 22.6）", major, minor)
	}
	return node
}

func bridgeParityParseVersion(v string) (major, minor int, ok bool) {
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

// bridgeParityEnv 用 kv 覆盖 base，并**剔除** SPECRUNE_REPO。
//
// 不用「直接追加、靠 os/exec 去重」：重复项落到子进程时赢的是哪个取决于平台
// getenv，父进程里恰好有 SPECRUNE_REPO（本机 dogfood 过 specrune 的环境常有）
// 时症状是断言随机地红绿。
func bridgeParityEnv(base []string, kv map[string]string) []string {
	out := make([]string, 0, len(base)+len(kv))
	for _, kvPair := range base {
		key, _, _ := strings.Cut(kvPair, "=")
		if key == "SPECRUNE_REPO" {
			continue
		}
		if _, dup := kv[key]; dup {
			continue
		}
		out = append(out, kvPair)
	}
	for k, v := range kv {
		out = append(out, k+"="+v)
	}
	return out
}
