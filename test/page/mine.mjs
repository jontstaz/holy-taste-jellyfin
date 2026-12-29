// My shows: filters, search, the window that saves in place, the Plex button.
import {example, fake, plain} from '../../tools/devhost/fake.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict';
const F = 'plugin-page-files', br = await launch(), opened = []; let bad = 0;
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
/** A page on My shows. change(state) edits the example first. */
const start = async (o = {}, view = {}) => {
  const state = example(); state.place.tab = 'mine'; o.change?.(state);
  const h = await fake({...o, state}), p = await br.page(h.url, view); opened.push({h, p});
  await p.until('taste.tab()==="mine"&&!!document.querySelector("#mine .chips button")', F);
  return {h, p, ev: x => p.ev(x, F), until: (x, ms = 3000) => p.until(x, F, ms), click: (q, n) => p.click(q, F, n), did: k => plain(h.actions.filter(a => a.do === k)),
    /** Escape, and wait until the window is really gone: its close event comes a moment later. */
    shut: async () => { await p.key('Escape'); await p.until('!document.querySelector("#win").open&&!document.querySelector("#win").firstChild', F, 3000); }};
};
const q = JSON.stringify, tile = id => `#mine [data-mine="${id}"]`, small = id => `document.querySelector(${q(tile(id) + ' small')}).textContent.trim()`;
const listed = where => `[...document.querySelectorAll('#mine .${where} [data-mine]')].map(e=>e.dataset.mine)`;
const chips = `Object.fromEntries([...document.querySelectorAll('#mine .chips button')].map(e=>[e.dataset.f,e.textContent]))`, on = `[...document.querySelectorAll('#mine .chips [aria-pressed=true]')].map(e=>e.dataset.f)`;
const spots = `JSON.stringify([...document.querySelectorAll('#mine button,#mine input,#mine img,#mine h3')].map(e=>{const r=e.getBoundingClientRect();return [r.left,r.top,r.width,r.height].map(Math.round)}).concat([[document.documentElement.scrollHeight,Math.round(scrollY)]]))`;
const said = 'document.querySelector("#win .saved").textContent.trim()', heard = 'document.querySelector("#mine [role=status]")?.textContent', open = 'document.querySelector("#win").open', toast = 'document.querySelector("#toast").textContent', pressed = '[...document.querySelectorAll("#win .rate [aria-pressed=true]")].map(e=>e.dataset.a).join()';
/** Ids in the order of the page: unrated, loved, liked, didn't like, not for me; by the alphabet in each. */
const sorted = (s, ids) => { const place = {loved: 1, liked: 2, disliked: 3, dropped: 3, not_for_me: 4}, at = i => place[s.answers[i]?.answer] ?? 0, abc = new Intl.Collator('en'); return [...ids].sort((a, b) => at(a) - at(b) || abc.compare(s.shows[a].name, s.shows[b].name)); };
const words = async (x, w) => { await x.ev(`(()=>{const e=document.querySelector('#mine input');e.focus();e.select()})()`); await x.p.type(w); };

/** Runs in the page: the contrast of a pressed button's words with the colour painted behind them, and of that colour with what is around the button. [0, 0] when nothing is painted. */
const paint = where => {
  const light = c => { const [r, g, b] = c.match(/[\d.]+/g).slice(0, 3).map(v => (v /= 255) <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4); return .2126 * r + .7152 * g + .0722 * b; }, far = (a, b) => (Math.max(light(a), light(b)) + .05) / (Math.min(light(a), light(b)) + .05);
  const e = document.querySelector(where), c = getComputedStyle(e), behind = c.backgroundImage.match(/rgba?\([^)]*\)/)?.[0], win = document.querySelector('#win');
  const around = win.open ? getComputedStyle(win).backgroundColor : getComputedStyle(document.querySelector('#tabs .on')).color; // the page itself is see-through; the open tab writes in its colour
  return behind ? [far(c.webkitTextFillColor, behind), far(behind, around)] : [0, 0];
};

// These groups share nothing, so they run side by side.
await Promise.all([
  // filters, the window, search
  async () => {
    const a = await start();
    await test('filters and counts match the profile', async () => {
      assert.deepEqual(await a.ev(chips), {all: 'All 15', unrated: 'Not rated 3', loved: 'Loved 7', liked: 'Liked 3', disliked: "Didn't like 2", not_for_me: 'Not for me 1'});
      assert.deepEqual(await a.ev(listed('own')), sorted(a.h.state, a.h.state.mine.filter(i => i !== '1421'))); assert.deepEqual(await a.ev(on), ['all']);
      const has = {unrated: ['790', '1668', '1972'], loved: ['1404', '72750', '1407', '46533', '1855', '67198', '82856'], liked: ['764', '6127', '61511'], disliked: ['1400', '3452'], not_for_me: ['1421']};
      for (const [k, l] of Object.entries(has)) { await a.click(`#mine [data-f=${k}]`); assert.deepEqual(await a.ev(listed('own')), sorted(a.h.state, l)); assert.deepEqual(await a.ev(on), [k]); }
      await a.click('#mine [data-f=all]'); assert.equal(await a.ev(small('790')), 'Not rated yet'); assert.equal(await a.ev(small('1404')), 'Loved');
    });
    await test('the alphabet is that of the language, also for names that begin with an accent', async () => {
      const b = await start({language: 'pl', change: s => { const [x, y, z] = s.mine.filter(i => s.answers[i]?.answer === 'loved'); s.mine = [x, y, z]; s.shows[x].name = 'Żona'; s.shows[y].name = 'łowca'; s.shows[z].name = 'Zoo'; }});
      assert.deepEqual(await b.ev(`[...document.querySelectorAll('#mine .own h3')].map(e=>e.textContent)`), ['łowca', 'Zoo', 'Żona']);
    });
    await test('chips do not shift when a count grows or another one is chosen', async () => {
      const x = `[...document.querySelectorAll('#mine .chips button')].map(e=>Math.round(e.getBoundingClientRect().left)).join()`, was = await a.ev(x), kept = structuredClone(a.h.state.answers);
      for (const e of Object.values(a.h.state.answers)) if (e.answer === 'loved') e.answer = 'liked'; await a.ev('taste.send({do:"state"})'); assert.equal((await a.ev(chips)).liked, 'Liked 10'); assert.equal(await a.ev(x), was);
      a.h.state.answers = kept; await a.ev('taste.send({do:"state"})'); await a.click('#mine [data-f=not_for_me]'); assert.equal(await a.ev(x), was); await a.click('#mine [data-f=all]');
    });
    await test('the window tells what was watched', async () => {
      await a.click(tile('790')); let w = await a.ev('document.querySelector("#win").innerText'); assert.match(w, /You watched 15 of 16 episodes/); assert.doesNotMatch(w, /binged|episode ratings|Mark the other/); await a.shut();
      await a.click(tile('1404')); w = await a.ev('document.querySelector("#win").innerText'); assert.match(w, /You binged this/); await a.shut();
      await a.click(tile('1400')); w = await a.ev('document.querySelector("#win").innerText'); assert.match(w, /From your episode ratings/); assert.doesNotMatch(w, /You watched/);
    });
    await test('a new rating says so and drops the old source, without moving the window', async () => {
      const at = `JSON.stringify([...document.querySelectorAll('#win button,#win textarea')].map(e=>Math.round(e.getBoundingClientRect().top)))`, was = await a.ev(at);
      await a.click('#win [data-a=liked]'); await a.until(`${said}==="Saved"`); assert.equal(await a.ev(pressed), 'liked'); assert.equal(await a.ev(at), was);
      assert.equal(await a.ev('getComputedStyle(document.querySelector("#win .from")).visibility'), 'hidden'); await a.shut();
    });
    await test('a rating is saved in place: the window stays, nothing moves until the filter changes', async () => {
      const was = await a.ev(spots), n = a.did('answer').length; await a.click(tile('790')); await a.click('#win [data-a=loved]'); await a.until(`${said}==="Saved"`);
      assert.equal(await a.ev(open), true); assert.deepEqual(a.did('answer').slice(n), [{do: 'answer', id: '790', answer: 'loved'}]); assert.equal(await a.ev(small('790')), 'Loved');
      await a.shut(); assert.equal(await a.ev(spots), was); assert.equal(await a.ev(`document.activeElement.dataset.mine`), '790'); assert.equal((await a.ev(chips)).loved, 'Loved 8');
      a.h.state.mine = ['1668', '1972', ...a.h.state.mine.filter(i => !['1668', '1972'].includes(i))]; await a.ev('taste.send({do:"state"})'); assert.equal(await a.ev(spots), was);
      await a.click('#mine [data-f=loved]'); await a.click('#mine [data-f=all]'); assert.equal((await a.ev(listed('own')))[0], sorted(a.h.state, a.h.state.mine)[0]);
    });
    await test('a double click saves once; pressing the chosen rating later removes it', async () => {
      const n = a.h.actions.length; await a.click(tile('1668')); await a.click('#win [data-a=liked]', 2); await a.until(`${said}==="Saved"`); await nap(150);
      assert.deepEqual(plain(a.h.actions.slice(n)), [{do: 'answer', id: '1668', answer: 'liked'}]); assert.equal(await a.ev(pressed), 'liked'); await nap(600);
      await a.click('#win [data-a=liked]'); await a.until(`${said}==="Rating removed"`); assert.deepEqual(a.did('clear'), [{do: 'clear', id: '1668'}]); assert.equal(await a.ev(pressed), ''); assert.equal(await a.ev(small('1668')), 'Not rated yet'); await a.shut();
    });
    await test('a note says what was understood, and only then', async () => {
      await a.click(tile('46533')); await a.click('#why'); await a.p.type('great spy story'); await a.click('#win h1'); await a.until(`${said}==="Counts for your picks: spy"`);
      await a.ev('document.querySelector("#why").focus();document.querySelector("#why").select()'); await a.p.type('ok'); await a.click('#win h1'); await a.until(`${said}==="Note saved"`);
      assert.deepEqual(a.did('note'), [{do: 'note', id: '46533', text: 'great spy story'}, {do: 'note', id: '46533', text: 'ok'}]); assert.equal(await a.ev(open), true); await a.shut();
    });
    await test('a note is never lost: typed, then Escape', async () => {
      await a.click(tile('1855')); await a.click('#why'); await a.p.type('a spy in space'); await a.shut(); await a.until(`${toast}.includes("Counts for your picks: spy")`);
      assert.equal(a.h.state.answers['1855'].note, 'a spy in space'); await a.click(tile('1855')); assert.equal(await a.ev('document.querySelector("#why").value'), 'a spy in space');
    });
    await test('a note stays when the rating is removed and given again', async () => {
      await a.click('#win [data-a=loved]'); await a.until(`${said}==="Rating removed"`); await nap(600); await a.click('#win [data-a=liked]'); await a.until('taste.state.answers["1855"]?.note==="a spy in space"'); assert.equal(a.h.state.answers['1855'].answer, 'liked'); await a.shut();
    });
    await test('"Suggest it again" removes the answer, stays open and can be taken back', async () => {
      await a.click('#mine [data-f=not_for_me]'); await a.click(tile('1421')); assert.match(await a.ev('document.querySelector("#win .q").textContent'), /isn't for you/); assert.equal(await a.ev('document.querySelectorAll("#win [data-a]").length'), 0);
      const y = 'Math.round(document.querySelector("#win .one .btn").getBoundingClientRect().top)', was = await a.ev(y); await a.click('#win .one .btn', 2); await a.until('!taste.state.answers["1421"]'); await nap(100);
      assert.equal(await a.ev(open), true); assert.equal(await a.ev(y), was); assert.deepEqual(a.did('clear').at(-1), {do: 'clear', id: '1421'}); assert.match(await a.ev('document.querySelector("#win .q").textContent'), /can be suggested again/); await nap(600);
      await a.click('#win .one .btn'); await a.until('taste.state.answers["1421"]?.answer==="not_for_me"'); await a.shut(); assert.deepEqual(await a.ev(listed('own')), ['1421']);
    });
    await test('search finds my shows and others, others with the window from For you', async () => {
      await words(a, 'the'); assert.deepEqual(await a.ev(listed('own')), ['46533', '82856', '61511']); assert.deepEqual(await a.ev(on), []);
      await a.until(`${listed('more')}.length>0`); assert.match(await a.ev('document.querySelector("#mine .more h2").textContent'), /Not in your shows yet/);
      const others = await a.ev(listed('more')); assert.ok(others.every(i => !a.h.state.mine.includes(i))); const id = others[0], was = await a.ev(spots);
      await a.click(tile(id)); assert.ok(await a.ev('!!document.querySelector("#win [data-a=want]")&&!!document.querySelector("#win [data-a=not_for_me]")')); await a.click('#win [data-a=want]'); await a.until(`taste.state.want.includes(${q(id)})`); await nap(80);
      assert.equal(await a.ev(spots), was); assert.equal(await a.ev(small(id)), 'On your list'); await a.click('#mine [data-f=liked]'); assert.equal(await a.ev('document.querySelector("#mine input").value'), ''); assert.deepEqual(await a.ev(on), ['liked']);
    });
    await test('another tab and back gives the whole list again', async () => { await words(a, 'chuck'); await a.click('[data-tab=want]'); await nap(60); await a.click('[data-tab=mine]'); assert.equal(await a.ev('document.querySelector("#mine input").value'), ''); assert.ok((await a.ev(listed('own'))).length > 10); });
  },
  // searching, and what comes from outside
  async () => {
    const slow = {ch: 700, chu: 50}, b = await start({on: {search: async (x, h) => { await nap(slow[x.words] ?? 0); if (x.words === 'fail') return {ok: false, say: 'No answer from <HolyArrs>'}; return {found: x.words === 'zoe' ? ['1404', '999'] : Object.values(h.state.shows).filter(s => s.name.toLowerCase().includes(x.words)).map(s => s.id)}; }},
      change: s => { s.shows['1855'].name = 'Łódź é "<b>quoted</b>"'; s.shows['1855'].poster = ''; s.shows['999'] = {...s.shows['1404'], id: '999', name: 'Zoë', library: false, seen: 0, total: 0}; }});
    await test('odd names stay plain text, and a missing poster gets a letter', async () => { assert.equal(await b.ev(`document.querySelector('${tile('1855')} h3').textContent`), 'Łódź é "<b>quoted</b>"'); assert.equal(await b.ev(`document.querySelector('${tile('1855')} .nopic').textContent`), 'Ł'); });
    await test('typing quickly sends one search, 300 ms after the last key', async () => {
      await b.ev('(i=>{let at;i.addEventListener("input",()=>{at=performance.now()});const {send}=taste;taste.send=a=>{if(a.do==="search")window.took??=performance.now()-at;return send(a)};i.focus()})(document.querySelector("#mine input"))'); for (const c of 'star') { await b.p.type(c); await nap(70); }
      await b.until('window.took>0'); await wait('the search', () => b.did('search').length); const took = await b.ev('Math.round(took)'); assert.ok(took >= 280 && took < 600, `${took} ms`); await nap(400); assert.deepEqual(b.did('search'), [{do: 'search', words: 'star'}]);
    });
    await test('a late answer never replaces a newer one', async () => { await words(b, 'ch'); await wait('the first search', () => b.did('search').at(-1).words === 'ch'); await b.p.type('u'); await wait('the second one', () => b.did('search').at(-1).words === 'chu'); await b.until('!taste.busy'); assert.deepEqual(b.did('search').slice(-2).map(x => x.words), ['ch', 'chu']); assert.ok((await b.ev(listed('own').replace('.own ', ' '))).every(i => b.h.state.shows[i].name.toLowerCase().includes('chu'))); });
    await test('a show of mine that HolyArrs finds by another name counts as mine', async () => { await words(b, 'zoe'); await b.until(`${listed('more')}.length===1`); assert.deepEqual(await b.ev(listed('own')), ['1404']); assert.deepEqual(await b.ev(listed('more')), ['999']); });
    await test('a found show still opens after the program stops sending it', async () => { delete b.h.state.shows['999']; await b.ev('taste.send({do:"state"})'); await b.click(tile('999')); assert.equal(await b.ev('document.querySelector("#win h1").textContent'), 'Zoë'); await b.click('#win [data-a=seen]'); assert.equal(await b.ev('document.querySelectorAll("#win .rate [data-a]").length>2'), true); await b.shut(); });
    await test('a search that fails says why, and Enter tries again', async () => { await words(b, 'fail'); await b.until('document.querySelector("#mine .more").textContent==="No answer from <HolyArrs>"'); const n = b.did('search').length; await b.p.key('Enter'); await wait('another search', () => b.did('search').length > n); await nap(150); assert.equal(b.did('search').length, n + 1); });
    await test('nothing found says so', async () => { await words(b, 'qqqq'); await b.until('/No show/.test(document.querySelector("#mine .more").textContent)'); });
    await test('a screen reader hears how a search goes', async () => {
      assert.equal(await b.ev(heard), 'No show found.'); await words(b, 'star'); assert.equal(await b.ev(heard), 'Looking for more shows...'); await b.until(`${listed('more')}.length>0`); assert.equal(await b.ev(heard), `${(await b.ev(listed('own'))).length + (await b.ev(listed('more'))).length} shows found.`);
      await words(b, 'friends'); await b.until(`${heard}==='1 show found.'`); await words(b, 'fail'); await b.until(`${heard}==='No answer from <HolyArrs>'`); await b.click('#mine [data-f=all]'); assert.equal(await b.ev(heard), '');
      const r = await b.ev('(r=>[r.width,r.height])(document.querySelector("#mine [role=status]").getBoundingClientRect())'); assert.ok(r[0] <= 1 && r[1] <= 1, 'it can be seen'); });
  },
  // a slow HolyArrs
  async () => {
    let now = 0, most = 0; const f = await start({on: {search: async (x, h) => { most = Math.max(most, ++now); await nap(900); now--; return {found: Object.values(h.state.shows).filter(s => s.name.toLowerCase().includes(x.words)).map(s => s.id)}; }}});
    await test('one search at a time, then the newest words', async () => {
      await f.ev('document.querySelector("#mine input").focus()'); for (const c of 'star') { await f.p.type(c); await nap(380); }
      await f.until(`${listed('more')}.length>0`, 4000); await f.until(`!document.querySelector('#mine .more').textContent.includes(taste.t('mine.looking'))`, 4000).catch(() => {}); assert.equal(most, 1); const asked = f.did('search').map(x => x.words); assert.equal(asked[0], 's'); assert.equal(asked.at(-1), 'star'); assert.ok(asked.length < 4, asked.join()); // how many fall between depends on the machine
      assert.ok((await f.ev(listed('own'))).every(i => f.h.state.shows[i].name.toLowerCase().includes('star'))); });
    await test('words taken back while a search is under way: nothing more is asked or shown', async () => { const n = f.did('search').length; await words(f, 'chuck'); await wait('the search', () => f.did('search').length > n); await f.p.type('y'); await nap(350); await f.click('#mine [data-f=loved]'); await nap(900); assert.equal(f.did('search').length, n + 1); assert.equal(await f.ev('document.querySelector("#mine .more").textContent'), ''); });
  },
  // when saving fails, and Plex
  async () => {
    let fails = true; const c = await start({change: s => { s.plex.connected = false; }, on: {answer: () => fails ? {ok: false, say: 'Not now'} : {}, note: (x, h) => { if (fails) return {ok: false, say: 'Not now'}; h.state.answers[x.id].note = x.text; return {understood: []}; }}});
    await test('a rating that fails goes back and says why', async () => { await c.click(tile('764')); await c.click('#win [data-a=loved]'); await c.until(`${said}==="Not now"`); assert.equal(await c.ev(pressed), 'liked'); });
    await test('a note that fails can be sent again', async () => { await c.click('#why'); await c.p.type('nice'); await c.click('#win [data-close]'); await c.until(`${toast}.includes("Not now")`); fails = false; await c.click('#toast button'); await c.until(`${toast}.includes("Note saved")`); assert.equal(c.h.state.answers['764'].note, 'nice'); });
    await test('a note that failed is sent once more when the window closes', async () => { fails = true; await c.click(tile('6127')); await c.click('#why'); await c.p.type('cosy'); await c.click('#win h1'); await c.until(`${said}==="Not now"`); fails = false; await c.shut(); await c.until(`taste.state.answers['6127']?.note==='cosy'&&${toast}.includes("Note saved")`); assert.equal(c.h.state.answers['6127'].note, 'cosy'); });
    await test('the Plex button: connected but not read yet, and earlier ratings that wait', async () => {
      const text = 'document.querySelector("#mine .sync").textContent', set = async x => { Object.assign(c.h.state, x); await c.ev('taste.send({do:"state"})'); }, plex = c.h.state.plex;
      await set({plex: {...plex, connected: true, checked: ''}}); assert.equal(await c.ev(text), 'Plex is not checked yet'); await set({plex: {...plex, problem: 'app.trouble'}, import: {rated: 1, skipped: 0, items: [{id: '764', name: 'Midsomer Murders', answer: 'loved'}], left: []}}); assert.equal(await c.ev(text), 'Your earlier ratings are waiting');
      await set({plex, import: null}); assert.equal(await c.ev(text), 'Plex is not connected'); });
    await test('the Plex button shows how it is, opens its window and keeps its height', async () => {
      const text = 'document.querySelector("#mine .sync").textContent', high = 'document.querySelector("#mine .chips").getBoundingClientRect().top', was = await c.ev(high); assert.equal(await c.ev(text), 'Plex is not connected');
      await c.ev('taste.plexWindow=()=>{window.asked=1}'); await c.click('#mine .sync'); assert.equal(await c.ev('window.asked'), 1);
      c.h.state.plex.connected = true; await c.ev('taste.send({do:"state"})'); assert.equal(await c.ev(text), 'Plex is up to date');
      c.h.state.plex.problem = 'app.recovered'; await c.ev('taste.send({do:"state"})'); assert.equal(await c.ev('document.querySelector("#mine .sync").textContent===taste.t("app.recovered")'), true); assert.equal(await c.ev(high), was);
    });
  },
  // a slow program, and the keyboard
  async () => {
    const e = await start({slow: 300});
    await test('while a rating is on its way: it shows at once, "Saved" waits, and a half-typed note is left alone', async () => {
      await e.click(tile('764')); await e.click('#win [data-a=loved]'); assert.equal(await e.ev(pressed), 'loved'); assert.equal(await e.ev(said), ''); await e.click('#why'); await e.p.type('half a'); await e.until(`${said}==="Saved"`);
      await e.click('#win [data-a=liked]'); assert.equal(await e.ev(said.replace('.trim()', '.includes("Saved")')), false); await e.click('#why'); await e.p.type('nd more'); await e.until(`${said}.startsWith("Saved")`); await nap(400);
      assert.deepEqual(e.did('note').map(x => x.text), ['half a']); await e.shut(); await e.until('taste.state.answers["764"].note==="half and more"'); assert.deepEqual(e.did('answer').map(x => x.answer), ['loved', 'liked']);
    });
    await test('Enter held down on a rating saves once', async () => {
      const n = e.h.actions.length; await e.click(tile('61511')); await e.ev('document.querySelector("#win [data-a=loved]").focus()'); const key = o => e.p.send('Input.dispatchKeyEvent', {key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, ...o});
      for (let i = 0; i < 12; i++) { await key({type: 'keyDown', text: '\r', autoRepeat: i > 0}); await nap(30); } await key({type: 'keyUp'}); await nap(700); assert.deepEqual(plain(e.h.actions.slice(n)), [{do: 'answer', id: '61511', answer: 'loved'}]);
      await e.click('#why'); for (let i = 0; i < 3; i++) await key({type: 'keyDown', text: '\r', autoRepeat: i > 0}); await key({type: 'keyUp'}); assert.equal(await e.ev('document.querySelector("#why").value'), '\n\n\n', 'Enter in the note'); await e.shut(); });
    await test('works by keyboard, and the focus comes back to the poster', async () => { await e.ev(`document.querySelector(${q(tile('1407'))}).focus()`); await e.p.key('Enter'); assert.equal(await e.ev('document.querySelector("#win h1").textContent'), 'Homeland'); await e.shut(); assert.equal(await e.ev('document.activeElement.dataset.mine'), '1407'); });
  },
  // big enough for a finger on a phone held sideways, and an empty list that says what to do
  async () => {
    const g = await start({change: s => { s.mine = []; s.answers = {}; }}, {width: 844, height: 390});
    await test('every filter is 44 pixels high, also on a phone held sideways', async () => { assert.equal(await g.ev('innerWidth'), 844); assert.ok(await g.ev(`[...document.querySelectorAll('#mine .chips button')].every(e=>e.offsetHeight>=44)`)); });
    await test('an empty list says how to fill it', async () => assert.match(await g.ev('document.querySelector("#mine .more").textContent'), /Search above/));
  },
  // HolyArrs puts its own colours on pressed buttons, and its !important wins over the page's
  ...['dark', 'light'].map(theme => () => test('a chosen filter and a chosen rating stand out in HolyArrs: ' + theme, async () => {
    const x = await start({theme}, {dark: theme === 'dark'});
    const seen = where => x.ev(`(${paint})(${q(where)})`);
    const clear = async where => { const [words, page] = await seen(where); assert.ok(words >= 4.5 && page >= 4.5, `${where}: words ${words.toFixed(1)}, against the page ${page.toFixed(1)}`); };
    await clear('#mine [data-f=all]'); await x.click('#mine [data-f=loved]'); await clear('#mine [data-f=loved]'); assert.deepEqual(await seen('#mine [data-f=all]'), [0, 0]);
    await x.click(tile('1404')); await clear('#win [data-a=loved]'); await x.click('#win [data-a=liked]'); await x.until(`${said}==='Saved'`); await clear('#win [data-a=liked]'); assert.deepEqual(await seen('#win [data-a=loved]'), [0, 0]); })),
  // coming back
  async () => {
    await test('filter, scroll and open window come back', async () => {
      const d = await start({change: s => Object.assign(s.place, {filter: 'loved', open: '1404', scroll: 40})}, {height: 420}); assert.deepEqual(await d.ev(on), ['loved']); assert.equal(await d.ev('document.querySelector("#win h1").textContent'), 'Chuck'); assert.equal(await d.ev('Math.round(scrollY)'), 40); assert.equal(await d.ev('taste.here.open'), '1404');
    });
  },
  // coming back to a search
  async () => {
    await test('a search comes back with its open window, also for a show the page did not know yet', async () => {
      const far = {...example().shows['1404'], id: '999', name: 'Star Far', library: false, seen: 0, total: 0};
      const d = await start({change: s => Object.assign(s.place, {words: 'star', open: '999', scroll: 60}), on: {search: async (x, h) => { await nap(200); h.state.shows['999'] = far; return {found: ['1855', '999']}; }}}, {height: 420});
      assert.equal(await d.ev('document.querySelector("#mine input").value'), 'star'); await d.until('document.querySelector("#win h1")?.textContent==="Star Far"'); assert.equal(await d.ev('Math.round(scrollY)'), 60); await d.shut(); await nap(900); assert.deepEqual([d.h.state.place.tab, d.h.state.place.words], ['mine', 'star']);
    });
  },
  ...[['desktop', 1440, 950, true], ['phone', 390, 844, true], ['light', 1440, 950, false], ['phone-light', 390, 844, false]].map(([name, width, height, dark]) => () => test('looks right: ' + name, async () => {
    const d = await start({theme: dark ? 'dark' : 'light'}, {width, height, dark}), fits = `[...document.querySelectorAll('#mine button:not(.sync),#win .btn')].every(e=>e.scrollWidth<=e.clientWidth+1)&&document.documentElement.scrollWidth<=innerWidth`;
    await d.until(`innerWidth===${width}&&[...document.images].every(e=>e.complete||e.getBoundingClientRect().top>innerHeight)`); await nap(100); await d.p.shot(`build/shots/mine-${name}.jpg`); assert.ok(await d.ev(fits), 'something spills over'); const chip = await d.ev(`(()=>{const e=document.querySelector('#mine .chips');e.scrollLeft=40;return e.scrollLeft})()`);
    await d.click(tile('790')); assert.ok(await d.ev(fits), 'the window spills over'); await d.p.shot(`build/shots/mine-window-${name}.jpg`); await d.shut(); await d.ev('taste.send({do:"state"})'); assert.equal(await d.ev(`document.querySelector('#mine .chips').scrollLeft`), chip);
    await words(d, 'the'); await d.until(`${listed('more')}.length>0`); await d.p.shot(`build/shots/mine-search-${name}.jpg`);
  }))
].map(f => f()));
await test('no page errors', async () => assert.deepEqual(opened.flatMap(x => x.p.errors), []));
for (const {h, p} of opened) { p.close(); h.close(); } await br.close(); process.exit(bad ? 1 : 0);
