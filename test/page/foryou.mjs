// For you: the top card, the small pictures, the rows, "Show new picks", and the empty, building and all-done states.
import {fake, example} from '../../tools/devhost/fake.mjs'; import {launch, nap, wait} from './browser.mjs'; import assert from 'node:assert/strict';
const F = 'plugin-page-files', br = await launch(); let bad = 0;
const test = async (name, f) => { try { await f(); console.log('ok  ', name); } catch (e) { bad++; console.log('FAIL', name, '\n    ', e.message); } };
const LOCK = 400, hosts = [], pages = [];
/** Opens the page in its own tab. HolyArrs' real page tells phones its width, the pretend one doesn't, so phones are plain narrow windows here. */
const open = async (o = {}, {width = 1440, height = 950, dark = true} = {}) => {
  const h = await fake(o), p = await br.page(h.url + (o.theme ? '?theme=' + o.theme : ''), {width: 1440, height, dark}), until = p.until; hosts.push(h); pages.push(p);
  /** Changes the width and waits until the page has been drawn with it. */
  p.wide = async w => { await p.send('Emulation.setDeviceMetricsOverride', {width: w, height, deviceScaleFactor: 1, mobile: false}); if (p.ready) { await p.until(`innerWidth===${w}`, F); await p.ev('new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(()=>setTimeout(r))))', F); } }; p.until = (x, where, ms = 3000) => until(x, where, ms);
  await p.wide(width); await p.send('Emulation.setFocusEmulationEnabled', {enabled: true}); await p.until('taste.tab()==="you"&&document.querySelector(".hero h1")', F, 15000); p.ready = true; await nap(LOCK); return [h, p]; };
const BAR = 48; // what the pretend HolyArrs has above the page
/** For you on a phone where the page is of just this size. Without who the person has to tap their name, and it stands at the top from then on. */
const named = async ({language, who, width, height}) => {
  height += BAR; const h = await fake({language, who, people: [{id: 2, name: 'Maximiliane'}, {id: 3, name: 'Ada'}]}), p = await br.page('about:blank', {width, height}); hosts.push(h); pages.push(p); await p.send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: false}); await p.send('Emulation.setUserAgentOverride', {userAgent: 'test', acceptLanguage: language}); await p.goto(h.url);
  if (!who) { await p.until('!!document.querySelector("#gate [data-who]")', F, 15000); await p.click('#gate [data-who=p2]', F); } await p.until('taste.tab()==="you"&&!!document.querySelector(".hero h1")', F, 15000); await nap(LOCK); return [h, p]; };
const sent = (h, d) => h.actions.filter(a => a.do === d);
const acts = p => p.ev('[...document.querySelectorAll(".hero .acts [data-a]")].map(e=>e.dataset.a).join(" ")', F);
const go = (p, n) => p.ev(`taste.send({do:'go',n:${n}}).then(()=>new Promise(r=>setTimeout(r,${LOCK})))`, F);
/** Where everything is on the page: posters, card, height, scroll, and each row's own scroll. */
const places = p => p.ev(`JSON.stringify({all:[...document.querySelectorAll('.hero,#you h2,#you .pc,#you .pc h3')].map(e=>{const r=e.getBoundingClientRect();return [r.left+scrollX,r.top+scrollY,r.width,r.height].map(Math.round)}),tall:document.documentElement.scrollHeight,at:scrollY,rails:[...document.querySelectorAll('#you .rail')].map(e=>e.scrollLeft)})`, F);
const still = async (p, was, what) => { await nap(60); assert.equal(await places(p), was, 'moved after: ' + what); };
/** What is wrong with how the page looks now: text out of a button, things over each other, sideways scrolling. */
const ugly = p => p.ev(`(()=>{const out=[],box=e=>e.getBoundingClientRect(),hit=(a,b)=>a.left<b.right-1&&b.left<a.right-1&&a.top<b.bottom-1&&b.top<a.bottom-1,seen=q=>[...document.querySelectorAll(q)].filter(e=>box(e).width);
  if(document.documentElement.scrollWidth>innerWidth)out.push('the page scrolls sideways');
  for(const e of seen('.hero .btn,#win .btn,#toast button'))if(e.scrollWidth>e.clientWidth+1||e.scrollHeight>e.clientHeight+1)out.push('text spills out of: '+e.textContent);
  const h=box(document.querySelector('.hero')),own=seen('.hero .body>*,.hero .btn,.hero .because>span,.hero .up button');
  for(const e of own){const r=box(e);if(r.top<h.top-1||r.bottom>h.bottom+1||r.left<h.left-1||r.right>h.right+1)out.push('cut off by the card: '+(e.textContent||e.title).slice(0,40))}
  for(const e of seen('.hero .ov')){const n=box(e).height/parseFloat(getComputedStyle(e).lineHeight);if(Math.abs(n-Math.round(n))>.05)out.push('a line of the description is cut through')}
  for(const e of seen('.hero .up button,.hero .fresh'))for(const o of seen('.hero .body>:not(.acts),.hero .acts .btn,.hero .fresh'))if(e!==o){const g=document.createRange();g.selectNodeContents(o);const r=g.getBoundingClientRect();if(hit(box(e),{left:r.left,right:r.right,top:r.top-6,bottom:r.bottom+6}))out.push('over each other: '+(e.title||e.textContent)+' and '+o.textContent.slice(0,40))}
  for(const e of seen('#toast'))for(const o of seen('.hero button'))if(hit(box(e),box(o)))out.push('the message covers: '+(o.textContent||o.title));
  return out.join('; ')})()`, F);
const LONG = 'The Extraordinary and Entirely True Adventures of the Lighthouse Keepers of Nova Scotia';

// The groups don't touch each other, so six of them run at a time.
const groups = [];
for (const [name, size] of [['desktop', {width: 1440, height: 950}], ['phone', {width: 390, height: 844}]]) for (const theme of ['dark', 'light']) groups.push(async () => {
  const at = `${name}, ${theme}: `, [h, p] = await open({theme}, {...size, dark: theme === 'dark'}), shot = s => p.shot(`build/shots/foryou-${name}-${theme}${s}.jpg`);
  await test(at + 'fixed height, light text on dark', async () => {
    assert.equal(await p.ev('document.querySelector(".hero").offsetHeight', F), name === 'phone' ? 640 : 486);
    assert.ok(await p.ev('getComputedStyle(document.querySelector(".hero h1")).color.match(/\\d+/g).slice(0,3).every(n=>n>200)', F), 'the name is not light');
    assert.equal(await p.ev('getComputedStyle(document.querySelector(".hero .up")).display', F), name === 'phone' ? 'none' : 'flex'); assert.equal(await ugly(p), ''); await shot(''); });
  await test(at + 'nothing moves, whatever is pressed', async () => {
    await p.ev('document.querySelectorAll("#you .rail").forEach((e,i)=>e.scrollLeft=[120,60,0][i])', F);
    const was = await places(p), row = h.state.day.rows[0].items[2].id;
    await p.click('.hero [data-a=want]', F); await p.until('taste.state.want.length===1&&!document.querySelector("#toast").hidden', F); await still(p, was, 'Want to watch'); assert.equal(await ugly(p), ''); await shot('-message');
    await p.click('#toast button', F); await p.until('taste.state.want.length===0', F); await still(p, was, 'Undo'); await nap(LOCK);
    await p.click('.hero [data-a=skip]', F); await p.until('taste.state.day.cur===1', F); await still(p, was, 'Skip'); await nap(LOCK);
    await p.click('.hero [data-a=seen]', F); await still(p, was, 'Seen it'); assert.equal(await ugly(p), ''); await nap(LOCK); await p.click('.hero [data-a=loved]', F); await p.until('taste.state.day.cur===2', F); await still(p, was, 'Loved it');
    assert.equal(await ugly(p), ''); await shot('-what');
    if (name === 'desktop') { await p.click('.hero [data-go="0"]', F); await p.until('taste.state.day.cur===0', F); await still(p, was, 'a small picture'); }
    await p.ev(`document.querySelector('[data-show="${row}"]').click()`, F); await nap(80); assert.equal(await p.ev('document.querySelector("#win").open', F), true); await shot('-window');
    await p.click('#win [data-a=not_for_me]', F); await p.until(`taste.state.answers[${JSON.stringify(row)}]`, F); await still(p, was, 'an answer in the window');
    assert.deepEqual(await p.ev(`(e=>[e.classList.contains('off'),e.querySelector('small').textContent])(document.querySelector('[data-show="${row}"]'))`, F), [true, 'Not for you']);
    h.state.day.fresh = true; await p.ev("taste.send({do:'state'})", F); await still(p, was, 'the offer of new picks'); assert.equal(await p.ev('document.querySelector(".hero .fresh").hidden', F), false); assert.equal(await ugly(p), ''); await shot('-fresh');
    await go(p, h.state.day.cards.length); await still(p, was, 'the last card'); await p.ev("taste.say('')", F); assert.equal(await ugly(p), ''); await shot('-done-fresh');
    h.state.day.fresh = false; await p.ev("taste.send({do:'state'})", F); await still(p, was, 'taking the offer away'); assert.match(await p.ev('document.querySelector(".hero").innerText', F), /That's all for now/); await shot('-done');
  });
  await test(at + 'no page errors', async () => assert.deepEqual(p.errors, []));
});

groups.push(async () => {
const [h, p] = await open();
await test('each kind of card has its own buttons, in order', async () => {
  assert.equal(await acts(p), 'want seen not_for_me skip'); await go(p, 2); assert.equal(await acts(p), 'dropped seen still skip'); await go(p, 4); assert.equal(await acts(p), 'disliked liked loved skip');
  await go(p, 2); await p.click('.hero [data-a=seen]', F); assert.equal(await acts(p), 'disliked liked loved back'); await nap(LOCK); await p.click('.hero [data-a=back]', F); assert.equal(await acts(p), 'dropped seen still skip'); await go(p, 0); });
await test('a double click answers nothing it should not', async () => {
  await p.click('.hero [data-a=seen]', F, 2); await nap(150); assert.equal(sent(h, 'answer').length, 0); assert.equal(await acts(p), 'disliked liked loved back');
  await nap(LOCK); await p.click('.hero [data-a=liked]', F, 2); await wait('the answer', () => sent(h, 'answer').length); await nap(200); assert.deepEqual(sent(h, 'answer').map(a => a.answer), ['liked']); await nap(LOCK);
  await p.click('.hero [data-a=skip]', F, 2); await wait('it is passed', () => sent(h, 'skip').length); await nap(200); assert.equal(sent(h, 'skip').length, 1); });
await test('answered cards get a tick, and the current one is outlined', async () => {
  assert.deepEqual(await p.ev('[...document.querySelectorAll(".up button")].map(e=>[e.className,!!e.querySelector("svg"),e.getAttribute("aria-current")])', F), [['did', true, null], ['', false, null], ['now', false, 'true'], ['', false, null], ['', false, null]]);
  assert.match(await p.ev('document.querySelector(".up button").getAttribute("aria-label")', F), /answered/); });
await test('pressing a given answer again takes it back', async () => {
  const id = h.state.day.cards[3].id; await p.ev(`taste.send({do:'answer',id:${JSON.stringify(id)},answer:'want'})`, F); await go(p, 3); await p.click('.hero [data-a=want]', F); await p.until('taste.state.want.length===0', F); assert.equal(sent(h, 'clear').length, 1); assert.match(await p.ev('document.querySelector("#toast").textContent', F), /off your list/); });
await test('a poster shows its own reason, and rows keep their scroll over a tab change', async () => {
  await p.wide(900); await p.ev('document.querySelector("#you .rail").scrollLeft=150', F); await nap(50); await p.click('[data-tab=want]', F); await p.click('[data-tab=you]', F); assert.equal(await p.ev('document.querySelector("#you .rail").scrollLeft', F), 150);
  await p.ev('document.querySelectorAll("#you .row")[2].querySelector(".pc").click()', F); assert.match(await p.ev('document.querySelector("#win").textContent', F), /couldn't stop watching/); await p.key('Escape'); await nap(60); await p.wide(1440); });
await test('by keyboard only, with the focus where it was', async () => {
  await go(p, 5); await p.ev('document.querySelector("#tabs button:last-child").focus();scrollTo(0,0)', F); await p.key('Tab'); await p.key('Tab'); assert.equal(await p.ev('document.activeElement.dataset.a', F), 'want'); // the way to HolyArrs comes first
  await p.key('Enter'); await p.until('taste.state.day.cur===6', F); await nap(LOCK); assert.equal(await p.ev('document.activeElement.closest(".hero")&&document.activeElement.dataset.a', F), 'want');
  const before = sent(h, 'answer').length; await p.send('Input.dispatchKeyEvent', {type: 'keyDown', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, text: '\r', autoRepeat: true}); await nap(150); assert.equal(sent(h, 'answer').length, before, 'a held key answered the next card');
  for (let i = 0; i < 12 && !await p.ev('!!document.activeElement.dataset.show', F); i++) await p.key('Tab');
  const on = await p.ev('document.activeElement.dataset.show', F); assert.ok(on); await p.key('Enter'); await nap(80); assert.equal(await p.ev('document.querySelector("#win").open', F), true); await p.key('Escape'); await nap(80); assert.equal(await p.ev('document.activeElement.dataset.show', F), on); });
await test('the focus stays in the card when the queue runs out', async () => { await go(p, 7); await p.ev('document.querySelector(".hero [data-a=skip]").focus()', F); h.state.day.skipped = h.state.day.cards.map(c => c.id); await p.key('Enter'); await p.until('taste.state.day.cur===8', F); assert.ok(await p.ev('!!document.activeElement.closest(".hero")', F)); });
await test('new picks come only when asked for', async () => {
  const before = await p.ev('document.querySelector("#you .rows").textContent', F), rows = structuredClone(h.state.day.rows).reverse(); h.state.day.fresh = true; await p.ev("taste.send({do:'state'})", F); await nap(LOCK);
  assert.equal(await p.ev('document.querySelector("#you .rows").textContent', F), before); h.state.day = {...example().day, rows}; h.state.day.fresh = true;
  await p.click('.hero .fresh', F); await p.until(`document.querySelector('#you h2').textContent===taste.t(${JSON.stringify(rows[0].key)})`, F); assert.equal(sent(h, 'new-picks').length, 1); assert.equal(await p.ev('document.querySelector(".hero .fresh").hidden', F), true); });
await test('no page errors', async () => assert.deepEqual(p.errors, []));
});

groups.push(() => test('odd names, no pictures, no description: plain text, nothing cut off at any width', async () => {
  const state = example(), c = state.day.cards[0], s = state.shows[c.id], odd = '<b>Zoë & "Łódź"</b>'; Object.assign(s, {name: odd, poster: '', backdrop: '', overview: ''}); state.day.rows[0].title = '<i>Odd</i> & "row"'; state.day.rows[0].items[0].id = c.id;
  const [h, p] = await open({state}); assert.equal(await p.ev('document.querySelector(".hero h1").textContent', F), odd); assert.equal(await p.ev('document.querySelector("#you .pc h3").textContent', F), odd); assert.equal(await p.ev('document.querySelector("#you h2").textContent', F), state.day.rows[0].title);
  assert.equal(await p.ev('document.querySelectorAll("#you b,#you i,#you img[src=\\"\\"]").length', F), 0); assert.ok(await p.ev('!!document.querySelector(".hero .bg.nopic")&&!!document.querySelector("#you .pc .nopic")', F)); await p.shot('build/shots/foryou-odd.jpg');
  s.name = LONG; s.overview = 'A long story about very many things. '.repeat(26); s.year = 2020; c.because = state.day.cards[3].because; for (const id of c.because) h.state.shows[id].name = 'Agatha Christie\'s Little Murders'; h.state.day.fresh = true; await p.ev("taste.send({do:'state'})", F);
  for (const width of [1440, 1228, 1211, 1210, 1000, 821, 820, 390, 360]) { await p.wide(width); await nap(120); assert.equal(await ugly(p), '', width + ' wide'); assert.ok(await p.ev('document.querySelector(".hero .ov").offsetHeight', F) > 20, 'some of the description stays'); assert.equal(await p.ev('document.querySelectorAll(".hero .because>span:not([hidden])").length', F), 3, 'every reason stays'); if ([1228, 1000, 390].includes(width)) await p.shot(`build/shots/foryou-long-${width}.jpg`); }
  assert.deepEqual(p.errors, []); }));
groups.push(() => test('a slow program: one press, one answer', async () => { const [h, p] = await open({slow: 250}); await p.click('.hero [data-a=want]', F); await p.click('.hero [data-a=want]', F); await p.click('.hero [data-a=skip]', F); await wait('the answer', () => h.actions.length); await nap(400); assert.deepEqual(h.actions.map(a => a.do), ['answer']); }));
groups.push(() => test('when an answer could not be saved, it says so and the card stays', async () => { const [, p] = await open({on: {answer: () => ({ok: false, say: 'Nope'})}}); const n = await p.ev('document.querySelector(".hero h1").textContent', F); await p.click('.hero [data-a=want]', F); await p.until('document.querySelector("#toast").textContent==="Nope"', F); assert.equal(await p.ev('document.querySelector(".hero h1").textContent', F), n); }));
groups.push(() => test('while the first picks are made it waits, then shows them by itself', async () => {
  const state = example(), day = state.day; state.building = true; state.day = {...day, cards: [], rows: []}; const [h, p] = await open({state}); assert.match(await p.ev('document.querySelector(".hero").innerText', F), /looking for shows/); assert.equal(await p.ev('document.querySelector(".hero").offsetHeight', F), 486); await p.shot('build/shots/foryou-building.jpg');
  h.state.building = false; h.state.day = day; await p.until('document.querySelectorAll("#you .row").length===3', F, 4000); assert.equal(await acts(p), 'want seen not_for_me skip'); }));
groups.push(() => test('yesterday\'s picks stay while new ones are made, also behind an open window', async () => {
  const state = example(); state.building = true; const [h, p] = await open({state}), id = state.day.rows[0].items[0].id; assert.equal(await p.ev('document.querySelectorAll("#you .row").length', F), 3); await p.ev('document.querySelector("#you .pc").click()', F);
  h.state.day = {...state.day, rows: state.day.rows.slice(1)}; h.state.building = false; await nap(2300); assert.equal(await p.ev('document.querySelectorAll("#you .row").length', F), 3); await p.click('#win [data-a=want]', F); await p.until('document.querySelectorAll("#you .row").length===2', F); assert.equal(sent(h, 'answer')[0].id, id); }));
groups.push(() => test('nothing to show: says so, with a way on', async () => { const state = example(); state.day = {...state.day, cards: [], rows: []}; state.answers = Object.fromEntries(Object.entries(state.answers).slice(0, 2)); const [, p] = await open({state}); assert.match(await p.ev('document.querySelector(".hero").innerText', F), /No picks yet[^]*Rate a few/); await p.shot('build/shots/foryou-empty.jpg'); await p.click('.hero .btn', F); await p.until('taste.tab()==="mine"', F); }));
const SAY = 'When a young woman from a small town moves to the city she finds out that nothing there is what it seems. With the help of an old friend she looks for the people behind it, and has to decide whom she can trust before it is too late for everyone she loves. '.repeat(2);
groups.push(() => test('text twice as large: every button of every card can be seen whole', async () => {
  const state = example(); state.shows[state.day.cards[1].id].name = 'Person of Interest and Others'; state.shows[state.day.cards[3].id].overview = SAY; for (const [i, n] of ['Chuck', 'Homeland', "Tom Clancy's Jack Ryan"].entries()) state.shows[state.day.cards[3].because[i]].name = n; const [h, p] = await open({state});
  // What a browser does that enlarges text only: every size is doubled, also of what comes later.
  await p.ev(`(()=>{let on=false;const run=()=>{if(on)return;on=true;const l=[...document.querySelectorAll('body,body *')];for(const e of l)e.style.removeProperty('font-size');const f=l.map(e=>parseFloat(getComputedStyle(e).fontSize)*2);l.forEach((e,i)=>e.style.setProperty('font-size',f[i]+'px','important'));on=false};new MutationObserver(run).observe(document.body,{childList:true,subtree:true});run()})()`, F);
  for (const w of [1366, 1068, 390, 360, 320]) for (let n = 0; n < 5; n++) { await p.wide(w + 1); await p.ev(`taste.send({do:'go',n:${n}})`, F); await nap(30); await p.wide(w); await nap(60); // the card fits its text again when its width changes, as a page that opens with large text does
    assert.deepEqual(await p.ev(`(()=>{const h=document.querySelector('.hero').getBoundingClientRect(),out=[],box=e=>e.getBoundingClientRect(),words=e=>{const g=document.createRange();g.selectNodeContents(e);return g.getBoundingClientRect()};for(const b of document.querySelectorAll('.hero .acts .btn')){const r=box(b),y=box(document.querySelector('.hero .body')),t=words(b);if(r.bottom>Math.min(h.bottom,y.bottom)+1||r.top<y.top)out.push('cut: '+b.textContent);if(innerWidth>=360&&t.width>r.width+1)out.push('too wide: '+b.textContent)}
      if(box(document.querySelector('.hero h1')).top+parseFloat(getComputedStyle(document.querySelector('.hero h1')).paddingTop)<box(document.querySelector('.hero .body')).top-12)out.push('the name is cut'); // its line has that much air on top
      const l=[...document.querySelectorAll('.hero .because>span')];l.forEach((e,i)=>{const n=l[i+1];if(n&&box(n).top<words(e).bottom&&box(n).left<words(e).right&&box(n).bottom>words(e).top&&box(n).right>words(e).left)out.push('over each other: '+e.textContent)});return out})()`, F), [], `${w} wide, card ${n}`); }
  await p.wide(1068); await nap(100); await p.shot('build/shots/foryou-text200.jpg'); }));
groups.push(() => test('the description can be read on a white picture, at every width', async () => {
  const state = example(); state.shows[state.day.cards[0].id].overview = SAY; const [, p] = await open({state}); await p.until(`!!document.querySelector('.hero .bg[src]')`, F); await nap(LOCK);
  for (const w of [1440, 1228, 1210, 1154, 1068, 1000, 830]) { await p.wide(w); await nap(80); const lines = await p.ev(`(()=>{const g=document.createRange(),e=document.querySelector('.hero .ov'),b=e.getBoundingClientRect();g.selectNodeContents(e);return [...g.getClientRects()].filter(r=>r.bottom<=b.bottom+1).map(r=>[r.left,r.top,r.width,r.height])})()`, F);
    await p.ev(`document.querySelector('.hero .ov').style.color='transparent'`, F); const {data} = await p.send('Page.captureScreenshot', {format: 'png'}); await p.ev(`document.querySelector('.hero .ov').style.color=''`, F); // the white picture's 48 px bar on top is the pretend HolyArrs' own
    const worst = await p.ev(`(async()=>{const i=new Image();i.src='data:image/png;base64,${data}';await i.decode();const c=document.createElement('canvas'),x=c.getContext('2d',{willReadFrequently:true});c.width=i.width;c.height=i.height;x.drawImage(i,0,0);const L=l=>{const [r,g,b]=l.map(v=>(v/=255)<=.04045?v/12.92:((v+.055)/1.055)**2.4);return .2126*r+.7152*g+.0722*b},T=L([245,245,247]);let m=99;for(const [l,t,w,h] of ${JSON.stringify(lines)}){const d=x.getImageData(l,t+48,w,h).data;for(let k=0;k<d.length;k+=44)m=Math.min(m,(T+.05)/(L([d[k],d[k+1],d[k+2]])+.05))}return m})()`, F);
    assert.ok(lines.length > 1 && worst >= 4.5, `${w} wide: ${worst.toFixed(2)}`); if (w === 1068) await p.shot('build/shots/foryou-white.jpg'); } }));
groups.push(() => test('when nothing is left, tomorrow is only promised on the day itself', async () => {
  const state = example(), [h, p] = await open({state}), says = async (date, building = false) => { Object.assign(h.state, {building}); h.state.day = {...h.state.day, rows: [], cur: h.state.day.cards.length, date}; await p.ev("taste.send({do:'state'})", F); return p.ev('document.querySelector(".hero").innerText', F); }, today = state.today;
  for (const date of [undefined, '', today]) assert.match(await says(date), /That's all for now[^]*New picks come tomorrow/, String(date));
  const old = await says('2026-01-31'); assert.doesNotMatch(old, /tomorrow/); assert.match(old, /Rate a few more shows/); await p.shot('build/shots/foryou-used-up.jpg'); assert.match(await says('2026-01-31', true), /looking for shows/); await says('2026-01-31'); await nap(LOCK); await p.click('.hero .btn', F); await p.until('taste.tab()==="mine"', F); }));
groups.push(() => test('two shows of the same name are told apart by their year', async () => {
  const state = example(), [a, b, c] = state.day.rows[0].items.map(i => state.shows[i.id]), known = state.shows[state.mine[0]]; Object.assign(a, {name: 'The Equalizer', year: 1985}); Object.assign(b, {name: 'The Equalizer', year: 2021}); Object.assign(c, {name: known.name, year: 2026}); const [h, p] = await open({state});
  const names = () => p.ev(`[...document.querySelectorAll('#you .row:first-child .pc h3')].map(e=>e.textContent)`, F), was = await names(); assert.deepEqual(was.slice(0, 3), ['The Equalizer (1985)', 'The Equalizer (2021)', `${known.name} (2026)`]); assert.equal(was[3], h.state.shows[state.day.rows[0].items[3].id].name);
  h.state.shows['1'] = {...a, id: '1', name: was[3]}; await p.ev("taste.send({do:'state'})", F); assert.deepEqual(await names(), was, 'a name changed during the day'); }));
groups.push(() => test('no picks although much is rated: HolyArrs is the reason, and they come by themselves', async () => {
  const state = example(), day = state.day; state.day = {...day, cards: [], rows: []}; const [h, p] = await open({state}); assert.match(await p.ev('document.querySelector(".hero").innerText', F), /HolyArrs can't look up shows right now/); assert.doesNotMatch(await p.ev('document.querySelector(".hero").innerText', F), /Rate a few/); await p.shot('build/shots/foryou-away.jpg');
  await p.ev(`(s=>{window.setTimeout=(f,ms,...a)=>s(f,ms>=9000?ms/60:ms,...a)})(window.setTimeout)`, F); await p.ev(`taste.send({do:'state'})`, F); h.state.day = day; await p.until('document.querySelectorAll("#you .row").length===3', F); }));

// HolyArrs' bar at the bottom of a phone takes 65 pixels from the page (its app.css), so 844 and 640 leave this much. Someone who tapped their name has it above the tabs.
groups.push(() => test('on a phone the whole card can be seen, also with a name above it', async () => {
  for (const [width, height] of [[390, 779], [360, 575]]) for (const language of ['en', 'pl']) for (const who of ['', 'owner']) {
    const [, p] = await named({language, who, width, height}), what = `${width}x${height}, ${language}, ${who || 'with a name'}`, high = 'document.querySelector(".hero").offsetHeight', was = await p.ev(high, F); assert.equal(await p.ev('!document.querySelector("#who").hidden', F), !who);
    for (let n = 0; n < 5; n++) { await go(p, n); assert.deepEqual(await p.ev(`(()=>{const hero=document.querySelector('.hero').getBoundingClientRect(),out=[];if(hero.bottom>innerHeight)out.push('the card ends at '+hero.bottom+' of '+innerHeight);for(const e of document.querySelectorAll('.hero h1,.hero .acts button')){const r=e.getBoundingClientRect();if(r.bottom>innerHeight||r.top<hero.top||r.bottom>hero.bottom+1)out.push(e.textContent+' '+Math.round(r.top)+' to '+Math.round(r.bottom))}return out})()`, F), [], `${what}, card ${n + 1}`); assert.equal(await ugly(p), '', what); }
    assert.equal(await p.ev(high, F), was, 'the card changed its height'); if (language === 'pl' || !who) await p.shot(`build/shots/foryou-fits-${width}-${language}-${who || 'name'}.jpg`);
    await p.send('Emulation.setDeviceMetricsOverride', {width, height: height + BAR + 60, deviceScaleFactor: 1, mobile: false}); await nap(200); assert.equal(await p.ev(high, F), was, 'the bars of a browser come and go, and the card stays');
  } }));

await Promise.all(Array.from({length: 6}, async () => { for (let g; (g = groups.shift());) try { await g(); } catch (e) { bad++; console.log('FAIL', e.message); } }));
for (const x of pages) x.close(); await br.close(); for (const x of hosts) x.close(); process.exit(bad ? 1 : 0);
