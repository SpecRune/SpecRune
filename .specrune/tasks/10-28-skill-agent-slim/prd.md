# P1: skill 描述/正文与子代理提示词瘦身

## Goal

压缩常驻 system 的 skill 描述与加载后的正文，以及子代理提示词；保留触发词和关键契约。

## Confirmed Facts

- 11 个 skill 描述共 1,044 tok，常驻 system；报告口径放大到 7M。
- 11 个 SKILL.md 正文共 11,973 tok；brainstorm 3,090 tok、update-spec 2,109 tok。
- 3 份子代理提示词共 2,375 tok；research 1,235 tok。
- 低频技能：board/meta/spec-health/break-loop。

## Requirements

- R1 所有 skill 描述压到 ≤70 tok，保留 `/命令`、中文触发词、`NOT for` 边界。
- R2 brainstorm/update-spec 的分支细节移到 `references/`，SKILL.md 保留触发、闸门、流程骨架。
- R3 子代理提示词压缩 30-40%，保留角色、写入边界、证据卡要求。
- R4 评估把 1-2 个低频技能降为 slash command；若降级，更新路由表与迁移。
- R5 跑 `specrune doctor` 与技能契约测试。

## Acceptance Criteria

- [ ] skill 描述总 token ≤600（当前 1,044）。
- [ ] brainstorm/update-spec 正文各 ≤1,800 tok。
- [ ] 子代理提示词总 token ≤1,700（当前 2,375）。
- [ ] 触发词/`NOT for` 边界无丢失；`doctor` 与相关测试全绿。
- [ ] `go test ./...` 全绿。

## Out of Scope

- 不删除技能职责；只做渐进披露。
- 不改 workflow 状态路由的唯一权威。

## Open Questions

- 哪些低频技能降为 command？建议 board/meta，需确认。
