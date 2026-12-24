package decisions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
)

// Client 是 System One 的最小 HTTP 客户端：默认官方 endpoint、可配置兼容部署、一次 POST、无重试。
type Client struct {
	// HTTPClient / Endpoint 可注入用于测试；生产用 NewClientForBaseURL。
	HTTPClient *http.Client
	Endpoint   string
}

// CallError 的分类原因，取值是公开 reason 的稳定枚举。
type CallError struct{ Reason string }

func (e *CallError) Error() string { return e.Reason }

// NewClient 返回不跟随重定向的客户端，避免 Authorization 被带离目标站点。
func NewClient() *Client {
	return &Client{HTTPClient: &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}}
}

// NewClientForBaseURL 返回指向指定兼容部署根地址的客户端（同一 System One 接口形状）。
func NewClientForBaseURL(baseURL string) *Client {
	c := NewClient()
	c.Endpoint = EndpointForBaseURL(baseURL)
	return c
}

// EndpointForBaseURL 把兼容部署的根地址归一化为 System One endpoint。
// 支持纯 origin、带路径前缀的 base、以 /v1 结尾的 base，以及完整 endpoint。
func EndpointForBaseURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return DefaultEndpoint
	}
	switch {
	case strings.HasSuffix(base, "/v1/systemone"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/systemone"
	default:
		return base + "/v1/systemone"
	}
}

func (c *Client) client() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return NewClient().HTTPClient
}

func (c *Client) endpoint() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	return DefaultEndpoint
}

// Judge 发出唯一一次 System One 请求并返回原始响应体。
//
// 失败只返回 *CallError，带可区分的 reason；不会包含响应正文或凭据。
func (c *Client) Judge(ctx context.Context, apiKey string, req any) ([]byte, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, &CallError{Reason: ReasonNetworkError}
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(payload))
	if err != nil {
		return nil, &CallError{Reason: ReasonNetworkError}
	}
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client().Do(httpReq)
	if err != nil {
		return nil, &CallError{Reason: callErrorReason(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &CallError{Reason: ReasonHTTPError}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return nil, &CallError{Reason: callErrorReason(err)}
	}
	if len(raw) > MaxResponseBytes {
		return nil, &CallError{Reason: ReasonResponseTooLarge}
	}
	return raw, nil
}

// CallErrorReason 从 Judge 的错误中取稳定 reason；未知错误 fail closed 为 network_error。
func CallErrorReason(err error) string {
	if ce, ok := errors.AsType[*CallError](err); ok {
		return ce.Reason
	}
	if err != nil && callErrorReason(err) == ReasonTimeout {
		return ReasonTimeout
	}
	return ReasonNetworkError
}

func callErrorReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return ReasonTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return ReasonTimeout
	}
	return ReasonNetworkError
}
