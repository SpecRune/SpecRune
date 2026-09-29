# 补齐 console 未覆盖契约的测试

## Goal

`console-api.md` 第 6 节把控制台的测试契约分成「已被测试锁住」和「尚未覆盖」两张表。
后一张表有 **6 条**已写进 spec 的契约**没有任何测试守护**——spec 声称它们成立，
代码里也确实成立，但**下一次重构可以让它们悄悄坏掉而全套测试仍然绿**。
本任务把 6 条补齐，让那张「尚未覆盖」表变成空的。

## 背景

来自 09-29-backend-spec 的 check 环节。当时我写完 `console-api.md` 后，
把 8 条契约笼统写成「已锁住」，check 逐条回代码核对后发现**其中 5 条其实没有测试**
（外加它自己发现 `pageHTML` 回退也没测，共 6 条），已改成两张表。
这张表现在是 spec 里**唯一显式记录测试缺口**的地方，不补就一直是缺口。

## 6 条缺口（`console-api.md:218-225` 逐条抄录）

| # | 契约 | 断言点 | 为什么会坏 |
|---|------|--------|-----------|
| 1 | `readOnly` 的 `Allow` 响应头 | 非 GET → 405 **且** `Allow: GET, HEAD` 精确匹配 | 只断言了 405（`TestTaskDetailReadOnly`），头被删掉无人发现 |
| 2 | `/assets/` 目录层级与 `..` 穿越 | `/assets/<真实文件>` → 200；`/assets/../../go.mod` → 非 200 | `fs.Sub` 少切一层 = 全站静态资源 404，页面能开但没有 JS/CSS |
| 3 | 缺 `root` / `id` 的 400 分支 | 各端点缺参 → 400 且 `error` 字段非空 | 参数改名后从 400 变成 500，前端拿到空错误 |
| 4 | nil slice 归一 | 无任务仓库下 `tasks`/`archive`/`specs`/`sessions` 是 `[]` **不是** `null` | 归一代码被删 → 前端 `.map()` 炸在 null 上 |
| 5 | 符号链接基准下 `Path` | tasks 目录是链接时，`Path` 不含 `..`、不重复目录名 | Windows 目录联接下带出 `..` 段，前端拼路径失败 |
| 6 | `pageHTML` 内联回退 | webroot 缺失时仍返回可解析 HTML，且 `{{VERSION}}` 已替换 | 构建产物缺失时吐坏页面，**二进制本身不会报错** |

第 6 条需要能构造「webroot 缺失」——`//go:embed` 在编译期固化，
`handleIndex` 读不到就回退（`console.go:150-157`）。
**实现前需先确认怎么在测试里走到回退分支**（可能需要把 `webrootFS` 抽成可替换的变量）。
这是本任务唯一有实现难度的条目。

## 现有测试盘点（`rg "^func Test" core/internal/console`）

`console_test.go` 2 个 + `taskdetail_test.go` 7 个 = 9 个：

```
TestSubagentsEndpointAlwaysEmpty   TestStatusSnapshotHasNoDaemonFields
TestTaskDetailActive               TestTaskDetailArchived
TestTaskDetailNotFound             TestTaskDetailRejectsEscape
TestTaskDetailReadOnly             TestSpecsJSONKeys
TestTaskDetailTruncation
```

**6 条缺口一条都不在其中。**

## Requirements

### R1 补测试，不改生产代码

6 条全是「补断言」性质。若某条发现**现有实现就是错的**（与 spec 声明不符），
不要顺手改——单独记进 prd 的「实现与 spec 不符」段，另开任务。
理由：spec 是行为权威，实现偏离 spec 时要先决定改哪边。

### R2 断言写成回归锁，不是快照

每条测试断言**具体契约**（状态码、`Allow` 头值、字段是 `[]` 而非 `null`、
`Path` 不含 `..`），不要断言整个响应体快照——快照在无关字段变动时会假红，
教人养成改快照的坏习惯。

### R3 回退分支的处理方式写清楚

若第 6 条需要改 `webrootFS` 的可测试性（如抽成包级变量或给 `Server` 加字段），
这是**唯一允许的最小生产代码改动**，且必须：
- 保持 `//go:embed all:webroot` 与默认行为不变；
- 在 spec 的对应段补一句「测试如何构造回退」，否则下一个人又会问同样的问题。

## Acceptance Criteria

- [x] 6 条缺口各有测试，`console-api.md` 的「尚未覆盖」列表清空
- [x] `TestTaskDetailReadOnly` 补上 `Allow` 头断言（并扩到 PUT/DELETE/PATCH + HEAD 探测）
- [x] `Path` 符号链接基准测试**在能表达该场景的平台上**真正触发（见下方平台结论）
- [x] 若动了 `webrootFS` 的可测试性，spec 同步补「测试如何构造回退」——已补 `console-api.md:208-215`
- [x] 无条件 `t.Skip` 的测试为 0；有跳过必须有平台理由注释
- [x] `task lint` 0 issues；`gofmt`/`go vet` 干净；`go test ./... -count=1` 全绿

## 实施中发现的四件事

### 1. 测试自己撞出「读到了真实仓库」

`TestEmptyCollectionsAreArraysNotNull` 一开始把 `/api/status` 放进表里，红了——
`/api/status` 不接受 `root`，`collect()` 用 `trellis.FindRepoRoot("")` 从**进程 CWD
往上找**，于是读到了本仓真实数据（`taskCount: 2, specCount: 14`）。

这与 quality-guidelines.md 记录的 `SPECRUNE_REPO` 事故同类。修法是 `t.Chdir`
到无 `.trellis/` 的目录隔离，不是删断言。**约束已写进 spec：本包不得有
`t.Parallel`**（`t.Chdir` 是全进程级的）。

### 2. 变异验证抓到一条「空测试」

对每条契约故意破坏实现，确认对应测试变红。5 个变异里 **D 没被抓住**：
删掉 `taskdetail.go` 的 `rootReal` EvalSymlinks 后测试仍绿。

根因不是断言弱，而是**场景在本平台无法表达**——探针确认
`filepath.EvalSymlinks` 在 Windows 上**不解析目录联接**（junction 建得出来，
`EvalSymlinks` 原样返回），两侧基准同样未被解析。

改法是让测试**自证前提**：先确认 `EvalSymlinks` 解析了链接，解析不了就带原因跳过。
再在 WSL Linux 上复验该变异 → RED，错误信息正是真实故障形态
（`"../../001/.trellis/tasks/09-26-demo"`）。**这条测试会在 CI 上真跑且有牙齿。**

Windows 侧因此诚实跳过，但措辞指向事实（「EvalSymlinks 未解析该目录链接，
混用基准的场景在本平台无法表达」）而不是借口。

### 3. 差点让变异残留进提交

还原 Linux 变异时 `cp /tmp/td.bak` 失败——**WSL 的 `/tmp` 在 `wsl -e` 调用之间
不保留**。当时 `taskdetail.go` 里还留着变异，靠 `git checkout --` 才救回来。

教训：跨调用备份不放 `/tmp`。**变异测试的第一纪律是「还原路径必须可靠」，
否则验的不是测试而是自己的清理能力。**

### 4. check 环节修了 20 处失效行号

`serveIndex` 抽取使 `console.go` 第 141 行之后**所有行号 +9**，
`console-api.md` 里 20 处引用失效（`:398`→`:407`、`:360-395`→`:369-404` 等）。
已逐条校准并复核命中（`readOnly 118-131`、`writeJSON 133-140`、
`handleSubagents 355-359`、`handleEvents 369-404`、`Addr 407`）。

**spec 里的行号指着一个不存在的行，等于没有指向**。

## 跨语言契约核对结果

`TaskDetail` / `Doc` / `TaskContext` / `CtxRow` / `TaskSummary` / `RepoStatus` /
`SpecFile` / `SnapshotMeta` 的 Go json tag 与 `web/src/types.ts` **全部一致，无漂移**。

唯一差异是类型名：Go 侧 `Doc` ↔ TS 侧 `TaskDoc`。**不是契约问题**——
线上的键（`content`/`bytes`/`truncated?`）完全相同。

## 唯一生产代码改动

`console.go` 把索引页输出抽成 `serveIndex(w, version string, webroot fs.FS)`。
存在的唯一理由是可测试性（`//go:embed` 编译期固化，真实缺失无法复现）。
`handleIndex` 的 `r.URL.Path != "/"` 404 判断**保留在 handleIndex**——它属路由，
不属页面渲染。行为逐行等价。

## Notes

- 建任务时我把缺口数说成 5 条，实际 6 条（漏数 `pageHTML` 回退）。
- 纯测试任务，未动 `docs/需求规格.md`——**未发现实现与 spec 不符**
  （prd R1 的「实现偏离就另开任务」条款未被触发）。
