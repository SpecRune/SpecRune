# 复验归档依赖

## 为什么这两项会失败

[Pi](../12-26-pi-plugin-events/task.json) 与 [OpenCode](../12-26-opencode-plugin-events/task.json) 都依赖[工作流记录](../12-26-workflow-receipts/task.json)。[父任务](../12-26-host-workflow-events/task.json)列出这三个子任务。原先校验器只在活跃目录查父任务，父任务移走后就无法还原这两条关系。

| 临时项目中的操作 | [修复前](https://github.com/SpecRune/SpecRune/commit/ba56195631e476fa972f75f71184e0d6746d364a) | [修复后](https://github.com/SpecRune/SpecRune/commit/76757c8ba0e38635056b5a0df9c8ed5cab84f576) |
| --- | --- | --- |
| 完整复制 PR 中最初的 11 个归档任务 | 9 通过，Pi、OpenCode 报错 | 11 通过 |
| 将父任务移回活跃目录，同时调整它自己的两份研究资料清单 | 11 通过 | 11 通过 |
| 父任务在活跃目录，归档目录又出现同名空目录 | 两项都通过，歧义未被发现 | 两项都报错，要求核对 |
| 新项目先归档前项，或先归档后继，再归档父任务并重新克隆 | 两种顺序都报依赖不存在 | 两种顺序都通过 |

同一组输入分别跑了文本与 JSON 命令，退出码和问题清单一致。对包含 11 个任务的临时副本核对了 352 个文件的内容和修改时间，校验没有改写它们。未改动前 11 项的依赖、父子任务清单、验收要求或评审结论。

## 从 PR 分支复验

在仓库根目录执行 `task pr`，使用它生成的 `bin/specrune`。下面的命令可以直接查到两项任务各自的父任务、依赖和归档状态，并分别验证。若要看归档标志，`task show` 用完整目录名查询。已有版本按路径查询时可能显示错误的归档标志。

```sh
set -eu
dir=.specrune/tasks/archive/2026-12
for name in 12-26-pi-plugin-events 12-26-opencode-plugin-events; do
  bin/specrune task show "$name" --json
  bin/specrune task validate "$dir/$name"
  bin/specrune task validate "$dir/$name" --json
done
```

两个任务的 `dependsOn` 都应列出 `12-26-workflow-receipts`，校验退出码均为 0。下列命令检查本 PR 中的全部 12 项任务，任一失败就停止。

```sh
set -eu
dir=.specrune/tasks/archive/2026-12
for name in \
  12-24-codex-goal-plugin 12-25-codex-goal-install-review \
  12-26-host-workflow-events 12-26-workflow-receipts \
  12-26-pi-plugin-events 12-26-opencode-plugin-events \
  12-26-shared-goal-guard 12-27-goal-hosts 12-27-goal-workflow-fit \
  12-27-goal-reliable-resume 12-27-goal-delivery-contract \
  12-28-validate-archived-dependencies
do
  printf '%s  ' "$name"
  bin/specrune task validate "$dir/$name" --json
done
```

## 如何确认错误数据仍会被发现

用仓库内的 [Go 回归测试](../../../../../core/internal/specrune/decompose_test.go) 重建临时项目。测试覆盖跨月归档、旧版完成状态、归档顺序、缺记录、同名冲突、链接、跨父依赖、未完成前项和不一致的 JSON 数据。用活跃树测试确认原有环检测和取活行为。

```sh
(cd core && go test -count=1 ./internal/specrune ./internal/cli -run '^Test(DependencyProblems|DepSatisfied|NextSubtasks|FindDependencyCycle|TaskNext|TaskValidate)')
```

## 这次复验还做了什么

- 独立复审发现的路径误判与记录歧义见[复审记录](review.md)。临时下游项目额外对照了 83 组归档数据，10 组应通过、73 组应报错，文本与 JSON 的判定均符合预期。活跃树另做 180 次新旧 CLI 对照，退出码和输出一致。这些数字来自本次额外实测，仓库中可直接重跑的用例以 Go 测试为准。
- 用真实目录、链接和大小写别名组合 194 次路径与输出形式检查。第二轮复审版本有 60 次结果不符，修复后全部符合预期。第三轮再加 48 次对照，包含路径中间跳转后返回上一级的情形。修复前 24 次结果不符，修复后全部通过。
- 在补档提交 `ba561956` 上逐项对照当时的 357 个历史任务。327 项结果不变，25 项共消除 35 条依赖误报。逐条核对这 35 条关系，前项和后继都列在同一份父清单上，前项都已完成。另有 5 项缺少父任务信息，仍会报错。没有原先通过、修复后失败的任务。此处只统计差异，其他历史材料中已有的失效引用仍会报错。
- 在 macOS arm64 执行 `task pr`、格式检查、Go vet 和依赖相关的竞态检测。重新构建 11 个包，逐一核对 6 个系统和架构组合的二进制与源构建产物一致，在本机离线试装适用的 6 个包。安装后的 CLI 通过相同的归档与活跃任务对照。
- 用隔离目录和固定回复对四个插件分别跑缺交与交齐的用例。缺交保留任务，交齐后按已给的许可完成归档。未调用付费模型，未在其他操作系统做实机安装。
