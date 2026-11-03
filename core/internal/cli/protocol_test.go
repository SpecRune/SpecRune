package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestDoctorJSONReportsProtocol 锁住 `doctor --json` 的协议版本与产品版本字段。
//
// 用字面量 1 而不是 specrune.ProtocolVersion：协议冻结后当前版本就是 1，
// 常量被误改时这条用例必须变红，否则插件会在不知情的情况下看到新版本号。
// 产品版本是诊断字段，插件不依赖它；这里只锁「字段存在」。
func TestDoctorJSONReportsProtocol(t *testing.T) {
	_, app := initProject(t)
	app.Version = "v-test"
	var out, stderr strings.Builder
	app.Stdout = &out
	app.Stderr = &stderr

	if code := app.Run([]string{"doctor", "--json"}); code != 0 {
		t.Fatalf("doctor --json 退出码 = %d，stderr=%s", code, stderr.String())
	}
	var payload struct {
		Protocol int    `json:"protocol"`
		Version  string `json:"version"`
	}
	if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
		t.Fatalf("doctor --json 输出无法解析: %v\n%s", err, out.String())
	}
	if payload.Protocol != 1 {
		t.Fatalf("protocol = %d, want 1", payload.Protocol)
	}
	if payload.Version != "v-test" {
		t.Fatalf("version = %q, want v-test", payload.Version)
	}
}
