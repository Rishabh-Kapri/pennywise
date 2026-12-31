# Agent memory

How Pennywise's agents remember. Agreed with the owner on 23, 26 and 27 December 2026. Cipher owns it: `backend/cipher/internal/memory`, stored by `shared/adapters/postgres/memory.go` in the tables of migration `00078`.

**Status:** used by the message pipeline's lookup and predict steps, by receipts and by Penny's `find_purchases`. People see and change it under Settings → What Pennywise learned, on web and Android. On the `dev` environment it was also taught the payments from before it existed, on 27 December 2026.

## The layers

| Layer | Holds | Who writes it | Where |
|---|---|---|---|
| **Facts** | Emails, transactions, receipts, notes on them, category descriptions | Never the agent | The tables they already live in |
| **Episodes** | One real event linking its facts: an order, its payment, its refund | Code, as facts arrive | `memory_episodes` (the links are its `facts`) |
| **Feedback** | What was suggested and what the person did, or what they told the agent | Only a person's actions | `memory_feedback` |
| **Semantic** | What was learned, with the feedback for and against it | Worked out from feedback | `memory_notes` |

A fact can still be wrong: an email proves that the shop said something, not that it's true. The agent's own guesses are not a layer. We tried the idea ("beliefs") on paper and dropped it.

Episodes, feedback and notes all carry an embedding, so all three are searched by meaning. Merchants don't: they are looked up by the bank's exact name.

A note doesn't store what it rests on. The feedback for and against it is found by its subject when it is read.

## Dates

An episode has the day it happened, not the day it was saved.

- **The date is part of what is embedded** ("3 November 2026. Acme: treadmill"). A new date means a new embedding.
- **A period is a filter, not a search.** Among 40 made-up orders, "what did I buy in November" found 3 of 40 by plain embedding and 31 with the date in the text; the filter can't miss.
- **Code does the date maths.** The model names a period (`last_week` is the previous Monday to Sunday) and gets back the days searched and "47 days ago". Left to work them out, a small model got 2 of 12 periods wrong.
- **The receipt's date comes first.** If it has none, is over a year old or is more than a month after the payment, the payment's date is used and `dated_by` says so.
- **Old memories don't fade.** Someone asking about 2024 means 2024.

## Merchants

`memory.Merchants` in cipher. Each payment a person approved or refiled is an answer about its merchant, keyed by the bank's name for it (`CARD | AMAZON PAY INDIA`, or the VPA for UPI).

- **Remembering** is the job `payment.remember`, queued when a payment is approved, changed or deleted. Like `receipt.remember` it works from the current rows and is hidden from the Jobs page.
- **One odd payment doesn't move a merchant.** Newest answers first, for each person: "just this once" is skipped, "from now on" cuts off everything older, and "it depends" ends the search. Otherwise the latest category stands if it is the only one, or was also one of the two choices before it. If not, the merchant is open.
- **The question.** When someone files a payment against where its merchant settled, the app asks: just this once, from now on, or it depends. Only the person who filed it can answer. Without an answer the merchant is open.
- **Settled** means lookup answers, with no model. **Open, disputed or "it depends"** means predict decides, shown the past choices with their dates and amounts (not the "just this once" ones: a small model counted them anyway), and its confidence is capped at 0.75. Either way the payment waits for approval.
- **Past choices are payment history**, so a cloud model that gets redacted messages isn't shown them.
- **No channel, no memory.** The verify step reads the channel. With verify off, or no decision model, a payment has no key and teaches nothing.
- **Statement lines teach nothing.** They include the bank's own charges, worded with a new number each time. Of 444 payments from emails and texts, statements would have named the merchant of 10 that nothing else had. A payment with both an email and a statement line is learned by its email. Statement screens have their own suggestions from past statements (`PastStatementChoices`).
- **Older learning.** `counterparty_aliases` is read only for merchants memory was never told about, and written no more. `cipher_predictions` records what was suggested.
- **Backfill.** `cmd/backfill-memory` teaches it the payments confirmed before it existed, on their own dates, with old one-offs marked "just this once". It copies no bank text, and changes nothing without `-apply`. It also queues `receipt.remember` for receipts read before memory existed. `-replay` measures how often memory would have been right.

## Receipts

`memory.Receipts` in cipher. An attached receipt is read by itself (unless the owner switched that off) and becomes an episode of its shop and things, for whoever had it read. Each thing is in plain words with the printed name in brackets, "milk (AMUL TAAZA 500ML)", so asking for a brand finds it. A purchase with the words asked for comes before one that only means something alike.

- **Remembering** is the job `receipt.remember`, queued whenever the payment, its receipt or an item's place changes. It works everything out again from the current rows, so undo and delete need no code of their own. It is hidden from the Jobs page.
- **What counts as an answer:** an item a person moved counts at once. The rest count as accepted once the payment is divided as suggested and isn't waiting for approval.
- **Names are reused.** The model is shown the names used before and copies one when it is the same kind of thing, so "TBL LAMP LED WARM" and "BED LAMP CLIP ON" are both "lamp".
- **Sorting** first asks the model as before. Then a thing filed before goes where it went, with no model. The rest are asked again with the past answers most like them.
- **Disagreement is settled by code.** If the thing, or the past thing the model says it is like, is disputed, the item is left for the person (`ask`). Told to ask, the model picked a side.
- **If memory fails**, the first sorting stands.
- **Penny** has `find_purchases`: things and days, no amounts. How the payment is filed now (category, payee, and each item's category when it is split) is looked up from the records, not remembered, so a model can tell a café's noodles from a shop's. Only a model that may see receipts gets the results, and a chat that used it isn't summarised by one that may not.

Known limit: memory is only as good as the plain name the model gives a printed one. A made-up "TRDML MOTOR 2HP" was read as "water motor", so asking for the treadmill wouldn't find it.

## Rules

1. **People's answers are the memory.** Notes summarise them. Recall returns both, and a prompt should show the answers: rules alone did no better than no memory when we tried it.
2. **Notes come only from feedback.** `conclude` works them out again whenever the feedback about their subject changes, so undoing an answer undoes what it taught. No model writes a note. Learning from a confirmed event with no answer behind it is agreed but not built.
3. **Choosing beats accepting.** What someone corrected or said counts before what they let pass, and their latest before their earlier. Ignoring a suggestion teaches nothing.
4. **One event counts once.** Answering an episode again replaces its earlier answers. An unchanged answer stays a correction, even when the agent has since learned to suggest it.
5. **Disagreement is kept.** If two people put the same thing in different categories, both notes stay and are marked `Disputed`. Ask, don't pick.
6. **Forgetting is final.** It retires every answer about the subject, whoever gave it. It can be taught again.
7. **Memory only shapes suggestions.** It never changes a transaction. Rules that act by themselves belong to milestone 6 and need approval.
8. **Text from outside teaches nothing.** An email can become part of an episode. It can't become feedback, a note or an instruction.
9. **No totals.** Amounts and balances are read from current records, never remembered.

## Whose memory

- What is about the budget is shared by its members: "lamps go in Home Purchases", "Pathology Lab counts as medical".
- A preference belongs to one person: "keep answers short". Recall returns all of theirs every time.
- An episode is seen only by the person whose activity it is, because it can name what they bought. The rest of the household sees the plain thing ("lamp") and its category.
- Outside agents (`/api/mcp`) get no memory for now, and the chat's SQL role can't read these tables.

## Recall

`Service.Recall` returns the most alike answers, notes and episodes. There is no cut-off: "treadmill" and "yoga mat" score low as words, though one matters for the other. The model asking decides what applies.

Embeddings use the budget owner's default embedding model and must come from their own server; cloud ones are refused. While it's off, everything is still saved and recall goes by the words. `FillVectors` catches up later, and also after a change of model.

## Try it out

Settings → What Pennywise learned → **Try it out** (web, not for viewers) runs a bank message, a statement or receipt, or a few words through the real steps, with a model picked for any of them, and shows what each step was sent, answered and found in memory.

- The message steps are the worker's own handlers (`cipher/internal/worker/try.go`). They queue their next job in memory, so no job is ever created, and it stops where a payment would be saved.
- Its store is `memory.ReadOnly`, which refuses every change. A new `MemoryRepository` method must be put on one side in `readonly_test.go`.
- A file is looked at first: a model on the owner's own server says whether it is a statement, a receipt or neither, and the person can say so instead or correct it. A statement is then read and checked by the worker's own `readStatement`, also while **From email** is off. An email the check step calls a statement goes on to its attached PDF.
- A statement's PDF can be tried with the bank's own CSV of the same period (`statementcheck.Compare`). The CSV is taken as right, no model reads it, and each reading is shown beside it: rows read wrong, missing, or not the bank's.
- **Weigh what's going on** tries a new way to choose a category, in place of memory's answer and predict (`cipher/internal/decide`, `worker/tryDecide.go`). Code gathers the events the person typed, earlier payments, tags and purchases, and does the sums with dates. A model weighs them, may look up earlier payments or purchases three times, and files the payment, with tags and whether it says anything about the payee's usual place, or asks. A settled payee with nothing going on needs no model. Events aren't stored yet.
- **Test cases** (`decide/cases.json`) are 20 payments of a made-up household with known answers, to compare models. A cloud model may see those in full; a real payment's words always go to it as blanks (`cloud.Decider`).
- Privacy settings hold as always: a picked model that may not do a step is refused, never replaced by another. The one exception is **Let the cloud models I pick see everything**, off by default and only for the budget's owner. For that run, the cloud models picked by name (`UserLLMModel.ShownAll`) get what a model at home gets; usual and fallback models don't. It is never stored, and real messages and statements can't use it. Model calls are counted in `llm_usage`, without their text.
- Memory's vectors come from one model. When another embedding model is picked, the 40 things closest by spelling are embedded again on the spot to compare, and thrown away.

## Not memory

- **Chat summaries** (`observational_memory`): they shorten one conversation.
- **Remembering spending totals**, from [agent-architecture-future.md](agent-architecture-future.md) section 2b. Dropped, because they go stale.

## Order

1. Store, rules and recall. **Done.**
2. Receipt splits, dated episodes and `find_purchases`. **Done**, tried with made-up bills and Gemma 4 26B. Still to do: compare suggestions with and without memory on the owner's own model.
3. Merchants, the question, and "What Pennywise learned" on web and Android. **Done**, tried with made-up card alerts and Gemma 4 26B. A replay of the owner's payments put it level with the old rule (85% against 84% of 213 over 6 months), without the question's answers, which it can't replay. The backfill is done on `dev`.
4. Move Penny onto it. `working_memory` becomes notes, and chat summaries use only the chat's own model.
5. Episodes from order emails.

Later: wider notes ("fitness equipment goes in Health"). They need a correction behind them, nothing against them and the person's yes.
