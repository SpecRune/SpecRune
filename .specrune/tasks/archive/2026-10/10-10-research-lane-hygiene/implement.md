# 实现清单：research 车道卫生

前置：`specrune task start`（**需先拿到用户对 planning summary 的明确批准**）。

## 步骤

1. [ ] **先改规格**：`req:injection-chain#subagent-dispatch` 收紧 research 产物形态；`req:subagents#codex-host-integration` 增"车道越界 → error"。→ 验证：`./bin/specrune.exe specs --check` 绿。
2. [ ] 三份源模板 `## Stay in your lane` 增禁令（措辞一致）。→ 验证：`go test ./internal/trellis/ -run ResearchAgentEvidenceCardConsistency`（Evidence card 节未动，应仍绿）。
3. [ ] 同步两份安装副本（`.opencode/agents/specrune-research.md`、`.pi/agents/specrune-research.md`）与源逐字节一致。→ 验证：同测试的副本一致性分支不再报"副本落后于源"。
4. [ ] `doctor.go` `doctorTask`：把 78-81 行的静默跳过改为记 `errors`（子目录 / 非 `.md`）。→ 验证：新增 `doctor_test.go` 负例先红、改后绿。
5. [ ] 刷新 `.template-hashes.json` 中变更安装副本的哈希（`specrune update` 会重算不变文件哈希；以实测命令为准，`--dry-run` 先看）。→ 验证：`git diff` 只含预期条目。
6. [ ] 全量：`task test` / `task lint` / `./bin/specrune.exe specs --check` 绿；`./bin/specrune.exe doctor` 对本仓恒绿。

## 风险文件

- `core/internal/trellis/doctor.go`（改动面小，但直接改 doctor 语义——新错误进既有 `errors` 通道，退出码已是 `errors>0→1`，无需动 `cli/doctor.go`）。
- 模板多副本：漏一处**不会报错**，只有 `agents_consistency_test.go` 的副本一致性分支能抓（`.claude` 安装位本仓不存在，测试自动跳过）。

## Rollback 点

- 第 2-3 步（模板）与第 4 步（doctor）分属独立改动，可分别 revert；无数据迁移。

## 验证命令

```bash
cd core
go test ./internal/trellis/ -run 'Doctor|ResearchAgent' -count=1
cd ..
task test && task lint
./bin/specrune.exe specs --check
./bin/specrune.exe doctor   # 本仓当前应恒绿
```
