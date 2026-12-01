package tracker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	githubAPIBase       = "https://api.github.com"
	githubDefaultAPIVer = "2026-03-10"
)

// GitHub 是 GitHub Issues 的客户端。
type GitHub struct {
	cfg    Config
	token  string
	client *http.Client
}

func (g *GitHub) Name() string { return "github" }

func (g *GitHub) apiBase() string {
	if g.cfg.BaseURL != "" {
		return strings.TrimSuffix(g.cfg.BaseURL, "/")
	}
	return githubAPIBase
}

func (g *GitHub) repoURL(path string) string {
	// path 形如 "/repos/{owner}/{repo}/issues/123"
	u := g.apiBase() + path
	u = strings.Replace(u, "{owner}", url.PathEscape(g.cfg.Owner), 1)
	u = strings.Replace(u, "{repo}", url.PathEscape(g.cfg.Project), 1)
	return u
}

func (g *GitHub) newRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, g.repoURL(path), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", githubDefaultAPIVer)
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		var buf strings.Builder
		enc := json.NewEncoder(&buf)
		if err := enc.Encode(body); err != nil {
			return nil, fmt.Errorf("序列化请求体失败: %w", err)
		}
		req.Body = io.NopCloser(strings.NewReader(buf.String()))
		req.ContentLength = int64(len(buf.String()))
	}
	return req, nil
}

func (g *GitHub) do(ctx context.Context, method, path string, body any, out any) error {
	req, err := g.newRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("请求 %s %s 失败: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub 返回 %d: %s", resp.StatusCode, summarize(raw))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
	}
	return nil
}

func summarize(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

type githubIssue struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	State   string `json:"state"`
	HTMLURL string `json:"html_url"`
}

func (g *GitHub) Probe(ctx context.Context) error {
	return g.do(ctx, http.MethodGet, "/repos/{owner}/{repo}", nil, nil)
}

func (g *GitHub) Get(ctx context.Context, number int) (*RemoteIssue, error) {
	var raw githubIssue
	path := fmt.Sprintf("/repos/{owner}/{repo}/issues/%d", number)
	if err := g.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	return issueFromGitHub(&raw), nil
}

func (g *GitHub) Create(ctx context.Context, in CreateInput) (*RemoteIssue, error) {
	body := map[string]any{"title": in.Title, "body": in.Body}
	var raw githubIssue
	if err := g.do(ctx, http.MethodPost, "/repos/{owner}/{repo}/issues", body, &raw); err != nil {
		return nil, err
	}
	return issueFromGitHub(&raw), nil
}

func (g *GitHub) Update(ctx context.Context, number int, in UpdateInput) (*RemoteIssue, error) {
	body := map[string]any{}
	if in.Title != "" {
		body["title"] = in.Title
	}
	if in.Body != "" {
		body["body"] = in.Body
	}
	if in.State != "" {
		body["state"] = in.State
		if in.State == "closed" && in.StateReason != "" {
			body["state_reason"] = in.StateReason
		}
	}
	var raw githubIssue
	path := fmt.Sprintf("/repos/{owner}/{repo}/issues/%d", number)
	if err := g.do(ctx, http.MethodPatch, path, body, &raw); err != nil {
		return nil, err
	}
	return issueFromGitHub(&raw), nil
}

func issueFromGitHub(raw *githubIssue) *RemoteIssue {
	return &RemoteIssue{
		Number: raw.Number,
		Title:  raw.Title,
		Body:   raw.Body,
		State:  raw.State,
		URL:    raw.HTMLURL,
	}
}
