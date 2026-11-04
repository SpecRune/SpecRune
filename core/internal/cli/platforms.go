package cli

import (
	"encoding/json"
	"flag"
	"fmt"

	"specrune/internal/specrune"
)

// cmdPlatforms 实现 `specrune platforms`：报告运行时探测到的宿主身份。
//
// 平台安装层已迁到 plugins/，CLI 只认运行时身份（`DetectPlatform`：环境变量
// 与可执行路径）。它不列安装器、也不预测「装了哪些平台」——那是插件安装器
// 的职责。
func (a *App) cmdPlatforms(args []string) error {
	fs := flag.NewFlagSet("platforms", flag.ContinueOnError)
	jsonFlag := fs.Bool("json", false, "以机器可读的 JSON 输出")
	if err := a.parseFlagSet(fs, args); err != nil {
		return err
	}

	host := specrune.DetectPlatform()
	if *jsonFlag {
		out := struct {
			Platform string `json:"platform"`
			Detected bool   `json:"detected"`
		}{Platform: host, Detected: host != ""}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(a.Stdout, string(data))
		return nil
	}

	if host == "" {
		fmt.Fprintln(a.Stdout, "检测到的宿主: 未知（SPECRUNE_PLATFORM 与各 *_PROJECT_DIR 均未命中）")
		return nil
	}
	fmt.Fprintf(a.Stdout, "检测到的宿主: %s\n", host)
	return nil
}
