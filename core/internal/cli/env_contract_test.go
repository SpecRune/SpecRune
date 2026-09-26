package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// 环境变量继承契约守护（需求规格 §13）。
//
// 097f3ef 事故（SPECRUNE_REPO 透传进 go test 劫持 repoRoot）证明：环境变量
// 沿「pi 主会话 → 子代理 / bash / go test」全量透传，任何一个未约束的读取
// 都可能被上游会话的状态劫持。本文件锁死两条：
//
//  1. core 内每个 os.Getenv / os.LookupEnv 字面量读取的变量名必须在 §13.3
//     契约表登记——新增读取先补表，否则测试红；
//  2. 常量间接读取（os.Getenv(某常量)）静态扫描不可见，对已知动态点做
//     定向内容检查，防止常量改名后静默逃出契约。

// envContract 是 §13.3 契约表的代码镜像。key = 变量名，
// value = 分类（strip-in-test / propagate / test-only / host-native / ts-side）。
// 表与规格文档一对一：改任何一边都必须同步另一边（规格先行）。
var envContract = map[string]string{
	// strip-in-test：进入测试进程必须剥离
	"SPECRUNE_REPO":                 "strip-in-test",
	"TRELLIS_ALLOW_HOMEDIR":         "strip-in-test",
	"TRELLIS_ALLOW_DIRTY_UNINSTALL": "strip-in-test",
	"TRELLIS_CHANNEL_ROOT":          "strip-in-test",
	"TRELLIS_CHANNEL_PROJECT":       "strip-in-test",
	// propagate：跨进程语义依赖
	"SPECRUNE_NO_DAEMON_SPAWN":            "propagate",
	"SPECRUNE_CONSOLE_ADDR":               "propagate",
	"TRELLIS_DEVELOPER":                   "propagate",
	"TRELLIS_CONTEXT_ID":                  "propagate",
	"TRELLIS_CHANNEL_WORKER_IDLE_TIMEOUT": "propagate",
	"TRELLIS_CHANNEL_MAX_LIVE_WORKERS":    "propagate",
	"TRELLIS_CHANNEL_AS":                  "propagate",
	// test-only：仅测试注入
	"MEM_CASE_CORPUS":  "test-only",
	"MEM_TIME_CORPUS":  "test-only",
	"MEM_UTF8_CORPUS":  "test-only",
	"MEM_ALLOW_ANY_TZ": "test-only",
	// propagate：跨进程语义依赖（平台检测覆盖）
	"SPECRUNE_PLATFORM": "propagate",
	"TRELLIS_PLATFORM":  "propagate",
	// host-native：宿主 / 第三方原生
	"HOME":                        "host-native",
	"APPDATA":                     "host-native",
	"XDG_DATA_HOME":               "host-native",
	"OPENCODE_DB":                 "host-native",
	"DEVIN_DB_PATH":               "host-native",
	"PI_CODING_AGENT_DIR":         "host-native",
	"PI_CODING_AGENT_SESSION_DIR": "host-native",
	"PATH":                        "host-native",
	// ts-side：仅 pi 扩展读取，§13.4
	"SPECRUNE_BIN": "ts-side",
}

// envReadRe 匹配字面量形式的环境变量读取（"NAME" 为变量名占位）。
// 注意：本文件注释里不能出现与匹配形状相同的字面量，否则扫描器会扫到自己。
var envReadRe = regexp.MustCompile(`os\.(?:Getenv|LookupEnv)\(\s*"([A-Z][A-Z0-9_]*)"\s*\)`)

// repoRootFromTest 用 runtime.Caller 定位仓库根：本文件在 core/internal/cli 下，
// 向上三级即仓库根。不依赖测试进程 cwd，worktree 与主检出都能跑。
func repoRootFromTest(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件路径")
	}
	cliDir := filepath.Dir(thisFile)
	return filepath.Clean(filepath.Join(cliDir, "..", "..", ".."))
}

func TestEnvReadsAreContracted(t *testing.T) {
	coreDir := filepath.Join(repoRootFromTest(t), "core")
	type site struct {
		path string
		line int
	}
	found := map[string][]site{}
	err := filepath.WalkDir(coreDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(coreDir, path)
		if rerr != nil {
			rel = path
		}
		for i, line := range strings.Split(string(raw), "\n") {
			for _, m := range envReadRe.FindAllStringSubmatch(line, -1) {
				found[m[1]] = append(found[m[1]], site{path: rel, line: i + 1})
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Fatal("扫描没有发现任何环境变量读取——扫描器可能坏了，而不是仓库变干净了")
	}

	var uncontracted []string
	for name, sites := range found {
		if _, ok := envContract[name]; !ok {
			sort.Slice(sites, func(i, j int) bool { return sites[i].line < sites[j].line })
			uncontracted = append(uncontracted,
				name+"  首个读取点 core/"+sites[0].path+":"+strconv.Itoa(sites[0].line))
		}
	}
	if len(uncontracted) > 0 {
		sort.Strings(uncontracted)
		t.Fatalf("发现未登记的环境变量读取（先补需求规格 §13.3 契约表与本表，再新增读取）：\n  %s",
			strings.Join(uncontracted, "\n  "))
	}
}

// TestDynamicEnvReadsStayContracted 覆盖常量间接读取点：
// os.Getenv(某常量) 静态扫描不可见，唯一防线是把常量字面量钉在源文件里。
// 常量改名（而非加新读取）时这里会红，提示同步 §13.3。
func TestDynamicEnvReadsStayContracted(t *testing.T) {
	root := repoRootFromTest(t)
	mustContain := map[string][]string{
		"core/internal/channel/paths.go": {
			// 常量 envChannelRoot / envChannelProject 的字面量定义
			"TRELLIS_CHANNEL_ROOT", "TRELLIS_CHANNEL_PROJECT",
		},
		"core/internal/cli/channel_guard.go": {
			// 常量 envIdleTimeout / envMaxLiveWorkers 的字面量定义
			"TRELLIS_CHANNEL_WORKER_IDLE_TIMEOUT", "TRELLIS_CHANNEL_MAX_LIVE_WORKERS",
		},
		"core/internal/trellis/paths.go": {
			// 常量 EnvDeveloper / EnvContextID 的字面量定义
			"TRELLIS_DEVELOPER", "TRELLIS_CONTEXT_ID",
		},
	}
	for rel, needles := range mustContain {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s 读取失败: %v", rel, err)
		}
		for _, n := range needles {
			if !strings.Contains(string(raw), n) {
				t.Fatalf("%s 不再包含 %q——读取点常量可能已改名，请同步需求规格 §13.3 契约表与本测试", rel, n)
			}
		}
	}
}
