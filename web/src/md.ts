// 最小安全 markdown 渲染器（零 npm 运行时依赖）。
//
// 安全模型：先整体 HTML 转义，再做有限结构转换——所有行内容在进入任何
// 转换之前已经是转义文本，标签注入无处可活（需求规格 §18.2）。
// 未知语法保留转义后原文（退化安全，不吞内容）。
// 不做：图片、HTML 直通、脚注、任务列表、嵌套列表精排。
// 任何异常由调用方接住退化为 <pre> 转义文本——渲染失败 ≠ 内容丢失。
//
// ponytail: 渲染器没有自动化测试——约束是 npm 仅 vite 一个 devDep，
// 引 vitest 破坏零依赖纪律。升级路径：允许 devDep 时补 vitest +
// XSS 用例集（含 <script>、属性注入、javascript: 变体）。

import { esc } from "./ui";

// LinkResolver 决定一个 markdown 链接的最终渲染形态（需求规格 §18.5）。
// href 已整体转义；text 已转义并应用粗斜体（可能含代码占位符，由渲染器
// 在后续步骤统一还原），可直接放进元素正文。返回完整链接 HTML；返回
// null 交回默认行为（safeHref 放行的前缀渲染为外链 <a target="_blank">，
// 其余保留原文）。安全契约：返回的 HTML 里除 text 之外的动态值必须先经
// esc() 再进属性。
export type LinkResolver = (href: string, text: string) => string | null;

// renderMarkdown 把 markdown 源文渲染为 HTML 字符串。
// 输入被视为完全不可信（规范文件与任务产物都来自仓库工作区）。
// linkResolver 缺省时保持纯外链行为（与既有渲染逐字节兼容）。
export function renderMarkdown(src: string, linkResolver?: LinkResolver): string {
  const lines = esc(src).split(/\r?\n/);
  const out: string[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // 围栏代码块：``` 与 ~~~ 都认（上游模板两种都用过）。
    // 开栏允许带语言标注（```bash，规范文件里最常见），闭合栏按
    // CommonMark 语义必须是裸栏；若只认裸栏作开栏，孤立闭合栏会反过来
    // 新开一个围栏，把文档剩余部分全部吞进代码块。
    // 内部文本已是转义文本，原样保留。
    const fence = line.match(/^(`{3,}|~{3,})/);
    if (fence) {
      // 反引号与波浪线都不是正则元字符，可直接拼进闭合检测
      const close = new RegExp("^" + fence[1][0] + "{3,}\\s*$");
      const body: string[] = [];
      i++;
      while (i < lines.length && !close.test(lines[i])) {
        body.push(lines[i]);
        i++;
      }
      i++; // 跳过闭合围栏；缺失时循环自然结束，内容不丢
      out.push(`<pre class="md-code"><code>${body.join("\n")}</code></pre>`);
      continue;
    }

    // 标题（# ~ ####）
    const h = line.match(/^(#{1,4})\s+(.+)$/);
    if (h) {
      const level = h[1].length;
      out.push(`<h${level}>${inline(h[2], linkResolver)}</h${level}>`);
      i++;
      continue;
    }

    // 分隔线
    if (/^-{3,}$/.test(line.trim())) {
      out.push("<hr>");
      i++;
      continue;
    }

    // 引用：收拢连续的引用行，剥掉标记后按普通段落行处理。
    // 注意整体转义已把 > 变成 &gt;，检测必须落在转义后形态上；
    // 源文里的字面 &gt; 已被二次转义成 &amp;gt;，不会误伤。
    if (/^&gt;\s?/.test(line)) {
      const body: string[] = [];
      while (i < lines.length && /^&gt;\s?/.test(lines[i])) {
        body.push(lines[i].replace(/^&gt;\s?/, ""));
        i++;
      }
      out.push(`<blockquote><p>${body.map((l) => inline(l, linkResolver)).join("<br>")}</p></blockquote>`);
      continue;
    }

    // 表格：当前行以 | 开头且下一行是 |---| 分隔行
    if (/^\s*\|/.test(line) && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const header = splitTableRow(line);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && /^\s*\|/.test(lines[i])) {
        rows.push(splitTableRow(lines[i]));
        i++;
      }
      out.push(
        "<table><thead><tr>" +
          header.map((c) => `<th>${inline(c, linkResolver)}</th>`).join("") +
          "</tr></thead><tbody>" +
          rows
            .map((r) => "<tr>" + header.map((_, c) => `<td>${inline(r[c] ?? "", linkResolver)}</td>`).join("") + "</tr>")
            .join("") +
          "</tbody></table>",
      );
      continue;
    }

    // 无序 / 有序列表：多层缩进按平铺处理（设计的显式取舍）
    if (/^\s*[-*]\s+/.test(line) || /^\s*\d+[.)]\s+/.test(line)) {
      const ordered = /^\s*\d+[.)]\s+/.test(line);
      const items: string[] = [];
      const re = ordered ? /^\s*\d+[.)]\s+/ : /^\s*[-*]\s+/;
      while (i < lines.length && re.test(lines[i])) {
        items.push(inline(lines[i].replace(re, ""), linkResolver));
        i++;
      }
      const tag = ordered ? "ol" : "ul";
      out.push(`<${tag}>${items.map((t) => `<li>${t}</li>`).join("")}</${tag}>`);
      continue;
    }

    // 空行分段
    if (line.trim() === "") {
      i++;
      continue;
    }

    // 段落：连续非空、非块级结构的行合成一段
    const para: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !/^(#{1,4})\s+/.test(lines[i]) &&
      !/^(`{3,}|~{3,})/.test(lines[i]) &&
      !/^&gt;\s?/.test(lines[i]) &&
      !/^\s*[-*]\s+/.test(lines[i]) &&
      !/^\s*\d+[.)]\s+/.test(lines[i])
    ) {
      para.push(inline(lines[i], linkResolver));
      i++;
    }
    if (para.length > 0) {
      out.push(`<p>${para.join("\n")}</p>`);
    } else {
      // 理论不可达（上方各分支已消费所有行型）；保底推进防死循环
      out.push(`<p>${inline(line, linkResolver)}</p>`);
      i++;
    }
  }
  return out.join("\n");
}

// inline 处理行内语法：代码、链接、粗体、斜体。
// 输入已是 HTML 转义文本；这里只叠加结构标签。
function inline(s: string, linkResolver?: LinkResolver): string {
  // 代码 span 先摘出来占位：其内部的 *、[ 等字符不参与后续转换
  const codes: string[] = [];
  s = s.replace(/`([^`]+)`/g, (_m, c: string) => {
    codes.push(c);
    return `\u0000${codes.length - 1}\u0000`;
  });

  // 链接：resolver 优先（§18.5 站内解析），未接手再走 href 白名单前缀
  // （阻断 javascript: 等方案）。转义已把引号变成实体，属性注入无路；
  // href 里出现的 &amp; 是合法实体。
  s = s.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (m, text: string, href: string) => {
    // 粗斜体在 resolver 与默认路径之前统一做掉：站内链接的文本渲染与
    // 外链完全一致，resolver 不必感知行内样式。
    const rich = boldItalic(text);
    if (linkResolver) {
      const html = linkResolver(href, rich);
      if (html !== null) return html;
    }
    if (!safeHref(href)) return m;
    return `<a href="${href}" target="_blank" rel="noreferrer">${rich}</a>`;
  });

  s = boldItalic(s);
  s = s.replace(/\u0000(\d+)\u0000/g, (_m, idx: string) => `<code>${codes[Number(idx)]}</code>`);
  return s;
}

function boldItalic(s: string): string {
  s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  s = s.replace(/\*([^*]+)\*/g, "<em>$1</em>");
  return s;
}

// safeHref 只放行 http(s):、/、./、# 前缀（href 是转义后文本，前缀判断可信）。
function safeHref(href: string): boolean {
  const h = href.toLowerCase();
  return (
    h.startsWith("http://") ||
    h.startsWith("https://") ||
    h.startsWith("/") ||
    h.startsWith("./") ||
    h.startsWith("#")
  );
}

function isTableSeparator(line: string): boolean {
  const cells = splitTableRow(line);
  if (cells.length === 0) return false;
  return cells.every((c) => /^:?-{3,}:?$/.test(c.trim()));
}

function splitTableRow(line: string): string[] {
  let s = line.trim();
  if (s.startsWith("|")) s = s.slice(1);
  if (s.endsWith("|")) s = s.slice(0, -1);
  return s.split("|").map((c) => c.trim());
}

// fallbackHtml 渲染失败时的退化输出：<pre> 转义文本。
export function fallbackHtml(src: string): string {
  return `<pre>${esc(src)}</pre>`;
}
