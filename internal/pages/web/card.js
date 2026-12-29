'use strict';
// What a show or a movie looks like in the top card and in the window, and what happens after an answer.
taste.start(() => {
  const {esc, t, tn, ts} = taste, I = taste.icon;
  const b = (a, label, cls = '', on = false) => `<button type="button" class="btn ${cls}" data-a="${a}"${on ? ' aria-pressed="true"' : ''}>${label}</button>`;
  taste.button = b;
  /** The three ratings. now: the answer that is already given. */
  taste.rateButtons = now => b('disliked', I.down + esc(t('rate.disliked')), '', now === 'disliked' || now === 'dropped') + b('liked', I.up + esc(t('rate.liked')), '', now === 'liked') + b('loved', I.heart + esc(t('rate.loved')), '', now === 'loved');
  /** The year of a show with its seasons, or of a movie with its length. */
  taste.seasons = s => [s.year || '', taste.kind(s.id) === 'movie' ? taste.length(s) : s.seasons ? tn('show.seasons', s.seasons) : ''].filter(Boolean).join(' · ');
  taste.stateWord = id => { const a = taste.state.answers[id]?.answer; return a ? t('state.' + a) : ''; };
  /** A show's name for HTML. It keeps its own direction and doesn't turn what is around it. */
  taste.name = s => `<bdi>${esc(s.name)}</bdi>`;
  const ENOUGH = 500; // with fewer votes a rating says little; the picks use the same number
  const imdb = (rating, raters, short) => { const score = taste.score(rating); return short ? t(raters < ENOUGH ? 'imdb.few' : 'imdb.score', {score}) : raters < ENOUGH ? tn('imdb.only', raters, {score}) : t('imdb.votes', {score, votes: taste.about(raters)}); };
  /** A show's rating on IMDb in words, or ''. short: without the number of votes. */
  taste.imdbWord = (s, short) => s?.raters ? imdb(s.imdb, s.raters, short) : '';
  /** The place for that at the end of a line. It is as wide as the widest words from the start, so a rating that comes later moves nothing. taste.rated writes them. */
  taste.imdb = (id, short = false) => { const w = (raters, short) => esc('· ' + imdb(10, raters, short)); return `<span class="imdb" data-imdb="${esc(id)}"${short ? ' data-short' : ''} data-wide="${w(888000)}\n${w(488)}" data-slim="${w(488, true)}"></span>`; };
  /** Writes the ratings into their places, now and with every new state. The dot is left out where a line begins. */
  const begins = e => { const a = e.getBoundingClientRect(), b = e.parentElement.getBoundingClientRect(); return document.documentElement.dir === 'rtl' ? a.right > b.right - 1 : a.left < b.left + 1; };
  taste.rated = () => { for (const e of document.querySelectorAll('[data-imdb]')) { const w = taste.imdbWord(taste.state.shows[e.dataset.imdb], 'short' in e.dataset), text = w && !begins(e) ? '· ' + w : w; if (e.textContent !== text) e.textContent = text; } };
  taste.on(() => taste.rated());
  /** The way to a title's own page in HolyArrs. */
  taste.more = id => `<button type="button" role="link" class="more" data-open="${esc(id)}">${esc(t('act.more'))}</button>`;
  taste.page = id => `/title/${taste.kind(id)}/${taste.number(id)}`;
  /** Opens it. The place is saved first, so that Back leads to the same place, with the same window: what is still waiting for a connection when the page leaves is lost.
   *  After 2 seconds it opens all the same. HolyArrs only does it within a few seconds after a press.
   *  leaving: where the keyboard was. Until the page is gone every place that is saved says so, also the usual one half a second after a change, or it would write over that.
   *  HolyArrs says yes before it has loaded the other page, so that goes on for 3 seconds more. */
  let leaving = null, saving = false; const place = taste.place; taste.place = () => ({...place(), ...leaving});
  taste.openShow = async id => {
    if (saving) return; saving = true; const now = leaving = {focus: taste.spot()}, stay = () => { if (leaving === now) leaving = null; };
    await Promise.race([taste.send({do: 'place', place: taste.place(), quiet: true}), new Promise(r => setTimeout(r, 2000))]);
    const r = await taste.open(taste.page(id)); saving = false; if (r.status === 200) setTimeout(stay, 3000); else stay();
    if (r.status >= 400) { taste.closeWindow(); taste.say(t('app.trouble')); }
  };
  document.addEventListener('click', e => { const id = e.target.closest('[data-open]')?.dataset.open; if (id && e.detail < 2) taste.openShow(id); }); // the second half of a double click may have been meant for what was there before
  /** Picture tag, or a plain placeholder with the name's first letter. The picture itself comes when it is near the screen, see pics.js. */
  taste.picture = (s, size, cls = '') => { const p = taste.img(size, size === 'w1280' || size === 'w780' ? s.backdrop : s.poster), letter = [...(s.name || '?')][0]; return p ? `<img class="${cls}" data-pic="${p}" data-letter="${esc(letter)}" alt="">` : taste.noPicture(letter, cls); };
  taste.noPicture = (letter, cls = '') => `<span class="nopic ${cls}" aria-hidden="true">${esc(letter)}</span>`;
  /** The shows a card may name as its reason: only those that still have the answer it speaks of. A binged one counts until it is rated badly. */
  taste.because = card => (card.because || []).filter(id => { const a = taste.state.answers[id]?.answer; return card.why === 'binged' ? !['disliked', 'dropped', 'not_for_me'].includes(a) : a === (card.why || 'loved'); }).map(id => taste.state.shows[id]).filter(Boolean);
  /** Whether pressing this answer button takes the answer back: when it is lit, and the person gave that answer here. One that came from Plex is confirmed instead. */
  taste.takesBack = (id, button) => button.hasAttribute('aria-pressed') && taste.state.answers[id]?.from === 'page';
  /** A show's name for its poster, with the year when another show on the page has the same name. */
  taste.nameOf = s => s.year && Object.values(taste.state.shows).some(x => x.name === s.name && x.id !== s.id) ? t('show.same_name', {name: s.name, year: s.year}) : s.name;
  /** Takes back the last answer or skip, if that was about this show. Else the program refuses, and says so. */
  taste.undo = async id => { taste.say(''); const r = await taste.send({do: 'undo', id}); if (!r.ok) taste.say(r.say); };
  /** The shows a card speaks of, as they are now. While a card is up it is drawn with these: their names and descriptions
   *  may come in the page's language a moment later, and nothing may change under anyone's eyes. */
  taste.held = card => Object.fromEntries([card.id, ...card.because ?? []].map(id => [id, taste.state.shows[id]]));
  // The small posters have the size of those in the rows, so that they come in the same file.
  /** A title from the other side says what it is, on a line of its own as under a poster in HolyArrs. */
  const reason = (w, id) => `<span>${taste.picture(w, 'w342')}${taste.kind(w.id) === taste.kind(id) ? taste.name(w) : `<span>${taste.name(w)}<small>${esc(t('kind.' + taste.kind(w.id)))}</small></span>`}</span>`;
  /** card: {id, kind, why, because}. o: {ask: showing the ratings after Seen it, extra: last button, held: see there} */
  taste.inside = (card, o = {}) => {
    const as = s => { const was = o.held?.[s.id]; return was ? {...s, name: was.name, overview: was.overview || s.overview} : s; };
    const s = as(taste.state.shows[card.id]), a = taste.state.answers[card.id]?.answer, kind = card.kind || 'pick', rating = o.ask || kind === 'how';
    const why = taste.because(card).map(as);
    const more = taste.more(card.id), text = o.ask ? `<p class="q">${esc(t('ask.how'))}</p>` : kind !== 'pick' ? `<p class="q">${esc(kind === 'how' && (s.total === 1 || taste.kind(s.id) === 'movie') ? ts('ask.watched_one', {id: s.id}) : tn(kind === 'what' ? 'ask.stopped' : 'ask.finished', s.total, {seen: s.seen}))}</p>${more}`
      : `${s.overview ? `<p class="ov" dir="auto">${esc(s.overview)}</p>` : ''}${more}${why.length ? `<p class="meta">${esc(t('because.' + (card.why || 'loved')))}</p><div class="because">${why.map(w => reason(w, card.id)).join('')}</div>` : ''}`;
    const acts = rating ? taste.rateButtons(a) : kind === 'what' ? b('dropped', esc(t('act.dropped'))) + b('seen', esc(t('act.elsewhere'))) + b('still', esc(t('act.still')))
      : b('want', a === 'want' ? I.tick + esc(t('state.want')) : I.plus + esc(t('act.want')), 'main', a === 'want') + b('seen', esc(t('act.seen'))) + b('not_for_me', esc(t('act.not_for_me')), '', a === 'not_for_me');
    const meta = [taste.seasons(s), s.library ? t('show.library') : '', a ? taste.stateWord(card.id) : ''].filter(Boolean).join(' · ');
    return `<h1>${taste.name(s)}</h1><p class="meta">${esc(meta)} ${taste.imdb(card.id)}</p>${text}<div class="acts${rating ? ' rate' : ''}">${acts}${o.ask ? b('back', esc(t('act.back')), 'quiet') : o.extra || ''}</div>`;
  };
  /** Saves an answer and says so, with Undo and what else fits. */
  taste.answer = async (id, answer) => {
    const name = taste.state.shows[id].name, r = await taste.send({do: 'answer', id, answer});
    if (!r.ok) { taste.say(r.say); return r; }
    const list = [{text: t('say.undo'), do: () => taste.undo(id)}];
    if (answer === 'want') list.push({text: t('say.see_list'), do: () => taste.show('want')});
    if (['loved', 'liked', 'disliked', 'dropped', 'not_for_me'].includes(answer)) list.push({text: t('say.add_note'), do: () => taste.noteBox(id)});
    taste.say(ts('said.' + answer, {id, name}), taste.fits(id, list)); return r;
  };
  /** What a message may offer about a title: once the other side was opened, only Undo, which comes first. The rest needs the title at hand. */
  taste.fits = (id, list) => taste.kind(id) === taste.side ? list : list.slice(0, 1);
  /** What can be done after Not now. A suggestion can also go for good. A question is about a show the person watched, where that would count as a bad rating. */
  taste.afterSkip = id => [{text: t('say.undo'), do: () => taste.undo(id)}, ...taste.state.day.cards.some(c => c.id === id && c.kind === 'pick') ? [{text: t('say.never'), do: () => taste.answer(id, 'not_for_me')}] : []];
  /** A small window to write why. */
  taste.noteBox = id => {
    const s = taste.state.shows[id], now = taste.state.answers[id]?.note || '';
    taste.window(`<form class="body plain"><h1>${taste.name(s)}</h1><div class="note"><label for="why">${esc(t('note.why'))}</label><textarea id="why" maxlength="1000" placeholder="${esc(t('note.example'))}">${esc(now)}</textarea></div><div class="acts"><button type="submit" class="btn main">${esc(t('note.save'))}</button></div></form>`, {label: s.name});
    document.querySelector('#win form').addEventListener('submit', async e => { e.preventDefault(); const form = e.target; await taste.saveNote(id, form.why.value, () => { if (form.isConnected) taste.closeWindow(); }); });
  };
  /** Saves a note and says how it went. When it couldn't be saved, the message keeps the text and offers to try again. done is called before the message. */
  taste.saveNote = async (id, text, done) => {
    const r = await taste.send({do: 'note', id, text}); done?.();
    if (r.ok) taste.say(r.understood?.length ? t('note.understood', {what: taste.list(r.understood)}) : t('note.saved'));
    else taste.say(r.say, [{text: t('say.retry'), do: () => { taste.say(''); taste.saveNote(id, text); }}], true);
  };
  /** The window for any show that isn't in My shows: from the rows and from search. card may be left out. */
  taste.showWindow = (id, card) => {
    let ask = false; const s = taste.state.shows[id], c = {...(card ?? taste.cardOf(id)), id, kind: 'pick'}, held = taste.held(c);
    const draw = () => { taste.window(`${taste.picture(s, 'w1280', 'bg')}<div class="body">${taste.inside(c, {ask, held})}</div>`, {label: s.name, onclick}); taste.rated(); };
    const onclick = async e => {
      const button = e.target.closest('[data-a]'), a = button?.dataset.a; if (!a) return;
      if (a === 'seen' || a === 'back') { ask = a === 'seen'; draw(); return document.querySelector('#win [data-a]')?.focus(); }
      taste.closeWindow();
      if (taste.takesBack(id, button)) { const r = await taste.send({do: 'clear', id}); return taste.say(r.ok ? t(a === 'want' ? 'said.off_list' : 'said.cleared', {name: s.name}) : r.say, r.ok ? [{text: t('say.undo'), do: () => taste.undo(id)}] : []); }
      taste.answer(id, a);
    };
    draw(); taste.here.open = id; taste.moved();
  };
  /** Today's card for a show, from the rows or the queue, or a bare one. */
  taste.cardOf = id => { const d = taste.state.day; return [...d.rows.flatMap(r => r.items), ...d.cards].find(c => c.id === id) ?? {id}; };
});
