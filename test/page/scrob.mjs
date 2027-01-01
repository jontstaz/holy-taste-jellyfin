// The Scrob window: connect with a code, what is wrong with a server, checking, disconnecting, and the whole of it.
import {fake, example} from '../../tools/devhost/fake.mjs'; import {build, real as addon} from '../../tools/devhost/real.mjs'; import {scrob as server} from '../../tools/devhost/scrob.mjs'; import {jellyfin as jfin} from '../../tools/devhost/jellyfin.mjs'; import {wayOut} from '../../tools/devhost/plex.mjs'; import {launch, nap} from './browser.mjs'; import assert from 'node:assert/strict'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path';
const F = 'plugin-page-files', br = await launch(); let bad = 0;
/** The pretend HolyArrs page has no viewport tag and no colour scheme, so without this a "phone" is 980 pixels wide and dark pages get a grey ground. */
const real = async (p, {width = 1440, height = 950, light} = {}) => { await p.send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: false}); await p.until('!!document.querySelector("iframe")'); await p.ev(`document.documentElement.style.colorScheme='${light ? 'light' : 'dark'}'`); };
/** One at a time: each opens pages of its own, and this machine is slow with many at once. */
const queue = [], test = (name, f) => queue.push(async () => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } });
const SVC = {configured: true, connected: false, problem: '', unmatched: 0, checked: '', servers: [{name: 'scrob:7330', allow: 'scrob:7330', problem: '', checked: ''}], allow: 'scrob:7330'};
/** Opens the page and the Scrob window, as the button in My shows does. scrob: what the state says about Scrob. */
const open = async (scrob = {}, o = {}, size = {}) => {
  const state = {...example(), ...o.state}; Object.assign(state.scrob, structuredClone(SVC), scrob);
  const h = await fake({...o, state}), p = await br.page(h.url + (size.light ? '?theme=light' : ''), size); await real(p, size); await p.until('taste.tab()==="you"', F);
  const again = async () => { await p.ev('(()=>{let b=document.querySelector("#opener");if(!b){b=document.createElement("button");b.id="opener";document.body.append(b)}b.focus({preventScroll:true});taste.scrobWindow()})()', F); await nap(380); }; await again();
  return {h, p, again, ev: e => p.ev(e, F), until: async (e, ms) => { await p.until(e, F, ms); await nap(380); }, press: async (q, n) => { await p.click('#win ' + q, F, n); await nap(380); }, did: what => h.actions.filter(a => a.do === what), end: () => { const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); }};
};
const text = 'document.querySelector("#win").innerText', shown = q => `!!document.querySelector('#win ${q}')`, buttons = '[...document.querySelectorAll("#win .btn")].map(b=>b.textContent)', code = 'document.querySelector("#win .code")?.textContent';
const srv = (name, problem = '', o = {}) => ({name, allow: name, problem, checked: problem ? '' : '2026-12-27T20:00:00Z', ...o});

test('says what it reads, and connects with a code and a link as often as it is asked', async () => {
  const v = await open({}); assert.match(await v.ev(text), /^Scrob\n[^]*Scrob is only read here[^]*Watched movies and episodes[^]*Ratings[^]*Connect Scrob/); assert.deepEqual((await v.ev(buttons)).slice(0, 1), ['Connect Scrob']);
  await v.press('[data-h=connect]'); await v.until(`${code}==='ABCD-EFGH'`); assert.match(await v.ev(text), /Type this code in Scrob[^]*Link a device/);
  assert.equal(await v.ev('document.querySelector("#win [data-copy=ABCD-EFGH]").dataset.copy'), 'ABCD-EFGH'); assert.equal(await v.ev('document.querySelector("#win .paste b").textContent'), 'http://scrob:7330/link?code=ABCD-EFGH');
  await v.until(`${text}.includes('Scrob is connected')`, 12000); assert.deepEqual((await v.ev(buttons)).slice(-4, -2), ['Check now', 'Disconnect']); assert.equal(v.did('scrob-start').length, 1); v.end(); });

test('no address in the setting: the owner is told where it goes, and others whom to ask', async () => {
  const v = await open({configured: false, servers: [], allow: ''}); const says = await v.ev(text);
  assert.match(says, /In this addon's settings, enter your Scrob address[^]*scrob:7330[^]*Also allow your own server/); assert.deepEqual(await v.ev(buttons), ['Open Plex', 'Open Jellyfin']); v.end();
  const w = await open({configured: false, servers: [], allow: ''}, {who: 'p2'}); const told = await w.ev(text);
  assert.match(told, /Scrob isn't set up here yet\. Ask the owner of this server\./); assert.doesNotMatch(told, /settings|Choices|Also allow/); w.end(); });

test('a server that is in the way says what to do, and the name to allow in HolyArrs can be copied', async () => {
  let what = 'blocked'; const state = (a, h) => { h.state.scrob.servers = [srv('scrob:7330', what)]; return {}; };
  const v = await open({}, {on: {'scrob-start': state}}); await v.press('[data-h=connect]'); await v.until(`${text}.includes("doesn't let")`);
  assert.match(await v.ev(text), /through to scrob:7330\.[^]*Choices[^]*Also allow your own server[^]*there already\? Then Scrob isn't running/); assert.equal(await v.ev('document.querySelector("#win [data-copy]").dataset.copy'), 'scrob:7330'); assert.equal(await v.ev(code), undefined);
  await v.press('[data-h=connect]'); await v.until(`${text}.includes('still')`);
  what = 'other'; await v.press('[data-h=connect]'); await v.until(`${text}.includes("Something answers at scrob:7330, but it isn't Scrob")`); assert.equal(await v.ev(shown('[data-copy]')), false); v.end(); });

test('several servers: each with its name and state, and what to do about one that lost its sign-in', async () => {
  const v = await open({connected: true, checked: '2026-12-27T20:00:00Z', problem: 'scrob.problem.some', servers: [srv('scrob:7330'), srv('box:7330', 'away', {checked: '2026-12-26T20:00:00Z'}), srv('attic:7330', 'signin')]});
  assert.deepEqual(await v.ev('[...document.querySelectorAll("#win .list li")].map(l=>l.innerText.split(/\\s*\\n\\s*/).slice(0,2))'), [['scrob:7330', 'Up to date'], ['box:7330', "Can't be reached"], ['attic:7330', 'Sign-in ran out']]);
  assert.deepEqual((await v.ev(buttons)).slice(-4, -2), ['Connect again', 'Disconnect']);
  await v.press('[data-h=help][data-n="1"]'); await v.until(`${text}.includes("box:7330 can't be reached")`); assert.match(await v.ev(text), /Last checked/); await v.press('[data-h=back]');
  await v.press('[data-h=help][data-n="2"]'); await v.until(`${text}.includes('no longer accepts the sign-in')`); v.end(); });

test('Check now says when it is done; Disconnect keeps the answers', async () => {
  const v = await open({connected: true, unmatched: 2, checked: '2026-12-27T20:00:00Z'}, {on: {'scrob-now': (a, h) => { setTimeout(() => { h.state.scrob.checked = '2026-12-27T21:00:00Z'; }, 500); return {}; }}}); assert.match(await v.ev(text), /2 titles/);
  await v.press('[data-h=now]'); assert.match(await v.ev(text), /Checking Scrob/); await v.until(`${text}.includes('Up to date')`); assert.equal(v.did('scrob-now').length, 1); const kept = await v.ev('JSON.stringify(taste.state.answers)');
  await v.press('[data-h=disconnect]'); await v.until(shown('[data-h=connect]')); assert.match(await v.ev(text), /Disconnected\. Your answers stay\./); assert.equal(await v.ev('JSON.stringify(taste.state.answers)'), kept); v.end(); });

test('the window goes over to Plex and to Jellyfin, and back', async () => {
  const v = await open({}); await v.press('[data-h=plex]'); await v.until('document.querySelector("#win h1").textContent==="Plex"'); await v.press('[data-h=scrob]'); await v.until('document.querySelector("#win h1").textContent==="Scrob"'); await v.press('[data-h=jellyfin]'); await v.until('document.querySelector("#win h1").textContent==="Jellyfin"'); await v.press('[data-h=scrob]'); await v.until('document.querySelector("#win h1").textContent==="Scrob"'); v.end(); });

test('on the first visit Connect Scrob is there too, and goes on to the code', async () => {
  const state = {...example(), first: true, popular: Object.keys(example().shows).slice(0, 6), answers: {}, mine: [], want: [], day: {cards: [], rows: [], cur: 0, skipped: [], fresh: false}};
  Object.assign(state.plex, {configured: true, connected: false, code: '', problem: '', servers: []}); Object.assign(state.jellyfin, structuredClone(SVC)); Object.assign(state.scrob, structuredClone(SVC));
  const h = await fake({state}), p = await br.page(h.url); await real(p); await p.until('!!document.querySelector("#first [data-h=connect]")', F); await nap(300);
  assert.deepEqual(await p.ev('[...document.querySelectorAll("#first .btn")].filter(b=>b.offsetParent).map(b=>b.textContent)', F), ['Connect Plex', 'Connect Jellyfin', 'Connect Scrob', 'Not now']);
  await p.click('#first [data-h=connect-scrob]', F); await p.until('!!document.querySelector("#first .code")', F); assert.equal(await p.ev('document.querySelector("#first .code").textContent', F), 'ABCD-EFGH');
  await nap(400); assert.equal(await p.ev('document.documentElement.scrollWidth>innerWidth', F), false); const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); });

for (const [width, height, light] of [[1440, 950, false], [390, 844, false], [1440, 950, true], [390, 844, true]]) test(`fits at ${width}x${height}${light ? ' in light' : ''}`, async () => {
  const v = await open({connected: true, checked: '2026-12-27T20:00:00Z', problem: 'scrob.problem.some', servers: [srv('scrob:7330'), srv('box:7330', 'blocked')]}, {on: {'scrob-start': () => ({})}}, {width, height, light, dark: !light});
  const at = async n => { assert.equal(await v.ev('innerWidth'), width); assert.deepEqual(await v.ev(`[...document.querySelectorAll('#win .btn')].filter(b=>b.scrollWidth>b.clientWidth+1).map(b=>b.textContent).concat(document.querySelector('#win').scrollWidth>document.querySelector('#win').clientWidth?['sideways']:[])`), [], n); assert.doesNotMatch(await v.ev(text), /\b(first|plex|jellyfin|scrob|import|act|state|app)\.(?!scrob:)[a-z_]+/, n); await v.p.shot(`build/shots/scrob-${n}-${width}${light ? '-light' : ''}.jpg`); };
  await at('on'); await v.press('[data-h=help][data-n="1"]'); await at('help'); await v.press('[data-h=back]'); await v.press('[data-h=disconnect]'); await v.until(shown('[data-h=connect]')); await at('off'); await v.press('[data-h=connect]'); await v.until(`${text}.includes("doesn't let")`); await at('blocked'); v.end(); });

// The built addon, a pretend Scrob, and a pretend way out through HolyArrs that lets through only what is allowed.
test('the whole of it: allow the name, approve a code, and what was watched and rated comes in', async () => {
  const box = await server(), out = await wayOut({to: {'scrob:7330': box.url}}), dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-scrob-')), run = path.join(dir, 'run');
  fs.writeFileSync(run, `#!/bin/sh\nHTTP_PROXY='${out.url}' HTTPS_PROXY='${out.url}' NO_PROXY=127.0.0.1 HOLYARRS_PLUGIN_SETTING_SCROB_URL='http://scrob:7330' exec '${build()}'\n`, {mode: 0o755});
  const h = await addon({plugin: run, limit: 1e6}), state = async (a = {do: 'state'}) => (await h.send(a)).state, words = s => s.scrob.servers.map(x => `${x.name} ${x.problem}`.trim()), until = async f => { for (const end = Date.now() + 9000; ; await nap(50)) { const s = await state(); if (f(s)) return s; if (Date.now() > end) throw new Error('never happened: ' + JSON.stringify(s.scrob)); } };
  try {
    let s = (await h.send({do: 'scrob-start'})).state; assert.equal(s.scrob.servers[0].code ?? '', ''); assert.deepEqual(words(s), ['scrob:7330 blocked']); assert.equal(box.requests.length, 0);
    out.allowed = ['scrob:7330']; s = (await h.send({do: 'scrob-start'})).state; assert.equal(s.scrob.servers[0].code, 'ABCD-EFGH'); assert.deepEqual(words(s), ['scrob:7330']); assert.equal(s.scrob.allow, 'scrob:7330');
    // Scrob says localhost, which only works on its own computer: the page shows the address from the setting instead.
    assert.equal(s.scrob.servers[0].link, 'http://scrob:7330/link?code=ABCD-EFGH');
    box.type(); s = (await h.send({do: 'scrob-check'})).state; assert.equal(s.scrob.connected, true); assert.equal(s.scrob.servers[0].code ?? '', '');
    s = await until(x => x.scrob.checked); assert.deepEqual([words(s), s.scrob.problem], [['scrob:7330'], '']);
    assert.deepEqual([s.shows['1399'].seen, s.shows['1399'].total, s.answers['1399']?.answer, s.shows['1396'].seen, s.shows['1396'].total], [2, 16, 'loved', 1, 12]);
    const mv = await state({do: 'state', side: 'movie'});
    assert.deepEqual([mv.answers.m603?.answer, mv.answers.m238?.answer, mv.shows.m603?.seen, mv.mine.includes('m603')], ['loved', 'liked', 1, true]); // a watched film is not suggested again
    box.close(); await h.send({do: 'scrob-now'}); s = await until(x => x.scrob.servers[0].problem); assert.deepEqual(words(s), ['scrob:7330 away']); assert.equal(s.shows['1399'].seen, 2);
    assert.deepEqual(h.log().split('\n').filter(l => /scrob:7330|access-|refresh-|ABCD-EFGH|device-/.test(l)), []); assert.deepEqual(h.leaks(), []);
  } finally { await h.close(); for (const x of [box, out]) x.close(); fs.rmSync(dir, {recursive: true, force: true}); } });

// Scrob and Jellyfin both connected: neither signs the other out, and what either says counts.
test('Scrob beside Jellyfin: both stay connected and what each knows joins', async () => {
  const jf = await jfin(), sc = await server({history: [{kind: 'movie', tmdb: 1396, title: 'A Film', days: 1}, {kind: 'episode', show: 1399, showTitle: 'Game of Thrones', season: 1, episode: 1, days: 2}], ratings: [{kind: 'movie', tmdb: 238, title: 'The Godfather', rating: 8, days: 1}]}), out = await wayOut({to: {'jellyfin:8096': jf.url, 'scrob:7330': sc.url}}), dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-both-')), run = path.join(dir, 'run');
  fs.writeFileSync(run, `#!/bin/sh\nHTTP_PROXY='${out.url}' HTTPS_PROXY='${out.url}' NO_PROXY=127.0.0.1 HOLYARRS_PLUGIN_SETTING_JELLYFIN_URL='http://jellyfin:8096' HOLYARRS_PLUGIN_SETTING_SCROB_URL='http://scrob:7330' exec '${build()}'\n`, {mode: 0o755});
  const h = await addon({plugin: run, limit: 1e6}), state = async (a = {do: 'state'}) => (await h.send(a)).state, until = async f => { for (const end = Date.now() + 9000; ; await nap(50)) { const s = await state(); if (f(s)) return s; if (Date.now() > end) throw new Error('never happened: ' + JSON.stringify([s.jellyfin.connected, s.scrob.connected, s.jellyfin.checked, s.scrob.checked])); } };
  try {
    out.allowed = ['jellyfin:8096', 'scrob:7330'];
    let s = (await h.send({do: 'jellyfin-start'})).state; jf.type(); s = (await h.send({do: 'jellyfin-check'})).state; assert.equal(s.jellyfin.connected, true);
    s = (await h.send({do: 'scrob-start'})).state; sc.type(); s = (await h.send({do: 'scrob-check'})).state;
    assert.deepEqual([s.jellyfin.connected, s.scrob.connected], [true, true]); // one does not sign the other out
    s = await until(x => x.jellyfin.checked && x.scrob.checked); assert.deepEqual([s.jellyfin.problem, s.scrob.problem], ['', '']);
    const mv = await state({do: 'state', side: 'movie'});
    // Watched in Scrob, in Jellyfin's library but not watched there: it counts, and reading Jellyfin again doesn't take it back.
    assert.deepEqual([mv.shows.m1396?.seen, mv.answers.m1396?.answer], [1, undefined]);
    await h.send({do: 'jellyfin-now'}); await until(x => x.jellyfin.checked);
    assert.equal((await state({do: 'state', side: 'movie'})).shows.m1396?.seen, 1);
    // What only Jellyfin knows (its favorite film), and what only Scrob rated.
    assert.deepEqual([mv.answers.m603?.answer, mv.answers.m238?.answer], ['loved', 'liked']);
    // A show only Scrob knows: the episode it watched, and how many episodes it has.
    assert.deepEqual([s.shows['1399']?.seen, s.shows['1399']?.total], [1, 16]);
    assert.deepEqual(h.leaks(), []);
  } finally { await h.close(); for (const x of [jf, sc, out]) x.close(); fs.rmSync(dir, {recursive: true, force: true}); } });

test('with Jellyfin connected too, the window says it counts as well', async () => {
  const st = example(); Object.assign(st.plex, {connected: false, code: ''}); Object.assign(st.jellyfin, {configured: true, connected: true, checked: '2026-12-27T20:00:00Z', servers: [{name: 'jellyfin:8096', allow: 'jellyfin:8096', problem: '', checked: '2026-12-27T20:00:00Z'}]});
  const v = await open({}, {state: st}); assert.match(await v.ev(text), /Also connected: Jellyfin\. What you watched there counts too\./); v.end(); });

;
for (const t of queue) await t();
await br.close(); process.exit(bad ? 1 : 0);
