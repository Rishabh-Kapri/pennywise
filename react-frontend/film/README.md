# Product film

A silent film of the app (`out/wide.mp4`, and `out/tall.mp4` for phones), drawn in a browser frame by frame. No page plays it.

- `film.js` is the whole film as `render(t)`: cuts (`CUT`), camera (`shots`), captions, cursor.
- `screens/` holds the app's own screens as DOM snapshots with a made-up budget (`dark-*` 1440×900, `phone-*` 900×943). They don't follow the app: recapture them when a filmed screen changes much.
- The email card and its steps are drawn in `film.html`; the step names are the message pipeline's.

Watch it: serve this folder (`npx vite film`) and open `film.html?play`, with `&f=tall` for the phone cut.

Render it, about a minute each: `FFMPEG=/path/to/ffmpeg node film/render.mjs wide` (or `tall`).

The fonts aren't in the repo: GT Walsheim Pro is a commercial font. Put your licensed copies here as `font400.woff2` and `font700.woff2` before rendering.
