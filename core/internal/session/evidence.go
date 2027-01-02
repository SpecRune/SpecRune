package session

import (
	"strings"
	"time"

	"specrune/internal/disk"
)

// EvidenceCard 是 research 报告头部的登记表（req:cli-commands#option-registration-background）。解析不求全：
// 只取 doctor 要校验的键，卡内多余键原样忽略。
type EvidenceCard struct {
	Has      bool // 文件带闭合的 frontmatter
	Status   string
	Revision string
	Paths    []string // sources[].path
	BadEntry bool     // sources 列表项存在但没有 path 键
}

// ParseEvidenceCard 手写解析，不引 YAML 依赖：卡的键集固定
// （status/sources/revision/auto），行级解析足够；YAML 的富语法不在
// 卡的契约里，出现在卡里反而是坏格式的信号——按键行匹配自然忽略。
func ParseEvidenceCard(content string) EvidenceCard {
	var card EvidenceCard
	// 文件开头的 U+FEFF 会挡住精确前缀 `---\n`，把带 BOM 的合法卡判成
	// 「无卡」，随后 prependEvidenceCard 再补一张 → 重复卡。前缀判定前先剥掉
	// 开头这一个 BOM，其余解析一字不动。CRLF 无需处理：行比较用的 TrimSpace
	// 已经吃掉 `\r`（req:codex-host#codex-scope-assets）。
	content = strings.TrimPrefix(content, "\uFEFF")
	if !strings.HasPrefix(content, "---\n") {
		return card
	}
	lines := strings.Split(content[len("---\n"):], "\n")
	end := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		// 未闭合的 --- 不是卡：正文照旧，按无卡处理而不是误报坏卡。
		return card
	}
	card.Has = true
	inSources := false
	for _, ln := range lines[:end] {
		trimmed := strings.TrimSpace(ln)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "status:"):
			card.Status = cardValue(trimmed, "status:")
			inSources = false
		case strings.HasPrefix(trimmed, "revision:"):
			card.Revision = cardValue(trimmed, "revision:")
			inSources = false
		case strings.HasPrefix(trimmed, "auto:"):
			inSources = false
		case strings.HasPrefix(trimmed, "sources:"):
			inSources = true
		case inSources && strings.HasPrefix(trimmed, "- "):
			if strings.HasPrefix(trimmed, "- path:") {
				card.Paths = append(card.Paths, cardValue(trimmed, "- path:"))
			} else {
				card.BadEntry = true
			}
		}
	}
	return card
}

// cardValue 取「key: value」的 value，剥行内注释。
func cardValue(line, key string) string {
	v := strings.TrimSpace(strings.TrimPrefix(line, key))
	if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return v
}

// HeadRevision 取当前 HEAD 的完整 rev；非 git 目录或 rev-parse 失败返回空串。
// 空串是「检测无从谈起」的信号：doctor 补卡降级记时间戳，编译期过期标注
// （req:sessions-memory#worktree-path-behavior）直接跳过——两个消费方都 fail-soft，绝不把环境问题当成过期。
func HeadRevision(repoRoot string) string {
	if code, out, _ := disk.RunGit([]string{"rev-parse", "HEAD"}, repoRoot); code == 0 {
		return strings.TrimSpace(out)
	}
	return ""
}

// DoctorRevision 补卡时的版本锚。锚的是补卡时刻的 HEAD——补卡发生在
// 现在，报告没有更早的锚可考；非 git 目录 fail-soft 记时间戳（req:cli-commands#option-registration-background 注）。
func DoctorRevision(repoRoot string) string {
	if rev := HeadRevision(repoRoot); rev != "" {
		return rev
	}
	return time.Now().UTC().Format(time.RFC3339)
}
