# 设计：离线看板 specrune-board.html

## 1. 架构与边界

单文件 HTML，**无构建**（不做 TS → JS 打包，不做 CSS 预处理）。文件内部分四层，靠
函数而不是模块边界切开：

```
① 数据接入  dirHandle(FSA) ─┐
             快照(webkitdirectory/drag) ─┤→ 统一成 { path: 相对路径, text: 字符串 } 条目表
② 解析      MD/frontmatter/task.json/jsonl/锚点 → 领域对象
③ 索引      契约块表、req 引用图（正/反向）、任务树、会话时间线
④ 渲染      tab 切换 + 卡片 + 详情抽屉 + 全局搜索
```

**只读**：全程不写回磁盘，不调用 `createWritable`。

### 边界（不做）

- 不引第三方运行库（无 CDN 脚本）；只用浏览器原生 API。
- 不实现 markdown 的完整方言：只做标题 / 列表 / 表格 / 代码块 / 行内代码 / 加粗 /
  链接，够读即可（与参考实现同档）。
- 不解析 `.specrune/.state/snapshots/*.json` 正文，只做计数。

## 2. 数据流与契约

### 2.1 输入契约（外部依赖）

盘上格式是**跨语言契约**，权威在 req:backend/disk-format：

| 数据类 | 路径 | 读取契约 |
|---|---|---|
| 规范 | `.specrune/spec/<pkg>/<layer>/<file>.md` | 可选 frontmatter（`scope`/`globs`/`tags`/`priority`/`always`）；标题带 `{#slug}` 锚点；`req:<file>#<slug>` 跨层引用 |
| 任务 | `.specrune/tasks/<MM-DD-slug>/task.json` | 键集不封死（`Raw` 透传），必读键见 #task-json-keys；产物 `prd`/`design`/`implement` + `research/*.md`；`implement.jsonl`/`check.jsonl` 行 = `{"file","reason"}`（容忍 `path`/`description` 别名） |
| 归档任务 | `.specrune/tasks/archive/<YYYY-MM>/<MM-DD-slug>/` | 同任务；归档组 = `<YYYY-MM>` |
| 会话 | `.specrune/sessions/<id>.md` | frontmatter（`schema`/`id`/`session`/`created`/`developer`/`platform`/`branch`/`task`/`status`/`title`，全可空）+ 正文章节；**畸形记录跳过**（缺闭合 `---` 或缺 `id`） |

`req:` 引用在规范文件正文里出现，形如 `req:<file>#<slug>` 或跨层 `req:<pkg>/<file>#<slug>`。
看板把「被 `req:` 引用」当契约块的**入度**，未解引用的引用判为**悬空**。

### 2.2 目录定位规则

用户选中的句柄逐层探测：

1. 含 `spec/` + `tasks/` + `sessions/`（或 `workflow.md`）→ 判定为 `.specrune/` 本体；
2. 含 `.specrune/` 子目录 → 判定为仓库根，下钻一层；
3. 都不满足 → 在界面给出「看起来不是 SpecRune 目录」提示，不静默失败。

### 2.3 接入方式矩阵

| 方式 | 浏览器 | 能力 | 新鲜度 |
|---|---|---|---|
| `showDirectoryPicker` | Chromium | 直读目录，句柄可存 IndexedDB | 手动「重新扫描」刷新（不自动轮询——本仓零服务面，没必要引入定时器） |
| `<input type="file" webkitdirectory>` | 主流 | 一次性读入所有文件 | 重选即刷新 |
| 拖拽文件夹 | 主流 | 同 input | 重拖 |

**去掉了参考实现的 5s 轮询**：那是给「边写笔记边看」的常驻场景；SpecRune 的盘上数据由
CLI 在会话边界批量写入，定时轮询只增加耗电与复杂度的嫌疑。改为显式刷新按钮 + 页面聚焦
时提示「数据可能已变，点击刷新」。

### 2.4 解析容错

- 单个文件解析失败 → 记入 `parseWarnings[]`，界面顶部角标提示条数，不中断整体加载；
- 会话记录缺 `title`/`task` 等空键 → 用 `id` 兜底展示，不丢弃；
- `task.json` 非法 JSON → 跳过该任务并计入警告。

## 3. 兼容性与迁移

- **新增，不迁移**：4 个新文件（源 2 + 安装副本 2），不改任何既有文件内容，不改 Go 行为。
- `Skills()` 通配 `skills/**` 自动收录；`IsManagedPath` 按目录前缀判定，`.html` 天然受管；
  `SharedSkillDir + "/" + Name + "/" + Rel` 对 `assets/specrune-board.html` 成立。
- **`.template-hashes.json` 必须补 2 条**（安装副本的两条路径），否则本仓的清单差集守卫
  （req:scope#manifest-diff-guard）会把它报成需要处置的键。
- 老仓库的 `update`：新技能目录此前不存在 → 走 `ChangeAdded` 正常新增；已存在的同名用户
  技能不会被覆盖（`InstallSharedSkills` 内容不一致则不认领所有权）。

## 4. 权衡取舍

| 取舍 | 选择 | 理由 |
|---|---|---|
| 只读 vs 可写 | 只读 | 写盘要么走 CLI（要服务/命令面），要么在浏览器里复刻写语义；两者都违背零服务面与「CLI 是唯一写入口」 |
| 单文件 vs 构建产物 | 单文件手写 | 参考实现有 `build-board.ts` 只为做「打包/内嵌」两种模式；我们只要直读模式，省掉整条 Node 工具链 |
| Chromium 优先 vs 全兼容 | FSA 优先 + 快照兜底 | 直读是核心体验，但把非 Chromium 用户挡在门外没必要，快照模式足够看 |
| 自动轮询 vs 手动刷新 | 手动 | 数据由 CLI 批量写；轮询是给持续编辑场景的 |
| 在线字体 vs 系统字体 | 在线 + 退化 | 保持与参考一致的观感；`font-display: swap` + 本地字体栈兜底，断网不阻塞（AC 覆盖） |
| 全量加载 vs 懒加载 | 全量 | 单仓规模（数百文件 / 数 MB）一次解析可接受；懒加载会让引用图与计数不完整 |

## 5. 回滚

改动是**纯新增**，回滚 = 删 4 个文件 + 从 `.template-hashes.json` 删 2 条。不涉及数据迁移，
无不可逆操作。

## 6. 备选方案

| 备选做法 | 否决理由 |
|---|---|
| **CLI 新命令 `specrune board`**（内嵌资产 + 命令，复制到项目根并 `--open`） | 为「放一个静态文件」开出一个 CLI 功能面：要改命令面、帮助文本、规格与测试。收益只是替用户省一次手动打开，与「零网络服务面 + 最小改动」直接冲突。分发走既有 `Skills()` 通配已足够。 |
| **只放本仓 `docs/`，不进分发链** | 单文件双击即用，但用户拿不到——SpecRune 是给用户项目装工具的产品，看板只有随 `init/update` 落进用户项目才有意义。 |
| **沿用参考的 `build-board.ts` 构建脚本 + `--bundle` 内嵌数据模式** | 会引入 Node 工具链与一条本仓没有的构建路径（本仓 Go-only、技能是纯 markdown + 静态资产）。`--bundle` 是给「发到网上当 demo」用的，本需求只要直读。 |
| **复活 v0.4.0 删除的老 web console（`internal/console`）** | 那是服务端形态，需要在本地起 HTTP 服务；已在整个 v0.4.0 版本被整体删除，且与 req:scope#confirmed-decisions 的零服务面决定相悖。 |
| **引 CDN 上的 markdown 渲染库**（marked / markdown-it 等） | 违背「单文件离线、零外部脚本」；断网时整页渲染依赖会先挂。自带最小 markdown 子集解析足够读规范与产物。 |
| **自动轮询热更新（照抄参考的 5s `setInterval`）** | 参考的轮询服务于「边写笔记边看」的常驻场景；SpecRune 的盘上数据由 CLI 在会话边界批量写，定时器只增耗电与复杂度。改为显式刷新 + 聚焦提示。 |
| **懒加载 / 增量解析（只解析当前 tab 的数据）** | 断链代价高：`req:` 引用图、被引次数、KPI 计数都需要全量数据才自洽，懒加载会让这些数字不可信。单仓规模下全量解析代价可接受。 |
