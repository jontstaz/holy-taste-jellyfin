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

**Needs:** HolyArrs **1.4.26 or newer**, on Linux or in Docker.

With **Plex**, **Jellyfin** or **Scrob** — any of them, alone or together — it reads what was watched and rated from one or several servers, and keeps up. **It never changes anything there.** What you watched on any of them counts, so nothing you have already seen is suggested again. Without any of them, tap a few titles you loved to start.

In HolyArrs, open **Add-ons**, **Plugins**, find this addon in the list and press **Install**. Then on its card:

1. **Can access** tab: under **Its pages**, switch on **In the sidebar**.
2. Open the page from the menu and press **Connect Plex**, and type the short code at [plex.tv/link](https://plex.tv/link). With Jellyfin or Scrob instead, see below.
3. The page now shows the servers it found and one line to copy. Paste that on the addon's **Choices** tab, under **Also allow your own server**, and press **Save**. HolyArrs lets addons reach your own servers only when you say so.

That's all. Only you do step 3, and only again if a server gets a new address: the page then shows the new line.

**With Jellyfin instead?** Enter its address in the addon's **Settings**, by name, as HolyArrs reaches it: `http://jellyfin:8096`. A bare number such as `192.168.1.5` doesn't work in HolyArrs' addons; with several servers, commas between. Allow the same name and port on the **Choices** tab, under **Also allow your own server**: `jellyfin:8096`. Then press **Connect Jellyfin** and type the code it shows in Jellyfin: in its app or at its sign-in screen, choose **Quick Connect**. Quick Connect has to be on in Jellyfin, under **Dashboard**, **General**. A favorite in Jellyfin counts as loved.

**With Scrob too?** Scrob is a self-hosted watch-history tracker that gathers what you watched from Plex, Jellyfin, Trakt, Simkl and more. It can be connected beside Plex or Jellyfin, or on its own. Enter its address in the addon's **Settings**, by name: `http://scrob:7330`, and allow the same name and port on the **Choices** tab, under **Also allow your own server**: `scrob:7330`. Then press **Connect Scrob**: the page shows a code and a link. Open the link (your Scrob's `/link` page, the code already in it), sign in, and approve the device. What you watched and how you rated it come in, so nothing you have already seen is suggested again.

**No Plex, Jellyfin or Scrob?** Skip steps 2 and 3. Connect later through the button about your media server in **My shows** or **My movies**.

**Several servers?** All servers of your Plex account are in that one line, a seedbox too. Servers that others share with you are left out, unless you have none yourself. Your Plex key is never sent over the internet in the clear.

**"Not found"?** Then nothing answers at the addresses Plex gives for a server. Some routers hide Plex's own names for servers at home, and Plex in Docker may give an address that only works inside its container. Enter the address in the addon's **Settings** yourself, by name, as HolyArrs reaches it: `http://plex:32400`, with commas between several. Bare numbers (`192.168.1.5`) don't work in HolyArrs' addons. Allow the same name and port on the **Choices** tab: `plex:32400`. What you enter there replaces what Plex says, so enter all your servers.

## Let others in

At first, only the owner can open the page. On **Can access**, under **Its pages**, change **Only me** to **Everyone signed in**. Everyone gets their own taste, and can start by tapping titles they loved or connect their own Plex account, Jellyfin user or Scrob account. For Plex they only type the code, and get the servers you use, as far as they're shared with them. For Jellyfin and Scrob they use the address you entered in the settings.

HolyArrs tells the addon who opened the page, so everyone gets their own at once, and nobody can see or change what someone else answered. Only whoever runs the server can: see [Privacy and data](#privacy-and-data).

Movies or Shows hidden from someone in HolyArrs are hidden here too. That needs HolyArrs 1.5.0, the first to tell addons about it.

## What it can't do

- **Not made for kids.** Picks don't follow HolyArrs' age limits. Under **Its pages**, HolyArrs also offers **Everyone, kids too**, which would open the page to kids' accounts as well. Choose **Everyone signed in** instead.
- **Skip sign-in on my local network:** when on, everyone at home shares one taste.
- **4K, for the owner only:** when requesting, everyone can choose from the qualities the owner allows them in HolyArrs, with nothing to set up here. But HolyArrs treats the owner's clicks on an addon's page as the addon's own, so the owner doesn't see its built-in **4K** there. **More options in HolyArrs**, in the same window, leads to it.
- **Shared Plex accounts:** Plex for non-owners was only tried with a pretend Plex so far, not a real shared account.
- **Emby:** not yet.

## Privacy and data

- **No AI, no statistics, no tracking.** What it learns stays on your server.
- **Your notes** stay there too. Simple English ones, such as "too slow", already steer your picks. Others, such as "I can't stand this actor", are only kept for now. The idea is to let you connect your own AI agent one day, which could understand them. That isn't built yet, and it would be your choice.
- **What it talks to:** your HolyArrs, your Plex and `plex.tv` for sign-in and to find your servers, your Jellyfin, your Scrob, `image.tmdb.org` for posters, and `datasets.imdbws.com` once a week for IMDb's ratings list. Titles are looked up at home, so IMDb never learns which they are.
- **Accounts:** it asks HolyArrs which accounts there are. When one was removed or switched off, its Plex and Jellyfin sign-ins are deleted here, and its answers stay. That list has everyone's name, but no name is kept. HolyArrs shows this under **Can see requests**.
- **Saved as plain files:** answers, notes and media server sign-ins aren't encrypted, so whoever runs the server can read them. HolyArrs encrypts its own keys, but gives addons only an ordinary folder.
- **Removing the addon deletes everything it saved, for everyone.** Stopping or updating keeps it.

## Languages

Available in **HolyArrs' 100 languages**. English and Polish were checked by someone who speaks them. The rest were translated by AI. Corrections are welcome: [docs/translate.md](docs/translate.md) says how.

## Questions and bugs

Open an [issue](https://github.com/grandfso/holy-taste/issues). Leave out Plex and Jellyfin tokens and anything private, issues are public.

## For developers

**All the code was written by AI: Claude and Gemini.** A person decided what it should do, and uses it on their own server. There is no AI in the addon itself.

Built with Go 1.27 and Node 22; `test/all.sh` runs every check. Docs: [docs/contract.md](docs/contract.md) (how parts fit together), [docs/install-dev.md](docs/install-dev.md) (building and trying it) and [docs/translate.md](docs/translate.md) (adding or fixing a language).

## Thanks and licence

Free, **MIT licence** ([LICENSE](LICENSE)). Not made by HolyArrs, Plex, IMDb or TMDB.

Information courtesy of IMDb (https://www.imdb.com). Used with permission.

IMDb gives its list of ratings away for personal, non-commercial use only.

Titles and posters come from TMDB, through HolyArrs. This addon is not endorsed or certified by TMDB.
