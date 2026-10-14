# 离线看板：单文件 HTML 直读 .specrune

## Goal

交付 `specrune-board.html`：一个零依赖、零构建、零 HTTP server 的单文件 HTML 看板。
在 Chrome / Edge 中双击打开（`file://` 协议）后，用户选取本地仓库根或 `.specrune/`
目录，看板直读磁盘上的规范契约、任务及其产物、会话记录并可视化。产物以 SpecRune
**技能资产**形式随 `init` / `update` 分发到任何用 SpecRune 的项目。

价值：SpecRune 把「规范 / 任务 / 记忆」全落成磁盘文件，但除 CLI 的单点查询外没有整体
视图——跨文件的关系（`req:` 引用、任务父子、会话时间线）只能靠 grep。看板把已落盘的
事实一次性呈现，且**不需要常驻服务**，与 req:scope#confirmed-decisions 的「零网络服务面」
一致（老 web console 已在 v0.4.0 整体删除）。

## Confirmed Facts

- 参考实现 `write-notes-like-deepseek/skills/write-notes-like-deepseek/assets/agent-notes-board.html`
  （~74KB）：`showDirectoryPicker({mode:'read'})`（:1691）+ IndexedDB 持久化句柄 +
  5s 轮询热更新（:1730）+ `window.__INLINE_DATA__` / 示例数据兜底（:1704）；视觉是
  「瑞士工程图纸」风（微网格背景、Space Grotesk / Plus Jakarta Sans / JetBrains Mono、
  磨砂顶栏、KPI 仪表、抽屉详情）。
- 分发链路：技能源在 `core/internal/trellis/assets/skills/**`，由
  `//go:embed commands/*.md skills/**`（`core/internal/trellis/assets/embed.go:20`）嵌入；
  `InstallSharedSkills` 逐文件（`Name` + `Rel`）落到 `.agents/skills/<name>/<rel>`
  （`core/internal/trellis/assets_install.go:28-29`）；本仓的安装副本在 `.agents/skills/**`
  （git 跟踪，与源两处并存）。
- `Skills()` 通配遍历 `skills/**`，**新增技能目录无需改任何 Go 代码**。
- `IsManagedPath` 只按受管根前缀判定（`core/internal/trellis/managedpaths.go:251-259`），
  技能目录下的 `.html` 资产天然受管。
- 哈希清单 `.specrune/.template-hashes.json` **逐文件**登记技能文件（例：
  `.agents/skills/specrune-session-insight/references/cli-quick-reference.md`，:13）；
  新增技能文件必须补条目。先例 commit `f4c8033`「刷新两个技能文件的过期指纹」。
- 磁盘格式权威：req:backend/disk-format#directory-layout、#task-json-keys、
  #task-dir-naming、#artifacts-and-manifest、#spec-frontmatter；会话记录见
  #directory-layout 的 1.1 节。
- 会话记录 = YAML 风格 frontmatter（`schema`/`id`/`session`/`created`/`developer`/
  `platform`/`branch`/`task`/`status`/`title`，值全部可空）+ 与 journal 同构的正文章节
  （`### Git Commits` / `### Summary` / `### Main Changes` / `### Testing` /
  `### Next Steps`）；**畸形记录（缺闭合 `---` 或缺 `id`）读侧跳过该条**，不整体失败。
- 规范文件：`spec/<pkg>/<layer>/<file>.md`，纯 markdown + 可选 frontmatter
  （`scope`/`globs`/`tags`/`priority`/`always`）；契约块标题带 `{#slug}` 锚点；跨层引用
  写作 `req:<file>#<slug>`（仓库 AGENTS.md）。
- 本仓 `specrune --version` = `v0.5.3-163-gc73ccab`，`bin/specrune.exe` 可用；
  仓库当前**无任何 HTML 资产**。

## Requirements

- **R1 单文件、离线、零依赖**：一个 `.html`，无外部脚本依赖，无构建步骤，不需要 HTTP
  server。在线字体允许引用，但离线时必须优雅退化、不阻塞渲染。
- **R2 目录载入**：首选 File System Access API（Chromium，直读 + 句柄复用 + 重新扫描）；
  另提供 `<input type="file" webkitdirectory>` 与文件夹拖拽作为非 Chromium 兜底（一次性
  快照）。载入后提供「重新扫描」。
- **R3 目录形态自适应**：选中仓库根则自动定位其下 `.specrune/`；选中 `.specrune/` 则直接
  使用。定位失败给出可读提示而非静默空界面。
- **R4 规范视图**：按 package × layer 分组；解析契约块锚点 `{#slug}`；呈现 `req:` 引用
  关系（正向 / 反向 / 被引次数）；标出**悬空引用**（引用了不存在的锚点）与**未被引用的
  契约块**；可打开规范原文（渲染 markdown）。
- **R5 任务视图**：列表 = 活跃任务（`.specrune/tasks/<MM-DD-slug>/`）+ 归档任务
  （`.specrune/tasks/archive/<YYYY-MM>/<MM-DD-slug>/`）；字段取自 `task.json`
  （标题 / 状态 / 优先级 / 创建·完成日期 / 负责人 / 分支 / commit / pr_url / 父子 /
  子任务 / 包）；展示产物（prd / design / implement / research 的存在性与正文）与
  jsonl 清单（`file` + `reason`）；状态配色沿用 CLI 语义（`planning` / `in_progress` /
  `completed` / `canceled`，`done` 读侧兼容显示为 completed）。
- **R6 会话视图**：按 `created` 排序的时间线（对齐 `specrune session log`），展示
  标题 / 任务 / 开发者 / 平台 / 分支 / 状态 / Git Commits；可打开正文；畸形记录被跳过
  并在界面说明跳过条数。
- **R7 总览**：KPI（规范契约块数、活跃 / 归档任务数、会话记录数、最近活动时间）；最近
  会话与在手任务摘要。
- **R8 全局即时搜索**：跨 spec / task / session 匹配标题 / ID / 正文摘要，`/` 聚焦。
- **R9 载入容错**：任一类数据缺失时对应视图显示空态而非报错；产物缺失、jsonl 为空、
  frontmatter 缺键均不致命。
- **R10 分发**：新技能 `specrune-board`（`SKILL.md` + `assets/specrune-board.html`）随
  init/update 装到 `.agents/skills/specrune-board/**`；两处副本（`core/internal/trellis/assets/skills/**`
  源、`.agents/skills/**` 安装副本）逐字节一致；`.template-hashes.json` 登记新增文件。
- **R11 技能正文**说明取用方式（Chrome/Edge 打开 → 选择目录）与已知限制（非 Chromium
  为快照模式）。

## Acceptance Criteria

- [ ] `core/internal/trellis/assets/skills/specrune-board/{SKILL.md,assets/specrune-board.html}`
      与 `.agents/skills/specrune-board/{SKILL.md,assets/specrune-board.html}` 均存在，同名文件逐字节相同。
- [ ] 用 `file://` 双击打开该 HTML（无任何 server），选择**本仓根目录**后，能读到
      `.specrune/spec/**/*.md`、`.specrune/tasks/**/task.json`、`.specrune/sessions/*.md`，
      界面计数与磁盘实际条数一致。
- [ ] 规范视图的引用关系正确：本仓上 `req:backend/disk-format#task-json-keys` 之类引用能
      解析到对应契约块；引用不存在的锚点被标为悬空。
- [ ] 任务视图列出 `10-14-specrune-board`（`planning`）与归档任务
      `10-13-session-record-metadata-wiring`（`completed`，`completedAt` = 2026-10-13）。
- [ ] 会话视图含 `20261013T083938-b9b4`（title「复验：重建后三项元数据应非空」、task
      `10-13-session-record-metadata-wiring`、platform `opencode`），打开可读 Summary /
      Next Steps 正文。
- [ ] 断网打开页面，看板仍能载入与渲染（在线字体退化不阻塞）。
- [ ] `core/` 下 `go test ./...` 通过（含既有清单 / 一致性守卫）。
- [ ] `specrune task list-context 10-14-specrune-board` 的 implement / check 清单各含至少
      一条真实条目。

## Out of Scope

- CLI 新命令（`specrune board`）与**任何 Go 代码改动**：分发走既有 `Skills()` 通配。
- 服务端 / HTTP 回退 / 打包内嵌数据（参考的 `--bundle`）模式。
- 写入能力：看板**只读**，不做任务状态改写、不做 spec 编辑。
- `.state/snapshots/` 注入快照与 `mem` 宿主会话记录的深度下钻（仅总览计数）。
- 主题定制、i18n、构建脚本。

## Open Questions

- 无阻塞项。待决细节按默认值执行：视觉沿用参考的「瑞士工程图纸」风格；页面切分为
  4 个 tab —— 总览 / 规范 / 任务 / 会话。

---

## Coverage taxonomy

| # | 类 | 状态 |
|---|---|---|
| 1 | Goal & scope | covered（Goal / Out of Scope） |
| 2 | Domain & data | covered（Confirmed Facts 引用 disk-format 权威） |
| 3 | Interaction & states | covered（R2 / R3 / R8 / R9） |
| 4 | Non-functional quality | covered（R1 离线零依赖）；性能无上限保护，记为已知限制 |
| 5 | Integration & dependencies | covered（R10 分发链路 + 既有守卫） |
| 6 | Edge cases & failure handling | covered（R9 + 畸形会话记录跳过） |
| 7 | Constraints & trade-offs | covered（只读；Chromium 优先 + 快照兜底；Go 零改动） |
| 8 | Completion signals | covered（Acceptance Criteria） |

## Implicit requirements sweep

| 行 | 判定 |
|---|---|
| 崩溃不丢数据 | not-applying —— 看板只读，不落盘用户数据；句柄仅存浏览器本地 IndexedDB |
| 敏感 / 个人数据 | applied —— 会话记录含开发者名 / 分支 / commit，属仓库内既有数据；看板不联网、不外传 |
| 权限 | applied —— 浏览器原生目录授权对话框即权限边界；只请求读权限 |
| 审计 —— 谁改了什么 | not-applying —— 只读视图，无变更 |
| 失败时用户看到什么 | applied —— R9 空态 / 跳过计数 / 定位失败提示 |
| 兼容性承诺 | applied —— 只新增分发文件，不改既有文件内容、不改 Go 行为 |
| 无障碍 / 本地化 | deferred —— 不做 i18n（中文界面）；键盘可达仅覆盖搜索聚焦 |

## Anti-goals（即使能跑，任一条命中即判交付失败）

1. 需要起 HTTP server、后台进程或构建步骤才能看到界面；
2. 只做内嵌假数据的 static demo，读不出用户选择的真实目录；
3. 分发链断掉：文件只落在本仓某处，`specrune init/update` 装不进用户项目，或两处副本不一致；
4. 为放资产而改 Go 判定 / 新增 CLI 面，制造不必要的功能面。
