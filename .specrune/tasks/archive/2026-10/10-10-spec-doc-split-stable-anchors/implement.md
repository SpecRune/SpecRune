# implement.md — 需求规格拆分为稳定锚点规范层

本任务是**父任务**，只记进度。执行体是三个子任务，各一个 PR、可独立合入/回滚。
本文件是执行总表；每个子任务开工时把它那节搬进自己的实现清单。

## 开工前检查（父任务）

- [ ] `git rev-parse HEAD` 记基线，落到任务 `--meta base-rev=<sha>`。
- [ ] 建三个子任务并挂到本任务下：
  ```
  specrune task create "requirements 层建立与漂移修复" --slug req-layer-build        --description "..." --parent 10-10-spec-doc-split-stable-anchors
  specrune task create "全仓引用切锚与别名移除"       --slug req-anchor-cut         --description "..." --parent 10-10-spec-doc-split-stable-anchors
  specrune task create "backend 复述清成指针"         --slug req-backend-pointers   --description "..." --parent 10-10-spec-doc-split-stable-anchors
  ```
  （`--parent` 已够；`add-subtask` 留作补挂用。）
- [ ] 两个清单各配一条真实规范条目（零条目 `task start` 会被拒）：
  `specrune task add-context <子任务> implement .specrune/spec/backend/decision-writeback.md "决策留痕契约"`

## 子① `req-layer-build` — 建层（含修漂移）

产出：`requirements/` 层成型、`anchors.json` 固化、`speccheck` 双认、`docs/需求规格.md` 删除。
**本步不改任何现有引用**（旧 `§N` 靠 `anchors.json` 解析），因此风险最低。

- [ ] 生成 §N 清单对账：`rg -o '§\d+(\.\d+)?' docs/需求规格.md core .specrune/spec | sort -u`
- [ ] 按 `design.md` §2 拆 359 KB → `requirements/*.md`；每个被引用的 §N 落一个 `{#slug}`
- [ ] 写 `requirements/index.md`（文件清单 + 何时读；仿 `backend/index.md`）
- [ ] 生成 `requirements/anchors.json`（`§N → file#slug`，含子节如 `§4.3-1`）
- [ ] 修漂移：补 §57 → `injection-chain#research-package-priority`；纠 `dispatch` 的 §50 误引
- [ ] 删顶部修订记录（第 10–24 行）与附录（「已废弃的 §N」）
- [ ] `speccheck.go`：目标改新层根；`section-ref` → `anchor-ref`；读 `anchors.json` 双认；
      **新增扫描 `core/**/*.go` 注释里的 `req:`**；闸门范围显式排除 `tasks/`、`sessions/`、`.state/`
- [ ] `Taskfile.yml:66` 的 gate 步骤同步
- [ ] 删 `docs/需求规格.md`；**同批**改 `docs/功能对比-与上游Trellis.md` 里指向它的 markdown 链接
- [ ] `AGENTS.md`：改写「需求规格」段落的约定（权威位置 + 锚点形态 + 废除"只追加不重排"）
- [ ] 验证：`task test`（含 `TestSpecCheckGate`）、`specrune specs --check`、`specrune specs` 出现第二层
- [ ] 后置：`requirements/*.md` 逐文件确认 ≤ 32768 B

## 子② `req-anchor-cut` — 切锚 + 移除别名

产出：全仓引用从 `§N` 切到 `req:file#slug`；`anchors.json` 与 §N 别名支持删除。

- [ ] 写一次性迁移脚本（映射表驱动），重写句式 `需求规格 §N` → `req:<file>#<slug>`
- [ ] 覆盖面（按 `prd.md` 引用面表 1–8）：`core/**/*.go`（398+427）、`.specrune/spec/**`（169）、
      `Taskfile.yml`、`docs/功能对比-与上游Trellis.md`
- [ ] **改 go:embed 源**：`core/internal/trellis/assets/**`、`{pi,oc,cc,codex}platform/**`
- [ ] 重生成生成实例 + 元数据（`.template-hashes.json`、`.version`）；校验实例与源一致
- [ ] 移除 §N 别名支持（`speccheck`）与 `anchors.json`
- [ ] 验证：`task test`；`rg '§\d'` 在活引用面归零；`git diff --stat` 证明 `tasks/`、`sessions/` 零改动
- [ ] **确认 `.specrune/tasks/**`、`.specrune/sessions/**` 未被脚本触及**（R8 硬验收）

## 子③ `req-backend-pointers` — 清复述

产出：`backend/` 只讲实现、不再复述行为。

- [ ] 逐文件比 `backend/**` 与 `requirements/**`，标出复述行为的段落
- [ ] 改成一行 `req:` 指针（保留实现细节，删掉行为复述）
- [ ] 验证：`backend/` 无行为契约复述；`task test` 绿

## 风险文件与回滚点

| 文件 | 为何敏感 |
|---|---|
| `core/internal/trellis/speccheck.go` + `speccheck*_test.go` | 闸门本体；改错会让门禁静默失效 |
| `Taskfile.yml` | 恒真跑的 gate 步骤 |
| `AGENTS.md` | 仓库约定；错写会让后续会话按旧约定走 |
| `core/internal/trellis/{pi,oc,cc,codex}platform/**` | go:embed 源；改了必须重生成元数据 |
| `docs/功能对比-与上游Trellis.md` | 含指向被删文档的 markdown 链接 |

回滚：三 PR 各自 `git revert`，互不牵连。
