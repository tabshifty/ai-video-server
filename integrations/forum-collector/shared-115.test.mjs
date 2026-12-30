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
  const api = vm.runInNewContext(source + '\n;({sharedPage, sharedPreview, openShared, sharedBrowser, parkShared})', {
    saveSession:()=>{},
    readSession:()=>holder,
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
    {readSession:()=>({...lease,page:'changed'})},
    {process:{env:{SEHUATANG_115_LEASE:JSON.stringify({...lease,browser:browser+'2'})}}},
    {spawnSync:()=>({status:1})},
    {wsRequest:async()=>({browserContextIds:[]})},
    {wsRequest:async (ws,method)=>method==='Target.getBrowserContexts'?{browserContextIds:['private']}:{targetInfo:{targetId:'owned',browserContextId:'other',type:'page',url:'about:blank'}}},
    {getJson:async address=>address.endsWith('/version')?{webSocketDebuggerUrl:browser,'User-Agent':'115Browser/36.0'}:[original]},
  ]) await assert.rejects(setup(overrides).api.sharedPage());
});

test('首次创建能跨任务复用的隔离环境，只限制该环境下载', async () => {
  const {api} = setup();
  const calls=[];
  const saved=[];
  const data=await api.openShared(async (method,params)=>{
    calls.push([method,params]);
    if(method==='Target.createBrowserContext')return {browserContextId:'private'};
    if(method==='Target.createTarget')return {targetId:'owned'};
    if(method==='Browser.setDownloadBehavior')return {};
    throw Error(method);
  }, browser, null, entry=>saved.push({...entry}));
  assert.equal(data.lease.page,'owned');
  assert.equal(calls[0][1].disposeOnDetach,false);
  assert.deepEqual(saved.at(-1),lease);
  assert.ok(calls.slice(1).every(([,p])=>p.browserContextId==='private'));
  assert.equal(calls[1][1].behavior,'deny');
  await assert.rejects(api.openShared(async method=>{assert.equal(method,'Target.createBrowserContext');return {};},browser,null,()=>{}));
});

test('查新和补漏复用同一环境，验证页保留，普通页关闭后只补开论坛页', async () => {
  const {api}=setup();
  for (const present of [true,false]) {
    const calls=[];
    const data=await api.openShared(async (method,params)=>{
      calls.push(method);
      if(method==='Target.getBrowserContexts')return {browserContextIds:['other','private']};
      if(method==='Target.getTargets')return {targetInfos:[{targetId:'pan'},...(present?[{
        targetId:'owned',browserContextId:'private',type:'page',url:'https://sehuatang.org/forum.php?mod=forumdisplay&fid=95'
      }]:[])]};
      assert.equal(params.browserContextId,'private');
      if(method==='Browser.setDownloadBehavior')return {};
      if(method==='Target.createTarget')return {targetId:'replacement'};
      throw Error(method);
    },browser,lease,()=>{});
    assert.equal(data.reused,true);
    assert.equal(data.lease.page,present?'owned':'replacement');
    assert.equal(calls.includes('Target.createTarget'),!present);
    assert.ok(!calls.includes('Target.disposeBrowserContext'));
  }
});

test('重启或环境消失后重建，不接管其他窗口，不回收旧编号', async () => {
  const {api}=setup();
  for (const old of [lease,{...lease,browser:browser+'2'}]){
    const data=await api.openShared(async (method,params)=>{
      if(method==='Target.getBrowserContexts')return {browserContextIds:['other']};
      if(method==='Target.createBrowserContext')return {browserContextId:'new'};
      assert.equal(params.browserContextId,'new');
      if(method==='Browser.setDownloadBehavior')return {};
      if(method==='Target.createTarget')return {targetId:'fresh'};
      throw Error(method);
    },browser,old,()=>{});
    assert.equal(data.lease.context,'new');
    assert.equal(data.reused,false);
  }
});

test('图片子进程意外退出后只清理同一隔离环境内已登记的图片页', async () => {
  const {api}=setup();
  for (const other of [true,false]) {
    const closed=[];
    const prev={...lease,page:'',preview:'pending'};
    await api.openShared(async (method,params)=>{
      if(method==='Target.getBrowserContexts')return {browserContextIds:['private']};
      if(method==='Target.getTargets')return {targetInfos:[
        {targetId:'pending',browserContextId:other?'default':'private',type:'page'},
        {targetId:'another',browserContextId:'private',type:'page'}]};
      if(method==='Target.closeTarget'){closed.push(params.targetId);return {success:true};}
      if(method==='Browser.setDownloadBehavior')return {};
      if(method==='Target.createTarget')return {targetId:'new'};
      throw Error(method);
    },browser,prev,()=>{});
    assert.deepEqual(closed,other?[]:['pending']);
  }
});

test('首次记录失败时只回收新环境，已有标签归属冲突时停止', async () => {
  const {api}=setup();
  const calls=[];
  const send=async (method,params)=>{
    calls.push([method,params]);
    if(method==='Target.createBrowserContext')return {browserContextId:'fresh'};
    if(method==='Target.disposeBrowserContext')return {};
    if(method==='Target.getBrowserContexts')return {browserContextIds:['private']};
    if(method==='Target.getTargets')return {targetInfos:[{targetId:'owned',type:'page',browserContextId:'default',url:'https://115.com/'}]};
    throw Error(method);
  };
  await assert.rejects(api.openShared(send,browser,null,()=>{throw Error('写入失败');}),/写入失败/);
  assert.equal(calls.at(-1)[0],'Target.disposeBrowserContext');
  assert.equal(calls.at(-1)[1].browserContextId,'fresh');
  calls.length=0;
  await assert.rejects(api.openShared(send,browser,lease,()=>{}),/归属/);
  assert.deepEqual(calls.map(([method])=>method),['Target.getBrowserContexts','Target.getTargets']);
});

test('收起普通页面时仅关闭所属标签，验证或人工操作中止时保留原页', async ()=>{
  const saved=[];
  const {api,calls}=setup({saveSession:record=>saved.push(record)});
  await assert.rejects(api.parkShared(async ()=>{throw Error('verification');}), /verification/);
  assert.equal(calls.some(([method])=>method==='Target.closeTarget'),false);
  assert.equal(saved.length,0);
  await api.parkShared(async page=>assert.equal(page.id,'owned'));
  assert.deepEqual(calls.filter(([m])=>m==='Target.closeTarget').map(([,p])=>p.targetId),['owned']);
  assert.deepEqual({...saved[0]},{...lease,page:''});
  assert.equal(calls.some(([method])=>method==='Target.disposeBrowserContext'),false);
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
