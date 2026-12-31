# AGENTS.md — android-frontend

Expo (SDK 54, RN 0.81) Android client mirroring `react-frontend`. Android only; iOS is off (`supportsTablet: false`, no ios config).

## Identity
- Package and scheme: `dev.pennywise.cloud` (`app.config.ts`). Google OAuth redirect is built by `expo-auth-session` (`LoginScreen.tsx`), not set in code; the Android OAuth client must register `dev.pennywise.cloud:/oauthredirect`.
- Env (`src/config/env.ts`, `EXPO_PUBLIC_*`): `EXPO_PUBLIC_API_URL` (default `http://10.0.2.2:5151/api`), `EXPO_PUBLIC_INGEST_URL` (default `http://10.0.2.2:5180/api`, emulator only, so every EAS environment that forwards SMS must set it), `EXPO_PUBLIC_GOOGLE_CLIENT_ID`, `EXPO_PUBLIC_ANDROID_GOOGLE_CLIENT_ID`. Template: `.env.example`.

## Commands
- `npm run typecheck` (`tsc --noEmit`)
- `npm test` (node strip-types runner over `test/`)
- `npm run android:dev` (Metro; needs a dev client already installed)
- Dev client: `npm run android` (local SDK) or `npx eas build --profile preview --platform android`
- **See it running:** `ops/android-lab/lab up`, then `lab app`: Android on a Fly Machine, with the demo budget and sample jobs ([ops/android-lab/README.md](../ops/android-lab/README.md)). Don't run an emulator on RK's computer. Run `lab down` when finished.
- Export check: `npx expo export --platform android --output-dir <dir outside repo>`
- `npm run lint` is broken: `eslint` is not a dependency and there is no ESLint config.

## OTA updates (EAS Update)

- **`dev` releases itself; don't publish it by hand.** `.github/workflows/android.yml` runs `scripts/releasePreview.mjs` on each push that touches the app. It compares the native code (`@expo/fingerprint`) with the commit of the newest preview APK of this `version`: the same means an OTA update to `preview`, no APK of this version means a new APK, and changed native code without a new `version` fails the run. So a native change needs `version` raised in `app.config.ts` in the same push. Needs the `EXPO_TOKEN` GitHub secret. Queued builds hand off to `android-completion.yml` on the default branch. Only a matching finished preview can resume on dev. Never put APK links in artifacts.
- **The APK link is private; the repo and its Actions logs are public.** Never print it. The script stores it in the dev API's `ANDROID_APK` Railway variable (and starts `workflow.yml` to redeploy the API when it changes; a deploy Railway starts itself builds from Git and fails, as `vendor/` isn't there), `GET /api/app/android` serves it to signed-in users except the demo account, and Settings → App shows "New APK available" to older preview APKs. Expo deletes APKs after 30 days; a new `eas build` of the same version is picked up by the next release run.
- `master` isn't automated. When pushing Android app changes to it, publish from the pushed commit with `--channel production --environment production` without waiting for another request. Check variables in the target environment, verify the published update group and report it. Follow the native compatibility rules below first.
- Build preview APKs only from a pushed commit: the release script checks that commit out.
- Expo account `rishabhkapri`, EAS project id `285e8ad2-57bb-47e7-85f4-331d05616208` (`app.config.ts`). Check login with `npx eas-cli whoami`. Preview APKs listen on channel `preview` with runtime = `version`; builds made before 2026-10-23 have no `expo-updates` and never receive updates.
- `expo-updates` with `runtimeVersion: { policy: 'appVersion' }`; build profiles map to channels (`preview` → `preview`, `production` → `production`). Don't switch to the fingerprint policy: the EAS-side `google-services.json` path differs from local, so the fingerprints never match and the EAS build fails in "Configure expo-updates".
- Ship JS/asset changes: `npx eas-cli update --channel preview --environment preview --message "…"`. Pass `--environment` so the `EXPO_PUBLIC_*` values come from EAS; they're inlined at bundle time, and a local `.env` would otherwise leak into the update.
- EAS resolves account-level (SHARED) variables *after* project ones, so a shared `EXPO_PUBLIC_*` silently overrides the project value. Before `eas update`, run `npx eas-cli env:list preview --format long` and check that each name appears once. A stray shared `EXPO_PUBLIC_ANDROID_GOOGLE_CLIENT_ID` (the web id) once broke sign-in ("Custom scheme URIs are not allowed for 'WEB' client type"). Undo a bad update with `npx eas-cli update:roll-back-to-embedded --channel preview --runtime-version <version> -p android`.
- From `0.1.1`, `updates.checkAutomatically` is `'NEVER'`: the native side never checks. On `preview`, JS does (`utils/autoUpdate.ts`): it downloads when the app opens or comes back, and restarts only on a return after 5 minutes to a tab with no sheet or editor open. A new full-screen form over a tab that isn't a `Sheet` must call `useHoldUpdates()`. Other channels update only from Settings → App → Check for updates (`features/settings/components/AppUpdates.tsx`). The `0.1.0` APK still checks on every launch and applies on the next cold start. Changing this setting is native config and needs a new APK.
- The app only accepts an update created *after* its embedded bundle. An update published while its APK is still building is treated as older and never offered ("Up to date"). Publish once the build has finished.
- An update only reaches builds with the same `version` (`app.config.ts`). Adding or upgrading a native module or editing native config needs a new APK: bump `version` first, or an OTA update could reach an APK without the native code it needs.

## Architecture
- Navigation: React Navigation (native-stack + bottom-tabs), not Expo Router. `src/App.tsx` owns the navigators. `src/app/` is the Redux store, not a route folder. `app.config.ts` `extra.router.root` is a leftover.
- Bottom tabs (`AppTabParamList`): Dashboard, Budget, Transactions, Reports. Tab labels (Home, Transactions, …) live in `TABS` in `App.tsx`.
- Root stack (`src/navigation/types.ts`, `RootStackParamList`): Main, Settings, Documents, Reconcile (`{ accountId? }`: one card's statements, uploads go to it), Statement (`{ id }`), Accounts, Account (`{ id }`), Tags, Jobs, Pipelines, AI, Loans, Payees, Sharing, Recurring, Bills, Alerts, Plan, MoneyOwed, PredictionReview, Mail, ConnectedAgents, SmsImport, Penny (AgentChat, opened from the Dashboard header), Category (`{ id }`, for the budget's selected month; opened from Budget and Dashboard rows). Occasional screens are pushed here; there is no settings shell. Settings groups them under Library (Accounts, Payees, Documents, Statements, Tags, Loans, Recurring, Upcoming bills, Money owed to me), Automation (Jobs, Pipelines, AI, Prediction Review, Email sync, Connected agents) and Budgets (switcher, Sharing), with Delete account under Danger zone (folded until tapped). Connected providers lists only this app's sign-in (`oauthClientType: android`; the web's if there is none). SMS settings bind forwarding to one member and budget on this installation. Stack screens use `components/StackHeader`; form pieces (`TextField`, `PillButton`, `ChoiceChips`, `SwitchRow`, `ErrorNote`) are in `components/Form.tsx`.
- State: feature slices in `src/features/*/store/`, registered in `src/app/store.ts`. Typed hooks in `src/app/hooks.ts`.
- Transport: `src/utils/api.ts` (`apiClient`) is the only REST client. It injects `Authorization` and `x-budget-id`, and refreshes on 401. It is wired to the store at boot, so it is unusable headlessly.
- Transaction writes (update, status, location, delete) send `If-Match` with the version the screen read, or a newer one this app got back from its own write (`latestVersions` in `transactionSlice`, since screens keep their own lists), and run one at a time per transaction. A 412 is `isVersionConflict`; the editor tells the user to reopen the transaction.
- Headless code (widget task handler, location snap task) must use `src/utils/headlessApi.ts`. It reads tokens from AsyncStorage and does not clear the session on failure.
- Use `src/utils/refreshSession.ts` for every token refresh. Background tasks can rotate the stored refresh token while Redux is asleep.
- Realtime: `src/features/websocket/WebSocketProvider.tsx` (transaction created, job updates, reminders) and `agentRoom.ts` (the agent stream's room and messages).
- Startup cost: `metro.config.js` turns on inline requires, so a module runs when first used. Give navigators screens through `getComponent={() => Screen}` (`component=` would load them all), and put side effects that must run at launch in `index.js` or `App.tsx`. `babel-lucide-icons.js` points each `lucide-react-native` import at that icon's file; the package index would run 1,600+ modules at launch. After changing either file, start Metro with `--clear`.
- The dashboard's last figures are saved in AsyncStorage (`app/lastVisit.ts`, per budget and month, cleared at sign-out) and restored with the session, so a launch opens on them and the server's replace them. Raise `SHAPE` there when a saved slice changes shape. `app/reuseUnchanged.ts` (same file as the web's; keep them in step) keeps the old object for every row a reload didn't change.
- The dashboard draws what's below the screen a frame later (`opened`).
- The budget list is saved in AsyncStorage, so a launch loads the saved budget's data next to `GET /budgets` (`budgets.isRestored` until that answers; a different selection on the server restarts the bundle).
- Format money and dates with `utils/date.ts`, never a new `Intl` formatter in a component: Hermes takes milliseconds to build one, so these write en-IN by hand. Dates there are read in UTC.
- Entry: `index.js` registers the app and the widget task handler. `setupLocationSnap()` runs at module scope in `App.tsx`.
- Launch: `expo-splash-screen` (`app.config.ts`) shows the icon's opening frame (`assets/splash-icon.png`, the tile before sun and lines, 112dp) on `#0B0B10`; `holdNativeSplash()` keeps it up until `components/BootSplash.tsx` draws the same tile at the same size and plays the icon's loop (`components/PennywiseMark.tsx`, same keyframes as the web's `PennywiseMark`), then fades out: at once when the dashboard has figures to show (usually the last visit's), otherwise when auth and the budget are loaded (1.5 s at least, 4 s at most). Change colour, image or size in both places together. App icon PNGs are rendered from `docs/logo/pennywise-icon.svg`.

## UI conventions
- Category and payee tiles (`LetterTile`, `InitialAvatar`) show the emoji a name starts with, else its first letter (`utils/emoji.ts`); `charAt(0)` splits an emoji into a "?".
- Split payments: `features/transactions/split.ts` is the same file as the web's (a test compares them). Show a transaction's category with `categoryLabel` and, inside one category or a category filter, its amount with `amountIn`; never `categoryName` or the full amount alone. `features/transactions/receipt.ts` (a split suggested by a receipt) and `features/transactions/bill.ts` (bills added on their own) are shared the same way.
- Theme tokens in `src/theme.ts`: a light and a dark palette (same keys), picked once at startup from the system setting (`scheme`). Screens bake `colors` into module-scope StyleSheets, so a system theme change reloads the JS bundle (`utils/schemeReload.ts`, `utils/reloadApp.ts`, unsaved drafts are lost). Add a token to both palettes; don't hardcode colors in screens. `chartColors`/`chartSeries` are the web's `--rp-*` report colors for the matching theme.
- Tab bar: `components/FloatingTabBar.tsx` (custom `tabBar`): inactive tabs are icons, the active one is a labelled pill, animated with Reanimated on the UI thread. It's inverted against the canvas (`colors.tabBar*`: dark on light, light grey on dark) and hides itself while the keyboard is open.
- The balance hero card (`colors.hero*`) and the credit-card holders (`features/accounts/components/CardWallet.tsx`) stay dark in both themes. The holder's leather grain is a baked image, `assets/leather.jpg`, because react-native-svg has no noise/lighting filters. Hatching (`components/Hatch.tsx`) uses an SVG `Pattern`. Shared card pieces (section heading, circle button, letter tile, hatched month bars) live in `components/Blocks.tsx`.
- Bottom sheets: `components/Sheet.tsx`. Inside an existing Modal use `SheetOverlay` / `PickerOverlay` / `DatePickerOverlay` (nested Modals misbehave on Android); otherwise `Sheet` / `PickerModal`. Android runs edge-to-edge, so the window doesn't resize for the keyboard: sheets pad themselves with `useKeyboardHeight`, and a list sheet uses `size="tall"` so filtering can't collapse it under the keyboard.
- Motion: `components/Motion.tsx` (`Fold`, `Caret`, `Spinner`, `Appear`). **Never use Reanimated's `exiting` or `layout` animations**: they remove views while Android draws and crashed the Jobs screen. What leaves a list folds, kept that long by `useLingering`. Don't take an animated style off a view either, since its last values stay behind.
- Loading: grey shapes from `components/Skeleton.tsx`, never "Loading…" text in a card. `Button` takes an `icon` and `busy` (a spinner). `SlidingTabs` keeps its pill's position in the screen, so it slides on when each view draws its own tabs.
- Mount editors only while open (`{draft ? <TransactionEditor key=… /> : null}`) so pickers and the keypad never survive a close.
- Amounts are typed on `AmountKeypad` (no system keyboard) and accept sums; evaluation is `utils/expression.ts`.
- One job per file. A screen in `screens/` lays out; its data and actions are hooks in `hooks/`, each piece of it a component in `components/`, and rules without React plain `.ts` files the tests can load.
- Before writing a style or a small helper, look for the shared one: `components/layout.ts` (common rows, gaps, tints, pressed and disabled states; a screen's own sheet keeps only what is particular to it), `Caption` (small muted text), `SearchField`, `DateField`, `utils/confirm.ts` (`confirmDestructive`), `utils/useAlertedAction.ts` (a write that alerts on failure), `utils/useLoaded.ts` (one API answer, its error and its writes), `RootNavigation` (the typed `useNavigation`).
- Error text: `errorMessage` also reads a thunk's serialized error; `errorText` reads only a thrown `Error`, so anything else gets the fallback.
- Open the transaction editor from a list with `useTransactionEditor`. The editor's draft rules are in `transactionDraft.ts`, its split in `useDraftSplit`.
- Charts: `components/charts/` (bars are Views; lines and rings use `react-native-svg`, already in the native build via lucide).

## Data ported from react-frontend
- Jobs (`features/jobs`): `messageRead.ts` (what each step read from a message, and where the message says it) is the same file as the web's (a test compares them). `icons.ts` has every icon these screens use. `StepTrack` draws a pipeline's steps, `RunProgress` a running job, `MessageTrail` an opened message (the web's, with the steps on one line). `jobTree.ts`, `runGroups.ts` and `reviewForm.ts` are copies of the web's; keep them in step. The screen has three tabs; the third, Schedules (`ScheduleView`), is a read-only port of the web's. Review (`ReviewView`, the default) settles messages parked as `needs_review`: `ReviewSheet` for one, `BulkBar` for many. Settled messages are hidden by run (`withoutSettled`), so one that parks again after a rerun comes back. Activity (`ActivityView`) groups like the web (one card per source per day, outcome sections inside) but pages by `offset`, so a day can split across pages. AI keys and models are in `features/ai/llmSetup.ts` and `AIModelsPanel.tsx`.
- Reports (`features/reports`): `cashFlow.ts` is a verbatim copy of the web's; keep the two in step. Group treatments persist per device in AsyncStorage.
- Dashboard (`features/dashboard/store`): its own 6-month transaction window plus `reports/cashflow` with Reports’ group treatments. Use the category balance for overspending and `spendingProgress` for meters, including widgets.
- Loans: balances come from `GET /reports/loans` (amortized server-side); don't go back to original-minus-payments.
- Money owed (`features/owed`): the web's rows (`WatchRow`), with Undo for the last answer. `owedText.ts` (its words and row order) is the same file as the web's (a test compares them).
- Plan (`features/planning`): its hook and logic files are copies of the web's; keep them in step. `formatCurrency` here keeps the minus sign, unlike the web's.
- Payees: `payeeUtils.ts` and the slice mirror the web (`payees/stats`, `payees/rules`, `payees/merge`), and so does `useIsOrdinaryPayee` (which payees can be merged, deleted or given rules).
- Accounts (`features/accounts`): the web's Accounts page as a list (open credit cards only in the card holder on top, the rest by kind, closed ones folded) and an Account page (balance, or the card in its holder with its latest statement; its transactions). `AccountForm` is the web's `AccountFormModal` (type is fixed after creation; `PATCH accounts/:id` sends name, bank, suffix, closed; the statement password is write-only through `statements/passwords`) and creates a loan atomically through `POST accounts/loan`. Reuse the form’s `requestId` on retries. `bankBrands.ts` mirrors the web's `bankLogos.ts` ids; the app draws a coloured monogram (`BankBadge`), not the SVG logos.
- Transaction filters (`features/transactions/filters.ts`, `TransactionFilterSheet.tsx`): the web's filter panel (note, dates, accounts, payees, categories, tags, pending only), applied by the API through `transactions/normalized`. With any filter on, the Transactions tab lists its own pages (`useTransactionPages`) instead of the store's list; route params (`accountId`, `categoryId`, `payeeId`, `month`) become filters and are then cleared. The web's All/Any match toggle isn't ported: the API ignores it. The filtered-total card shows the response's `totals` (in, out, net, card points, count across every match, not just the loaded page). The search box still filters the loaded rows on the phone.
- Categories (`features/category`): the Category page shows and edits the description (AI draft from `categories/:id/description/suggest`) and note (`PUT categories/:id/details`), the target (`GoalCard`: `goals/goalProgress.ts` is a copy of the web's, `goalText.ts` its wording, `goalDraft.ts` the web editor's form logic; `PUT/DELETE categories/:id/goal`), and a ⋯ menu (`CategoryActionsSheet`: move money, rename, move to group, hide). `PUT categories/:id` replaces the row, so `updateCategory` sends the stored category with the change laid over it, then reloads the groups. Budget rows add a target's status after "spent"; a group's ⋯ adds a category or renames it (`GroupSheet`), and "New group" sits under the list. Hidden categories are listed by the API under `HIDDEN_GROUP_ID`, which `isUserGroup` leaves out.
- Transaction details (`TransactionDetails.tsx`, in the editor): bank time (`occurredAt`, shown in IST), card reward points, the transfer's other side, and the bank messages (`transactions/:id/sources`) and summary behind it, like the web's detail panel.

## Native modules
- `react-native-pdf` (needs `react-native-blob-util`), `react-native-document-scanner-plugin`, `react-native-android-widget`, expo-notifications, expo-location, expo-task-manager.
- Local module `modules/sms-receiver` (autolinked from `modules/`): a manifest `SMS_RECEIVED` receiver that starts headless task `SmsReceived` (registered in `index.js`), plus `getInboxMessages` (needs `READ_SMS`). Task key lives in `SmsHeadlessTaskService.TASK_KEY` and `SMS_TASK_KEY`; keep them equal.
- None of these run in Expo Go. Rebuild the dev client after adding or updating one.
- EAS uploads only files git doesn't ignore. Keep `.gitignore`'s `/android/` rooted: unrooted, it hid `modules/sms-receiver/android`, the build passed without the module, and the APK opened to a grey screen. Check with `git check-ignore -v modules/*/android/build.gradle`.

## Widgets
- `src/features/widgets/`: add one in both `app.config.ts` (native, so raise `version`) and `renderers.tsx`, under the same name.
- A tap opens the app, or a link from `widgetLinks.ts` (`target` on `Shell`) that `WidgetTaps` routes. Android hands the link that started the app back after a reload or from Recents, so it counts once and the widgets in `LINK_WIDGETS` are redrawn with fresh links at each start. A force stop cancels every widget's taps until it is redrawn, so a widget without an update period must be in that list. `plugins/withLinkIntent.js` keeps a link that arrives while Android restores the killed app, which Expo drops.
- Widget code runs headlessly: import only modules that don't touch the store (`features/bills/bills.ts`, not `useBills.ts`).

## Documents
- View: `ensureDocumentCached` (`src/features/documents/documentFile.ts`) downloads into the app cache. `DocumentViewer` renders from there, so nothing reaches the gallery.
- Save: `saveDocumentToDevice` reauthorizes PDFs and statements on each save, then copies the bytes into a folder chosen via Storage Access Framework.
- Scan: `useTransactionDocuments` posts pages to `transactions/:id/documents/scan`.
- What was read off a receipt: `features/documents/reading.ts` is the same file as the web's (a test compares them).

## Statements (reconcile)
- `features/reconcile` ports the web's Settings → Reconcile: upload statement PDFs or bank CSV exports (`expo-document-picker`; the name decides, and a CSV gets no PDF view, account and password optional), list them with card, period and amount due (`statementIdentity.ts`, from the list's `summary`), and open one: card summary, balance check, Missing / Matched / Not on statement / Covered by EMI, add missing rows, link a row to a transaction by hand, unlink, and book a linked row's difference. `types.ts` mirrors the web's `reconcile.types.ts`; keep the two in step.
- **Never poll.** Job updates over the websocket bump `jobs.liveVersion`, and `statementVersion` or `receiptVersion` for those jobs; screens reload on one with `useJobsChanged(load, which)`, which also loads when the screen or app is shown. Other events go through `features/websocket/live.ts`, the same file as the web's.
- The compare pane (`StatementPdfPane`) loads `statements/:id/file`. `StatementViewer` shows a statement full screen (Account page's "View statement", the Statement screen's header): the original PDF, or the server's PDF of the read rows (`statements/:id/pdf`, the only view of a CSV). That one is drawn per request, so it's fetched with `fresh: true` (`documentFile.ts` skips the cache).

## Location snap and push
- Push: `registerDevicePushToken` (`src/features/notifications/push.ts`) posts the Expo token to `devices/push-token` on boot.
- On `transaction.created`, a fix under 15 min old is PATCHed to `transactions/:id/location` with source `auto`. Otherwise (no permission or stale fix) the transaction is queued in AsyncStorage (1h TTL, max 10) for a "Tag location?" prompt.
- The prompt is shown on notification tap and on AppState change. "Attach" saves a fresh fix as `manual`.

## SMS forwarding
- `features/sms/smsForwarder.ts` POSTs `{sender, body, receivedAt, source, deviceId}` to ingest's `ingest/sms` (`EXPO_PUBLIC_INGEST_URL`, budget-scoped, headlessApi), not the main API. `source` is `live` or `inbox`; ingest ignores it and dedupes on sender + body + `receivedAt`, so both paths must send the same time: `getInboxMessages` reads `DATE_SENT` to match the live timestamp. Only alphanumeric sender IDs are sent; phone-number senders never leave the device.
- Every message goes into an AsyncStorage outbox (max 50) bound to its original member, budget and installation. Discard unbound or mismatched entries and clear the queue on disconnect or access loss. Signing out on purpose clears the route and queue (`smsSignOut.ts`); an expired session in the app keeps both, so sync resumes when the same member signs in again; it's retried on the next SMS and on app start. The live task and the app-start flush can run at the same time, so change the outbox only through `mutateOutbox` (one lock) and send only through `drain` (one sender); a plain read, send and write loses messages. `ForwardResult` counts `sent`/`queued`/`dropped` per call from item ids.
- Request `RECEIVE_SMS` only when enabling sync in Settings. Never infer consent or destination from the currently selected budget.
- Past messages: Settings → SMS → Import past messages (`SmsImportScreen`) lists the inbox and sends only what the user ticks (`smsImport.ts`), straight to ingest and never through the outbox, which would cut it to 50. It works with live sync off and must not turn it on. `looksLikePayment` only narrows the list.
- Keep SMS queued on transient failures. Only a 401 during token refresh means the session was refused. A 403 disables the matching route. SMS permissions are Play-restricted; fine for sideloaded APKs.

- Sharing, Recurring, Prediction Review: `features/sharing`, `features/recurring`, `features/predictionReview` port the web's sections; their `types.ts` (and the two slices) mirror the web's, so keep them in step. `Budget.role` gates owner-only UI (`isOwner`): invites and member changes in Sharing, the AI keys/models and usage on the AI screen.
- What Pennywise learned (`features/memory`, screen `Learned`): the web's page. `learned.ts` is the same file as the web's (a test compares them). After saving a payment's category, call `askAboutPayment`; `PaymentQuestionSheet` in `App.tsx` asks when the server has a question.
- Email sync (`features/mail`): connecting asks Google for `gmail.readonly` through `expo-auth-session` and posts the code with its `redirectUri` and `codeVerifier` to `mail-connections`; ingest exchanges that on the Android client. Reconnect can't pre-fill the account (the auth request is fixed per render), so Google always shows the account picker.

## Parity gaps vs react-frontend
- Not ported: report filters (account/category/tag) and custom report ranges, the filter menus' result counts (`transactions/facets`), the card's sample statement analysis.


## Key files
| Purpose | Path |
|---|---|
| Root navigation and boot | `src/App.tsx`, `src/navigation/types.ts` |
| Store | `src/app/store.ts` |
| REST client | `src/utils/api.ts` |
| Headless REST client | `src/utils/headlessApi.ts` |
| Native config and plugins | `app.config.ts`, `eas.json` |
| Documents | `src/features/documents/documentFile.ts` |
| Location snap, prompts | `src/features/notifications/locationSnapTask.ts` |
| Push registration | `src/features/notifications/push.ts` |
| Widgets | `src/features/widgets/`, `index.js` |
| SMS forwarding | `src/features/sms/`, `modules/sms-receiver/` |
| Realtime | `src/features/websocket/WebSocketProvider.tsx` |
