# 设计：看板记住上次目录

## 1. 架构与边界

改动全部落在看板前端（单文件 HTML），不动 Go、不动 CLI、不加服务端。在既有
「数据接入」层加一条**记忆通道**：

```
① 数据接入   dirHandle(FSA) ─┬─→ IndexedDB 单键：看板路径 → 句柄
             快照(webkitdirectory/drag) ─┘   （只 FSA 有句柄，快照不参与）
             ↑ 页面加载时先尝试从 IndexedDB 恢复
② 解析 / ③ 索引 / ④ 渲染 —— 不变
```

**只读边界不变**：不请求写权限、不 `createWritable`、不写回磁盘；IndexedDB 只存
句柄这一条本地缓存。

### 边界（不做）

- 不存目录路径字符串去自读（路径无法绕过 FSA 权限，仍需 picker，无意义）。
- 不存最近列表，只存单条。
- 不改快照 / 拖拽路径的语义。

## 2. 数据流与契约

### 2.1 存储契约

| 项 | 值 |
|---|---|
| 库名 | `specrune-board` |
| 对象仓 | `handles`（keyPath: 无，用显式 key） |
| 键 | `location.pathname`（看板自身绝对路径） |
| 值 | `{ handle: FileSystemDirectoryHandle, name: string, savedAt: number }` |

**分桶的理由**：`file://` 页面在 Chrome/Edge 共享同一个 `file://` origin 的存储，
若不按键区分，任何项目的看板都会命中同一条记录、互相串目录。用 `location.pathname`
分桶后，每个仓库里的看板副本各自记住自己的目录（分发模型正是每仓一份）。

### 2.2 恢复流程

```
load
 └─ 支持 showDirectoryPicker?
     ├─ 否 → 常规接入界面（现状）
     └─ 是 → 读 IDB[key=pathname]
          ├─ 无记录 / 读库异常 → 常规接入界面
          └─ 有句柄 → queryPermission({mode:'read'})
               ├─ granted  → collectFsa + loadFromCandidates（静默、零点击，fsa 模式）
               ├─ prompt   → 接入区显示「恢复上次目录：<name>」+「换一个目录」
               │             点击 → requestPermission()（用户手势）
               │                ├─ granted → 载入
               │                └─ 否则   → 常规接入界面
               └─ denied   → 清除记录 + 常规接入界面
```

- **写入时机**：`btn-pick` 成功扫描后、`beacon-rescan` 成功后 → `put(handle)`。
- **失效自愈**：恢复时的 `collectFsa` / 读取抛错 → 清除该键、退回常规界面并 toast。
- **忘记**：接入区的「忘记该目录」→ 删除键、回到常规界面。

### 2.3 与既有代码的接点

- `loadFromCandidates(cands, {sourceLabel})` 与 `collectFsa(handle)` 均已存在，恢复路径
  复用之，不改其契约。
- 复用 `setBeacon('scanning'/'ready')` 与 `S.mode='fsa'`、`S.handle=handle`。
- 接入区新增一个「恢复」区块，与 `btn-pick`/`btn-snapshot` 并列，默认隐藏。

## 3. 兼容性与迁移

- **纯前端新增 + 文档更新**：不改磁盘格式、不改 CLI、不改仓库受契约约束的数据。
- 两处副本（源 `core/internal/trellis/assets/skills/**`、安装 `.agents/skills/**`）必须
  逐字节一致（req:write-time-conflict#skill-copy-consistency 同族守卫）。
- `.specrune/.template-hashes.json` 中两条安装副本哈希须同步刷新。
- 老浏览器 / 隐私模式不给 IndexedDB → R4 兜底，行为等同改动前。

## 4. 权衡取舍

| 取舍 | 选择 | 理由 |
|---|---|---|
| 自动静默 vs 每次确认 | 已授权则静默 | 目的就是省掉动作；确认框会把收益吃掉 |
| 单条 vs 最近列表 | 单条 | 用户诉求是「上次那个」，列表是超范围 |
| 分桶键用句柄名 vs 看板路径 | 看板路径 | 句柄名会撞（都叫仓库根名），路径每副本唯一 |
| 失效即清 vs 保留 | 失效即清 | 留坏记录只会每次恢复失败；清掉回到干净状态 |
| denied 即清 vs 保留 | 即清 | denied 是明确拒绝，留着重试也没意义 |

## 5. 回滚

改动集中在 HTML 一个文件 + SKILL.md + 哈希清单。回滚 = 从 HTML 撤掉 IndexedDB 段与
恢复区块、还原 SKILL.md、还原哈希两条。无数据迁移，IndexedDB 记录留着也无害（旧版
不读它）。

## 6. 备选方案

| 备选做法 | 否决理由 |
|---|---|
| **全局单键，不按看板路径分桶** | `file://` 共享同一 origin 存储，多项目看板会串目录（A 记住 B）。已列进 Anti-goals。 |
| **记住多个最近目录 + 列表选择** | 超出「上次那个」的诉求；单条即可，列表徒增 UI 与状态。 |
| **只存目录路径字符串（localStorage），打开时按路径自读** | 路径字符串拿不到 FSA 读权限，仍要用户手势走 picker；等于没省，还多一份可能过期的路径。 |
| **由外部把路径写进 URL（`?root=`）传入** | `file://` 页面无法据 URL 获得目录读权限；要生效得靠服务端或内嵌数据，落入被否决的方案 B/C。 |
| **每次打开都 `requestPermission`（不判 granted 静默）** | 把「零点击」降级成「每次一点」，没达到目的。 |
| **起本地服务端 / CLI 生成内嵌数据产物** | 破坏看板「零服务端、单文件」的设计前提（用户已在方案 A/B/C 中选 A）。 |
