// The Plex window: what the owner has to do first, the code, several servers, checking, disconnecting, trouble, earlier ratings.
import {fake, example} from '../../tools/devhost/fake.mjs'; import {build, real as addon} from '../../tools/devhost/real.mjs'; import {plex as server, wayOut, certificate} from '../../tools/devhost/plex.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path';
const F = 'plugin-page-files', br = await launch(), old = example(), ids = Object.keys(old.shows); let bad = 0;
/** The pretend HolyArrs page has no viewport tag and no colour scheme, so without this a "phone" is 980 pixels wide and dark pages get a grey ground. */
const real = async (p, {width = 1440, height = 950, light} = {}) => { await p.send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: false}); await p.until('!!document.querySelector("iframe")'); await p.ev(`document.documentElement.style.colorScheme='${light ? 'light' : 'dark'}'`); };
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
/** Opens the page and the Plex window from a button, as My shows does. plex: what the state says about Plex. */
const open = async (plex = {}, o = {}, size = {}) => {
  const state = {...example(), ...o.state}; Object.assign(state.plex, {connected: false, checked: '0001-01-01T00:00:00Z'}, plex);
  const h = await fake({...o, state}), p = await br.page(h.url + (size.light ? '?theme=light' : ''), size); await real(p, size); await p.until('taste.tab()==="you"', F);
  const again = async () => { await p.ev('(()=>{let b=document.querySelector("#opener");if(!b){b=document.createElement("button");b.id="opener";document.body.append(b)}b.focus({preventScroll:true});taste.plexWindow()})()', F); await nap(380); }; await again();
  return {h, p, again, ev: e => p.ev(e, F), until: async (e, ms) => { await p.until(e, F, ms); await nap(380); }, press: async (q, n) => { await p.click('#win ' + q, F, n); await nap(380); }, did: what => h.actions.filter(a => a.do === what), end: () => { const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); }};
};
const text = 'document.querySelector("#win").innerText', shown = q => `!!document.querySelector('#win ${q}')`, buttons = '[...document.querySelectorAll("#win .btn")].map(b=>b.textContent)', code = 'document.querySelector("#win .code")?.textContent';

/** One server as the state lists it. */
const srv = (name, problem = '', o = {}) => ({name, allow: name, problem, checked: problem ? '' : '2026-12-27T20:00:00Z', ...o}), SECURE = '203-0-113-4.00112233445566778899aabbccddeeff.plex.direct:13400', LINE = [SECURE, ...[5, 9].map(n => `192-168-1-${n}.fedcba9876543210fedcba9876543210.plex.direct:32400`)].join(', ');
const rows = '[...document.querySelectorAll("#win .list li")].map(l=>l.innerText.split(/\\s*\\n\\s*/))', what = '[...document.querySelectorAll("#win [data-h=help]")].filter(b=>getComputedStyle(b).visibility==="visible").map(b=>+b.dataset.n)';
/** Presses a Copy button and gives [what was copied, what the button says, whether it and all others stayed where they were]. */
const copy = async (v, q) => {
  await v.ev(`{window.copied=null;document.addEventListener('copy',()=>{const e=document.activeElement;window.copied=e.value?.slice(e.selectionStart,e.selectionEnd)},{once:true,capture:true})}`);
  const where = 'JSON.stringify([...document.querySelectorAll("#win .btn,#win h1,#win p")].map(e=>{const r=e.getBoundingClientRect();return [r.x,r.y,r.width,r.height]}))', was = await v.ev(where); await v.p.click('#win ' + q, F);
  const says = `(e=>[...e.children].filter(c=>getComputedStyle(c).visibility==='visible').map(c=>c.textContent).join())(document.querySelector(${JSON.stringify('#win ' + q)}))`;
  return {text: await v.ev('window.copied'), says: await v.ev(says), still: await v.ev(where) === was, focus: await v.ev(`document.activeElement.matches(${JSON.stringify(q)})`), later: () => v.ev(says)};
};

await Promise.all([
  test('no server answers: no code, but what to do, with the real name to copy', async () => {
    let fixed = false; const v = await open({servers: [srv('tv.home:32400')]}, {on: {'plex-start': (a, h) => { if (fixed) { h.state.plex.code = 'K7QF'; h.state.plex.servers = [srv('tv.home:32400', '', {checked: ''})]; } else h.state.plex.servers = [srv('tv.home:32400', 'blocked')]; return {}; }}});
    await v.press('[data-h=connect]'); await v.until(`${text}.includes("doesn't let")`); const says = await v.ev(text); assert.match(says, /through to tv\.home:32400\.[^]*Choices[^]*Also allow your own server[^]*\ntv\.home:32400\n[^]*there already\? Then Plex isn't running/); assert.doesNotMatch(says, /plex:32400/); assert.equal(await v.ev(code), undefined);
    const c = await copy(v, '[data-copy]'); assert.deepEqual([c.text, c.says, c.still, c.focus], ['tv.home:32400', 'Copied', true, true]); await nap(1000); assert.equal(await c.later(), 'Copied'); await wait('the button says Copy again', async () => await c.later() === 'Copy');
    await v.press('[data-h=connect]'); await v.until(`${text}.includes('still')`); fixed = true; await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); assert.equal(v.did('plex-start').length, 3); v.end(); }),

  test('two servers in the way: each with its own name and reason', async () => {
    const v = await open({}, {on: {'plex-start': (a, h) => { h.state.plex.servers = [srv('192.168.1.5:32400', 'unusable'), srv('box:1', 'other'), srv('off:1', 'away')]; return {}; }}}); await v.press('[data-h=connect]'); await v.until('document.querySelectorAll("#win .send").length===3');
    assert.deepEqual(await v.ev('[...document.querySelectorAll("#win .send")].map(e=>[e.innerText.split(" can\'t")[0].split(", but")[0],!!e.querySelector("[data-copy]")])'), [['192.168.1.5:32400', false], ['Something answers at box:1', false], ['off:1', true]]); v.end(); }),

  test('the code and the link can be copied, and nothing moves', async () => {
    const v = await open({}, {on: {'plex-check': () => ({})}}); await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); assert.deepEqual(await v.ev('[...document.querySelectorAll("#win .btn")].map(b=>b.children[0]?.textContent??b.textContent)'), ['Copy link', 'Copy code', 'Back']);
    const l = await copy(v, '[data-copy^=https]'), c = await copy(v, '[data-copy=K7QF]'); assert.deepEqual([l.text, l.says, l.still, c.text, c.says, c.still], ['https://plex.tv/link', 'Copied', true, 'K7QF', 'Copied', true]); assert.equal(await v.ev('document.querySelectorAll("#win textarea").length'), 0); v.end(); }),

  test('on the first visit the same buttons copy too, and the same is said about a server in the way', async () => {
    let fixed = false; const state = {...example(), first: true, popular: ids.slice(0, 6), answers: {}, mine: [], want: []}; Object.assign(state.plex, {connected: false, checked: '', servers: []});
    const h = await fake({state, on: {'plex-check': () => ({}), 'plex-start': (a, x) => { x.state.plex.servers = [srv('tv.home:32400', fixed ? '' : 'blocked')]; if (fixed) x.state.plex.code = 'K7QF'; return {}; }}}), p = await br.page(h.url), last = "window.copied", press = async q => { await p.click('#first ' + q, F); await nap(400); }; await real(p); await p.until('!!document.querySelector("#first [data-h=connect]")', F); await nap(400);
    await p.ev("document.addEventListener('copy',()=>{const e=document.activeElement;window.copied=e.value.slice(e.selectionStart,e.selectionEnd)},true)", F); await press('[data-h=connect]'); await p.until('!!document.querySelector("#first [data-copy]")', F); await nap(380); await press('[data-copy]'); assert.equal(await p.ev(last, F), 'tv.home:32400'); assert.match(await p.ev('document.querySelector("#first").innerText', F), /Also allow your own server/);
    fixed = true; await press('[data-h=connect]'); await p.until('!!document.querySelector("#first .code")', F); await nap(380); await press('[data-copy^=https]'); assert.equal(await p.ev(last, F), 'https://plex.tv/link'); await press('[data-copy=K7QF]'); assert.equal(await p.ev(last, F), 'K7QF'); const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); }),

  test('a browser that copies nothing: the button claims nothing', async () => {
    const v = await open({}, {on: {'plex-check': () => ({})}}); await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); await v.ev('document.execCommand=()=>false'); const c = await copy(v, '[data-copy=K7QF]'); assert.equal(c.says, 'Copy code'); assert.match(await v.ev(text), /didn't copy it/); v.end(); }),

  test('several servers: each with its name and state, and what to do about one', async () => {
    const v = await open({connected: true, checked: '2026-12-27T20:00:00Z', problem: 'plex.problem.some', servers: [srv('plex:32400'), srv('box.example.com:13400', 'secure', {allow: SECURE}), srv('new:1', '', {checked: ''}), srv('off:1', 'away', {checked: '2026-12-26T20:00:00Z'})]}, {on: {'plex-now': (a, h) => { setTimeout(() => { Object.assign(h.state.plex, {checked: '2026-12-27T21:00:00Z', problem: ''}); h.state.plex.servers = h.state.plex.servers.map(s => srv(s.name)); }, 300); return {}; }}});
    assert.deepEqual((await v.ev(rows)).map(r => r.slice(0, 2)), [['plex:32400', 'Up to date'], ['box.example.com:13400', 'Needs one more name'], ['new:1', 'Not checked yet'], ['off:1', "Can't be reached"]]); assert.deepEqual(await v.ev(what), [1, 3]); assert.deepEqual((await v.ev(buttons)).slice(-3, -1), ['Check now', 'Disconnect']);
    await v.press('[data-h=help][data-n="3"]'); await v.until(`${text}.includes('off:1 can')`); assert.match(await v.ev(text), /Last checked/); await v.press('[data-h=back]');
    await v.press('[data-h=help][data-n="1"]'); await v.until(`${text}.includes("isn't sent in the clear")`); assert.match(await v.ev(text), /box\.example\.com:13400 is on the internet/); assert.ok((await v.ev(text)).includes(SECURE)); assert.equal((await copy(v, '[data-copy]')).text, SECURE);
    await v.press('[data-h=now]'); await v.until(`${text}.includes('Up to date')&&!!document.querySelector('#win .list')`); assert.deepEqual(await v.ev(what), []); v.end(); }),

  test('one server lost its sign-in: connect again is there', async () => { const v = await open({connected: true, problem: 'plex.problem.some', servers: [srv('plex:32400'), srv('box:1', 'signin')]}); assert.deepEqual((await v.ev(buttons)).slice(-3, -1), ['Connect again', 'Disconnect']); await v.press('[data-h=help][data-n="1"]'); await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); v.end(); }),

  // Nobody types an address: Plex names the servers, and HolyArrs has to let the program through.
  test('Plex names the servers: one line to copy, and the page goes on by itself', async () => {
    const done = h => { Object.assign(h.state.plex, {checked: '2026-12-27T21:00:00Z', problem: ''}); h.state.plex.servers = h.state.plex.servers.map(s => srv(s.name, '', {allow: ''})); };
    const v = await open({servers: []}, {on: {'plex-check': (a, h) => { Object.assign(h.state.plex, {code: '', connected: true, problem: 'plex.problem.blocked', allow: LINE, servers: [srv('Attic', 'blocked', {allow: ''}), srv('Living room', 'blocked', {allow: ''})]}); return {}; }}});
    await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); await v.until(shown('.paste'), 6000); const says = await v.ev(text);
    assert.match(says, /^One last step in HolyArrs\n[^]*Attic\s+Living room\s+In HolyArrs, open[^]*Choices[^]*Also allow your own server[^]*After that, Plex comes in by itself\./); assert.doesNotMatch(says, /http:|settings|Blocked|tv\.home/); assert.deepEqual(await v.ev(buttons + `.map(b=>b.replace('Copied',''))`), ['Copy', 'Try again', 'Back']);
    assert.ok(await v.ev(`(e=>e.scrollWidth>e.clientWidth&&e.offsetHeight<60)(document.querySelector('#win .paste b'))`), 'the line is one line, however long'); await v.ev(`getSelection().removeAllRanges()`); await v.p.click('#win .paste b', F); assert.equal(await v.ev('String(getSelection()).trim()'), LINE);
    const c = await copy(v, '[data-copy]'); assert.deepEqual([c.text, c.says, c.still], [' ' + LINE, 'Copied', true]);
    await v.press('[data-h=connect]'); await v.until(`${text}.includes('still')`, 16000); assert.deepEqual([v.did('plex-now').length, v.did('plex-start').length], [1, 1]);
    done(v.h); await v.until(`${text}.includes('Plex is connected')`, 6000); assert.deepEqual(await v.ev(rows), [['Attic', 'Up to date'], ['Living room', 'Up to date']]); v.end(); }),

  test('whoever left for HolyArrs before it was done finds the same step again, and can leave it', async () => {
    const v = await open({connected: true, problem: 'plex.problem.some', allow: LINE, servers: [srv('Attic', '', {allow: ''}), srv('Living room', 'blocked', {allow: ''}), srv('Shed', 'lost', {allow: ''})]});
    assert.ok(await v.ev(shown('.paste'))); assert.match(await v.ev(text), /can't find Shed at the addresses[^]*In this addon's settings, enter your Plex address[^]*On its Choices tab/); assert.equal(v.did('plex-start').length, 0);
    await v.press('[data-h=back]'); assert.deepEqual(await v.ev(what), [1, 2]); assert.ok(!await v.ev(shown('.paste'))); await v.press('[data-h=help][data-n="1"]'); assert.ok(await v.ev(shown('.paste'))); await nap(3500); assert.ok(await v.ev(shown('.paste')));
    v.h.state.plex.servers = [srv('Attic', '', {allow: ''}), srv('Living room', '', {allow: ''}), srv('Shed', 'lost', {allow: ''})]; v.h.state.plex.allow = ''; await v.until('!'+shown('.paste'), 6000); assert.match(await v.ev(text), /^Plex can't be read yet[^]*can't find Shed/); v.end(); }),

  test('the first visit goes on there too, also after a new start of the page', async () => {
    const state = {...example(), first: true, popular: ids.slice(0, 6), answers: {}, mine: [], want: []}; Object.assign(state.plex, {connected: true, checked: '', problem: 'plex.problem.blocked', allow: LINE, servers: [srv('Attic', 'blocked', {allow: ''})]});
    const h = await fake({state}), p = await br.page(h.url); await real(p); await p.until('!!document.querySelector("#first .paste")', F); assert.match(await p.ev('document.querySelector("#first").innerText', F), /One last step/);
    Object.assign(h.state.plex, {checked: '2026-12-27T21:00:00Z', problem: '', servers: [srv('Attic', '', {allow: ''})]}); await p.until('document.querySelectorAll("#first [data-p]").length===6', F, 8000); const e = p.errors; p.close(); h.close(); assert.deepEqual(e, []); }),

  test('an account without a server is told so', async () => { const v = await open({connected: true, problem: 'plex.problem.none', allow: '', servers: []}); assert.match(await v.ev(text), /This Plex account has no server\./); v.end(); }),

  test('the whole of it without an address: from the code to what was watched', async () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-named-')), HASH = '.00112233445566778899aabbccddeeff.plex.direct', tls = certificate(dir, ['*' + HASH]), way = (n, local) => ({protocol: 'https', uri: `https://${n + HASH}:32400`, local, relay: false, IPv6: false}), names = ['192-168-1-5', '203-0-113-9', '203-0-113-4', '10-0-0-2'].map(n => `${n + HASH}:32400`);
    const home = await server({tls, name: 'Living room', ways: [way('203-0-113-9'), way('192-168-1-5', true)], accounts: {ada: {movies: [{id: 603, ago: 2, rating: 10}]}}}), box = await server({tls, name: 'Attic', machine: 'machine-box', token: 'server-box', near: false, ways: [way('203-0-113-4'), {...way('198-51-100-9'), relay: true}, way('10-0-0-2', true)], library: [{id: 61511, seen: 2, ago: 5, perDay: 2}]}), tv = await server({box: false, also: [home, box], accounts: {ada: {}}});
    const out = await wayOut({to: {[names[0]]: home.url, [names[2]]: box.url}}), run = path.join(dir, 'run'); fs.writeFileSync(run, `#!/bin/sh\nHTTP_PROXY='${out.url}' HTTPS_PROXY='${out.url}' NO_PROXY=127.0.0.1 SSL_CERT_FILE='${tls.file}' TASTE_PLEXTV_BASE='${tv.url}' exec '${build()}'\n`, {mode: 0o755});
    const h = await addon({plugin: run, limit: 1e6, accounts: [{id: 1, name: 'lab'}, {id: 2, name: 'Ada', role: 'member'}]}), wait = async (f, who) => { for (const end = Date.now() + 9000; ; await nap(50)) { const {state: s} = await h.send({do: 'state'}, {who}); if (f(s)) return s; if (Date.now() > end) throw new Error('never happened: ' + JSON.stringify(s.plex)); } }, words = s => s.plex.servers.map(x => `${x.name} ${x.problem}`.trim());
    try {
      assert.equal((await h.send({do: 'state'}, {who: 'p2'})).state.plex.configured, false); let {state: s} = await h.send({do: 'plex-start'}); assert.equal(s.plex.code, 'K7QF'); assert.deepEqual(out.asked, []); tv.type();
      ({state: s} = await h.send({do: 'plex-check'})); assert.deepEqual(words(s), ['Attic blocked', 'Living room blocked']); assert.deepEqual(s.plex.allow.split(', '), [names[2], names[3], names[0], names[1]]);
      out.allowed = s.plex.allow.split(', '); await h.send({do: 'plex-now'}); s = await wait(x => x.plex.servers.every(y => y.checked && !y.problem)); assert.deepEqual(words(s), ['Attic', 'Living room']); assert.deepEqual([s.shows[1404].seen, s.shows[61511].seen], [13, 2]);
      const at2 = {who: 'p2'}; ({state: s} = await h.send({do: 'plex-start'}, at2)); assert.equal(s.plex.configured, true); tv.type('ada', s.plex.code); await h.send({do: 'plex-check'}, at2); s = await wait(x => x.plex.checked, 'p2'); assert.deepEqual([words(s), s.plex.allow, s.plex.problem], [['Living room'], '', '']); assert.equal((await h.send({do: 'state', side: 'movie'}, at2)).state.answers.m603?.answer, 'loved');
      box.close(); await h.send({do: 'plex-now'}); s = await wait(x => x.plex.servers[0].problem); assert.deepEqual(words(s), ['Attic away', 'Living room']); assert.equal(s.shows[61511].seen, 2);
      assert.deepEqual([home, box].flatMap(x => x.requests.filter(r => r.path === '/identity' && r.key)), []); assert.deepEqual(h.log().split('\n').filter(l => /plex\.direct|server-|account-|Attic|Living|K7QF/.test(l)), []); assert.deepEqual(h.leaks(), []);
    } finally { await h.close(); for (const x of [home, tv, out]) x.close(); fs.rmSync(dir, {recursive: true}); } }),

  // The built addon, a pretend plex.tv with two servers, and a pretend way out through HolyArrs that lets through only what is allowed.
  test('the whole of it: allow, sign in, and two servers become one list', async () => {
    const box = await server({machine: 'machine-box', token: 'server-box', library: [{id: 1404, have: [1], seen: 4, ago: 2, perDay: 2, rating: 4}, {id: 61511, seen: 2, ago: 5, perDay: 2}]}), far = await server({machine: 'machine-far', token: 'server-far', near: false, ways: [{protocol: 'https', uri: 'https://' + SECURE, local: false, relay: false}]}), home = await server({also: [box, far]});
    const out = await wayOut({to: {'tv.home:32400': home.url, 'box.home:32401': box.url, 'far.example.com:13400': far.url}}), dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-plex-')), run = path.join(dir, 'run');
    fs.writeFileSync(run, `#!/bin/sh\nHTTP_PROXY='${out.url}' HTTPS_PROXY='${out.url}' NO_PROXY=127.0.0.1 TASTE_PLEXTV_BASE='${home.url}' HOLYARRS_PLUGIN_SETTING_PLEX_URL='http://tv.home:32400, box.home:32401 http://far.example.com:13400' exec '${build()}'\n`, {mode: 0o755});
    const h = await addon({plugin: run, limit: 1e6}), state = async () => (await h.send({do: 'state'})).state, words = s => s.plex.servers.map(x => `${x.name} ${x.problem}`.trim()), wait = async f => { for (const end = Date.now() + 9000; ; await nap(50)) { const s = await state(); if (f(s)) return s; if (Date.now() > end) throw new Error('never happened: ' + words(s)); } };
    try {
      let {state: s} = await h.send({do: 'plex-start'}); assert.equal(s.plex.code, ''); assert.deepEqual(words(s), ['tv.home:32400 blocked', 'box.home:32401 blocked', 'far.example.com:13400 blocked']); assert.equal(home.requests.length, 0);
      out.allowed = ['tv.home:32400', 'far.example.com:13400']; ({state: s} = await h.send({do: 'plex-start'})); assert.equal(s.plex.code, 'K7QF'); assert.deepEqual(words(s), ['tv.home:32400', 'box.home:32401 blocked', 'far.example.com:13400']);
      home.type(); ({state: s} = await h.send({do: 'plex-check'})); assert.equal(s.plex.connected, true); assert.equal(s.plex.servers[2].allow, SECURE); s = await wait(x => x.plex.checked); assert.deepEqual(words(s), ['tv.home:32400', 'box.home:32401 blocked', 'far.example.com:13400 secure']);
      assert.equal(s.plex.problem, 'plex.problem.some'); assert.deepEqual([s.shows[1404].seen, s.shows[1404].total, s.answers[1404].answer, s.shows[61511].seen], [13, 13, 'loved', 0]);
      out.allowed = ['tv.home:32400', 'box.home:32401', 'far.example.com:13400']; await h.send({do: 'plex-now'}); s = await wait(x => !x.plex.servers[1].problem); assert.equal(s.shows[61511].seen, 2); assert.equal(s.shows[1404].seen, 13); assert.equal(s.answers[1404].answer, 'disliked'); // the newest rating
      out.allowed = ['far.example.com:13400', 'box.home:32401']; await h.send({do: 'plex-now'}); s = await wait(x => x.plex.servers[0].problem); assert.equal(s.plex.servers[0].problem, 'away'); assert.equal(s.shows[1404].seen, 13); assert.ok(s.shows[1972].seen > 70);
      assert.deepEqual([...new Set(far.requests.map(r => `${r.path} ${r.key}`.trim()))], ['/identity']); assert.deepEqual(h.log().split('\n').filter(l => /tv\.home|box\.home|example\.com|plex\.direct|server-|account-|K7QF/.test(l)), []); assert.deepEqual(h.leaks(), []);
    } finally { await h.close(); for (const x of [box, far, home, out]) x.close(); fs.rmSync(dir, {recursive: true}); } }),

  test("for someone who isn't the owner there is no setup step: it says whom to ask", async () => {
    const setup = /Also allow|Choices|settings|HolyArrs/, ask = o => open(o.plex, {who: 'p2', ...o});
    let v = await ask({plex: {configured: false}}); await v.press('[data-h=connect]'); await v.until(`${text}.includes('set up here yet')`); assert.match(await v.ev(text), /Ask the owner of this server/); assert.doesNotMatch(await v.ev(text), setup); assert.equal(await v.ev(shown('ol')), false); assert.equal(v.did('plex-start').length, 0); v.end();
    v = await ask({plex: {}, on: {'plex-start': (a, h) => { h.state.plex.servers = [srv('tv.home:32400', 'ask', {allow: ''}), srv('box:1', 'away', {allow: ''})]; return {}; }}}); await v.press('[data-h=connect]'); await v.until('document.querySelectorAll("#win .send").length===2'); let says = await v.ev(text);
    assert.match(says, /tv\.home:32400 can't be read yet\. Ask the owner/); assert.match(says, /box:1 can't be reached right now/); assert.doesNotMatch(says, setup); assert.equal(await v.ev(shown('[data-copy]')), false); v.end();
    v = await ask({plex: {connected: true, problem: 'plex.problem.no_access', servers: []}}); says = await v.ev(text); assert.match(says, /no access to Plex here\. Ask the owner/); assert.doesNotMatch(says, setup); assert.deepEqual((await v.ev(buttons)).slice(-3, -1), ['Check now', 'Disconnect']); v.end(); }),

  test('connects without a reload, asks every 3 seconds, and leaves the picks alone', async () => {
    let n = 0; const times = [], v = await open({}, {on: {'plex-check': (a, h) => { times.push(Date.now()); if (++n === 2) { Object.assign(h.state.plex, {code: '', connected: true, checked: ''}); h.state.day.fresh = true; } return {}; }}});
    await v.ev('window.same=1'); const top = await v.ev('JSON.stringify([taste.state.day.cards,taste.state.day.cur])'); await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); await v.until(shown('[data-h=now]'), 9000);
    assert.ok(Math.abs(times[1] - times[0] - 3000) < 400, String(times[1] - times[0])); assert.equal(await v.ev('window.same'), 1); assert.match(await v.ev(text), /Plex is connected/);
    await nap(3400); assert.equal(n, 2); assert.equal(await v.ev('taste.state.day.fresh'), true); assert.equal(v.did('new-picks').length, 0); assert.equal(await v.ev('JSON.stringify([taste.state.day.cards,taste.state.day.cur])'), top); v.end(); }),

  test('closing the window stops the checking and gives the focus back', async () => {
    const v = await open({}, {on: {'plex-check': () => ({})}}); await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); await v.p.key('Escape'); await nap(100); assert.equal(await v.ev('document.querySelector("#win").open'), false); assert.equal(await v.ev('document.activeElement.id'), 'opener');
    await nap(3400); assert.equal(v.did('plex-check').length, 0); await v.again(); await v.until(`${code}==='K7QF'`); assert.equal(v.did('plex-start').length, 1); v.end(); }),

  test('closing while the code is on its way keeps the window closed', async () => {
    const v = await open({}, {on: {'plex-start': async (a, h) => { await nap(900); h.state.plex.code = 'K7QF'; return {}; }}}); await v.press('[data-h=connect]'); await v.p.key('Escape'); await nap(1000); assert.equal(await v.ev('document.querySelector("#win").open'), false); v.end(); }),

  test('a code that ran out: it stops and offers a new one', async () => {
    const v = await open({}, {on: {'plex-check': (a, h) => { h.state.plex.code = ''; return {}; }}}); await v.press('[data-h=connect]'); await v.until(`${text}.includes('ran out')`); await nap(3400); assert.equal(v.did('plex-check').length, 1); await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); assert.equal(v.did('plex-start').length, 2); v.end(); }),

  test('an expired sign-in: connect again, and the old connection is not taken for the new one', async () => {
    const v = await open({connected: true, problem: 'plex.problem.signin'}, {on: {'plex-check': (a, h) => { h.state.plex.code = ''; return {}; }}}); assert.match(await v.ev(text), /no longer accepts/); assert.deepEqual((await v.ev(buttons)).slice(-3, -1), ['Connect again', 'Disconnect']);
    await v.press('[data-h=connect]'); await v.until(`${text}.includes('ran out')`); v.end(); }),

  // The program keeps the sign-in as soon as the code was typed, and then finds out that the account can't use the server.
  ...['plex.problem.address', 'plex.problem.signin'].map(problem => test(`the code was typed, but the account can't use the server (${problem}): says what is wrong, once, not that the code ran out`, async () => {
    const v = await open({}, {on: {'plex-check': (a, h) => { Object.assign(h.state.plex, {code: '', connected: true, problem}); return {}; }}}), says = `taste.t('${problem}')`; await v.press('[data-h=connect]'); await v.until(`${text}.includes(${says})`);
    assert.doesNotMatch(await v.ev(text), /ran out/); assert.equal(await v.ev(`${text}.split(${says}).length`), 2); assert.equal(await v.ev(shown('[data-h=disconnect]')), true); v.end(); })),

  test('an expired sign-in, and the new account can\'t use the server: says that', async () => {
    const v = await open({connected: true, problem: 'plex.problem.signin'}, {on: {'plex-check': (a, h) => { Object.assign(h.state.plex, {code: '', problem: 'plex.problem.address'}); return {}; }}}); await v.press('[data-h=connect]'); await v.until(`${text}.includes(taste.t('plex.problem.address'))`); assert.doesNotMatch(await v.ev(text), /ran out/); v.end(); }),

  test('no code to be had: says why', async () => { const v = await open({}, {on: {'plex-start': () => ({ok: false, say: 'plex.tv does not answer'})}}); await v.press('[data-h=connect]'); await v.until(`${text}.includes('plex.tv does not answer')`); assert.equal(await v.ev(shown('[data-h=connect]')), true); v.end(); }),

  test('Check now says when it is done; Disconnect keeps the answers', async () => {
    const v = await open({connected: true, unmatched: 2, checked: '2026-12-27T20:00:00Z'}, {on: {'plex-now': (a, h) => { setTimeout(() => { h.state.plex.checked = '2026-12-27T21:00:00Z'; }, 500); return {}; }}}); assert.match(await v.ev(text), /2 titles/);
    await v.press('[data-h=now]'); assert.match(await v.ev(text), /Checking/); await v.until(`${text}.includes('Up to date')`); assert.equal(v.did('plex-now').length, 1); const kept = await v.ev('JSON.stringify(taste.state.answers)');
    await v.press('[data-h=disconnect]'); await v.until(shown('[data-h=connect]')); assert.match(await v.ev(text), /answers stay/); assert.equal(await v.ev('JSON.stringify(taste.state.answers)'), kept); v.end(); }),

  test('a check that finds Plex away moves nothing in the window', async () => {
    const v = await open({connected: true, checked: '2026-12-27T20:00:00Z', servers: [srv('plex:32400')]}, {on: {'plex-now': (a, h) => { setTimeout(() => { h.state.plex.problem = 'plex.problem.away'; h.state.plex.servers = [srv('plex:32400', 'away')]; }, 300); return {}; }}}), where = 'JSON.stringify([...document.querySelectorAll("#win h1,#win dl,#win li,#win li b,#win .btn")].map(e=>{const r=e.getBoundingClientRect();return [r.x,r.y,r.width,r.height]}))', before = await v.ev(where);
    await v.press('[data-h=now]'); await v.until(`${text}.includes("can't be reached")`); assert.equal(await v.ev(where), before); assert.deepEqual(await v.ev(what), [0]); v.end(); }),

  test('Plex is away: says so and keeps working', async () => { const v = await open({connected: true, problem: 'plex.problem.away'}); assert.match(await v.ev(text), /can't be reached/); assert.deepEqual((await v.ev(buttons)).slice(-3, -1), ['Check now', 'Disconnect']); await v.press('[data-h=disconnect]'); await v.until(`${text}.includes('Disconnected. Your answers stay.')`); v.end(); }),

  test('earlier ratings from the window', async () => {
    const id = ids.find(i => !old.answers[i]), v = await open({connected: true}, {state: {import: {rated: 1, skipped: 0, items: [{id, name: '<i>Odd</i>', answer: 'loved'}], left: []}}}); await v.press('[data-h=look]'); assert.deepEqual(await v.ev('[...document.querySelectorAll("#win li")].map(l=>l.innerText.split(/\\s*\\n\\s*/))'), [['<i>Odd</i>', 'You loved it']]);
    assert.equal(v.h.actions.length, 0); await v.press('[data-h=add]'); await v.until(`taste.state.answers['${id}']?.answer==='loved'&&${text}.includes('Added')`); assert.equal(await v.ev(shown('[data-h=look]')), false); v.end(); }),

  ...[[1440, 950, false], [390, 844, false], [1440, 950, true], [390, 844, true]].map(([width, height, light]) => test(`fits at ${width}x${height}${light ? ' in light' : ''}`, async () => {
    const items = ids.slice(0, 40).map((id, i) => ({id, name: old.shows[id].name, answer: ['loved', 'liked', 'disliked', 'not_for_me'][i % 4]}));
    const v = await open({connected: true, checked: '2026-12-27T20:00:00Z', servers: [srv('plex:32400'), srv('box.example.com:13400', 'secure', {allow: SECURE})]}, {state: {import: {rated: 30, skipped: 10, items, left: ['A lost one']}}, on: {'plex-check': () => ({}), 'plex-start': (a, h) => { if (!h.stuck) h.state.plex.code = 'K7QF'; return {}; }}}, {width, height, light, dark: !light});
    const at = async n => { assert.equal(await v.ev('innerWidth'), width); assert.deepEqual(await v.ev(`[...document.querySelectorAll('#win .btn')].filter(b=>b.scrollWidth>b.clientWidth+1).map(b=>b.textContent).concat(document.querySelector('#win').scrollWidth>document.querySelector('#win').clientWidth?['sideways']:[])`), [], n); assert.doesNotMatch(await v.ev(text), /\b(first|plex|import|act|state|app)\.(?!tv|direct)[a-z_]+/, n); await v.p.shot(`build/shots/plex-${n}-${width}${light ? '-light' : ''}.jpg`); };
    await at('on'); await v.press('[data-h=help][data-n="1"]'); await at('help'); await v.press('[data-h=back]'); await v.press('[data-h=look]'); await at('earlier'); await v.press('[data-h=later]'); await v.press('[data-h=disconnect]'); await v.until(shown('[data-h=connect]')); await at('off'); await v.press('[data-h=connect]'); await v.until(`${code}==='K7QF'`); await at('code');
    const set = {connected: true, code: '', problem: 'plex.problem.some', allow: LINE, servers: [srv('Living room', 'blocked', {allow: ''}), srv('Attic', 'lost', {allow: ''})]}, off = {connected: false, problem: '', allow: ''}; await v.press('[data-h=back]'); Object.assign(v.h.state.plex, set); await v.ev('taste.send({do:"state"})'); await v.again(); await v.until(shown('.paste')); await at('setup');
    Object.assign(v.h.state.plex, off); await v.ev('taste.send({do:"state"})'); await v.press('[data-h=back]'); v.h.state.plex.servers = [srv('plex:32400', 'blocked'), srv('box.example.com:13400', 'unusable')]; v.h.stuck = true; await v.press('[data-h=connect]'); await v.until('document.querySelectorAll("#win .send").length===2'); await at('blocked'); v.end(); })),
]);
await br.close(); process.exit(bad ? 1 : 0);
