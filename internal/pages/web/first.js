'use strict';
// The first visit to a side, and the list of earlier ratings, which the Plex window shows too.
taste.start(() => {
  const {esc, t, tn, ts, visit} = taste, {button, status, look, nap} = visit, P = () => taste.state.plex, J = () => taste.state.jellyfin, K = () => taste.state.scrob, FEW = 3, ORDER = ['loved', 'liked', 'disliked', 'dropped', 'not_for_me'];
  const h1 = key => `<h1 tabindex="-1">${esc(ts(key))}</h1>`;

  /** The offer to look at earlier ratings, or nothing when none wait. */
  visit.earlierBox = () => taste.state.import ? `<div class="send"><b>${esc(t('import.waiting'))}</b><div class="acts">${button('look', 'import.look')}</div></div>` : '';
  /** Every show with the answer it becomes. One that has an answer already keeps it, and the list says so. */
  visit.earlierStep = () => {
    const {rated, skipped, items, left} = taste.state.import ?? {rated: 0, skipped: 0, items: [], left: []}, place = r => ORDER.indexOf(r.answer) + 1 || 9;
    const rows = items.map(i => { const now = taste.state.answers[i.id]?.answer; return {name: i.name, answer: now || i.answer, stays: !!now}; }).sort((a, b) => place(a) - place(b));
    const word = r => [t('state.' + r.answer), r.stays ? t('import.kept') : ''].filter(Boolean).join(' · ');
    return `${h1('import.title')}<p class="q">${esc(t('import.about'))}</p><p class="meta">${esc(t('import.counts', {rated, skipped}))}</p><ul class="list">${rows.map(r => `<li><span>${taste.name(r)}</span><span>${esc(word(r))}</span></li>`).join('')}</ul>
      ${left?.length ? `<p class="meta">${esc(t('import.left', {names: taste.list(left)}))}</p>` : ''}<div class="foot">${button('add', 'import.add', 'main')}${button('later', 'import.later', 'quiet')}<span data-say role="status"></span></div>`;
  };

  const root = document.getElementById('first'), at = q => root.querySelector(q);
  const SCREEN = 24, DOZEN = 12, MOST = 100, PATIENCE = 15000; // MOST: what the program saves at once. PATIENCE: how long Plex is waited for
  // shows: every show there is a poster for, because a later state may leave it out. offer: what the program has to choose from.
  // added, watched, known: the posters that are up, by part. Once up, a poster keeps its place until the person asks for another view.
  // choosing: the posters are up, or are about to be. late: they came up before Plex was read, so there is a line for what was watched.
  // All of this is about the side that is open. s: its steps. again: the other side was open on this page before, so the beginning is known. offered: the list is up once more, because there were no picks.
  let side = '', again = false, offered, s, shows, picked, offer, added, watched, known, choosing, late, wish, imported, looks, words, timer = 0, pause = 0, asking = false;
  const anew = () => { s?.end(); clearTimeout(timer); clearTimeout(pause); shows = {}; picked = new Set(); offer = []; added = []; watched = []; known = []; choosing = late = imported = offered = false; wish = looks = 0; words = ''; root.innerHTML = ''; s = steps(); };
  taste.here.taps = []; // the ids in picked, saved with the place, so they are still there after the page renewed itself
  taste.choosing = () => choosing;
  /** Opens the list again, for someone whose answers are too few for picks. The program sends it once the place says that it is up. */
  taste.pickAgain = async () => { const r = await taste.send({do: 'place', place: {...taste.place(), tab: 'first', filter: '', scroll: 0}}); if (!r.ok) return taste.say(r.say); anew(); offered = true; taste.show('first'); };
  // While someone chooses, the place says so, and what Plex tells meanwhile doesn't end the first visit. filter: how many well-known shows are up. words: what is typed into the search.
  const place = taste.place; taste.place = () => ({...place(), ...(choosing && taste.tab() === 'first' && {tab: 'first', filter: String(known.length), words})});
  /** Someone else can't set a media server up, so without one configured nothing about it is offered. */
  const canPlex = () => taste.state.owner || P().configured;
  /** The source this person is signed in to, or nothing: Scrob, which knows the most, else Jellyfin, else Plex. */
  const conn = () => K().connected ? K() : J().connected ? J() : P().connected ? P() : null;
  /** The kind of media server they use, which the texts about it begin with: "plex" or "jellyfin". */
  const kind = () => K().connected ? 'scrob' : J().connected ? 'jellyfin' : 'plex';
  /** A text about the media server they use, such as "first.rated": Jellyfin's own where it says something else. */
  const mediaKey = key => kind() === 'plex' ? key : kind() + '.' + key.replace(/^first\./, '');
  /** A code waits to be typed in a media server, so the posters are not up yet. */
  const pending = () => P().code || (J().servers ?? []).some(x => x.code) || (K().servers ?? []).some(x => x.code);

  const reading = () => [P(), J(), K()].some(c => c.connected && !c.checked && !c.problem), seen = id => shows[id].seen > 0;
  const rated = () => Object.entries(taste.state.answers).some(([id, a]) => taste.kind(id) === side && a.answer && (a.from.startsWith('plex') || a.from.startsWith('jellyfin') || a.from.startsWith('scrob')));
  const put = (e, text) => { if (e.textContent !== text) e.textContent = text; };
  const tile = id => `<button type="button" class="pc pickable" data-p="${esc(id)}" aria-pressed="${picked.has(id)}">${taste.picture(shows[id], 'w342')}<h3><bdi>${esc(taste.nameOf(shows[id]))}</bdi></h3>${taste.icon.tick}</button>`;
  const part = (name, ids) => `<section data-g="${name}"${ids.length || name === 'known' ? '' : ' hidden'}><h2 class="sub">${esc(ts('first.' + name))}</h2><div class="posters">${ids.map(tile).join('')}</div></section>`;
  /** The well-known ones that aren't up yet. */
  const others = () => offer.filter(id => !seen(id) && !known.includes(id) && !added.includes(id));
  const tail = () => !known.length ? `<p class="meta">${esc(ts('first.waiting'))}</p>` : others().length ? button('others', 'first.others') : `<p class="meta">${esc(ts('first.no_others'))}</p>`;
  const html = {
    start: () => { // every source of their own that isn't connected yet, also beside one that is
      const con = P().connected || J().connected || K().connected, connects = [...(P().connected || !canPlex() ? [] : ['plex']), ...(J().connected || !J().configured ? [] : ['jellyfin']), ...(K().connected || !K().configured ? [] : ['scrob'])], alone = !connects.length;
      return `${h1('first.title')}<p class="q">${esc(t(con || connects.length ? 'first.own' : 'first.tell'))}</p><div class="acts${alone ? ' one' : ''}">${connects.map(k => button(k === 'plex' ? 'connect' : 'connect-' + k, k + '.connect', 'main')).join('')}${button('skip', imported ? 'first.go' : con || alone ? 'first.on' : 'act.skip', alone ? 'main' : 'quiet')}</div>${status}<div id="earlier">${visit.earlierBox()}</div>`; },
    earlier: visit.earlierStep, ...visit.linkSteps(), ...visit.jellyfin.linkSteps(), ...visit.scrob.linkSteps(),
    reading: () => `${h1('first.moment')}<p class="q">${esc(ts(mediaKey('first.reading')))}</p><div class="acts one">${button('now', 'first.now', 'quiet')}</div>${status}`,
    pick: () => `${h1('first.which')}<p class="q">${esc([conn()?.problem ? t(conn().problem) : rated() ? t(mediaKey('first.rated')) : '', ts('first.tap')].filter(Boolean).join(' '))}</p>
      <input type="search" maxlength="100" autocomplete="off" placeholder="${esc(ts('first.find'))}" aria-label="${esc(ts('first.find'))}">${late ? '<div class="late" role="status"></div>' : ''}
      <div class="choose">${part('added', added)}${part('watched', watched)}${part('known', known)}<div class="tail">${tail()}</div></div>
      <div class="results" hidden><div class="line"><p class="meta" role="status"></p>${button('list', 'first.list', 'quiet')}</div><div class="posters"></div></div>
      <div class="foot">${button('go', 'first.go', 'main')}<span data-say role="status"></span></div>`,
    wait: () => `${h1('first.moment')}<p class="q">${esc(ts('app.starting'))}</p>${status}`,
  };
  const count = () => { const n = picked.size; s.say(!n ? t('first.none') : tn(n < FEW ? 'first.few' : 'first.loved', n)); };
  /** What the line for Plex says: that it is still being read, or what came of it. */
  const drawLate = () => {
    const box = at('.late'); if (!box) return;
    const key = offer.some(seen) ? 'first.show_watched' : reading() ? 'first.late' : conn()?.problem ? 'first.unread' : rated() ? 'first.rated' : 'first.unseen';
    if (box.dataset.k !== key) { box.dataset.k = key; box.innerHTML = key === 'first.show_watched' ? button('watched', key) : `<p class="meta">${esc(t(mediaKey(key)))}</p>`; }
  };
  /** Puts the posters up: what was watched, then well-known shows, and on top what was tapped but is in neither. n: how many well-known ones. */
  const show = n => {
    watched = late ? [] : offer.filter(seen); wish = n || (watched.length ? DOZEN : SCREEN);
    known = offer.filter(id => !seen(id)).slice(0, wish); added = [...picked].filter(id => shows[id] && !watched.includes(id) && !known.includes(id));
    words = ''; s.go('pick'); count(); drawLate(); taste.moved();
  };
  const pick = n => { choosing = true; late = reading(); looks = 0; show(n); wait(); };

  /** On to the posters. With Plex it waits a moment for what was watched, so that this can come first. */
  const enter = async alive => {
    if (imported) return finish();
    if (!P().connected && !J().connected && !K().connected) return pick();
    choosing = true; if (reading()) s.go('reading');
    await taste.send({do: 'place', place: taste.place(), quiet: true}); // from here on the program goes on offering shows, whatever Plex tells it
    for (const end = Date.now() + PATIENCE; alive(); await nap(1500)) { await look(); if (alive() && (!reading() || Date.now() > end)) return pick(); }
  };
  const connect = (alive, o) => visit.link((to, text) => to === 'done' ? enter(alive) : s.go(to, text, to === 'start'), alive, o);
  const connectJ = (alive, o) => visit.jellyfin.link((to, text) => to === 'done' ? enter(alive) : s.go(to, text, to === 'start'), alive, o);
  const connectK = (alive, o) => visit.scrob.link((to, text) => to === 'done' ? enter(alive) : s.go(to, text, to === 'start'), alive, o);
  const leave = () => { choosing = false; taste.here.taps = []; if (taste.tab() !== 'first') return; taste.show('you'); if (!taste.state.day.cards.length) taste.send({do: 'place', place: taste.place()}); }; // the answer says what else there is to offer
  /** Shows the first picks as soon as they are there, and For you anyway after half a minute. */
  const finish = async () => {
    choosing = false; if (picked.size) taste.moved(); else taste.keep(); s.go('wait'); const end = Date.now() + 30000, mine = s;
    for (let rest = 1000; s === mine && (!taste.state.day.cards.length || taste.state.building) && Date.now() < end; rest = 2500) { await nap(rest); await look(); }
    if (s === mine) leave(); // else the other side was opened meanwhile
  };
  const save = async () => { const mine = s, r = await taste.send({do: 'first', loved: [...picked]}); if (s !== mine) return; if (r.ok) finish(); else s.say(r.say, true); };

  // Searching puts the results in place of the posters, and going back brings those back as they were.
  const heard = text => put(at('.results p'), text), results = html => { at('.results .posters').innerHTML = html; };
  /** Looks up what was typed. One search at a time, because each takes one of the program's few hands: newer words wait for it to end. */
  const search = async () => {
    clearTimeout(pause); if (asking || !words) return;
    asking = true; const now = words, mine = s, r = await taste.send({do: 'search', words: now}); asking = false; if (s !== mine) return search();
    if (s.now() !== 'pick' || !words) return; if (words !== now) return search();
    const l = (r.found ?? []).filter(id => taste.state.shows[id]); for (const id of l) shows[id] = taste.state.shows[id];
    results(l.map(tile).join('')); heard(!r.ok ? r.say : l.length ? taste.tsn('mine.found', l.length) : ts('mine.none'));
  };
  const typed = text => {
    if (text === words) return; const was = words; words = text; clearTimeout(pause); taste.moved();
    if (!words) return back(); pause = setTimeout(search, 300); if (was) return;
    results(''); heard(ts('mine.searching')); at('.choose').hidden = true; at('.results').hidden = false;
  };
  /** Back to the posters. What was tapped among the results is now one of them. */
  const back = () => {
    const l = [...picked].filter(id => ![...added, ...watched, ...known].includes(id)); added.push(...l);
    at('[data-g=added] .posters').insertAdjacentHTML('beforeend', l.map(tile).join('')); at('[data-g=added]').hidden = !added.length;
    for (const b of at('.choose').querySelectorAll('[data-p]')) b.setAttribute('aria-pressed', picked.has(b.dataset.p));
    at('.results').hidden = true; at('.choose').hidden = false; results('');
  };

  const START = ['start', 'setup', 'code', 'out', 'jf-setup', 'jf-code', 'jf-out', 'sc-setup', 'sc-code', 'sc-out', 'earlier'];
  const steps = () => visit.steps({root, html, put: h => { root.innerHTML = `<div class="hello">${h}</div>`; taste.bare(START.includes(s.now())); if (taste.tab() === 'first') scrollTo(0, 0); }, act: {
    connect: alive => { connect(alive, {told: s.now() === 'setup'}); }, 'connect-jellyfin': alive => { connectJ(alive, {told: s.now() === 'jf-setup'}); }, 'connect-scrob': alive => { connectK(alive, {told: s.now() === 'sc-setup'}); },
    back: () => s.go('start'), later: () => s.go('start'), look: () => s.go('earlier'), skip: alive => { enter(alive); }, now: () => pick(),
    add: async () => { const r = await taste.send({do: 'import-add'}); if (!r.ok) return s.say(r.say, true); imported = true; s.go('start', t('import.added')); },
    others: () => {
      const l = others().slice(0, DOZEN), y = scrollY; known.push(...l); wish = known.length;
      at('[data-g=known] .posters').insertAdjacentHTML('beforeend', l.map(tile).join('')); at('.tail').innerHTML = tail();
      at(`[data-g=known] [data-p="${l[0]}"]`).focus({preventScroll: true}); scrollTo(0, y); taste.moved();
    },
    watched: () => { late = false; looks = 0; show(wish); wait(); },
    list: () => { at('input').value = words = ''; clearTimeout(pause); back(); at('h1').focus({preventScroll: true}); scrollTo(0, 0); },
    go: async () => {
      if (picked.size) return save(); const mine = s; await taste.keep(); // the program sees from the place that they were here and chose nothing
      if (s === mine && s.now() === 'pick') return taste.state.mine.length && !offered ? finish() : leave();
    },
  }});
  root.addEventListener('click', e => {
    const b = e.target.closest('[data-p]'); if (!b) return s.press(e); if (s.resting()) return;
    const id = b.dataset.p; if (!picked.delete(id)) { if (picked.size === MOST) return s.say(t('first.enough')); picked.add(id); }
    b.setAttribute('aria-pressed', picked.has(id)); count(); taste.here.taps = [...picked]; taste.moved();
  });
  root.addEventListener('input', e => { if (e.target.matches('input')) typed(e.target.value.trim()); });
  root.addEventListener('keydown', e => { if (e.key === 'Enter' && e.target.matches('input')) search(); });

  /** Looks again while something is on its way: the well-known shows, what Plex has to tell, or posters of what was watched. */
  const wait = () => {
    clearTimeout(timer); const up = s.now() === 'pick', slow = up && late && reading();
    const need = (taste.state.first || taste.state.offer) && !offer.some(id => !seen(id)) || slow || up && looks < 8 && [...watched, ...added].some(id => !shows[id].poster) && ++looks;
    if (need) timer = setTimeout(async () => { if (taste.tab() !== 'first') return; if (!taste.idle()) await look(); wait(); }, slow ? 4000 : 2000);
  };
  /** Brings the posters that are up to date, in place: well-known shows and pictures that came late, and the line for Plex. */
  const refresh = () => {
    if (!known.length && others().length) { known = others().slice(0, wish); at('[data-g=known] .posters').innerHTML = known.map(tile).join(''); at('.tail').innerHTML = tail(); }
    for (const b of root.querySelectorAll('[data-p]')) if (!b.dataset.had && b.querySelector('.nopic') && shows[b.dataset.p].poster) { b.dataset.had = 1; b.firstElementChild.outerHTML = taste.picture(shows[b.dataset.p], 'w342'); }
    drawLate();
  };
  taste.on(state => { if (state.side === side) return; again = !!side; side = state.side; anew(); });
  taste.view('first', {draw(state) {
    if (!s.now()) for (const id of taste.here.taps) picked.add(id);
    offer = (state.popular ?? offer).filter(id => state.shows[id] || shows[id]); for (const id of [...offer, ...picked, ...Object.keys(shows)]) if (state.shows[id]) shows[id] = state.shows[id];
    if (!s.now() && (state.place.tab === 'first' || picked.size) && !pending()) { // back where the posters were
      const {filter, scroll, tab, words: had} = state.place; pick(Number(filter)); if (tab === 'first' && had) { at('input').value = had; typed(had); } scrollTo(0, scroll);
    }
    else if (!s.now() && again) { if (reading()) enter(s.begin()); else pick(); }
    else if (!s.now()) { s.go('start'); if (P().code) connect(s.begin(), {resume: true}); else if (visit.shut()) connect(s.begin()); else if ((J().servers ?? []).some(x => x.code)) connectJ(s.begin(), {resume: true}); else if ((K().servers ?? []).some(x => x.code)) connectK(s.begin(), {resume: true}); }
    else if (s.now() === 'start') { const box = root.querySelector('#earlier'); if (!state.import !== !box.innerHTML) box.innerHTML = visit.earlierBox(); }
    else if (s.now() === 'pick') { if (state.first || state.offer || offer.length) refresh(); else finish(); } // answered in another tab meanwhile
    wait();
  }});
});
