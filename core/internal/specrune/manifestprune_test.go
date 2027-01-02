package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
)

// 本测试接管 .specrune/spec/core/{disk-format,manifest-diff,injection-chain-impl}.md
// 里关于清单/版本写入的散文：
//   - 清单 schema 恒为 { "__version": 2, "hashes": {...} }，键恒为 POSIX；
//   - 没有 __version 的旧扁平格式一律判污染，不做猜测式迁移；
//   - 剪枝只保留能追溯到的键；
//   - .version 是版本文件的唯一名字。

func TestManifestSchemaIsVersionedAndPosix(t *testing.T) {
	dir := t.TempDir()
	hashes := TemplateHashes{`.agents\skills\a.md`: "h1", ".agents/skills/b.md": "h2"}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatalf("save: %v", err)
	}
	raw, err := os.ReadFile(HashesPath(dir))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got, state := LoadManifest(dir)
	if state != ManifestOK {
		t.Fatalf("state = %v, want ManifestOK", state)
	}
	if _, ok := got[".agents/skills/a.md"]; !ok {
		t.Fatalf("反斜杠键未被归一化: %#v", got)
	}
	for k := range got {
		if filepath.ToSlash(k) != k {
			t.Errorf("清单键必须是 POSIX: %q", k)
		}
	}
	// schema 的文本契约：__version 字段必须在盘上，且值为 2。
	var parsed struct {
		Version *int `json:"__version"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Version == nil || *parsed.Version != 2 {
		t.Fatalf("落盘缺 __version:2（%v）: %s", err, raw)
	}
}

func TestManifestUnversionedFlatFormatIsCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	// 旧扁平格式：没有 __version，直接是一张表。
	if err := os.WriteFile(HashesPath(dir), []byte(`{".pi/skills/x.md":"h"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, state := LoadManifest(dir); state != ManifestCorrupt {
		t.Fatalf("无 __version 的旧格式必须是 ManifestCorrupt，got %v", state)
	}
	if got := LoadHashes(dir); len(got) != 0 {
		t.Fatalf("污染清单不得被当成可用清单，got %#v", got)
	}
}

func TestPruneKeepsOnlyTracedKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	// 一个用户自己的文件：不在模板集合里，也不在任何未完成迁移的源根下。
	userFile := ".agents/skills/user-own.md"
	if err := os.MkdirAll(filepath.Join(dir, ".agents", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(userFile)), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	hashes := TemplateHashes{userFile: "h", "no/such/template.md": "h2"}
	persist := false
	res, err := PruneOrphanManifestKeys(dir, hashes, PruneOptions{Persist: &persist})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if len(res.Hashes) != 0 {
		t.Fatalf("追不到来源的键必须被剪掉，留下 %#v", res.Hashes)
	}
	if len(res.Pruned) != 2 {
		t.Fatalf("Pruned = %#v", res.Pruned)
	}
}
