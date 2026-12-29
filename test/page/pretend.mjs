// Every view and window in two pretend languages, one 40% longer than English and one from right to left, on a wide screen and a phone.
// Nothing may be cut off, still be in plain English, or be glued together from pieces. Screenshots: build/shots/pretend-*.jpg
//   node test/page/pretend.mjs pl light     the same views in a real language, dark or light: is anything cut off?
import {fake, example} from '../../tools/devhost/fake.mjs'; import {pretend} from '../../tools/devhost/pretend.mjs'; import {launch, nap} from './browser.mjs'; import {looks, marked} from './looks.mjs'; import fs from 'node:fs';
const F = 'plugin-page-files', br = await launch(), [real, light] = process.argv.slice(2); let bad = 0;
const base = (side = 'show') => { const s = marked({...example(side), side}); s.plex = {...s.plex, connected: true, unmatched: 3}; return s; };
/** Every step: a name, and what brings the page there. on(js) runs in the page, set(change) gives it a changed state. */
const STEPS = [
  ['card', async v => { await v.set(s => { s.day.cur = s.day.cards.findIndex(c => c.kind === 'pick'); s.day.fresh = true; }); await v.on(`taste.show('you')`); }],
  ['card-seen', async v => { await v.on(`document.querySelector('.hero [data-a=seen]').click()`); }],
  ['card-how', async v => { await v.set(s => { const c = s.day.cards[0] = {...s.day.cards[0], kind: 'how'}; s.day.cur = 0; Object.assign(s.shows[c.id], {seen: 15, total: 16}); }); }],
  ['card-what', async v => { await v.set(s => { const c = s.day.cards[0] = {...s.day.cards[0], kind: 'what'}; s.day.cur = 0; Object.assign(s.shows[c.id], {seen: 5, total: 16}); }); }],
  ['said', async v => { await v.set(() => {}); await nap(400); await v.on(`taste.answer(taste.state.day.cards.find(c=>c.kind==='pick').id,'want')`); await v.until(`!document.getElementById('toast').hidden`); }],
  ['done', async v => { await v.on(`taste.say('')`); await v.set(s => { s.day.cur = s.day.cards.length; }); }],
  ['done-tomorrow', async v => { await v.set(s => { s.day.cur = s.day.cards.length; s.day.rows = []; }); }],
  ['empty', async v => { await v.set(s => { Object.assign(s.day, {cards: [], rows: [], cur: 0}); s.answers = {}; }); }],
  ['empty-away', async v => { await v.set(s => { Object.assign(s.day, {cards: [], rows: [], cur: 0}); }); }],
  ['window', async v => { await v.set(() => {}); await v.on(`document.querySelector('#you .pc').click()`); }],
  ['note', async v => { await v.on(`taste.closeWindow();taste.noteBox(taste.state.mine[0])`); }],
  ['want', async v => { await v.on(`taste.closeWindow()`); await v.set(s => { const l = [...new Set([...s.day.cards.filter(c => c.because), ...s.day.rows.flatMap(r => r.items)].map(c => c.id))].filter(id => !s.answers[id]).slice(0, 7); for (const id of l) s.answers[id] = {answer: 'want', from: 'page', note: '', understood: []}; s.want = l; s.shows[l[0]].library = true; for (const id of l.slice(1)) s.shows[id].library = false; s.requested = REQUESTED(l); s.next = NEXT(s, l); }); await v.on(`taste.show('want')`); }],
  ['want-all', async v => { await v.on(`document.querySelector('#want [data-w=all]').click()`); }],
  ['want-off', async v => { await v.on(`document.querySelector('#want .item:nth-of-type(3) [data-w=remove]').click()`); await v.until(`!document.getElementById('toast').hidden`); }],
  ['request', async v => { await v.on(`taste.say('');taste.request(taste.state.want.find(id=>!taste.state.shows[id].library&&taste.state.shows[id].seasons>3))`); await v.until(`document.getElementById('win').open`); }],
  ['request-seasons', async v => { await v.on(`document.querySelector('#win [value=choose]').click();for(const b of [...document.querySelectorAll('#win [name=s]')].slice(0,3))b.click()`); }],
  ['request-sent', async v => { await v.on(`document.querySelector('#win form').requestSubmit()`); await v.until(`!document.getElementById('toast').hidden`); }],
  ['request-none', async v => { await v.on(`taste.say('');for(const s of Object.values(taste.state.shows))s.seasons=0;taste.request(taste.state.want.at(-1))`); await v.until(`document.getElementById('win').open`); }],
  ['want-empty', async v => { await v.on(`taste.closeWindow();taste.show('you')`); await v.set(s => { s.want = []; s.next = []; }); await v.on(`taste.show('want')`); }],
  ['mine', async v => { await v.set(() => {}); await v.on(`taste.show('mine')`); }],
  ['mine-search', async v => { await v.on(`{const i=document.querySelector('#mine input');i.value='zzz';i.dispatchEvent(new Event('input'))}`); await v.until(`!!document.querySelector('#mine .more .sub')&&!document.querySelector('#mine .more').textContent.includes(taste.t('mine.searching'))`); }],
  ['mine-window', async v => { await v.on(`{const i=document.querySelector('#mine input');i.value='';i.dispatchEvent(new Event('input'))}`); await v.set(s => { const id = s.mine[0]; Object.assign(s.shows[id], {seen: 15, total: 16, binged: true, seasons: 4}); s.answers[id] = {answer: 'loved', from: 'plex_episodes', note: '', understood: []}; }); await v.on(`taste.mineWindow(taste.state.mine[0])`); }],
  ['mine-never', async v => { await v.on(`taste.closeWindow();taste.mineWindow(taste.state.mine.find(id=>taste.state.answers[id]?.answer==='not_for_me'))`); }],
  ['language', async v => { await v.on(`taste.closeWindow();document.querySelector('[data-h=speak]').click()`); }],
  ['plex', async v => { await v.on(`taste.closeWindow();taste.plexWindow()`); }],
  ['plex-problem', async v => { await v.on(`taste.closeWindow()`); await v.set(s => { s.plex.problem = 'plex.problem.address'; }); await v.on(`taste.plexWindow()`); }],
  ...['away', 'blocked', 'secure'].map(problem => [`plex-${problem}`, async v => { await v.on(`taste.closeWindow()`); await v.set(s => { Object.assign(s.plex, {problem: 'plex.problem.' + problem, servers: [{name: '«plex:32400»', allow: 'plex:32400', problem, checked: ''}, {name: '«nas:32400»', allow: 'nas:32400', problem: '', checked: s.plex.checked}]}); }); await v.on(`taste.plexWindow()`); await nap(400); await v.on(`document.querySelector('#win [data-h=fix]')?.click()`); }]),
  ['plex-setup', async v => { await v.on(`taste.closeWindow()`); await v.set(s => { Object.assign(s.plex, {connected: false, configured: false, problem: ''}); }, true); await v.on(`taste.plexWindow()`); await nap(400); await v.on(`document.querySelector('#win [data-h=connect]').click()`); await v.until(`!!document.querySelector('#win .two')`); }],
  ['plex-code', async v => { await v.on(`taste.closeWindow()`); await v.set(s => { Object.assign(s.plex, {connected: false, configured: true, code: 'K7QF'}); }); await v.on(`taste.plexWindow()`); await v.until(`!!document.querySelector('#win .code')`); }],
  ['earlier', async v => { await v.on(`taste.closeWindow()`); await v.until(`!document.getElementById('win').firstChild`); /* or the window with the code never hears that it was closed */ await v.set(s => { s.plex.code = ''; const l = Object.keys(s.shows).slice(0, 8); s.import = marked({shows: {}, plex: {}, import: {rated: 6, skipped: 2, items: l.map((id, i) => ({id, name: 'Show ' + i, answer: ['loved', 'liked', 'disliked', 'not_for_me'][i % 4]})), left: ['One', 'Two', 'Three']}}).import; }); await v.on(`taste.plexWindow()`); await nap(400); await v.on(`document.querySelector('#win [data-h=look]').click()`); }],
  ['first-other', async v => { await v.on(`taste.closeWindow()`); await v.set(s => { Object.assign(s, {first: true, owner: false, import: null, popular: []}); Object.assign(s.plex, {connected: false, configured: false, code: ''}); }); await v.on(`taste.show('first')`); }],
  ['first', async v => { const mine = wait => s => { Object.assign(s, {first: true, import: wait, popular: Object.keys(s.shows).slice(0, 24)}); Object.assign(s.plex, {connected: false, code: ''}); }; // there and back again, so that the beginning is drawn for the owner
    await v.set(mine({rated: 0, skipped: 0, items: [], left: []})); await nap(400); await v.on(`document.querySelector('#first [data-h=look]').click()`); await v.set(mine(null)); await nap(400); await v.on(`document.querySelector('#first [data-h=later]').click()`); }],
  ['first-taps', async v => { await nap(400); await v.on(`document.querySelector('#first [data-h=skip]').click()`); await nap(400); await v.on(`document.querySelector('#first [data-p]')?.click()`); }],
  // The other side. Every step from here on is about movies.
  ['movie-card', async v => { await v.side('movie'); await v.on(`taste.show('you')`); }],
  ['movie-reason', async v => { await v.set(s => { s.day.cur = s.day.cards.findIndex(c => c.because.some(i => i[0] !== 'm')); }); }],
  ['movie-how', async v => { await v.set(s => { s.day.cur = s.day.cards.findIndex(c => c.kind === 'how'); }); }],
  ['movie-done', async v => { await v.set(s => { s.day.cur = s.day.cards.length; }); }],
  ['movie-empty', async v => { await v.set(s => { Object.assign(s.day, {cards: [], rows: [], cur: 0}); s.answers = {}; }); }],
  ['movie-offer', async v => { await v.set(s => { Object.assign(s.day, {cards: [], rows: [], cur: 0}); s.answers = {}; s.offer = true; }); }],
  ['movie-building', async v => { await v.set(s => { Object.assign(s.day, {cards: [], rows: [], cur: 0}); s.building = true; }); }],
  ['movie-empty-away', async v => { await v.set(s => { Object.assign(s.day, {cards: [], rows: [], cur: 0}); }); }],
  ['movie-want', async v => { await v.set(() => {}); await v.on(`taste.show('want')`); }],
  ['movie-request', async v => { await v.on(`taste.request('m1396')`); await v.until(`document.getElementById('win').open`); }],
  ['movie-requested', async v => { await v.on(`document.querySelector('#win form').requestSubmit()`); await v.until(`!document.getElementById('toast').hidden`); }],
  ['movie-want-empty', async v => { await v.on(`taste.show('you')`); await v.set(s => { s.want = []; }); await v.on(`taste.show('want')`); }],
  ['movie-mine', async v => { await v.set(() => {}); await v.on(`taste.show('mine')`); }],
  ['movie-mine-search', async v => { await v.on(`{const i=document.querySelector('#mine input');i.value='zzz';i.dispatchEvent(new Event('input'))}`); await v.until(`!!document.querySelector('#mine .more .sub')&&!document.querySelector('#mine .more').textContent.includes(taste.ts('mine.searching'))`); }],
  ['movie-mine-window', async v => { await v.on(`taste.mineWindow(taste.state.mine[0])`); }],
  ['movie-first', async v => { await v.on(`taste.closeWindow();taste.show('you')`); await v.side('show'); await v.side('movie', s => { Object.assign(s, {first: true, popular: Object.keys(s.shows).filter(i => i[0] === 'm').slice(0, 24)}); }); await v.until(`taste.tab()==='first'&&!!document.querySelector('#first [data-p]')`); }],
  ['movie-first-waiting', async v => { await v.on(`document.querySelector('[data-tab=mine]').click()`); await v.side('show'); await v.side('movie', s => { Object.assign(s, {first: true, popular: []}); }); await v.until(`taste.tab()==='first'`); }],
  ['carry-on', async v => { await v.on(`taste.carryOn(taste.t('line.not_saved'))`); }],
];
/** One show for each thing that can have been requested. */
/** What to watch next, one for each reason. */
const NEXT = (s, [a, b, c, d]) => { const [x, y, z] = s.mine.filter(id => s.answers[id]?.answer === 'loved'); return [{id: a, kind: 'best', why: 'loved', because: [x]}, {id: b, kind: 'same', why: '', because: [y]}, {id: c, kind: 'change', why: '', because: [x, y, z]}, {id: d, kind: 'waiting', why: '', because: [], since: '2026-11-03T12:00:00Z'}]; };
const REQUESTED = ([, , a, b, c, d]) => ({[a]: '1', [b]: 'all', [c]: '1,2,3', [d]: 'future'});
for (const f of fs.existsSync('build/shots') ? fs.readdirSync('build/shots') : []) if (f.startsWith(real ? `pretend-${real}-${light || 'dark'}-` : 'pretend-')) fs.rmSync('build/shots/' + f); // from before a step was added
await Promise.all((real ? [real] : ['en-xa', 'ar-xb']).flatMap(code => [['wide', {width: 1440, height: 950}], ['phone', {width: 390, height: 844}]].map(async ([size, o]) => {
  const theme = (real ? light : code === 'ar-xb' && 'light') || 'dark', at = `${code}, ${size}, ${theme}`, state = base(), h = await fake({state, movies: base('movie'), theme, ...(real ? {language: real} : pretend(code))}), p = await br.page(h.url, {...o, width: 1440, dark: theme === 'dark'}), wrong = [], seen = new Set();
  if (o.width < 1440) await p.send('Emulation.setDeviceMetricsOverride', {...o, deviceScaleFactor: 1, mobile: false}); // HolyArrs tells phones their width, the pretend one doesn't
  await p.until('taste.tab()==="you"&&!!document.querySelector("#you h1")', F, 15000);
  const v = {on: js => p.ev(`(()=>{${js}})()`, F), until: js => p.until(js, F), set: async (change, there) => { const s = base(await p.ev('taste.side', F)); change(s); if (there) h.state = s; await p.ev(`taste.apply(${JSON.stringify(s)})`, F); },
    /** Presses the switch. The other side is as change makes it. */
    side: async (side, change) => { const s = base(side); change?.(s); h.sides[side] = s; await p.ev(`taste.go('${side}')`, F); await p.until(`taste.state.side==='${side}'`, F); }};
  for (const [i, [name, go]] of STEPS.entries()) {
    try { await go(v); } catch (e) { wrong.push(`${name}: ${e.message}`); continue; }
    await p.ev('new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(()=>setTimeout(r,30))))', F);
    for (const [what, where, text] of await looks(p, F)) { if (real && ['plain', 'glued'].includes(what)) continue; const same = `${what}|${where}|${text}`; if (seen.has(same)) continue; seen.add(same); wrong.push(`${name}: ${what} at ${where}: ${text.slice(0, 110)}`); }
    await p.shot(`build/shots/pretend-${code}-${theme}-${size}-${String(i + 1).padStart(2, '0')}-${name}.jpg`);
  }
  // "Who are you?" comes before anything else, so it has a page of its own. It speaks the browser's language, so it is told to change to this one and to ask again.
  const g = await fake({who: '', people: ['Ada', 'Bartholomew Featherstonehaugh-Cholmondeley', 'Żółw'].map((name, i) => ({id: i + 2, name: `«${name}»`})), theme, ...(real ? {language: real} : pretend(code))}), w = await br.page(g.url, {...o, width: 1440, dark: theme === 'dark'});
  if (o.width < 1440) await w.send('Emulation.setDeviceMetricsOverride', {...o, deviceScaleFactor: 1, mobile: false});
  await w.until('taste.tab()==="gate"', F, 15000);
  if (await w.ev('!!taste.meet', F)) { await w.ev(`document.querySelector('#gate h1').remove(),void taste.choose('${code}').then(()=>taste.meet(()=>new Promise(()=>{})))`, F); await w.until(`!!document.querySelector('#gate h1')`, F); for (const [what, where, text] of await looks(w, F)) if (!real || !['plain', 'glued'].includes(what)) wrong.push(`names: ${what} at ${where}: ${text.slice(0, 110)}`); }
  await w.shot(`build/shots/pretend-${code}-${theme}-${size}-names.jpg`); wrong.push(...w.errors.map(e => 'error: ' + e)); w.close(); g.close();
  wrong.push(...p.errors.map(e => 'error: ' + e)); if (wrong.length) bad++;
  console.log(wrong.length ? `FAIL ${at}\n     ${wrong.join('\n     ')}` : `ok   ${at}: ${STEPS.length} views`);
  p.close(); h.close();
})));
await br.close(); process.exit(bad ? 1 : 0);
