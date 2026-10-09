# design — console-click-all-details

纯前端改动，落点 `web/src/`（app.ts / md.ts / styles.css / types.ts 按需）。
不新增后端端点，不动 Go（若实现中发现必须动，停并回报）。

## 1. 交互范式

沿用既有「行内展开」：所有新可点元素都是展开/定位，不引入 URL 路由、
不新增弹层组件。CSS 沿用 `.task-row` / `.spec-row` 的 hover 暗示类
（`cursor:pointer`），新增类名保持同一套命名风格。

## 2. 各缺口的落点

| 缺口 | 实现 | 状态存放 |
|------|------|----------|
| 统计卡片 | renderStats 渲染时给 `.card` 加 `data-target`（对应区块元素 id），委托一个 click 处理 `scrollIntoView({behavior:"smooth"})` | 无需状态（纯跳转） |
| 活跃任务面板 | renderRepoDetail 里给活跃任务 `.panel` 加 `data-ref`（复用 taskRef 语义），点击 = 置 `openTask[ref]=true` + `loadTaskDetail(ref)`，展开区渲染在面板内部（三态同 `taskDetailInnerHtml`） | 复用 `openTask` / `taskDetail` / `taskError` |
| md 相对链接 | 见 §3 | 无需状态（点击即跳） |
| 截断可见化 | 新增 `showAllSpecs` / `showAllSnaps` 两个布尔；slice 照旧，超出上限时尾部渲染「显示全部（共 X 条）」按钮 | AppState 新增两字段，切仓库重置 |
| 子代理活动条 | `.sl-row` 上带实例 id（事件里有 `contextKey`/`id`），点击在 `#subagents` 表里找 `data-id` 匹配行：找到 → 滚动 + 置 `openSub[id]=true` 重渲染；找不到 → 行内替换为空态提示文案 | 复用 `openSub` |

## 3. markdown 相对链接的站内解析（唯一有嚼头的点）

**约束**（§18.2 维持）：md.ts 是「先整体转义、再有限转换」的安全模型，
链接 href 只放行 `http(s):`、`/`、`./`、`#` 前缀。本次不改转义模型，
只改**相对链接的落点**。

设计：

- `renderMarkdown` 增加可选参数 `linkResolver?: (href: string) => string`，
  返回该链接最终渲染形态；不传时保持现行为（全部 `<a target="_blank">`）。
  ——签名最小化，渲染器不感知「规范/任务」业务概念，职责不越界。
- app.ts 提供两个 resolver：
  - **规范正文**：`./x.md`、`x.md`、`../layer/x.md` 归一化为仓库相对路径
    （基于当前规范文件的目录做 resolve），在 `state.specs` 里查找；
    命中 → 渲染为 `<a class="md-link-internal" data-spec-path="...">`；
    未命中 → 渲染为 `<span class="md-link-missing" title="控制台内不可用">`。
  - **任务产物**：任务目录内相对引用大多指向任务目录自身文件（record 引用
    prd 等）或仓库文件；只解析命中规范列表的路径，其余一律 missing 态。
    不做「任意任务文件可读」——那会扩大 §18.2 明确收窄的 API 可读面。
- 事件处理：`#repodetail` 上委托监听 `.md-link-internal` 点击 →
  `openSpec[path]=true` + 滚动到对应行。`http(s)` 链接行为不变。
- **安全**：resolver 返回的 HTML 片段里所有动态值（path）必须经 `esc()`
  处理后进 `data-*`；找不到的链接绝不渲染为可导航 `<a>`。

## 4. 兼容与回归

- `types.ts`：AppState 相关类型仅前端内部，API 契约零变化 → `/api/specs`
  序列化测试（TestSpecsJSONKeys）不受影响。
- 回归面：任务展开、规范展开、快照 diff、会话/子代理展开 —— 全部既有
  交互不得回归（AC6）。
- 构建链：`cd web && npm run build`（tsc --noEmit + vite build，产物落
  `core/internal/console/webroot/`）→ `task build` 重新内嵌 → 重启守护进程。
