// 只读示例。使用受信任的 CLI，以用户选择的单个工作树为边界。
import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { isDeepStrictEqual } from "node:util";

export function readWindow(project, previous, env = process.env) {
  const repoRoot = resolve(project);
  const cursor = previous?.epoch ? { epoch: previous.epoch, after: previous.seq } : {};
  const body = Buffer.from(JSON.stringify({ id: 1, method: "workflow.read", params: { repoRoot, ...cursor } }));
  const { status, stdout } = spawnSync(env.SPECRUNE_BIN || "specrune", ["hook-serve"], {
    cwd: repoRoot, env, timeout: 3000, maxBuffer: 1024 * 1024, windowsHide: true,
    input: Buffer.concat([Buffer.from(`Content-Length: ${body.length}\r\n\r\n`), body]),
  });
  if (status !== 0 || !stdout) throw Error("无法读取工作流窗口");
  const split = stdout.indexOf("\r\n\r\n");
  const length = /^Content-Length:\s*(\d+)$/i.exec(stdout.subarray(0, split).toString())?.[1];
  if (split < 0 || Number(length) !== stdout.length - split - 4) throw Error("不完整的工作流响应");
  const reply = JSON.parse(stdout.subarray(split + 4));
  if (reply.id !== 1 || reply.protocol !== 1 || reply.error || !reply.window) {
    throw Error("工作流能力不可用");
  }
  return mergeWindow(previous, reply.window);
}

// 把快照和增量还原成同一个可见窗口。调用方串行请求，出错后丢弃游标。
export function mergeWindow(previous, next) {
  if (next?.schema !== 1 || !Array.isArray(next.events) ||
      typeof next.reset !== "boolean" || typeof next.epoch !== "string" ||
      typeof next.repo !== "string" || !next.repo || typeof next.worktree !== "string" || !next.worktree ||
      (!next.epoch && next.seq !== 0) ||
      !Number.isSafeInteger(next.seq) || !Number.isSafeInteger(next.first) ||
      next.first < 1 || next.first > next.seq + 1 || next.events.length > 256) {
    throw Error("未知或损坏的工作流窗口");
  }
  const { reset, ...window } = next;
  const events = [];
  if (previous && (previous.repo !== next.repo || previous.worktree !== next.worktree)) {
    throw Error("工作树改变，需要重新选择项目");
  }
  // reset 允许用快照跳过缺口，不能把同一个 epoch 的状态倒回去。
  const sameEpoch = previous?.epoch === next.epoch;
  if (sameEpoch && (next.seq < previous.seq || next.first < previous.first)) {
    throw Error("同一窗口收到过时响应");
  }
  if (!reset) {
    if (!sameEpoch || next.first > previous.seq + 1) throw Error("游标失效，需要快照");
    events.push(...previous.events.filter(({ seq }) => seq >= next.first));
  }
  for (const event of next.events) {
    if (!Number.isSafeInteger(event?.seq) || !event.kind || !event.source || !Number.isFinite(Date.parse(event.at))) {
      throw Error("损坏的工作流事件");
    }
    if (sameEpoch && event.seq >= previous.first && event.seq <= previous.seq &&
        !isDeepStrictEqual(previous.events[event.seq - previous.first], event)) {
      throw Error("相同序号出现冲突");
    }
    if (event.seq < next.first + events.length && event.seq >= next.first) {
      if (isDeepStrictEqual(events[event.seq - next.first], event)) continue;
      throw Error("相同序号出现冲突");
    }
    if (event.seq !== next.first + events.length) throw Error("增量不连续");
    events.push(event);
  }
  if (events.length !== next.seq - next.first + 1 || events.length > 256) throw Error("缺少工作流事件");
  return { ...window, events };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    if (!process.argv[2]) throw Error("请指定项目根目录");
    console.log(JSON.stringify(readWindow(process.argv[2]), null, 2));
  } catch (error) {
    console.error("工作流状态未知", error.message);
    process.exitCode = 1;
  }
}
