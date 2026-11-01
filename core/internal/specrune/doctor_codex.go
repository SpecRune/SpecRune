package specrune

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"

	"specrune/internal/specrune/codexplatform"
)

// doctorCodexInstallation implements req:subagents#codex-install-preflight.
// Ownership follows the installer; neither --fix nor host trust is part of this check.
func doctorCodexInstallation(root string, res *DoctorResult) {
	raw, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath)))
	if !ConfiguredPlatforms(root)["codex"] && !hasSpecRuneCodexHook(raw) {
		return
	}
	res.Warnings = append(res.Warnings, codexplatform.HooksPath+": 仅静态检查项目文件与当前 PATH；未验证版本兼容、宿主 PATH 或信任/启用状态，请在 Codex /hooks 审阅并信任当前定义")
	if _, err := exec.LookPath("specrune"); err != nil {
		res.Errors = append(res.Errors, codexplatform.HooksPath+": 当前 PATH 找不到可执行的 specrune；请安装 CLI 并修复 PATH: "+err.Error())
	}
	problem := func(location, reason string) {
		res.Errors = append(res.Errors, codexplatform.HooksPath+location+": "+reason+"；请对照 specrune init --codex / specrune update 的安装模板检查项目 Hook")
	}
	if readErr != nil {
		if os.IsNotExist(readErr) {
			problem("", "文件缺失")
		} else {
			problem("", "读取失败: "+readErr.Error())
		}
		return
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		problem("", "必须是合法 JSON 对象")
		return
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		problem(" hooks", "必须是对象")
		return
	}
	var template struct {
		Hooks map[string][]struct {
			Matcher any `json:"matcher"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(codexplatform.HooksJSON()), &template); err != nil {
		problem("", "读取内嵌 Hook 模板失败: "+err.Error())
		return
	}
	events := slices.Collect(maps.Keys(hooks))
	for event := range template.Hooks {
		if _, exists := hooks[event]; !exists {
			events = append(events, event)
		}
	}
	slices.Sort(events)
	for _, event := range events {
		expected, required := template.Hooks[event]
		groups, ok := hooks[event].([]any)
		if !ok {
			if required {
				problem(" "+event, "事件缺失或必须是数组")
			}
			continue
		}
		count := 0
		for groupIndex, value := range groups {
			location := fmt.Sprintf(" %s[%d]", event, groupIndex)
			group, ok := value.(map[string]any)
			if !ok {
				if required {
					problem(location, "Hook 组必须是对象")
				}
				continue
			}
			handlers, ok := group["hooks"].([]any)
			if !ok {
				if required {
					problem(location+".hooks", "必须是数组")
				}
				continue
			}
			owned := false
			for handlerIndex, value := range handlers {
				handler, ok := value.(map[string]any)
				if !ok {
					if required {
						problem(fmt.Sprintf("%s.hooks[%d]", location, handlerIndex), "handler 必须是对象")
					}
					continue
				}
				if !isSpecRuneCodexCommand(handler) {
					continue
				}
				owned = true
				count++
				if handler["type"] != "command" {
					problem(fmt.Sprintf("%s.hooks[%d]", location, handlerIndex), "自有 handler 的 type 必须是 command")
				}
			}
			if owned && required && !reflect.DeepEqual(group["matcher"], expected[0].Matcher) {
				res.Warnings = append(res.Warnings, codexplatform.HooksPath+location+": 自有 Hook 的 matcher 与模板不同（模板漂移；未判断自定义正则的有效性或语义等价性）")
			}
		}
		if required && count == 0 {
			problem(" "+event, "缺少自有命令 specrune codex-hook（按安装器精确命令边界识别）")
		}
		if count > 1 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s: 重复注册 %d 个自有命令 specrune codex-hook", codexplatform.HooksPath, event, count))
		}
		if !required && count > 0 {
			res.Warnings = append(res.Warnings, codexplatform.HooksPath+" "+event+": 非预期事件注册了自有命令 specrune codex-hook")
		}
	}
}
