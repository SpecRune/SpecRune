# Backend 开发规范（Go · `core/`）

> 覆盖 `core/`（Go module `specrune`）的编写与组织约定。跨领域思考清单见
> `../guides/`。本文档描述**现状**，不是愿望清单。
>
> 行为与范围的权威是 `docs/需求规格.md`（代码注释里的 §N 指它）；
> 工程决策的来龙去脉记在会话 journal 与任务执行记录里（动机制前先检索，改机制后必须补笔记）。

---

## 文件清单

| 文件 | 覆盖范围 |
|------|----------|
| [directory-structure.md](./directory-structure.md) | module 边界、internal 包职责、平台分支、落盘位置 |
| [storage-guidelines.md](./storage-guidelines.md) | SQLite 只读读取器、`.trellis/.specrune` 写命名空间、清单与迁移 |
| [error-handling.md](./error-handling.md) | 错误类型、哨兵错误、降级契约、退出码 |
| [logging-guidelines.md](./logging-guidelines.md) | 注入式 `log.Logger`、桥的调试输出、stdout/stderr 约定 |
| [quality-guidelines.md](./quality-guidelines.md) | 依赖纪律、静态检查（go fix / golangci-lint）、测试纪律、jscompat 铁律、构建入口、注释约定 |

---

## 最容易咬人的硬约束（速览）

1. **所有 go 命令只在 `core/` 下执行**——仓库根没有 `go.mod`，在根目录跑
   `go build` 报 `no go.mod` 是刻意的失败，提醒你换目录。
2. **禁止 import 与复制上游 Trellis 代码**——本仓库是对 AGPL 上游的 clean-room
   重写；上游语料不随仓库分发，2026-09 起本地对照克隆也已移除。
3. **JS 语义（大小写折叠、UTF-16 长度、ECMAScript 空白、ISO 毫秒时间戳）只能
   import `internal/jscompat`**，禁止就地用 `strings.ToLower` / `len(s)` 近似——
   否则读不懂上游写下的磁盘格式。
4. **写路径只进 `.trellis/.specrune/` 命名空间**（每仓库），绝不写上游格式的文件。
   守护进程删除后**只有仓库内这一层**，不再有用户级目录（需求规格 §10.4 墓碑）。
5. **注入链故障必须转化为「降级」，不是「等待」**：子进程不可用时降级到 TS 微缓存、
   再降级为跳过本轮，熔断 3 次 / 冷却 30s，**绝不阻塞 Agent 的推理循环**。
6. **降级必须可观测**：微缓存回退、跳过注入、熔断进入冷却都留 debug 日志。
   「功能还在跑但少了东西」是最难归因的一类失败。
