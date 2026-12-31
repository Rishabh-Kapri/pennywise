import { build } from "esbuild";
import { readFileSync, writeFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
const css = execFileSync(
  "node_modules/.bin/tailwindcss",
  ["-i", "style.css", "--minify"],
  { encoding: "utf8" },
);
const js = (
  await build({
    entryPoints: ["main.jsx"],
    jsx: "automatic",
    bundle: true,
    minify: true,
    write: false,
    loader: { ".svg": "dataurl" },
  })
).outputFiles[0].text;
const font = readFileSync(
  "node_modules/@fontsource-variable/geist/files/geist-latin-wght-normal.woff2",
).toString("base64");
writeFileSync(
  "index.html",
  `<!doctype html><html lang="en"><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Pennywise · shadcn/ui</title><style>@font-face{font-family:Geist;src:url(data:font/woff2;base64,${font});font-weight:100 900}${css}</style><body><div id="root"></div><script>${js.replaceAll("</script", "<\\/script")}</script></body></html>`,
);
