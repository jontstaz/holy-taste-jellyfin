// Five people with 1,000 watched movies each, on one processor and 512 MB. It measures time, so run it alone: node test/page/load.mjs
import {build, imdb, many, real} from '../../tools/devhost/real.mjs'; import {launch, nap} from './browser.mjs'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path'; import assert from 'node:assert/strict';
const F = 'plugin-page-files', N = 1000, PEOPLE = ['owner', 'p2', 'p3', 'p4', 'p5'], NEW = 'p6', dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-load-')); let bad = 0;
process.once('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
const test = async (name, f) => { try { const said = await f(); console.log('ok  ', `${name}: ${said}`); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
const ago = hours => new Date(Date.now() - hours * 3600e3).toISOString(), most = l => Math.round(Math.max(...l)), ninth = l => Math.round([...l].sort((a, b) => a - b)[Math.ceil(l.length * .9) - 1]);

// Everybody has movies of their own, which is the most there can be. Answering 5,000 of them would take minutes, so the files are there from the start, with the details.
const all = many(N * PEOPLE.length), id = t => 'm' + t.tmdb_id;
for (const d of ['profiles', 'shows']) fs.mkdirSync(path.join(dir, 'data', d), {recursive: true});
for (const t of all) fs.writeFileSync(path.join(dir, 'data/shows', id(t) + '.json'), JSON.stringify({...t, tmdb_id: id(t), kept_at: ago(1), kept_imdb: imdb(id(t))}));
PEOPLE.forEach((who, n) => {
  const entries = {}, watched = {};
  all.slice(n * N, n * N + N).forEach((t, i) => {
    const answer = ['loved', 'liked', 'disliked', '', ''][i % 5]; watched[id(t)] = {total: 1, seen: 1, last: ago(24 + 5 * i)};
    if (answer) entries[id(t)] = {answer, at: ago(20 + i), from: i % 2 ? 'page' : 'plex', ...(i % 10 === 1 && {note: 'Slow, but I like the battles in space'})};
  });
  fs.writeFileSync(path.join(dir, 'data/profiles', who + '.json'), JSON.stringify({format: 2, side: 'movie', movies: {met: true, day: {}, place: {tab: 'mine'}}, opened: ago(30), entries, watched}));
});
fs.writeFileSync(path.join(dir, 'plugin'), `#!/bin/sh\ncp -r '${dir}/data/.' . && exec '${build()}'\n`, {mode: 0o755});

const h = await real({plugin: path.join(dir, 'plugin'), more: all, accounts: [1, 2, 3, 4, 5, 6].map(n => ({id: n, name: `Person ${n}`})), env: {GOMAXPROCS: '1', GOMEMLIMIT: '400MiB'}}), br = await launch();
const sizes = [], memory = [], file = h.file; let way = f => f; // way: what happens to an answer on its way to the page
h.file = async (p, v) => { const f = await file(p, v); if (!p.startsWith('a/')) return f; sizes.push(f.body.length / 1024); return way(f); };
const watching = setInterval(() => memory.push(h.memory()), 200);
/** Opens the page and says how long it took until the movies were up. */
const open = async () => { const t = Date.now(), p = await br.page(h.url); await p.until(`document.querySelectorAll('#mine [data-mine]').length>=${N - 1}`, F, 15000); return [p, Date.now() - t]; };
/** Rates movies in My movies, one after the other, and gives how long each took from the press until its line in the list said so: that comes from the state the program sent. */
const rate = (p, from, n) => p.ev(`(async()=>{const out=[],tiles=[...document.querySelectorAll('#mine .own [data-mine]')].slice(${from},${from + n}),frame=()=>new Promise(r=>requestAnimationFrame(()=>setTimeout(r)));
  for(const e of tiles){const small=e.querySelector('small'),was=small.textContent;taste.mineWindow(e.dataset.mine);await frame();const b=document.querySelector('#win .rate [data-a]:not([aria-pressed])'),t=performance.now();b.click();while(small.textContent===was&&performance.now()-t<5000)await frame();out.push(performance.now()-t);taste.closeWindow();await frame()}return out})()`, F);
const ms = l => `${ninth(l)} ms nine times out of ten, ${most(l)} at most`;

// The ratings from IMDb come within seconds of the start, all at once. That changes every movie, one time.
for (const end = Date.now() + 20000; ; await nap(200)) { const {state: s} = await h.send({do: 'state'}, {side: 'movie'}); if (s.mine.every(i => s.shows[i].raters)) break; if (Date.now() > end) throw new Error('the ratings never came'); }
sizes.length = 0; const [p, first] = await open();
await test('a page with 1,000 movies opens', async () => { assert.equal(await p.ev(`taste.state.mine.filter(i=>/ \\(\\d+\\)$/.test(taste.state.shows[i].name)).length`, F), N, 'their details were not taken'); return `${first} ms, a state of ${most(sizes)} KB`; });
await test('an answer is saved and drawn within 500 ms', async () => { sizes.length = 0; const l = await rate(p, 0, 20); assert.ok(ninth(l) < 500, ms(l)); return ms(l); });
await test('the state after an answer is under 60 KB', async () => { assert.ok(sizes.length >= 20 && most(sizes) < 60, `${most(sizes)} KB`); return `${most(sizes)} KB at most`; });
await test('answers that cross or get lost leave the page with what a whole state holds', async () => {
  const [a, b, c] = await p.ev(`taste.state.mine.filter(i=>!taste.state.answers[i]).slice(0,3)`, F), same = async () => {
    const {state: {shows, answers}} = await h.send({do: 'state'}, {side: 'movie'}), now = JSON.parse(await p.ev('JSON.stringify([taste.state.shows,taste.state.answers])', F)); assert.ok(Object.keys(shows).length >= N);
    for (const [i, {imdb, raters}] of Object.entries(shows)) if (now[0][i]?.imdb === 0) Object.assign(now[0][i], {imdb, raters}); // a rating from IMDb can come at any time, also between the two
    assert.deepEqual(now, [shows, answers]); };
  const say = (id, answer) => `taste.send({do:'answer',id:'${id}',answer:'${answer}'})`; await same();
  let n = 0; way = async f => { if (!n++) await nap(300); return f; }; await p.ev(`Promise.all([${say(a, 'loved')},${say(b, 'liked')}])`, F); assert.ok(n === 2 || n === 3, `${n} answers`); // an older state is left alone, and a newer part that doesn't fit is asked for again as a whole: await same();
  n = 0; way = f => n++ ? f : {status: 404, body: ''}; assert.equal(await p.ev(`${say(c, 'loved')}.then(r=>r.ok)`, F), true); assert.equal(n, 2); await same();
  way = f => f; sizes.length = 0; await p.ev(say(c, 'liked'), F); assert.ok(most(sizes) < 60, 'the parts did not come back'); await same(); return `${N} movies compared`; });
await test('My movies scrolls to the end without a pause over 100 ms', async () => {
  await p.ev(`window.long=[];new PerformanceObserver(l=>long.push(...l.getEntries().map(e=>e.duration))).observe({entryTypes:['longtask']})`, F);
  for (let end = false; !end; await nap(60)) end = await p.ev(`(scrollBy(0,900),scrollY+innerHeight>=document.documentElement.scrollHeight-2)`, F);
  await nap(300); const l = [0, ...await p.ev('long', F)]; assert.ok(most(l) < 100, `${most(l)} ms`); await p.shot('build/shots/load-mine.jpg'); return `${most(l)} ms at most`; });
await test('while a new person starts, another page opens within 3 seconds and answers within 500 ms', async () => {
  const theirs = a => h.send(a, {who: NEW, side: 'show'}), until = async ok => { for (let n = 0; ; n++, await nap(1000)) { const {state: s} = await theirs({do: 'state', zone: 'UTC', open: !n}); if (ok(s)) return s; assert.ok(n < 60, 'the new person waits'); } };
  const busy = () => h.calls.filter(c => c.includes('/metadata/')).length, before = busy(), {popular} = await until(s => s.popular?.length); assert.ok((await theirs({do: 'first', loved: popular.slice(-8)})).ok); // from here on their details, names and ratings are looked up
  const [q, t] = await open(), l = await rate(q, 20, 20); assert.ok(busy() - before > 5, 'nothing was looked up meanwhile'); assert.ok(t < 3000, `${t} ms to open`); assert.ok(ninth(l) < 500, ms(l)); assert.deepEqual(q.errors, []);
  await until(s => !s.building && s.day.cards.length); return `${t} ms, ${ms(l)}`; });
await test('nothing was refused, and nothing went wrong', async () => { assert.deepEqual([h.refused, h.leaks(), p.errors], [[], [], []]); return `${h.calls.length} calls`; });
await test('memory stays under 512 MB', async () => { assert.ok(most(memory) < 512, `${most(memory)} MB`); return `${most(memory)} MB at most`; });
clearInterval(watching); await br.close(); await h.close(); process.exit(bad ? 1 : 0);
