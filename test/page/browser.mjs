// A small driver for headless Chromium over its debugging protocol. Real mouse clicks, so pages see a real user.
import {spawn} from 'node:child_process'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path';
export const nap = ms => new Promise(r => setTimeout(r, ms));
/** Waits until something is true that the page itself can't be asked for, such as what the program got. For what the page shows there is until. A fixed time would measure the machine: use nap only to see that nothing happens, or for a time that is meant, such as the moment a card takes no clicks. */
export const wait = async (what, f, ms = 9000) => { for (const end = Date.now() + ms; !await f(); await nap(20)) if (Date.now() > end) throw new Error('never happened: ' + what); };
function find() {
  if (process.env.CHROMIUM) return process.env.CHROMIUM;
  const root = path.join(os.homedir(), '.cache/ms-playwright');
  const l = (fs.existsSync(root) ? fs.readdirSync(root) : []).filter(d => d.startsWith('chromium_headless_shell-')).sort((a, b) => b.split('-').pop() - a.split('-').pop());
  for (const d of l) { const p = path.join(root, d, 'chrome-headless-shell-linux64/chrome-headless-shell'); if (fs.existsSync(p)) return p; }
  throw new Error('no headless Chromium found; set CHROMIUM');
}
// Chromium breaks off what it is loading when a network turns up or goes away on this machine, as Docker makes them. No page can do anything about that.
let broken = 0; process.on('exit', () => { if (broken) console.log(`NOTE: the network of this machine changed meanwhile, and ${broken} files broke off. If something failed, run it again.`); });
export async function launch() {
  const prof = fs.mkdtempSync(path.join(os.tmpdir(), 'taste-shot-'));
  const c = spawn(find(), ['--remote-debugging-port=0', '--no-sandbox', '--disable-features=IsolateSandboxedIframes,IsolateOrigins,site-per-process', '--disable-site-isolation-trials', '--user-data-dir=' + prof, 'about:blank'], {stdio: ['ignore', 'ignore', 'pipe']});
  const ws = await new Promise((r, j) => { let b = ''; c.stderr.on('data', d => { b += d; const m = b.match(/ws:\/\/\S+/); if (m) r(m[0]); }); setTimeout(() => j(new Error('no browser: ' + b.slice(0, 300))), 10000).unref(); });
  const http = ws.replace(/^ws:/, 'http:').replace(/\/devtools.*/, '');
  return {
    /** Opens a tab. cookie: "a=b; c=d" for the page's own site. */
    async page(url, {width = 1440, height = 950, dark = true, cookie = ''} = {}) {
      const t = await (await fetch(http + '/json/new?about:blank', {method: 'PUT'})).json(), s = new WebSocket(t.webSocketDebuggerUrl); await new Promise(r => { s.onopen = r; });
      let n = 0; const wait = new Map(), ctx = new Map(), frames = new Map(), errors = [];
      s.onmessage = e => { const m = JSON.parse(e.data);
        if (m.id) { wait.get(m.id)?.(m); wait.delete(m.id); return; }
        const p = m.params;
        if (m.method === 'Runtime.executionContextCreated' && p.context.auxData?.isDefault) ctx.set(p.context.auxData.frameId, p.context.id);
        if (m.method === 'Runtime.executionContextDestroyed') for (const [f, i] of ctx) if (i === p.executionContextId) ctx.delete(f);
        if (m.method === 'Page.frameNavigated') frames.set(p.frame.id, p.frame.url);
        if (m.method === 'Page.frameDetached' && p.reason !== 'swap') { frames.delete(p.frameId); ctx.delete(p.frameId); }
        if (m.method === 'Network.loadingFailed' && p.errorText === 'net::ERR_NETWORK_CHANGED') broken++;
        if (m.method === 'Runtime.exceptionThrown') errors.push(p.exceptionDetails.exception?.description?.slice(0, 300) || p.exceptionDetails.text);
        if (m.method === 'Runtime.consoleAPICalled' && p.type === 'error') errors.push(p.args.map(a => a.value ?? a.description).join(' ').slice(0, 300)); };
      const send = async (method, params = {}) => { const m = await new Promise(r => { wait.set(++n, r); s.send(JSON.stringify({id: n, method, params})); }); if (m.error) throw new Error(method + ': ' + m.error.message); return m.result; };
      await send('Runtime.enable'); await send('Page.enable'); await send('Network.enable');
      await send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: width < 600});
      await send('Emulation.setEmulatedMedia', {features: [{name: 'prefers-color-scheme', value: dark ? 'dark' : 'light'}]});
      for (const c of cookie.split('; ').filter(Boolean)) { const i = c.indexOf('='); await send('Network.setCookie', {name: c.slice(0, i), value: c.slice(i + 1), url: new URL(url).origin}); }
      /** where: '' for the page itself, or part of a frame's address. */
      const context = where => { if (!where) return undefined; for (const [f, u] of [...frames].reverse()) if (u.includes(where) && ctx.has(f)) return ctx.get(f); throw new Error('no frame with ' + where); };
      const ev = async (expression, where = '') => { const r = await send('Runtime.evaluate', {expression, returnByValue: true, awaitPromise: true, contextId: context(where)}); if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text); return r.result.value; };
      const until = async (expression, where = '', ms = 8000) => { const end = Date.now() + ms; let last; for (;;) { try { const v = await ev(expression, where); if (v) return v; last = v; } catch (e) { last = e.message; } if (Date.now() > end) throw new Error(`waited ${ms} ms for ${expression.slice(0, 120)} (last: ${String(last).slice(0, 200)})`); await nap(60); } };
      const spot = async (q, where) => { const b = await ev(`(()=>{const e=document.querySelector(${JSON.stringify(q)});if(!e)return null;e.scrollIntoView({block:'nearest',inline:'nearest'});const r=e.getBoundingClientRect();return r.width?[r.left+r.width/2,r.top+r.height/2]:null})()`, where); if (!b) throw new Error('nothing to click at ' + q); if (!where) return b; const o = await ev(`(()=>{const f=document.querySelector('iframe').getBoundingClientRect();return [f.left,f.top]})()`); return [b[0] + o[0], b[1] + o[1]]; };
      /** down: what happens while the button is held. */
      const mouse = async (x, y, count = 1, down) => { for (let i = 1; i <= count; i++) for (const type of ['mousePressed', 'mouseReleased']) { if (type === 'mouseReleased') await down?.(); await send('Input.dispatchMouseEvent', {type, x, y, button: 'left', clickCount: i}); } };
      await send('Page.navigate', {url});
      return {send, ev, until, errors, mouse, frames: () => [...frames.values()],
        click: async (q, where = '', count = 1, down) => mouse(...await spot(q, where), count, down),
        key: async (key, code = key, vk = {Tab: 9, Enter: 13, Escape: 27, ' ': 32}[key] ?? 0) => { for (const type of ['keyDown', 'keyUp']) await send('Input.dispatchKeyEvent', {type, key, code, windowsVirtualKeyCode: vk, text: type === 'keyDown' && key === 'Enter' ? '\r' : undefined}); },
        type: text => send('Input.insertText', {text}),
        shot: async file => { const r = await send('Page.captureScreenshot', {format: 'jpeg', quality: 70}); fs.mkdirSync(path.dirname(file), {recursive: true}); fs.writeFileSync(file, Buffer.from(r.data, 'base64')); },
        goto: u => send('Page.navigate', {url: u}), back: async () => ev('history.back()'), close: () => s.close()};
    },
    async close() { await new Promise(r => { c.on('exit', r); c.kill(); }); fs.rmSync(prof, {recursive: true, force: true, maxRetries: 5, retryDelay: 100}); }
  };
}
