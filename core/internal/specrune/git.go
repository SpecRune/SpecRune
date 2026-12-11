package specrune

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// gitTimeout 与上游一致：git 探测设 2 秒硬上限。
//
// 为什么要设：网络文件系统或巨大仓库上 `git status` 可能挂住，
// 而上下文生成在每次会话启动的关键路径上，不能无限等待。
const gitTimeout = 2 * time.Second

// ProbeTimeout 是「跨引用探测」这类可能慢得多的 git 调用的超时。
//
// 上游 `add_session.py` 给 `for-each-ref` / `git grep <多个 ref>` 设了 15 秒，
// 而不是 2 秒：前者要枚举一个真实仓库里可能上千个引用，后者要在多个引用的
// 历史里搜文本，都是与仓库体量成正比的活。沿用 2 秒会把「仓库大了」变成
// 「功能随机失灵」，且只在别人的机器上复现。
const ProbeTimeout = 15 * time.Second

// gitWaitDelay 是 ctx 到期（或进程退出）后等待 I/O 关闭的上限。
//
// ctx 取消时 os/exec 只杀直接子进程；孙进程（凭据助手等）握着继承来的
// 管道时，Wait 会一直挂在读管道上——超时因此形同虚设。WaitDelay 到期后
// stdlib 关闭管道、Wait 以 ErrWaitDelay 收尾，把「挂死」变成「有界失败」。
const gitWaitDelay = 2 * time.Second

// RunGit 执行 git 命令，返回 (退出码, 标准输出, 错误)。
//
// 丢弃 stderr：绝大多数调用点只关心「成不成」。需要读 stderr 做判定的
// （例如把 `ignored by .gitignore` 与其它 git add 失败区分开）用 RunGitFull。
func RunGit(args []string, dir string) (int, string, error) {
	code, out, _, err := RunGitFull(args, dir, gitTimeout)
	return code, out, err
}

// RunGitFull 执行 git 命令，额外返回标准错误，并可指定超时。
//
// stderr 是这里的必需产物而非调试信息：`git add` 失败时，「被 .gitignore
// 挡了」与「索引被锁了」需要走完全不同的分支——前者说明用户有意让 git
// 别碰这棵树，重试永远不会成功；后者是瞬时的。只拿到一个非零退出码就
// 分不出来。
func RunGitFull(args []string, dir string, timeout time.Duration) (int, string, string, error) {
	if timeout <= 0 {
		timeout = gitTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// `-c i18n.logOutputEncoding=UTF-8` 与上游逐字一致：不设它，非 ASCII 的
	// 提交标题会按用户 locale 输出，同一份仓库在两台机器上解析出不同的
	// 「提交主题」，而提交主题会被写进会话记录的表格里。
	argv := append([]string{"-c", "i18n.logOutputEncoding=UTF-8"}, args...)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Dir = dir
	cmd.WaitDelay = gitWaitDelay
	hideChildWindow(cmd) // 无控制台宿主派生 git 不闪黑框，见 childproc_windows.go
	var out, errBuf strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		// WaitDelay 到期（进程已退出但孤儿仍握着管道）按超时形态归一：
		// code=-1、保留已捕获输出，调用方按既有「code != 0」判失败。
		// 不归一的话这条错误会走下面的非 ExitError 分支——已捕获的输出
		// 被丢弃，与「杀进程后拿到 ExitError」的路径给出两种形态。
		if errors.Is(err, exec.ErrWaitDelay) {
			return -1, out.String(), errBuf.String(), nil
		}
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			return -1, "", errBuf.String(), err
		}
	}
	return code, out.String(), errBuf.String(), nil
}

// IsGitWorktree 判断目录是否位于 git 工作树内。
func IsGitWorktree(dir string) bool {
	code, out, _ := RunGit([]string{"rev-parse", "--is-inside-work-tree"}, dir)
	return code == 0 && strings.TrimSpace(strings.ToLower(out)) == "true"
}

// GitBranch 返回当前分支名。
func GitBranch(dir string) string {
	_, out, _ := RunGit([]string{"branch", "--show-current"}, dir)
	if b := strings.TrimSpace(out); b != "" {
		return b
	}
	return "unknown"
}

// GitStatusPorcelain 返回 porcelain 格式的状态行。
func GitStatusPorcelain(dir string) []string {
	code, out, _ := RunGit([]string{"status", "--porcelain"}, dir)
	if code != 0 {
		return nil
	}
	return nonEmptyLines(out)
}

// GitStatusShort 返回 `status --short` 的行。
func GitStatusShort(dir string) []string {
	_, out, _ := RunGit([]string{"status", "--short"}, dir)
	return nonEmptyLines(out)
}

// GitLogOneline 返回最近 n 条提交。
func GitLogOneline(dir string, n int) []Commit {
	_, out, _ := RunGit([]string{"log", "--oneline", "-" + itoa(n)}, dir)
	var commits []Commit
	for _, line := range nonEmptyLines(out) {
		hash, msg, found := strings.Cut(line, " ")
		if !found {
			commits = append(commits, Commit{Hash: hash})
			continue
		}
		commits = append(commits, Commit{Hash: hash, Message: msg})
	}
	return commits
}

// Commit 是一条提交记录。
type Commit struct {
	Hash    string `json:"hash"`
	Message string `json:"message"`
}

// HasGitRemote 判断仓库是否配置了至少一个远端。
func HasGitRemote(dir string) bool {
	code, out, err := RunGit([]string{"remote"}, dir)
	return err == nil && code == 0 && strings.TrimSpace(out) != ""
}

// GitRemoteURL 返回某个 remote 的**原始** URL（.git/config 里写的那一条）。
//
// 读 `git config --get-all remote.<name>.url` 的第一条，而不是 `git remote get-url`：
// 后者会应用 `url.<base>.insteadOf` 重写，公司环境里把 github/dev.azure.com 指到本机
// 镜像或网关是常见做法，于是「仓库在哪个平台」会被读成本机地址——探测认不出
// 平台、宿主闸还会把已登录的凭据判成外发。原始值才是坐标；多条 URL 时第一条是
// fetch 地址（`git config --get` 返回的反而是最后一条，即 push 地址）。
//
// 非 git 目录、remote 不存在、URL 为空都返回错误：调用方（init 的追踪探测）
// 把这些一律当成「没探测到」并静默退化——git 不可用不该成为 init 的失败点。
func GitRemoteURL(dir, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errors.New("remote 名为空")
	}
	code, out, err := RunGit([]string{"config", "--get-all", "remote." + name + ".url"}, dir)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("remote %q 没有 URL", name)
	}
	// 一个 remote 可以配多条 URL（第一条 fetch、第二条 push）：`git config --get`
	// 返回**最后**一条，也就是 push 地址。坐标要的是 fetch 那条，与
	// `git remote get-url` 同一条，所以自己取第一条。
	urls := nonEmptyLines(out)
	if len(urls) == 0 {
		return "", fmt.Errorf("remote %q 没有 URL", name)
	}
	return urls[0], nil
}

// RewrittenGitRemoteURL 返回 git 实际用来连的 URL（`git remote get-url`），
// 即应用过 `url.<base>.insteadOf` 之后的值。
//
// 只用于诊断：它与 GitRemoteURL 不同就说明仓库配置里有一条改写规则，用户看到的
// 报错里的主机名可能因此不是仓库真正的平台。把这条规则当成坐标用会认错平台。
func RewrittenGitRemoteURL(dir, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errors.New("remote 名为空")
	}
	code, out, err := RunGit([]string{"remote", "get-url", name}, dir)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("git remote get-url %s 退出码 %d", name, code)
	}
	url := strings.TrimSpace(out)
	if url == "" {
		return "", fmt.Errorf("remote %q 没有 URL", name)
	}
	return url, nil
}

// DefaultRemoteName 返回探测用的 remote 名：origin 优先，否则列表第一个。
//
// 只做「origin → 第一个」这一条：多 remote 时让用户选属于另一个任务，这里
// 有 origin 通常就是「这个仓库在哪」。空列表（非 git 目录 / 没有 remote）
// 返回错误，与 GitRemoteURL 同一退化判据。
func DefaultRemoteName(dir string) (string, error) {
	code, out, err := RunGit([]string{"remote"}, dir)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("git remote 退出码 %d", code)
	}
	names := nonEmptyLines(out)
	if slices.Contains(names, "origin") {
		return "origin", nil
	}
	if len(names) == 0 {
		return "", errors.New("仓库没有配置 remote")
	}
	return names[0], nil
}

// BranchExistsLocally 判断本地是否存在该分支引用。
func BranchExistsLocally(branch, dir string) bool {
	if branch == "" {
		return false
	}
	code, _, err := RunGit([]string{"rev-parse", "--verify", "--quiet", "refs/heads/" + branch}, dir)
	return err == nil && code == 0
}

// CurrentBranchName 返回当前检出的分支名；分离头指针或非 git 仓库返回 ""。
//
// 与 GitBranch 的区别：后者把「拿不到」写成 "unknown"，适合展示；
// 这里保留「没有分支」与「分支名恰好是 unknown」的差别，适合写进文件。
func CurrentBranchName(dir string) string {
	code, out, err := RunGit([]string{"branch", "--show-current"}, dir)
	if err != nil || code != 0 {
		return ""
	}
	return strings.TrimSpace(out)
}

// DefaultBranch 尝试解析仓库的默认分支（origin/HEAD）。
//
// 上游用这个来避免「从特性分支建任务时把特性分支写成 PR 目标」。
// 先读本地符号引用（不触网），失败再退回 `git remote show origin`
// ——后者可能触网，但也能修复缺失/过期的符号引用。
func DefaultBranch(dir string) string {
	code, out, err := RunGit([]string{"symbolic-ref", "refs/remotes/origin/HEAD"}, dir)
	if err == nil && code == 0 {
		if line := strings.TrimSpace(out); line != "" {
			if idx := strings.LastIndex(line, "/"); idx >= 0 {
				return line[idx+1:]
			}
			return line
		}
	}
	code, out, err = RunGit([]string{"remote", "show", "origin"}, dir)
	if err != nil || code != 0 {
		return ""
	}
	for _, line := range nonEmptyLines(out) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "HEAD branch:") {
			continue
		}
		branch := strings.TrimSpace(strings.TrimPrefix(line, "HEAD branch:"))
		if branch != "" && branch != "(unknown)" {
			return branch
		}
	}
	return ""
}

// BranchRefExists 判断分支在本地存在，或以本地 origin 远程跟踪引用的形式存在。
//
// 为什么要看 `refs/remotes/origin/<b>`：会话记录里的分支名来自 task.json，
// 而 task.json 可能是另一台机器（或同一个人的另一个 clone）建的任务——
// 那种情况下本地确实没有这个分支，但 origin/<b> 有，它就是有效的。
// 只查 refs/heads 会把「别人的分支」误判成「分支已删除」。
func BranchRefExists(branch, dir string) bool {
	if branch == "" {
		return false
	}
	for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/origin/" + branch} {
		code, _, _, err := RunGitFull([]string{"show-ref", "--verify", "--quiet", ref}, dir, gitTimeout)
		if err == nil && code == 0 {
			return true
		}
	}
	return false
}

func nonEmptyLines(s string) []string {
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
