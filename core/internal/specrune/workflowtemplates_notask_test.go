package specrune

// no_task 模板源的 --slug 守护（req:task-lifecycle#task-create-slug-required，R5 防回归面）。
//
// 为什么放本包而不是 ocplatform 的 plugin_contract_test.go：implement.md 原计划
// 三条文本断言都进那里，但 ocplatform 的测试 import specrune 会成环（specrune 经
// managedpaths.go 反向依赖 ocplatform），而这条契约钉的本就是模板源自己——
// 放在模板的家最内聚。
//
// 失效模式：有人「简化」no_task 文案把 `--slug <ascii-slug>` 示例删了，主会话
// 照着引导建出含中文/路径分隔符的任务目录（req:task-lifecycle#task-create-slug-required 之前正是这个事故推动了引导面
// 统一带 --slug）。delegated 改动绝不许碰 no_task 块——这条断言让「顺手清理」
// 当场红。两个内置模板源都钉。

import (
	"strings"
	"testing"
)

func TestNoTaskTemplatesKeepSlugExample(t *testing.T) {
	for _, tpl := range WorkflowTemplates() {
		if !strings.Contains(tpl.Content, "[workflow-state:no_task]") {
			t.Errorf("模板 %s 缺 no_task 块（req:injection-runtime#opencode-rpc-injection 的引导面）", tpl.ID)
		}
		if !strings.Contains(tpl.Content, `--slug <ascii-slug>`) {
			t.Errorf("模板 %s 的 no_task 引导丢了 --slug 示例（req:task-lifecycle#task-create-slug-required）", tpl.ID)
		}
	}
}
