// LSP 风格的 Content-Length 分帧，与守护进程 core/internal/ipc/frame.go 完全对应。
//
// 为什么不用换行分帧：单次注入块可达数十 KB，内容里必然出现换行，换行分帧
// 无法安全解析。格式：`Content-Length: <n>\r\n\r\n<payload 字节>`。

const HEADER_END = "\r\n\r\n";

export function encodeFrame(obj: unknown): Buffer {
  const payload = Buffer.from(JSON.stringify(obj), "utf8");
  const header = `Content-Length: ${payload.length}${HEADER_END}`;
  return Buffer.concat([Buffer.from(header, "utf8"), payload]);
}

// FrameReader 是可重入的增量解析器：把任意切片的 TCP 数据喂给它，
// 它负责拼装出一条条完整消息，通过 onMessage 回调吐出（已经是解析好的对象）。
export class FrameReader {
  private buf = Buffer.alloc(0);
  private onMessage: (msg: Record<string, unknown>) => void;

  // 注意：这里不用 TS 参数属性（constructor(private x)），
  // 因为 jiti / node --experimental-strip-types 只做类型擦除、不转译语法，
  // 参数属性会被原样保留成 `constructor(private onMessage)` 而抛 SyntaxError。
  constructor(onMessage: (msg: Record<string, unknown>) => void) {
    this.onMessage = onMessage;
  }

  feed(chunk: Buffer): void {
    this.buf = Buffer.concat([this.buf, chunk]);
    for (;;) {
      const headerEnd = this.buf.indexOf(HEADER_END);
      if (headerEnd < 0) return; // 头还没收全
      const header = this.buf.subarray(0, headerEnd).toString("utf8");
      const lenMatch = /Content-Length:\s*(\d+)/i.exec(header);
      if (!lenMatch) {
        throw new Error("ipc: 缺少合法的 Content-Length 头");
      }
      const length = parseInt(lenMatch[1], 10);
      const start = headerEnd + HEADER_END.length;
      if (this.buf.length < start + length) return; // 负载还没收全
      const payload = this.buf.subarray(start, start + length);
      this.buf = this.buf.subarray(start + length);
      const msg = JSON.parse(payload.toString("utf8")) as Record<string, unknown>;
      this.onMessage(msg);
    }
  }

  // 仅供测试：一次性解析（不需要流式）。
  static decodeAll(data: Buffer): Record<string, unknown>[] {
    const out: Record<string, unknown>[] = [];
    const r = new FrameReader((m) => out.push(m));
    r.feed(data);
    return out;
  }
}
