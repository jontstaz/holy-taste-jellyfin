# Install it from this folder

HolyArrs runs unsigned addons in developer mode, in the same sandbox and with the same questions as any other addon. You need to be the owner. In the commands, `holyarrs` is the name of the container; `1000` is its `PUID` and `PGID`.

## 1. Build

```sh
./build-dev.sh
```

This needs Go 1.27 and Node, and makes two files in `build/taste/`: `plugin` and `holyarrs-plugin.json`. For a server with an ARM processor use `GOARCH=arm64 ./build-dev.sh`.

## 2. Copy the files in

They belong in `/config/plugins/_dev/taste/`. The HolyArrs image has no shell, so they go in as an archive that already has the right owner:

```sh
tar -c --owner=1000 --group=1000 --mode=u=rwX,go=rX --transform='s,^\.,_dev/taste,' \
    -C build/taste ./holyarrs-plugin.json ./plugin | docker cp - holyarrs:/config/plugins
```

HolyArrs keeps running, nothing needs a restart. If `/config` is a folder on the host you can also copy the two files there. Copy real files, links are refused.

## 3. Install

1. In HolyArrs, open **Add-ons**, **Plugins**, then the **+** button, **Build with code**, **Turn on developer mode**.
2. The addon shows up with an **Unsigned** tag. Press **Install from folder**. It starts at once, without a question; the tab **Can access** on its card says what it may do.
3. Go on with "Set it up" in the [README](../README.md#set-it-up).

Developer mode has to stay on: switching it off stops the addon.

## Update

1. Build, then copy the two files in again, with the same commands as above. The old build runs on until you reload.
2. Open **Add-ons**, **Plugins**. When the version number is a new one, the addon's tile has an **Update** button: press it. With the same number, open the addon's card and press **Reload**. Both do the same. If the new build wants nothing more than the old one, it is running now, and you are done.
3. If it wants more, HolyArrs says "This plugin asks for more access: approve it on the Plugins page" and stops the addon until you agree. The card is already on the **Choices** tab, where the new part is listed, such as **Connect to datasets.imdbws.com**. Press **Approve new access**. The new build starts by itself, no second Reload is needed.

Answers, notes, the list, requests, the settings and what stands under **Also allow your own server** all stay. A page that was open during the update is still the old one until you open it anew.

## Earlier ratings

Your own ratings of shows from somewhere else can come in once. This is only for shows, and only for the owner. Write them into a file called `import.json`:

```json
[
  {"name": "Breaking Bad", "tmdb": 1396, "imdb": "tt0903747", "rating": 9},
  {"name": "Friends", "tmdb": null, "imdb": "tt0108778", "not_for_me": true}
]
```

Ratings go from 1 to 10: 9 and 10 mean loved, 6 to 8 liked, 5 and under didn't like. Every line needs a name, because that is what the list shows, and one of the two ids. Put the file in the addon's data folder, after installing it:

```sh
tar -c --owner=1000 --group=1000 --mode=600 import.json | docker cp - holyarrs:/config/plugins/taste/data
```

Then open the page. On a first visit the list is offered right away. Later it is in the window about Plex, also without Plex: open **My shows** and press the button that says how Plex is doing. Nothing is added until you press **Add them**. A show you already answered keeps its answer.

## When something is wrong

`docker logs holyarrs 2>&1 | grep 'plugin taste'` shows what the addon wrote, and each call it made to HolyArrs. The log holds no names of movies, shows or people, and no ratings.

| What you see | What to do |
|---|---|
| "This page didn't load" | The addon is starting or stopped. Look at its card and at the log |
| "That didn't work" each time you open it, and nothing else | HolyArrs doesn't say who is looking, so nobody's answers are shown. It does from 1.4.26 on: update it |
| It can't reach Plex | Open **My shows** or **My movies**, press the button about Plex, then **What to do** beside the server. HolyArrs' own log knows the reason: `docker logs holyarrs 2>&1 \| grep 'blocked taste'`. "not on its list" or "port not allowed": add the name and port under **Also allow your own server**. "name not found": HolyArrs must know that name, for example by being in the same Docker network. "could not connect": Plex isn't running there |
| It can't reach Jellyfin | Enter its address in the addon's **Settings** (a name and port, such as `http://jellyfin:8096`), allow that name and port under **Also allow your own server**, and press **What to do** beside the server in the button about your media server. "Quick Connect is turned off": turn it on in Jellyfin under **Dashboard**, **General** |
| It can't reach Scrob | Enter its address in the addon's **Settings** (a name and port, such as `http://scrob:7330`), allow that name and port under **Also allow your own server**, and press **What to do** beside the server. Approve the code at your Scrob's `/link` page (the link in the window has the code in it) |
| No picks at all | HolyArrs itself can't look up movies or shows. Try its own search |
| No switch between **Shows** and **Movies** | One of them is switched off in HolyArrs |
| No ratings from IMDb | HolyArrs must let the addon reach `datasets.imdbws.com`. HolyArrs needs about 2 seconds to find the IMDb id of each movie or show, so they come in bit by bit, the cards first. If none come, look in the log for `could not get the IMDb ratings`; it tries again every hour |
| Earlier ratings don't show up | Wait a minute and open the page again. If they still don't, look in the log for `could not read the earlier ratings`: it says what is wrong with the file |

## Try it without your own server

`node tools/devhost/real.mjs spies` runs the built addon in a pretend HolyArrs and prints an address to open. The person is one of the made-up ones in `testdata/people.json`: `both` has answers about movies and shows. Leave it out to see the first visit. The page alone, with a made-up state, is `node tools/devhost/fake.mjs`.

`tools/lab/lab.mjs` runs a real HolyArrs in Docker, on this machine only. **Never point it at a real server.**

```sh
node tools/lab/lab.mjs up 1
node tools/lab/lab.mjs install build/taste 1
node tools/lab/lab.mjs clean 1     # takes the addon out and stops the copy
node tools/lab/lab.mjs down 1      # removes the copy
```

Clean a copy instead of making a new one each time. A new HolyArrs signs up with HolyArrs' metadata server, and that takes only a few from one address before it makes you wait.

## Tests

| Command | What it runs | Needs |
|---|---|---|
| `test/all.sh` | the Go tests and every page test, in under two minutes | Go, Node, headless Chromium |
| `test/all.sh line want` | only these tests from `test/page/` | |
| `go test ./...` | the program | |
| `node test/page/line.mjs` | one page test | |
| `node test/lab/named.mjs` | connecting Plex without an address in a real HolyArrs: sign in, copy the line, paste it in HolyArrs' own window, in half a minute. A pretend Plex runs beside it, under a real `plex.direct` name | Docker, the internet, openssl |
| `node test/lab.mjs` | an update in a real HolyArrs, then the owner and five others on both sides, each with a browser of their own, in English and Polish, in about 6 minutes. A pretend Plex runs beside it | Docker, the internet |
| `node test/lab.mjs pl` | the same with the languages the other way round | the same |
| `node test/lab.mjs --long` | the same, and four more people who leave the page open for longer than 10 minutes, in about 16 minutes | the same |

The page tests take Chromium from Playwright's cache (`~/.cache/ms-playwright`), or from `CHROMIUM=/path/to/it`. Screenshots are in `build/shots/`, what they printed is in `build/test/`.
