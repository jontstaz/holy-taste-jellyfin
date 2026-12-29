// Five new people come together, each in a browser of their own and without Plex: a name, six shows they loved, a few cards, then the same for movies, and on they click.
// HolyArrs allows an addon 600 calls a minute. Nobody's click may get lost or be late for that, whenever in HolyArrs' minute they come. It takes a minute and three quarters, so test/all.sh leaves it out:
//   ./build-dev.sh && TASTE_BUILT=1 node test/slow/five.mjs
// PEOPLE: how many. SPEAK: the language of the browsers. SLOW: how long HolyArrs takes for an answer, in ms. PHASE: how many seconds the program has been running when the first one comes.
// EVERY: how often each of them presses something in the end, in ms.
import {real} from '../../tools/devhost/real.mjs'; import {launch, nap} from '../page/browser.mjs'; import assert from 'node:assert/strict';
const {PEOPLE = 5, SPEAK = 'pl', SLOW = 40, PHASE = 0, EVERY = 3000} = process.env, F = 'plugin-page-files', br = await launch(), LAST = 75000;
const people = Array.from({length: Number(PEOPLE)}, (_, i) => ({id: 20 + i, name: 'Person ' + (i + 1)})), h = await real({slow: Number(SLOW), accounts: [{id: 1, name: 'Olga'}, ...people, {id: 90, name: 'Zed'}]});
const {file} = h, asked = {}, made = []; let slowest = 0; await nap(1000 * PHASE); const t0 = Date.now(), sec = () => ((Date.now() - t0) / 1000).toFixed(1);
h.file = async f => { // what each kind of file is, and how long the clicks take
  const x = f.startsWith('a/') && JSON.parse(Buffer.from(f.split('/')[2].slice(0, -3), 'base64url')), kind = x ? x.do : f.split('/')[0], t = Date.now(), r = await file(f);
  asked[kind] = (asked[kind] ?? 0) + 1; if (x && !(x.do === 'state' && x.open)) slowest = Math.max(slowest, Date.now() - t); return r; // a page or a side that opens may wait two seconds for its day
};
const push = h.calls.push.bind(h.calls); h.calls.push = c => { made.push([Date.now(), /plugin-hooks|the page/.test(c)]); return push(c); };

const visit = async ({id, name}, i) => {
  await nap(4000 * i); const p = await br.page('about:blank', {width: 1000 + 30 * i, height: 800}), said = [], on = js => p.ev(js, F), press = q => p.click(q, F), covered = `document.querySelector('dialog:not(#win)[open] p')?.textContent`;
  const until = async (what, js, ms) => { for (const end = Date.now() + ms; !await on(`!!(${js})`).catch(() => false); await nap(60)) { const text = await on(covered).catch(() => ''); if (text || Date.now() > end) throw new Error(`${name} never got to: ${what} (${text || 'waited ' + ms + ' ms'}), after ${said}`); } said.push(`${what} ${sec()}`); };
  await p.send('Emulation.setUserAgentOverride', {userAgent: 'test', acceptLanguage: SPEAK}); await p.goto(h.as(id));
  await until('the names', `document.querySelector('#gate button')`, 15000); await on(`[...document.querySelectorAll('#gate [data-who]')].find(b=>b.textContent===${JSON.stringify(name)}).dataset.here=1`); await press('#gate [data-here]'); await until('in', `taste.state&&taste.tab()!=='gate'`, 15000);
  const side = async which => {
    await nap(500); if (await on(`!!document.querySelector('#first [data-h=skip]')`)) await press('#first [data-h=skip]'); await until(`posters of ${which}`, `document.querySelectorAll('#first [data-g=known] [data-p]').length>=20`, 20000); await nap(400);
    for (let k = 0; k < 6; k++) { await press(`#first [data-g=known] [data-p]:nth-child(${1 + (i * 3 + k * 2) % 20})`); await nap(900); }
    await press('#first [data-h=go]'); const t = Date.now(); await until(`picks of ${which}`, `taste.tab()==='you'&&taste.state.day.cards.length`, 40000); said.push(`(${await on('taste.state.day.cards.length')} cards)`); return Date.now() - t;
  };
  const cards = async (n, end = Infinity) => { const l = ['skip', 'want', 'skip', 'not_for_me']; let k = 0; for (; k < n && Date.now() < end; k++) { await nap(Number(EVERY)); if (!await press(`#you [data-a=${l[k % 4]}]`).then(() => true, () => false)) break; const text = await on(covered); if (text) throw new Error(`${name} is covered at card ${k + 1}: ${text}`); } return k; };
  const wait = [await side('shows')]; await cards(3); await press('[data-side=movie]'); await until('movies', `taste.side==='movie'`, 12000); wait.push(await side('movies')); said.push(`${await cards(20, t0 + LAST)} more cards`); await nap(Math.max(0, t0 + LAST + 15000 - Date.now())); await on(`taste.send({do:'state'})`); if (await on('taste.state.day.cards.length') < 10) { const fresh = await on('taste.state.day.fresh'); said.push(fresh ? 'and new picks are offered' : 'and NO NEW PICKS'); } assert.deepEqual(p.errors, []); console.log(`     ${name}: ${said.join(', ')}`); return wait;
};
let bad = 0; try {
  const waits = (await Promise.all(people.map(visit))).flat(), most = made.reduce((m, [t], i) => Math.max(m, made.filter(([x]) => x <= t && x > t - 60000).length), 0), pages = made.filter(x => x[1]).length;
  console.log(`     files: ${JSON.stringify(asked)}\n     ${made.length} calls, ${pages} of them for pages; at most ${most} in any 60 seconds; in each minute of HolyArrs: ${h.windows}; the slowest click took ${slowest} ms, the longest wait for picks ${Math.max(...waits)} ms`);
  assert.deepEqual(h.refused, []); assert.deepEqual(h.leaks(), []); assert.ok(slowest < 1000, `a click took ${slowest} ms`); assert.ok(Math.max(...waits) < 20000, 'somebody waited too long for picks');
  console.log(`ok   ${PEOPLE} new people at once`);
} catch (e) { bad = 1; console.log(`FAIL ${PEOPLE} new people at once\n     ${e.message}\n     refused: ${h.refused.length}, in each minute: ${h.windows}`); }
await br.close(); await h.close(); process.exit(bad);
