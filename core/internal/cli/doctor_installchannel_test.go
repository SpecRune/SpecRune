package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// doctor_installchannel_test.go 锁死 doctor 的安装渠道输出（req:backend/npm-distribution#launcher-contract）：
// 人读与 --json 两条路径都要带 npm / standalone，且取值随 launcher 信号变化。
// 只测一条路径时，另一条写死也照样绿。

func TestDoctorOutputsInstallChannel(t *testing.T) {
	for _, tc := range []struct {
		name, env, want string
	}{
		{"npm", "npm", specrune.InstallChannelNPM},
		{"standalone", "", specrune.InstallChannelStandalone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, app := initProject(t)
			var out, stderr strings.Builder
			app.Stdout = &out
			app.Stderr = &stderr
			t.Setenv(specrune.LauncherEnv, tc.env)

			app.Run([]string{"doctor"})
			if !strings.Contains(out.String(), "安装渠道: "+tc.want) {
				t.Fatalf("人读输出缺少安装渠道 %q:\n%s", tc.want, out.String())
			}

			out.Reset()
			app.Run([]string{"doctor", "--json"})
			var payload struct {
				InstallChannel string `json:"installChannel"`
			}
			if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
				t.Fatalf("--json 输出无法解析: %v\n%s", err, out.String())
			}
			if payload.InstallChannel != tc.want {
				t.Fatalf("installChannel = %q, want %q", payload.InstallChannel, tc.want)
			}
		})
	}
}
