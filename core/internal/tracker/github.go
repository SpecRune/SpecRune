package tracker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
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

// maxErrorBodyLen 是错误消息里引用响应正文的字节上限。
const maxErrorBodyLen = 200

// summarize 截断响应正文用于错误消息（三个平台共用）。
//
// 按字节截断但退回到 rune 边界：网关与平台的自定义错误经常是中文，硬切会把
// 最后一个字符切成半个 UTF-8 序列，排错时反而读不出原文。
func summarize(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) <= maxErrorBodyLen {
		return s
	}
	cut := maxErrorBodyLen
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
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

type githubComment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

// AddComment 追加评论。GitHub 的 PR 就是 issue，两者同一端点——
// 因此 CommentRef.PR 在这里不影响路径。
func (g *GitHub) AddComment(ctx context.Context, in CommentInput) (*Comment, error) {
	var raw githubComment
	path := fmt.Sprintf("/repos/{owner}/{repo}/issues/%d/comments", in.Number)
	if err := g.do(ctx, http.MethodPost, path, map[string]any{"body": in.Body}, &raw); err != nil {
		return nil, err
	}
	return commentFromGitHub(&raw), nil
}

// ListComments 列出评论。GitHub 默认每页 30 条，这里要满一页（100）：
// 评审台账按轮追加，一页装不下时宁可读到 100 条，也不静默截断到 30 条。
func (g *GitHub) ListComments(ctx context.Context, ref CommentRef) ([]Comment, error) {
	var raw []githubComment
	path := fmt.Sprintf("/repos/{owner}/{repo}/issues/%d/comments?per_page=100", ref.Number)
	if err := g.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Comment, 0, len(raw))
	for i := range raw {
		out = append(out, *commentFromGitHub(&raw[i]))
	}
	return out, nil
}

func commentFromGitHub(raw *githubComment) *Comment {
	return &Comment{
		ID:        strconv.FormatInt(raw.ID, 10),
		Author:    raw.User.Login,
		Body:      raw.Body,
		CreatedAt: ParseCommentTimestamp(raw.CreatedAt),
	}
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
