async function passAgeGateIfPresent(wsUrl) {
  for (let i = 0; i < 4; i++) {
    const state = await evaluate(wsUrl, `(() => {
      const text = document.body ? document.body.innerText : '';
      const html = document.documentElement ? document.documentElement.outerHTML : '';
      return { ageGate: text.includes('满18岁，请点此进入') || text.includes('If you are over 18') ||
        text.includes('您即将访问 / You are about to visit') || html.includes('safeid=') || html.includes('safeid_') };
    })()`);
    if (!state?.ageGate) return;
    if (i === 3) throw new Error('confirmation gate still present after clicking');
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
