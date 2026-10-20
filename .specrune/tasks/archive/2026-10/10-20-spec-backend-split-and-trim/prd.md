# 拆分 memory-guidelines 并清理 backend 残留叙事

## Goal

两件事同批做，因为它们互相影响文件长度：

1. 把 `memory-guidelines.md` 的「SQLite 只读读取器」整节按 index.md 的**纯搬运**纪律拆成
   `sqlite-reader.md`——判据一字不改、原位置留 `req:` 指针、更新 `storage-guidelines.md` 与
   `index.md` 的指向。
2. 清掉 backend 里剩余的 5 处历史叙事，只删过程叙述，保留契约与其理由。

## Confirmed Facts

- `memory-guidelines.md` 原本 **28847 B**，离 30720 B 余量线只剩 1.9 KB。
- `storage-guidelines.md` 的 `#sqlite-reader` 已明确写着「策略细节以 memory-guidelines §5 为准，
  `mem` 是归属包，这里只留跨包判断」——依赖方向已经稳定，拆分只需改指针目标。
- index.md 的拆分纪律（`#codespec-shape`）：把能独立成题的小节整体搬进新文件，**判据与语义一字
  未改**，原位置留 `req:<新文件>#<slug>` 指针，并在本层 index.md 登记新文件、全仓更新指向被搬
  slug 的 `req:` 引用（含 `core/**/*.go` 注释）。
- 待清的 5 处叙事：`cli-command-surface.md` 的「曾声明 `--json` 却零读取」与「`upgrade --help`
  于是先打用法、再真去 GitHub 查版本」；`ipc-protocol.md` 的「曾经的写法正是无条件重算」；
  `memory-guidelines.md` 的「第三条曾测不出来」；`injection-chain.md` 的「上游为此赔过
  prompt-cache 前缀失效」。

## Requirements

- R1 SQLite 一节整体搬进新文件，判据不改写、不增删；锚点 `#sqlite-reader` 随正文迁移。
- R2 全仓 `req:backend/memory-guidelines#sqlite-reader` 引用改指新文件（含 `core/**/*.go` 注释）。
- R3 `index.md` 文件清单登记 `sqlite-reader.md`，`memory-guidelines.md` 的覆盖范围改写为「不含
  SQLite 读取器」。
- R4 五处叙事删掉「过程」，留下「为什么有这条契约」的一句理由；契约本身的句子不改。
- R5 每步改完跑 `specs --check`，真错误必须为 0。

## Acceptance Criteria

- [x] `specs --check` 真错误 0 → 30 条全为 path-example
- [x] `sqlite-reader.md` 存在、`#sqlite-reader` 锚点在位、index.md 已登记
- [x] 引用方向与裁决一致：`memory-guidelines#sqlite-reader`（正文权威位）现存 2 处合法指向
      （`sqlite-reader.md:4`、`storage-guidelines.md:96`），`{#sqlite-reader}` 锚点恰存在一次，
      `specs --check` 证明全部可解析——原写的「0 命中」是裁决前的旧口径，正文回驻后失效
- [x] 五处叙事已改写；`rg '曾声明|赔过'` 在 backend 下 0 命中
- [ ] ~~`memory-guidelines.md` < 24576 B~~ —— **放弃**，见下方裁决

## 裁决：sqlite-reader 承载矩阵/反例/必测项，正文留在 memory-guidelines

check 子代理先后核出三轮问题，结论如下：

1. **第一版拆分是加法不是搬运**——`memory-guidelines.md` 仍留着校验矩阵里的四行 SQLite、两段
   SQLite 反例、三行 SQLite 必测项，与新文件重复，只降到 25360 B；且 `#sqlite-reader` 落在被
   改名为「包头三段式」的小节上。
2. **正文回到原位**（28831 B），但指针块又变成三处、每处都复述 `sqlite-reader.md` 的内容。
3. **最终形态**：正文留在 `memory-guidelines.md` 的 `#sqlite-reader`（三条策略、DSN、指纹与
   三轮流程、写禁令），校验矩阵 / 反例 / 必测项只在 `sqlite-reader.md`，两边各一行指针，无重复。
   `storage-guidelines.md` 指正文，不指子文件。

**24 KB 目标作废**：`memory-guidelines.md` 现在是 **28488 B**，离 30720 B 余量线 2.2 KB。这个
文件的大部分体积是八宿主适配器矩阵——真要腾余量必须按宿主拆矩阵，拆 SQLite 只是最好下手的切块，
搬走了也不解决上限问题。

## Out of Scope

- 不改 `core/` 的 Go 代码（只改其中的 `req:` 注释指向）。
- 不动 backend 其余文件里合法的墓碑（`#runtime-directory-retired` 这类被外部引用的锚点）。
- 不新增闸门；本轮不按宿主拆适配器矩阵。

## Open Questions

- 若 `memory-guidelines.md` 再涨到 30 KB 以上，按宿主拆矩阵是下一步，不是再挑一节搬走。
