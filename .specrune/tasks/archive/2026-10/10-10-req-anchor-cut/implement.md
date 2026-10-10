# implement.md — 全仓引用切锚与 §N 别名移除

带 ★ 的是不可跳过的闸门。

## 0 立项前

- [ ] 基线 `feat/req-layer-split`；确认 `anchors.json` 存在且被引用 token 零未解析
- [ ] 只读盘点：活引用面各处 `§\d` 计数（`core` / `.specrune/spec/{backend,requirements}` / Taskfile / docs/功能对比），与冻结面对照

## 1 改写（先写脚本，跑只读 dry-run）

- [ ] 写一次性脚本（临时目录，不入库），按 `design.md` §1 契约
- [ ] ★ dry-run 对账：命中数 == 盘点数；列出所有映射缺失的 token（应为 0）
- [ ] 应用：`core/**`、`.specrune/spec/backend/**`、`.specrune/spec/requirements/**`、`Taskfile.yml`、`docs/功能对比-与上游Trellis.md`、`AGENTS.md`
- [ ] 幂等复核：重跑 dry-run 输出为空
- [ ] ★ 复核：`rg '§\d'` 在活引用面归零；冻结面（tasks/sessions/decisions）逐字未动

## 2 embed 源与生成实例

- [ ] 改 embed 源：`core/internal/trellis/assets/**`、`{pi,oc,cc,codex}platform/**`
- [ ] `task build` 重建二进制
- [ ] `specrune update --dry-run` 看清单 → `-y` 应用
- [ ] ★ 逐字节复核：生成实例 == embed 源（哈希相等）
- [ ] 提交元数据（`.template-hashes.json`、`.version`）

## 3 别名移除

- [ ] `speccheck.go`：删 `anchors.json` 读取与逐级剥离回退；只认 `req:`
- [ ] 删 `requirements/anchors.json`
- [ ] 文字面同步：`requirements/consistency.md` §12、`requirements/index.md`、`AGENTS.md`
- [ ] 相应测试夹具同步（`speccheck_test.go` / `speccheck_gate_test.go` / `spec_check_test.go` 里以 `§N` 为夹具的用例改成 `req:`，或删除别名专属用例）
- [ ] `task test`

## 4 收尾

- [ ] `rg '§\d'` 活引用面归零复核；`specs --check`；`specrune specs`
- [ ] ★ `git diff --stat` 证明 `.specrune/tasks/**`、`.specrune/sessions/**` 零改动
- [ ] 记录决策；`task finish` → 提交 → 归档

## 危险文件

| 文件 | 危险点 |
|---|---|
| `core/internal/trellis/speccheck.go` + 测试 | 门禁本体；别名移除与夹具必须同步，否则红/静默失效 |
| `core/internal/trellis/{pi,oc,cc,codex}platform/**` + `assets/**` | go:embed 源；改了必须重建并重生成元数据 |
| `Taskfile.yml` | 恒真跑 gate |
| `AGENTS.md` | 仓库约定 |
