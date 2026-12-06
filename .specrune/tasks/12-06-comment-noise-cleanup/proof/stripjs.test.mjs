import assert from 'node:assert/strict';
import { test } from 'node:test';
import { analyze } from './stripjs.mjs';

const code = (src) => analyze(src).chunks;
const cmts = (src) => analyze(src).comments;

test('正则里的 // 不是注释', () => {
  assert.deepEqual(code('const r = /a\\/\\/b/; x = 1;'), ['const', 'r', '=', '/a\\/\\/b/', ';', 'x', '=', '1', ';']);
  assert.equal(cmts('const r = /a\\/\\/b/; x = 1;').length, 0);
});

test('字符串里的 /* 不是注释', () => {
  assert.deepEqual(code('const s = "/* x */"; // real'), ['const', 's', '=', '"/* x */"', ';']);
  assert.deepEqual(cmts('const s = "/* x */"; // real').map((c) => c.text), ['// real']);
});

test('模板里的 ${"//"} 与嵌套模板', () => {
  assert.deepEqual(code("const t = `a${'//'}b`; // c"), ['const', 't', '=', '`a${', "'//'", '}b`', ';']);
  assert.deepEqual(code('`x${ `y${z}` }w`'), ['`x${', '`y${', 'z', '}`', '}w`']);
  assert.deepEqual(code('`${ a /* why */ }`'), ['`${', 'a', '}`']);
  assert.deepEqual(cmts('`${ a /* why */ }`').map((c) => c.text), ['/* why */']);
});

test('模板文本空白原样保留', () => {
  assert.deepEqual(code('`a  b\n c`'), ['`a  b\n c`']);
  assert.notDeepEqual(code('`a  b`'), code('`a b`'));
});

test('除号与正则的区分', () => {
  assert.deepEqual(code('(a + b) / 2 // c'), ['(', 'a', '+', 'b', ')', '/', '2']);
  assert.deepEqual(code('return /x/.test(s);'), ['return', '/x/', '.', 'test', '(', 's', ')', ';']);
  assert.deepEqual(code("x = '1' / 2"), ['x', '=', "'1'", '/', '2']);
  assert.deepEqual(code('a[0] / 2'), ['a', '[', '0', ']', '/', '2']);
});

test('只改注释，代码片段不变', () => {
  const a = 'function f(x) {\n  // 说明\n  return x + 1; // 尾注\n}\n';
  const b = 'function f(x) {\n  return x + 1;\n}\n';
  assert.deepEqual(code(a), code(b));
});

test('换行参与比较（ASI）', () => {
  assert.notDeepEqual(code('return\nx'), code('return x'));
  assert.deepEqual(code('return\n// c\nx'), code('return\n\nx'));
});

test('行号与多行块注释', () => {
  const cs = cmts('a;\n/* 多\n行 */ b; // 尾\n');
  assert.deepEqual(cs, [
    { start: 2, end: 3, text: '/* 多\n行 */' },
    { start: 3, end: 3, text: '// 尾' },
  ]);
});

test('shebang 是代码', () => {
  assert.deepEqual(code("#!/usr/bin/env node\nimport x from 'y';"), ['#!/usr/bin/env node', '\n', 'import', 'x', 'from', "'y'", ';']);
});

test('没有空白的相邻 token 仍分开', () => {
  assert.deepEqual(code('a+b(c)'), ['a', '+', 'b', '(', 'c', ')']);
  assert.deepEqual(code('a + b(c)'), ['a', '+', 'b', '(', 'c', ')']);
  assert.deepEqual(code('1.5'), ['1', '.', '5']);
});

test('字符串里的换行转义与引号', () => {
  assert.deepEqual(code("const s = 'a\\\nb'; x = \"it's\";"), ['const', 's', '=', "'a\\\nb'", ';', 'x', '=', '"it\'s"', ';']);
});
