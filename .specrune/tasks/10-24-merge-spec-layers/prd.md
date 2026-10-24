# spec 两层合并为单层

## 背景

`.specrune/spec/` 原本是 `requirements/`（行为权威，20 文件）与 `backend/`（实现约定，23 文件）
两棵并列子树，靠**目录名**区分谁是权威。长时间运行后出现三类腐化：

1. **退役块沉积**——被取代的契约正文留在原地，只加一行「已被 X 取代」，不断膨胀；
2. **两个索引**——`requirements/index.md` 与 `backend/index.md` 各自维护，容易漏收录；
3. **跨层双写**——同一主题分住两处，`req:` 引用要在两个命名空间之间跳。

对 SpecRune 这类没有「前端/后端」业务分界的工具，两层的收益不足以抵消上述成本。
决策：**合并成单层**，并接受「按读者区分」这一信息丢失（决策理由已存于 task archive /
`.agents/notes/`，需要内容也已实现为代码）。

## 目标

### 1. 单层树的形态

| 位置 | 内容 | 判据 |
|---|---|---|
| `spec/*.md` | 行为与范围的权威（散文） | 目录深度 = 1 |
| `spec/backend/*.md` | `core/` 的 Go 实现约定 | 目录深度 = 2 |
| `spec/guides/*.md` | 写作与思考指南 | 目录深度 = 2 |

`spec/index.md` 是**唯一**索引，原 `backend/index.md` 删除。

### 2. 引用兼容

`req:` 解析顺序改为三级回退，**116 条历史 `req:backend/...` 引用一条都不必改写**：

```
spec/<layer>/<file>.md  →  spec/<layer>/<stem>-*.md  →  spec/<file>.md
```

第二级用于同名不同义的文件（`injection-chain` 行为契约 vs `injection-chain-impl` 实现）。

### 3. 锚点并列

标题行支持 `### 已退役：X {#a} {#b}`，否则墓碑块「一个 slug 一个标题」会把删正文省下的行还回去。
判据是**完整 token**（前后空白或行首尾），散文里提到的 `{#a}` 不算锚点。

## 验收标准

- [ ] `specs --check` 0 真错误（历史基线：0 真错误 / 30 文档示例）
- [ ] `go build ./...`、`go vet ./...` 全过
- [ ] `go test ./internal/trellis/` 全过
- [ ] `go test ./internal/cli/` 全过
- [ ] 每个 spec 文件 ≤ 32768 B（`TestSpecCheckGateSpecFilesFitMaxFileBytes`）
- [ ] 退役块行数下降，且没有新增
- [ ] 新增测试钉住「并列锚点可解析」与「散文提及不算锚点」

## 非目标

- 不改 `spec/` 之外的运行时行为（任务状态机、注入链逻辑本身不变）
- 不删除零引用的写作规范（`quality-guidelines` 等 5 份迁入 `guides/`，保留内容）
- 不动 `naming-review.md`（属「调研流水账」，与退役块不同源）
- 不重写任何契约的语义——本次只搬位置、删历史、改判据

## 已知代价

**合并会撞上注入预算上限。** 两层的存在一直在替 32 KB 上限承重：散文与实现分住两个文件时各自不超限，
合并成一份就超。`injection-chain.md` 实测 55337 B。

处置：沿用该文件自身已有的做法（「触达注入预算上限后的纯搬运」），拆出
`backend/injection-chain-impl.md`。**这是合并方案与预算上限的必然妥协，不是未完成项。**

**散文层豁免的判据必须从目录名改成目录深度。** 原判据是「路径含 `/requirements/`」，
合并后散文在根目录、该判据整体失效，打开即报 165 条真错误（逐类核对真错误 0 条，
与 req:consistency#check-scope-classes 记录的 150 条裁决同源）。
