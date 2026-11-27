# 实施计划：任务决策提升闭环

## 开始前检查

- [ ] 确认当前任务为 `11-27-decision-promotion-loop`，不触碰 `11-25-trim-noise-comments/`。
- [ ] 读取 `.specrune/spec/index.md`、任务工作流、review、update-spec 和相关 core/guides 索引。
- [ ] 记录改动边界：技能/模板/spec/测试；不新增 CLI、不新增 ADR/decisions、不过滤整份 design、不回溯旧任务、不写 session/mem；自动提升只允许合格结构化摘要。
- [ ] 先写失败测试，再改资产与模板。

## 有序步骤

1. [ ] 为决策摘要、受控自动提升判定和不安全时只提示边界补回归测试，验证其当前失败原因正确。
2. [ ] 更新 brainstorm 的 design.md 写作约定，统一摘要字段并保持备选章节锚点。
3. [ ] 更新 review、finish-work、update-spec 的衔接说明及 native/tdd workflow 模板，加入逐条判断、受控自动写入和不明确时只提示。
4. [ ] 在现有相关 spec 文件中登记可引用的提升契约，写明来源/取代关系规则；不复制任务决策正文。
5. [ ] 运行格式、单元测试、spec 检查；修复失败并重新做 fresh review。
6. [ ] 检查所有验收标准与跨宿主文本一致性，确认自动写入只调用现有 update-spec 流程；没有整份 design、ADR/decisions、session/mem 或旧任务回写路径。

## 验证命令

```text
cd core && go test ./... -count=1
gofmt -l .
go vet ./...
specrune specs --check
```

另运行仓库既有 lint/build 命令（以当前项目入口为准），并用现有模板一致性测试覆盖 native/tdd 两份输出。

## 风险文件与回滚点

- `.agents/skills/specrune-brainstorm/SKILL.md`、`.agents/skills/specrune-review/SKILL.md`、`.agents/skills/specrune-finish-work/SKILL.md`、`.agents/skills/specrune-update-spec/SKILL.md`：写作与流程权威，改动需同步测试。
- `core/internal/specrune/workflowtemplates.go` 及 native 模板资产：跨项目生成面，任何不一致都可能让新项目缺步骤。
- `.specrune/spec/`：只新增单一契约块，写入前检索；合格摘要可受控自动写入，冲突/目标/取代关系不明时只提示，优先修正现行权威而非并列新增。
- 回滚优先删除新增指导/契约和对应测试；不修改任务历史、不回退其他工作树改动。
