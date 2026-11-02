// scrub_claude —— Claude Code settings.json 的受管擦除器（fork 自有：
// claude 平台装配/卸载配套，随 ccplatform 语义演进；与 pi 的
// ScrubPiSettings 同构，返回 ScrubResult）。

package specrune

import "encoding/json"

// 本工具写进 `.claude/settings.json` 的值。
//
// 与 ccplatform.HookCommand 保持一致；这里重复声明而不是引用，是因为擦除器
// 必须认的是**历史上可能写出去过的**字面量——上游常量改了之后，老项目里
// 那条旧命令仍然要能被擦掉。
const claudeHookCommand = "specrune hook-claude"

// ScrubClaudeSettings 擦除 `.claude/settings.json`。
//
// 剥掉：两个事件数组各分组里 command 为我们那条的 hook 条目（分组 hooks 空
// 了删分组、事件数组空了删事件键、hooks 对象空了删 hooks 键），以及 env 里
// CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR——仅在值还是我们写的 "1"、
// 未被用户改过时才剥，用户显式设过别的值是他们的决定。对象空了返回
// FullyEmpty。用户的其它键一律保留。
func ScrubClaudeSettings(content string) ScrubResult {
	var root map[string]any
	if json.Unmarshal([]byte(content), &root) != nil || root == nil {
		// 解析不了就原样返回、不标空。此时我们不知道里面有什么，写任何东西
		// 都可能丢配置。
		return ScrubResult{Content: content, FullyEmpty: false}
	}

	if hooks, ok := root["hooks"].(map[string]any); ok {
		for _, event := range []string{"SessionStart", "UserPromptSubmit"} {
			groups, ok := hooks[event].([]any)
			if !ok {
				continue
			}
			kept := make([]any, 0, len(groups))
			for _, g := range groups {
				if obj, isObj := g.(map[string]any); isObj {
					if inner, ok := obj["hooks"].([]any); ok {
						keptInner := make([]any, 0, len(inner))
						for _, e := range inner {
							// 非对象元素（null / 字符串 / 数字）不是我们的条目：
							// 单值断言会 panic，而这里的输入是用户手写的
							// settings.json——崩溃比误判严重。原值一律保留。
							if obj, isObj := e.(map[string]any); isObj {
								if cmd, _ := obj["command"].(string); cmd == claudeHookCommand {
									continue
								}
							}
							keptInner = append(keptInner, e)
						}
						if len(keptInner) == 0 {
							// 分组里只剩我们的条目：整个分组删掉。
							continue
						}
						obj["hooks"] = keptInner
					}
				}
				kept = append(kept, g)
			}
			if len(kept) == 0 {
				delete(hooks, event)
			} else {
				hooks[event] = kept
			}
		}
		if len(hooks) == 0 {
			delete(root, "hooks")
		}
	}

	if env, ok := root["env"].(map[string]any); ok {
		if v, _ := env["CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR"].(string); v == "1" {
			delete(env, "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR")
		}
		if len(env) == 0 {
			delete(root, "env")
		}
	}

	return finishScrub(root)
}
