# 全仓引用切锚与 §N 别名移除

> 父任务 `10-10-spec-doc-split-stable-anchors` 的子任务②。
> 基线 = `feat/req-layer-split`（子① 已建成 `requirements/` 层 + `anchors.json`）。

## Goal

把活引用面上的 `§N` 引用改写为 `req:<file>#<slug>`，同步 go:embed 源与生成实例，然后
**移除 `§N` 别名支持与 `anchors.json`**——切锚完成后，旧编号体系不再是任何活引用的解析路径。

## Requirements

- 按 `anchors.json` 重写：`core/**`（Go 注释 + embed 源）、`.specrune/spec/backend/**`、
  `.specrune/spec/requirements/**`、`Taskfile.yml`、`docs/功能对比-与上游Trellis.md`、`AGENTS.md`
- **不动**（冻结历史）：`.specrune/tasks/**`、`.specrune/sessions/**`、
  `.specrune/spec/**/decisions/**`（后者本就豁免引用校验）
- 改 embed 源 → 重建二进制 → `specrune update` 重生成实例与元数据（R7）
- 移除 `speccheck` 的 `§N` 别名解析（读 `anchors.json` + 逐级剥离回退）与 `anchors.json` 文件
- 同步改掉描述「过渡期别名表」的规格文本（`consistency.md` §12、`requirements/index.md`、`AGENTS.md`）

## Acceptance Criteria

- [ ] 活引用面中**指向行为规格的** `§N` 引用全部改写为 `req:<file>#<slug>`；残留的 `§\d`
      仅限**带文档名限定的跨文档引用**（如 `disk-format.md §2`、`test-thinking §3b`、
      任务 `design.md §5`、`docs/功能对比` 自身小节）——改了才是张冠李戴
- [ ] `task test` 全绿、`specs --check` 退出码 0
- [ ] `anchors.json` 不存在；`speccheck` 里无任何 `§N` 解析路径
- [ ] 生成实例与 embed 源**逐字节一致**；`.template-hashes.json` 元数据已提交
- [ ] **无历史记录被改**：`.specrune/sessions/**`、`.specrune/spec/**/decisions/**` 零改动；
      `.specrune/tasks/**` 仅**当前任务自身**的流程文件在动（prd/task.json/清单/design/implement），
      无任何历史任务文件被改。注：「`tasks/**` 整体零 diff」不可达——工作流本身要写当前任务
- [ ] `requirements/**` 每个文件 ≤ 32768 B（注入预算，`TestSpecCheckGateSpecFilesFitMaxFileBytes` 强制）

## 执行裁决（2026-10-10，实现后）

| # | 情况 | 裁决 |
|---|---|---|
| 1 | 原 AC「`rg '§\d'` 归零」不可达：残留 91 处是带文档名限定的跨文档引用 | **修正 AC**（见上），非实现缺陷 |
| 2 | 删/精简 21 处「本节按 §N 只追加规则新增，§1–§NN 编号与内容不动」元注（涉 10 文件） | **接受**：该规则已由 D6 废除，元注随之失真；凡从句后还有实际内容的，内容改用 `req:` 保留（check 代理逐对核对）。**副作用是 `req:` 展开令 `engineering.md` 一度 32787 B 超预算**，删后回落 32466 B |
| 3 | `docs/功能对比` 自身小节引用（§2.5/§4/§6.1…）刻意保留 | **接受**：那是该文档自己的编号 |
| 4 | check 代理查出 1 处「改写法顺手改了意思」：`backend/quality-guidelines.md:266` 说「用 §N」却给了 `req:` 例子 | **已修**（改为 `req:<file>#<slug>`）。同时订正 4 处已不成立的「§N 与 req:」措辞注释 |
| 5 | `scope.md` 的 `§6.1-8 ~ 11` → 单锚（同一目标，丢区间细节） | **接受**：与子① 已接受的子项精度限制同源，仅知会 |

## Out of scope

- 不改行为契约的内容（只换引用写法）。
- 不清 `backend/` 的复述（子③）。
