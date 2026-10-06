# 设计：specs --check 闸门测试

## 决策

**D1：Go 测试而非 Taskfile 目标。**
两条路线（测试 vs `task spec-check` 目标）都能满足「接进 task test」；选测试因为
单一机制——`go test ./...` 自动覆盖，不需要在 Taskfile 里再维护一条与 CLI 二进制
耦合的命令（还得先 build 才能跑）。Taskfile 路线的唯一优势（独立跳过）恰是反目标：
闸门应该恒跑。

**D2：失败而非跳过（锚点契约）。**
测试定位仓库根用包目录相对路径 `../../..`（`go test` 以包目录为 cwd，测试文件与
被测包同目录，锚点恒定）。找不到 `.trellis/spec/` 或 `docs/需求规格.md` 时 `t.Fatal`：
本任务的根本病因是「闸门靠人记得跑」，`t.Skip` 会在标记被改名/移动时无声熄灭，
复刻同一种失效。代价是裸 `core/` 拷贝跑不了测试——本 module 只在本仓开发，
`task test` 是仓库约定，接受。

**D3：判真错误用 `IsExampleRef`。**
`CheckSpecRefs` 把「解析不出但本来就不该解析」的 token 归为 `path-example`
（§12.5），照常输出但不进退出码。闸门测试与 CLI 退出码共用同一判据入口，
避免两处各写一份过滤逻辑后漂移。

## 备选方案

- **Taskfile 目标 `task spec-check`**（否决）：双机制（测试 + 目标）必然漂移；单目标则
  不在 `go test ./...` 内，CI 得显式加一步，且目标要依赖先构建出的二进制。
- **`t.Skip` 当找不到仓库树**（D2 否决）：静默失效 = 本任务要修的病根。
- **测试放 `core/internal/cli`**：离 `CheckSpecRefs` 远一层，且 cli 包已有大量
  CLI 契约测试；trellis 包才是 speccheck 的家。

## D4（check 阶段补充）：缓存洞的裁决——新鲜性只能住在调用层

**洞（实测坐实）**：闸门读的规格树在仓库根，module 根是 `core/`。go test 结果
缓存的输入哈希（`cmd/go/internal/test` `computeTestInputsID`）对 testlog 里
模块外的 `open`/`stat` 条目**直接跳过**（`search.InDir(name, a.Package.Root)`
不命中即 `break`）。往 `index.md` 写一条悬空 `§99999`，不带 `-count=1` 的
`go test ./...` 回放 `(cached)` 绿；新鲜跑则正确变红——测试逻辑无恙，洞纯在
缓存。CI 同样中招：setup-go 恢复的 GOCACHE 里存着上一棵树的结果。

**t.Setenv 路线证伪**：本工具链（go 1.27.1）的 `t.Setenv` 无 `isEnvSet`
标志，文档只有并行限制、无「结果不可缓存」承诺；它经 `os.LookupEnv` 落一条
`getenv` 进 testlog，按**当前值**哈希，探针值恒为「未设置」，对缓存键零影响。
实测：加了探针照样 `(cached)` 绿。

**机制结论**：缓存命中时测试代码一行不跑，进程内无解；缓存键装不进模块外
文件，测试内亦无解。唯一文档化的退出缓存手段是旗标（`-count=1` 属非缓存
旗标集），而旗标只能由调用方给——新鲜性保证必须住在调用层。

**决定**：`task test` 首行前置 `go test -run '^TestSpecCheckGate' -count=1
./internal/trellis/`（闸门约 2s 恒真跑、红灯早现）；后续 `go test ./...`
照常吃缓存，其余测试零损失——非 D4 否决过的全局 `-count=1`。对 R4「不改
Taskfile」字面的说明：未新增目标、未改 ci.yml，闸门仍是唯一检查者，Taskfile
行只控制它的执行新鲜性，不给任何跳过路径——与 D1「闸门应恒跑」同向。
配套守护 `TestSpecCheckGateNamesMatchRunnerRegex` 锁住首行存活与匹配面。

**残余洞（明示接受）**：绕过 task test 直接裸 `go test ./...`，对纯规格改动
仍可能看到陈旧绿。根因是 module 边界（仓库根无 go.mod 是刻意设计），测试内
无解；门禁结论一律以 `task test` / `specs --check` 为准。

## 影响面

新增一个测试文件（含守护测试）+ Taskfile `test` 任务一行前置；零生产代码
改动，零接口变化。
