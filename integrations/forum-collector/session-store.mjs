// 站点锁由 Python 持有。只保存浏览器和目标编号，站点数据始终留在无痕环境内。
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';

const file = fileURLToPath(new URL('../state/session-115.json', import.meta.url));

export function readSession() {
  let stat;
  try {
    stat = fs.lstatSync(file);
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
  if (!stat.isFile() || stat.uid !== process.getuid() || (stat.mode & 0o077)) {
    throw Error('论坛会话文件权限异常');
  }
  const record = JSON.parse(fs.readFileSync(file, 'utf8'));
  if (!record.browser || !record.context || typeof record.page !== 'string') {
    throw Error('论坛会话记录损坏');
  }
  return record;
}

export function saveSession({ browser, context, page, preview }) {
  const tmp = file + '.' + process.pid;
  fs.writeFileSync(tmp, JSON.stringify({ browser, context, page, preview }), { mode: 0o600, flag: 'wx' });
  try {
    fs.renameSync(tmp, file);
  } finally {
    fs.rmSync(tmp, {force: true});
  }
}
