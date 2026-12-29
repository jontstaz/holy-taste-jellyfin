// The page's line to the program, with the built addon behind it.
import {real} from '../../tools/devhost/real.mjs'; import {fake, example} from '../../tools/devhost/fake.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict';
const F = 'plugin-page-files', size = {width: 1440, height: 760}; let bad = 0;
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
const br = await launch(), all = [];
const start = async o => { const h = await real({people: 'spies', limit: 1e6, ...o}), p = await br.page(h.url, size); p.h = h; all.push({h, p}); return {h, p}; };
/** Waits until the page is there. A new card takes no click for a moment, so it waits for that too. */
const ready = async (p, tab = 'you', rest = 500) => { await p.until(`taste.tab()==='${tab}'&&!!taste.state.day.cards.length&&(taste.tab()!=='you'||!!document.querySelector('#you .rail'))`, F); await nap(rest); };
/** Where the page is: tab, scroll, how far the rows are moved, and the shows in them. */
const place = p => p.ev(`JSON.stringify([taste.tab(),Math.round(scrollY),[...document.querySelectorAll('#you:not([hidden]) .rail')].map(r=>[Math.round(r.scrollLeft),...[...r.querySelectorAll('[data-show]')].map(b=>b.dataset.show)])])`, F);
const address = p => p.frames().filter(u => u.includes(F)).pop()?.split('/')[6];
/** Moves the page and its first row, and waits until that is saved. */
const move = async p => { const [tab, scroll, left] = await p.ev(`(()=>{scrollTo(0,140);const r=document.querySelector('#you:not([hidden]) .rail');if(r)r.scrollLeft=90;return [taste.tab(),Math.round(scrollY),r?Math.round(r.scrollLeft):null]})()`, F); await wait('the place is saved', () => (s => s?.tab === tab && s.scroll === scroll && (left === null || s.rails[0] === left))(p.h.state?.place)); return place(p); };
/** Waits until the page has another address than before, and is ready. */
const anew = async (p, home) => { await wait('the page opens itself anew', () => address(p) && address(p) !== home); await ready(p); };
const carry = `[...document.querySelectorAll('button')].filter(b=>b.textContent.trim()===taste.t('app.carry_on')&&b.getClientRects().length)`;
/** Opens the page anew, as another language does. HolyArrs only does it right after a click or a key. */
const renew = p => p.ev('(taste.renew(),0)', F);
/** Sets the page's clock forward, as if it had been left open for so long. */
const later = (p, hours) => p.ev(`(d=>{Date.now=()=>d()+${hours * 3600000}})(Date.now.bind(Date))`, F);
/** Every visit the program is told of from now on. */
const visits = h => { const l = [], {file} = h; h.file = f => { const a = f.startsWith('a/') && JSON.parse(Buffer.from(f.split('/')[2].slice(0, -3), 'base64url')); if (a.do === 'state' && a.open) l.push(a); return file(f); }; return l; };
/** Until it is given back, no click gets through. */
const deaf = h => { const {file} = h; h.file = async f => f.startsWith('a/') ? {status: 404, body: ''} : file(f); return () => { h.file = file; }; };

await Promise.all([
  test('left open for hours, the page stays as it is. Whoever comes back gets a visit, at the same place', async () => {
    const {h, p} = await start({}); await ready(p); const was = await move(p), home = address(p), l = visits(h); await p.mouse(400, 300); await later(p, .9); await p.mouse(410, 300); await nap(300); assert.equal(l.length, 0, 'after less than an hour');
    await later(p, 1.1); await nap(300); assert.deepEqual([l.length, await p.ev(`${carry}.length`, F)], [0, 0], 'before anybody is back'); await p.mouse(420, 300); await wait('a visit', () => l.length === 1); await nap(400);
    assert.equal(await place(p), was); assert.equal(address(p), home); await p.mouse(430, 300); await p.mouse(440, 300); await nap(300); assert.equal(l.length, 1, 'one visit is enough'); assert.deepEqual(h.actions, []);
    await p.click('#you [data-a=skip]', F); await p.until('taste.state.day.cur===1', F); }),

  test('back the next day: the new picks are there before the first click, and the whole list is closed', async () => {
    const one = example(), two = example(); one.want = two.want = Object.keys(one.shows).filter(i => !one.answers[i]).slice(0, 8); for (const s of [one, two]) for (const i of s.want) s.answers[i] = {answer: 'want', from: 'page', note: '', understood: []};
    two.day.cards.reverse(); two.day.cur = 0; let day = one; const h = await fake({state: one, on: {state: (a, h) => { if (a.open && day === two) h.state.day = two.day; return {}; }}}), p = await br.page(h.url, size); await ready(p);
    const top = 'document.querySelector("#you h1").textContent', first = await p.ev(top, F); day = two; await p.mouse(400, 300); await nap(200); assert.equal(await p.ev(top, F), first, 'in the middle of using it');
    await later(p, 9); await p.mouse(410, 300); await p.until(`${top}!==${JSON.stringify(first)}`, F); assert.equal(await p.ev(top, F), two.shows[two.day.cards[0].id].name); assert.deepEqual(p.errors, []); p.close(); h.close(); }),

  test('nothing half done is touched when somebody comes back: "Seen it" without a rating, a typed text', async () => {
    const {h, p} = await start({}); await ready(p); const l = visits(h); await p.click('#you [data-a=seen]', F); await p.until(`!!document.querySelector('#you [data-a=back]')`, F); await later(p, 2); await p.mouse(400, 300); await nap(300); assert.equal(l.length, 0, 'Seen it');
    await nap(300); await p.click('#you [data-a=back]', F); await p.until(`!document.querySelector('#you [data-a=back]')`, F); await p.ev(`taste.noteBox(taste.state.mine[0])`, F); await p.click('#why', F); await p.type('It took me'); await later(p, 5); await p.mouse(410, 300); await nap(300); assert.equal(l.length, 0, 'a note'); assert.equal(await p.ev(`document.querySelector('#why').value`, F), 'It took me'); }),

  test('a page nobody looks after rests, and goes on when somebody is back', async () => {
    let n = 0; const h = await fake({state: {...example(), building: true}, on: {state: () => { n++; return {}; }}}), p = await br.page(h.url, size); await p.until(`taste.tab()==='you'`, F); await wait('it looks again', () => n > 1); await later(p, .5); await nap(300); n = 0; await nap(4500); assert.equal(n, 0, 'it goes on asking');
    await p.mouse(400, 300); await wait('it looks again', () => n > 0); assert.deepEqual(p.errors, []); p.close(); h.close(); }),

  test('HolyArrs needs a moment when somebody comes back: it tries again, without a word', async () => {
    const {h, p} = await start({}); await ready(p); const hear = deaf(h); await p.ev(`document.querySelector('#you [data-a=skip]').focus()`, F); await later(p, 2); await p.key('Shift'); await nap(1200); assert.equal(await p.ev(`${carry}.length`, F), 0); hear(); const l = visits(h);
    await wait('a visit', () => l.length === 1); await p.until(`document.activeElement?.dataset.a==='skip'&&!taste.busy`, F); }),

  test('a click that got lost: one button brings back the same place', async () => {
    const {h, p} = await start({}); await ready(p); const was = await move(p), home = address(p), hear = deaf(h); await p.ev(`(taste.send({do:'answer',id:taste.state.day.cards[0].id,answer:'want'}),0)`, F); await p.until(`${carry}.length===1`, F); hear();
    await p.ev(`${carry}[0].dataset.carry=1`, F); await p.click('[data-carry]', F); await anew(p, home); assert.equal(await place(p), was); assert.equal(await p.ev(`${carry}.length`, F), 0); assert.deepEqual(h.actions, []); }),

  (async () => {
    const {h, p} = await start({}); let took;
    await test('usable within a second, an answer within 300 ms, under 150 MB', async () => {
      await ready(p); const t = []; for (let i = 0; i < 3; i++) { const at = Date.now(); await p.goto(h.url); await nap(50); await ready(p, 'you', 0); t.push(Date.now() - at); }
      const a = await p.ev(`(async()=>{const l=[];for(let i=0;i<9;i++){const t=performance.now();await taste.send({do:'go',n:i%3});l.push(performance.now()-t)}return l.sort((a,b)=>a-b)[4]})()`, F); await p.ev(`taste.send({do:'go',n:0})`, F);
      took = `page ${Math.min(...t)} ms, answer ${Math.round(a)} ms, ${h.memory()} MB, ${Object.keys(h.asked).length} shows looked up`; assert.ok(Math.min(...t) < 1000 && a < 300 && h.memory() < 150, took); });
    if (took) console.log('     ', took);
    for (const tab of ['you', 'mine']) await test(`back from a show's page is the same place (${tab})`, async () => {
      if (tab !== 'you') await p.click(`[data-tab=${tab}]`, F); await ready(p, tab); const was = await move(p);
      await p.ev(`document.addEventListener('click',e=>{e.stopPropagation();e.preventDefault();taste.open('/title/show/1396')},{capture:true,once:true})`, F); await p.mouse(700, 500);
      await p.until(`opened.at(-1)==='/title/show/1396'`); await nap(200); await p.back(); await nap(300); await ready(p, tab); assert.equal(await place(p), was); });
    await test('the same action twice counts once', async () => {
      const id = h.state.day.cards.at(-1).id, a = {do: 'answer', id, answer: 'want'}; const one = await h.send(a, 'twice'), two = await h.send(a, 'twice');
      assert.deepEqual([one.ok, two.ok], [true, true]); assert.equal(two.state.want.filter(i => i === id).length, 1); assert.equal((await h.send({do: 'undo'})).state.answers[id], undefined); });
    await test('nothing broken gets through', async () => {
      const was = (await h.send({do: 'state'})).state; for (const a of [{do: 'nonsense'}, {do: 'answer', id: 'x', answer: 'loved'}, {do: 'answer', id: was.day.cards[0].id, answer: 'great'}, ...[{who: undefined}, {who: 'x'}, {side: 'both'}].map(o => ({do: 'answer', id: was.day.cards[0].id, answer: 'loved', ...o}))]) { const r = await h.send(a); assert.equal(r.ok, false, JSON.stringify(a)); assert.ok(r.say); }
      for (const f of ['a/x/%%%.js', 'i/w185/nope.svg', 'i/w9/a.jpg', 'profiles/owner.json']) assert.equal((await h.file(f)).status === 200 && !/"ok":false/.test((await h.file(f)).body), false, f);
      assert.deepEqual((await h.send({do: 'state'})).state.answers, was.answers); });
  })(),

  test('opened anew, the keyboard goes on where it was, and the mouse leaves no ring', async () => {
    const {p} = await start({}), at = `(document.activeElement===document.body?'':document.activeElement.dataset.a??document.activeElement.className)`, second = 'taste.state.day.cur===1&&!taste.busy'; await ready(p);
    await p.ev(`document.querySelector('#you [data-a=skip]').focus()`, F); let home = address(p); await p.key('Enter'); await p.until(second, F); await nap(400); await renew(p); await anew(p, home); await p.until(`${at}==='skip'`, F); assert.equal(await p.ev('taste.state.day.cur', F), 1);
    const m = (await start({})).p; await ready(m); home = address(m); await m.click('#you [data-a=skip]', F); await m.until(second, F); await nap(400); await renew(m); await anew(m, home); await nap(200); assert.equal(await m.ev(at, F), ''); assert.equal(await m.ev('taste.state.day.cur', F), 1); }),

  test('the switch between shows and movies has the keyboard again too', async () => {
    const {p} = await start({}); await ready(p); await p.ev(`document.querySelector('#tabs [data-side=show]').focus()`, F); const home = address(p); await p.key('Enter'); await renew(p); await anew(p, home);
    assert.equal(await p.ev(`document.activeElement.dataset.side`, F), 'show'); }),

  test('a key press that got lost: Carry on goes back to where the keyboard was', async () => {
    const {h, p} = await start({}); await ready(p); await p.ev(`document.querySelector('#you [data-a=skip]').focus()`, F); const hear = deaf(h), home = address(p); await p.key('Enter'); await p.until(`${carry}.length===1`, F); hear(); await nap(100);
    await p.key('Enter'); await anew(p, home); await p.until(`document.activeElement?.dataset.a==='skip'`, F); assert.deepEqual(h.actions, []); }),

  test('the message with Undo is still there after the page opened itself anew', async () => {
    const {h, p} = await start({}), toast = `document.querySelector('#toast').hidden?'':document.querySelector('#toast').innerText.replace(/\\s+/g,' ')`; await ready(p); const id = await p.ev('taste.state.day.cards[taste.state.day.cur].id', F), home = address(p);
    await p.click('#you [data-a=want]', F); await p.until(toast, F); await renew(p); await anew(p, home); const said = await p.until(toast, F); assert.match(said, /is on your list Undo See list/);
    await p.click('#toast [data-i="0"]', F); await p.until(`!taste.state.answers['${id}']`, F); await p.goto(h.url); await nap(300); await ready(p); assert.equal(await p.ev(toast, F), '', 'an old message on a new visit'); }),

  test('a click that got lost is not called saved, nor lost for sure; a request that HolyArrs has is not mentioned', async () => {
    const {h, p} = await start({}); await ready(p); const file = h.file; h.file = f => f.startsWith('a/') ? Promise.resolve({status: 404, body: ''}) : file(f); const id = await p.ev('taste.state.day.cards[0].id', F);
    await p.ev(`taste.send({do:'requested',id:'${id}',what:'season 1'})`, F); await nap(100); assert.equal(await p.ev(`${carry}.length`, F), 0);
    await p.ev(`taste.send({do:'answer',id:'${id}',answer:'want'})`, F); await p.until(`${carry}.length===1`, F); assert.match(await p.ev('document.body.innerText', F), /may not have been saved/); h.file = file; }),

  test('HolyArrs is busy when the page opens: it asks again, and then offers another try', async () => {
    const open = {status: 429, body: {error: 'this plugin has too many calls open; try again when one ends'}}, none = {status: 403, body: null}; let busy = 1; const said = {answer: open}, who = '/api/v1/plugin-hooks/pages', {h, p} = await start({bridge: (m, q) => busy > 0 && (q === who || busy > 9) && busy-- ? said.answer : undefined});
    await ready(p); assert.equal(await p.ev(`${carry}.length`, F), 0); // once is no more than a hiccup
    for (const [n, a] of [[4, open], [99, none]]) { // the second is what HolyArrs' frame says when none of its calls get through
      busy = n; said.answer = a; await p.goto(h.url); await nap(300); await p.until(`${carry}.length===1`, F); const words = await p.ev('document.body.innerText', F); assert.match(words, /That didn't work/); assert.doesNotMatch(words, /owner/);
      busy = 0; await p.key('Enter'); await nap(300); await ready(p); } }),

  test('the message about damaged answers stays, and can be closed', async () => {
    const h = await fake({state: {...example(), notice: 'app.recovered'}}), p = await br.page(h.url, {width: 390, height: 844}); await p.until(`!document.querySelector('#toast').hidden`, F); assert.match(await p.ev(`document.querySelector('#toast').textContent`, F), /damaged/);
    await p.click('#toast button', F); assert.equal(await p.ev(`document.querySelector('#toast').hidden`, F), true); assert.deepEqual(p.errors, []); p.close(); h.close(); }),

  test('an answer that comes late never takes the page back', async () => {
    const {h, p} = await start({people: 'both'}); await ready(p); await nap(500); const {file} = h, now = () => p.ev('JSON.stringify([taste.state.day.cur,taste.state.day.skipped.length,Object.keys(taste.state.requested).length])', F); let hold = false;
    h.file = async f => { const a = f.startsWith('a/') && JSON.parse(Buffer.from(f.split('/')[2].slice(0, -3), 'base64url')), r = await file(f); if (hold && a?.do === 'state') { hold = false; await nap(900); } return r; };
    for (const act of [() => p.click('#you [data-a=skip]', F), () => p.click('#you [data-go="4"]', F), () => p.ev(`void taste.send({do:'requested',id:taste.state.day.cards[4].id,what:'all'})`, F)]) {
      const was = await now(); hold = true; await p.ev(`void taste.send({do:'state'}).then(r=>{window.late=[r.ok,r.state===taste.state]})`, F); await nap(120); await act(); await nap(450); const then = await now(); assert.notEqual(then, was); await p.until('window.late', F); assert.equal(await now(), then); assert.deepEqual(await p.ev('window.late', F), [true, true], 'who asked gets what counts now'); await p.ev('delete window.late', F);
    } }),
  test("before it is known who is looking nothing of anyone is sent", async () => {
    const {h, p} = await start({accounts: [{id: 1, name: 'Olga'}, {id: 2, name: 'Ada'}, {id: 3, name: 'Cy'}], who: 'member'}); await p.until(`taste.tab()==='gate'`, F); await nap(300); assert.equal(await p.ev('taste.state', F), null, 'the answers were sent all the same'); assert.deepEqual(h.actions, []); }),
]);
await test('no page errors, and HolyArrs never had to refuse', async () => { for (const {h, p} of all) { assert.deepEqual(p.errors, []); assert.deepEqual(h.refused, []); } });
await test('the log holds no names, ratings or keys', async () => { for (const {h} of all) assert.deepEqual(h.leaks(), []); });
await all[0]?.p.shot('build/shots/line.jpg'); await br.close(); await Promise.all(all.map(a => a.h.close())); process.exit(bad ? 1 : 0);
