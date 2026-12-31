import { build } from "../../../react-frontend/node_modules/vite/dist/node/index.js";
import { readFileSync, writeFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
const app = resolve("../../react-frontend");
const here = resolve("listing");
const read = (p) => readFileSync(app + "/" + p, "utf8");
// Redirect only the standalone build. Keep the real page, table, mobile list and navbar.
const adapters = {
  listings: [
    "useTransactionList",
    "useBulkSelection",
    "useTransactionFacets",
    "useTransactionSaves",
    "useTransactionRoute",
    "useFilteredTotals",
    "useOpenTransaction",
    "transactionSlice",
    "TransactionDetailPanel",
    "Bills",
    "MobileTransactionDetail",
    "useAccountProfile",
    "useAlerts",
    "useReviewInbox",
    "useMyInvites",
    "slots",
    "hooks",
    "budgetSlice",
    "authSlice",
    "tagSlice",
  ],
  controls: [
    "AccountDropdown",
    "PayeeDropdown",
    "CategoryDropdown",
    "TagFilterDropdown",
    "DateDropdown",
    "SelectBox",
  ],
};
const plugin = {
  name: "listing-preview",
  enforce: "pre",
  resolveId(source, importer) {
    if (!importer?.startsWith(app + "/src/")) return;
    const name = source.split("/").at(-1);
    for (const [module, names] of Object.entries(adapters)) {
      if (names.includes(name)) return here + "/" + module + ".jsx";
    }
    if (
      source === "@/components/common" &&
      importer.includes("/transactions/components/")
    )
      return here + "/controls.jsx";
  },
  transform(code, id) {
    if (id.endsWith("/bankLogos.ts")) {
      const logos = Object.fromEntries(
        ["hdfc", "sbi", "icici"].map((bank) => [
          bank,
          "data:image/svg+xml;base64," +
            Buffer.from(
              read("public/bank-logos/" + bank + "-mark.svg"),
            ).toString("base64"),
        ]),
      );
      return code.replace(
        /export const bankLogoUrl[^;]+;/,
        "export const bankLogoUrl = bank => (" +
          JSON.stringify(logos) +
          ")[bank.id];",
      );
    }
    if (
      /\/(TransactionHeader|InlineEditor|TransactionFilterPanel)\.tsx$/.test(id)
    )
      return (
        'import {Input} from "' +
        resolve("ui/input.tsx") +
        '";\n' +
        code.replaceAll("<input", "<Input")
      );
    if (id.endsWith("/TransactionMobile.tsx"))
      return code.replace("setActiveIndex(index);", "");
    if (id.endsWith("/ThemeProvider.tsx"))
      return code.replaceAll("pennywise-theme", "pw-listing-sample-theme");
  },
};
const result = await build({
  root: app,
  configFile: false,
  css: { modules: { generateScopedName: "pw-[name]__[local]" } },
  envFile: false,
  publicDir: false,
  plugins: [plugin],
  logLevel: "error",
  resolve: {
    dedupe: ["react", "react-dom"],
    alias: {
      "@phosphor-icons/react": app + "/node_modules/@phosphor-icons/react",
      "react-router-dom": app + "/node_modules/react-router-dom",
      "@": app + "/src",
    },
  },
  esbuild: { jsx: "automatic" },
  build: {
    write: false,
    cssCodeSplit: false,
    rollupOptions: {
      input: here + "/entry.jsx",
      output: { format: "iife", inlineDynamicImports: true },
    },
  },
});
const js = result.output.find((f) => f.type === "chunk").code;
const css = result.output.find((f) => f.fileName.endsWith(".css")).source;
const controls = execFileSync(
  "node_modules/.bin/tailwindcss",
  ["-i", "listing/theme.css", "--minify"],
  { encoding: "utf8" },
);
const fonts = read("index.html")
  .match(/@font-face\s*\{[^}]+\}/g)
  .join("\n");
const skins = readFileSync(here + "/skins.css", "utf8");
writeFileSync(
  here + "/index.html",
  `<!doctype html><html lang="en"><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Pennywise · Transactions</title><style>${fonts}${controls}${css}${skins}</style><body><div id="root"></div><script>${js.replaceAll("</script", "<\\/script")}</script></body></html>`,
);
