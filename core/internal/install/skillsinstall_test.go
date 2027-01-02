package install

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/install/assets"
)

// skillsinstall_test.go 覆盖数据层的 scope 矩阵、清单所有权、链接回退与项目
// 删除面。CLI 的形状由 cli 包的 skills_test.go 覆盖。

func skillsTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	return home
}

// skillsTestProject 建一个已落 `.specrune/` 的项目根。
//
// 不调用 project.InitProject：install 包不得反向 import project（方向是
// project → install）。技能安装与更新只读 `.specrune/` 下的清单与哈希，
// 这里落到它实际读到的目录即可。
func skillsTestProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatalf("建 .specrune/ 失败: %v", err)
	}
	return root
}

func TestResolveSkillsTargetsMatrix(t *testing.T) {
	home := skillsTestHome(t)
	t.Setenv("DSH_HOME", "")
	project := t.TempDir()

	cases := []struct {
		name        string
		opts        SkillsOptions
		wantScope   string
		wantShared  string
		wantExtras  []string
		wantWarning string
	}{
		{
			name:       "opencode global 写原生目录",
			opts:       SkillsOptions{Adapter: "opencode", Scope: SkillsScopeGlobal, Dir: project},
			wantScope:  SkillsScopeGlobal,
			wantShared: filepath.Join(home, ".config", "opencode", "skills"),
		},
		{
			name:       "pi project 只写项目共享根",
			opts:       SkillsOptions{Adapter: "pi", Scope: SkillsScopeProject, Dir: project},
			wantScope:  SkillsScopeProject,
			wantShared: filepath.Join(project, ".agents", "skills"),
		},
		{
			name:       "dsh project 写项目共享根",
			opts:       SkillsOptions{Adapter: "dsh", Scope: SkillsScopeProject, Dir: project, SkillsDir: filepath.Join(project, "dsh-skills")},
			wantScope:  SkillsScopeProject,
			wantShared: filepath.Join(project, ".agents", "skills"),
		},
		{
			name:       "dsh 默认 DSH_HOME/skills",
			opts:       SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, Dir: project},
			wantScope:  SkillsScopeGlobal,
			wantShared: filepath.Join(home, ".dsh", "skills"),
		},
		{
			name:       "codex global 仍是共享根",
			opts:       SkillsOptions{Adapter: "codex", Scope: SkillsScopeGlobal, Dir: project},
			wantScope:  SkillsScopeGlobal,
			wantShared: filepath.Join(home, ".agents", "skills"),
		},
	}
	t.Setenv("DSH_HOME", filepath.Join(home, "dsh-home"))
	cases[3].wantShared = filepath.Join(home, "dsh-home", "skills")

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveSkillsTargets(tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if got.Scope != tc.wantScope {
				t.Fatalf("scope = %q，期望 %q", got.Scope, tc.wantScope)
			}
			if !sameSkillsPath(got.SharedRoot, tc.wantShared) {
				t.Fatalf("sharedRoot = %q，期望 %q", got.SharedRoot, tc.wantShared)
			}
			if len(got.ExtraRoots) != len(tc.wantExtras) {
				t.Fatalf("extraRoots = %#v，期望 %v", got.ExtraRoots, tc.wantExtras)
			}
			for i, want := range tc.wantExtras {
				if !sameSkillsPath(got.ExtraRoots[i].Root, want) {
					t.Fatalf("extraRoots[%d] = %q，期望 %q", i, got.ExtraRoots[i].Root, want)
				}
			}
			if tc.wantWarning != "" {
				found := false
				for _, w := range got.Warnings {
					if strings.Contains(w, tc.wantWarning) {
						found = true
					}
				}
				if !found {
					t.Fatalf("warnings 应包含 %q，实际 %v", tc.wantWarning, got.Warnings)
				}
			}
		})
	}
}

func TestInstallSkillsMigratesLegacyGlobalToNative(t *testing.T) {
	for _, tc := range []struct {
		name       string
		adapters   []string
		wantLegacy bool
	}{
		{name: "仅 DSH 拥有时清理旧文件", adapters: []string{"dsh"}, wantLegacy: false},
		{name: "Codex 仍拥有时保留旧文件", adapters: []string{"codex", "dsh"}, wantLegacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := skillsTestHome(t)
			legacyRoot := filepath.Join(home, ".agents", "skills")
			content := assetContent(t, "specrune-next", "SKILL.md")
			legacyFile := filepath.Join(legacyRoot, "specrune-next", "SKILL.md")
			if err := os.MkdirAll(filepath.Dir(legacyFile), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(legacyFile, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			legacyManifest := &SkillsManifest{
				Version:  SkillsManifestVersion,
				Scope:    SkillsScopeGlobal,
				Adapters: tc.adapters,
				Files: []SkillsManifestFile{{
					Path: "specrune-next/SKILL.md", SHA256: ComputeHash(content),
				}},
			}
			if err := SaveSkillsManifest(filepath.Join(legacyRoot, GlobalSkillsManifestName), legacyManifest); err != nil {
				t.Fatal(err)
			}
			if _, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal}); err != nil {
				t.Fatal(err)
			}
			native := filepath.Join(home, ".dsh", "skills")
			if _, err := os.Stat(filepath.Join(native, "specrune-next", "SKILL.md")); err != nil {
				t.Fatalf("原生目录应写入技能: %v", err)
			}
			_, statErr := os.Stat(legacyFile)
			if tc.wantLegacy && statErr != nil {
				t.Fatalf("Codex 仍拥有旧文件，不应删除: %v", statErr)
			}
			if !tc.wantLegacy && !os.IsNotExist(statErr) {
				t.Fatalf("DSH 是最后一个 owner，应删除旧文件: %v", statErr)
			}
			if tc.wantLegacy {
				manifest, ok, err := LoadSkillsManifest(filepath.Join(legacyRoot, GlobalSkillsManifestName))
				if err != nil || !ok || !slices.Equal(manifest.Adapters, []string{"codex"}) {
					t.Fatalf("旧清单应只留下 codex: ok=%v err=%v manifest=%#v", ok, err, manifest)
				}
			} else if _, err := os.Stat(filepath.Join(legacyRoot, GlobalSkillsManifestName)); !os.IsNotExist(err) {
				t.Fatalf("最后一个 owner 迁移后旧清单应删除: %v", err)
			}
		})
	}
}

func TestInstallSkillsProjectIsIdempotentAndUpdateVisible(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)

	first, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Created) == 0 {
		t.Fatal("首次安装应有 created")
	}
	manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("项目清单应存在: ok=%v err=%v", ok, err)
	}
	if manifest.Scope != SkillsScopeProject || len(manifest.Files) == 0 {
		t.Fatalf("清单内容异常: %#v", manifest)
	}

	second, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Created) != 0 || len(second.Updated) != 0 {
		t.Fatalf("重复安装应幂等，实际 created=%d updated=%d", len(second.Created), len(second.Updated))
	}
	if len(second.Skipped) == 0 {
		t.Fatal("重复安装应把文件计入 skipped")
	}

	set := UpdateTemplateSet(root)
	for _, s := range assets.Skills() {
		if _, ok := set[SharedSkillDir+"/"+s.Name+"/"+s.Rel]; !ok {
			t.Fatalf("项目清单存在时 update 模板集合应含 %s/%s", s.Name, s.Rel)
		}
	}
}

// 旧版模板（用户没改过）在安装时应当自动更新，而不是被当成用户改动、逼
// 用户对整个技能根 --force。基线来自技能清单本身，或旧版 init/update 留在
// 项目根的 .template-hashes.json。
func TestInstallSkillsUpdatesUnmodifiedOutdatedFile(t *testing.T) {
	skillsTestHome(t)
	skill := assets.Skills()[0]
	key := SharedSkillDir + "/" + skill.Name + "/" + skill.Rel

	cases := []struct {
		name  string
		setup func(t *testing.T, root string)
	}{
		{
			name: "技能清单基线",
			setup: func(t *testing.T, root string) {
				t.Helper()
				manifest := &SkillsManifest{
					Version:  SkillsManifestVersion,
					Scope:    SkillsScopeProject,
					Adapters: []string{"opencode"},
					Files:    []SkillsManifestFile{{Path: key, SHA256: ComputeHash("old template\n")}},
				}
				if err := SaveSkillsManifest(ProjectSkillsManifestPath(root), manifest); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "旧版项目模板清单",
			setup: func(t *testing.T, root string) {
				t.Helper()
				if err := SaveHashes(root, TemplateHashes{key: ComputeHash("old template\n")}); err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := skillsTestProject(t)
			abs := filepath.Join(root, filepath.FromSlash(key))
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(abs, []byte("old template\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, root)

			res, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(res.Updated, abs) {
				t.Fatalf("未改过的旧版技能应更新，实际 updated=%v skipped=%v", res.Updated, res.Skipped)
			}
			raw, err := os.ReadFile(abs)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != skill.Content {
				t.Fatalf("技能应更新到当前模板，实际内容 %q", string(raw))
			}
		})
	}
}

func TestInstallSkillsKeepsUserModifiedFile(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	skill := assets.Skills()[0]
	key := SharedSkillDir + "/" + skill.Name + "/" + skill.Rel
	abs := filepath.Join(root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("user edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 基线是旧模板，磁盘是用户改动：两者对不上，必须保留。
	manifest := &SkillsManifest{
		Version:  SkillsManifestVersion,
		Scope:    SkillsScopeProject,
		Adapters: []string{"opencode"},
		Files:    []SkillsManifestFile{{Path: key, SHA256: ComputeHash("old template\n")}},
	}
	if err := SaveSkillsManifest(ProjectSkillsManifestPath(root), manifest); err != nil {
		t.Fatal(err)
	}

	res, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.Skipped, abs) || !slices.Contains(res.Kept, abs) {
		t.Fatalf("用户改过的技能应保留并列入 kept，实际 updated=%v kept=%v", res.Updated, res.Kept)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "user edit\n" {
		t.Fatalf("用户改动不得被覆盖，实际内容 %q", string(raw))
	}
	if len(res.Warnings) == 0 {
		t.Fatal("保留用户改动必须告警")
	}

	// --force 覆盖前先备份，用户仍能找回自己的版本。
	forced, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(forced.Updated, abs) {
		t.Fatalf("--force 应更新用户改过的文件，实际 updated=%v", forced.Updated)
	}
	backup, err := os.ReadFile(abs + ".bak")
	if err != nil {
		t.Fatalf("--force 覆盖前应备份原内容: %v", err)
	}
	if string(backup) != "user edit\n" {
		t.Fatalf("备份内容应为用户改动，实际 %q", string(backup))
	}
	if len(forced.Warnings) == 0 || !strings.Contains(strings.Join(forced.Warnings, "\n"), "备份") {
		t.Fatalf("覆盖用户改动应报告备份，实际 %v", forced.Warnings)
	}
}

func TestInstallSkillsDryRunWritesNothing(t *testing.T) {
	home := skillsTestHome(t)
	root := skillsTestProject(t)

	res, err := InstallSkills(SkillsOptions{
		Adapter: "opencode", Scope: SkillsScopeProject, Dir: root, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) == 0 {
		t.Fatal("dry-run 应报告计划创建的文件")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal("dry-run 不得创建项目 .agents")
	}
	if _, err := os.Stat(ProjectSkillsManifestPath(root)); !os.IsNotExist(err) {
		t.Fatal("dry-run 不得写项目清单")
	}
	if _, err := os.Stat(filepath.Join(home, ".agents")); !os.IsNotExist(err) {
		t.Fatal("project dry-run 不得触碰全局目录")
	}
}

func TestInstallSkillsProjectRequiresInit(t *testing.T) {
	skillsTestHome(t)
	root := t.TempDir()
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err == nil ||
		!strings.Contains(err.Error(), "specrune init") {
		t.Fatalf("未初始化目录应拒绝 project scope 安装，实际 err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal("失败的安装不得创建 .specrune")
	}
}

func TestRemoveSkillsOnlyDeletesHashMatched(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(root, ".agents", "skills", "specrune-review", "SKILL.md")
	if err := os.WriteFile(edited, []byte("user edit"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := RemoveSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(edited); err != nil {
		t.Fatal("用户改过的文件默认必须保留")
	}
	if len(res.Warnings) == 0 {
		t.Fatal("保留用户改动必须产生告警")
	}
	if _, ok, _ := LoadSkillsManifest(ProjectSkillsManifestPath(root)); !ok {
		t.Fatal("保留了文件时清单应继续存在，以便后续 --force 清理")
	}

	_, err = RemoveSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(edited); !os.IsNotExist(err) {
		t.Fatal("--force 应删除用户改过的文件")
	}
	if _, ok, _ := LoadSkillsManifest(ProjectSkillsManifestPath(root)); ok {
		t.Fatal("全部删完后清单应移除")
	}
}

func TestInstallSkillExtraFallsBackToCopy(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "specrune-next")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range assets.Skills() {
		if s.Name != "specrune-next" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(shared, filepath.FromSlash(s.Rel))), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(shared, filepath.FromSlash(s.Rel)), []byte(s.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	old := skillSymlink
	t.Cleanup(func() { skillSymlink = old })
	skillSymlink = func(oldname, newname string) error { return errors.New("no symlink privilege") }

	target := filepath.Join(t.TempDir(), "extra-host", "specrune-next")
	got, err := InstallSkillExtra(shared, target, nil, nil, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != SkillsModeCopy || got.Action != "created" {
		t.Fatalf("链接失败应回退 copy，实际 mode=%q action=%q", got.Mode, got.Action)
	}
	if len(got.Warnings) == 0 {
		t.Fatal("回退复制应告知用户")
	}
	if _, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil {
		t.Fatalf("复制回退应落下文件: %v", err)
	}
	if validMode, valid, detail := InspectSkillInstall(shared, target); validMode != SkillsModeCopy || !valid {
		t.Fatalf("副本应被识别为有效 copy: mode=%q valid=%v detail=%s", validMode, valid, detail)
	}
	// 复制形态必须带回逐文件基线，否则下一次升级无从判断副本是否被改过。
	if len(got.Files) != len(skillAssetFiles("specrune-next")) {
		t.Fatalf("复制回退应记录逐文件基线，实际 %d 条", len(got.Files))
	}
}

func TestInstallSkillExtraRebuildsDanglingLink(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "shared", "specrune-next")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	targetParent := t.TempDir()
	target := filepath.Join(targetParent, "specrune-next")
	if err := os.Symlink(filepath.Join(targetParent, "missing"), target); err != nil {
		t.Skipf("本机不允许创建符号链接，跳过悬空链接重建用例: %v", err)
	}
	got, err := InstallSkillExtra(shared, target, nil, nil, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != "updated" {
		t.Fatalf("悬空链接应被重建，实际 action=%q", got.Action)
	}
	if got.Mode != SkillsModeSymlink {
		t.Fatalf("重建后应为 symlink，实际 %q", got.Mode)
	}
	if _, valid, detail := InspectSkillInstall(shared, target); !valid {
		t.Fatalf("重建后的链接应有效: %s", detail)
	}
}

func TestBuildProjectSkillsRemovalSkipsGlobalRoots(t *testing.T) {
	home := skillsTestHome(t)
	root := skillsTestProject(t)
	dshSkills := filepath.Join(home, "dsh-skills")
	if _, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, SkillsDir: dshSkills}); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}

	removal, err := BuildProjectSkillsRemoval(root)
	if err != nil {
		t.Fatal(err)
	}
	globalRoot := filepath.Join(home, ".agents", "skills")
	for rel := range removal.Files {
		if strings.Contains(rel, globalRoot) || strings.Contains(rel, dshSkills) {
			t.Fatalf("项目删除面混入全局路径: %s", rel)
		}
	}
	for _, dir := range removal.Dirs {
		if strings.Contains(dir, globalRoot) || strings.Contains(dir, dshSkills) {
			t.Fatalf("项目删除面混入全局额外落点: %s", dir)
		}
	}
	if len(removal.Files) == 0 {
		t.Fatal("项目共享根技能应纳入删除面")
	}
}

func TestMergeProjectSkillHashesFeedsUpdateBaseline(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	merged := MergeProjectSkillHashes(root, TemplateHashes{})
	for _, s := range assets.Skills() {
		key := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		if merged[key] != ComputeHash(s.Content) {
			t.Fatalf("技能基线缺失或错误: %s", key)
		}
	}
}

// TestInspectSkillInstallDetectsDanglingLinkToShared：链接路径与共享根相等，
// 但共享目录已不存在时仍是失效安装，不能因为路径字符串相等就判 valid。
func TestInspectSkillInstallDetectsDanglingLinkToShared(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "shared", "specrune-next")
	target := filepath.Join(t.TempDir(), "specrune-next")
	if err := os.Symlink(shared, target); err != nil {
		t.Skipf("本机不允许创建符号链接，跳过: %v", err)
	}
	mode, valid, detail := InspectSkillInstall(shared, target)
	if mode != SkillsModeSymlink || valid || !strings.Contains(detail, "失效") {
		t.Fatalf("指向不存在的共享目录应判失效: mode=%q valid=%v detail=%s", mode, valid, detail)
	}
}

// TestRemoveSkillsKeepsSharedFilesUntilLastAdapter：共享根是多个 adapter 共用
// 的；摘掉一个 adapter 不能删文件，否则另一个 adapter 会静默失去技能。
func TestRemoveSkillsKeepsSharedFilesUntilLastAdapter(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	for _, adapter := range []string{"opencode", "pi"} {
		if _, err := InstallSkills(SkillsOptions{Adapter: adapter, Scope: SkillsScopeProject, Dir: root}); err != nil {
			t.Fatal(err)
		}
	}
	shared := filepath.Join(root, ".agents", "skills", "specrune-next", "SKILL.md")
	if _, err := RemoveSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shared); err != nil {
		t.Fatal("还有 pi 在用共享技能时不得删除共享文件")
	}
	manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("清单应保留: ok=%v err=%v", ok, err)
	}
	if slices.Contains(manifest.Adapters, "opencode") || !slices.Contains(manifest.Adapters, "pi") {
		t.Fatalf("adapters 应只摘掉 opencode，实际 %v", manifest.Adapters)
	}

	if _, err := RemoveSkills(SkillsOptions{Adapter: "pi", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shared); !os.IsNotExist(err) {
		t.Fatal("最后一个 adapter 移除后共享文件应删除")
	}
	if _, ok, _ := LoadSkillsManifest(ProjectSkillsManifestPath(root)); ok {
		t.Fatal("最后一个 adapter 移除后清单应删除")
	}
}

// TestRemoveSkillsProjectRefusesExtraOutsideRoot：项目清单里的额外落点若指向
// 项目外，不能因为写在清单里就获得删除授权。
func TestRemoveSkillsProjectRefusesExtraOutsideRoot(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}

	outside := t.TempDir()
	outsideSkill := filepath.Join(outside, "specrune-next", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(outsideSkill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outsideSkill, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("项目清单应存在: ok=%v err=%v", ok, err)
	}
	manifest.Extras = []SkillsExtra{{Adapter: "opencode", Root: outside, Mode: SkillsModeCopy}}
	if err := SaveSkillsManifest(ProjectSkillsManifestPath(root), manifest); err != nil {
		t.Fatal(err)
	}

	res, err := RemoveSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root})
	if err == nil || !strings.Contains(err.Error(), "不在项目") {
		t.Fatalf("项目外额外落点应拒绝移除，实际 res=%v err=%v", res, err)
	}
	if _, err := os.Stat(outsideSkill); err != nil {
		t.Fatal("拒绝移除时不得删除项目外文件")
	}
	// 预校验发生在任何删除之前：项目内共享文件也不能先被删掉。
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "specrune-next", "SKILL.md")); err != nil {
		t.Fatal("预校验失败时不得先删除项目内共享文件")
	}
}
