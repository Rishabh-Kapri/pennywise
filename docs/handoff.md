# Handoff log

Updated 30 December 2026. The last code change on `dev` is `de04d82c`, plus the 30 December entries below.

Start here when picking up the work. The [roadmap](roadmap.md) sets the order and the [decision log](product-decisions.md) records why. Read the `AGENTS.md` of a directory before changing it. Update this file when something ships: add a dated entry, then correct **Next** and **Open**.

## Current state

- Milestones 1 to 4 are on `dev`. Milestone 5 (agent assistance) is in progress: expected refunds, split payments, receipts, bills from email, the agents' [long-term memory](memory.md), connected agents and a chat that uses the owner's own models are all on `dev` too.
- No pull request is open. Start each piece of work on a new branch from `origin/dev`, in its own worktree, and open a PR into `dev`.
- `dev` deploys to the Railway `dev` environment on push, and an Android change is released to the Expo `preview` channel. The latest migration is `00088`.
- The database is copied to the owner's computer every day ([ops/backup](../ops/backup/README.md)).

## Next

A proposed order. **Ask the owner what to start with; don't begin on your own.**

1. **Rework chat observations**, the summaries of long chats. They are off: `RunSaver` in `backend/cipher/cmd/api/main.go` gets no `Observer`. The code is in `internal/agent/conversation/observer.go`. Until then a very long chat drops its oldest messages. [memory.md](memory.md) also wants the chat's working memory to become notes; decide both together.
2. **Tools that suggest changes.** Nothing changes until someone approves it.
3. **The salary-day budget draft, then monthly and annual written reviews.**
4. **Milestone 6**, limited automation.

### Agent tools: the agreed design

- Cipher owns everything an agent or a model calls, all in `backend/cipher/internal/agent`. The API only passes `/api/mcp` on. Before adding a package, say which service will own it.
- The chat (Penny) and connected agents share one set of about 20 tools. Each matches a job a person would ask for, not a route. Pennywise does the maths and says which period it covers and how fresh the data is.
- Read tools, all built: `get_overview`, `find`, `list_transactions`, `get_transaction`, `summarize_money`, `get_budget`, `get_upcoming`, `get_forecast`, `get_loans`, `get_goals`, `get_net_worth`, `list_reviews`. The chat has no raw SQL. `try_scenario` was built and taken out on 29 December 2026: the owner wants to see its use first.
- Change tools to build: `add_transaction`, `update_transactions`, `move_money`, `track_payment`, `set_goal`, `resolve_review`, `undo`.
- Never available: deleting accounts or budgets, members, API and AI keys, mailboxes, original documents and raw bank messages.
- Each connection has an access level (read only, suggest, act) and a privacy setting (exact, redacted, totals only). New ones start read only and redacted. The first version of the change tools leaves out act.
- Signing in from the Claude website or phone (OAuth) comes later.
- Forecast, loan and goal calculations stay in the API and cipher asks for the results, so agents and the app show the same numbers.
- **Proposed, not decided:** suggestions wait on the Review page.

## Open

- The chat doesn't use the allow list: a chat with a cloud model sends what that model's privacy setting allows.
- Not tried yet: Codex as a connected agent, **Same payment** with a real bank email, the OpenAI and Anthropic model lists with real keys, and the Android screens for adding models and setting privacy per key.
- One of the owner's emailed bills couldn't be read. Finding out why means reading that email, so ask first.
- Railway shows a warning on its Postgres service that nobody has looked into. It runs normally.
- Reminder pushes use a new Android channel. Builds without the 22 December update won't show them.
- `stash@{0}` in the owner's checkout is a paused draft of historical transfer review, which has since shipped. Nobody has compared the two. Ask before dropping any stash.

### Branches and worktrees

- `~/personal/pennywise` is the owner's checkout and holds their uncommitted work. Don't change or commit it.
- `fix/dev-review-bugs` and `fix/latest-commit-bugs` don't need merging. Nearly all their tests are on `dev`, which got the same fixes through PR #88 in a different form.
- `feature/rollback-88` has the one-command rollback of PR #88. Keep it until the owner says otherwise.
- `pennywise-learning` has uncommitted experiments from before the memory work, and `pennywise-backups` an early draft of the backups. Ask before deleting either.

## Log

### 31 December 2026

- **Cloud models can see everything in Try it out**, when the owner ticks it for a run and picks the model by name. The owner asked for this, address included, to compare models fairly. Real messages, statements and bills still send a cloud model only blanks or nothing.
- **A statement's PDF can be compared with the bank's CSV** in Try it out: which rows were read wrong, missing or not the bank's, and a score to compare models by. Reward points are compared too, and shown on the rows. Tried with made-up files and a stand-in for the models, not with a real statement.
- **An agent that weighs what is going on, in Try it out only.** The owner wants a trip such as "japan 10/12 to 22/12" to put a McDonald's there in Travel with a Japan tag, by reasoning and not by rules. Try it with **Weigh what's going on** on a bank message, and compare models with **Test cases**. Next, if a model does well: store events, have Penny save them from chat, let suggestions carry tags, and put the step in the real pipeline. Foreign amounts still go to Review. No real model has been tried yet.
- **Statements in Try it out:** upload a PDF or CSV, or attach a PDF to an email. A model says what the file is and can be corrected, and each statement step can use any of the owner's models, from the PDF's text or from pictures of its pages. Real uploads and emails work as before; statements from email are still off for the owner, who wants to try Gemma here first. Choosing a category also shows the payee history the model was given. Tried with small made-up PDFs and a stand-in for the models.
- **Try it out**, in Settings → What Pennywise learned (web only): a made-up bank message, receipt or few words goes through the real steps with the models picked for it, and each step shows what it was sent, answered and remembered. Nothing is saved, learned or queued ([memory.md](memory.md)). Tried on the whole stack with a stand-in for the models; every table but the AI cost log stayed the same. Not tried with the owner's models, and Android doesn't have it.
- **Home and Budget use the same figures as Reports, and count money carried over.**
  - The web Home page is redesigned: accounts, cash flow with a six-month trend, spending by group, the budget, recent transactions and the next 30 days. A category there opens its transactions for that month.
  - Home on web and Android reads `reports/cashflow` with Reports' group treatments, so transfers and opening balances aren't income or spending.
  - A spending bar compares spending with what the category had, carryover included (`spendingProgress.ts`, the same file on both). The month review's "Planned" counts the opening balance too.
  - Rejected transactions are left out of Home on Android.
- **Penny's amounts are checked in code** (`internal/agent/figures`). A rupee amount in an answer that came from neither the tools nor the chat, and isn't a simple sum, difference or monthly share of amounts that did, gets a note under the answer on web and Android. The answer isn't changed and no model is asked. On 171 past answers with amounts, 39 would have had a note (79 of 1,291 amounts). That was measured by counting only; which of them were wrong isn't known. The Android note hasn't been seen on a device.

### 30 December 2026

- **A chat answer that never ended can't happen the same way again.** `gemma4:26b-a4b-it-qat` repeated one line of its thinking for seven minutes, and Android had no Stop button.
  - A model that writes the same passage five times in a row is stopped (`handler/repeat.go`) and asked once more, without thinking on Ollama. A second time ends the answer with an error.
  - On Ollama, one reply of a chat takes at most 4,096 tokens, the room `fit` keeps free. Before, it had no limit.
  - Android's pickers no longer hide the rows above the current choice in a list too short to scroll. The chat's model picker hid two of five.
  - On Android an answer with steps in it takes the bubble's full width; it was squeezed until the first words came.
  - Android has a Stop button, and asks the server whether an answer has ended in case the message was missed. Deleting a chat stops its answer.
- **What the chat sends its model was reviewed**, for a small model on the owner's server.
  - Fixed: a long chat could outgrow Ollama's window, which then dropped messages unseen; `conversation.Fit` now cuts each call to it, oldest results first, and never the question. A model gets its own reasoning back between tool calls. It is told to correct a call that failed instead of giving up, to pass on warnings, and to treat names and notes as data.
  - Smaller: a shorter prompt, lists as columns and rows (`tools/compact.go`), 8-character transaction ids. `get_today` and `update_working_memory` aren't offered any more; their code stays, and what was remembered is still in the prompt.
  - More: the budget's accounts, categories with descriptions, and tags are in the prompt; payees in totals have their usual category; `category_by_month`; search in notes and payees; a goal's accounts and categories. Only a model on the owner's server gets the names list. Notes follow the model's **Notes** switch, now on by default at home. Connected agents get none of this but `category_by_month`.
  - Tried on made-up data with `qwen3.5:9b`: snacks bought recently (right after a second fix) and a question answered from a note (right, but it searched four times before we told it not to double-check). `category_by_month` hasn't been tried with it.
  - The privacy side for cloud models still needs its own review.
- **Receipts read on a day are one row in Jobs**, each named by its payment. An uploaded bill keeps its own row.
- **`find_purchases` says how each purchase was filed**: the payment's category and payee, each item's category when it is split, and the payment's id. Without them the chat listed café meals as snacks. The category alone wasn't enough for `qwen3.5:9b`: the results now also say how to read them.
- **Receipts are read when attached** (migration `00088`), 10 seconds later so photos sent one after another are read together. On by default; the budget's owner can switch it off in Settings → Documents. Nothing starts without a chat model, for HEIC files, or when someone already moved an item on the receipt. Readings nobody waits for run one at a time. Tried on the whole stack with a stand-in for Ollama, not with the owner's model.
- **Settings → Documents shows what was read** on web and Android: shop, items, categories, total and what doesn't add up. Search finds items too. Each receipt can be read again, and one button reads all that never were. The Android screens are type-checked only.

### 29 December 2026

- **`find_purchases` found nothing** because receipts read before 27 December were never remembered, and brands were left out. Purchases now keep the printed name too, and `backfill-memory -apply` queues the old ones.
- **Langfuse traces** carry each tool's input and result in the trace's metadata, because Langfuse's download leaves out what each step received and gave. Ollama's token counts are recorded too.
- **Old finished jobs can be cleared on a schedule** (migration `00087`). Off by default; a budget's owner turns it on in Jobs → Schedules and chooses how long to keep jobs (30 days to a year) and how often to check. It empties a job's payload, result and history, and the text it sent to models. The hidden row stays, because its key stops a message being imported twice. A message's jobs go together, and stay while one is running, has failed without being dismissed, waits in Review, or is the email behind a bill. Token counts and costs stay. After that, **Run again** no longer works for the message.
- **A chat can be left while Penny answers**, on web and Android. Each answer goes to the chat it was asked in, and two can be written at once. A websocket client now stays in every chat room it subscribed to; before, joining one left the last. The Android side is covered by tests only.
- **Tool cards in the chat** say what was looked at ("BigBasket · 26 Dec 2026") or nothing, instead of repeating the label over an empty `{}`.
- **The chat and connected agents have all their read tools**, and raw SQL is gone from the chat along with `AGENT_DB_URL`. Totals only also hides the amounts of a goal that holds accounts. A model that ends its turn without a word is asked once more, then the chat shows an error instead of a blank reply.
- **Goals suggest a monthly amount** even without a date or a category, and money received straight into a savings category now counts toward its target. On web, months are picked from lists: Firefox and desktop Safari showed `<input type="month">` as an empty text box, in goals, targets, What if and Reports.
- **Goals hold accounts** (migration `00086`), on web and Android. A goal has a typed amount, an optional description and any number of accounts, each in one goal only; categories are optional. Money moved to a tracked savings account used to vanish from the goal and from emergency coverage in Health. An older app can still edit a goal without losing its accounts or description. The Android screens are type-checked only.
- **Chat on Android shows thinking folded away** (PR #91). Models that send their thinking, such as Qwen, filled the chat with one bubble per word, then the end-of-run event and the title. Events the app doesn't know are now left out. The owner checked it on a phone.

### 28 December 2026

- **Budget isolation, transaction fixes and the refactor** (PR #88, migrations `00081` to `00083`). Data stays apart across sign-ins, budget switches and tabs, loan and statement imports are safer to repeat, and an account can be deleted for good. The old Gmail service, Temporal workflows and Redis queue are gone.
- **Adding models is easier** (migration `00085`): **Add chat model** opens the provider's own list, with search, prices and what each model can do, and adds as many as you tick. OpenRouter, Ollama, OpenAI and Anthropic have lists; a name can still be typed. Privacy is set once per key, and a model can differ. On web and Android; the Android screens are type-checked only.
- **Chat replies have no token limit** unless you set one on the model. It was 4,096 for everyone, thinking included. Ollama models also have a context size, 16,384 unless set.
- **Amounts no longer disappear from what cloud models get.** An email's lines were joined without a space, so an amount after a name was hidden with it. Only the text for cloud models changed; duplicate checks and learned payees use the same text as before.
- **Jobs show what a model was really sent** (migration `00084`): under Technical details, the original message beside the text that left after the privacy filter, on web and Android. Kept from now on, for bank messages only. Pruning old jobs must also delete their `llm_usage` rows, or this text stays behind.
- **The chat uses your saved models and the shared tools** (PR #90). Its model list comes from Settings → AI, Ollama included. The picked model is the only one a chat reaches: it also writes the title. Summaries of long chats (observations) are off until they are reworked, so a very long chat drops its oldest tool results, then its oldest messages. The chat now answers from the same tools as connected agents. Checked on the demo budget: same totals as the old tools. Qwen 3.5 9B on the owner's Ollama answered two questions about it, both right.
- **All agent code is in `backend/cipher/internal/agent`** (PR #90), with the tools for connected agents and the chat both in `tools/`.
- **Daily database backups** ([ops/backup](../ops/backup/README.md)): cron on the owner's computer copies the `dev` database to `~/backups/pennywise`. A restored copy had the same row count as the live database in all 89 tables. The copies are unencrypted and on that computer only.
- The owner checked the loan figures against the lender's, the Android screens on a phone and an old refund email run again. All work.
- **Any finished email or text can be run again** from Settings → Jobs, on web and Android, for one read wrongly or before Pennywise knew its kind, such as older refund emails. One that made a payment asks you to delete the payment first.
- **Bill PDFs are kept** (migration `00080`), for bills that arrive from now on: up to three PDFs of 10 MB per email. **Open the bill** shows the saved copy, and once a payment settles the bill its PDF is on that payment and in Documents. Older bills still open from the mailbox.
- **A bill that couldn't be read shows its email** (`fix/bill-details`): sender, subject, text and a button for the PDF, above the form to fill in, on web and Android. Only people who may read that mailbox see it. The Android view is type-checked only.

### 27 December 2026

On `feature/memory`.

- **The agents' long-term memory** (migration `00078`, [memory.md](memory.md)): what people chose for a merchant or a thing they bought, used when suggesting categories. One odd payment no longer changes where a merchant goes. Filing a payment against its usual category asks: just this once, from now on, or it depends.
- **What Pennywise learned**, in Settings on web and Android: see, correct and forget it.
- **Penny can find past purchases** from receipts, by thing and by date.
- `counterparty_aliases` is only read now, for merchants memory was never told about.
- Tried with made-up card alerts and bills, and Gemma 4 26B. The Android screens are type-checked only.
- Replayed on the owner's payments: level with the old rule, 85% against 84% of 213 at known merchants. 305 of 518 payments were at merchants not seen before, which this can't help.
- **Memory no longer learns from statements** (`fix/statement-learning`). The first backfill on a local copy learned card taxes and fees as over 200 merchants, one for each reference number.
- **Statement suggestions** use only confirmed payments, and suggest a category only if it was the only one, or also one of the two before it. On past statements that is right 84% of the time it answers, against 79% for always taking the last.
- **Backfill done on `dev`**: 442 payments, 249 merchants, 9 of them unsettled.
- **Refund messages** (`feature/refund-notices`, migration `00079`): when a shop, app or travel site writes that money is coming back, **Money owed to me** asks which payment it's for and whether to expect it, on web and Android, with a reminder. Nothing counts until the bank's own alert arrives. Refunds in other currencies or to a shop's wallet are skipped.
  - Tried with made-up emails and Gemma 4 26B, which copied every field right. The check step's new `refund` choice hasn't been tried on the real decision model. The Android card is type-checked only.
  - Refund emails from before this stay "not a transaction" until they are run again from Jobs.

### 26 December 2026

All on `dev`, merged in PR #84.

- **Outside agents can read a budget** (migration `00077`). Settings → **Connected agents**, on web and Android, gives Claude Code, Codex and others a key for one budget. The key works only at `/api/mcp`, with five read-only tools: overview, find, list transactions, summarize money and budget. Each connection sees exact names, redacted ones (the default) or totals only.
  - Cipher owns the tools, the MCP endpoint and the key check. The API keeps the public address, limits each key and passes requests on. A private preview has no cipher, so connected agents don't work there.
  - Tried with Claude Code on the demo budget. Codex hasn't been tried. In redacted mode an agent that guesses a whole first or last name can confirm it exists, which is what lets a person ask about one.
- **Redaction for cloud models.** They get bank messages rebuilt from an allow list, and never statements or bills. Each model has a **Redacted** setting, and jobs show when a cloud model was used.
- **Stricter checks before booking.** A date that contradicts the message, an SMS amount that isn't in it, or a check that contradicts itself goes to Review. So do low-confidence answers, unless `MESSAGE_REVIEW_PARK=false`.
- **Bills on the Jobs page** say what became of them: added, attached to a payment, waiting for you or removed, with a link to the transaction. Whoever added a bill can now see its job's history; it used to say "Not started yet" to everyone. The AI cost also counts failed calls.
- **Waiting for the owner's AI server.** Jobs wait up to 48 hours while it's off, without using an attempt. Clear PDF bills are read by fixed rules meanwhile.

### 24 December 2026

- **Split payments, receipts and bill upload reached `dev`** in PR #82, with migrations `00073` to `00075`. The owner tried the bills screen after the merge and it works.
- **Receipt pages behind a port**, on `feature/roadmap`. The `receipt.read` job turned files into pages by calling the adapter directly. It now goes through `ports.ReceiptPages`, like the model steps. Nothing changes for users.
- **Bills from email, on `feature/roadmap` only** (migration `00076`). A bill email with a PDF has its first two pages read before it shows in Upcoming bills. A bank's notice of an automatic payment goes there directly. Two connections from one company are kept apart by their number. A bill that can't be read, a possible repeat and a failed automatic payment wait at the top of Upcoming bills. There is a reminder for a new bill and for one that needs you.
  - Tested with 26 made-up emails, `qwen3.5:9b` and the decision model. The Android screen is only type-checked.
  - Left out on purpose: repeating a monthly automatic payment beyond its first date.
  - Bills use the model and privacy setting of **Read receipt**.
- **Import past SMS (Android), on `dev`.** Settings → SMS → **Import past messages** lists the phone's messages from the last 7 days to a year, narrowed to likely payments and bills. Only the ticked ones are sent, and live SMS sync can stay off. Messages Pennywise already has aren't added twice. The screen hasn't been seen on a device.

### 23 December 2026

- **Add a bill on its own** (migration `00075`). **Upload bill** on web, **Bill** (scan, photos or PDF) on Android. `POST /api/receipts` stores up to 8 pages, `receipt.read` reads them and `receipt.save` adds a transaction waiting for approval, or attaches the bill to the one payment it matches. Anything unclear waits in the list above the transactions with **Finish**. Review has **Same payment** for a bank message that arrives after the bill.
  - Tested on web with made-up bills and `qwen3.5:9b`: a sideways photo, a PDF, two photos of one bill, a match and its undo, and a picture that isn't a bill. 10 to 30 seconds each. Two real till receipts were read exactly. On deliberately rough bills (`cmd/receipt-try/samples.py`), a badly stained one had its total misread. A bill whose items don't add up to its total therefore waits for **Finish** instead of being added, unless a payment has exactly that total. **Same payment** has unit tests only; it hasn't been run with a real bank email. The Android screens haven't been seen on a device.
- **Split from a receipt** (migration `00074`). **Suggest a split** appears on a payment with a receipt attached, on web and Android. A vision model copies the items, charges and total; a second call picks a category for each item. `shared/receipt` does the sums: delivery, tax and discounts are shared by price, and nothing is suggested when the items, the receipt's total and the payment don't agree. A discount the shop prints again under prices that already have it off is left out, but only when the payment confirms the total. **Use this split** fills the split editor; nothing changes until it's saved.
  - Settings → AI has a Receipts pipeline (a model for each step) and a **Reading receipts** privacy setting, off for any model that isn't on the owner's own Ollama until they allow it. `glm-ocr` misread most test receipts; `qwen3.5:9b` read them all, so it's preferred.
  - `go run ./cmd/receipt-try <files>` in `backend/cipher` reads real receipts without saving anything. HEIC photos can't be read. The Android card hasn't been seen on a device.
  - The self-hosted Docker image lacked `pdftoppm`, so PDF statements couldn't be read there either. Fixed.
- **Split payments, editor and lists.** **Split** in the transaction editor on web and Android divides a payment over categories. Typing one amount gives the difference to the last other part; a changed total has to be matched before saving. Lists show "Tools + 1 more", and a category filter shows "₹4,200 of ₹6,000". The arithmetic is `features/transactions/split.ts`, the same file in both apps. The Android screens haven't been seen on a device.
- **Money back for a split purchase.** A full refund (within a rupee, since banks round) gets the same split. An amount equal to exactly one part goes to that category. For anything else the refund card asks which category, on web and Android (`PUT /expected-payments/:id/matches/:transactionId?useCategory=true&category=`). A card EMI's conversion credit gets the purchase's split, so the two cancel in every category.
- **Split payments, storage and totals** (migration `00073`). A transaction can hold `category_parts` that add up to its amount, checked by the database. The budget, reports, Plan pages and chat count each part through the `transaction_lines` view. Account balances still read whole transactions. The API accepts splits.
- **Email subjects.** Models now read an email's subject with its body, so a bill whose amount or due date is only in the subject is added.
- **Private codes.** Codes and numbers that run straight into the next word are masked too.
- **Refunds left out of historical transfers.** Opposite amounts with the same payee are treated as a purchase and its refund when the money left a credit card or both entries share a category. A matching bank reference still suggests them.
- **Interest by calendar month** (migration `00072`). Some lenders charge each EMI for the calendar month before it, whatever day it's paid. A loan can now be counted that way. When a lender's balance matches only the other way of counting, "Check with your lender" says so and switches in one click. A difference under ₹10 counts as a match.
- **Loan account number** (migration `00072`). Added when creating or editing a loan, on web and Android, and hidden on the loan page until asked for. It's kept in `loan_numbers`, which the chat agent's database role can't read.
- **Loan page tidied.** Payments, rate history and lender checks are aligned tables with readable dates. An EMI up to 5% over the expected amount is no longer suggested as a prepayment.
- **Loan payments to check.** Combined payments that match no EMI total are grouped by amount at the top of the loan page, on web and Android, each with a suggested split. One tap confirms them all, and a repeated amount can become the EMI from its first payment. Interest charged before the first EMI is recognised and split by principal. Suggestions come from `loanReviews` in the API and are never applied unconfirmed.

### 22 December 2026

- **Refund follower** (migration `00071`). Money expected back is followed until it arrives. It asks about a likely credit, remembers "Not this one", raises a refund that has gone quiet, and says when email sync may be the reason. First part of milestone 5.
- **Private codes.** One-time codes, CVVs, PINs and passwords without digits are now removed before a model call. Some wordings got through before.
- **`dev` merged in**, up to `37296060`. Deleting an account now also lists goals to pay off that loan, and says when recorded asset values go with it. Bills that named the account lose it and stay.
- **What-if scenarios** (`2f159322`, migration `00070`). Plan → What if compares possible costs or income with the live plan over a year: cash, shortfalls, emergency coverage and goal dates. Scenarios can be saved. Nothing in the budget changes.
- **Financial health** (`9b0a1209`). Plan → Health shows savings rate, emergency coverage, debt payments, fixed commitments, liquid cash, yearly net worth growth and goals on track, each with its inputs and trend. There's no combined score.
- **Goals** (`1426f301`, migration `00069`). Plan → Goals covers an emergency fund in months of expenses, paying off a loan by a date, and saving for something across several categories. Each goal suggests category targets, which are set only when approved.
- **Faster loan pages** (`8efe692c`). Postgres spent about 3 seconds compiling some loan queries. The app now turns that off for its connections.
- **Forecast** (`d2c20cb8`, migration `00068`). Plan → Forecast shows each account's balance for 30, 60 or 90 days, with the date, amount and payments behind any shortfall, a transfer that would cover it, minimum balances and idle cash. Months ahead compares what the next six months need with assigned money and expected income.
- **Month review** (`08bf09bf`, migration `00067`). A new Plan page (web navigation, Budget → Plan on Android) compares each month's original plan, final assignments and spending, with the moves and transactions behind a category. Categories that ended below zero can be covered in one step.
- **Reminders** (`d088c431`, migration `00066`). The bell on the web and Notifications on Android show payments that are due, late or could leave an account short, overdue money owed, new monthly payments and broken email sync. Android gets a push once per reminder. Each one ends by itself when the payment arrives.
- **Sync status** (`56fa5a41`). Email sync shows the last check and the last import separately, and can check for mail now. Reports and Upcoming bills say when transactions may be missing. Mailboxes are also checked once a day.
- **Card EMI conversions** (`98efc277`, migration `00065`). A card purchase can be marked as converted, with its months and instalment. When the bank's credit is confirmed it cancels the purchase and the instalments are the spending; without one, the purchase stays the spending. Instalments with no credit are flagged as a possible double count. Importing a statement again counts each instalment once.
- **Card statement payments** (`f495f853`, migration `00064`). Upcoming bills shows what each card's newest statement asks for, what has been paid and what was spent since.
- **Upcoming bills** (`fe55d01d`, migration `00063`). A recurring rule can wait for the bank's payment instead of adding a transaction. Bill emails update the same bill for that period, and the bank debit settles it. Monthly payments nobody tracks yet are suggested once. Recurring has a subscriptions filter.
- **Money owed to me** (`7cbc8346`, migration `00062`). A purchase can expect a refund or reimbursement, and money lent can be recorded on its own. Credits are suggested and matched only when someone confirms; partial amounts add up. Nothing here changes a balance.
- **Model privacy** (`9fdf2728`, migration `00061`). Settings → AI has privacy settings per model and task. Identifiers and credentials are always masked, in model calls and in traces. Cipher no longer logs email text.
- **Asset values** (`63063247`, migration `00060`). Tracked assets take dated values. A change in value moves net worth, never income, spending or money to assign.
- **Unlinking and settlement** (`8a55f5f6`, migration `00059`). A combined EMI can stop on a date, and loans can be linked again. A settled loan is zero from that date, stays readable in a collapsed group and can be reopened. A mismatch with the calculated balance is shown and saved.
- **Prepayments** (`f52a7b47`, migration `00058`). An extra payment can be marked as shortening the loan or lowering its EMI.

### 22 December 2026

- **Delete an account** (`37296060`). Edit an account, then Delete account, on web and Android. It lists the transactions, transfers from other accounts, recurring transactions, statements and linked loans that use the account, and refuses to delete while any remain. An account's own setup (opening balance, loan details, statement password, payee rules for transfers to it) doesn't block it and stops applying with it. The row is only marked deleted, because dropping it would cascade into deleted transactions that history still shows. The deletion is recorded in budget history and can't be undone there.
- **Add loan** (`4852d0a2`). The web Loans page has an Add loan button, and New account offers a loan.
- **Loan history** (`edbfb1ea`, migration `00057`). Every loan is calculated from its disbursal date with dated rate and EMI changes, on web and Android. Links now only say which loans share a payment; each share is that loan's EMI on the date. Lender balances can be compared with the calculated ones.
- **Android date picker fix** (`edbfb1ea`). In `6ac9a40e` the calendar in the linked loan form opens inside its card.
- **Linked loans** (`6ac9a40e`, migration `00056`). One bank debit is split across two or more loans by configured amounts, on web and Android. Schedules are dated, so a new rate or EMI leaves earlier months alone. A debit that differs from the total is left out of every linked loan until someone reviews it.
- **Duplicate transfer guard** (`05c005e4`). Importing one account's statement could create a second copy of a transfer already recorded in the other account. A statement import, or an entry before the account's budget start date, is now refused when the other account has an opposite amount within three days. The error says to use a regular payee, then link the pair in Settings → Sharing. A genuine second transfer of the same amount in that window is refused too.
- **Data repair on dev.** Three duplicate credits made by that bug were removed. The original entries were kept and relinked, with audit history. The owner confirmed the corrected balance.

### 21 December 2026

- **Historical transfer review** (`69e7c146`, `251b32a2`). A searchable list with multi-select in Settings → Sharing. It never links on amount alone.
- **Account start dates and central balances** (`69e7c146`, migration `00055`).
- **Statements** (`8db3f96a`). Recognizes common bank CSV layouts and preserves statement record links.
- **Sharing and privacy** (`fe7ea09c`, `f16123db`, `895f60b0`, `0ae119b1`). Member linking, Gmail sync for editors, control over original documents, and SMS sync tied to one member and budget.

### 20 December 2026

- **Milestone 1 and household reports** (merged in `87a97e3a`). Budget history with undo, original monthly plans, statement checkpoints, transfer checks, account ownership, payer attribution and person filters.

## How the numbers work

| View | Use it for |
| --- | --- |
| `account_ledger` | Account balances |
| `budget_transactions` | Transactions that count toward the budget |
| `category_flows` | Ready to Assign and category activity |
| `category_balances_by_month` | Monthly available balances |
| `valid_balance_checkpoints` | Statement balances that still match the ledger |
| `loan_terms` | Each loan's rate and EMI by date. The first row comes from `loan_metadata` |
| `loan_groups` | Which loans share a payment, and since when |
| `linked_loan_payments`, `loan_postings` | Each loan's share of a payment |
| `loan_prepaid` | The part of each share marked as a prepayment |
| `card_dues` | Each card's newest statement, what was paid since and new spending |
| `asset_revaluations` | Changes in an asset's value, apart from money moved |

- An account with a budget start date counts its opening balance once. Earlier transactions stay in history and reports but don't affect the budget. A null start date keeps the old behaviour.
- A linked loan payment stays one transaction, on the loan that receives it. Loan splits are worked out on read, so spending and bank balances never change.
- Loan months before the first recorded payment assume the scheduled amount. After that, a missing or unreviewed payment is never assumed. `payments_from` moves that point, so an old prepayment can be recorded without dropping the EMIs around it. With a first EMI date, interest runs from due date to due date. Interest before the first EMI is charged on the same day of the month, and a recorded payment within three days of interest of it is all interest, never principal. See `loanSchedule` in `backend/go-pennywise-api/internal/service/report.go`.
- A marked prepayment reduces principal from the day it was paid. Other payments count on the EMI date. A lowered EMI is a `prepayment` row in `loan_splits`, and `loan_terms` uses it only while the mark and its transaction exist. Never mark payments automatically.
- A one-off loan split belongs to one version of the transaction. Editing that transaction drops the split, and each loan's own EMI applies again.

## Working on this

- Tests: `make check`, and `make smoke` for the browser suite on a fresh database. Database tests need `PENNYWISE_TEST_DATABASE_URL`; without it they skip silently. See [backend/shared/AGENTS.md](../backend/shared/AGENTS.md).
- A push to a feature branch deploys nothing. Opening a PR from it into `dev` or `master` requests a private Fly preview built from a copy of dev data; see [ops/staging/README.md](../ops/staging/README.md).
- Pushing Android changes to `dev` also means publishing a preview update. Steps are in [android-frontend/AGENTS.md](../android-frontend/AGENTS.md).
- Build each feature for both web and Android. Keep the UI light: no heavy font weights or uppercase labels.
- A bug and its fix need evidence, before and after. The rules are in the root [AGENTS.md](../AGENTS.md).
- Never read the owner's `.eml` files, or logs, job payloads and rows made from them, unless they say so. Test with made-up emails. Their home address must never reach a cloud model, except where they tick it themselves: one receipt in Documents, or one run of Try it out.
- Don't open `.env` files. The API's local one points at the `dev` database, so don't run migrations or the API with it. Don't ask the owner for the database address: the `railway` CLI is logged in. Never print it.
- The owner's Ollama server has crashed under load. Ask before using it, and send one or two questions at most.
- Stop what you start for testing, and nothing else. Use subagents only when asked.
- Commit, push or change dev data only when the owner asks. Test data repairs on a local clone first.
- Keep account IDs, bank details and credentials out of this file.
