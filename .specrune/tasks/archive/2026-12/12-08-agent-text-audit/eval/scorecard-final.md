# 面向 agent 文本审计 · 最终评分卡

> 一句话：221 条可机械强制的主张已迁入 14 个守护测试与 lint，179 行被接管的散文已删；盲法消融里所有「更大文本集」的收益都远不到预注册的 +2 分，而精简版 A′ 在 T1/T2 两个任务上都不劣于完整版（−0.53 / +0.23，p≥0.17）。真实被 agent 打开过的 agent 文本极少：T2 的 B 条件 47 个文件一次都没被打开，8 份 `specrune-*` SKILL 只有 `specrune-meta` 被读过。

## 0. 口径与预注册

| 项 | 值 | 出处 |
|---|---|---|
| 预注册保留规则 | 保留大文本 X 当且仅当 `median(M_X) ≥ median(M_Y)+2` 且 `median(G_X) ≥ median(G_Y)−5pp` | `eval/preregistration.md` §6 规则 1–3 |
| 非劣规则（A′ 对 A） | `median(M_A′) ≥ median(M_A)−1` 且探测不降 | 同文规则 6 |
| 有效重复下限 | <2 判「不确定 → 默认删除」 | 同文 |
| 评分输入 | 只吃盲法 diff + 构建产物；探测（黑盒）与隐藏测试（70 项/任务）作为客观门禁 | `eval/harness/stages.mjs` |
| 独立评判 | 独立模型按固定六维打分，>3 分差距偏侧再打一次 | `eval/harness/judge` |
| 条件 | A 全量（根指令+skill 描述+spec）/ B 领域（根指令+spec）/ C 最小根指令 / A′ 精简后文本 | `eval/harness/prepare*.mjs` |

## 1. 盘点：177 个文件、1,800,439 字节、1,582 条主张

| layer | 文件数 | 总字节 | dup | enforce | judge |
|---|---:|---:|---:|---:|---:|
| root（AGENTS/宿主规则/角色/提示词） | 28 | 224,404 | 149 | 13 | 43 |
| skill（`.agents`/各宿主 skills 与嵌入源） | 93 | 811,084 | 251 | 86 | 281 |
| spec（`.specrune/spec/**`） | 56 | 764,951 | 382 | 122 | 255 |
| 合计 | 177 | 1,800,439 | 782 | 221 | 579 |

逐文件表：`eval/report/inventory.md`；逐条主张台账：`eval/report/claims/*.json`（1,582 条，核对脚本 `check_consistency.py` 输出 `RESULT: OK`）。

## 2. 可强制面：221 条 → 33 条机制 → 已落地

| 类别 | 机制数 | 落地形态 |
|---|---:|---|
| 测试 | 17 | 新增 14 个守护测试 + 已有测试加强 |
| lint / CI 断言 | 15 | `specs check`（悬空 req: / 索引孤儿 / 路径引用）、`gofmt_gate_test.go`、`agenttext_gate_test.go`、`skilldocs_gate_test.go`、`cicfg_gate_test.go` |
| 编译期 | 1 | 单 module 由 `TestOnlyOneGoModule` 钉住 |

本轮落地：`.specrune/spec/**` 11 个文件、嵌入源 3 个、两个宿主副本同步，合计 **27 个文本文件 −179 行 / +75 行**；新增测试文件 6 个、新增/加强守护测试 14 个。台账覆盖 1,003 条非 judge 主张：`takeover` 794、`new-test` 114、`keep-review` 95；复核显示 457 条语义仍在（359 条 dup 的引文是实现细节而非冗余散文）。

| 删除的散文 | 接管的强制点 |
|---|---|
| 「go 命令一律 `cd core` 后执行；根目录构建失败是刻意的」 | `TestOnlyOneGoModule`（`core/internal/specrune/dirstructure_test.go`） |
| 「`internal/cli` 不得被下游导入」 | `TestInternalImportDirection`（同文件） |
| 「prd.md 章节骨架三处一致」 | `TestDefaultPRDContentMatchesSkeleton` + `TestBootstrapPRDMatchesScaffoldedSpecFiles` |
| 「manifest 删除项要剪枝」 | `manifestprune_test.go` |
| 「YAML 子集不吃锚点/别名/标签，应报错」 | `rejectUnsupportedYAML`（`yaml.go`）+ `yaml_test.go` |
| 「`date` 前缀取创建当天」 | `TestTaskCreateSlugRequired` + `TestISODatePrefix` |
| 「jsonl 别名是容错而非第二形态」 | `TestReadContextFileAcceptsPathDescriptionAlias` |
| 「init --force 合并保留用户段」 | `TestInitForceMergesConfigPreservingUserSections` + `TestMergeConfigForForceKeepsUserSections` |
| 「每个 spec 页必须有机器强制」 | `specenforcement_test.go` |

## 3. 盲法消融主结果

| 任务 | 对比 | M 中位数 | 差 | G 探测 | H 隐藏 | 结论 |
|---|---|---:|---:|---|---|---|
| T1 | A 对 B | 7.20 / 5.48 | +1.72（p=0.33） | 96%/90% | 96%/80% | 未达 +2，删 A 多出文本 |
| T1 | B 对 C | 5.48 / 6.70 | −1.22（p=0.83） | 90%/94% | 80%/67% | 删 B 多出文本 |
| T1 | A 对 C | 7.20 / 6.70 | +0.50（p=0.50） | 96%/94% | 96%/67% | 删 A 多出文本 |
| T2 | A 对 B | 9.13 / 9.27 | −0.13（p=1.00） | 94%/100% | 60%/71% | 删 A 多出文本 |
| T2 | B 对 C | 9.27 / 9.33 | −0.06（p=1.00） | 100%/89% | 71%/60% | 删 B 多出文本 |
| T2 | A 对 C | 9.13 / 9.33 | −0.20（p=1.00） | 94%/89% | 60%/60% | 删 A 多出文本 |

- 有效重复只有 2–3 例，p 值都 ≥0.33：**任何方向的结论都是低置信**。
- T1 的 A 有可观测正信号（+1.72、隐藏测试 96% vs 80%），但差 0.28 没够门槛；如实记成「有信号、不达标」。
- 成本：T2 的 A 比 C 少 4.5%–32% token；B 的 token 反而最高——文本长度与成本不单调。

## 4. 泄漏审计：真正被打开的文本

| 条件 | 种子内 agent 文本数 | 实际被打开 |
|---|---:|---:|
| T1/A | 105 | 13 |
| T1/B | 47 | 3 |
| T1/C | 1 | 1 |
| T1/A′ | 105 | 22 |
| T2/A | 103 | 10 |
| T2/B | 47 | **0** |
| T2/C | 1 | 1 |
| T2/A′ | 103 | 12 |

- 8 份 `specrune-*` SKILL 里只有 `specrune-meta` 被读过；`before-dev`/`brainstorm`/`board`/`break-loop`/`review`/`spec-health`/`update-spec`/`setup`/`next`、全部 `.codex/`、`.opencode/`、`.pi/agents/`、`.pi/prompts/` 角色与提示词文件在全部有效样本里从未被打开。
- 被打开过的 spec 只有约 10 份，50 份 spec 从未进过上下文。
- 限定：注入到系统提示的内容不产生「打开」事件。这张表证明「按需查阅型文本没被查」，不能证明「注入了也没用」。

## 5. 有益 / 有害

**有益：** `AGENTS.md`（两任务都打开，C 条件唯一注入）；`specrune-meta`（唯一被反复读的 skill）；`spec/guides/index.md`（入口索引）。T1 上完整文本有 +0.72 的相对信号，主要来自「知道去哪查」。

**有害：**
- 与实现相反的散文：`InitParams.Force` 注释写「spec/ 是用户领地，Force 也不碰」，实际是已存在则跳过、缺失则重建——三份盲评都点到；已改为与 `TestInitSkipsExistingSpecDir`/`TestInitRecreatesMissingSpecDir` 一致。
- 注释承诺而代码不做的事（`ParseYAMLSubset` 的锚点承诺）→ `rejectUnsupportedYAML` + 测试。
- 「额外文本污染推理」：**没有证据**。三条件 M 差 ≤0.2，T1 的 C 反而最高。

## 6. 反复失败模式 → 测试，不写新散文

| 失败模式 | 转化 |
|---|---|
| `status --json` 保留 settings 字段、测试反而锁死 | 记入任务 next-step；产品行为由 T1 任务自身解决 |
| 合并器对超出 YAML 子集的合法输入静默失败 | `rejectUnsupportedYAML` + `yaml_test.go` |
| 注释与实现相反（spec/ 在 Force 下的行为） | `TestInitSkipsExistingSpecDir` + `TestInitRecreatesMissingSpecDir` |
| 技能副本漂移 | `TestSkillCopiesMatchEmbeddedSourceEverywhere` |
| 硬编码清单（目录、命令表、预算常量） | `TestOnlyOneGoModule`、`dirstructure_test.go`、`manifestprune_test.go`、`TestOutputBudgetConstantsMatchSpec` |

## 7. 最终处置

1. 删 179 行可强制散文 + 14 个守护测试接管；这部分不依赖消融结果。
2. 保留 A′：`AGENTS.md` + `specrune-meta` + 精简后的 `next`/`setup`/`update-spec`；其余 skill/角色不默认注入。
3. 保留发布文档（`README.md`、`CONTRIBUTING.md`、`plugins/*/README.md`）：不进注入集合，不在实验范围。
4. 未转测试的 live dup 实现细节（359 条）进入 backlog，优先 `status --json` 字段契约与 `ParseYAMLSubset` 边界。

## 8. A′（精简后文本）

A′ 只在 A 的种子上替换被删改的文本文件；有效样本 T1 3/3、T2 2/3（`A′-r2` 硬泄漏 1 处判无效）。

| 任务 | A′ 对 A | M | G | H | 判定 |
|---|---|---|---|---|---|
| T1 | 6.67 / 7.20 | −0.53（p=0.40） | 96%/96% | 93%/96% | 保留精简版 |
| T2 | 9.37 / 9.13 | +0.23（p=0.17） | 94%/94% | 85%/60% | 保留精简版 |

- 两任务都过非劣规则（1 分容差、探测不降），故保留 A′。
- 反直觉：文本变少后 T1 打开数 13→22、T2 10→12——精简后模型更愿意去查文件。
- 成本：A′ 的 T2 中位 20.3M token（A 7.9M），其中一次跑了 159 轮；A′ 不是省成本方案，样本仅 2–3 例。
