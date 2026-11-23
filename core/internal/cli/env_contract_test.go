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

// 环境变量继承契约守护（req:cli-contract#env-inheritance-contract）。
//
// 097f3ef 事故（SPECRUNE_REPO 透传进 go test 劫持 repoRoot）证明：环境变量
// 沿「pi 主会话 → 子代理 / bash / go test」全量透传，任何一个未约束的读取
// 都可能被上游会话的状态劫持。本文件锁死两条：
//
//  1. core 内每个 os.Getenv / os.LookupEnv 字面量读取的变量名必须在 req:cli-contract#env-contract-table
//     契约表登记——新增读取先补表，否则测试红；
//  2. 常量间接读取（os.Getenv(某常量)）静态扫描不可见，对已知动态点做
//     定向内容检查，防止常量改名后静默逃出契约。

// envContract 是 req:cli-contract#env-contract-table 契约表的代码镜像。key = 变量名，
// value = 分类（strip-in-test / propagate / test-only / host-native / ts-side）。
// 表与规格文档一对一：改任何一边都必须同步另一边（规格先行）。
var envContract = map[string]string{
	// 本工具自有（权威）：写侧/注入侧/读取只用这些名字。
	"SPECRUNE_REPO":                  "strip-in-test",
	"SPECRUNE_ALLOW_HOMEDIR":         "strip-in-test",
	"SPECRUNE_ALLOW_DIRTY_UNINSTALL": "strip-in-test",
	"SPECRUNE_DEVELOPER":             "propagate",
	"SPECRUNE_CONTEXT_ID":            "propagate",
	"SPECRUNE_PLATFORM":              "propagate",
	// propagate：自动跟随升级的全局关闭与递归闸门。Go 触发点与两个宿主
	// 插件都读；升级子进程由触发点固定写入 0，安装器再调 CLI 时不会递归
	// （req:upgrade-contract#auto-update-contract）。
	"SPECRUNE_AUTO_UPDATE": "propagate",
	// test-only：仅测试注入
	"MEM_CASE_CORPUS":  "test-only",
	"MEM_TIME_CORPUS":  "test-only",
	"MEM_UTF8_CORPUS":  "test-only",
	"MEM_ALLOW_ANY_TZ": "test-only",
	// propagate：npm 启动器注入的安装渠道信号（req:backend/npm-distribution#launcher-contract）；
	// upgrade / init / doctor 据此识别 npm 安装，子进程继承同判。
	"SPECRUNE_LAUNCHER": "propagate",
	// propagate：upgrade 的可选 GitHub 令牌（req:upgrade-contract#upgrade-behavior-contract，req:cli-contract#env-contract-table 同步登记）
	"GITHUB_TOKEN": "propagate",
	"GH_TOKEN":     "propagate",
	// host-native：宿主 / 第三方原生
	"HOME":                        "host-native",
	"APPDATA":                     "host-native",
	"XDG_DATA_HOME":               "host-native",
	"OPENCODE_DB":                 "host-native",
	"CLAUDE_ENV_FILE":             "host-native",
	"CODEX_THREAD_ID":             "host-native",
	"DEVIN_DB_PATH":               "host-native",
	"PI_CODING_AGENT_DIR":         "host-native",
	"PI_CODING_AGENT_SESSION_DIR": "host-native",
	// DSH 桌面宿主自己导出的 profile 名（旧安装清理定位 profile 时读），
	// host-native：与 PI_* 同类，宿主环境的原生输入。
	"DSH_PROFILE": "host-native",
	// DSH 桌面宿主导出的数据根（旧安装清理读，整体替换 ~/.dsh）。
	"DSH_HOME": "host-native",
	// ts-side：平台扩展 / 插件读取，req:cli-contract#env-extension-side-notes
	"SPECRUNE_BIN":          "ts-side",
	"SPECRUNE_PLUGIN_DEBUG": "ts-side",
}

// envReadRe 匹配字面量形式的环境变量读取（"NAME" 为变量名占位）。
// 注意：本文件注释里不能出现与匹配形状相同的字面量，否则扫描器会扫到自己。
var envReadRe = regexp.MustCompile(`os\.(?:Getenv|LookupEnv)\(\s*"([A-Z][A-Z0-9_]*)"\s*\)`)

// tsEnvReadRe 匹配内嵌 TS 资产里的 process.env 读取（点号与下标两种写法）。
var tsEnvReadRe = regexp.MustCompile(`process\.env(?:\.([A-Za-z_][A-Za-z0-9_]*)|\[\s*"([A-Za-z_][A-Za-z0-9_]*)"\s*\])`)

// tsProjectEnvPrefixes 是需要在契约表登记的项目自有前缀。
// 宿主 OS 变量（LOCALAPPDATA / XDG_CACHE_HOME 等）不在守护范围内。
// SPEC_RUNE_ 是防错名写法（正确名是 SPECRUNE_）：TS 侧没有类型检查，
// 错名读取会静默失效，所以一并扫。
var tsProjectEnvPrefixes = []string{"SPECRUNE_", "SPEC_RUNE_"}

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
		t.Fatalf("发现未登记的环境变量读取（先补 req:cli-contract#env-contract-table 契约表与本表，再新增读取）：\n  %s",
			strings.Join(uncontracted, "\n  "))
	}
}

// TestTsEnvReadsAreContracted 把契约守护扩到内嵌 TS 资产。
//
// TS 侧没有类型检查设施，读取名写错（SPEC_RUNE_BIN 而不是 SPECRUNE_BIN）在
// Go 侧完全不可见——OpenCode 插件就这么带着两处错名存活，直到有人实测。
func TestTsEnvReadsAreContracted(t *testing.T) {
	root := repoRootFromTest(t)
	files := []string{
		"plugins/pi/src/extension.ts",
		"plugins/opencode/src/plugin.ts",
	}
	found := 0
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s 读取失败: %v", rel, err)
		}
		for _, m := range tsEnvReadRe.FindAllStringSubmatch(string(raw), -1) {
			name := m[1]
			if name == "" {
				name = m[2]
			}
			if !hasAnyPrefix(name, tsProjectEnvPrefixes) {
				continue
			}
			found++
			if _, ok := envContract[name]; !ok {
				t.Errorf("%s 读取了未登记的环境变量 %s——先补 req:cli-contract#env-contract-table 契约表与本表", rel, name)
			}
		}
	}
	if found == 0 {
		t.Fatal("TS 资产扫描没有发现任何项目自有环境变量读取——扫描器可能坏了，而不是仓库变干净了")
	}
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// TestDynamicEnvReadsStayContracted 覆盖常量间接读取点：
// os.Getenv(某常量) 静态扫描不可见，唯一防线是把常量字面量钉在源文件里。
// 常量改名（而非加新读取）时这里会红，提示同步 req:cli-contract#env-contract-table。
func TestDynamicEnvReadsStayContracted(t *testing.T) {
	root := repoRootFromTest(t)
	mustContain := map[string][]string{
		"core/internal/specrune/paths.go": {
			// 常量 EnvDeveloper / EnvContextID / EnvPlatform 的字面量定义（权威名）
			`EnvDeveloper = "SPECRUNE_DEVELOPER"`,
			`EnvContextID = "SPECRUNE_CONTEXT_ID"`,
			`EnvPlatform = "SPECRUNE_PLATFORM"`,
		},
		"core/internal/cli/lifecycle.go": {
			// 旁路开关的定义；读取只认这两个名字，无别名。
			`"SPECRUNE_ALLOW_HOMEDIR"`,
			`"SPECRUNE_ALLOW_DIRTY_UNINSTALL"`,
		},
		"core/internal/specrune/installchannel.go": {
			// 常量 LauncherEnv 的字面量定义（npm 启动器注入的渠道信号）。
			// 钉声明而不是裸串：文件注释里也写着这个名字，裸串断言在常量改名后仍会绿。
			`LauncherEnv = "SPECRUNE_LAUNCHER"`,
		},
	}
	for rel, needles := range mustContain {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s 读取失败: %v", rel, err)
		}
		for _, n := range needles {
			if !strings.Contains(string(raw), n) {
				t.Fatalf("%s 不再包含 %q——读取点常量可能已改名，请同步 req:cli-contract#env-contract-table 契约表与本测试", rel, n)
			}
		}
	}
}
