package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// TestDoctorJSONReportsProtocol 锁住 `doctor --json` 的协议版本与产品版本字段。
//
// 用字面量 1 而不是 disk.ProtocolVersion：协议冻结后当前版本就是 1，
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

// TestProtocolContractDocument 锁住插件契约文档与 ProtocolVersion 的一致性。
//
// 失效模式：只改常量不改文档（或反过来）时，插件拿到的版本号与文档承诺的
// 命令面/帧字段对不上，而两条路径都不会报错。版本号从常量派生，任何一侧
// 单独漂移都会让这里的字面量比对变红。
func TestProtocolContractDocument(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件路径")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	raw, err := os.ReadFile(filepath.Join(root, ".specrune", "spec", "guides", "agent-plugin-contract.md"))
	if err != nil {
		t.Fatalf("读取插件契约文档失败: %v", err)
	}
	doc := string(raw)

	for _, want := range []string{
		fmt.Sprintf("协议版本：`%d`", disk.ProtocolVersion),
		fmt.Sprintf("（protocol %d）", disk.ProtocolVersion),
		"跨 major 冻结",
		"删字段、改字段语义、改错误语义",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("契约文档缺少 %q", want)
		}
	}

	// 插件实际调用的命令面。少一条就说明契约文档不再覆盖插件依赖。
	for _, command := range []string{
		"specrune hook-serve",
		"specrune inject",
		"specrune context",
		"specrune context compile",
		"specrune dispatch",
		"specrune task",
		"specrune session",
		"specrune mem",
		"specrune specs",
		"specrune doctor --json",
	} {
		if !strings.Contains(doc, "`"+command+"`") {
			t.Errorf("契约文档缺少命令 %q", command)
		}
	}

	// 帧响应字段只在这一节里核对：删掉一行字段说明同样要让守卫变红。
	section := sectionBetweenStrict(t, doc, "## `hook-serve` 帧协议", "## 兼容规则")
	for _, field := range []string{"`id`", "`protocol`", "`text`", "`stable` / `volatile`", "`block`", "`skipped`", "`status`", "`error`"} {
		if !strings.Contains(section, field) {
			t.Errorf("帧协议一节缺少响应字段 %q", field)
		}
	}

	// doctor 的稳定字段同样是插件解析面：文档漏写 `version` 时插件按契约
	// 取不到产品版本，而代码测试仍会全绿。
	doctorFields := sectionBetweenStrict(t, doc, "`doctor --json` 的稳定字段：", "。")
	for _, field := range []string{"`ok`", "`protocol`", "`version`", "`installChannel`", "`errors`", "`warnings`", "`fixed`", "`promptSurface`"} {
		if !strings.Contains(doctorFields, field) {
			t.Errorf("doctor 稳定字段缺少 %q", field)
		}
	}
}

// sectionBetweenStrict 取两个标记之间的正文；标记缺失直接判失败，避免空串让断言恒真。
func sectionBetweenStrict(t *testing.T, doc, start, end string) string {
	t.Helper()
	from := strings.Index(doc, start)
	if from < 0 {
		t.Fatalf("契约文档缺少标记 %q", start)
	}
	to := strings.Index(doc[from:], end)
	if to < 0 {
		t.Fatalf("契约文档缺少标记 %q", end)
	}
	return doc[from : from+to]
}
