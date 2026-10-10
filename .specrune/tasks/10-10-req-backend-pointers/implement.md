# implement.md — backend 复述清成指针

## 0 立项前

- [ ] 基线 `feat/req-anchor-cut`；确认 `requirements/` 层锚点齐备（`specrune specs`）
- [ ] 列 `.specrune/spec/backend/**` 文件清单与体积（`decisions/` 除外）

## 1 标候选（只读，先不写）

- [ ] 逐文件读，按 `design.md` §1 准据标出「纯复述」候选
- [ ] ★ 对每个候选在 `requirements/` 层找对应锚点；**找不到的一律淘汰**（改保留）
- [ ] 输出候选清单（文件 + 段落 + 目标锚点）供复核——这是本步唯一的判断产物

## 2 清理

- [ ] 逐处把候选里的纯复述句换成 `req:<file>#<slug>` 指针
- [ ] 同段内的实现内容（`file:line`、签名、代码块、键名）原地保留
- [ ] 不动 `decisions/`

## 3 复验

- [ ] ★ 规则守恒核对：逐处对照 requirements 层，确认被删的规则都能指认到
- [ ] `task test`（含恒真跑 gate）、`specs --check`、`specrune specs`
- [ ] backend 层文件 ≤ 32768 B
- [ ] ★ `git diff --stat` 证明 `.specrune/spec/**/decisions/**`、`.specrune/sessions/**` 零改动

## 4 收尾

- [ ] 记录决策；`task finish` → 提交 → 归档

## 危险文件

| 文件 | 危险点 |
|---|---|
| `.specrune/spec/backend/**`（16 个被注入的实现规范） | 过删会让子代理丢上下文；准据第 1 条是护栏 |
| `.specrune/spec/**/decisions/**` | 冻结历史，一行都不许动 |
