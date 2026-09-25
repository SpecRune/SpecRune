//go:build linux

package platform

import (
	"strings"
	"testing"
)

// BuildAutostartUnit 的内容错了要到下次登录才暴露，写盘之前先在这里拦住。
func TestBuildAutostartUnit(t *testing.T) {
	got := BuildAutostartUnit("/usr/local/bin/specrune")
	for _, want := range []string{
		"[Unit]",
		"Description=SpecRune daemon",
		`ExecStart="/usr/local/bin/specrune" daemon run`,
		"Restart=on-failure",
		"[Install]",
		"WantedBy=default.target",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("unit 缺 %q:\n%s", want, got)
		}
	}
	// ExecStart 的路径必须带引号：安装路径含空格时 systemd 会把它拆成
	// 多个 argv，daemon run 就变成了 daemon 的一个参数。
	if !strings.Contains(got, `ExecStart="`) {
		t.Fatalf("ExecStart 路径必须加引号:\n%s", got)
	}
}

func TestAutostartUnitFileName(t *testing.T) {
	if AutostartUnitFileName != "specrune.service" {
		t.Fatalf("AutostartUnitFileName = %q", AutostartUnitFileName)
	}
}
