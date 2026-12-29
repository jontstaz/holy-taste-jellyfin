'use strict';
// Who is looking. HolyArrs doesn't tell its addons, so the page finds out by itself and says so with everything it sends.
// When HolyArrs tells one day, this file is the one to change. The page can remember nothing: it has no storage, and sometimes
// it opens itself anew. So the program hands a person over from the page before (internal/pages/who.go).
// Whenever it isn't clear who it is, the page asks: nobody may see or change someone else's page by mistake.
(() => {
  const {esc, t} = taste, gate = document.getElementById('gate'), bar = document.getElementById('who'), nap = ms => new Promise(r => setTimeout(r, ms));
  let named = false; // this person said themselves who they are, here or on the page before. The others are recognised each time.

  /** What the browser looks like, as far as it stays the same from one page to the next. */
  taste.looks = () => [navigator.language, Intl.DateTimeFormat().resolvedOptions().timeZone, ...[screen.width, screen.height].sort((a, b) => a - b), navigator.userAgent.replace(/[\d._]+/g, '')].join(' ').slice(0, 200);
  // The width of the window too, but not its height: on a phone that changes when the address bar comes and goes.
  const here = () => `${taste.looks()} ${innerWidth}`;
  /** What this page says right before it opens itself anew. The last word is how many pages the tab has been to: that tells two browsers apart that look the same. */
  taste.told = () => named ? `${here()} ${history.length}` : '';
  /** Whether a page that said this may have been the one before this. The new page is one more in the tab, up to 50. */
  const fits = ({looks}) => { const at = looks.lastIndexOf(' '), more = history.length - looks.slice(at + 1); return looks.slice(0, at) === here() && more >= 0 && more <= 2; };
  /** Tells the program about keys this page has no use for, all in one file. own: they were meant for this page, so nobody else may have them. Else the page they belong to waits to hear it. */
  const tell = (l, own) => { if (l.length) taste.send({do: 'state', who: l[0].who, taken: l.map(k => k.key).join(' '), open: own, quiet: true}); };

  /** Asks HolyArrs. When the addon has too many calls open, it is asked again up to three times. */
  const call = async (...a) => { for (let i = 0; ; i++) { const r = await taste.bridge(...a); if (i === 3 || r.status !== 429 || !/too many calls open/.test(r.body?.error)) return r; await nap(1000); } };
  /** Asks for a job that doesn't exist: the owner hears just that, anyone else is refused. It changes nothing. */
  const question = () => call('POST', '/api/v1/plugin-hooks/pages', {job: 'who-is-looking'}), owner = r => r.status === 404 && r.body?.error;
  /** The one person who is on all of these requests, or undefined. */
  const asker = asks => { const [one, ...more] = asks.map(a => (a.people ?? []).map(p => p.id)).reduce((a, b) => a.filter(id => b.includes(id))); return more.length ? undefined : one; };

  /** Finds out who it is. mine: the keys that may be this page's. Gives {who}, or the one key when it was that, {} when only
   *  the person can say it, and null when HolyArrs can't say anything right now. The order matters. only: it is the only other account. */
  const find = async (mine, again = false) => {
    /** HolyArrs' frame also says 403 without a word when its own call failed. That may be over in a moment. */
    const trouble = async r => r.status === 429 || again ? null : (await nap(1500), find(mine, true));
    let r = await question(); if (owner(r)) return {who: 'owner'}; if (r.status !== 403) return trouble(r);
    // Everyone may ask for their own requests. So when this gets through, the refusal was meant. 409: requests are switched off.
    r = await call('GET', '/api/v1/asks?mine=1'); if (r.status !== 200 && r.status !== 409) return trouble(r);
    const id = r.body?.asks?.length && asker(r.body.asks); if (id) return {who: 'p' + id};
    if (mine.length === 1) return mine[0];
    // Once more: a refusal can be a hiccup. With one other account nobody is asked, so there it takes three. Names from before aren't enough for that: somebody new may be missing.
    const [one, ...more] = taste.people, only = one && !one.old && !more.length;
    for (let i = 0; i < (only ? 2 : 1); i++) { r = await question(); if (owner(r)) return {who: 'owner'}; if (r.status !== 403) return trouble(r); }
    return only ? {who: 'p' + one.id, only} : {};
  };

  /** "Who are you?" Gives who it is once they tapped their name. text: why they are asked again. */
  const ask = text => new Promise(done => {
    const last = taste.last[taste.looks()], first = p => 'p' + p.id === last, l = [...taste.people].sort((a, b) => first(b) - first(a) || taste.compare(a.name, b.name));
    gate.innerHTML = l.length ? `<h1>${esc(t('who.title'))}</h1><p class="q">${esc(text || t('who.about'))}</p><ul class="names" role="list">${l.map(p => `<li><button type="button" data-who="p${p.id}"><bdi>${esc(p.name)}</bdi></button></li>`).join('')}</ul><p class="meta">${esc(t('who.missing'))}</p>`
      : `<h1>${esc(t('who.unknown'))}</h1><p class="q">${esc(t('who.no_names'))}</p><div class="acts one"><button type="button" class="btn main">${esc(t('say.retry'))}</button></div>`;
    taste.show('gate');
    gate.onclick = e => { const b = e.target.closest('button'); if (!b) return; if (!b.dataset.who) return taste.renew(); gate.onclick = null; b.setAttribute('aria-busy', 'true'); done(b.dataset.who); };
  });

  /** Finds out who is looking, asks if need be, and opens as that person: open(more) sends the first action. Gives the answer to it. */
  taste.meet = async open => {
    const as = async (who, key) => { taste.who = who; await taste.choose(taste.languageOf[who]); return open(named ? {looks: taste.looks(), taken: key} : {}); };
    const mine = taste.back.filter(fits); tell(taste.back.filter(k => !mine.includes(k)), false);
    let {who, key, only} = await find(mine) ?? {who: null}, why = '', r;
    if (!key) { // known without a key, or not at all. One of the same person was meant for this page: then the name stays at the top, and nothing moves
      const own = mine.filter(k => !who || k.who === who); tell(own, true); tell(mine.filter(k => !own.includes(k)), false); named = !!who && own.length > 0;
    }
    if (who === null) return {ok: false, say: t('app.trouble')};
    if (key) {
      named = true; r = await as(who, key);
      if (!r.ok && r.say === t('who.again')) { who = taste.who = ''; await taste.choose(); why = t('who.again'); }
    } else if (who) r = await as(who);
    if (!who) { who = await ask(why); named = true; r = await as(who); }
    if (r.ok && (named || only)) {
      const name = taste.people.find(p => 'p' + p.id === who)?.name ?? '';
      bar.innerHTML = `<b><bdi>${esc(name)}</bdi></b><button type="button">${esc(t('who.not_you'))}</button>`; bar.hidden = false;
      bar.lastChild.onclick = () => { named = false; taste.renew(); }; // so the next page doesn't go on as this person. It begins with the question for the owner
    }
    return r;
  };
})();
