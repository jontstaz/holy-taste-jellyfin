'use strict';
// Connecting Scrob, and the window about it. The first visit uses the same steps and the same link, through taste.visit.
taste.start(() => {
  const {esc, t} = taste, S = () => taste.state.scrob, SIGNIN = 'scrob.problem.signin', nap = taste.visit.nap;
  const {button, status, steps, copier, look} = taste.visit;
  const servers = () => S().servers ?? [];
  /** The servers with a code that waits to be approved in Scrob. */
  const codes = () => servers().filter(s => s.code);

  /** Gets a code at every server that answers, and asks every few seconds whether it was approved. show(step, text): 'sc-setup' the owner has to do something in HolyArrs first, 'sc-code', 'sc-out' the code ran out, 'done' it was approved, or 'start' with why there is no code.
   *  o: {resume: a code is already there, told: that was shown already} */
  const link = async (show, alive, o = {}) => {
    if (!o.resume) {
      if (!S().configured) await look();
      if (!alive()) return;
      if (!S().configured) return show('sc-setup');
      const r = await taste.send({do: 'scrob-start'}); if (!alive()) return;
      if (!r.ok) return show('start', r.say);
      if (!codes().length) return show('sc-setup', o.told ? t('scrob.still') : ''); // no code: the state says why
    }
    show('sc-code'); const before = S().problem;
    const end = Date.now() + 30 * 60000; // in case the program never says that the code ran out
    do { await nap(5000); if (!alive()) return; await taste.send({do: 'scrob-check'}); if (!alive()) return; } while (codes().length && Date.now() < end);
    // An old sign-in that is still as expired as before is not the new one.
    const {connected, problem} = S(); if (!connected || (problem === SIGNIN && before === SIGNIN)) return show(servers().some(s => s.problem) ? 'sc-setup' : 'sc-out');
    return show('done');
  };

  /** Every server with its state. help: with a button for what to do. */
  const list = help => servers().length ? `<ul class="list">${servers().map((s, i) => `<li style="align-items:center"><span><b>${taste.name(s)}</b>${help || s.problem !== 'blocked' ? `<br><span class="meta">${esc(t('scrob.is.' + (s.problem || (s.checked ? 'fine' : 'new'))))}</span>` : ''}</span>${help ? `<button type="button" class="btn" data-h="help" data-n="${i}" style="flex:none${s.problem ? '' : ';visibility:hidden'}">${esc(t('scrob.what'))}</button>` : ''}</li>`).join('')}</ul>` : '';
  /** What to do about one server, with what has to be allowed in HolyArrs to copy. */
  const fix = ({name, allow: one, problem: what}) => {
    const problem = what === 'away' && !one ? 'off' : what; // others aren't told what the owner has to allow
    const p = (key, cls = '') => `<p class="${cls}" style="overflow-wrap:anywhere">${esc(t(key, {name, allow: one}))}</p>`, gift = one ? `<div class="acts" style="align-items:center"><b dir="ltr" style="overflow-wrap:anywhere">${esc(one)}</b>${copier(one, 'scrob.copy')}</div>` : '', more = ['blocked'].includes(problem);
    return `<div class="send">${p('scrob.fix.' + problem)}${more ? p('scrob.allow') + gift + p('scrob.else.blocked', 'meta') : problem === 'away' ? gift : ''}</div>`;
  };
  /** The steps both places share. */
  const linkSteps = () => {
    const back = button('back', 'act.back', 'quiet'), h1 = key => `<h1 tabindex="-1">${esc(t(key))}</h1>`;
    return {
      'sc-setup': () => S().configured ? `${h1('scrob.fix_title')}${servers().filter(s => s.problem).map(fix).join('')}<div class="acts">${button('connect', 'scrob.try', 'main')}${back}</div>${status}` : `${h1('scrob.title')}<p class="q">${esc(t('scrob.not_set_up'))}</p><div class="acts one">${back}</div>${status}`,
      'sc-code': () => { const c = codes(); return c.length === 1 ? `${h1('scrob.code_title')}<p class="code" dir="ltr">${esc(c[0].code)}</p><p class="q">${esc(t('scrob.code_about'))}</p><div class="paste"><b dir="ltr">${esc(c[0].link)}</b>${copier(c[0].link, 'scrob.copy_link')}</div><div class="acts">${copier(c[0].code, 'scrob.copy_code')}${back}</div>${status}`
        : `${h1('scrob.code_title')}<ul class="list">${c.map(s => `<li style="align-items:center"><span><b>${taste.name(s)}</b></span><b dir="ltr">${esc(s.code)}</b>${copier(s.code, 'scrob.copy_code')}</li>`).join('')}</ul>${c.map(s => `<div class="paste"><b dir="ltr">${esc(s.link)}</b>${copier(s.link, 'scrob.copy_link')}</div>`).join('')}<p class="q">${esc(t('scrob.code_about'))}</p><div class="acts one">${back}</div>${status}`; },
      'sc-out': () => `${h1('scrob.out')}<p class="q">${esc(t('scrob.out_about'))}</p><div class="acts">${button('connect', 'scrob.again', 'main')}${back}</div>${status}`,
    };
  };
  taste.visit.scrob = {link, linkSteps};

  const checked = when => { const d = new Date(when || 0); return d.getFullYear() < 2000 ? t('scrob.never') : t('scrob.checked', {when: taste.when(d)}); };
  const facts = () => `<dl>${['seen', 'ratings', 'notes'].map(k => `<div><dt>${esc(t('scrob.' + k))}</dt><dd>${esc(t(`scrob.${k}_is`))}</dd></div>`).join('')}</dl>`;

  /** Opens the Scrob window. */
  taste.scrobWindow = () => {
    let which = 0; // the server that help is about
    const help = () => { const s = servers()[which] ?? {}; return `<h1 tabindex="-1">${esc(t('scrob.what'))}</h1>${s.problem ? fix(s) : ''}${s.checked ? `<p class="meta">${esc(checked(s.checked))}</p>` : ''}<div class="acts">${s.problem === 'signin' ? button('connect', 'scrob.reconnect', 'main') : button('now', 'scrob.check', 'main')}${button('back', 'act.back', 'quiet')}</div>${status}`; };
    const start = () => {
      const p = S(), n = p.unmatched, again = p.problem === SIGNIN || servers().some(s => s.problem === 'signin'), about = [checked(p.checked), n ? taste.tn('scrob.unknown', n) : ''].filter(Boolean).join(' ');
      // Without an address in the setting there is nothing to connect to: the owner is told where it goes, others whom to ask.
      if (!p.configured) return `<h1 tabindex="-1">${esc(t('scrob.title'))}</h1><p class="q">${esc(t(taste.state.owner ? 'scrob.setup_address' : 'scrob.not_set_up'))}</p>${taste.state.owner ? `<p class="q">${esc(t('scrob.setup_host'))}</p>` : ''}<p class="meta">${button('plex', 'scrob.open_plex', 'quiet')} ${button('jellyfin', 'scrob.open_jellyfin', 'quiet')}</p>${status}`;
      const also = [taste.state.plex.connected && t('plex.title'), taste.state.jellyfin.connected && t('jellyfin.title')].filter(Boolean);
      return `<h1 tabindex="-1">${esc(t('scrob.title'))}</h1>${taste.visit.earlierBox()}<p>${esc(t('scrob.reads'))}</p>${also.length ? `<p class="meta">${esc(t('media.also', {names: taste.list(also)}))}</p>` : ''}${facts()}${p.connected ? `${list(true)}<p class="meta">${esc(about)}</p>` : ''}
        <div class="acts${p.connected ? '' : ' one'}">${p.connected && !again ? button('now', 'scrob.check') : button('connect', again ? 'scrob.reconnect' : 'scrob.connect', 'main')}${p.connected ? button('disconnect', 'scrob.disconnect', 'quiet') : ''}</div>
        <p class="meta">${button('plex', 'scrob.open_plex', 'quiet')} ${button('jellyfin', 'scrob.open_jellyfin', 'quiet')}</p>${status}`;
    };
    const s = steps({root: document.getElementById('win'), fail: 'scrob.copy_failed', html: {start, help, earlier: taste.visit.earlierStep, ...linkSteps()},
      put: html => taste.window(`<div class="set">${html}</div>`, {label: t('scrob.title'), onclick: e => s.press(e), onclose: () => s.end()}),
      act: {
        connect: alive => { connect(alive, {told: s.now() === 'sc-setup'}); },
        back: () => home(), later: () => home(), look: () => s.go('earlier'),
        add: async alive => { const r = await taste.send({do: 'import-add'}); if (!alive()) return; if (r.ok) home(t('import.added')); else s.say(r.say, true); },
        help: (alive, b) => { which = +b.dataset.n; s.go('help'); },
        now: alive => { check(alive); },
        disconnect: async alive => { const r = await taste.send({do: 'scrob-disconnect'}); if (!alive()) return; if (r.ok) home(t('scrob.disconnected')); else s.say(r.say, true); },
        plex: () => { s.end(); taste.plexWindow(); },
        jellyfin: () => { s.end(); taste.jellyfinWindow(); },
      }});
    /** The first step again, with an answer to what was pressed, or else what is wrong with Scrob. */
    const home = (text = '') => { const p = !text && S().problem; s.go('start', p ? t(p) : text, !!p); };
    const fine = key => home(S().problem ? '' : t(key));
    const connect = (alive, o) => link((to, text) => to === 'done' ? fine('scrob.connected') : to === 'start' ? s.go('start', text, true) : s.go(to, text), alive, o);
    /** Reads Scrob now and waits a little for the outcome. */
    const check = async alive => {
      const was = {...S()}, done = () => S().checked !== was.checked || (S().problem && S().problem !== was.problem); s.say(t('scrob.checking'));
      const r = await taste.send({do: 'scrob-now'}); if (!alive()) return; if (!r.ok) return s.say(r.say, true);
      for (let i = 0; i < 10 && !done(); i++) { await nap(1500); if (!alive()) return; await look(); if (!alive()) return; }
      fine(done() ? 'scrob.up_to_date' : 'scrob.slow');
    };
    home(); if (codes().length) connect(s.begin(), {resume: true});
  };
});
