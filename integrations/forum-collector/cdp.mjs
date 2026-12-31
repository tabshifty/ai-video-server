import { setTimeout as sleep } from 'node:timers/promises';

export async function getJson(address) {
  const response = await fetch(address, {signal: AbortSignal.timeout(4000), redirect: 'error'});
  if (!response.ok) throw Error('本机调试接口不可用');
  return response.json();
}

// 每次只连接所属浏览器或专用标签。禁止将站点响应拼成调试地址。
export async function withWsSession(address, run, timeout = 45000) {
  if (!/^ws:\/\/127\.0\.0\.1:(9333|9222)\/devtools\/(browser|page)\/[\w-]+$/.test(address)) {
    throw Error('无效的调试地址');
  }
  const ws = new WebSocket(address);
  const pending = new Map(), events = [];
  let next = 0, timer;
  const failed = new Promise((_, reject) => {
    timer = setTimeout(() => reject(Error('调试操作超时')), timeout);
    ws.onclose = ws.onerror = () => reject(Error('调试连接断开'));
  });
  const ready = new Promise(resolve => { ws.onopen = resolve; });
  ws.onmessage = ({data}) => {
    const msg = JSON.parse(data);
    const entry = pending.get(msg.id);
    if (entry) {
      pending.delete(msg.id);
      if (msg.error) entry.reject(Error(entry.method + ' 调用失败'));
      else entry.resolve(msg.result);
    } else if (msg.method?.startsWith('Network.') && events.length < 3000) events.push(msg);
  };
  function send(method, params = {}) {
    return new Promise((resolve, reject) => {
      const id = ++next;
      pending.set(id, {method, resolve, reject});
      ws.send(JSON.stringify({id, method, params}));
    });
  }
  try {
    await Promise.race([ready, failed]);
    return await Promise.race([run({send, events}), failed]);
  } finally {
    clearTimeout(timer);
    for (const entry of pending.values()) entry.reject(Error('已断开调试连接'));
    ws.close();
  }
}

export const wsRequest = (address, method, params, timeout = 12000) =>
  withWsSession(address, ({send}) => send(method, params), timeout);

export async function evaluate(address, expression, timeout) {
  const result = await wsRequest(address, 'Runtime.evaluate', {
    expression, returnByValue: true, awaitPromise: true,
  }, timeout);
  if (result.exceptionDetails) throw Error('页面读取失败');
  return result.result.value;
}

export async function waitForEvent(events, predicate) {
  for (let i = 0; i < 200; i++) {
    const hit = events.find(predicate);
    if (hit) return hit;
    await sleep(100);
  }
  throw Error('等待图片超时');
}
