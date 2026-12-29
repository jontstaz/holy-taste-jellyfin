// What people on IMDb say: on the card, in the windows, on the list and under the posters. A score that comes late moves nothing.
import {fake, example} from '../../tools/devhost/fake.mjs'; import {rated, real} from '../../tools/devhost/real.mjs'; import {launch, nap} from './browser.mjs'; import assert from 'node:assert/strict';
const F = 'plugin-page-files', br = await launch(), all = []; let bad = 0;
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
const open = async (o = {}, {width = 1440, height = 950} = {}) => {
  const h = await fake(o), p = await br.page(h.url + (o.theme ? '?theme=' + o.theme : ''), {width: 1440, height, dark: o.theme !== 'light'}); all.push({h, p});
  await p.send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: false}); await p.until('!!taste.tab()&&!!taste.state', F, 15000); await nap(400); const q = x => p.ev(x, F);
  return {h, p, q, sync: () => q(`taste.send({do:'state'}).then(()=>1)`), text: s => q(`document.querySelector(${JSON.stringify(s)}).innerText.replace(/\\s+/g,' ').trim()`), show: async t => { await q(`taste.show('${t}')`); await nap(50); }}; };
/** Where everything stands. The words of a score are left out: they are what may change. */
const SPOTS = `JSON.stringify([...document.querySelectorAll('.view:not([hidden]) *,#win[open],#win[open] *')].filter(e=>!e.closest('svg')).map(e=>{const r=e.getBoundingClientRect();return [e.tagName,r.left,r.top+scrollY,r.width,r.height].map(v=>typeof v==='number'?Math.round(v*4)/4:v).join(' ')}).concat(document.documentElement.scrollHeight))`;
const [A, NONE, FEW] = ['32868', '31631', '4271'], CARD = '#you .hero .meta', WIN = '#win .meta', small = id => `#you [data-show="${id}"] small`;
const want = (s, ...ids) => { s.want = ids; for (const id of ids) s.answers[id] = {answer: 'want', from: 'page', note: '', understood: []}; };

await Promise.all([
  test('on the card and in the window: the score, and how many people gave one', async () => {
    const x = await open(), s = x.h.state.shows; assert.equal(await x.text(CARD), '2010 · 4 seasons · IMDb 7.6 (120K votes)');
    await x.q(`taste.showWindow('${A}')`); assert.equal(await x.text(WIN), '2010 · 4 seasons · IMDb 7.6 (120K votes)'); await x.p.shot('build/shots/imdb-window.jpg'); await x.q('taste.closeWindow()');
    for (const [imdb, raters, words] of [[8, 1100000, 'IMDb 8.0 (1.1M votes)'], [9.5, 999999, 'IMDb 9.5 (1M votes)'], [7.3, 1234, 'IMDb 7.3 (1.2K votes)'], [6.1, 500, 'IMDb 6.1 (500 votes)'], [8.5, 499, 'IMDb 8.5, only 499 votes so far'], [8.5, 90, 'IMDb 8.5, only 90 votes so far']]) {
      Object.assign(s[A], {imdb, raters}); await x.sync(); assert.equal(await x.text(CARD), '2010 · 4 seasons · ' + words); }
    Object.assign(s[A], {library: true}); await x.sync(); assert.match(await x.text(CARD), /^2010 · 4 seasons · In your library · IMDb/); Object.assign(s[A], {library: false, year: 0, seasons: 0}); await x.sync(); assert.equal(await x.text(CARD), 'IMDb 8.5, only 90 votes so far');
    await x.show('mine'); await x.q(`taste.mineWindow('1404')`); assert.match(await x.text(WIN), /^2007 · .*You watched .* · IMDb 8.2 \(140K votes\)$/); }),
  test('on the list and under the posters: only the score, and that few people gave one', async () => {
    const state = example(); want(state, A, FEW, NONE); const x = await open({state}); await x.show('want');
    assert.match(await x.text(`#want [data-id="${A}"]`), /2010 · 4 seasons · IMDb 7.6 Because/); assert.match(await x.text(`#want [data-id="${FEW}"]`), /IMDb 8.5, few votes/); assert.doesNotMatch(await x.text(`#want [data-id="${NONE}"]`), /IMDb/); await x.p.shot('build/shots/imdb-list.jpg');
    delete state.answers[FEW]; Object.assign(x.h.state.shows['2919'], {library: true}); Object.assign(x.h.state.shows['62816'], {library: true, imdb: 0, raters: 0}); await x.show('you'); await x.sync();
    assert.equal(await x.text(small(A)), 'On your list'); assert.equal(await x.text(small('4046')), 'IMDb 8.2'); assert.equal(await x.text(small(FEW)), 'IMDb 8.5, few votes'); assert.equal(await x.text(small('2919')), 'IMDb 8.0 · In library'); assert.equal(await x.text(small('62816')), 'In your library');
    assert.deepEqual(await x.q(`[...document.querySelectorAll('#you .pc small')].filter(e=>e.scrollWidth>e.clientWidth).map(e=>e.textContent)`), []); await x.p.shot('build/shots/imdb-rows.jpg');
    await x.q(`taste.send({do:'answer',id:'4046',answer:'not_for_me'})`); assert.equal(await x.text(small('4046')), 'Not for you'); await x.q(`taste.send({do:'undo'})`); assert.equal(await x.text(small('4046')), 'IMDb 8.2'); }),
  ...[[1440, 950], [390, 844], [360, 740], [320, 700]].map(([width, height]) => test(`a score that comes late, or goes, moves nothing (${width} wide)`, async () => {
    const state = example(), ids = Object.keys(state.shows), later = structuredClone(state.shows), short = Object.fromEntries(ids.map((id, i) => [id, {imdb: 8.5, raters: 5 + i}])); state.shows[A].library = true; want(state, FEW, '87917', NONE);
    const set = f => { for (const id of ids) Object.assign(x.h.state.shows[id], f(id)); return x.sync(); }, none = () => ({imdb: 0, raters: 0}); for (const id of ids) Object.assign(state.shows[id], none());
    const x = await open({state}, {width, height}); const places = {card: () => x.show('you'), window: () => x.q(`taste.showWindow('${A}')`), list: async () => { await x.q('taste.closeWindow()'); await x.show('want'); }, mine: async () => { await x.show('mine'); await x.q(`taste.mineWindow('1404')`); }};
    for (const [name, go] of Object.entries(places)) {
      await go(); await nap(80); const was = await x.q(SPOTS), node = `document.querySelector('${name === 'card' ? '.hero' : name === 'list' ? '#want' : '#win'} .btn')`; assert.doesNotMatch(await x.q('document.body.innerText.replace(/courtesy of IMDb/,"")'), /IMDb/); await x.q(`window.same=${node}`);
      for (const f of [id => ({imdb: later[id].imdb || 7.7, raters: later[id].raters || 888000}), id => short[id], none]) { await set(f); const now = await x.q(SPOTS); if (now !== was) { const [a, b] = [JSON.parse(was), JSON.parse(now)], i = a.findIndex((v, n) => v !== b[n]); assert.fail(`${name}: ${a[i]} became ${b[i]}`); }
        if (f !== none) { assert.match(await x.q('document.body.innerText.replace(/courtesy of IMDb/,"")'), /IMDb \d/, name); if (name === 'card' || name === 'mine') await x.p.shot(`build/shots/imdb-late-${name}-${width}.jpg`); } }
      assert.equal(await x.q(`window.same===${node}`), true, name + ': a button was swapped under the finger'); }
    assert.equal(await x.q('document.documentElement.scrollWidth<=innerWidth'), true); assert.deepEqual(x.p.errors, []); })),
  test('the thanks to IMDb stand once at the bottom of For you', async () => {
    const x = await open(), line = 'Information courtesy of IMDb (https://www.imdb.com). Used with permission.'; assert.equal((await x.q('document.body.textContent')).split('courtesy').length, 2 + (await x.q(`document.querySelectorAll('script').length&&[...document.scripts].filter(s=>s.textContent.includes('courtesy')).length`)));
    assert.equal(await x.q(`document.querySelector('#you').lastElementChild.textContent`), line); assert.ok(await x.q(`parseFloat(getComputedStyle(document.querySelector('#you').lastElementChild).fontSize)`) <= 13); }),
  ...[['desktop', 1440, 950], ['phone', 390, 844]].flatMap(([name, width, height]) => ['dark', 'light'].map(theme => test(`looks right: ${name}, ${theme}`, async () => { const x = await open({theme}, {width, height}); await nap(200); await x.p.shot(`build/shots/imdb-${name}-${theme}.jpg`); await x.q('scrollTo(0,99999)'); await nap(80); await x.p.shot(`build/shots/imdb-${name}-${theme}-end.jpg`); assert.equal(await x.q('document.documentElement.scrollWidth<=innerWidth'), true); }))),
  test('with the built addon: the first cards get their scores by themselves', async () => {
    // They come after 10 or after 23 seconds, depending on how the program's rounds fall.
    const h = await real({people: 'spies'}); let s; for (const end = Date.now() + 28000; Date.now() < end; await nap(300)) { s = (await h.send({do: 'state'})).state; if (s.day.cards.slice(0, 3).every(c => s.shows[c.id].imdb)) break; }
    try { for (const {id} of s.day.cards.slice(0, 3)) assert.deepEqual({imdb: s.shows[id].imdb, raters: s.shows[id].raters}, rated(id), `show ${id}`); assert.equal(h.ratings, 1); assert.deepEqual([h.refused, h.leaks()], [[], []]); } finally { await h.close(); } }),
]);
await test('no page errors', async () => { for (const {p} of all) assert.deepEqual(p.errors, []); });
await br.close(); for (const {h} of all) h.close(); process.exit(bad ? 1 : 0);
