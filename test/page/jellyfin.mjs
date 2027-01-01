// The Jellyfin window: connect with a code, what is wrong with a server, checking, disconnecting, and the whole of it.
import {fake, example} from '../../tools/devhost/fake.mjs'; import {build, real as addon} from '../../tools/devhost/real.mjs'; import {jellyfin as server} from '../../tools/devhost/jellyfin.mjs'; import {wayOut} from '../../tools/devhost/plex.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path';
const F = 'plugin-page-files', br = await launch(), old = example(); let bad = 0;
/** The pretend HolyArrs page has no viewport tag and no colour scheme, so without this a "phone" is 980 pixels wide and dark pages get a grey ground. */
const real = async (p, {width = 1440, height = 950, light} = {}) => { await p.send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: false}); await p.until('!!document.querySelector("iframe")'); await p.ev(`document.documentElement.style.colorScheme='${light ? 'light' : 'dark'}'`); };
/** One at a time: each opens pages of its own, and this machine is slow with many at once. */
const queue = [], test = (name, f) => queue.push(async () => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } });
const TALK = {configured: true, connected: false, problem: '', unmatched: 0, checked: '', servers: [{name: 'jellyfin:8096', allow: 'jellyfin:8096', problem: '', checked: ''}], allow: 'jellyfin:8096'};
/** Opens the page and the Jellyfin window, as the button in My shows does. jellyfin: what the state says about Jellyfin. */
const open = async (jellyfin = {}, o = {}, size = {}) => {
  const state = {...example(), ...o.state}; Object.assign(state.jellyfin, TALK, jellyfin);
  const h = await fake({...o, state}), p = await br.page(h.url + (size.light ? '?theme=light' : ''), size); await real(p, size); await p.until('taste.tab()==="you"', F);
  const again = async () => { await p.ev('(()=>{let b=document.querySelector("#opener");if(!b){b=document.createElement("button");b.id="opener";document.body.append(b)}b.focus({preventScroll:true});taste.jellyfinWindow()})()', F); await nap(380); }; await again();
  return {h, p, again, ev: e => p.ev(e, F), until: async (e, ms) => { await p.until(e, F, ms); await nap(380); }, press: async (q, n) => { await p.click('#win ' + q, F, n); await nap(380); }, did: what => h.actions.filter(a => a.do === what), end: () => { const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); }};
};
const text = 'document.querySelector("#win").innerText', shown = q => `!!document.querySelector('#win ${q}')`, buttons = '[...document.querySelectorAll("#win .btn")].map(b=>b.textContent)', code = 'document.querySelector("#win .code")?.textContent';
const srv = (name, problem = '', o = {}) => ({name, allow: name, problem, checked: problem ? '' : '2026-12-27T20:00:00Z', ...o});


  test('says what it reads, and connects with a code as often as it is asked', async () => {
    const v = await open({}); assert.match(await v.ev(text), /^Jellyfin\n[^]*only reads from Jellyfin[^]*Watched movies and episodes[^]*Favorites[^]*Connect Jellyfin/); assert.deepEqual((await v.ev(buttons)).slice(0, 1), ['Connect Jellyfin']);
    await v.press('[data-h=connect]'); await v.until(`${code}==='QK7QF'`); assert.match(await v.ev(text), /Type this code in Jellyfin[^]*Quick Connect/);
    assert.equal(await v.ev('document.querySelector("#win [data-copy=QK7QF]").dataset.copy'), 'QK7QF');
    await v.until(`${text}.includes('Jellyfin is connected')`, 8000); assert.deepEqual((await v.ev(buttons)).slice(-4, -2), ['Check now', 'Disconnect']); assert.equal(v.did('jellyfin-start').length, 1); v.end(); }),

  test('no address in the setting: the owner is told where it goes, and others whom to ask', async () => {
    const v = await open({configured: false, servers: [], allow: ''}); const says = await v.ev(text);
    assert.match(says, /In this addon's settings, enter your Jellyfin address[^]*jellyfin:8096[^]*Also allow your own server/); assert.deepEqual(await v.ev(buttons), ['Use Plex instead', 'Use Scrob instead']); v.end();
    const w = await open({configured: false, servers: [], allow: ''}, {who: 'p2'}); const told = await w.ev(text);
    assert.match(told, /Jellyfin isn't set up here yet\. Ask the owner of this server\./); assert.doesNotMatch(told, /settings|Choices|Also allow/); w.end(); }),

  test('a server that is in the way says what to do, and the name to allow in HolyArrs can be copied', async () => {
    let what = 'blocked'; const state = (a, h) => { h.state.jellyfin.servers = [srv('jellyfin:8096', what)]; return {}; };
    const v = await open({}, {on: {'jellyfin-start': state}}); await v.press('[data-h=connect]'); await v.until(`${text}.includes("doesn't let")`);
    assert.match(await v.ev(text), /through to jellyfin:8096\.[^]*Choices[^]*Also allow your own server[^]*there already\? Then Jellyfin isn't running/); assert.equal(await v.ev('document.querySelector("#win [data-copy]").dataset.copy'), 'jellyfin:8096'); assert.equal(await v.ev(code), undefined);
    await v.press('[data-h=connect]'); await v.until(`${text}.includes('still')`);
    what = 'quick'; await v.press('[data-h=connect]'); await v.until(`${text}.includes('Quick Connect is turned off in jellyfin:8096')`); assert.match(await v.ev(text), /Dashboard, General/); assert.equal(await v.ev(shown('[data-copy]')), false); v.end(); }),

  test('several servers: each with its name and state, and what to do about one that lost its sign-in', async () => {
    const v = await open({connected: true, checked: '2026-12-27T20:00:00Z', problem: 'jellyfin.problem.some', servers: [srv('jellyfin:8096'), srv('box:8096', 'away', {checked: '2026-12-26T20:00:00Z'}), srv('attic:8096', 'signin')]});
    assert.deepEqual(await v.ev('[...document.querySelectorAll("#win .list li")].map(l=>l.innerText.split(/\\s*\\n\\s*/).slice(0,2))'), [['jellyfin:8096', 'Up to date'], ['box:8096', "Can't be reached"], ['attic:8096', 'Sign-in ran out']]);
    assert.deepEqual((await v.ev(buttons)).slice(-4, -2), ['Connect again', 'Disconnect']);
    await v.press('[data-h=help][data-n="1"]'); await v.until(`${text}.includes("box:8096 can't be reached")`); assert.match(await v.ev(text), /Last checked/); await v.press('[data-h=back]');
    await v.press('[data-h=help][data-n="2"]'); await v.until(`${text}.includes('no longer accepts the sign-in')`); assert.equal(await v.ev('document.querySelector("#win [data-h=connect]").textContent'), 'Connect again'); v.end(); }),

  test('Check now says when it is done; Disconnect keeps the answers', async () => {
    const v = await open({connected: true, unmatched: 2, checked: '2026-12-27T20:00:00Z'}, {on: {'jellyfin-now': (a, h) => { setTimeout(() => { h.state.jellyfin.checked = '2026-12-27T21:00:00Z'; }, 500); return {}; }}}); assert.match(await v.ev(text), /2 titles/);
    await v.press('[data-h=now]'); assert.match(await v.ev(text), /Checking Jellyfin/); await v.until(`${text}.includes('Up to date')`); assert.equal(v.did('jellyfin-now').length, 1); const kept = await v.ev('JSON.stringify(taste.state.answers)');
    await v.press('[data-h=disconnect]'); await v.until(shown('[data-h=connect]')); assert.match(await v.ev(text), /Disconnected\. Your answers stay\./); assert.equal(await v.ev('JSON.stringify(taste.state.answers)'), kept); v.end(); }),

  test('the window goes over to Plex, and back', async () => {
    const v = await open({}); await v.press('[data-h=plex]'); await v.until('document.querySelector("#win h1").textContent==="Plex"'); await v.press('[data-h=jellyfin]'); await v.until('document.querySelector("#win h1").textContent==="Jellyfin"'); v.end(); }),

  test('on the first visit Connect Jellyfin is there too, and goes on to the code', async () => {
    const state = {...example(), first: true, popular: Object.keys(example().shows).slice(0, 6), answers: {}, mine: [], want: [], day: {cards: [], rows: [], cur: 0, skipped: [], fresh: false}};
    Object.assign(state.plex, {configured: true, connected: false, code: '', problem: '', servers: []}); Object.assign(state.jellyfin, TALK);
    const h = await fake({state}), p = await br.page(h.url); await real(p); await p.until('!!document.querySelector("#first [data-h=connect]")', F); await nap(300);
    assert.deepEqual(await p.ev('[...document.querySelectorAll("#first .btn")].filter(b=>b.offsetParent).map(b=>b.textContent)', F), ['Connect Plex', 'Connect Jellyfin', 'Not now']);
    await p.click('#first [data-h=connect-jellyfin]', F); await p.until('!!document.querySelector("#first .code")', F); assert.equal(await p.ev('document.querySelector("#first .code").textContent', F), 'QK7QF');
    await nap(400); assert.equal(await p.ev('document.documentElement.scrollWidth>innerWidth', F), false); const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); }),

  (function () { for (const [width, height, light] of [[1440, 950, false], [390, 844, false], [1440, 950, true], [390, 844, true]]) test(`fits at ${width}x${height}${light ? ' in light' : ''}`, async () => {
    const v = await open({connected: true, checked: '2026-12-27T20:00:00Z', problem: 'jellyfin.problem.some', servers: [srv('jellyfin:8096'), srv('box:8096', 'blocked')]}, {on: {'jellyfin-start': () => ({})}}, {width, height, light, dark: !light});
    const at = async n => { assert.equal(await v.ev('innerWidth'), width); assert.deepEqual(await v.ev(`[...document.querySelectorAll('#win .btn')].filter(b=>b.scrollWidth>b.clientWidth+1).map(b=>b.textContent).concat(document.querySelector('#win').scrollWidth>document.querySelector('#win').clientWidth?['sideways']:[])`), [], n); assert.doesNotMatch(await v.ev(text), /\b(first|plex|jellyfin|import|act|state|app)\.(?!jellyfin:)[a-z_]+/, n); await v.p.shot(`build/shots/jellyfin-${n}-${width}${light ? '-light' : ''}.jpg`); };
    await at('on'); await v.press('[data-h=help][data-n="1"]'); await at('help'); await v.press('[data-h=back]'); await v.press('[data-h=disconnect]'); await v.until(shown('[data-h=connect]')); await at('off'); await v.press('[data-h=connect]'); await v.until(`${text}.includes("doesn't let")`); await at('blocked'); v.end(); }); })(),

  // The built addon, a pretend Jellyfin server, and a pretend way out through HolyArrs that lets through only what is allowed.
  test('the whole of it: allow the name, sign in with a code, and what was watched comes in', async () => {
    const box = await server(), out = await wayOut({to: {'jellyfin:8096': box.url}}), dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-jf-')), run = path.join(dir, 'run');
    fs.writeFileSync(run, `#!/bin/sh\nHTTP_PROXY='${out.url}' HTTPS_PROXY='${out.url}' NO_PROXY=127.0.0.1 HOLYARRS_PLUGIN_SETTING_JELLYFIN_URL='http://jellyfin:8096' exec '${build()}'\n`, {mode: 0o755});
    const h = await addon({plugin: run, limit: 1e6}), state = async (a = {do: 'state'}) => (await h.send(a)).state, words = s => s.jellyfin.servers.map(x => `${x.name} ${x.problem}`.trim()), until = async f => { for (const end = Date.now() + 9000; ; await nap(50)) { const s = await state(); if (f(s)) return s; if (Date.now() > end) throw new Error('never happened: ' + JSON.stringify(s.jellyfin)); } };
    try {
      let s = (await h.send({do: 'jellyfin-start'})).state; assert.equal(s.jellyfin.servers[0].code ?? '', ''); assert.deepEqual(words(s), ['jellyfin:8096 blocked']); assert.equal(box.requests.length, 0);
      out.allowed = ['jellyfin:8096']; s = (await h.send({do: 'jellyfin-start'})).state; assert.equal(s.jellyfin.servers[0].code, 'QK7QF'); assert.deepEqual(words(s), ['jellyfin:8096']); assert.equal(s.jellyfin.allow, 'jellyfin:8096');
      box.type(); s = (await h.send({do: 'jellyfin-check'})).state; assert.equal(s.jellyfin.connected, true); assert.equal(s.jellyfin.servers[0].code ?? '', '');
      s = await until(x => x.jellyfin.checked); assert.deepEqual([words(s), s.jellyfin.problem], [['jellyfin:8096'], '']);
      assert.deepEqual([s.shows[1404].seen, s.shows[1404].total, s.answers[1404].answer, s.shows[1972].seen > 70], [13, 13, 'loved', true]);
      assert.equal((await state({do: 'state', side: 'movie'})).answers.m603?.answer, 'loved'); // a favorite is loved
      box.close(); await h.send({do: 'jellyfin-now'}); s = await until(x => x.jellyfin.servers[0].problem); assert.deepEqual(words(s), ['jellyfin:8096 away']); assert.equal(s.shows[1404].seen, 13);
      assert.deepEqual(h.log().split('\n').filter(l => /jellyfin:8096|server-home|QK7QF|secret-/.test(l)), []); assert.deepEqual(h.leaks(), []);
    } finally { await h.close(); for (const x of [box, out]) x.close(); fs.rmSync(dir, {recursive: true, force: true}); } });
for (const t of queue) await t();
await br.close(); process.exit(bad ? 1 : 0);
