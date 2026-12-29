// One person at the lab copy of HolyArrs, with a browser of their own: how they look at the page, press things and come back. Used by test/lab.mjs.
import {launch, nap} from '../page/browser.mjs'; import {texts} from '../../tools/devhost/fake.mjs'; import assert from 'node:assert/strict';
export const F = 'plugin-page-files';
const plain = x => x?.trim().replace(/\s+/g, ' '), LIST = `taste.tab()==='gate'&&!!document.querySelector('#gate [data-who]')`, IN = `!!taste.tab()&&taste.tab()!=='gate'&&!!taste.state`;
/** What HolyArrs calls a title of the addon: kind and number. */
export const at = id => id[0] === 'm' ? ['movie', id.slice(1)] : ['show', id];
const light = ([r, g, b]) => [r, g, b].map(v => (v /= 255) <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4).reduce((n, v, i) => n + v * [.2126, .7152, .0722][i], 0), contrast = (a, b) => { const [x, y] = [light(a), light(b)].sort((m, n) => n - m); return (x + .05) / (y + .05); };
/** Names and descriptions of titles that were on anyone's page: those are no texts of the addon. */
export const told = new Set(), tell = x => told.add(plain(x));

/** s: their session. name: as in HolyArrs. taps: whether they have to say who they are. lang: of their browser. room: waits until HolyArrs' limit leaves room. */
export async function visitor(s, {name, taps = false, lang = 'en', width = 1440, height = 950, dark = true, url, room}) {
  const br = await launch(), blank = await br.page('about:blank'), p = await br.page(s.base + '/readyz', {width, height, dark, cookie: s.cookie()}), own = {...texts(), ...texts(lang)};
  await p.send('Emulation.setDeviceMetricsOverride', {width, height, screenWidth: width, screenHeight: height + 60, deviceScaleFactor: 1, mobile: width < 600}); // a screen of their own, or the page takes all these browsers for the same one
  const v = {s, br, p, name, taps, lang, width, room, given: new Map(), odd: new Map(), untidy: new Map(), titles: new Set()};
  /** A text of the addon in their language, made without the page's help. */
  v.say = (key, args = {}) => own[key].replace(/\{(\w+)\}/g, (all, k) => k === 'app' ? own['app.name'] : args[k] ?? all);
  v.q = e => p.ev(e, F); v.until = (e, ms = 10000) => p.until(e, F, ms); v.click = async sel => { if (!sel.startsWith('#toast')) await room(); await p.click(sel, F); }; v.text = sel => v.q(`document.querySelector(${JSON.stringify(sel)})?.innerText.trim().replace(/\\s+/g,' ')??''`);
  v.photo = what => p.shot(`build/shots/lab/${name}-${lang}-${what}.jpg`); v.shot = async what => { await read(what); await v.photo(what); };
  v.state = async () => { const x = await v.q('taste.state'); for (const i of Object.values(x?.shows ?? {})) { v.titles.add(i.name); tell(i.name); tell(i.overview); } return x; };
  v.card = () => v.q('taste.state.day.cards[taste.state.day.cur]'); v.address = () => p.frames().filter(u => u.includes(F)).pop()?.split('/')[6]; v.names = () => v.q(`[...document.querySelectorAll('#gate [data-who]')].map(b=>b.textContent)`);
  /** The first pick that has no answer yet. When a question or something answered is up, it goes there. */
  v.pick = async () => { const n = await v.q(`(({cards,cur})=>cards.findIndex((c,i)=>c.kind==='pick'&&!taste.state.answers[c.id]?.answer&&(i>=cur||!cards.slice(cur).some(c=>c.kind==='pick'&&!taste.state.answers[c.id]?.answer))))(taste.state.day)`); assert.ok(n >= 0, 'no pick is left'); if (n !== await v.q('taste.state.day.cur')) { await v.q(`taste.send({do:'go',n:${n}}).then(()=>1)`); await nap(400); } return (await v.card()).id; };
  /** HolyArrs moves from page to page in a third of a second, and takes every click itself until then. */
  v.ready = async (tab = 'you') => { await v.until(`taste.tab()==='${tab}'&&(taste.tab()!=='you'||!!document.querySelector('#you .hero [data-a]'))&&!document.querySelector('.view[inert]')`, 15000); await nap(500); };
  /** Says who they are, when the page asks. first: their name has to be the first one, because they were here before. */
  v.tap = async first => { await v.until(LIST, 15000); await nap(400); const l = await v.names(); if (first) assert.equal(l[0], name, 'their own name is not the first one'); await v.click(`#gate [data-who="${v.who}"]`); await v.until(IN, 15000); return l; };
  /** Opens the page, up to where it knows who it is. Someone with a request of their own is recognised, whoever tapped their name before. */
  v.enter = async first => { await room(); await p.goto(url); await nap(300); await v.arrive(first); };
  v.arrive = async first => { await v.until(`(${LIST})||(${IN})`, 15000); const asked = await v.q(LIST); assert.ok(!asked || v.taps, 'they are asked who they are'); if (asked) return v.tap(first); assert.equal(await v.q('taste.who'), v.who); };
  v.open = async tab => { await v.enter(true); await v.ready(tab); };
  v.side = async side => { if (await v.q('taste.side') !== side) { await v.click(`#tabs [data-side=${side}]`); await v.until(`taste.state.side==='${side}'&&!document.querySelector('.view[inert]')`); await nap(450); } };
  v.tab = async tab => { await v.click(`[data-tab=${tab}]`); await v.ready(tab); };
  /** The tab with the list, and all of it: a long one is behind a button. */
  v.list = async () => { await v.tab('want'); if (await v.q(`document.querySelector('#want [data-w=all]')?.getAttribute('aria-expanded')==='false'`)) await v.click('#want [data-w=all]'); };
  /** Where the page is: side, tab, scroll, how far the rows are moved, and the titles in them. */
  v.place = () => v.q(`JSON.stringify([taste.side,taste.tab(),Math.round(scrollY),[...document.querySelectorAll('#you:not([hidden]) .rail')].map(r=>[Math.round(r.scrollLeft),...[...r.querySelectorAll('[data-show]')].map(b=>b.dataset.show)])])`);
  /** Presses buttons on the top card, one after the other, and waits until the title has that answer. */
  v.answer = async (id, a, ...press) => { await nap(500); for (const b of press) { await v.click(`#you .hero [data-a=${b}]`); await nap(b === 'seen' ? 450 : 0); } await v.until(`taste.state.answers['${id}']?.answer==='${a}'&&taste.state.day.cards[taste.state.day.cur]?.id!=='${id}'`); v.given.set(id, a); };
  /** What HolyArrs knows about a title in a language. */
  v.known = async (id, language = lang) => (await fetch(`${s.base}/api/v1/metadata/${at(id).join('/')}`, {headers: {Cookie: s.cookie(), 'X-HolyArrs-Language': language}})).json();
  /** Follows a link to a title's own page in HolyArrs, looks whether it is the right one, and goes back to the same place. The name there can be a picture. */
  v.trip = async (sel, id, tab, what) => {
    const was = await v.place(), old = v.address(), title = (await v.known(id)).name; await v.click(sel); await p.until(`location.pathname==='/title/${at(id).join('/')}'&&(h=>h&&(h.innerText.trim()||h.querySelector('img')?.alt))(document.querySelector('h1'))===${JSON.stringify(title)}`);
    await nap(1200); await v.photo(what); await room(); await p.back(); await nap(300); await v.arrive(true); await v.ready(tab); assert.notEqual(v.address(), old); assert.equal(await v.place(), was); };

  /** Reads every text that can be seen, and every label. Each has to be one of the addon's in their language, a number, or a name or description of a title or a person. And no button may be too small for its words, or the page too wide. */
  const one = `(?:${Object.entries(own).filter(([k]) => k !== 'show.same_name').map(([, x]) => x.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{(\w+)\}/g, (all, k) => k === 'app' ? own['app.name'] : '.+?')).join('|')})`, any = new RegExp(`^${one}(?: ${one})*$`, 's');
  const read = async view => {
    const [l, names, tight] = await v.q(`(()=>{const out=[],see=e=>e.checkVisibility({visibilityProperty:true});for(const e of document.querySelectorAll('#page *,dialog[open] *')){if(!see(e)||e.closest('[data-lang],[data-h=speak],.nopic,.code,script,style,[data-who]'))continue;for(const a of ['aria-label','title','placeholder'])if(e.getAttribute(a))out.push(e.getAttribute(a));if(e.localName!=='textarea')for(const n of e.childNodes)if(n.nodeType===3&&n.data.trim())out.push(n.data)}return [[...new Set(out)],[...document.querySelectorAll('bdi')].map(e=>e.textContent).concat(Object.values(taste.state?.shows??{}).flatMap(x=>[x.name,x.overview])),[...document.querySelectorAll('.btn,#tabs button,.because>span,.chips button')].filter(e=>see(e)&&(e.scrollWidth>e.clientWidth+1||e.scrollHeight>e.clientHeight+1&&!e.closest('#tabs'))).map(e=>e.innerText).concat(document.documentElement.scrollWidth>innerWidth?['the page scrolls sideways']:[])]})()`);
    for (const x of names) tell(x); for (const x of tight) v.untidy.set(x, view);
    for (const text of l) { const whole = plain(text.replace(/[\u2066-\u2069]/g, '')); for (const x of whole.split('·').map(plain)) { const y = x.replace(/ (\d+|\(\d+\))$/, ''); if (/\p{L}/u.test(x) && !any.test(x) && !any.test(y)) v.odd.set(whole, [view, x, y]); } }
  };
  /** Texts that were none of the addon's in this language. */
  v.strange = () => { assert.equal(any.test('Nobody wrote this'), false); return [...v.odd].filter(([whole, [, x, y]]) => ![whole, x, y].some(t => told.has(t))); };

  /** Where something is on the screen: left, top, width, height. */
  v.box = async sel => { const b = await v.q(`(()=>{const e=document.querySelector(${JSON.stringify(sel)});e.scrollIntoView({block:'nearest',inline:'nearest'});const r=e.getBoundingClientRect();return [r.left,r.top,r.width,r.height]})()`), [x, y] = await p.ev(`(()=>{const r=document.querySelector('iframe.shown').getBoundingClientRect();return [r.left,r.top]})()`); return [b[0] + x, b[1] + y, b[2], b[3]]; };
  /** The colours really painted on a button, from a screenshot: its background, and how much its words stand out from that (1 to 21). Styles alone don't tell, HolyArrs adds its own. */
  const paint = async sel => {
    const [x, y, w, h] = await v.box(sel), {data} = await p.send('Page.captureScreenshot', {format: 'png', clip: {x, y, width: w, height: h, scale: 1}});
    const dots = await blank.ev(`(async()=>{const i=new Image();i.src='data:image/png;base64,${data}';await i.decode();const c=new OffscreenCanvas(i.width,i.height).getContext('2d'),m=i.height>>1;c.drawImage(i,0,0);const d=c.getImageData(0,m-6,i.width,12).data,l=[];for(let n=0;n<d.length;n+=4)if((n/4%i.width)>=8&&(n/4%i.width)<i.width-8)l.push([d[n],d[n+1],d[n+2]]);return l})()`);
    return {back: dots[0], words: Math.max(...dots.map(d => contrast(d, dots[0])))};
  };
  /** A chosen button has to stand out from one that isn't, and both have to be readable. */
  v.stands = async (what, chosen, other) => { const a = await paint(chosen), b = await paint(other), c = contrast(a.back, b.back); assert.ok(c >= 3, `${what} looks like the others: ${a.back} and ${b.back}`); assert.ok(Math.min(a.words, b.words) >= 4.5, `${what}: words hard to read, ${a.words.toFixed(1)} and ${b.words.toFixed(1)}`); };
  v.wear = async mode => { await p.send('Emulation.setEmulatedMedia', {features: [{name: 'prefers-color-scheme', value: mode}]}); await v.until(`document.documentElement.dataset.haMode==='${mode}'`); };

  if (lang !== 'en') { // HolyArrs asks a browser in another language whether to use it too. Someone who reads it says yes
    await p.send('Emulation.setUserAgentOverride', {userAgent: await p.ev('navigator.userAgent'), acceptLanguage: `${lang},en;q=0.5`}); await p.goto(s.base); const yes = `[...document.querySelectorAll('button')].find(b=>/^Switch to /.test(b.innerText.trim()))`;
    await p.until(`!!${yes}`, '', 3000).catch(() => {}); // a new account has the language of its browser already. The question still moves when it comes up
    for (let n = 0; n < 8 && await p.ev(`!!${yes}`); n++) { await nap(500); await p.ev(`${yes}?.setAttribute('id','yes')`); if (await p.ev(`!!document.getElementById('yes')`)) await p.click('#yes'); await nap(1000); }
    assert.deepEqual(await p.ev(`[!!${yes},document.documentElement.lang]`), [false, lang], 'HolyArrs is not in that language');
  }
  v.end = async () => { for (const x of [p, blank]) x.close(); await br.close(); };
  return v;
}
