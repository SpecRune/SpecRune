# 设计：评审台账走 issue/PR 评论

## D1 为什么是评论而不是 body 第四节

`DocNames`（`core/internal/specrune/taskdoc.go:18-24`）身兼两职：渲染顺序 + 注入候选。加 `review` 分节必须同时拆出注入白名单，否则每轮评审的台账（数千到数万字节）会进 implement/check 子代理的上下文。而评论天生 append-only，与「一轮一条」的台账结构同构，且不撑 body。

代价：评论需要新的平台方法，且三平台端点不同。收益：不需要动注入路径与分节解析。

## D2 PR 优先，PR 身份单独记

`meta.tracker` 是 issue 身份，`pr_url` 在在线模式已经改记 issue URL，两者都不能兼作 PR 号。新增 meta 键 `pr_ref`，复用 `Reference` 的 `platform:owner/project#number` 形态——解析函数 `ParseReference` 现成，`Number` 就是 PR 号。

- 有 `pr_ref` → 发 PR 评论（GitHub: `POST /repos/{o}/{r}/issues/{n}/comments`，PR 与 issue 同一端点；GitLab: `/projects/:id/merge_requests/:iid/notes`）。
- 无 `pr_ref` → 发 issue 评论。
- Azure DevOps 无 PR 评论端点，`pr_ref` 指向 azure 时报错说明原因，降级路径由用户显式 `--issue` 选择。

`pr_ref` 的写入：`task tracker link-pr <任务> <PR URL>`（URL 解析复用 `parseIssueURL` 的形态，PR 与 issue 的差异只在路径段）。

## D3 平台接口：只加两个方法

```go
type Platform interface {
    ...
    AddComment(ctx context.Context, in CommentInput) (*Comment, error)
    ListComments(ctx context.Context, ref CommentRef) ([]Comment, error)
}

type CommentRef struct {
    Number int
    PR     bool   // true = PR/MR 评论
}

type CommentInput struct {
    CommentRef
    Body string
}

type Comment struct {
    ID        string
    Author    string
    Body      string
    CreatedAt time.Time
}
```

不放 `UpdateComment` / `DeleteComment`：台账只追加。Azure 走 `7.0` 稳定版的 work item comments（`api-version=7.0-preview.3` 是官方文档当前写法，调用点集中在一个常量里，版本升级只改一处）。

## D4 只留言，不提交 review 状态

GitHub 的 `POST /repos/{o}/{r}/pulls/{n}/reviews` 能带 `event: REQUEST_CHANGES|APPROVE`，但：

- 用用户 token 提交 `APPROVE` 等于以用户身份批准自己的 PR，审计上失真。
- 红轮/绿轮反复提交状态会在 PR 上留一条反向轨迹，比一条评论更难读。

因此评论正文自带结论标记（`Candidate: green|red`），状态由人决定。

## D5 本地权威不变

`review.md` 仍是唯一台账，评论是它的对外投影。命令只读文件、只发请求，不写回任何本地文件——保持 review skill 绿灯规则（每轮唯一写操作是 `review.md`）不变；推送发生在收尾，由主会话发起。

## D6 列评论的形态

`--list` 输出按时间正序，每条一段：`#<id> <author> <yyyy-mm-dd hh:mm> <首行>`，`--json` 给结构化数组。正文不截断（台账需要完整读回），但 `--list` 默认只打前 20 条并在末尾报计数，与 `task list` 同形。

## 备选方案

### 被否决：body 第四节（`<!-- specrune:review -->`）

与现有分节机制最同构，`task doc` / 漂移检测 / 缓存全部复用。否决原因有两条：`DocNames` 同时是注入候选表，加进去等于让每轮评审台账（数千到数万字节）进入 implement/check 子代理上下文，需要额外再拆一层注入白名单；且分节只能留最新一份，三轮评审的历史会被后一轮整节替换，与台账的 append-only 结构相反。

### 被否决：只发 issue、不碰 PR

最小改动（`AddComment` 一个方法就够），但评审结论在 PR 页面上看不到，而 PR 正是人读评审的地方。多出的成本只是 `meta.pr_ref` 与一个 `link-pr` 子命令。

### 被否决：提交原生 review 状态（REQUEST_CHANGES / APPROVE）

语义最直白（GitHub 的 `POST /pulls/{n}/reviews` 天然表达「请求修改」与「批准」），但用用户 token 提交 `APPROVE` 等于以用户身份批准自己的 PR，审计失真；红轮绿轮反复提交状态还会在 PR 上留一条反向轨迹。状态应由人决定，机器人只留正文。

### 被否决：把评论拉回本地做双向对账

评论一旦成为第二个读写面，就要处理「本地改了、远端也改了」的冲突，而 11-30 的设计 D1 明确不做 bidirectional sync。评论只做单向投影（本地 → 远端），读取只在 `--list` 时按需展示。

### 被否决：Azure DevOps PR 评论

Azure 的 PR 只有 reviewers/votes 与 threads 两类对象，没有对应的「加一条评论」端点；work item comments 与 PR threads 语义不可互通。因此 `pr_ref` 指向 azure 时直接报错说明原因，由用户用 `--issue` 显式降级。

## 验收路径

1. `core/internal/tracker/tracker_test.go` 扩 httptest：三条评论端点（GitHub issue/PR 同路径、GitLab issue、GitLab MR、Azure work item），断言路径与请求体。
2. `core/internal/cli/tracker_test.go` 加命令级测试：`--pr` 与默认路径分流、空正文 usage、未配置 tracker 报错、`--list` 渲染。
3. 规格 `.specrune/spec/external-tracker.md` 补一段「评论」，review skill 补收尾步骤。
