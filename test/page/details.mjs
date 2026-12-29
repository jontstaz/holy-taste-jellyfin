// Someone with 8 answered shows and a bit more than 150 candidates, while HolyArrs is slow with details. The first picks come from
// what little is known. Once the best candidates have their details, new picks are offered: by a button, once.
// The program asks for no more than 5 titles a second, so most details are there from before. With hundreds missing it is a Go test
// with a clock of its own, TestDetailsOfManyShowsComeInOrder. The state is asked for every 2 seconds, as the page does it: each time
// costs two calls, and from 380 in a minute on the program leaves the rest to the pages.
import {build, imdb, rated, real} from '../../tools/devhost/real.mjs'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path'; import assert from 'node:assert/strict';
const nap = ms => new Promise(r => setTimeout(r, ms)), id = t => (t.kind === 'movie' ? 'm' : '') + t.tmdb_id; let bad = 0;
const test = (name, f) => { try { const more = f(); console.log('ok  ', name, more ?? ''); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
/** The titles with a file of their own, those with the most votes first. */
const read = d => fs.readdirSync('testdata/' + d).map(f => JSON.parse(fs.readFileSync(`testdata/${d}/${f}`, 'utf8'))).sort((a, b) => b.votes - a.votes), shows = read('shows'), movies = read('movies');
const own = shows.slice(-8), given = new Map(own.map((s, n) => [id(s), n % 2 ? 'liked' : 'loved'])), well = shows.slice(0, 60).map(id), kept = new Set([...shows, ...movies.slice(10)].map(id));
/** The candidates as the program orders them: similar ones with the most loved shows first, then the well-rated ones, then what is in the library. */
const links = new Map(); for (const s of own) for (const x of s.similar) if (!given.has(id(x))) links.set(id(x), (links.get(id(x)) ?? 0) + (given.get(id(s)) === 'loved' ? 1000 : 1));
const near = [...links].sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : 1)).map(x => x[0]), library = [...new Set(shows.flatMap(s => s.similar.map(id)))].filter(i => !links.has(i) && !given.has(i) && !kept.has(i)).sort().slice(0, 40);
const candidates = [...new Set([...near, ...well, ...library])].filter(i => !given.has(i)), best = candidates.slice(0, 150).filter(i => !kept.has(i)), rest = candidates.slice(150);

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-details-')), at = new Date().toISOString(); for (const d of ['profiles', 'shows']) fs.mkdirSync(path.join(dir, 'data', d), {recursive: true});
for (const t of [...shows, ...movies].filter(t => kept.has(id(t)))) fs.writeFileSync(path.join(dir, 'data/shows', id(t) + '.json'), JSON.stringify({...t, tmdb_id: id(t), kept_at: at, ...(t.kind === 'movie' && {kept_imdb: imdb(id(t))})}));
fs.writeFileSync(path.join(dir, 'data/profiles/owner.json'), JSON.stringify({format: 2, shows: {day: {}}, movies: {day: {}}, entries: Object.fromEntries([...given].map(([i, answer]) => [i, {answer, at, from: 'page'}]))}));
fs.writeFileSync(path.join(dir, 'plugin'), `#!/bin/sh\ncp -r '${dir}/data/.' . && exec '${build()}'\n`, {mode: 0o755});
const h = await real({limit: 1e6, plugin: path.join(dir, 'plugin'), library}); await h.send({do: 'state', zone: 'Europe/Warsaw'}); h.slow = 200;
const begin = Date.now(), took = () => Date.now() - begin, asked = l => l.filter(i => h.asked[i]).length, all = () => Object.keys(h.asked).length, ids = () => h.calls.filter(c => c.endsWith('lookup tmdb')).length;
const state = async () => (await h.send({do: 'state', open: true})).state, items = s => [...s.day.cards, ...s.day.rows.flatMap(r => r.items)], bare = s => items(s).filter(c => c.kind === 'pick' && !s.shows[c.id].seasons).length;
test('some shows are known, most of the best candidates are not', () => { assert.ok(best.length >= 60 && rest.length >= 20, `${best.length} and ${rest.length}`); assert.equal(asked([...kept]), 0, 'what was kept is asked for again'); return `(${best.length} of the best 150 are missing, and ${rest.length} more)`; });

let s; while (!(s = await state()).day.cards.length && took() < 15000) await nap(250); const first = JSON.stringify([s.day.cards, s.day.rows]);
test('the first picks come within 10 seconds, from what is known', () => { assert.ok(took() < 10000, `${took()} ms`); assert.equal(s.day.cards.length, 20); assert.equal(s.day.fresh, false); assert.ok(bare(s) > 0); return `(${took()} ms, ${bare(s)} without details)`; });
// Counted while it goes on, because the page sees the offer up to 2 seconds late. Nearly all details have to be there first. From then on
// ids are looked up too, and the offer comes when the program looks the next time, up to 5 seconds later: early are the ids before that.
let early = 0; const offer = (async () => { const file = path.join(h.data, 'profiles/owner.json'); while (!JSON.parse(fs.readFileSync(file, 'utf8')).shows.day.fresh && took() < 40000) { if (asked(best) < best.length - 15) early = ids(); await nap(20); } return [asked(best), asked(rest)]; })();
while (!(s = await state()).day.fresh && took() < 40000) { if (JSON.stringify([s.day.cards, s.day.rows]) !== first) break; await nap(2000); } const [offered, others] = await offer;
test('new picks are offered once the best candidates have their details, and nothing changes by itself', () => {
  assert.equal(JSON.stringify([s.day.cards, s.day.rows]), first, 'the picks changed without a click'); assert.equal(s.day.fresh, true, `no offer after ${took()} ms`); assert.ok(offered >= best.length - 15, `only ${offered} of ${best.length} were there`); return `(${Math.round(took() / 1000)} s)`; });
test('the best candidates were looked up first', () => { assert.ok(others <= Math.max(0, 15 - (best.length - offered)), `${others} others, while ${best.length - offered} of the best were missing`); return `(${offered} of ${best.length}, and ${others} others)`; });
test('IMDb ids wait until then, but for those of the cards', () => { assert.ok(early >= 10 && early <= 25, `${early} ids were looked up before the details were there`); return `(${early} ids)`; });
await h.send({do: 'new-picks'}); while ((s = await state()).building) await nap(100);
test('then every pick has its details', () => { assert.equal(s.day.cards.length, 20); assert.equal(bare(s), 0); assert.notEqual(JSON.stringify([s.day.cards, s.day.rows]), first); });
let again = false; const then = all(); for (const end = Date.now() + 7000; Date.now() < end; await nap(1000)) again ||= (await state()).day.fresh;
test('and it is offered once, although more details keep coming', () => { assert.ok(all() > then + 10, `only ${all() - then} more came in`); assert.equal(again, false); });
for (const end = Date.now() + 15000; Date.now() < end && Object.values((await state()).shows).filter(x => x.imdb).length < early; await nap(1000)); // they come in by the handful
s = await state(); test('the ratings from IMDb come in too', () => { const l = Object.values(s.shows).filter(x => x.imdb); assert.ok(ids() > early && l.length >= early, `${l.length} ratings, ${ids()} ids`); for (const x of l) assert.deepEqual({imdb: x.imdb, raters: x.raters}, rated(x.id)); assert.equal(h.ratings, 1); return `(${l.length} ratings, ${Math.round(took() / 1000)} s in all)`; });
await h.close(); fs.rmSync(dir, {recursive: true}); process.exit(bad ? 1 : 0);
