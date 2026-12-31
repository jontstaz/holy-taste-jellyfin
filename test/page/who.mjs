// Who is looking, with the built addon behind the page: HolyArrs says it, everyone gets their own page at once, and nothing a page says gets it someone else's.
import {real} from '../../tools/devhost/real.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict'; import fs from 'node:fs'; import path from 'node:path';
process.setMaxListeners(40);
const F = 'plugin-page-files', br = await launch(), hosts = [], pages = []; let bad = 0;
let free = 8; const queue = []; // eight at a time: more pages at once only wait for each other, and miss the moment to open anew
const test = async (name, f) => { if (!free) await new Promise(r => queue.push(r)); else free--; try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } finally { if (queue.length) queue.shift()(); else free++; } };

const OLGA = {id: 1, name: 'Olga'}, ADA = {id: 7, name: 'Ada', role: 'admin'}, CY = {id: 9, name: 'Cy'}, EVE = {id: 12, name: 'Eve'}, ALL = [CY, OLGA, ADA, EVE], SIZE = {width: 1200, height: 800};
const start = async (o = {}) => { const h = await real({accounts: ALL, limit: 1e6, ...o}); hosts.push(h); return h; };
const IN = `!!taste.tab()&&!!taste.state`, COVER = `!!document.querySelector('dialog[open] .btn.main')&&!document.querySelector('#win[open]')`;
/** Opens the page as one account. browser: its languages. */
const open = async (h, who, o = {}) => {
  const p = await br.page('about:blank', {...SIZE, ...o}); pages.push(p); if (o.browser) await p.send('Emulation.setUserAgentOverride', {userAgent: 'test', acceptLanguage: o.browser});
  p.on = js => p.ev(js, F); p.has = (js, ms) => p.until(js, F, ms); p.who = () => p.on('taste.state?.who');
  p.at = () => p.frames().filter(u => u.includes(F)).pop()?.split('/').find(x => x.startsWith('hms_'));
  p.start = async () => { await p.goto(who ? h.as(who.id) : h.url); }; await p.start(); return p;
};
/** Lets the page open itself anew, as another language does. HolyArrs only does it right after a click, so this clicks where nothing is. */
const away = async p => { await p.mouse(300, 75); await p.on('(taste.renew(),0)'); };
/** Waits until the page has another address than before, and is there. */
const anew = (p, was) => wait('the page opens itself anew', async () => p.at() && p.at() !== was && await p.on(IN).catch(() => false));
const saved = h => fs.readdirSync(path.join(h.data, 'profiles')).filter(f => f.endsWith('.json')).sort();

await Promise.all([
  test('everyone gets their own page at once: nobody is asked, and HolyArrs needs no question for it', async () => {
    const h = await start({people: {p9: 'spies', p12: 'space'}});
    for (const [who, is, first] of [[OLGA, 'owner', true], [ADA, 'p7', true], [CY, 'p9', false], [EVE, 'p12', false]]) { const p = await open(h, who); await p.has(IN); assert.deepEqual([await p.who(), await p.on('taste.state.owner'), await p.on('taste.state.first')], [is, is === 'owner', first]); assert.doesNotMatch(await p.on('document.body.innerText'), /\b(Olga|Ada|Cy|Eve)\b/); if (who === CY) await p.shot('build/shots/who.jpg'); }
    assert.deepEqual(h.bridged, []); }),

  test('a page that says it is someone else gets and changes only its own', async () => {
    const h = await start({people: {owner: 'spies', p12: 'space'}}), p = await open(h, CY), read = who => fs.readFileSync(path.join(h.data, 'profiles', who + '.json'), 'utf8'), was = ['owner', 'p12'].map(read); await p.has(IN);
    for (const who of ['owner', 'p12', 'p7']) for (const a of [`{do:'state'}`, `{do:'state',open:true}`, `{do:'language',language:'pl'}`, `{do:'plex-disconnect'}`, `{do:'undo'}`, `{do:'import-add'}`]) { const r = await p.on(`taste.send({...${a},who:'${who}',viewer:{id:1,owner:true}}).then(r=>[r.state?.who??'p9',r.state?.owner??false])`); assert.deepEqual(r, ['p9', false], `${who} ${a}`); }
    assert.deepEqual(['owner', 'p12'].map(read), was); assert.equal(JSON.parse(read('p9')).language, 'pl'); assert.deepEqual(saved(h), ['owner.json', 'p12.json', 'p9.json']); }),

  test('two people, one browser: each finds their own page, also with the same tab', async () => {
    const h = await start({people: {p9: 'spies', p12: 'space'}}), p = await open(h, CY); await p.has(IN); await p.click('[data-tab=mine]', F); await wait('the place is saved', () => h.state.place.tab === 'mine'); const his = await p.on('taste.state.mine.join()');
    await p.goto(h.as(EVE.id)); await nap(200); await p.has(IN); assert.deepEqual([await p.who(), await p.on('taste.tab()')], ['p12', 'you']); assert.notEqual(await p.on('taste.state.mine.join()'), his); await p.goto(h.as(CY.id)); await nap(200); await p.has(IN); assert.deepEqual([await p.who(), await p.on('taste.tab()'), await p.on('taste.state.mine.join()')], ['p9', 'mine', his]); }),

  test('it opens itself anew as the same person at the same place, also as two at once that look the same', async () => {
    const h = await start({people: {p9: 'spies', p12: 'space'}}), a = await open(h, CY), b = await open(h, EVE); await a.has(`!!document.querySelector('#you .rail')`); await b.has(IN);
    await a.on('scrollTo(0,140)'); await b.click('[data-tab=mine]', F); await nap(700); const was = [a.at(), b.at()];
    await Promise.all([away(a), away(b)]); await Promise.all([anew(a, was[0]), anew(b, was[1])]);
    assert.deepEqual([await a.who(), await b.who()], ['p9', 'p12']); assert.deepEqual([await a.on('taste.tab()'), await a.on('Math.round(scrollY)'), await b.on('taste.tab()')], ['you', 140, 'mine']); assert.equal(h.actions.length, 0); }),

  ...['noteBox', 'mineWindow'].map(what => test(`a note that got lost is saved by Carry on, as soon as the addon is back (${what})`, async () => {
    const h = await start({people: 'spies'}), p = await open(h, null), {file} = h, UP = `!!document.querySelector('dialog:not(#win)[open] .btn.main')`, press = () => p.click('dialog:not(#win)[open] .btn.main', F); let gone = false; h.file = async (f, v) => gone ? {status: 404, body: ''} : file(f, v); await p.has(IN); await nap(700);
    const id = await p.on('taste.state.mine[0]'), was = p.at(); if (what === 'mineWindow') await p.click('[data-tab=mine]', F); await p.on(`taste.${what}('${id}')`); await p.click('#why', F); await p.type('It took me a while'); gone = true; if (what === 'mineWindow') await p.key('Escape'); else await p.click('#win [type=submit]', F);
    await p.has(UP); await press(); await nap(100); await p.has('!taste.busy'); await nap(100); assert.deepEqual([p.at() === was, await p.on(UP)], [true, true], 'it left although the note was not saved'); gone = false; await press(); await anew(p, was); assert.equal(await p.on(`taste.state.answers['${id}'].note`), 'It took me a while'); assert.equal(h.actions.filter(a => a.do === 'note').length, 1); })),
  test('Carry on leads back to the same place, also in the middle of a first visit', async () => {
    const h = await start(), p = await open(h, CY); await p.has(IN); assert.equal(await p.on('taste.tab()'), 'first'); const was = p.at(); await p.on(`taste.carryOn('')`); await p.click('dialog[open] .btn.main', F); await anew(p, was); assert.deepEqual([await p.who(), await p.on('taste.tab()')], ['p9', 'first']); }),
  test('HolyArrs opens no page when the click was too long ago: then Carry on is offered, and works', async () => {
    const h = await start({people: {p9: 'spies'}}), p = await open(h, CY); await p.has(IN); const was = p.at();
    await p.ev(`window.no=0;Object.defineProperty(navigator,'userActivation',{configurable:true,get:()=>{no++;return {isActive:false}}})`); await away(p); await p.until('no>0'); await p.has(COVER); assert.equal(p.at(), was); await p.ev('delete navigator.userActivation');
    await p.click('dialog[open] .btn.main', F); await anew(p, was); assert.equal(await p.who(), 'p9'); }),
  test('back from another page of HolyArrs it is the same place', async () => {
    const h = await start({people: {p12: 'spies'}}), p = await open(h, EVE); await p.has(IN); await p.click('[data-tab=mine]', F); await wait('the place is saved', () => h.state.place.tab === 'mine'); await p.on(`document.addEventListener('click',e=>{e.stopPropagation();taste.open('/title/show/1396')},{capture:true,once:true})`); await p.mouse(300, 75); await p.until(`opened.at(-1)==='/title/show/1396'`); await nap(200); await p.back(); await nap(200);
    await p.has(IN); assert.deepEqual([await p.who(), await p.on('taste.tab()')], ['p12', 'mine']); }),

  test('Movies are hidden from someone: no switch and no movie, for them alone', async () => {
    const cy = {...CY}, h = await start({accounts: [OLGA, cy, EVE], people: {p9: 'both', p12: 'both'}}); cy.hidden = ['movies', 'music']; const p = await open(h, CY), e = await open(h, EVE); await p.has(IN); await e.has(IN);
    assert.deepEqual([await p.on('taste.side'), await p.on(`document.querySelectorAll('[data-side]').length`), await p.on(`Object.keys(taste.state.shows).filter(id=>id[0]==='m')`)], ['show', 0, []]); assert.equal(await e.on(`document.querySelectorAll('[data-side]').length`), 2); await p.shot('build/shots/who-hidden.jpg'); }),
  test('Movies become hidden while the page is open: it says so, nothing is done there, and Shows go on', async () => {
    const eve = {...EVE}, h = await start({accounts: [OLGA, eve], people: {p12: 'both'}}), p = await open(h, EVE); await p.has(IN); await p.click('[data-side=movie]', F); await p.has(`taste.state.side==='movie'&&!document.querySelector('.view[inert]')`); await nap(700); const was = fs.readFileSync(path.join(h.data, 'profiles', 'p12.json'), 'utf8');
    h.accounts.find(a => a.id === EVE.id).hidden = ['movies']; assert.deepEqual(await p.on(`taste.send({do:'answer',id:taste.state.mine[0],answer:'disliked'}).then(r=>[r.ok,r.say])`), [false, 'Movies are switched off in HolyArrs.']); assert.equal(fs.readFileSync(path.join(h.data, 'profiles', 'p12.json'), 'utf8'), was);
    await p.click('[data-side=show]', F); await p.has(`taste.state.side==='show'&&!document.querySelector('.view[inert]')`); assert.deepEqual(await p.on(`[taste.state.sides,Object.keys(taste.state.shows).filter(id=>id[0]==='m')]`), [['show'], []]); assert.equal(await p.on(`document.querySelector('.sides').checkVisibility({visibilityProperty:true})`), false); }),

  test('HolyArrs does not say who it is, as before 1.4.26: the page shows nothing of anyone, and nothing is saved', async () => {
    const h = await start({permissions: ['pages.add', 'library.read', 'library.metadata.read', 'discover.explore.read']}), p = await open(h, OLGA); await p.has(COVER); assert.match(await p.on('document.body.innerText'), /That didn't work/); assert.equal(await p.on('taste.state'), null);
    for (const a of [`{do:'state',who:'owner'}`, `{do:'language',language:'pl',who:'owner'}`]) assert.equal(await p.on(`taste.send(${a}).then(r=>r.ok)`), false); assert.deepEqual(saved(h), []); await p.shot('build/shots/who-unknown.jpg'); }),

  test('the page is in the language the person chose, else in the one of the browser', async () => {
    const h = await start(); await h.send({do: 'language', language: 'pl'}, {who: 'p9'}); await h.send({do: 'language', language: 'en'}, {who: 'p12'}); await h.send({do: 'language', language: 'pl'});
    for (const [who, browser, is, choice] of [[CY, 'en-GB,en', 'pl', 'pl'], [EVE, 'pl', 'en', 'en'], [ADA, 'pl', 'pl', ''], [OLGA, 'en', 'pl', 'pl']]) { const p = await open(h, who, {browser}); await p.has(IN); assert.deepEqual(await p.on('[taste.lang,document.documentElement.lang,taste.choice]'), [is, is, choice], who.name); } }),
]);
await test('no page errors, nothing refused, and nobody\'s name in the log', async () => { for (const p of pages) assert.deepEqual(p.errors, []); for (const h of hosts) { assert.deepEqual(h.refused, []); assert.deepEqual(h.leaks(), []); } });
for (const p of pages) p.close(); await br.close(); await Promise.all(hosts.map(h => h.close())); process.exit(bad ? 1 : 0);
