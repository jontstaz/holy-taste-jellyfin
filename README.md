# Holy Taste

<img src="icon.svg" width="112" align="right" alt="">

A free [HolyArrs](https://github.com/HolyArrs/HolyArrs) addon that learns what you love instead of pushing what is popular. Every pick says why it is there, such as "Because you loved Severance".

![For you on a computer: one big pick with "Because you loved", the four answers, and rows below](docs/pictures/for-you.jpg)

## What you get

Its own page in HolyArrs, with a **Shows** and **Movies** switch at the top. Everyone on your server can have their own answers, list, picks and language. Both sides share three tabs:

- **For you:** today's picks, one at a time, big, with the IMDb rating. One tap answers. Rows below stay the same all day; tomorrow brings new ones.
- **Want to watch:** your list. Over five titles, it opens with up to four to watch next: **Best match**, **More of the same** (like something watched lately), **Something different** (a change from lately), and **Waiting a while** (a month or more on the list). Apart from the best match, titles already on your server come first. Each reason only shows when it is true, and **Show all** opens the whole list.

![Want to watch with up to four titles to watch next](docs/pictures/want-to-watch.jpg)

- **My shows** and **My movies:** everything watched or rated. Change a rating, write a note, or bring back something you said no to.

![My shows with ratings](docs/pictures/my-shows.jpg)

## How your answers work

| Answer | What happens |
|---|---|
| **Want to watch** | Goes on your list. Similar ones come up a little more. **Nothing is requested or downloaded.** |
| **Seen it** | Say how it was: didn't like, liked or loved. Teaches it the most. |
| **Not now** | Passes for today, may return another day, changes nothing about your taste. |
| **Not for me** | Not suggested again. Similar ones come up less. A gut feeling is enough. |

A request is only sent when you press **Request** (for a show, you choose the seasons; HolyArrs handles approval and limits). After a show stopped halfway, or finished unrated, it asks how it was, and after a movie from the day after. Every answer can be undone right away, and changed later.

<img src="docs/pictures/phone.jpg" width="560" alt="For you and Want to watch on a phone, side by side">

## How it picks

It looks for titles people tend to like with the ones you love. It compares themes, age, length, animated or not, and IMDb's audience ratings with your favourites.

- **Under 7 on IMDb**, a title must fit very well to appear.
- **Your answers decide what counts.** Don't mind old movies? You get old movies.
- **Movies and shows learn from each other.** Movies still count most for movies, and shows for shows.
- **Film series come in order:** part two once part one is seen or rated. Movies not out yet aren't suggested.

## Set it up

**Needs:** HolyArrs **1.4.21 or newer**, on Linux or in Docker.

With **Plex**, it reads what was watched and rated from one or several servers, and keeps up. **It never changes anything in Plex.** Without Plex, tap a few titles you loved to start.

In HolyArrs, open **Add-ons**, **Plugins**, find this addon in the list and press **Install**. Then on its card:

1. **Settings:** enter your **Plex address** by name, as HolyArrs reaches it: `http://plex:32400`. Bare numbers (`192.168.1.5`) don't work in HolyArrs' addons.
2. **Choices** tab: under **Also allow your own server**, add the same name and port: `plex:32400`. Until then, HolyArrs blocks the connection.
3. **Can access** tab: under **Its pages**, switch on **In the sidebar**.
4. Open the page from the menu, press **Connect Plex**, and type the short code at [plex.tv/link](https://plex.tv/link).

**No Plex?** Step 3 only. Connect later via **Plex is not connected** in **My shows** or **My movies**.

**Several servers?** Separate addresses with commas in step 1, allow each in step 2, and sign in once. A remote server (such as a seedbox) also needs its secure name allowed (`1-2-3-4.abc123.plex.direct:32400`, shown in the Plex window after sign-in). Your Plex key is never sent over the internet in the clear.

## Let others in

At first, only the owner can open the page. On **Can access**, under **Its pages**, change **Only me** to **Everyone signed in**. Everyone gets their own taste, and can connect their own Plex or start by tapping titles they loved.

**How it knows who is looking.** HolyArrs doesn't tell addons who has their page open, so this one has to work it out:

- **The owner** is always recognised.
- **Anyone who has requested something in HolyArrs** is recognised by that: the page asks HolyArrs for "my requests" and sees whose they are.
- **Everyone else** is asked "Who are you?" and taps their name. An addon's page can't remember that, so it asks on every visit until their first request.

On a server with many people, that list of names gets long. Only HolyArrs can fix this properly, and asking them for it is on our list.

## What it can't do

- **Tastes aren't locked away from each other,** because HolyArrs doesn't tell addons who is looking. Someone can tap another name, and someone who knows how could read or change another person's answers. Only let in people you trust with that. Two things stay safe: **Plex keys never reach the page**, and **requests always count for the person really signed in**.
- **Not made for kids.** Picks don't follow HolyArrs' age limits. Under **Its pages**, HolyArrs also offers **Everyone, kids too**, which would open the page to kids' accounts as well. Choose **Everyone signed in** instead.
- **Skip sign-in on my local network:** when on, everyone at home shares one taste.
- **4K, for the owner only:** when requesting, everyone can choose from the qualities the owner allows them in HolyArrs, with nothing to set up here. But HolyArrs treats the owner's clicks on an addon's page as the addon's own, so the owner doesn't see its built-in **4K** there. **More options in HolyArrs**, in the same window, leads to it.
- **Shared Plex accounts:** Plex for non-owners was only tried with a pretend Plex so far, not a real shared account.
- **Jellyfin and Emby:** not yet.

## Privacy and data

- **No AI, no statistics, no tracking.** What it learns stays on your server.
- **Your notes** stay there too. Simple English ones, such as "too slow", already steer your picks. Others, such as "I can't stand this actor", are only kept for now. The idea is to let you connect your own AI agent one day, which could understand them. That isn't built yet, and it would be your choice.
- **What it talks to:** your HolyArrs, your Plex, `plex.tv` for sign-in, `image.tmdb.org` for posters, and `datasets.imdbws.com` once a week for IMDb's ratings list. Titles are looked up at home, so IMDb never learns which they are.
- **Account names:** read for "Who are you?", kids' accounts included. HolyArrs shows this under **Can see requests**.
- **Saved as plain files:** answers, notes and Plex sign-ins aren't encrypted, so whoever runs the server can read them. HolyArrs encrypts its own keys, but gives addons only an ordinary folder.
- **Removing the addon deletes everything it saved, for everyone.** Stopping or updating keeps it.

## Languages

Available in **HolyArrs' 100 languages**. English and Polish were checked by someone who speaks them. The rest were translated by AI. Corrections are welcome: [docs/translate.md](docs/translate.md) says how.

## Questions and bugs

Open an [issue](https://github.com/grandfso/holy-taste/issues). Leave out Plex tokens and anything private, issues are public.

## For developers

**All the code was written by AI: Claude and Gemini.** A person decided what it should do, and uses it on their own server. There is no AI in the addon itself.

Built with Go 1.27 and Node 22; `test/all.sh` runs every check. Docs: [docs/contract.md](docs/contract.md) (how parts fit together), [docs/install-dev.md](docs/install-dev.md) (building and trying it) and [docs/translate.md](docs/translate.md) (adding or fixing a language).

## Thanks and licence

Free, **MIT licence** ([LICENSE](LICENSE)). Not made by HolyArrs, Plex, IMDb or TMDB.

Information courtesy of IMDb (https://www.imdb.com). Used with permission.

IMDb gives its list of ratings away for personal, non-commercial use only.

Titles and posters come from TMDB, through HolyArrs. This addon is not endorsed or certified by TMDB.
