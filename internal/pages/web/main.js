'use strict';
// Starts the page: who is looking, what is saved, and where they were.
(async () => {
  document.title = taste.t('app.name');
  // Without a side it is the one that was looked at last.
  const r = await taste.meet(more => taste.send({do: 'state', open: true, lang: taste.lang, zone: Intl.DateTimeFormat().resolvedOptions().timeZone, ...more}));
  if (!r.ok) return taste.carryOn(r.say);
  document.title = taste.t('app.name'); taste.begin();
  if (r.state.first) { taste.here.taps = r.state.place.taps; taste.show('first', true); } else taste.restore(r.state.place);
  taste.refocus(r.state.place.focus); taste.sayAgain(r.state.place);
  taste.on(s => { if (s.notice) taste.say(taste.t(s.notice), [{text: taste.t('say.close'), do: () => taste.say('')}], true); });
})();
