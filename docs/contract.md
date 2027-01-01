# How the parts fit together

Read this before writing code. The Go signatures live in the package files, the page kit in `internal/pages/web/{core,ui,card}.js`. Names and shapes here are fixed. If one is wrong, don't change it alone: say so in your report.

## Titles, people and sides

**A title's id says what it is**, because a show and a movie can have the same number at TMDB. A show's id is that number, `1396`. A movie's is `m` and the number, `m1396`. The id is the same everywhere: in saved data, in the state, in actions, in fields named `TMDB`, in file names.

| Go (`internal/model`) | Page | |
|---|---|---|
| `model.ID(kind, number)` | | `ID("movie", "603")` is `m603`. Only `internal/holyarrs`, `internal/plex`, `internal/jellyfin`, `internal/scrob` and `internal/importer` make ids |
| `model.Kind(id)` | `taste.kind(id)` | `movie` or `show`, HolyArrs' own words |
| `model.Number(id)` | `taste.number(id)` | what HolyArrs and TMDB call it: for every call to HolyArrs and every link into it |
| `model.IsID(id)` | | whether it is one at all. Check it before an id from outside is saved or gets into an address |

**A person** is `owner`, or `p` and the number of their account in HolyArrs, such as `p12` (`store.Owner`, `store.Person(12)`, `store.IsPerson(who)`). In code a person is called `who`.

**A side** is `show` or `movie`, the two halves of the page (`model.Sides`). Each side of each person has its own day, place, search and wishes: `p.On(side)` in a profile, and `seat{who, side}` in `internal/pages`. Everything else in a profile is there once, for both kinds: whatever counts or lists answers, watched titles, rests or requests looks at the kind first.

**HolyArrs says who is looking, never the page.** An action without that does nothing.

**One taste, two sides.** `engine.Read(p, shows, side)` gets the titles of both sides and gives the `Taste` of one. Its `Rated` counts the titles with a verdict, a yes or a no. `Other` is the same for the other side, nil when nothing was answered or watched there. The other side counts through its themes only, and less the fewer titles are rated there. It can give a card its reason, but only when the own side has none: loved titles that share at least three themes. So `because` holds ids of one side, not always the card's own, and `why` says `loved` then.

## Who is looking

With each file of the page it asks for, HolyArrs says who opened that page, from their sign-in (`hook.Viewer`, from 1.4.26 on): `{"path":"index.html","viewer":{"id":7,"owner":false,"hidden":["movies"]}}`. Everything a page sends is such a file, so every action has it too.

- **`whose` in `people.go` makes a person of it, and nothing else does.** `Serve` hands it on, and `action.Who` can't be set from outside. Whatever a page says about whose it is, isn't read.
- Without it `index.html` still opens, in the browser's language, and every action is refused with `app.trouble`. So nobody's answers are ever shown or changed for somebody unknown.
- `index.html` holds nothing about anyone but the one it is for: only the language they chose, `taste.choice`.
- `owner` is also true on HolyArrs' address for requests only, where the owner has no more rights than a member. What the addon keeps for the owner, setting up Plex and the earlier ratings, gives no rights in HolyArrs.
- **It needs no permission of its own.** HolyArrs says it to addons with `requests.users.read`. A permission covers those below it with the same verb, so `requests.read` is enough. The README tells the owner that accounts are read, and HolyArrs shows it under Can access.
- **`hidden`** names the parts this person may not see. HolyArrs up to 1.4.26 never says it. For them that side isn't there: `sidesOf(who)` leaves it out, no picks are made for it, an action for it is refused with `line.search_off`, and no title of it is in a state, also not as a reason. What they did there stays saved and still counts for their taste, so a pick may have no reason to show. It is kept in memory only: `looking` notes it with every file they ask for.
- An account that is gone in HolyArrs isn't in `active()` any more. The addon asks for the accounts when it starts and every half hour (`whoLeft`), and whoever opens the page is there again at once. Their Plex, Jellyfin and Scrob sign-ins are deleted. Their file stays, because an account that is only switched off isn't in HolyArrs' list either. HolyArrs never gives an account's number to someone else.

## Saved data

`profiles/<who>.json` in the data folder is one `model.Profile`, `<who>.json.bak` the one before the last change. Only `internal/store` touches them.

- `format` is 2. A version that writes profiles in another way takes the next number, converts what it finds, and keeps the old file first.
- `Forget` is for taking a media server key out: it goes from the copy before too. Never take a key out with `Change`.
- `shows`, `movies`: `day`, `next` (what to watch next), `place`, `met` (the first visit to that side is over, see "The first visit"). `side`: looked at last, empty counts as `show`. `opened`: the last visit, written at most once a day.
- `watched_by`: what each kind of source last said of a title, by kind and id (`total seen last played binged`). Only `media.Apply` writes it; `watched` is all of them joined, for the page and the engine. A kind that was signed out keeps its part: watched titles stay.
- `undo` is one for both sides. Its title says on which it was.
- **A new field needs no new format** when its zero value means "not yet". Never give an old name a new meaning.
- `testdata/profile.json` is a whole one, with made-up answers and keys. `test/lab.mjs` updates the addon with it.

## The first visit

Each side has its own (`internal/pages/first.go`, `web/first.js`).

- **`first`** in the state: show it. It is true until something on that side was answered or `met` is set. What was only watched doesn't end it. While its posters are up, the place says `first` as its tab, and then ratings that come in from a media server don't end it either.
- **`met`** in the profile: it is over. Set by the taps (`first`), by leaving the posters without a tap, and when a day was made on that side. After that `first` is only true for someone who has opened the list again.
- **`offer`** in the state: offer that list again (`taste.pickAgain()`). True when the side has fewer than three answers and its day has no picks, as soon as nearly all details of the best candidates are there, so that none are to be expected, or making one was tried for a minute. With one to four picks it is true once the cards are through, because tomorrow would bring the same ones: then the page promises nothing for tomorrow. Leaving the list again without a tap keeps the day there is.
- With fewer than three answers the well-known titles of that list are candidates too, after all others (`candidates` in `days.go`).

## What to watch next

A long list to choose from is one more thing to do. So with more than five titles on it, the tab begins with up to four, each there for a reason of its own (`internal/engine/next.go`):

| `kind` | which title | `because` |
|---|---|---|
| `best` | the best match that has a reason | as on a card of For you, with `why` |
| `same` | like something watched lately, by the rule for reasons; the last watched comes first, and what the person didn't like doesn't count | that one |
| `change` | like the fewest of those watched lately, and less than half of them; like none of the cards before it. Alike means a reason or a shared genre. Drama says nothing about a title that has another genre too | the last three it differs from |
| `waiting` | on the list for 30 days or more, the oldest first | nothing |

- **Lately** is the last 60 days, on the same side. `played` of a watched title is the last time an episode was really watched. What was ticked off all at once, see `marked` in `internal/watch`, is in `last` only.
- What is in the library goes first in every place but `best`. What is requested and not there yet isn't chosen.
- **The cards stay for the day**, like those of For you: a new one begins with a visit after midnight (`queue.Turn`). A free place gets a title at the next look or answer, but the page only shows that when the person comes back to the tab. When a title leaves the list another takes its place, and steps back when it returns (`queue.Next`).
- A card that was on screen on seven days, without its title being requested or taken off, rests for 14 days. `next.rests` in the profile has nothing to do with the rests of the picks.
- A place without a true reason stays out. Nobody measured the numbers here; they are decisions.

## Which file is for what

| In `internal/pages` | |
|---|---|
| `pages.go` | `Pages`, what it keeps for everybody together, `Work`, serving files |
| `actions.go` | `action`, taking each action once, `do`, search, undo, notes |
| `state.go` | puts the state together from what the others give: `s.first`, `s.offer`, `s.plexState`, `s.importFor` |
| `people.go` | `seat`; what is kept in memory about someone (`s.at(who)`, `s.on(seat)`, both with `mu` held); who is looking and what is hidden from them (`looking`, `whose`, `seated`); who has no account any more (`whoLeft`); `active()`, `seats()`, `sides()`, `sidesOf(who)`; the owner's earlier ratings |
| `visit.go` | opening the page (`hello`), saving the place, the message with Undo |
| `first.go` | the first visit to a side: `first`, `offer`, `moveTo`, its list and its taps |
| `days.go` | wishes for a day and making one; the person's own titles and the candidates of a side |
| `next.go` | the list to watch, and what to watch next |
| `errands.go` | the lists HolyArrs is asked for, and fetching details ahead |
| `named.go` | the servers that Plex names when the setting is empty |
| `plexing.go` | everything else about Plex. It is read for up to 8 people side by side, and never twice at once for the same one |
| `jellyfining.go` | everything else about Jellyfin: its codes, its reading, its state. Read the same way `plexing.go` reads Plex |
| `scrobing.go` | everything else about Scrob: its codes, its tokens that refresh, its reading, its state |
| `ratings.go`, `names.go`, `language.go`, `images.go` | ratings from IMDb, names in the page's language, the page's language, pictures |
| `parts.go` | the interfaces to the other packages |

`active()` gives those who opened the page in the last 14 days, the last one first. Every loop in `Work` goes through it, or through `seats()`, which is every switched-on side of each of them that isn't hidden from them. What goes wrong with one person is logged without a name, and the loop goes on to the next. Never call the store while holding `mu`: a change in the store may take it.

The three sources share what a reading is and how it changes a profile: `internal/media` has `Show`, `Reading`, `Problem`, `Apply`, and `Title`, which joins a title on two servers — or two sources, when `Apply` joins what each kind of source said into `watched`. `internal/plex`, `internal/jellyfin` and `internal/scrob` each sign in and read their own.

In `web`, the scripts of the views wait in `taste.start(() => {...})` until the first state is there. `main.js` calls `taste.begin()` then, which runs them in the order of `index.html`. `core.js`, `words.js`, `ui.js` and `reopen.js` run at once, because "That didn't work" and "Carry on" may be needed before.

## The page's line to the program

HolyArrs passes only a file path to the program, and the page can only load files. So an action travels in a file name:

`a/<op>/<base64url of the action's JSON>.js` answers `taste.reply("<op>",{"ok":true,"state":{...},"nr":123,...});`

- Every action carries `side`. `taste.send` puts in `taste.side`. With a `side` that isn't one, or when HolyArrs doesn't say who is looking, the answer is `app.trouble` and nothing happened. On a side hidden from them it is `line.search_off`. An empty `side` is the one looked at last: the first action of a page has it, and its state says which that was.
- A state for another side than `taste.side` came too late, and `taste.apply` leaves it alone. So whoever changes the side sets `taste.side` first.
- The same `op` twice from the same person does the action once and answers the same.
- `{"ok":false,"say":"<text key>"}` when it could not be done. Nothing changed then. `with` holds the key's values, if it has any.
- Every answer to an action carries a `state`, except when the action has `"quiet":true`.
- `nr`, beside the state, is its number, made of its shows and answers. The next action that isn't quiet says with `have` which state the page has. The program remembers what it sent to the last 20 pages. When it knows that one, and it was for the same person and side, the new state is a part: it has `"part":true`, and its `shows` and `answers` hold only what is new or different, and `null` for what is gone. Everything else in it is whole. In any other case, such as after a lost answer or a restart, the whole state comes.
- Two answers can arrive in another order than they were made. `turn` in a state grows with each one, over all people and also after a restart, and a state with a lower one than the page has is not used. The number is taken before the profile is read, so whatever happened before is in it.
- `taste.apply` puts a part into what the page has, so the views always see a whole state. A part that belongs to another state than that is not used, and `taste.send` asks for a whole one. Titles and answers that didn't change stay the same objects from one state to the next, so never change one.
- In JSON inside a script, `<` is written `\u003c`.

**Every file of the page costs two of the 600 calls HolyArrs allows an addon in a minute.** So there are only three more:

- `index.html`: the whole page. The program puts all scripts, styles and English texts (`taste.texts={...};`) into it, which languages there are (`taste.languages=[["en","English"],...];`), and which one the person chose (`taste.choice="pl";`). On disk they stay separate files, and `tools/devhost/fake.mjs` serves them one by one.
- `words-<code>.js`: the texts of one other language, such as `words-pl.js`. It answers `taste.speak("pl",{...},false);`, with `true` for a language from right to left. The one of the browser is asked for once, before anything is drawn, and the one the person chose, if it is another, right after that.
- `pics/<w185|w342|w780|w1280>/<name>~<name>....js`: up to 24 pictures of one size, each name like `abc.jpg`. It answers `taste.reply("pics/<size>/<names>",{"abc.jpg":"data:image/jpeg;base64,...","none.jpg":null});`. `null`: there is no such picture. One that can't be had right now is left out, and the page asks again later.

**The page can stay open for days.** HolyArrs keeps its address alive for as long as it is open (from 1.4.21 on; before, it ended after 10 minutes). Whoever comes back after an hour or more gets a visit before their first click: `reopen.js` sends `state` with `open` through `taste.go(taste.side, true)`, and the page stands where it was. Not while something is half done. Whatever looks again by itself waits while `taste.idle()`: nobody has touched the page for 10 minutes, or it is hidden. The page only opens itself anew for another language, and with "Carry on" after a click that didn't get through.

Never load anything else from the page. `test/page/calls.mjs` counts: opening For you stays under 15 calls, and My shows with 300 shows, scrolled to the end, under 60.

**Clicks come before everything else.** What a page waits for is never held back: a click whose answer HolyArrs refuses is lost. Neither are the details of a title someone just answered (`ShowNow`): next they choose its seasons, or write a note that counts by its themes. For the program's own calls there is one rule, `room` in `internal/holyarrs/client.go`: the more the pages needed in the last 20 seconds, the less room is left beside them. The details of a new day may take all of that room, the background 60%, and names that can come later a quarter, unless one person is alone. HolyArrs' minute can begin at any time, so the last 60 seconds count. When many people begin at once, picks can take longer and be fewer at first, and names stay English for a while. `test/slow/five.mjs` proves it, with five new people who come within 20 seconds and go on clicking. It takes a minute and three quarters, so `test/all.sh` leaves it out: run it after every change to what the page asks for or how the program calls HolyArrs. Files of pictures are made beside the four loops that answer the pages, three at a time (`internal/hook`), so no click waits for one either.

## Actions

| `do` | also carries | what happens |
|---|---|---|
| `state` | `zone`, `lang`, `open` | nothing but the answer. `lang` is the language of the page: names of shows come in it from then on. With `open`, which only the page sends when it or one of its sides was opened, a new day starts on that side when the date changed, and the answer waits up to 2 seconds for it. |
| `answer` | `id`, `answer`: `loved` `liked` `disliked` `dropped` `not_for_me` `want` `still` | saved; the queue moves on if it was the current card |
| `skip` | `id` | passes the current card |
| `undo` | `id` | takes back the last `answer`, `skip` or `clear`, on whichever side that was. Refused when that was about another show; without `id` it takes back whatever was last |
| `go` | `n` | shows card `n` of today |
| `note` | `id`, `text` (up to 1000 letters) | saved; the answer adds `understood`: list of words |
| `clear` | `id` | removes the answer |
| `place` | `place` | remembers where the page was on that side, and that this side was looked at last. `again`: the page is about to open itself anew, which is no visit: no new day, and Plex isn't read. |
| `language` | `language` | the person's own choice of a language, such as `pl`; empty: the browser's. The page opens itself anew after it |
| `new-picks` | | builds that side's today again; only after the person pressed the button |
| `requested` | `id`, `what`: `all`, `future` or season numbers such as `1,2,4` | remembers that HolyArrs said yes |
| `search` | `words` | looks for titles of that side; the answer adds `found`: ids, all present in `state.shows` |
| `first` | `loved`: ids | the taps of that side's first visit |
| `import-add` | | adds the waiting list of earlier ratings. Only for the owner |
| `plex-start` | | asks for a code; `state.plex.code`. With addresses in the setting it asks at each of them first whether Plex is there. Without a code, no server answered, and `state.plex.servers` says why |
| `plex-check` | | looks whether the code was typed; the page asks every 3 seconds |
| `plex-now` | | reads Plex now, in the background |
| `plex-disconnect` | | forgets the sign-in, every key and what is kept about each server, but for the titles this account had watched or rated there: the first reading of the next account takes back those it finds there unwatched. They never reach the page. Answers and watched titles stay |
| `jellyfin-start` | | asks for a code at each address in the setting that answers as Jellyfin; `state.jellyfin.servers[i].code`. Without a code, no server answered, and `state.jellyfin.servers` says why |
| `jellyfin-check` | | looks whether the code was typed in Jellyfin; the page asks every 3 seconds |
| `jellyfin-now` | | reads Jellyfin now, in the background |
| `jellyfin-disconnect` | | as `plex-disconnect`, for Jellyfin: forgets the sign-in and every token, and keeps the titles each server had, for the next account's first reading. Answers and watched titles stay. The other sources are left alone |
| `scrob-start` | | asks for a code at each address in the setting that answers as Scrob; `state.scrob.servers[i].code`, and `.link` where to approve it |
| `scrob-check` | | looks whether the code was approved in Scrob; the page asks every 5 seconds |
| `scrob-now` | | reads Scrob now, in the background |
| `scrob-disconnect` | | as `plex-disconnect`, for Scrob. The other sources are left alone |

## State

`testdata/state.json` is a full example. A state is about one side: `first`, `offer`, `day`, `want`, `requested`, `mine`, `place` and `popular` speak only of that. `shows` and `answers` hold its titles, and of the other side only those that a card or row names as a reason, or that are waiting in `import`.

| Field | Meaning |
|---|---|
| `today`, `building`, `notice` | date; a new day is being made; a text key to show once |
| `who`, `owner` | who is looking, as HolyArrs says, and whether that is the owner |
| `side`, `sides` | the side this is about; the ones HolyArrs has switched on and doesn't hide from this person |
| `first` | show the first visit to this side: no answers there yet. Stays true while someone is choosing, whatever Plex reports |
| `offer` | too few picks and answers on this side: offer the list of the first visit again. Never while `building` |
| `day` | `cards`, `rows`, `cur` (equal to the number of cards when done), `skipped` (ids), `fresh` (offer "Show new picks"), `date` (the day the cards were made for: before `today` when nothing new was found) |
| a card | `id`, `kind`: `pick` `how` `what`, `why`: `loved` `liked` `binged`, `because`: ids. A question about something that Plex took back keeps its place, comes as a `pick` without a reason, and the queue passes over it |
| a row | `items`: cards, `key`: the text with its name, `show`: the show that name speaks of, if any. `title` only in a day saved before there were languages: the finished name |
| `shows` | by id: `id kind name year seasons minutes overview poster backdrop library seen total binged imdb raters`. `imdb`: the rating there from 1 to 10, `raters`: how many people gave one. `minutes`: a movie's length, 0 when it isn't known. Both ratings are 0 until they are known, and they can come at any time. Every id used anywhere in the state is in here |
| `answers` | by id: `answer from note understood`. `from`: `page` `plex` `plex_episodes` `jellyfin` `jellyfin_episodes` `scrob` `scrob_episodes` `import` `first_visit`. `understood`: themes as they stand in the note, and text keys such as `note.less.slow` |
| `want` | ids in the order to show: in the library first, then the best match first |
| `next` | what to watch next, up to four cards in the order to show, see "What to watch next". None with five titles or fewer on the list. A card here has the `kind` `best`, `same`, `change` or `waiting`, and `since`: when its title came on the list |
| `requested` | by id: `all`, `future` or season numbers such as `1,2,4`. Up to version 0.2.0 English words, such as `seasons 1 and 2`; `taste.requested` reads both |
| `later` | names in the page's language are still on their way, or Plex is being read and that can change what to watch next, so it is worth looking again. Not on a first visit: posters that are up keep their names |
| `turn` | the higher it is, the newer the state, see "The page's line to the program" |
| `mine` | ids: unrated first, then loved, liked, didn't like (with dropped), then not for me; by name in each group |
| `undo`, `place` | whether there is something to undo, on either side; where the page was: `tab filter words open scroll rails taps focus said about`. `tab` can also be `first`; there `taps` holds the tapped shows, `filter` how many well-known ones are on screen (on the tab `want` it is `whole` while the whole list is open, until the first visit of the next day) and `words` what is typed into the search. While someone taps it is saved only 4 seconds after the first change that isn't saved yet, or with a click that leads away. `focus`: where the keyboard was, as a selector. `said`, `about`: the message with Undo that was showing and its show, only right after the page opened itself anew |
| `plex` | `configured connected code problem unmatched checked servers allow`. `allow`: only when Plex named the servers, and only for the owner: the names of all of them, as one line for HolyArrs. `configured` is always true for the owner. `problem` is a text key that says in one line what is wrong, without names. `checked`: when any server was read last. Never a token |
| one of `plex.servers` | `name` (name and port, from the setting, in its order; or what its owner calls it, by name), `problem` (nothing, or a `plex.Problem`: the page has `plex.is.<problem>` and `plex.fix.<problem>` for it), `allow` (the name and port HolyArrs has to allow for that; empty when Plex named it), `checked`. Not connected: `problem` is what the last `plex-start` found |
| `jellyfin` | `configured connected problem unmatched checked servers allow`. For Jellyfin what `plex` is for Plex: `configured` is whether an address is in the setting. One of `jellyfin.servers`: `name` and `allow` (name and port, from the setting), `problem` (nothing, or a `jellyfin.Problem`: the page has `jellyfin.is.<problem>` and `jellyfin.fix.<problem>` for it), `checked`, and `code` while a Quick Connect code waits in that server to be typed. Never a token |
| `scrob` | `configured connected problem unmatched checked servers allow`, the same shape as `jellyfin`. One of `scrob.servers`: `name` and `allow` (name and port, from the setting), `problem`, `checked`, `code` while a code waits to be approved in Scrob, and `link` where to approve it. Never a token |
| `popular` | only while `first` or `offer`: watched shows first (at most 24), then up to 144 well-known ones |
| `import` | nothing, also for everyone but the owner, or `rated`, `skipped`, `items` (`id name answer`), `left` (names that could not be found) |

**Plex, for everyone but the owner:** servers their account can't use are left out, `allow` is always empty, and whatever only the owner can repair is the problem `ask` (`plex.is.ask`, `plex.fix.ask`). The one line for all of them can be `plex.problem.ask` then, or `plex.problem.no_access` when no server is left. Nothing on their page says how to set Plex up, only to ask the owner.

**Jellyfin, for everyone but the owner:** `allow` is always empty, and what only the owner can repair (`blocked`, `quick`, `unusable`, `other`, `https`) is the problem `ask`. `signin` and `away` are theirs to see as they are: signing in again is theirs. When an address is in the setting but none answers, their page only says to ask the owner. Only the owner is told where to enter the address.

**Scrob, for everyone but the owner:** the same, with the problems Plex and Jellyfin have too.

**Any of them, together or alone.** A person may be signed in to Plex, Jellyfin and Scrob at the same time; each is read beside the others, and none signs out another. What one kind of source says is kept in `p.WatchedBy` under its kind ("plex", "jellyfin", "scrob"), and `p.Watched` is all of them joined: a title watched on any of them is watched, with as many episodes as the most of them saw and the latest day any of them watched. So a title in the Jellyfin library that was not watched there stays watched when Scrob says it was watched elsewhere, and one kind's reading never takes back what another kind said. Ratings work the same way as between Plex servers: an answer from one source stays, and an answer from the page always stays.

**Where the servers come from** (`named.go`): the setting, and if it is empty Plex itself, after the code. An address in the setting wins, and then Plex isn't asked for others. Of the servers plex.tv names, the owner gets their own, or if they have none those shared with them. Everyone else gets those the owner uses, as far as their account may; before the owner has any, `configured` is false for them. Such a server is kept under `plex:<machine id>`, so it loses nothing when its address changes or when it was in the setting before. One that plex.tv leaves out is `gone`: nobody sees it, its key goes, and its titles count on as if it were away. So a title that was watched there and is unmarked elsewhere stays watched, until the person disconnects. The same goes for one Plex named before there was an address in the setting. Any of its https addresses that answers as this very server will do. `blocked`: one of them isn't allowed yet. `lost`: all are, and it never answered at any. Once it did, it is `away`. The page has its own step for both, `last()` in `plex.js`, shown right after the code and whenever the Plex window or the first visit opens until it is done. HolyArrs starts the program anew when the owner saves the line, and then it reads Plex by itself.

**Jellyfin** (`jellyfining.go`) has no service that names its servers: they are the addresses in its setting and nothing else, one entry per address, kept under the address, each with the person's own token and Jellyfin user (`user`). A server keeps up to 3 calls at once, as for Plex. Its reading (one kind of item a page, with `ProviderIds`) holds every movie, series and episode the person may see: a show's Total is its episodes without the specials, watched episodes come with their date and length, and what Jellyfin says the person thought of a title becomes its rating the way Plex's stars do. Jellyfin has no stars: a favorite counts as 10 (loved), a like as 8 (liked), a dislike as 4 (didn't like), and a rating of its own when there is one. Quick Connect has to be on in Jellyfin (`Dashboard`, `General`): a server that answers 401 to a code says `quick`, and `jellyfin.fix.quick` tells the owner where to turn it on. The code is typed in Jellyfin's app or at its sign-in screen, so nothing secret ever travels through the page: the page only shows the code the program asked for, as with `plex.tv`.

**Scrob** (`scrobing.go`) is a self-hosted watch-history tracker (letterboxd/trakt style). Its servers are the addresses in its setting, as for Jellyfin, kept under the address. Signing in is an OAuth device flow: `POST /api/proxy/auth/device/code` gives a code to type at `<scrob>/link` (the page shows the code and a link to copy; Scrob's own `verification_uri` only when it names something other than `localhost`, and the address from the setting otherwise), and `POST /api/proxy/auth/device/token` is asked every 5 seconds until Scrob says the code was approved, giving a token and a refresh token. The token lasts a day. Before each reading, and once more when Scrob answers 401, the pair is renewed with the refresh token, which works once: the new pair is saved before the token is used, and a refresh token Scrob turned down is the problem `signin`. A reading (paged: `/history`, `/shows?watched=watched` for how many episodes shows have, and `/ratings`) holds the films and shows this person watched and rated there; a film or show it can't match to TMDB is counted as unmatched. Favorites do not exist here: a rating of 9 or 10 is loved, 6 to 8 liked, and less didn't like, as Plex's stars. A title unmarked in Scrob drops out of its history and stays counted here, as a title that Plex no longer mentions does.

## Ratings from IMDb

`internal/imdb` fetches `title.ratings.tsv.gz` from datasets.imdbws.com at most once a week, keeps it in the data folder and looks shows up in it by their IMDb id. HolyArrs gives that id, one show at a time, and it is kept with the show's details. `internal/pages/ratings.go` decides who is asked for: the day's cards, then, once the details that make good picks are there, the rows, the list, the best candidates and My shows.

The rating is a bar (`bar` in `internal/engine/picks.go`). It changes the order only for someone whose own answers show such a habit (`internal/engine/habits.go`). With 500 votes or more, 8 and up needs nothing else, 7.0 to 7.9 has to be in the better half of the picks, and less than 7 in the best tenth with two loved shows as reasons. Not known, or fewer votes, counts like 7.0 to 7.9. So does less than 7 for someone who answered ten or more such shows, most of them with a yes and as often as the rest. When fewer than 20 picks are left, the best matches come back first.

In tests `TASTE_IMDB_BASE` leads to a pretend one. **Always set it where the addon runs outside HolyArrs**, or it would ask the real IMDb; `tools/devhost/real.mjs` does.

## Page kit

`taste.state`, `taste.side`, `taste.kind(id)`, `taste.number(id)`, `taste.start(f)`, `taste.on(f)`, `taste.send(action)`, `taste.bridge(method, path, body)`, `taste.open(path)`, `taste.t(key, args)`, `taste.tn(base, n, args)`, `taste.ts(key, args)`, `taste.tsn(base, n, args)`, `taste.num(n)`, `taste.when(date)`, `taste.day(date)`, `taste.list(names)`, `taste.score(rating)`, `taste.about(n)`, `taste.compare(a, b)`, `taste.lang`, `taste.renew()`, `taste.name(show)`, `taste.held(card)`, `taste.requested(what)`, `taste.esc(s)`, `taste.img(size, url)`, `taste.view(name, {draw, restore})`, `taste.show(name)`, `taste.go(side)`, `taste.window(html, {label, onclick, onclose})`, `taste.closeWindow()`, `taste.say(text, buttons)`, `taste.moved()`, `taste.here`, `taste.inside(card, {ask, extra})`, `taste.answer(id, answer)`, `taste.showWindow(id, card)`, `taste.cardOf(id)`, `taste.picture(show, size, cls)`, `taste.noPicture(letter, cls)`, `taste.pics(size, files)`, `taste.rateButtons(now)`, `taste.saveNote(id, text)`, `taste.seasons(show)`, `taste.length(show)`, `taste.stateWord(id)`, `taste.icon`, `taste.busy`, `taste.imdb(id, short)`, `taste.rated()`, `taste.imdbWord(show, short)`, `taste.more(id)`, `taste.page(id)`, `taste.openShow(id)`, `taste.afterSkip(id)`, `taste.fits(id, buttons)`, `taste.spot()`, `taste.choice`, `taste.choose(code)`. The comments in the files say what each does.

Shows and movies: `taste.go(side)` opens the other side on the same tab. `taste.seasons(show)` is the year with the seasons, or for a movie with its length, `taste.length(show)`: "2 h 46 min", nothing when it isn't known. `taste.page(id)` is a title's address in HolyArrs, such as `/title/movie/603`. A message can outlive a change of side: give its buttons through `taste.fits(id, buttons)`, which keeps only the first one, Undo, when the title is on the other side.

The first visit: `taste.choosing()` says whether its posters are up, `taste.pickAgain()` opens them again when the program offers it, and `taste.bare(yes)` hides the tabs and the switch while it is still at its beginning.

Pictures: always use `taste.picture`. It gives an `<img data-pic="<size>/<file>">` without `src`, and `pics.js` fills it when it comes near the screen, many at a time. The space has to be there before the picture: give the element a size in CSS. A missing picture is replaced by `<span class="nopic">` with the same class, so style both alike. `taste.picsAhead(names)` says which pictures of one size will be needed next: they come in one file, once everything on the screen is there. A `w780` one that is here in `w1280` isn't asked for. `taste.img(size, url)` gives the name for `data-pic`.

A button with `data-copy="text"` copies that text, in every step made with `taste.visit.steps`. A page can't open a website, because HolyArrs' frame allows no new windows.

Ratings from IMDb: put `taste.imdb(id)` at the end of a line, or `taste.imdb(id, true)` for the short form, and call `taste.rated()` after drawing. The place is as wide as the longest rating from the start, and every new state writes into it, so a rating that comes late moves nothing. Never build a rating into the HTML itself.

A show's own page in HolyArrs: `taste.more(id)` is the link, and anything with `data-open="<id>"` works the same. It saves the place first, so Back leads to the same tab, scroll and window.

From the views: `taste.request(id)` in `request.js`, `taste.plexWindow()` in `plex.js`, `taste.mineWindow(id)` in `mine.js`.

On a phone the card of For you takes the room that is left under the switch and the tabs, 400 to 640 pixels, measured once for a width. HolyArrs' own bar takes 65 of the screen's height there, so the page has 779 pixels on 390x844 and 575 on 360x640.

`draw(state)` runs on every new state. **Nothing may move while the page is used:** change what is there instead of rebuilding rows and lists, keep focus and scroll, and never change the height of anything above other content. A list may only be rebuilt when the person changes tab, filter or search, on a new day, or after they pressed "Show new picks".

## Texts and languages

HolyArrs speaks 100 languages, and so can the page. `web/words.js` is the only place that makes words. How to translate is in [translate.md](translate.md).

- **The program never makes a sentence.** It sends a text key, and values beside it. The only exceptions are names HolyArrs or Plex ask for: the page's title and the addon's name. The page's `taste.send` has already turned `say` into words.
- **Plain words, short sentences, no em dashes.** `{app}` stands for the addon's name; never write the name itself. It is the same in every language, unless a language file sets `app.name`.
- **One text is one whole sentence or label.** Never put sentences together from pieces, and never put one text into another: word order and endings differ. Facts side by side, joined with " · ", are fine, and so are whole sentences after each other.
- **Numbers:** `taste.tn("mine.found", n)` takes `mine.found.one`, `.few`, `.many`, `.other` ..., whichever the language uses for `n`. English needs both `.one` and `.other`. Never write `n === 1`.
- **Shows and movies:** a text that would read differently about movies has a whole text of its own, `<key>.movie`, with the plural endings after that (`mine.found.movie.one`). `taste.ts` and `taste.tsn` choose it for the side that is open, or for a title when `args.id` is given. Without one, the text is for both.
- **Values** go in through `{placeholders}` only. A name keeps its own direction by itself. A number is written as the language does, so hand numbers over as numbers. A name that stands alone in HTML comes from `taste.name(show)`, which puts it into `<bdi>`, and a description gets `dir="auto"`.
- **Dates, numbers, lists and the alphabet** come from `taste.when`, `taste.day`, `taste.num`, `taste.score`, `taste.about`, `taste.list` and `taste.compare`.
- **Styles** say start and end, never left and right: `margin-inline-end`, `inset-inline-start`, `text-align:start`. Pictures aren't mirrored, their order is.
- **Room:** German and Finnish are about 40% longer. `test/page/pretend.mjs` shows every view in a pretend language that is, and in one from right to left. A new view or window needs a step there.
- **When what a text says changes, give it a new key.** The translations of the old one are wrong then, and no check can notice. A new key shows English until it is translated.
- **HolyArrs' own words:** what HolyArrs has too is called the same here, in every language. `internal/lang/holyarrs.json` says which of its texts correspond to ours: `terms` are words and buttons, `places` the menus, tabs and fields a text sends people to. A new text that names a place in HolyArrs needs a line there. `go run ./tools/words terms <folder> <language>` compares them. No text of HolyArrs goes into this repo: its translations are under the AGPL.
- **Notes for translators** are in `internal/lang/notes.json`, by key, by plural or by group (`act.*`), with the room there is (`max`, in letters). A short text needs one. `go run ./tools/words` checks every language.
- **What the engine works with stays English:** genres, keywords, themes, and the names and descriptions in `details`. Else the picks would change with the language.
- **Names and descriptions of shows** come from HolyArrs in the page's language, with one more call for each show on the page, kept for a month per language (`internal/holyarrs/words.go`). Only `state` puts them in, on their way to the page. Until they are there, and where HolyArrs has none, they are English. **A name never changes while it is up:** what is drawn once keeps it by itself, a card or window that is drawn again gets the names it was put up with (`taste.held`), and the rows of For you get new ones when the person comes back to the tab.
- **Which language:** the person's own choice (`taste.choice`); else the one picked in HolyArrs, which says it in the page's address, `?lang=pl`, unless it follows the browser itself (up to 1.4.26 it never does); else the browser's languages, matched as HolyArrs does it; else English.

## Rules for everyone

- Every text people see is in `internal/lang/en/<your file>.json`, never in code. See "Texts and languages".
- Escape everything that comes from outside with `taste.esc`.
- Standard library only. No new dependencies, no build step for the page.
- Never log names of titles or people, ratings, notes, addresses or tokens.
- `gofmt`, `go vet ./...` and all tests pass before you commit.
- Page tests use the tools below, run in under 20 seconds, and save screenshots to `build/shots/`.

## Test tools

`test/page/hosts.mjs` tests the tools themselves. The comments in the files say more about each option.

- **`fake({...})`** in `tools/devhost/fake.mjs`: the page's files with a pretend program, for how a view looks and what it sends. `state` is the side that opens, `movies` the other one. `example()` and `example('movie')` give a whole state of each. `who` is whose page it is: `owner`, `p2`, or empty when HolyArrs doesn't say. Then every action is refused. `side` is the one to open. `on`, `bridge`, `pics` and `slow` change the answers; `language`, `words` and `lost` are for languages, and `lang` is the one picked in HolyArrs. `h.state` is the side that is open, `h.sides` holds both, `h.actions` what was sent. `plain(h.actions)` leaves out `side`, for comparing.
- **`real({...})`** in `tools/devhost/real.mjs`: the built program in a pretend HolyArrs with its limits. `accounts: [{id, name, role, asks, hidden}]`: the lowest id is the owner, `asks` are the titles they requested, `hidden: ['movies']` what HolyArrs hides from them. `h.url` is the owner's page, `h.as(id)` that account's. `people`: whose answers from `testdata/people.json` to begin with, `'spies'` for the owner or `{owner: 'spies', p3: 'space'}`. `parts: ['show']` switches Movies off, `requests: false` requests. `permissions` are the manifest's unless given, and one covers others as in HolyArrs. `fails: '/plugin-hooks/users'` lets the program's calls to that path fail, until `h.fails` is changed. `library`, `more` (titles to add, such as `many(1000)`), `env` (such as `{GOMAXPROCS: '1'}`), `slow`, `limit`, `minute`, `life`, `bridge` and `plugin` are there too. Calls are counted as HolyArrs does it: a fresh count each minute, which begins with the first call after the last one was over, and a refused call takes nothing from it. `h.windows` has the number for each minute.
  After a click on the page, `h.state` may be a part. `h.send(action, {who, side})` always gets a whole state. It sends an action past the page, for the owner's shows unless it says otherwise. `h.file(path, viewer)` asks for one file, and `h.viewer(id)` is what HolyArrs says about that account. A test that puts its own function in place of `h.file` hands the viewer on, or everything comes from the owner. `h.call(method, path)` asks HolyArrs as the program does. `h.refused` lists calls over the limits, `h.leaks()` lines of the log that say too much: both have to be empty in the end.
- **`plex({...})`** in `tools/devhost/plex.mjs`: plex.tv and a server at one address; pass it on with `env: {HOLYARRS_PLUGIN_SETTING_PLEX_URL: p.url, TASTE_PLEXTV_BASE: p.url}`. `library` and `movies` are what is there and was watched, `accounts: {ada: {movies: [...]}}` others who may use the server, with what they watched. `p.type('ada', code)` types the code as that account. `also: [other]` adds a second server, `typed`, `machine`, `token`, `near`, `name` and `ways` are for special cases. For servers that Plex names: `tls: certificate(dir, names)` for https (needs `openssl`), and `box: false` for a plex.tv without a server of its own.
- **`testdata/movies/<number>.json`**: more than 100 movies as HolyArrs sends them, fetched with `tools/devhost/fetch-shows.mjs`. Without a date a film has no `year`. `99000001` is made up and isn't out yet, `13155` has the keyword `sequel` but no series, `1396` has the number of a show. `testdata/movie-groups.json` sorts them, by id: robots, space, crime and so on; `matrix` and `future` are whole series.
- **`both`** in `testdata/people.json` has answers on both sides. `real({people: 'both'})` starts with them. The other people stay as they are: their picks are compared with those in `testdata/picks-shows-only.json`.
