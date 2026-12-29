'use strict';
// Pictures come many at a time, because every file of the page costs two of the calls HolyArrs allows in a minute.
// taste.picture gives an <img data-pic="size/file"> without src. Whatever is near the screen is asked for here, up to 24 in
// one file. A picture is kept by name as long as the page lives, so nothing is asked for twice.
taste.start(() => {
  const MANY = 24, LINES = 2, AGAIN = [5000, 30000]; // two lines at most: clicks need the others
  const kept = new Map(), tries = new Map(), asked = new Set(), near = new Set(); // kept: name -> data address, or '' when there is none
  let lines = 0, later = 0, ahead = []; // ahead: what will be needed next, see taste.picsAhead
  const open = () => [...document.querySelectorAll('img[data-pic]:not([src])')];
  /** The same picture in large: it does for the smaller one too. */
  const large = name => name.replace(/^w780/, 'w1280'), coming = name => asked.has(name) || asked.has(large(name));

  /** Shows a picture that is here already, or the plain placeholder when there is none. Says whether that settles it. */
  const settle = img => {
    const name = img.dataset.pic, data = kept.get(name) ?? (kept.get(large(name)) || undefined); if (data === undefined) return false;
    eye.unobserve(img); near.delete(img);
    if (data) { img.decoding = 'sync'; img.src = data; } else img.outerHTML = taste.noPicture(img.dataset.letter, img.className);
    return true;
  };
  /** How far a picture is from being seen, in pixels: 0 on the screen. */
  const away = img => { const r = img.getBoundingClientRect(); return r.width ? Math.max(0, -r.right, r.left - innerWidth) + Math.max(0, -r.bottom, r.top - innerHeight) : Infinity; };

  const ask = async (size, files) => {
    lines++; const names = files.map(f => `${size}/${f}`); for (const n of names) asked.add(n);
    const got = await taste.pics(size, files); lines--;
    files.forEach((f, i) => {
      const n = names[i], again = AGAIN[tries.get(n) ?? 0];
      if (f in got || !again) { kept.set(n, got[f] ?? ''); asked.delete(n); return; }
      tries.set(n, (tries.get(n) ?? 0) + 1); setTimeout(() => { asked.delete(n); soon(); }, again); // it couldn't be had just now
    });
    open().forEach(settle); go();
  };
  /** Gives pictures that couldn't be had another chance. */
  taste.picsAgain = () => { for (const [n, got] of kept) if (!got) kept.delete(n); tries.clear(); };
  /** Asks for what is needed, the nearest first. Room that is left in a file goes to the next ones of the same size. */
  const go = () => {
    while (lines < LINES) {
      const l = open().filter(i => !coming(i.dataset.pic)).map(i => [away(i), i]).filter(([d]) => d < Infinity).sort((a, b) => a[0] - b[0]), first = l.find(([, i]) => near.has(i))?.[1]; // what just came up is only near a moment later
      if (!first) { if (!lines && ahead.length && l[0]?.[0] !== 0) ask(ahead[0].split('/')[0], ahead.splice(0, MANY).map(n => n.split('/')[1])); return; }
      const [size] = first.dataset.pic.split('/'), files = new Set([first, ...l.map(([, i]) => i)].map(i => i.dataset.pic.split('/')).filter(([s]) => s === size).map(([, f]) => f));
      ask(size, [...files].slice(0, MANY));
    }
  };
  const soon = () => { later ||= setTimeout(() => { later = 0; go(); }, 40); };
  /** Says which pictures of one size will be needed next. They come in one file, once everything on the screen is there. */
  taste.picsAhead = names => { ahead = [...new Set(names)].filter(n => n && !kept.has(n) && !asked.has(n)); if (ahead.length) soon(); };

  // The root has to be named: in a frame of another origin, as HolyArrs gives us, a margin counts for nothing otherwise.
  const eye = new IntersectionObserver(l => { for (const e of l) if (e.isIntersecting) near.add(e.target); else near.delete(e.target); if (near.size) soon(); }, {root: document, rootMargin: '100% 0px'});
  const meet = e => { if (e.nodeType === 1) for (const i of [e, ...e.querySelectorAll('img[data-pic]')]) if (i.matches('img[data-pic]:not([src])') && !settle(i)) eye.observe(i); };
  new MutationObserver(l => { for (const m of l) { m.addedNodes.forEach(meet); m.removedNodes.forEach(e => { if (e.nodeType === 1) for (const i of [e, ...e.querySelectorAll('img[data-pic]')]) { eye.unobserve(i); near.delete(i); } }); } }).observe(document.body, {childList: true, subtree: true});
  meet(document.body);
});
