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
	azureDefaultBase = "https://dev.azure.com"
	azureAPIVersion  = "7.1"
	azureDefaultType = "Task"
)

// Azure 是 Azure DevOps Boards 的客户端。
//
// 第一版不做状态同步（System.State 依赖 process）：Create/Update 只推 title/body，
// State 字段恒空。
type Azure struct {
	cfg    Config
	token  string
	client *http.Client
}

func (a *Azure) Name() string { return "azure-devops" }

func (a *Azure) baseURL() string {
	if a.cfg.BaseURL != "" {
		return strings.TrimSuffix(a.cfg.BaseURL, "/")
	}
	return azureDefaultBase
}

func (a *Azure) workItemsURL(id int) string {
	base := fmt.Sprintf("%s/%s/%s/_apis/wit/workitems",
		a.baseURL(), url.PathEscape(a.cfg.Owner), url.PathEscape(a.cfg.Project))
	if id > 0 {
		base = fmt.Sprintf("%s/%d", base, id)
	}
	return base
}

func (a *Azure) newRequest(ctx context.Context, method, path string, body any, contentType string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL()+path, nil)
	if err != nil {
		return nil, err
	}
	if a.token != "" {
		// PAT 用 HTTP Basic：用户名留空，密码为 PAT。
		req.SetBasicAuth("", a.token)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", contentType)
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

func (a *Azure) do(ctx context.Context, method, path, contentType string, body any, out any) error {
	req, err := a.newRequest(ctx, method, path, body, contentType)
	if err != nil {
		return err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("请求 %s %s 失败: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Azure DevOps 返回 %d: %s", resp.StatusCode, summarize(raw))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
	}
	return nil
}

type azureWorkItem struct {
	ID     int            `json:"id"`
	Fields map[string]any `json:"fields"`
	Links  map[string]struct {
		Href string `json:"href"`
	} `json:"_links"`
}

func (a *Azure) Probe(ctx context.Context) error {
	// workItemTypes 列出项目的工单类型（vso.work 可读），做最小探测。
	path := fmt.Sprintf("/%s/%s/_apis/wit/workitemtypes?api-version=%s",
		url.PathEscape(a.cfg.Owner), url.PathEscape(a.cfg.Project), azureAPIVersion)
	return a.do(ctx, http.MethodGet, path, "", nil, nil)
}

func (a *Azure) Get(ctx context.Context, number int) (*RemoteIssue, error) {
	path := fmt.Sprintf("/%s/%s/_apis/wit/workitems/%d?api-version=%s",
		url.PathEscape(a.cfg.Owner), url.PathEscape(a.cfg.Project), number, azureAPIVersion)
	var raw azureWorkItem
	if err := a.do(ctx, http.MethodGet, path, "", nil, &raw); err != nil {
		return nil, err
	}
	return issueFromAzure(&raw), nil
}

// azurePatch 生成 JSON Patch Document。
func azurePatch(ops ...map[string]any) []map[string]any {
	return ops
}

func (a *Azure) Create(ctx context.Context, in CreateInput) (*RemoteIssue, error) {
	path := fmt.Sprintf("/%s/%s/_apis/wit/workitems/${type}?api-version=%s",
		url.PathEscape(a.cfg.Owner), url.PathEscape(a.cfg.Project), azureAPIVersion)
	// ${type} 是模板占位：Azure 的 create 端点是 /workitems/${type}（如 Task）。
	path = strings.Replace(path, "${type}", azureDefaultType, 1)
	body := azurePatch(
		map[string]any{"op": "add", "path": "/fields/System.Title", "value": in.Title},
		map[string]any{"op": "add", "path": "/fields/System.Description", "value": in.Body},
	)
	var raw azureWorkItem
	if err := a.do(ctx, http.MethodPost, path, "application/json-patch+json", body, &raw); err != nil {
		return nil, err
	}
	return issueFromAzure(&raw), nil
}

func (a *Azure) Update(ctx context.Context, number int, in UpdateInput) (*RemoteIssue, error) {
	path := fmt.Sprintf("/%s/%s/_apis/wit/workitems/%d?api-version=%s",
		url.PathEscape(a.cfg.Owner), url.PathEscape(a.cfg.Project), number, azureAPIVersion)
	var ops []map[string]any
	if in.Title != "" {
		ops = append(ops, map[string]any{"op": "replace", "path": "/fields/System.Title", "value": in.Title})
	}
	if in.Body != "" {
		ops = append(ops, map[string]any{"op": "replace", "path": "/fields/System.Description", "value": in.Body})
	}
	if len(ops) == 0 {
		// 无更新内容：直接读回当前工单。
		return a.Get(ctx, number)
	}
	var raw azureWorkItem
	if err := a.do(ctx, http.MethodPatch, path, "application/json-patch+json", ops, &raw); err != nil {
		return nil, err
	}
	return issueFromAzure(&raw), nil
}

func issueFromAzure(raw *azureWorkItem) *RemoteIssue {
	// _links.html 是 web URL；字段按 System.* 读取。
	url := ""
	if link, ok := raw.Links["html"]; ok {
		url = link.Href
	}
	return &RemoteIssue{
		Number: raw.ID,
		Title:  strField(raw.Fields, "System.Title"),
		Body:   strField(raw.Fields, "System.Description"),
		State:  strField(raw.Fields, "System.State"),
		URL:    url,
	}
}

func strField(fields map[string]any, key string) string {
	v, _ := fields[key].(string)
	return v
}
