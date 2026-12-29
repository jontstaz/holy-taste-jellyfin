'use strict';
// The request window. It only collects the choice and passes it on; everything after that is HolyArrs' job.
taste.start(() => {
  const {esc, t, ts} = taste, win = document.getElementById('win'), nap = ms => new Promise(r => setTimeout(r, ms));
  let asked = null, turn = 0;
  /** The qualities HolyArrs offers, by kind. Asked for once; when that failed, again the next time. */
  const qualities = () => asked ??= taste.bridge('GET', '/api/v1/asks/limit').then(r => { if (r.status !== 200) asked = null; return r.body?.qualities ?? {}; });
  const qualityName = q => q.name || {standard: t('request.quality_standard'), '4k': t('request.quality_4k')}[q.id] || q.id;
  /** A whole sentence about a choice: base.all, base.future, base.season, base.seasons or, for more than three, base.count.
   *  what: 'all', 'future' or season numbers such as '1,2,4'. That is also how the program keeps it. A movie is always 'all'. */
  const sentence = (base, what, args = {}) => {
    const l = what.split(','); if (what === 'all' || what === 'future') return ts(`${base}.${what}`, args);
    return l.length > 3 ? taste.tn(`${base}.count`, l.length, args) : l.length > 1 ? t(`${base}.seasons`, {...args, list: taste.list(l)}) : t(`${base}.season`, {...args, n: what});
  };
  /** Says what was requested of a title on this side, for the list. The first versions kept English words, such as "seasons 1 and 2". */
  taste.requested = what => {
    const now = /^(all|the whole)\b/.test(what) ? 'all' : /^future\b/.test(what) ? 'future' : /^(seasons? )?\d+((, | and |,)\d+)*$/.test(what) ? what.match(/\d+/g).join() : '';
    return now ? sentence('want.requested', now) : t('want.requested.words', {what});
  };
  /** What HolyArrs says it was asked for, which can be more than was sent just now. */
  const askedFor = (ask, sent) => ask.episodes?.length ? sent : ask.future_only ? 'future' : ask.seasons ? ask.seasons.join() || 'all' : sent;
  const option = (type, name, value, text, hint = '', on = false) => `<label><input type="${type}" name="${name}" value="${esc(value)}"${on ? ' checked' : ''}><span>${esc(text)}${hint && `<small>${esc(hint)}</small>`}</span></label>`;
  /** Opens the request window for a title that isn't in the library. A movie has no seasons, so without a choice of quality it only asks to confirm. The only way in, so HolyArrs' own window can replace this file later. */
  taste.request = async id => {
    // The qualities come first, because a row that turns up later would push the button away. They were asked for when the list
    // was opened. A show that was only just found has 0 seasons until its details came in, so the state is asked for
    // until then. What still isn't here 1.5 seconds after the press is left out.
    const soon = p => Promise.race([p, nap(1500)]), before = taste.state.shows[id], mine = ++turn, tab = taste.tab(), movie = taste.kind(id) === 'movie';
    const seasons = async () => { for (const end = Date.now() + 1500; !taste.state.shows[id]?.seasons && Date.now() < end; await nap(300)) await taste.send({do: 'state'}); };
    const [offered] = await Promise.all([soon(qualities()), movie || soon(seasons())]), choices = offered?.[taste.kind(id)] ?? [];
    if (mine !== turn || win.open || taste.tab() !== tab || taste.kind(id) !== taste.side) return; // the person went on to something else
    const s = taste.state.shows[id] ?? before, title = t('request.title', {name: s.name});
    taste.window(`<form class="body plain ask"><h1>${esc(title)}</h1>
      ${movie ? `<p class="meta">${esc(taste.seasons(s))}</p>` : `<fieldset><legend>${esc(t('request.what'))}</legend>${option('radio', 'what', 'all', t('request.all'), t('request.all_hint'))}
        ${s.seasons ? `${option('radio', 'what', 'choose', t('request.choose'), taste.tn('request.has', s.seasons))}<div class="many" role="group" aria-label="${esc(t('request.choose'))}">${Array.from({length: s.seasons}, (_, i) => option('checkbox', 's', i + 1, t('request.season', {n: String(i + 1)}))).join('')}</div>` : `<p class="unknown">${esc(t('request.unknown'))}</p>`}
        ${option('radio', 'what', 'future', t('request.future'), t('request.future_hint'))}</fieldset>`}
      ${choices.length > 1 ? `<fieldset><legend>${esc(t('request.quality'))}</legend><div class="pill">${choices.map((q, i) => option('radio', 'quality', q.id, qualityName(q), '', !i)).join('')}</div></fieldset>` : ''}
      <div class="acts one"><button type="submit" class="btn main"><span></span></button><button type="button" class="btn quiet" data-more>${esc(t('request.more'))}</button></div><p class="no" role="alert"></p></form>`,
    {label: title, onclick: e => { if (!e.target.closest('[data-more]')) return; taste.closeWindow(); taste.openShow(id); }});
    const form = win.querySelector('form'), many = form.querySelector('.many'), send = form.querySelector('[type=submit]'), no = form.querySelector('.no');
    let busy = false;
    const read = () => {
      if (movie) return {what: 'all', body: {}};
      const f = new FormData(form), what = f.get('what'), l = f.getAll('s').map(Number);
      return what === 'all' ? {what: 'all', body: {seasons: []}} : what === 'future' ? {what: 'future', body: {future_only: true}} : what && l.length ? {what: l.join(), body: {seasons: l}} : null;
    };
    const draw = () => {
      const c = read(); if (many) many.hidden = new FormData(form).get('what') !== 'choose';
      send.disabled = !c && !busy; send.setAttribute('aria-disabled', busy); send.firstChild.textContent = busy ? t('request.sending') : c ? sentence('request.send', c.what, {id}) : t('request.pick');
    };
    // Room for the widest of its texts, so the button beside it stays where it is.
    send.dataset.room = [t('request.sending'), ...movie ? [] : [t('request.pick')], ...(movie ? ['all'] : ['all', 'future', '88', '88,88', '88,88,88', '88,88,88,88']).map(w => sentence('request.send', w, {id}))].join('\n');
    win.style.setProperty('--full', `${win.scrollHeight}px`); // with the season boxes open: the window's top stays put when they appear
    draw(); form.addEventListener('change', draw);
    form.addEventListener('submit', async e => {
      e.preventDefault(); const c = read(); if (!c || busy) return;
      const body = {kind: taste.kind(id), id: `tmdb:${taste.number(id)}`, ...c.body}; if (choices.length > 1) body.quality = new FormData(form).get('quality');
      busy = true; no.textContent = ''; draw();
      const [r] = await Promise.all([taste.bridge('POST', '/api/v1/asks', body), nap(400)]); // never faster than a double click, or its second half lands on the list behind
      if (r.status >= 200 && r.status < 300) {
        const ask = r.body?.ask ?? {}, what = askedFor(ask, c.what), state = `request.state.${ask.state}`;
        await taste.send({do: 'requested', id, what}); if (form.isConnected) taste.closeWindow();
        return taste.say([sentence(r.body?.already || r.body?.joined ? 'request.already' : 'request.done', what, {id, name: s.name}), t(state) === state ? ask.state_label : t(state)].filter(Boolean).join(' '));
      }
      // Without a body it wasn't HolyArrs that answered.
      const said = r.body?.error, text = said && typeof said === 'string' ? said : t(r.body ? 'request.refused' : 'request.no_answer');
      busy = false; if (!form.isConnected) return taste.say(text);
      draw(); no.textContent = text; no.scrollIntoView({block: 'nearest'});
    });
  };
  /** Asks for the qualities ahead, so they are there when the window opens. */
  taste.request.ready = qualities;
});
