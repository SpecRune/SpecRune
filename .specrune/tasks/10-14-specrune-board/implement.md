# 执行计划：离线看板 specrune-board.html

## 预检（开始前）

- [ ] `specrune task current` 绑定本任务（`task start` 由明确批准后执行）。
- [ ] `core/` 下 `go test ./...` 基线绿。
- [ ] 确认改动是纯新增：`git status` 只应多出本任务目录，无既有文件被改。

## 有序清单

### 1. 写看板本体（源文件）

- [ ] 创建 `core/internal/trellis/assets/skills/specrune-board/assets/specrune-board.html`。
  - 结构参照参考实现的视觉层（微网格背景、磨砂顶栏、KPI 仪表、tab 甲板、详情抽屉、
    全局搜索浮窗），但数据层完全重写为 SpecRune 的三类磁盘格式。
  - 顺序：① 数据接入（FSA + `webkitdirectory` + 拖拽 + 目录定位）→ ② 解析器
    （frontmatter / `task.json` / jsonl / 锚点 / 会话记录）→ ③ 索引（req 引用图 +
    正向 / 反向 / 悬空 + 任务树 + 会话时间线）→ ④ 渲染（4 个 tab + 抽屉 + 搜索）。
  - 空态、警告角标、定位失败提示一并实现（R9）。

### 2. 写技能正文

- [ ] 创建 `core/internal/trellis/assets/skills/specrune-board/SKILL.md`。
  - YAML frontmatter：`name` / `description`（触发词写在 description 里，供宿主发现）。
  - 正文：**何时用**（想看整体视图 / 排查悬空 `req:` 引用 / 回顾某任务产物）、
    **怎么用**（Chrome/Edge 双击 `assets/specrune-board.html` → 选仓库根或 `.specrune/`）、
    **限制**（非 Chromium 为快照模式；只读；不自动刷新）。

### 3. 同步安装副本（两处副本逐字节一致）

- [ ] 复制到 `.agents/skills/specrune-board/SKILL.md`；
- [ ] 复制到 `.agents/skills/specrune-board/assets/specrune-board.html`。
- [ ] 校验：两两 `Get-FileHash` 比对一致（或 `git diff --no-index`）。

### 4. 刷新哈希清单

- [ ] 向 `.specrune/.template-hashes.json` 的 `hashes` 补两条（键按现有排序插入）：
  - `".agents/skills/specrune-board/SKILL.md"`
  - `".agents/skills/specrune-board/assets/specrune-board.html"`
- [ ] 值是 `ComputeHash(文件内容)` 的 sha256 十六进制；用现有条目反推算法自验：
  对任一既有条目重算，须与其清单值一致。

## 验证命令

```powershell
# 1. 两处副本一致（源 vs 安装副本）
Get-FileHash core\internal\trellis\assets\skills\specrune-board\assets\specrune-board.html
Get-FileHash .agents\skills\specrune-board\assets\specrune-board.html
# 两份 SHA256 必须相同；SKILL.md 同理。

# 2. 哈希清单条目与实际内容相符（用同一算法重算逐条比对）
cd core; go test ./internal/trellis/ -run 'Manifest|Undistributed|Assets' -count=1

# 3. 全量门禁
cd core; go test ./...          # 含 speccheck gate
cd core; go vet ./...
```

```text
# 4. 真实数据人工验收（必须用真浏览器，不能只跑测试——req:backend/ui-guidelines#why-code-spec）
用 Chrome/Edge 以 file:// 打开看板 → 选本仓根 →
  规范 tab：计数 == (Get-ChildItem .specrune\spec -Recurse -Filter *.md).Count
  任务 tab：出现 10-14-specrune-board 与归档任务 10-13-session-record-metadata-wiring
  会话 tab：出现 20261013T083938-b9b4，正文可读
  断网重开：页面仍渲染
```

## 风险点 / 回滚

| 风险 | 处置 |
|---|---|
| 两处副本漂移 | 步骤 3 的逐字节比对是硬门禁；`agents_consistency_test.go` 同族纪律 |
| 哈希清单条目写错（键序 / 值不匹配） | 步骤 4 末尾用既有条目反推算法自验；失败则回退手工编辑 |
| 大 HTML 影响 embed 体积 | 单文件 ~100KB 量级，可接受；不做压缩 |
| 改动意外触碰既有文件 | 只新增 + 清单追加；`git status` 复核 |

**回滚** = 删除 4 个新文件 + 从 `.template-hashes.json` 删 2 条。纯新增，无数据迁移。

## 预检清单（进入实现前必须为真）

- [ ] 用户已明确批准本任务的三份规划产物；
- [ ] `specrune task start` 已执行（绑定会话，避免多 worktree 串任务）。
