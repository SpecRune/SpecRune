import type {
  StatusSnapshot,
  TasksResponse,
  SpecFile,
  SnapshotMeta,
  SubagentEvent,
} from "./types";
import {
  fetchStatus,
  fetchTasks,
  fetchSnapshot,
  fetchSpecs,
  fetchSessions,
  fetchSubagents,
  subscribeEvents,
} from "./api";
import { diffLines } from "./diff";
import { esc, bytes, ago, statusPill, statePill } from "./ui";

interface AppState {
  snap: StatusSnapshot | null;
  root: string | null;
  tasks: TasksResponse | null;
  specs: SpecFile[];
  live: boolean;
  openSnap: Record<string, boolean>;
  diffBase: string | null;
  diffTarget: string | null;
  events: SubagentEvent[];
}

// App 持有全部看板状态，负责拉取、汇总与渲染。
// 只读：所有数据都来自后端的只读 HTTP 接口，这里绝不写回。
class App {
  private root = document.getElementById("app") as HTMLElement;
  private state: AppState = {
    snap: null,
    root: null,
    tasks: null,
    specs: [],
    live: true,
    openSnap: {},
    diffBase: null,
    diffTarget: null,
    events: [],
  };
  private unsub: (() => void) | null = null;

  mount(): void {
    this.root.innerHTML = `
      <header>
        <h1>SpecRune 控制台</h1>
        <span class="ver" id="ver">—</span>
        <span class="spacer"></span>
        <span class="muted"><span id="dstatus" class="dot off"></span><span id="dtext">连接中…</span></span>
        <button id="autobtn" class="on" title="由服务端推送触发刷新">实时刷新: 开</button>
        <button id="refresh">刷新</button>
      </header>
      <main>
        <div id="alerts"></div>
        <div class="grid cards" id="stats"></div>
        <h2>仓库</h2>
        <div class="grid cols">
          <div class="panel"><ul class="repos" id="repos"></ul></div>
          <div id="repodetail"><div class="empty">选择一个仓库查看详情</div></div>
        </div>
        <h2>注入快照</h2>
        <div id="diffbar"></div>
        <div class="panel" id="snapshots"><div class="empty">—</div></div>
        <div class="panel" id="snapdiff" style="display:none"></div>
        <h2>会话指针</h2>
        <div class="panel" id="sessions"><div class="empty">—</div></div>
        <h2>子代理</h2>
        <div class="panel sublive" id="sublive" style="display:none"></div>
        <div class="panel" id="subagents"><div class="empty">—</div></div>
      </main>
    `;
    document.getElementById("refresh")!.addEventListener("click", () => this.refresh());
    const auto = document.getElementById("autobtn")!;
    auto.addEventListener("click", () => {
      this.state.live = !this.state.live;
      auto.className = this.state.live ? "on" : "";
      auto.textContent = "实时刷新: " + (this.state.live ? "开" : "关");
    });
    this.unsub = subscribeEvents({
      onChange: () => {
        if (this.state.live) this.refresh();
      },
      onSubagent: (ev) => this.onSubagentEvent(ev),
    });
    void this.refresh();
  }

  // onSubagentEvent 记录一条子代理推送进来的进度事件。
  //
  // 只保留最近若干条：这是「正在发生什么」的滚动条，不是审计日志。
  // 想要全量历史去看会话留痕，别让浏览器标签页攒一个无上限的数组。
  private onSubagentEvent(ev: SubagentEvent): void {
    this.state.events.unshift(ev);
    if (this.state.events.length > 12) this.state.events.length = 12;
    this.renderSubagentActivity();
  }

  destroy(): void {
    if (this.unsub) this.unsub();
  }

  private async refresh(): Promise<void> {
    try {
      const s = await fetchStatus();
      this.state.snap = s;
      this.renderStats(s);
      this.renderRepos();
      this.renderSnapshots();
      this.renderSessions();
      this.renderSubagents();
      if (this.state.root) await this.loadRepo();
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      document.getElementById("alerts")!.innerHTML =
        `<div class="errbox">连接控制台后端失败: ${esc(msg)}</div>`;
    }
  }

  private async loadRepo(): Promise<void> {
    const root = this.state.root;
    if (!root) return;
    const [tasks, specs] = await Promise.all([
      fetchTasks(root),
      fetchSpecs(root),
    ]);
    this.state.tasks = tasks;
    this.state.specs = specs.specs || [];
    this.renderRepos();
  }

  // -------------------------------------------------------------- 概览
  private renderStats(s: StatusSnapshot): void {
    const repos = s.repos || [];
    const activeCount = repos.filter((r) => r.activeTask).length;
    const taskCount = repos.reduce((acc, r) => acc + (r.taskCount || 0), 0);
    const snaps = s.snapshots || [];
    const cards = [
      {
        k: "仓库",
        v: repos.length,
        sub: repos.filter((r) => r.missing).length + " 个路径失效",
      },
      {
        k: "活跃任务",
        v: activeCount,
        sub: "共 " + taskCount + " 个未归档任务",
      },
      { k: "注入快照", v: snaps.length, sub: "当前仓库保留量" },
      {
        k: "子代理",
        v: (s.daemon && s.daemon.subagents ? s.daemon.subagents.length : 0),
        sub: "已记录的运行实例",
      },
    ];
    document.getElementById("stats")!.innerHTML = cards
      .map(
        (c) =>
          `<div class="card"><div class="k">${esc(c.k)}</div><div class="v">${esc(
            c.v,
          )}</div><div class="sub">${esc(c.sub)}</div></div>`,
      )
      .join("");

    const alerts: string[] = [];
    if (s.error) alerts.push(`<div class="warnbox">${esc(s.error)}</div>`);
    const unstable = snaps.filter((x) => x.stable === false);
    if (unstable.length > 0) {
      alerts.push(
        `<div class="warnbox">最近 <b>${unstable.length}</b> 次注入块的字节内容发生了变化——systemPrompt 前缀缓存会从变化处失效。展开或对比快照可以看到具体差异。</div>`,
      );
    }
    document.getElementById("alerts")!.innerHTML = alerts.join("");
    document.getElementById("ver")!.textContent = s.daemon.daemonVersion || "—";

    const up = s.daemonUp;
    document.getElementById("dstatus")!.className = "dot " + (up ? "on" : "off");
    document.getElementById("dtext")!.textContent = up
      ? `守护进程 pid ${s.daemon.pid} · 已运行 ${Math.round(
          s.daemon.uptimeSeconds,
        )} 秒${s.daemon.watcherActive ? " · 文件监听已启用" : " · 文件监听不可用"}`
      : "守护进程未运行（磁盘直读）";
  }

  // -------------------------------------------------------------- 仓库
  private renderRepos(): void {
    const repos = (this.state.snap && this.state.snap.repos) || [];
    if (repos.length === 0) {
      document.getElementById("repos")!.innerHTML =
        '<div class="empty">没有已注册的仓库</div>';
      return;
    }
    if (!this.state.root) this.state.root = repos[0].root;
    document.getElementById("repos")!.innerHTML = repos
      .map((r) => {
        const sel = r.root === this.state.root ? " class=sel" : "";
        const name = r.alias || r.root;
        return `<li data-root="${esc(r.root)}"${sel}><div class="p">${esc(
          name,
        )}</div><div class="muted">${
          r.missing
            ? "路径不存在"
            : (r.taskCount || 0) + " 任务 · " + (r.specCount || 0) + " 规范 · @" + esc(r.developer || "?")
        }</div></li>`;
      })
      .join("");
    const lis = document.querySelectorAll<HTMLElement>("#repos li");
    lis.forEach((li) => {
      li.addEventListener("click", () => {
        this.state.root = li.getAttribute("data-root");
        this.state.openSnap = {};
        this.state.diffBase = null;
        this.state.diffTarget = null;
        void this.loadRepo();
        this.renderRepos();
        this.renderDiffBar();
      });
    });
    this.renderRepoDetail();
  }

  private currentRepo() {
    const repos = (this.state.snap && this.state.snap.repos) || [];
    return repos.find((r) => r.root === this.state.root) || null;
  }

  private renderRepoDetail(): void {
    const r = this.currentRepo();
    if (!r) {
      document.getElementById("repodetail")!.innerHTML =
        '<div class="empty">选择一个仓库查看详情</div>';
      return;
    }
    const t = this.state.tasks;
    let html = "";

    if (r.activeTask) {
      html += `<div class="panel"><div style="padding:14px 16px"><div class="row"><b style="font-size:15px">${esc(
        r.activeTaskName || r.activeTask,
      )}</b>${statusPill(r.activeStatus)}<span class="muted">当前活跃任务</span></div><dl class="kv" style="margin-top:10px"><dt>引用</dt><dd>${esc(
        r.activeTask,
      )}</dd><dt>开发者</dt><dd>${esc(r.developer || "—")}</dd><dt>最近活动</dt><dd>${esc(
        ago(r.lastActive),
      )}</dd></dl></div></div>`;
    } else {
      html += `<div class="warnbox">该仓库没有活跃任务。没有会话指针时注入只能落在 <code>no_task</code> 状态。</div>`;
    }

    const tasks = (t && t.tasks) || [];
    if (tasks.length === 0) {
      html += '<div class="panel"><div class="empty">没有未归档的任务</div></div>';
    } else {
      html += `<div class="panel"><table><thead><tr><th>目录</th><th>状态</th><th>标题</th><th>产物</th><th>上下文</th><th>负责人</th></tr></thead><tbody>`;
      tasks.forEach((x) => {
        html += `<tr class="${x.active ? "is-active" : ""}"><td class="mono">${
          x.active ? "→ " : ""
        }${esc(x.dir)}</td><td>${statusPill(x.status)}</td><td>${esc(
          x.title,
        )}${
          x.children && x.children.length
            ? `<div class="muted">子任务 ${x.childDone}/${x.children.length}</div>`
            : ""
        }</td><td class="mono">${
          x.hasPrd ? "prd " : ""
        }${x.hasDesign ? "design " : ""}${x.hasImplement ? "impl" : ""}${
          !x.hasPrd && !x.hasDesign && !x.hasImplement ? "—" : ""
        }</td><td>${
          x.contextCount > 0
            ? `<span class="tag ok">${x.contextCount} 条</span>`
            : '<span class="tag empty">0 条</span>'
        }</td><td>${esc(x.assignee || "—")}</td></tr>`;
      });
      html += "</tbody></table></div>";
    }

    const archived = (t && t.archive) || [];
    if (archived.length > 0) {
      html += `<div class="panel"><div style="padding:10px 16px" class="muted">已归档 ${archived.length} 个</div></div>`;
    }

    const specs = this.state.specs || [];
    if (specs.length > 0) {
      html += `<div class="panel"><div style="padding:10px 16px" class="muted">规范文件 ${specs.length} 个</div><table><tbody>`;
      specs.slice(0, 40).forEach((sp) => {
        html += `<tr><td class="mono">${esc(sp.path)}</td><td>${esc(
          sp.title || "",
        )}</td><td class="muted">${bytes(sp.bytes)}</td></tr>`;
      });
      html += "</tbody></table></div>";
    }

    document.getElementById("repodetail")!.innerHTML = html;
  }

  // -------------------------------------------------------------- 快照
  private renderSnapshots(): void {
    const snaps = (this.state.snap && this.state.snap.snapshots) || [];
    this.renderDiffBar();
    if (snaps.length === 0) {
      document.getElementById("snapshots")!.innerHTML =
        '<div class="empty">还没有注入快照。运行 <code>specrune task start &lt;任务&gt;</code> 或让子代理派发一次即可生成。</div>';
      return;
    }
    const html = snaps
      .slice(0, 30)
      .map((s) => this.snapshotRow(s))
      .join("");
    document.getElementById("snapshots")!.innerHTML = html;

    document.querySelectorAll<HTMLElement>("#snapshots .snap-head").forEach((h) => {
      h.addEventListener("click", (ev) => {
        const id = h.getAttribute("data-id")!;
        if ((ev.target as HTMLElement).hasAttribute("data-diff")) return;
        this.state.openSnap[id] = !this.state.openSnap[id];
        this.renderSnapshots();
        if (this.state.openSnap[id]) void this.loadSnapshotBody(id);
      });
      const diffBtn = h.querySelector<HTMLElement>("[data-diff]");
      if (diffBtn) {
        diffBtn.addEventListener("click", (ev) => {
          ev.stopPropagation();
          this.toggleDiffCandidate(h.getAttribute("data-id")!);
        });
      }
    });
    Object.keys(this.state.openSnap).forEach((id) => {
      if (this.state.openSnap[id]) void this.loadSnapshotBody(id);
    });
  }

  private snapshotRow(s: SnapshotMeta): string {
    const open = this.state.openSnap[s.id];
    const base = this.state.diffBase === s.id;
    const target = this.state.diffTarget === s.id;
    return `<div class="panel" style="margin-bottom:8px"><div class="snap-head" data-id="${esc(
      s.id,
    )}"><span class="id">${esc(s.id)}</span><span class="tag">${esc(
      s.agent || "?",
    )}</span>${
      s.taskRef ? `<span class="mono muted">${esc(s.taskRef)}</span>` : ""
    }<span class="spacer"></span>${
      s.stable ? '<span class="tag ok">字节稳定</span>' : '<span class="tag empty">已变化</span>'
    }<span class="muted">${bytes(s.bytes)} · ${s.entryCount} 项 · 裁掉 ${
      s.droppedCount
    } 项 · ${esc(ago(s.createdAt))}</span><button class="snap-diff-btn${
      base ? " on" : ""
    }${target ? " on" : ""}" data-diff="${esc(s.id)}" title="选两份做差异对比">${
      base ? "基准" : target ? "目标" : "⇄ 对比"
    }</button></div><div class="snap-body${
      open ? "" : " hidden"
    }" data-body="${esc(s.id)}">${open ? "<pre>加载中…</pre>" : ""}</div></div>`;
  }

  private async loadSnapshotBody(id: string): Promise<void> {
    const root = this.state.root;
    if (!root) return;
    const box = document.querySelector<HTMLElement>(`[data-body="${cssEscape(id)}"]`);
    if (!box) return;
    try {
      const rec = await fetchSnapshot(root, id);
      const meta = rec.meta || {};
      const head = `<div style="padding:12px 16px" class="muted">任务 ${esc(
        meta.taskName || meta.taskRef || "—",
      )} · 角色 ${esc(meta.agent || "—")} · 哈希 ${esc(
        String(meta.hash || "").slice(0, 12),
      )}${meta.contextKey ? " · 会话 " + esc(meta.contextKey) : ""}</div>`;
      const dropped = rec.dropped || [];
      let dropList = "";
      if (dropped.length > 0) {
        dropList =
          '<div style="padding:0 16px 12px"><div class="muted" style="margin-bottom:6px">被裁掉的候选（为什么它们没进上下文）</div><table><tbody>' +
          dropped
            .map(
              (d) =>
                `<tr><td class="mono">${esc(d.file)}</td><td>${esc(
                  d.source,
                )}</td><td class="muted">${esc(d.reason)}</td><td class="muted">${bytes(
                  d.bytes,
                )}</td></tr>`,
            )
            .join("") +
          "</tbody></table></div>";
      }
      box.innerHTML = head + dropList + "<pre>" + esc(rec.block || "") + "</pre>";
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      box.innerHTML = `<pre>加载失败: ${esc(msg)}</pre>`;
    }
  }

  // -------------------------------------------------------------- 快照 diff
  private toggleDiffCandidate(id: string): void {
    const st = this.state;
    if (st.diffBase === id) {
      st.diffBase = st.diffTarget;
      st.diffTarget = null;
    } else if (st.diffTarget === id) {
      st.diffTarget = null;
    } else if (!st.diffBase) {
      st.diffBase = id;
    } else if (!st.diffTarget) {
      st.diffTarget = id;
    } else {
      st.diffBase = st.diffTarget;
      st.diffTarget = id;
    }
    this.renderSnapshots();
    if (st.diffBase && st.diffTarget) void this.renderDiff();
    else document.getElementById("snapdiff")!.style.display = "none";
  }

  private renderDiffBar(): void {
    const { diffBase, diffTarget } = this.state;
    const bar = document.getElementById("diffbar")!;
    if (!diffBase && !diffTarget) {
      bar.innerHTML = "";
      return;
    }
    bar.innerHTML = `<div class="snap-actions"><span class="muted">对比：</span><span class="tag ok">基准 ${esc(
      diffBase || "—",
    )}</span> <span class="muted">→</span> <span class="tag">目标 ${esc(
      diffTarget || "—",
    )}</span>${
      diffBase && diffTarget
        ? ' <button id="dodiff">查看差异</button>'
        : ' <span class="muted">再选一份作为目标</span>'
    } <button id="cleardiff">清除对比</button></div>`;
    const clear = document.getElementById("cleardiff");
    if (clear)
      clear.addEventListener("click", () => {
        this.state.diffBase = null;
        this.state.diffTarget = null;
        this.renderSnapshots();
      });
    const dodiff = document.getElementById("dodiff");
    if (dodiff)
      dodiff.addEventListener("click", () => {
        if (this.state.diffBase && this.state.diffTarget) void this.renderDiff();
      });
  }

  private async renderDiff(): Promise<void> {
    const { diffBase, diffTarget, root } = this.state;
    const panel = document.getElementById("snapdiff")!;
    if (!diffBase || !diffTarget || !root) {
      panel.style.display = "none";
      return;
    }
    panel.style.display = "block";
    panel.innerHTML = '<div class="empty">对比中…</div>';
    try {
      const [a, b] = await Promise.all([
        fetchSnapshot(root, diffBase),
        fetchSnapshot(root, diffTarget),
      ]);
      const result = diffLines(a.block || "", b.block || "");
      const head = `<div style="padding:12px 16px" class="muted">注入块差异 · 基准 ${esc(
        diffBase,
      )} → 目标 ${esc(diffTarget)} · 新增 ${result.added} 行 · 删除 ${
        result.deleted
      } 行 · ${result.identical ? "逐字节一致" : "前缀缓存将从首个差异处失效"}</div>`;
      let body: string;
      if (result.identical) {
        body = '<div class="unchanged-banner">两份注入块逐字节相同（前缀缓存有效）。</div>';
      } else {
        body =
          '<table><tbody>' +
          result.rows
            .map((row) => {
              const cls =
                row.kind === "add" ? "add" : row.kind === "del" ? "del" : "ctx";
              const ln =
                row.kind === "add"
                  ? `${row.newLine ?? ""}`
                  : row.kind === "del"
                    ? `${row.oldLine ?? ""}`
                    : `${row.oldLine ?? ""} ${row.newLine ?? ""}`;
              const sign = row.kind === "add" ? "+" : row.kind === "del" ? "-" : " ";
              return `<tr class="${cls}"><td class="ln">${esc(ln)}</td><td>${esc(
                sign + " " + row.text,
              )}</td></tr>`;
            })
            .join("") +
          "</tbody></table>";
      }
      panel.innerHTML = `<div class="diff">${head}${body}</div>`;
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      panel.innerHTML = `<div class="empty">对比失败: ${esc(msg)}</div>`;
    }
  }

  // -------------------------------------------------------------- 其它
  private renderSessions(): void {
    const root = this.state.root;
    const box = document.getElementById("sessions")!;
    if (!root) {
      box.innerHTML = '<div class="empty">—</div>';
      return;
    }
    void fetchSessions(root)
      .then((res) => {
        const list = res.sessions || [];
        if (list.length === 0) {
          box.innerHTML =
            '<div class="empty">没有会话指针。指针由 <code>specrune task start</code> 写入，是活跃任务的唯一来源。</div>';
          return;
        }
        box.innerHTML =
          "<table><thead><tr><th>会话键</th><th>平台</th><th>活跃任务</th><th>最近活动</th></tr></thead><tbody>" +
          list
            .map(
              (s) =>
                `<tr><td class="mono">${esc(s.contextKey)}</td><td>${esc(
                  s.platform,
                )}</td><td class="mono">${esc(s.taskRef || "—")}</td><td class="muted">${esc(
                  ago(s.lastSeenAt),
                )}</td></tr>`,
            )
            .join("") +
          "</tbody></table>";
      })
      .catch(() => {
        box.innerHTML = '<div class="empty">读取失败</div>';
      });
  }

  private renderSubagents(): void {
    const box = document.getElementById("subagents")!;
    void fetchSubagents()
      .then((res) => {
        const list = res.subagents || [];
        if (list.length === 0) {
          box.innerHTML = '<div class="empty">没有子代理运行实例。</div>';
          return;
        }
        box.innerHTML =
          "<table><thead><tr><th>角色</th><th>状态</th><th>PID</th><th>任务</th><th>开始</th><th>事件</th></tr></thead><tbody>" +
          list
            .map(
              (s) =>
                `<tr><td>${esc(s.role)}</td><td>${statePill(
                  s.state,
                )}</td><td class="mono">${s.pid}</td><td class="mono">${esc(
                  s.taskRef || "—",
                )}</td><td class="muted">${esc(ago(s.startedAt))}</td><td class="muted">${
                  s.turnCount || 0
                }</td></tr>`,
            )
            .join("") +
          "</tbody></table>";
      })
      .catch(() => {
        box.innerHTML = '<div class="empty">守护进程未运行</div>';
      });
  }

  // renderSubagentActivity 画子代理的实时活动条。
  //
  // 这一栏只由 SSE 推送填充——没有任何 HTTP 端点提供它。这不是偷懒：
  // 进度是流式的，轮询拿到的只能是某一瞬间的快照，而用户真正想看的
  // 是「刚刚到哪一步了」这条线索本身。
  private renderSubagentActivity(): void {
    const box = document.getElementById("sublive") as HTMLElement | null;
    if (!box) return;
    const evs = this.state.events;
    if (evs.length === 0) {
      box.style.display = "none";
      return;
    }
    box.style.display = "";
    const rows = evs
      .map((e) => {
        const pct = typeof e.percent === "number" ? e.percent : null;
        const bar =
          pct === null
            ? ""
            : `<span class="bar"><i style="width:${Math.max(
                0,
                Math.min(100, pct),
              )}%"></i></span><span class="mono pct">${pct}%</span>`;
        const note = e.detail || e.tool || "";
        return (
          `<div class="sl-row"><span class="mono role">${esc(e.role || "—")}</span>` +
          `<span class="pill ${esc(e.event)}">${esc(e.event)}</span>` +
          bar +
          `<span class="muted note">${esc(note)}</span></div>`
        );
      })
      .join("");
    box.innerHTML =
      '<div class="sl-head">最近活动<span class="muted"> · 由守护进程推送，未经刷新</span></div>' +
      rows;
  }
}

// CSS.escape 在旧浏览器可能缺失，这里给一个最小实现用于属性选择器转义。
function cssEscape(s: string): string {
  if (typeof CSS !== "undefined" && CSS.escape) return CSS.escape(s);
  return s.replace(/["\\]/g, "\\$&");
}

export function startApp(): void {
  const app = new App();
  app.mount();
}
