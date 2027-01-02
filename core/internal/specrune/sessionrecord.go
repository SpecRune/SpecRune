package specrune

// 逐会话权威记录（`.specrune/sessions/<id>.md`）的解析、渲染与寻址。
//
// 为什么独立成文件而不是继续追加共享 journal：并行会话/worktree 各写各的文件，
// 合并退化为「合并两个不同的文件集合」，不再有 index.md 的 last-writer-wins 与
// journal 的轮转上限（req:sessions-memory#session-record-authoritative）。读侧（timeline.go）只读记录、按时间
// 投影显示序号——序号不是存储值，稳定 ID 才是唯一寻址。
//
// 记录格式 = YAML 风格 frontmatter + 与 journal 同构的正文章节。复用段落名
// （Git Commits / Summary / Main Changes / Testing / Next Steps）让读侧的字段
// 抽取规则（timelineCommitRe 等）原样可用，只有 frontmatter 是新增解析。

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"specrune/internal/disk"
)

const (
	// sessionRecordSchema 是记录结构版本。格式不兼容变更时递增；读侧对未知
	// 版本仍尽力解析（键集不封死），不整体丢弃。
	sessionRecordSchema = 1

	// 记录状态：Completed = 会话已收尾且已提交；Pending = 记录已落盘但自动
	// 提交被挡住/失败（替代旧 journal 的「待完成标记」语义）。
	sessionRecordStatusCompleted = "Completed"
	sessionRecordStatusPending   = "Pending"

	// ID 布局：UTC 时间戳 + `-` + 随机十六进制位。文件名排序即时间序。
	sessionRecordIDLayout = "20060102T150405"
	sessionRecordIDHexLen = 4
)

// SessionRecord 是一条会话记录。
//
// 解析只填 frontmatter 与正文抽取字段（Summary 等正文原样字段留空）；写入用
// 全部字段。Commits 保留 OID + 主题，供渲染与时间线共用。
type SessionRecord struct {
	Schema    int
	ID        string
	Session   string
	Created   string // RFC3339（原样保留，展示与排序都从它派生）
	Developer string
	Platform  string
	Branch    string
	Task      string
	Status    string
	Title     string
	// IdempotencyKey 是调用方给的幂等键（可选）。它不在 req:sessions-memory#record-contract 的必需键集里，
	// 是保留既有 CLI 契约的附加元数据：非空才写。
	IdempotencyKey string
	// LegacySource 是旧 journal 迁移的来源键 `developer|fileNum|seq`（req:sessions-memory#journal-to-session-conversion）。
	// 只有迁移生成的记录携带，非空才写；幂等重入据此跳过已迁移条目。
	LegacySource string

	// RawBody 是迁移记录的原文正文：旧 journal 块逐字保留（含 `## Session N:`
	// 标题行）。非空时渲染直接写它，替代由结构化字段拼接的正文章节；普通
	// 写入路径恒为空。
	RawBody string

	Commits []CommitEvidence

	// NextStep 是解析出的「Next Steps 第一条」（与 TimelineEntry 同构）。
	NextStep string

	// 正文原样字段（仅写入侧使用；解析不产出）。
	Summary   string
	Changes   []string
	Content   string
	Tests     []string
	NextSteps []string
}

// SessionRecordsDir 返回全局会话记录目录 `.specrune/sessions`。
//
// 与 `SessionsDir`（运行时指针 `.specrune/.runtime/sessions`）同名末段但父目录
// 不同：记录是权威数据（进版本库），指针是可丢弃的运行态。
func SessionRecordsDir(repoRoot string) string {
	return filepath.Join(disk.WorkflowDir(repoRoot), disk.DirSessions)
}

// sessionRecordFiles 返回记录目录下全部 `*.md`，按文件名升序。
//
// 文件名是 UTC 时间戳，升序即时间序——不需要解析每个文件再排序。
func sessionRecordFiles(repoRoot string) []string {
	dir := SessionRecordsDir(repoRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, filepath.Join(dir, n))
	}
	return out
}

// parseSessionRecordFrontmatter 解析 frontmatter 头。
//
// 只认 `key: value` 的 YAML 子集：无嵌套、无引号语义。值里的第一个冒号属于
// 分隔符，其余原样保留（`created: 2026-...T15:30:45+08:00` 的时间自带冒号）。
// 未知键保留在 map 里（键集不封死），但不进入结构体。
func parseSessionRecordFrontmatter(lines []string) (map[string]string, int, bool) {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, 0, false
	}
	fields := map[string]string{}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return fields, i + 1, true
		}
		key, value, ok := strings.Cut(lines[i], ":")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	// 没有闭合的 `---`：不是合法记录。
	return nil, 0, false
}

// parseSessionRecord 从文件内容解析一条记录。
//
// 畸形记录（缺闭合 frontmatter、缺 id）返回 ok=false，调用方跳过该条而不是
// 整体失败——记录是可能被手改的用户数据。
func parseSessionRecord(raw string) (SessionRecord, bool) {
	lines := PyReadLines(raw)
	fields, bodyStart, ok := parseSessionRecordFrontmatter(lines)
	if !ok {
		return SessionRecord{}, false
	}
	rec := SessionRecord{
		ID:             fields["id"],
		Session:        fields["session"],
		Created:        fields["created"],
		Developer:      fields["developer"],
		Platform:       fields["platform"],
		Branch:         fields["branch"],
		Task:           fields["task"],
		Status:         fields["status"],
		Title:          fields["title"],
		IdempotencyKey: fields["idempotency_key"],
		LegacySource:   fields["legacy_source"],
	}
	if strings.TrimSpace(rec.ID) == "" {
		return SessionRecord{}, false
	}
	rec.Schema, _ = strconv.Atoi(fields["schema"])

	commits, bodyStatus, nextStep := timelineSections(lines[bodyStart:])
	for _, oid := range commits {
		rec.Commits = append(rec.Commits, CommitEvidence{OID: oid})
	}
	rec.NextStep = nextStep
	// 正文 Status 是回退：frontmatter 是记录状态的权威。
	if rec.Status == "" {
		rec.Status = bodyStatus
	}
	return rec, true
}

// frontmatterScalar 把值折成 frontmatter 的单行安全形态。
//
// parseSessionRecordFrontmatter 是**按行**解析的：值里一个换行，后面的内容
// 就越出字段区，被读成新的 `key: value`——标题带换行等于让用户数据注入结构化
// 字段（`title: a\nstatus: done` 会把 status 覆盖掉）。
//
// 取「折成空格」而不是 YAML 引号：往返可解析是唯一判据，而加引号要同步改解析侧
// 才敢保证往返；折换行不动解析侧，改动面小得多。标题语义里换行本无意义。
//
// 只处理换行这一条注入路径；`: ` 等 YAML 标量陷阱不在本次范围。
func frontmatterScalar(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// renderSessionRecord 渲染记录文件全文。
//
// 正文用与 journal 同构的段落名，让读侧的 `timelineSections` 原样复用；表格
// 表头用 `Commit`（journal 用 `Hash`），但数据行正则只认 `| \`oid\` |`，两者
// 都能解析。
func renderSessionRecord(rec SessionRecord) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "schema: %d\n", sessionRecordSchema)
	fmt.Fprintf(&b, "id: %s\n", rec.ID)
	fmt.Fprintf(&b, "session: %s\n", rec.Session)
	fmt.Fprintf(&b, "created: %s\n", rec.Created)
	fmt.Fprintf(&b, "developer: %s\n", rec.Developer)
	fmt.Fprintf(&b, "platform: %s\n", rec.Platform)
	fmt.Fprintf(&b, "branch: %s\n", rec.Branch)
	fmt.Fprintf(&b, "task: %s\n", rec.Task)
	fmt.Fprintf(&b, "status: %s\n", rec.Status)
	fmt.Fprintf(&b, "title: %s\n", frontmatterScalar(rec.Title))
	if rec.IdempotencyKey != "" {
		fmt.Fprintf(&b, "idempotency_key: %s\n", rec.IdempotencyKey)
	}
	if rec.LegacySource != "" {
		fmt.Fprintf(&b, "legacy_source: %s\n", rec.LegacySource)
	}
	b.WriteString("---\n")

	// 迁移记录：正文 = 旧 journal 块逐字原文（含 `## Session N:` 标题行），
	// 不做结构重排——「逐字保留」是用户裁定的保真底线（req:sessions-memory#journal-to-session-conversion）。段落解析
	// （timelineSections）只认 `###` 小节，标题行与头部字段行不影响抽取。
	if rec.RawBody != "" {
		b.WriteString("\n")
		b.WriteString(rec.RawBody)
		b.WriteString("\n")
		return b.String()
	}

	b.WriteString("\n### Git Commits\n\n")
	if len(rec.Commits) > 0 {
		b.WriteString("| Commit | Message |\n|--------|---------|\n")
		for _, e := range rec.Commits {
			b.WriteString("| `" + e.OID + "` | " + escapeMarkdownCell(e.Subject) + " |\n")
		}
	} else {
		b.WriteString("(No commits - planning session)\n")
	}

	b.WriteString("\n### Summary\n\n")
	b.WriteString(rec.Summary)
	b.WriteString(renderMainChanges(rec.Changes, rec.Content))
	b.WriteString(renderBulletSection("Testing", rec.Tests, "- "))
	b.WriteString(renderBulletSection("Next Steps", rec.NextSteps, "- "))
	b.WriteString("\n")
	return b.String()
}

// generateSessionRecordID 生成 `<UTC YYYYMMDDTHHMMSS>-<4hex>` 形式的稳定 ID。
//
// 写入前查重：同秒已有记录时换随机位重生成。4hex 只有 65536 种，同秒多次写入
// 的碰撞概率极低，但仍做有限次重试而非假设不碰撞。
func generateSessionRecordID(now time.Time, exists func(string) bool) string {
	base := now.UTC().Format(sessionRecordIDLayout)
	for range 64 {
		id := base + "-" + randomHex(sessionRecordIDHexLen)
		if exists == nil || !exists(id) {
			return id
		}
	}
	// 极端兜底：加长随机位，保证不再退化成同一 ID。
	return base + "-" + randomHex(16)
}

func randomHex(n int) string {
	buf := make([]byte, (n+1)/2)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand 失败极罕见；退化为纳秒时间，唯一性尽力而为而非阻塞写入。
		return fmt.Sprintf("%0*x", n, time.Now().UnixNano()%1_000_000_000)[:n]
	}
	return hex.EncodeToString(buf)[:n]
}

// findSessionRecordBySession 查找携带相同 `session` 标识**且 status 为 Pending**的记录，
// 供重试覆盖；多条时取最新。
//
// 只认 Pending：它是「记录已落盘但自动提交被挡住/失败」的在途状态，重跑同 session
// 覆盖它并重试提交才是收敛的目的（req:sessions-memory#record-write-flow-retry）。
// 同 session 的 Completed 记录是一条已完成的记录，不是重试——同一进程先后收尾两个
// 任务时若命中它，上一条记录会被整篇盖掉、静默丢失。
//
// session 为空时不做匹配（无收敛键）：每次都是新记录。命中返回路径与解析结果。
func findSessionRecordBySession(repoRoot, session string) (string, SessionRecord, bool) {
	if strings.TrimSpace(session) == "" {
		return "", SessionRecord{}, false
	}
	var bestPath string
	var best SessionRecord
	for _, path := range sessionRecordFiles(repoRoot) {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		rec, ok := parseSessionRecord(string(raw))
		if !ok || rec.Session != session || rec.Status != sessionRecordStatusPending {
			continue
		}
		if bestPath == "" || sessionRecordOlder(bestPath, best, path, rec) {
			bestPath, best = path, rec
		}
	}
	return bestPath, best, bestPath != ""
}

// sessionRecordOlder 报告记录 a 是否比 b 更旧。
//
// 判据与读侧 timelineItemLess 对齐，免得「最新」在写侧和投影序里各算各的：
// created 都能解析就比时刻，只有一边能解析时无 created 者视为更旧；相同时比文件名
// （读侧平局键是 rec.ID，这里按 PRD 用文件名——规范的 <id>.md 下两者等价）。
func sessionRecordOlder(pathA string, a SessionRecord, pathB string, b SessionRecord) bool {
	ta, okA := parseSessionRecordTime(a.Created)
	tb, okB := parseSessionRecordTime(b.Created)
	switch {
	case okA && okB:
		if !ta.Equal(tb) {
			return ta.Before(tb)
		}
	case okA != okB:
		return !okA
	}
	return filepath.Base(pathA) < filepath.Base(pathB)
}

// sessionRecordIdentity 返回记录的 `session` 标识（宿主会话标识）。
//
// 优先显式 ContextKey，其次 `SPECRUNE_CONTEXT_ID` 环境。仍为空即无身份——记录
// 照常写，只是没有重试收敛键（每次都是新记录）。
func sessionRecordIdentity(contextKey string) string {
	if v := strings.TrimSpace(contextKey); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv(disk.EnvContextID))
}

// commitOIDs 把提交证据压成 OID 列表（时间线只展示 OID）。
func commitOIDs(evidence []CommitEvidence) []string {
	if len(evidence) == 0 {
		return nil
	}
	out := make([]string, 0, len(evidence))
	for _, e := range evidence {
		out = append(out, e.OID)
	}
	return out
}

// sessionRecordDate 从 `created` 派生展示用日期（YYYY-MM-DD）。
func sessionRecordDate(created string) string {
	if t, ok := parseSessionRecordTime(created); ok {
		return t.Format("2006-01-02")
	}
	if len(created) >= 10 {
		return created[:10]
	}
	return created
}

// parseSessionRecordTime 解析 `created`。失败返回 ok=false（排序时回退）。
func parseSessionRecordTime(created string) (time.Time, bool) {
	created = strings.TrimSpace(created)
	if created == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, created); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
