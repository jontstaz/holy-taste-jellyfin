// The built addon in a real HolyArrs in Docker, copy 1 of tools/lab/lab.mjs, used by several people at once with the mouse and the keyboard. Needs the internet: HolyArrs looks up the titles.
// First the owner updates from an earlier version. Then everyone visits both sides next to each other, each in a browser of their own: see PEOPLE. What needs HolyArrs for itself comes last.
// The copy is cleaned and kept for the next run, see lab.mjs. Remove it with: node tools/lab/lab.mjs down 1
//   node test/lab.mjs            about 6 minutes. The owner and three others have a browser in English, two in Polish
//   node test/lab.mjs pl         the other way round
//   node test/lab.mjs --long     and pages that stay open, next to all that: about 16 minutes. Their address would live 10 minutes if HolyArrs didn't keep it alive, and nothing shortens that
//   node test/lab.mjs --only=Tamsin,off    only the update and these parts
// LAB_KEEP=1 leaves it running with the addon in it, to look at. Screenshots are in build/shots/lab/, by person and language.
// Beside HolyArrs runs a pretend Plex, in a container that is gone afterwards (test/lab/plexbox.mjs). The addon is built to ask it in place of plex.tv; nothing else is different.
import {at, clean, fetched, IMAGE, person, up} from '../tools/lab/lab.mjs'; import {build, leaks} from '../tools/devhost/real.mjs'; import {texts} from '../tools/devhost/fake.mjs'; import {nap} from './page/browser.mjs'; import {F, at as number, tell, visitor} from './lab/visitor.mjs';
import {execFileSync as run, spawn} from 'node:child_process'; import {createInterface} from 'node:readline'; import {fileURLToPath} from 'node:url'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path'; import http from 'node:http'; import zlib from 'node:zlib'; import assert from 'node:assert/strict';
const N = 1, ROOT = path.join(path.dirname(fileURLToPath(import.meta.url)), '..'), LONG = process.argv.includes('--long'), L = process.argv.includes('pl') ? 'pl' : 'en', M = L === 'en' ? 'pl' : 'en', ONLY = process.argv.find(a => a.startsWith('--only='))?.slice(7).split(','), SIDES = ['show', 'movie'];
/** Who is there, besides the owner. taps: HolyArrs can't tell the page who they are, so they tap their name. asks: a movie they requested in HolyArrs before their first visit. */
const PEOPLE = {
  Quillon: {role: 'admin', taps: true, lang: M, width: 1280, height: 800, dark: false}, Brisby: {asks: '603', lang: L, width: 412, height: 915, dark: false}, Tamsin: {taps: true, lang: M, width: 390, height: 844}, Everard: {taps: true, lang: L, width: 1100, height: 850},
  Corwin: {taps: true, lang: L, width: 1300, height: 820},
  ...LONG && {Ottilie: {long: true, taps: true, lang: L, width: 1360, height: 820}, Fenwick: {long: true, taps: true, lang: M, width: 375, height: 740}, Hollis: {long: true, taps: true, lang: M, width: 1200, height: 760}, Merrit: {long: true, asks: '62', lang: L, width: 1024, height: 768}},
};
/** What Everard watched on the pretend Plex: loved, watched, and one stopped halfway. The number 1396 is a show's too. */
const WATCHED = {library: [{id: 1404, have: [1], seen: 13, ago: 40, perDay: 3, rating: 10}, {id: 790, have: [9, 10, 11, 12], seen: 15, ago: 20, perDay: 1}, {id: 1668, have: [1], seen: 5, ago: 90, perDay: 1}], movies: [{id: 603, ago: 12, rating: 9}, {id: 348, ago: 30, rating: 7}, {id: 157336, ago: 3}, {id: 862, ago: 60}, {id: 105, undated: true}, {id: 329865, ago: 2, half: true}, {id: 1396}]};
const FIND = {show: 'foyle', movie: 'gattaca'}, WORDS = {show: 'columbo', movie: 'zodiac'}, OTHER = 'grantchester', NOTE = 'Marmalade detective, but too slow in the middle';
let bad = 0, s, url, plex; const begun = new Date().toISOString(), all = [];

// A new day brings new picks, so the browsers live where it is about noon: midnight can't fall into the test.
const utc = new Date().getUTCHours(); process.env.TZ = `Etc/GMT${utc < 12 ? '-' : '+'}${Math.abs(utc - 12)}`;

/** One part: its steps one after the other. must: the later ones are left out when it fails. v: whose browser to take a picture of then. */
const part = (name, v) => { let stop = false; return async (what, f, must = false) => {
  if (stop) return console.log('left', `${name}: ${what}`); const t = Date.now(), note = [], say = x => note.push(`      ${name}: ${x}`), end = ok => { console.log([...note, `${ok}  ${name}: ${what} (${((Date.now() - t) / 1000).toFixed(1)} s)`].join('\n')); };
  try { await f(say); end('ok  '); } catch (e) { bad++; stop = must; end('FAIL'); console.log('     ', e.message.slice(0, 1500)); await v?.photo('failed-' + what.slice(0, 24).replace(/\W+/g, '-')).catch(() => {}); } }; };
const wanted = name => !ONLY || ONLY.includes(name);

/** HolyArrs' log since the beginning, as it is written: calls holds each call it counted for the addon, with the second and what for. */
let log = ''; const calls = [], follow = () => {
  const c = spawn('docker', ['logs', '-f', '--since', begun, at(N).name], {stdio: ['ignore', 'pipe', 'pipe']}), hear = line => {
    log += line + '\n'; const [, t, m, u] = line.match(/^(\d{4}\/\d\d\/\d\d \d\d:\d\d:\d\d) plugin taste(?: for user \d+)?: (\w+) \/api\/v1\/(\S+)/) ?? []; if (!t) return;
    calls.push({at: Date.parse(t.replaceAll('/', '-').replace(' ', 'T') + 'Z') / 1000, page: / for user /.test(line), what: / for user /.test(line) ? 'from the page' : u.startsWith('plugin-hooks/pages') ? {GET: 'waiting for work', POST: 'files answered'}[m] ?? 'telling its page' : u.startsWith('metadata/movie') ? 'movies' : u.startsWith('metadata') ? 'shows' : /lookup\?term=tmdb/.test(u) ? 'IMDb ids' : 'the rest'}); };
  for (const o of [c.stdout, c.stderr]) createInterface({input: o}).on('line', hear); return c; };
const kinds = l => Object.entries(Object.groupBy(l, c => c.what)).map(([k, v]) => `${v.length} ${k}`).join(', '), busiest = l => Math.max(0, ...l.map(c => l.filter(d => d.at >= c.at && d.at < c.at + 60).length));
/** These people make a whole visit in 90 seconds, without a pause. So before each click they wait until HolyArrs' limit of 600 calls a minute leaves room for it. */
const room = async () => { while (calls.filter(c => c.at > Date.now() / 1000 - 60).length > 500) await nap(500); };

/** Puts files into HolyArrs' folder for addons. The image has no shell, so they go in as an archive that has the right owner. */
const put = (dir, to, files, mode = 'u=rwX,go=rX') => run('docker', ['cp', '-', `${at(N).name}:/config/plugins`], {input: run('tar', ['-c', '--owner=1000', '--group=1000', `--mode=${mode}`, `--transform=s,^\\.,${to},`, '-C', dir, ...files], {maxBuffer: 1 << 28}), stdio: ['pipe', 'ignore', 'pipe']});
const FILES = ['./holyarrs-plugin.json', './plugin'], saved = file => fetched(N, 'plugins/taste/data/' + file), profile = who => JSON.parse(saved(`profiles/${who}.json`)), install = body => s('POST', '/plugins/taste/dev-install', {folders: {}, owner_hosts: ['plex:32400'], ...body});
/** The addon, and the same as an earlier version. Both ask the pretend Plex in place of plex.tv: HolyArrs hands no other setting on to an addon. */
const builds = () => {
  build(); const env = {...process.env, PATH: `${process.env.PATH}:${os.homedir()}/.local/go/bin`, CGO_ENABLED: '0'}, dir = path.join(ROOT, 'build/lab'), main = path.join(ROOT, 'main.go'), code = fs.readFileSync(main, 'utf8'), mine = code.replace('"https://plex.tv"', '"http://plex:32400"'); assert.notEqual(mine, code);
  fs.mkdirSync(dir, {recursive: true}); fs.writeFileSync(dir + '/main.txt', mine); fs.writeFileSync(dir + '/overlay.json', JSON.stringify({Replace: {[main]: dir + '/main.txt'}})); // no .go, or it would count as a package of the addon
  return ['0.9.0', ''].map((version, i) => {
    const to = path.join(dir, String(i)), about = JSON.parse(fs.readFileSync(path.join(ROOT, 'build/taste/holyarrs-plugin.json'), 'utf8')); fs.mkdirSync(to, {recursive: true}); fs.writeFileSync(to + '/holyarrs-plugin.json', JSON.stringify({...about, version: version || about.version}));
    run('go', ['build', '-trimpath', `-ldflags=-buildid=lab-${i}`, '-overlay', dir + '/overlay.json', '-o', to + '/plugin', '.'], {cwd: ROOT, env, stdio: ['ignore', 'ignore', 'inherit']}); return to; });
};
/** The pretend Plex beside the lab copy, reachable for it as plex:32400. It runs with this machine's node, because the image has none. */
const plexBeside = async () => {
  const name = 'taste-lab-plex'; try { run('docker', ['rm', '-f', name], {stdio: 'ignore'}); } catch {}
  const c = spawn('docker', ['run', '--rm', '-i', '--name', name, '--network', 'taste-lab', '--network-alias', 'plex', '--user', '1000:1000', '--memory', '200m', ...['/usr', '/lib/x86_64-linux-gnu', '/lib64'].flatMap(d => ['-v', `${d}:${d}:ro`]), '-v', `${ROOT}:/taste:ro`, '--entrypoint', process.execPath, IMAGE, '/taste/test/lab/plexbox.mjs', JSON.stringify({accounts: {everard: WATCHED}})], {stdio: ['pipe', 'pipe', 'inherit']}), requests = [];
  await new Promise((done, no) => { createInterface({input: c.stdout}).on('line', l => l === 'ready' ? done() : requests.push(JSON.parse(l))); c.once('exit', () => no(new Error('the pretend Plex did not start'))); });
  return {requests, type: (who, code) => c.stdin.write(`${who} ${code}\n`), close: () => new Promise(r => { c.once('exit', r); c.stdin.end(); })};
};

/** What a title is for HolyArrs, by the file the addon keeps of it. */
const details = id => JSON.parse(saved(`shows/${id}.json`));
let lines; /** What the page has to say about a title by IMDb's own file, which the addon fetched. HolyArrs tells which line is the title's. */
const imdb = async (v, id, short) => {
  lines ??= new Map(zlib.gunzipSync(saved('title.ratings.tsv.gz')).toString().split('\n').map(l => l.split('\t')).map(([tt, score, votes]) => [tt, [score, Number(votes)]]));
  const [kind, n] = number(id), {shows, movies} = (await s('GET', `/${kind === 'movie' ? 'titles' : 'shows'}/lookup?term=tmdb%3A${n}`)).body, [score, votes] = lines.get((shows ?? movies)[0].ids.imdb), few = votes < 500;
  return v.say(short ? few ? 'imdb.few' : 'imdb.score' : few ? 'imdb.only.' + new Intl.PluralRules(v.lang).select(votes) : 'imdb.votes', {score: new Intl.NumberFormat(v.lang, {minimumFractionDigits: 1}).format(score), n: votes, votes: new Intl.NumberFormat(v.lang, {notation: 'compact'}).format(votes)}).replace(/\s+/g, ' '); };

/** The first visit to a side, up to the first picks. all: goes through all well-known titles. enter: instead of Not now on the first page. taps: which posters. */
const first = async (v, side, say, {all, enter = () => v.click('#first [data-h=skip]'), taps: which = [1, 2]} = {}) => {
  let t = Date.now(); const begin = calls.length;
  if (side === 'show') { await v.until(`taste.tab()==='first'&&!!document.querySelector('#first [data-h=skip]')`, 15000); await nap(400); await v.shot('show-first'); t = Date.now(); await enter(); } else await v.side(side);
  await v.until(`taste.tab()==='first'&&document.querySelectorAll('#first .pickable').length>=12`, 30000); say(`posters of ${side}s after ${Date.now() - t} ms`); await v.until(`[...document.querySelectorAll('#first .pickable img')].slice(0,6).every(i=>i.naturalWidth>100)`, 20000); await nap(300); await v.shot(side + '-first-posters');
  assert.equal(await v.q(`document.querySelector('#first [data-h=go]').disabled`), false, 'three is a wish, not a wall');
  await v.click('#first input[type=search]'); await v.p.type(FIND[side]); await v.until(`!!document.querySelector('#first .results [data-p]')`, 12000); await nap(500); const sought = await v.q(`document.querySelector('#first .results [data-p]').dataset.p`); await v.click(`#first .results [data-p="${sought}"]`); await v.shot(side + '-first-search');
  await v.click('#first [data-h=list]'); await nap(500); assert.equal(await v.q(`document.querySelector('#first .choose:not([hidden]) [data-p="${sought}"]')?.getAttribute('aria-pressed')`), 'true', 'what was searched for and tapped is not among the posters');
  if (all) {
    const known = () => v.q(`[...document.querySelectorAll('#first [data-g=known] [data-p]')].map(b=>b.dataset.p)`); let l = await known(); const before = l; while (await v.q(`!!document.querySelector('#first [data-h=others]')`)) { await v.click('#first [data-h=others]'); await v.until(`document.querySelectorAll('#first [data-g=known] [data-p]').length>${l.length}`); await nap(450); l = await known(); }
    say(`well-known ${side}s: ${before.length} at first, ${l.length} in all`); assert.ok(l.length >= 100, 'too few'); assert.equal(new Set(l).size, l.length, 'some came twice'); assert.deepEqual(l.slice(0, before.length), before, 'the first ones changed'); assert.ok(l.every(id => number(id)[0] === side)); }
  for (const n of which) await v.click(`#first [data-g=known] .pickable:nth-child(${n})`); await v.shot(side + '-first-tapped'); const taps = await v.q('taste.here.taps'); assert.equal(taps.length, which.length + 1);
  const asked = calls.length; t = Date.now(); await v.click('#first [data-h=go]'); await v.until(`taste.tab()==='you'&&!!document.querySelector('#you .hero [data-a]')`, 25000); const after = Date.now() - t; say(`picks of ${side}s after ${after} ms and ${calls.length - asked} calls, ${calls.length - begin} since this side was opened (${kinds(calls.slice(begin))})`);
  const x = await v.state(); for (const id of taps) { v.given.set(id, 'loved'); assert.equal(x.answers[id].from, 'first_visit'); } assert.ok(x.day.cards.some(c => c.because?.length), 'no pick has a reason'); return after; };

/** Answers on the cards of a side. */
const cards = async (v, side) => {
  await v.until(`document.querySelector('#you .hero .bg')?.naturalWidth>100&&[...document.querySelectorAll('#you .rail img')].slice(0,3).every(i=>i.naturalWidth>100)`, 20000); const x = await v.state(), id = await v.pick(), t = x.shows[id]; await nap(400); await v.shot(side + '-you'); if (v.width < 600) assert.ok(await v.q(`scrollY===0&&[...document.querySelectorAll('#you .hero .acts .btn')].every(b=>b.getBoundingClientRect().bottom<=innerHeight)`), 'the buttons of the card are out of sight on a phone');
  const meta = await v.text('#you .hero .meta'); assert.match(meta, side === 'movie' ? /^\d{4} · \d+ (h|godz\.|min)/ : /^\d{4}( · \d+ (season|sezon)| · IMDb|$)/, 'a movie says year and length, a show year and seasons once they are known'); assert.equal(t.kind, side);
  for (const a of ['want', 'want', 'not_for_me']) await v.answer(await v.pick(), a, a);
  const seen = await v.pick(); await nap(500); await v.click('#you .hero [data-a=seen]'); await nap(450); await v.shot(side + '-seen-it'); await v.click('#you .hero [data-a=back]'); await v.answer(seen, 'loved', 'seen', 'loved');
  const next = await v.pick(), pass = async () => { await nap(500); await v.click('#you .hero [data-a=skip]'); await v.until(`taste.state.day.skipped.includes('${next}')&&document.querySelectorAll('#toast button').length===2`); };
  await pass(); assert.ok((await v.text('#toast')).startsWith(v.say('said.skip', {name: (await v.state()).shows[next].name}))); await v.shot(side + '-not-now'); await v.click('#toast button'); await v.until(`taste.state.day.cards[taste.state.day.cur].id==='${next}'&&!taste.state.day.skipped.includes('${next}')`);
  await pass(); await v.click('#toast button:nth-of-type(2)'); await v.until(`taste.state.answers['${next}']?.answer==='not_for_me'`); v.given.set(next, 'not_for_me'); assert.notEqual(await v.pick(), next); };
/** A poster in the rows opens the window, and the answer shows under it. */
const poster = async (v, side) => {
  const id = await v.q(`[...document.querySelectorAll('#you .rail .pc')].map(b=>b.dataset.show).find(i=>!taste.state.answers[i])`), sel = `#you .rail .pc[data-show="${id}"]`; await v.click(sel); await v.until(`document.querySelector('#win').open`); await nap(800); await v.shot(side + '-window');
  await v.click('#win [data-a=want]'); await v.until(`taste.state.answers['${id}']?.answer==='want'&&!document.querySelector('#win').open`); v.given.set(id, 'want'); assert.equal(await v.text(sel + ' small'), v.say('state.want')); return id; };
/** The list, and a request that HolyArrs has under that person's name. */
const request = async (v, side, say) => {
  await v.list(); await v.q(`taste.send({do:'state'}).then(()=>1)`); const x = await v.state(), mine = [...v.given].filter(([id, a]) => a === 'want' && number(id)[0] === side).map(([id]) => id); assert.deepEqual([...x.want].sort(), mine.sort()); const kinds = x.next.map(c => c.kind); say(`${x.want.length} on the list, to watch next: ${kinds.join(', ') || 'none'}`); assert.equal(kinds.length > 0, x.want.length > 5); assert.deepEqual(await v.q(`[...document.querySelectorAll('#want>.item .kind')].map(e=>e.textContent)`), kinds.map(k => v.say('want.kind.' + k)));
  const id = x.want.find(i => !x.shows[i].library && !x.requested[i] && (side === 'movie' || x.shows[i].seasons)); assert.ok(id, 'nothing on the list can be requested'); await v.until(`[...document.querySelectorAll('#want img')].slice(0,3).every(i=>i.naturalWidth>100)`, 15000); await v.shot(side + '-want'); await v.click(`#want [data-id="${id}"] [data-w=ask]`); await v.until(`!!document.querySelector('#win form')`); await nap(450);
  if (side === 'show') { assert.equal(await v.q(`document.querySelector('#win [type=submit]').disabled`), true, 'something was chosen in advance'); await v.click('#win [name=what][value=choose]'); await v.click('#win [name=s][value="1"]'); } else assert.equal(await v.q(`document.querySelectorAll('#win [name=what],#win [name=s]').length`), 0);
  await v.shot(side + '-request'); say(`qualities to choose from: ${await v.q(`document.querySelectorAll('#win [name=quality]').length`)}`); await v.click('#win [type=submit]'); await v.until(`!document.querySelector('#win').open&&!!taste.state.requested['${id}']`, 20000); await v.shot(side + '-requested'); v.requested = {...v.requested, [id]: side === 'movie' ? 'all' : '1'};
  assert.equal(await v.q(`taste.state.requested['${id}']`), v.requested[id]); assert.equal(await v.text(`#want [data-id="${id}"] .state`), v.say(side === 'movie' ? 'want.requested.all.movie' : 'want.requested.season', {n: 1})); say('it says: ' + (await v.text('#toast')).replace(x.shows[id].name, '<name>'));
  const [kind, n] = number(id), l = (await s('GET', '/asks')).body.asks.filter(a => a.kind === kind && JSON.stringify(a).includes(`"${n}"`) && a.people?.some(p => p.name === v.name)); assert.equal(l.length, 1, 'HolyArrs does not have the request under that name'); say(`HolyArrs has: ${l[0].state} by ${l[0].people.map(p => p.name).join(' and ')}, seasons ${JSON.stringify(l[0].seasons)}`); return id; };
/** A long list begins with a few titles, each with a reason of its own, and the rest is behind a button. */
const ahead = async (v, side, say) => {
  await v.tab('you'); while ((await v.state()).want.length < 8) await poster(v, side); await v.tab('want'); const x = await v.state(), kinds = x.next.map(c => c.kind), closed = () => v.q(`document.querySelector('#all').hidden&&document.querySelector('#want [data-w=all]').getAttribute('aria-expanded')==='false'`);
  say(`to watch next: ${kinds.join(', ')}`); assert.ok(kinds.length >= 2, 'too few reasons'); assert.equal(new Set(x.next.map(c => c.id)).size, kinds.length); assert.ok(kinds.includes('same') || kinds.includes('change'), 'nothing goes back to what was watched lately'); await v.until(`[...document.querySelectorAll('#want>.item>img')].every(i=>i.naturalWidth>100)`, 15000); await v.shot(side + '-next');
  assert.deepEqual(await v.q(`[...document.querySelectorAll('#want>.item')].map(e=>[e.dataset.id,e.querySelector('.kind').textContent])`), x.next.map(c => [c.id, v.say('want.kind.' + c.kind)])); assert.ok(await v.q(`[...document.querySelectorAll('#want>.item')].every(e=>e.querySelectorAll('p').length===3)`), 'a reason is missing');
  assert.equal(await closed(), true); await v.click('#want [data-w=all]'); assert.deepEqual(await v.q(`[...document.querySelectorAll('#all .item')].map(e=>e.dataset.id)`), x.want); const id = x.want.at(-1); await v.q(`document.querySelector('#all [data-id="${id}"] .name').scrollIntoView({block:'nearest'})`); await nap(900); await v.shot(side + '-next-all'); await v.trip(`#all [data-id="${id}"] .name`, id, 'want', side + '-title-from-whole-list'); assert.equal(await closed(), false, 'the list is closed after Back'); await v.tab('you'); await v.tab('want'); assert.equal(await closed(), true); };
/** My shows or My movies: search, rate what was found, change it, write a note. */
const mine = async (v, side) => {
  await v.tab('mine'); const x = await v.state(); assert.equal(await v.q(`document.querySelectorAll('#mine .own [data-mine]').length`), x.mine.filter(i => x.answers[i]?.answer !== 'not_for_me').length); await v.shot(side + '-mine');
  await v.click('#mine input[type=search]'); await v.p.type(WORDS[side]); await v.until(`!!document.querySelector('#mine .more [data-mine]')`, 15000); const id = await v.q(`document.querySelector('#mine .more [data-mine]').dataset.mine`); await nap(500); await v.shot(side + '-mine-search');
  await v.click(`#mine .more [data-mine="${id}"]`); await v.until(`document.querySelector('#win').open`); await nap(700); await v.click('#win [data-a=seen]'); await nap(100); await v.click('#win [data-a=liked]'); await v.until(`taste.state.answers['${id}']?.answer==='liked'`);
  await v.click('#mine [data-f=liked]'); await v.until(`!!document.querySelector('#mine .own [data-mine="${id}"]')`); await v.click(`#mine .own [data-mine="${id}"]`); await v.until(`!!document.querySelector('#win #why')`); await nap(700);
  await v.click('#win .rate [data-a=loved]'); await v.until(`taste.state.answers['${id}']?.answer==='loved'`); v.given.set(id, 'loved'); await v.click('#win #why'); await v.p.type(NOTE); await v.shot(side + '-note'); await v.click('#win [data-close]'); await v.until(`taste.state.answers['${id}']?.note===${JSON.stringify(NOTE)}`); await nap(200); v.noted = [...v.noted ?? [], id];
  assert.equal(await v.text('#toast'), v.say('note.understood', {what: new Intl.ListFormat(v.lang === 'en' ? 'en-GB' : v.lang).format(['detective', v.say('note.less.slow')])})); await v.shot(side + '-note-saved'); return id; };
/** Opening the page anew: all of it is there, in the same place. */
const reload = async (v, tab = 'mine') => {
  await nap(900); const was = await v.state(), where = await v.place(); await v.open(tab); const now = await v.state(); for (const [id, a] of v.given) if (number(id)[0] === now.side) assert.equal(now.answers[id]?.answer, a);
  assert.equal(await v.place(), where); const same = x => [x.side, x.day.cards, x.day.rows.map(({title, ...r}) => r), x.day.cur, x.want, [...x.mine].sort(), x.requested]; assert.equal(now.who, v.who); assert.deepEqual(same(now), same(was)); }; // names may have come in the person's language meanwhile: My shows are in their order, and a row can be called after one
/** Names in the person's language are the ones HolyArrs has: everywhere. Descriptions: on the cards and the list. */
const named = async (v, say) => {
  const t = Date.now(); let wrong; for (;; await nap(3000)) {
    await v.q(`taste.send({do:'state'}).then(()=>1)`); const x = await v.state(), told = [...x.day.cards.map(c => c.id), ...x.day.rows.flatMap(r => r.items.map(c => c.id)), ...x.want], ids = [...new Set([...told, ...x.mine])]; wrong = [];
    for (let i = 0; i < ids.length; i += 4) wrong.push(...(await Promise.all(ids.slice(i, i + 4).map(async id => [id, x.shows[id], await v.known(id)]))).filter(([id, a, b]) => a.name !== b.name || told.includes(id) && (a.overview ?? '') !== (b.overview ?? '')).map(([id, a, b]) => `${id} ${a.name} / ${b.name}`)); if (!wrong.length || Date.now() - t > 240000) break; } // names come last when many are busy
  say(`after ${((Date.now() - t) / 1000).toFixed(0)} s ${wrong.length} are still in English`); assert.deepEqual(wrong, []); };

/** A whole visit to both sides by someone who was never here. */
const visit = async (name, o = {}) => {
  if (!wanted(name)) return; const v = all.find(v => v.name === name), step = part(name, v);
  await step(v.taps ? 'is asked who they are, and can go back to the list' : 'is recognised without a question', async () => {
    if (!v.taps) { await v.enter(); assert.equal(await v.q('taste.who'), v.who); assert.equal(await v.q(`document.querySelector('#who').hidden`), true); return; }
    await room(); await v.p.goto(url); await v.until(`taste.tab()==='gate'`, 15000); await nap(500); await v.shot('who'); const l = await v.tap(); assert.deepEqual([...l].sort(), Object.keys(PEOPLE).sort(), 'everyone but the owner'); assert.equal(await v.q('taste.who+taste.state.who'), v.who + v.who); assert.equal(await v.text('#who'), `${name} ${v.say('who.not_you')}`);
    const was = v.address(); await v.click('#who button'); await v.p.until(`!!document.querySelector('iframe')`); for (const end = Date.now() + 9000; v.address() === was; await nap(50)) assert.ok(Date.now() < end, 'the page was not opened anew'); await v.tap(true); }, true);
  for (const side of SIDES) {
    if (o.rated?.includes(side)) await step(`no first visit to ${side}s, because of the ratings in Plex: picks at once`, async say => { const t = Date.now(); await v.side(side); await v.ready(); say(`picks of ${side}s after ${Date.now() - t} ms`); }, true);
    else await step(`first visit to ${side}s, up to the picks`, say => first(v, side, say, side === 'show' ? {all: o.all, enter: o.enter && (() => o.enter(v, say))} : {all: o.all}), true);
    if (o.more) await step(`what comes from Plex on the side of ${side}s`, say => o.more(v, side, say));
    await step(`answers on the cards of ${side}s`, () => cards(v, side));
    await step(`a poster of ${side}s and its window`, () => poster(v, side));
    await step(`from a card to the page of a ${side} in HolyArrs, and back to the same place`, async () => { await v.q('scrollTo(0,0)'); await nap(600); const id = await v.pick(); await nap(700); await v.trip('#you .hero [data-open]', id, 'you', side + '-title'); assert.equal((await v.card()).id, id); });
    await step(`the list of ${side}s, and a request under their name`, say => request(v, side, say));
    if (o.next) await step(`what to watch next, once there are many ${side}s on the list`, say => ahead(v, side, say));
    await step(`rating and a note in My ${side}s`, () => mine(v, side)); await step(`a reload keeps all of it on the side of ${side}s`, () => reload(v)); await v.tab('you').catch(() => {});
  }
  if (v.lang !== 'en') for (const side of SIDES) await step(`names and descriptions of ${side}s are the ones HolyArrs has in that language`, async say => { await v.side(side); await named(v, say); });
  await finish(v, step);
};
const finish = async (v, step) => { await step(`every text is one of the addon's in "${v.lang}", and every button has room for its words`, async () => { await v.state(); for (const x of JSON.parse('[' + saved('shows').toString().replace(/\}\s*\{/g, '},{') + ']')) { tell(x.name); tell(x.overview); } assert.deepEqual(v.strange(), []); assert.deepEqual([...v.untidy], []); }); await step('no page errors', async () => assert.deepEqual(v.p.errors, [])); };

/** What is the same in a profile before and after its conversion. */
const lasting = p => ({entries: p.entries, watched: p.watched, rests: p.rests, requested: p.requested, plex_said: p.plex_said, language: p.language, zone: p.zone, undo: p.undo});
/** One file of the page as a browser asks for it: how it is packed, and how many bytes come over the line. */
const packed = (v, file) => new Promise((done, no) => { http.get(`${s.base}/api/v1/plugin-page-files/${v.address()}/${file}`, {headers: {Cookie: v.s.cookie(), 'Accept-Encoding': 'gzip, deflate, br'}}, r => { let n = 0; r.on('data', d => { n += d.length; }).on('end', () => done({code: r.statusCode, as: r.headers['content-encoding'] ?? 'plain', bytes: n})); }).on('error', no); });

/** The owner updates, with a page still open, and then looks at movies for the first time. Nobody else is there yet, so this is where time is measured. */
const update = async (boss, OLD, NEW) => {
  const step = part('update', boss), v = boss; let old, was;
  await step("an earlier version runs with the owner's answers", async () => {
    put(OLD, '_dev/taste', FILES); let r = await install(); assert.equal(r.status, 200, r.body.error); await s('POST', '/plugins/taste/stop'); const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-old-')); fs.mkdirSync(dir + '/profiles'); fs.copyFileSync(path.join(ROOT, 'testdata/profile.json'), dir + '/profiles/owner.json'); put(dir, 'taste/data', ['./profiles'], 'u=rwX,go='); fs.rmSync(dir, {recursive: true});
    r = await s('PUT', '/plugins/taste/settings', {values: {plex_url: 'http://plex:32400'}}); assert.ok(r.status < 300, r.body.error); await s('POST', '/plugins/taste/start'); await nap(1500);
    old = await v.br.page(s.base + '/readyz', {cookie: s.cookie()}); await old.goto(url); await old.until('!!taste.tab()&&!!taste.state', F, 15000); assert.equal(await old.ev('taste.lang', F), 'pl'); await old.ev(`taste.closeWindow();taste.show('you')`, F); await old.until(`!!document.querySelector('#you .hero [data-a]')`, F, 15000); await nap(2500); was = saved('profiles/owner.json'); }, true);
  await step('the update goes on running, without any question', async say => {
    const t = Date.now(); put(NEW, '_dev/taste', FILES); const r = await install(); assert.equal(r.status, 200, r.body.error);
    for (const end = Date.now() + 15000;; await nap(250)) { const x = (await s('GET', '/plugins')).body.plugins.find(x => x.id === 'taste'), {pages = []} = (await s('GET', '/plugin-pages')).body; if (x.running && pages.some(p => p.plugin === 'taste')) { assert.equal(x.needs_approval, undefined); assert.notEqual(x.installed_version, '0.9.0'); say(`version ${x.installed_version}, its page is there again after ${Date.now() - t} ms`); break; } assert.ok(Date.now() < end, 'it does not run'); } }, true);
  await step('everything the owner had is there', async () => { const a = JSON.parse(was), b = profile('owner'); assert.deepEqual(lasting(b), lasting(a)); assert.deepEqual([b.shows.day, b.shows.met, b.movies.day.cards], [a.shows.day, true, null]); v.old = JSON.parse(was); });
  await step('the page that was open during the update goes on: its click counts', async () => {
    const id = await old.ev('taste.state.day.cards[taste.state.day.cur].id', F), n = v.old.done.length; await old.click('#you .hero [data-a=skip]', F); await old.until(`taste.state.day.skipped.includes('${id}')`, F, 15000); await old.shot(`build/shots/lab/lab-pl-old-page.jpg`); assert.ok(profile('owner').done.length > n); await old.ev(`taste.undo('${id}')`, F); await old.until(`!taste.state.day.skipped.includes('${id}')`, F); assert.deepEqual(old.errors, []); old.close(); });
  await step('and it is on the new page', async () => {
    await v.enter(); assert.equal(await v.q('taste.who+taste.choice+taste.lang+taste.side'), 'ownerplplshow'); const x = await v.state(); for (const [id, e] of Object.entries(v.old.entries)) assert.deepEqual([x.answers[id].answer, x.answers[id].note], [e.answer, e.note ?? '']); assert.equal(x.want.length, 2); await nap(600); await v.photo('old-answers'); await v.q('taste.closeWindow()'); });
  await step('the owner goes back to the language of the browser', async () => { await v.tab('mine'); const was = v.address(); await v.click('#mine [data-h=speak]'); await v.until(`!!document.querySelector('#win [data-lang]')`); await nap(500); assert.equal(await v.q(`document.querySelector('#win [data-lang][aria-pressed=true]').dataset.lang`), 'pl'); await v.click('#win [data-lang=""]'); for (const end = Date.now() + 15000; v.address() === was; await nap(50)) assert.ok(Date.now() < end, 'the page was not opened anew'); await v.ready('mine'); assert.equal(await v.q('taste.lang'), L); await v.shot('show-mine-old'); });
  await step('HolyArrs packs the files of the page', async say => { for (const f of ['index.html', 'words-pl.js', `a/lab-packed/${Buffer.from(JSON.stringify({do: 'state', who: 'owner', side: 'show'})).toString('base64url')}.js`]) { const r = await packed(v, f); say(`${f.replace(/^a\/.*/, 'a whole state')}: ${r.as}, ${(r.bytes / 1024).toFixed(0)} KB`); assert.equal(r.code, 200); assert.equal(r.as, 'gzip'); } });
  await step('the first look at movies, with nobody else there', async say => { const t = await first(v, 'movie', say); assert.ok(t < 10000, 'more than 10 seconds'); });
};

/** What only the owner does, on top of a visit. */
const owner = async v => {
  if (!wanted('lab')) return; const step = part('lab', v); let sought;
  for (const side of ['movie', 'show']) {
    await step(`answers on the cards of ${side}s`, async () => { await v.side(side); await v.tab('you'); await cards(v, side); }); await step(`a poster of ${side}s and its window`, async () => { v[side] = await poster(v, side); });
    await step(`from a poster's window to the page of a ${side}, and back to the same window`, async () => { const id = await v.q(`[...document.querySelectorAll('#you .rail .pc')].map(b=>b.dataset.show).find(i=>!taste.state.answers[i])`); await v.click(`#you .rail .pc[data-show="${id}"]`); await v.until(`document.querySelector('#win').open`); await nap(700); const name = await v.text('#win h1'); await v.trip('#win [data-open]', id, 'you', side + '-title-from-window'); assert.equal(await v.text('#win h1'), name, 'the window is not open again'); await v.click('#win [data-close]'); await nap(300); });
    if (side === 'show') for (const [id, e] of Object.entries(v.old.entries)) if (e.answer === 'want') v.given.set(id, 'want');
    await step(`the list of ${side}s, and a request`, say => request(v, side, say)); await step(`from the request window to the page of a ${side}, and back to the list`, async () => { const id = (await v.state()).want.find(i => !v.requested?.[i]); await v.click(`#want [data-id="${id}"] [data-w=ask]`); await v.until(`!!document.querySelector('#win [data-more]')`); await nap(700); await v.trip('#win [data-more]', id, 'want', side + '-title-from-list'); });
    await step(`rating and a note in My ${side}s`, async () => { sought = await mine(v, side); }); await step(`a reload keeps all of it on the side of ${side}s`, () => reload(v));
    await step(`what is chosen can be seen on the side of ${side}s, in dark and in light`, async () => {
      const away = async () => { await v.p.send('Input.dispatchMouseEvent', {type: 'mouseMoved', x: 5, y: 5}); await nap(700); }; // no button under the mouse
      await v.tab('you'); await v.click(`#you .rail .pc[data-show="${v[side]}"]`); await v.until(`!!document.querySelector('#win [data-a=want][aria-pressed=true]')`); await away(); await v.stands('on your list', '#win [data-a=want]', '#win [data-a=seen]'); await v.click('#win [data-close]'); await v.tab('mine'); await v.click('#mine [data-f=loved]');
      for (const mode of ['light', 'dark']) { await v.wear(mode); await away(); await v.stands(`the filter, ${mode}`, '#mine [data-f=loved]', '#mine [data-f=all]'); await v.click(`#mine .own [data-mine="${sought}"]`); await v.until(`!!document.querySelector('#win .rate [aria-pressed=true]')`); await away(); await v.shot(`${side}-chosen-${mode}`); await v.stands(`the rating, ${mode}`, '#win .rate [data-a=loved]', '#win .rate [data-a=liked]'); await v.click('#win [data-close]'); await nap(300); } }); }
  await step('a show that was only just found can be requested by season', async say => {
    await v.click('#mine input[type=search]'); await v.p.type(OTHER); await v.until(`!!document.querySelector('#mine .more [data-mine]')`, 15000); await nap(500); const id = await v.q(`document.querySelector('#mine .more [data-mine]').dataset.mine`); await v.click(`#mine .more [data-mine="${id}"]`); await v.until(`document.querySelector('#win').open`); await nap(700); await v.click('#win [data-a=want]'); await v.until(`taste.state.answers['${id}']?.answer==='want'`); v.given.set(id, 'want');
    await v.list(); await v.click(`#want [data-id="${id}"] [data-w=ask]`); const t = Date.now(); await v.until(`!!document.querySelector('#win form')`); say(`the window came after ${Date.now() - t} ms`); await nap(450); await v.shot('show-request-new'); const choice = await v.q(`!!document.querySelector('#win [value=choose]')`); await v.click('#win [data-close]'); await v.tab('mine'); assert.ok(choice, 'the window has no "Choose seasons"'); });
  await step("IMDb's real scores on both sides, as in IMDb's own file", async say => { for (const side of SIDES) {
    const scored = async (what, sel, id, short) => { let i; for (const end = Date.now() + 90000; !(i = await v.q(id)); await nap(2000)) { assert.ok(Date.now() < end, `${what}: none in 90 seconds`); await v.q(`taste.send({do:'state'}).then(()=>1)`); } await nap(200); const says = await v.text(sel(i)); say(`${side}, ${what}: ${says}`); assert.equal(says.replace(/^· /, ''), await imdb(v, i, short), what); };
    await v.side(side); await v.tab('you'); await scored('the card', () => '#you .hero .imdb', `(c=>taste.state.shows[c.id].imdb&&c.id)(taste.state.day.cards[taste.state.day.cur])`); await v.shot(side + '-imdb'); await v.list(); await scored('the list', i => `#want [data-id="${i}"] .imdb`, `taste.state.want.find(i=>taste.state.shows[i].imdb)`, true); await v.shot(side + '-imdb-list'); } });
  await step('the language can be chosen in My shows, and stays after a reload', async () => {
    const word = (l, key) => ({...texts(), ...texts(l)})[key], speaks = async l => { await v.until(`taste.lang==='${l}'&&!!taste.tab()`, 15000); await v.ready('mine'); assert.equal(await v.text('[data-tab=mine]'), word(l, 'tab.mine')); assert.equal(await v.q('document.documentElement.lang'), l); };
    const choose = async (code, now, l) => { await room(); const was = v.address(); await v.click('#mine [data-h=speak]'); await v.until(`!!document.querySelector('#win [data-lang]')`); await nap(500); assert.equal(await v.q(`document.querySelector('#win [data-lang][aria-pressed=true]').dataset.lang`), now); if (!now) await v.shot('language'); await v.click(`#win [data-lang="${code}"]`); for (const end = Date.now() + 15000; v.address() === was; await nap(50)) assert.ok(Date.now() < end, 'the page was not opened anew'); await speaks(l); };
    await v.side('show'); await v.tab('mine'); await speaks(L); await choose(M, '', M); await v.photo('to-' + M); await v.open('mine'); await speaks(M); await choose('', M, L); await v.open('mine'); await speaks(L); });
  await finish(v, step);
};

/** Someone who connects Plex: the code, what was watched first among the posters, and the questions about it. */
const plexed = {next: true,
  rated: ['movie'],
  enter: async (v, say) => {
    await v.click('#first [data-h=connect]'); await v.until(`!!document.querySelector('#first .code')`, 20000); await nap(400); await v.shot('plex-code'); plex.type('everard', await v.text('#first .code')); const t = Date.now(); await v.until(`!!document.querySelector('#first [data-g=watched]:not([hidden]) [data-p]')||!!document.querySelector('#first [data-h=watched]')`, 45000); say(`what was watched is there ${Date.now() - t} ms after the code was typed`);
    if (await v.q(`!!document.querySelector('#first [data-h=watched]')`)) await v.click('#first [data-h=watched]'); await nap(300); assert.deepEqual((await v.q(`[...document.querySelectorAll('#first [data-g=watched] [data-p]')].map(b=>b.dataset.p)`)).sort(), ['1668', '790'], 'watched and not rated'); },
  more: async (v, side) => {
    const x = await v.state(); assert.equal(x.plex.connected, true); assert.equal(x.plex.problem, '');
    if (side === 'show') assert.deepEqual([x.answers['1404'].answer, x.answers['1404'].from], ['loved', 'plex']);
    else { assert.deepEqual([x.answers.m603, x.answers.m348].map(a => [a.answer, a.from]), [['loved', 'plex'], ['liked', 'plex']]); assert.ok(['m157336', 'm862', 'm105'].every(i => x.mine.includes(i)), 'watched ones are missing'); assert.ok(!x.mine.includes('m329865') && !x.mine.includes('m1396'), 'one stopped halfway, or not watched, counts as watched'); }
    const asks = x.day.cards.map((c, i) => [c, i]).filter(([c]) => c.kind !== 'pick'); assert.ok(asks.length, 'no question about what was watched'); const [c, n] = asks[0]; await v.q(`taste.send({do:'go',n:${n}}).then(()=>1)`); await nap(600); await v.shot(side + '-question'); if (side === 'movie') assert.equal(await v.text('#you .hero .q'), v.say('ask.watched_one.movie')); await v.answer(c.id, 'liked', ...c.kind === 'what' ? ['seen', 'liked'] : ['liked']); },
};

/** Someone who only says something about shows, and goes on to movies without a tap. The second day begins by flying to where it is tomorrow already. */
const onlyShows = async () => {
  if (!wanted('Corwin')) return; const v = all.find(v => v.name === 'Corwin'), step = part('Corwin', v), fly = zone => v.p.send('Emulation.setTimezoneOverride', {timezoneId: zone}); await fly('Etc/GMT+12');
  const look = async (say, day) => { const x = await v.state(), l = x.day.cards.filter(c => c.kind === 'pick'); say(`${day}: ${l.length} cards, ${x.day.rows.length} rows`); return l.map(c => c.id); }, made = async say => { const t = Date.now(); await nap(1500); await v.until('!taste.state.building', 75000); say(`the day is made after ${((Date.now() - t) / 1000).toFixed(0)} s`); await nap(500); }; let one;
  await step('first visit to shows, up to the picks', async say => { await v.enter(); await first(v, 'show', say, {taps: [2, 4, 6, 8, 10, 12]}); }, true);
  await step('on to movies without a tap: with fewer than five picks for the shows they loved, the list is there once those are through', async say => {
    await v.side('movie'); await v.until(`taste.tab()==='first'&&document.querySelectorAll('#first .pickable').length>=18`, 30000); await nap(400); await v.click('#first [data-h=go]'); await v.until(`taste.tab()==='you'`, 30000); await made(say); await v.shot('movie-no-taps'); one = await look(say, 'without an answer about movies');
    if (one.length) { const x = await v.state(); assert.ok(x.day.cards.every(c => c.because.every(i => number(i)[0] === 'show' && x.answers[i].answer === 'loved'))); assert.equal(await v.q(`!!document.querySelector('#you .hero [data-a=list]')`), false); }
    if (one.length > 4) return say('that is enough, so the list is not needed'); // what is well known changes from day to day
    for (const id of one) { await nap(500); await v.click('#you .hero [data-a=skip]'); await v.until(`taste.state.day.skipped.includes('${id}')`); }
    const t = Date.now(); for (; !await v.q(`!!document.querySelector('#you .hero [data-a=list]')`); await nap(3000)) { assert.ok(Date.now() < t + 120000, 'the list is not offered'); await v.q(`taste.send({do:'state'}).then(()=>1)`); } say(`the list is offered ${((Date.now() - t) / 1000).toFixed(0)} s later`); await v.shot('movie-list-offered'); assert.equal(await v.text('#you .hero h1'), v.say(one.length ? 'you.done' : 'you.empty')); assert.equal(await v.text('#you .hero .q'), v.say('you.empty_how.movie'), 'it promises something for tomorrow');
    await nap(500); await v.click('#you .hero [data-a=list]'); await v.until(`taste.tab()==='first'&&document.querySelectorAll('#first .pickable').length>=18`, 15000); await nap(400); for (const n of [1, 3]) await v.click(`#first [data-g=known] .pickable:nth-child(${n})`); await v.shot('movie-list-again'); for (const id of await v.q('taste.here.taps')) v.given.set(id, 'loved'); await v.click('#first [data-h=go]'); await v.ready(); await made(say); one = await look(say, 'after two taps in the list'); assert.ok(one.length >= 10); });
  await step('what was answered is gone the next day, and other picks come', async say => { for (let i = 0; i < 3; i++) await v.answer(await v.pick(), 'not_for_me', 'not_for_me'); await nap(62000); /* a day isn't made twice within a minute */ const {date} = (await v.state()).day; await fly('Pacific/Kiritimati'); await v.enter(); await v.until(`taste.tab()==='you'`, 30000); await made(say); const two = await look(say, 'the second day'); assert.ok((await v.state()).day.date > date, 'no new day'); say(`${two.filter(i => one.includes(i)).length} of them were there on the first`); assert.ok(two.some(i => !one.includes(i))); assert.ok(!two.some(i => v.given.get(i))); await v.shot('movie-second-day'); });
  await finish(v, step);
};

/** Four people leave the page open until its address would have run out. Two go on using it then, and for two it is as if hours had passed. */
const long = async () => {
  const [a, b, c, d] = ['Ottilie', 'Fenwick', 'Hollis', 'Merrit'].map(n => all.find(v => v.name === n)), alive = async (v, x) => (await fetch(`${s.base}/api/v1/plugin-page-files/${x}/words-pl.js`, {headers: {Cookie: v.s.cookie()}})).status, minutes = async (born, m) => { while (Date.now() < born + m * 60000) await nap(500); };
  const settle = async (v, side) => { await v.enter(); await v.until(`taste.tab()==='first'`, 15000); await nap(500); await v.click('#first [data-h=skip]'); await v.until(`document.querySelectorAll('#first .pickable').length>=18`, 30000); await nap(400); for (const n of [2, 3, 5]) await v.click(`#first [data-g=known] .pickable:nth-child(${n})`); for (const id of await v.q('taste.here.taps')) v.given.set(id, 'loved'); await v.click('#first [data-h=go]'); await v.ready();
    if (side === 'movie') { await v.side('movie'); await v.until(`document.querySelectorAll('#first .pickable').length>=18`, 30000); for (const n of [1, 4, 6]) await v.click(`#first [data-g=known] .pickable:nth-child(${n})`); for (const id of await v.q('taste.here.taps')) v.given.set(id, 'loved'); await v.click('#first [data-h=go]'); await v.ready(); }
    await v.open('you'); await v.state(); await v.q(`scrollTo(0,140);document.querySelector('#you .rail').scrollLeft=90`); await nap(1200); v.was = await v.place(); v.home = v.address(); v.born = Date.now(); };
  /** The same person, tab, rows, and scroll, give or take the pixel by which a button was brought into view. */
  const same = async v => { assert.equal(await v.q('taste.who+taste.state.who'), v.who + v.who); if (v.taps) assert.equal(await v.text('#who'), `${v.name} ${v.say('who.not_you')}`); const near = x => { const [side, tab, y, rails] = JSON.parse(x); return [side, tab, rails, Math.abs(y - 140) < 3]; }; assert.deepEqual(near(await v.place()), near(v.was)); }, ok = part('long'); let ready = true;
  await ok('four people begin, two on shows and two on movies', async () => { ready = false; for (const [v, side] of [[a, 'show'], [b, 'movie'], [c, 'movie'], [d, 'show']]) await settle(v, side); ready = true; }, true); if (!ready) return;
  await Promise.all([a, b, c, d].map(async (v, i) => { const step = part('long', v), back = i > 1;
    await step(`${v.name}: after 11 minutes the page is as it was${back ? ', and coming back after hours is a visit, at the same place' : ', and goes on'}`, async say => {
      await minutes(v.born, 11); assert.equal(v.address(), v.home); assert.equal(await alive(v, v.home), 200, 'the address is dead'); assert.equal(await v.q(`!!document.querySelector('dialog[open]')`), false, 'something covers the page'); await same(v);
      if (back) {
        await v.q(`(()=>{window.visits=0;const f=taste.send;taste.send=a=>{if(a.do==='state'&&a.open)visits++;return f(a)};const d=Date.now.bind(Date);Date.now=()=>d()+7200000})()`); await v.p.send('Input.dispatchMouseEvent', {type: 'mouseMoved', x: 320, y: 90}); await v.until('visits===1&&!taste.busy', 10000); await nap(600);
        assert.equal(v.address(), v.home); await same(v); return v.shot('back-after-hours'); }
      const id = await v.pick(), t = Date.now(); await v.answer(id, 'loved', 'seen', 'loved'); say(`answered ${Date.now() - t} ms after the first click`); assert.equal((await v.q(`taste.send({do:'state'})`)).state.answers[id]?.answer, 'loved'); assert.equal(v.address(), v.home); }); }));
  for (const v of [a, b, c, d]) await finish(v, part('long', v));
};

/** A visit nobody else disturbs, and what it costs. Only what the page itself needs is counted: the addon goes on looking titles up for minutes. A file costs two calls. */
const cheap = async v => { if (!wanted('cost')) return; await part('cost', v)('a normal visit costs few of the 600 calls a minute HolyArrs allows', async say => {
  await v.side('movie'); await v.tab('you'); await nap(1500); const cost = n => { const l = calls.slice(n), files = l.filter(c => c.what === 'files answered').length; return [2 * files + l.filter(c => c.page).length, `${files} files, ${l.filter(c => c.page).length} calls from the page`]; };
  let from = calls.length; await v.open('you'); await nap(2500); let [n, what] = cost(from); say(`opening the page: ${n} calls (${what})`); assert.ok(n < (v.lang === 'en' ? 15 : 17), 'opening the page costs too much'); // another language is one more file
  for (let i = 0; i < 3; i++) { await v.answer(await v.pick(), 'want', 'want'); await nap(1000); } await v.q('scrollTo(0,99999)'); await nap(1000); for (const t of ['want', 'mine']) { await v.tab(t); await nap(1000); } await v.side('show'); await nap(1500); await v.tab('you'); await nap(1000); [n, what] = cost(from); say(`the whole visit to both sides: ${n} calls (${what})`); assert.ok(n < 150, 'a visit costs more than a quarter of what HolyArrs allows in a minute'); }); };

/** Everybody's file, read from the container: exactly their own answers, notes and requests, whatever the others did meanwhile. */
const apart = async () => {
  const step = part('files'); await step('each profile holds exactly the answers of that person', async say => {
    for (const v of all) { const p = profile(v.who), here = Object.entries(p.entries).filter(([, e]) => !e.from.startsWith('plex') || v === all[0]), want = new Map([...Object.entries(v.old?.entries ?? {}).map(([id, e]) => [id, e.answer]), ...v.given]); assert.deepEqual(Object.fromEntries(here.map(([id, e]) => [id, e.answer]).sort()), Object.fromEntries([...want].sort()), v.name); assert.deepEqual(here.filter(([, e]) => e.note).map(([id]) => id).sort(), [...v.noted ?? [], ...Object.entries(v.old?.entries ?? {}).filter(([, e]) => e.note).map(([id]) => id)].sort(), v.name); assert.deepEqual(p.requested, {...v.old?.requested, ...v.requested}, v.name); say(`${v.name}: ${here.length} answers, ${Object.keys(p.watched).length} watched`); }
  });
  await step('no pick is out of order in its series, not out yet, or without a true reason', async say => {
    let series = 0, picks = 0; for (const v of all) { const p = profile(v.who), done = id => p.entries[id]?.answer && p.entries[id].answer !== 'want' || p.watched[id]?.seen > 0;
      for (const side of SIDES) for (const c of [...p[side + 's'].day.cards ?? [], ...(p[side + 's'].day.rows ?? []).flatMap(r => r.items)].filter(c => c.kind === 'pick')) {
        picks++; for (const b of c.because ?? []) assert.ok(c.why === 'binged' ? p.watched[b]?.binged : p.entries[b]?.answer, `${v.name}: ${c.id} because of ${b}, which has no answer`); if (side === 'show') continue;
        const d = details(c.id); assert.equal(d.status, 'Released', `${v.name}: ${c.id} is not out yet`); const parts = d.collection?.parts ?? [], i = parts.findIndex(x => 'm' + x.tmdb_id === c.id); if (i < 0) continue; series++; assert.deepEqual(parts.slice(0, i).map(x => 'm' + x.tmdb_id).filter(x => !done(x)), [], `${v.name}: ${c.id} comes before earlier films of its series`); } }
    say(`${picks} picks, ${series} of them in a series`); }); };

/** Movies switched off in HolyArrs, which it wants to have confirmed, and on again. The addon asks every 30 minutes whether a part is on, and when it starts. */
const parts = async v => {
  if (!wanted('off')) return; const step = part('off', v), turn = async on => { const to = `/parts/movies/${on ? 'on' : 'off'}`; let r = await s('POST', to, {}); if (r.status === 202) r = await s('POST', to, {confirm: r.body.confirm}); assert.equal(r.status, 200, JSON.stringify(r.body)); assert.equal((await s('GET', '/parts')).body.parts.find(p => p.part === 'movies').on, on); }, again = async () => { await s('POST', '/plugins/taste/stop'); await s('POST', '/plugins/taste/start'); for (const end = Date.now() + 15000; !(await s('GET', '/plugin-pages')).body?.pages?.some(p => p.plugin === 'taste'); await nap(250)) assert.ok(Date.now() < end, 'it does not start'); await nap(1500); };
  try {
    await step('Movies switched off while the page is open: it still works, and a search and a request say what is wrong', async say => {
      await v.enter(); await v.side('movie'); await v.tab('you'); await v.answer(await v.pick(), 'want', 'want'); await v.tab('mine'); await turn(false); await nap(500); await v.click('#mine input[type=search]'); await v.p.type('amelie'); await v.until(`document.querySelector('#mine .heard').textContent&&document.querySelector('#mine .heard').textContent!==taste.ts('mine.searching')`, 15000); say('a search says: ' + await v.text('#mine .heard')); assert.equal(await v.text('#mine .heard'), v.say('line.search_off.movie')); await v.shot('off-search');
      await v.list(); const x = await v.state(), id = x.want.find(i => !x.requested[i]); await v.click(`#want [data-id="${id}"] [data-w=ask]`); await v.until(`!!document.querySelector('#win form')`); await nap(500); await v.click('#win [type=submit]'); await v.until(`!!document.querySelector('#win [role=alert]')?.textContent||!document.querySelector('#win').open`, 15000); say('a request says: ' + (await v.text('#win [role=alert]') || await v.text('#toast'))); await v.photo('off-request'); await v.q('taste.closeWindow()'); });
    await step('after a restart there are only shows and no switch, and the answers about movies are kept', async () => { const was = Object.keys(profile('owner').entries).length; await again(); await v.enter(); assert.deepEqual(await v.q('taste.state.sides'), ['show']); assert.equal(await v.q(`document.querySelectorAll('[data-side]').length`), 0); await v.tab('you'); await v.shot('off'); assert.equal(Object.keys(profile('owner').entries).length, was); });
    await turn(true); await step('switched on again, movies are back as they were', async () => { await again(); await v.enter(); await v.side('movie'); await v.tab('you'); const x = await v.state(); for (const [id, a] of v.given) if (number(id)[0] === 'movie') assert.equal(x.answers[id]?.answer, a); assert.ok(x.day.cards.length); });
  } finally { await turn(true).catch(() => {}); }
};

let follower; try {
  const step = part('begin'); let dirs, v;
  await step('HolyArrs can look up titles, and nobody but the owner gets in at first', async () => {
    s = await up(N); await clean(N, 'taste', false); follower = follow(); url = s.base + '/add-ons/taste/home'; for (const p of ['show/1399', 'movie/603']) { const r = await s('GET', '/metadata/' + p); assert.equal(r.status, 200, r.body.error); }
    [dirs, plex] = [builds(), await plexBeside()]; v = await visitor(s, {name: 'lab', lang: L, width: 1440, height: 900, url, room}); v.who = 'owner'; all.push(v); }, true); if (!v) throw new Error('nothing to test with');
  await update(v, ...dirs);
  await step('the owner lets everyone in, and they come', async () => {
    const joined = []; for (const [name, o] of Object.entries(PEOPLE)) { // one after the other: HolyArrs slows down many sign-ins at once
      const g = await person(N, name, o.role); if (!joined.length) assert.equal((await g('POST', '/plugin-pages/taste/home/open')).status, 404); if (o.asks) { const r = await g('POST', '/asks', {kind: 'movie', id: 'tmdb:' + o.asks}); assert.equal(r.status, 201); } joined.push([g, name, o]); }
    all.push(...await Promise.all(joined.filter(([, name, o]) => wanted(name) || o.long).map(([g, name, o]) => visitor(g, {name, url, room, ...o}))));
    const {users} = (await s('GET', '/users')).body; assert.equal(users.length, Object.keys(PEOPLE).length + 1); for (const x of all.slice(1)) x.who = 'p' + users.find(u => u.name === x.name).id; assert.equal((await s('PUT', '/plugins/taste/pages/home', {for: 'everyone'})).status, 204); }, true);
  // Two newcomers begin at the same moment, next to the owner, and the others soon after them: about what a household can do on its first evening.
  const after = async (seconds, f) => { if (!ONLY) await nap(1000 * seconds); await f(); }; await Promise.all([owner(v), visit('Brisby'), visit('Tamsin'), after(45, () => visit('Everard', plexed)), after(45, () => visit('Quillon', {all: true})), after(80, onlyShows), LONG && after(110, long)]);
  await cheap(v); await apart(); await parts(v);
} catch (e) { bad++; console.log('FAIL', e.stack); } finally {
  const step = part('log'), own = log.split('\n').filter(l => /plugin taste: (?!(GET|POST|PUT|DELETE) \/api\/)/.test(l)).map(l => l.replace(/^.*?plugin taste: /, '')); if (own.length) console.log(`      the addon wrote ${own.length} lines:\n` + own.slice(-15).map(l => '        ' + l).join('\n')); const names = new Set(all.flatMap(v => [...v.titles]));
  await step('it holds no names of titles or people, ratings, notes or keys', async () => { assert.ok(names.size > 20, 'too few names to look for'); assert.deepEqual(leaks(own.join('\n'), [...names, ...Object.keys(PEOPLE)], [NOTE, 'armalade', 'server-example', 'account-example', ...Object.values(FIND), ...Object.values(WORDS), OTHER]), []); assert.doesNotMatch(log, /hap_\w{8}|armalade|made-up-key/); });
  await step('HolyArrs never had to refuse its calls', async say => { say(`in all ${calls.length} calls (${kinds(calls)}), the busiest minute ${busiest(calls)}`); assert.deepEqual(log.match(/plugin taste: .* over its limit|plugin taste.*too many/g) ?? [], []); });
  await step('the pretend Plex was only read, and only for who signed in', async () => { const l = plex?.requests ?? []; assert.deepEqual(l.filter(r => r.method !== 'GET' && !/^\/api\/v2\/pins$/.test(r.path)), []); });
  await Promise.all(all.map(v => v.end())); await plex?.close(); follower?.kill(); if (process.env.LAB_KEEP) console.log('still running:', url); else await clean(N).catch(() => {});
}
process.exit(bad ? 1 : 0);
