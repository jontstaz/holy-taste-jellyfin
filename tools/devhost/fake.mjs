// A pretend HolyArrs with a pretend program behind it, for page tests. It frames the page exactly as HolyArrs 1.4.22 does.
//   import {fake} from './fake.mjs'; const h = await fake({state}); h.url, h.actions, h.bridge, h.state, h.close()
//   node tools/devhost/fake.mjs [port]     to look at the page in a browser on this machine
import http from 'node:http'; import fs from 'node:fs'; import path from 'node:path'; import crypto from 'node:crypto'; import {fileURLToPath} from 'node:url';
const ROOT = path.join(path.dirname(fileURLToPath(import.meta.url)), '../..'), WEB = path.join(ROOT, 'internal/pages/web'), LANG = path.join(ROOT, 'internal/lang');
export const CSP = "sandbox allow-scripts allow-forms; default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self' data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'";
/** Every text of a language, as it is written. */
export const texts = (code = 'en') => Object.assign({}, ...fs.readdirSync(path.join(LANG, code)).map(f => JSON.parse(fs.readFileSync(path.join(LANG, code, f), 'utf8'))));
const KNOWN = [...JSON.parse(fs.readFileSync(path.join(LANG, 'languages.json'), 'utf8')), {code: 'en-xa', name: 'Pretend'}, {code: 'ar-xb', name: 'Pretend, right to left', rtl: true}]; // the last two: see pretend.mjs
const data = f => JSON.parse(fs.readFileSync(path.join(ROOT, 'testdata', f), 'utf8'));
/** A whole state to begin with: the side of shows as testdata/state.json has it, or the side of movies, made from the answers of "both" in testdata/people.json. */
export const example = (side = 'show') => side === 'movie' ? movies() : data('state.json');
function movies() {
  const s = data('state.json'), {answers: given} = data('people.json').find(p => p.name === 'both'), own = Object.keys(given).filter(i => i[0] === 'm'), by = a => own.filter(i => given[i] === a), loved = by('loved'), saw = ['m157336', 'm1542'];
  const pick = (id, ...because) => ({id, kind: 'pick', why: 'loved', because}), how = id => ({id, kind: 'how', why: '', because: []}), row = (key, because, ...l) => ({key, items: l.map(i => pick(i, because))});
  // The last pick has its reason on the other side: a show that was loved and shares three themes with it.
  const day = {cards: [pick('m348', 'm679'), how(saw[0]), pick('m335984', 'm78'), pick('m644', 'm10681', 'm2048'), pick('m129', 'm10681'), how(saw[1]), pick('m18', 'm78'), pick('m17431', '67198')], cur: 0, skipped: [], fresh: false, date: s.day.date,
    rows: [row('rows.theme.robot', 'm2048', 'm5548', 'm198184', 'm177572', 'm10386', 'm2605'), row('rows.theme.space', 'm286217', 'm1272', 'm16320', 'm13475', 'm926', 'm49047'), {...row('rows.more_like', 'm603', 'm604', 'm218', 'm149', 'm118340'), show: 'm603'}]};
  const items = [...day.cards, ...day.rows.flatMap(r => r.items)], want = ['m62', 'm329865', 'm1396'], ids = new Set([...own, ...want, ...items.flatMap(c => [c.id, ...c.because])]), shows = {}, answers = {};
  for (const id of ids) {
    if (id[0] !== 'm') { shows[id] = {kind: 'show', minutes: 0, ...s.shows[id]}; answers[id] = {answer: 'loved', from: 'page', note: '', understood: []}; continue; }
    const m = data(`movies/${id.slice(1)}.json`), seen = saw.includes(id) || loved.includes(id) ? 1 : 0; shows[id] = {id, kind: 'movie', name: m.name, year: m.year, seasons: 0, minutes: m.runtime_minutes, overview: m.overview, poster: m.poster, backdrop: m.backdrop, library: ['m62', 'm78', 'm348'].includes(id), seen, total: seen, binged: false, imdb: m.score, raters: m.votes};
    if (given[id] || want.includes(id)) answers[id] = {answer: want.includes(id) ? 'want' : given[id], from: 'page', note: '', understood: []};
  }
  return {...s, day, shows, answers, want, requested: {m329865: 'all'}, mine: [...saw, ...['loved', 'liked', 'disliked', 'dropped', 'not_for_me'].flatMap(a => by(a).filter(i => !want.includes(i)).sort((x, y) => shows[x].name < shows[y].name ? -1 : 1))]};
}
/** Actions without who sent them and for which side, for comparing. test/page/kit.mjs sees to it that every action says so. */
export const plain = l => l.map(({side, ...a}) => a);
/** A request as HolyArrs 1.4.22 shows it. people: who is on it, {id, name}. by: who asked first. For a movie, seasons is an empty list. */
export const request = ({id = 1, kind = 'movie', tmdb = '', name = '', year, poster = '', seasons = [], future = false, quality = 'standard', state = 'asked', people, by = people[0], at = new Date().toISOString(), mine = true}) => ({id, kind, tmdb_id: tmdb, ref: 'tmdb:' + tmdb, seasons, episodes: [], future_only: future, four_k: quality === '4k', quality, quality_name: '', albums: [], name, year, poster, state, state_label: state === 'asked' ? 'Waiting for approval' : 'Approved',
  asked_by: by, asked_at: at, people: people.map(p => ({...p, asked_at: at})), auto_approved: state === 'approved', mine, via_plugin: 'taste'});
/** The list a call for requests gives. */
export const requests = asks => ({asks, counts: {pending: asks.filter(a => a.state === 'asked').length, processing: asks.filter(a => a.state === 'approved').length, done: 0, failed: 0, turned_down: 0}, total: asks.length});
/** What may be asked for, and in which quality. HolyArrs offers 4K only to someone who may have it: an admin. The owner's own calls from a page run as the addon's, so not even the owner gets the choice there. */
export const limits = admin => { const no = admin ? {per_week: 0, used: 0, left: 0, no_limit: true} : {per_week: 10, used: 0, left: 10, no_limit: false}, some = [{id: 'standard', name: '', extra: false, pick_rules_id: 0}, ...admin ? [{id: '4k', name: '', extra: true, pick_rules_id: 2}] : []]; return {no_limit: admin, movies: no, shows: no, music: no, pick_many: false, four_k: {movie: admin, show: admin}, qualities: {movie: some, show: some}}; };
// The colours of HolyArrs 1.4.16 (app/frontend/src/lib/core/tokens.css there).
const DARK = '--ha-bg:#0b0b0c;--ha-surface:#161618;--ha-surface-2:#1e1e21;--ha-surface-3:#2a2a2e;--ha-line:rgb(255 255 255/.09);--ha-line-strong:rgb(255 255 255/.18);--ha-text:#f5f5f7;--ha-text-muted:#a1a1a6;--ha-accent:#ff453a;--ha-accent-fill:#d42d24;--ha-accent-text:#ff453a;--ha-on-accent:#000;--ha-good:#2d8449;--ha-warn:#ffb340;--ha-radius:12px';
const LIGHT = '--ha-bg:#fff;--ha-surface:#fff;--ha-surface-2:#f2f2f4;--ha-surface-3:#e9e9ec;--ha-line:rgb(0 0 0/.08);--ha-line-strong:rgb(0 0 0/.16);--ha-text:#1d1d1f;--ha-text-muted:#6e6e73;--ha-accent:#e5352b;--ha-accent-fill:#d42d24;--ha-accent-text:#cf2c23;--ha-on-accent:#fff;--ha-good:#248a3d;--ha-warn:#b25000;--ha-radius:12px';
// What HolyArrs puts into every page for pressed and chosen buttons (app/backend/internal/plugins/hooks/page_theme.go). In a layer !important wins over the page's own.
const KIT = (m => `@layer holyarrs{${['pressed', 'selected', 'checked'].map(a => `:where(button,a,[role=tab],[role=radio],[role=button])[aria-${a}=true]`)}{border-color:${m(35)}!important;outline-color:${m(35)}!important;background-color:${m(10)}!important;color:var(--ha-text,CanvasText)!important}}`)(n => `color-mix(in srgb,var(--ha-text,CanvasText) ${n}%,transparent)`);
const type = f => ({'.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.jpg': 'image/jpeg', '.png': 'image/png'}[path.extname(f)] ?? 'application/octet-stream');
/** The page's outer frame, like HolyArrs' own: a fresh address on each open, calls by message. */
export const shell = (theme, bar = 48, lang = '') => `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><style>html,body{color-scheme:${theme};margin:0;height:100%;background:${theme === 'light' ? '#fff' : '#0b0b0c'}}#bar{height:${bar}px}iframe{border:0;width:100%;height:calc(100% - ${bar}px);display:block}</style></head><body><div id="bar"></div><iframe id="f" sandbox="allow-scripts allow-forms"></iframe><script>
const f=document.getElementById('f'),as=location.pathname.match(/^\\/as\\/\\d+/)?.[0]??'';let at='';window.opened=[];
async function open_(p){at=p;const r=await(await fetch(as+'/open?page='+encodeURIComponent(p),{method:'POST'})).json();f.src=r.url+'?theme=${theme}${lang && '&lang=' + lang}'}
addEventListener('message',async e=>{const d=e.data;if(e.source!==f.contentWindow||e.origin!=='null'||!d||d.id===undefined)return;const say=m=>f.contentWindow.postMessage({id:d.id,...m},'*');
if(typeof d.open==='string'){const ok=/^\\/(?:(?:library|downloads|requests|calendar|explore|popular|search)(?:\\/[A-Za-z0-9_-]+)*|(?:title|music|people|plugins|add-ons)(?:\\/[A-Za-z0-9_-]+)+)$/.test(d.open)&&navigator.userActivation?.isActive!==false;say({status:ok?200:400,body:null});if(!ok)return;opened.push(d.open);const m=d.open.match(/^\\/add-ons\\/taste\\/([a-z0-9-]+)$/);if(m){if(m[1]!==at)history.pushState({p:m[1]},'',as+d.open);open_(m[1])}else{history.pushState({x:1},'',as+d.open);f.src='about:blank';at=''}return}
const r=await(await fetch(as+'/call',{method:'POST',body:JSON.stringify({method:d.method,path:d.path,body:d.body})})).json();if(r)say(r)});
addEventListener('popstate',e=>{if(!e.state?.x)open_(e.state?.p||'home')});open_('home')</script></body></html>`;
/** program: {file(path, as) -> {status, body}}. bridge(method, path, body, as) -> {status, body} or null for no answer. The page at /as/<n>/ is
 *  the one account n has open: as is that number then, and '' for the page at /. */
export async function host({program, bridge, theme = 'dark', lang = '', port = 0}) {
  const open = new Map(), h = {bridged: []}; // the addresses that were given out, and to whom. HolyArrs keeps each one alive for as long as its page is open
  const srv = http.createServer(async (q, a) => {
    const u = new URL(q.url, 'http://x'), [, as = '', at] = u.pathname.match(/^(?:\/as\/(\d+))?(\/.*)$/), read = async () => { let b = ''; for await (const c of q) b += c; return b; };
    const send = (code, body, head = {}) => { a.writeHead(code, {'Cache-Control': 'no-store', ...head}); a.end(body); };
    try {
      if (at === '/open') { const t = 'hms_' + crypto.randomBytes(12).toString('hex'); open.set(t, as); return send(200, JSON.stringify({url: `/api/v1/plugin-page-files/${t}/index.html`})); }
      if (at === '/call') { const c = JSON.parse(await read()); h.bridged.push(as ? {...c, as} : c); const r = await bridge(c.method, c.path, c.body, as); return send(200, JSON.stringify(r ?? null)); }
      const m = at.match(/^\/api\/v1\/plugin-page-files\/([^/]+)\/(.+)$/);
      if (m) {
        const p = decodeURIComponent(m[2]), f = open.has(m[1]) ? await program.file(p, open.get(m[1])) : {status: 404, body: ''};
        let body = f.body; if (f.status !== 200) return send(404, 'gone');
        if (p.endsWith('.html')) { const md = u.searchParams.get('theme') === 'light' ? 'light' : 'dark'; body = String(body).replace(/<head>/, `<head><style>${KIT}:root{${md === 'light' ? LIGHT : DARK}}html,body{background:transparent}</style><script>document.documentElement.dataset.haMode='${md}'</script>`); }
        return send(200, body, {'Content-Security-Policy': CSP, 'Content-Type': type(p), 'X-Content-Type-Options': 'nosniff', 'Cross-Origin-Resource-Policy': 'cross-origin', 'Access-Control-Allow-Origin': '*', 'Referrer-Policy': 'no-referrer'});
      }
      send(200, shell(u.searchParams.get('theme') || theme, undefined, lang), {'Content-Type': 'text/html; charset=utf-8'});
    } catch (e) { send(500, String(e)); }
  });
  await new Promise(r => srv.listen(port, '127.0.0.1', r));
  return Object.assign(h, {url: `http://127.0.0.1:${srv.address().port}/`, close: () => { srv.closeAllConnections(); srv.close(); }});
}
// One grey picture for every address, so tests need no network.
const GREY = Buffer.from('/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAgGBgcGBQgHBwcJCQgKDBQNDAsLDBkSEw8UHRofHh0aHBwgJC4nICIsIxwcKDcpLDAxNDQ0Hyc5PTgyPC4zNDL/wAALCAACAAIBAREA/8QAFAABAAAAAAAAAAAAAAAAAAAACf/EABQQAQAAAAAAAAAAAAAAAAAAAAD/2gAIAQEAAD8AVN//2Q==', 'base64');
/** The pretend program: keeps the state in memory and answers every action in docs/contract.md simply. It serves the page's files one by one.
 *  language: the person's own choice. words: {code: texts} are languages only this test has, or other texts for one that is there. lost: how many times the file of a language doesn't come. files lists the files that were asked for.
 *  who: whose page it is, as HolyArrs tells the program: 'owner', 'p2' and so on, or '' when it doesn't say. Then every action is refused, as the real program does.
 *  state is the side of shows and movies the other one, or either alone; the page opens on side. h.state is the side that is open, h.sides has both.
 *  lang is the language picked in HolyArrs, as its page addresses say it; language the person's own choice here.
 *  pics('w342/a.jpg') gives a picture, null when there is none, or undefined when it can't be had now. pictures lists what each file of pictures asked for. */
export async function fake({state, movies = state?.side === 'movie' ? state : example('movie'), who = 'owner', side = state?.side || 'show', theme, lang, port, slow = 0, on = {}, bridge, pics = () => GREY, language = '', words = {}, lost = 0} = {}) {
  const sides = {show: !state || state.side === 'movie' ? example() : state, movie: movies}, h = {get state() { return sides[side]; }, set state(s) { sides[side] = s; }, sides, language, actions: [], pictures: [], files: [], seen: new Map()}, S = () => h.state;
  const next = () => { const d = S().day; for (let k = 1; k <= d.cards.length; k++) { const i = (d.cur + k) % (d.cards.length || 1); if (!S().answers[d.cards[i]?.id] && !d.skipped.includes(d.cards[i]?.id)) { d.cur = i; return; } } d.cur = d.cards.length; };
  let before = null; const undo = on => { for (const s of Object.values(sides)) s.undo = on; }, keep = () => { before = {side, was: structuredClone({answers: S().answers, want: S().want, day: S().day})}; undo(true); };
  const RATED = ['loved', 'liked', 'disliked', 'dropped', 'not_for_me'];
  const act = {
    state: () => ({}), language: a => { h.language = a.language; return {}; }, place: a => { S().place = a.place; return {}; },
    answer: a => { keep(); S().answers[a.id] = {answer: a.answer, from: 'page', note: S().answers[a.id]?.note ?? '', understood: []}; S().want = S().want.filter(i => i !== a.id); if (a.answer === 'want') S().want.unshift(a.id); if (RATED.includes(a.answer) && !S().mine.includes(a.id)) S().mine.push(a.id); if (S().day.cards[S().day.cur]?.id === a.id) next(); return {}; },
    skip: a => { keep(); S().day.skipped.push(a.id); next(); return {}; }, undo: () => { if (before) Object.assign(sides[before.side], before.was); before = null; undo(false); return {}; },
    go: a => { S().day.cur = a.n; return {}; }, clear: a => { keep(); delete S().answers[a.id]; S().want = S().want.filter(i => i !== a.id); return {}; },
    note: a => { const e = S().answers[a.id] ??= {answer: '', from: 'page'}; e.note = a.text; e.understood = /spy/.test(a.text) ? ['spy'] : []; return {understood: e.understood}; },
    'new-picks': () => { S().day.fresh = false; return {}; }, requested: a => { S().requested[a.id] = a.what; return {}; },
    search: a => ({found: Object.values(S().shows).filter(s => (s.kind ?? 'show') === side && s.name.toLowerCase().includes(a.words.toLowerCase())).map(s => s.id)}),
    first: a => { for (const i of a.loved) act.answer({id: i, answer: 'loved'}); S().first = false; return {}; }, 'import-add': () => { for (const i of S().import.items) S().answers[i.id] = {answer: i.answer, from: 'import', note: '', understood: []}; S().import = null; return {}; },
    'plex-start': () => { S().plex.code = 'K7QF'; return {}; }, 'plex-check': () => { Object.assign(S().plex, {code: '', connected: true}); S().day.fresh = true; return {}; }, 'plex-now': () => ({}), 'plex-disconnect': () => { S().plex.connected = false; return {}; },
    'jellyfin-start': () => { for (const s of S().jellyfin.servers) s.code = 'QK7QF'; return {}; }, 'jellyfin-check': () => { for (const s of S().jellyfin.servers) delete s.code; Object.assign(S().jellyfin, {connected: true, checked: '2026-12-27T20:00:00Z'}); S().day.fresh = true; return {}; }, 'jellyfin-now': () => ({}), 'jellyfin-disconnect': () => { Object.assign(S().jellyfin, {connected: false, checked: ''}); return {}; },
    'scrob-start': () => { for (const s of S().scrob.servers) Object.assign(s, {code: 'ABCD-EFGH', link: 'http://scrob:7330/link?code=ABCD-EFGH'}); return {}; }, 'scrob-check': () => { for (const s of S().scrob.servers) { delete s.code; delete s.link; } Object.assign(S().scrob, {connected: true, checked: '2026-12-27T20:00:00Z'}); S().day.fresh = true; return {}; }, 'scrob-now': () => ({}), 'scrob-disconnect': () => { Object.assign(S().scrob, {connected: false, checked: ''}); return {}; },
  };
  const program = {async file(p) {
    if (!p.startsWith('a/')) h.files.push(p);
    const there = KNOWN.filter(l => words[l.code] || fs.existsSync(path.join(LANG, l.code)));
    if (p === 'texts.js') return {status: 200, body: `taste.texts=${JSON.stringify(texts())};taste.languages=${JSON.stringify(there.map(l => [l.code, l.name]))};taste.choice=${JSON.stringify(h.language)};`};
    const other = there.find(l => p === `words-${l.code}.js`);
    if (other) return lost-- > 0 ? {status: 404} : {status: 200, body: `taste.speak(${JSON.stringify(other.code)},${JSON.stringify(words[other.code] ?? texts(other.code))},${!!other.rtl});`};
    const some = p.match(/^pics\/(w\d+)\/([\w.~-]+)\.js$/);
    if (some) {
      const l = some[2].split('~'); h.pictures.push(l.map(f => `${some[1]}/${f}`)); const got = l.map(f => [f, pics(`${some[1]}/${f}`)]).filter(([, b]) => b !== undefined).map(([f, b]) => [f, b && 'data:image/jpeg;base64,' + b.toString('base64')]);
      return {status: 200, body: `taste.reply(${JSON.stringify(p.slice(0, -3))},${JSON.stringify(Object.fromEntries(got))});`};
    }
    const m = p.match(/^a\/([^/]+)\/([^/]+)\.js$/);
    if (m) {
      const a = JSON.parse(Buffer.from(m[2], 'base64url').toString()); if (slow) await new Promise(r => setTimeout(r, slow));
      if (!who) return {status: 200, body: `taste.reply(${JSON.stringify(m[1])},{"ok":false,"say":"app.trouble"});`};
      if (sides[a.side]) side = a.side; const now = () => ({sides: ['show', 'movie'], ...S(), who, owner: who === 'owner', side});
      let r = h.seen.get(m[1]); if (!r) { if (a.do !== 'place' && a.do !== 'state') h.actions.push(a); r = {ok: true, ...(on[a.do] ? await on[a.do](a, h) : act[a.do]?.(a) ?? {ok: false, say: 'unknown'})}; h.seen.set(m[1], r); }
      return {status: 200, body: `taste.reply(${JSON.stringify(m[1])},${JSON.stringify(a.quiet ? r : {...r, state: now()}).replaceAll('<', '\\u003c')});`};
    }
    const f = path.join(WEB, p); return f.startsWith(WEB) && fs.existsSync(f) ? {status: 200, body: fs.readFileSync(f)} : {status: 404};
  }};
  const answers = bridge ?? (() => null), me = {id: Number(who.slice(1)) || 1, name: 'lab'}, h2 = await host({program, theme, lang, port, bridge: async (m, p, b) => await answers(m, p, b) ?? (p === '/api/v1/asks/limit' ? {status: 200, body: limits(true)} : m === 'POST' && p === '/api/v1/asks' ? {status: 201, body: {ask: request({...b, id: 1, tmdb: b.id.slice(5), future: b.future_only, people: [me]}), joined: false, already: false}}
    : {status: 404, body: null})});
  return Object.assign(h, {url: h2.url, bridged: h2.bridged, close: h2.close});
}
if (process.argv[1] === fileURLToPath(import.meta.url)) { const h = await fake({port: Number(process.argv[2] || 0)}); console.log(h.url, 'and', h.url + '?theme=light'); }
