package specrune

import (
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/ocplatform"
)

// 本文件的守护对象：清单失效不得被读成「本工具什么都没装」。
// 契约见 req:backend/storage-guidelines#manifest-read-states 与
// req:backend/storage-guidelines#platform-detection。

// TestLoadManifestDistinguishesCorruptFromAbsent：三态必须可分。
func TestLoadManifestDistinguishesCorruptFromAbsent(t *testing.T) {
	dir := t.TempDir()
	if _, state := LoadManifest(dir); state != ManifestAbsent {
		t.Fatalf("没有清单文件时应为 ManifestAbsent，得到 %v", state)
	}
	if err := os.MkdirAll(filepath.Join(dir, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, DirWorkflow, FileHashes), "{ not json")
	if _, state := LoadManifest(dir); state != ManifestCorrupt {
		t.Fatalf("非法 JSON 应为 ManifestCorrupt，得到 %v", state)
	}
	// 旧扁平格式（无 __version）同样是「存在但读不懂」，不得静默丢弃。
	writeFile(t, filepath.Join(dir, DirWorkflow, FileHashes), `{"a.md":"deadbeef"}`)
	if _, state := LoadManifest(dir); state != ManifestCorrupt {
		t.Fatalf("旧扁平格式应为 ManifestCorrupt，得到 %v", state)
	}
	// 合法 v2 清单。
	if err := SaveHashes(dir, TemplateHashes{"a.md": ComputeHash("x")}); err != nil {
		t.Fatal(err)
	}
	if _, state := LoadManifest(dir); state != ManifestOK {
		t.Fatalf("合法清单应为 ManifestOK，得到 %v", state)
	}
}

// TestUnverifiedAnalysisNeverReportsUserDeleted：清单不可用时不得判「用户删除」。
//
// 这是本缺陷的另一半：清单丢了却把缺失读成「用户明确删除」，等于把该补的文件
// 永久钉死在不补的状态。
func TestUnverifiedAnalysisNeverReportsUserDeleted(t *testing.T) {
	dir := t.TempDir()
	hashes := TemplateHashes{"a.md": ComputeHash("v1")}
	templates := map[string]string{"a.md": "v1", "b.md": "v2"}
	// a.md 在磁盘上缺失，清单登记过：可信态判 user-deleted，不可信态判 new。
	trusted, err := AnalyzeChanges(dir, hashes, templates, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(trusted.UserDeleted) != 1 {
		t.Fatalf("可信清单下 a.md 应判 user-deleted，实际 %+v", trusted.UserDeleted)
	}
	unverified, err := AnalyzeChangesUnverified(dir, hashes, templates, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(unverified.UserDeleted) != 0 {
		t.Fatalf("清单不可用时不得产生 user-deleted，实际 %+v", unverified.UserDeleted)
	}
	if len(unverified.New) != 2 {
		t.Fatalf("清单不可用时缺失文件应全部判 new，实际 %d 个", len(unverified.New))
	}
}

// TestCorruptManifestStillYieldsFullTemplateSet：清单损坏时模板集合不得坍缩。
//
// 缺陷形态：ConfiguredPlatforms 只读清单 → 清单损坏 → 全平台失配 → 模板集合
// 只剩 config.yaml / workflow.md，update 认不出几乎任何受管文件。
//
// 清单判据失效后，平台改由「我方痕迹」认领：init 落的插件本体就是那个痕迹，
// 所以这里用「清单损坏 + 痕迹存在」的形态守住同一句断言。
func TestCorruptManifestStillYieldsFullTemplateSet(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "opencode"}); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(root, filepath.FromSlash(ocplatform.PluginRelPath))) {
		t.Fatal("前置条件失败：init 应落下 opencode 插件痕迹")
	}
	writeFile(t, filepath.Join(root, DirWorkflow, FileHashes), "corrupted")
	if _, state := LoadManifest(root); state != ManifestCorrupt {
		t.Fatalf("前置条件失败：清单应为 ManifestCorrupt，得到 %v", state)
	}

	set := UpdateTemplateSet(root)
	for _, s := range assets.Skills() {
		p := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		if _, ok := set[p]; !ok {
			t.Fatalf("清单损坏时共享技能模板 %s 仍应纳入更新", p)
		}
	}
}

// TestUpdateSetCoversSkillMissingFromManifest：清单缺条目不等于该文件不该存在。
//
// 缺陷形态（用户报告）：清单里一条都没有的技能，永远不会进模板集合，于是
// update 看不见它、更不会补它。
func TestUpdateSetCoversSkillMissingFromManifest(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "opencode"}); err != nil {
		t.Fatal(err)
	}
	skills := assets.Skills()
	if len(skills) == 0 {
		t.Skip("没有内嵌技能资产")
	}
	victim := SharedSkillDir + "/" + skills[0].Name + "/" + skills[0].Rel

	hashes := LoadHashes(root)
	delete(hashes, victim)
	if err := SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}
	if _, ok := UpdateTemplateSet(root)[victim]; !ok {
		t.Fatalf("清单缺条目的技能文件 %s 仍应进模板集合（应被补装）", victim)
	}
}
