package channel

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"specrune/internal/jscompat"
)

// =============================================================================
// prune
// =============================================================================

// PruneOptions 是筛选要清理的 channel 的条件。
//
// 四个模式选项（All / Empty / Ephemeral / IdleMs）**互斥**。这不是洁癖：
// 上游的判定是一条 if / else-if 链，同时给两个条件时后一个会被静默忽略，
// 用户会以为两个筛选都生效了。宁可报错也不要静默丢弃。
type PruneOptions struct {
	// Scope 为空表示扫全部项目桶。
	Scope Scope
	// All 选中所有（除了活着的与 Keep 里的）。
	All bool
	// Empty 选中只有一条 create 事件的 channel。
	Empty bool
	// Ephemeral 只选 `--ephemeral` 创建的那些。
	Ephemeral bool
	// IdleMs 非 nil 时选中最后一条事件早于该时长的 channel。
	IdleMs *int64
	// Keep 是无论如何都要保留的名字。
	Keep []string
	// Now 可注入，便于测试。
	Now func() time.Time
}

// PruneCandidate 是一个待清理的 channel。
type PruneCandidate struct {
	Name    string
	Project string
	// Reason 是给人看的筛选理由（`ephemeral` / `all` / `empty` / `idle 42m`）。
	Reason string
	LastTS *string
}

// PruneResult 是筛选结果。
type PruneResult struct {
	// NoRoot 为真表示 channel 根目录都还不存在。这与「根目录在、但没匹配
	// 到任何 channel」是两种不同的空，提示语也不同，所以必须能分开。
	NoRoot     bool
	Candidates []PruneCandidate
}

// PruneChannels 按条件筛出可清理的 channel。
//
// 只做筛选，不做删除。「筛出什么」与「要不要真删」分开，是因为前者可以用
// 干跑看到、可以测，而后者一旦做错就没有回头路。
func PruneChannels(opts PruneOptions) (PruneResult, error) {
	var modes []string
	if opts.Ephemeral {
		modes = append(modes, "--ephemeral")
	}
	if opts.All {
		modes = append(modes, "--all")
	}
	if opts.Empty {
		modes = append(modes, "--empty")
	}
	if opts.IdleMs != nil {
		modes = append(modes, "--idle")
	}
	if len(modes) > 1 {
		return PruneResult{}, fmt.Errorf(
			"prune flags are mutually exclusive: %s. Pick one.", strings.Join(modes, " / "))
	}

	MigrateLegacyChannels()
	root := ChannelRoot()
	if !isDir(root) {
		return PruneResult{NoRoot: true}, nil
	}

	now := time.Now()
	if opts.Now != nil {
		now = opts.Now()
	}

	keep := make(map[string]bool, len(opts.Keep))
	for _, name := range opts.Keep {
		keep[name] = true
	}

	// 未指定 scope 时扫全部桶：清理本来就是「一条命令把各项目都收拾一遍」
	// 的场景，要求用户按桶逐个跑反而更危险（漏跑一个桶 = 以为清干净了）。
	var projects []string
	switch opts.Scope {
	case ScopeGlobal:
		projects = []string{GlobalProjectKey}
	case ScopeProject:
		projects = []string{CurrentProjectKey()}
	default:
		projects = ListProjects()
	}

	result := PruneResult{}
	for _, project := range projects {
		entries, err := os.ReadDir(ProjectDir(project))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue // `.bucket` 之类的标记文件
			}
			if keep[name] {
				continue
			}
			// 名字非法的历史目录永远不可能是合法 channel；跳过而不是让
			// ChannelDir 报错打断整轮扫描。
			if !IsSafeName(name) {
				continue
			}
			dir, err := ChannelDir(name, project)
			if err != nil || !isDir(dir) {
				continue
			}
			if HasLiveWorker(dir) {
				continue
			}

			totalEvents, firstLine, lastLine := scanEventLines(filepath.Join(dir, "events.jsonl"))
			var ephemeralFlag bool
			if firstLine != nil {
				var ev struct {
					Ephemeral bool `json:"ephemeral"`
				}
				if err := json.Unmarshal(firstLine, &ev); err == nil {
					ephemeralFlag = ev.Ephemeral
				}
			}
			var lastTS string
			if lastLine != nil {
				var ev struct {
					TS string `json:"ts"`
				}
				if err := json.Unmarshal(lastLine, &ev); err == nil {
					lastTS = ev.TS
				}
			}

			reason := ""
			switch {
			case opts.Ephemeral:
				if ephemeralFlag {
					reason = "ephemeral"
				}
			case opts.All:
				reason = "all"
			case opts.Empty && totalEvents <= 1:
				reason = "empty"
			case opts.IdleMs != nil && lastTS != "":
				if at, ok := jscompat.ParseDate(lastTS); ok {
					age := now.Sub(at)
					if age >= time.Duration(*opts.IdleMs)*time.Millisecond {
						// 分钟取整，与上游的 Math.round(age / 60_000) 一致。
						minutes := int(math.Round(float64(age.Milliseconds()) / 60000))
						reason = fmt.Sprintf("idle %dm", minutes)
					}
				}
			}
			if reason == "" {
				continue
			}
			candidate := PruneCandidate{Name: name, Project: project, Reason: reason}
			if lastTS != "" {
				candidate.LastTS = &lastTS
			}
			result.Candidates = append(result.Candidates, candidate)
		}
	}
	return result, nil
}

// scanEventLines 读一遍 events.jsonl，返回非空行数、第一行、最后一行。
//
// 这里刻意按**行**处理而不是走 parseEventLines：`--empty` 判的是「只有一条
// 事件」，而一条写坏的行在上游仍然被计入行数。按解析后的事件数来判会让
// 一个含损坏行的单事件 channel 被误判成空。
func scanEventLines(path string) (int, []byte, []byte) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, nil, nil
	}
	var first, last []byte
	total := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		total++
		if total == 1 {
			first = []byte(line)
		}
		last = []byte(line)
	}
	return total, first, last
}
