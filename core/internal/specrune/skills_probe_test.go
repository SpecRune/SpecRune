package specrune

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writeSkillsManifestForProbe 落一份合法清单，供 InstalledSkillsAdapters 读。
func writeSkillsManifestForProbe(t *testing.T, path string, scope string, adapters ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建清单目录失败: %v", err)
	}
	m := &SkillsManifest{Version: SkillsManifestVersion, Scope: scope, Adapters: adapters}
	if err := SaveSkillsManifest(path, m); err != nil {
		t.Fatalf("写清单 %s 失败: %v", path, err)
	}
}

func TestInstalledSkillsAdaptersEmptyManifests(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	root := t.TempDir()

	if got := InstalledSkillsAdapters(root); len(got) != 0 {
		t.Fatalf("两处清单都不存在时应为空，得到 %v", got)
	}
}

func TestInstalledSkillsAdaptersUnionOfScopes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	root := t.TempDir()

	writeSkillsManifestForProbe(t, ProjectSkillsManifestPath(root), SkillsScopeProject, "pi")
	globalPath := filepath.Join(home, ".agents", "skills", GlobalSkillsManifestName)
	writeSkillsManifestForProbe(t, globalPath, SkillsScopeGlobal, "codex", "pi")

	want := []string{"codex", "pi"}
	if got := InstalledSkillsAdapters(root); !reflect.DeepEqual(got, want) {
		t.Fatalf("并集 = %v，应为 %v（去重且排序）", got, want)
	}

	broken := ProjectSkillsManifestPath(root)
	if err := os.WriteFile(broken, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("写坏清单失败: %v", err)
	}
	wantAfter := []string{"codex", "pi"}
	if got := InstalledSkillsAdapters(root); !reflect.DeepEqual(got, wantAfter) {
		t.Fatalf("项目清单损坏时应只剩全局结果，得到 %v", got)
	}
}
