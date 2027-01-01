'use strict';
// Connecting Jellyfin, and the window about it. The first visit uses the same steps and the same link, through taste.visit.
taste.start(() => {
  const {esc, t} = taste, J = () => taste.state.jellyfin, SIGNIN = 'jellyfin.problem.signin', nap = taste.visit.nap;
  const {button, status, steps, copier, look} = taste.visit;
  const servers = () => J().servers ?? [];
  /** The codes that wait in a server: one line for a server's own code to type in its Jellyfin app. */
  const codes = () => servers().filter(s => s.code);

  /** Gets a code at every server that answers, and looks every 3 seconds whether it was typed. show(step, text): 'jf-setup' the owner has to do something in HolyArrs or in Jellyfin first, 'jf-code', 'jf-out' the code ran out, 'done' it was typed, or 'start' with why there is no code.
   *  o: {resume: a code is already there, told: that was shown already} */
  const link = async (show, alive, o = {}) => {
    if (!o.resume) {
      if (!J().configured) await look();
      if (!alive()) return;
      if (!J().configured) return show('jf-setup');
      const r = await taste.send({do: 'jellyfin-start'}); if (!alive()) return;
      if (!r.ok) return show('start', r.say);
      if (!codes().length) return show('jf-setup', o.told ? t('jellyfin.still') : ''); // no code: the state says why
    }
    show('jf-code'); const before = J().problem;
    const end = Date.now() + 30 * 60000; // in case the program never says that the code ran out
    do { await nap(3000); if (!alive()) return; await taste.send({do: 'jellyfin-check'}); if (!alive()) return; } while (codes().length && Date.now() < end);
    // An old sign-in that is still as expired as before is not the new one.
    const {connected, problem} = J(); if (!connected || (problem === SIGNIN && before === SIGNIN)) return show(servers().some(s => s.problem) ? 'jf-setup' : 'jf-out');
    return show('done');
  };

  /** Every server with its state. help: with a button for what to do. */
  const list = help => servers().length ? `<ul class="list">${servers().map((s, i) => `<li style="align-items:center"><span><b>${taste.name(s)}</b>${help || s.problem !== 'blocked' ? `<br><span class="meta">${esc(t('jellyfin.is.' + (s.problem || (s.checked ? 'fine' : 'new'))))}</span>` : ''}</span>${help ? `<button type="button" class="btn" data-h="help" data-n="${i}" style="flex:none${s.problem ? '' : ';visibility:hidden'}">${esc(t('jellyfin.what'))}</button>` : ''}</li>`).join('')}</ul>` : '';
  /** What to do about one server, with what has to be allowed in HolyArrs to copy. */
  const fix = ({name, allow: one, problem: what}) => {
    const problem = what === 'away' && !one ? 'off' : what; // others aren't told what the owner has to allow
    const p = (key, cls = '') => `<p class="${cls}" style="overflow-wrap:anywhere">${esc(t(key, {name, allow: one}))}</p>`, gift = one ? `<div class="acts" style="align-items:center"><b dir="ltr" style="overflow-wrap:anywhere">${esc(one)}</b>${copier(one, 'jellyfin.copy')}</div>` : '', more = ['blocked'].includes(problem);
    return `<div class="send">${p('jellyfin.fix.' + problem)}${more ? p('jellyfin.allow') + gift + p('jellyfin.else.blocked', 'meta') : problem === 'away' ? gift : ''}</div>`;
  };
  /** The steps both places share. */
  const linkSteps = () => {
    const back = button('back', 'act.back', 'quiet'), h1 = key => `<h1 tabindex="-1">${esc(t(key))}</h1>`;
    return {
      'jf-setup': () => J().configured ? `${h1('jellyfin.fix_title')}${servers().filter(s => s.problem).map(fix).join('')}<div class="acts">${button('connect', 'jellyfin.try', 'main')}${back}</div>${status}` : `${h1('jellyfin.title')}<p class="q">${esc(t('jellyfin.not_set_up'))}</p><div class="acts one">${back}</div>${status}`,
      'jf-code': () => { const c = codes(); return c.length === 1 ? `${h1('jellyfin.code_title')}<p class="code" dir="ltr">${esc(c[0].code)}</p><p class="q">${esc(t('jellyfin.code_about'))}</p><div class="acts">${copier(c[0].code, 'jellyfin.copy_code')}${back}</div>${status}`
        : `${h1('jellyfin.code_title')}<ul class="list">${c.map(s => `<li style="align-items:center"><span><b>${taste.name(s)}</b></span><b dir="ltr">${esc(s.code)}</b>${copier(s.code, 'jellyfin.copy_code')}</li>`).join('')}</ul><p class="q">${esc(t('jellyfin.code_about'))}</p><div class="acts one">${back}</div>${status}`; },
      'jf-out': () => `${h1('jellyfin.out')}<p class="q">${esc(t('jellyfin.out_about'))}</p><div class="acts">${button('connect', 'jellyfin.again', 'main')}${back}</div>${status}`,
    };
  };
  taste.visit.jellyfin = {link, linkSteps};

  const checked = when => { const d = new Date(when || 0); return d.getFullYear() < 2000 ? t('jellyfin.never') : t('jellyfin.checked', {when: taste.when(d)}); };
  const facts = () => `<dl>${['seen', 'ratings', 'notes'].map(k => `<div><dt>${esc(t('jellyfin.' + k))}</dt><dd>${esc(t(`jellyfin.${k}_is`))}</dd></div>`).join('')}</dl>`;

  /** Opens the Jellyfin window. */
  taste.jellyfinWindow = () => {
    let which = 0; // the server that help is about
    const help = () => { const s = servers()[which] ?? {}; return `<h1 tabindex="-1">${esc(t('jellyfin.what'))}</h1>${s.problem ? fix(s) : ''}${s.checked ? `<p class="meta">${esc(checked(s.checked))}</p>` : ''}<div class="acts">${s.problem === 'signin' ? button('connect', 'jellyfin.reconnect', 'main') : button('now', 'jellyfin.check', 'main')}${button('back', 'act.back', 'quiet')}</div>${status}`; };
    const start = () => {
      const p = J(), n = p.unmatched, again = p.problem === SIGNIN || servers().some(s => s.problem === 'signin'), about = [checked(p.checked), n ? taste.tn('jellyfin.unknown', n) : ''].filter(Boolean).join(' ');
      // Without an address in the setting there is nothing to connect to: the owner is told where it goes, others whom to ask.
      if (!p.configured) return `<h1 tabindex="-1">${esc(t('jellyfin.title'))}</h1><p class="q">${esc(t(taste.state.owner ? 'jellyfin.setup_address' : 'jellyfin.not_set_up'))}</p>${taste.state.owner ? `<p class="q">${esc(t('jellyfin.setup_host'))}</p>` : ''}<p class="meta">${button('plex', 'jellyfin.open_plex', 'quiet')} ${button('scrob', 'jellyfin.open_scrob', 'quiet')}</p>${status}`;
      const also = [taste.state.plex.connected && t('plex.title'), taste.state.scrob.connected && t('scrob.title')].filter(Boolean);
      return `<h1 tabindex="-1">${esc(t('jellyfin.title'))}</h1>${taste.visit.earlierBox()}<p>${esc(t('jellyfin.reads'))}</p>${also.length ? `<p class="meta">${esc(t('media.also', {names: taste.list(also)}))}</p>` : ''}${facts()}${p.connected ? `${list(true)}<p class="meta">${esc(about)}</p>` : ''}
        <div class="acts${p.connected ? '' : ' one'}">${p.connected && !again ? button('now', 'jellyfin.check') : button('connect', again ? 'jellyfin.reconnect' : 'jellyfin.connect', 'main')}${p.connected ? button('disconnect', 'jellyfin.disconnect', 'quiet') : ''}</div>
        <p class="meta">${button('plex', 'jellyfin.open_plex', 'quiet')} ${button('scrob', 'jellyfin.open_scrob', 'quiet')}</p>${status}`;
    };
    const s = steps({root: document.getElementById('win'), fail: 'jellyfin.copy_failed', html: {start, help, earlier: taste.visit.earlierStep, ...linkSteps()},
      put: html => taste.window(`<div class="set">${html}</div>`, {label: t('jellyfin.title'), onclick: e => s.press(e), onclose: () => s.end()}),
      act: {
        connect: alive => { connect(alive, {told: s.now() === 'jf-setup'}); },
        back: () => home(), later: () => home(), look: () => s.go('earlier'),
        add: async alive => { const r = await taste.send({do: 'import-add'}); if (!alive()) return; if (r.ok) home(t('import.added')); else s.say(r.say, true); },
        help: (alive, b) => { which = +b.dataset.n; s.go('help'); },
        now: alive => { check(alive); },
        disconnect: async alive => { const r = await taste.send({do: 'jellyfin-disconnect'}); if (!alive()) return; if (r.ok) home(t('jellyfin.disconnected')); else s.say(r.say, true); },
        plex: () => { s.end(); taste.plexWindow(); }, scrob: () => { s.end(); taste.scrobWindow(); },
      }});
    /** The first step again, with an answer to what was pressed, or else what is wrong with Jellyfin. */
    const home = (text = '') => { const p = !text && J().problem; s.go('start', p ? t(p) : text, !!p); };
    const fine = key => home(J().problem ? '' : t(key));
    const connect = (alive, o) => link((to, text) => to === 'done' ? fine('jellyfin.connected') : to === 'start' ? s.go('start', text, true) : s.go(to, text), alive, o);
    /** Reads Jellyfin now and waits a little for the outcome. */
    const check = async alive => {
      const was = {...J()}, done = () => J().checked !== was.checked || (J().problem && J().problem !== was.problem); s.say(t('jellyfin.checking'));
      const r = await taste.send({do: 'jellyfin-now'}); if (!alive()) return; if (!r.ok) return s.say(r.say, true);
      for (let i = 0; i < 10 && !done(); i++) { await nap(1500); if (!alive()) return; await look(); if (!alive()) return; }
      fine(done() ? 'jellyfin.up_to_date' : 'jellyfin.slow');
    };
    home(); if (codes().length) connect(s.begin(), {resume: true});
  };
});
