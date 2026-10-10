# implement.md — requirements 层建立与漂移修复

有序清单。每步都要能独立验证；带 ★ 的是不可跳过的闸门。

## 0 立项前

- [ ] 基线 `b6e3d6b`；确认 `bin/specrune` 与源码同步（本步会改 Go，改完重建）
- [ ] 只读对账：跑 `rg -o '§\d+(\.\d+)?(-\d+)?' docs/需求规格.md | sort -u` 得全量节号；
      对 `core` 与 `.specrune/spec` 跑同式得**被引用**节号集合；两集合差集 = 建锚优先级
- [ ] 输出仅检查不写盘：各 `## N.` 的行数、预估目标文件体积

## 1 定稿映射表

- [ ] 手工写 `anchors.map`：`§N → <file-stem>`（父 `design.md` §2 的映射）
- [ ] 手工写 slug：每个被引用节一个 `{#slug}`（`design.md` §2 规则）
- [ ] ★ 人工过一遍：映射表是本次唯一的判断产物，也是 review 对象
- [ ] 漂移项标注（`design.md` §4）：§57 待补、§50 误引待纠、无标题节号逐一定性

## 2 拆分

- [ ] 写一次性脚本（临时目录，不入库），按 `design.md` §1 契约切分
- [ ] ★ 对账：§N 计数守恒（输入节数 == 输出节数）；每文件 ≤ 32768 B
- [ ] 生成 `requirements/index.md`（文件清单 + 何时读；仿 `backend/index.md` 形态）
- [ ] 收尾：§5 并入所辖主题、§7 归 `decisions/` 或删、删修订记录与附录

## 3 修漂移

- [ ] 补 §57 → `injection-chain#research-package-priority`（依据 `d2815d3` 的实现与测试断言）
- [ ] 纠 `dispatch` 对 §50 的误引
- [ ] 逐条处置"被引用但无标题"的节号

## 4 映射表落盘 + speccheck 改造

- [ ] 生成 `requirements/anchors.json`
- [ ] ★ 先补负例测试（闸门为红的 Fixture），再改 `speccheck.go`：
      目标改新层根 / `anchor-ref` / 读 `anchors.json` 双认 / 加扫 Go 注释的 `req:` / 范围排除历史
- [ ] `Taskfile.yml:66` gate 步骤同步
- [ ] 验证：`task test`

## 5 删除与引用修正（同一提交）

- [ ] 删 `docs/需求规格.md`
- [ ] 同批改 `docs/功能对比-与上游Trellis.md` 里指向它的 markdown 链接 → 新锚点
- [ ] ★ 复核：`rg '需求规格\.md' .` 除历史记录外无命中
- [ ] 改写 `AGENTS.md` 的「需求规格」约定段

## 6 收尾

- [ ] `task test`（含恒真跑 gate）、`specs --check`、`specrune specs` 出现第二层
- [ ] ★ `git diff --stat` 证明 `.specrune/tasks/**`、`.specrune/sessions/**` 零改动
- [ ] 记录决策到任务；`task finish` → 等 PR 合入后再 archive

## 危险文件

| 文件 | 危险点 |
|---|---|
| `core/internal/trellis/speccheck.go` + `speccheck*_test.go` | 门禁本体；先测后改 |
| `Taskfile.yml` | 恒真跑 gate 步骤，改了必须真跑一次 |
| `AGENTS.md` | 约定；错写会让后续会话按旧约定走 |
