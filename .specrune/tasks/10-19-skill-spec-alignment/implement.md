# implement: skill 文档按 Agent Skills 规范整改

## 改动清单（按顺序）

### 1. description 收敛（R1，13 个 SKILL.md）

规则：保留「做什么 + 何时用」+ 全部触发词（`/` 手势、中文词、`NOT for`），删修饰从句。

- [ ] `specrune-before-dev`
- [ ] `specrune-board`
- [ ] `specrune-brainstorm`
- [ ] `specrune-break-loop`
- [ ] `specrune-check`（同时删掉写死的 "Phase 2 step 2.2"）
- [ ] `specrune-continue`
- [ ] `specrune-finish-work`（同时删掉不属实的 "capture spec updates"）
- [ ] `specrune-meta`
- [ ] `specrune-session-insight`
- [ ] `specrune-spec-bootstrap`
- [ ] `specrune-spec-health`
- [ ] `specrune-start`
- [ ] `specrune-update-spec`

### 2. progressive disclosure 拆分（R2）

- [ ] `specrune-update-spec`：Mandatory shape 代码块（84–92 行）原文移入
      `references/code-spec-shape.md`，SKILL.md 留指向 + "when the mandatory trigger applies"。
- [ ] `specrune-board`：`## Limits`（57–77）原文移入 `references/limits.md`。
- [ ] `specrune-brainstorm`：`## Coverage taxonomy` + `## Implicit requirements sweep`
      （41–77）原文移入 `references/coverage-checklists.md`。**注意**：
      `brainstormcoverage_test.go` 断言这两节的正文在 SKILL.md 内，需同步把读取面
      改成「SKILL.md + 它引用的 references」——这是本任务唯一放松断言的地方。
- [ ] `specrune-session-insight`：正文 `## mem, concretely` 段（48–56）移入既有
      `references/cli-quick-reference.md` 或新 `references/mem-commands.md`（二选一，按下述判据）。

### 3. 合并重复职责（R3）

- [ ] `specrune-start`：Step 3 路由表改为指向 `specrune-continue` 的唯一路由表；
      只保留「无绑定任务」的判断。
- [ ] `specrune-finish-work`：正文补一句「spec 更新见 `specrune-update-spec`」。

### 4. 新增闸门测试（R4）

- [ ] `core/internal/trellis/skilldocs_gate_test.go`：
      `TestSkillDescriptionsFitHostBudget`（G1）、
      `TestSkillReferencesResolve`（G2）、
      `TestSkillReferencesStayOneLevelDeep`（G3）。
- [ ] 同步调整 `brainstormcoverage_test.go` 的读取面（见 2.3）。

### 5. 同步安装副本（R6）

- [ ] 把嵌入源逐个复制到 `.agents/skills/`（含新增 references）。
- [ ] 跑两侧一致性测试。

## 验证命令

```bash
cd core
go build ./...
go vet ./...
go test ./internal/trellis/ -count=1
```

```bash
# 一致性：逐字节
cd core && go test ./internal/trellis/ -run 'InstalledSkillsMatchEmbeddedSource|EmbeddedSourceMatchesInstalledCopy' -count=1
```

## 风险文件 / 回滚点

| 文件 | 风险 | 回滚 |
|---|---|---|
| `brainstormcoverage_test.go` | 唯一放松断言的位置 | 单文件 revert |
| 13 个 `SKILL.md` | 触发词丢失会改变技能唤醒面 | 单文件 revert |
| `skilldocs_gate_test.go` | 新文件，不影响生产 | 删除即可 |

## 启动前检查

- [ ] 确认 `feature/task-branch-guard` 上的未提交改动只有本任务目录
- [ ] 确认当前分支不是 master
