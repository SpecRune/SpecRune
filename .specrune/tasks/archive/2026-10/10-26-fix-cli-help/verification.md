# CLI 帮助修复验收记录

日期：2026-10-26。基线：aef8089876a3b0fea67d772e6144ba4fed233507。

## 隔离与范围

- 工作方式：独立 Git 工作树；分支：fix/cli-help。
- 本任务目录和本会话指针均在独立 worktree；不在原工作区写产品代码。
- 产品变更限定为 core/internal/cli 的帮助路由和文案，新增 help_contract_test.go；业务编译器、存储、初始化和卸载执行逻辑未改。
- 同步了 cli-contract、cli-commands、backend/cli-command-surface、backend/platform-registry、guides/cli-command-inventory 的对应契约。
- 用户确认规划后才激活实现；2026-10-27 用户明确要求“提交并收尾”，授权提交、记录会话及归档；不替换安装版。

## 五项验收

1. uninstall 明确整个 .specrune/ 都会删除且不自动备份；移除“用户数据（保留）”误导说明。
2. 原 8 条缺失帮助路径及同类 session log 路径均返回组帮助；回归覆盖所有生产子命令、别名、无项目、缺参数和不写盘。task/snapshot 裸 help 仅作明确快捷入口，现有 list-archive/session 的原始首参帮助形式保留；-- 后与选项值中的帮助词仍是数据。
3. task create 的 --package 帮助写包名；双包夹具验证 api 成功、api=services/api 报未知包且不写盘。
4. context compile 帮助说明显式任务优先、活跃任务回退、无任务时的角色差异，以及 research --package；真实调用验证 implement 省略 --task 时成功编译绑定任务并输出单行 JSON。
5. init 帮助的 synopsis、平台条目、描述与单选清单都来自 registry，含 DSH 和 none；现有根帮助命令/别名/意图路由保持完整。

## 验证结果

均在本工作树的 core/ 执行 Go 命令，使用独立的临时 Go 缓存，并剥离 SPECRUNE_REPO。

- 回归先红后绿：新增矩阵复现缺失帮助、旧文案、漏 DSH 和 task list-archive -- help 误判，修复后通过。
- go test -run '^TestSpecCheckGate' -count=1 ./internal/trellis/：通过（最终规格再次新鲜验证）。
- go test ./... -count=1：全部包通过；新增测试两处 SplitSeq 写法调整后，go test ./... 再次全部包通过。
- golangci-lint run ./...：通过，0 issues；工具版本 v2.15.0。
- CGO_ENABLED=0 go build -mod=readonly -trimpath -o ../bin/specrune ./cmd/specrune：通过。
- 当前源码构建的 specs --check --json：退出 0，无真实引用或断言错误；47 条 path-example 与 1 条已有 retired-budget 提示不作错误处理。
- git diff --check：通过。
- 检查代理：PASS；未修改代码，指出的一处规格夸大测试覆盖表述已修正。

## 独立二进制检查

使用上述新构建的 bin/specrune；在独立临时目录中隔离测试项目、HOME、USERPROFILE 和 XDG 目录。

- 175 条根命令/组/子命令/别名帮助调用：退出 0，stderr 空；组帮助逐字一致；无项目依赖、无文件写入。
- mem search help 和 mem search -- --help：仍执行正常查询。
- 临时 monorepo：错误 NAME=PATH 被拒且不写盘，包名成功创建；绑定 implement 编译回退、单行 JSON、snapshot list/show/diff 正常。
- -- 后的帮助词走正常业务校验，不显示帮助。

## go fix 的基线建议

运行了 go fix -diff ./...，退出 1；本次新增测试中的两处循环建议已手工修正并重新测试。
最终 go fix -diff 输出中的剩余建议涉及 28 个文件，每个文件都已与本 worktree 的 HEAD 逐字节比对一致；本次新增/修改代码零命中。没有应用这些基线建议，避免把现代化清理混入本任务。

## 预览

在仓库根运行 bin/specrune init --help 或 bin/specrune task show --help。
这是源码验收构建，版本字段沿用开发构建默认值；已安装的 specrune 未替换。真实宿主启动未测试，本任务不涉及平台安装或运行机制变更。
