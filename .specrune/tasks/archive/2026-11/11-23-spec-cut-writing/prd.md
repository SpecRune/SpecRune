# 产品止血：update-spec 文案与 code-spec-shape 强制项收敛

## Goal

删除 assets/skills/specrune-update-spec/SKILL.md 的 Code-spec first rule 整节，改为「只写源码答不了的」；code-spec-shape.md 的 Required four 收敛为 Required two（约束 + 联动后果），签名/字段清单/错误矩阵从必须改为禁止并改指路径；新增硬规则：spec 内不写函数名、字段名、退出码表，只指文件/包路径与行为。

## Confirmed Facts

- 以 PR #128 正文与其中的链接为准，本文件不复述（任务由 `fb2ffbd` 标记完成，未单独走 check）。

## Requirements

- 以 Goal 为准；交付见 PR #128。

## Acceptance Criteria

- [x] update-spec 文案改为「只写源码答不了的」，签名 / 字段清单 / 错误矩阵从必须改为禁止并改指路径（PR #128）。
- [x] `code-spec-shape.md` 的 Required four 收敛为 Required two（PR #128）。
- [x] 新增硬规则：spec 内不写函数名、字段名、退出码表，只指文件 / 包路径与行为（PR #128）。

## Out of Scope

- 本仓 spec 正文的实际清理（`11-23-spec-cut-slim`）。

## Open Questions

- 无
