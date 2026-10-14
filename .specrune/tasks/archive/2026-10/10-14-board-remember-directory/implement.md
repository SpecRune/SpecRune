# 执行计划：看板记住上次目录

## 预检（开始前）

- [ ] `specrune task start` 已执行（由明确批准后触发）。
- [ ] `core/` 下 `go test ./...` 基线绿。
- [ ] 确认改动面：HTML 一个 + SKILL.md 一个 + 哈希清单两条；无 Go 改动。

## 有序清单

### 1. 源 HTML 加记忆层

- [ ] 在 `.agents/skills/specrune-board/assets/specrune-board.html`（先改一处，再同步）：
  - [ ] 加一个极小的 IndexedDB 封装（库 `specrune-board` / 仓 `handles`），只暴露
        `idbGet(key)` / `idbPut(key,val)` / `idbDel(key)`，全部 try/catch 包裹，
        失败即当「无记录」。
  - [ ] 加 `rememberKey()` = `location.pathname`；`rememberSave(handle)` /
        `rememberClear()`。
  - [ ] 加 `restoreLast()` 异步流程，按设计 §2.2：`queryPermission` → granted 静默载入 /
        prompt 显示恢复按钮 / denied 清除。载入复用 `collectFsa` + `loadFromCandidates`。
  - [ ] 接入区新增「恢复上次目录：<name>」按钮 + 「换一个目录」+ 「忘记该目录」，
        默认隐藏；仅在 prompt 分支显示。
  - [ ] `btn-pick` 成功后、`beacon-rescan` 成功后调用 `rememberSave`。
  - [ ] `restoreLast()` 在 `wire()` 末尾调用（不 await 阻塞首帧）。
- [ ] 新网络/权限边界复核：无 `requestPermission` 于无手势路径被调用；无写权限。

### 2. 更新技能正文

- [ ] `.agents/skills/specrune-board/SKILL.md` 的 `## How to use` 补一句：看板会记住
      上次目录，重开自动载入；
- [ ] `## Limits` 补一条：句柄存于浏览器本地；需要重新授权时会出现一次性「恢复」按钮
      （浏览器要求用户手势，无法完全零交互）；换浏览器 / 清缓存后需重选。

### 3. 双向同步（两处副本逐字节一致）

- [ ] 把改好的两个文件复制回源：
      `core/internal/trellis/assets/skills/specrune-board/{SKILL.md,assets/specrune-board.html}`。
      （或反之——以一份为真，另一份覆盖；不要两边各改。）
- [ ] 校验 `Get-FileHash` 两两一致。

### 4. 刷新哈希清单

- [ ] 用与既有清单相同的算法重算两条，写回 `.specrune/.template-hashes.json`：
      `.agents/skills/specrune-board/SKILL.md`、
      `.agents/skills/specrune-board/assets/specrune-board.html`。
- [ ] 抽一条既有条目反推算法自验一致。

## 验证命令

```powershell
# 1. 两处副本一致
Get-FileHash core\internal\trellis\assets\skills\specrune-board\assets\specrune-board.html
Get-FileHash .agents\skills\specrune-board\assets\specrune-board.html   # 两份 SHA256 相同
# SKILL.md 同理

# 2. 清单 / 一致性守卫
cd core; go test ./internal/trellis/ -run 'Manifest|Undistributed|Assets|Consistency' -count=1
cd core; go test ./... ; go vet ./...
```

```text
# 3. 真浏览器人工验收（必须，headless 证明不了 FSA/权限）
Chrome/Edge 以 file:// 打开看板：
  a. 首次选本仓根 → 正常渲染（不回归）
  b. 关闭标签页 → 重开同一文件 → 零点击直接渲染本仓
  c. 另开一个项目的看板副本 → 不被 b 的记录影响（分桶）
  d. 制造需重新授权的情形 → 出现「恢复上次目录：<name>」，点一次载入
  e. 删除被记住目录后重开 → 退回常规接入界面，无报错
  f. 点「忘记该目录」后重开 → 常规接入界面
  g. 快照模式（选择文件夹 / 拖拽）行为与改动前一致
```

## 风险点 / 回滚

| 风险 | 处置 |
|---|---|
| `file://` 下 IndexedDB 被策略拒绝 | 全链路 try/catch，退化为「无记录」；（Chrome/Edge 实测可用） |
| `requestPermission` 无手势抛错 | 只在按钮点击的同步链里调用；prompt 分支绝不自动调用 |
| 两处副本漂移 | 步骤 3 的 `Get-FileHash` 是硬门禁 |
| 哈希清单值写错 | 步骤 4 末尾反推算法自验；失败回退手工编辑 |
| 记忆键串项目 | 严格用 `location.pathname`；验收步骤 c 直接验它 |

**回滚** = 撤 HTML 的 IndexedDB 段与恢复区块、还原 SKILL.md、还原哈希两条。无数据迁移。

## 预检清单（进入实现前必须为真）

- [ ] 用户已明确批准本任务的三份规划产物；
- [ ] `specrune task start` 已执行。
