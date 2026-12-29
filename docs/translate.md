# Add or fix a language

Every text is in `internal/lang/<code>/`, one folder per language, with the same files as `internal/lang/en/`. What a language doesn't have yet is shown in English, so a translation can start small. `go run ./tools/words` says how much there is in all. You need [Go 1.27](https://go.dev/dl/) and a text editor. To fix a single text, change it in its file and go on with step 4.

1. **Find the code** of your language in `internal/lang/languages.json`. These are HolyArrs' own 100. The examples below use `de`.
2. **Start:** `go run ./tools/words start de` writes everything that is missing into `internal/lang/de/`, in English, one text on a line.
3. **Translate** what is to the right of the colon, never the key on the left. `go run ./tools/words de` lists what is missing, with notes: what a word means, where it stands, how many letters fit. The same notes are in `internal/lang/notes.json`. If you'd rather leave a text in English for now, delete its line.
4. **Check:** `go run ./tools/words de` also says what is wrong. When it says nothing more, `go test ./internal/lang/...` passes too.
5. **Look at it:** `node tools/devhost/fake.mjs` prints an address with a made-up person's page. Open it, go to My shows and pick your language with the button that shows a globe. After changing a text, load the page again. With headless Chromium installed, `node test/page/pretend.mjs de` opens every view in your language, says whether anything is cut off, and saves pictures to `build/shots/`.
6. **Send it** as a pull request. For a single wrong text an [issue](https://github.com/grandfso/holy-taste/issues) will do: say which language, what it says now and what it should say.

## What to watch for

- **The most natural short wording comes first.** Write what a friendly streaming app says in your language, informally where such apps do. Translate what is meant, not word by word. If you would never say it aloud, look for something else.
- **Where your language forces a gender,** take the masculine, or whatever such apps normally use in it. In Polish "Seen it" is "Już widziałem". Don't bend a sentence to get around it, and never write both with brackets or slashes, such as "widziałem/am".
- **What HolyArrs has too is called what HolyArrs calls it,** whatever you would have chosen. See below.
- **`{name}`, `{n}` and the like** are filled in later. Keep them exactly as they are, and put them wherever your language wants them. `{app}` is the addon's name: never write the name out.
- **Plurals:** where English has `.one` and `.other`, your language may have other forms, such as `.few` and `.many`. `start` has written all that it needs, and `go run ./tools/words de` says which numbers each is for. Where a form is for one number only, such as 1, you may leave out `{n}` and write "one season".
- **Movies have texts of their own** where a text would read differently about them. They have the same name with `.movie` behind it: `first.tap` is about shows, `first.tap.movie` about movies. Translate each by itself. Endings and genders may differ, so don't only swap the word.
- **Short means short.** Buttons have little room. The notes say how much, and the check counts.
- **No code and no invisible marks.** Languages from right to left need nothing special: the page turns itself around, and keeps names in their own direction.
- **The same as in English?** The check thinks you forgot it. If it is meant that way, as "Film" is in Polish, add its key to your language in `internal/lang/same.json`.
- **The name** stays the same in every language. If yours needs its own, add `"app.name"` to `app.json`.

## HolyArrs' own words

This page is a part of HolyArrs for the person who uses it. So a request, "Ready to watch" or "In your library" must read as it does everywhere else there, and a menu or a field that a text sends people to must be named exactly as they see it.

HolyArrs' translations are public. Get them next to this folder, never into it, and compare:

```sh
git clone https://github.com/HolyArrs/HolyArrs-Languages ../HolyArrs-Languages
go run ./tools/words terms ../HolyArrs-Languages/languages de
```

- First come the words that differ. Take HolyArrs' word, unless yours only has another ending, or stands for something else.
- At the end come names of places that are wrong, such as the field "Also allow your own server". Put in the name HolyArrs has, letter for letter. In quotes, or in a row with commas, it needs no other ending.
- `docs/glossary.md` in there says how HolyArrs speaks in ten languages.

**Take single words and the names of buttons and places only.** HolyArrs' translations are under the AGPL and this addon is under the MIT licence, so don't copy sentences, and don't add its files or lists made from them to this repo. Which of our texts correspond to which of HolyArrs' is in `internal/lang/holyarrs.json`: only names of texts, no words.

## What stays English

- The thanks to IMDb at the bottom of For you (`imdb.courtesy`). IMDb asks for exactly these words, so leave that line as it is.
- Names and descriptions of movies and shows come from HolyArrs, in your language where HolyArrs has them.
- A note is understood in English only: "too slow" counts, the same in another language is simply kept. So don't promise more in the texts about notes.
- What HolyArrs itself says after a request, such as why it was refused.
- The label of our own setting, "Plex address". It comes from `holyarrs-plugin.json`, which has one language.
- The addon's card in HolyArrs comes from `holyarrs-plugin.json`. HolyArrs translates the description itself once the addon is in its list.
