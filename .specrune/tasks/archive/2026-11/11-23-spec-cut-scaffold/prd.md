# 产品止血：init 骨架瘦身与注入预算下调

## Goal

spectemplates.go：探测不出项目类型时不再铺 backend+frontend 全量（16 份），改为只铺 spec/index.md + 一份契约骨架；各层文件由 6/7 份压到 2 份以内；不生成带 To fill 正文的空文件；guides 不再默认铺设。config.go 单文件预算 32768 下调（含 config 默认值与文档同步），并同步 spectemplates_test.go 全部断言。

## Confirmed Facts

- 以 PR #128 正文为准，本文件不复述。

## Requirements

- 以 Goal 为准；交付见 PR #128。

## Acceptance Criteria

- [x] 探测不出项目类型时只铺 `spec/index.md` + 一份契约骨架，不再铺 16 份（PR #128：空仓库 init 16 份 / 24 KB → 1 份 / 2.6 KB）。
- [x] 各层文件压到 2 份以内；不生成带 To fill 正文的空文件；guides 不再默认铺设（PR #128）。
- [x] `DefaultContextInjectionMaxFileBytes` 32768 → 24576，配置默认值与文档同步，`spectemplates_test.go` 断言同步（PR #128，`core/internal/specrune/config.go`）。

## Out of Scope

- 本仓已存在的 spec 文件（`11-23-spec-cut-slim`、`11-23-spec-cut-guides`）。

## Open Questions

- 无
