// stripjs —— JS/MJS/CJS/TS 源码的词法级注释剥离。
//
// analyze(src) 返回：
//   chunks   代码态按空白切出的片段序列；字符串、模板字面量、正则字面量各算一个片段，内部空白原样保留
//   comments [{start, end, text}]，行号为 1 起
//
// 不建语法树，只保证一件事：只改注释 ⇒ chunks 不变。

const REGEX_KEYWORDS = new Set([
  'return', 'typeof', 'instanceof', 'in', 'of', 'new', 'delete', 'void',
  'do', 'else', 'case', 'yield', 'await', 'throw',
]);

function isRegexStart(prev) {
  if (prev === '') return true;
  if (/^[A-Za-z_$][\w$]*$/.test(prev)) return REGEX_KEYWORDS.has(prev);
  const c = prev[prev.length - 1];
  if (c === ')' || c === ']' || c === "'" || c === '"' || c === '`') return false;
  if (/[0-9]/.test(c)) return false;
  return true;
}

function countNewline(text, line) {
  for (const ch of text) if (ch === '\n') line++;
  return line;
}

export function analyze(src) {
  const n = src.length;
  const chunks = [];
  const comments = [];
  const stack = [{ mode: 'code' }];
  let buf = '';
  let line = 1;
  let prev = '';
  let i = 0;

  const flush = () => {
    if (buf !== '') {
      chunks.push(buf);
      buf = '';
    }
  };
  // 代码态的换行是一个片段（连续换行合并）：ASI 只认有没有换行，不认几个
  const newline = () => {
    if (chunks[chunks.length - 1] !== '\n') chunks.push('\n');
  };
  const peek = (k) => src[i + k];

  while (i < n) {
    const top = stack[stack.length - 1];
    const c = src[i];

    if (top.mode === 'tmpl') {
      if (c === '\\') {
        buf += src.slice(i, i + 2);
        line = countNewline(src.slice(i, i + 2), line);
        i += 2;
        continue;
      }
      if (c === '`') {
        buf += '`';
        flush();
        stack.pop();
        prev = '`';
        i += 1;
        continue;
      }
      if (c === '$' && peek(1) === '{') {
        buf += '${';
        flush();
        stack.push({ mode: 'brace', depth: 1 });
        prev = '';
        i += 2;
        continue;
      }
      buf += c;
      if (c === '\n') line++;
      i++;
      continue;
    }

    if (top.mode === 'brace' && c === '}') {
      top.depth--;
      if (top.depth === 0) {
        flush();
        stack.pop();
        buf = '}';
        prev = '';
        i += 1;
        continue;
      }
    }

    if (c === '/' && peek(1) === '/') {
      flush();
      const start = i;
      while (i < n && src[i] !== '\n') i++;
      comments.push({ start: line, end: line, text: src.slice(start, i) });
      continue;
    }
    if (c === '/' && peek(1) === '*') {
      flush();
      const start = i;
      const startLine = line;
      i += 2;
      while (i < n && !(src[i] === '*' && peek(1) === '/')) {
        if (src[i] === '\n') line++;
        i++;
      }
      i = Math.min(i + 2, n);
      comments.push({ start: startLine, end: line, text: src.slice(start, i) });
      if (line > startLine) newline();
      continue;
    }
    if (c === '/' && isRegexStart(prev)) {
      flush();
      const start = i;
      let inClass = false;
      i += 1;
      while (i < n) {
        const d = src[i];
        if (d === '\\') {
          i += 2;
          continue;
        }
        if (d === '\n') break;
        if (inClass) {
          if (d === ']') inClass = false;
        } else if (d === '[') {
          inClass = true;
        } else if (d === '/') {
          i += 1;
          break;
        }
        i += 1;
      }
      while (i < n && /[a-z]/i.test(src[i])) i++;
      const text = src.slice(start, i);
      line = countNewline(text, line);
      chunks.push(text);
      prev = 'RegExp';
      continue;
    }
    if (c === "'" || c === '"') {
      flush();
      const start = i;
      i += 1;
      while (i < n) {
        const d = src[i];
        if (d === '\\') {
          i += 2;
          continue;
        }
        if (d === c) {
          i += 1;
          break;
        }
        if (d === '\n') break;
        i += 1;
      }
      const text = src.slice(start, i);
      line = countNewline(text, line);
      chunks.push(text);
      prev = c;
      continue;
    }
    if (c === '`') {
      flush();
      stack.push({ mode: 'tmpl' });
      buf = '`';
      prev = '';
      i += 1;
      continue;
    }
    if (c === '\n') {
      flush();
      newline();
      line++;
      i += 1;
      continue;
    }
    if (/\s/.test(c)) {
      flush();
      i += 1;
      continue;
    }
    if (c === '#' && i === 0 && peek(1) === '!') {
      flush();
      const start = i;
      while (i < n && src[i] !== '\n') i++;
      chunks.push(src.slice(start, i));
      prev = 'shebang';
      continue;
    }
    if (top.mode === 'brace' && c === '{') top.depth++;

    if (/[\w$]/.test(c)) {
      // 标识符 / 数字是一个片段；相邻的两个标识符之间没有空白也算两个
      if (buf !== '' && !/[\w$]/.test(buf[buf.length - 1])) flush();
      prev = /[\w$]/.test(prev) ? prev + c : c;
    } else {
      // 标点逐字成片段：a+b 与 a + b 等价，= - 与 -= 不等价
      flush();
      prev = c;
    }
    buf += c;
    i += 1;
  }
  flush();
  return { chunks, comments };
}

// stripComments —— 供 YAML 等按行计的文件使用：去掉整行注释与行尾注释（引号外的 ` #`）。
export function stripLineComments(text, marker) {
  const out = [];
  for (const raw of text.split('\n')) {
    if (raw.trimStart().startsWith(marker)) continue;
    let quote = '';
    let cut = raw.length;
    for (let k = 0; k < raw.length; k++) {
      const ch = raw[k];
      if (quote) {
        if (ch === quote) quote = '';
        continue;
      }
      if (ch === "'" || ch === '"') {
        quote = ch;
        continue;
      }
      if (ch === marker && (k === 0 || /\s/.test(raw[k - 1]))) {
        cut = k;
        break;
      }
    }
    const kept = raw.slice(0, cut).trimEnd();
    if (kept !== '') out.push(kept);
  }
  return out;
}
