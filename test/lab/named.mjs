// Connecting Plex without an address, in a real HolyArrs in Docker: copy 1 of tools/lab/lab.mjs, cleaned and stopped afterwards. Takes half a minute, needs the internet and openssl.
//   node test/lab/named.mjs
// The owner signs in on the addon's page, copies the line, and pastes it in HolyArrs' own window in another tab. Meanwhile the page waits, and goes on by itself.
// Beside HolyArrs run a pretend plex.tv and a pretend Plex that speaks https, under the name Plex gives a server at home. HolyArrs looks that name up at Plex, as it does for everyone.
// The addon is built to ask the pretend plex.tv and to trust that server's certificate. Nothing else is different.
import {at, clean, fetched, IMAGE, logs, up} from '../../tools/lab/lab.mjs'; import {build} from '../../tools/devhost/real.mjs'; import {certificate, plex} from '../../tools/devhost/plex.mjs'; import {launch, nap, wait} from '../page/browser.mjs';
import {execFileSync as run, spawn} from 'node:child_process'; import {createInterface} from 'node:readline'; import {fileURLToPath} from 'node:url'; import fs from 'node:fs'; import net from 'node:net'; import os from 'node:os'; import path from 'node:path'; import assert from 'node:assert/strict';
const ME = fileURLToPath(import.meta.url), ROOT = path.join(path.dirname(ME), '../..'), N = 1, F = 'plugin-page-files', HASH = '00112233445566778899aabbccddeeff.plex.direct', BOX = 'taste-lab-named';

if (process.argv[2] === 'box') { // inside the container beside HolyArrs
  const ip = Object.values(os.networkInterfaces()).flat().find(a => a.family === 'IPv4' && !a.internal).address, way = (n, port, local) => ({protocol: 'https', uri: `https://${n.replaceAll('.', '-')}.${HASH}:${port}`, local, relay: false, IPv6: false});
  const home = await plex({tls: {key: fs.readFileSync('/cert/key.pem'), cert: fs.readFileSync('/cert/cert.pem')}, name: 'Living room', ways: [way('203.0.113.9', 32400, false), way(ip, 32401, true)]}), tv = await plex({box: false, also: [home], typed: true});
  const open = [], lines = []; for (const [port, to] of [[32400, tv], [32401, home]]) await new Promise(r => open.push(net.createServer(s => { const o = net.connect(new URL(to.url).port, '127.0.0.1'); s.pipe(o); o.pipe(s); if (to === home) lines.push(s); for (const x of [s, o]) x.on('error', () => { s.destroy(); o.destroy(); }); }).listen(port, r)));
  console.log(ip); process.stdin.on('data', () => { open[1].close(); for (const l of lines) l.destroy(); }).on('end', () => process.exit()); // a word on stdin switches the server off, but not plex.tv
} else {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-named-')), step = what => console.log('ok  ', what), begun = new Date().toISOString(); let box, br, s, bad = 0;
  try {
    certificate(dir, ['*.' + HASH]); fs.chmodSync(path.join(dir, 'key.pem'), 0o644); fs.chmodSync(dir, 0o755);
    build(); const main = path.join(ROOT, 'main.go'), code = fs.readFileSync(main, 'utf8'), mine = code.replace('"https://plex.tv"', '"http://plex:32400"').replace('	people, err := store.Open(data)', '	os.Setenv("SSL_CERT_FILE", filepath.Join(data, "cert.pem"))\n	people, err := store.Open(data)'); assert.equal(mine.length - code.length > 60, true);
    fs.writeFileSync(dir + '/main.txt', mine); fs.writeFileSync(dir + '/overlay.json', JSON.stringify({Replace: {[main]: dir + '/main.txt'}})); fs.copyFileSync(path.join(ROOT, 'build/taste/holyarrs-plugin.json'), dir + '/holyarrs-plugin.json');
    run('go', ['build', '-trimpath', '-overlay', dir + '/overlay.json', '-o', dir + '/plugin', '.'], {cwd: ROOT, env: {...process.env, PATH: `${process.env.PATH}:${os.homedir()}/.local/go/bin`, CGO_ENABLED: '0'}, stdio: ['ignore', 'ignore', 'inherit']});
    s = await up(N); await clean(N, 'taste', false);
    try { run('docker', ['rm', '-f', BOX], {stdio: 'ignore'}); } catch {}
    box = spawn('docker', ['run', '--rm', '-i', '--name', BOX, '--network', 'taste-lab', '--network-alias', 'plex', '--user', '1000:1000', '--memory', '200m', ...['/usr', '/lib/x86_64-linux-gnu', '/lib64'].flatMap(d => ['-v', `${d}:${d}:ro`]), '-v', `${ROOT}:/taste:ro`, '-v', `${dir}:/cert:ro`, '--entrypoint', process.execPath, IMAGE, '/taste/test/lab/named.mjs', 'box'], {stdio: ['pipe', 'pipe', 'inherit']});
    const ip = await new Promise((r, no) => { createInterface({input: box.stdout}).once('line', r); box.once('exit', () => no(new Error('the pretend Plex did not start'))); }), name = `${ip.replaceAll('.', '-')}.${HASH}:32401`;
    const put = (to, files) => run('docker', ['cp', '-', `${at(N).name}:/config/plugins`], {input: run('tar', ['-c', '--owner=1000', '--group=1000', '--mode=u=rwX,go=rX', `--transform=s,^\\.,${to},`, '-C', dir, ...files], {maxBuffer: 1 << 28}), stdio: ['pipe', 'ignore', 'pipe']});
    put('_dev/taste', ['./holyarrs-plugin.json', './plugin']); const r = await s('POST', '/plugins/taste/dev-install', {folders: {}, owner_hosts: ['plex:32400']}); assert.equal(r.status, 200, r.body.error); put('taste/data', ['./cert.pem']); await nap(1500); step(`HolyArrs runs, and the pretend Plex is at ${ip}`);

    br = await launch(); const page = async (to, o) => { const p = await br.page(s.base + '/readyz', {width: 1280, height: 850, cookie: s.cookie(), ...o}); await p.goto(s.base + to); return p; }, p = await page('/add-ons/taste/home'), text = () => p.ev('document.querySelector("#first").innerText', F);
    await p.until('!!document.querySelector("#first [data-h=connect]")', F, 20000); await nap(500); await p.click('#first [data-h=connect]', F); await p.until('!!document.querySelector("#first .paste")', F, 20000);
    const line = await p.ev('document.querySelector("#first .paste [data-copy]").dataset.copy', F); assert.match(await text(), /One last step in HolyArrs\s+Living room\s+In HolyArrs, open/); assert.deepEqual(line.trim().split(', '), [name, `203-0-113-9.${HASH}:32400`]); await p.shot('build/shots/lab/named-1-line.jpg'); step('after the code there is one line to copy');
    const why = () => [...new Set([...logs(N, begun).matchAll(/blocked taste -> \S+ \((.*?)\)/g)].map(m => m[1]))].sort(); assert.ok(why().includes('not on its list'), why());

    const w = await page('/add-ons#taste'); await w.until('!!document.querySelector("#pt-choices")', '', 15000); await nap(600); await w.click('#pt-choices'); const field = '[data-testid=plugin-owner-hosts]'; await w.until(`!!document.querySelector('${field}')?.checkVisibility()`); assert.equal(await w.ev(`document.querySelector('${field}').value`), 'plex:32400');
    await w.click(field); await w.ev(`(e=>e.setSelectionRange(e.value.length,e.value.length))(document.querySelector('${field}'))`); await w.type(line); await w.shot('build/shots/lab/named-2-choices.jpg'); await w.click('[data-testid=plugin-approve-save]');
    await wait('HolyArrs has the names', async () => (await s('GET', '/plugins')).body.plugins.find(x => x.id === 'taste').owner_hosts?.length === 3); step('pasted behind what was there, and HolyArrs takes it'); const t = Date.now();
    await p.until('/Reading what you watched|Which of these shows/.test(document.querySelector("#first").innerText)', F, 30000); await p.until('document.querySelectorAll("#first [data-g=watched] [data-p]").length>2', F, 30000); await p.shot('build/shots/lab/named-3-watched.jpg'); step(`the page goes on by itself, after ${((Date.now() - t) / 1000).toFixed(1)} s`);
    const kept = JSON.parse(fetched(N, 'plugins/taste/data/profiles/owner.json')).plex, x = kept.servers['plex:machine-home']; assert.deepEqual([x.name, x.way, x.problem, kept.problem], ['Living room', 'https://' + name, '', '']); assert.deepEqual(p.errors, []); step('it was read over https, at its address at home');

    // HolyArrs says it in another way when a name is allowed and nobody is there. So the page doesn't ask to allow anything again.
    box.stdin.write('off'); await p.ev('taste.send({do:"plex-now"})', F); await p.until('taste.send({do:"state"}).then(()=>taste.state.plex.servers[0].problem)', F, 40000); assert.equal(await p.ev('taste.state.plex.servers[0].problem', F), 'away'); step(`with the server switched off it is away, not blocked (HolyArrs: ${why().join(', ')})`);
  } catch (e) { bad = 1; console.log('FAIL', e.stack.slice(0, 1500)); } finally { box?.stdin.end(); await br?.close(); if (s) await clean(N); fs.rmSync(dir, {recursive: true}); }
  process.exit(bad);
}
