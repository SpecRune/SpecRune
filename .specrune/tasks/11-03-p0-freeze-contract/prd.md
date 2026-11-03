# P0 冻结后端契约与协议版本

## Goal

把插件依赖的后端命令面写成唯一定义，并引入 `protocol` 版本。P1–P4 的插件只检查协议版本，不检查 `specrune` 产品版本；产品命令可以独立演进。

## Confirmed Facts

- 插件当前依赖 `hook-serve` 的 stdio 帧协议，以及 `context` / `context compile` / `dispatch` / `task` / `session` / `mem` 命令。
- `doctor --json` 已有 `installChannel` 等字段，新增字段必须向后兼容；本任务新增 `protocol` 与 `version`。
- 契约测试入口在 `core/internal/cli` 与 `core/internal/specrune`。
- 父任务裁决：插件全局安装、CLI 不装插件、`.agents/skills` 留 CLI、兼容改用协议版本。

## Requirements

1. 新增 `.specrune/spec/backend/agent-plugin-contract.md`：插件依赖的命令面、帧格式、`--json` 字段、错误码。
2. `doctor --json` 增加 `protocol: 1` 与 `version`；`hook-serve` 帧响应增加 `protocol: 1`。
3. 加 Go 契约测试，覆盖插件实际调用的命令与字段。命令形态由既有测试覆盖（契约文档列出锚点），本任务不重复造统一测试入口。
4. 写协议演进规则：跨 major 冻结；加字段兼容；删字段或改语义才升 major。

## 验收标准

- [ ] 契约文档落地，列出插件依赖的每个命令、字段与错误码。
- [ ] `specrune doctor --json` 输出 `protocol: 1` 与 `version`，`hook-serve` 帧响应带 `protocol`。
- [ ] 契约测试覆盖命令面；至少做一次变异验证（删字段或改语义时测试变红）。
- [ ] 协议演进规则写入文档，并由测试或断言锁住。

## 交付物

- `.specrune/spec/backend/agent-plugin-contract.md`
- `protocol` 字段实现
- 契约测试

## Out of Scope

- 不迁移任何插件包（P1–P4）。
- 不改 `task` / `session` / `mem` 的既有语义。
- 不改帧格式的编码方式。

## Open Questions

- 无。继承父任务 Q1–Q6 的裁决。
