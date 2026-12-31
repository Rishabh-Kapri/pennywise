// node film/render.mjs [wide|tall] : draws every frame of film.html and encodes film/out/<name>.mp4 and its poster.
// Needs ffmpeg (FFMPEG=/path/to/ffmpeg) (screens/ holds the app's screens as DOM snapshots).
import { chromium } from '@playwright/test';
import { spawn } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const here = path.dirname(fileURLToPath(import.meta.url));
const format = process.argv[2] === 'tall' ? 'tall' : 'wide';
const [width, height] = format === 'tall' ? [1080, 1350] : [1920, 1200];
const FPS = 60, WORKERS = Number(process.env.WORKERS || 8), ffmpeg = process.env.FFMPEG || 'ffmpeg';
const out = path.join(here, 'out');
mkdirSync(out, { recursive: true });

const browser = await chromium.launch({ args: ['--allow-file-access-from-files'] });
const open = async () => {
  const page = await browser.newPage({ viewport: { width, height } });
  page.on('pageerror', (e) => { throw e; });
  await page.goto(`file://${here}/film.html?f=${format}`);
  const { DURATION } = await page.evaluate(() => window.ready);
  return { page, duration: DURATION };
};
const pages = await Promise.all(Array.from({ length: WORKERS }, open));
const total = Math.round(pages[0].duration * FPS);

const enc = spawn(ffmpeg, ['-y', '-loglevel', 'error', '-f', 'image2pipe', '-c:v', 'mjpeg', '-framerate', String(FPS), '-i', '-',
  '-vf', 'scale=in_color_matrix=bt601:in_range=full:out_range=tv:out_color_matrix=bt709:flags=lanczos+accurate_rnd+full_chroma_int,format=yuv420p', '-c:v', 'libx264', '-preset', 'medium', '-crf', '22', '-tune', 'animation',
  '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-movflags', '+faststart', path.join(out, `${format}.mp4`)], { stdio: ['pipe', 'inherit', 'inherit'] });
const encoded = new Promise((ok, no) => enc.on('close', (code) => (code ? no(new Error(`ffmpeg ${code}`)) : ok())));

// Workers draw frames out of order; they are written in order, a short way behind.
const ready = new Map();
let next = 0, written = 0;
const flush = async () => {
  while (ready.has(written)) {
    const frame = ready.get(written);
    ready.delete(written++);
    if (!enc.stdin.write(frame)) await new Promise((r) => enc.stdin.once('drain', r));
  }
};
let writing = Promise.resolve();
await Promise.all(pages.map(async ({ page }) => {
  for (let f = next++; f < total; f = next++) {
    await page.evaluate((t) => window.render(t), f / FPS);
    ready.set(f, await page.screenshot({ type: 'jpeg', quality: 97 }));
    writing = writing.then(flush);
    if (ready.size > 120) await writing;
  }
}));
await writing;
enc.stdin.end();
await encoded;
// The poster is a still from the film, for reduced motion and while it loads.
await pages[0].page.evaluate(() => window.render(22.4));
await pages[0].page.screenshot({ type: 'jpeg', quality: 82, path: path.join(out, `${format}.jpg`) });
await browser.close();
console.log(format, total, 'frames');
