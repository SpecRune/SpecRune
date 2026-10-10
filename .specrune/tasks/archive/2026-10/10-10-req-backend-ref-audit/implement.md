# implement.md — backend 引用归属审计与锚点形态

带 ★ 的是不可跳过的闸门。

## 0 立项前

- [ ] 基线 `feat/req-backend-pointers`；确认 `origin/feat/req-layer-split` 已含子②
- [ ] 量体积：`backend/**` 各文件当前字节数（上限 32768）
- [ ] 出清单：`git diff db769b4 84fd3f8 -U0 -- .specrune/spec/backend | rg '^-[^-]' | rg '\x{A7}\d' | rg -v '需求规格'`（预期 35 条）
- [ ] 补 Go 侧同类：`core/**` 注释里指向 backend 规范的引用（已知 `cli/context.go:228` 一处）

## 1 逐条判定（只读，先不写）

- [ ] 对每处取原文上下文，按 `design.md` §1 判 (a)/(b)/(c)/(d)
- [ ] ★ (a) 类逐条复核目标锚点内容是否撑得住该句——**不符的降级为 (b)/(c)/(d)**
- [ ] 产出**判定表**（原文 → 归属 → 目标锚点 → 证据：上下文名词 ↔ 目标节标题），供复核
- [ ] ★ 判定表是本步唯一的人工判断产物；未定性的不许进入下一步

## 2 补锚点

- [ ] 给 backend 规范的顶层节补 `{#slug}`（仅 `## `；slug 文件内唯一）
- [ ] 涉及文件逐个体积复核 ≤ 32768 B

## 3 修正引用

- [ ] (b)/(c) 类改成 `req:backend/<file>#<slug>`
- [ ] (a) 类复核通过的保留；不通过的按修正后的归属改写
- [ ] (d) 类与其余引用**一概不动**

## 4 speccheck 扩展

- [ ] ★ 先补负例测试：`req:backend/<file>#<不存在>` 必须报 `anchor-ref`；`req:backend/<file>#<存在>` 不报
- [ ] 再改实现：解析面从 `requirements` 层扩到 spec 树内的任意层，层名取 token 前缀
- [ ] 回归：既有不带层前缀的引用解析路径**不变**（1782 处）
- [ ] 同步 `requirements/consistency.md` §12 的说明（引用形式表加一行 backend 跨层形）
- [ ] `task test`

## 5 复验与收尾

- [ ] ★ 判定表逐条对账：35 处全部有归属与落点
- [ ] ★ 抽验：修正后的引用，目标节标题与上下文名词相符
- [ ] `specs --check`、`specrune specs`
- [ ] backend 文件 ≤ 32768 B
- [ ] ★ `git diff --stat` 证明 `.specrune/spec/**/decisions/**`、`.specrune/sessions/**` 零改动
- [ ] 记录判定表与决策；`task finish` → 提交 → 归档

## 危险文件

| 文件 | 危险点 |
|---|---|
| `core/internal/trellis/speccheck.go` + 测试 | 门禁本体；先测后改；向后兼容既有 1782 处引用 |
| `.specrune/spec/backend/**`（16 个高注入文件） | 加锚点与改引用都要保住体积上限 |
| `.specrune/spec/requirements/consistency.md` §12 | 引用形式的权威描述 |
