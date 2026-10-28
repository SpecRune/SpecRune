package cli

// 锁 workflow 命令面「没有 --marketplace」的裁决（任务
// 10-06-workflow-marketplace-flag-decision）。
//
// marketplace 模板源有意不做（req:scope#explicitly-not-in-scope / req:scope#what-is-in-scope），历史上的 --marketplace
// 与 -m 被声明却只用于触发硬错误——恒不可用的 flag 是死面，已于 2026-10-06 删除。
// 本文件防止它被当遗漏补回：补回的前提是先推翻 req:scope#explicitly-not-in-scope 的决策，而不是顺手加个 flag。
//
// 断言锁的是契约形状而非 stdlib 文案：未定义 flag 走 parseFlagSet 的解析错误
// 路径（Run → 退出码 1），不是 silentExit（那会把「拒绝」伪装成「已输出结果」）。
// 错误文本只断言点名肇事 flag，不锁 stdlib 的英文措辞（那是 go 版本的实现细节）。

import (
	"errors"
	"strings"
	"testing"
)

func TestWorkflowMarketplaceFlagIsGone(t *testing.T) {
	t.Run("long form", func(t *testing.T) {
		_, app := initProject(t)
		assertUndefinedFlag(t, app.cmdWorkflow([]string{"--marketplace", "gh:owner/repo"}), "marketplace")
	})
	t.Run("short form", func(t *testing.T) {
		_, app := initProject(t)
		assertUndefinedFlag(t, app.cmdWorkflow([]string{"-m", "gh:owner/repo"}), "m")
	})
}

func assertUndefinedFlag(t *testing.T, err error, flagName string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s 应被当作未定义 flag 拒绝（req:scope#explicitly-not-in-scope 有意不做），却解析成功了", flagName)
	}
	if se, ok := errors.AsType[*silentExit](err); ok {
		t.Fatalf("应走 stdlib 解析错误路径（Run → 退出码 1），却返回 silentExit{%d}", se.code)
	}
	// stdlib 的报错把双横线规范成单横线（-marketplace），所以按裸名匹配。
	if !strings.Contains(err.Error(), flagName) {
		t.Fatalf("错误应点名肇事 flag %s，实际: %v", flagName, err)
	}
}
