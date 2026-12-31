# Pennywise shadcn/ui prototype

Run `npm ci` and `npm run build` here, then open `index.html` directly. The output embeds all assets. The prototype uses December 2026 sample data in memory and makes no API calls.

Select a transaction to edit it. Changes affect the budget until reload. The automation switches only demonstrate their visual states.

Components in `ui/` come from the [shadcn/ui New York v4 registry](https://ui.shadcn.com/r/styles/new-york-v4/button.json) with local utility imports.

## Transaction listing using the app source

Run `npm run listing` with both this folder's dependencies and the existing `react-frontend` dependencies installed. Open [listing/index.html](listing/index.html). This separate target imports the actual page, desktop and mobile lists, navbar and styles from the app. It uses the app's web fonts with its system fallback.

The build substitutes shadcn controls in the list and local fixtures for API and store calls. Try Filters, search, pending approval, desktop inline editing and bulk actions. Transactions reset on reload. Navigation, chat, adding expenses, bill upload and detail views are outside this listing preview.
