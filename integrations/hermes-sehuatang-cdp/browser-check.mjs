// 使用独立临时浏览器与本地拦截页面，验证 closed shadow iframe 的真实 CDP 点击。
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import vm from 'node:vm';
import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';

const playwrightPath = process.env.HERMES_PLAYWRIGHT_PATH || path.join(os.homedir(), '.hermes/scripts/node_modules/playwright/index.mjs');
const { chromium } = await import(pathToFileURL(playwrightPath).href);
const browser = await chromium.launch({
  headless: true,
  executablePath: process.env.HERMES_CHROME_PATH || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
});
try {
  const page = await browser.newPage({ viewport: { width: 1000, height: 800 } });
  await page.route('**/*', route => {
    if (new URL(route.request().url()).hostname === 'challenges.cloudflare.com') {
      return route.fulfill({ contentType: 'text/html; charset=utf-8', body: `<style>body{margin:0}input{position:absolute;left:9px;top:21px;margin:0;width:24px;height:24px}</style>
        <input type="checkbox" onclick="parent.postMessage('clicked','*')">` });
    }
    return route.fulfill({ contentType: 'text/html; charset=utf-8', body: `<title>请稍候…</title><div>正在进行安全验证</div><div id="host" style="margin:100px"></div>
      <script>
        const root=document.querySelector('#host').attachShadow({mode:'closed'});
        const frame=document.createElement('iframe');
        frame.src='https://challenges.cloudflare.com/cdn-cgi/challenge-platform/local-fixture';
        frame.style='width:300px;height:65px;border:0';
        root.append(frame);
        addEventListener('message',e=>{
          if(e.data!=='clicked')return;
          document.title='SEHUATANG.ORG';
          document.body.innerHTML='<div>您即将访问 / You are about to visit</div><div class="enter-btn">确认访问 / Continue</div>';
          document.querySelector('.enter-btn').onclick=()=>{document.title='论坛列表';document.body.innerHTML='<div id="normalthread_1">主题</div>'};
        });
      </script>` });
  });
  await page.goto('http://hermes-gate.test/');
  assert.equal(await page.locator('iframe').count(), 0, '普通选择器无法穿透 closed shadow root');
  const context = vm.createContext({
    evaluate: (_, expression) => page.evaluate(expression),
    sleep: ms => new Promise(resolve => setTimeout(resolve, ms)),
    withWsSession: async (_, fn) => {
      const session = await page.context().newCDPSession(page);
      try { return await fn({ send: (method, params) => session.send(method, params) }); }
      finally { await session.detach(); }
    },
  });
  vm.runInContext(fs.readFileSync(new URL('gate.js', import.meta.url), 'utf8'), context);
  await context.passAgeGateIfPresent('local-test');
  assert.equal(await page.title(), '论坛列表');
  assert.equal(await page.locator('#normalthread_1').count(), 1);
  console.log('真实 Chrome closed shadow iframe 点击、确认访问与正文恢复验证通过（全部请求本地拦截）');
} finally {
  await browser.close();
}
