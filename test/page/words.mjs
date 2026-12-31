// The page's words: which language it speaks, how its file gets here, plurals, numbers, names in both directions, and the choice in My shows.
import {real} from '../../tools/devhost/real.mjs'; import {fake, example, texts, plain} from '../../tools/devhost/fake.mjs'; import {launch, nap} from './browser.mjs'; import assert from 'node:assert/strict'; import fs from 'node:fs';
const F = 'plugin-page-files', br = await launch(), hosts = [], pages = []; let bad = 0;
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
/** Opens the page. o.browser: the browser's own languages, such as 'pl,en'. */
const open = async (o = {}) => {
  const h = await fake(o), p = await br.page(o.browser ? 'about:blank' : h.url, {width: 1200, height: 900}); hosts.push(h); pages.push(p);
  if (o.browser) { await p.send('Emulation.setUserAgentOverride', {userAgent: 'test', acceptLanguage: o.browser}); await p.goto(h.url); }
  await p.until('taste.tab()==="you"&&!!document.querySelector("#you h1")', F, 15000); return [h, p]; };
const files = h => h.files.filter(f => f.startsWith('words-'));
const PL = {'tab.mine': 'Moje seriale', 'mine.find': 'Znajdź serial', 'x.shows.one': '{n} serial', 'x.shows.few': '{n} seriale', 'x.shows.many': '{n} seriali', 'said.want': '{name} jest na liście'};
/** English texts that only this test has. */
const MORE = `Object.assign(taste.texts,{'x.shows.one':'{n} show','x.shows.other':'{n} shows','x.left.one':'{n} left, {name}','x.left.other':'{n} are left, {name}'})`;

await Promise.all([
  test('the browser\'s languages are matched as HolyArrs does it', async () => {
    const [, p] = await open();
    const all = ['en', 'es', 'es-419', 'pt-br', 'pt-pt', 'fr', 'fr-ca', 'zh-cn', 'zh-tw', 'nb', 'nn', 'he', 'id', 'jv', 'fil', 'sr', 'ku', 'ckb', 'de', 'pl', 'ru'];
    const pick = (tags, there = all) => p.ev(`taste.languageFor(${JSON.stringify(tags)},${JSON.stringify(there)})`, F);
    for (const [tag, want] of Object.entries({'pl': 'pl', 'pl-PL': 'pl', 'de-AT': 'de', 'en-GB': 'en', 'pt': 'pt-br', 'pt-BR': 'pt-br', 'pt-PT': 'pt-pt', 'pt-AO': 'pt-pt', 'es': 'es', 'es-ES': 'es', 'es-MX': 'es-419', 'es-419': 'es-419', 'es-US': 'es-419',
      'zh': 'zh-cn', 'zh-CN': 'zh-cn', 'zh-Hans-HK': 'zh-cn', 'zh-TW': 'zh-tw', 'zh-HK': 'zh-tw', 'zh-MO': 'zh-tw', 'zh-Hant': 'zh-tw', 'zh-Hant-TW': 'zh-tw', 'no': 'nb', 'nb-NO': 'nb', 'nn-NO': 'nn', 'fr-CA': 'fr-ca', 'fr-BE': 'fr',
      'iw': 'he', 'in': 'id', 'jw': 'jv', 'tl': 'fil', 'sh': 'sr', 'kmr': 'ku', 'ku-Arab-IQ': 'ckb', 'ku': 'ku', 'xx': 'en'})) assert.equal(await pick([tag]), want, tag);
    assert.equal(await pick(['be', 'ru', 'en']), 'ru', 'the next language of the browser comes before English');
    assert.equal(await pick(['en-US', 'pl']), 'en', 'English first is English');
    assert.equal(await pick(['es-MX'], ['en', 'es']), 'es', 'a near one beats English');
    assert.equal(await pick(['nn'], ['en', 'nb']), 'nb'); assert.equal(await pick(['fr-CA'], ['en', 'fr']), 'fr'); assert.equal(await pick([]), 'en');
  }),
  test('English costs no file, another language one, and it is there before the first draw', async () => {
    const [h, p] = await open(); assert.deepEqual(files(h), []); assert.equal(await p.ev('document.documentElement.lang+document.documentElement.dir+taste.lang', F), 'enltren');
    const [h2, p2] = await open({language: 'pl', words: {pl: PL}}); assert.deepEqual(files(h2), ['words-pl.js']);
    assert.equal(await p2.ev('document.documentElement.lang+taste.lang', F), 'plpl'); assert.equal(await p2.ev('document.querySelector("[data-tab=mine]").textContent', F), 'Moje seriale');
    assert.equal(await p2.ev('document.querySelector("#mine input").placeholder', F), 'Znajdź serial', 'a view was built before the words were there');
    assert.equal(await p2.ev('taste.t("tab.you")', F), 'For you', 'a missing text is English'); assert.deepEqual([...p.errors, ...p2.errors], []);
  }),
  test('the browser decides when nothing was chosen, and the own choice comes first', async () => {
    const words = {pl: PL, de: {'tab.mine': 'Meine Serien'}}, lang = async o => { const [, p] = await open({words, ...o}); return p.ev('taste.lang', F); };
    assert.equal(await lang({browser: 'pl-PL,en'}), 'pl'); assert.equal(await lang({browser: 'pl-PL,en', language: 'de'}), 'de');
    assert.equal(await lang({browser: 'pl-PL,en', language: 'en'}), 'en', 'English can be chosen too'); assert.equal(await lang({browser: 'pl-PL', language: 'gone'}), 'pl', 'a language that is no longer there');
  }),
  test('the language picked in HolyArrs comes before the browser\'s, and after the own choice', async () => {
    const words = {pl: PL, de: {'tab.mine': 'Meine Serien'}, 'pt-br': {'tab.mine': 'Minhas séries'}}, lang = async o => { const [h, p] = await open({words, ...o}); return [await p.ev('taste.lang', F), ...files(h)]; };
    assert.deepEqual(await lang({browser: 'en', lang: 'pl'}), ['pl', 'words-pl.js']); assert.deepEqual(await lang({browser: 'pl', lang: 'en'}), ['en'], 'the browser\'s isn\'t even fetched'); assert.deepEqual(await lang({browser: 'pl', lang: 'pt-br'}), ['pt-br', 'words-pt-br.js']);
    assert.equal((await lang({browser: 'en', lang: 'pl', language: 'de'}))[0], 'de'); assert.deepEqual(await lang({browser: 'pl', lang: 'xx'}), ['pl', 'words-pl.js'], 'one there are no texts for');
    const codes = JSON.parse(fs.readFileSync(new URL('../../internal/lang/languages.json', import.meta.url), 'utf8')).map(l => l.code), [, p] = await open(); assert.equal(codes.length, 100); assert.deepEqual(await p.ev(`${JSON.stringify(codes)}.filter(c=>taste.languageFor([c],${JSON.stringify(codes)})!==c)`, F), [], 'HolyArrs\' codes are ours');
  }),
  test('a file that doesn\'t come is asked for once more, then the page is wholly English', async () => {
    const [h, p] = await open({language: 'he', words: {he: {'tab.mine': 'שלי'}}, lost: 1}); assert.equal(files(h).length, 2); assert.equal(await p.ev('taste.lang+document.documentElement.dir', F), 'hertl');
    const [h2, p2] = await open({language: 'he', words: {he: {'tab.mine': 'שלי'}}, lost: 9}); assert.equal(files(h2).length, 2); assert.equal(await p2.ev('taste.lang+document.documentElement.dir+taste.t("tab.mine")', F), 'enltrMy shows');
  }),
  test('plurals follow the language, and English its own rule', async () => {
    const [, p] = await open({language: 'pl', words: {pl: PL}}); await p.ev(MORE, F);
    assert.deepEqual(await p.ev('[0,1,2,5,12,22,25].map(n=>taste.tn("x.shows",n))', F), ['0 seriali', '1 serial', '2 seriale', '5 seriali', '12 seriali', '22 seriale', '25 seriali']);
    assert.deepEqual(await p.ev('[1,2,5].map(n=>taste.tn("x.left",n,{name:"Dark"}))', F), ['1 left, Dark', '2 are left, Dark', '5 are left, Dark'], 'a plural the language lacks');
  }),
  test('a form that is missing doesn\'t mix two languages', async () => {
    const [, p] = await open({language: 'pl', words: {pl: {'x.shows.one': '{n} serial', 'x.left.other': 'zostało: {n}, {name}'}}}); await p.ev(MORE, F);
    assert.equal(await p.ev('taste.tn("x.shows",5)', F), '5 shows'); assert.equal(await p.ev('taste.tn("x.left",2,{name:"Dark"})', F), 'zostało: 2, Dark');
  }),
  test('values are put in once, and names keep their own direction', async () => {
    const [, p] = await open(), [, r] = await open({language: 'he', words: {he: {'said.want': '{name} ברשימה שלך'}}}), said = (p, name) => p.ev(`taste.t('said.want',{name:${JSON.stringify(name)}})`, F);
    assert.equal(await said(p, '{app} $& {name}'), '{app} $& {name} is on your list'); assert.equal(await said(p, 'Dark'), 'Dark is on your list', 'no marks where nothing can go wrong');
    assert.equal(await said(p, 'שטיסל'), '\u2068שטיסל\u2069 is on your list'); assert.equal(await said(r, 'Dark!'), '\u2068Dark!\u2069 ברשימה שלך');
    assert.equal(await p.ev('taste.t("no.such.text")+taste.t("constructor")', F), 'no.such.textconstructor');
  }),
  test('the name is the same everywhere, unless a language has its own', async () => {
    const [, p] = await open({language: 'pl', words: {pl: PL}}), name = await p.ev('taste.t("app.name")', F); assert.equal(name, await p.ev('taste.texts["app.name"]', F)); assert.ok((await p.ev('taste.t("app.starting")', F)).startsWith(name + ' '));
    const [, q] = await open({language: 'ja', words: {ja: {'app.name': 'よい名前'}}}); assert.ok((await q.ev('taste.t("app.starting")', F)).startsWith('よい名前 '), 'also in a text that is still English'); assert.equal(await q.ev('document.title', F), 'よい名前');
  }),
  test('numbers, dates and lists as the language writes them', async () => {
    const at = async code => { const [, p] = await open({language: code, words: {[code]: {}}}); return p.ev(`(()=>{const d=new Date(2026,11,28,15,4);return [taste.num(2019),taste.num(12345),taste.when(d),taste.list(['A','B','C']),taste.t('{x}',{x:0})]})()`, F); };
    const [year, big, when, list] = await at('de'); assert.equal(year, '2019', 'a year is no 2.019'); assert.equal(big, '12.345'); assert.match(when, /28\.12\.2026/); assert.equal(list, 'A, B und C');
    for (const code of ['fa', 'mr', 'ckb']) assert.match((await at(code))[0], /^2019$/, code + ': HolyArrs writes 0 to 9 in every language');
    assert.match((await at('th'))[2], /2026/, 'the year is the one HolyArrs shows');
    // What the browser knows nothing about is written without words, never in a third language.
    for (const code of ['yo', 'ckb', 'kk']) { const [, , w, l] = await at(code); assert.match(w, /^2026-12-28,? 15:04$/, `${code}: ${w}`); if (code !== 'kk') assert.match(l.replace(/[\u2068\u2069]/g, ''), /^A[,،] B[,،] C$/, `${code}: ${l}`); }
  }),
  test('the program sends keys, and the page makes the words', async () => {
    const state = example(), loved = Object.keys(state.answers).find(id => state.answers[id].answer === 'loved'), rows = state.day.rows; rows[1] = {...rows[1], key: 'rows.more_like', show: loved}; rows[2] = {title: 'An older <b>row</b>', items: rows[2].items};
    const [h, p] = await open({state, language: 'pl', words: {pl: {'rows.theme.spy': 'Szpiedzy', 'rows.more_like': 'Podobne do: {name}', 'note.less.slow': 'mniej powolne', 'app.trouble': 'Nie udało się. {what}'}}, on: {note: () => ({understood: ['spy', 'note.less.slow']}), undo: () => ({ok: false, say: 'app.trouble', with: {what: 'Dysk'}})}});
    assert.deepEqual(await p.ev('[...document.querySelectorAll("#you h2")].map(e=>e.textContent)', F), ['Szpiedzy', 'Podobne do: ' + state.shows[loved].name, 'An older <b>row</b>'], 'and a finished name from an older profile still shows');
    assert.deepEqual(await p.ev(`taste.send({do:'note',id:'${loved}',text:'x'}).then(r=>r.understood)`, F), ['spy', 'mniej powolne']); assert.equal(await p.ev(`taste.send({do:'undo'}).then(r=>r.say)`, F), 'Nie udało się. Dysk'); assert.deepEqual(p.errors, []);
  }),
  test('the choice: every language under its own name, Automatic first', async () => {
    const [h, p] = await open({words: {pl: PL, he: {}}}); await p.click('[data-tab=mine]', F); await p.until('!!document.querySelector("#mine [data-h=speak]")', F);
    const before = await p.ev('document.querySelector("#mine .own").getBoundingClientRect().top', F);
    await p.click('#mine [data-h=speak]', F); await p.until('document.getElementById("win").open', F);
    const l = await p.ev('[...document.querySelectorAll("#win [data-lang]")].map(b=>b.textContent+"|"+b.lang+"|"+(b.getAttribute("aria-pressed")??""))', F); assert.deepEqual(l.slice(0, 2), ['Automatic||true', 'English|en|']); for (const x of ['Polski|pl|', 'עברית|he|']) assert.ok(l.includes(x), x);
    await p.shot('build/shots/words-choice.jpg'); await p.click('#win [data-lang=pl]', F);
    await p.until('taste.lang==="pl"&&taste.tab()==="mine"', F); assert.deepEqual(plain(h.actions), [{do: 'language', language: 'pl', quiet: true}]); assert.equal(await p.ev('opened.at(-1)'), '/add-ons/taste/home');
    await p.until('!!document.querySelector("#mine .own .pc")', F); assert.equal(await p.ev('document.querySelector("#mine .own").getBoundingClientRect().top', F), before); assert.match(await p.ev('document.querySelector("#mine [data-h=speak]").textContent', F), /Polski/);
    await p.click('#mine [data-h=speak]', F); await p.click('#win [data-lang=""]', F); await p.until('taste.lang==="en"&&taste.tab()==="mine"', F); assert.deepEqual(p.errors, []);
  }),
  test('names that come later change nothing that is up', async () => {
    const state = example(), first = state.day.cards.findIndex(c => c.kind === 'pick'), id = state.day.cards[first].id, next = state.day.cards[first + 1].id, poster = state.day.rows[0].items[0].id; state.day.cur = first; state.later = true; state.place.tab = 'you';
    const [h, p] = await open({state, language: 'pl'}), long = 'Bardzo długi polski tytuł, który zajmuje więcej miejsca niż angielski', eng = Object.fromEntries(Object.values(state.shows).map(s => [s.id, {...s}]));
    const places = () => p.ev(`JSON.stringify([...document.querySelectorAll('.hero h1,.hero .ov,.hero .btn,.hero .because span,#you h2,#you h3')].map(e=>{const r=e.getBoundingClientRect();return [r.left,r.top+scrollY,r.width,r.height,e.textContent].join()}))`, F);
    await p.ev(`document.querySelector('#you .rail').scrollLeft=40`, F); const was = await places();
    for (const s of Object.values(h.state.shows)) Object.assign(s, {name: `${long} ${s.id}`, overview: s.overview && 'Polski opis. '.repeat(30)}); h.state.later = false;
    await p.ev(`taste.send({do:'state'})`, F); assert.equal(await places(), was, 'the card or the rows changed');
    await nap(400); await p.click('.hero [data-a=seen]', F); assert.equal(await p.ev('document.querySelector(".hero h1").textContent', F), eng[id].name); await nap(400); await p.click('.hero [data-a=back]', F); assert.equal(await places(), was);
    await p.ev(`taste.send({do:'skip',id:'${id}'})`, F); assert.equal(await p.ev('document.querySelector(".hero h1").textContent', F), `${long} ${next}`, 'the next card has them'); assert.equal(await p.ev(`document.querySelector('#you [data-show="${poster}"] h3').textContent`, F), eng[poster].name);
    await p.click('[data-tab=want]', F); await p.click('[data-tab=you]', F); assert.equal(await p.ev(`document.querySelector('#you [data-show="${poster}"] h3').textContent`, F), `${long} ${poster}`, 'so do the rows after another tab'); assert.equal(await p.ev(`document.querySelector('#you .rail').scrollLeft`, F), 40, 'and keep their scroll');
    await p.click('#you .pc', F); const title = () => p.ev('document.querySelector("#win h1").textContent', F), now = await title(); for (const s of Object.values(h.state.shows)) s.name = 'Later ' + s.id; await p.ev(`taste.send({do:'state'})`, F); await p.click('#win [data-a=seen]', F); assert.equal(await title(), now, 'a window keeps its name'); assert.deepEqual(p.errors, []);
  }),
  test('a page in another language tells the program so, and looks again while names are on their way', async () => {
    const state = example(); state.later = true; const seen = [], [h, p] = await open({state, language: 'pl', on: {state: a => { seen.push(a); return {}; }}}); assert.equal(seen[0].lang, 'pl'); assert.equal(seen[0].open, true);
    await p.until('true', F); for (const end = Date.now() + 7000; seen.length < 2 && Date.now() < end;) await nap(100); assert.equal(seen.length, 2, 'it looked again'); h.state.later = false;
    const calm = []; await open({on: {state: a => { calm.push(a); return {}; }}}); await nap(5600); assert.equal(calm.length, 1, 'nothing to wait for'); assert.equal(calm[0].lang, 'en');
  }),
  test('the dot before a rating stands between two facts, never at the beginning of a line, in both directions', async () => {
    const state = example(), l = Object.values(state.shows).filter(s => s.raters && !state.answers[s.id]).slice(0, 6); for (const s of l) { state.answers[s.id] = {answer: 'want', from: 'page', note: '', understood: []}; s.library = false; } state.want = l.map(s => s.id);
    for (const language of ['en', 'he']) for (const width of [1200, 330]) {
      const [, p] = await open({state: structuredClone(state), language, words: {he: {}}}); await p.send('Emulation.setDeviceMetricsOverride', {width, height: 900, deviceScaleFactor: 1, mobile: false}); await p.until(`innerWidth===${width}`, F); await p.click('[data-tab=want]', F);
      const wrong = await p.ev(`[...document.querySelectorAll('#want .imdb')].map(e=>{const a=e.getBoundingClientRect(),b=e.parentElement.getBoundingClientRect(),first=document.documentElement.dir==='rtl'?a.right>b.right-1:a.left<b.left+1;return [first,e.textContent.startsWith('·')]}).reduce((n,[first,dot])=>[n[0]+first,n[1]+(first===dot)],[0,0])`, F); assert.deepEqual(wrong, [width < 400 ? 6 : 0, 0], `${language}, ${width}: how many begin a line, and how many are wrong`);
    }
  }),
  test('a show without a name', async () => {
    const state = example(), id = state.mine[0]; state.shows[id].name = ''; const [, p] = await open({state, language: 'he', words: {he: {'line.no_name': 'סדרה {id}'}}}); assert.equal(await p.ev(`taste.state.shows['${id}'].name`, F), `סדרה \u2068${id}\u2069`);
  }),
  test('the built addon in Polish: chosen by hand, one file more, and still Polish the next time', async () => {
    const h = await real({people: 'spies', limit: 1e6}), p = await br.page(h.url, {width: 1200, height: 900}), pl = texts('pl'), page = () => h.calls.filter(c => !c.includes('/metadata/')).length; hosts.push(h); pages.push(p);
    await p.until('taste.tab()==="you"&&!!document.querySelector("#you .rail")', F, 15000); await p.click('[data-tab=mine]', F); await p.click('#mine [data-h=speak]', F); await p.click('#win [data-lang=pl]', F);
    await p.until('taste.lang==="pl"&&taste.tab()==="mine"&&!!document.querySelector("#mine .own .pc")', F, 15000); assert.equal(await p.ev('document.querySelector("[data-tab=mine]").textContent', F), pl['tab.mine']);
    await p.click('[data-tab=you]', F); assert.match(await p.ev('document.querySelector(".hero h1").textContent', F), /^PL /, 'the name of a show'); assert.ok(await p.ev('Object.values(taste.state.shows).some(s=>s.overview.startsWith("PL "))', F), 'and descriptions'); const rows = await p.ev('[...document.querySelectorAll("#you h2")].map(e=>e.textContent)', F), names = Object.keys(pl).filter(k => k.startsWith('rows.theme.')).map(k => pl[k]);
    assert.ok(rows.length && rows.every(r => names.includes(r) || r === pl['rows.binge'] || r.startsWith(pl['rows.more_like'].split('{')[0])), rows.join('; '));
    assert.equal(await p.ev(`taste.send({do:'undo',id:'999'}).then(r=>r.say)`, F), pl['line.undo_late'], 'a refusal of the program');
    await nap(700); for (let n = -1; n !== page();) { n = page(); await nap(600); } h.calls.length = 0; await p.goto(h.url); await p.until('taste.lang==="pl"&&!!document.querySelector("#you .rail")', F, 15000); await nap(900); assert.ok(page() < 18, `${page()} calls`); assert.deepEqual(p.errors, []);
  }),
  test('the choice that is already made changes nothing, and one that can\'t be saved says so', async () => {
    const [h, p] = await open({words: {pl: PL}, on: {language: () => ({ok: false, say: 'app.trouble'})}}); await p.click('[data-tab=mine]', F);
    await p.click('#mine [data-h=speak]', F); await p.click('#win [data-lang=""]', F); await p.until('!document.getElementById("win").open', F); assert.deepEqual(h.actions, []);
    await p.click('#mine [data-h=speak]', F); await p.click('#win [data-lang=pl]', F); await p.until(`document.getElementById('toast').textContent.includes(taste.t('app.trouble'))`, F); assert.equal(await p.ev('opened.length'), 0);
  }),
]);
for (const p of pages) p.close(); for (const h of hosts) h.close(); await br.close(); process.exit(bad ? 1 : 0);
