'use strict';
// The page's line to its program and to HolyArrs. See docs/contract.md.
const taste = (() => {
  const subs = [], waiting = new Map(), calls = new Map(), views = [];
  let n = 0;
  const run = Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
  const t = {state: null, who: '', side: '', texts: {}, languages: [], choice: '', here: {filter: 'all', words: '', open: ''}};
  t.esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
  /** The name of a TMDB picture for data-pic, or '' when there is none. size: w185, w342, w780 or w1280. */
  t.img = (size, url) => { const f = String(url ?? '').split('/').pop(); return /^[A-Za-z0-9_-]+\.(jpg|png)$/.test(f) ? `${size}/${f}` : ''; };
  /** What a title is, 'movie' or 'show', and the number HolyArrs knows it by. A movie's id is m and the number. */
  t.kind = id => String(id).startsWith('m') ? 'movie' : 'show';
  t.number = id => String(id).replace(/^m/, '');
  /** The scripts of the views wait in here until it is known who is looking. main.js lets them begin, in the order of index.html. */
  t.start = f => { views.push(f); };
  t.begin = () => { for (const f of views.splice(0)) f(); };
  t.on = f => { subs.push(f); if (t.state) f(t.state); };
  let had = {nr: 0}; // the shows and answers of the last state, as the program sent them, and their number
  /** Whether a state is older than the one that is here: the program makes them one after the other, but they can arrive in another order. More than a minute older
   *  can't be. Then the program's clock was set back. */
  const late = s => t.state?.side === s.side && s.turn < t.state.turn && t.state.turn - s.turn < 6e7;
  /** Takes a new state, with its number if it has one. One for a side that isn't open any more came too late, and is left alone.
   *  A part has only the shows and answers that are new or different, and null for those that are gone. The others are put in here, so the views always see a whole state. */
  t.apply = (s, nr = 0) => {
    if (t.side && s.side !== t.side) return; t.side = s.side;
    if (s.part) for (const k of ['shows', 'answers']) s[k] = Object.fromEntries(Object.entries({...had[k], ...s[k]}).filter(([, x]) => x));
    had = {nr, shows: {...s.shows}, answers: {...s.answers}}; // the views may add to what they get
    t.state = s; for (const x of Object.values(s.shows)) x.name ||= t.t(t.kind(x.id) === 'movie' ? 'line.no_name.movie' : 'line.no_name', {id: t.number(x.id)}); for (const r of s.day.rows) r.title ??= t.t(r.key, {name: s.shows[r.show]?.name}); for (const f of subs) f(s);
  };
  const pack = o => btoa(String.fromCharCode(...new TextEncoder().encode(JSON.stringify(o)))).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '');
  const load = src => new Promise(done => { const s = document.createElement('script'); s.src = src; s.onload = () => { s.remove(); done(true); }; s.onerror = () => { s.remove(); done(false); }; document.head.append(s); });
  /** Sends one action to the program, with who it is from (taste.who) and for which side (taste.side). Always resolves: {ok, say?, state?, lost?}. lost: the program could not be reached. */
  t.send = async action => { t.busy++; try { return await send(action); } finally { t.busy--; } };
  const send = async action => {
    const op = `${run}-${++n}`, have = had.nr, src = `a/${op}/${pack({who: t.who, side: t.side, ...(have && !action.quiet && {have}), ...action})}.js`;
    let got; waiting.set(op, r => { got = r; });
    for (let i = 0; i < 2 && !got; i++) { if (i) await new Promise(r => setTimeout(r, 400)); await load(src); }
    waiting.delete(op);
    if (!got) return {ok: false, lost: true, say: t.t('app.trouble')};
    // The program sends keys and their values. The words are made here, so the views only ever see words.
    if (got.say) got.say = t.t(got.say, got.with);
    if (got.understood) got.understood = got.understood.map(k => t.t(k)); // a theme isn't a key, and stays as it is
    // Another state came meanwhile, so this part doesn't belong to what is here now. A whole one is asked for instead.
    if (got.state && late(got.state)) got.state = t.state;
    else if (got.state?.part && got.state.side === t.side && have !== had.nr) { const whole = await send({do: 'state', have: 0}); if (whole.ok) got.state = whole.state; }
    else if (got.state) t.apply(got.state, got.nr);
    return got;
  };
  /** Asks the program for up to 16 pictures of one size: {file: its data address, or null when there is no such picture}. What it can't get now is left out. */
  t.pics = async (size, files) => { const name = `pics/${size}/${files.join('~')}`; let got = {}; waiting.set(name, r => { got = r; }); await load(`${name}.js`); waiting.delete(name); return got; };
  /** Called by the files the program sends back for actions and pictures. */
  t.reply = (op, r) => waiting.get(op)?.(r);
  /** How many actions and HolyArrs calls are still under way. The page is only reopened at 0. */
  t.busy = 0;
  const post = (m, ms) => new Promise(done => { const id = ++n; const end = setTimeout(() => { calls.delete(id); done({status: 0, body: null}); }, ms); calls.set(id, r => { clearTimeout(end); calls.delete(id); done(r); }); window.parent.postMessage({...m, id}, '*'); });
  /** Asks HolyArrs' own API as the signed-in person: {status, body}. status 0: no answer in 10 seconds. */
  t.bridge = async (method, path, body) => { t.busy++; try { return await post({method, path, body}, 10000); } finally { t.busy--; } };
  /** Opens a HolyArrs page. Only works right after a click or key press. */
  t.open = path => post({open: path}, 3000);
  addEventListener('message', e => { if (e.source === window.parent && e.data && calls.has(e.data.id)) calls.get(e.data.id)({status: e.data.status, body: e.data.body ?? null}); });
  return t;
})();
