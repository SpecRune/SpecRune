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
)

const gitlabDefaultBase = "https://gitlab.com"

// GitLab 是 GitLab Issues 的客户端。
type GitLab struct {
	cfg    Config
	token  string
	scheme Scheme
	client *http.Client
}

func (g *GitLab) Name() string { return "gitlab" }

func (g *GitLab) baseURL() string {
	if g.cfg.BaseURL != "" {
		return strings.TrimSuffix(g.cfg.BaseURL, "/")
	}
	return gitlabDefaultBase
}

// projectPath 是 URL 编码后的项目路径（group/subgroup/project → group%2F...%2Fproject）。
// config 的 project 是单段（project name），owner 是 group 路径——合并成全路径。
func (g *GitLab) projectPath() string {
	full := g.cfg.Project
	if g.cfg.Owner != "" && !strings.Contains(g.cfg.Project, "/") {
		full = g.cfg.Owner + "/" + g.cfg.Project
	}
	return url.PathEscape(full)
}

func (g *GitLab) newRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, g.baseURL()+path, nil)
	if err != nil {
		return nil, err
	}
	if g.scheme == SchemeOAuth {
		req.Header.Set("Authorization", "Bearer "+g.token)
	} else {
		req.Header.Set("PRIVATE-TOKEN", g.token)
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

func (g *GitLab) do(ctx context.Context, method, path string, body any, out any) error {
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
		return fmt.Errorf("GitLab 返回 %d: %s", resp.StatusCode, summarize(raw))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
	}
	return nil
}

type gitlabIssue struct {
	IID         int    `json:"iid"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	WebURL      string `json:"web_url"`
}

func (g *GitLab) Probe(ctx context.Context) error {
	return g.do(ctx, http.MethodGet, "/api/v4/projects/"+g.projectPath(), nil, nil)
}

func (g *GitLab) Get(ctx context.Context, number int) (*RemoteIssue, error) {
	var raw gitlabIssue
	path := fmt.Sprintf("/api/v4/projects/%s/issues/%d", g.projectPath(), number)
	if err := g.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	return issueFromGitLab(&raw), nil
}

func (g *GitLab) Create(ctx context.Context, in CreateInput) (*RemoteIssue, error) {
	body := map[string]any{"title": in.Title, "description": in.Body}
	var raw gitlabIssue
	if err := g.do(ctx, http.MethodPost, "/api/v4/projects/"+g.projectPath()+"/issues", body, &raw); err != nil {
		return nil, err
	}
	return issueFromGitLab(&raw), nil
}

func (g *GitLab) Update(ctx context.Context, number int, in UpdateInput) (*RemoteIssue, error) {
	body := map[string]any{}
	if in.Title != "" {
		body["title"] = in.Title
	}
	if in.Body != "" {
		body["description"] = in.Body
	}
	if in.State != "" {
		// GitLab 的 state 事件只有 close/reopen；open/closed 二态对齐 closed。
		if in.State == "closed" {
			body["state_event"] = "close"
		} else {
			body["state_event"] = "reopen"
		}
	}
	var raw gitlabIssue
	path := fmt.Sprintf("/api/v4/projects/%s/issues/%d", g.projectPath(), number)
	if err := g.do(ctx, http.MethodPut, path, body, &raw); err != nil {
		return nil, err
	}
	return issueFromGitLab(&raw), nil
}

type gitlabNote struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	Author    struct {
		Username string `json:"username"`
	} `json:"author"`
}

// notesPath 返回 issue 或 merge request 的 notes 路径。
// GitLab 把两者拆成两套端点（不像 GitHub 的 issue/PR 同路径）。
func (g *GitLab) notesPath(ref CommentRef) string {
	if ref.PR {
		return fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/notes", g.projectPath(), ref.Number)
	}
	return fmt.Sprintf("/api/v4/projects/%s/issues/%d/notes", g.projectPath(), ref.Number)
}

func (g *GitLab) AddComment(ctx context.Context, in CommentInput) (*Comment, error) {
	var raw gitlabNote
	if err := g.do(ctx, http.MethodPost, g.notesPath(in.CommentRef), map[string]any{"body": in.Body}, &raw); err != nil {
		return nil, err
	}
	return commentFromGitLab(&raw), nil
}

// ListComments 按时间正序取一页。笔记端点里混着 system 事件（标签、指派人变更），
// 这里原样返回，由调用方决定展示多少——过滤掉就没法解释「为什么少了几条」。
func (g *GitLab) ListComments(ctx context.Context, ref CommentRef) ([]Comment, error) {
	var raw []gitlabNote
	path := g.notesPath(ref) + "?sort=asc&order_by=created_at&per_page=100"
	if err := g.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Comment, 0, len(raw))
	for i := range raw {
		out = append(out, *commentFromGitLab(&raw[i]))
	}
	return out, nil
}

func commentFromGitLab(raw *gitlabNote) *Comment {
	return &Comment{
		ID:        strconv.FormatInt(raw.ID, 10),
		Author:    raw.Author.Username,
		Body:      raw.Body,
		CreatedAt: ParseCommentTimestamp(raw.CreatedAt),
	}
}

func issueFromGitLab(raw *gitlabIssue) *RemoteIssue {
	return &RemoteIssue{
		Number: raw.IID,
		Title:  raw.Title,
		Body:   raw.Description,
		State:  raw.State,
		URL:    raw.WebURL,
	}
}
