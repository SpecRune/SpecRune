package mem

// Node 桥接客户端：把 SQLite 引擎从 Go 二进制里移出去，改由 node:sqlite 执行。
// 只做引擎绑定（打开/探测/列表表/流式扫描），schema 与解析仍留在 Go。

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	jsontext "encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed sqlite_bridge.mjs
var sqliteBridgeScript []byte

// 桥接子进程按查询同步往返，单次等待上限只用于「Node 卡死」时避免 CLI 挂住。
const (
	sqliteNodeProbeTimeout = 5 * time.Second
	sqliteBridgeCloseWait  = 2 * time.Second
)

type sqliteNodeStatus struct {
	path string
	err  error
}

// sqliteNodeUnavailableError 与 SQLite 文件本身的问题区分开：调用方要提示
// 「装/换 Node」而不是「库读不了」。测试可通过替换 sqliteNodeProbe 模拟不可用。
type sqliteNodeUnavailableError struct {
	reason string
}

func (e *sqliteNodeUnavailableError) Error() string { return e.reason }

// AsSQLiteNodeUnavailable 报告 err 是否是 Node 不可用导致的降级。
func AsSQLiteNodeUnavailable(err error) bool {
	_, ok := errors.AsType[*sqliteNodeUnavailableError](err)
	return ok
}

// sqliteNodeProbe 在进程内探测一次并缓存结果。
var sqliteNodeProbe = sync.OnceValue(detectSQLiteNode)

func detectSQLiteNode() sqliteNodeStatus {
	path, err := exec.LookPath("node")
	if err != nil {
		return sqliteNodeStatus{err: &sqliteNodeUnavailableError{
			reason: "node not found on PATH",
		}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), sqliteNodeProbeTimeout)
	defer cancel()
	probe := "const {DatabaseSync}=require('node:sqlite');" +
		"const s=new DatabaseSync(':memory:').prepare('select 1');" +
		"if(typeof s.iterate!=='function'||typeof s.setReadBigInts!=='function')process.exit(2)"
	cmd := exec.CommandContext(ctx, path, "-e", probe)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return sqliteNodeStatus{err: &sqliteNodeUnavailableError{
			reason: fmt.Sprintf("node at %s cannot load node:sqlite: %v: %s",
				path, err, strings.TrimSpace(string(out))),
		}}
	}
	return sqliteNodeStatus{path: path}
}

// sqliteBridgeError 把 Node 的 SQLite 结果码带回 Go 的既有分类器。
type sqliteBridgeError struct {
	code    int
	errstr  string
	message string
}

func (e *sqliteBridgeError) Error() string {
	switch {
	case e.errstr != "" && e.message != "" && e.errstr != e.message:
		return e.errstr + ": " + e.message
	case e.message != "":
		return e.message
	case e.errstr != "":
		return e.errstr
	default:
		return "sqlite bridge error"
	}
}

// Code 让 primaryCodeOf 能取到 SQLite 主结果码。
func (e *sqliteBridgeError) Code() int { return e.code }

type bridgeRequest struct {
	Op        string `json:"op"`
	Path      string `json:"path,omitempty"`
	ReadWrite bool   `json:"readWrite,omitempty"`
	Table     string `json:"table,omitempty"`
}

type bridgeTable struct {
	Name     string `json:"name"`
	RootPage int    `json:"rootpage"`
	SQL      string `json:"sql"`
}

type bridgeResponse struct {
	OK      bool           `json:"ok"`
	ErrCode int            `json:"errcode"`
	Errstr  string         `json:"errstr"`
	Message string         `json:"message"`
	Tables  []bridgeTable  `json:"tables"`
	Row     map[string]any `json:"row"`
	Done    bool           `json:"done"`
}

func (r bridgeResponse) err() error {
	if r.OK {
		return nil
	}
	return &sqliteBridgeError{code: r.ErrCode, errstr: r.Errstr, message: r.Message}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type sqliteBridge struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	dec    *jsontext.Decoder
	stderr lockedBuffer
	tmpDir string
	closed bool
}

func startSQLiteBridge(dbPath string, readWrite bool) (*sqliteBridge, error) {
	status := sqliteNodeProbe()
	if status.err != nil {
		return nil, status.err
	}
	dir, err := os.MkdirTemp("", "specrune-mem-node-")
	if err != nil {
		return nil, err
	}
	cleanupDir := func() { _ = os.RemoveAll(dir) }
	scriptPath := filepath.Join(dir, "sqlite_bridge.mjs")
	if err := os.WriteFile(scriptPath, sqliteBridgeScript, 0o600); err != nil {
		cleanupDir()
		return nil, err
	}

	cmd := exec.Command(status.path, scriptPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cleanupDir()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cleanupDir()
		return nil, err
	}
	b := &sqliteBridge{cmd: cmd, stdin: stdin, tmpDir: dir}
	cmd.Stderr = &b.stderr
	if err := cmd.Start(); err != nil {
		cleanupDir()
		return nil, err
	}
	b.dec = jsontext.NewDecoder(stdout)

	if _, err := b.call(bridgeRequest{Op: "open", Path: dbPath, ReadWrite: readWrite}); err != nil {
		_ = b.Close()
		return nil, err
	}
	return b, nil
}

func (b *sqliteBridge) writeRequest(req bridgeRequest) error {
	data, err := jsonv2.Marshal(req)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = b.stdin.Write(data)
	return err
}

func (b *sqliteBridge) readResponse() (bridgeResponse, error) {
	var resp bridgeResponse
	if err := jsonv2.UnmarshalDecode(b.dec, &resp); err != nil {
		detail := strings.TrimSpace(b.stderr.String())
		if detail != "" {
			return bridgeResponse{}, fmt.Errorf("sqlite bridge: %w (%s)", err, detail)
		}
		return bridgeResponse{}, fmt.Errorf("sqlite bridge: %w", err)
	}
	return resp, nil
}

func (b *sqliteBridge) call(req bridgeRequest) (bridgeResponse, error) {
	if err := b.writeRequest(req); err != nil {
		return bridgeResponse{}, err
	}
	resp, err := b.readResponse()
	if err != nil {
		return bridgeResponse{}, err
	}
	if err := resp.err(); err != nil {
		return bridgeResponse{}, err
	}
	return resp, nil
}

func (b *sqliteBridge) probe() error {
	_, err := b.call(bridgeRequest{Op: "probe"})
	return err
}

func (b *sqliteBridge) listTables() ([]SQLiteTableInfo, error) {
	resp, err := b.call(bridgeRequest{Op: "tables"})
	if err != nil {
		return nil, err
	}
	out := make([]SQLiteTableInfo, 0, len(resp.Tables))
	for _, t := range resp.Tables {
		out = append(out, SQLiteTableInfo{Name: t.Name, RootPgno: t.RootPage, SQL: t.SQL})
	}
	return out, nil
}

func (b *sqliteBridge) scanTable(tableName string, visit func(SQLiteRow)) error {
	if err := b.writeRequest(bridgeRequest{Op: "scan", Table: tableName}); err != nil {
		return err
	}
	for {
		resp, err := b.readResponse()
		if err != nil {
			return err
		}
		if err := resp.err(); err != nil {
			return err
		}
		if resp.Done {
			return nil
		}
		if resp.Row == nil {
			continue
		}
		row, err := decodeBridgeRow(resp.Row)
		if err != nil {
			return err
		}
		if visit != nil {
			visit(row)
		}
	}
}

func decodeBridgeRow(raw map[string]any) (SQLiteRow, error) {
	row := make(SQLiteRow, len(raw))
	for key, value := range raw {
		if marker, ok := value.(map[string]any); ok && len(marker) == 1 {
			if b64, ok := marker["$blob"].(string); ok {
				decoded, err := base64.StdEncoding.DecodeString(b64)
				if err != nil {
					return nil, fmt.Errorf("sqlite bridge: invalid blob value in column %s: %w", key, err)
				}
				row[key] = decoded
				continue
			}
			if text, ok := marker["$float"].(string); ok {
				if f, err := parseBridgeFloat(text); err == nil {
					row[key] = f
					continue
				}
			}
		}
		row[key] = value
	}
	return row, nil
}

func parseBridgeFloat(text string) (float64, error) {
	switch text {
	case "Infinity", "+Infinity":
		return math.Inf(1), nil
	case "-Infinity":
		return math.Inf(-1), nil
	case "NaN":
		return math.NaN(), nil
	}
	return strconv.ParseFloat(text, 64)
}

func (b *sqliteBridge) Close() error {
	if b == nil || b.closed {
		return nil
	}
	b.closed = true
	if b.stdin != nil {
		_ = b.writeRequest(bridgeRequest{Op: "close"})
		_ = b.stdin.Close()
	}
	var waitErr error
	if b.cmd != nil && b.cmd.Process != nil {
		done := make(chan error, 1)
		go func() { done <- b.cmd.Wait() }()
		select {
		case waitErr = <-done:
		case <-time.After(sqliteBridgeCloseWait):
			_ = b.cmd.Process.Kill()
			waitErr = <-done
		}
	}
	if b.tmpDir != "" {
		_ = os.RemoveAll(b.tmpDir)
	}
	return waitErr
}
