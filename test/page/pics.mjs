// Pictures: many in one file, what is seen first, nothing twice, and nothing moves when one is missing or late.
import {fake, example} from '../../tools/devhost/fake.mjs'; import {launch, nap} from './browser.mjs'; import assert from 'node:assert/strict';
const F = 'plugin-page-files', br = await launch(), GREY = Buffer.from('/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAgGBgcGBQgHBwcJCQgKDBQNDAsLDBkSEw8UHRofHh0aHBwgJC4nICIsIxwcKDcpLDAxNDQ0Hyc5PTgyPC4zNDL/wAALCAACAAIBAREA/8QAFAABAAAAAAAAAAAAAAAAAAAACf/EABQQAQAAAAAAAAAAAAAAAAAAAAD/2gAIAQEAAD8AVN//2Q==', 'base64'); let bad = 0; const all = [];
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
/** My shows with n made-up shows, each with its own poster. */
const many = n => { const s = example(); s.mine = []; for (let i = 0; i < n; i++) { const id = String(500000 + i); s.shows[id] = {id, name: `Show ${String(i).padStart(3, '0')}`, year: 2000, seasons: 1, overview: '', poster: `https://image.tmdb.org/t/p/w500/p${i}.jpg`, backdrop: '', library: false, seen: 3, total: 3, binged: false}; s.mine.push(id); } s.place = {...s.place, tab: 'mine'}; return s; };
const open = async (o = {}, size = {width: 1440, height: 950}) => { const h = await fake(o), p = await br.page(h.url, size); all.push({h, p}); await p.until('!!taste.tab()', F); return {h, p}; };
const still = async h => { for (let n = -1; n !== h.pictures.length;) { n = h.pictures.length; await nap(250); } };
const spots = `JSON.stringify([...document.querySelectorAll('.view:not([hidden]) :is(img,.nopic,h3,button)')].map(e=>{const r=e.getBoundingClientRect();return [r.left,r.top,r.width,r.height].map(Math.round)}))`;
const bare = `[...document.querySelectorAll('.view:not([hidden]) img[data-pic]:not([src])')].filter(i=>{const r=i.getBoundingClientRect();return r.width&&r.bottom>0&&r.top<innerHeight&&r.right>0&&r.left<innerWidth}).length`;

await Promise.all([
  test('up to 24 in a file, the ones on the screen first, and none far away', async () => {
    const {h, p} = await open({state: many(300)}); await p.until(`${bare}===0`, F); await still(h); const got = h.pictures.flat();
    assert.ok(h.pictures.every(l => l.length <= 24)); assert.ok(h.pictures[0].includes('w342/p0.jpg') && h.pictures[0].every(n => +n.match(/p(\d+)/)[1] < 40), h.pictures[0].join()); assert.equal(await p.ev(bare, F), 0);
    assert.ok(got.length >= 30 && got.length <= 80, `${got.length} of 300 asked for`); }),
  test('scrolled to the end: each picture once, in full files, and all are shown', async () => {
    const {h, p} = await open({state: many(300)}); await still(h);
    for (;;) { const end = await p.ev(`(scrollBy(0,700),scrollY+innerHeight>=document.documentElement.scrollHeight-2)`, F); await nap(60); if (end) break; } await p.until(`${bare}===0`, F); await still(h);
    const got = h.pictures.flat(); assert.equal(new Set(got).size, got.length, 'asked twice'); assert.equal(await p.ev(bare, F), 0); assert.ok(h.pictures.length <= 300 / 24 + 4, `${h.pictures.length} files for ${got.length} pictures`); }),
  test('what is here already is not asked for again', async () => {
    const {h, p} = await open(); await still(h); const n = h.pictures.length, id = await p.ev('taste.state.day.rows[0].items[0].id', F);
    await p.click('[data-tab=mine]', F); await still(h); const m = h.pictures.length; await p.click('[data-tab=you]', F); await p.click('[data-tab=mine]', F); await still(h); assert.equal(h.pictures.length, m); assert.ok(m > n);
    await p.click('[data-tab=you]', F); await p.click(`#you [data-show="${id}"]`, F); await still(h); const w = h.pictures.length; await p.key('Escape'); await nap(700); await p.click(`#you [data-show="${id}"]`, F); await nap(30);
    assert.equal(await p.ev(`document.querySelector('#win .bg').src.slice(0,10)`, F), 'data:image'); await still(h); assert.equal(h.pictures.length, w); const got = h.pictures.flat(); assert.equal(new Set(got).size, got.length); }),
  test('the large pictures of a set come together, after the one that is up, and the small ones of the next set need no file', async () => {
    const state = example(), l = Object.values(state.shows).filter(s => s.kind !== 'movie').slice(0, 15); l.forEach((s, i) => { s.backdrop = `https://image.tmdb.org/t/p/w1280/b${i}.jpg`; }); Object.assign(state.day, {cards: l.map(s => ({id: s.id, kind: 'pick', why: 'loved', because: []})), rows: [], cur: 0, skipped: []}); state.answers = {}; state.want = []; state.place = {...state.place, tab: 'you'};
    const {h, p} = await open({state}); await still(h); const large = () => h.pictures.filter(f => f[0].startsWith('w1280/')).map(f => f.map(n => +n.match(/b(\d+)/)[1])), small = () => h.pictures.filter(f => f[0].startsWith('w780/')).length;
    assert.deepEqual(large(), [[0], [1, 2, 3, 4]], 'the one that is up alone, so that it waits for no other'); const n = small();
    for (let i = 0; i < 9; i++) { await p.click('#you [data-a=skip]', F); await nap(420); assert.equal(await p.ev(`document.querySelector('.hero .bg').src.slice(0,10)`, F), 'data:image', `card ${i + 2} waits for its picture`); } await still(h);
    assert.deepEqual(large(), [[0], [1, 2, 3, 4], [5, 6, 7, 8, 9], [10, 11, 12, 13, 14]]); assert.equal(small(), n, 'the small ones are the same pictures'); assert.equal(await p.ev(bare, F), 0); }),
  test('a hidden tab asks for nothing', async () => { const {h} = await open(); await still(h); const posters = new Set(Object.values(example().day.rows).flatMap(r => r.items.map(c => example().shows[c.id].poster.split('/').pop()))); const other = h.pictures.flat().filter(n => n.startsWith('w342/')).filter(n => !posters.has(n.slice(5)) && !JSON.stringify(example().day.cards[0].because.map(i => example().shows[i].poster)).includes(n.slice(5))); assert.deepEqual(other, []); }),
  test('a missing picture becomes the plain placeholder, and nothing moves', async () => {
    let go = false; const {h, p} = await open({state: many(40), pics: n => go ? /p[1357]\.jpg/.test(n) ? null : GREY : undefined}); await nap(400); const was = await p.ev(spots, F); assert.ok(await p.ev(bare, F) > 10);
    go = true; await p.until(`document.querySelectorAll('#mine .pc>.nopic').length===4`, F, 9000); await p.until(`${bare}===0`, F); assert.equal(await p.ev(spots, F), was); assert.equal(await p.ev(`document.querySelector('#mine .pc>.nopic').textContent`, F), 'S');
    const n = h.pictures.length; await p.click('[data-tab=want]', F); await p.click('[data-tab=mine]', F); await still(h); // other pictures may still be on their way: only the names tell
    assert.deepEqual(h.pictures.slice(n).flat().filter(n => /p[1357]\.jpg/.test(n)), [], 'asked for a picture that is known to be missing'); assert.equal(await p.ev(`document.querySelectorAll('#mine .pc>.nopic').length`, F), 4); await p.shot('build/shots/pics-missing.jpg'); }),
  test('a click goes through while pictures are slow', async () => {
    const {h, p} = await open({state: many(300)}); await still(h); const slow = await p.ev(`(async()=>{const t=performance.now();const r=await taste.send({do:'state'});return r.ok&&performance.now()-t})()`, F); assert.ok(slow < 300, `${slow} ms`); }),
  test('phone: the space is there before the picture', async () => {
    const {h, p} = await open({pics: () => undefined}, {width: 390, height: 844}); await nap(400); const no = `[...document.querySelectorAll('.view:not([hidden]) img[data-pic]')].filter(i=>i.getClientRects().length&&(i.offsetWidth<20||i.offsetHeight<20)).length`;
    for (const t of ['you', 'mine', 'want']) { await p.click(`[data-tab=${t}]`, F); await nap(100); assert.equal(await p.ev(no, F), 0, t); } }),
]);
await test('no page errors', async () => { for (const {p} of all) assert.deepEqual(p.errors, []); });
await br.close(); for (const {h} of all) h.close(); process.exit(bad ? 1 : 0);
