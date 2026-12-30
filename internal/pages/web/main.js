'use strict';
// Starts the page: their language, what is saved, and where they were.
(async () => {
  await taste.choose(taste.choice); // before any view is drawn
  document.title = taste.t('app.name');
  // Without a side it is the one that was looked at last.
  const r = await taste.send({do: 'state', open: true, lang: taste.lang, zone: Intl.DateTimeFormat().resolvedOptions().timeZone});
  if (!r.ok) return taste.carryOn(r.say);
  taste.begin();
  if (r.state.first) { taste.here.taps = r.state.place.taps; taste.show('first', true); } else taste.restore(r.state.place);
  taste.refocus(r.state.place.focus); taste.sayAgain(r.state.place);
  taste.on(s => { if (s.notice) taste.say(taste.t(s.notice), [{text: taste.t('say.close'), do: () => taste.say('')}], true); });
})();
