// Who is looking, with the built addon behind the page: who is recognised, who is asked, and that nobody ever gets someone else's page.
import {real} from '../../tools/devhost/real.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict'; import fs from 'node:fs'; import path from 'node:path';
process.setMaxListeners(40);
const F = 'plugin-page-files', br = await launch(), hosts = [], pages = []; let bad = 0;
let free = 8; const queue = []; // eight at a time: more pages at once only wait for each other, and miss the moment to open anew
const test = async (name, f) => { if (!free) await new Promise(r => queue.push(r)); else free--; try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } finally { if (queue.length) queue.shift()(); else free++; } };

const OLGA = {id: 1, name: 'Olga'}, ADA = {id: 7, name: 'Ada'}, CY = {id: 9, name: 'Cy'}, EVE = {id: 12, name: 'Eve'}, ALL = [OLGA, ADA, CY, EVE], SIZE = {width: 1200, height: 800};
const start = async (o = {}) => { const h = await real({accounts: ALL, limit: 1e6, ...o}); hosts.push(h); return h; };
const LIST = `taste.tab()==='gate'&&!!document.querySelector('#gate button')`, IN = `taste.tab()&&taste.tab()!=='gate'&&!!taste.state`, COVER = `!!document.querySelector('dialog[open] .btn.main')&&!document.querySelector('#win[open]')`;
/** Opens the page as one account. browser: its languages. */
const open = async (h, who, o = {}) => {
  const p = await br.page('about:blank', {...SIZE, ...o}); pages.push(p); if (o.browser) await p.send('Emulation.setUserAgentOverride', {userAgent: 'test', acceptLanguage: o.browser});
  p.on = js => p.ev(js, F); p.has = (js, ms) => p.until(js, F, ms); p.who = () => p.on('taste.who+"/"+taste.state?.who'); p.names = () => p.on(`[...document.querySelectorAll('#gate [data-who]')].map(b=>b.textContent)`); p.bar = () => p.on(`document.querySelector('#who').hidden?'':document.querySelector('#who').innerText.replace(/\\s+/g,' ').trim()`);
  p.tap = async name => { await p.has(LIST); await p.on(`[...document.querySelectorAll('#gate [data-who]')].find(b=>b.textContent===${JSON.stringify(name)}).dataset.here=1`); await p.click('#gate [data-here]', F); await p.has(IN); };
  p.at = () => p.frames().filter(u => u.includes(F)).pop()?.split('/').find(x => x.startsWith('hms_'));
  p.start = async () => { await p.goto(who ? h.as(who.id) : h.url); }; if (!o.later) await p.start(); return p;
};
/** Lets the page open itself anew, as another language does. HolyArrs only does it right after a click, so this clicks where nothing is. */
const away = async p => { await p.mouse(300, 75); await p.on('(taste.renew(),0)'); };
/** Waits until the page has another address than before, and knows who it is or asks. */
const anew = (p, was) => wait('the page opens itself anew', async () => p.at() && p.at() !== was && await p.on(`!!((${IN})||(${LIST}))`).catch(() => false));

await Promise.all([
  test('the owner, and whoever is alone on all of their requests, is recognised without a question', async () => {
    const BEN = {id: 4, name: 'Ben', role: 'admin', asks: ['m603', '1396']}, h = await start({accounts: [CY, {...ADA, asks: ['1396', 'm78']}, OLGA, BEN, {id: 20, name: 'Dee', asks: ['m218']}, {id: 21, name: 'Fay', asks: ['m218']}]});
    for (const [who, is] of [[OLGA, 'owner'], [BEN, 'p4'], [ADA, 'p7']]) { h.bridged.length = 0; const p = await open(h, who); await p.has(IN); assert.equal(await p.who(), `${is}/${is}`); assert.equal(await p.bar(), ''); if (is === 'owner') assert.equal(h.bridged.length, 1, 'the owner costs one question'); }
    const p = await open(h, {id: 20}); await p.has(LIST); assert.deepEqual(await p.names(), ['Ada', 'Ben', 'Cy', 'Dee', 'Fay'], 'two are on the same request'); assert.equal(await p.on('taste.who'), ''); }),

  test('a member without requests taps their name, sees it, and can go back to the list', async () => {
    const h = await start(), p = await open(h, CY); await p.has(LIST); assert.deepEqual(await p.names(), ['Ada', 'Cy', 'Eve'], 'without the owner'); assert.match(await p.on('document.body.innerText'), /Who are you\?[^]*Eve\s+Not in the list\? Open this page again in a minute\./); assert.equal(await p.on('document.querySelector("#tabs").hidden'), true);
    await p.tap('Eve'); assert.equal(await p.who(), 'p12/p12'); assert.equal(await p.bar(), 'Eve Not you?'); await p.shot('build/shots/who-bar.jpg');
    const was = p.at(); await p.click('#who button', F); await anew(p, was); assert.deepEqual(await p.names(), ['Eve', 'Ada', 'Cy'], 'the last one first'); await p.tap('Cy'); assert.equal(await p.who(), 'p9/p9');
    const q = await open(h, CY, {width: 900}); await q.has(LIST); assert.equal((await q.names())[0], 'Cy', 'the width of the window makes no other browser'); }),

  test('with one other account nobody is asked, until there are two. The name at the top says whose page it is', async () => {
    const h = await start({accounts: [OLGA, CY]}), p = await open(h, CY); await p.has(IN); assert.equal(await p.who(), 'p9/p9'); assert.equal(await p.bar(), 'Cy Not you?');
    h.accounts.push(EVE); const q = await open(h, EVE); await q.has(LIST); assert.deepEqual(await q.names(), ['Cy', 'Eve']); }),
  test('the owner is not taken for the only other account, and if it ever happens, "Not you?" leads to the own page', async () => {
    let left = 2; const h = await start({accounts: [OLGA, CY], people: {p9: 'spies'}, bridge: (m, q) => q.endsWith('/plugin-hooks/pages') && left-- > 0 ? {status: 403, body: null} : undefined}), p = await open(h, null); await p.has(IN); assert.equal(await p.who(), 'owner/owner', 'two questions failed'); assert.equal(await p.bar(), '');
    left = 3; const q = await open(h, null), was = q.at(); await q.has(IN); assert.equal(await q.bar(), 'Cy Not you?', 'three failed'); left = 0; await q.click('#who button', F); await anew(q, was ?? q.at()); await q.has(IN); assert.equal(await q.who(), 'owner/owner'); assert.equal(await q.bar(), ''); assert.deepEqual(h.actions, []); }),
  test('the names come late: those from before are there, and the only one is asked, because somebody may be missing', async () => {
    const h = await start({accounts: [OLGA, CY]}), p = await open(h, CY); await p.has(IN); h.accounts.push(EVE); h.slow = 2600; const q = await open(h, EVE); await q.has(LIST); assert.deepEqual(await q.names(), ['Cy']); assert.match(await q.on('document.querySelector("#gate").innerText'), /Not in the list\?/);
    h.slow = 0; await q.start(); await q.has(LIST); assert.deepEqual(await q.names(), ['Cy', 'Eve']); }),

  test('it opens itself anew as the same person at the same place, also as two at once', async () => {
    const h = await start({people: {p9: 'spies', p12: 'space'}}), a = await open(h, CY), b = await open(h, EVE, {width: 1000}); await a.tap('Cy'); await b.tap('Eve');
    await a.has(`!!document.querySelector('#you .rail')`); await a.on('scrollTo(0,140)'); await b.click('[data-tab=mine]', F); await nap(700); const was = [a.at(), b.at()];
    await Promise.all([away(a), away(b)]); await Promise.all([anew(a, was[0]), anew(b, was[1])]);
    assert.deepEqual([await a.who(), await b.who(), await a.bar(), await b.bar()], ['p9/p9', 'p12/p12', 'Cy Not you?', 'Eve Not you?']); assert.deepEqual([await a.on('taste.tab()'), await a.on('Math.round(scrollY)'), await b.on('taste.tab()')], ['you', 140, 'mine']); assert.equal(h.actions.length, 0); }),

  test('two that look exactly the same open themselves anew at once: both are asked', async () => {
    const h = await start({people: {p9: 'spies', p12: 'space'}}), a = await open(h, CY), b = await open(h, EVE); await a.tap('Cy'); await b.tap('Eve'); assert.equal(await a.on('taste.told()'), await b.on('taste.told()'));
    const was = [a.at(), b.at()], {file} = h; let told = 0; // no new page before both have said that theirs opens anew, or it is one after the other
    h.file = async f => { if (f === 'index.html') await wait('both have told', () => told === 2); const r = await file(f); if (f.startsWith('a/') && Buffer.from(f.split('/')[2], 'base64url').includes('"again":true')) told++; return r; }; await Promise.all([away(a), away(b)]); await Promise.all([anew(a, was[0]), anew(b, was[1])]); assert.deepEqual([await a.on(LIST), await b.on(LIST)], [true, true]); assert.deepEqual([await a.on('taste.state'), await b.on('taste.state')], [null, null]); }),

  test('on a phone whose address bar comes and goes meanwhile, it is still the same person; in another width they are asked', async () => {
    const h = await start({people: {p9: 'spies'}}), size = {screenWidth: 390, screenHeight: 844, deviceScaleFactor: 1, mobile: true}, p = await open(h, CY, {width: 390, height: 844}), set = (width, height) => p.send('Emulation.setDeviceMetricsOverride', {...size, width, height});
    await set(390, 700); await p.tap('Cy'); await p.click('#who b', F); let was = p.at(); const {file} = h; h.file = async f => { if (f === 'index.html') await set(390, 780); return file(f); };
    await away(p); await anew(p, was); assert.equal(await p.who(), 'p9/p9'); assert.equal(await p.on('innerHeight'), 780 - 48);
    h.file = async f => { if (f === 'index.html') await set(600, 780); return file(f); }; was = p.at(); await away(p); await anew(p, was); assert.equal(await p.on(LIST), true); }),

  // Two people, one computer, the same browser. A's page opens itself anew, and B opens the page in that moment.
  ...['before', 'after'].map(order => test(`someone opens the page in the same browser meanwhile, and it is served ${order} the new one: both are asked`, async () => {
    let held = null, go; const h = await start({people: {p9: 'spies'}, bridge: async (m, q, body, as) => { if (q.includes('mine=1') && as === '9') await held; }}), a = await open(h, CY), b = await open(h, EVE, {later: true});
    await a.tap('Cy'); await a.click('#who b', F); const was = a.at(), {file} = h; let first = true, served; const both = new Promise(r => { served = r; });
    held = new Promise(r => { go = r; }); let n = 0; // A's new page has to wait: for its file, or before it can say whose it is
    h.file = async f => { if (f !== 'index.html') return file(f); if (order === 'before' && first) { first = false; await both; } const r = await file(f); if (++n === (order === 'before' ? 1 : 2)) served(); return r; };
    await away(a); await wait('the page of A is on its way', () => order === 'before' ? !first : n); await b.start(); await both; await nap(100); go();
    await Promise.all([a.has(LIST), b.has(LIST)]); assert.deepEqual([await a.on('taste.who'), await b.on('taste.who')], ['', '']); assert.match(await a.on('document.querySelector("#gate").innerText'), /same moment/); assert.equal(await a.on('taste.state'), null); assert.equal(await b.on('taste.state'), null, 'B saw something of A'); })),
  ...['before', 'after'].map(order => test(`the same, but that tab has been to more pages (${order}): only that one is asked`, async () => {
    const h = await start({people: {p9: 'spies'}}), a = await open(h, CY), b = await open(h, EVE); await b.has(LIST); await b.ev(`for(let i=0;i<6;i++)history.pushState({p:'home'},'')`); await a.tap('Cy'); await a.click('#who b', F); const was = a.at(), {file} = h; let first = true, served; const other = new Promise(r => { served = r; });
    if (order === 'before') h.file = async f => { if (f !== 'index.html') return file(f); if (first) { first = false; await other; return file(f); } const r = await file(f); served(); return r; };
    await away(a); if (order === 'after') await nap(60); else await wait('the page of A is on its way', () => !first); await b.start(); await anew(a, was); assert.equal(await a.who(), 'p9/p9'); await b.has(LIST); assert.equal(await b.on('taste.who'), ''); })),

  test('a key is of no use to anyone once the page it was meant for is there, and the name stays at the top', async () => {
    const h = await start({people: {p9: 'spies'}}), a = await open(h, CY), b = await open(h, EVE, {later: true}), top = () => a.on(`document.querySelector('#you h1').getBoundingClientRect().top`); await a.tap('Cy'); await a.has(`!!document.querySelector('#you h1')`);
    assert.equal(await a.on(`taste.bridge('POST','/api/v1/asks',{kind:'movie',id:'tmdb:603'}).then(r=>r.status)`), 201); const was = [a.at(), await top()]; await away(a); await anew(a, was[0]); await nap(300); h.bridged.length = 0;
    assert.deepEqual([await a.who(), await a.bar(), await top()], ['p9/p9', 'Cy Not you?', was[1]]); await b.start(); await b.has(`(${LIST})||(${IN})`); assert.equal(await b.on('taste.who'), '', 'Eve got the page of Cy'); }),
  ...['noteBox', 'mineWindow'].map(what => test(`a note that got lost is saved by Carry on, as soon as the addon is back (${what})`, async () => {
    const h = await start({people: 'spies'}), p = await open(h, null), {file} = h, UP = `!!document.querySelector('dialog:not(#win)[open] .btn.main')`, press = () => p.click('dialog:not(#win)[open] .btn.main', F); let gone = false; h.file = async f => gone ? {status: 404, body: ''} : file(f); await p.has(IN); await nap(700);
    const id = await p.on('taste.state.mine[0]'), was = p.at(); if (what === 'mineWindow') await p.click('[data-tab=mine]', F); await p.on(`taste.${what}('${id}')`); await p.click('#why', F); await p.type('It took me a while'); gone = true; if (what === 'mineWindow') await p.key('Escape'); else await p.click('#win [type=submit]', F);
    await p.has(UP); await press(); await nap(100); await p.has('!taste.busy'); await nap(100); assert.deepEqual([p.at() === was, await p.on(UP)], [true, true], 'it left although the note was not saved'); gone = false; await press(); await anew(p, was); assert.equal(await p.on(`taste.state.answers['${id}'].note`), 'It took me a while'); assert.equal(h.actions.filter(a => a.do === 'note').length, 1); })),
  test('Carry on goes on as the same person too, also in the middle of a first visit; "Not you?" never does', async () => {
    const h = await start(), p = await open(h, CY); await p.tap('Cy'); assert.equal(await p.on('taste.tab()'), 'first'); let was = p.at(); await p.on(`taste.carryOn('')`); await p.click('dialog[open] .btn.main', F); await anew(p, was); assert.equal(await p.who(), 'p9/p9');
    was = p.at(); await p.click('#who button', F); await anew(p, was); assert.equal(await p.on(LIST), true); }),
  test('HolyArrs opens no page when the click was too long ago: then Carry on is offered, and leads to the same person', async () => {
    const h = await start({people: {p9: 'spies'}}), p = await open(h, CY); await p.tap('Cy'); const was = p.at();
    await p.ev(`window.no=0;Object.defineProperty(navigator,'userActivation',{configurable:true,get:()=>{no++;return {isActive:false}}})`); await away(p); await p.until('no>0'); await p.has(COVER); assert.equal(p.at(), was); await p.ev('delete navigator.userActivation');
    await p.click('dialog[open] .btn.main', F); await anew(p, was); assert.equal(await p.who(), 'p9/p9'); }),

  test('back from another page of HolyArrs the last name comes first, and one tap leads to the same place', async () => {
    const h = await start({people: {p12: 'spies'}}), p = await open(h, EVE); await p.tap('Eve'); await p.click('[data-tab=mine]', F); await wait('the place is saved', () => h.state.place.tab === 'mine'); await p.on(`document.addEventListener('click',e=>{e.stopPropagation();taste.open('/title/show/1396')},{capture:true,once:true})`); await p.mouse(300, 75); await p.until(`opened.at(-1)==='/title/show/1396'`); await nap(200); await p.back(); await nap(200);
    await p.has(LIST); assert.deepEqual(await p.names(), ['Eve', 'Ada', 'Cy']); await p.tap('Eve'); assert.equal(await p.on('taste.tab()'), 'mine'); assert.equal(await p.who(), 'p12/p12'); }),

  test('HolyArrs says nothing about who it is: Carry on, and never a guess', async () => {
    let say = {status: 403, body: null}; const h = await start({bridge: () => say}), p = await open(h, CY); await p.has(COVER); assert.match(await p.on('document.body.innerText'), /That didn't work/); assert.equal(await p.on('taste.who'), ''); assert.equal(await p.on('taste.state'), null);
    say = undefined; await p.click('dialog[open] .btn.main', F); await nap(200); await p.tap('Cy'); assert.equal(await p.who(), 'p9/p9'); }),
  test('too many calls open: asked again up to three times. Too often: not before the minute is over', async () => {
    let left = 3, n = 0, error = 'this plugin has too many calls open; try again when one ends'; const h = await start({bridge: () => { n++; return left-- > 0 ? {status: 429, body: {error}} : undefined; }}), p = await open(h, null); await p.has(IN); assert.equal(await p.who(), 'owner/owner'); assert.equal(n, 4);
    const [q, r] = [await open(h, null, {later: true}), await open(h, null, {later: true})]; left = 9; n = 0; await q.start(); await q.has(COVER); assert.equal(n, 4); left = 9; n = 0; error = 'this plugin is calling too often; try again in a minute'; await r.start(); await r.has(COVER, 1200); assert.equal(n, 1); left = 0; await r.key('Enter'); await nap(200); await r.has(IN); }),
  test('requests switched off count as none, and the owner is asked for once more', async () => {
    let off = 1; const h = await start({bridge: (m, q) => q.includes('mine=1') ? {status: 409, body: {error: 'switched off'}} : off-- > 0 ? {status: 403, body: null} : undefined}), p = await open(h, null); await p.has(IN); assert.equal(await p.who(), 'owner/owner', 'the first refusal was only a hiccup'); const q = await open(h, CY); await q.has(LIST); }),

  test('while HolyArrs does not give the names, the owner notices nothing, and others can try again until it does', async () => {
    const h = await start({fails: '/plugin-hooks/users'}), p = await open(h, OLGA); await p.has(IN); assert.equal(await p.who(), 'owner/owner');
    const q = await open(h, CY), again = async () => { const was = q.at(); await q.click('#gate button', F); await anew(q, was); await q.has(LIST); }; await q.has(LIST); const text = await q.on('document.querySelector("#gate").innerText'); assert.match(text, /Ask the owner of this server/); assert.match(text, /didn't give the names .* Try again in a minute/); assert.deepEqual(await q.names(), []); await q.shot('build/shots/who-ask-owner.jpg');
    await again(); assert.deepEqual(await q.names(), []); h.fails = ''; await again(); assert.deepEqual(await q.names(), ['Ada', 'Cy', 'Eve']); await q.tap('Cy'); assert.equal(await q.who(), 'p9/p9'); }),

  test('the list is in the language of the browser, the page behind it in the person\'s own', async () => {
    const h = await start(); await h.send({do: 'language', language: 'pl'}, {who: 'p9'}); await h.send({do: 'language', language: 'en'}, {who: 'p12'}); await h.send({do: 'language', language: 'pl'});
    const p = await open(h, CY, {browser: 'en-GB,en'}); await p.has(LIST); assert.match(await p.on('document.querySelector("h1").textContent'), /Who are you/); await p.tap('Cy'); assert.equal(await p.on('taste.lang+document.documentElement.lang+taste.choice'), 'plplpl'); assert.equal(await p.bar(), 'Cy To nie ty?');
    const q = await open(h, EVE, {browser: 'pl'}); await q.has(LIST); assert.match(await q.on('document.querySelector("h1").textContent'), /Kto/); await q.shot('build/shots/who-pl.jpg'); await q.tap('Eve'); assert.equal(await q.on('taste.lang+document.documentElement.lang'), 'enen'); assert.equal(await q.on('document.querySelector("[data-tab=you]").textContent'), 'For you');
    const r = await open(h, ADA, {browser: 'pl'}); await r.tap('Ada'); assert.equal(await r.on('taste.lang'), 'pl', 'nothing chosen: the browser\'s'); const o = await open(h, OLGA, {browser: 'en'}); await o.has(IN); assert.equal(await o.on('taste.lang'), 'pl'); }),

  test('thirty names, long ones too, for fingers, the keyboard and a screen reader', async () => {
    const many = [OLGA, ...Array.from({length: 28}, (_, i) => ({id: 30 + i, name: `Person ${String(i + 1).padStart(2, '0')}`})), {id: 80, name: 'Wolfeschlegelsteinhausenbergerdorff-Featherstonehaugh von und zu Hohenlohe'}, {id: 81, name: 'עדה <b>& co</b>'}], h = await start({accounts: many});
    for (const [width, height] of [[1440, 900], [320, 640]]) {
      const p = await open(h, {id: 30}, {width, height}); await p.has(LIST); assert.equal((await p.names()).length, 30); assert.ok((await p.names()).includes('עדה <b>& co</b>')); await p.shot(`build/shots/who-${width}.jpg`);
      assert.deepEqual(await p.on(`[...document.querySelectorAll('#gate [data-who]')].filter(b=>{const r=b.getBoundingClientRect(),g=document.createRange();g.selectNodeContents(b);const t=g.getBoundingClientRect();return r.height<44||r.width<200||t.left<r.left||t.right>r.right||t.bottom>r.bottom||r.right>innerWidth}).map(b=>b.textContent)`), []); assert.ok(await p.on('document.documentElement.scrollWidth<=innerWidth'), 'it scrolls sideways');
      const {nodes} = await p.send('Accessibility.getFullAXTree', {frameId: (await p.send('Page.getFrameTree')).frameTree.childFrames[0].frame.id}), by = role => nodes.filter(n => !n.ignored && n.role?.value === role); assert.equal(by('button').length, 30); assert.equal(by('listitem').length, 30); assert.equal(by('heading')[0].name.value, 'Who are you?');
      await p.on('document.body.focus()'); await p.ev(`document.querySelector('iframe').focus()`); await p.key('Tab'); await p.key('Tab'); const name = await p.on('document.activeElement.textContent'); assert.equal(name, 'Person 02'); await p.key('Enter'); await p.has(IN); assert.match(await p.bar(), /^Person 02 /); }
    const p = await open(h, {id: 80}, {width: 320, height: 640}); await p.tap(many.at(-2).name); await p.shot('build/shots/who-long.jpg'); assert.ok(await p.on('document.documentElement.scrollWidth<=innerWidth')); }),
  test('nothing of this is an answer of anybody', async () => { const h = await start(), p = await open(h, CY); await p.has(LIST); await p.shot('build/shots/who.jpg'); assert.deepEqual(h.actions, []); assert.deepEqual(fs.readdirSync(path.join(h.data, 'profiles')), []); }),
]);
await test('no page errors, nothing refused, and nobody\'s name in the log', async () => { for (const p of pages) assert.deepEqual(p.errors, []); for (const h of hosts) { assert.deepEqual(h.refused, []); assert.deepEqual(h.leaks(), []); } });
for (const p of pages) p.close(); await br.close(); await Promise.all(hosts.map(h => h.close())); process.exit(bad ? 1 : 0);
