'use strict';
// What to watch next, and behind a button the whole list of what someone wants to watch. A short list has no such choice, and is there at once.
// Rows stay where they are until the person comes back to this tab, also when a show is off the list.
taste.start(() => {
  const {esc, t, ts, here} = taste, el = document.getElementById('want'), WHOLE = 'whole'; // the filter of the place, while the whole list is open
  let old = true, side = '';
  // Coming back begins with what to watch next again.
  new MutationObserver(() => { if (el.hidden) { old = true; if (here.filter === WHOLE) here.filter = 'all'; } }).observe(el, {attributeFilter: ['hidden']});
  /** Why a title is on the list, or up next. Only a reason that still holds. */
  const reason = c => {
    const names = l => l.map(id => taste.state.shows[id]?.name).filter(Boolean), {kind, because = []} = c;
    if (kind === 'same') return t('want.why.same', {name: names(because)[0]});
    if (kind === 'change') return t('want.why.change', {list: taste.list(names(because))});
    if (kind === 'waiting') return t('want.why.waiting', {date: taste.day(new Date(c.since))});
    const why = taste.because(c)[0]; return why ? t('want.because.' + (c.why || 'loved'), {name: why.name}) : '';
  };
  /** One row. up: the card of a title that is up next. It can be in the list below as well, so its name has another id there. */
  const item = (id, up) => {
    const s = taste.state.shows[id], why = reason(up ?? taste.cardOf(id)), name = `${up ? 'next' : 'want'}-${esc(id)}`;
    return `<div class="item" data-id="${esc(id)}">${taste.picture(s, 'w185')}<div>${up ? `<p class="kind">${esc(t('want.kind.' + up.kind))}</p>` : ''}<h3 id="${name}"><button type="button" role="link" class="name" data-open="${esc(id)}">${taste.name(s)}</button></h3><p>${esc(taste.seasons(s))} ${taste.imdb(id, true)}</p>${why ? `<p>${esc(why)}</p>` : ''}</div><div class="acts">${`<button type="button" aria-describedby="${name}"></button>`.repeat(2)}</div></div>`;
  };
  const part = (title, hint, ids) => ids.length ? `<h2>${esc(t(title))}</h2>${hint ? `<p class="hint">${esc(ts(hint))}</p>` : ''}${ids.map(id => item(id)).join('')}` : '';
  /** Both buttons stay the same two elements, so the focus and every place on the page survive. A state is a button that does nothing. */
  const update = row => {
    const s = taste.state, id = row.dataset.id, a = s.answers[id]?.answer, on = s.want.includes(id), [main, side] = row.querySelectorAll('.acts button');
    const [text, act] = !on ? [a === 'want' ? t('want.watched') : a ? taste.stateWord(id) : t('want.off')] : s.shows[id].library ? [t('want.open'), 'open'] : s.requested[id] ? [taste.requested(s.requested[id])] : [t('want.request'), 'ask'];
    if (main.textContent !== text) main.innerHTML = `<span>${esc(text)}</span>`; main.title = act ? '' : text; main.dataset.w = act ?? ''; main.className = act ? 'btn' : 'state'; main.setAttribute('aria-disabled', !act);
    side.textContent = t(on ? 'want.remove' : 'want.back'); side.dataset.w = on ? 'remove' : 'back'; side.className = 'btn quiet'; side.style.visibility = on || !a ? '' : 'hidden';
    row.classList.toggle('off', !on);
  };
  /** The button of the whole list, and the list itself. Whether a rating begins a line can only be seen once it is open. */
  const whole = n => { const b = el.querySelector('[data-w=all]'), open = here.filter === WHOLE; if (!b) return; b.setAttribute('aria-expanded', open); b.textContent = open ? t('want.hide') : t('want.all', {n}); el.querySelector('#all').hidden = !open; };
  taste.view('want', {draw({want, next, shows, side: open}) {
    if (old || side !== open || !el.querySelector('.item')) {
      old = false; side = open;
      const list = part('want.ready', '', want.filter(id => shows[id].library)) + part('want.not_yet', 'want.hint', want.filter(id => !shows[id].library)) || `<h2>${esc(t('want.empty'))}</h2><p class="hint">${esc(ts('want.empty_hint'))}</p>`;
      el.innerHTML = next.length ? `<h2>${esc(t('want.next'))}</h2>${next.map(c => item(c.id, c)).join('')}<button type="button" class="btn whole" data-w="all" aria-controls="all"></button><div id="all">${list}</div>` : list;
      if (want.some(id => !shows[id].library)) taste.request.ready?.();
    }
    el.querySelectorAll('.item').forEach(update); whole(want.length); taste.rated();
  }});
  el.addEventListener('click', async e => {
    const b = e.target.closest('[data-w]'), act = b?.dataset.w; if (!act || e.detail > 1) return; // the second half of a double click would press what the first one put there
    if (act === 'all') { here.filter = here.filter === WHOLE ? 'all' : WHOLE; whole(taste.state.want.length); taste.rated(); return taste.moved(); }
    const row = b.closest('.item'), id = row.dataset.id, name = row.querySelector('h3').textContent;
    if (act === 'ask') return taste.request(id);
    if (act === 'open') return taste.openShow(id);
    const r = await taste.send(act === 'remove' ? {do: 'clear', id} : {do: 'answer', id, answer: 'want'});
    taste.say(r.ok ? t(act === 'remove' ? 'said.off_list' : 'said.want', {name}) : r.say, r.ok ? [{text: t('say.undo'), do: () => taste.undo(id)}] : []);
  });
});
