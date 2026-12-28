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

// 只消费当前文件的完整后置条件。未闭合的括注或紧接下一路径的操作属于后文。
function optionalSuffix(after, hasNext) {
  const tail = after.trimStart().replace(/^[*”’）):：]+/, "").trimStart();
  const note = /^[（(]([^（）()]*)[）)]/.exec(tail);
  const stop = /[，,。.;；、!?！？\n]|\band\b|[和及与]/i.exec(tail);
  if (!note && !stop && hasNext) return 0;
  const right = (note?.[1] ?? tail.slice(0, stop?.index)).trim();
  if (/^(?:(?:为|是)?(?:可选|备选|非必需|非必须)|可省略|保持不变)$/.test(right) ||
    /^(?:无需|不需要|不要求|不必|可不|不应|不得|不)(?:生成|交付|存在|创建|修改|更新|提供)?$/.test(right) ||
    /^(?:(?:is )?(?:optional|an alternative|not (?:required|needed|mandatory))|(?:may|can) be (?:absent|omitted))$/i.test(right) ||
    /^if (?:needed|necessary|desired)$/i.test(right) ||
    /^(?:must|should) (?:remain unchanged|not (?:exist|be (?:created|modified|changed|required)))$/i.test(right)) {
    return after.length - tail.length + (note?.[0].length ?? right.length);
  }
  return 0;
}

function deliveryIntent(before, after) {
  const left = before.trim().replace(/[:：*“‘（(]+$/, "").trimEnd();
  const right = after.trim().replace(/^[*”’）):：]+/, "").trimStart();
  const either = /^(?:[(（]\s*)?(?:or|或|或者)$/i;
  if (either.test(left) || either.test(right) || (/\bleave$/i.test(left) && /^unchanged\b/i.test(right))) return "local";
  const verb = left.replace(/文件$|\b(?:(?:an?|the) )?(?:new )?file(?: named)?$/i, "").trimEnd();
  const create = /(?:新增|新建|添加|创建|生成|交付|提供|\b(?:create|add|generate|deliver|produce|provide|write))$/i;
  const prefix = verb.replace(create, "")
    .replace(/(?:修改|更新|写入|\b(?:require|modify|change|edit|touch|include|creating|changing|modifying|touching))$/i, "")
    .trimEnd().replace(/[:：]$/, "").trimEnd();
  if (/(?:可选[项的地]?|备选的?|按需|无需|不必|不用|不要|不需要|不要求|禁止|不得|不再|不应|不|删除|移除)$/.test(prefix) ||
    /\b(?:optional(?:ly)?|alternative|not|cannot|(?:do|must|should|ca)n['’]t|never|without|no need (?:to|for)|no changes to|skip|delete|remove)$/i.test(prefix)) return "optional";
  if (/[（(]\s*(?:可选[项的地]?|备选|按需|optional(?:ly)?|if (?:needed|necessary|desired))\s*[）)]$/i.test(prefix)) return "local";
  if (/(?:如何|能否|可以|\b(?:how to|whether to|can|could|may))$/i.test(prefix)) return "mention";
  return create.test(verb) ? "create" : "mention";
}

// 中文动词和助词可与拉丁文件名紧邻，其他字母或数字不能截成独立文件名。
function continuesWord(char, edge) {
  return char && /[\p{L}\p{M}\p{N}]/u.test(char) &&
    !(/\p{Script=Han}/u.test(char) && !/\p{Script=Han}/u.test(edge));
}

export function deliverables(criteria, writable, { afterReview = false } = {}) {
  const result = {};
  // 优先取最长的字面路径，避免把 User Guide.md 同时认成 Guide.md。
  const names = [...writable].sort((a, b) => b.length - a.length)
    .map(name => name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const quoted = /`[^`]+`|"[^"]+"|(?<!\w)'[^']+'|“[^”]+”|‘[^’]+’/;
  // 链接按目标识别。标签可以包含 [id]，路径可以包含 (tabs) 或用尖括号包住空格。
  const link = /!?\[(?:[^\[\]\r\n]|\[[^\[\]\r\n]*\])*\]\((<[^<>\r\n]+>|(?:[^()\s]|\([^()\s]*\))+)\)/;
  const bare = /(?:(?:\[[\w.[\]-]+\]|\([\w.-]+\))\/)?[\w-][\w.()/[\]\-]*\.[A-Za-z][\w-]*/;
  const startPath = /(?<![\w./\\-])(?:\.\/)?/;
  const endPath = /(?![\w/\\-]|\.(?=\S))/;
  const pattern = new RegExp("(" + quoted.source + ")|" + link.source + "|" + startPath.source +
    "(?:" + [...names, bare.source].join("|") + ")" + endPath.source, "gu");
  const allowed = new Set(writable);
  for (const [i, item] of criteria.entries()) {
    const key = "AC" + (i + 1);
    const found = new Set();
    const matches = [];
    for (const match of item.matchAll(pattern)) {
      const name = match[1] ? match[1].slice(1, -1) : match[2]?.replace(/^<|>$/g, "").split("#", 1)[0] ?? match[0];
      const path = name.replace(/^\.\//, "");
      // 未选择的路径只对明显的文件名检查创建指令，不读取文件，也不扩展授权。
      if (!allowed.has(path) && (!/\.[a-z][\w-]*$/i.test(path) || !isProjectPath(path))) continue;
      const start = match.index;
      const end = start + match[0].length;
      if (!match[1] && !match[2]) {
        if (continuesWord(item[end], path.at(-1))) continue;
        if (continuesWord(item[start - 1], path[0]) &&
          deliveryIntent(item.slice(0, start), item.slice(end)) !== "create") continue;
      }
      matches.push({ start, end, path });
    }
    let intent = "mention";
    let cursor = 0;
    for (const [j, { start, end, path }] of matches.entries()) {
      const before = item.slice(cursor, start);
      const after = item.slice(end, matches[j + 1]?.start);
      const suffix = optionalSuffix(after, j + 1 < matches.length);
      cursor = end + suffix;
      const current = deliveryIntent(before, after);
      // 单个文件的括注和后置条件不传递给并列文件。“无需修改 A 和 B”仍按整组处理。
      if (current === "local") {
        if (intent === "optional") intent = "mention";
        continue;
      }
      if (current !== "mention" || !/^(?:and|和|及|与|、|,|，)$/i.test(before.trim())) intent = current;
      if (suffix || intent === "optional") continue;
      // 复审后保留完整交付要求。旧操作补确认不能补授权，新的收尾另行核对原范围。
      if (allowed.has(path) || (afterReview && intent === "create")) found.add(path);
      else requireThat(intent !== "create", key + " 要求交付未授权的文件，请核对 PRD 或补充 --file " + JSON.stringify(path));
    }
    if (found.size) result[key] = [...found];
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
