# 设计：web console 查看详情

## 1. 后端

### 1.1 修复 `/api/specs` 键名（缺陷修复）

`trellis.SpecFile`（core/internal/trellis/spec.go）补 json tag，键名对齐前端
web/src/types.ts 既有小写驼峰契约；`AbsPath` 改 `json:"-"`（本机绝对路径不外泄，
前端无消费方）。落点：

```go
type SpecFile struct {
    Path           string   `json:"path"`
    Package        string   `json:"package,omitempty"`
    Layer          string   `json:"layer,omitempty"`
    Title          string   `json:"title,omitempty"`
    IsIndex        bool     `json:"isIndex"`
    Bytes          int      `json:"bytes"`
    Content        string   `json:"content"`
    HasFrontmatter bool     `json:"hasFrontmatter"`
    Scope          string   `json:"scope,omitempty"`
    Globs          []string `json:"globs,omitempty"`
    Tags           []string `json:"tags,omitempty"`
    Priority       int      `json:"priority,omitempty"`
    Always         bool     `json:"always,omitempty"`
    IndexRefs      []string `json:"indexRefs,omitempty"`

    // AbsPath 是仓库内的绝对路径，只供进程内使用；序列化给浏览器没有收益，
    // 还平白泄露目录布局，这里显式排除。
    AbsPath string `json:"-"`
}
```

实施时须全仓 grep `SpecFile` 的其他序列化点（ipc 的 specList 等），确认没有消费方
依赖旧的默认大写键；若有（如测试断言），一并修正并在 check 阶段复核。

### 1.2 新增 `GET /api/task?root=&ref=`

```go
// 响应结构（console 包内定义）
type TaskDetail struct {
    Ref     string         `json:"ref"`      // 归一化后的任务引用
    Dir     string         `json:"dir"`      // 目录名
    Path    string         `json:"path"`     // 仓库内 POSIX 相对路径
    Meta    map[string]any `json:"meta"`     // task.json 原样（Raw）
    Files   map[string]bool `json:"files"`   // prd/design/implement/record 存在性
    Docs    map[string]Doc  `json:"docs"`    // 仅存在的产物正文
    Context TaskContext     `json:"context"` // implement.jsonl / check.jsonl 条目
}
type Doc struct {
    Content   string `json:"content"`
    Bytes     int    `json:"bytes"`
    Truncated bool   `json:"truncated,omitempty"`
}
type TaskContext struct {
    Implement []CtxRow `json:"implement"`
    Check     []CtxRow `json:"check"`
}
type CtxRow struct {
    File    string `json:"file"`
    Reason  string `json:"reason"`
    Example bool   `json:"example,omitempty"` // research 代理写出的示例行，如实标注
}
```

- **解析**：`trellis.ResolveTaskRef(ref, root)`（上游 #567 修复的收敛点，
  EvalSymlinks + within）。解析失败 → 400。
- **收窄**：解析结果必须 within `.trellis/tasks/`（EvalSymlinks 后比较）。
  ResolveTaskRef 允许仓库内任意位置，对「读任意仓库文件」的端点来说太宽，
  控制台只服务任务目录。逃逸 → 404（不区分「不存在」与「越界」，不向外部
  探测者泄露仓库布局）。
- **加载**：`trellis.LoadTask(abs)` 返回 nil → 404（「没有 task.json 的目录不是任务」）。
- **docs 枚举**：固定文件名清单 prd.md / design.md / implement.md / record.md
  （record.md 现无常量，在 paths.go 补 `FileRecord = "record.md"`），**不做目录列举**——
  列举会把任务目录里的任意文件变成 API 可读面。单文件 1MB 截断 + truncated 标记。
- **context**：复用 `trellis.ReadContextFile`；Example 行保留并标注（前端如实展示），
  不静默过滤——「为什么这条被过滤」本身就是观测信息。
- 挂到既有 mux 与 `readOnly` 中间件之后，无写路径。

### 1.3 测试（core/internal/console）

httptest + 临时仓库 fixture（手摆 `.trellis/tasks/<dir>/task.json` + 产物文件）：

1. 活跃任务详情 200：meta/files/docs/context 键齐全，content 非空。
2. 归档任务详情 200（ref = `archive/<月>/<目录>`）。
3. 不存在 ref → 404。
4. 穿越 ref（`../../x`、仓库内 tasks 之外的真实路径）→ 4xx，且响应体无内容泄露。
5. POST /api/task → 405（readOnly 生效）。
6. /api/specs 序列化：键为小写驼峰、无 `absPath`、content 有值。
7. 大文件截断：>1MB 的 prd.md 返回 truncated=true。

## 2. 前端（web/src）

### 2.1 契约（types.ts / api.ts）

- `TaskDetail` / `CtxRow` 类型按 1.2 定义补入 types.ts；`SpecFile` 补齐
  scope/globs/tags/priority/always/indexRefs/content 等既有字段（后端本就返回）。
- `fetchTask(root, ref)` 加入 api.ts。

### 2.2 交互范式

沿用快照区已验证的「行点击展开 + `openXxx` state + 整区重渲染」范式，不引路由库、
不引组件库：

- `openTask: Record<string, boolean>` + `taskDetail: Record<string, TaskDetail>` 缓存
  （键 = root + "\n" + ref；切仓库时清空，防串仓）。
- 任务表行（含归档表）点击 → 展开 `<tr class=detail-row>`，懒加载详情；
  再次点击收起。行首加 ▸/▾ 指示符。
- 归档区从「已归档 N 个」一行改为可折叠表格（默认收起，标题行显示计数），行与活跃任务同构。
- 规范行点击 → 行下展开正文（content 已在列表响应里，纯前端渲染，零额外请求）。
- 子代理行点击 → 展开 toolsSeen（tag 列表）/ message / exitCode / endedAt。
- 会话行点击 → 展开该 map 全部键值（动态字段不挑拣）。

### 2.3 Markdown 渲染器（新文件 web/src/md.ts）

无 npm 运行时依赖。**安全模型：先整体 HTML 转义，再有限结构转换**——
所有行内容在进入任何转换前已是转义文本，标签注入无处可活：

- 块级：围栏代码块（``` 前后原样保留内部文本）、`#`~`####` 标题、`>` 引用、
  `-`/`*` 无序与 `1.` 有序列表、`|` 表格（含 `|---|` 分隔行识别）、`---` 分隔线、空行分段。
- 行内：`` `code` ``、`**粗**`、`*斜*`、`[文本](href)`——href 仅放行
  `http(s):`、`/`、`./`、`#` 前缀（阻断 `javascript:` 等）。
- 未知语法：保留转义后原文（退化安全，不吞内容）。
- 任何异常抛出时调用方退化为 `<pre>` 转义文本（渲染失败 ≠ 内容丢失）。

不做：图片、HTML 直通、脚注、任务列表、嵌套列表精排（多层缩进当作平铺列表项）。

### 2.4 样式（styles.css）

- `tr.task-row` hover 高亮 + cursor:pointer；`tr.detail-row > td` 内嵌详情面板。
- `.md` 正文排版：标题层级、代码块底色、表格边框、引用竖线；与现有暗色/亮色变量走同一套 token。

## 3. 规格（docs/需求规格.md）

追加 §18「控制台详情视图」（编号只追加纪律）：

- §18.1 背景：三类区块有列表无详情；/api/specs 键名漂移导致规范覆盖视图空白。
- §18.2 契约：三类详情内容边界；`/api/task` 路径安全约束（ResolveTaskRef + tasks 收窄 +
  固定枚举 docs）；SpecFile json tag 与前端契约一致性要求；markdown 渲染转义优先。
- §18.3 非目标：写操作、会话历史、快照区改动、markdown 全语法。

## 4. 权衡记录

| 决策 | 备选 | 取舍理由 |
|---|---|---|
| 规范正文随列表返回（现状）而非懒加载端点 | `/api/specContent` 按需 | 本地回环 + 文档体量小，省一个端点与前端加载态；文件量大后再演化（PRD 已列 Out of Scope） |
| docs 固定枚举而非目录列举 | readdir 任务目录 | 列举会把任务目录内任意文件变成 API 可读面，违反最小暴露；枚举四名足够覆盖观测需求 |
| 越界与不存在统一 404 | 越界 403 | 控制台无鉴权，区分没有信息收益，反而给外部探测提供仓库布局确认 |
| 自写 md 渲染器 | 引入 marked/markdown-it | 维持零运行时依赖（§10.3 stdlib 优先的同构纪律）；渲染面有限且转义优先即可满足观测用途 |
| Example 行保留并标注 | 复用 RealEntries 过滤 | 控制台是观测工具，过滤会让「为什么上下文少了这条」不可解释 |
