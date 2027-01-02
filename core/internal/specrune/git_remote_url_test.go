package specrune

import (
	"os/exec"
	"testing"

	"specrune/internal/disk"
)

// GitRemoteURL 必须返回 .git/config 里的原值。
//
// 回归目标：公司环境用 `url.<base>.insteadOf` 把 github / dev.azure.com 指到本机
// 镜像或网关，而 `git remote get-url` 会应用这条规则。用改写后的 host 当坐标，
// 平台认不出、宿主闸还会把已登录的凭据判成外发（见 req:external-tracker#tracker-credentials）。
func TestGitRemoteURLIgnoresInsteadOfRewrite(t *testing.T) {
	dir := t.TempDir()
	const canonical = "https://dev.azure.com/org/proj/_git/repo"
	for _, args := range [][]string{
		{"init", "-q"},
		{"remote", "add", "origin", canonical},
		{"config", `url.http://127.0.0.1:8081/.insteadOf`, "https://dev.azure.com/"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}

	got, err := disk.GitRemoteURL(dir, "origin")
	if err != nil {
		t.Fatalf("GitRemoteURL: %v", err)
	}
	if got != canonical {
		t.Fatalf("GitRemoteURL = %q，想要原值 %q（insteadOf 改写不得进入坐标）", got, canonical)
	}

	// 改写后的值仍要拿得到：它是诊断素材（谁把地址换了），不是坐标。
	rewritten, err := disk.RewrittenGitRemoteURL(dir, "origin")
	if err != nil {
		t.Fatalf("RewrittenGitRemoteURL: %v", err)
	}
	if rewritten != "http://127.0.0.1:8081/org/proj/_git/repo" {
		t.Fatalf("RewrittenGitRemoteURL = %q，这条命令本该带上 insteadOf 改写", rewritten)
	}
}

// 多条 URL 时（第一条 fetch、第二条 push）坐标必须取 fetch 那条：
// `git config --get` 返回最后一条（push 地址），直接用它会把仓库认到错误的平台上。
func TestGitRemoteURLPrefersFetchURLOverPushURL(t *testing.T) {
	dir := t.TempDir()
	const fetch = "https://dev.azure.com/org/proj/_git/repo"
	const push = "https://push-mirror.example.com/org/proj/_git/repo"
	for _, args := range [][]string{
		{"init", "-q"},
		{"remote", "add", "origin", fetch},
		{"config", "--add", "remote.origin.url", push},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	got, err := disk.GitRemoteURL(dir, "origin")
	if err != nil {
		t.Fatalf("GitRemoteURL: %v", err)
	}
	if got != fetch {
		t.Fatalf("GitRemoteURL = %q，想要 fetch 那条 %q", got, fetch)
	}
}

// 没有改写规则时两条读法一致，诊断不会平白多一行。
func TestGitRemoteURLMatchesRewrittenWithoutInsteadOf(t *testing.T) {
	dir := t.TempDir()
	const remote = "git@github.com:SpecRune/SpecRune.git"
	for _, args := range [][]string{
		{"init", "-q"},
		{"remote", "add", "origin", remote},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	got, err := disk.GitRemoteURL(dir, "origin")
	if err != nil {
		t.Fatalf("GitRemoteURL: %v", err)
	}
	rewritten, err := disk.RewrittenGitRemoteURL(dir, "origin")
	if err != nil {
		t.Fatalf("RewrittenGitRemoteURL: %v", err)
	}
	if got != remote || rewritten != remote {
		t.Fatalf("无改写时两者都应是原值，实际 %q / %q", got, rewritten)
	}
}

// 非 git 目录 / 不存在的 remote 仍然只能退化成错误，不能凭空造出 URL。
func TestGitRemoteURLDegradesToError(t *testing.T) {
	if _, err := disk.GitRemoteURL(t.TempDir(), "origin"); err == nil {
		t.Error("非 git 目录应报错")
	}
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v (%s)", err, out)
	}
	if _, err := disk.GitRemoteURL(dir, "origin"); err == nil {
		t.Error("没有 remote 时应报错")
	}
}
