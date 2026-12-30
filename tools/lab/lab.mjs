// A throwaway HolyArrs in Docker for tests. Never point this at a real server.
//   node tools/lab/lab.mjs up [n]            start copy n (default 0) and create its account
//   node tools/lab/lab.mjs install <dir> [n] put build/<id>/ into developer mode, approve and start it
//   node tools/lab/lab.mjs clean [n]         take the addon, its data, the requests and the extra people out of copy n, and stop it
//   node tools/lab/lab.mjs down [n]          remove copy n and its data
// Keep a copy and clean it. Each new one signs up with HolyArrs' metadata server, which takes only a few from one address and then none for a while.
// LAB_IMAGE is another image of HolyArrs, for one that isn't out yet. A copy that is there already keeps the one it was made with.
// LAB_HOSTS="fake-plex:32400" allows LAN hosts, LAB_SETTINGS='{"plex_url":"..."}' fills settings.
import {execFileSync as run, spawnSync} from 'node:child_process'; import fs from 'node:fs'; import path from 'node:path'; import crypto from 'node:crypto'; import {fileURLToPath} from 'node:url';
export const IMAGE = process.env.LAB_IMAGE || 'holyarrs/holyarrs:1.4.26';
export const at = n => ({name: `taste-lab-${n}`, volume: `taste-lab-${n}`, port: 16300 + Number(n), base: `http://127.0.0.1:${16300 + Number(n)}`});
const keep = n => path.join(process.env.TASTE_LAB_DIR || path.join(process.env.XDG_RUNTIME_DIR || '/tmp', 'taste-lab'), `${n}.json`);
const docker = (...a) => run('docker', a, {encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe']}).trim();
const nap = ms => new Promise(r => setTimeout(r, ms));
/** A signed-in session, the owner's unless who is given: call(method, path, body) -> {status, body}. */
export async function session(n = 0, who) {
  const l = at(n), saved = who ?? JSON.parse(fs.readFileSync(keep(n), 'utf8')); let cookie = '', csrf = '';
  const call = async (method, p, body) => {
    const r = await fetch(l.base + '/api/v1' + p, {method, headers: {Origin: l.base, 'Content-Type': 'application/json', ...(cookie && {Cookie: cookie}), ...(csrf && {'X-CSRF-Token': csrf})}, body: body === undefined ? undefined : JSON.stringify(body), signal: AbortSignal.timeout(40000)});
    const set = r.headers.getSetCookie?.() ?? []; if (set.length) cookie = set.map(c => c.split(';')[0]).join('; ');
    const t = await r.text(); let j = null; try { j = JSON.parse(t); } catch {} return {status: r.status, body: j ?? t};
  };
  const r = await call('POST', '/auth/login', {name: saved.name, password: saved.password}); if (r.status !== 200) throw new Error('sign in failed: ' + JSON.stringify(r.body));
  csrf = r.body.csrf ?? ''; return Object.assign(call, {cookie: () => cookie, csrf: () => csrf, base: l.base, box: l});
}
export async function up(n = 0) {
  const l = at(n);
  if (!docker('ps', '-aq', '-f', `name=^${l.name}$`)) {
    try { docker('network', 'create', 'taste-lab'); } catch {}
    docker('run', '-d', '--name', l.name, '--network', 'taste-lab', '-p', `127.0.0.1:${l.port}:6262`, '-e', 'PUID=1000', '-e', 'PGID=1000', '--memory', '900m', '-v', `${l.volume}:/config`, IMAGE);
  } else docker('start', l.name);
  for (let i = 0; i < 60; i++) { try { if ((await fetch(l.base + '/readyz')).ok) break; } catch {} await nap(500); }
  if (!fs.existsSync(keep(n))) {
    const me = {name: 'lab', password: crypto.randomBytes(18).toString('base64url')};
    fs.mkdirSync(path.dirname(keep(n)), {recursive: true, mode: 0o700}); 
    const r = await fetch(l.base + '/api/v1/auth/setup', {method: 'POST', headers: {'Content-Type': 'application/json', Origin: l.base}, body: JSON.stringify(me)});
    if (!r.ok) throw new Error('setup: ' + await r.text() + ` (if this copy is from before a restart of this machine, its password is gone: node tools/lab/lab.mjs down ${n})`); fs.writeFileSync(keep(n), JSON.stringify(me), {mode: 0o600});
  }
  const s = await session(n), d = await s('PUT', '/plugins/dev-mode', {on: true}); if (d.status !== 200) throw new Error('developer mode: ' + JSON.stringify(d.body));
  await s('POST', '/auth/setup/done', {}); return s;
}
export async function install(dir, n = 0) {
  const l = at(n), id = JSON.parse(fs.readFileSync(path.join(dir, 'holyarrs-plugin.json'), 'utf8')).id;
  // The image has no shell: hand the files over as an archive that already carries the right owner.
  const tar = run('tar', ['-c', '--owner=1000', '--group=1000', '--mode=u=rwX,go=rX', `--transform=s,^\\.,_dev/${id},`, '-C', dir, './holyarrs-plugin.json', './plugin'], {maxBuffer: 1 << 28});
  run('docker', ['cp', '-', `${l.name}:/config/plugins`], {input: tar, stdio: ['pipe', 'ignore', 'pipe']});
  const s = await session(n), hosts = (process.env.LAB_HOSTS || '').split(',').filter(Boolean);
  const say = (what, r) => { if (r.status >= 300) throw new Error(`${what}: ${r.status} ${JSON.stringify(r.body)}`); return r.body; };
  let r = await s('POST', `/plugins/${id}/dev-install`, {folders: {}, owner_hosts: hosts});
  if (r.status === 422 && /asks for more access/.test(r.body.error)) r = await s('POST', `/plugins/${id}/approve`, {folders: {}, owner_hosts: hosts, limits: {}}); // over an older build: what "Approve new access" does
  say('install', r);
  if (process.env.LAB_SETTINGS) say('settings', await s('PUT', `/plugins/${id}/settings`, {values: JSON.parse(process.env.LAB_SETTINGS)}));
  const st = await s('POST', `/plugins/${id}/start`); if (st.status >= 300 && !/running/.test(JSON.stringify(st.body))) say('start', st);
  for (let i = 0; i < 40; i++) { const p = (await s('GET', '/plugin-pages')).body?.pages ?? []; if (p.some(x => x.plugin === id)) return {id, pages: p.filter(x => x.plugin === id), session: s}; await nap(250); }
  throw new Error('the addon shows no page; see: docker logs ' + l.name);
}
/** Lets one more person in, as a member or an admin, and signs them in. */
export async function person(n, name, role = 'member') {
  const s = await session(n), i = await s('POST', '/users/invites', {role}), token = String(i.body.path ?? '').split('/').pop(); if (!token) throw new Error('invite: ' + i.status);
  const who = {name, password: crypto.randomBytes(18).toString('base64url')}, r = await fetch(s.base + '/api/v1/auth/invites/' + token, {method: 'POST', headers: {'Content-Type': 'application/json', Origin: s.base}, body: JSON.stringify(who)});
  if (!r.ok) throw new Error('joining: ' + r.status); return session(n, who);
}
/** Everything HolyArrs and the addon wrote to the log. The addon's own lines begin with "plugin <id>: ", HolyArrs' notes of its calls too. */
export const logs = (n = 0, since = '0') => { const r = spawnSync('docker', ['logs', '--since', since, at(n).name], {encoding: 'utf8', maxBuffer: 1 << 28}); return r.stdout + r.stderr; };
/** A file out of copy n, by its path under /config. */
export const fetched = (n, file) => run('tar', ['-xO'], {input: run('docker', ['cp', `${at(n).name}:/config/${file}`, '-'], {maxBuffer: 1 << 28}), maxBuffer: 1 << 28});
/** Makes a copy like new for the addon. off: stop it as well. */
export async function clean(n = 0, id = 'taste', off = true) {
  const s = await session(n), {asks = []} = (await s('GET', '/asks')).body, {users = []} = (await s('GET', '/users')).body;
  await s('DELETE', '/plugins/' + id); if (asks.length) await s('POST', '/asks/remove', {ids: asks.map(a => a.id)}); for (const u of users) if (u.role !== 'owner') await s('DELETE', '/users/' + u.id);
  if (off) docker('stop', at(n).name);
}
export function down(n = 0) { const l = at(n); for (const a of [['rm', '-f', l.name], ['volume', 'rm', l.volume]]) try { docker(...a); } catch {} fs.rmSync(keep(n), {force: true}); }
if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [, , what, a, b] = process.argv;
  if (what === 'up') { const s = await up(a ?? 0); console.log('ready', s.base); }
  else if (what === 'install') { const r = await install(a, b ?? 0); console.log('running', r.id, r.pages.map(p => p.id).join(', ')); }
  else if (what === 'clean') { await clean(a ?? 0); console.log('clean and stopped'); }
  else if (what === 'down') { down(a ?? 0); console.log('gone'); }
  else { console.log('up [n] | install <dir> [n] | clean [n] | down [n]'); process.exit(1); }
}
