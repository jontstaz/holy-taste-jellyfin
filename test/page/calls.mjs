// How many of the 600 calls a minute the page costs, with the built addon behind it. Every file of the page is two.
// Looking up details goes on in the background at a pace of its own, and is left out.
import {real} from '../../tools/devhost/real.mjs'; import {launch, nap} from './browser.mjs'; import fs from 'node:fs'; import assert from 'node:assert/strict';
const F = 'plugin-page-files', br = await launch(), W = {width: 1440, height: 950}; let bad = 0;
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
const mine = h => h.calls.filter(c => !c.includes('/metadata/') && !c.endsWith('lookup tmdb')), quiet = async h => { for (let n = -1; n !== mine(h).length;) { n = mine(h).length; await nap(900); } };
const sum = l => `${l.length} calls: ${Object.entries(l.reduce((a, c) => (a[c] = (a[c] ?? 0) + 1, a), {})).sort((a, b) => b[1] - a[1]).map(([k, n]) => `${n} ${k.replace('/api/v1/', '')}`).join(', ')}`;
const some = `[...document.querySelectorAll('.view:not([hidden]) img[data-pic]')].filter(i=>{const r=i.getBoundingClientRect();return r.width&&r.bottom>0&&r.top<innerHeight&&r.right>0&&r.left<innerWidth}).every(i=>i.src)`;
await Promise.all([
  test('opening For you: under 15', async () => {
    const h = await real({people: 'spies', limit: 1e6}); await quiet(h);
    for (const size of [W, {width: 390, height: 844}]) { h.calls.length = 0; const p = await br.page(h.url, size); await p.until(`taste.tab()==='you'&&!!document.querySelector('#you .rail')&&${some}`, F); await quiet(h); console.log(`      ${size.width} wide, ${sum(mine(h))}`); assert.ok(mine(h).length < 15, `${mine(h).length}`); assert.deepEqual(p.errors, []); p.close(); }
    await h.close(); }),
  test('My shows with 300 shows, scrolled to the end: under 60', async () => {
    const h = await real({people: 'spies', limit: 1e6}), given = new Set(Object.keys(h.state.answers));
    const l = [...new Map(fs.readdirSync('testdata/shows').map(f => JSON.parse(fs.readFileSync('testdata/shows/' + f, 'utf8'))).flatMap(s => [s, ...s.similar]).map(s => [String(s.tmdb_id), s.name]))].filter(([id]) => !given.has(id));
    while (given.size < 300 && l.length) await Promise.all(l.splice(0, Math.min(8, 300 - given.size)).map(async ([id, words]) => { await h.send({do: 'search', words, quiet: true}); if ((await h.send({do: 'answer', id, answer: 'liked', quiet: true})).ok) given.add(id); }));
    await h.send({do: 'place', quiet: true, place: {tab: 'mine', filter: 'all', words: '', open: '', scroll: 0, rails: []}}); await quiet(h); h.calls.length = 0;
    const p = await br.page(h.url, W); await p.until(`taste.tab()==='mine'&&${some}`, F); const n = await p.ev(`document.querySelectorAll('#mine .pc').length`, F); assert.ok(n >= 290, `only ${n} shows`); await quiet(h); console.log(`      open, ${sum(mine(h))}`);
    for (;;) { const end = await p.ev(`(scrollBy(0,600),scrollY+innerHeight>=document.documentElement.scrollHeight-2)`, F); await nap(120); if (end) break; } await quiet(h); await p.until(some, F);
    console.log(`      ${n} shows to the end, ${sum(mine(h))}`); assert.ok(mine(h).length < 60, `${mine(h).length}`); assert.deepEqual(p.errors, []); await p.shot('build/shots/calls-mine.jpg'); await h.close(); }),
]);
await br.close(); process.exit(bad ? 1 : 0);
