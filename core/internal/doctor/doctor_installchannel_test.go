package doctor

import (
	"testing"

	"specrune/internal/install"
)

// doctor_installchannel_test.go 锁死 doctor 的安装渠道字段随环境信号变化
// （req:npm/npm-distribution#launcher-contract）：两条取值路径都要覆盖，
// 只测其中一条时，另一条写死也照样绿。

func TestDoctorReportsInstallChannel(t *testing.T) {
	root := newDoctorRepo(t)

	t.Setenv(install.LauncherEnv, "npm")
	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if res.InstallChannel != install.InstallChannelNPM {
		t.Fatalf("InstallChannel = %q, want %q", res.InstallChannel, install.InstallChannelNPM)
	}

	t.Setenv(install.LauncherEnv, "")
	res, err = Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if res.InstallChannel != install.InstallChannelStandalone {
		t.Fatalf("InstallChannel = %q, want %q", res.InstallChannel, install.InstallChannelStandalone)
	}
}
