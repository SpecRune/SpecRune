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
