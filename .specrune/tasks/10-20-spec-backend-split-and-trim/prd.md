# 拆分 memory-guidelines 并清理 backend 残留叙事

## Goal

两件事同批做，因为它们互相影响文件长度：

1. 把 `memory-guidelines.md` 的「SQLite 只读读取器」整节按 index.md 的**纯搬运**纪律拆成
   `sqlite-reader.md`——判据一字不改、原位置留 `req:` 指针、更新 `storage-guidelines.md` 与
   `index.md` 的指向。
2. 清掉 backend 里剩余的 5 处历史叙事，只删过程叙述，保留契约与其理由。

## Confirmed Facts

- `memory-guidelines.md` 当前 **28847 B**，离 30720 B 余量线只剩 1.9 KB（上一轮任务已登记为遗留项）。
- `storage-guidelines.md` 的 `#sqlite-reader` 已明确写着「策略细节以 memory-guidelines §5 为准，
  `mem` 是归属包，这里只留跨包判断」——即依赖方向已经稳定，拆分只需改指针目标。
- index.md 的拆分纪律（`#codespec-shape`）：把能独立成题的小节整体搬进新文件，**判据与语义一字未改**，
  原位置留 `req:<新文件>#<slug>` 指针，并在本层 index.md 登记新文件、全仓更新指向被搬 slug 的 `req:`
  引用（含 `core/**/*.go` 注释）。
- 待清的 5 处叙事（check 子代理上一轮列出）：
  `cli-command-surface.md` 的「曾声明 `--json` 却零读取」与「`upgrade --help` 于是先打用法、再真去
  GitHub 查版本」；`ipc-protocol.md` 的「曾经的写法正是无条件重算」整段；`memory-guidelines.md` 的
  「第三条曾测不出来」；`injection-chain.md` 的「上游为此赔过 prompt-cache 前缀失效」。
- `specs --check` 当前真错误 0。

## Requirements

- R1 SQLite 一节**纯搬运**：正文逐字搬进新文件，不改写、不增删判据；锚点 `#sqlite-reader` 随之迁移。
- R2 原位置留一行 `req:backend/sqlite-reader#sqlite-reader` 指针，并保留一行说明「归属包是 mem」。
- R3 全仓 `req:backend/memory-guidelines#sqlite-reader` 引用改指新文件（含 `core/**/*.go` 注释）。
- R4 `index.md` 文件清单登记 `sqlite-reader.md`，`memory-guidelines.md` 的覆盖范围改写为「不含 SQLite 读取器」。
- R5 五处叙事删掉「过程」，留下「为什么有这条契约」的一句理由；契约本身的句子不改。
- R6 每步改完跑 `specs --check`，真错误必须为 0。

## Acceptance Criteria

- [ ] `specs --check` 真错误 0
- [ ] `memory-guidelines.md` < 24576 B（24 KB）
- [ ] `sqlite-reader.md` 存在、`#sqlite-reader` 锚点在位、index.md 已登记
- [ ] `rg 'memory-guidelines#sqlite-reader'` 全仓 0 命中
- [ ] `rg '曾声明|曾经|赔过|测不出来'` 在 backend 下 0 命中

## Out of Scope

- 不改 `core/` 的 Go 代码（只改其中的 `req:` 注释指向）。
- 不动 backend 其余文件里合法的墓碑（`#runtime-directory-retired` 这类被外部引用的锚点）。
- 不新增闸门。

## Open Questions

- 无。
