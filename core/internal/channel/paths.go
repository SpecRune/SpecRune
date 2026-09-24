// Package channel 实现 channel 子系统：让同一个项目里的多个 Agent 会话
// 通过一份只追加的事件日志互相看见、互相派活。
//
// 存储布局与上游一致（这是与其他实现共存的硬约束，不是内部细节）：
//
//	$TRELLIS_CHANNEL_ROOT/<project-key>/<channel>/events.jsonl
//	$TRELLIS_CHANNEL_ROOT/<project-key>/<channel>/<channel>.lock
//	$TRELLIS_CHANNEL_ROOT/<project-key>/<channel>/.seq
//
// root 默认 ~/.trellis/channels。`<project-key>` 由 cwd 派生，规则与
// Claude Code 的 ~/.claude/projects/<sanitized-cwd>/ 相同——已经熟悉那套
// 布局的人不需要重新建立心象，而「一个项目一个桶」正是我们想要的心智
// 模型：不同仓库的 channel 互不串味。
package channel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// GlobalProjectKey 是全局作用域使用的保留桶名。以下划线开头的桶名由本包
// 保留，不会被 legacy 迁移搬走。
const GlobalProjectKey = "_global"

// 环境变量名与上游保持一致。它们不是「我们自己的配置」而是**协议**：
// supervisor 派生子进程时靠 TRELLIS_CHANNEL_PROJECT 把桶固定下来，避免
// 子进程因为工作目录不同而落到另一个桶里。
const (
	envChannelRoot    = "TRELLIS_CHANNEL_ROOT"
	envChannelProject = "TRELLIS_CHANNEL_PROJECT"
)

// EnvChannelProject 是派生 supervisor 时用来固定项目桶的环境变量名。
//
// 导出是因为 fork 的那一侧（CLI 的 spawn）必须显式把它塞进子进程环境——
// supervisor 自己的工作目录可能落在任何地方，靠 cwd 推桶会推错。
const EnvChannelProject = envChannelProject

// bucketMarker 标记一个目录是「项目桶」。有了它，目录里出现 events.jsonl
// 就不会被误判成 legacy 平铺 channel。
const bucketMarker = ".bucket"

// ChannelRoot 返回 channel 存储的根目录。
func ChannelRoot() string {
	if env := os.Getenv(envChannelRoot); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".trellis", "channels")
	}
	return filepath.Join(home, ".trellis", "channels")
}

var (
	pathSepRe    = regexp.MustCompile(`[\\/_]`)
	pathUnsafeRe = regexp.MustCompile(`[^A-Za-z0-9.-]`)
)

// ProjectKey 把绝对路径压成一个桶名。
//
// 先按 Claude Code 的规则把 / _ \ 换成 -（前导的 - 保留，这样一眼就能
// 认出项目桶），再把剩下的不可移植字符（空格、CJK、#、: 等）也换成 -，
// 保证桶名可跨 shell / CI 使用。这个变换不可逆，不同 cwd 可能撞桶，但
// 实际概率可以忽略——Claude Code 接受了同样的取舍。
func ProjectKey(cwd string) string {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		abs = cwd
	}
	return pathUnsafeRe.ReplaceAllString(pathSepRe.ReplaceAllString(abs, "-"), "-")
}

// CurrentProjectKey 返回本次调用所属的桶：优先读环境变量（supervisor
// 派生时设置），否则由 cwd 派生。
func CurrentProjectKey() string {
	if env := os.Getenv(envChannelProject); env != "" {
		return env
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ProjectKey(".")
	}
	return ProjectKey(cwd)
}

// ProjectDir 返回某个项目桶的目录。
func ProjectDir(project string) string {
	return filepath.Join(ChannelRoot(), project)
}

// safeSegmentRe 是可以用作路径段的字符集。
var safeSegmentRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// IsSafeName 判断一个 channel / worker 名能否直接当路径段用。
//
// 发现类扫描用它来跳过历史上建出来的非法目录（含空格、CJK 的）：它们
// 永远不可能是合法 channel，而让 AssertSafeName 在扫描中途报错会把整个
// 扫描打断。
func IsSafeName(name string) bool {
	return name != "." && name != ".." && safeSegmentRe.MatchString(name)
}

// AssertSafeName 拒绝会跑出桶外的名字。
//
// channel / worker 名会变成一个路径段；没有这道闸，`../../x` 这种名字能
// 让 filepath.Join 解析到存储目录之外，随后一次递归删除就会删掉任意目录。
func AssertSafeName(name, kind string) error {
	if kind == "" {
		kind = "channel"
	}
	if !IsSafeName(name) {
		return unsafeNameErr(kind, name)
	}
	return nil
}

// ChannelDir 返回 channel 在自己的项目桶里的目录。
func ChannelDir(name, project string) (string, error) {
	if err := AssertSafeName(name, "channel"); err != nil {
		return "", err
	}
	if project == "" {
		project = CurrentProjectKey()
	}
	return filepath.Join(ProjectDir(project), name), nil
}

// EventsPath 返回 channel 的事件日志路径。
func EventsPath(name, project string) (string, error) {
	dir, err := ChannelDir(name, project)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "events.jsonl"), nil
}

// LockPath 返回 channel 的写锁路径。
func LockPath(name, project string) (string, error) {
	dir, err := ChannelDir(name, project)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name+".lock"), nil
}

// SeqSidecarPath 返回 seq 侧车文件路径。
//
// 侧车是纯优化：它让 appendEvent 不必每次 tail 整个 JSONL。它坏掉、丢失
// 或与实际内容不一致都能自动修好，因为 JSONL 本身才是真相。
func SeqSidecarPath(name, project string) (string, error) {
	dir, err := ChannelDir(name, project)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".seq"), nil
}

// WorkerFile 返回 worker 的附属文件（stdout / stderr / manifest 等）路径。
func WorkerFile(name, worker, suffix, project string) (string, error) {
	dir, err := ChannelDir(name, project)
	if err != nil {
		return "", err
	}
	if err := AssertSafeName(worker, "worker"); err != nil {
		return "", err
	}
	return filepath.Join(dir, worker+"."+suffix), nil
}

// WorkerLockPath 返回 worker 的派发锁路径。
func WorkerLockPath(name, worker, project string) (string, error) {
	dir, err := ChannelDir(name, project)
	if err != nil {
		return "", err
	}
	if err := AssertSafeName(worker, "worker"); err != nil {
		return "", err
	}
	return filepath.Join(dir, worker+".spawnlock"), nil
}

// MigrateLegacyChannels 把 <root>/<name>/ 这种平铺布局的旧 channel 搬进
// _legacy/ 桶，好让新的项目桶布局能占用顶层目录。
//
// 幂等，可以重复调用。判定一次目录是 legacy channel 的条件：没有 .bucket
// 标记，且直接包含 events.jsonl。_legacy / _default 是保留桶，永不搬动。
func MigrateLegacyChannels() {
	root := ChannelRoot()
	if !isDir(root) {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	legacy := filepath.Join(root, "_legacy")
	moved := 0
	for _, entry := range entries {
		name := entry.Name()
		if name == "_legacy" || name == "_default" {
			continue
		}
		dir := filepath.Join(root, name)
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		if fileExists(filepath.Join(dir, bucketMarker)) {
			continue
		}
		if !fileExists(filepath.Join(dir, "events.jsonl")) {
			continue
		}
		if err := os.MkdirAll(legacy, 0o755); err != nil {
			continue
		}
		if err := os.Rename(dir, filepath.Join(legacy, name)); err != nil {
			Logf("[channel migrate] failed to move %s to _legacy/: %v\n", name, err)
			continue
		}
		moved++
	}
	if moved > 0 {
		if err := os.MkdirAll(legacy, 0o755); err == nil {
			_ = writeFileIfAbsent(filepath.Join(legacy, bucketMarker), "")
		}
		Logf("[channel migrate] moved %d legacy channel(s) to %s\n", moved, legacy)
	}
}

// EnsureBucketMarker 给一个目录打上「这是项目桶」的标记，让迁移器跳过它。
func EnsureBucketMarker(project string) error {
	dir := ProjectDir(project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeFileIfAbsent(filepath.Join(dir, bucketMarker), "")
}

// ListProjects 枚举磁盘上现有的项目桶（不含 legacy）。
func ListProjects() []string {
	root := ChannelRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		dir := filepath.Join(root, name)
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		if fileExists(filepath.Join(dir, bucketMarker)) ||
			name == "_legacy" || name == "_default" || name == GlobalProjectKey {
			out = append(out, name)
		}
	}
	return out
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// writeFileIfAbsent 只在文件不存在时写。用于打标记——已存在的内容不该被
// 覆盖（哪怕它是空的，重写也毫无收益）。
func writeFileIfAbsent(path, content string) error {
	if _, err := os.Lstat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// -----------------------------------------------------------------------------
// 诊断输出
// -----------------------------------------------------------------------------

// logWriter 是诊断输出的去处。默认 stderr：结果走 stdout 供管道消费，
// 诊断走 stderr，这条分界必须守住，否则 `channel messages --json | jq`
// 会被迁移日志污染。
var logWriter io.Writer = os.Stderr

// SetLogWriter 替换诊断输出的去处。传 nil 表示丢弃。
func SetLogWriter(w io.Writer) {
	if w == nil {
		logWriter = io.Discard
		return
	}
	logWriter = w
}

// Logf 写一条诊断信息。
func Logf(format string, args ...any) {
	if logWriter == nil {
		return
	}
	fmt.Fprintf(logWriter, format, args...)
}

// ErrChannelNotFound 表示按名字找不到 channel。
var ErrChannelNotFound = errors.New("channel not found")

// ErrUnsafeName 是名字合法性错误的哨兵，便于调用方区分「名字非法」与
// 「路径不存在」——两者对用户的补救动作完全不同。
var ErrUnsafeName = errors.New("unsafe name")

func unsafeNameErr(kind, name string) error {
	// 用 JSON 的字符串写法（带引号）呈现名字，与上游一致：非法名字里常常
	// 有空白或控制字符，不加引号的话错误信息本身会被它搅乱。
	quoted, err := json.Marshal(name)
	if err != nil {
		quoted = []byte(`"` + name + `"`)
	}
	return fmt.Errorf(
		"%w: Invalid %s name: %s. Names may only contain letters, digits, '.', '_' and '-'.",
		ErrUnsafeName, kind, quoted)
}
