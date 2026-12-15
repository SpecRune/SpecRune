package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"specrune/internal/tracker"
)

func glabCfg() *tracker.Config {
	return &tracker.Config{Mode: tracker.ModeOnline, Type: "gitlab", Owner: "g", Project: "p", TokenEnv: "TRACKER_TEST_TOKEN"}
}

type scriptedCred struct {
	calls []string
	run   func(cmd string) (string, error)
}

func (s *scriptedCred) exec(_ context.Context, _ string, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	s.calls = append(s.calls, cmd)
	return s.run(cmd)
}

func glabScript(t *testing.T, overrides map[string]string, fails map[string]error) *scriptedCred {
	t.Helper()
	base := map[string]string{
		"glab config get token --host gitlab.com":              "pat-or-oauth\n",
		"glab config get is_oauth2 --host gitlab.com":          "false\n",
		"glab config get oauth2_expiry_date --host gitlab.com": time.Now().Add(time.Hour).Format(time.RFC3339),
		"git credential fill":                                  "protocol=https\nhost=gitlab.com\npassword=fromgit\n",
	}
	for k, v := range overrides {
		base[k] = v
	}
	return &scriptedCred{run: func(cmd string) (string, error) {
		if err, ok := fails[cmd]; ok {
			return "", err
		}
		if out, ok := base[cmd]; ok {
			return out, nil
		}
		return "", errors.New("unexpected command")
	}}
}

func TestResolveTrackerCredentialPrefersGlabForGitLab(t *testing.T) {
	run := glabScript(t, nil, nil)
	cred, err := resolveTrackerCredential(t.TempDir(), glabCfg(), "", run.exec)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if cred.Source != "glab:gitlab.com" || cred.Token != "pat-or-oauth" || cred.Scheme != tracker.SchemePAT {
		t.Errorf("unexpected credential: %+v", cred)
	}
	for _, c := range run.calls {
		if strings.HasPrefix(c, "git ") {
			t.Errorf("glab 命中后不该继续跑 git: %v", run.calls)
		}
	}
}

func TestResolveTrackerCredentialGlabOAuthNotExpired(t *testing.T) {
	run := glabScript(t, map[string]string{
		"glab config get is_oauth2 --host gitlab.com": "true\n",
	}, nil)
	cred, err := resolveTrackerCredential(t.TempDir(), glabCfg(), "", run.exec)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if cred.Scheme != tracker.SchemeOAuth {
		t.Errorf("scheme = %v，想要 oauth", cred.Scheme)
	}
	if cred.Source != "glab:gitlab.com" {
		t.Errorf("source = %q", cred.Source)
	}
	for _, c := range run.calls {
		if strings.Contains(c, "glab api") {
			t.Errorf("未过期的 OAuth 令牌不该触发刷新: %v", run.calls)
		}
	}
}

func TestResolveTrackerCredentialGlabOAuthExpiredRefreshesToken(t *testing.T) {
	run := &scriptedCred{}
	tokenCalls := 0
	run.run = func(cmd string) (string, error) {
		switch cmd {
		case "glab config get token --host gitlab.com":
			tokenCalls++
			if tokenCalls == 1 {
				return "stale-oauth\n", nil
			}
			return "fresh-oauth\n", nil
		case "glab config get is_oauth2 --host gitlab.com":
			return "true\n", nil
		case "glab config get oauth2_expiry_date --host gitlab.com":
			return time.Now().Add(-time.Minute).Format(time.RFC3339), nil
		case "glab api --hostname gitlab.com user":
			return `{"id":1}`, nil
		}
		return "", errors.New("unexpected command")
	}
	cred, err := resolveTrackerCredential(t.TempDir(), glabCfg(), "", run.exec)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if cred.Token != "fresh-oauth" || cred.Scheme != tracker.SchemeOAuth {
		t.Errorf("unexpected credential: %+v", cred)
	}
	if tokenCalls != 2 {
		t.Errorf("刷新后应重读令牌，token 读取次数 = %d", tokenCalls)
	}
}

func TestResolveTrackerCredentialGlabRefreshFailureFallsBackToGit(t *testing.T) {
	run := glabScript(t, map[string]string{
		"glab config get is_oauth2 --host gitlab.com": "true\n",
	}, map[string]error{
		"glab config get oauth2_expiry_date --host gitlab.com": errors.New("boom"),
		"glab api --hostname gitlab.com user":                  errors.New("401"),
	})
	cred, err := resolveTrackerCredential(t.TempDir(), glabCfg(), "", run.exec)
	if err != nil {
		t.Fatalf("glab 失败应回落 git-credential: %v", err)
	}
	if cred.Source != "git-credential:gitlab.com" || cred.Token != "fromgit" {
		t.Errorf("unexpected credential: %+v", cred)
	}
}

func TestResolveTrackerCredentialGlabFailureDoesNotLeakToken(t *testing.T) {
	run := glabScript(t, map[string]string{
		"glab config get token --host gitlab.com":     "top-secret-token\n",
		"glab config get is_oauth2 --host gitlab.com": "true\n",
	}, map[string]error{
		"glab config get oauth2_expiry_date --host gitlab.com": errors.New("bad"),
		"glab api --hostname gitlab.com user":                  errors.New("refresh failed"),
		"git credential fill":                                  errors.New("no git cred"),
	})
	_, err := resolveTrackerCredential(t.TempDir(), glabCfg(), "", run.exec)
	if err == nil {
		t.Fatal("所有来源失败时应报错")
	}
	if strings.Contains(err.Error(), "top-secret-token") {
		t.Errorf("错误消息泄露了 glab 令牌: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "glab") || !strings.Contains(err.Error(), "glab auth login") {
		t.Errorf("错误应带 glab 尝试与下一步指引: %s", err.Error())
	}
}

func TestResolveTrackerCredentialGlabExplicitSourcePassesHost(t *testing.T) {
	run := glabScript(t, map[string]string{
		"glab config get token --host git.corp":     "corp-token\n",
		"glab config get is_oauth2 --host git.corp": "false\n",
	}, nil)
	cfg := glabCfg()
	cfg.BaseURL = "https://git.corp"
	cred, err := resolveTrackerCredential(t.TempDir(), cfg, tokenSourceGlab, run.exec)
	if err != nil {
		t.Fatalf("显式 glab 应跳过 host 闸: %v", err)
	}
	if cred.Source != "glab:git.corp" {
		t.Errorf("source = %q", cred.Source)
	}
}

func TestResolveTrackerCredentialGitLabOAuth2UsernameUsesOAuthScheme(t *testing.T) {
	run := glabScript(t,
		map[string]string{"git credential fill": "protocol=https\nhost=gitlab.com\nusername=oauth2\npassword=oauth-tok\n"},
		map[string]error{"glab config get token --host gitlab.com": errors.New("not logged in")})
	cred, err := resolveTrackerCredential(t.TempDir(), glabCfg(), "", run.exec)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if cred.Scheme != tracker.SchemeOAuth || cred.Token != "oauth-tok" {
		t.Errorf("git-credential 的 oauth2 用户应按 OAuth 处理: %+v", cred)
	}
}

func TestGlabTokenSourceRejectedForOtherPlatforms(t *testing.T) {
	for _, typ := range []string{"github", "azure-devops"} {
		cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: typ, Owner: "o", Project: "p", TokenEnv: "T"}
		run := &scriptedCred{run: func(string) (string, error) { return "", errors.New("should not run") }}
		if _, err := resolveTrackerCredential(t.TempDir(), cfg, tokenSourceGlab, run.exec); err == nil || !strings.Contains(err.Error(), "只覆盖 GitLab") {
			t.Errorf("%s 上 --token-source glab 应提前拒绝: %v", typ, err)
		}
	}
	if got, err := normalizeTokenSource(" GLAB "); err != nil || got != tokenSourceGlab {
		t.Errorf("normalize glab: %q %v", got, err)
	}
}
