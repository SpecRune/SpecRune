package tracker

import (
	"fmt"
	"net/url"
	"strings"
)

// Scheme 是追踪令牌的鉴权方式。PAT 走各家的私有头/Basic，
// AAD 走 Entra ID 的 Bearer（仅 Azure DevOps 云支持）。
type Scheme string

const (
	SchemePAT Scheme = "pat"
	SchemeAAD Scheme = "aad"
	// SchemeOAuth 是 GitLab OAuth2 访问令牌的鉴权方式（Authorization: Bearer）。
	SchemeOAuth Scheme = "oauth"
)

// Credential 是一次请求用的追踪令牌。
// Source 只用于展示令牌从哪来，绝不包含令牌本身。
type Credential struct {
	Token  string
	Scheme Scheme
	Source string
}

// normalize 补齐默认 scheme 并拒绝空令牌。空令牌不能悄悄降级成匿名请求：
// 匿名访问私有 issue 只会得到 404，诊断成本远高于提前报错。
func (c Credential) normalize() (Credential, error) {
	if strings.TrimSpace(c.Token) == "" {
		return c, fmt.Errorf("追踪令牌为空")
	}
	if c.Scheme == "" {
		c.Scheme = SchemePAT
	}
	switch c.Scheme {
	case SchemePAT, SchemeAAD, SchemeOAuth:
		return c, nil
	default:
		return c, fmt.Errorf("未知的追踪令牌鉴权方式 %q（支持 %s、%s、%s）", c.Scheme, SchemePAT, SchemeAAD, SchemeOAuth)
	}
}

// IsAzureCloudBaseURL 报告 base_url 是否指向 Azure DevOps 云（按 host 后缀推断）。
//
// 这是**推断**，不是裁定：云 ADO 也可以走公司网关（host 不是云域），内网 Server
// 确实只认 PAT。因此它只用于两件不影响结果的判断——自动凭据链跳过 `az`（白跑一趟
// 不划算），以及显式 `--token-source az` 时往 stderr 提醒一句。AAD 能不能用由端点
// 回答（401/403），不由主机名拒绝。
func IsAzureCloudBaseURL(baseURL string) bool {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return true
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "dev.azure.com",
		strings.HasSuffix(host, ".visualstudio.com"),
		strings.HasSuffix(host, ".azure.com"):
		return true
	}
	return false
}
