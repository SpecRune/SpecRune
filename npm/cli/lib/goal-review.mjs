import { isProjectPath, requireThat } from "./goal-control.mjs";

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
    levels.push({ base: padding >= 1 && padding <= 4 ? indent : end + 1, paragraphs: levels.at(-1).paragraphs });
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
export function acceptanceCriteria(prd, { includeContinuations = false } = {}) {
  const criteria = [];
  const levels = [{ base: 0 }];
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
    while (indent < levels.at(-1).base) dropped.push(levels.pop());
    const { base } = levels.at(-1);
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
      if (previous?.base === base && previous.kind !== "table") {
        block = previous;
        block.paragraph?.push(item);
      }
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
    const level = levels.at(-1);
    if (!body) {
      block = { kind: "emptyItem", base: level.base };
      continue;
    }
    const context = sameLevel ?? (previous?.lazy ? { kind: "uncertain" } : undefined);
    const end = htmlEnd(body, body === item ? context : undefined);
    if (end) {
      if (!end(body)) html = { end, base: level.base, closed: end === untilBlank && hasClosingTag(body) };
      continue;
    }
    const marker = openingFence(body);
    if (marker) {
      fence = { marker, base: level.base };
      continue;
    }
    let content = body;
    if (heading) {
      active = acceptanceTitle(heading[1]);
    } else if (active && checkbox.test(body)) {
      requireThat(body !== item || !inParagraph, "PRD 验收项无法打断普通段落，请在清单前加空行");
      const check = body !== item && /^\[[ \txX]\][ \t]+(.+)$/s.exec(body);
      const label = check && visibleText(check[1]);
      if (unordered && check) nestedTask = taskBlock(check[1], level.base);
      requireThat(label, nestedTask ? taskHint : "验收项格式不明或没有正文，请先核对 PRD");
      if (includeContinuations) {
        level.paragraphs = [];
        criteria.push(level.paragraphs);
        content = check[1];
      } else criteria.push(label);
    }
    block = textBlock(body, level.base, body === item ? previous : undefined, dropped.at(-1)?.base);
    // 省略列表缩进的普通续行仍属于原段落，后续块可以重新缩进到原列表层级。
    if (block?.lazy) {
      nestedTask = priorTask;
      while (dropped.length) levels.push(dropped.pop());
    }
    // 普通子清单沿用父项，子复选框独立编号。退层后继续归到仍在列表内的那一项。
    const paragraphs = levels.at(-1).paragraphs;
    if (paragraphs && block?.kind === "paragraph") {
      if (body === item && previous?.paragraph) block.paragraph = previous.paragraph;
      else {
        block.paragraph = [];
        paragraphs.push(block.paragraph);
      }
      block.paragraph.push(content);
    }
  }
  requireThat(!html || html.end === untilBlank, htmlHint);
  // 在段落内合并软换行再去除行内注释，保留字面路径中的空格。
  if (includeContinuations) return criteria.map(parts => parts.map(lines => visibleText(lines.join(" "))).filter(Boolean).join("\n"));
  return criteria;
}

// 先确定否定修饰的动作，再区分文件本身和动作的宾语。前置与后置共用同一组规则。
const denial = /(?:禁止|不得|不能|不允许|不可(?:以)?|不要|不应该?|请?勿|(?:必须|需要?|须)不|\b(?:(?:do|must|shall|should|can) (?:not|never)|cannot|(?:do|must|should|ca)n['’]t|never|without)\b)\s*/i;
// “可选”若还带宾语（如 optional: include screenshots），修饰的是附加内容。
const optionalMarker = /(?:(?:可选|备选|非必[须需]|不是必[须需])的?|可省略|\b(?:optional|an alternative|not (?:required|needed|mandatory)))\s*$/i;
const obligation = /(?:(?:是|为)?(?:必需|必交|必选)|必须|需要?|须|应|要|(?:(?:is )?(?:required|mandatory|needed)|must|shall|should)\b)/i;
const requiredMarker = new RegExp("^" + obligation.source, "i");
const predicateStart = new RegExp([denial.source, optionalMarker.source, obligation.source, "都|均"].join("|"), "i");
// 中文无扩展名路径可以紧连要求。单字“要”“应”等也常出现在名称中，不能据此截断。
const markedPredicate = new RegExp("[都均]?(?:" + denial.source + "|必须|需要|必交|可选)");
const predicatePrefix = new RegExp("^(?:" + markedPredicate.source + "|" + predicateStart.source + ")", "i");
const linkLabel = /!?\[(?:[^\[\]\r\n]|\[[^\[\]\r\n]*\])*\]\(/;
// 中文名后紧跟的连词还需下一项的边界。“指南和 手册”可分组，“和平与发展”仍是一个名称。
const markedJoin = new RegExp("(?:以及|并且|[和及与且])(?:\\s*(?:文件|\\./|[`\"'“‘「『（]|" + linkLabel.source +
  "|\\((?![\\p{L}\\p{N}_.-]+\\)/))|" +
  "\\s+(?!" + markedPredicate.source + "|" + predicateStart.source + ")[\\p{L}\\p{N}_*-])", "u");
const markedTail = new RegExp("(?:" + markedPredicate.source + "|" + markedJoin.source + ")", "u");
const pathBoundary = new RegExp("^(?:" + markedTail.source + "|" + predicateStart.source + ")", "iu");
const fileProse = /^(?:[中里内的]$|[中里内]的|用于|作为|以及|[并和及与且或]|后(?:再|继续))/;
const actionJoin = /(?:或[者是]?|以及|并且|[和及与且、]|\b(?:and|or)\b)/i;
const descriptionAction = /(?:说明|描述|列出|解释|\b(?:describe|document|explain|list)\b)/i;
const descriptionVerb = new RegExp("^" + descriptionAction.source, "i");
const literalMark = "\uFFFC";
// “本文件中的字段”和“fields in this file”的主语仍是字段。
const fileReference = /(?:[本该](?:文件|文档)|\bthis (?:file|document)\b)/i;
const fileSubject = new RegExp("(?<!\\b(?:in|of|on|within|inside|from) )" + fileReference.source + "$", "i");
const restrictionJoin = new RegExp(actionJoin.source + "|并|但(?:是)?|\\bbut\\b", "i");
const sameSubject = /^(?:[且并也仍还亦都均]|但(?:是)?|(?:and|but|also|still|both|all)\b\s*)*$/i;
const priority = { description: 1, create: 2, excluded: 3, unclear: 4, forbidden: 5 };

// 主语由角色决定。“字段订单号”和“订单号字段”都不要求名称能被路径扫描器识别。
function restrictionSubject(lead, prefix, content) {
  const predicate = lead.replace(requiredMarker, "").trim();
  if (fileSubject.test(predicate)) return "file";
  if (descriptionVerb.test(predicate) || /(?:哪|如何|怎样|是否|\b(?:which|what|how|whether|that)\b)/i.test(predicate) ||
    (!prefix && namedRole.test(predicate))) return "description";
  if (content) return "create";
  return requiredMarker.test(lead) ? "unclear" : "file";
}

function deniedFileAction(action) {
  const file = /(?:存在|出现|创建|生成|新建|新增|\b(?:exist|present|creat(?:e[ds]?|ing)|generat(?:e[ds]?|ing))\b)/i.exec(action);
  if (file && (!file.index || /^[在于]/.test(action))) {
    const object = action.slice(file.index + file[0].length).trim();
    if (!object || /^(?:[于在]|(?:in|on|at|under)\b)/i.test(object)) return "forbidden";
    // “不得存在错误”约束文件内容。“不得存在于项目内”约束文件本身。
    if (file[0] === "存在" || file[0] === "出现") return "create";
  }
  if (/^(?:修改|更新|交付|提供|modify|modified|modifying|change|changed|changing|edit|edited|touch|touched|required)$/i.test(action)) return "excluded";
  if (/^(?:为空|缺少|缺失|省略|含|有|包含|empty\b|contain\b|include\b|missing\b)/i.test(action)) return "create";
  return "unclear";
}

// 并列动作共享主语，独立禁令重新判定。项内的实际文件限制始终优先于内容说明。
function deniedActions(text, prefix = false, content = false) {
  const first = denial.exec(text);
  if (!first) return;
  let subject = restrictionSubject(text.slice(0, first.index), prefix, content);
  let intent;
  for (const part of text.slice(first.index + first[0].length).split(restrictionJoin)) {
    const marker = denial.exec(part);
    const lead = marker && part.slice(0, marker.index).trim();
    // 两个否定间没有动作分隔，不能把尚未核对的文件限制当作下一个主语的一部分。
    if (lead && !intent && subject === "file") return "unclear";
    if (lead) subject = restrictionSubject(lead, prefix, content);
    const action = part.slice(marker ? marker.index + marker[0].length : 0).trim().replace(/^(?:再|被|be )\s*/i, "");
    if (!action) continue;
    const next = subject === "file" ? deniedFileAction(action) : subject;
    if (!intent || priority[next] > priority[intent]) intent = next;
  }
  if (prefix && (intent === "create" || intent === "description")) return "mention";
  return intent ?? "unclear";
}

const clauseSeparator = /[，,。.;；!?！？\n]/;
const clauseToken = new RegExp("[（()）]|" + clauseSeparator.source, "g");

// 路径之间的完整括注不属于外层连词。下一路径还在括注内时，保留未闭合的前缀。
function outsideNotes(text, notes) {
  if (!/[（(]/.test(text)) return text;
  const parts = [];
  let depth = 0, open, start = 0;
  for (const { 0: char, index } of text.matchAll(/[（()）]/g)) {
    if (char === "（" || char === "(") {
      if (!depth) open = index;
      depth++;
    } else if (depth && --depth === 0) {
      parts.push(text.slice(start, open), " ".repeat(index + 1 - open));
      notes?.push(text.slice(open + 1, index));
      start = index + 1;
    }
  }
  return parts.length ? parts.join("") + text.slice(start) : text;
}

// 嵌套说明不代替父层谓语。明确指回本文件的分句仍需单独核对。
function noteBody(text) {
  const nested = [];
  const outer = outsideNotes(text, nested);
  if (!nested.length) return outer;
  const direct = nested.join("，").split(clauseToken).filter(part => fileReference.test(part));
  return [outer, ...direct].join("，");
}

// 括注里的标点不结束外层分句。保留原偏移，若下一条路径还在括注内，从左括号起留给它。
function deliveryClause(tail) {
  const parts = [], notes = [], additional = [];
  let start = 0, depth = 0, open;
  for (const { 0: char, index } of tail.matchAll(clauseToken)) {
    if (char === "（" || char === "(") {
      if (!depth) open = index;
      depth++;
    } else if (char === "）" || char === ")") {
      if (!depth || --depth) continue;
      const lead = tail.slice(start, open).trim();
      const body = noteBody(tail.slice(open + 1, index));
      if (predicateStart.test(lead) || (!lead && additional.length)) {
        const description = lead ? restrictionSubject(lead, false, false) === "description" : additional.at(-1).description;
        additional.push({ description, text: body });
      } else notes.push(body);
      parts.push(tail.slice(start, open), " ".repeat(index + 1 - open));
      start = index + 1;
    } else if (!depth) {
      parts.push(tail.slice(start, index));
      return { clause: parts.join(""), notes, additional };
    }
  }
  parts.push(tail.slice(start, depth ? open : undefined));
  return { clause: parts.join(""), notes, additional };
}

// 同一文件的前后限定与同一括注里的各分句共享优先级。说明不覆盖文件要求，
// 明确必交和禁止创建的冲突不能按先后顺序裁决。
function combineConditions(first, second) {
  if (!first || !second) return first || second;
  if (first.conflict || second.conflict ||
    (first.intent === "create" && second.intent === "forbidden") ||
    (first.intent === "forbidden" && second.intent === "create")) return { ...first, conflict: true };
  return priority[second.intent] > priority[first.intent] ? second : first;
}

function noteCondition(text, best) {
  for (const part of text.split(clauseSeparator)) {
    best = combineConditions(best, deliveryCondition(requirementText(part), true, false));
  }
  return best;
}

// 这里只接收当前路径一侧的文本。已有后续动作时，前置括注之后的正文留给下一项。
function deliverySuffix(after, hasNext) {
  const tail = after.trimStart().replace(/^[*”’）):：]+/, "").trimStart();
  const { clause, notes, additional } = deliveryClause(tail);
  const note = notes.length && !predicateStart.test(clause);
  // 括注中的各分句都要核对，说明性否定不能遮住后面的文件禁令。
  const length = after.length - tail.length + clause.length - (note ? clause.trimStart().length : 0);
  const linked = !note && clause.length === tail.length && hasNext;
  let best = !note && deliveryCondition(requirementText(clause), false, linked);
  if (notes.length) best = noteCondition(notes.join("，"), best);
  // 逗号两侧共享主语时，后面的禁令和括注同等处理。“也不得创建 B”属于新路径 B。
  let end = clause.length;
  while (/[，,；;]/.test(tail[end])) {
    const next = deliveryClause(tail.slice(end + 1));
    end += next.clause.length + 1;
    const text = requirementText(next.clause) || requirementText(next.notes.join("，"));
    const marker = denial.exec(text);
    if (!marker) break;
    const lead = text.slice(0, marker.index).trim();
    if (!fileReference.test(lead) && ((!best && !lead) || (hasNext && end === tail.length))) break;
    if (!sameSubject.test(lead.replace(fileReference, "").trim())) break;
    additional.push({ text, description: best?.intent === "description" });
    for (const detail of next.additional) additional.push(detail);
  }
  // 既有谓语仍作用于原文件或文件组。追加的创建禁令独立约束写入，
  // “必须存在（不得修改）”及说明字段的限制不能免除原交付要求。
  for (const { description, text } of additional) {
    for (const part of text.split(clauseSeparator)) {
      if (description && !fileReference.test(part)) continue;
      const next = deliveryCondition(requirementText(part), true, false);
      if (next?.intent !== "forbidden") continue;
      const group = next.group || (best?.group && !fileReference.test(part));
      if (!best || best.intent === "description") best = { ...next, group };
      else if (group || !best.forbidden) best.forbidden = group ? "group" : "file";
    }
  }
  if (best) return { ...best, length };
}

function deliveryCondition(text, note, linked) {
  // “文件 A 的第一节必须…”与“文件 A 中必须…”都先划出主语，之后单独判断语气。
  const subject = /^[中里内的]/.test(text) ? text.search(predicateStart) : -1;
  const condition = text.slice(Math.max(0, subject)).replace(/^(?:也|仍|还)|^also /i, "");
  const right = condition.replace(/^(?:都|均)|^(?:both|all) /i, "")
    .replace(/^(必须|需要?|须|应|要)(?:都|均)/, "$1")
    .replace(/^are (?:both |all )?/i, "is ").replace(/^(must|shall|should) (?:both|all) /i, "$1 ");
  const negative = denial.exec(condition);
  const plural = condition !== right || (negative && /[都均]|\b(?:both|all)\b/i.test(condition.slice(0, negative.index)));
  // “A 必须说明如何打开 B”要求 A，B 是内容引用。“A 必须创建 B”仍按后一项操作处理。
  if (linked && deliveryIntent(text, "") !== "mention") return;
  const restriction = deniedActions(right, false, subject > 0);
  if (restriction) {
    if (linked && !["create", "description"].includes(restriction)) return;
    const local = restriction === "forbidden" && fileReference.test(condition);
    const fileAction = restriction === "forbidden" || restriction === "excluded";
    return { intent: restriction, group: !local && (plural || (!note && restriction !== "excluded")), reference: linked, local: note, fileAction };
  }
  if ((!requiredMarker.test(right) && optionalMarker.test(right)) || (note && /^(?:按需|optionally)$/i.test(right)) ||
    /^(?:可省略|(?:必须|需要?|须|应)?保持不变)$/.test(right) ||
    /^(?:无需|不需要|不要求|不必|可不|不)(?:生成|交付|存在|创建|修改|更新|提供)?$/.test(right) ||
    /^(?:may|can) be (?:absent|omitted)$/i.test(right) ||
    /^if (?:needed|necessary|desired)$/i.test(right) || /^(?:must|shall|should) remain unchanged$/i.test(right)) {
    if (linked) return;
    return { intent: "excluded", group: plural, local: true };
  }
  if (requiredMarker.test(right)) {
    const action = right.replace(requiredMarker, "").trim();
    const fileAction = ["forbidden", "excluded"].includes(deniedFileAction(action));
    return { intent: descriptionVerb.test(action) ? "description" : "create", group: !note || plural, reference: linked, local: note, fileAction };
  }
}

const fileMarker = /(?:文件|\b(?:(?:an?|the) )?(?:new )?file(?: named)?)[ \t:：]*$/i;
const referenceLead = /(?:[详参另]?见|参照|参考|参阅|引用|\b(?:see(?: also)?|refer to))$/i;
const either = /^(?:[(（]\s*)?(?:or|或|或者)$/i;
const conditionMarker = /(?:缺失|缺少|当|若|\b(?:if|when|missing))$/i;
const inputUse = /^(?:作为输入|只读|时|as (?:an )?input\b|read-only\b)/i;
const clauseBreak = new RegExp(clauseSeparator.source + "|[（(]|(?:情况下|之[后前]|时)(?=$|" + denial.source + ")", "i");

function deliveryIntent(before, after) {
  const text = before.trim();
  let last = text.length;
  while (last && ":：*“‘（(".includes(text[last - 1])) last--;
  const left = text.slice(0, last).trimEnd();
  const right = after.trim().replace(/^[*”’）):：]+/, "").trimStart();
  const verb = left.replace(fileMarker, "").trimEnd();
  // 条件结束后才是作用在当前路径上的动作。
  const clause = verb.split(clauseBreak).at(-1).trim();
  const restriction = deniedActions(clause, true);
  if (restriction) return restriction;
  if (either.test(left) || either.test(right)) return "alternative";
  if (/\bleave$/i.test(left) && /^unchanged\b/i.test(right)) return "local";
  const create = /(?:新增|新建|添加|创建|生成|交付|提供|\b(?:create|add|generate|deliver|produce|provide|write))$/i;
  if (!create.test(verb) && (inputUse.test(right) || conditionMarker.test(verb) ||
    /(?:读取|输入|\b(?:read(?:ing)?|input))$/i.test(verb) ||
    (/[（(]/.test(left) && referenceLead.test(verb)))) return "reference";
  const prefix = verb.replace(create, "")
    .replace(/(?:修改|更新|写入|\b(?:require|modify|change|edit|touch|include|creating|changing|modifying|touching))$/i, "")
    .trimEnd().replace(/[:：]$/, "").trimEnd();
  if (/(?:可选[项的地]?|按需|\boptional(?:ly)?)$/i.test(prefix)) return "optional";
  if (/(?:备选的?|无需|不必|不用|不要|不需要|不要求|禁止|不得|不能|勿|不再|不应|不|删除|移除)$/.test(prefix) ||
    /\b(?:alternative|not|cannot|(?:do|must|should|ca)n['’]t|never|without|no need (?:to|for)|no changes to|skip|delete|remove)$/i.test(prefix)) return "excluded";
  if (/(?:如何|能否|可以|\b(?:how to|whether to|can|could|may))$/i.test(prefix)) return "mention";
  return create.test(verb) ? "create" : "mention";
}

// 中文动词和助词可与拉丁文件名紧邻，其他字母或数字不能截成独立文件名。
function continuesWord(char, edge) {
  return char && /[\p{L}\p{M}\p{N}]/u.test(char) &&
    !(/\p{Script=Han}/u.test(char) && !/\p{Script=Han}/u.test(edge));
}

// 连写的中文指令属于正文。明确文件标记之后的“文件”“更新”等词属于名称。
function pathPrefix(name, before, contiguous, allowed) {
  if (fileMarker.test(requirementText(before))) return 0;
  // 先消费上一个文件的局部限定，再判断“和”是否为连词。限定也可能直接连着本次匹配。
  let joined = 0;
  if (contiguous) {
    const join = actionJoin.exec(name);
    if (join) {
      const end = join.index + join[0].length;
      const gap = deliveryGap(before + name.slice(0, end), true);
      if (gap.joined || gap.choice) joined = end;
    }
  }
  const rest = name.slice(joined);
  if (allowed.has(rest)) return joined;
  const verb = /^\p{Script=Han}*?(?:新增|新建|添加|创建|生成|交付|提供|修改|更新|写入|删除|移除)(?:(?:或[者是]?|以及|并且|[和及与且])(?:新增|新建|创建|生成|修改|更新))*/u;
  const qualifier = /^(?:可选[项的地]?|备选的?|无需|按需|不必|不要|不需要|禁止|不得|不能|请?勿)/;
  const prefix = rest.startsWith("文件") ? null : verb.exec(rest) ?? qualifier.exec(rest);
  let offset = joined + (prefix?.[0].length ?? 0);
  if (name.startsWith("文件", offset) && name.length > offset + 2 && !allowed.has(name.slice(offset))) offset += 2;
  return name[offset] === "." && !name.startsWith("./", offset) ? joined : offset;
}

const listJoin = /(?:,\s*and|\band|以及|并且|[和及与且、])/i;
const conjunction = new RegExp("^" + listJoin.source + "$", "i");
const pathJoin = new RegExp("(?:" + listJoin.source + "|\\bor|或者?)$", "i");

// 只归一化两个路径之间的正文，不改路径中的空格或下划线。段落边界仍由换行表示。
function requirementText(raw) {
  return raw.replace(/[*_]/g, "").replace(/[^\S\n]+/gu, " ")
    .replace(/(?<=\p{Script=Han}) (?=\p{Script=Han})/gu, "").trim();
}

// 先按括注之外的正文划分两项。连词、后一个文件标记及其间或之后的全部括注
// 都留在右侧。遮蔽时保留偏移，候选资格、分组和两侧的语气共用这条边界。
function deliveryGap(raw, previous, next = true) {
  const text = requirementText(raw);
  const outer = previous && next ? outsideNotes(text) : "";
  const marker = fileMarker.exec(outer);
  const head = outer.slice(0, marker?.index).trimEnd();
  const first = actionJoin.exec(head);
  const join = first && first.index === head.search(/\S/) ? first : pathJoin.exec(head);
  const left = text.slice(0, join?.index ?? marker?.index);
  const suffix = previous ? deliverySuffix(left, next && !join) : undefined;
  // 未消费的正文仍用于识别连接词。“、和谐.md”的“和”属于文件名。
  const offset = suffix?.length ?? 0;
  const rest = (join ? outer.slice(offset, join.index) + text.slice(join.index) : text.slice(offset)).trimStart();
  const closes = /^[）)\s]+/.exec(rest)?.[0] ?? "";
  const notes = [];
  const before = requirementText(outsideNotes(rest.slice(closes.length), notes));
  const local = notes.length ? noteCondition(notes.map(noteBody).join("，")) : undefined;
  const connector = before.replace(fileMarker, "").trimEnd();
  return {
    text, suffix, closes, before, local: local?.intent === "description" ? undefined : local, joined: conjunction.test(connector),
    choice: either.test(connector), comma: /^[，,]$/.test(connector),
  };
}

// 后置“必须存在”约束同一分句内的并列路径。连续逗号可以列举路径，但已受限定的一组在逗号处结束。
// 显式文件标记划出边界。其余候选先看组两端的角色名，点号本身不能区分字段和文件。
const testRole = /(?:单元测试|单测|测试|\b(?:unit )?tests?\b)/i;
const genericTest = new RegExp("^" + testRole.source + "$", "i");
const namedRole = new RegExp("(?:" + testRole.source + "(?:对象| (?:subjects?|targets?)\\b)|字段|函数|方法|(?:命令行)?(?:选项|参数)|\\b(?:fields?|functions?|methods?|options?|flags?|arguments?|parameters?)\\b)", "i");
const symbolRole = new RegExp("(?:" + namedRole.source + "|" + testRole.source + ")", "i");
const symbolPrefix = new RegExp(symbolRole.source + "(?: named| for)?$", "i");
const symbolSuffix = new RegExp("^(?:的)?" + symbolRole.source + "(?!文件| files?\\b)", "i");
const deliveryVerb = /(?:交付|提供|\b(?:deliver|provide))$/i;
const extension = /\.[a-z][\w-]*$/i;
const titleRole = /(?:用例|按钮|菜单项?|提示|标签|文案|\b(?:buttons?|labels?|messages?|menu items?)\b)/i;
const titlePrefix = new RegExp(titleRole.source + "(?: named| called)?$", "i");
const titleSuffix = new RegExp("^(?:的)?" + titleRole.source, "i");
const fileNoun = /(?:(?:单元测试|单测|测试)?文件|(?:unit )?test files?\b)/;
const fileSuffix = new RegExp("^(?:的)?(?:" + fileNoun.source + "|files?\\b)", "i");

// 路径之间的排版已由 requirementText 归一化。冒号只分隔角色标签与名称。
function roleLabel(text) {
  return text.replace(/[:：]$/, "").trimEnd();
}

function classifySymbols(item, matches) {
  for (let start = 0; start < matches.length; start++) {
    const first = matches[start];
    if (!first.untyped) continue;
    // 前一文件的后置要求可能已消费“必须说明字段”，这里仍要看到完整角色。
    // “说明字段user.name”中的中文部分是正文。明确交付或标为文件的中文路径始终按字面核对。
    const delivery = deliveryVerb.test(first.gap.before);
    const head = first.bare && !delivery && /^\p{Script=Han}+(?=[a-z_-])/iu.exec(first.path)?.[0];
    const label = head && symbolPrefix.exec(head);
    const attached = label && (!label.index || descriptionAction.test(head)) ? label : null;
    const prefix = symbolPrefix.exec(roleLabel(first.gap.text)) ?? attached;
    const list = prefix && /s(?: named| for)?$/i.test(prefix[0]);
    let last = start, hasPath = extension.test(first.path);
    // “fields A, B and C”到明确连词才组成一组。末项之后的逗号重新起句。
    for (let i = start + 1; matches[i]?.untyped; i++) {
      const text = roleLabel(matches[i].gap.text);
      if (conjunction.test(text) || either.test(text)) {
        last = i;
        hasPath ||= extension.test(matches[i].path);
      } else if (!list || last > start || text !== ",") break;
    }
    const next = matches[last + 1];
    const after = roleLabel(requirementText(item.slice(matches[last].end, next?.start)));
    // “guide.md 字段 A”中间只有一个角色名，优先留给后面的 A。
    const suffix = symbolSuffix.exec(after);
    const role = prefix || (next?.untyped && suffix?.[0] === after ? null : suffix);
    // “新增 X 的结构测试”点名测试，“在 X 的内容中添加测试”仍需核对已选文件 X。
    const testTitle = /(?:新增|添加|创建|\b(?:add|create))$/i.test(first.gap.before) && /^的\p{Script=Han}*(?:测试|用例)(?!文件)/u.test(after);
    const title = !first.bare && !delivery && !first.marked &&
      (titlePrefix.test(roleLabel(first.gap.before)) || titleSuffix.test(after) || testTitle);
    const fileGroup = (last > start && hasPath) || (next?.gap.joined && !next.untyped);
    if ((!prefix && fileSuffix.test(after)) || (!role && !title && fileGroup)) {
      // 后置文件标记和明确并列路径也能确认组内无扩展名的文件。
      for (let i = start; i <= last; i++) {
        if (isProjectPath(matches[i].path)) matches[i].literalStart = undefined;
      }
    } else if (role || title) {
      // “交付 A 和 B 单测”中的交付动作直接作用于 A。“新增 A 和 B 单测”可共同限定两个测试对象。
      for (let i = delivery ? last : start; i <= last; i++) {
        // “单测”本身也可以指交付物，不能因此豁免已点名的测试文件。
        if ((title || genericTest.test(role[0])) && extension.test(matches[i].path)) continue;
        // 连写时角色仍属于正文，只遮住名称和同组标识符之间的标点。
        const offset = i === start && attached ? head.length : 0;
        matches[i].literalStart = i > start && matches[i - 1].literalStart != null ? matches[i - 1].end : matches[i].start + offset;
      }
    }
    start = last;
  }
}

function maskLiterals(item, matches) {
  // 整组标识符和非路径的行内代码都是字面量。等长替换后，内部的标点与语气不再参与分句。
  const parts = [];
  let offset = 0;
  for (const { literalStart, end } of matches) {
    if (literalStart == null) continue;
    parts.push(item.slice(offset, literalStart), literalMark.repeat(end - literalStart));
    offset = end;
  }
  return parts.join("") + item.slice(offset);
}

// 只在路径之间寻找括号与分句，避免误读代码、链接和路由目录里的标点。
// 参考资料不参与交付，括注内另起的文件动作独立核对，其余限定仍留给外层文件组。
function referenceNotes(item, matches, key) {
  if (!/[（(]/.test(item)) return item;
  const stack = [];
  let offset = 0, visible;
  for (let i = 0; i <= matches.length; i++) {
    const match = matches[i];
    for (const { 0: char, index } of item.slice(offset, match?.start).matchAll(clauseToken)) {
      const pos = offset + index;
      if (/[（(]/.test(char)) {
        stack.push({ start: pos, parts: [{ start: pos + 1, paths: [] }] });
      } else if (stack.length) {
        const note = stack.at(-1);
        note.parts.at(-1).end = pos;
        if (!/[）)]/.test(char)) {
          note.parts.push({ start: pos + 1, paths: [] });
          continue;
        }
        stack.pop();
        if (!note.reference) continue;
        visible ??= item.split("");
        for (const { start, end, paths, keep } of note.parts) {
          if (!paths.length) continue;
          for (const path of paths) path.inNote = true;
          const targets = paths.filter(path => !path.citation);
          if (targets.length) {
            targets[0].gap = deliveryGap(item.slice(start, targets[0].start), false);
            qualifyScope(item, targets, key, end);
          }
          visible.fill(" ", keep ?? start, end);
        }
      }
    }
    if (!match) break;
    offset = match.end;
    const note = stack.at(-1);
    if (!note) continue;
    const part = note.parts.at(-1);
    const gap = match.gap;
    const lead = roleLabel(gap.text).replace(fileMarker, "").trimEnd();
    const direct = referenceLead.exec(lead);
    const joined = matches[i - 1]?.citation && (gap.joined || gap.choice || gap.comma);
    if (direct || joined) {
      const after = requirementText(item.slice(match.end, matches[i + 1]?.start));
      const action = predicatePrefix.test(after);
      requireThat(!direct || !action, key + " 中 " + JSON.stringify(match.path) +
        " 同时带有参考标记和文件要求，请拆分说明与交付要求");
      if (!action) note.reference = match.citation = true;
      // “禁止创建 详见…”省略逗号时，保留参考词之前已经完成的要求。
      if (direct && !part.paths.length) {
        const prefix = item.slice(part.start, match.start);
        const at = prefix.lastIndexOf(direct[0]);
        if (at > 0 && deliveryCondition(requirementText(prefix.slice(0, at)), true, false)) part.keep = part.start + at;
      }
    }
    part.paths.push(match);
  }
  requireThat(!stack.some(note => note.reference), key + " 的参考括注未闭合，请核对括号或拆分要求");
  return visible?.join("") ?? item;
}

function pathCandidates(item, matches, classified) {
  if (!classified) classifySymbols(item, matches);
  item = maskLiterals(item, matches);
  // “不得创建和修改”是并列动作，“包含用法和示例”是正文。完整文件谓语后
  // 若裸名没有独立限定，且不能解释为动作，不能直接丢弃可能的文件。
  if (matches.some(match => match.provisional || match.literalStart != null)) {
    const retained = [];
    for (const [i, match] of matches.entries()) {
      if (match.literalStart != null) continue;
      if (match.provisional && !(matches[i + 1]?.gap ?? deliveryGap(item.slice(match.end), true, false)).suffix) {
        // 完整的动作连接词可能跨过候选起点，例如“或是修改”中的“是”。
        const action = outsideNotes(item.slice(matches[i - 1].end, match.end)).split(actionJoin).at(-1).trim();
        if (!match.gap.suffix.fileAction || predicateStart.test(action) || deniedFileAction(action) !== "unclear") continue;
        match.unclear = true;
      }
      const previous = retained.at(-1);
      if (previous !== matches[i - 1]) match.gap = deliveryGap(item.slice(previous?.end ?? 0, match.start), !!previous);
      retained.push(match);
    }
    matches = retained;
  }
  return { item, matches };
}

function qualifyPaths(text, scan, key) {
  const { item, matches } = scan(text);
  const visible = referenceNotes(item, matches, key);
  if (visible === text && !matches.some(match => match.recheck)) return qualifyScope(item, matches, key);
  // “文件 A（详见 B）和 C”里的 C 从 A 继承文件标记。引用和字面量剔除后按相同规则从原文
  // 识别外层候选，不能只更新已识别路径的间隔。括注内的独立动作按原位置合回。
  const outer = scan(visible, true);
  const paths = qualifyScope(outer.item, outer.matches, key);
  const inner = matches.filter(match => match.inNote && !match.citation);
  return inner.length ? paths.concat(inner).sort((a, b) => a.start - b.start) : paths;
}

function qualifyScope(item, matches, key, end = item.length) {
  const outer = [];
  let scope = { intent: "mention", group: [] };
  for (const [i, match] of matches.entries()) {
    const { before, closes, comma, local } = match.gap;
    const next = matches[i + 1]?.gap ?? deliveryGap(item.slice(match.end, end), true, false);
    const { text: after } = next;
    requireThat(!match.unclear, key + " 中 " + JSON.stringify(match.path) + " 是否为另一份文件不明确，请拆分文件和动作要求");

    // “交付 A（勿修改 B 和 C）和 D”中的 B、C 自成一组，右括号后恢复 A 的交付指令。
    for (const char of closes) if (outer.length && /[）)]/.test(char)) scope = outer.pop();
    if (i && /^[（(][^）)]*$/.test(before)) {
      outer.push(scope);
      scope = { intent: "mention", group: [] };
    }
    const current = match.reference ? "reference" : deliveryIntent(before, after);
    // 输入条件及读取行为的附注不限制文件。直接的禁止创建、禁止修改仍保留。
    const condition = current === "reference" && (conditionMarker.test(before) || inputUse.test(after));
    const following = condition && next.suffix?.intent === "unclear" ? undefined : next.suffix;
    const suffix = combineConditions(following, local);
    const description = suffix?.intent === "description";
    requireThat(!suffix?.conflict, key + " 中 " + JSON.stringify(match.path) + " 的必交与禁止创建要求冲突，请拆分或核对要求");
    requireThat(current !== "unclear" && suffix?.intent !== "unclear", key + " 中 " + JSON.stringify(match.path) +
      " 的否定要求不明确，请拆分文件和内容约束");
    const alternative = current === "alternative";
    const choice = alternative && match.gap.choice;
    const mention = current === "mention" || choice;
    const joined = match.gap.joined || choice;
    if (!mention || !(joined || (comma && scope.enumerating))) scope.group.length = 0;
    scope.enumerating = mention && !joined;
    if (!alternative && current !== "local" && (!mention || (!joined && !comma))) scope.intent = current;

    // 单个可选括注不传递给下一项。只有逗号后继承的弱可选允许声明澄清。
    // “禁止创建 A 或 B”约束两个路径，普通备选不产生全局禁止。
    match.intent = current === "local" || (alternative && !(choice && scope.intent === "forbidden")) ? "excluded" : scope.intent;
    match.forbidden = current === "forbidden" || local?.intent === "forbidden" || !!following?.forbidden;
    if (following?.forbidden === "group") {
      for (const previous of scope.group) previous.forbidden = true;
    }
    match.ambiguous = comma && mention && !suffix && scope.intent === "optional";
    // 逗号之后只有纯列举能继承弱可选。若另有正文但无法判明约束，不可默认为无须交付。
    if (!suffix && (match.ambiguous || scope.group[0]?.ambiguous) && !next.joined) {
      requireThat(!/^[\p{L}\p{N}]/u.test(after.trimStart()), key + " 中 " + JSON.stringify(match.path) +
        " 的交付要求不明确，请拆分可选与必交分句");
    }
    if ((current === "local" || (alternative && !choice)) && ["optional", "excluded", "forbidden"].includes(scope.intent)) {
      scope.intent = "mention";
    }
    if (suffix) {
      if (following?.reference) matches[i + 1].reference = true;
      // 说明本身不推翻明确的外层可选、备选或禁止；逗号后弱继承的可选仍由本组正文澄清。
      const preserve = description && !(current === "mention" && (comma || scope.group[0]?.ambiguous)) &&
        ["optional", "excluded", "forbidden", "reference"].includes(match.intent);
      if (!preserve) match.intent = description ? "create" : suffix.intent;
      if (!preserve && suffix.group && (!alternative || suffix.intent === "forbidden")) {
        for (const previous of scope.group) {
          previous.intent = match.intent;
          previous.ambiguous = false;
        }
      }
      if (!preserve && match.intent === "create") scope.intent = "create";
    }
    if ((suffix && !(description && suffix.local)) || (!mention && !alternative && current !== "create")) scope.group.length = 0;
    else scope.group.push(match);
  }
  return matches;
}

// 引号只划出名称，要求扩大权限还需要文件依据。已选路径仍核对证据，明确的符号和标题统一按角色排除。
function fileCandidate(match, path, gap, marked, previous) {
  const { before } = gap;
  if (match[2] || match[0].includes("/") || extension.test(path)) return true;
  if (match[3]) {
    // 已有明确标记或继承的并列关系，候选资格与后面的句子无关。英文不定冠词后的普通词不算文件名。
    return !/\b(?:an?|one) (?:new )?file$/i.test(before) || !/^[a-z]+$/.test(path);
  }
  if (!match[1] || marked || deliveryVerb.test(before)) return true;
  if (/[()]/.test(path)) return false;
  if (gap.joined || gap.comma || gap.choice) return previous && previous.literalStart == null;
  return !before || ["optional", "excluded", "forbidden"].includes(deliveryIntent(before, ""));
}

// 路径扫描前仅将配对的下划线强调换成星号。引号、代码和链接整体跳过，
// 路径内部的下划线（如 ./__init__.py）以及没有配对的标记仍属于原文。
function pathEmphasis(item, tokens) {
  if (!item.includes("_")) return item;
  const open = [];
  const paired = new Map();
  for (const { 0: token, index } of item.matchAll(tokens)) {
    if (token === "\n") open.length = 0;
    const mark = token[0];
    if (mark !== "_" && mark !== "*") continue;
    const left = item[index - 1] ?? "";
    const end = index + token.length;
    const right = item[end] ?? "";
    const last = open.at(-1);
    const extension = right === "." && /[\p{L}\p{N}_]/u.test(item[end + 1] ?? "");
    if (last?.mark === mark && extension && /^[\p{L}\p{N}-][\p{L}\p{N}_-]*$/u.test(item.slice(last.end, index))) open.pop();
    // 同宽开头也要分别入栈。闭合串从里到外消费，剩余下划线仍留在文件名中。
    let remaining = token.length;
    if (!extension && /\S/.test(left) &&
      (!/[\p{L}\p{N}/\\-]/u.test(right) || pathBoundary.test(item.slice(end)))) {
      while (open.length && remaining) {
        const head = open.at(-1);
        if (head.mark !== mark) break;
        // 若只能闭合文件标记外的一层，文件标记后紧贴裸名的下划线属于名称。
        if (head.name && mark === open.at(-2)?.mark && remaining === open.at(-2).width) {
          open.pop();
          continue;
        }
        if (head.width > remaining || (left === "/" && head.width === remaining)) break;
        paired.set(head.index, head.width);
        remaining -= head.width;
        open.pop();
      }
    }
    if (remaining < token.length) paired.set(index, token.length - remaining);
    else if (/\S/.test(right) &&
      (!/[\p{L}\p{N}./\\-]/u.test(left) || item.startsWith("文件", end))) {
      const name = last && /[\p{L}\p{N}]/u.test(right) && fileMarker.test(item.slice(last.end, index));
      open.push({ mark, index, end, width: token.length, name });
    }
  }
  return paired.size ? item.replace(/_+/g, (mark, index) =>
    paired.has(index) ? mark.slice(paired.get(index)) + "*" : mark) : item;
}

export function deliverables(criteria, writable, { afterReview = false, declared, forbidden = new Map() } = {}) {
  const result = {};
  for (const key of Object.keys(declared ?? {})) {
    requireThat(/^AC[1-9]\d*$/.test(key) && Number(key.slice(2)) <= criteria.length,
      "交付声明包含清单之外的验收编号 " + key + "，请核对 PRD 和 deliverables");
  }
  // 优先取最长的字面路径，避免把 User Guide.md 同时认成 Guide.md。
  const names = [...writable].filter(Boolean).sort((a, b) => b.length - a.length)
    .map(name => name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const quoted = /`[^`]+`|"[^"]+"|(?<!\w)'[^']+'|“[^”]+”|‘[^’]+’|「[^」]+」|『[^』]+』/;
  // 链接按目标识别。标签可以包含 [id]，路径可以包含 (tabs) 或用尖括号包住空格。
  const link = new RegExp(linkLabel.source + /(<[^<>\r\n]+>|(?:[^()\s]|\([^()\s]*\))+)\)/.source);
  const emphasis = new RegExp([quoted.source, link.source, /\\.|_+|\*+|\n/.source].join("|"), "gu");
  // 后缀遇到中文即结束，以免将“指南.md和说明.md”连成一条路径。限制候选长度，避免反复回扫长段落。
  const bare = /(?<!\p{Script=Han})(?:[\w\p{Script=Han}./\-]|\([\w\p{Script=Han}.-]+\)|\[{1,2}[\w\p{Script=Han}.-]+\]{1,2}){1,511}?\.[A-Za-z][\w-]*/u;
  // 先找出原文中的文件依据，再匹配名称。“./”本身也是依据，不能先从正文中消耗掉。
  const namedStart = /(?:\.\/|(?<=文件[\s*:：]{0,16}|\b[Ff]ile(?: named)?[\s*:]{1,16})|(?<=(?:[和及与且、或]|\band|\bor)[\s*]{0,16})(?!文件))/;
  // 文件标记或连词后面还可以有说明。只保留候选，实际标记由完整间隔决定。
  const afterNote = /(?<=[）)][\s*]{0,16})(?!文件|以及|并且|[和及与且、或]|and\b|or\b)/;
  const part = /(?:[\p{L}\p{N}_.\/-]|\([\p{L}\p{N}_.-]+\)(?=\/)|\[{1,2}[\p{L}\p{N}_.-]+\]{1,2})/u;
  const namedEnd = /(?<!\/)(?=$|[。，、,;；!?！？\s*（]|\((?![\p{L}\p{N}_.-]+\)\/)|\.(?!\S)|(?<=[\w\]])(?:以及|并且|[和及与且或]|[中里内]的))/u;
  const named = "(?:" + namedStart.source + "|" + afterNote.source + ")" + part.source + "{1,511}?(?:" + namedEnd.source +
    "|(?<=[\\w\\]\\p{Script=Han}])(?=[中里内的]?" + markedTail.source + "))";
  const startPath = /(?:(?<![\w./\\-])|(?<=\.[A-Za-z][\w-]{0,31})(?=\p{Script=Han})|(?<=\w)(?=以及|并且|[和及与且]))/u;
  const endPath = /(?![\w/\\-]|\.(?=\S))/;
  const beforeFile = "(?!(?:[Aa]n?|[Oo]ne|[Tt]he)\\b)[\\w/-]{1,511}(?=\\s+" + fileNoun.source + ")";
  const pattern = new RegExp("(" + quoted.source + ")|" + link.source + "|" + startPath.source +
    "(?:(?:\\./)?(?:" + [...names, bare.source, beforeFile].join("|") + ")|(" + named + "))" + endPath.source, "gu");
  const allowed = new Set(writable);
  function scan(item, classified = false) {
    const matches = [];
    let scanned = 0;
    for (let match; (match = pattern.exec(item));) {
      const name = match[1] ? match[1].slice(1, -1) : match[2]?.replace(/^<|>$/g, "").split("#", 1)[0] ?? match[0];
      if (match[3] && /^(?:文件|file|named)$/i.test(name)) continue;
      let end = pattern.lastIndex;
      const previous = matches.at(-1);
      const contiguous = previous?.end === scanned;
      const barePath = !match[1] && !match[2] && !match[3];
      const inferred = barePath && !name.startsWith("./") && !allowed.has(name);
      const offset = inferred ? pathPrefix(name, item.slice(scanned, match.index), contiguous, allowed) : 0;
      const start = match.index + offset;
      const raw = name.slice(offset);
      let path = raw.replace(/^\.\//, "");
      const gap = deliveryGap(item.slice(scanned, start), contiguous);
      const explicit = fileMarker.test(gap.before) || raw.startsWith("./");
      const marked = explicit || (contiguous && previous.marked && (gap.joined || gap.choice));
      // bare 可能吞下“文件README和文件guide.md”。只在已有文件标记且未指明完整名称时，从连词处继续。
      if (barePath && marked && !allowed.has(path)) {
        const head = /^(?:[\w/-]+(?=以及|并且|[和及与且])|.+?(?=(?:以及|并且|[和及与且])(?:文件|\.\/)))/.exec(path);
        if (head) {
          end -= path.length - head[0].length;
          pattern.lastIndex = end;
          path = head[0];
        }
      }
      const untyped = !explicit && !match[2] && !name.includes("/");
      const provisional = marked && !explicit && gap.suffix && !gap.suffix.local && !gap.local && !match[1] && !match[2] && !path.includes(".");
      const complete = scanned === (previous?.end ?? 0);
      scanned = end;
      // “本文件中的字段”“来源文件不得修改”的主语和谓语都属于正文。
      if (match[3] && !marked) continue;
      if (match[3] && !raw.startsWith("./") && (fileSubject.test(gap.before) ||
        (item.endsWith("文件", start) && (predicatePrefix.test(path) || fileProse.test(path))))) continue;
      // 未选择的路径只对明显的文件名检查创建指令，不读取文件，也不扩展授权。
      const literal = !allowed.has(path) && (!isProjectPath(path) || !fileCandidate(match, path, gap, marked, previous));
      if (literal && !match[1]) continue;
      // 括注中的字段或参考路径可能遮住前面的文件标记。引号中的裸名要等外层
      // 间隔完整后再决定是否为字面量，已明确的字段与代码仍由角色判定遮蔽。
      const recheck = literal && !classified && previous && /[）)]\s*$/.test(gap.text) && /^[\p{L}\p{N}_-]+$/u.test(path);
      if (!match[1] && !match[2]) {
        if (continuesWord(item[end], item[end - 1]) && !(marked && pathBoundary.test(item.slice(end)))) continue;
        if (!explicit && continuesWord(item[start - 1], item[start]) && start === match.index) {
          if (!gap.joined && !gap.choice && deliveryIntent(gap.before, "") === "mention") continue;
        }
      }
      const fullGap = complete ? gap : deliveryGap(item.slice(previous?.end ?? 0, start), !!previous);
      // “and this file must not exist”中的 this 可能是被跳过的裸词，要看完整间隔才能排除谓语 must。
      if (!match[1] && !match[2] && !/[./]/.test(path) && fileReference.test(fullGap.text) && predicateStart.test(path)) continue;
      matches.push({ start, end, path, marked, provisional, untyped, recheck, bare: !match[1],
        literalStart: literal && !recheck ? start : undefined, gap: fullGap });
    }
    return pathCandidates(item, matches, classified);
  }
  for (const [i, text] of criteria.entries()) {
    const item = pathEmphasis(text, emphasis);
    const key = "AC" + (i + 1);
    const found = new Set();
    const requested = declared?.[key] && new Set(declared[key]);
    for (const { path, intent, ambiguous, forbidden: prohibited } of qualifyPaths(item, scan, key)) {
      if (prohibited || intent === "forbidden") {
        if (!forbidden.has(path)) forbidden.set(path, key);
        if (intent !== "create") continue;
      }
      if (intent === "reference") continue;
      if (intent === "optional" || intent === "excluded") {
        requireThat(ambiguous || !requested?.has(path), key + " 的交付声明与 PRD 中的可选、备选或排除项冲突 " + JSON.stringify(path));
        continue;
      }
      // 复审后保留完整交付要求。旧操作补确认不能补授权，新的收尾另行核对原范围。
      if (allowed.has(path) || (afterReview && intent === "create")) found.add(path);
      else requireThat(intent !== "create", key + " 要求交付未授权的文件，请核对 PRD 或补充 --file " + JSON.stringify(path));
    }
    if (requested) {
      for (const path of found) requireThat(requested.has(path), key + " 的交付声明遗漏了必交文件 " + JSON.stringify(path));
      result[key] = [...requested];
    } else if (found.size) result[key] = [...found];
  }
  // 必须看完整份生效清单，后面的禁止条件也约束前面自动识别或显式声明的交付文件。
  for (const [key, paths] of Object.entries(result)) {
    for (const path of paths) {
      const blocked = forbidden.get(path);
      requireThat(!blocked, key + " 的交付要求与 " + blocked + " 中禁止存在或创建的文件冲突 " + JSON.stringify(path));
    }
  }
  return result;
}

function verifyLocation(location, files, lines = new Map()) {
  const match = /^([^:]+):([1-9]\d*)$/.exec(location);
  requireThat(match && files && Object.hasOwn(files, match[1]), "证据需要已授权的文件和行号");
  const path = match[1];
  const number = Number(match[2]);
  const text = files[path];
  if (!lines.has(path) && typeof text === "string") lines.set(path, text.split(/\r?\n/));
  requireThat(lines.get(path)?.[number - 1]?.trim(), "证据位置不存在或为空行 " + location);
  return { path, number };
}

function claimParts(value, files, lines) {
  const text = line(value);
  const match = /^([^:]+:[1-9]\d*)\s+(\S.*)$/.exec(text);
  requireThat(match, "证据需要文件、行号和具体说明");
  const location = verifyLocation(match[1], files, lines);
  return { ...location, text, normalized: match[1] + " " + match[2].replace(/\s+/g, " ") };
}

export function supportedClaim(value, files) {
  return claimParts(value, files).text;
}

// 检查点仅需保留按交付映射排列的行号。复核时重新读取文件，不依赖评审说明。
export function verifyDeliverables(required, files, locations = {}) {
  requireThat(locations && typeof locations === "object" && !Array.isArray(locations) &&
    Object.keys(locations).length === Object.keys(required).length, "缺少原逐项交付依据，请核对评审");
  const lines = new Map();
  for (const [key, paths] of Object.entries(required)) {
    const numbers = locations[key];
    requireThat(Object.hasOwn(locations, key) && Array.isArray(numbers) && numbers.length === paths.length,
      key + " 的交付文件与评审记录不符");
    for (const [i, path] of paths.entries()) {
      requireThat(Number.isSafeInteger(numbers[i]) && numbers[i] > 0, key + " 需要交付文件 " + path + " 的行号和依据");
      verifyLocation(path + ":" + numbers[i], files, lines);
    }
  }
}

function acceptance(map, { criteria = [], files, deliverables: required = {} }, details) {
  if (!criteria.length && map === undefined) map = {};
  requireThat(map && typeof map === "object" && !Array.isArray(map) &&
    Object.keys(map).length === criteria.length, "缺少逐项验收依据");
  const seen = new Set();
  const lines = new Map();
  const locations = {};
  for (const i of criteria.keys()) {
    const key = "AC" + (i + 1);
    requireThat(Object.hasOwn(map, key), "缺少验收依据 " + key);
    const claims = Array.isArray(map[key]) ? map[key] : [map[key]];
    requireThat(claims.length, "缺少验收依据 " + key);
    const cited = new Map();
    for (const value of claims) {
      const claim = claimParts(value, files, lines);
      requireThat(!seen.has(claim.normalized), "不同验收项需要独立依据");
      seen.add(claim.normalized);
      cited.set(claim.path, claim.number);
      details.push(key + "=" + claim.text);
    }
    if (Object.hasOwn(required, key)) locations[key] = required[key].map(path => cited.get(path));
  }
  verifyDeliverables(required, files, locations);
  if (Object.keys(locations).length) return locations;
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
  const locations = verdict === "green" && acceptance(result.acceptance, evidence, details);
  text += "### Round " + round + "\n" + (details.length ? "Diff: " + details.join(" | ") + "\n" : "") +
    "Reviewer: specrune-check\nOperation: " + state.operation +
    "\nCandidate: " + verdict + "\nVerdict: " + verdict + "\n";
  return { text, open: { count, ids }, ...(locations && { locations }) };
}

export function fixes(result, ids, round, lines, files) {
  requireThat(ids.length > 0 && result && Object.keys(result).length === ids.length, "缺少逐项修复依据");
  return ids.map(id => {
    const { change, proof } = result[id];
    const match = /^([^:]+:[1-9]\d*) +(\S+ +\S.*)$/.exec(line(proof));
    requireThat(match, "Proof 需要文件行号、失败断言和依据");
    verifyLocation(match[1], files);
    requireThat(lines.includes(match[2]), "修复依据与实际验证失败行不一致");
    return "### " + id + "\n- Fix" + round + " fixed: " + line(change) + "\n  Proof: " + line(proof) + "\n";
  }).join("");
}
