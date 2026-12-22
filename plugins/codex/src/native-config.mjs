// req:codex-host#codex-native-plugin
// 只读投影，绝不把投影写回用户配置。把 TOML 字符串和注释与表头分开，
// 避免把多行说明里的示例当成注册，或漏掉带引号的键、跨行的命令。
function stringToken(text, start) {
  const quote = text[start];
  const width = text.startsWith(quote.repeat(3), start) ? 3 : 1;
  const delimiter = quote.repeat(width);
  let i = start + width;
  while (i < text.length) {
    if (text.startsWith(delimiter, i)) {
      // 多行字符串末尾可以有一至两个和分隔符相同的引号。
      if (width === 3) {
        for (let n = 0; n < 2 && text[i + width] === quote; n++) i++;
      }
      let value = text.slice(start + width, i);
      if (width === 3) value = value.replace(/^\r?\n/, "");
      if (quote === '"') {
        value = value.replace(
          /\\(?:[ \t]*\r?\n\s*|u[\da-f]{4}|U[\da-f]{8}|x[\da-f]{2}|.)/gi,
          (escape) => {
            if (escape.includes("\n")) return "";
            if (escape.length > 2) return String.fromCodePoint(parseInt(escape.slice(2), 16));
            return escape === "\\e" ? "\x1b" : JSON.parse('"' + escape + '"');
          },
        );
      }
      return { value, end: i + width };
    }
    if (width === 1 && text[i] === "\n") break;
    i += quote === '"' && text[i] === "\\" ? 2 : 1;
  }
  throw Error("Codex 配置字符串不完整，请核对 config.toml");
}

export function configView(text) {
  let out = "";
  let inline = 0;
  for (let i = 0; i < text.length; ) {
    const c = text[i];
    if (c === "#") {
      const newline = text.indexOf("\n", i);
      if (newline === -1) break;
      i = newline;
    } else if (c === '"' || c === "'") {
      const { value, end } = stringToken(text, i);
      const key = /^[\w-]+$/.test(value) && /^[ \t]*[.=\]]/.test(text.slice(end));
      out += key ? value : JSON.stringify(value);
      i = end;
    } else {
      if (c === "{") inline++;
      if (c === "}") inline--;
      out += inline && c === "\n" ? " " : c;
      i++;
    }
  }
  return out;
}
