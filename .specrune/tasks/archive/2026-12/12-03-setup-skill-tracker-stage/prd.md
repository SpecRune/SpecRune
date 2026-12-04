# setup 技能增加追踪阶段

## Goal

`specrune-setup` 正文在 `## State check` 与 `## Spec workflow` 之间加入追踪选择阶段：缺段问
一次、有段只读、非交互不猜，落盘只走 `specrune task tracker init --no-probe`。

## Confirmed Facts

- 原文只有三态 state check（`.specrune-disabled` 存在 / `.specrune/` 缺失 / 已存在），全文无
  `tracker`、无追踪概念：包已装、`.specrune/` 已存在的仓库直接从 spec workflow 开始，用户
  从未见过「本地还是在线」。
- 三份逐字节副本必须同批改：`.agents/skills/specrune-setup/SKILL.md`、
  `core/internal/specrune/assets/skills/specrune-setup/SKILL.md`、
  `plugins/claude/skills/specrune-setup/SKILL.md`，一致性由
  `core/internal/specrune/projectdisabled_skills_test.go` 的
  `TestSkillCopiesMatchEmbeddedSourceEverywhere` 锁。
- `core/internal/specrune/setupskill_test.go` 的 `TestSetupSkillStateMachineAndIdempotency`
  按稳定 token 断言正文，不锁逐字措辞；`TestSetupSkillIsExplicitOnly` 要求正文首行是
  explicit-only 规则。
- 「缺 `external_tracker` 段 = local」是既有语义（`tracker_mode.go:71-75` 非交互且无
  `--tracker` 即不写段），不是缺陷；因此本地选项**什么都不写**，写 `mode: local` 存根反而会
  让判据失效、老仓库的 init 输出也变。

## Requirements

1. 新增 `## Where tasks live` 插在 state check 与 spec workflow 之间。
2. 判据是 `.specrune/config.yaml` 有无**顶格** `external_tracker:` 段，不是「有没有
   config.yaml」。
3. 有段 → 读 `mode`/`type`/`owner`/`project` 复述，不改写（切 mode 是用户的决定，不是 setup
   的副作用）。
4. 无段 + 用户选本地 → 不写任何东西。
5. 无段 + 用户选在线 → 收 type/owner/project，用
   `specrune task tracker init --type … --owner … --project … --no-probe` 落盘；禁止手写
   config.yaml、禁止为追踪再跑一次 `specrune init`。
6. 解释 `--no-probe` 的理由（追踪是项目决策、token 是机器级凭证），并给出「想当场验证 token
   才去掉它」的出口。
7. 无人可问（非交互 / CI）→ 停在 local 并说明一条命令即可改，不猜平台、不留半截段。
8. `## Done criteria` 补一条「任务归属无歧义」。

## Acceptance Criteria

- [x] 正文含追踪阶段：缺段问一次本地/在线、有段只读不改、非交互不猜、落盘只走
      `task tracker init`。—— `TestSetupSkillStateMachineAndIdempotency` 新增四个 token：
      `` `external_tracker:` ``、`specrune task tracker init --type github --owner <owner>
      --project <repo> --no-probe`、`` `--no-probe` is deliberate ``、`With nobody to ask`。
- [x] 三份副本逐字节一致（hash `CA5D365F…CFE744CB`），
      `go test ./internal/specrune/ -run 'TestSetupSkill|TestSkillCopies'` 通过。
- [x] 正文首行仍是 explicit-only 规则、frontmatter 未动
      （`TestSetupSkillIsExplicitOnly` 通过）。
- [x] 落盘命令与 `--no-probe` 的实际行为一致：实跑 `task tracker init … --no-probe` 在无 token
      时退出码 0 并写段（见 `12-03-init-tracker-flags`）。

## Out of Scope

- spec workflow 部分（层选型、规范写作）——本次只在它前面插入追踪阶段。
- 把「本地/在线」做成项目级一次性向导或交互式 TUI。
- 在线模式的正文分节与 push/pull 行为。

## Open Questions

（已关闭）技能是否应当探测在线连通性：**否**。setup 只落配置；探测留给首次 `push` / `pull`，
否则新机器 / CI 里缺 token 会挡住项目级决策。
