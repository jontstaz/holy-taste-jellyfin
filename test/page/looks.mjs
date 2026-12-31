// What can go wrong with texts on the page, for the tests in the two pretend languages (tools/devhost/pretend.mjs).
/** Marks everything in a state that comes from outside, such as names, so that it can be told from texts. */
export const marked = s => { for (const x of Object.values(s.shows)) { x.name = `«${x.name}»`; if (x.overview) x.overview = `«${x.overview}»`; } for (const i of s.import?.items ?? []) i.name = `«${i.name}»`; for (const x of s.plex.servers ?? []) x.name = `«${x.name}»`; if (s.import) s.import.left = s.import.left.map(n => `«${n}»`); return s; };
/** Runs in the page. Gives a list of [what, where, text]: 'cut' a text that can't be read whole, 'covered' one with something over it, 'plain' one that is still English,
 *  'glued' one put together from several (whole sentences may follow each other), 'wide' when the page or the tabs scroll sideways. */
const look = () => {
  const out = [], place = e => { const p = e.closest('#win,#tabs,#toast,.view'), c = e.closest('[class]'); return `${p ? '#' + p.id : 'dialog'} ${e.localName}${c && c !== p ? '.' + c.className.trim().split(/\s+/).join('.') : ''}`; };
  const words = (text, e) => { // letters outside of brackets and of «names», and brackets inside or right beside brackets
    let deep = 0, data = 0, plain = '', before = null, last = '', piece = '', glued = false; // before: what stands between this piece and the one before
    const begin = now => { if (before !== null && !before.includes('·') && (now === 'text' || piece === 'text')) glued = true; piece = now; };
    for (const c of text.replace(/[\u202a-\u202e\u2066-\u2069]/g, '')) {
      if (c === '«') { if (deep < 1 && !data) begin('name'); data++; } else if (c === '»') { if (!--data && deep < 1) before = ''; } else if (data > 0) ;
      else if (c === '[') { if (deep++) glued = true; else begin('text'); } else if (c === ']') { if (!--deep) before = /[.!?]/.test(last) ? null : ''; }
      else if (deep < 1) { if (/\p{L}/u.test(c)) plain += c; if (before !== null) before += c; }
      last = c;
    }
    if (plain.length > 1) out.push(['plain', place(e), text]); if (glued) out.push(['glued', place(e), text]);
  };
  const free = '[data-lang],[data-h=speak],.code,.paste b,.nopic,script,style';
  for (const e of document.querySelectorAll('#page *,dialog[open] *')) {
    if (!e.checkVisibility({visibilityProperty: true}) || e.closest(free) || (document.querySelector('dialog[open]') && !e.closest('dialog'))) continue;
    for (const a of ['aria-label', 'title', 'placeholder']) if (e.getAttribute(a)) words(e.getAttribute(a), e);
    for (const n of e.childNodes) {
      if (n.nodeType !== 3 || !n.data.trim()) continue; words(n.data, e);
      if (/^\s*«[^«]*»\s*$/.test(n.data)) continue; // a long name may end in dots
      const range = document.createRange(); range.selectNodeContents(n); const r = range.getBoundingClientRect(); if (!r.width) continue;
      let scrolls = false, inside = false;
      for (let p = e; p && p !== document.body; p = p.parentElement) {
        const s = getComputedStyle(p), b = p.getBoundingClientRect(), x = !scrolls && s.overflowX !== 'visible' || p.localName === 'button', y = !scrolls && s.overflowY !== 'visible' || p.localName === 'button';
        if (s.clipPath !== 'none' && b.width <= 1) { inside = true; break; } // only for screen readers
        const lets = v => v === 'auto' || v === 'scroll'; if (lets(s.overflowX) || lets(s.overflowY)) { scrolls = true; if (p.localName !== 'button') continue; }
        if (x && (r.left < b.left - 1.5 || r.right > b.right + 1.5) || y && (r.top < b.top - 3 || r.bottom > b.bottom + 3)) { out.push(['cut', place(p), n.data]); inside = true; break; }
        if (p.localName === 'dialog') break;
      }
      const over = [r.left + 3, (r.left + r.right) / 2, r.right - 3].map(x => document.elementFromPoint(x, (r.top + r.bottom) / 2)).find(o => o && !o.contains(e) && !e.contains(o) && !o.closest('#toast,.foot')); // those two lie over the page on purpose
      if (!inside && over) out.push(['covered', place(e), `${n.data} by ${place(over)}`]);
      if (!inside && !scrolls && (r.left < -1 || r.right > innerWidth + 1)) out.push(['cut', place(e), n.data]);
    }
  }
  const tabs = document.getElementById('tabs'); if (tabs.scrollWidth > tabs.clientWidth + 1) out.push(['wide', '#tabs', `${tabs.scrollWidth} of ${tabs.clientWidth}`]);
  if (document.documentElement.scrollWidth > innerWidth) out.push(['wide', 'page', `${document.documentElement.scrollWidth} of ${innerWidth}`]);
  return [...new Map(out.map(o => [o.join('|'), o])).values()];
};
/** Looks at the page as it is now. */
export const looks = (p, frame) => p.ev(`(${look})()`, frame);
