<img src="app/icon.png" width="96" alt="">

# Spotify (for astraOS)

Spotify on [astraOS](https://github.com/tnuproject/astraos): the official site, open.spotify.com, in a window of its
own, with **Bubble Motion**, the springs of astraOS.

> **Not affiliated with Spotify AB.** This is an unofficial app. Spotify AB neither made, approves nor
> supports it. Spotify and its logo are trademarks of Spotify AB; they are used here only to say which service the app shows.

## What it does

- It opens open.spotify.com in a window that looks and moves like the others of astraOS. What is pressed gives way
  and bounces back, and menus and dialogs grow out like bubbles. With reduced motion all of that is off.
- Sign-in, cookies and history are in the folder of this app, apart from the browser.
- The address is always to be seen, so that nobody has to guess where a password goes.
- The keys for play and pause, and the player in the Control Center of astraOS, work with it.

It adds no blocker, takes no advertising away, downloads nothing and gets around no protection: what one
sees is the site as Spotify serves it, under its terms.

**Sound needs Widevine**, a part by Google that Firefox fetches by itself when one presses play. It does not
exist for Linux on ARM: there one can browse and control other devices, but this computer stays silent.

## What it is made with

- **[Firefox](https://www.mozilla.org/firefox/)** by Mozilla (Mozilla Public License 2.0) shows the site. It
  is the one that astraOS brings along; it is not changed and not part of this package. `app/bin/web` starts
  it with settings and a profile of its own. Firefox is a trademark of the Mozilla Foundation.
- `app/bin/dress.cfg`, `window.css`, `page.css` and `DressChild.sys.mjs` are the window and the springs.
- `app/src` is the part in Lyra, which starts it all and has the page "App Info".

## Building

    bash pack.sh OUT.apkg KEY

makes the package with the tool `apkg` of astraOS. There is nothing to compile.

## Licence

GNU GPL, version 3 or later. The icon belongs to Spotify AB and is not covered by it.
