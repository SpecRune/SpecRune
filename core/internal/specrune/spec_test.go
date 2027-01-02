package specrune

import (
	"path/filepath"
	"testing"

	"specrune/internal/config"
)

// spec_test.go 锁住 LoadSpecFile 的路径推导（req:core/disk-format#spec-frontmatter）。
//
// 两种布局都要支持：单仓库 `.specrune/spec/<layer>/<file>.md`（四段）与 monorepo
// `.specrune/spec/<pkg>/<layer>/<file>.md`（五段）。旧守卫 `len(parts) >= 5` 按
// 五段写成，而单仓库只切出四段——整个推导块永不执行，Layer 恒空、`specs` 列表里
// 层列永远为空；旧内层 `>= 6` 阈值又把五段 monorepo 误判成单仓库。

// TestLoadSpecFileDerivesLayerFromRealLayout 钉住单仓库四段布局下的层推导。
func TestLoadSpecFileDerivesLayerFromRealLayout(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".specrune/spec/backend/disk-format.md", "# 磁盘格式\n")
	writeFileT(t, root, ".specrune/spec/requirements/sessions-memory.md", "# 会话记忆\n")
	writeFileT(t, root, ".specrune/spec/guides/index.md", "# 指南\n")

	cases := map[string]string{
		".specrune/spec/backend/disk-format.md":          "backend",
		".specrune/spec/requirements/sessions-memory.md": "requirements",
		".specrune/spec/guides/index.md":                 "guides",
	}
	for rel, wantLayer := range cases {
		sf := LoadSpecFile(root, filepath.Join(root, filepath.FromSlash(rel)))
		if sf.Layer != wantLayer {
			t.Errorf("%s: Layer = %q，期望 %q", rel, sf.Layer, wantLayer)
		}
		// 单仓库无包层。
		if sf.Package != "" {
			t.Errorf("%s: Package 应为空，实际 %q", rel, sf.Package)
		}
	}
}

// TestLoadSpecFileDerivesPackageAndLayerForMonorepo 钉住 monorepo 五段布局：
// `.specrune/spec/<pkg>/<layer>/<file>.md` → Package = 包名、Layer = 层。
//
// 工具支持 monorepo（SpecDir(root, pkg) 把包名拼在 spec 之下，disk-format.md 明写
// 该布局同时是包名与层的推导来源），这条是活的用户场景——删掉五段分支等于让
// monorepo 的 Package/Layer 永远推不出来。
func TestLoadSpecFileDerivesPackageAndLayerForMonorepo(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".specrune/spec/core/backend/disk-format.md", "# 磁盘格式\n")
	writeFileT(t, root, ".specrune/spec/api/requirements/sessions-memory.md", "# 会话记忆\n")

	cases := []struct{ rel, wantPkg, wantLayer string }{
		{".specrune/spec/core/backend/disk-format.md", "core", "backend"},
		{".specrune/spec/api/requirements/sessions-memory.md", "api", "requirements"},
	}
	for _, c := range cases {
		sf := LoadSpecFile(root, filepath.Join(root, filepath.FromSlash(c.rel)))
		if sf.Package != c.wantPkg || sf.Layer != c.wantLayer {
			t.Errorf("%s: Package/Layer = %q/%q，期望 %q/%q", c.rel, sf.Package, sf.Layer, c.wantPkg, c.wantLayer)
		}
	}
}

// TestLoadSpecFileLayerReachableThroughListSpecs 钉住消费点：`specs` 列表（
// ListSpecs → ipc.SpecEntry）能看到正确的 Layer，不再显示空层。
func TestLoadSpecFileLayerReachableThroughListSpecs(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeFileT(t, root, ".specrune/spec/backend/a.md", "# A\n")
	writeFileT(t, root, ".specrune/spec/backend/index.md", "# Backend\n")

	specs := ListSpecs(root, &config.Config{}, "")
	var found bool
	for _, sf := range specs {
		if filepath.ToSlash(sf.Path) == ".specrune/spec/backend/a.md" {
			found = true
			if sf.Layer != "backend" {
				t.Fatalf("ListSpecs 里 a.md 的 Layer = %q，期望 backend", sf.Layer)
			}
		}
	}
	if !found {
		t.Fatal("ListSpecs 未列出 backend/a.md")
	}
}
