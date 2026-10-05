# 存储与数据契约

> 覆盖两个存储世界：**只读兼容上游格式**与**自有 `.trellis/.specrune` 写命名空间**，
> 以及 SQLite 读取器、清单剪枝与 YAML 子集解析的约定。

---

## 核心契约：读兼容，写隔离

- **能读（只读不改）**：`.trellis/spec|tasks|workspace/`、`config.yaml`、
  `workflow.md`、`implement.jsonl` / `check.jsonl`、各宿主本地会话记录。
  上游是 Node 实现，磁盘格式由 JS 语义塑形——读路径的语义判断必须 import
  `internal/jscompat`（见 quality-guidelines.md 的铁律）。
- **自写（每仓库）**：统一进 `.trellis/.specrune/`（快照、索引、任务运行时状态、
  日志），写路径全部经 `trellis/paths.go` 收敛。整目录可删并自动重建。
- **「自写不进 `.trellis/spec/`」有例外，且依据是代码不是直觉**：`specrune init` 本就
  往 `.trellis/spec/` 写工具生成的 index 与指南模板，`task archive` 也会往规范树的
  `decisions` 分区写决策留痕（需求规格 §44.2，该目录由归档动作按需创建，此处刻意
  不写成完整路径——`speccheck` 会把不存在的反引号路径判为悬空引用）。两条依据：
  ① `manifestprune.go` 的 `ProtectedPaths` 已把 `.trellis/spec` 列为**用户数据**，
  模板更新与迁移都不得触碰——它本来就是被保护的一等公民，不是「上游的地盘」；
  ② `.trellis/spec/` 正是 `specrune specs` / `add-context` 的发现范围。
  **判据**：写进去的东西是「可重建的派生物」（缓存、快照 → `.specrune/`）还是
  「用户资产、且必须被检索到」（规范树 → 可写）。派生物丢了能再生，规范树丢了
  就真的没了。混淆这两类是本节最常见的误读。
- ~~**自写（跨仓库）**：套接字、pid、令牌、注册表落用户级目录，不进任何仓库。~~
  **已随守护进程删除（2026-09-27）**——「跨仓库自写数据」这一整类不存在了：写路径只剩
  仓库内 `.trellis/.specrune/` 一层，外加 `.trellis/.runtime/` 下的缓存失效哨兵文件
  （需求规格 §10.4 墓碑 / §26.1）。**留下的纪律仍然有效**：自写数据一律不写上游的
  文件与目录，`ablate` 必须能分清哪些是本工具写的——这条与守护进程无关。
- **上游文件的更替只走 `update` 命令的三向合并**，绝不直接覆写。

反例（曾在评审中被否）：为迁移省事直接写上游文件与字段——格式从此与上游
0.7.x 锁死，且 ablate（抹掉全部痕迹）无法区分哪些文件是本工具写的。

## SQLite：只读读取器（`internal/mem/sqlite.go`）

三个平台的会话库是 SQLite 且通常开着写连接（WAL 模式）。`sqlite.go` 包头注释
记录了完整策略，要点：

1. **一律 `mode=ro`，禁止 `immutable=1`**——immutable 会静默忽略 WAL 返回陈旧
   快照（实测：同一时刻 `mode=ro` 读到 2 行，`immutable=1` 直接报「表不存在」）。
2. **永不写源库**：不加锁、不 checkpoint、不覆写；临时副本兜底
   （`openViaTempCopy`）只复制、绝不回写。
3. **快照自洽**：读前后分别取主库与 `-wal` 的文件指纹，不一致整轮重来（最多
   3 次），再失败报「快照不稳定」——与「文件损坏」是两种失败，调用方要给出
   不同提示（「稍后重试」vs「读不了」）。

驱动是 `modernc.org/sqlite`（纯 Go，无 CGO），保住 `CGO_ENABLED=0` 静态交叉
编译矩阵。换掉上游手写的 1149 行文件格式解析器是刻意决定：真引擎天然满足
前两条，第三条用指纹补上。

## 清单剪枝与迁移（`trellis/manifestprune.go`、`trellis/rename.go`）

- **迁移的 `From` / `To` 按前缀保留**（`key == root || strings.HasPrefix(key, root+"/")`）；
  **模板 `known` 键保持精确匹配**。两套放宽度不共用——2026-09-24 的教训：
  精确匹配让 `rename-dir` 迁移的目录键被当孤儿剪光，症状隔了几天才在
  uninstall 时暴露，而清单证据已被自己删掉。
- 剪枝跑在 update / uninstall 的自愈阶段，症状与原因往往隔着多次执行——
  改剪枝逻辑必须带对照断言测试。

## YAML：自写子集解析器（`trellis/yaml.go`）

config.yaml 与 frontmatter 只用到注释、标量、缩进嵌套、块/内联序列、引号字符串、
布尔整数。**不支持的形态（多行标量、锚点别名、标签）明确报错而非静默出错**。
禁止引入第三方 YAML 库——`gopkg.in/yaml.v3` 维护不活跃，已裁决不用。

## 模板与清单的落盘格式

- 模板内容有 hash 登记（`trellis/templatehash.go`），update 靠它做三向合并——
  改模板落盘格式先动这里。
- 新增落盘文件必须登记进清单（manifest），否则 uninstall / ablate 留孤儿。
