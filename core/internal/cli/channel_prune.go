package cli

import (
	"fmt"
	"strings"

	"specrune/internal/channel"
)

// =============================================================================
// rm
// =============================================================================

func (a *App) channelRemove(args []string) error {
	flags := channelParse(args)
	if len(flags.positional) == 0 {
		return usagef("channel rm <name> 需要 channel 名")
	}
	name := flags.positional[0]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}
	if err := channel.RemoveChannel(addr); err != nil {
		return err
	}
	fmt.Fprintf(a.Stdout, "Removed channel '%s'\n", name)
	return nil
}

// =============================================================================
// prune
// =============================================================================

func (a *App) channelPrune(args []string) error {
	flags := channelParse(args, "all", "empty", "ephemeral", "yes", "dry-run")
	scope, err := channel.ParseScope(flags.flag("scope"))
	if err != nil {
		return err
	}

	opts := channel.PruneOptions{
		Scope:     scope,
		All:       flags.bools["all"],
		Empty:     flags.bools["empty"],
		Ephemeral: flags.bools["ephemeral"],
		Keep:      parseCSV(flags.flag("keep")),
	}
	if v := flags.flag("idle", "older-than"); v != "" {
		d, ok, err := parseDuration(v)
		if err != nil {
			return err
		}
		if ok {
			ms := d.Milliseconds()
			opts.IdleMs = &ms
		}
	}

	result, err := channel.PruneChannels(opts)
	if err != nil {
		return err
	}
	if result.NoRoot {
		fmt.Fprintln(a.Stdout, "(no channels)")
		return nil
	}
	candidates := result.Candidates
	if len(candidates) == 0 {
		fmt.Fprintln(a.Stdout, "(nothing to prune)")
		return nil
	}

	// 先把「将要删什么」完整列出来，再问要不要删。删除是不可逆的，而
	// 一个还没被看见的列表不具备让人做决定的价值。
	for _, c := range candidates {
		last := "-"
		if c.LastTS != nil {
			last = strings.ReplaceAll(truncStr(*c.LastTS, 19), "T", " ")
		}
		fmt.Fprintf(a.Stdout, "  %s  %s  (%s)\n", padRight(c.Name, 24), last, c.Reason)
	}

	// `--dry-run` 在这里是冗余的：没有 `--yes` 本来就是干跑。仍然接受它，
	// 因为用户在命令行上写它是在表达意图，而意图不该被拒绝。
	if !flags.bools["yes"] {
		fmt.Fprintf(a.Stdout, "\nRefusing to delete %d %s without --yes. Re-run with --yes (or --dry-run to preview).\n",
			len(candidates), plural(len(candidates), "channel", "channels"))
		return nil
	}

	removed := 0
	for _, c := range candidates {
		addr := channel.Address{Channel: c.Name, ProjectKey: c.Project}
		if err := channel.RemoveChannel(addr); err != nil {
			// 单个失败不该中止整轮：剩下的 channel 与它无关，而且下一次
			// prune 会重新评估它。
			fmt.Fprintf(a.Stderr, "  failed to remove %s: %v\n", c.Name, err)
			continue
		}
		removed++
	}
	fmt.Fprintf(a.Stdout, "\nRemoved %d %s\n", removed, plural(removed, "channel", "channels"))
	return nil
}
