async function passAgeGateIfPresent(wsUrl) {
  for (let i = 0; i < 4; i++) {
    const state = await evaluate(wsUrl, `(() => {
      const text = document.body ? document.body.innerText : '';
      const html = document.documentElement ? document.documentElement.outerHTML : '';
      return { ageGate: text.includes('满18岁，请点此进入') || text.includes('If you are over 18') || html.includes('safeid=') || html.includes('safeid_') };
    })()`);
    if (!state?.ageGate) return;
    await evaluate(wsUrl, `(() => {
      const nodes = Array.from(document.querySelectorAll('a,button,input,[onclick]'));
      const target = nodes.find((el) => /满18岁|over 18|进入|enter/i.test(el.innerText || el.value || el.textContent || '')) ||
        nodes.find((el) => /enter/i.test(el.id || '') || /enter/i.test(el.className || ''));
      if (target) { target.click(); return true; }
      return false;
    })()`);
    await sleep(5000);
  }
}
