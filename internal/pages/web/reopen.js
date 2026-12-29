'use strict';
// Opens the page anew where that is needed: for another language, for another person, and when a click didn't get through.
// The new page comes back where the old one was. And it notices when somebody comes back to a page that was left open.
(() => {
  const {esc, t} = taste, HOME = '/add-ons/taste/home', AWAY = 3600000, win = document.getElementById('win');
  const nap = ms => new Promise(r => setTimeout(r, ms));
  // Actions that change nothing the person did: when one gets lost, no click is lost with it. "requested" only notes what HolyArrs has already.
  const LOOKS = ['state', 'place', 'search', 'plex-check', 'requested'];
  const TABS = ['you', 'want', 'mine'];
  let leaving = false, unsaved = null, cover = null, stood = '', about = '', said = ''; // the message with Undo that is showing, and its show. unsaved: a note that got lost

  const {send, open, say} = taste;
  taste.send = async action => {
    const r = await send(action); if (action.do === 'note') unsaved = r.lost ? action : null; if (r.lost && !LOOKS.includes(action.do)) taste.carryOn(t('line.not_saved'));
    if (r.ok && ['answer', 'skip', 'clear'].includes(action.do)) about = action.id;
    return r;
  };
  taste.say = (text, list = [], keep = false) => { said = list.some(b => b.text === t('say.undo')) ? text : ''; say(text, list, keep); };
  /** Shows the message again that the page had before it opened itself anew, as long as there is something to undo. */
  taste.sayAgain = p => {
    if (!p.said || !taste.state.undo) return;
    const a = taste.state.answers[p.about]?.answer, list = !a && taste.state.day.skipped.includes(p.about) ? taste.afterSkip(p.about) : [{text: t('say.undo'), do: () => taste.undo(p.about)}];
    if (a === 'want') list.push({text: t('say.see_list'), do: () => taste.show('want')}); else if (a && a !== 'still') list.push({text: t('say.add_note'), do: () => taste.noteBox(p.about)});
    about = p.about; taste.say(p.said, list);
  };

  /** Waits until nothing is under way. */
  const quiet = async () => { do await nap(30); while (taste.busy); };
  // What the keyboard can be on, by its data- names. With the part of the page around it, that is enough to find it again.
  const NAMES = ['tab', 'side', 'a', 'go', 'show', 'f', 'mine', 'w', 'p', 'h', 'never', 'close', 'open'];
  /** Where the keyboard is, as a selector, such as '#you [data-a="skip"]'. '' when the mouse is used: then no ring should turn up. */
  const spot = () => {
    const e = document.activeElement, part = e?.closest('#tabs,#win,#all,.view'), name = NAMES.find(k => e?.hasAttribute(`data-${k}`)), row = e?.closest('[data-id]'); if (!part || !name || !e.matches(':focus-visible')) return '';
    return `#${part.id} ${row ? `[data-id=${JSON.stringify(row.dataset.id)}] ` : ''}[data-${name}=${JSON.stringify(e.getAttribute(`data-${name}`))}]`;
  };
  taste.spot = spot;
  /** Puts the keyboard back there, or on the open tab when that is gone. */
  taste.refocus = where => { if (where) (document.querySelector(where) ?? document.querySelector('#tabs [aria-current]'))?.focus({preventScroll: true}); };
  /** Saves the place, says who it is, and opens the page anew. HolyArrs only does it within a few seconds after a click. */
  const reopen = async () => {
    await quiet(); leaving = true; // from here on a click would get lost, so none is taken
    if (unsaved && (await taste.send({...unsaved, quiet: true})).lost) { leaving = false; return; } // still no way through: the page stays, and so does what was typed
    const looks = taste.told(); // on a first visit the place is saved already, and only this makes it worth a call
    if (TABS.includes(taste.tab()) || looks && taste.tab() === 'first') await send({do: 'place', place: {...taste.place(), focus: cover ? stood : spot(), said, about: said && about}, again: true, quiet: true, looks});
    if ((await open(HOME)).status === 200) await nap(8000); // by then this page is gone
    leaving = false;
  };
  /** Opens the page anew because of a click that needs it, such as another language. When HolyArrs doesn't do it, a button offers it. */
  taste.renew = async () => { if (leaving) return; await reopen(); taste.carryOn(); };
  for (const e of ['click', 'submit', 'keydown']) addEventListener(e, x => { if (leaving) { x.preventDefault(); x.stopImmediatePropagation(); } }, true);

  // HolyArrs keeps the page's address for as long as the page is open, also for days. So whoever comes back after an hour or more gets what a visit
  // gets, before their first click: a new day's picks, and a look into Plex. Nothing happens while something is half done: "Seen it" without a rating
  // (data-a=back leads back from there), a typed text, or a window that wouldn't come back.
  const safe = () => !leaving && !cover && TABS.includes(taste.tab()) && !document.querySelector('.view:not([hidden]) [data-a=back],#win [data-a=back]') && (!win.open || !!taste.here.open) && !document.activeElement?.matches('input,textarea');
  let used = Date.now(); const here = async () => { // used: the last sign of life
    if (document.visibilityState === 'hidden') return;
    const away = Date.now() - used > AWAY, at = away && spot(); used = Date.now(); if (!away) return; taste.picsAgain();
    for (let i = 0; i < 3 && safe() && !await taste.go(taste.side, true); i++) await nap(3000); // right after a computer slept, HolyArrs may need a moment
    taste.refocus(at);
  };
  /** Whether nobody is there. What looks again by itself waits meanwhile, or a forgotten page would go on asking for days. */
  taste.idle = () => document.visibilityState === 'hidden' || Date.now() - used > 600000;
  for (const e of ['visibilitychange', 'focus', 'pageshow', 'pointermove', 'pointerdown', 'keydown']) addEventListener(e, here, {capture: true, passive: true});

  /** Covers the page with one button that opens it anew. text says what went wrong, if anything did. */
  taste.carryOn = (text = '') => {
    if (cover) { if (text) cover.querySelector('p').textContent = text; return; }
    // A note that was typed but not saved yet is saved first, while that is still possible.
    const note = win.querySelector('form #why'); if (note && note.value !== note.defaultValue) note.form.requestSubmit();
    stood = spot(); if (stood && TABS.includes(taste.tab())) send({do: 'place', place: {...taste.place(), focus: stood}, quiet: true}); // the button may be pressed too late for that
    cover = document.createElement('dialog'); cover.setAttribute('aria-label', t('app.name'));
    cover.style.cssText = 'box-sizing:border-box;width:100vw;height:100dvh;max-width:none;max-height:none;margin:0;border-radius:0;padding:24px;background:color-mix(in srgb,var(--bg) 82%,transparent)';
    cover.innerHTML = `<div style="display:grid;place-content:center;justify-items:center;gap:18px;height:100%;text-align:center"><p class="q" role="alert">${esc(text)}</p><button type="button" class="btn main">${esc(t('app.carry_on'))}</button></div>`;
    cover.addEventListener('click', e => { if (e.target.closest('button') && !leaving) reopen(); });
    cover.addEventListener('close', () => cover.showModal()); // Escape doesn't bring the page back to life
    document.body.append(cover); cover.showModal();
  };
})();
