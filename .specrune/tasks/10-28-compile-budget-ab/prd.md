# P2: context compile 预算与版本验证

## Goal

确认 research 渐进披露已生效，并用 A/B 决定 `context compile` 的默认总预算。

## Confirmed Facts

- v0.7.3 无 `compileResearchNavigation`；v0.7.4+ 有。旧版 research compile 98,496 B ≈ 27.4k tok；新版 4,147 B ≈ 1.15k tok。
- implement/check 仍注入全文；小任务 15,243 B ≈ 4.2k tok，上限 128KB ≈ 36k tok。
- `core/internal/trellis/config.go:17` 默认 `max_total_bytes=131072`。
- 报告称 CLI 输出 71M 中大半是业务数据（需求文本、规范、会话记录）。

## Requirements

- R1 在目标项目确认 `specrune version` 与 research compile 输出体积；若在 v0.7.3，升级并记录前后对比。
- R2 对 `max_total_bytes` 128KB vs 64KB 做 A/B，至少各 5 次 implement/check 派发。
- R3 记录子代理成功率、返工次数、compile 字节数与 token；不得只看 token。
- R4 根据 A/B 决定默认值；若无法证明不降质，保留 128KB，只加 `--budget` 与超额警告。
- R5 在文档与 `config.yaml` 示例中写清预算含义。

## Acceptance Criteria

- [ ] 版本与 research compile 前后对比数据落盘。
- [ ] A/B 报告包含成功率、返工、token 三项。
- [ ] 默认值有明确结论（64KB 或保留 128KB + 警告）。
- [ ] `--budget` 可用且有测试。
- [ ] `go test ./...` 全绿。

## Out of Scope

- 不改变 manifest 的策展规则。
- 不把 implement/check 改成纯导航模式（未验证前）。

## Open Questions

- A/B 样本从哪个项目取？优先用下一个真实任务。
