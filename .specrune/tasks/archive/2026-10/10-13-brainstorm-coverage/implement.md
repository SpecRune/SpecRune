# implement.md — 增强 brainstorm skill 的边界条件覆盖

## 预检

- 权威源与安装副本当前逐字节相同（LF，6569 字节）：`core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md` = `.agents/skills/specrune-brainstorm/SKILL.md`。
- `## Artifact rules` 六章节名不动（`prdskeleton_test.go` 守卫）。

## 有序清单

1. **改源** `core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md`：
   1.1 在 `## Preconditions` 与 `## Planning flow` 之间插入 `## Coverage taxonomy`（八类，见 design §3.1）。
   1.2 紧随其后插入 `## Implicit requirements sweep`（见 design §3.2）。
   1.3 `## Question rules` 末尾追加意图类问题开放式一句（design §3.3）。
   1.4 `## Planning flow` 步骤 3 点明走 taxonomy + sweep（design §3.4）。
   1.5 `## Convergence gates` 增三条（design §3.5）。
   1.6 **不**改 `## Artifact rules` 与 `## Quality bar`。
2. **同步安装副本**：整文件拷 `assets/.../SKILL.md` → `.agents/skills/specrune-brainstorm/SKILL.md`，保持 LF 与逐字节一致。
3. **加守卫测试** `core/internal/trellis/brainstormcoverage_test.go`：断言 design §4 的四组标记（两个新节标题、八类目、gates 两条、question rules 一条）。
4. **跑测试**（在 `core/` 下）：
   - `go test ./internal/trellis/ -run 'Brainstorm|PRDSkeleton|SpecCheckGateRepoInstalledSkills'`
   - `go test ./internal/trellis/`
5. **规格**：不改 `.specrune/spec/`（design §5）。Phase 3 若发现需沉淀，再走 `specrune-update-spec`。

## 校验命令

```bash
cd core
gofmt -l internal/trellis/brainstormcoverage_test.go
go test ./internal/trellis/ -run 'Brainstorm|PRD|SpecCheckGateRepoInstalledSkills'
go test ./internal/trellis/
```

## 风险文件 / 回滚点

- 唯一有风险的是第 2 步同步：漏拷或换了行尾会让 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 红。
- 回滚：`git checkout` 两个 SKILL.md + 删新测试文件即可。

## pre-start 检查

- [ ] prd.md 的 Acceptance Criteria 每条都能对应到上述某个测试
- [ ] implement.jsonl / check.jsonl 至少各一条真实 spec 条目
