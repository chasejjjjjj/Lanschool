# How to actually run web-gta (why the downloaded file doesn't work)

You can't just download `index.html` from [Sir-Teo/web-gta](https://github.com/Sir-Teo/web-gta) and double-click it. That file is a **source template**: it has `%BASE_URL%` placeholders that only get filled in during a build, and it loads TypeScript files that no browser can run. On top of that, the game needs about **900 MB of world, model and audio files** that live in the repo's `public/` folder, and browsers refuse to load module scripts and `fetch()` game files from a `file://` page — everything must be served by a web server.

There are two ways to play it for real:

## Option 1 — play it online (easiest, nothing to install)

The repo automatically publishes a ready-built copy to GitHub Pages:

**http://teozeng.dev/web-gta/**

Open that, press play. Works on a laptop or a phone. Note: this is the owner's live copy — it does **not** have the pizza-freeze fix unless he merges it.

## Option 2 — run it on your own laptop, with the pizza-freeze fix

One-time setup: install [Node.js](https://nodejs.org) (the LTS version) and [Git](https://git-scm.com).

1. On the repo's GitHub page, click **Code → Download ZIP**, then unzip it.
   (Or `git clone https://github.com/Sir-Teo/web-gta.git` — same thing.)
2. In a terminal, inside the unzipped `web-gta` folder:
   ```
   npm install
   ```
   (downloads the build tools; needs internet, ~2 min)
3. Apply the pizza-freeze fix (from this repo's `web-gta-pizza-freeze-fix.patch`):
   ```
   git apply --unsafe-paths web-gta-pizza-freeze-fix.patch
   ```
   If you downloaded the ZIP and that command complains, this works instead:
   ```
   patch -p1 < web-gta-pizza-freeze-fix.patch
   ```
4. Build the game:
   ```
   npm run build
   ```
   This creates a `dist/` folder with the complete game (takes a few minutes — it copies the 900 MB of assets).
5. Serve it and play:
   ```
   npx serve dist
   ```
   Then open the address it prints (usually `http://localhost:3000`) in your browser. Every time you want to play again, repeat just this step — the build stays good.

To update to a newer version of the game later, re-download the ZIP, redo steps 2–4, and play.

## Quick recap

| What you tried | Why it fails | What works |
| --- | --- | --- |
| Downloaded `index.html`, double-clicked | It's a source template + needs 900 MB of assets + browsers block `file://` | Play at teozeng.dev/web-gta, or build locally and serve `dist/` |
