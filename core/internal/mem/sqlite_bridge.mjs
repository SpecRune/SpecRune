// mem 的 SQLite 行级桥接（内嵌进 Go 二进制，经 node 子进程运行）。
//
// 只做两件事：以只读方式打开源库（或读写打开 Go 复制出来的临时副本），
// 以及按 Go 的请求执行 sqlite_master 列表/全表扫描并流式返回行。schema
// 校验、行解析、指纹与重试、临时副本策略都在 Go 侧，这里不重复任何平台逻辑。
//
// 协议：stdin/stdout 上每行一个 JSON。
//   请求  {"op":"open","path":...,"readWrite":bool}
//        {"op":"probe"} / {"op":"tables"}
//        {"op":"scan","table":...}  → {ok:true} 头部，每行 {ok:true,row:{...}}，收尾 {ok:true,done:true}
//        {"op":"close"}
//   响应  {"ok":true,...} 或 {"ok":false,"errcode":...,"errstr":...,"message":...}

import { DatabaseSync } from 'node:sqlite';
import { Buffer } from 'node:buffer';
import { writeSync } from 'node:fs';
import { createInterface } from 'node:readline';

let db = null;

function emit(value) {
  const data = Buffer.from(JSON.stringify(value) + '\n', 'utf8');
  let offset = 0;
  while (offset < data.length) {
    offset += writeSync(1, data, offset, data.length - offset);
  }
}

function sqliteError(err) {
  return {
    ok: false,
    errcode: typeof err?.errcode === 'number' ? err.errcode : -1,
    errstr: typeof err?.errstr === 'string' ? err.errstr : '',
    message: err instanceof Error ? err.message : String(err),
  };
}

function encodeValue(value) {
  if (value === null || value === undefined) return null;
  if (value instanceof Uint8Array) return { $blob: Buffer.from(value).toString('base64') };
  if (typeof value === 'bigint') return Number(value);
  if (typeof value === 'number' && !Number.isFinite(value)) return { $float: String(value) };
  return value;
}

function quoteIdent(name) {
  return '"' + String(name).replaceAll('"', '""') + '"';
}

function encodeRow(row) {
  const out = {};
  for (const key of Object.keys(row)) out[key] = encodeValue(row[key]);
  return out;
}

function handle(request) {
  switch (request.op) {
    case 'open': {
      db = new DatabaseSync(request.path, { readOnly: !request.readWrite });
      emit({ ok: true });
      return 'continue';
    }
    case 'probe': {
      if (db === null) throw new Error('database is not open');
      db.prepare('SELECT count(*) AS n FROM sqlite_master').get();
      emit({ ok: true });
      return 'continue';
    }
    case 'tables': {
      if (db === null) throw new Error('database is not open');
      const rows = db
        .prepare("SELECT name, rootpage, sql FROM sqlite_master WHERE type = 'table'")
        .all();
      const tables = rows.map((row) => ({
        name: String(row.name ?? ''),
        rootpage: Number.isFinite(Number(row.rootpage)) ? Number(row.rootpage) : 0,
        sql: String(row.sql ?? ''),
      }));
      emit({ ok: true, tables });
      return 'continue';
    }
    case 'scan': {
      if (db === null) throw new Error('database is not open');
      const stmt = db.prepare('SELECT * FROM ' + quoteIdent(request.table));
      stmt.setReadBigInts(true);
      emit({ ok: true });
      for (const row of stmt.iterate()) emit({ ok: true, row: encodeRow(row) });
      stmt.close();
      emit({ ok: true, done: true });
      return 'continue';
    }
    case 'close': {
      if (db !== null) {
        db.close();
        db = null;
      }
      emit({ ok: true });
      return 'exit';
    }
    default:
      throw new Error('unknown bridge operation: ' + String(request.op));
  }
}

const lines = createInterface({ input: process.stdin, crlfDelay: Infinity });
let openFailed = false;

for await (const line of lines) {
  if (line.trim() === '') continue;
  let request;
  try {
    request = JSON.parse(line);
    if (handle(request) === 'exit') break;
  } catch (err) {
    emit(sqliteError(err));
    if (request?.op === 'open') {
      openFailed = true;
      break;
    }
  }
}

if (db !== null) {
  try {
    db.close();
  } catch {
    // 进程退出时关闭失败无需处理。
  }
}
process.exit(openFailed ? 1 : 0);
