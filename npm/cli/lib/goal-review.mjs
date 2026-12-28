import { requireThat } from "./goal-control.mjs";

function column(prefix, n = 0) {
  for (const c of prefix) n += c === "\t" ? 4 - n % 4 : 1;
  return n;
}

const listMarker = /^([-*+]|(\d{1,9})[.)])(?:[ \t]+|$)/;

// 同一行可以连续开启多个列表。保留每一层的正文起始列，供后续行退回父项。
function listBody(body, indent, levels, previous) {
  let unordered = false;
  for (;;) {
    const list = listMarker.exec(body);
    if (!list) return { body, unordered };
    // 只有非空的无序项或从 1 开始的有序项能打断同层段落。新项内可以继续嵌套。
    if (list[0] === body || (list[2] && Number(list[2]) !== 1)) {
      requireThat(previous?.kind !== "uncertain", "PRD 中的列表与续行边界不明，请在列表前加空行");
      if (previous?.kind === "paragraph") return { body };
    }
    previous = undefined;
    unordered = !list[2];
    const end = indent + list[1].length;
    indent = column(list[0], indent);
    const padding = indent - end;
    // 空列表项和首行是缩进代码的列表项，都以标记后一列作为正文起点。
    levels.push(padding >= 1 && padding <= 4 ? indent : end + 1);
    if (padding > 4) return { body: null };
    body = body.slice(list[0].length);
  }
}

const fenceRun = /^(?:`{3,}|~{3,})/;
const thematic = /^([-*_])(?:[ \t]*\1){2,}$/;

function tableCells(row) {
  const cells = row.replace(/\\./g, "_").split("|");
  if (cells.length < 2) return [];
  if (/^[ \t]*$/.test(cells[0])) cells.shift();
  if (/^[ \t]*$/.test(cells.at(-1))) cells.pop();
  return cells;
}

// 只有同层的普通段落能延续到独占一行的行内标签。表格要连同表头、分隔行和数据行判断。
function textBlock(body, base, previous, dropped) {
  if (!body || /^#{1,6}(?:[ \t]|$)/.test(body) || thematic.test(body)) return;
  if (/^(?:>|\[\^[^\]]+\]:)/.test(body)) return { kind: "container", base };
  if (previous?.base === base) {
    if (previous.kind === "paragraph" && /^(?:=+|-+)$/.test(body)) return;
    if (body.includes("|")) {
      const cells = tableCells(body);
      if (previous.kind === "table" && cells.length) return previous;
      if (previous.kind === "paragraph" && cells.length && cells.every(cell => /^[ \t]*:?-+:?[ \t]*$/.test(cell))) {
        return { kind: cells.length === tableCells(previous.body).length ? "table" : "uncertain", base };
      }
    }
  }
  // 引用或脚注省略前缀时，只有再次缩进到原列表、遇到独占标签或编号才需要明确边界。
  if (previous?.kind === "container" || previous?.kind === "uncertain") {
    return { kind: "uncertain", base, resume: dropped ?? previous.resume };
  }
  if (previous?.kind === "paragraph" && previous.base > base) {
    return { kind: "paragraph", base: previous.base, body, lazy: true };
  }
  return { kind: "paragraph", base, body };
}

// GFM 的原样 HTML 块可跨空行。普通块标签和独占一行的标签到空行结束。
const untilBlank = line => !line;
const blockTags = new Set((
  "address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt " +
  "fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hr html iframe legend li link " +
  "main menu menuitem nav noframes ol optgroup option p param search section summary table tbody td tfoot th thead " +
  "title tr track ul"
).split(" "));
const checkbox = /^(?:>[ \t]*)*(?:(?:[-*+]|\d+[.)])[ \t]*)*\[[ \txX]\]/;
// GFM 属性必须用空白分隔。完整匹配开标签，避免把属性值里的 </...> 当成结束标记。
const attributeName = /[ \t]+[a-z_:][a-z0-9_.:-]*/;
const attributeValue = /[ \t]*=[ \t]*(?:"[^"]*"|'[^']*'|[^\x00-\x20"'=<>`]+)/;
const openTag = `<[a-z][a-z0-9-]*(?:${attributeName.source}(?:${attributeValue.source})?)*`;
const htmlTag = new RegExp(`</([a-z][a-z0-9-]*)[ \\t]*>|${openTag}[ \\t]*/?>`, "gi");
const openQuote = new RegExp(`${openTag}${attributeName.source}[ \\t]*=[ \\t]*("[^"]*|'[^']*)$`, "i");
const tagHint = "PRD 中的 HTML 标签不完整，请核对属性和引号或改用代码围栏";
// GFM 原样块按完整字面标记结束，四种名称可交叉，名称和 > 之间不允许空白。
const rawClose = /<\/(?:pre|script|style|textarea)>/i;
function hasClosingTag(line, raw = false) {
  if (!line.includes("</")) return false;
  let start = 0;
  for (const token of line.matchAll(htmlTag)) {
    // 开标签不完整时，后面的闭标签可能仍在属性的引号里。
    requireThat(!/<[a-z][a-z0-9-]*[ \t][^<>]*=[ \t]*["']/i.test(line.slice(start, token.index)), tagHint);
    if (token[1] && (!raw || rawClose.test(token[0]))) return true;
    start = token.index + token[0].length;
  }
  return false;
}

const htmlHint = "PRD 中的 HTML 示例或注释未在原层级闭合，请补齐结束标记或改用代码围栏";
const rawConflict = "PRD 中的 HTML 属性含原样块结束标记，无法确认验收清单范围，请改用代码围栏";
const checkRawTail = Symbol("checkRawTail");

// 属性里的字面标记在 GFM 中已结束原样块。只接受不会打开嵌套块的正文和明确的单层任务项。
function checkRawText(line, allowItem) {
  const item = allowItem && /^(?:[-*+]|\d{1,9}[.)])[ \t]{1,4}\[[ \txX]\][ \t]+\S/.test(line);
  requireThat(item || /^\p{L}/u.test(line), rawConflict);
}

function rawBlockEnd() {
  let quote;
  let quotedEnd = false;
  let example = false;
  return (line, heading) => {
    if (quotedEnd) {
      if (rawClose.test(line)) {
        requireThat(/^(?:<\/[a-z][a-z0-9-]*[ \t]*>[ \t]*)+$/i.test(line), rawConflict);
        return checkRawTail;
      }
      if (heading) {
        requireThat(!acceptanceTitle(heading[1]), rawConflict);
        example = true;
      } else checkRawText(line, example);
      return false;
    }
    if (quote) {
      const end = line.indexOf(quote);
      requireThat(!rawClose.test(end < 0 ? line : line.slice(0, end)), rawConflict);
      if (end < 0) return false;
      quote = undefined;
    }
    if (hasClosingTag(line, true)) return true;
    quotedEnd = rawClose.test(line);
    if (line.includes("=")) quote = openQuote.exec(line.replace(htmlTag, ""))?.[1][0];
    return false;
  };
}

function htmlEnd(body, previous) {
  if (!body.startsWith("<")) return;
  if (body.startsWith("<!--")) return line => line.includes("-->");
  if (/^<(?:pre|script|style|textarea)(?:[ \t>]|$)/i.test(body)) return rawBlockEnd();
  if (body.startsWith("<![CDATA[")) return line => line.includes("]]>");
  if (body.startsWith("<?")) return line => line.includes("?>");
  if (/^<![a-z]/i.test(body)) return line => line.includes(">");
  const tag = /^<\/?([a-z][a-z0-9-]*)(?=[ \t]|\/?>|$)/i.exec(body);
  if (!tag) return;
  if (blockTags.has(tag[1].toLowerCase())) return untilBlank;
  if (previous?.kind === "paragraph") return;
  const first = body.matchAll(htmlTag).next().value;
  requireThat(first?.index === 0, tagHint);
  if (first[0].length !== body.length) return;
  requireThat(previous?.kind !== "uncertain", "PRD 中的 HTML 标签与段落边界不明，请在标签前加空行或改用代码围栏");
  return untilBlank;
}

function openingFence(body) {
  const marker = fenceRun.exec(body)?.[0];
  if (marker && (marker[0] === "~" || !body.slice(marker.length).includes("`"))) return marker;
}

const taskHint = "PRD 验收项的复选框后又开启了 Markdown 块，请拆成独立清单或先写普通正文";

// GFM 无序项的复选框后可以再开块。编号本身可保留，直到后续缩进进入这个块。
function taskBlock(text, base) {
  const list = listMarker.exec(text);
  // 标记后至少一列才是内层正文，相对外层缩进四列则还可能是代码。
  if (list) return { base, limit: base + Math.min(4, list[1].length + 1) };
  if (openingFence(text) || htmlEnd(text) || textBlock(text, base)?.kind !== "paragraph") return { base, limit: base };
}

// 行内注释只影响当前标题或条目的可见文字，不跨行遮住新的 Markdown 块。
function visibleText(text) {
  let code;
  let start = 0;
  let visible = "";
  for (const { 0: token, index } of text.matchAll(/\\.|`+|<!--/g)) {
    if (index < start) continue;
    if (code) {
      if (token === code) code = undefined;
    } else if (token[0] === "`") code = token;
    else if (token === "<!--") {
      visible += text.slice(start, index);
      const end = text.indexOf("-->", index + 4);
      start = end < 0 ? text.length : end + 3;
    }
  }
  return (visible + text.slice(start)).trim();
}

function acceptanceTitle(text) {
  const title = visibleText(text).replace(/^\d+(?:\.\d+)*[.)]?[ \t]+/, "").replace(/[ \t]+#+$/, "");
  const match = /^(?:acceptance criteria|验收标准)(?:[ \t]*(?:\(([^()（）]+)\)|（([^()（）]+)）))?$/iu.exec(title);
  if (!match) return false;
  return (match[1] ?? match[2])?.trim() !== "";
}

// 沿用 PRD 二级标题和任务清单约定。忽略示例代码，保留已勾选条目，按出现顺序编号。
export function acceptanceCriteria(prd) {
  const criteria = [];
  const levels = [0];
  let active = false;
  let fence;
  let html;
  let rawTail = false;
  let nestedTask;
  let block;
  for (const raw of prd.replace(/^\uFEFF/, "").split(/\r\n?|\n/)) {
    const previous = block;
    block = undefined;
    const prefix = /^[ \t]*/.exec(raw)[0];
    const indent = column(prefix);
    // 块结构只认 ASCII 空格和制表符。标题和条目的可见正文另由 visibleText 去空白。
    let tail = raw.length;
    while (tail > prefix.length && (raw[tail - 1] === " " || raw[tail - 1] === "\t")) tail--;
    const item = raw.slice(prefix.length, tail);
    if (html?.end === untilBlank && (!item || indent < html.base)) html = undefined;
    if (!item) {
      if (previous?.kind === "emptyItem") levels.pop();
      if (previous?.resume) block = { kind: "blank", resume: previous.resume };
      rawTail = false;
      continue;
    }
    requireThat(!previous?.resume || indent < previous.resume, "PRD 中列表续行归属不明，请对齐缩进或在新段落前加空行");
    const priorTask = nestedTask;
    nestedTask = undefined;
    if (priorTask && indent >= priorTask.base) {
      // 新列表标记若还未达到内层正文列，就是层级明确的兄弟项。
      requireThat(indent < priorTask.limit && listMarker.test(item), taskHint);
    }
    // 独占的闭标签本身也可能开启一个到空行才结束的 HTML 块。
    if (rawTail) checkRawText(item, true);
    // 列表内的围栏随列表项结束。顶层或列表正文再缩进四列就是代码，不能开关围栏。
    const dropped = [];
    while (indent < levels.at(-1)) dropped.push(levels.pop());
    const base = levels.at(-1);
    const heading = base === 0 && indent < 4 && /^##[ \t]+(.+)$/s.exec(item);
    if (html) {
      requireThat(base === html.base, htmlHint);
      if (html.end === untilBlank) {
        requireThat(!html.closed || !checkbox.test(item), "请在 PRD 的 HTML 示例与验收清单之间加空行");
        html.closed ||= hasClosingTag(item);
      }
      const end = html.end(item, heading);
      if (end) html = undefined;
      rawTail = end === checkRawTail;
      continue;
    }
    if (indent - base >= 4) {
      // 缩进代码不能打断已有段落。
      if (previous?.base === base && previous.kind !== "table") block = previous;
      continue;
    }
    if (fence && base === fence.base) {
      if (item.startsWith(fence.marker) && fenceRun.exec(item)?.[0] === item) fence = undefined;
      continue;
    }
    fence = undefined;
    if (thematic.test(item)) continue;
    const sameLevel = previous?.base === base ? previous : undefined;
    const inParagraph = sameLevel?.kind === "paragraph";
    requireThat(!active || base !== 0 || !inParagraph || item !== "-",
      "PRD 验收节内的单横线含义不明，请在列表前加空行或用 ## 明确标题");
    const { body, unordered } = listBody(item, indent, levels, priorTask ? undefined : sameLevel);
    if (body === null) continue;
    if (!body) {
      block = { kind: "emptyItem", base: levels.at(-1) };
      continue;
    }
    const context = sameLevel ?? (previous?.lazy ? { kind: "uncertain" } : undefined);
    const end = htmlEnd(body, body === item ? context : undefined);
    if (end) {
      if (!end(body)) html = { end, base: levels.at(-1), closed: end === untilBlank && hasClosingTag(body) };
      continue;
    }
    const marker = openingFence(body);
    if (marker) {
      fence = { marker, base: levels.at(-1) };
      continue;
    }
    if (heading) {
      active = acceptanceTitle(heading[1]);
    } else if (active && checkbox.test(body)) {
      requireThat(body !== item || !inParagraph, "PRD 验收项无法打断普通段落，请在清单前加空行");
      const check = body !== item && /^\[[ \txX]\][ \t]+(.+)$/s.exec(body);
      const label = check && visibleText(check[1]);
      if (unordered && check) nestedTask = taskBlock(check[1], levels.at(-1));
      requireThat(label, nestedTask ? taskHint : "验收项格式不明或没有正文，请先核对 PRD");
      criteria.push(label);
    }
    block = textBlock(body, levels.at(-1), body === item ? previous : undefined, dropped.at(-1));
    // 省略列表缩进的普通续行仍属于原段落，后续块可以重新缩进到原列表层级。
    if (block?.lazy) {
      nestedTask = priorTask;
      while (dropped.length) levels.push(dropped.pop());
    }
  }
  requireThat(!html || html.end === untilBlank, htmlHint);
  return criteria;
}

function verifyLocation(location, files) {
  const match = /^(\S+):([1-9]\d*)$/.exec(location);
  requireThat(match && files && Object.hasOwn(files, match[1]), "证据需要已授权的文件和行号");
  const text = files[match[1]];
  requireThat(typeof text === "string" && text.split(/\r?\n/)[Number(match[2]) - 1]?.trim(),
    "证据位置不存在或为空行");
}

export function supportedClaim(value, files) {
  const claim = line(value);
  const match = /^(\S+)\s+(\S.*)$/.exec(claim);
  requireThat(match, "证据需要文件、行号和具体说明");
  verifyLocation(match[1], files);
  return claim;
}

function acceptance(map, { criteria = [], files }) {
  if (!criteria.length && map === undefined) return [];
  requireThat(map && typeof map === "object" && !Array.isArray(map) &&
    Object.keys(map).length === criteria.length, "缺少逐项验收依据");
  const seen = new Set();
  return criteria.map((_, i) => {
    const key = "AC" + (i + 1);
    requireThat(Object.hasOwn(map, key), "缺少验收依据 " + key);
    const claim = supportedClaim(map[key], files);
    const normalized = claim.replace(/\s+/g, " ");
    requireThat(!seen.has(normalized), "不同验收项需要独立依据");
    seen.add(normalized);
    return key + "=" + claim;
  });
}

function line(value) {
  requireThat(typeof value === "string" && value.trim() && value.length <= 2048 &&
    !/[\x00-\x1f\x7f\u2028\u2029]|<!--/.test(value), "无效的单行证据");
  return value.trim();
}

export function review(result, state, open, passed, evidence = {}) {
  const { verdict, findings, verified } = result;
  const reopened = result.reopened ?? {};
  requireThat(["red", "green"].includes(verdict) && Array.isArray(findings) &&
    verified && typeof verified === "object" && !Array.isArray(verified) &&
    typeof reopened === "object" && !Array.isArray(reopened), "评审响应无效");
  let count = open.count;
  const ids = [];
  const round = (state.round ?? 0) + 1;
  let text = "";
  requireThat(Object.keys(verified).length + Object.keys(reopened).length === open.ids.length, "缺少准确的复验结论");
  for (const id of open.ids) {
    const ok = Object.hasOwn(verified, id);
    requireThat(ok !== Object.hasOwn(reopened, id), "复验结论冲突");
    if (!ok) ids.push(id);
    text += "### " + id + "\n- R" + round + (ok ? " verified: " + line(verified[id]) : " reopened: " + line(reopened[id])) + "\n";
  }
  for (const finding of findings) {
    const id = "F" + (++count);
    const location = line(finding.location);
    verifyLocation(location, evidence.files);
    const severity = finding.severity ?? "major";
    requireThat(["blocker", "major", "minor", "nit"].includes(severity), "无效的问题级别");
    text += "### " + id + " · " + severity + " · " + location + "\nEvidence: " + line(finding.evidence) +
      "\n- R" + round + " open: " + line(finding.reason) + "\n";
    if (finding.defer === undefined) ids.push(id);
    else {
      requireThat(severity === "minor" || severity === "nit", "不得推迟阻断或重大问题");
      text += "- R" + round + " deferred: " + line(finding.defer) + "\n";
    }
  }
  requireThat(verdict === (ids.length ? "red" : "green") && (ids.length || passed),
    "未通过验收或候选结论与问题不一致");
  const details = [];
  if (evidence.head) details.push("base=" + evidence.head, "verification=" + evidence.digest);
  if (verdict === "green") details.push(...acceptance(result.acceptance, evidence));
  text += "### Round " + round + "\n" + (details.length ? "Diff: " + details.join(" | ") + "\n" : "") +
    "Reviewer: specrune-check\nOperation: " + state.operation +
    "\nCandidate: " + verdict + "\nVerdict: " + verdict + "\n";
  return { text, open: { count, ids } };
}

export function fixes(result, ids, round, lines, files) {
  requireThat(ids.length > 0 && result && Object.keys(result).length === ids.length, "缺少逐项修复依据");
  return ids.map(id => {
    const { change, proof } = result[id];
    requireThat(/^\S+:[1-9]\d* +\S+ +\S.*$/.test(line(proof)), "Proof 需要文件行号、失败断言和依据");
    verifyLocation(line(proof).split(" ")[0], files);
    const assertion = line(proof).replace(/^\S+ +/, "");
    requireThat(lines.includes(assertion), "修复依据与实际验证失败行不一致");
    return "### " + id + "\n- Fix" + round + " fixed: " + line(change) + "\n  Proof: " + line(proof) + "\n";
  }).join("");
}
