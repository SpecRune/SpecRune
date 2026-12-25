# 测试纪律规范

> 具体夹具写法、平台特例和历史案例以测试代码、`Taskfile.yml` 与 CI 为准；本文只保留测试必须守住的原则和入口。

## 测试前置门禁 {#test-preflight-lint}

改动先保证当前源码可编译并通过相关 lint/测试；测试结论必须来自当前工作区的构建，不用过期二进制或旧夹具。

验证：`task pr` 实际执行证明（lint 与全量测试先于构建）。

## 环境闸门 {#environments}

测试不得在真实用户数据目录留下残留，必须隔离临时 HOME/USERPROFILE 等环境；运行测试前剥离会影响定位的 `SPECRUNE_REPO` 等变量。改 cwd 是全进程状态，使用 `t.Chdir` 的包内不要并行测试。需要真实环境能力的测试要显式声明前置条件，不能把缺少前提误判成通过。

验证：go test ./internal/cli ./internal/specrune（`TestEnvReadsAreContracted` 与测试隔离断言）。

## 终端与渲染 {#terminal-and-render}

渲染断言先固定码表/输出表，再谈环境差异；断言“没有 ANSI”之前先证明该路径会产生 ANSI。交互读行难以单测，但它的边界（TTY 判定、输入解析、降级输出）应有测试。验证方式：`core/internal/ui` 与 `core/internal/cli` 的终端/样式测试。

## 断言点选择 {#assertion-choice}

断言行为而不是存在性；被断言的判据要调用生产实现，不能把条件抄进测试导致两边一起错。跨语言/跨进程代码起子进程真跑；快速单测与重型集成回归分层。结构性约束用测试锁死，不靠约定；断言“产出物 X”时至少一条走完整提交路径。同族形态要逐个成员立用例，不能只测一个代表。验证方式：`go test ./core/...` 与各包 `*_test.go`。

## 流程表面文案的一致性 {#surface-wording}

同一契约在技能、模板、注入文本和文档中出现时，用一致性测试锁定共享措辞或结构，不靠人工记忆同步。

验证：go test ./internal/specrune（流程表面一致性测试）。

## 跨平台跳过 {#skip-discipline}

遇到平台差异时依据真实能力判断是否跳过，说明原因和覆盖方式；不能以跳过掩盖失败。关键行为应在对应平台或 CI 上真实执行过；Windows 复制形态与 Unix 链接形态都需验证。验证方式：各平台 CI 与相关平台测试。

## 闸门新鲜性 {#gate-freshness}

检查必须先证明会在违规时失败（故意构造反例/突变），再证明当前代码通过；测试和夹具必须对应当前实现，过期的绿不构成证据。

验证：go test ./internal/specrune（变异验证断言；每次修复练到先红后绿）。

## 夹具与落盘形态 {#fixtures}

夹具复刻生产侧编码和路径形态后再比较；路径进入文本前按落盘形态编码。Windows 的权限、符号链接、假命令和动态 import 需使用平台安全的写法（动态 import 路径经 `pathToFileURL`）；具体夹具模式见 `core/internal` 相关测试与 CI 配置。

验证：go test ./internal/specrune ./internal/cli（夹具与落盘形态断言）。

## 验证方式

`验证：go test ./core/...`（按变更范围补充平台测试与集成测试）。
