package specrune

import (
	"fmt"
	"strings"

	"specrune/internal/tracker"
)

// TrackerMode 返回仓库的正文权威模式：tracker.ModeLocal（缺省）或 tracker.ModeOnline。
//
// 读不到配置、没有 external_tracker 段、mode 缺省或取值非法，一律按 local 处理——
// 缺省必须与 11-30 的镜像语义逐字相同，绝不能让老仓库静默换语义。
// 这条路径在注入与闸门上，必须 fail-open；要看「配置是不是写坏了」用 TrackerModeChecked。
func TrackerMode(repoRoot string) string {
	mode, err := TrackerModeChecked(repoRoot)
	if err != nil {
		return tracker.ModeLocal
	}
	return mode
}

// TrackerModeChecked 同 TrackerMode，但 mode 写坏时报错而不是静默降级。
//
// 手改 config.yaml 写成 `mode: onlin` 是最容易发生的事故：静默按 local 跑，
// 用户以为任务正文在远端，实际本地又长出了 prd.md。交互命令在入口调它。
func TrackerModeChecked(repoRoot string) (string, error) {
	cfg, err := LoadConfig(repoRoot)
	if err != nil || cfg == nil {
		return tracker.ModeLocal, nil
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		return tracker.ModeLocal, nil
	}
	mode := strings.ToLower(strings.TrimSpace(ext.Mode))
	switch mode {
	case "", tracker.ModeLocal:
		return tracker.ModeLocal, nil
	case tracker.ModeOnline:
		return tracker.ModeOnline, nil
	}
	return tracker.ModeLocal, fmt.Errorf("config.yaml 的 external_tracker.mode 取值非法: %q（local | online）", ext.Mode)
}

// IsOnlineTracker 报告仓库是否处于在线追踪模式。
func IsOnlineTracker(repoRoot string) bool {
	return TrackerMode(repoRoot) == tracker.ModeOnline
}

// RemoteStateHint 在归档时判断远端是否还开着，返回一条提醒（空串 = 不用提）。
//
// 只读本地记的 tracker_remote_state，不联网：归档是本地收尾动作，抓不到远端也不该变慢。
// 「还开着」的判据交给 tracker.IsOpenState：三平台词表不一（GitHub open、GitLab opened、
// Azure 的 New/Active/…），在这里写死两个值会让 GitLab 与 Azure 上永远不提醒。
func RemoteStateHint(t *TaskInfo) string {
	if t == nil {
		return ""
	}
	// 有 PR 就靠它关：PR body 里的 Closes 在合并时关 issue，再推一次是重复动作。
	// 收尾发生在合并之前（req:task-lifecycle#wrapup-rides-the-pr），此刻远端必然
	// 还开着——提醒只会让人以为漏了一步。
	if ref, _ := t.Meta()["pr_ref"].(string); strings.TrimSpace(ref) != "" {
		return ""
	}
	state, _ := t.Meta()["tracker_remote_state"].(string)
	if !tracker.IsOpenState(state) {
		return ""
	}
	return "远端 issue 仍是 " + state + "：收尾请跑 specrune task tracker push " + t.DirName
}
