// 纯展示辅助函数：转义、字节数、相对时间、状态胶囊。
// 不含任何业务逻辑——状态汇总与数据拉取在 app.ts。

export function esc(s: unknown): string {
  return String(s == null ? "" : s)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

export function bytes(n: number): string {
  n = Number(n) || 0;
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
  return (n / 1048576).toFixed(2) + " MB";
}

export function ago(iso?: string): string {
  if (!iso) return "—";
  const t = Date.parse(iso);
  if (isNaN(t)) return iso;
  const d = Math.floor((Date.now() - t) / 1000);
  if (d < 60) return d + " 秒前";
  if (d < 3600) return Math.floor(d / 60) + " 分钟前";
  if (d < 86400) return Math.floor(d / 3600) + " 小时前";
  return Math.floor(d / 86400) + " 天前";
}

export function statusPill(status?: string): string {
  const s = String(status || "unknown");
  return `<span class="pill ${esc(s)}">${esc(s)}</span>`;
}

export function statePill(state?: string): string {
  const s = String(state || "unknown");
  return `<span class="pill ${esc(s)}">${esc(s)}</span>`;
}
