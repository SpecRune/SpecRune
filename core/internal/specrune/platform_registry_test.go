package specrune

import (
	"slices"
	"testing"

	"specrune/internal/specrune/ccplatform"
	"specrune/internal/specrune/codexplatform"
	"specrune/internal/specrune/piplatform"
)

// TestPlatformRegistryCoversBuiltins 锁 registry 的静态契约：五内置平台
// 都已注册、ID 恒按字典序。
//
// 变异点：删掉任一平台的 init() 自注册，这里红——registry 悄悄缺平台时
// 勾选框 / 旗标 / 模板表全部静默少一块，没有任何别处会报错。
func TestPlatformRegistryCoversBuiltins(t *testing.T) {
	got := PlatformIDs()
	want := []string{"claude", "codex", "dsh", "opencode", "pi"}
	if !slices.Equal(got, want) {
		t.Fatalf("内置平台注册清单 = %v，want %v（ID 字典序）", got, want)
	}
	for _, p := range Platforms() {
		if p.ConfigDir() == "" {
			t.Errorf("%s.ConfigDir() 为空", p.ID())
		}
		if len(p.Templates()) == 0 {
			t.Errorf("%s.Templates() 为空（平台至少落一个模板）", p.ID())
		}
	}
}

// TestPlatformOfTemplateDerivesFromRegistry 模板归属从平台 ConfigDir 派生：
// 各平台的模板归自己、共享根归 shared、陌生路径归空串。
func TestPlatformOfTemplateDerivesFromRegistry(t *testing.T) {
	for _, p := range Platforms() {
		for path := range p.Templates() {
			if got := PlatformOfTemplate(path); got != p.ID() {
				t.Errorf("PlatformOfTemplate(%q) = %q，want %q", path, got, p.ID())
			}
			break // 每平台验一条落位即可；全量一致由 Install 测试背书
		}
	}
	if got := PlatformOfTemplate(SharedSkillDir + "/x/y"); got != PlatformShared {
		t.Errorf("共享根归属 = %q，want %q", got, PlatformShared)
	}
	if got := PlatformOfTemplate(".unknown-dir/x"); got != "" {
		t.Errorf("陌生路径归属 = %q，want 空串", got)
	}
}

// TestAllManagedDirsOrder 受管目录表的结构契约：`.specrune` 首位（卸载
// 顺序依赖）、各平台目录中段、`.agents` 共享根收尾。
func TestAllManagedDirsOrder(t *testing.T) {
	dirs := AllManagedDirs()
	if len(dirs) < 4 || dirs[0] != DirWorkflow {
		t.Fatalf("受管目录表首位应是 .specrune（卸载顺序依赖），got %v", dirs)
	}
	if last := dirs[len(dirs)-1]; last != agentsSharedDir {
		t.Errorf("受管目录表末位应是 .agents 共享根，got %q", last)
	}
	for _, p := range Platforms() {
		if !slices.Contains(dirs, p.ConfigDir()) {
			t.Errorf("平台 %s 的配置目录 %q 不在受管目录表", p.ID(), p.ConfigDir())
		}
	}
}

// TestStructuredFileSpecsFromRegistry 结构化擦除表恰好由申报了 spec 的
// 平台组成：pi / claude / codex 各一条，OpenCode 申报 nil 不出现。
func TestStructuredFileSpecsFromRegistry(t *testing.T) {
	specs := BuildStructuredFileSpecs()
	want := []string{piplatform.SettingsPath, ccplatform.SettingsPath, codexplatform.HooksPath}
	if len(specs) != len(want) {
		t.Fatalf("结构化文件表 = %d 条，want %d（恰好 pi+claude+codex）", len(specs), len(want))
	}
	for _, path := range want {
		spec, ok := specs[path]
		if !ok {
			t.Errorf("结构化文件表缺 %q", path)
			continue
		}
		if spec.Scrub == nil || spec.Reason == "" {
			t.Errorf("%q 的 spec 不完整（Scrub / Reason）", path)
		}
	}
}
