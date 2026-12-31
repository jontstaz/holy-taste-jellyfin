'use strict';
// Every text people see comes from here. English is in the page. Another language is one more file, words-<code>.js, which
// holds the texts it has and calls taste.speak. The page begins in HolyArrs' language or the browser's, whose file is written into it
// right after this script, so the browser has it before the next script runs. When the person chose another one, main.js
// changes to that, before any view is drawn. From then on it stays.
(() => {
  /** The language picked in HolyArrs, by its own code such as pt-br, from this page's address. It comes before the browser's. '' while HolyArrs follows the browser too, and up to 1.4.26, which says nothing. */
  const host = () => new URLSearchParams(location.search).get('lang') ?? '';
  // Old names, and names that only browsers use. A language that isn't there may have one close by, which beats English.
  const OTHER = {no: 'nb', kmr: 'ku', iw: 'he', in: 'id', jw: 'jv', tl: 'fil', sh: 'sr'}, NEAR = {'es-419': 'es', es: 'es-419', 'pt-br': 'pt-pt', 'pt-pt': 'pt-br', 'fr-ca': 'fr', nn: 'nb'};
  /** HolyArrs' code for a browser's language, such as pt-br for pt-BR. By HolyArrs' own rules, so both speak the same. */
  const codeOf = tag => {
    const [base, ...rest] = tag.toLowerCase().split('-'), has = (...l) => rest.some(x => l.includes(x));
    if (base === 'es') return !rest.length || has('es', 'ea', 'ic', 'gq') ? 'es' : 'es-419';
    if (base === 'pt') return !rest.length || has('br') ? 'pt-br' : 'pt-pt';
    if (base === 'zh') return has('tw', 'hk', 'mo', 'hant') && !has('hans') ? 'zh-tw' : 'zh-cn';
    if (base === 'fr') return has('ca') ? 'fr-ca' : 'fr';
    if (base === 'ku') return has('arab', 'iq', 'ir') ? 'ckb' : 'ku'; // Kurdish in Arabic letters is another language
    return OTHER[base] ?? base;
  };
  /** The first of these languages there are texts for. */
  taste.languageFor = (tags, there) => { for (const c of tags.map(codeOf)) for (const x of [c, NEAR[c]]) if (there.includes(x)) return x; return 'en'; };

  const en = taste.texts, of = (from, key) => Object.hasOwn(from, key) ? from[key] : undefined;
  const had = {en: [{}, false]}; // what came for each language
  let own, tag, rtl, rule, count, score, about, list, date, day, order; const rules = new Intl.PluralRules('en');
  /** What the browser knows about writing this language, or null. Digits are 0 to 9 in every language, as in HolyArrs' own texts. */
  const knows = (Kind, o) => Kind.supportedLocalesOf(tag).length ? new Kind(`${tag}-u-${tag === 'th' ? 'ca-gregory-' : ''}nu-latn`, o) : null;
  /** Sets the language. The file of a language calls this. words: the texts it has; English stands in for the rest. */
  taste.speak = (code, words, right = false) => {
    had[code] = [words, right]; const [base, region] = code.split('-'), d = document.documentElement, mine = navigator.language ?? '';
    tag = region ? `${base}-${region.toUpperCase()}` : base; taste.lang = code; own = words; rtl = right; d.lang = tag; d.dir = rtl ? 'rtl' : 'ltr';
    if (code === 'en' && mine.startsWith('en')) tag = mine; // British dates stay British
    rule = knows(Intl.PluralRules) ?? rules; count = knows(Intl.NumberFormat, {useGrouping: 'min2'}) ?? new Intl.NumberFormat('en', {useGrouping: 'min2'});
    score = knows(Intl.NumberFormat, {minimumFractionDigits: 1, maximumFractionDigits: 1}) ?? new Intl.NumberFormat('en', {minimumFractionDigits: 1, maximumFractionDigits: 1});
    about = knows(Intl.NumberFormat, {notation: 'compact'}) ?? new Intl.NumberFormat('en', {notation: 'compact'}); order = new Intl.Collator([tag, 'en']);
    // "1, 2 and 4", as HolyArrs writes it: American English has one comma more.
    list = code === 'en' ? new Intl.ListFormat('en-GB') : knows(Intl.ListFormat);
    // Without words for it the browser would write "2026 M12 28", or take another language's. Swedish writes a date in digits only.
    const dates = (short, digits) => { const f = knows(Intl.DateTimeFormat, short); return f && !/M\d/.test(f.format(0)) ? f : new Intl.DateTimeFormat('sv', {year: 'numeric', month: '2-digit', day: '2-digit', ...digits}); };
    date = dates({dateStyle: 'medium', timeStyle: 'short'}, {hour: '2-digit', minute: '2-digit'}); day = dates({dateStyle: 'medium'});
  };
  taste.speak('en', {});

  /** A name inside a text keeps its own direction, and doesn't turn the text around. The marks are only put where that can happen. */
  const alone = s => rtl || /[\p{sc=Arabic}\p{sc=Hebrew}\p{sc=Syriac}\p{sc=Thaana}\p{sc=Nko}\p{sc=Adlam}]/u.test(s) ? `\u2068${s}\u2069` : s;
  const fill = (text, args) => text.replace(/\{(\w+)\}/g, (all, k) => k === 'app' ? of(own, 'app.name') ?? en['app.name'] : !Object.hasOwn(args, k) ? all : typeof args[k] === 'number' ? taste.num(args[k]) : alone(String(args[k])));
  /** A text for people, with its {placeholders} filled in. Escape it before it goes into HTML. An unknown key comes back as it is. */
  taste.t = (key, args = {}) => fill(of(own, key) ?? of(en, key) ?? key, args);
  /** A text that depends on a number: base.one, base.few, base.other ..., whichever the language uses for n. {n} is the number. */
  taste.tn = (base, n, args = {}) => fill(of(own, `${base}.${rule.select(n)}`) ?? of(own, `${base}.other`) ?? of(en, `${base}.${rules.select(n)}`) ?? of(en, `${base}.other`) ?? base, {...args, n});
  /** A number as the language writes it. Four digits stay together, so it does for years too. */
  taste.num = n => count.format(n);
  /** A rating with one decimal, such as 8.0. */
  taste.score = n => score.format(n);
  /** A big number in short, such as 120K. */
  taste.about = n => about.format(n);
  /** Which of two names comes first in the alphabet of the language. */
  taste.compare = (a, b) => order.compare(a, b);
  /** A day and a time. */
  taste.when = d => date.format(d);
  /** A day alone. */
  taste.day = d => day.format(d);
  /** Several names in a row, such as "A, B and C". */
  taste.list = l => list ? list.format(l.map(x => alone(String(x)))) : l.map(x => alone(String(x))).join(rtl ? '، ' : ', ');

  const there = taste.languages.map(([code]) => code), first = taste.languageFor([host(), ...navigator.languages ?? []].filter(Boolean), there);
  const element = (more, code = '') => `<${'script'}${more}>${code}<\/${'script'}>`, file = element(` src="words-${first}.js"`);
  /** Asks once more for a file that didn't come. Without it the page is English. */
  taste.again = () => { if (taste.lang !== first) document.write(file); };
  if (first !== 'en') document.write(file + element('', 'taste.again()'));
  /** Changes to the language a person chose, or back to the first one when they chose none. Without its file the page goes on as it is. */
  taste.choose = async (choice = '') => {
    taste.choice = there.includes(choice) ? choice : ''; const code = taste.choice || first;
    for (let i = 0; i < 2 && !had[code] && code !== first; i++) await new Promise(done => { const s = document.createElement('script'); s.src = `words-${code}.js`; s.onload = s.onerror = () => { s.remove(); done(); }; document.head.append(s); });
    if (had[code]) taste.speak(code, ...had[code]);
  };
})();
