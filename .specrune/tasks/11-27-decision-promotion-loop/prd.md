# 建立任务决策提升机制

## Goal

让每个包含真实技术决策的任务都能留下可复用、可判断的决策记录，并在任务收尾时明确判断哪些决策应提升为现行 spec。采用受控自动提升：只有结构化摘要同时满足跨任务、长期有效、可验证、当前仍有效，且目标 spec、冲突和取代关系均明确时才自动写入既有 spec；否则只提示，由用户/Agent 显式处理，避免第二真相源或错误契约。

## Confirmed Facts

- SpecRune 已把 `design.md` 作为任务级技术设计，把 `.specrune/spec/` 作为现行规范；session record / mem 分别承担做过什么与为什么，不能互相替代。
- `design.md` 已有 `## 备选方案` / `## Alternatives considered` 门禁；本任务不改变该门禁，也不引入独立 ADR 或 `decisions/` 存储。
- `specrune-update-spec` 已规定：写 spec 前先检索现行契约与历史；新块取代旧块时使用 `取代：req:<file>#<slug>`；决策过程留在任务记录或 design.md。
- 当前 tdd workflow 的 Phase 3 要求更新 spec，但没有说明如何从任务决策判断“应提升/不应提升”，review 也没有决策候选检查。
- 本仓库的产品约束是外部项目优先；模板、技能和规范正文不能写死本仓库历史。

### Decomposition decision

- 采用单任务，不拆子任务：统一写法、提升判断、来源/取代关系必须一起验收；单独交付任何一段都会留下新的流程断点或双真相源。

## Requirements

- 在 brainstorm 的 `design.md` 写入侧约定中，明确一个统一的“决策摘要”结构：选择、原因、代价/权衡、影响范围、重新评估条件；保留备选方案章节作为决策证据，不另建 ADR 文件。
- 在 review 与 finish/workflow 指引中增加可执行的提升判定：跨任务有效、长期有效、可验证且属于现行行为/约束的决策才成为 spec 候选；一次性实现细节、未验证判断、仅解释过程的内容不提升。
- 明确受控自动提升只处理结构化决策摘要：目标 spec、冲突和取代关系明确时可自动写入既有 spec；任一条件不明确只提示。写入前必须先检索现有契约，并在替代既有契约时保留 `取代：` 关系和来源任务。
- 同步 tdd/native 工作流模板及相关技能/规范说明，避免不同宿主或新初始化项目得到不同收尾行为。
- 增加测试/检查，验证新写法、候选判断、不安全时只提示的边界、来源与取代关系在相关模板/技能表面一致。

## Acceptance Criteria

- [ ] `design.md` 写作规范包含统一决策摘要字段及合法的备选方案要求；测试 `TestBrainstormDesignDecisionSummaryContract` 能从实际技能资产验证这些字段和锚点存在。
- [ ] workflow 的 review/finish 指引能让执行者对每条决策做“提升 / 保留任务记录”的判断，并明确四项提升条件；测试 `TestWorkflowDecisionPromotionGuidanceConsistent` 覆盖 native 与 tdd 模板及相关技能文本。
- [ ] 文案明确：合格结构化摘要自动调用现有 update-spec 流程写入既有 spec；目标、冲突或取代关系不清时只提示，写入失败不阻断归档；同时禁止整份 design 自动复制、ADR/decisions、session/mem 和旧任务回溯，并验证这些边界。
- [ ] 任务完成前的检查清单要求逐条处理决策候选，且一次性细节、未验证判断、过程记录被明确排除；测试 `TestFinishDecisionPromotionChecklist` 验证 finish/update-spec 的衔接。
- [ ] 相关现行 spec 新增一个可引用的决策提升契约，且 `specrune specs --check`、现有 Go 测试、格式检查通过；测试由 `go test ./...`、`gofmt -l .` 和 spec check 共同证明。

## Out of Scope

- 不新增独立 ADR 文件、`decisions/` 目录、数据库或 CLI 命令；不复制所有 design.md 到 spec。
- 不由 `task finish`、archive 或其他自动流程无条件创建/修改 spec；受控自动提升不得过滤整份 design.md、不得回溯或自动修复已归档任务，失败不阻断归档。
- 不实现 CLI 检索投影、全文决策索引、评分、跨任务聚合视图或自动冲突合并。
- 不改变现有 `## 备选方案` 两个别名及其 start/validate 门禁语义。

## Open Questions

- 无阻塞产品问题。技术细节（具体改动文件与测试落点）在 `design.md` / `implement.md` 中约束；本任务不新增 CLI 或 runtime 解析器，自动写入仅调用现有 `specrune-update-spec` Agent/技能流程。

## Coverage taxonomy

- Goal & scope — covered：任务级记录到 spec 候选的闭环；明确不做 ADR、CLI 检索或新运行时引擎。
- Domain & data — covered：决策摘要属于 design.md；现行契约属于 spec；来源与取代关系用 spec 内可校验引用表达。
- Interaction & states — covered：记录 → review 判断 → finish 检查 → 合格摘要经现有 update-spec 流程写入；不安全则只提示并留在任务记录。
- Non-functional quality — covered：幂等、最小补丁、失败不阻断归档、跨模板一致；性能不适用（本轮无索引）。
- Integration & dependencies — covered：brainstorm、review、finish/update-spec、native/tdd 模板和 spec 引用检查需一致。
- Edge cases & failure handling — covered：一次性细节、未验证判断、冲突契约、已归档任务不自动提升；检测失败不应伪造 spec。
- Constraints & trade-offs — covered：单一真相源优先，代价是收尾多一步显式判断；不增加 CLI 面。
- Completion signals — covered：五项验收标准、测试、格式检查和 spec check。

## Implicit requirements sweep

- crash-safe persistence — not-applying：本任务只改流程说明与守护测试，不增加运行时持久化写入。
- sensitive/personal data — not-applying：决策摘要不要求新增个人数据；来源只引用任务标识。
- permissions — covered：合格结构化摘要可通过现有 specrune-update-spec Agent/技能流程自动写入既有 spec；目标、冲突或取代关系不明时只提示，失败不阻断归档；不写 session/mem，不处理整份 design、ADR/decisions 或旧任务回溯。
- audit trail — covered：任务来源、session/task history 与 `取代：` 关系必须保留。
- failure UX — covered：无法判断或存在冲突时提示保留任务记录/先裁决，不静默提升。
- compatibility — covered：保留现有备选方案门禁、spec 格式和两套模板；旧任务不回溯。
- accessibility/localization/compliance — not-applying：本轮无交互 UI、网络协议或合规数据面。

## 交付物

- 更新 design.md 写作规则、review/finish/workflow 模板与相关 spec 契约。
- 增加跨模板/技能资产的回归测试和上下文清单。
- 完成验证并记录未自动提升、来源追踪和取代关系的使用边界。
