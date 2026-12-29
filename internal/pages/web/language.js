'use strict';
// The choice of the language, in My shows. The page speaks one language as long as it lives, so another one opens it anew.
taste.start(() => {
  const {esc, t} = taste, tools = document.querySelector('#mine .tools');
  if (taste.languages.length < 2) return;
  // Names in the page's language may still be on their way when it opens, so it looks again a few times, on each visit. What is up already keeps its name.
  let looks = 0, timer = 0, last = 0;
  taste.on(s => { if (Date.now() - last > 3600000) looks = 0; last = Date.now(); if (s.later && !timer && looks < 5) timer = setTimeout(async () => { timer = 0; looks++; await taste.send({do: 'state'}); }, 5000 * (looks + 1)); });
  const name = Object.fromEntries(taste.languages)[taste.lang];
  tools.insertAdjacentHTML('beforeend', `<button type="button" class="speak" data-h="speak" aria-label="${esc(t('language.now', {name}))}"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c5 5.500 5 12.500 0 18-5-5.500-5-12.500 0-18Z"/></svg><span lang="${taste.lang}">${esc(name)}</span></button>`);
  const option = ([code, text]) => `<button type="button" class="btn" data-lang="${code}"${code ? ` lang="${code}"` : ''}${code === taste.choice ? ' aria-pressed="true"' : ''}>${esc(text)}</button>`;
  const choose = async e => {
    const language = e.target.closest('[data-lang]')?.dataset.lang; if (language === undefined) return;
    taste.closeWindow(); if (language === taste.choice) return;
    const r = await taste.send({do: 'language', language, quiet: true}); if (r.ok) taste.renew(); else taste.say(r.say);
  };
  tools.lastChild.addEventListener('click', () => taste.window(`<div class="body plain"><h1>${esc(t('language.title'))}</h1><div class="langs">${[['', t('language.auto')], ...taste.languages].map(option).join('')}</div></div>`, {label: t('language.title'), onclick: choose}));
});
