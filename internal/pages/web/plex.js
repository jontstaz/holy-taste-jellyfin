'use strict';
// Connecting Plex, and the window about it. The first visit uses the same steps and the same link, through taste.visit.
taste.start(() => {
  const {esc, t} = taste, P = () => taste.state.plex, SIGNIN = 'plex.problem.signin', nap = ms => new Promise(r => setTimeout(r, ms));
  /** Asks the program how things are, without changing anything. */
  const look = () => taste.send({do: 'state', zone: Intl.DateTimeFormat().resolvedOptions().timeZone});
  /** A button inside steps. h: the name of what it does. */
  const button = (h, key, cls = '') => `<button type="button" class="btn ${cls}" data-h="${h}">${esc(t(key))}</button>`;
  const status = '<p class="saved" data-say role="status"></p>', LINK = 'https://plex.tv/link';
  /** A button that copies text. It says so in its own place for 2 seconds: both words lie on top of each other, so its size stays. */
  const copier = (text, key) => { const word = (k, more = '') => `<span style="grid-area:1/1${more}">${esc(t(k))}</span>`; return `<button type="button" class="btn" data-copy="${esc(text)}" style="display:inline-grid">${word(key)}${word('plex.copied', ';visibility:hidden')}</button>`; };
  /** Copies what the button is for. HolyArrs' frame only allows it from a selected text field, which has to be in the open window. Gives whether it worked. */
  const copy = b => {
    const f = document.createElement('textarea'), [word, copied] = b.children, show = on => { word.style.visibility = on ? 'hidden' : ''; copied.style.visibility = on ? '' : 'hidden'; };
    f.value = b.dataset.copy; f.readOnly = true; f.style.cssText = 'position:fixed;top:0;left:0;opacity:0'; b.after(f); f.focus({preventScroll: true}); f.select();
    const done = document.execCommand('copy'); f.remove(); b.focus({preventScroll: true});
    if (done) { show(true); clearTimeout(b.timer); b.timer = setTimeout(show, 2000, false); } return done;
  };

  /**
   * One step at a time in one place. root: the element. html: for each step, what makes its text. put(html): shows it.
   * act: what each button does. It gets alive(), which turns false as soon as another button is pressed or end() is called, and the button.
   * Every step has an h1, and one element with data-say for messages. bad: the message is about trouble.
   */
  const steps = ({root, html, act, put, fail = 'plex.copy_failed'}) => {
    let now = '', turn = 0, rest = 0, busy = false;
    const calm = () => { rest = Date.now() + 350; }; // so a double click can't press something on the next step
    const begin = () => { const mine = ++turn; return () => mine === turn; };
    const say = (text, bad = false) => { const e = root.querySelector('[data-say]'); e.textContent = text; e.classList.toggle('problem', bad); };
    const go = (to, text = '', bad = false) => {
      const start = !now, h = to === now ? document.activeElement?.dataset.h : ''; if (to !== now) calm(); now = to; put(html[to]()); say(text, bad);
      if (!start) ((h && root.querySelector(`[data-h="${h}"]`)) || root.querySelector('h1')).focus({preventScroll: true});
    };
    const press = async e => {
      const c = e.target.closest('[data-copy]'); if (c) { say(''); return copy(c) || say(t(fail), true); }
      const b = e.target.closest('[data-h]'), h = b?.dataset.h; if (!h || busy || Date.now() < rest) return;
      if (h === 'connect') say(t('plex.looking')); // it can take some seconds until a server has answered, or hasn't
      calm(); busy = true; try { await act[h](begin(), b); } finally { busy = false; }
    };
    return {go, say, press, begin, now: () => now, resting: () => Date.now() < rest, end: () => { turn++; }};
  };

  /**
   * Gets a code and looks every 3 seconds whether it was typed. show(step, text): 'setup' the owner has to do something in HolyArrs first,
   * 'code', 'out' the code ran out, 'done' it was typed (state.plex.problem may still say what is wrong), or 'start' with why there is no code. o: {resume: a code is already there, told: that was shown already}
   * When Plex names the servers, HolyArrs has to let the program through after the code. That is 'setup' too.
   */
  const link = async (show, alive, o = {}) => {
    if (shut()) return letIn(show, alive, o);
    if (!o.resume) {
      if (!P().configured) await look();
      if (!alive()) return;
      if (!P().configured) return show('setup');
      const r = await taste.send({do: 'plex-start'}); if (!alive()) return;
      if (!r.ok) return show('start', r.say);
      if (!P().code) return show('setup', o.told ? t('plex.still') : ''); // no server answers
    }
    show('code'); const before = P().problem;
    const end = Date.now() + 30 * 60000; // in case the program never says that the code ran out
    do { await nap(3000); if (!alive()) return; await taste.send({do: 'plex-check'}); if (!alive()) return; } while (P().code && Date.now() < end);
    // An old sign-in that is still as expired as before is not the new one.
    const {code, connected, problem} = P(); if (code || !connected || (problem === SIGNIN && before === SIGNIN)) return show('out');
    return shut() ? letIn(show, alive) : show('done');
  };
  /** Waits until the program gets through. HolyArrs starts it anew once the line is saved, and then it reads Plex by itself. */
  const letIn = async (show, alive, {told} = {}) => {
    if (told) await taste.send({do: 'plex-now'}); else show('setup');
    const how = () => JSON.stringify([P().allow, servers().map(s => [s.name, s.problem])]); let was = how(); // what there is to do can change meanwhile
    for (let n = 1, end = Date.now() + 30 * 60000; shut() && Date.now() < end; n++) { await nap(3000); if (!alive()) return; await look(); if (!alive()) return; if (shut() && how() !== was) { was = how(); show('setup'); } else if (told && n === 4 && shut()) show('setup', t('plex.still')); }
    if (!shut()) show('done');
  };
  const servers = () => P().servers ?? [];
  /** Whether the owner still has to do something so that the program gets to a server Plex named. */
  const shut = () => P().connected && servers().some(s => !s.allow && ['blocked', 'lost'].includes(s.problem));
  /** The line for HolyArrs, with a button that copies it. A click on it selects all of it. The blank keeps it apart from what may be in the field there. */
  const line = () => `<div class="paste"><b dir="ltr">${esc(P().allow)}</b>${copier(' ' + P().allow, 'plex.copy')}</div>`;
  /** Every server with its state. help: with a button for what to do. Without it the step itself says what to do about one that isn't allowed yet. A line has the same height with and without its button. */
  const list = help => servers().length ? `<ul class="list">${servers().map((s, i) => `<li style="align-items:center"><span><b>${taste.name(s)}</b>${help || s.problem !== 'blocked' ? `<br><span class="meta">${esc(t('plex.is.' + (s.problem || (s.checked ? 'fine' : 'new'))))}</span>` : ''}</span>${help ? `<button type="button" class="btn" data-h="help" data-n="${i}" style="flex:none${s.problem ? '' : ';visibility:hidden'}">${esc(t('plex.what'))}</button>` : ''}</li>`).join('')}</ul>` : '';
  /** What to do about one server, with what has to be allowed in HolyArrs to copy. */
  const fix = ({name, allow: one, problem: what}) => {
    const allow = one || P().allow;
    const problem = what === 'away' && !allow ? 'off' : what; // others aren't told what the owner has to allow
    const p = (key, cls = '') => `<p class="${cls}" style="overflow-wrap:anywhere">${esc(t(key, {name, allow}))}</p>`, more = ['blocked', 'secure'].includes(problem);
    return `<div class="send">${p('plex.fix.' + problem)}${more ? p('plex.allow') : ''}${(more || problem === 'away') && !one ? line() : more || problem === 'away' ? `<div class="acts" style="align-items:center"><b dir="ltr" style="overflow-wrap:anywhere">${esc(one)}</b>${copier(one, 'plex.copy')}</div>` : ''}${more ? p('plex.else.' + problem, 'meta') : ''}</div>`;
  };
  /** The steps both places share. */
  const linkSteps = () => {
    const back = button('back', 'act.back', 'quiet'), h1 = key => `<h1 tabindex="-1">${esc(t(key))}</h1>`;
    /** What is left once Plex named the servers: the line for HolyArrs, and what to do about a server that isn't where Plex says. */
    const last = () => {
      const is = what => servers().filter(s => s.problem === what), p = (key, o, cls = '') => `<p class="${cls}">${esc(t(key, o))}</p>`;
      return `${h1(is('blocked').length ? 'plex.last_step' : 'plex.fix_title')}${list()}${is('blocked').length ? `<div class="send">${p('plex.allow')}${line()}${p('plex.after', {}, 'meta')}</div>` : ''}
        ${is('lost').map(({name}) => `<div class="send">${p('plex.fix.lost', {name})}${p('plex.setup_address')}${p('plex.setup_host')}</div>`).join('')}<div class="acts">${button('connect', 'plex.try')}${back}</div>${status}`;
    };
    return {
      setup: () => shut() ? last() : P().configured ? `${h1('plex.fix_title')}${servers().filter(s => s.problem).map(fix).join('')}<div class="acts">${button('connect', 'plex.try', 'main')}${back}</div>${status}` : `${h1('plex.title')}<p class="q">${esc(t('plex.not_set_up'))}</p><div class="acts one">${back}</div>${status}`,
      code: () => `${h1('plex.code_title')}<p class="code" dir="ltr">${esc(P().code)}</p><p class="q">${esc(t('plex.code_about'))}</p><div class="acts">${copier(LINK, 'plex.copy_link')}${copier(P().code, 'plex.copy_code')}${back}</div>${status}`,
      out: () => `${h1('plex.out')}<p class="q">${esc(t('plex.out_about'))}</p><div class="acts">${button('connect', 'plex.again', 'main')}${back}</div>${status}`,
    };
  };
  taste.visit = {look, nap, button, status, steps, link, linkSteps, shut, copier, copy};

  const checked = when => { const d = new Date(when || 0); return d.getFullYear() < 2000 ? t('plex.never') : t('plex.checked', {when: taste.when(d)}); };
  const facts = () => `<dl>${['seen', 'ratings', 'notes'].map(k => `<div><dt>${esc(t('plex.' + k))}</dt><dd>${esc(t(`plex.${k}_is`))}</dd></div>`).join('')}</dl>`;

  /** Opens the Plex window. */
  taste.plexWindow = () => {
    let which = 0; // the server that help is about
    const help = () => { const s = servers()[which] ?? {}; return `<h1 tabindex="-1">${esc(t('plex.what'))}</h1>${s.problem ? fix(s) : ''}${s.checked ? `<p class="meta">${esc(checked(s.checked))}</p>` : ''}<div class="acts">${s.problem === 'signin' ? button('connect', 'plex.reconnect', 'main') : button('now', 'plex.check', 'main')}${button('back', 'act.back', 'quiet')}</div>${status}`; };
    const start = () => {
      const p = P(), n = p.unmatched, again = p.problem === SIGNIN || servers().some(s => s.problem === 'signin'), about = [checked(p.checked), n ? taste.tn('plex.unknown', n) : ''].filter(Boolean).join(' ');
      const also = [taste.state.jellyfin.connected && t('jellyfin.title'), taste.state.scrob.connected && t('scrob.title')].filter(Boolean);
      return `<h1 tabindex="-1">${esc(t('plex.title'))}</h1>${taste.visit.earlierBox()}<p>${esc(t('plex.reads'))}</p>${also.length ? `<p class="meta">${esc(t('media.also', {names: taste.list(also)}))}</p>` : ''}${facts()}${p.connected ? `${list(true)}<p class="meta">${esc(about)}</p>` : ''}
        <div class="acts${p.connected ? '' : ' one'}">${p.connected && !again ? button('now', 'plex.check') : button('connect', again ? 'plex.reconnect' : 'plex.connect', 'main')}${p.connected ? button('disconnect', 'plex.disconnect', 'quiet') : ''}</div>
        <p class="meta">${button('jellyfin', 'plex.open_jellyfin', 'quiet')} ${button('scrob', 'plex.open_scrob', 'quiet')}</p>${status}`;
    };
    const s = steps({root: document.getElementById('win'), html: {start, help, earlier: taste.visit.earlierStep, ...linkSteps()},
      put: html => taste.window(`<div class="set">${html}</div>`, {label: t('plex.title'), onclick: e => s.press(e), onclose: () => s.end()}),
      act: {
        connect: alive => { connect(alive, {told: s.now() === 'setup'}); },
        back: () => home(), later: () => home(), look: () => s.go('earlier'),
        add: async alive => { const r = await taste.send({do: 'import-add'}); if (!alive()) return; if (r.ok) home(t('import.added')); else s.say(r.say, true); },
        help: (alive, b) => { which = +b.dataset.n; if (shut() && ['blocked', 'lost'].includes(servers()[which].problem)) connect(alive); else s.go('help'); },
        now: alive => { check(alive); },
        disconnect: async alive => { const r = await taste.send({do: 'plex-disconnect'}); if (!alive()) return; if (r.ok) home(t('plex.disconnected')); else s.say(r.say, true); },
        jellyfin: () => { s.end(); taste.jellyfinWindow(); }, scrob: () => { s.end(); taste.scrobWindow(); },
      }});
    /** The first step again, with an answer to what was pressed, or else what is wrong with Plex. */
    const home = (text = '') => { const p = !text && P().problem; s.go('start', p ? t(p) : text, !!p); };
    const fine = key => home(P().problem ? '' : t(key));
    const connect = (alive, o) => link((to, text) => to === 'done' ? fine('plex.connected') : to === 'start' ? s.go('start', text, true) : s.go(to, text), alive, o);
    /** Reads Plex now and waits a little for the outcome. */
    const check = async alive => {
      const was = {...P()}, done = () => P().checked !== was.checked || (P().problem && P().problem !== was.problem); s.say(t('plex.checking'));
      const r = await taste.send({do: 'plex-now'}); if (!alive()) return; if (!r.ok) return s.say(r.say, true);
      for (let i = 0; i < 10 && !done(); i++) { await nap(1500); if (!alive()) return; await look(); if (!alive()) return; }
      fine(done() ? 'plex.up_to_date' : 'plex.slow');
    };
    home(); if (P().code) connect(s.begin(), {resume: true}); else if (shut()) connect(s.begin());
  };
});
