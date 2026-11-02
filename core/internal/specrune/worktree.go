package specrune

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// normForCompare 返回用于路径包含判断的规范化形式。
//
// Windows 路径大小写不敏感，若不折叠，「同一仓库两条记录」与
// 「路径白名单被绕」两类问题都会出现。
func normForCompare(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// MainWorktreeRoot 判断 repoRoot 是否是一个 linked git worktree，
// 是则返回主 checkout 的根目录。
//
// `.developer` 被有意 gitignore（它承载个人身份，不该被提交），
// 所以 `git worktree add` 出来的新目录一开始没有身份文件。
// 上游的做法是**读取**主 checkout 的文件而不是复制——复制会过期。
func MainWorktreeRoot(repoRoot string) string {
	gitPath := filepath.Join(repoRoot, ".git")
	info, err := os.Stat(gitPath)
	if err != nil || info.IsDir() {
		// 普通仓库的 .git 是目录；worktree 里 .git 是文件
		return ""
	}
	raw, err := os.ReadFile(gitPath)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(raw))
	const prefix = "gitdir:"
	if !strings.HasPrefix(line, prefix) {
		return ""
	}
	gitdir := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(repoRoot, gitdir)
	}
	// <main>/.git/worktrees/<name> → 向上两级到 <main>/.git，再上一层是主仓库根。
	// 两道判定缺一不可：
	//   - 倒数第二段必须是 `worktrees`：submodule 的 `.git` 文件同样以 gitdir:
	//     指路（`<super>/.git/modules/<name>`），只认 `.git` 会把父仓库误当主检出；
	//   - 再上一级必须是 `.git`：早先这里多算了一层 Dir，拿到的是仓库根本身，
	//     `Base != ".git"` 恒成立，函数对所有 worktree 都返回空串。
	if filepath.Base(filepath.Dir(gitdir)) != "worktrees" {
		return ""
	}
	mainGitDir := filepath.Dir(filepath.Dir(gitdir))
	if filepath.Base(mainGitDir) != ".git" {
		return ""
	}
	mainRoot := filepath.Dir(mainGitDir)
	if _, err := os.Stat(mainRoot); err != nil {
		return ""
	}
	return mainRoot
}

// EnsureTasksDir 建立任务目录与归档目录。
func EnsureTasksDir(repoRoot string) error {
	for _, d := range []string{TasksDir(repoRoot), ArchiveDir(repoRoot)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
