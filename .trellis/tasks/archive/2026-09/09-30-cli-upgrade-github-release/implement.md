# Implement — specrune upgrade

## 有序清单

1. **修订 `docs/需求规格.md`（改行为先改规格）**
   - 头部：状态 v0.1.2 → v0.1.3，追加 v0.1.3 修订记录段（推翻 v0.1.1「不设 upgrade」裁决，理由：GitHub Release 分发已存在，前提失效）。
   - §1.4（L45）：该句中「不做任何形式的自更新……」标注被 §29 推翻（保留编号，~~删除线~~ + 追注）。
   - §3.4（L179）：「不设 `cli upgrade` 命令」条目改写为推翻记录，指向 §29。
   - §6.2（L321）：非目标清单中「任何形式的自更新」同样标注。
   - §14（L359）：风险表行内「不设 upgrade 命令」注记更新。
   - 追加 §29：upgrade 命令行为（API、资产命名、SHA256 校验、rename 链替换、`--check`、失败安全、checksums.txt 未签名的已知限制）。
2. `core/internal/cli/upgrade.go`：实现（结构见 design.md 数据流）。
3. `core/internal/cli/cli.go`：注册 `case "upgrade"` + help 文本。
4. `core/internal/cli/upgrade_test.go`：版本比较表驱动测试、资产名解析（含 windows .exe / arm64）、checksums.txt 解析、httptest 全流程（成功、校验失败不落盘、API 404、已是最新）。
5. 验证命令（均在 `core/` 下）：`go test ./...`；`golangci-lint run ./...`。
6. 手动验证（可选，本机 dev 构建可直接触网一次）：`go build` 后 `specrune upgrade --check` 对真实 release 查询成功；`specrune upgrade` 替换 bin/specrune 后 `version` 输出新 tag。

## 验证命令

```bash
cd core && go test ./... && golangci-lint run ./...
```

## 风险文件 / 回滚点

- `docs/需求规格.md`——编号纪律敏感（§N 只追加）；改前确认四处锚点行号未漂移。
- `core/internal/cli/cli.go`——仅加 case 与 help 行，不触其他分发逻辑。
- 回滚点：git 工作区干净起步；规格与代码各自独立可 revert。

## Pre-start 检查

- [ ] implement.jsonl / check.jsonl 已挂规格上下文（见 manifests）。
- [ ] `core/` 下全量测试基线为绿。
