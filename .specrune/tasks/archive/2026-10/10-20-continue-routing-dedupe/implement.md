# implement: 合并 continue 命令与技能的两份路由文本

## 改动清单

### 1. 技能侧接收权威（`assets/skills/specrune-continue/SKILL.md`）

- [ ] 保留现有九行状态表与 Phase rules。
- [ ] 从命令版并入去编号说明中命令侧独有的细节：`--step` 对不存在的编号返回空且
      退出 0（技能侧现有的 "deliberately absent" 段已有大义，需确认不丢字）。
- [ ] 正文补一句：用户可运行 `/specrune-continue`，与本技能内容一致。

### 2. 命令侧退化为手势入口（`assets/commands/continue.md`）

- [ ] 删除 Step 2 的九行状态表。
- [ ] 保留 Step 1（`specrune task current` / `specrune context --mode phase`）与
      Step 3（`--step <X.X>` 取号）。
- [ ] Step 2 改为：路由判据在 `specrune-continue` 技能里，加载它。

### 3. 闸门迁移（`core/internal/trellis/workflow_consistency_test.go`）

- [ ] `TestContinueExplainsWhyNumbersAreAbsent`：数据源从 `commandAsset(t,"continue")`
      改为技能源码；断言 `per-turn breadcrumb`、`tdd`、`native` 不变。
- [ ] `TestTerminalStatusesHaveRoutingBranches`：对 `continue` 读技能源码，
      `start` 仍读命令正文；`canceled`/`done`/`completed` 断言不变。
- [ ] 新增一条：命令正文**不再**包含九行状态表的标志行
      （`planning, no \`prd.md\``），防止有人把它加回去。
- [ ] 加一个读取技能的 helper（不复用 `commandAsset`，语义不同）。

### 4. 同步安装副本

- [ ] 技能：`core/internal/trellis/assets/skills/` → `.agents/skills/`。
- [ ] 命令：本仓 `.pi/prompts/specrune-continue.md` 需与嵌入源一致（若测试要求）。

## 验证命令

```bash
cd core
go build ./...
go vet ./...
go test ./internal/trellis/ -count=1
```

```bash
# 状态表只剩一处
rg -c 'planning, no `prd.md`' core/internal/trellis/assets/skills/specrune-continue/SKILL.md \
                             core/internal/trellis/assets/commands/continue.md
```

## 风险文件 / 回滚点

| 文件 | 风险 | 回滚 |
|---|---|---|
| `assets/commands/continue.md` | 删表后闸门红 | 单文件 revert |
| `workflow_consistency_test.go` | 读取面换源被误读为放松 | 逐条对照断言字面量 |
| `assets/skills/specrune-continue/SKILL.md` | 并入说明时丢字 | 单文件 revert |

## 启动前检查

- [ ] 当前分支不是 master
- [ ] 工作树只有本任务目录未提交
