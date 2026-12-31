// The first visit: connect or skip, tap what you loved, more shows, search, what was watched, earlier ratings, first picks.
import {fake, example, plain} from '../../tools/devhost/fake.mjs'; import {build, real as addon} from '../../tools/devhost/real.mjs'; import {plex as server} from '../../tools/devhost/plex.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path';
const F = 'plugin-page-files', br = await launch(), old = example(), ids = Object.keys(old.shows).slice(0, 24); let bad = 0;
/** The pretend HolyArrs page has no viewport tag and no colour scheme, so without this a "phone" is 980 pixels wide and dark pages get a grey ground. */
const real = async (p, {width = 1440, height = 950, light} = {}) => { await p.send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: false}); await p.until('!!document.querySelector("iframe")'); await p.ev(`document.documentElement.style.colorScheme='${light ? 'light' : 'dark'}'`); };
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
const OFF = {configured: true, connected: false, code: '', problem: '', unmatched: 0, checked: ''}, READ = {connected: true, checked: '2026-12-28T10:00:00Z'};
const fresh = (more = {}, plex = {}) => { const s = {...example(), first: true, popular: ids, answers: {}, mine: [], want: [], day: {cards: [], rows: [], cur: 0, skipped: [], fresh: false}, ...more, plex: {...OFF, ...plex}}; for (const x of Object.values(s.shows)) x.seen = 0; return s; };
/** Puts what Plex tells into the state, as the program does: episodes seen by show, the most watched first, then the well-known ones that are left. */
const watch = (s, seen) => { for (const [id, n] of Object.entries(seen)) Object.assign(s.shows[id], {seen: n, total: n}); const l = Object.keys(seen).sort((a, b) => seen[b] - seen[a]); s.mine = l; s.popular = [...l, ...s.popular.filter(id => !l.includes(id))]; return s; };
/** n more made-up well-known shows. */
const many = (s, n) => { const l = Array.from({length: n}, (_, i) => String(500000 + i)); for (const id of l) s.shows[id] = {id, name: `Show ${id.slice(-3)}`, year: 2000, seasons: 1, overview: '', poster: `https://image.tmdb.org/t/p/w500/p${id}.jpg`, backdrop: '', library: false, seen: 0, total: 0, binged: false}; s.popular = [...s.popular, ...l]; return s; };
/** Opens the first visit. until(expression, ms) also waits out the pause after a step. Clicks wait until the page takes them again after a step. */
const visit = async (o = {}, size = {}) => {
  const h = await fake({state: fresh(), ...o}), p = await br.page(h.url + (size.light ? '?theme=light' : ''), size); await real(p, size); await p.until('taste.tab()==="first"&&!!document.querySelector("#first h1")', F); await nap(380);
  return {h, p, ev: e => p.ev(e, F), until: async (e, ms) => { await p.until(e, F, ms); await nap(380); }, press: async (q, n) => { await p.click(q, F, n); await nap(380); }, tap: i => p.click(`#first [data-p="${ids[i]}"]`, F), did: what => plain(h.actions.filter(a => a.do === what)), end: () => { const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); }};
};
const title = 'document.querySelector("#first h1").textContent', says = 'document.querySelector("#first [data-say]").textContent', text = 'document.querySelector("#first").innerText';
const cards = old.day.cards, item = (id, answer, name = old.shows[id].name) => ({id, name, answer});
/** The posters of one part of the page: added, watched or known. */
const part = g => `[...document.querySelectorAll('#first [data-g=${g}]:not([hidden]) [data-p]')].map(e=>e.dataset.p)`, lit = '[...document.querySelectorAll("#first .choose [aria-pressed=true]")].map(e=>e.dataset.p)';
/** Where everything on the page is, by what it is. */
const where = `Object.fromEntries([...document.querySelectorAll('#first h1,#first input,#first .choose:not([hidden]) :is(h2,[data-p])')].filter(e=>e.offsetParent).map(e=>{const r=e.getBoundingClientRect();return [e.dataset.p??e.textContent+e.tagName,[r.x,r.y+scrollY,r.width,r.height].map(Math.round).join()]}))`;
/** Everything that was there is still in its place. */
const still = (was, now) => { for (const k in was) assert.equal(now[k], was[k], `${k} moved`); };
const spills = `[...document.querySelectorAll('#first .btn')].filter(b=>b.scrollWidth>b.clientWidth+1).map(b=>b.textContent).concat(document.documentElement.scrollWidth>innerWidth?['sideways']:[])`;

await Promise.all([
  test('starts with Connect Plex and Not now, without tabs', async () => {
    const v = await visit(); assert.deepEqual(await v.ev('[...document.querySelectorAll("#first .btn")].filter(b=>b.offsetParent).map(b=>b.textContent)'), ['Connect Plex', 'Not now']);
    assert.equal(await v.ev('document.querySelector("#tabs").hidden'), true); assert.doesNotMatch(await v.ev(text), /Jellyfin/); v.end(); }),

  test('Plex is connected and read: no second offer to connect, and what was watched comes first', async () => {
    const v = await visit({state: watch(fresh({}, READ), {[ids[5]]: 3, [ids[9]]: 40, [ids[20]]: 12})}); assert.deepEqual(await v.ev('[...document.querySelectorAll("#first .btn")].map(b=>b.textContent)'), ['Go on']); await v.press('[data-h=skip]'); await v.until('!!document.querySelector("#first [data-g=watched]")');
    assert.deepEqual(await v.ev(part('watched')), [ids[9], ids[20], ids[5]]); assert.deepEqual(await v.ev(part('known')), ids.filter((_, i) => ![5, 9, 20].includes(i)).slice(0, 12)); assert.deepEqual(await v.ev('[...document.querySelectorAll("#first .choose h2")].filter(e=>e.offsetParent).map(e=>e.textContent)'), ['You watched these', 'Well-known shows']);
    await v.tap(20); await v.press('[data-h=go]'); await v.until('taste.state.first===false'); assert.deepEqual(plain(v.h.actions), [{do: 'first', loved: [ids[20]]}]); v.end(); }),

  test('nothing moves when posters are tapped, and the way on is always there', async () => {
    const v = await visit(); await v.press('[data-h=skip]'); assert.equal((await v.ev(part('known'))).length, 24);
    const all = `JSON.stringify([${where},scrollY,document.documentElement.scrollHeight,[...document.querySelectorAll('#first .foot,#first .foot *')].slice(0,2).map(e=>{const r=e.getBoundingClientRect();return [r.x,r.y,r.width,r.height]})])`, go = 'document.querySelector("#first [data-h=go]").disabled', before = await v.ev(all);
    assert.equal(await v.ev(go), false); assert.match(await v.ev(says), /None tapped yet\. You can go on anyway/); await v.tap(0); assert.match(await v.ev(says), /^1 loved\. /); await v.tap(1); assert.match(await v.ev(says), /^2 loved\. /); await v.tap(2); assert.equal(await v.ev(says), '3 loved'); await v.tap(2); await v.tap(3);
    assert.equal(await v.ev(go), false); assert.equal(await v.ev(all), before); assert.equal(v.h.actions.length, 0);
    await v.press('[data-h=go]'); await v.until('taste.state.first===false'); assert.deepEqual(v.did('first'), [{do: 'first', loved: [ids[0], ids[1], ids[3]]}]); v.end(); }),

  test('picks come within 10 seconds when HolyArrs is slow', async () => {
    const v = await visit({on: {first: (a, h) => { Object.assign(h.state, {first: false, popular: undefined, building: true}); setTimeout(() => Object.assign(h.state, {building: false, day: old.day}), 3000); return {}; }}});
    await v.press('[data-h=skip]'); for (const i of [0, 1, 2]) await v.tap(i); const t0 = Date.now(); await v.press('[data-h=go]');
    assert.equal(await v.ev('taste.tab()'), 'first'); assert.match(await v.ev(text), /looking for shows/); await v.until('taste.tab()==="you"&&taste.state.day.cards.length>0', 9000); assert.ok(Date.now() - t0 < 10000);
    assert.equal(await v.ev('document.querySelector("#tabs").hidden'), false); assert.equal(v.did('first').length, 1); v.end(); }),

  test('picks that were made before are not shown for a moment, only the new ones', async () => {
    const cur = old.day.cards.length, v = await visit({state: fresh({day: {...old.day, cur}}), on: {first: (a, h) => { Object.assign(h.state, {first: false, popular: undefined, building: true}); setTimeout(() => Object.assign(h.state, {building: false, day: old.day}), 2000); return {}; }}});
    await v.press('[data-h=skip]'); await v.tap(0); await v.press('[data-h=go]'); assert.equal(await v.ev('taste.tab()'), 'first'); await v.until('taste.tab()==="you"', 6000); assert.equal(await v.ev('taste.state.day.cur'), old.day.cur); v.end(); }),

  test('a failed save keeps the taps and says so', async () => {
    let fail = true; const v = await visit({on: {first: (a, h) => fail ? {ok: false, say: 'Not saved, try again'} : (Object.assign(h.state, {first: false, day: old.day}), {})}});
    await v.press('[data-h=skip]'); for (const i of [0, 1, 2]) await v.tap(i); await v.press('[data-h=go]'); await v.until(`${text}.includes('Not saved, try again')`);
    assert.equal((await v.ev(lit)).length, 3); fail = false; await v.press('[data-h=go]'); await v.until('taste.tab()==="you"'); v.end(); }),

  // The built addon behind the page.
  test('taps, more shows and a found one survive when the page opens itself anew, and are gone once the first visit is finished', async () => {
    const h = await addon({limit: 1e6}), size = {width: 390, height: 844}, p = await br.page(h.url, size), ev = e => p.ev(e, F), until = (e, ms) => p.until(e, F, ms); await real(p, size); await until('taste.tab()==="first"&&!!document.querySelector("#first h1")'); await nap(380);
    await p.click('[data-h=skip]', F); await until(`${part('known')}.length===24`); await nap(380); const tap = async i => { await p.click(`#first [data-g=known] .posters>:nth-child(${i})`, F); }, now = `JSON.stringify([${title},Math.round(scrollY),${says},${lit},${part('added')},${part('known')}])`;
    await p.click('#first input', F); await p.type('spooks'); await until(`!!document.querySelector('#first .results [data-p]')`); await p.click('#first .results [data-p]', F); await p.click('#first [data-h=list]', F); await until(`${part('added')}.length===1`); await nap(380); const found = (await ev(part('added')))[0];
    for (const i of [2, 3, 4, 3]) await tap(i); await p.click('#first [data-h=others]', F); await until(`${part('known')}.length===36`); await nap(380); await tap(30); await nap(700); const was = await ev(now), address = () => p.frames().filter(u => u.includes(F)).pop(), home = address(), [, scroll, , loved, added, known] = JSON.parse(was); assert.deepEqual([loved.length, loved[0], added, known.length], [4, found, [found], 36]); assert.ok(scroll > 0);
    await ev(`taste.carryOn('Something went wrong')`); await p.click('dialog:not(#win) .btn', F); await wait('the page opens itself anew', () => address() && address() !== home); await until('taste.tab()==="first"&&!!document.querySelector("#first [aria-pressed=true]")');
    assert.equal(await ev(now), was); await nap(700); assert.equal(await ev(now), was); assert.deepEqual(h.actions.filter(a => a.do === 'first'), []);
    await p.click('[data-h=go]', F); await until('taste.tab()==="you"', 9000); const [{loved: sent}, ...more] = h.actions.filter(a => a.do === 'first'); assert.deepEqual([[...sent].sort(), more], [[...loved].sort(), []]); const place = async () => (await h.send({do: 'state'})).state.place; await wait('the place is saved', async () => (await place()).tab === 'you'); const {taps, filter} = await place(); assert.deepEqual([taps, filter], [[], 'all']); assert.deepEqual([p.errors, h.refused], [[], []]); p.close(); h.close(); }),

  // The same with a pretend Plex: the program asks it, and the page waits a moment for what was watched.
  test('signing in to Plex: what was watched comes first, by itself, and for few calls', async () => {
    const x = await server({typed: true}), dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-first-')), run = path.join(dir, 'plugin'); fs.writeFileSync(run, `#!/bin/sh\nHOLYARRS_PLUGIN_SETTING_PLEX_URL=${x.url} TASTE_PLEXTV_BASE=${x.url} exec '${build()}'\n`, {mode: 0o755});
    const h = await addon({plugin: run, limit: 1e6}), begin = Date.now(), p = await br.page(h.url), ev = e => p.ev(e, F), until = (e, ms) => p.until(e, F, ms), names = g => `[...document.querySelectorAll('#first [data-g=${g}] h3')].map(e=>e.textContent)`; await real(p);
    await until('taste.tab()==="first"&&!!document.querySelector("#first h1")'); await nap(380); await p.click('[data-h=connect]', F); await until(`${title}==='Which of these shows did you love?'`, 12000); await nap(380);
    assert.deepEqual(await ev(names('watched')), ['Battlestar Galactica', "Agatha Christie's Poirot", 'Friends']); assert.equal((await ev(names('known'))).length, 12); assert.ok(!(await ev(names('known'))).includes('Friends')); assert.match(await ev(text), /rated in Plex counts already/);
    await until(`[...document.querySelectorAll('#first [data-g=watched] img')].filter(i=>i.src).length===3`); await p.click('#first [data-h=others]', F); await nap(1200);
    // Always the same 44: 14 for lists of shows, 15 for lists of movies (12 for the well-known ones, 3 for more candidates), 2 whether Shows and Movies are switched on,
    // 1 for who has an account, 1 for the library, 1 that shows the page, and 10 files for the page. Not counted is what goes on in the background at a pace of its own, and
    // the calls that wait for work. A slow machine saves the page's place in more pieces, after each half second of rest: so one more for each half second this took longer than it does on a quiet one, where nearly all of it is waiting on purpose.
    const took = Date.now() - begin, n = h.calls.filter(c => !/\/metadata\/|lookup tmdb$|^GET .*\/plugin-hooks\/pages$/.test(c)), late = Math.max(0, Math.ceil((took - 5400) / 500)); assert.ok(n.length <= 44 + late, `${n.length} calls in ${took} ms: ${n.join(', ')}`); await p.shot('build/shots/first-plex-1440.jpg'); await ev('scrollTo(0,99999)'); await nap(300); await p.shot('build/shots/first-end-1440.jpg');
    await p.click('#first [data-g=watched] [data-p]', F); await p.click('[data-h=go]', F); await until('taste.tab()==="you"&&taste.state.day.cards.length>0', 10000); assert.equal(await ev(`taste.state.answers['1972'].answer`), 'loved'); assert.deepEqual([p.errors, h.refused, h.leaks()], [[], [], []]); p.close(); h.close(); x.close(); fs.rmSync(dir, {recursive: true}); }),

  test('taps come back too when the well-known shows are late', async () => {
    const state = fresh({popular: []}); state.place.taps = [ids[1], ids[5]]; const v = await visit({state}); assert.match(await v.ev(text), /Looking for well-known shows/); await nap(400); assert.deepEqual(v.h.state.place.taps, [ids[1], ids[5]]); assert.equal((await v.ev(lit)).length, 2);
    v.h.state.popular = ids; await v.until(`${part('known')}.length>=22`); assert.deepEqual((await v.ev(lit)).sort(), [ids[1], ids[5]].sort()); assert.match(await v.ev(says), /^2 loved/); v.end(); }),

  test('fewer than three: what was tapped is kept, and none at all is fine too', async () => {
    const v = await visit({}, {width: 390, height: 844}), foot = 'JSON.stringify([...document.querySelectorAll("#first .foot,#first .foot .btn")].map(e=>{const r=e.getBoundingClientRect();return [r.x,r.y,r.width,r.height]}))';
    await v.press('[data-h=skip]'); const was = await v.ev(foot); for (const i of [0, 1, 2, 2]) { await v.tap(i); assert.equal(await v.ev(foot), was); }
    await v.press('[data-h=go]'); await v.until('taste.state.first===false'); assert.deepEqual(plain(v.h.actions), [{do: 'first', loved: [ids[0], ids[1]]}]); v.end();
    const w = await visit(); await w.press('[data-h=skip]'); await w.press('[data-h=go]'); await w.until('taste.tab()==="you"', 2000); assert.deepEqual(w.h.actions, []); await wait('the place is saved', () => w.h.state.place.tab === 'you'); w.end(); }),

  test('none tapped, but something was watched: the first picks come from that', async () => {
    const v = await visit({state: watch(fresh({}, READ), {[ids[3]]: 20})}); await v.press('[data-h=skip]'); await v.until('!!document.querySelector("#first [data-g=watched]")'); await v.press('[data-h=go]'); assert.match(await v.ev(text), /looking for shows/); await wait('the place is saved', () => v.h.state.place.tab === '');
    Object.assign(v.h.state, {first: false, popular: undefined, day: old.day}); await v.until('taste.tab()==="you"&&taste.state.day.cards.length>0'); assert.deepEqual(v.h.actions, []); v.end(); }),

  test('Show me others: a dozen more below, as often as wanted, and nothing else moves', async () => {
    const v = await visit({state: many(fresh(), 100)}, {width: 1000, height: 700}); await v.press('[data-h=skip]'); await v.tap(3); await v.p.click('#first [data-h=others]', F); await nap(50); await v.ev(`document.querySelector('#first [data-h=go]').scrollIntoView({block:'nearest'})`); await nap(380);
    for (let n = 36; n <= 120; n += 12) { const was = await v.ev(where); assert.equal((await v.ev(part('known'))).length, n); await v.ev(`document.querySelector('#first [data-h=others]').scrollIntoView({block:'center'})`); const y = await v.ev('scrollY'); await v.press('[data-h=others]', n === 60 ? 2 : 1); assert.equal(await v.ev('scrollY'), y); still(was, await v.ev(where)); }
    const l = await v.ev(part('known')); assert.equal(l.length, 124); assert.equal(new Set(l).size, 124); assert.deepEqual(await v.ev(lit), [ids[3]]); assert.equal(await v.ev(`!!document.querySelector('#first [data-h=others]')`), false); assert.match(await v.ev(text), /That's all of them\. Search above/); assert.equal(v.h.actions.length, 0); v.end(); }),

  test('search: a found show is tapped like the others and stays, as a chosen one', async () => {
    const state = fresh(); state.popular = ids.slice(0, 20); const v = await visit({state}, {width: 390, height: 844}); await v.press('[data-h=skip]'); await v.tap(2); await v.ev('scrollTo(0,150)'); const at = 'JSON.stringify([scrollY,document.querySelector("#first input").getBoundingClientRect().top])', was = await v.ev(at), name = old.shows[ids[22]].name;
    const results = '[...document.querySelectorAll("#first .results [data-p]")].map(e=>[e.dataset.p,e.getAttribute("aria-pressed")])', type = async w => { await v.p.click('#first input', F); await v.p.type(w); };
    await type(name); await v.until(`${results}.length===1`); assert.equal(await v.ev(at), was); assert.deepEqual(v.did('search'), [{do: 'search', words: name}]); assert.equal(await v.ev('document.querySelector("#first .choose").hidden'), true); assert.match(await v.ev(text), /1 show found/);
    await v.p.click('#first .results [data-p]', F); assert.deepEqual(await v.ev(results), [[ids[22], 'true']]); assert.match(await v.ev(says), /^2 loved/); await v.press('[data-h=list]'); assert.deepEqual(await v.ev(part('added')), [ids[22]]); assert.deepEqual((await v.ev(lit)).sort(), [ids[2], ids[22]].sort()); assert.match(await v.ev(text), /You added these/); assert.equal(await v.ev('document.querySelector("#first input").value'), '');
    await type(old.shows[ids[4]].name); await v.until(`${results}.length===1`); await v.p.click('#first .results [data-p]', F); await v.press('[data-h=list]'); assert.deepEqual(await v.ev(part('added')), [ids[22]], 'a show that is on the page already is not there twice'); assert.ok((await v.ev(lit)).includes(ids[4]));
    await type('monk'); await v.until(`${results}.length===1`); await v.ev(`{const i=document.querySelector('#first input');i.value='';i.dispatchEvent(new Event('input',{bubbles:true}))}`); assert.equal(await v.ev('document.querySelector("#first .choose").hidden'), false); assert.equal(await v.ev('document.activeElement.matches("#first input")'), true); assert.deepEqual(await v.ev(part('added')), [ids[22]]);
    await type('nothing like this'); await v.until(`${text}.includes('No show found')`); await v.press('[data-h=list]'); await v.press('[data-h=go]'); await v.until('taste.state.first===false'); assert.deepEqual(v.did('first'), [{do: 'first', loved: [ids[2], ids[22], ids[4]]}]); v.end(); }),

  test('typed words come back after Carry on, with the results and the taps', async () => {
    const v = await visit(); await v.press('[data-h=skip]'); await v.tap(2); await v.p.click('#first input', F); await v.p.type('friends'); await v.until(`document.querySelectorAll('#first .results [data-p]').length===1`); await v.p.click('#first .results [data-p]', F); const now = `JSON.stringify([document.querySelector('#first input').value,document.querySelector('#first .choose').hidden,[...document.querySelectorAll('#first .results [data-p]')].map(e=>[e.dataset.p,e.getAttribute('aria-pressed')]),${says}])`, was = await v.ev(now), born = await v.ev('performance.timeOrigin');
    await v.ev(`taste.carryOn('Something went wrong')`); await v.p.click('dialog:not(#win) .btn', F); await v.p.until(`performance.timeOrigin!==${born}&&taste.tab()==='first'&&document.querySelectorAll('#first .results [data-p]').length===1`, F, 6000); await nap(300); assert.equal(await v.ev(now), was);
    await v.press('[data-h=list]'); assert.equal((await v.ev(lit)).length, 2); await v.press('[data-h=go]'); await v.until('taste.state.first===false'); v.end(); }),

  test('while someone taps the place is hardly ever saved, but who goes on without a tap is known at once', async () => {
    const saved = [], on = {place: (a, h) => { saved.push([a.place.tab, a.place.taps.length]); h.state.place = a.place; return {}; }}, v = await visit({on}); await v.press('[data-h=skip]'); for (const i of [0, 1, 2, 3, 4, 5]) { await v.tap(i); await nap(550); }
    assert.ok(saved.filter(([tab]) => tab === 'first').length <= 1, `${saved.length} times`); await v.p.click('#tabs [data-tab=want]', F); await nap(100); assert.deepEqual(saved.at(-1), ['first', 6], 'a click that leads away saves the taps'); v.end();
    saved.length = 0; const w = await visit({on}); await w.press('[data-h=skip]'); await w.p.click('#first [data-h=go]', F); await w.until(`taste.tab()==='you'`, 2000); await nap(700); assert.deepEqual(saved.map(([tab]) => tab).filter((x, i, l) => x !== l[i - 1]), ['first', 'you']); w.end(); }),

  test('someone who goes on tapping and leaves loses only what they tapped in the last four seconds', async () => {
    const saved = [], tapped = [], v = await visit({on: {place: (a, h) => { saved.push([a.place.tab, a.place.taps.length]); h.state.place = a.place; return {}; }, first: (a, h) => { Object.assign(h.state, {first: false, popular: undefined, building: true}); setTimeout(() => Object.assign(h.state, {building: false, day: old.day}), 3000); return {}; }}}), begin = Date.now(); await v.press('[data-h=skip]'); for (let i = 0; i < 11; i++) { await v.tap(i); tapped.push(Date.now()); await nap(850); }
    const now = Date.now(), before = tapped.filter(t => now - t > 4500).length; assert.ok(before > 3); assert.ok((saved.at(-1)?.[1] ?? 0) >= before, `${before} were tapped more than four seconds ago, saved: ${saved}`); assert.ok(saved.length <= (now - begin) / 4000, `${saved.length} times`);
    await v.tap(11); await nap(800); await v.press('[data-h=go]'); await v.until(`taste.tab()==='you'`, 9000); assert.deepEqual(saved.filter(([tab]) => !tab), [], 'the picks are being made: the taps are saved with them, and the place would only cost calls'); v.end(); }),

  test('search: one at a time, the last words win, and one that fails says so', async () => {
    let open = 0, most = 0, fail = false; const v = await visit({on: {search: async (a, h) => { most = Math.max(most, ++open); await nap(600); open--; return fail ? {ok: false, say: 'The search got no answer'} : {found: Object.values(h.state.shows).filter(s => s.name.toLowerCase().includes(a.words)).map(s => s.id)}; }}});
    await v.press('[data-h=skip]'); await v.p.click('#first input', F); await v.p.type('fri'); await nap(500); await v.p.type('ends'); await v.until(`${text}.includes('1 show found')`); assert.deepEqual(v.did('search').map(a => a.words), ['fri', 'friends']); assert.equal(most, 1); assert.deepEqual(await v.ev('[...document.querySelectorAll("#first .results h3")].map(e=>e.textContent)'), ['Friends']);
    fail = true; await v.p.type('x'); await v.until(`${text}.includes('The search got no answer')`); fail = false; await v.p.key('Enter'); await v.until(`${text}.includes('No show found')`); v.end(); }),

  test('Plex takes long: the page goes on, keeps a line for it, and moves nothing until that is pressed', async () => {
    const v = await visit({state: fresh({}, {connected: true})}, {width: 390, height: 844}); await v.press('[data-h=skip]'); await v.until(`${text}.includes('Reading what you watched')`); assert.equal(v.h.state.place.tab, 'first'); await v.press('[data-h=now]'); assert.equal(await v.ev(title), 'Which of these shows did you love?'); assert.match(await v.ev(text), /Plex is still being read/);
    await v.tap(0); await v.tap(7); await v.ev('scrollTo(0,300)'); const was = await v.ev(where); watch(v.h.state, {[ids[7]]: 30, [ids[11]]: 9}); Object.assign(v.h.state.plex, READ); await v.until(`!!document.querySelector('#first [data-h=watched]')`, 9000); assert.equal(await v.ev('scrollY'), 300); still(was, await v.ev(where)); assert.deepEqual(await v.ev(part('watched')), []);
    await v.press('[data-h=watched]'); assert.deepEqual(await v.ev(part('watched')), [ids[7], ids[11]]); assert.deepEqual(await v.ev(lit), [ids[7], ids[0]]); const l = await v.ev(part('known')); assert.ok(!l.includes(ids[7]) && !l.includes(ids[11]) && l.length === 22); assert.equal(await v.ev('scrollY'), 0); assert.doesNotMatch(await v.ev(text), /still being read|Show what you watched/); v.end(); }),

  test('Plex has nothing to show, or stops answering: the line says so and nothing moves', async () => {
    for (const [change, words] of [[READ, /nothing here that you watched/], [{problem: 'plex.problem.away'}, /Plex couldn't be read/]]) {
      const v = await visit({state: fresh({}, {connected: true})}, {width: 390, height: 844}); await v.press('[data-h=skip]'); await v.press('[data-h=now]'); const was = await v.ev(where); Object.assign(v.h.state.plex, change); await v.until(`!${text}.includes('still being read')`, 9000); assert.match(await v.ev(text), words); still(was, await v.ev(where)); v.end(); } }),

  test('posters that come late fill their places, and nothing moves', async () => {
    const state = watch(fresh({}, READ), {[ids[1]]: 9, [ids[2]]: 8}), poster = state.shows[ids[1]].poster; state.shows[ids[1]].poster = ''; const v = await visit({state}); await v.press('[data-h=skip]'); await v.until('!!document.querySelector("#first [data-g=watched]")'); const img = `!!document.querySelector('#first [data-p="${ids[1]}"] img')`, was = await v.ev(where);
    assert.equal(await v.ev(img), false); state.shows[ids[1]].poster = poster; await v.until(img); still(was, await v.ev(where)); v.end(); }),

  ...[[1000, 700], [390, 700]].map(([width, height]) => test(`the bar never hides the poster the keyboard is on (${width}x${height})`, async () => {
    const v = await visit({}, {width, height}); await v.press('[data-h=skip]'); const hidden = [];
    await v.p.key('Tab'); for (let i = 0; i < 12; i++) { await v.p.key('Tab'); const e = await v.ev(`(()=>{const p=document.activeElement;return p.dataset.p?[p.textContent,Math.round(p.getBoundingClientRect().bottom-document.querySelector('#first .foot').getBoundingClientRect().top)]:null})()`); assert.ok(e, 'not on a poster'); if (e[1] > 0) hidden.push(e); }
    assert.deepEqual(hidden, []); v.end(); })),

  test("signed in with an account that can't use the server: the page says so and goes on", async () => {
    const v = await visit({on: {'plex-check': (a, h) => { Object.assign(h.state.plex, {code: '', connected: true, problem: 'plex.problem.address'}); return {}; }}}); await v.press('[data-h=connect]'); await v.until(`${title}==='Which of these shows did you love?'`); assert.match(await v.ev(text), /doesn't lead to a server your account can use/); v.end(); }),

  test('a double click on Skip taps no show', async () => { const v = await visit(); await v.press('[data-h=skip]', 2); assert.equal(await v.ev(title), 'Which of these shows did you love?'); assert.equal((await v.ev(lit)).length, 0); v.end(); }),

  test('connecting: a code, one line for HolyArrs, and on by itself', async () => {
    const v = await visit({state: fresh(), on: {'plex-check': (a, h) => { Object.assign(h.state.plex, {code: '', connected: true, problem: 'plex.problem.blocked', allow: 'a.plex.direct:1', servers: [{name: 'Attic', allow: '', problem: 'blocked', checked: ''}]}); return {}; }}});
    await v.press('[data-h=connect]'); await v.until('document.querySelector("#first .code")?.textContent==="K7QF"'); await v.until('!!document.querySelector("#first .paste")'); assert.match(await v.ev(text), /One last step[^]*Attic[^]*Also allow your own server/);
    Object.assign(v.h.state.plex, {problem: '', servers: [{name: 'Attic', allow: '', problem: '', checked: ''}]}); await v.until(`${text}.includes('Reading what you watched')`); watch(v.h.state, {[ids[6]]: 11}); v.h.state.plex.checked = READ.checked; await v.until(`${title}==='Which of these shows did you love?'`);
    assert.deepEqual(await v.ev(part('watched')), [ids[6]]); assert.doesNotMatch(await v.ev(text), /still being read/); assert.equal(v.did('plex-start').length, 1); await nap(3300); assert.equal(v.did('plex-check').length, 1); v.end(); }),

  test('Back stops the checking', async () => { const v = await visit({on: {'plex-check': () => ({})}}); await v.press('[data-h=connect]'); await v.until('!!document.querySelector("#first .code")'); await v.press('[data-h=back]'); assert.equal(await v.ev(title), 'Find more of what you love'); const n = v.did('plex-check').length; await nap(3400); assert.equal(v.did('plex-check').length, n); v.end(); }),

  test('a page that reopens while a code is shown goes on with that code', async () => { const v = await visit({state: fresh({}, {code: 'AB12'}), on: {'plex-check': (a, h) => { Object.assign(h.state.plex, {...READ, code: ''}); return {}; }}}); await v.until(`${title}==='Which of these shows did you love?'`, 5000); assert.equal(v.did('plex-start').length, 0); v.end(); }),

  test('earlier ratings: every show with its answer before anything counts', async () => {
    const state = fresh({import: {rated: 3, skipped: 1, items: [item(ids[0], 'loved'), item(ids[1], 'disliked', '<b>Zoë & "Łódź"</b>'), item(ids[2], 'not_for_me'), item(ids[3], 'liked')], left: ['A lost one']}}); state.answers[ids[3]] = {answer: 'dropped', from: 'page', note: '', understood: []};
    const v = await visit({state, on: {'import-add': (a, h) => { h.state.answers[ids[0]] = {answer: 'loved', from: 'import'}; Object.assign(h.state, {import: null, first: false, popular: undefined, day: old.day}); return {}; }}});
    await v.press('[data-h=look]'); const rows = await v.ev('[...document.querySelectorAll("#first li")].map(l=>[...l.children].map(c=>c.textContent))');
    assert.deepEqual(rows, [[old.shows[ids[0]].name, 'You loved it'], ['<b>Zoë & "Łódź"</b>', "You didn't like it"], [old.shows[ids[3]].name, 'You dropped it · stays as it is'], [old.shows[ids[2]].name, 'Not for you']]);
    assert.match(await v.ev(text), /A lost one/); assert.equal(v.h.actions.length, 0); await v.press('[data-h=later]'); assert.equal(v.h.actions.length, 0);
    await v.press('[data-h=look]'); await v.press('[data-h=add]', 2); await v.until(`${title}==='Find more of what you love'`); assert.deepEqual(plain(v.h.actions), [{do: 'import-add'}]);
    assert.equal(await v.ev('!!document.querySelector("#first [data-h=look]")?.offsetParent'), false); await v.press('[data-h=skip]'); await v.until('taste.tab()==="you"'); v.end(); }),

  test('well-known shows that come late', async () => { const v = await visit({state: fresh({popular: []})}); await v.press('[data-h=skip]'); assert.match(await v.ev(text), /Looking for well-known shows/);
    await v.ev('{const send=taste.send;let n=0;taste.send=a=>a.do==="state"&&!n++?Promise.resolve({ok:false,lost:true,say:""}):send(a)}'); v.h.state.popular = ids; // the next look gets lost
    await v.until(`${part('known')}.length===24`); v.end(); }),

  test('no well-known shows: the way on still works', async () => { const v = await visit({state: fresh({popular: []})}); await v.press('[data-h=skip]'); await v.press('[data-h=go]'); await v.until('taste.tab()==="you"'); assert.equal(v.h.actions.length, 0); v.end(); }),

  test('by keyboard', async () => {
    const v = await visit(), tab = async q => { for (let i = 0; i < 40; i++) { if (await v.ev(`document.activeElement.matches(${JSON.stringify(q)})`)) return; await v.p.key('Tab'); } throw new Error('never reached ' + q); };
    await v.ev('document.querySelector("#first h1").focus()'); await tab('[data-h=skip]'); await v.p.key('Enter'); await nap(380); assert.equal(await v.ev('document.activeElement===document.querySelector("#first h1")'), true);
    for (const i of [0, 1, 2]) { await tab(`[data-p="${ids[i]}"]`); await v.p.key('Enter'); assert.equal(await v.ev('document.activeElement.getAttribute("aria-pressed")'), 'true'); }
    await tab('[data-h=go]'); await v.p.key('Enter'); await v.until('taste.state.first===false'); v.end(); }),

  ...[[1440, 950, false], [390, 844, false], [1440, 950, true], [390, 844, true]].map(([width, height, light]) => test(`fits at ${width}x${height}${light ? ' in light' : ''}`, async () => {
    const items = ids.map((id, i) => item(id, ['loved', 'liked', 'disliked', 'not_for_me'][i % 4])), state = fresh({import: {rated: 18, skipped: 6, items, left: ['A lost one', 'Another']}}); state.shows = structuredClone(state.shows); Object.assign(state.shows[ids[4]], {name: 'A very long name for a show that never seems to end', poster: ''});
    const v = await visit({state, on: {'plex-check': () => ({})}}, {width, height, light, dark: !light}), at = async n => { assert.equal(await v.ev('innerWidth'), width); assert.deepEqual(await v.ev(spills), [], n); assert.doesNotMatch(await v.ev(text), /\b(first|plex|import|act|state|app)\.(?!tv)[a-z_]+/, n); await v.p.shot(`build/shots/first-${n}-${width}${light ? '-light' : ''}.jpg`); };
    await at('start'); await v.press('[data-h=look]'); await at('earlier'); await v.press('[data-h=later]'); await v.press('[data-h=connect]'); await v.until('!!document.querySelector("#first .code")'); await at('code');
    const servers = ['blocked', 'lost'].map((problem, i) => ({name: ['Living room', 'Attic'][i], allow: '', problem, checked: ''})); Object.assign(v.h.state.plex, {code: '', connected: true, allow: 'a-long-name-that-nobody-has-to-read.example.com:32400, '.repeat(4), servers}); await v.until('!!document.querySelector("#first .paste")'); await at('setup');
    await v.press('[data-h=back]'); Object.assign(v.h.state.plex, OFF, {connected: true, allow: '', servers: []}); await v.ev('taste.send({do:"state"})'); await v.press('[data-h=skip]'); await at('reading'); await v.press('[data-h=now]'); await v.tap(0); await v.tap(1); await nap(200); await at('pick');
    watch(v.h.state, {[ids[4]]: 30, [ids[8]]: 9}); Object.assign(v.h.state.plex, READ); await v.until(`!!document.querySelector('#first [data-h=watched]')`, 9000); await v.press('[data-h=watched]'); await at('watched'); await v.p.click('#first input', F); await v.p.type('star'); await v.until('document.querySelectorAll("#first .results [data-p]").length>1'); await v.p.click('#first .results [data-p]', F); await nap(200); await at('search'); await v.press('[data-h=list]'); await at('added'); v.end(); })),
]);
await br.close(); process.exit(bad ? 1 : 0);
