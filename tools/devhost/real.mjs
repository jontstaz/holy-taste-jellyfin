// The built addon in a pretend HolyArrs, for tests of the whole thing. Nothing here leaves this machine.
//   import {real} from './real.mjs'; const h = await real({people: 'spies', slow: 300}); h.url, h.actions, h.bridged, h.state, h.close()
//   node tools/devhost/real.mjs [person] [port]     to use the addon in a browser; the people are in testdata/people.json
// It answers and refuses like HolyArrs 1.4.26 (app/backend/internal/plugins/hooks and internal/accounts there). test/page/hosts.mjs checks it.
import http from 'node:http'; import fs from 'node:fs'; import os from 'node:os'; import zlib from 'node:zlib'; import path from 'node:path'; import crypto from 'node:crypto'; import {execFileSync, spawn} from 'node:child_process'; import {fileURLToPath} from 'node:url'; import {host, limits, request, requests as listed} from './fake.mjs';
const ROOT = path.join(path.dirname(fileURLToPath(import.meta.url)), '../..'), DATA = path.join(ROOT, 'testdata'), nap = ms => new Promise(r => setTimeout(r, ms));
const GREY = Buffer.from('/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAgGBgcGBQgHBwcJCQgKDBQNDAsLDBkSEw8UHRofHh0aHBwgJC4nICIsIxwcKDcpLDAxNDQ0Hyc5PTgyPC4zNDL/wAALCAACAAIBAREA/8QAFAABAAAAAAAAAAAAAAAAAAAACf/EABQQAQAAAAAAAAAAAAAAAAAAAAD/2gAIAQEAAD8AVN//2Q==', 'base64');
const read = folder => fs.readdirSync(path.join(DATA, folder)).map(f => JSON.parse(fs.readFileSync(path.join(DATA, folder, f), 'utf8')));
/** What the addon calls a title: a show by its TMDB number, a movie by m and the number. */
const id = t => (t.kind === 'movie' ? 'm' : '') + t.tmdb_id;
/** Every title the pretend HolyArrs knows, by that id. Those that are only in a similar list or a film series get plain details, so there are as many candidates as on a real server. */
const titles = (() => {
  const l = [...read('shows'), ...read('movies')], all = new Map(l.map(t => [id(t), t])), brief = ({tmdb_id, kind, name, year, poster, backdrop, genres}) => ({tmdb_id, kind, name, year, poster, backdrop, genres});
  const film = (x, more) => { if (!all.has(id(x))) all.set(id(x), {...x, overview: '', keywords: [], runtime_minutes: 80 + x.tmdb_id % 90, status: x.year <= 2026 ? 'Released' : 'Planned', score: 0, votes: 500, in_library: false, never_add: false, ...more, similar: []}); };
  for (const m of l) for (const x of m.collection?.parts ?? []) film(x, {collection: m.collection});
  for (const s of l) for (const x of s.similar) if (x.kind === 'movie') film(x); else if (!all.has(id(x))) all.set(id(x), {...x, overview: '', genres: s.genres, keywords: [], votes: 500, in_library: false, never_add: false, seasons: [{number: 1, episode_count: 10}], similar: []});
  for (const m of l) if (m.tmdb_id > 99e6) for (const x of m.similar) all.get(id(x)).similar.unshift(brief(m)); // nothing real leads to the made-up one
  return all;
})();
/** n more movies, for tests of the load: copies of the real ones, each with a number and a name of its own. For real({more: many(1000)}). */
export const many = n => { const l = [...titles.values()].filter(t => t.kind === 'movie' && t.overview && t.score); return Array.from({length: n}, (_, i) => { const {collection, ...m} = l[i % l.length]; return {...m, tmdb_id: String(99100000 + i), name: `${m.name} (${i + 1})`}; }); };
/** The IMDb id a title has here, and IMDb's file with a rating for each. A show's is made up: from 5.5 to 9.4, and every ninth rated by hardly anyone. So is a movie's, unless its file has one: then TMDB's stands in for it. One that isn't out has none. */
export const imdb = id => 'tt' + (id[0] === 'm' ? '1' + id.slice(1).padStart(7, '0') : String(id).padStart(7, '0'));
export const rated = id => { const n = Number(String(id).replace('m', '')), t = titles.get(String(id)); return t?.score ? {imdb: t.score, raters: t.votes} : t?.kind === 'movie' && t.status !== 'Released' ? {imdb: 0, raters: 0} : {imdb: (55 + n * 7 % 40) / 10, raters: n % 9 ? 500 + n * 37 % 400000 : 5 + n % 400}; };
const ratings = l => zlib.gzipSync('tconst\taverageRating\tnumVotes\n' + [...l.keys()].filter(i => rated(i).raters).map(i => `${imdb(i)}\t${rated(i).imdb.toFixed(1)}\t${rated(i).raters}\n`).join('')), RATINGS = ratings(titles);
/** The permission each call needs, and who may make it from a page: everyone, unless it says more. Anything else is refused. */
const NEEDS = [[/^\w+ \/plugin-hooks\/pages$/, 'pages.add', 'owner'], [/^GET \/plugin-hooks\/users$/, 'requests.users.read', 'owner'], [/^GET \/asks(\/limit)?$/, 'requests.read'], [/^POST \/asks$/, 'requests.change'], [/^GET \/(shows|titles)\/(lookup|owned)$/, 'library.read'],
  [/^GET \/metadata\/(show|movie)\/\d+$/, 'library.metadata.read'], [/^GET \/explore\/row-stats$/, 'discover.explore.read', 'admin'], [/^GET \/explore\/catalog$/, 'discover.explore.read']];
/** Whether a permission is enough for a call that needs another, as in HolyArrs (scopeCovers in internal/accounts): the same one, or one above it with the same verb. So requests.read is enough for requests.users.read. */
const covers = (has, needs) => { const at = has.lastIndexOf('.'); return has === needs || at > 0 && needs.startsWith(has.slice(0, at + 1)) && needs.endsWith(has.slice(at)); };
const PERMISSIONS = JSON.parse(fs.readFileSync(path.join(ROOT, 'holyarrs-plugin.json'), 'utf8')).access.actions;
let built = process.env.TASTE_BUILT;
/** Builds the addon once per run. TASTE_BUILT=1 uses build/taste/ as it is: test/all.sh builds it before the tests that run side by side. */
export function build() {
  if (!built) execFileSync('./build-dev.sh', {cwd: ROOT, env: {...process.env, PATH: `${process.env.PATH}:${os.homedir()}/.local/go/bin`}, stdio: ['ignore', 'ignore', 'inherit']});
  built = '1'; return path.join(ROOT, 'build/taste/plugin');
}
/** The lines of a log that hold something they must not: names of titles or people, answers, keys or addresses outside this machine. */
export function leaks(log, names, secrets = []) {
  const bad = [...names, ...secrets].filter(n => n.length > 3);
  return log.split('\n').filter(l => bad.some(n => l.includes(n)) || /loved|liked|not_for_me|Plex-Token|https?:\/\/(?!127\.0\.0\.1)/i.test(l));
}
/**
 * slow: wait before each answer of HolyArrs to the program, in ms.
 * accounts: who is on the server, [{id, name, role, asks}]. The one with the lowest id is the owner, role is 'admin' or 'member' for the others, and asks are the titles they requested: what two of them have there is one request of both. Left out: only the owner.
 * h.url is the page for the owner, h.as(id) for that account. h.accounts, h.parts and h.asks can be changed while it runs. who: 'member' is short for h.url as a member.
 * people: whose answers in testdata/people.json to begin with, for the owner, or {owner: 'spies', p2: 'space'}. parts: what is switched on, ['show', 'movie']. requests: false switches requests off. permissions: those given, the manifest's when left out. fails: a path, such as '/plugin-hooks/users', where the program gets a 500; h.fails can be changed while it runs.
 * more: titles to add, see many(). env: more of the program's environment, such as {GOMAXPROCS: '1'}. library: ids that are there already. limit: calls a minute; raise it for a test that clicks a lot. minute: how long that is, in ms. Both can be changed while it runs, as h.limit and h.minute.
 * bridge(method, path, body, as) answers the page before the pretend HolyArrs does. plugin: another program to run.
 * Besides what fake() gives: send(action, {who, side}) and file(path, viewer) ask the program directly, for the owner unless they say more. viewer is what HolyArrs says about who is looking, see h.viewer(id); a test that puts its own function in place of h.file hands it on.
 * call(method, path, body, language) asks HolyArrs as the program does, refused lists calls over HolyArrs' limits, calls lists all that count against them (looking up an IMDb id is "... lookup tmdb"), windows how many counted in each minute, base is its address, asked counts the lookups by title, ratings how often IMDb's file was fetched.
 */
export async function real({theme, port, people, slow = 0, who = 'owner', accounts = [{id: 1, name: 'lab'}, ...who === 'owner' ? [] : [{id: 2, name: 'Member', role: who}]], parts = ['show', 'movie'], requests = true, permissions = PERMISSIONS, fails = '', more = [], env = {}, library = ['31631', '62425', '61457', '141', '1399', 'm862', 'm769', 'm348', 'm11'], limit = 600, minute = 60000, bridge, plugin = build()} = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-real-')), token = 'hap_' + crypto.randomBytes(16).toString('hex'), owned = new Set(library), all = more.length ? new Map([...titles, ...more.map(t => [id(t), t])]) : titles;
  const h = {accounts: [...accounts], parts: [...parts], asks: [], actions: [], state: null, refused: [], calls: [], asked: {}, ratings: 0, slow: 0, fails, limit, minute, windows: []}, jobs = [], idle = [], waiting = new Map(), seen = new Set(); let log = '', begun = 0, calls = 0, pages = null, n = 0;
  const known = [...all.values()].sort((a, b) => b.votes - a.votes), there = x => ({...x, in_library: owned.has(id(x))}), on = kind => h.parts.includes(kind);
  const full = t => ({...there(t), similar: t.similar.map(there), ...(t.collection && {collection: {...t.collection, parts: t.collection.parts.map(there)}})});
  const card = ({tmdb_id, kind, name, year, poster, backdrop, overview, genres}) => there({tmdb_id, kind, name, year, poster, backdrop, overview, genres});
  /** One title in a lookup. Only when it was asked for by its number, HolyArrs says the IMDb id and whether there is a series. */
  const found = (t, one) => ({...(t.kind === 'show' && {source: 'tmdb'}), name: t.name, year: t.year, overview: t.overview, ids: {tmdb: t.tmdb_id, ...(one && {imdb: imdb(id(t))})}, poster: t.poster, backdrop: t.backdrop, genres: t.genres, score: t.score, votes: t.votes, ...(t.kind === 'movie' && {never_add: false}), ...(owned.has(id(t)) && {title_id: library.indexOf(id(t)) + 1}),
    ...(one && t.kind === 'movie' && {runtime: t.runtime_minutes, collection_known: true, ...(t.collection && {collection: {id: t.collection.id, name: t.collection.name}})})});
  /** What HolyArrs knows about titles, by path. In another language only the name and the description change; here they begin with its code. */
  const about = (u, language = 'en') => {
    const local = s => language === 'en' ? s : {...s, name: `${language.toUpperCase()} ${s.name}`, overview: s.overview && `${language.toUpperCase()} ${s.overview}`};
    const p = u.pathname.slice('/api/v1'.length), q = u.searchParams, [, kind, n] = p.match(/^\/metadata\/(show|movie)\/(\d+)$/) ?? [], look = {'/shows/lookup': 'show', '/titles/lookup': 'movie'}[p];
    if (kind) { const i = id({kind, tmdb_id: n}); h.asked[i] = (h.asked[i] ?? 0) + 1; return !on(kind) ? [409, {error: 'switched off'}] : all.has(i) ? [200, local(full(all.get(i)))] : [404, {error: 'That title could not be found'}]; }
    if (p === '/titles/owned') return [200, {items: library.map((i, at) => ({kind: i[0] === 'm' ? 'movie' : 'show', tmdb: i.replace('m', ''), id: at + 1, state: 'owned', genres: all.get(i)?.genres ?? []})).filter(x => on(x.kind))}];
    if (look) {
      const w = (q.get('term') ?? '').trim().toLowerCase(), [, by, i] = w.match(/^(tmdb|imdb):(\w+)$/) ?? [], of = known.filter(t => t.kind === look); if (!w) return [400, {error: 'nothing to look for'}];
      return [200, {...(look === 'show' && {source: 'tmdb'}), [look + 's']: by ? of.filter(t => (by === 'tmdb' ? t.tmdb_id : imdb(id(t))) === i).map(t => found(t, true)) : of.filter(t => t.name.toLowerCase().includes(w)).slice(0, 20).map(t => found(t))}];
    }
    if (p === '/explore/catalog') {
      const at = Number(q.get('page') || 1), some = {movies: ['movie'], shows: ['show'], all: ['movie', 'show']}[q.get('type') || 'all']; if (!some) return [400, {error: 'no such type'}];
      const l = known.filter(t => some.includes(t.kind) && on(t.kind) && t.votes >= Number(q.get('votes') || 0)); return [200, {items: l.slice(20 * at - 20, 20 * at).map(card), next: l.length > 20 * at ? at + 1 : 0}];
    }
  };
  /** Who asks: an account, or nobody, when the program does. The owner is the account with the lowest id. */
  const owner = Math.min(...accounts.map(a => a.id)), names = new Map(accounts.map(a => [a.id, a.name])), role = a => a.id === owner ? 'owner' : a.role ?? 'member', person = i => ({id: i, name: names.get(i)});
  const shown = (a, me) => request({...a, by: person(a.by[0]), people: a.by.filter(i => h.accounts.some(p => p.id === i)).map(person), mine: a.by.includes(me)});
  /** Keeps a request like HolyArrs: a second one for the same thing joins the first. A member's waits for approval. */
  const ask = (a, b) => {
    const kind = b?.kind || 'movie', n = b?.id?.match(/^tmdb:(\d{1,12})$/)?.[1], i = id({kind, tmdb_id: n}), t = all.get(i), seasons = [...b?.seasons ?? []].sort((x, y) => x - y), future = !!b?.future_only, quality = b?.quality || 'standard', choice = limits(role(a) === 'admin' || role(a) === 'owner').qualities.movie;
    if (['show', 'movie'].includes(kind) && !on(kind)) return [409, {error: 'switched off', part: kind + 's'}];
    if (!['show', 'movie'].includes(kind) || !n || (kind === 'movie' ? future || seasons.length : future && seasons.length) || !choice.some(q => q.id === quality)) return [400, {error: 'no such request'}];
    const open = h.asks.find(x => x.kind === kind && x.tmdb === n && x.quality === quality);
    if (open) { const already = open.by.includes(a.id); if (!already) open.by.push(a.id); if (!future && open.seasons.length) open.seasons = seasons.length ? [...new Set([...open.seasons, ...seasons])].sort((x, y) => x - y) : []; return [200, {ask: shown(open, a.id), joined: !already, already}]; }
    if (kind === 'movie' && owned.has(i) && quality === 'standard') return [409, {error: 'It is in the library', title_id: library.indexOf(i) + 1, ready: true}];
    if (!t) return [404, {error: 'That title could not be found'}];
    const made = {id: h.asks.length + 1, kind, tmdb: n, name: t.name, year: t.year, poster: t.poster, seasons, future, quality, state: role(a) === 'member' ? 'asked' : 'approved', by: [a.id], at: new Date().toISOString()}; h.asks.push(made); return [201, {ask: shown(made, a.id), joined: false, already: false}];
  };
  for (const a of accounts) for (const i of a.asks ?? []) { const [code] = ask(a, {kind: i[0] === 'm' ? 'movie' : 'show', id: 'tmdb:' + i.replace('m', '')}); if (code > 201) throw new Error(`${a.name} can't have requested ${i}: ${code}`); }
  /** What only accounts know: names and requests. a is the account whose page asks, or nobody for the program. What the owner's page reads, it reads as the addon, so "mine" is empty there. */
  const accountsOf = (m, u, body, a) => {
    const p = u.pathname.slice('/api/v1'.length), me = a && role(a) !== 'owner' ? a : null;
    if (p === '/plugin-hooks/users') return [200, {users: h.accounts.map(({id, name}) => ({id, name})).sort((x, y) => x.name.toLowerCase() < y.name.toLowerCase() ? -1 : 1)}];
    if (p === '/asks/limit') return [200, limits(!!me && role(me) === 'admin')];
    if (p === '/asks' && m === 'POST') return a ? ask(a, body) : [403, {error: 'this is for a person'}];
    if (p === '/asks') return [200, listed(h.asks.filter(x => u.searchParams.get('mine') === '1' || me && role(me) === 'member' ? x.by.includes(me?.id) : true).map(x => shown(x, me?.id)).sort((x, y) => (x.state !== 'asked') - (y.state !== 'asked') || y.id - x.id))];
  };
  const need = (m, p) => { const [, scope, least] = NEEDS.find(([r]) => r.test(`${m} ${p}`)) ?? []; return {scope: scope && permissions.some(p => covers(p, scope)), least, name: scope}; };
  /** Counts a call against HolyArrs' limits for one addon, a minute and at once, and gives the answer when it is one too many. A minute begins with the first call after the last one
   *  was over, and then the count is fresh. A call too many isn't counted itself, one that finds 8 open is (internal/accounts/plugin_tokens.go there). */
  const over = what => {
    h.calls.push(what); const now = Date.now(); if (now - begun >= h.minute) { begun = now; h.windows.push(0); } if (h.windows.at(-1) >= h.limit) { h.refused.push(what + ': over the limit a minute'); return [429, {error: 'this plugin is calling too often; try again in a minute'}]; }
    h.windows[h.windows.length - 1]++; if (calls >= 8) { h.refused.push(what + ': more than 8 at once'); return [429, {error: 'this plugin has too many calls open; try again when one ends'}]; }
  };
  /** Whether what a call of the program is about is switched off. HolyArrs looks at that first, and such a call doesn't count. A page's calls never come past here. */
  const off = p => p === '/shows/lookup' ? !on('show') : p === '/titles/lookup' ? !on('movie') : /^\/(metadata|titles|explore)\//.test(p) ? !h.parts.length : /^\/asks\b/.test(p) && !requests;
  const give = (a, j) => { a.writeHead(200, {'Content-Type': 'application/json'}); a.end(JSON.stringify(j)); };
  const api = http.createServer(async (q, a) => {
    const u = new URL(q.url, 'http://x'), what = `${q.method} ${u.pathname}${u.searchParams.get('term')?.startsWith('tmdb:') ? ' tmdb' : ''}`, say = (code, body) => { if (a.writableEnded || a.destroyed) return; a.writeHead(code, {'Content-Type': 'application/json'}); a.end(body === undefined ? '' : JSON.stringify(body)); };
    if (/\/w\d+\/[\w-]+\.jpg$/.test(u.pathname)) { a.writeHead(200, {'Content-Type': 'image/jpeg'}); return a.end(GREY); }
    if (u.pathname === '/title.ratings.tsv.gz') { h.ratings++; a.writeHead(200, {'Content-Type': 'binary/octet-stream'}); return a.end(all === titles ? RATINGS : ratings(all)); }
    if (q.headers.authorization !== 'Bearer ' + token) { h.refused.push(what + ': no key'); return say(401, {error: 'plugin token not accepted'}); }
    const p = u.pathname.slice('/api/v1'.length), {scope, name} = need(q.method, p); if (off(p)) return say(409, {error: 'switched off'});
    if (!scope) return say(403, {error: `this plugin was not given the ${name ?? 'right'} permission`});
    const no = over(what); if (no) return say(...no);
    calls++; a.once('close', () => { calls--; });
    let body = ''; for await (const c of q) body += c;
    if (u.pathname === '/api/v1/plugin-hooks/pages') {
      if (q.method === 'PUT') { pages = JSON.parse(body); return say(204); }
      if (q.method === 'POST') { const {job, data} = JSON.parse(body), done = waiting.get(job); done?.(data); return done ? say(204) : say(404, {error: 'no such job waiting'}); }
      if (jobs.length) return give(a, jobs.shift());
      const t = setTimeout(() => { idle.splice(idle.indexOf(a), 1); say(204); }, 25000); a.once('close', () => { clearTimeout(t); const i = idle.indexOf(a); if (i >= 0) idle.splice(i, 1); }); return idle.push(a);
    }
    const r = p === h.fails ? [500, {error: 'something went wrong'}] : accountsOf(q.method, u, body && JSON.parse(body)) ?? about(u, q.headers['x-holyarrs-language']); if (h.slow) await nap(h.slow); say(...(r ?? [403, {error: 'no such call'}]));
  });
  await new Promise(r => api.listen(0, '127.0.0.1', r)); const base = `http://127.0.0.1:${api.address().port}`;
  /** What HolyArrs tells the program about who has the page open: only when it may know the people. An account's hidden, such as ['movies'], are the parts it may not see. */
  h.viewer = id => permissions.some(p => covers(p, 'requests.users.read')) ? {id, owner: id === owner, ...(h.accounts.find(a => a.id === id)?.hidden && {hidden: h.accounts.find(a => a.id === id).hidden})} : undefined;
  /** Asks the program for one file of the page, as HolyArrs does: 10 seconds, at most 64 waiting. */
  h.file = (p, viewer = h.viewer(owner)) => new Promise(done => {
    const none = {status: 404, body: ''}; if (path.posix.normalize(p) !== p || p.startsWith('/') || p.startsWith('..') || !pages || jobs.length >= 64) return done(none);
    const job = crypto.randomBytes(8).toString('hex'), end = d => { clearTimeout(t); waiting.delete(job); done({status: d.status, body: Buffer.from(d.body ?? '', 'base64')}); }, t = setTimeout(() => { h.refused.push(p.replace(/^a\/.*/, 'an action') + ': not answered in 10 seconds'); end(none); }, 10000);
    waiting.set(job, end); const j = {id: job, op: 'file', payload: {path: p, ...(viewer && {viewer})}}, a = idle.shift(); a ? give(a, j) : jobs.push(j);
  });
  const read = (p, f) => { // keeps what the program said last, so tests can look at it
    const m = p.match(/^a\/([^/]+)\/([^/]+)\.js$/); if (!m || f.status !== 200) return null;
    const a = JSON.parse(Buffer.from(m[2], 'base64url').toString()), s = f.body.toString(), r = JSON.parse(s.slice(s.indexOf(',') + 1, s.lastIndexOf(')')));
    if (r.state) h.state = r.state; if (r.ok && a.do === 'place' && h.state) h.state.place = a.place; return {op: m[1], a, r};
  };
  /** Sends one action past the page, for the owner's shows unless it says who and side. The same op twice is the same action; an op alone may stand in place of the second argument. */
  h.send = async (action, o = {}) => { const {who = 'owner', side = 'show', op = `test-${++n}`} = typeof o === 'string' ? {op: o} : o, p = `a/${op}/${Buffer.from(JSON.stringify({side, ...action})).toString('base64url')}.js`; return read(p, await h.file(p, h.viewer(who === 'owner' ? owner : Number(who.slice(1)))))?.r ?? {ok: false, lost: true}; };
  /** The account whose page is at an address of host(). */
  const at = as => Number(as || (who === 'owner' ? owner : 2));
  const program = {file: async (p, as) => {
    const f = await h.file(p, h.viewer(at(as))), x = read(p, f); if (x && !seen.has(x.op)) { seen.add(x.op); if (x.a.do !== 'place' && x.a.do !== 'state') h.actions.push(x.a); }
    return f;
  }};
  /** A call from the page. Both must be allowed to make it, the addon and the person. If not, the frame says 403 without a word, and it doesn't count. */
  const page = async (m, where, b, as) => {
    const u = new URL(where, base), p = u.pathname.slice('/api/v1'.length), a = h.accounts.find(x => x.id === at(as)), {scope, least} = need(m, p), mine = () => bridge?.(m, where, b, as);
    if (!a || !scope || least && role(a) !== 'owner' && role(a) !== least) return await mine() ?? {status: 403, body: null};
    const no = over('the page'); if (no) return {status: no[0], body: no[1]};
    calls++; try { const own = await mine(); if (own) return own; const [status, body] = p === '/plugin-hooks/pages' ? [404, {error: 'no such job waiting'}] : p === '/explore/row-stats' ? [200, {days: 30, rows: []}] : accountsOf(m, u, b, a) ?? about(u); return {status, body}; } finally { calls--; }
  };
  const child = spawn(plugin, {cwd: dir, stdio: ['ignore', 'pipe', 'pipe'], env: {PATH: process.env.PATH, HOME: dir, HOLYARRS_PLUGIN_TARGET: base, HOLYARRS_PLUGIN_TOKEN: token, HOLYARRS_PLUGIN_DATA: dir, HOLYARRS_PLUGIN_SETTING_PLEX_URL: '', HOLYARRS_PLUGIN_SETTING_JELLYFIN_URL: '', HOLYARRS_PLUGIN_SETTING_SCROB_URL: '', TASTE_IMAGE_BASE: base, TASTE_PLEXTV_BASE: base, TASTE_IMDB_BASE: base, ...env}});
  for (const o of [child.stdout, child.stderr]) o.on('data', d => { log += d; }); const gone = new Promise(r => child.once('exit', r)), clean = () => { child.kill('SIGKILL'); fs.rmSync(dir, {recursive: true, force: true}); };
  child.on('error', e => { log += e.message; }); process.once('exit', clean);
  const outer = await host({program, theme, port, bridge: page});
  h.as = i => { if (!h.accounts.some(a => a.id === i)) throw new Error('no such account: ' + i); return `${outer.url}as/${i}/`; };
  /** One call as the program makes it. */
  h.call = async (method, p, body, language) => { const r = await fetch(base + '/api/v1' + p, {method, headers: {Authorization: 'Bearer ' + token, ...(language && {'X-HolyArrs-Language': language})}, body: body && JSON.stringify(body)}); return {status: r.status, body: await r.json().catch(() => null)}; };
  h.close = async () => { child.kill('SIGTERM'); const t = setTimeout(() => { h.refused.push('did not stop in 5 seconds'); child.kill('SIGKILL'); }, 5000); if (child.exitCode === null && child.signalCode === null && child.pid) await gone; clearTimeout(t); outer.close(); api.closeAllConnections(); api.close(); process.off('exit', clean); clean(); };
  try {
    for (const end = Date.now() + 10000; !pages || !idle.length; await nap(20)) if (Date.now() > end || child.exitCode !== null) throw new Error('the addon did not start: ' + log.slice(-500));
    for (const [who, name] of Object.entries(typeof people === 'string' ? {owner: people} : people ?? {})) await begin(h, name, who); h.actions.length = 0; h.slow = slow;
  } catch (e) { await h.close(); throw e; }
  return Object.assign(h, {url: outer.url, base, bridged: outer.bridged, data: dir, log: () => log, leaks: () => leaks(log, [...known, ...accounts].map(s => s.name), [token]), memory: () => Math.round(Number(fs.readFileSync(`/proc/${child.pid}/status`, 'utf8').match(/VmRSS:\s+(\d+)/)[1]) / 1024)});
}
/** Gives one of the made-up people's answers the way the page does: look the title up, answer it. Then waits for picks that count them, on each side with answers. */
async function begin(h, name, who) {
  const p = JSON.parse(fs.readFileSync(path.join(DATA, 'people.json'), 'utf8')).find(x => x.name === name); if (!p) throw new Error('nobody is called ' + name);
  for (const side of ['show', 'movie']) {
    const l = Object.entries(p.answers).filter(([id]) => (id[0] === 'm') === (side === 'movie')); if (!l.length) continue;
    const must = async a => { const r = await h.send(a, {who, side}); if (!r.ok) throw new Error(`${a.do} failed: ${r.say ?? 'no answer'}`); return r; };
    await must({do: 'state', zone: Intl.DateTimeFormat().resolvedOptions().timeZone}); // the browser's own, or the page would begin another day
    for (const [id, answer] of l) { if (!h.state.shows[id]) await must({do: 'search', words: titles.get(id).name}); await must({do: 'answer', id, answer, quiet: true}); }
    for (let i = 0; ; i++, await nap(100)) { const {state: s} = await must({do: 'state'}); if (!s.building && s.day.fresh) await must({do: 'new-picks'}); else if (!s.building && s.day.cards.length) break; if (i === 700) throw new Error('no picks after 70 seconds'); }
  }
}
if (process.argv[1] === fileURLToPath(import.meta.url)) { const h = await real({people: process.argv[2], port: Number(process.argv[3] || 0)}); console.log(h.url, 'and', h.url + '?theme=light'); process.on('SIGINT', async () => { console.log('\n' + h.log()); await h.close(); process.exit(); }); }
