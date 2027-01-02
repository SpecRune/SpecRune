package specrune

import (
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
)

// writeGitFile 在 root 下造一个 linked worktree 的 `.git` 文件（内容为 gitdir 指针）。
func writeGitFile(t *testing.T, root, gitdir string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: "+gitdir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixtureWorktree 造一个 `<base>/main/.git/worktrees/wt` + `<base>/wt` 的合成布局。
//
// 用合成夹具而不是真跑 `git worktree add`：这里要锁的是路径推导本身，
// 真 git 只会把 git 可用性变成测试的前置条件，而布局是固定的、可穷举的。
func fixtureWorktree(t *testing.T) (mainRoot, wtRoot string) {
	t.Helper()
	base := t.TempDir()
	mainRoot = filepath.Join(base, "main")
	wtRoot = filepath.Join(base, "wt")
	gitdir := filepath.Join(mainRoot, ".git", "worktrees", "wt")
	if err := os.MkdirAll(gitdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mainRoot, ".specrune"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeGitFile(t, wtRoot, gitdir)
	return mainRoot, wtRoot
}

func TestMainWorktreeRoot(t *testing.T) {
	t.Run("linked worktree 返回主检出根", func(t *testing.T) {
		mainRoot, wtRoot := fixtureWorktree(t)
		if got := disk.MainWorktreeRoot(wtRoot); got != mainRoot {
			t.Fatalf("MainWorktreeRoot = %q, want %q", got, mainRoot)
		}
	})

	t.Run("普通仓库 .git 是目录时返回空", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := disk.MainWorktreeRoot(root); got != "" {
			t.Fatalf("MainWorktreeRoot = %q, want 空串", got)
		}
	})

	t.Run("gitdir 前缀缺失时返回空", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".git"), []byte("/somewhere/else\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := disk.MainWorktreeRoot(root); got != "" {
			t.Fatalf("MainWorktreeRoot = %q, want 空串", got)
		}
	})

	t.Run("submodule 布局（.git/modules）返回空", func(t *testing.T) {
		// submodule 的 `.git` 文件同样以 gitdir: 指路，但它不是 worktree——
		// 把父仓库当主检出会继承到别人的身份文件。
		base := t.TempDir()
		wtRoot := filepath.Join(base, "sub")
		gitdir := filepath.Join(base, "super", ".git", "modules", "sub")
		if err := os.MkdirAll(gitdir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeGitFile(t, wtRoot, gitdir)
		if got := disk.MainWorktreeRoot(wtRoot); got != "" {
			t.Fatalf("MainWorktreeRoot = %q, want 空串", got)
		}
	})

	t.Run("gitdir 不在 .git 布局下时返回空", func(t *testing.T) {
		base := t.TempDir()
		wtRoot := filepath.Join(base, "wt")
		gitdir := filepath.Join(base, "loose", "wt")
		if err := os.MkdirAll(gitdir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeGitFile(t, wtRoot, gitdir)
		if got := disk.MainWorktreeRoot(wtRoot); got != "" {
			t.Fatalf("MainWorktreeRoot = %q, want 空串", got)
		}
	})
}

// TestDeveloperInheritsFromMainWorktree 锁住「worktree 读不到身份」这个用户可见症状：
// 本 checkout 没有 `.specrune/.developer` 时，身份必须来自主检出。
func TestDeveloperInheritsFromMainWorktree(t *testing.T) {
	mainRoot, wtRoot := fixtureWorktree(t)
	if err := os.MkdirAll(filepath.Join(wtRoot, ".specrune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRoot, ".specrune", ".developer"), []byte("name=alice\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 环境变量优先级最高，必须先隔离宿主可能注入的 SPECRUNE_DEVELOPER（旧名只读回退）。
	t.Setenv(disk.EnvDeveloper, "")
	if got := disk.Developer(wtRoot); got != "alice" {
		t.Fatalf("Developer(worktree) = %q, want alice（应从主检出继承）", got)
	}
}
