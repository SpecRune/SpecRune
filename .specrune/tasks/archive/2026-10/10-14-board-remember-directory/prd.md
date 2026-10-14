# 看板记住上次目录

## Goal

让 `specrune-board.html` 在重开时自动复用**上次成功接入的目录**：无需再走一遍
`showDirectoryPicker` 手动选择，看板直接扫该目录并渲染。价值在于消除「每次打开都
重新找一遍仓库」这一重复动作——看板是给人反复打开的视图，选目录那一步是纯粹的
仪式成本，且每次都选同一个目录。

## Confirmed Facts

- 看板是单文件 HTML，走 `file://`、无服务端、只读；目录读取用 File System Access
  API（`showDirectoryPicker({mode:'read'})`），入口在
  `.agents/skills/specrune-board/assets/specrune-board.html:1963`。
- 上一版任务的 PRD 已记录参考实现「IndexedDB 持久化句柄」；其 design.md §2.3 把
  「句柄可存 IndexedDB」列为 FSA 能力，只是落地时未实现（当前代码**无任何 IndexedDB
  代码**）。
- 浏览器事实：`FileSystemDirectoryHandle` 可结构化克隆进 IndexedDB；句柄缓存后
  **权限可跨会话复用**（Chrome/Edge）。`queryPermission({mode:'read'})` 返回
  `granted` 时可直接读；返回 `prompt` 时 `requestPermission()` **必须由用户手势触发**，
  页面加载时无法自动弹窗。
- 浏览器事实：`file://` 页面在 Chrome/Edge 下共享**同一个 `file://` origin 的存储**。
  因此多个项目的看板副本会命中同一个 IndexedDB，必须**按看板自身路径（`location.pathname`）
  分桶**，否则 A 项目会记住 B 项目的目录。
- 分发链路：源在 `core/internal/trellis/assets/skills/**`，安装副本在 `.agents/skills/**`，
  两份必须逐字节一致（req:write-time-conflict#skill-copy-consistency 同族守卫）；
  `.specrune/.template-hashes.json` 逐文件登记安装副本的哈希。
- 当前任务 `10-14-board-remember-directory`，`planning`。

## Requirements

- **R1 持久化句柄**：成功接入一次 FSA 目录后，把 `FileSystemDirectoryHandle` 存入
  IndexedDB，键 = 看板自身绝对路径 `location.pathname`（每份看板副本各自独立）。
- **R2 自动载入**：页面加载时读取该句柄并 `queryPermission({mode:'read'})`。
  为 `granted` → **静默扫描并渲染，零点击**（进入 `fsa` 模式，beacon 正常）。
- **R3 一次性重新授权**：为 `prompt`/`denied` 时，不静默失败——在接入区显示一个
  显眼按钮「恢复上次目录：<name>」（附「换一个目录」）。点击后 `requestPermission()`
  （满足用户手势要求），`granted` 则载入，否则退回常规接入界面。
- **R4 无句柄 / 不可用则照常**：索引为空、或浏览器不支持 FSA、或 `file://` 下 IndexedDB
  被拒 → 与现状完全一致的接入界面，不报错、不阻塞。
- **R5 失效句柄自愈**：句柄存在但目录已被删除 / 移动 / 读取抛错 → 清掉该记录，退回
  常规接入界面并给一句可读说明。
- **R6 忘记入口**：提供「忘记该目录」的动作，清除记录并回到常规接入界面。
- **R7 快照模式不参与**：`webkitdirectory` / 拖拽是一次性读取，无句柄，不写入索引；
  重开时行为不变。
- **R8 只读不破**：不请求任何写权限，不调用 `createWritable`，不写回磁盘；IndexedDB
  仅存句柄，属浏览器本地状态。
- **R9 分发同步**：改动的 HTML 与 SKILL.md 在源与安装副本两处逐字节一致；
  `.template-hashes.json` 两条哈希同步刷新；SKILL.md 的「How to use」补上自动记忆行为
  与「需重新授权时点一次」的限制。

## Acceptance Criteria

- [ ] 用 Chrome/Edge 以 `file://` 打开看板，选本仓根 → 正常渲染（现状不回归）。
- [ ] 关闭标签页、重开同一看板（权限仍在同一浏览器会话内）→ **零点击**直接渲染本仓。
- [ ] 换一个项目的看板副本打开 → 不被本仓的记住记录影响，各自独立（分桶正确）。
- [ ] 在需要重新授权的情形下，接入区出现「恢复上次目录：<name>」，点一次后正常载入；
      选「换一个目录」回到常规选择器。
- [ ] 删除被记住的目录后重开 → 不报错、不空白，退回常规接入界面。
- [ ] 「忘记该目录」后重开 → 回到常规接入界面。
- [ ] 快照模式（`webkitdirectory` / 拖拽）行为与改动前一致。
- [ ] `core/internal/trellis/assets/skills/specrune-board/**` 与
      `.agents/skills/specrune-board/**` 同名文件逐字节相同；`.template-hashes.json`
      两条哈希与实际内容一致。
- [ ] `core/` 下 `go test ./...` 通过。

## Out of Scope

- 多目录「最近列表」——只记**最近一次**（单条），不建历史栈。
- 快照模式的记忆（无句柄可存）。
- 任何轮询 / 自动热更新（既有决定不变：CLI 批量写，手动刷新）。
- 服务端 / 构建步骤 / 内嵌数据的 `--bundle` 型产物。
- 新增 CLI 命令或任何 Go 行为改动（分发走既有 `Skills()` 通配）。
- 写入能力。

## Open Questions

- 无阻塞项。待决细节按默认值：单条记忆、静默优先、重新授权按钮为唯一显式动作。

---

## Coverage taxonomy

| # | 类 | 状态 |
|---|---|---|
| 1 | Goal & scope | covered（Goal / Out of Scope，单条记忆） |
| 2 | Domain & data | covered（IndexedDB 单键存句柄，键 = 看板路径） |
| 3 | Interaction & states | covered（R2 静默 / R3 单次授权 / R4 无句柄 / R5 失效 / R6 忘记） |
| 4 | Non-functional quality | covered（只读 R8；加载路径不阻塞；无网络） |
| 5 | Integration & dependencies | covered（R9 分发与哈希；依赖浏览器 FSA + IndexedDB） |
| 6 | Edge cases & failure handling | covered（R4 / R5 / R7） |
| 7 | Constraints & trade-offs | covered（单文件无构建；`file://` 共享 origin 迫使分桶） |
| 8 | Completion signals | covered（Acceptance Criteria，含真浏览器验收） |

## Implicit requirements sweep

| 行 | 判定 |
|---|---|
| 崩溃不丢数据 | not-applying —— 句柄是可再生缓存，丢了最多再选一次；不存用户数据正文 |
| 敏感 / 个人数据 | applied —— IndexedDB 只存一个目录句柄（+名称），不含仓库内容；不联网 |
| 权限 | applied —— 只请求读权限；重新授权必须用户手势，不静默提权 |
| 审计 —— 谁改了什么 | not-applying —— 只读视图与本地缓存，无变更 |
| 失败时用户看到什么 | applied —— R4/R5 退回常规界面并可读提示，不静默空白 |
| 兼容性承诺 | applied —— 仅新增前端逻辑与文档，不改既有 HTML 行为契约、不改 Go |
| 无障碍 / 本地化 | deferred —— 沿用现状（中文界面，键盘可达只覆盖搜索） |

## Anti-goals（即使能跑，任一条命中即判交付失败）

1. 自动载入需要用户再做一次「从零选择目录」——那就没达到目的；
2. 靠污染全局状态或写盘实现记忆（违背只读 / 零服务端）；
3. 多处看板互相串目录（未按看板路径分桶）；
4. 分发链断掉或两处副本漂移、哈希清单没同步。
