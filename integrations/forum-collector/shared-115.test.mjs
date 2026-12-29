import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

const source = fs.readFileSync(new URL('shared-115.mjs', import.meta.url), 'utf8')
  .replace(/^import .*;$/gm, '').replace(/^export .*;$/gm, '');
const browser = 'ws://127.0.0.1:9333/devtools/browser/A';
const lease = { browser, context: 'private', page: 'owned' };
const original = { id: 'pan', type: 'page', url: 'https://115.com/' };
function setup(overrides = {}) {
  const calls = [];
  const holder = { ...lease };
  const owned = { id: 'owned', type: 'page', url: 'about:blank', webSocketDebuggerUrl: 'ws://127.0.0.1:9333/devtools/page/owned' };
  const api = vm.runInNewContext(source + '\n;({sharedPage, sharedPreview, openShared, sharedBrowser})', {
    URL, process: {env: {SEHUATANG_115_LEASE: JSON.stringify(holder)}},
    spawnSync: file => ({status: 0,stdout: file.endsWith('lsof') ? 'p123\nf10\nn127.0.0.1:9333\n' : '/Applications/115Browser.app/Contents/MacOS/115Browser'}),
    getJson: async address => address.endsWith('/version') ?
      {webSocketDebuggerUrl: browser, 'User-Agent':'Chrome/125 115Browser/36.0'} : [original,owned],
    wsRequest: async (ws, method, params) => {
      calls.push([method,params]);
      if (method === 'Target.getBrowserContexts') return {browserContextIds:['private']};
      if (method === 'Target.getTargetInfo') return {targetInfo:{type:'page',browserContextId:'private',targetId:params.targetId,url:'about:blank'}};
      if (method === 'Target.createTarget') return {targetId:'preview'};
      if (method === 'Target.closeTarget') return {success:true};
      throw Error('unexpected ' + method);
    },
    ...overrides,
  });
  return {api,calls};
}

test('只使用本轮页面，忽略列表首项的网盘页', async () => {
  const {api} = setup();
  assert.equal((await api.sharedPage()).id,'owned');
});

test('浏览器重启、普通窗口、标签消失或身份不符时中止', async () => {
  for (const overrides of [
    {process:{env:{}}},
    {process:{env:{SEHUATANG_115_LEASE:JSON.stringify({...lease,browser:browser+'2'})}}},
    {spawnSync:()=>({status:1})},
    {wsRequest:async()=>({browserContextIds:[]})},
    {wsRequest:async (ws,method)=>method==='Target.getBrowserContexts'?{browserContextIds:['private']}:{targetInfo:{targetId:'owned',browserContextId:'other',type:'page',url:'about:blank'}}},
    {getJson:async address=>address.endsWith('/version')?{webSocketDebuggerUrl:browser,'User-Agent':'115Browser/36.0'}:[original]},
  ]) await assert.rejects(setup(overrides).api.sharedPage());
});

test('创建隔离环境时绑定连接寿命且只限制该环境下载', async () => {
  const {api} = setup();
  const calls=[];
  const data=await api.openShared(async (method,params)=>{
    calls.push([method,params]);
    if(method==='Target.createBrowserContext')return {browserContextId:'private'};
    if(method==='Target.createTarget')return {targetId:'owned'};
    if(method==='Browser.setDownloadBehavior')return {};
    throw Error(method);
  });
  assert.equal(data.page,'owned');
  assert.equal(calls[0][1].disposeOnDetach,true);
  assert.ok(calls.slice(1).every(([,p])=>p.browserContextId==='private'));
  assert.equal(calls[1][1].behavior,'deny');
  await assert.rejects(api.openShared(async method=>{assert.equal(method,'Target.createBrowserContext');return {};}));
});

test('无法核对新建图片页归属时绝不关闭未知标签', async ()=>{
  const {api,calls}=setup();
  await assert.rejects(api.sharedPreview('https://sehuatang.org/thread-123-1-1.html',{url:'https://img.example.org/test.jpg'},'/tmp','test'));
  const create=calls.find(([m])=>m==='Target.createTarget');
  assert.equal(create[1].browserContextId,'private');
  assert.deepEqual(calls.filter(([m])=>m==='Target.closeTarget').map(([,p])=>p.targetId),[]);
  assert.doesNotMatch(source,/Browser\.close|Target\.activateTarget|storage\.clear|pages\[0\]/i);
});

test('图片读取异常也只关闭已通过归属检查的临时标签', async () => {
  const {api,calls}=setup({
    getJson:async address=>address.endsWith('/version')?
      {webSocketDebuggerUrl:browser,'User-Agent':'115Browser/36.0'}:
      [original,{id:'preview',type:'page',url:'about:blank',
        webSocketDebuggerUrl:'ws://127.0.0.1:9333/devtools/page/preview'}],
  });
  await assert.rejects(api.sharedPreview('https://sehuatang.org/thread-123-1-1.html',
    {url:'https://img.example.org/test.jpg'},'/tmp','test', async ()=>{ throw Error('模拟图片失败'); }), /模拟图片失败/);
  assert.deepEqual(calls.filter(([m])=>m==='Target.closeTarget').map(([,p])=>p.targetId),['preview']);
});
