package cli

import (
	"encoding/json"
	"flag"
	"fmt"

	"specrune/internal/trellis"
)

// cmdPlatforms 实现 `specrune platforms`：列出当前项目已配置（已装配）的平台。
//
// 判据与 `update` / `uninstall` 完全一致——「清单里有该平台模板条目」才算
// 配置过，而不是「.pi/ 目录存在」。否则用户自己的 Pi 配置会被误判成本工具
// 装的，进而被 update 铺模板、被 uninstall 删掉。
func (a *App) cmdPlatforms(args []string) error {
	fs := flag.NewFlagSet("platforms", flag.ContinueOnError)
	jsonFlag := fs.Bool("json", false, "以机器可读的 JSON 输出")
	if err := a.parseFlagSet(fs, args); err != nil {
		return err
	}

	infos := trellis.ConfiguredPlatformInfos(a.Cwd)
	if *jsonFlag {
		out := struct {
			Platforms []trellis.PlatformInfo `json:"platforms"`
		}{Platforms: infos}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(a.Stdout, string(data))
		return nil
	}

	if len(infos) == 0 {
		fmt.Fprintln(a.Stdout, "当前项目未配置任何平台。")
		return nil
	}
	fmt.Fprintln(a.Stdout, "已配置平台：")
	for _, p := range infos {
		fmt.Fprintf(a.Stdout, "  %s (%s) — %s\n", p.DisplayName, p.ID, p.ConfigDir)
	}
	return nil
}
