// A pretend Jellyfin server at one address, for page tests. It only ever answers; nothing can be changed on it.
//   import {jellyfin} from './jellyfin.mjs'; const j = await jellyfin(); j.url, j.type(), j.requests, j.close()
// Use j.url as the Jellyfin address in the addon's settings: env: {HOLYARRS_PLUGIN_SETTING_JELLYFIN_URL: j.url}.
// type() counts the code that was given last as typed in Jellyfin, for the owner's user; j.type('ada') for someone else, who
// has their own movies and library from accounts: {ada: {movies: [...], library: [...]}}, with what they watched there.
// quick: false for a server whose Quick Connect is turned off. name: what its owner calls it.
import http from 'node:http'; import fs from 'node:fs'; import path from 'node:path'; import {fileURLToPath} from 'node:url';
const details = (kind, id) => { const f = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../testdata', kind, id + '.json'); return fs.existsSync(f) ? JSON.parse(fs.readFileSync(f, 'utf8')) : null; };
const SERVER = 'jellyfin-example', CODES = ['QK7QF', 'M3XW', 'T9RB'], DAY = 86400, HOUR = 3600;
// What is on the server. have: seasons on it (all when missing). seen: episodes watched, from the start. ago: days since the last
// one. perDay: how many on one day. favorite: the heart. likes: true or false. rating: the person's own, from 1 to 10.
const LIBRARY = [
  {id: 1404, have: [1], seen: 13, ago: 40, perDay: 3, favorite: true}, // watched and favorited: loved, and binged
  {id: 790, have: [9, 10, 11, 12], seen: 15, ago: 20, perDay: 1},      // 15 of 16: how was it?
  {id: 1668, have: [1], seen: 5, ago: 90, perDay: 1},                  // 5 of 24: what happened?
  {id: 1972, seen: 73, ago: 400, perDay: 2, special: true},            // all of it, and a special that must not count
  {id: 1400, have: [1], seen: 3, ago: 700, perDay: 1, each: [4, 5, 4]}, // only episodes rated: didn't like
  {id: 764, have: [1], favorite: true}, {id: 6127, have: [1], likes: true}, // liked, watched elsewhere
  {id: 2316, have: [1], likes: false},                                 // didn't like
  {id: 82856}, {id: 87108},                                            // in the library, not watched
  {name: 'Our Holidays', seen: 2, ago: 100, perDay: 1},                // no TMDB id
];
const MOVIES = [
  {id: 603, ago: 12, favorite: true}, {id: 348, ago: 30, likes: true}, {id: 5491, ago: 200, likes: false}, // loved, liked, didn't like
  {id: 157336, ago: 3}, {id: 862, ago: 60},                             // watched, not rated
  {id: 105, undated: true}, {id: 329865, ago: 2, half: true},
  {id: 78, ago: 90, rating: 6}, {id: 78, ago: 15, favorite: true},      // the same one in two libraries
  {id: 1396}, {id: 238},                                                // not watched
  {name: 'A Film Nobody Listed', ago: 8},                               // no TMDB id
];
const date = (seconds, ms) => new Date(seconds * 1000).toISOString().replace(/\.(\d{3})Z$/, (_, d) => '.0000000Z');
/** What one user's library holds, as Jellyfin lists it: items of each kind, and what this user did with them. */
function build(now, library, movies) {
  const series = [], episodes = [], films = [];
  library.forEach((x, n) => {
    const s = (x.id && details('shows', x.id)) || {name: x.name, tmdb_id: '', year: 2020, seasons: [{number: 1, episode_count: 3}]}, key = 'series-' + (n + 1), last = now - (x.ago ?? 0) * DAY;
    const have = s.seasons.filter(e => e.number === 0 || !x.have || x.have.includes(e.number));
    const all = have.filter(e => e.number).flatMap(e => Array.from({length: e.episode_count}, (_, i) => [e.number, i + 1])).slice(0, x.seen ?? 0), days = Math.max(1, Math.ceil(all.length / (x.perDay ?? 1)));
    // An hour between two on the same day; the last day is `ago` days back.
    const at = k => last - (days - 1 - Math.floor(k / (x.perDay ?? 1))) * DAY + ((k % (x.perDay ?? 1)) - (x.perDay ?? 1)) * HOUR;
    const watched = all.map(([season, number], k) => ({
      Id: `${key}-s${season}e${number}`, Name: `Episode ${number}`, Type: 'Episode', SeriesId: key, SeriesName: s.name, ParentIndexNumber: season, IndexNumber: number, RunTimeTicks: 44 * 600e6,
      UserData: {Played: true, LastPlayedDate: date(at(k)), ...(x.each?.[k] ? {Rating: x.each[k]} : {})},
    }));    const haveWatched = new Set(watched.map(w => `${w.ParentIndexNumber}/${w.IndexNumber}`));
    for (const [season, number] of have.filter(e => e.number).flatMap(e => Array.from({length: e.episode_count}, (_, i) => [e.number, i + 1]))) {
      if (!haveWatched.has(`${season}/${number}`)) episodes.push({Id: `${key}-s${season}e${number}`, Name: `Episode ${number}`, Type: 'Episode', SeriesId: key, SeriesName: s.name, ParentIndexNumber: season, IndexNumber: number, RunTimeTicks: 44 * 600e6, UserData: {Played: false}});
    }
    if (x.special) episodes.push({Id: `${key}-special`, Name: 'A Special', Type: 'Episode', SeriesId: key, SeriesName: s.name, ParentIndexNumber: 0, IndexNumber: 1, UserData: {Played: true, LastPlayedDate: date(last - DAY)}});
    episodes.push(...watched);
    series.push({Id: key, Name: s.name, Type: 'Series', ...(s.tmdb_id ? {ProviderIds: {Tmdb: String(s.tmdb_id)}} : {}), UserData: {Played: false, ...(x.favorite ? {IsFavorite: true} : {}), ...(x.likes !== undefined ? {Likes: x.likes} : {}), ...(x.rating ? {Rating: x.rating} : {})}});
  });
  movies.forEach((x, n) => {
    const m = x.id && details('movies', x.id), last = now - (x.ago ?? 0) * DAY;
    films.push({Id: 'film-' + (n + 1), Name: x.name ?? m.name, Type: 'Movie', ...(x.id ? {ProviderIds: {Tmdb: String(x.id)}} : {}), UserData: {Played: !!(x.undated || x.ago !== undefined), ...(x.undated || x.ago !== undefined ? {LastPlayedDate: date(last)} : {}), ...(x.favorite ? {IsFavorite: true} : {}), ...(x.likes !== undefined ? {Likes: x.likes} : {}), ...(x.rating ? {Rating: x.rating} : {})}});
  });
  return {Series: series, Episode: episodes, Movie: films};
}
export async function jellyfin({typed = false, library = LIBRARY, movies = MOVIES, accounts = {}, quick = true, name = 'Home'} = {}) {
  const now = Math.floor(Date.now() / 1000), boxes = new Map(['home', ...Object.keys(accounts)].map(who => [who, build(now, who === 'home' ? library : accounts[who]?.library ?? [], who === 'home' ? movies : accounts[who]?.movies ?? [])])), requests = [], codes = new Map();
  let code = null;
  const srv = http.createServer((q, a) => {
    const u = new URL(q.url, 'http://x'), p = u.pathname, auth = q.headers['authorization'] ?? '', token = /Token="([^"]*)"/.exec(auth)?.[1] ?? '', device = /DeviceId="([^"]*)"/.exec(auth)?.[1] ?? '';
    requests.push({method: q.method, path: p, token});
    let body = ''; q.on('data', d => { body += d; }); q.on('end', () => {
      const send = (status, what) => { a.writeHead(status, {'Content-Type': 'application/json'}); a.end(JSON.stringify(what)); };
      const no = status => send(status, {Message: 'no'});
      if (p === '/System/Info/Public' && q.method === 'GET') return send(200, {Id: SERVER, ServerName: name, Version: '10.10.0', ProductName: 'Jellyfin Server'});
      if (p === '/QuickConnect/Initiate' && q.method === 'POST') {
        if (!device) return no(400);
        if (!quick) return no(401);
        code = {code: CODES[codes.size % CODES.length], secret: 'secret-' + (codes.size + 1), typed: typed === true ? 'home' : typed || '', at: Date.now()};
        codes.set(code.secret, code);
        return send(200, {Code: code.code, Secret: code.secret, Authenticated: false});
      }
      if (p === '/QuickConnect/Connect' && q.method === 'GET') {
        if (!quick) return no(401);
        const c = codes.get(u.searchParams.get('secret'));
        return c ? send(200, {Code: c.code, Secret: c.secret, Authenticated: !!c.typed}) : no(404);
      }
      if (p === '/Users/AuthenticateWithQuickConnect' && q.method === 'POST') {
        const c = codes.get(JSON.parse(body || '{}').Secret);
        if (!c || !c.typed) return no(401);
        return send(200, {AccessToken: 'server-' + c.typed, ServerId: SERVER, User: {Id: 'user-' + c.typed, Name: c.typed}});
      }
      if (p === '/Items' && q.method === 'GET') {
        const who = token.startsWith('server-') && token.slice(7), box = boxes.get(who);
        if (!box || u.searchParams.get('userId') !== 'user-' + who) return no(401);
        const all = box[u.searchParams.get('IncludeItemTypes')] ?? [], from = Number(u.searchParams.get('StartIndex') ?? 0), limit = Number(u.searchParams.get('Limit') ?? 500);
        return send(200, {Items: all.slice(from, from + limit), TotalRecordCount: all.length, StartIndex: from});
      }
      if (q.method !== 'GET' && q.method !== 'POST') return no(405);
      no(404);
    });
  });
  await new Promise(r => srv.listen(0, '127.0.0.1', r));
  return {url: `http://127.0.0.1:${srv.address().port}`, type: (who = 'home', wanted) => { const c = wanted ? [...codes.values()].find(c => c.code === wanted) : code; if (c) c.typed = who; }, requests, close: () => { srv.closeAllConnections(); srv.close(); }};
}
