// A pretend plex.tv and a pretend Plex server at one address, for page tests. It only ever answers; nothing can be changed on it.
//   import {plex} from './plex.mjs'; const p = await plex(); p.url, p.type(), p.requests, p.close()
// Use p.url both in place of https://plex.tv and as the Plex address in the settings.
// type() counts the code that was given last as typed. With {typed: true} every code counts as typed at once.
// Others the server is shared with: plex({accounts: {ada: {movies: [{id: 603, ago: 2, rating: 10}]}}}), then p.type('ada'), or p.type('ada', 'K7QF') when more than one code is out.
// Everyone sees what they watched and rated themselves. A list that isn't given is the owner's, with nothing watched. {typed: 'ada'} is possible too.
// A second server: const b = await plex({machine: 'machine-box', token: 'server-box', library: [{id: 1404, seen: 3, ago: 1, perDay: 3}]}), and plex({also: [b]}) for the first one, so that plex.tv knows both.
// Only its owner and the accounts named there may use a server, so one of two can be out of reach for somebody.
// near: false for one that isn't at home; ways: its connections, as plex.tv lists them; name: what its owner calls it.
// tls: {key, cert} for a server that speaks https, see certificate(). box: false for plex.tv alone, which has no server itself.
import http from 'node:http'; import https from 'node:https'; import {execFileSync} from 'node:child_process'; import net from 'node:net'; import fs from 'node:fs'; import path from 'node:path'; import {fileURLToPath} from 'node:url';
const details = (kind, id) => { const f = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../testdata', kind, id + '.json'); return fs.existsSync(f) ? JSON.parse(fs.readFileSync(f, 'utf8')) : null; };
const ACCOUNT = 'account-example', SERVER = 'server-example', MACHINE = 'machine-home', CODES = ['K7QF', 'M3XW', 'T9RB'];
const DAY = 86400, HOUR = 3600;
// What is on the server. have: seasons on it (all when missing). seen: episodes watched, from the start. ago: days since the last one.
// perDay: how many on one day. rating: the show's own. each: ratings of the first episodes. special: one special was watched too.
const LIBRARY = [
  {id: 1404, have: [1], seen: 13, ago: 40, perDay: 3, rating: 10},             // loved, and binged
  {id: 790, have: [9, 10, 11, 12], seen: 15, ago: 20, perDay: 1},              // 15 of 16: how was it?
  {id: 1668, have: [1], seen: 5, ago: 90, perDay: 1},                          // 5 of 24: what happened?
  {id: 1972, seen: 73, ago: 400, perDay: 2, special: true},                    // all of it, and a special that must not count
  {id: 1400, have: [1], seen: 3, ago: 700, perDay: 1, each: [4, 5, 4]},        // only episodes rated: didn't like
  {id: 764, have: [1], rating: 8}, {id: 6127, have: [1], rating: 7}, {id: 61511, have: [1], rating: 8}, // liked, watched elsewhere
  {id: 2316, have: [1], rating: 4},                                            // didn't like
  {id: 82856}, {id: 87108},                                                    // in the library, not watched
  {name: 'Our Holidays', seen: 2, ago: 100, perDay: 1},                        // no TMDB id
];
// The movies. ago: days since it was watched. undated: watched, but Plex doesn't know when. half: stopped halfway. One that isn't in testdata/movies needs a name.
const MOVIES = [
  {id: 603, ago: 12, rating: 9}, {id: 348, ago: 30, rating: 7}, {id: 5491, ago: 200, rating: 3}, // loved, liked, didn't like
  {id: 157336, ago: 3}, {id: 862, ago: 60},                                    // watched, not rated
  {id: 105, undated: true}, {id: 329865, ago: 2, half: true},
  {id: 78, ago: 90, rating: 6}, {id: 78, ago: 15, rating: 10},                 // the same one in HD and in 4K
  {id: 1396}, {id: 238},                                                       // not watched. The number of the first is a show's too
  {name: 'A Film Nobody Listed', ago: 8},                                      // no TMDB id
];
const VIDEOS = [{name: 'Birthday', ago: 1}, {name: 'The garden in May', ago: 5, rating: 10}]; // in a library without an agent
const UNKNOWN = {tmdb_id: '', year: 2020, seasons: [{number: 1, episode_count: 3}]};
function build(now, library) {
  const shows = [], episodes = [], seasons = {};
  library.forEach((x, n) => {
    const s = (x.id && details('shows', x.id)) || {...UNKNOWN, name: x.name}, key = String(1000 * (n + 1));
    const have = s.seasons.filter(e => e.number === 0 || !x.have || x.have.includes(e.number)), last = now - (x.ago ?? 0) * DAY;
    const season = e => ({ratingKey: String(+key + 1 + e.number), parentRatingKey: key, type: 'season', title: e.number ? `Season ${e.number}` : 'Specials', index: e.number, leafCount: e.episode_count});
    const all = have.filter(e => e.number).flatMap(e => Array.from({length: e.episode_count}, (_, i) => [e.number, i + 1])).slice(0, x.seen ?? 0), days = Math.ceil(all.length / x.perDay);
    const episode = ([p, i], at, k) => ({ratingKey: `${key}${String(p).padStart(2, '0')}${String(i).padStart(3, '0')}`, parentRatingKey: String(+key + 1 + p), grandparentRatingKey: key, type: 'episode', grandparentTitle: s.name, title: `Episode ${i}`, index: i, parentIndex: p, viewCount: 1, lastViewedAt: at, duration: 2640000, ...(x.each?.[k] ? {userRating: x.each[k], lastRatedAt: at} : {})});
    // An hour between two on the same day; the last day is `ago` days back.
    const mine = all.map((e, k) => episode(e, last - (days - 1 - Math.floor(k / x.perDay)) * DAY + (k % x.perDay - x.perDay) * HOUR, k));
    if (x.special) mine.push(episode([0, 1], last - DAY, -1));
    episodes.push(...mine); seasons[key] = have.map(season);
    shows.push({ratingKey: key, key: `/library/metadata/${key}/children`, guid: `plex://show/example${key}`, type: 'show', title: s.name, year: s.year, index: 1, leafCount: have.reduce((a, e) => a + e.episode_count, 0), viewedLeafCount: mine.length, childCount: have.length, Guid: s.tmdb_id ? [{id: `tmdb://${s.tmdb_id}`}] : [],
      ...(mine.length ? {viewCount: mine.length, lastViewedAt: Math.max(...mine.map(e => e.lastViewedAt))} : {}), ...(x.rating ? {userRating: x.rating, lastRatedAt: now - (x.ago ?? 30) * DAY} : {})});
  });
  return {shows, episodes, seasons};
}
/** A library of movies. first: where its keys begin. */
const films = (now, library, first) => library.map((x, n) => {
  const m = x.id && details('movies', x.id), key = String(first + n), duration = (m?.runtime_minutes || 95) * 60000, at = x.ago === undefined ? {} : {lastViewedAt: now - x.ago * DAY}; // stopping halfway leaves a date as well
  return {ratingKey: key, key: `/library/metadata/${key}`, guid: x.id ? `plex://movie/example${key}` : `local://${key}`, type: 'movie', title: x.name ?? m.name, year: x.year ?? m?.year ?? 2020, duration, ...at, ...(x.half ? {viewOffset: duration / 2} : x.undated || at.lastViewedAt ? {viewCount: 1} : {}),
    ...(x.rating ? {userRating: x.rating, lastRatedAt: now - (x.ago ?? 30) * DAY} : {}), ...(x.id && {Guid: [{id: `imdb://tt1${String(x.id).padStart(7, '0')}`}, {id: `tmdb://${x.id}`}]})};
});
export async function plex({typed = false, machine = MACHINE, token: key = SERVER, near = true, ways = [], library = LIBRARY, movies = MOVIES, accounts = {}, also = [], name = 'Home', tls, box: here = true} = {}) {
  const now = Math.floor(Date.now() / 1000), fresh = l => l.map(({id, name, year, have}) => ({id, name, year, have})), part = who => who === 'home' ? '' : '-' + who;
  /** What each account finds on this server, by the key it opens it with. */
  const boxes = new Map(['home', ...Object.keys(accounts)].map(who => { const own = who === 'home' ? {library, movies} : {library: fresh(library), movies: fresh(movies), ...accounts[who]}; return [key + part(who), {...build(now, own.library), movies: films(now, own.movies, 500000), videos: films(now, who === 'home' ? VIDEOS : fresh(VIDEOS), 900000)}]; }));
  const me = {machine, near, ways, name, keyOf: who => boxes.has(key + part(who)) ? key + part(who) : null}, requests = [], pins = new Map(); let pin = null;
  const srv = (tls ? https : http).createServer(tls ?? {}, (q, a) => {
    const u = new URL(q.url, 'http://x'), p = u.pathname, token = q.headers['x-plex-token'], client = q.headers['x-plex-client-identifier'];
    requests.push({method: q.method, path: p, key: token ?? ''}); q.resume();
    const send = (code, body) => { a.writeHead(code, {'Content-Type': 'application/json'}); a.end(JSON.stringify(body)); };
    const no = (code, message) => send(code, {errors: [{code: 1000 + code, message, status: code}]});
    const html = (code, words) => { a.writeHead(code, {'Content-Type': 'text/html'}); a.end(`<html><head><title>${words}</title></head><body><h1>${code} ${words}</h1></body></html>`); };
    const box = o => send(200, {MediaContainer: {size: 0, ...o}});
    const list = (items, more) => { const from = Number(q.headers['x-plex-container-start'] ?? 0), some = items.slice(from, from + Number(q.headers['x-plex-container-size'] ?? items.length)); box({size: some.length, totalSize: items.length, offset: from, ...more, Metadata: some}); };
    // plex.tv
    if (p.startsWith('/api/v2/') && !client) return no(400, 'X-Plex-Client-Identifier is missing');
    const say = x => ({id: x.id, code: x.code, product: q.headers['x-plex-product'] ?? '', trusted: false, clientIdentifier: x.client, expiresIn: 900, expiresAt: new Date(x.at + 900000).toISOString(), authToken: x.typed ? ACCOUNT + part(x.typed === true ? 'home' : x.typed) : null});
    if (p === '/api/v2/pins' && q.method === 'POST') { pin = {id: 700000001 + pins.size, code: CODES[pins.size % CODES.length], client, typed, at: Date.now()}; pins.set(String(pin.id), pin); return send(201, say(pin)); }
    if (q.method !== 'GET') return html(405, 'Method Not Allowed');
    const one = p.match(/^\/api\/v2\/pins\/(\d+)$/); if (one) { const x = pins.get(one[1]); return x?.client === client ? send(200, say(x)) : no(404, 'Code not found or expired'); }
    const who = ['home', ...Object.keys(accounts)].find(w => token === ACCOUNT + part(w)); if (p === '/api/v2/resources') return !who ? no(401, 'Unauthorized') : send(200, [
      {name: "A friend's server", product: 'Plex Media Server', provides: 'server', clientIdentifier: 'machine-friend', owned: false, accessToken: 'server-friend', publicAddressMatches: false, connections: []},
      ...[...here ? [me] : [], ...also.map(x => x.me)].filter(x => x.keyOf(who)).map(x => ({name: x.name, presence: true, product: 'Plex Media Server', provides: 'server', clientIdentifier: x.machine, owned: who === 'home', accessToken: x.keyOf(who), publicAddressMatches: x.near, connections: x.ways}))]);
    // the server
    if (p === '/identity') return box({claimed: true, machineIdentifier: machine, version: '1.42.0.0-example'});
    const mine = boxes.get(token); if (!mine) return html(401, 'Unauthorized'); const {shows, episodes, seasons} = mine, guids = u.searchParams.get('includeGuids') === '1', films = {1: mine.movies, 3: mine.videos}[p.match(/^\/library\/sections\/(\d)\/all$/)?.[1]];
    if (p === '/library/sections') return box({size: 3, Directory: [{key: '1', type: 'movie', title: 'Movies', agent: 'tv.plex.agents.movie'}, {key: '2', type: 'show', title: 'TV Shows', agent: 'tv.plex.agents.series'}, {key: '3', type: 'movie', title: 'Home Videos', agent: 'tv.plex.agents.none'}]});
    if (films && u.searchParams.get('type') === '1') return list(films.map(({Guid, ...m}) => guids && Guid ? {...m, Guid} : m));
    if (p === '/library/sections/2/all' && u.searchParams.get('type') === '2') return list(shows.map(({Guid, ...s}) => guids ? {...s, Guid} : s));
    if (p === '/library/sections/2/all' && u.searchParams.get('type') === '4' && u.searchParams.get('unwatched') === '0') return list(episodes);
    const of = p.match(/^\/library\/metadata\/(\d+)\/children$/); if (of && seasons[of[1]]) return list(seasons[of[1]], {Directory: [{key: `/library/metadata/${of[1]}/allLeaves`, title: 'All episodes'}]});
    html(404, 'Not Found');
  });
  await new Promise(r => srv.listen(0, '127.0.0.1', r));
  return {url: `http${tls ? 's' : ''}://127.0.0.1:${srv.address().port}`, type: (who = 'home', code) => { const x = code ? [...pins.values()].findLast(p => p.code === code) : pin; if (x) x.typed = who; }, requests, me, close: () => { srv.closeAllConnections(); srv.close(); }};
}
/** A certificate that is good for these names, made with openssl in this folder: {key, cert, file}. The addon trusts it with SSL_CERT_FILE=file. */
export const certificate = (dir, names) => {
  const [key, file] = ['key.pem', 'cert.pem'].map(f => path.join(dir, f)); execFileSync('openssl', ['req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1', '-nodes', '-days', '2', '-subj', '/CN=Plex', '-addext', 'subjectAltName=' + names.map(n => 'DNS:' + n).join(), '-keyout', key, '-out', file], {stdio: 'ignore'});
  return {key: fs.readFileSync(key), cert: fs.readFileSync(file), file};
};
/** The only way out for an addon, as in HolyArrs 1.4.26. to: {'plex:32400': 'http://127.0.0.1:1234'}, where each name really leads. allowed: the names under "Also allow your own server"; change it at any time.
 *  It answers 403 with nothing in it when a name isn't allowed, and 502 when nothing is there. */
export async function wayOut({to, allowed = []}) {
  const h = {allowed, asked: []}, no = ok => `HTTP/1.1 ${ok ? '502 Bad Gateway' : '403 Forbidden'}\r\nX-HolyArrs-Refused: ${ok ? 'could not connect' : 'not on its list'}\r\nContent-Length: 0\r\nConnection: close\r\n\r\n`;
  const at = name => { const host = name.includes(':') ? name : name + ':80'; h.asked.push(host); return h.allowed.includes(host) && to[host] ? new URL(to[host]) : null; };
  const srv = http.createServer((q, a) => {
    const u = at(q.headers.host), refuse = () => { a.socket.end(no(h.allowed.includes(h.asked.at(-1)))); }; if (!u) return refuse();
    const {pathname, search} = new URL(q.url); q.pipe(http.request({host: u.hostname, port: u.port, path: pathname + search, method: q.method, headers: q.headers}, r => { a.writeHead(r.statusCode, r.headers); r.pipe(a); }).on('error', refuse));
  });
  srv.on('connect', (q, s) => { const u = at(q.url); if (!u) return s.end(no(h.allowed.includes(q.url))); const o = net.connect(u.port, u.hostname, () => { s.write('HTTP/1.1 200 Connection established\r\n\r\n'); o.pipe(s); s.pipe(o); }); let open = false; o.on('connect', () => { open = true; }); o.on('error', () => s.end(open ? undefined : no(true))); s.on('error', () => o.destroy()); });
  await new Promise(r => srv.listen(0, '127.0.0.1', r));
  return Object.assign(h, {url: `http://127.0.0.1:${srv.address().port}`, close: () => { srv.closeAllConnections(); srv.close(); }});
}
