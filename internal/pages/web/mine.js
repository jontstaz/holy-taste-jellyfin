'use strict';
// My shows and My movies: everything watched or rated, with filters, search, and a window that saves in place.
taste.start(() => {
  const {esc, t, tn, ts, here} = taste, box = document.getElementById('mine'), win = document.getElementById('win');
  const RATED = ['loved', 'liked', 'disliked', 'dropped', 'not_for_me'];
  const GROUPS = {all: r => r !== 'not_for_me', unrated: r => !r, loved: r => r === 'loved', liked: r => r === 'liked', disliked: r => r === 'disliked' || r === 'dropped', not_for_me: r => r === 'not_for_me'};
  /** The rating of a show, or ''. Being on the list or still watching is no rating. */
  const rating = id => { const a = taste.state.answers[id]?.answer; return RATED.includes(a) ? a : ''; };
  const fold = s => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase(), line = text => `<p class="sub">${esc(text)}</p>`;
  box.innerHTML = `<div class="tools"><input type="search" maxlength="100" autocomplete="off" placeholder="${esc(ts('mine.find'))}" aria-label="${esc(ts('mine.find'))}"><button type="button" class="sync"></button></div>
    <div class="chips" role="group" aria-label="${esc(ts('tab.mine'))}">${Object.keys(GROUPS).map(k => `<button type="button" data-f="${k}"></button>`).join('')}</div><p class="heard" role="status"></p><div class="own posters"></div><div class="more"></div>`;
  const [find, sync, chips, heard, own, more] = ['input', '.sync', '.chips', '.heard', '.own', '.more'].map(q => box.querySelector(q));
  // shown: the shows on screen, kept because a later state may leave them out. turn: which search may still answer.
  // asked: the words already searched for. back: the place to finish restoring once the search has answered.
  // asking: a search is under way. due: newer words wait for it to end, because every search takes one of the program's few hands.
  let built = false, side = '', shown = {}, wait = 0, turn = 0, asked = '', back = null, redraw = null, asking = false, due = false;

  const tile = id => { const s = shown[id] = taste.state.shows[id]; return `<button type="button" class="pc" data-mine="${esc(id)}">${taste.picture(s, 'w342')}<h3>${taste.name(s)}</h3><small></small></button>`; };
  /** Puts one line of text below the list, or nothing. Screen readers hear it, or what is said instead. */
  const below = (text, html = text && line(text)) => { more.innerHTML = html; heard.textContent = text; };
  /** The program's order, but in the alphabet of the page's language: unrated first, then by rating, then by name. */
  const PLACE = {'': 0, loved: 1, liked: 2, disliked: 3, dropped: 3, not_for_me: 4}, sorted = (l, shows) => [...l].sort((a, b) => PLACE[rating(a)] - PLACE[rating(b)] || taste.compare(shows[a].name, shows[b].name));
  /** Builds the list. Only for another tab, filter or search. */
  const build = (delay = 300) => {
    clearTimeout(wait); turn++; asked = ''; due = false; shown = {};
    const s = taste.state, f = fold(here.words), hit = here.words ? id => fold(s.shows[id].name).includes(f) : id => GROUPS[here.filter](rating(id));
    own.innerHTML = sorted(s.mine.filter(id => s.shows[id] && hit(id)), s.shows).map(tile).join('');
    below(here.words ? ts('mine.searching') : own.firstChild ? '' : ts('mine.empty'));
    // Room for the widest count, so the chips stay where they are.
    for (const b of chips.children) b.dataset.room = `${t('mine.' + b.dataset.f)} ${'0'.repeat(String(s.mine.length).length)}`;
    marks(); if (here.words) wait = setTimeout(search, delay);
  };
  const search = async () => {
    clearTimeout(wait); if (asking) { due = true; return; }
    asked = here.words; asking = true; let r; const me = ++turn;
    try { r = await taste.send({do: 'search', words: asked}); } finally { asking = false; }
    if (due) { due = false; return search(); }
    if (me !== turn) return;
    if (!r.ok) { asked = ''; return below(r.say); }
    const s = taste.state, found = r.found.filter(id => s.shows[id] && !shown[id]), others = found.filter(id => !s.mine.includes(id));
    own.insertAdjacentHTML('beforeend', found.filter(id => s.mine.includes(id)).map(tile).join(''));
    const n = own.children.length + others.length, text = n ? taste.tsn('mine.found', n) : ts('mine.none');
    below(text, others.length ? `<h2 class="sub">${esc(ts('mine.others'))}</h2><div class="posters">${others.map(tile).join('')}</div>` : n ? '' : line(text));
    marks();
    if (back) { const p = back; back = null; if (p.open && !win.open && s.shows[p.open]) taste.mineWindow(p.open); scrollTo(0, p.scroll || 0); }
  };
  /** Which source the button in My shows is about: one with something wrong, else one signed in to, else one set up, else Plex. */
  const speaking = s => { const of = {plex: s.plex, jellyfin: s.jellyfin, scrob: s.scrob}, order = ['scrob', 'jellyfin', 'plex'];
    return order.find(k => of[k].connected && of[k].problem) ?? order.find(k => of[k].connected) ?? order.find(k => of[k].configured) ?? 'plex'; };
  /** Brings counts, small lines and the media server button up to date, in place. */
  const marks = () => {
    const s = taste.state, all = s.mine.map(rating), put = (e, text) => { if (e.textContent !== text) e.textContent = text; };
    for (const b of chips.children) { const k = b.dataset.f; put(b, `${t('mine.' + k)} ${taste.num(all.filter(GROUPS[k]).length)}`); b.setAttribute('aria-pressed', !here.words && k === here.filter); }
    for (const e of box.querySelectorAll('[data-mine]')) {
      const id = e.dataset.mine, r = rating(id), mine = own.contains(e) && s.mine.includes(id), small = e.querySelector('small');
      put(small, mine ? t('mine.is.' + (r || 'unrated')) : taste.stateWord(id)); small.classList.toggle('new', mine && !r);
    }
    // What waits for the person comes first, then what is wrong, then how things are. The button speaks of the source it
    // opens: one with something wrong if there is one, else one they are signed in to, else one set up, else Plex.
    const p = s.plex, j = s.jellyfin, c = s.scrob, kind = speaking(s), on = {plex: p, jellyfin: j, scrob: c}[kind], look = s.import ? 'import.waiting' : on.problem;
    put(sync, t(look || (!on.connected ? `mine.${kind}_off` : on.checked ? `mine.${kind}_ok` : `mine.${kind}_new`))); sync.title = look ? sync.textContent : '';
    sync.style.visibility = s.owner || p.configured || j.configured || c.configured ? '' : 'hidden'; // only the owner can set a media server up
    sync.classList.toggle('look', !!look); sync.classList.toggle('off', !look && !(on.connected && on.checked));
  };
  const choose = (filter, words) => { here.filter = Object.hasOwn(GROUPS, filter) ? filter : 'all'; here.words = find.value = words; };

  taste.view('mine', {
    draw(s) {
      if (side !== s.side) { // the other side was opened: it has its own list and its own words
        side = s.side; built = due = false; back = redraw = null; const what = ts('mine.find');
        find.placeholder = what; find.setAttribute('aria-label', what); chips.setAttribute('aria-label', ts('tab.mine'));
      }
      if (!built) { built = true; choose('all', ''); build(); } for (const id in shown) s.shows[id] ??= shown[id]; marks(); redraw?.();
    },
    restore(p) { choose(p.filter, p.words || ''); build(0); back = here.words ? p : null; }
  });
  // Leaving the tab: the next visit starts with the whole list, and a search on its way no longer counts.
  new MutationObserver(() => { if (box.hidden) { built = due = false; back = null; turn++; clearTimeout(wait); } }).observe(box, {attributeFilter: ['hidden']});
  for (const e of ['pointerdown', 'keydown', 'wheel']) addEventListener(e, () => { back = null; }, {passive: true, capture: true});
  find.addEventListener('input', () => { const w = find.value.trim(); if (w === here.words) return; here.words = w; build(); taste.moved(); });
  find.addEventListener('keydown', e => { if (e.key === 'Enter' && here.words && asked !== here.words) search(); });
  sync.addEventListener('click', () => { const s = taste.state; ({plex: taste.plexWindow, jellyfin: taste.jellyfinWindow, scrob: taste.scrobWindow})[speaking(s)](); });
  box.addEventListener('click', e => {
    const f = e.target.closest('[data-f]')?.dataset.f, id = e.target.closest('[data-mine]')?.dataset.mine;
    if (f && (here.words || f !== here.filter)) { choose(f, ''); build(); taste.moved(); }
    if (id) taste.mineWindow(id);
  });

  /** The window for a title in My shows or My movies. It saves in place and stays open. Any other show gets the window from For you. */
  taste.mineWindow = id => {
    if (!taste.state.mine.includes(id)) return taste.showWindow(id);
    const s = taste.state.shows[id], entry = () => taste.state.answers[id], note = () => entry()?.note ?? '', said = {rate: '', note: ''};
    // now: the rating as shown. text: the note as typed. kept: the note as last sent. busy: saves on their way.
    let now = rating(id), text = note(), kept = text, busy = 0, last = Promise.resolve();
    const never = now === 'not_for_me', fromEpisodes = f => f === 'plex_episodes' || f === 'jellyfin_episodes' || f === 'scrob_episodes', episodes = now && fromEpisodes(entry().from);
    const facts = [taste.seasons(s), s.seen ? taste.kind(id) === 'movie' ? t('mine.watched_it') : tn('mine.watched', s.total, {seen: s.seen}) : '', s.binged ? t('mine.binged') : ''].filter(Boolean).join(' · ');
    const why = never && !text ? '' : `<div class="note"><label for="why">${esc(t('note.why'))}</label><textarea id="why" maxlength="1000" placeholder="${esc(t('note.example'))}">${esc(text)}</textarea></div>`;
    taste.window(`${taste.picture(s, 'w1280', 'bg')}<div class="body mine"><h1>${taste.name(s)}</h1><p class="meta">${esc(facts)} ${taste.imdb(id)}</p>${taste.more(id)}${never ? '<p class="q"></p><div class="acts one"><button type="button" class="btn" data-never></button></div>'
      : `<div class="acts rate">${taste.rateButtons(now)}</div>${episodes ? `<p class="meta from">${esc(t('mine.from_episodes'))}</p>` : ''}`}${why}<p class="saved" role="status"></p></div>`, {label: s.name, onclick, onclose});
    const body = win.querySelector('.body'), at = q => body.querySelector(q);
    const show = () => {
      if (!busy) now = rating(id);
      if (never) { const no = now === 'not_for_me'; at('.q').textContent = t(no ? 'mine.never' : 'mine.back'); at('[data-never]').textContent = t(no ? 'mine.again' : 'act.not_for_me'); }
      for (const b of body.querySelectorAll('.rate [data-a]')) if (b.dataset.a === (now === 'dropped' ? 'disliked' : now)) b.setAttribute('aria-pressed', 'true'); else b.removeAttribute('aria-pressed');
      if (episodes) at('.from').style.visibility = now && fromEpisodes(entry()?.from) ? '' : 'hidden';
    };
    const tell = (part, text, bad = false) => { said[part] = text; at('.saved').textContent = [said.rate, said.note].filter(Boolean).join(' · '); at('.saved').classList.toggle('bad', bad); };
    /** Saves one thing after the other, so the last press wins, and says how it went: here, or below the page once the window is closed. */
    const save = (action, part, words) => {
      busy++; tell(part, '');
      return last = last.then(async () => {
        const r = await taste.send(action), say = r.ok ? words(r) : r.say; busy--; show();
        if (part === 'note' && !r.ok) kept = null;
        tell(part, say, !r.ok);
        if (!body.isConnected && (part === 'note' || !r.ok)) taste.say(say, r.ok ? [] : [{text: t('mine.retry'), do: () => { taste.say(''); save(action, part, words); }}], !r.ok);
        return r;
      });
    };
    const saveNote = () => { if (text !== kept) save({do: 'note', id, text: kept = text}, 'note', r => r.understood?.length ? t('note.understood', {what: taste.list(r.understood)}) : t('note.saved')); };
    const rate = async a => {
      const sent = save(a ? {do: 'answer', id, answer: a} : {do: 'clear', id}, 'rate', () => t(a || never ? 'mine.saved' : 'mine.cleared'));
      now = a; show(); const r = await sent;
      if (r.ok && a && text === kept) { kept = note(); saveNote(); } // removing a rating may have taken the note with it
    };
    function onclick(e) {
      const b = e.target.closest('[data-a],[data-never]'); if (!b || e.detail > 1) return; // the second half of a double click
      if (never) return rate(now === 'not_for_me' ? '' : 'not_for_me');
      rate(b.hasAttribute('aria-pressed') ? '' : b.dataset.a);
    }
    body.addEventListener('keydown', e => { if (e.repeat && e.key === 'Enter' && e.target.matches('button')) e.preventDefault(); }); // a held key must not switch a rating on and off
    function onclose() { redraw = null; saveNote(); }
    at('#why')?.addEventListener('input', e => { text = e.target.value; }); at('#why')?.addEventListener('change', saveNote);
    redraw = show; show(); taste.rated(); if (never) at('.q').style.minHeight = at('.q').offsetHeight + 'px'; // the button stays where it is
    here.open = id; taste.moved();
  };
});
