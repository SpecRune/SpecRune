// Package tracker 实现外部任务追踪平台的客户端（GitHub Issues / GitLab Issues /
// Azure DevOps Boards）。
//
// 设计（.specrune/tasks/11-30-external-task-tracker/design.md，模式由
// .specrune/tasks/12-01-tracker-mode-setup/design.md 扩展）：
//   - ModeLocal（缺省）：本地 task.json 是权威；外部 issue/work item 是镜像。
//   - ModeOnline：issue 是任务正文的权威；本地只留身份文件（task.json + 清单）。
//   - 配置只存 env var 名（token_env），token 值绝不写入 config.yaml。
//   - 第一版只做显式命令（init/link/push/pull），不做 bidirectional sync。
//   - 状态映射：GitHub/GitLab 用 open/closed 二态（planning 与 in_progress 都映射 open；
//     completed → closed，canceled → closed + not_planned）；Azure DevOps 第一版只做
//     link + push title/body，不做状态同步（System.State 依赖 process）。
//
// 所有 HTTP 均走 stdlib net/http，沿用 upgrade.go 的 Deps 模式：生产路径装配默认
// client，测试经 httptest 注入替身。
package tracker

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Platform 是外部追踪平台的抽象。
type Platform interface {
	// Name 返回平台标识（github | gitlab | azure-devops）。
	Name() string
	// Probe 探测平台可达性与鉴权；失败时返回含状态码与正文摘要的错误。
	Probe(ctx context.Context) error
	// Get 读取一个 issue/work item。
	Get(ctx context.Context, number int) (*RemoteIssue, error)
	// Create 创建一个 issue/work item。
	Create(ctx context.Context, in CreateInput) (*RemoteIssue, error)
	// Update 更新一个 issue/work item。State 为空时不推送状态。
	Update(ctx context.Context, number int, in UpdateInput) (*RemoteIssue, error)
	// AddComment 在 issue（或 PR/MR）上追加一条评论。只追加，不改不删。
	AddComment(ctx context.Context, in CommentInput) (*Comment, error)
	// ListComments 按时间正序列出评论。
	ListComments(ctx context.Context, ref CommentRef) ([]Comment, error)
}

// CommentRef 定位评论所在的 issue 或 PR/MR。
//
// PR 为真时 GitHub 走的仍是 issue 端点（PR 在 GitHub 眼里就是 issue），
// GitLab 走 merge_requests，Azure DevOps 没有对应端点（按平台能力报错）。
type CommentRef struct {
	Number int
	PR     bool
}

// CommentInput 是追加评论的输入。
type CommentInput struct {
	CommentRef
	Body string
}

// Comment 是平台返回的一条评论。
type Comment struct {
	ID        string
	Author    string
	Body      string
	CreatedAt time.Time
}

// RemoteIssue 是平台返回的 issue 事实（字段只取本命令消费的）。
type RemoteIssue struct {
	Number int
	Title  string
	Body   string
	// State 是 open / closed（GitHub/GitLab）；Azure DevOps 为 System.State 原始字符串。
	State string
	// URL 是 web URL（GitHub/GitLab 的 html_url；Azure 的 _links.html.href）。
	URL string
}

// CreateInput 是创建 issue 的输入。
type CreateInput struct {
	Title string
	Body  string
}

// UpdateInput 是更新 issue 的输入。
type UpdateInput struct {
	Title string
	Body  string
	// State 为 "open" 或 "closed"；空串表示不推送状态。
	State string
	// StateReason 仅 GitHub 用：completed / not_planned。State 为 closed 时必填。
	StateReason string
}

// Reference 是外部 issue/work item 的复合标识。
//
// GitHub/GitLab：platform:owner/repo#number；Azure：platform:org/project#id。
// 仓级引用（init 写入）Number 为 0，格式为 platform:owner/project。
type Reference struct {
	Platform string
	Owner    string
	Project  string
	Number   int
}

func (r Reference) String() string {
	if r.Number == 0 {
		return fmt.Sprintf("%s:%s/%s", r.Platform, r.Owner, r.Project)
	}
	return fmt.Sprintf("%s:%s/%s#%d", r.Platform, r.Owner, r.Project, r.Number)
}

// ParseReference 解析 "platform:owner/project#number"（Number > 0）。
func ParseReference(s string) (*Reference, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("引用为空")
	}
	platform, rest, ok := strings.Cut(s, ":")
	if !ok || platform == "" {
		return nil, fmt.Errorf("引用格式应为 platform:owner/project#number（收到 %q）", s)
	}
	platform = strings.ToLower(strings.TrimSpace(platform))
	head, numberStr, ok := strings.Cut(rest, "#")
	if !ok {
		return nil, fmt.Errorf("引用缺少 #number（收到 %q）", s)
	}
	number, err := strconv.Atoi(strings.TrimSpace(numberStr))
	if err != nil || number <= 0 {
		return nil, fmt.Errorf("引用的 number 不是正整数（收到 %q）", s)
	}
	owner, project := splitOwnerProject(platform, head)
	if owner == "" || project == "" {
		return nil, fmt.Errorf("引用格式应为 platform:owner/project#number（收到 %q）", s)
	}
	return &Reference{Platform: platform, Owner: owner, Project: project, Number: number}, nil
}

// GitLab 的 owner 可以是 group 路径（group/subgroup），用最后一个 / 切；
// GitHub/Azure 的 owner 是单段，用第一个 / 切。
func splitOwnerProject(platform, head string) (owner, project string) {
	if platform == "gitlab" {
		i := strings.LastIndex(head, "/")
		if i < 0 {
			// 没有 /：整段当 project，owner 留空
			return "", head
		}
		return head[:i], head[i+1:]
	}
	owner, project, _ = strings.Cut(head, "/")
	return owner, project
}

// RepoReference 生成无 issue 编号的仓级引用（init 时用：记录「这个仓库接了哪个平台」）。
func RepoReference(platform, owner, project string) Reference {
	return Reference{Platform: strings.ToLower(strings.TrimSpace(platform)), Owner: owner, Project: project, Number: 0}
}

// 追踪模式。缺省 ModeLocal：与 11-30 的镜像语义逐字相同。
const (
	// ModeLocal 本地 md 是权威，外部 issue 是镜像（缺省）。
	ModeLocal = "local"
	// ModeOnline issue 是正文权威，本地不生成 prd/design/implement。
	ModeOnline = "online"
)

// Config 是 external_tracker 配置段。
type Config struct {
	// Mode 决定正文权威：ModeLocal（缺省）| ModeOnline。
	Mode     string
	Type     string // github | gitlab | azure-devops
	Owner    string // GitHub owner | GitLab group/project-path owner | Azure organization
	Project  string // GitHub repo | GitLab project path | Azure project
	TokenEnv string // env var 名；token 值绝不存配置
	BaseURL  string // 可选；自托管 GitLab/Azure Server
	// WorkItemType 是 Azure DevOps 建单工单类型（如 Task / User Story）；空则用缺省 Task。
	WorkItemType string
}

// IsOnline 报告配置是否为在线模式。
func (c Config) IsOnline() bool { return strings.ToLower(strings.TrimSpace(c.Mode)) == ModeOnline }

// Validate 校验配置段字段。
func (c Config) Validate() error {
	switch mode := strings.ToLower(strings.TrimSpace(c.Mode)); mode {
	case "", ModeLocal, ModeOnline:
	default:
		return fmt.Errorf("external_tracker.mode 不支持: %q（%s | %s）", c.Mode, ModeLocal, ModeOnline)
	}
	if strings.TrimSpace(c.Type) == "" {
		return fmt.Errorf("external_tracker.type 不能为空（github | gitlab | azure-devops）")
	}
	switch strings.ToLower(strings.TrimSpace(c.Type)) {
	case "github", "gitlab", "azure-devops", "azure":
	default:
		return fmt.Errorf("external_tracker.type 不支持: %q（github | gitlab | azure-devops）", c.Type)
	}
	if strings.TrimSpace(c.Owner) == "" {
		return fmt.Errorf("external_tracker.owner 不能为空")
	}
	if strings.TrimSpace(c.Project) == "" {
		return fmt.Errorf("external_tracker.project 不能为空")
	}
	if strings.TrimSpace(c.TokenEnv) == "" {
		return fmt.Errorf("external_tracker.token_env 不能为空")
	}
	if strings.TrimSpace(c.WorkItemType) != "" {
		if t := strings.ToLower(strings.TrimSpace(c.Type)); t != "azure-devops" && t != "azure" {
			return fmt.Errorf("external_tracker.work_item_type 只用于 Azure DevOps（当前平台 %s）", c.Type)
		}
	}
	return nil
}

// Normalize 统一 type 取值（exported：config 写盘时用）。
func (c Config) Normalize() Config {
	c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
	c.Type = strings.ToLower(strings.TrimSpace(c.Type))
	c.WorkItemType = strings.TrimSpace(c.WorkItemType)
	if c.Type == "azure" {
		c.Type = "azure-devops"
	}
	return c
}

// ParseCommentTimestamp 解析各平台的创建时间（RFC3339 家族，Azure 带 7 位小数）。
// 解析失败返回零值时间而不是报错：时间只是展示信息，不该让一次列评论失败。
func ParseCommentTimestamp(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	// RFC3339Nano 已覆盖带任意位数小数秒与不带小数的两形态（time.Parse 对小数秒
	// 宽松），不再另列一条 7 位小数的 layout。
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

// IsOpenState 判断远端状态是否属于「还没收尾」。
//
// 三平台词表互不相同：GitHub 是 open/closed，GitLab 是 opened/closed，Azure 由
// process 决定（New / Active / Doing / Resolved / Closed / Removed…）。因此这里
// 判定的是「已收尾」的黑名单，其余一律当成还开着：漏报会让用户以为 issue 已经
// 收尾（issue 一直悬着），误报的代价只是一句提醒，两个方向的代价不对称。
func IsOpenState(state string) bool {
	s := strings.ToLower(strings.TrimSpace(state))
	if s == "" {
		return false
	}
	switch s {
	case "closed", "done", "removed", "resolved", "cancelled", "canceled":
		return false
	}
	return true
}

// DefaultTokenEnv 返回各平台的默认 env var 名。
func DefaultTokenEnv(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "github":
		return "GITHUB_TOKEN"
	case "gitlab":
		return "GITLAB_TOKEN"
	case "azure-devops", "azure":
		return "AZURE_DEVOPS_TOKEN"
	}
	return ""
}

// New 按配置装配 Platform。creds 从调用方传入（本包不读 env、不跑子进程，便于测试）：
// 令牌从哪来是 CLI 的职责，鉴权方式怎么落地才是平台的职责。
func New(cfg Config, creds Credential, client *http.Client) (Platform, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	creds, err := creds.normalize()
	if err != nil {
		return nil, err
	}
	cfg = cfg.Normalize()
	if cfg.Type == "azure-devops" && azureBaseURLIncludesOwner(cfg) {
		// 不静默容忍：base_url 把 collection 写进去会让每个端点变成
		// `/{collection}/{collection}/…`，打到同名前缀的另一条路径上。
		return nil, fmt.Errorf("external_tracker.base_url 不能包含 collection（owner）：%q 已以 /%s 结尾；自托管实例应写成 https://{server}/tfs，collection 由 owner 字段提供",
			cfg.BaseURL, cfg.Owner)
	}
	if creds.Scheme == SchemeOAuth {
		if cfg.Type != "gitlab" {
			return nil, fmt.Errorf("%s 令牌只用于 GitLab，当前平台是 %s", SchemeOAuth, cfg.Type)
		}
	}
	if creds.Scheme == SchemeAAD {
		if cfg.Type != "azure-devops" {
			return nil, fmt.Errorf("%s 令牌只用于 Azure DevOps，当前平台是 %s", SchemeAAD, cfg.Type)
		}
		// 不再拿 IsAzureCloudBaseURL 拦 AAD：base_url 的 host 只是「是不是云」的
		// 间接推断，云 ADO 走公司网关时那个判断就是错的。两者要不要配对由 CLI
		// 层据用户意图（--token-source az）决定，最终由端点回答（ADO Server 回
		// 401，报错里带状态码）。
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	switch cfg.Type {
	case "github":
		return &GitHub{cfg: cfg, token: creds.Token, client: client}, nil
	case "gitlab":
		return &GitLab{cfg: cfg, token: creds.Token, scheme: creds.Scheme, client: client}, nil
	case "azure-devops":
		return &Azure{cfg: cfg, token: creds.Token, scheme: creds.Scheme, client: client}, nil
	}
	return nil, fmt.Errorf("未知平台类型: %s", cfg.Type)
}
