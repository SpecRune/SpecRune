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

const (
	azureDefaultBase = "https://dev.azure.com"
	azureAPIVersion  = "7.1"
	azureDefaultType = "Task"
	// azureCommentAPIVersion 是 work item 评论端点的版本：它不在 7.1 稳定版里，
	// 官方文档当前给的是 7.0-preview.3。集中在这里，升级只改一处。
	azureCommentAPIVersion = "7.0-preview.3"
	// azureCommentPageSize 是列评论的页大小：Azure 默认页会把台账截短，
	// 与 GitHub/GitLab 的 per_page=100 对齐。
	azureCommentPageSize = 100
)

// Azure 是 Azure DevOps Boards 的客户端。
//
// 第一版不做状态同步（System.State 依赖 process）：Create/Update 只推 title/body，
// State 字段恒空。
type Azure struct {
	cfg    Config
	token  string
	scheme Scheme
	client *http.Client
}

func (a *Azure) Name() string { return "azure-devops" }

func (a *Azure) baseURL() string {
	if a.cfg.BaseURL != "" {
		return strings.TrimSuffix(a.cfg.BaseURL, "/")
	}
	return azureDefaultBase
}

// projectPath 返回工单端点里 project 之前的那一段（含前导斜杠）。
//
// 旧域名 `{org}.visualstudio.com` 的 organization 已经在主机名里，再拼一段就是
// `https://org.visualstudio.com/org/project/_apis/...` —— 必 404。云与 ADO Server
// 的 owner（cloud 的 org / Server 的 collection）在路径里，与云形态同形。
func (a *Azure) projectPath() string {
	project := url.PathEscape(a.cfg.Project)
	if AzureOrgInHost(a.cfg.BaseURL) {
		return "/" + project
	}
	return "/" + url.PathEscape(a.cfg.Owner) + "/" + project
}

// AzureOrgInHost 报告 base_url 的主机名是否已经携带 organization（旧域名形态）。
//
// 旧域名 `{org}.visualstudio.com` 的 organization 在主机名里，请求路径不再拼 owner；
// 云与自托管 Server 反之。CLI 侧解析 work item URL 时要用同一条判据。
func AzureOrgInHost(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Hostname()), ".visualstudio.com")
}

// azureBaseURLIncludesOwner 报告 base_url 是否已经把 collection（owner）写进了路径。
//
// 契约是 base_url 到 collection 之前为止（`https://{server}/tfs`），collection 走路径段。
// 写成 `.../tfs/DefaultCollection` 会让 client 拼出
// `/DefaultCollection/DefaultCollection/{project}/_apis/...`。以路径至少两段为前提，
// `https://server/tfs` 配一个恰好叫 tfs 的 collection 不会被误判。
func azureBaseURLIncludesOwner(cfg Config) bool {
	if cfg.Type != "azure-devops" || strings.TrimSpace(cfg.BaseURL) == "" {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil || u.Host == "" {
		return false
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) < 2 || cfg.Owner == "" {
		return false
	}
	return strings.EqualFold(segs[len(segs)-1], cfg.Owner)
}

func (a *Azure) newRequest(ctx context.Context, method, path string, body any, contentType string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL()+path, nil)
	if err != nil {
		return nil, err
	}
	if a.token != "" {
		if a.scheme == SchemeAAD {
			// Entra ID 令牌是 Bearer；与 PAT 的 Basic 二选一，不能混发。
			req.Header.Set("Authorization", "Bearer "+a.token)
		} else {
			// PAT 用 HTTP Basic：用户名留空，密码为 PAT。
			req.SetBasicAuth("", a.token)
		}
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
	_, raw, err := a.roundTrip(ctx, method, path, contentType, body)
	if err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
	}
	return nil
}

// roundTrip 发出请求并读出正文，把响应头一并返回（分页要用
// X-MS-ContinuationToken，而 do 的调用方只看正文）。
func (a *Azure) roundTrip(ctx context.Context, method, path, contentType string, body any) (http.Header, []byte, error) {
	req, err := a.newRequest(ctx, method, path, body, contentType)
	if err != nil {
		return nil, nil, err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("请求 %s %s 失败: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("Azure DevOps 返回 %d: %s", resp.StatusCode, summarize(raw))
	}
	return resp.Header, raw, nil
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
	path := a.projectPath() + "/_apis/wit/workitemtypes?api-version=" + azureAPIVersion
	return a.do(ctx, http.MethodGet, path, "", nil, nil)
}

func (a *Azure) Get(ctx context.Context, number int) (*RemoteIssue, error) {
	path := fmt.Sprintf("%s/_apis/wit/workitems/%d?api-version=%s", a.projectPath(), number, azureAPIVersion)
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
	workItemType := a.cfg.WorkItemType
	if workItemType == "" {
		workItemType = azureDefaultType
	}
	path := fmt.Sprintf("%s/_apis/wit/workitems/%s?api-version=%s", a.projectPath(), url.PathEscape(workItemType), azureAPIVersion)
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
	path := fmt.Sprintf("%s/_apis/wit/workitems/%d?api-version=%s", a.projectPath(), number, azureAPIVersion)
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

type azureComment struct {
	ID      int    `json:"id"`
	Text    string `json:"text"`
	Created string `json:"createdDate"`
	By      struct {
		DisplayName string `json:"displayName"`
	} `json:"createdBy"`
}

type azureCommentList struct {
	TotalCount int            `json:"totalCount"`
	Comments   []azureComment `json:"comments"`
}

// AddComment 在 work item 上追加评论。
//
// PR 没有对应的评论端点（Azure 的 PR 只有 reviewers/votes 与 threads），
// 因此 CommentRef.PR 在这里直接报错，而不是默默地发到 work item 上——
// 发错位置比报错更难发现。
func (a *Azure) AddComment(ctx context.Context, in CommentInput) (*Comment, error) {
	if in.PR {
		return nil, fmt.Errorf("azure devops 没有 PR 评论端点（评论只能在 work item 上）；去掉 --pr 或改用 --issue")
	}
	path := fmt.Sprintf("%s/_apis/wit/workItems/%d/comments?api-version=%s",
		a.projectPath(), in.Number, azureCommentAPIVersion)
	var raw azureComment
	if err := a.do(ctx, http.MethodPost, path, "application/json", map[string]any{"text": in.Body}, &raw); err != nil {
		return nil, err
	}
	return commentFromAzure(&raw), nil
}

func (a *Azure) ListComments(ctx context.Context, ref CommentRef) ([]Comment, error) {
	if ref.PR {
		return nil, fmt.Errorf("azure devops 没有 PR 评论端点（评论只能在 work item 上）；去掉 --pr 或改用 --issue")
	}
	// 显式带页大小，并用 X-MS-ContinuationToken 追页：Azure 默认分页会把
	// 历史评论静默截掉。追不齐时报错而不是返回半份台账——少几轮比多几轮危险。
	path := fmt.Sprintf("%s/_apis/wit/workItems/%d/comments?api-version=%s&$top=%d",
		a.projectPath(), ref.Number, azureCommentAPIVersion, azureCommentPageSize)

	var out []Comment
	total := -1
	token := ""
	for {
		pagePath := path
		if token != "" {
			pagePath += "&continuationToken=" + url.QueryEscape(token)
		}
		header, raw, err := a.roundTrip(ctx, http.MethodGet, pagePath, "", nil)
		if err != nil {
			return nil, err
		}
		var page azureCommentList
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("解析响应失败: %w", err)
		}
		for i := range page.Comments {
			out = append(out, *commentFromAzure(&page.Comments[i]))
		}
		if page.TotalCount > 0 {
			total = page.TotalCount
		}
		if total < 0 || len(out) >= total || len(page.Comments) == 0 {
			break
		}
		next := header.Get("X-MS-ContinuationToken")
		if next == "" || next == token {
			return nil, fmt.Errorf("Azure DevOps 只返回了 %d/%d 条评论（没有可继续的 continuation token）——无法保证台账完整，请稍后重试或直接看 work item 页面", len(out), total)
		}
		token = next
	}
	if out == nil {
		out = []Comment{}
	}
	return out, nil
}

func commentFromAzure(raw *azureComment) *Comment {
	return &Comment{
		ID:        strconv.Itoa(raw.ID),
		Author:    raw.By.DisplayName,
		Body:      raw.Text,
		CreatedAt: ParseCommentTimestamp(raw.Created),
	}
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
