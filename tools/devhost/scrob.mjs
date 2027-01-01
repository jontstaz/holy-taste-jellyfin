// A pretend Scrob server at one address, for page tests. It only ever answers; nothing can be changed on it.
//   import {scrob} from './scrob.mjs'; const s = await scrob(); s.url, s.type(), s.requests, s.close()
// Use s.url as the Scrob address in the addon's settings: env: {HOLYARRS_PLUGIN_SETTING_SCROB_URL: s.url}.
// type() approves the code that was given last, for the owner; type('ada') for another user, who has their own history and
// ratings from accounts: {ada: {history: [...], ratings: [...]}}. A token lasts 24 hours; refreshing gives a new pair and
// uses up the old refresh token, as Scrob does. verify: where Scrob says it is (its SERVER_URL); a computer of its own when left out.
import http from 'node:http';
const CODES = ['ABCD-EFGH', 'JKLM-NPQR'], DAY = 86400;
// What was watched: films and episodes, with the days since. rating: what the person thought of it, 1 to 10.
const HISTORY = [
  {kind: 'movie', tmdb: 603, title: 'The Matrix', days: 2},
  {kind: 'movie', tmdb: 157336, title: 'Interstellar', days: 3},
  {kind: 'movie', tmdb: 862, title: 'Toy Story', days: 40},
  {kind: 'episode', show: 1399, showTitle: 'Game of Thrones', season: 1, episode: 1, days: 10},
  {kind: 'episode', show: 1399, showTitle: 'Game of Thrones', season: 1, episode: 2, days: 9},
  {kind: 'episode', show: 1399, showTitle: 'Game of Thrones', season: 0, episode: 1, days: 1}, // a special: left out
  {kind: 'episode', show: 1396, showTitle: 'Sense8', season: 1, episode: 1, days: 5},
];
const SHOWS = [
  {tmdb_id: 1399, title: 'Game of Thrones', seasons_meta: [{season_number: 0, episode_count: 2}, {season_number: 1, episode_count: 10}, {season_number: 8, episode_count: 6}]},
  {tmdb_id: 1396, title: 'Sense8', seasons_meta: [{season_number: 1, episode_count: 12}]},
];
const RATINGS = [
  {kind: 'movie', tmdb: 603, title: 'The Matrix', rating: 10, days: 2},
  {kind: 'series', tmdb: 1399, title: 'Game of Thrones', rating: 9, days: 2},
  {kind: 'series', tmdb: 1399, title: 'Game of Thrones', season: 1, rating: 4, days: 2}, // a season's own: not the show's
  {kind: 'movie', tmdb: 238, title: 'The Godfather', rating: 7, days: 20},               // rated, not watched
];
const stamp = (now, days) => new Date((now - days * DAY) * 1000).toISOString().replace(/\.(\d{3})Z$/, '.000Z');
function items(now, history, ratings) {
  const events = history.map((h, i) => ({id: i + 1, media: h.kind === 'movie' ? {tmdb_id: h.tmdb, type: 'movie', title: h.title} : {tmdb_id: 1000 + i, type: 'episode', title: `Episode ${h.episode}`, season_number: h.season, episode_number: h.episode, show_tmdb_id: h.show, show_title: h.showTitle}, watched_at: stamp(now, h.days), completed: true}));
  const rated = ratings.map(r => ({media: {tmdb_id: r.tmdb, type: r.kind, title: r.title}, season_number: r.season ?? null, rating: r.rating, rated_at: stamp(now, r.days)}));
  return {events, rated};
}
export async function scrob({typed = '', history = HISTORY, ratings = RATINGS, shows = SHOWS, accounts = {}, verify = ''} = {}) {
  const now = Math.floor(Date.now() / 1000), users = ['home', ...Object.keys(accounts)].map(who => [who, who === 'home' ? items(now, history, ratings) : items(now, accounts[who]?.history ?? [], accounts[who]?.ratings ?? [])]), requests = [], codes = new Map(), tokens = new Map();
  let code = null, n = 0;
  for (const [who] of users) tokens.set('access-' + who, who);
  const srv = http.createServer((q, a) => {
    const u = new URL(q.url, 'http://x'), p = u.pathname, auth = q.headers['authorization'] ?? '', bearer = auth.startsWith('Bearer ') ? auth.slice(7) : '';
    requests.push({method: q.method, path: p, token: bearer});
    let body = ''; q.on('data', d => { body += d; }); q.on('end', () => {
      const send = (status, what) => { a.writeHead(status, {'Content-Type': 'application/json'}); a.end(JSON.stringify(what)); };
      if (!p.startsWith('/api/proxy/')) return send(404, {detail: 'Not Found'});
      const path = p.slice('/api/proxy'.length);
      if (path === '/auth/has-users' && q.method === 'GET') return send(200, {has_users: true});
      if (path === '/auth/device/code' && q.method === 'POST') {
        n++;
        const user_code = CODES[(n - 1) % CODES.length], base = verify || 'http://localhost:7330';
        code = {device_code: 'device-' + n, user_code, typed: typed || '', at: Date.now()};
        codes.set(code.device_code, code);
        return send(200, {device_code: code.device_code, user_code, verification_uri: base + '/link', verification_uri_complete: base + '/link?code=' + user_code, expires_in: 900, interval: 5});
      }
      if (path === '/auth/device/token' && q.method === 'POST') {
        const b = JSON.parse(body || '{}');
        if (b.grant_type === 'urn:ietf:params:oauth:grant-type:device_code') {
          const c = codes.get(b.device_code);
          if (!c) return send(400, {error: 'invalid_grant'});
          if (!c.typed) return send(400, {error: 'authorization_pending'});
          const access = 'access-' + c.typed + '-' + (++n), refresh = 'refresh-' + c.typed + '-' + n;
          tokens.set(access, c.typed); tokens.set(refresh, c.typed);
          return send(200, {access_token: access, refresh_token: refresh, token_type: 'bearer', expires_in: 86400, scope: 'read'});
        }
        if (b.grant_type === 'refresh_token') {
          const who = tokens.get(b.refresh_token);
          if (!who) return send(400, {error: 'invalid_grant'});
          tokens.delete(b.refresh_token); // used up: presenting it again cancels the sign-in
          const access = 'access-' + who + '-' + (++n), refresh = 'refresh-' + who + '-' + n;
          tokens.set(access, who); tokens.set(refresh, who);
          return send(200, {access_token: access, refresh_token: refresh, token_type: 'bearer', expires_in: 86400, scope: 'read'});
        }
        return send(400, {error: 'unsupported_grant_type'});
      }
      if (q.method === 'GET' && (path === '/history' || path === '/shows' || path === '/ratings')) {
        const who = tokens.get(bearer);
        if (!who) return send(401, {detail: 'Could not validate credentials'});
        const mine = users.find(([w]) => w === who)[1], page = Number(u.searchParams.get('page') ?? 1), size = Math.min(Number(u.searchParams.get('page_size') ?? 100), 100);
        if (path === '/history') return send(200, {page, page_size: size, total_results: mine.events.length, total_pages: Math.max(1, Math.ceil(mine.events.length / size)), results: mine.events.slice((page - 1) * size, page * size)});
        if (path === '/shows') return send(200, {page, page_size: size, total_results: shows.length, total_pages: Math.max(1, Math.ceil(shows.length / size)), results: shows.slice((page - 1) * size, page * size)});
        if (path === '/ratings') return send(200, {results: mine.rated});
      }
      send(404, {detail: 'Not Found'});
    });
  });
  await new Promise(r => srv.listen(0, '127.0.0.1', r));
  const url = `http://127.0.0.1:${srv.address().port}`;
  return {url, type: (who = 'home') => { if (code) code.typed = who; }, requests, close: () => { srv.closeAllConnections(); srv.close(); }};
}
