<img src="app/icon.png" width="96" alt="">

# Spotify (for astraOS)

Spotify on [astraOS](https://github.com/tnuproject/astraos), drawn anew in Lyra, the language of astraOS, with
**Bubble Motion**.

> **Not affiliated with Spotify AB.** This is an unofficial app. Spotify AB neither made, approves nor
> supports it. Spotify and its logo are trademarks of Spotify AB; they are used here only to say which service the app shows.

## What it does

- **Your library**: playlists, liked songs, albums and artists, as they are in your account.
- **Search** for songs, artists, albums, playlists, podcasts and episodes, with suggestions while you type. An
  address of open.spotify.com can be pasted too.
- **Playing** with shuffle, repeat, queue, a large cover, the media keys and the player in the Control Center.
- **Devices**: the computer is one more device of your account (Spotify Connect). Music can go on in another room
  and come back.
- **Playlists**: make them, fill them, take songs out, delete them.
- English, Italian, German, Spanish, French and Portuguese.

## What one has to know

- **Premium is needed.** Spotify plays in other apps only with a Premium account. The app gets around neither that
  nor the advertising.
- Spotify offers no interface open to everybody with which an app on Linux may play its music by itself. This app does
  it with [go-librespot](https://github.com/devgianlu/go-librespot), a free player of Spotify Connect that Spotify
  did not make. **The terms of use of Spotify do not provide for that**: whoever uses the app decides that for
  themselves. When Spotify changes something, it may stop until there is a new version.
- **Songs may be refused.** Songs are locked, and since 2026 Spotify gives players that are not its own the keys for
  fewer and fewer accounts, also with Premium
  ([go-librespot #235](https://github.com/devgianlu/go-librespot/issues/235)). The app does not get around that. When it
  happens it says so and offers **Spotify's own web player** instead: it runs unseen in the Firefox of astraOS with a
  profile of its own, one signs in there once, in a window one can see, and the window of this app steers it like any
  other device. Firefox fetches Widevine by Google for that, which exists for Linux on x86-64 only. On ARM one can
  play on another device and steer it.
- You sign in on Spotify's own page, with a code (spotify.com/pair). The app never sees the password. What it gets
  is kept in `~/.local/share/spotify-for-astraos`, readable only by you.
- It downloads no music. Up to 1 GB of what was played is kept for a while in `~/.cache/spotify-for-astraos`, locked as
  Spotify sent it, and is useless without the account.
- Lyrics, following artists and saving albums are missing: go-librespot does not offer them.

## How it is made

- `app/src` is the app, in Lyra.
- `app/bin/engine.py` starts go-librespot, asks it, and tells the app what happens. go-librespot listens only on
  this computer, at a port that is another one every time.
- `app/bin/web` and the files beside it start Spotify's web player in the Firefox of astraOS, when one chooses that.
- Names and pictures of people, and the covers of playlists without one of their own, come from the pages that
  Spotify shows to everybody; for private playlists the cover is made from the first four albums in them.
- `engine/fetch.py` fetches go-librespot 0.10.8 as its makers published it, checks the sums, and collects the licences.

## Building

    python3 engine/fetch.py
    bash pack.sh OUT.apkg KEY

makes the package with the tool `apkg` of astraOS. There is nothing to compile.

## Licence

GNU GPL, version 3 or later. go-librespot is by devgianlu and contributors (GNU GPL 3); its licence and those of the
libraries in it are in the package, in `bin/LICENCES.txt`. The icon belongs to Spotify AB and is not covered by it.
