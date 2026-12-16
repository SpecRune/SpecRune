package mem

// 测试用的 SQLite 夹具：不再用 Go 侧 sqlite 驱动建库，改由 node:sqlite 建库/写入。
// 所有依赖真实 SQLite 的测试都经 requireSQLiteNode：没有可用 Node 时明确 skip，
// 不把「没跑」伪装成通过。

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func requireSQLiteNode(t *testing.T) string {
	t.Helper()
	status := sqliteNodeProbe()
	if status.err != nil {
		t.Skipf("SQLite tests require Node.js 22.13+ with node:sqlite: %v", status.err)
	}
	return status.path
}

func writeSQLitePayload(t *testing.T, path string, statements []string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"path": path, "statements": statements})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	payloadPath := filepath.Join(t.TempDir(), "sqlite-payload.json")
	if err := os.WriteFile(payloadPath, payload, 0o600); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	return payloadPath
}

const sqliteSetupScript = `
const { DatabaseSync } = require('node:sqlite');
const fs = require('node:fs');
const payload = JSON.parse(fs.readFileSync(process.argv[1], 'utf8'));
const db = new DatabaseSync(payload.path);
try {
  for (const stmt of payload.statements) db.exec(stmt);
} finally {
  db.close();
}
`

// createSQLiteDB 在 path 上新建（或向已有库执行）SQLite 语句。
func createSQLiteDB(t *testing.T, path string, statements ...string) {
	t.Helper()
	node := requireSQLiteNode(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	payloadPath := writeSQLitePayload(t, path, statements)
	cmd := exec.Command(node, "-e", sqliteSetupScript, payloadPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("create sqlite db %s: %v: %s", path, err, strings.TrimSpace(string(out)))
	}
}

func execSQLite(t *testing.T, path string, statements ...string) {
	t.Helper()
	createSQLiteDB(t, path, statements...)
}

const sqliteWriterScript = `
const { DatabaseSync } = require('node:sqlite');
const fs = require('node:fs');
const payload = JSON.parse(fs.readFileSync(process.argv[1], 'utf8'));
const db = new DatabaseSync(payload.path);
for (const stmt of payload.statements) db.exec(stmt);
process.stdout.write('ready\n');
process.stdin.resume();
process.stdin.on('end', () => {
  db.close();
  process.exit(0);
});
`

// startSQLiteWriter 保持一个写连接打开（供 WAL 未 checkpoint 等场景），直到
// 测试结束关闭 stdin 才退出。
func startSQLiteWriter(t *testing.T, path string, statements ...string) func() {
	t.Helper()
	node := requireSQLiteNode(t)
	payloadPath := writeSQLitePayload(t, path, statements)
	cmd := exec.Command(node, "-e", sqliteWriterScript, payloadPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("writer stdin: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("writer stdout: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sqlite writer: %v", err)
	}
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("sqlite writer did not become ready: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	if strings.TrimSpace(line) != "ready" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("sqlite writer unexpected output: %q (%s)", line, strings.TrimSpace(stderr.String()))
	}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			_ = stdin.Close()
			_ = cmd.Wait()
		})
	}
	t.Cleanup(stop)
	return stop
}
