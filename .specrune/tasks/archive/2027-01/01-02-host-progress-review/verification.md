# 验证记录

## 对照版 891e62eb

- macOS arm64、Go 1.27.1、Node 24.24.0。Pi 和 OpenCode 的 e2e 各通过 5 条，receipts 分别通过 20 和 31 条。临时在 Node 入口拦截仅针对 parity 临时目录的 rmSync 并抛出 EPERM，四个场景均报错退出。Windows 上游实测见 [#242 评审](https://github.com/SpecRune/SpecRune/pull/242#pullrequestreview-6586708837)。本机无可启动的 Windows 实例。
- 对三个 Pi 派发工具和 write 传入成功返回和内容数组，四个结果均为 succeeded。
- OpenCode 同轮发起两个工具。只让第二个 begin 被桥记录但不回包，然后交付第二个中断和第一个成功。结果缺少 stop，迟到的成功仍上报。
- OpenCode 首次组装成功，下一次 session.get 抛错或 session.context 返回错误，再恢复后调用工具并空闲。只收到最初的 active。
- DSH 在第一条消息等待活动确认时领取含跳过关键字的第二条消息。第二条完成时刷新为空，放行第一条后刷新重现旧内容。

## 修复验证
- 新夹具配合旧插件运行时，Pi 仅通过 21/24，三个派发断言都失败。OpenCode 仅通过 36/39，未确认的中断场景收到迟到的 end，两种失联恢复场景都只收到 active。DSH 同消息流的延迟回包测试实际读到旧的 A-main。
- 修改后四个桥场景分别通过 5、5、24、39 条断言。DSH 桥和上下文刷新共 17 项通过。两份 TypeScript 源码严格类型检查通过，镜像逐字节一致。
- 在临时 Node 入口分别让目录删除返回 EPERM 或 EBUSY，两个宿主的真桥与回执场景都按断言结果退出。改让目录删除报 EIO、让禁用标记删除报 EPERM 或将旧 Pi 实现配合新断言与目录占用一起运行，三种情况仍以非零退出。Windows amd64 的 CLI 测试二进制交叉编译通过，不能替代 Windows 运行。
- 第一轮两个宿主的 receipts 按上游命令各跑 20 次，40/40 通过。独立复审补充了 OpenCode 主会话信息不完整的两例，详见 review.md 的 F1。第二轮补丁将这类情况归为暂时无法确认，OpenCode 41/41。
- 在临时用户目录启动实际 Pi 与 OpenCode，模型请求仅发往本地测试服务。验证两端都能取消、停止、下一轮恢复，在连续四次工具调用中分别记录成功、失败、失败、成功。通过 DSH 插件入口和实际 CLI 复验目录隔离。
- 首次 task pr 在原有 TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin 失败。未改动的 891e62eb 单跑三次有两次同样失败。单独测同类脚本首次写日志约 195–266 毫秒，可能超过该测试的 200 毫秒。未改动此测试、时限或产品逻辑。

## 最终结果

- 第二轮按上游命令 `go test ./internal/cli -run 'TestInjectionBridgeParityE2E/(pi|oc)/receipts' -count=20 -v` 复验。Pi 24/24 和 OpenCode 41/41 各连续通过 20 次。另让会话查询与上下文桥分别不回包，超时后恢复同一身份，41 项仍通过。
- macOS 上另用 Node 26.11.1 注入目录占用，四组场景全部通过。Windows amd64 CLI 测试交叉编译成功，实际 Windows 运行仍待复验。
- 完整重跑 `task pr` 通过。Go 测试固定顺序 `-shuffle=25`、关闭缓存，未放宽断言或时限。Node 测试 469 项通过、零跳过。另通过 go vet、TypeScript 严格检查、两份镜像对比和规格引用检查。
- 最终版本重跑真实 Pi 和 OpenCode 的本地回环测试，以及 DSH 入口与真实 CLI 的项目隔离重放，结果一致。未调用付费模型。
- 与上游 main 的 6f1da42d 做无冲突合并预览，未更改分支。在预览目录中复测 Pi 和 OpenCode 四个桥场景、DSH 桥及上下文 17 项，全部通过。
