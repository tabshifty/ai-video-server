async function clickCloudflareCheckbox(wsUrl) {
  return withWsSession(wsUrl, async ({ send }) => {
    // nodeId 仅在当前 DOM 会话有效；穿透 closed shadow root 定位官方组件。
    const { root } = await send('DOM.getDocument', { depth: -1, pierce: true });
    function findFrame(node) {
      if (node.nodeName === 'IFRAME') {
        const attrs = node.attributes || [];
        const index = attrs.indexOf('src');
        const src = index >= 0 ? attrs[index + 1] : '';
        if (/^https:\/\/challenges\.cloudflare\.com\/cdn-cgi\/challenge-platform\//.test(src)) return node;
      }
      for (const child of [...(node.children || []), ...(node.shadowRoots || [])]) {
        const found = findFrame(child);
        if (found) return found;
      }
      return null;
    }
    const frame = findFrame(root);
    if (!frame) return false;
    await send('DOM.scrollIntoViewIfNeeded', { nodeId: frame.nodeId });
    const { model } = await send('DOM.getBoxModel', { nodeId: frame.nodeId });
    const quad = model?.content;
    if (!quad || !quad.every(Number.isFinite)) return false;
    const width = quad[2] - quad[0];
    const height = quad[7] - quad[1];
    // 只适配现场可见的 300×65 组件，布局变化或隐藏组件交给人工处理。
    if (width < 250 || width > 350 || height < 55 || height > 90) return false;
    const x = quad[0] + 21;
    const y = quad[1] + 33;
    const { cssVisualViewport: viewport } = await send('Page.getLayoutMetrics');
    if (!viewport || x < 0 || y < 0 || x >= viewport.clientWidth || y >= viewport.clientHeight) return false;
    // 分段移动、悬停和短按，完整发送真实鼠标输入事件。
    for (const offset of [36, 18, 6, 0]) {
      await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: x + offset, y: y + offset / 3 });
      await sleep(35);
    }
    await sleep(120);
    await send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
    await sleep(80);
    await send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
    return true;
  });
}

async function passAgeGateIfPresent(wsUrl) {
  let challengeClicked = false;
  for (let i = 0; i < 4; i++) {
    const state = await evaluate(wsUrl, `(() => {
      const text = document.body ? document.body.innerText : '';
      const html = document.documentElement ? document.documentElement.outerHTML : '';
      return { challenge: html.includes('/cdn-cgi/challenge-platform/') &&
        /请稍候|Just a moment|正在进行安全验证|Verifying|Verify you are human/i.test(document.title + '\\n' + text),
        ageGate: text.includes('满18岁，请点此进入') || text.includes('If you are over 18') ||
        text.includes('您即将访问 / You are about to visit') || html.includes('safeid=') || html.includes('safeid_') };
    })()`);
    if (!state?.ageGate && !state?.challenge) return;
    if (i === 3) throw new Error('confirmation gate still present after clicking');
    if (state.challenge) {
      if (!challengeClicked) {
        try { challengeClicked = await clickCloudflareCheckbox(wsUrl); }
        catch (err) { throw new Error('confirmation gate Cloudflare click failed: ' + err.message); }
      }
      await sleep(5000);
      continue;
    }
    const clicked = await evaluate(wsUrl, `(() => {
      const nodes = Array.from(document.querySelectorAll('.enter-btn,a,button,input,[onclick]'));
      const target = nodes.find((el) => el.matches('.enter-btn') &&
        /确认访问|Continue/i.test(el.innerText || el.textContent || '')) ||
        nodes.find((el) => /满18岁|over 18|进入|enter/i.test(el.innerText || el.value || el.textContent || '')) ||
        nodes.find((el) => /enter/i.test(el.id || '') || /enter/i.test(el.className || ''));
      if (target) { target.click(); return true; }
      return false;
    })()`);
    if (!clicked) throw new Error('confirmation gate entry not found');
    await sleep(5000);
  }
}
