import type {
  StatusSnapshot,
  TasksResponse,
  SpecFile,
  SnapshotMeta,
  SubagentEvent,
  SubagentEntry,
  SessionInfo,
  TaskSummary,
  TaskDetail,
  CtxRow,
} from "./types";
import {
  fetchStatus,
  fetchTasks,
  fetchTask,
  fetchSnapshot,
  fetchSpecs,
  fetchSessions,
  fetchSubagents,
  subscribeEvents,
} from "./api";
import { diffLines } from "./diff";
import { esc, bytes, ago, statusPill, statePill } from "./ui";
import { renderMarkdown, fallbackHtml, type LinkResolver } from "./md";

// 列表截断上限：数值与既有行为一致，只是从「静默丢弃」改为「可见截断」
// 并可展开（需求规格 §18.5）。
const SPEC_LIMIT = 40;
const SNAP_LIMIT = 30;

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
  // 任务详情展开（键 = 任务 ref）。缓存已加载的详情；
  // 切仓库时必须整体清空，防串仓。
  openTask: Record<string, boolean>;
  taskDetail: Record<string, TaskDetail>;
  taskError: Record<string, string>;
  // 归档区折叠态（默认收起，只显示计数）
  openArchive: boolean;
  // 规范正文展开（键 = path）。content 已随 /api/specs 返回，纯前端渲染。
  openSpec: Record<string, boolean>;
  // 子代理 / 会话行展开（键 = id / contextKey）
  openSub: Record<string, boolean>;
  openSess: Record<string, boolean>;
  // 列表截断展开态（§18.5）：默认保留前 N 条，点「显示全部」后全量渲染；
  // 与详情缓存同一批在切仓库时重置，防串仓。
  showAllSpecs: boolean;
  showAllSnaps: boolean;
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
    openTask: {},
    taskDetail: {},
    taskError: {},
    openArchive: false,
    openSpec: {},
    openSub: {},
    openSess: {},
    showAllSpecs: false,
    showAllSnaps: false,
  };
  private unsub: (() => void) | null = null;

  mount(): void {
    // 骨架：页头（含唯一品牌常量渐变细条）+ 侧栏板块导航 + 主列。
    // 侧栏色点序列就是规格流水线目录（design.md §5「色相即目录」）。
    this.root.innerHTML = `
      <header>
        <span class="brand"><span class="logo-mark"></span><h1>SpecRune 控制台</h1><span class="ver" id="ver">—</span></span>
        <span class="spacer"></span>
        <span class="muted daemon"><span id="dstatus" class="dot off"></span><span id="dtext">连接中…</span></span>
        <button id="autobtn" class="on" title="由服务端推送触发刷新">实时刷新: 开</button>
        <button id="refresh">刷新</button>
      </header>
      <div class="shell">
        <aside class="sidebar">
          <div class="side-title">板块导航</div>
          <nav id="nav">
            <button class="nav-item active" data-target="sec-overview" style="--nav-cat:var(--accent-mark)"><span class="cat cat-ov"></span>概览</button>
            <button class="nav-item" data-target="sec-repos" style="--nav-cat:var(--cat-repo)"><span class="cat cat-repo"></span>仓库<span class="n" id="nav-repos"></span></button>
            <button class="nav-item nav-sub" data-target="sec-active" style="--nav-cat:var(--cat-task)">活跃任务</button>
            <button class="nav-item nav-sub" data-target="sec-tasks" style="--nav-cat:var(--cat-task)">任务表</button>
            <button class="nav-item nav-sub" data-target="sec-archive" style="--nav-cat:var(--cat-task)">归档</button>
            <button class="nav-item nav-sub" data-target="sec-specs" style="--nav-cat:var(--cat-spec)">规范文件</button>
            <button class="nav-item" data-target="sec-snapshots" style="--nav-cat:var(--cat-snap)"><span class="cat cat-snap"></span>注入快照<span class="n" id="nav-snaps"></span></button>
            <button class="nav-item" data-target="sec-sessions" style="--nav-cat:var(--cat-sess)"><span class="cat cat-sess"></span>会话指针</button>
            <button class="nav-item" data-target="sec-subagents" style="--nav-cat:var(--cat-sub)"><span class="cat cat-sub"></span>子代理</button>
          </nav>
          <div class="side-card">
            <div class="side-card-title">连接</div>
            <dl id="sideinfo-dl"><dt>状态</dt><dd>连接中…</dd></dl>
          </div>
        </aside>
        <main>
          <div id="alerts"></div>
          <div class="sec-head" id="sec-overview" style="margin-top:0"><span class="cat cat-ov"></span><h2>概览</h2><span class="sec-note">事件驱动即时刷新 · 5 秒兜底轮询</span></div>
          <div class="grid cards" id="stats"></div>
          <div class="sec-head" id="sec-repos"><span class="cat cat-repo"></span><h2>仓库</h2><span class="count" id="repo-count"></span><span class="sec-note">注入快照按仓库归属统计</span></div>
          <div class="grid cols">
            <div class="panel c-repo"><ul class="repos" id="repos"></ul></div>
            <div id="repodetail"><div class="empty">选择一个仓库查看详情</div></div>
          </div>
          <div class="sec-head" id="sec-snapshots"><span class="cat cat-snap"></span><h2>注入快照</h2><span class="sec-note">字节稳定 = 前缀缓存有效</span></div>
          <div class="snap-toolbar" id="snaptoolbar"></div>
          <div id="diffbar"></div>
          <div class="panel c-snap" id="snapshots"><div class="empty">—</div></div>
          <div class="panel c-snap" id="snapdiff" style="display:none"></div>
          <div class="sec-head" id="sec-sessions"><span class="cat cat-sess"></span><h2>会话指针</h2><span class="sec-note">活跃任务的唯一来源</span></div>
          <div class="panel c-sess" id="sessions"><div class="empty">—</div></div>
          <div class="sec-head" id="sec-subagents"><span class="cat cat-sub"></span><h2>子代理</h2><span class="sec-note">实时活动由守护进程推送</span></div>
          <div class="panel sublive" id="sublive" style="display:none"></div>
          <div class="panel c-sub" id="subagents"><div class="empty">—</div></div>
        </main>
      </div>
    `;
    // 板块导航定位（§18.5 同款纯前端跳转，无路由）：目标区块随详情区
    // 重画而重建，所以点击时现查——元素不存在就静默跳过，导航不缓存。
    document.getElementById("nav")!.addEventListener("click", (ev) => {
      const item = (ev.target as HTMLElement).closest<HTMLElement>(".nav-item");
      if (item) this.scrollToSection(item.getAttribute("data-target") || "");
    });
    window.addEventListener("scroll", () => this.syncNav(), { passive: true });
    // 统计卡片点击滚动到对应区块（§18.5）。委托挂在 #stats 上：
    // 卡片随刷新重画，容器不动，这里只需挂一次。
    document.getElementById("stats")!.addEventListener("click", (ev) => {
      const card = (ev.target as HTMLElement).closest<HTMLElement>(".card[data-target]");
      if (!card) return;
      document.getElementById(card.getAttribute("data-target")!)?.scrollIntoView({ behavior: "smooth" });
    });
    // 文档正文里的站内链接（§18.5）：委托挂在 #repodetail 容器上，
    // 正文随展开重画，容器不动，同样只挂一次。阻断冒泡：不让外层
    // 行点击把正在阅读的展开区收起。
    document.getElementById("repodetail")!.addEventListener("click", (ev) => {
      const link = (ev.target as HTMLElement).closest<HTMLElement>("a.md-link-internal");
      if (!link) return;
      ev.preventDefault();
      ev.stopPropagation();
      const path = link.getAttribute("data-spec-path");
      if (path) this.openSpecRow(path);
    });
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

  // -------------------------------------------------------------- 板块导航

  // scrollToSection 定位区块并同步高亮。同步设 rather than 等滚动事件：
  // smooth 滚动途中样式延后会显得点不动的迟钝感。
  private scrollToSection(id: string): void {
    if (!id) return;
    document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" });
    this.setActiveNav(id);
  }

  private setActiveNav(id: string): void {
    document.querySelectorAll<HTMLElement>(".nav-item").forEach((el) => {
      el.classList.toggle("active", el.getAttribute("data-target") === id);
    });
  }

  // syncNav 做滚动高亮：取「已越过页头、且离页头最近」的区块。
  // 区块是重画出来的，所以每次滚动现查 DOM，不缓存列表。
  private syncNav(): void {
    const offset = 80;
    let current = "sec-overview";
    document.querySelectorAll<HTMLElement>("main .sec-head[id]").forEach((el) => {
      if (el.getBoundingClientRect().top - offset <= 0) current = el.id;
    });
    this.setActiveNav(current);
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
    // 漂移计数：卡片不再只说「保留量」，把 unstable 的份数直接摆出来——
    // 与快照区的琥珀徽章阵列互为印证（design.md §5 的 120% 细节）。
    const unstableCount = snaps.filter((x) => x.stable === false).length;
    const cards = [
      {
        cat: "cat-repo",
        k: "仓库",
        v: repos.length,
        sub: repos.filter((r) => r.missing).length + " 个路径失效",
        target: "sec-repos",
      },
      {
        cat: "cat-task",
        k: "活跃任务",
        v: activeCount,
        sub: "共 " + taskCount + " 个未归档任务",
        target: "repodetail",
      },
      {
        cat: "cat-snap",
        k: "注入快照",
        v: snaps.length,
        sub:
          unstableCount > 0
            ? `<span class="hint-warn">${unstableCount} 份字节已变化</span>`
            : "当前仓库保留量",
        target: "sec-snapshots",
      },
      {
        cat: "cat-sub",
        k: "子代理",
        v: (s.daemon && s.daemon.subagents ? s.daemon.subagents.length : 0),
        sub: "已记录的运行实例",
        target: "sec-subagents",
      },
    ];
    document.getElementById("stats")!.innerHTML = cards
      .map(
        (c) =>
          `<div class="card" data-target="${esc(c.target)}"><div class="k"><span class="cat ${c.cat}"></span>${esc(
            c.k,
          )}</div><div class="v">${esc(c.v)}</div><div class="sub">${c.sub}</div></div>`,
      )
      .join("");
    // 侧栏导航计数 + 仓库计数：导航里的数字与区块标题的计数同源
    const setCount = (id: string, n: number | string): void => {
      const el = document.getElementById(id);
      if (el) el.textContent = String(n);
    };
    setCount("nav-repos", repos.length);
    setCount("nav-snaps", snaps.length);
    setCount("repo-count", repos.length);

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
    // 侧栏连接信息卡：全部字段都来自 /api/status 的真实响应，不造字段。
    const dl = document.getElementById("sideinfo-dl");
    if (dl) {
      dl.innerHTML = up
        ? `<dt>地址</dt><dd>${esc(s.daemon.consoleAddr || "—")}</dd>` +
          `<dt>协议</dt><dd>v${esc(s.daemon.protocolVersion)}</dd>` +
          `<dt>服务器时间</dt><dd>${esc(s.serverTime || "—")}</dd>`
        : `<dt>状态</dt><dd>守护进程未运行</dd>`;
    }
  }

  // -------------------------------------------------------------- 仓库
  private renderRepos(): void {
    const repos = (this.state.snap && this.state.snap.repos) || [];
    if (repos.length === 0) {
      document.getElementById("repos")!.innerHTML =
        '<div class="empty">没有已注册的仓库</div>';
      return;
    }
    // 默认选中「第一个可用仓库」：失效路径（临时测试仓库残留）排后。
    // 否则一进页面就落在空详情上，用户还得自己从列表里找对仓库。
    if (!this.state.root) {
      const usable = repos.find((r) => !r.missing) || repos[0];
      this.state.root = usable.root;
    }
    document.getElementById("repos")!.innerHTML = repos
      .map((r) => {
        const sel = r.root === this.state.root ? ' class="sel"' : "";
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
        // 任务/规范详情都是仓库内数据，切仓库一并清空防串仓
        this.state.openTask = {};
        this.state.taskDetail = {};
        this.state.taskError = {};
        this.state.openSpec = {};
        this.state.openSess = {};
        this.state.openArchive = false;
        this.state.showAllSpecs = false;
        this.state.showAllSnaps = false;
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

    html +=
      '<div class="sec-head" id="sec-active" style="margin-top:0"><span class="cat cat-task"></span><h2>活跃任务</h2><span class="sec-note">行内展开 · 无路由无弹层</span></div>';

    if (r.activeTask) {
      // 面板可点开任务详情（§18.5）：复用任务行的 openTask 状态与三态渲染。
      // ref 优先取 /api/tasks 的 active（目录名形式，与任务行的展开键一致），
      // 任务列表拉取失败时退回 status 里的仓库相对路径——两种形式
      // ResolveTaskRef 都认（trellis/paths.go 收敛点）。
      const ref = (t && t.active) || r.activeTask;
      const open = !!this.state.openTask[ref];
      html +=
        `<div class="panel activetask" data-ref="${esc(ref)}">` +
        `<div class="activetask-head"><div class="row"><b style="font-size:15px">${esc(
          r.activeTaskName || r.activeTask,
        )}</b>${statusPill(r.activeStatus)}<span class="muted">当前活跃任务</span></div><dl class="kv" style="margin-top:10px"><dt>引用</dt><dd>${esc(
          r.activeTask,
        )}</dd><dt>开发者</dt><dd>${esc(r.developer || "—")}</dd><dt>最近活动</dt><dd>${esc(
          ago(r.lastActive),
        )}</dd></dl></div>` +
        (open ? `<div class="detail-panel">${this.taskDetailInnerHtml(ref)}</div>` : "") +
        "</div>";
    } else {
      html += `<div class="warnbox">该仓库没有活跃任务。没有会话指针时注入只能落在 <code>no_task</code> 状态。</div>`;
    }

    const tasks = (t && t.tasks) || [];
    html +=
      `<div class="sec-head" id="sec-tasks"><span class="cat cat-task"></span><h2>任务表</h2><span class="count">${tasks.length}</span><span class="sec-note">未归档 · 点击行展开详情</span></div>`;
    if (tasks.length === 0) {
      html += '<div class="panel c-task"><div class="empty">没有未归档的任务</div></div>';
    } else {
      html += `<div class="panel c-task">${this.tasksTableHtml(tasks)}</div>`;
    }

    // 归档区：默认收起只显示计数，展开后与活跃任务同构（行也可点开详情）
    const archived = (t && t.archive) || [];
    if (archived.length > 0) {
      html +=
        `<div class="panel c-task"><div class="archive-head" id="sec-archive"><span class="tw">${
          this.state.openArchive ? "▾" : "▸"
        }</span>已归档 ${archived.length} 个</div>` +
        (this.state.openArchive ? this.tasksTableHtml(archived) : "") +
        "</div>";
    }

    const specs = this.state.specs || [];
    if (specs.length > 0) {
      html +=
        `<div class="sec-head" id="sec-specs"><span class="cat cat-spec"></span><h2>规范文件</h2><span class="count">${specs.length}</span><span class="sec-note">点击行展开正文</span></div>`;
      html += `<div class="panel c-spec"><table><thead><tr><th></th><th>路径</th><th>标题</th><th>大小</th></tr></thead><tbody>`;
      const shown = this.state.showAllSpecs ? specs : specs.slice(0, SPEC_LIMIT);
      html += shown.map((sp) => this.specRowHtml(sp)).join("");
      html += "</tbody></table>";
      if (!this.state.showAllSpecs && specs.length > SPEC_LIMIT) {
        // 截断必须可见（§18.5）：被隐藏的条目数量明确给出
        html += `<button class="show-all" data-show="specs">显示全部（共 ${specs.length} 条）</button>`;
      }
      html += "</div>";
    }

    document.getElementById("repodetail")!.innerHTML = html;
    this.attachRepoHandlers();
  }

  // -------------------------------------------------------------- 任务详情

  // taskRef 把表格行映射回 API 的任务引用：活跃 = 目录名；
  // 归档 = archive/<月>/<目录>，与 CLI 语义一致，前端不做路径拼接。
  private taskRef(x: TaskSummary): string {
    return x.archived && x.archiveMonth ? `archive/${x.archiveMonth}/${x.dir}` : x.dir;
  }

  private tasksTableHtml(list: TaskSummary[]): string {
    return (
      '<table><thead><tr><th></th><th>目录</th><th>状态</th><th>标题</th><th>产物</th><th>上下文</th><th>负责人</th></tr></thead><tbody>' +
      list.map((x) => this.taskRowHtml(x)).join("") +
      "</tbody></table>"
    );
  }

  private taskRowHtml(x: TaskSummary): string {
    const ref = this.taskRef(x);
    const open = !!this.state.openTask[ref];
    let html =
      `<tr class="task-row${x.active ? " is-active" : ""}" data-ref="${esc(ref)}"><td class="tw">${
        open ? "▾" : "▸"
      }</td><td class="mono">${x.active ? "→ " : ""}${esc(
        x.dir,
      )}</td><td>${statusPill(x.status)}</td><td>${esc(x.title)}${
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
    if (open) {
      html += `<tr class="detail-row"><td colspan="7"><div class="detail-panel">${this.taskDetailInnerHtml(
        ref,
      )}</div></td></tr>`;
    }
    return html;
  }

  // taskDetailInnerHtml 渲染展开区内部：加载中 / 加载失败 / 详情三态。
  private taskDetailInnerHtml(ref: string): string {
    const err = this.state.taskError[ref];
    if (err) return `<div class="errbox">加载失败: ${esc(err)}</div>`;
    const d = this.state.taskDetail[ref];
    if (!d) return '<div class="empty">加载中…</div>';
    return this.taskDetailHtml(d);
  }

  private taskDetailHtml(d: TaskDetail): string {
    // task.json 原样 kv：观测面不挑拣字段，上游或未来版本的新字段原样透出
    let html = '<dl class="kv">';
    for (const [k, v] of Object.entries(d.meta || {})) {
      const val = typeof v === "string" ? v : JSON.stringify(v);
      html += `<dt>${esc(k)}</dt><dd>${esc(val)}</dd>`;
    }
    html += "</dl>";

    // 产物正文：markdown 渲染失败退化为 <pre>，截断的产物如实标注
    for (const key of ["prd", "design", "implement", "record"] as const) {
      const doc = d.docs && d.docs[key];
      if (!doc) continue;
      const note = doc.truncated
        ? ' <span class="tag empty">超过 1MB，已截断</span>'
        : "";
      let body: string;
      try {
        body = renderMarkdown(doc.content, this.mdLinkResolver(d.path));
      } catch {
        body = fallbackHtml(doc.content);
      }
      html += `<div class="doc-block"><div class="doc-title">${esc(
        key,
      )}.md<span class="muted"> ${bytes(doc.bytes)}</span>${note}</div><div class="md">${body}</div></div>`;
    }

    html += this.ctxTable("implement.jsonl", d.context && d.context.implement);
    html += this.ctxTable("check.jsonl", d.context && d.context.check);
    return html;
  }

  // ctxTable 画上下文清单。示例行保留并标注：
  // 「为什么上下文少了这条」本身就是观测信息，不静默过滤。
  private ctxTable(name: string, rows: CtxRow[] | undefined): string {
    if (!rows || rows.length === 0) return "";
    return (
      `<div class="doc-title">${esc(name)}</div><table class="ctx"><thead><tr><th>文件</th><th>入选原因</th></tr></thead><tbody>` +
      rows
        .map(
          (r) =>
            `<tr class="${r.example ? "is-example" : ""}"><td class="mono">${esc(
              r.file,
            )}${r.example ? ' <span class="tag">示例行</span>' : ""}</td><td>${esc(
              r.reason,
            )}</td></tr>`,
        )
        .join("") +
      "</tbody></table>"
    );
  }

  private async loadTaskDetail(ref: string): Promise<void> {
    const root = this.state.root;
    if (!root || this.state.taskDetail[ref] || this.state.taskError[ref]) return;
    try {
      const detail = await fetchTask(root, ref);
      // 缓存键只有 ref（不含 root）：await 期间用户切了仓库的话，
      // 旧仓库的详情不得写进新仓库的同名 ref 条目（防串仓）
      if (this.state.root !== root) return;
      this.state.taskDetail[ref] = detail;
    } catch (e) {
      if (this.state.root !== root) return;
      this.state.taskError[ref] = e instanceof Error ? e.message : String(e);
    }
    this.renderRepoDetail();
  }

  // -------------------------------------------------------------- 规范正文

  private specRowHtml(sp: SpecFile): string {
    const open = !!this.state.openSpec[sp.path];
    let html =
      `<tr class="spec-row" data-path="${esc(sp.path)}"><td class="tw">${
        open ? "▾" : "▸"
      }</td><td class="mono">${esc(sp.path)}</td><td>${esc(
        sp.title || "",
      )}</td><td class="muted">${bytes(sp.bytes)}</td></tr>`;
    if (open) {
      let body: string;
      try {
        // mdLinkResolver 的基准是文件所在目录；sp.path 含文件名，直接拼
        // 会得到「文件名/链接」这种永不命中的路径，必须先取目录。
        const dir = sp.path.split("/").slice(0, -1).join("/");
        body = renderMarkdown(sp.content || "", this.mdLinkResolver(dir));
      } catch {
        body = fallbackHtml(sp.content || "");
      }
      html += `<tr class="detail-row"><td colspan="4"><div class="detail-panel"><div class="md">${body}</div></div></td></tr>`;
    }
    return html;
  }

  // attachRepoHandlers 在整区重渲染后重新挂行点击事件。
  // 事件跟着 innerHTML 一起被抹掉，所以每次渲染后都要重挂——
  // 与快照区同一套范式。
  private attachRepoHandlers(): void {
    document.querySelectorAll<HTMLElement>("#repodetail tr.task-row").forEach((tr) => {
      tr.addEventListener("click", () => {
        const ref = tr.getAttribute("data-ref")!;
        this.state.openTask[ref] = !this.state.openTask[ref];
        this.renderRepoDetail();
        if (this.state.openTask[ref]) void this.loadTaskDetail(ref);
      });
    });
    document.querySelectorAll<HTMLElement>("#repodetail tr.spec-row").forEach((tr) => {
      tr.addEventListener("click", () => {
        const p = tr.getAttribute("data-path")!;
        this.state.openSpec[p] = !this.state.openSpec[p];
        this.renderRepoDetail();
      });
    });
    document.querySelectorAll<HTMLElement>("#repodetail .archive-head").forEach((h) => {
      h.addEventListener("click", () => {
        this.state.openArchive = !this.state.openArchive;
        this.renderRepoDetail();
      });
    });
    // 活跃任务面板点击展开详情（§18.5）：展开区内部的点击
    // （选正文、站内链接）不应把面板收起。
    document.querySelectorAll<HTMLElement>("#repodetail .activetask").forEach((p) => {
      p.addEventListener("click", (ev) => {
        if ((ev.target as HTMLElement).closest(".detail-panel")) return;
        const ref = p.getAttribute("data-ref")!;
        this.state.openTask[ref] = !this.state.openTask[ref];
        this.renderRepoDetail();
        if (this.state.openTask[ref]) void this.loadTaskDetail(ref);
      });
    });
    document.querySelectorAll<HTMLElement>("#repodetail .show-all").forEach((b) => {
      b.addEventListener("click", () => {
        this.state.showAllSpecs = true;
        this.renderRepoDetail();
      });
    });
  }

  // -------------------------------------------------------------- 站内链接解析（§18.5）

  // mdLinkResolver 生成文档正文的站内链接解析器。fromDir 是所在文件的
  // 仓库相对目录（规范文件 / 任务目录），相对链接以它为基准归一化后查
  // 当前规范列表：命中 → 站内跳转；未命中 → 不可用态。任务产物里指向
  // 任务目录自身文件的引用也走同一套：不在规范列表里，自然落 missing，
  // 不为它们扩大 §18.2 收窄的 API 可读面。
  private mdLinkResolver(fromDir: string): LinkResolver {
    return (href: string, text: string): string | null => {
      // 页内锚点 / 仓库根绝对路径 / 带 scheme 的目标（含 http(s):）：
      // 交回渲染器默认行为，转义模型不变。
      if (href.startsWith("#") || href.startsWith("/")) return null;
      if (/^[a-z][a-z0-9+.-]*:/i.test(href)) return null;
      const target = this.resolveSpecTarget(href, fromDir);
      if (target) {
        return `<a class="md-link-internal" data-spec-path="${esc(target)}">${text}</a>`;
      }
      return `<span class="md-link-missing" title="控制台内不可用">${text}</span>`;
    };
  }

  // resolveSpecTarget 把相对链接归一化为仓库相对路径并在规范列表里查找，
  // 命中返回该路径。纯字符串演算不碰磁盘；`..` 越出仓库根视为未命中。
  private resolveSpecTarget(href: string, fromDir: string): string | null {
    const rel = href.split("#")[0].trim();
    if (!rel) return null;
    const parts: string[] = [];
    for (const seg of (fromDir ? fromDir + "/" : "").concat(rel).split("/")) {
      if (seg === "" || seg === ".") continue;
      if (seg === "..") {
        parts.pop();
        continue;
      }
      parts.push(seg);
    }
    if (parts.length === 0) return null;
    const norm = parts.join("/");
    return this.state.specs.some((sp) => sp.path === norm) ? norm : null;
  }

  // openSpecRow 展开指定规范行并滚动可见；目标行被截断隐藏时先展开全量。
  private openSpecRow(path: string): void {
    this.state.openSpec[path] = true;
    this.renderRepoDetail();
    const sel = `#repodetail tr.spec-row[data-path="${cssEscape(path)}"]`;
    if (!document.querySelector(sel) && !this.state.showAllSpecs) {
      this.state.showAllSpecs = true;
      this.renderRepoDetail();
    }
    document.querySelector<HTMLElement>(sel)?.scrollIntoView({ behavior: "smooth", block: "center" });
  }

  // -------------------------------------------------------------- 快照
  private renderSnapshots(): void {
    const snaps = (this.state.snap && this.state.snap.snapshots) || [];
    this.renderDiffBar();
    this.renderSnapToolbar(snaps);
    if (snaps.length === 0) {
      document.getElementById("snapshots")!.innerHTML =
        '<div class="empty">还没有注入快照。运行 <code>specrune task start &lt;任务&gt;</code> 或让子代理派发一次即可生成。</div>';
      return;
    }
    const shown = this.state.showAllSnaps ? snaps : snaps.slice(0, SNAP_LIMIT);
    const html =
      shown
        .map((s) => this.snapshotRow(s))
        .join("") +
      (!this.state.showAllSnaps && snaps.length > SNAP_LIMIT
        ? `<button class="show-all" data-show="snaps">显示全部（共 ${snaps.length} 条）</button>`
        : "");
    document.getElementById("snapshots")!.innerHTML = html;

    document.querySelectorAll<HTMLElement>("#snapshots .show-all").forEach((b) => {
      b.addEventListener("click", () => {
        this.state.showAllSnaps = true;
        this.renderSnapshots();
      });
    });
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

  // renderSnapToolbar 画快照区工具条：保留量 + stable/unstable 计数。
  // 计数徽章与表内每行的 stable 标记同源（同一份 SnapshotMeta 数组），
  // 所以工具条的「12 unstable」永远等于下方琥珀徽章的行数。
  private renderSnapToolbar(snaps: SnapshotMeta[]): void {
    const box = document.getElementById("snaptoolbar");
    if (!box) return;
    if (snaps.length === 0) {
      box.innerHTML = '<span class="muted">当前仓库还没有注入快照</span>';
      return;
    }
    const stable = snaps.filter((x) => x.stable !== false).length;
    box.innerHTML =
      `<span class="muted">保留 ${snaps.length} 份 · 按时间倒序</span>` +
      `<span class="snap-tally"><span class="tag ok">${stable} stable</span>` +
      `<span class="tag warn">${snaps.length - stable} unstable</span></span>` +
      '<span class="spacer"></span>' +
      '<span class="muted">unstable = 字节内容已变化，systemPrompt 前缀缓存从首个差异处失效</span>';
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
      s.stable ? '<span class="tag ok">字节稳定</span>' : '<span class="tag warn">已变化</span>'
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
        this.renderSessionsBody(list);
      })
      .catch(() => {
        box.innerHTML = '<div class="empty">读取失败</div>';
      });
  }

  private renderSessionsBody(list: SessionInfo[]): void {
    const box = document.getElementById("sessions")!;
    box.innerHTML =
      '<table><thead><tr><th></th><th>会话键</th><th>平台</th><th>活跃任务</th><th>最近活动</th></tr></thead><tbody>' +
      list.map((s, i) => this.sessionRowHtml(s, i)).join("") +
      "</tbody></table>";
    box.querySelectorAll<HTMLElement>("tr.sess-row").forEach((tr) => {
      tr.addEventListener("click", () => {
        const k = tr.getAttribute("data-key")!;
        this.state.openSess[k] = !this.state.openSess[k];
        this.renderSessionsBody(list);
      });
    });
  }

  // 会话行展开画出该 map 的全部键值：字段是动态的，不挑拣。
  private sessionRowHtml(s: SessionInfo, i: number): string {
    const key = String(s.contextKey || `#${i}`);
    const open = !!this.state.openSess[key];
    let html =
      `<tr class="sess-row" data-key="${esc(key)}"><td class="tw">${
        open ? "▾" : "▸"
      }</td><td class="mono">${esc(s.contextKey)}</td><td>${esc(
        s.platform,
      )}</td><td class="mono">${esc(s.taskRef || "—")}</td><td class="muted">${esc(
        ago(s.lastSeenAt),
      )}</td></tr>`;
    if (open) {
      let kv = "";
      for (const [k, v] of Object.entries(s)) {
        const val = typeof v === "string" ? v : JSON.stringify(v);
        kv += `<dt>${esc(k)}</dt><dd>${esc(val)}</dd>`;
      }
      html += `<tr class="detail-row"><td colspan="5"><div class="detail-panel"><dl class="kv">${kv}</dl></div></td></tr>`;
    }
    return html;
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
        this.renderSubagentsBody(list, res.error);
      })
      .catch(() => {
        box.innerHTML = '<div class="empty">守护进程未运行</div>';
      });
  }

  private renderSubagentsBody(list: SubagentEntry[], error?: string): void {
    const box = document.getElementById("subagents")!;
    box.innerHTML =
      '<table><thead><tr><th></th><th>角色</th><th>状态</th><th>PID</th><th>任务</th><th>开始</th><th>事件</th></tr></thead><tbody>' +
      list.map((s) => this.subagentRowHtml(s)).join("") +
      "</tbody></table>" +
      (error ? `<div class="muted" style="padding:8px 14px">${esc(error)}</div>` : "");
    box.querySelectorAll<HTMLElement>("tr.sub-row").forEach((tr) => {
      tr.addEventListener("click", () => {
        const id = tr.getAttribute("data-id")!;
        this.state.openSub[id] = !this.state.openSub[id];
        this.renderSubagentsBody(list, error);
      });
    });
  }

  // 子代理行展开：工具可见集 / message / exitCode / endedAt，
  // 这些字段后端早就返回，只是此前没有画出来。
  private subagentRowHtml(s: SubagentEntry): string {
    const open = !!this.state.openSub[s.id];
    let html =
      `<tr class="sub-row" data-id="${esc(s.id)}"><td class="tw">${
        open ? "▾" : "▸"
      }</td><td>${esc(s.role)}</td><td>${statePill(
        s.state,
      )}</td><td class="mono">${s.pid}</td><td class="mono">${esc(
        s.taskRef || "—",
      )}</td><td class="muted">${esc(ago(s.startedAt))}</td><td class="muted">${
        s.turnCount || 0
      }</td></tr>`;
    if (open) {
      const tools = (s.toolsSeen || []).map((t) => `<span class="tag">${esc(t)}</span>`).join(" ");
      html += `<tr class="detail-row"><td colspan="7"><div class="detail-panel"><dl class="kv">` +
        `<dt>ID</dt><dd>${esc(s.id)}</dd>` +
        `<dt>工具可见集</dt><dd>${tools || "—"}</dd>` +
        `<dt>message</dt><dd>${esc(s.message || "—")}</dd>` +
        `<dt>exitCode</dt><dd>${esc(s.exitCode ?? "—")}</dd>` +
        `<dt>endedAt</dt><dd>${esc(s.endedAt || "—")}</dd>` +
        `</dl></div></td></tr>`;
    }
    return html;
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
          `<div class="sl-row" data-id="${esc(e.id)}"><span class="mono role">${esc(e.role || "—")}</span>` +
          `<span class="pill ${esc(e.event)}">${esc(e.event)}</span>` +
          bar +
          `<span class="muted note">${esc(note)}</span></div>`
        );
      })
      .join("");
    box.innerHTML =
      '<div class="sl-head">最近活动<span class="muted"> · 由守护进程推送，未经刷新</span></div>' +
      rows;
    box.querySelectorAll<HTMLElement>(".sl-row").forEach((row) => {
      row.addEventListener("click", () => {
        const id = row.getAttribute("data-id");
        if (id) this.locateSubagent(id, row);
      });
    });
  }

  // locateSubagent 把活动条点击定位到子代理表对应行并展开（§18.5）。
  // 守护进程不再持有该实例（已结束）时表里无对应行：行内退化为空态提示，
  // 比静默无响应诚实。
  private locateSubagent(id: string, row: HTMLElement): void {
    if (row.classList.contains("sl-missing")) return;
    const target = document.querySelector<HTMLElement>(
      `#subagents tr.sub-row[data-id="${cssEscape(id)}"]`,
    );
    if (!target) {
      row.classList.add("sl-missing");
      row.removeAttribute("data-id");
      row.innerHTML = `<span class="muted">实例 ${esc(id)} 已结束，子代理表中没有对应行。</span>`;
      return;
    }
    target.scrollIntoView({ behavior: "smooth", block: "center" });
    if (!this.state.openSub[id]) {
      this.state.openSub[id] = true;
      this.renderSubagents();
    }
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
