# 实现：agent 文本审核能力并入 spec 技能并下发

入口：`specrune context compile --role implement --task 12-10-agent-text-budget-generic --json`

## 有序清单

1. 读 `guides/skill-docs-package.md` 全文（K1–K11、错误矩阵）与三份待改技能原文。
2. K12 先红：在 `agenttext_gate_test.go` 加判定函数与测试（含反例样例），
   跑一次，确认它对现行 `agent-text-budget.md` 报红。
3. 改 `specrune-meta/references/agent-text-budget.md`（通用化）→ K12 转绿。
4. 改 `specrune-update-spec/SKILL.md`（写入闸门一段）。
5. 改 `specrune-spec-health/SKILL.md`（description、信号行、Process 一步），
   新增 `references/prose-audit.md`。先核实 `specrune specs --verbose` 的输出是否带每文件字节数：
   带就在盘点一步指向它，不重造；不带就不提。
6. 跑技能门禁：description 预算、references 解析与层级、正文行数、体积棘轮。
7. 改 `.specrune/.gitignore`；用 `git check-ignore -v` 验证三例；`git status` 确认两份证据可见。
8. 改 `guides/skill-docs-package.md`：K12 行、错误矩阵行、守护表行、附录；跑 `specrune specs --check`。
9. 同步两处安装副本（整目录覆盖受改技能），逐文件比 SHA256。
10. 下游冒烟（新装 + 升级两条路径，见验证命令）。
11. `task lint` → `task test`（DSH 面板测试在 WSL 干净 PATH 下跑，见风险文件）。

### R8：复制回退的副本随共享根刷新（design 的 D8–D12）

12. 读 `research/skills-copy-refresh.md` 与两处规范（`cli-commands.md#skills-command-contract`、
    `core/directory-structure.md#skills-landing`）。先写清单往返测试（新字段经 Load / Save 不丢；没有字段的旧清单可读），确认它红。
13. `core/internal/specrune/skillsinstall.go`：`SkillsExtra` 加可选的逐文件基线字段（`omitempty`，不升 `version`），
    `normalizeSkillsExtras` 带上它；`InstallSkills` 在写共享根之前取旧共享根快照，额外落点循环把基线与快照传给
    `InstallSkillExtra`，收回的逐文件哈希写进清单。
14. `core/internal/specrune/skillslink.go`：`InstallSkillExtra` 的复制分支改成 PRD R8 的逐文件判定；刷新内容取磁盘上的共享根，
    逐文件走 `WriteFileAtomic`，不走 `RemoveAll` + 重拷。
15. `core/internal/cli/lifecycle.go`：`cmdUpdate` 在写模板之前取旧共享根快照，收尾处（同步技能清单哈希之后）刷新额外落点副本；
    「已经是最新」的出口同样刷新以便续跑；`--dry-run` 只把计划列入输出；汇总加一行。
16. 按 research 报告附录 A2 的 12 个测试点写测试（复制回退用替换 `skillSymlink` 的方式注入），
    至少覆盖 PRD 验收第 6 条列出的每种情形；`scope=global` 时 `update` 不碰额外落点。
17. 规范：规则全文写进 `cli-commands.md#skills-command-contract`（判定表、证据来源、触发点、非交互路径的行为），
    `core/directory-structure.md#skills-landing` 在「`update` 只在项目技能清单存在…」那条后补一句指向；
    核对 `upgrade-contract.md#auto-update-contract` 的边界句，措辞会与本变更矛盾时补一句指向，不展开。
18. 重跑技能门禁、验收第 6 条的测试、下游冒烟的升级路径（复制回退形态：Windows 原生或注入建链失败，不借助 `--force`）。

### 首轮检查的修复（随 R8 一并落地，台账见 `review.md`）

- F1：`prose-audit.md` 的范围只留项目自有 skill；写明 bundled 技能由 `specrune update` 维护、在本项目里改它会丢。
- F2：`agent-text-budget.md` 删掉给维护者的末条；维护者提醒放进 `guides/skill-docs-package.md` 的 K12 行附近。
- F3 / F4：`specs check` → `specrune specs --check`（规范页附录一处，`specrune-setup/SKILL.md` 一处并同步三副本）。
- N1 / N3：`specrune-spec-health/SKILL.md` 第 6 步的范围枚举与 reference 对齐；K12 的注释写明具体测试文件名一律算。

### Round 2 的修复（台账见 `review.md` 的 R2 系列）

- R2-A：`RefreshProjectSkillExtras` 去掉按清单 `mode` 的过滤，形态由 `InstallSkillExtra` 按磁盘逐技能
  判定；cli 夹具改成落点里是全部受管技能的真实副本；补 `mixed` 与四种 mode 的刷新测试。
- R2-1：`InspectSkillInstallWithBaseline` 把差异分成「落后」与「漂移」并返回 `behind`；doctor 对纯落后
  不冠「不可用」；补「改 + 缺新文件」的分类测试。
- R2-2：守卫命中时不记新基线；`symlinkInSkillCopy` 返回命中的链接路径，IO 错误不再被吞。
- R2-3：`InstallSkills` 在 dry-run 下把本次将写出的共享根内容作为 pending，与 update 同口径。
- R2-4：覆盖共享根之前把「副本 == 覆盖前共享根」的文件固化进清单（`BootstrapProjectSkillExtraBaselines`
  与 `InstallSkills` 内部各一处）。
- R2-8：落点级判定先于逐技能判定：落点根目录不存在时 update 不重建、`skills install` 照常新建；
  技能目录被删且基线里有 → 不补回；汇总报新建的技能目录。
- 措辞 / 注释表 / R2-5 / R2-6：doctor 文案、`refreshSkillCopy` 注释表对齐 7 行、删重复断言、修全局清单夹具键。
- 夹具：`runUpdate` 不再每次换新的输出流——`App` 把 ui 环境缓存在首次绑定的流上，换流会让第二次
  调用的告警写进已被丢弃的旧缓冲，`again` 类断言一直是假绿。

### Round 4 的修复（台账见 `review.md` 的 R4-1 与重开的 R2-8）

- R4-1：技能目录缺失时只有本次新增的技能才新建——判据是「共享根里它的 `SKILL.md` 是本次新建」
  （update 取 `changes.New`，`skills install` 取共享根循环里新建的文件）或整个落点是新建的；其余按用户
  删除不补回、告警。判定上移到 `installSkillsExtraRoot`，`InstallSkillExtra` 回到「不存在就新建」。
- R4-1（静默）：`refreshSkillCopies` 的早退条件把 `Created` 算进去，只有新建时也在计划与汇总里报告。

## 验证命令

```powershell
# 门禁（在 core/ 下）
go test ./internal/specrune -run 'TestSkill|TestAgentText|TestSpecCheckGate|TestSpecDocsNameLiveTests|TestSpecPagesHaveMachineEnforcement'

# 证据入库
git ls-files --others --exclude-standard -- .specrune/tasks/archive/2026-12/12-08-agent-text-audit/eval   # 列出两份证据，不含 README.md
git check-ignore --no-index .specrune/tasks/archive/2026-12/12-08-agent-text-audit/eval/scorecard-final.md; $LASTEXITCODE   # 无输出，1
git check-ignore --no-index .specrune/tasks/archive/2026-12/12-08-agent-text-audit/eval/README.md; $LASTEXITCODE             # 命中，0
git status --short

# 副本刷新（在 core/ 下；`skillSymlink` 打桩注入复制回退）
go test ./internal/specrune ./internal/cli -run 'Skill'

# 规范
specrune specs --check

# 副本
Get-ChildItem -Recurse -Filter *.md core\internal\specrune\assets\skills | ForEach-Object { ... }   # 三副本逐文件比 SHA256

# 规范与清单的注入预算（cli-commands.md 贴近上限，review.md 在 jsonl 清单里；本任务两度把它顶红）
go test -run 'TestSpecCheckGate' -count=1 ./internal/specrune/   # 在 core/ 下

# 下游冒烟（复制回退形态 = Windows 普通用户；升级路径用 PATH 上的发行版 npm 垫片当「旧版本」，全程不带 --force）
go build -o bin/specrune.exe ./cmd/specrune
$tmp = Join-Path $env:TEMP "sr-downstream-$([guid]::NewGuid())"
# 新装：init → skills install --adapter claude --scope project → 确认 specrune-spec-health/references/prose-audit.md 落盘
# 升级：先用发行版 CLI 装技能，再用 bin/specrune.exe update → 确认同一文件出现
# 两路都跑：doctor；grep 新文本点名的路径在下游存在
```

## 风险文件

- `core/internal/specrune/agenttext_gate_test.go`：棘轮上限不得上调；新测试要能用反例证明会抓到。
- `core/internal/specrune/assets/skills/specrune-spec-health/SKILL.md`：description 不得出现「冒号+空格」。
- `.specrune/.gitignore`：例外顺序（先 `tasks/**/eval/*`，后两条 `!`）。
- `.specrune/spec/guides/skill-docs-package.md`：不写 `file.go:123` 形态的锚点。
- `plugins/dsh/panel/test/*.test.mjs`：Windows 原生必败，须在 WSL 干净 PATH 下跑。
- `core/internal/specrune/skillsinstall.go`：不升 `SkillsManifestVersion`；`normalizeSkillsExtras` 必须带上新字段。
- `core/internal/specrune/skillslink.go`：刷新不得走 `RemoveAll` + 重拷；用户删掉的文件不复活，用户新增的文件不动。
- `core/internal/cli/lifecycle.go`：快照必须在写共享根之前取；`--dry-run` 不写盘。
