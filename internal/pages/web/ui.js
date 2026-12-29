'use strict';
// Tabs, the switch between shows and movies, the one window, the one message, and the place on the page.
(() => {
  const $ = id => document.getElementById(id), views = {}, order = ['you', 'want', 'mine'];
  const svg = (d, more = '') => `<svg viewBox="0 0 24 24" aria-hidden="true"${more}>${d}</svg>`;
  const thumb = '<path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.500 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.760a2 2 0 0 0 1.790-1.110L12 2a3.130 3.130 0 0 1 3 3.880Z"/>';
  taste.icon = {up: svg(thumb), down: svg(thumb, ' class="turn"'), plus: svg('<path d="M12 5v14M5 12h14"/>'), tick: svg('<path d="m5 12.500 4.500 4.500L19 7.500"/>'), x: svg('<path d="M6 6l12 12M18 6 6 18"/>'),
    heart: svg('<path d="M19 14c1.490-1.460 3-3.210 3-5.500A5.500 5.500 0 0 0 16.500 3c-1.760 0-3 .500-4.500 2-1.500-1.500-2.740-2-4.500-2A5.500 5.500 0 0 0 2 8.500c0 2.300 1.500 4.050 3 5.500l7 7Z"/>')};
  /** The key of the text for the side that is open, or for a title when args.id is given: <key>.movie says about movies what <key> says about shows. */
  const about = (key, args, form = '') => (args.id === undefined ? taste.side : taste.kind(args.id)) === 'movie' && Object.hasOwn(taste.texts, `${key}.movie${form}`) ? `${key}.movie` : key;
  /** taste.t and taste.tn for texts that there may be two of. */
  taste.ts = (key, args = {}) => taste.t(about(key, args), args);
  taste.tsn = (base, n, args = {}) => taste.tn(about(base, args, '.other'), n, args);
  /** How long a movie is, such as "2 h 46 min", or '' when that isn't known. */
  taste.length = ({minutes = 0}) => { const h = Math.floor(minutes / 60), m = minutes % 60; return minutes ? taste.t(!h ? 'show.length_minutes' : m ? 'show.length' : 'show.length_hours', {h, m}) : ''; };
  /** Registers a view: {draw(state), restore?(place)}. draw runs on every new state while the view is showing, and when it is shown. */
  taste.view = (name, v) => { views[name] = v; };
  let now = '', bare = true, going = false, both, drawn = ''; // bare: the first visit is still at its beginning, without tabs. going: the other side is on its way. both: whether HolyArrs had both sides on when this page opened. drawn: the tabs as they were made last
  /** Draws the tabs and the switch, but only when something about them is different: a button that is replaced while the mouse is down on it gets no click. For the same reason the count changes in place.
   *  Each keeps room for its widest text (data-room), so none ever moves, and the focus stays on the same one.
   *  While the first visit shows what to choose from, it stands where For you will be. When a side is switched on or off in HolyArrs meanwhile, nothing moves until the page
   *  opens anew: a switch that isn't needed any more keeps its room, out of sight, and stays as it was for someone who has to get away from the side that is off. */
  const tabs = s => {
    const nav = $('tabs'), n = s?.want.length ?? 0, on = now === 'first' ? 'you' : now, two = both ??= s?.sides && s.sides.length > 1, {tab, side} = nav.contains(document.activeElement) ? document.activeElement.dataset : {};
    const name = (k, kind = s?.side) => taste.esc(taste.t(k === 'mine' && kind === 'movie' ? 'tab.mine.movie' : 'tab.' + k)), room = k => k === 'want' ? `${name(k)} (${'0'.repeat(Math.max(2, String(n).length))})` : k === 'mine' && two ? `${name(k, 'show')}\n${name(k, 'movie')}` : name(k);
    const html = order.map(k => `<button type="button" data-tab="${k}" data-room="${room(k)}" ${k === on ? 'class="on" aria-current="page"' : ''}>${name(k)}</button>`).join('')
      + (two ? `<div class="sides" role="group" aria-label="${taste.esc(taste.t('side.label'))}"${s.sides.length < 2 && s.sides.includes(taste.side) ? ' style="visibility:hidden"' : ''}>${['show', 'movie'].map(k => { const word = taste.esc(taste.t('side.' + k)); return `<button type="button" data-side="${k}" data-room="${word}"${k === taste.side ? ' aria-current="true"' : ''}>${word}</button>`; }).join('')}</div>` : '');
    const anew = html !== drawn; if (anew) drawn = nav.innerHTML = html;
    const list = nav.querySelector('[data-tab=want]'), text = taste.t('tab.want') + (n ? ` (${taste.num(n)})` : ''); if (list.textContent !== text) list.textContent = text;
    if (!anew) return;
    if (tab || side) nav.querySelector(tab ? `[data-tab="${tab}"]` : `[data-side="${side}"]`)?.focus({preventScroll: true});
    if ((tab || side) && !nav.contains(document.activeElement)) home();
  };
  /** Whether the first visit is still at its beginning, where nothing else is offered yet. */
  taste.bare = yes => { bare = yes; frame(); };
  const frame = () => { $('tabs').hidden = !order.includes(now) && (now !== 'first' || bare); };
  /** Where the focus goes when its place is gone. */
  const home = () => $('tabs').querySelector('.on')?.focus({preventScroll: true});
  /** Shows one view. */
  taste.show = (name, keep = false) => {
    const from = document.activeElement?.closest('.view');
    if (now === 'you' && name !== 'you') rails(); now = name; for (const e of document.querySelectorAll('.view')) e.hidden = e.id !== name;
    frame(); tabs(taste.state); if (taste.state) views[name]?.draw(taste.state); putRails();
    if (from?.hidden) home(); if (!keep) { scrollTo(0, 0); taste.say(''); } taste.moved();
  };
  taste.tab = () => now;
  taste.on(s => { if (!now || going) return; tabs(s); views[now]?.draw(s); });
  $('tabs').addEventListener('click', e => {
    const {tab, side} = e.target.closest('button')?.dataset ?? {}; if (going) return;
    if (side) taste.go(side); else if (tab) taste.show(tab === 'you' && taste.choosing?.() ? 'first' : tab);
  });
  /** Opens the other side, on the same tab and as it was left there. Until its state is here, what is up stays and takes no clicks, and then it all changes at once.
   *  The page doesn't scroll, unless the switch was out of sight, so that it stays under the finger.
   *  back: the side that is open once more, at the same place, for someone who comes back to it, see reopen.js. Says whether that worked. */
  taste.go = async (side, back = false) => {
    if (going || side === taste.side && !back) return;
    const from = taste.side, scroll = Math.min(scrollY, $('tabs').offsetTop), still = on => { going = on; for (const e of document.querySelectorAll('.view')) e.inert = on; };
    taste.say(''); still(true);
    for (const b of $('tabs').querySelectorAll('[data-side]')) if (b.dataset.side === side) b.setAttribute('aria-current', 'true'); else b.removeAttribute('aria-current');
    await keep(); taste.side = side; // the place first: the side that is saved last is the one to begin with next time
    const r = await taste.send({do: 'state', open: true, lang: taste.lang, zone: Intl.DateTimeFormat().resolvedOptions().timeZone}), s = taste.state; still(false);
    if (s.side !== side) { taste.side = from; drawn = ''; tabs(s); return taste.say(r.say); }
    const p = s.place; if (back) { if (r.ok) taste.restore(p); return r.ok; }
    if (s.first) { taste.here.taps = p.taps; taste.show('first', true); scrollTo(0, scroll); } else taste.restore({...p, tab: now === 'first' ? 'you' : now, open: '', scroll});
  };

  // The window. It stays one element for the whole page.
  const win = $('win'); let onclick = null, onclose = null, back = null, since = 0;
  /** Opens or redraws the window. label names it for screen readers. onclick gets the click event; the close button works by itself. */
  taste.window = (html, o = {}) => {
    win.innerHTML = `<button type="button" class="x" data-close aria-label="${taste.esc(taste.t('say.close'))}">${taste.icon.x}</button>${html}`;
    win.setAttribute('aria-label', o.label ?? ''); onclick = o.onclick ?? null; onclose = o.onclose ?? null;
    if (!win.open) { taste.say(''); back = document.activeElement; win.showModal(); win.scrollTop = 0; since = Date.now(); }
  };
  taste.closeWindow = () => { if (win.open) win.close(); };
  // A double click that opened the window must not close it again or press anything in it.
  win.addEventListener('click', e => { if (e.detail > 1 && Date.now() - since < 600) return e.preventDefault(); if (e.target === win || e.target.closest('[data-close]')) return taste.closeWindow(); onclick?.(e); });
  win.addEventListener('close', () => { if (win.open) return; const f = onclose; onclick = onclose = null; win.innerHTML = ''; taste.here.open = ''; f?.(); if (back?.isConnected) back.focus({preventScroll: true}); back = null; taste.moved(); });

  // The message at the bottom (at the top on phones and short screens). On the page it comes right after the tabs, so it is one step back from the card.
  let timer = 0, buttons = [], before = null; // before: what had the focus when the message came
  /** Leaves 9 seconds after the last key, and not while the focus is in it: with a keyboard it takes longer to get there. */
  const leave = () => { clearTimeout(timer); timer = setTimeout(() => $('toast').contains(document.activeElement) ? leave() : taste.say(''), 9000); };
  addEventListener('keydown', () => { if (timer) leave(); });
  // A held Enter presses a button once, not again and again.
  addEventListener('keydown', e => { if (e.repeat && e.key === 'Enter' && e.target.closest?.('button')) e.preventDefault(); });
  /** Shows a message with buttons [{text, do}]. '' hides it. It leaves by itself after 9 seconds unless keep. */
  taste.say = (text, list = [], keep = false) => {
    const box = $('toast'); clearTimeout(timer); timer = 0; buttons = list;
    if (box.contains(document.activeElement)) { before?.focus({preventScroll: true}); if (box.contains(document.activeElement)) home(); }
    box.hidden = !text; if (!text) return;
    before = document.activeElement; box.innerHTML = `<span>${taste.esc(text)}</span>${list.length ? `<span>${list.map((b, i) => `<button type="button" data-i="${i}">${taste.esc(b.text)}</button>`).join(' ')}</span>` : ''}`;
    if (!keep) leave();
  };
  $('toast').addEventListener('click', e => { const b = e.target.closest('[data-i]'); if (b) buttons[+b.dataset.i]?.do(); });

  // HolyArrs writes white on its own buttons wherever that can be read, also in themes that suggest black.
  const paint = () => { const d = document.documentElement, c = document.createElement('canvas').getContext('2d'); c.fillStyle = getComputedStyle(d).getPropertyValue('--ha-accent-fill').trim() || '#d42d24'; c.fillRect(0, 0, 1, 1);
    const [r, g, b] = [...c.getImageData(0, 0, 1, 1).data].map(v => (v /= 255) <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4); d.style.setProperty('--on', 1.05 / (.2126 * r + .7152 * g + .0722 * b + .05) >= 4 ? '#fff' : 'var(--ha-on-accent,#111)'); };
  let was = ''; const look = () => { const f = getComputedStyle(document.documentElement).getPropertyValue('--ha-accent-fill'); if (f !== was || !was) { was = f; paint(); } };
  look(); new MutationObserver(look).observe(document.documentElement, {attributes: true, attributeFilter: ['style', 'data-ha-mode', 'data-ha-theme']});

  // The place: saved half a second after it changes, so a reopened page comes back where it was. While someone taps what they loved it is 4 seconds, because
  // each time costs two of the calls that HolyArrs allows in a minute. They count from the first change that isn't saved, so whoever goes on tapping and then leaves
  // loses only the last few. Once the picks are being made they begin anew: the taps are saved with those. A click outside the posters saves it at once: it may lead away.
  let later = 0, saved = ''; // what was saved last: saving it again would only cost calls
  taste.place = () => ({tab: order.includes(now) ? now : '', filter: taste.here.filter, words: taste.here.words, open: taste.here.open, scroll: Math.round(scrollY), rails: rails(), taps: taste.here.taps});
  // Hidden rows read as 0, so the last real positions are kept while another tab is open.
  let kept = []; const rails = () => { if (now === 'you') kept = [...document.querySelectorAll('#you .rail')].map(e => Math.round(e.scrollLeft)); return kept; };
  /** Puts the rows where they were, once: when For you is drawn for the first time after the place came back. */
  let due = null; const putRails = () => { if (now !== 'you' || !due) return; document.querySelectorAll('#you .rail').forEach((e, i) => { e.scrollLeft = due[i] ?? 0; }); due = null; };
  /** Saves the place now, one after the other. */
  let last = Promise.resolve(); const keep = () => {
    clearTimeout(later); later = 0; const place = taste.place(), text = JSON.stringify(place); if (!order.includes(now) && now !== 'first' || text === saved) return last;
    saved = text; return last = taste.send({do: 'place', place, quiet: true}).then(r => { if (!r.ok) saved = ''; });
  };
  taste.moved = () => { if (later && now === 'first' && taste.choosing?.()) return; clearTimeout(later); later = setTimeout(() => { later = 0; if (!going) keep(); }, now === 'first' ? 4000 : 500); };
  taste.keep = keep;
  addEventListener('scroll', taste.moved, {passive: true, capture: true});
  addEventListener('click', e => { if (now === 'first' && !going && !e.target.closest?.('.view')) keep(); }, true);
  /** Puts the page back to a saved place. */
  taste.restore = p => {
    Object.assign(taste.here, {filter: p.filter || 'all', words: p.words || '', open: '', taps: p.taps ?? []}); due = kept = p.rails ?? [];
    taste.show(order.includes(p.tab) ? p.tab : 'you', true); views[now]?.restore?.(p);
    scrollTo(0, p.scroll || 0);
    if (p.open && taste.state.shows[p.open]) (now === 'mine' ? taste.mineWindow : taste.showWindow)?.(p.open);
    saved = JSON.stringify(taste.place());
  };
})();
