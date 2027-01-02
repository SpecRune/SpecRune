package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"specrune/internal/disk"
)

// doctor_cli.go 检查四个宿主是否都指向同一份共享 CLI。
//
// 插件包不再自带二进制之后，hook 命令、注入路径、状态 cliPath 都该指向同一个
// 可执行文件。doctor 不 spawn 任何外部程序，也不假设"当前进程的路径 == 宿主
// 记录的路径"——npm 全局安装暴露的是 JS 启动器，进程映像却是平台二进制，比
// 路径只会制造假阳性。真正要守的不变式是：同一个仓库里各宿主记录的是同一个
// 存在的文件，且没有留下被删依赖的空壳。

// PluginCLIRecord 是一个宿主记录的 CLI 落点。
type PluginCLIRecord struct {
	Adapter string
	CLIPath string
	Version string
}

// ReadPluginCLIRecords 读出全部宿主的记录，按 adapter 名排序保证输出稳定。
// 读不懂或没有 cliPath 的文件跳过：记录损坏不是 doctor 要拦的错，
// 缺 cliPath 是旧版安装（那时二进制在宿主目录里），由记录比对单独提示。
func ReadPluginCLIRecords(repoRoot string) []PluginCLIRecord {
	// SpecruneDir 已经是 `<root>/.specrune/.state`，这里只拼 plugins。
	dir := filepath.Join(disk.SpecruneDir(repoRoot), "plugins")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]PluginCLIRecord, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		adapter := strings.TrimSuffix(entry.Name(), ".json")
		if !isAdapterName(adapter) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var record struct {
			CLIPath string `json:"cliPath"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			continue
		}
		out = append(out, PluginCLIRecord{Adapter: adapter, CLIPath: record.CLIPath, Version: record.Version})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Adapter < out[j].Adapter })
	return out
}

// isAdapterName 只接受 [a-z0-9-]+，避免把备份文件或编辑器临时文件当适配器。
func isAdapterName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// sameCLIPath 比对两个路径是否指向同一个文件。大小写（Windows 不敏感）、
// 分隔符混用、以及 symlink 都要归一——否则同一份 CLI 换个写法就成"不一致"。
func sameCLIPath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	na := filepath.Clean(a)
	nb := filepath.Clean(b)
	if runtime.GOOS == "windows" && strings.EqualFold(na, nb) {
		return true
	}
	if na == nb {
		return true
	}
	if ra, err := os.Stat(na); err == nil {
		if rb, err := os.Stat(nb); err == nil && os.SameFile(ra, rb) {
			return true
		}
	}
	return false
}

// DoctorSharedCLI 检查各宿主记录的 cliPath 是否收敛到同一个存在的文件。
//
// 两类事故各一条 warning：
//   - 某个宿主没记 cliPath（旧版安装）或记的文件已经不在了；
//   - 各宿主记的不是同一个文件——通常是升级时只重装了其中几个。
//
// 另外对每条记录顺带提示被删依赖留下的空壳：删除依赖后 npm 不清理，
// `node_modules/<插件包>/node_modules/specrune` 会一直占着几十 MB。
// 递归删目录不归 doctor 管，只给路径。
func DoctorSharedCLI(repoRoot string, res *DoctorResult) {
	records := ReadPluginCLIRecords(repoRoot)
	if len(records) == 0 {
		return
	}

	// 按归一后的路径分组，同时记下谁指向哪里，方便一次说清。
	type group struct {
		path    string
		hosts   []string
		deleted bool
	}
	groups := make([]*group, 0, len(records))
	find := func(path string) *group {
		for _, g := range groups {
			if sameCLIPath(g.path, path) {
				return g
			}
		}
		return nil
	}
	for _, record := range records {
		if record.CLIPath == "" {
			res.Warnings = append(res.Warnings, sharedCLIRecordWarning(record.Adapter))
			continue
		}
		g := find(record.CLIPath)
		if g == nil {
			g = &group{path: record.CLIPath}
			groups = append(groups, g)
		}
		g.hosts = append(g.hosts, record.Adapter)
		if _, err := os.Stat(record.CLIPath); err != nil {
			g.deleted = true
		}
		res.Warnings = append(res.Warnings, legacyNestedCLIHints(record.CLIPath)...)
	}

	for _, g := range groups {
		if g.deleted {
			res.Warnings = append(res.Warnings, sharedCLIMissingFileWarning(g.hosts, g.path))
		}
	}
	if len(groups) > 1 {
		parts := make([]string, 0, len(groups))
		for _, g := range groups {
			parts = append(parts, strings.Join(g.hosts, "/")+"→"+g.path)
		}
		res.Warnings = append(res.Warnings, sharedCLIMismatchWarning(strings.Join(parts, "；")))
	}
}

// legacyNestedCLIHints 顺着旧记录找出被删依赖留下的空壳。
func legacyNestedCLIHints(recordedCLIPath string) []string {
	pkgRoot := filepath.Dir(filepath.Dir(filepath.Clean(recordedCLIPath)))
	modules := filepath.Dir(pkgRoot)
	if filepath.Base(modules) != "node_modules" {
		return nil
	}
	leftover := filepath.Join(modules, "specrune")
	if info, err := os.Stat(leftover); err != nil || !info.IsDir() {
		return nil
	}
	return []string{
		"遗留的旧版 CLI 副本: " + leftover + "（插件包已不带 specrune 依赖，它可以删除）",
	}
}

func sharedCLIMismatchWarning(detail string) string {
	return "各宿主指向的 CLI 不一致（" + detail +
		"）；重跑对应宿主的 install（--scope project）把它们指到同一份"
}

func sharedCLIMissingFileWarning(hosts []string, path string) string {
	return "宿主 " + strings.Join(hosts, "/") + " 记录的 CLI " + path +
		" 不存在；重跑该宿主的 install（--scope project）"
}

func sharedCLIRecordWarning(adapter string) string {
	return "宿主 " + adapter + " 没有记录 CLI 路径（旧版安装）；重跑 specrune-" + adapter +
		" install（--scope project）把它接到共享 CLI"
}
