'use strict';
// For you: the top card, its five small pictures and the rows. The card's height is fixed and rows are built once a day, so nothing moves.
taste.start(() => {
  const {esc, t, ts} = taste, SET = 5, LOCK = 350, you = document.getElementById('you'), win = document.getElementById('win');
  you.innerHTML = `<section class="hero" tabindex="-1"><div class="back"></div><div class="body" aria-live="polite"></div><div class="up"></div><button type="button" class="btn fresh" hidden>${esc(t('you.fresh'))}</button></section><div class="rows"></div><p class="courtesy">${esc(t('imdb.courtesy'))}</p>`;
  const [hero, rows] = you.children, [back, body, up, fresh] = hero.children;
  let asking = '', lock = 0, busy = false, built = '', timer = 0, shown = '', held = {}, old = true; // held: the words of the card that is up
  new MutationObserver(() => { if (you.hidden) old = true; }).observe(you, {attributeFilter: ['hidden']}); // names that came meanwhile are written when the person comes back to this tab

  /** Fills an element, but leaves it alone when nothing changed. Says whether it changed. */
  const put = (e, html) => e.was !== html && (e.innerHTML = e.was = html, true);
  const words = (title, text, more = '') => `<h1>${esc(t(title))}</h1><p class="q">${esc(ts(text))}</p>${more}`;
  /** Whether there are no picks although enough is rated on this side for some: then HolyArrs can't look anything up. */
  const away = s => !s.day.rows.length && !s.day.cards.length && Object.entries(s.answers).filter(([id, a]) => taste.kind(id) === s.side && ['loved', 'liked'].includes(a.answer)).length >= 3;
  /** The ways to more to go on: the list of the first visit when the program offers it, and rating what was seen. */
  const rate = () => { const go = taste.button('mine', esc(ts('you.empty_go'))); return taste.state.offer ? `<div class="acts">${taste.button('list', esc(t('you.list')), 'main')}${go}</div>` : go; };
  /** What the card says when there is no show to put on it. With too little to go on tomorrow would bring the same, so then nothing is promised. Else new picks come
   *  tomorrow, unless today's try found none: then the day is still an older one. */
  const calm = s => s.offer ? words(s.day.cards.length ? 'you.done' : 'you.empty', 'you.empty_how', rate()) : s.day.rows.length ? words('you.done', 'you.done_rows') : s.building ? words('you.building', 'app.starting')
    : s.day.cards.length ? s.day.date && s.day.date < s.today ? words('you.done', 'you.empty_how', rate()) : words('you.done', 'you.done_tomorrow') : away(s) ? words('you.empty', 'you.empty_away') : words('you.empty', 'you.empty_how', rate());
  /** On a phone the card is as high as the room under the name, the switch and the tabs, so that its buttons can be reached without scrolling. Measured once for a width: after that nothing moves. */
  let wide = 0; const measure = () => {
    if (you.hidden || innerWidth === wide) return; wide = innerWidth;
    hero.style.setProperty('--high', `${Math.round(Math.min(640, Math.max(400, innerHeight - scrollY - hero.getBoundingClientRect().top - 8)))}px`);
  };
  /** The text ends at the bottom, so the buttons always stay. What is too much, with large letters on a small screen, gives way in this order:
   *  lines of the description but the first, the number of votes on IMDb, the second line of the name, the rest of the description,
   *  the reasons after the first, the way to HolyArrs, and the rating. */
  const fit = () => {
    measure(); const name = body.firstElementChild; if (!name) return;
    const [ov, rate, link] = ['.ov', '.imdb', '.more'].map(q => body.querySelector(q)), more = [...body.querySelectorAll('.because>span')].slice(1), top = e => parseFloat(getComputedStyle(e).paddingTop), room = top(body), tight = () => Math.round(name.offsetTop + top(name)) < room; // the name's own padding is room for accents
    const lines = n => { if (ov) { ov.hidden = !n; ov.style.webkitLineClamp = n; } };
    name.style.webkitLineClamp = ''; rate?.removeAttribute('data-short'); for (const e of [...more, link, rate]) if (e) e.hidden = false;
    for (let n = 12; lines(n), n > 1 && tight(); n--);
    if (tight()) rate?.setAttribute('data-short', '');
    if (tight()) name.style.webkitLineClamp = 1;
    if (tight()) lines(0);
    for (const e of [...more.reverse(), link, rate]) if (e && tight()) e.hidden = true;
    taste.rated();
  };

  const drawCard = s => {
    const d = s.day, c = d.cards[d.cur], first = d.cur - d.cur % SET, had = hero.contains(document.activeElement) ? document.activeElement.dataset : null;
    if (asking !== c?.id) asking = '';
    if (old || shown !== c?.id) { shown = c?.id; held = c ? taste.held(c) : {}; }
    hero.classList.toggle('calm', !c); fresh.hidden = !d.fresh;
    put(back, c ? taste.picture(s.shows[c.id], 'w1280', 'bg') : '');
    // The large pictures of the other cards of this set come together, and from its third card on those of the next set.
    taste.picsAhead(d.cards.slice(first, first + (d.cur > first + 1 ? 2 : 1) * SET).filter(x => x !== c).map(({id}) => taste.img('w1280', s.shows[id].backdrop)));
    if (put(body, c ? taste.inside(c, {ask: !!asking, held, extra: taste.button('skip', esc(t('act.skip')), 'quiet')}) : calm(s))) { lock = Date.now() + LOCK; fit(); }
    put(up, c ? d.cards.slice(first, first + SET).map(({id}, i) => {
      const now = first + i === d.cur, done = !!s.answers[id]?.answer, name = s.shows[id].name;
      return `<button type="button" data-go="${first + i}" class="${now ? 'now' : done ? 'did' : ''}"${now ? ' aria-current="true"' : ''} title="${esc(name)}" aria-label="${esc(done ? t('you.answered', {name}) : name)}">${taste.picture(s.shows[id], 'w780')}${done ? taste.icon.tick : ''}</button>`;
    }).join('') : '');
    // The pressed button may be gone. Keep the focus on the same one of the new card, or its first.
    if (had && (!hero.contains(document.activeElement) || document.activeElement.hidden)) (hero.querySelector(`[data-a="${had.a}"],[data-go="${had.go}"]`) ?? body.querySelector('[data-a]') ?? hero).focus({preventScroll: true});
  };

  const drawRows = s => {
    const key = JSON.stringify(s.day.rows.map(r => [r.key ?? r.title, r.show, r.items.map(c => c.id)])), all = q => [...rows.querySelectorAll(q)];
    if (key !== built) {
      built = key;
      rows.innerHTML = s.day.rows.map((r, n) => `<div class="row"><h2>${esc(r.title)}</h2><div class="rail">${r.items.map(({id}, i) => `<button type="button" class="pc" data-show="${esc(id)}" data-row="${n}" data-i="${i}">${taste.picture(s.shows[id], 'w342')}<h3><bdi>${esc(taste.nameOf(s.shows[id]))}</bdi></h3><small></small></button>`).join('')}</div></div>`).join('');
    } else if (old) { // in place, so that every row keeps its scroll
      all('h2').forEach((e, n) => { e.textContent = s.day.rows[n].title; }); all('h3 bdi').forEach(e => { e.textContent = taste.nameOf(s.shows[e.closest('.pc').dataset.show]); });
    }
    old = false;
    for (const e of all('.pc')) {
      const id = e.dataset.show, off = ['disliked', 'dropped', 'not_for_me'].includes(s.answers[id]?.answer), word = taste.stateWord(id), imdb = word ? '' : taste.imdbWord(s.shows[id], true), here = s.shows[id].library;
      e.classList.toggle('off', off); e.lastChild.classList.toggle('good', !off && !imdb); e.lastChild.textContent = word || [imdb, here ? t(imdb ? 'show.library_short' : 'show.library') : ''].filter(Boolean).join(' · ');
    }
  };

  /** While new picks are being made, asks again now and then. Not behind an open window, since its show may be gone from the new picks. */
  const wait = ms => { clearTimeout(timer); timer = setTimeout(async () => {
    if (taste.tab() !== 'you') return;
    if (win.open || taste.idle()) return wait(ms);
    if (!(await taste.send({do: 'state', zone: Intl.DateTimeFormat().resolvedOptions().timeZone})).ok) wait(10000);
  }, ms); };

  taste.view('you', {draw(s) { measure(); drawCard(s); drawRows(s); clearTimeout(timer); if (s.building) wait(2000); else if (away(s)) wait(30000); }});
  new ResizeObserver(fit).observe(hero);

  /** Passes a card or takes its answer back, then says so. */
  const tell = async (what, id, key) => {
    const name = taste.state.shows[id].name, then = what === 'skip' ? taste.afterSkip(id) : [{text: t('say.undo'), do: () => taste.undo(id)}], r = await taste.send({do: what, id});
    if (r.ok && what === 'skip' && !r.state.day.skipped.includes(id)) return; // answered in another tab meanwhile: nothing was skipped, the card just moves on
    taste.say(r.ok ? t(key, {name}) : r.say, r.ok ? taste.fits(id, then) : []);
  };
  hero.addEventListener('click', async e => {
    const b = e.target.closest('button'), d = taste.state.day, id = d.cards[d.cur]?.id; if (!b || busy || b.dataset.open) return;
    const {a, go} = b.dataset;
    if (a && Date.now() < lock) return;             // a double click must not answer the next card
    if (a === 'mine') return taste.show('mine');
    if (a === 'seen' || a === 'back' || +go === d.cur) { asking = a === 'seen' ? id : ''; return drawCard(taste.state); }
    busy = true; hero.setAttribute('aria-busy', 'true');
    try {
      if (a === 'list') await taste.pickAgain();
      else if (a === 'skip') await tell('skip', id, 'said.skip');
      else if (taste.takesBack(id, b)) await tell('clear', id, a === 'want' ? 'said.off_list' : 'said.cleared');   // the same answer again takes it back, as in the window
      else if (a) await taste.answer(id, a);
      else { asking = ''; const r = await taste.send(b === fresh ? {do: 'new-picks'} : {do: 'go', n: +go}); if (!r.ok) taste.say(r.say); }
    } finally { busy = false; hero.removeAttribute('aria-busy'); }
  });
  rows.addEventListener('click', e => { const p = e.target.closest('.pc'); if (p) taste.showWindow(p.dataset.show, taste.state.day.rows[p.dataset.row].items[p.dataset.i]); });
});
