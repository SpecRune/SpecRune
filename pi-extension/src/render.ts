// 子代理进度的 TUI 渲染。
//
// 必须留在 TS：Go 侧无法调用 Pi 的 pi-tui，所以「子代理进度条 / 事件流」这一块的
// 可视化只能在扩展侧完成。这里订阅守护进程推送的 subagent.event 通知，把进度渲染成
// 人类可读的一行（含百分比、工具名、明细），并通过一个可替换的 sink 输出——真实接入
// 时把 sink 换成 Pi 的 TUI 组件即可，渲染逻辑本身不动。

import type { DaemonClient } from "./client.ts";
import type { SubagentEventDTO } from "./types.ts";

export interface TuiSink {
  write(line: string): void;
}

function defaultSink(): TuiSink {
  return { write: (l: string) => process.stderr.write(l) };
}

function progressBar(percent: number): string {
  const width = 16;
  const filled = Math.max(0, Math.min(width, Math.round((percent / 100) * width)));
  return "[" + "█".repeat(filled) + " ".repeat(width - filled) + "]";
}

// SubagentTui 订阅 subagent.event 通知并维护每个子代理的进度行。
export class SubagentTui {
  private latest = new Map<string, string>();
  private closed = false;
  private readonly client: DaemonClient;
  private readonly sink: TuiSink;

  constructor(client: DaemonClient, sink: TuiSink = defaultSink()) {
    this.client = client;
    this.sink = sink;
    this.client.onNotification((method, params) => {
      if (method === "subagent.event") {
        this.onEvent(params as SubagentEventDTO);
      }
    });
  }

  private onEvent(ev: SubagentEventDTO): void {
    if (this.closed) return;
    const pct = ev.percent != null ? ` ${progressBar(ev.percent)} ${ev.percent}%` : "";
    const tool = ev.tool ? ` [${ev.tool}]` : "";
    const detail = ev.detail ? ` ${ev.detail}` : "";
    const line = `⟳ ${ev.id} ${ev.role} ${ev.event}${pct}${tool}${detail}\n`;
    const prev = this.latest.get(ev.id);
    this.latest.set(ev.id, line.trim());
    // 只在内容变化时刷新，避免重复刷屏。
    if (prev !== line.trim()) {
      this.sink.write(line);
    }
  }

  // snapshot 返回当前所有子代理的进度摘要（供看板 / 调试）。
  snapshot(): string[] {
    return [...this.latest.values()];
  }

  close(): void {
    this.closed = true;
  }
}
