package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestPluginPackagesMatchPluginManifests 是白名单的防漂移闸：pluginPackageName 只放行
// 名单内的宿主，包名必须与仓库里各插件自己声明的 name 逐个对上。新增宿主而忘了登记，
// 跟随链与 `specrune upgrade` 会静默跳过它——这里让它在单测里先红。
func TestPluginPackagesMatchPluginManifests(t *testing.T) {
	manifests, err := filepath.Glob(filepath.Join("..", "..", "..", "plugins", "*", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifests) == 0 {
		t.Fatal("没找到 plugins/*/package.json：白名单必须对着真实清单核对")
	}
	declared := map[string]string{}
	for _, manifest := range manifests {
		raw, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		var pkg struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &pkg); err != nil || pkg.Name == "" {
			t.Fatalf("%s 读不出 name: %v", manifest, err)
		}
		declared[filepath.Base(filepath.Dir(manifest))] = pkg.Name
	}
	normalize := func(m map[string]string) []string {
		out := make([]string, 0, len(m))
		for adapter, pkg := range m {
			out = append(out, adapter+"="+pkg)
		}
		slices.Sort(out)
		return out
	}
	if got, want := normalize(pluginPackages), normalize(declared); !slices.Equal(got, want) {
		t.Fatalf("白名单与 plugins/*/package.json 不一致:\n got %v\nwant %v", got, want)
	}
}

// TestPluginPackagesSortedNamesForHelpText 钉住帮助文案里的包名清单：白名单里的包名
// 一个不少、按字典序。手抄清单时漏掉的向来是带 -host 后缀的 dsh。
func TestPluginPackagesSortedNamesForHelpText(t *testing.T) {
	want := []string{"specrune-claude", "specrune-codex", "specrune-dsh-host", "specrune-opencode", "specrune-pi"}
	if got := pluginPackageNames(); !slices.Equal(got, want) {
		t.Fatalf("pluginPackageNames() = %v, want %v", got, want)
	}
}

// TestPluginPackageNameOnlyAdmitsKnownAdapters 钉住信任边界：名单外的任何写法都拿不到
// 包名——没有默认拼接（specrune-<adapter>）、不忽略大小写、不吃路径片段。
func TestPluginPackageNameOnlyAdmitsKnownAdapters(t *testing.T) {
	for adapter, pkg := range pluginPackages {
		if got, ok := pluginPackageName(adapter); !ok || got != pkg {
			t.Errorf("pluginPackageName(%q) = %q, %v; want %q, true", adapter, got, ok, pkg)
		}
	}
	for _, adapter := range []string{"", "evil", "opencode ", "OpenCode", "dsh-host", "specrune-pi", "..", "opencode/../pi", "pi\x00"} {
		if got, ok := pluginPackageName(adapter); ok {
			t.Errorf("pluginPackageName(%q) 竟放行并返回 %q", adapter, got)
		}
	}
}

// TestPluginHostRootsCoverEveryProjectCapableAdapter 是孤儿判定的防漂移闸：白名单里
// 除 dsh（只支持 global）之外的宿主都必须有 project 宿主根，否则孤儿状态永远认不出来，
// 自动跟随会把它装回项目（2026-12-14 事故：迁移到 global 后残留 opencode.json）。
func TestPluginHostRootsCoverEveryProjectCapableAdapter(t *testing.T) {
	for adapter, root := range pluginHostRoots {
		if _, ok := pluginPackages[adapter]; !ok {
			t.Fatalf("%s 不在白名单里，孤儿判定不会走到它", adapter)
		}
		if root == "" || filepath.IsAbs(root) || strings.HasPrefix(root, "/") || strings.Contains(root, "..") {
			t.Fatalf("%s 的宿主根 %q 不是项目内相对目录", adapter, root)
		}
	}
	var got []string
	for adapter := range pluginHostRoots {
		got = append(got, adapter)
	}
	slices.Sort(got)
	if want := []string{"claude", "codex", "opencode", "pi"}; !slices.Equal(got, want) {
		t.Fatalf("有 project 落点的宿主 = %v, want %v", got, want)
	}
	if _, ok := pluginHostRoots["dsh"]; ok {
		t.Fatal("dsh 只支持 global scope，不应有 project 宿主根")
	}
}

// TestPluginInstalledInProjectBoundaries 钉住孤儿判据：宿主根目录与登记文件同时决定
// 一个 project 安装是否还存在，状态文件里的路径不可信。
func TestPluginInstalledInProjectBoundaries(t *testing.T) {
	root := t.TempDir()
	if pluginInstalledInProject(root, "opencode", nil) {
		t.Fatal("宿主根目录不存在时应判孤儿")
	}
	hostRoot := filepath.Join(root, ".opencode")
	if err := os.MkdirAll(filepath.Join(hostRoot, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !pluginInstalledInProject(root, "opencode", nil) {
		t.Fatal("没有 files 的旧状态只认目录：目录在就不算孤儿")
	}
	missing := []pluginStateFile{{Path: "plugins/specrune.ts"}, {Path: "agents/specrune-check.md"}}
	if pluginInstalledInProject(root, "opencode", missing) {
		t.Fatal("登记文件全不存在时应判孤儿")
	}
	// 越界路径即使真指向一个存在的文件，也不算安装证据（状态文件内容不可信）。
	outside := filepath.Join(root, "escape.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	escapes := []pluginStateFile{{Path: "../escape.txt"}, {Path: `..\escape.txt`}, {Path: "/etc/passwd"}, {Path: ""}}
	if pluginInstalledInProject(root, "opencode", escapes) {
		t.Fatal("越界或绝对路径不能当安装证据")
	}
	if err := os.WriteFile(filepath.Join(hostRoot, "plugins", "specrune.ts"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !pluginInstalledInProject(root, "opencode", missing) {
		t.Fatal("至少一个登记文件还在就不算孤儿")
	}
	if !pluginInstalledInProject(root, "dsh", missing) {
		t.Fatal("表外的 adapter 不做孤儿判定，沿用原行为")
	}
}

// TestNpxInstallCommandShape 钉住拼给 npx 的命令：包名与版本钉成一个实参、scope 与项目根
// 固定；手工命令是同一条命令的可读形态，路径带空格时加引号。
func TestNpxInstallCommandShape(t *testing.T) {
	root := string(filepath.Separator) + "proj"
	wantArgs := []string{"--yes", "specrune-pi@0.13.0", "install", "--scope", "project", "--dir", root}
	if got := npxInstallArgs("specrune-pi", "0.13.0", root); !slices.Equal(got, wantArgs) {
		t.Fatalf("npxInstallArgs = %v, want %v", got, wantArgs)
	}
	npx := autoUpdateInstaller{path: "npx", viaCmd: true}
	got := npxInstallCommand("pi", "specrune-pi", "0.13.0", root, npx)
	if got.adapter != "pi" || got.path != "npx" || !got.viaCmd || got.dir != root || !slices.Equal(got.args, wantArgs) {
		t.Fatalf("npxInstallCommand = %+v", got)
	}
	if got.manual != "npx --yes specrune-pi@0.13.0 install --scope project --dir "+root {
		t.Fatalf("manual = %q", got.manual)
	}
	spaced := string(filepath.Separator) + "my project"
	if got := manualNpxInstall("specrune-pi", "1.2.3", spaced); got != `npx --yes specrune-pi@1.2.3 install --scope project --dir "`+spaced+`"` {
		t.Fatalf("带空格的项目根应加引号: %q", got)
	}
	if !strings.Contains(npxMissingHint, "Node.js") || !strings.Contains(unknownPluginReason, "跳过") {
		t.Fatalf("给用户看的两句固定文案变了: %q / %q", npxMissingHint, unknownPluginReason)
	}
	// dsh 是自管宿主：不在 npx 安装器的候选名单里，引导文案也用「DSH 插件管理器」。
	if !pluginSelfManaged("dsh") || pluginSelfManaged("pi") {
		t.Fatalf("pluginSelfManaged 判据不对: dsh=%v pi=%v", pluginSelfManaged("dsh"), pluginSelfManaged("pi"))
	}
	if slices.Contains(pluginInstallerPackageNames(), "specrune-dsh-host") {
		t.Fatalf("dsh 的包名不该出现在 npx 安装器包名清单里: %v", pluginInstallerPackageNames())
	}
}
