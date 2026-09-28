package console

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestSubagentsEndpointAlwaysEmpty 锁住守护进程删除后的子代理契约：
// 自研 spawn 链路已移除，端点恒返回空集合而不是 5xx 或「守护进程未运行」。
//
// 前端按「拿到空数组就渲染空态」处理；一旦这里开始报错，看板会把
// 「没有实例」误画成「故障」。
func TestSubagentsEndpointAlwaysEmpty(t *testing.T) {
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	rec := httptest.NewRecorder()
	srv.handleSubagents(rec, httptest.NewRequest("GET", "/api/subagents", nil))

	if rec.Code != 200 {
		t.Fatalf("状态码应为 200，实际 %d", rec.Code)
	}
	var body struct {
		Subagents []json.RawMessage `json:"subagents"`
		Error     string            `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if len(body.Subagents) != 0 {
		t.Fatalf("子代理集合应恒为空，实际 %d 条", len(body.Subagents))
	}
	if body.Error != "" {
		t.Fatalf("不应携带 error 字段（没有可报告的故障），实际 %q", body.Error)
	}
}

// TestStatusSnapshotHasNoDaemon 字段守护进程删除后 /api/status 的载荷里
// 不得再出现 daemon 相关键——任何替代显示都是撒谎（需求规格 D3）。
func TestStatusSnapshotHasNoDaemonFields(t *testing.T) {
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	raw, err := json.Marshal(srv.collect())
	if err != nil {
		t.Fatalf("序列化快照失败: %v", err)
	}
	for _, banned := range []string{`"daemon"`, `"daemonUp"`, `"error"`} {
		if strings.Contains(string(raw), banned) {
			t.Fatalf("状态快照不应含 %s 字段: %s", banned, raw)
		}
	}
	// 磁盘直读是唯一路径：集合字段必须存在（哪怕是空数组），
	// 否则前端 `s.repos || []` 的兜底会掩盖后端契约的收缩。
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("解析快照失败: %v", err)
	}
	if _, ok := m["repos"]; !ok {
		t.Fatalf("状态快照缺少 repos 键: %s", raw)
	}
	if _, ok := m["snapshots"]; !ok {
		t.Fatalf("状态快照缺少 snapshots 键: %s", raw)
	}
}
