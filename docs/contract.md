# Contract between the parts

For whoever changes one part of the app without reading the others. The types are in
[internal/model](../internal/model): `page.go` is the JSON, `ports.go` the interfaces, `bank.go` and
`people.go`, `budget.go` and `own.go` what is stored and how accounts are told apart. This page holds only what
types cannot say.

## Running it

| What | Value |
|---|---|
| Port | 8080, plain HTTP, every address |
| Health | `GET /health` on 127.0.0.1:8081 only, so nothing outside the container reaches it. `budget health` asks it and exits 0 or 1, as the image has no shell |
| User | 65532:65532 |
| Data folder | `/data`: `budget.db`, `session.json` (the session of each connected bank) and `backups/` |
| Copies | one a day into `backups/`, the newest 14 kept, with neither a bank session nor the bank key |
| Putting a copy back | stop the app, delete a leftover `budget.db-journal`, put the copy in the place of `budget.db`; `session.json` stays as it is. A bank whose session is not in `session.json`, as after the data folder was lost or the bank was disconnected, needs approving again |
| Bank key | `/run/secrets/bank-key.pem`, readable by the user above |
| Outgoing | `api.enablebanking.com` and the Access team's host, both over HTTPS, through `HTTPS_PROXY` when set |
| Lost admin account | `budget admin <new address>`, run in the container. It uses a method of `internal/store` that is not in the `Store` interface, as nothing else may change that address |

Every setting is required. One that is missing or malformed is named in the log and the app exits.

| Setting | Example |
|---|---|
| `BUDGET_SITE` | `https://budget.example.test`, no slash at the end |
| `BUDGET_ACCESS_TEAM` | `example.cloudflareaccess.com` |
| `BUDGET_AUDIENCE_SITE` | the audience tag of the Access application for the site |
| `BUDGET_AUDIENCE_CONNECT` | the one for `/connect` |
| `BUDGET_AUDIENCE_MCP` | the one for `/mcp` |
| `BUDGET_BANK_APPLICATION` | the Enable Banking application id |

The return address to register with Enable Banking is `<BUDGET_SITE>/connect/callback`.

## Paths

The proof is the `Cf-Access-Jwt-Assertion` header. "Person" is anyone in the app, the admin included.
Without a valid proof for that part of the site, or for an address that is nobody's, the answer is a 403
with an empty body, under `/api` too. That is the one error there that is not a `Problem`.

| Path | Proof | Who | Takes | Gives |
|---|---|---|---|---|
| `GET /` | site | person | | the page; to `/setup` for the admin until the step is `done` |
| `GET /setup` | site | anyone until claimed, then the admin | | the setup page; to `/` once done |
| `GET /static/…` | site | anyone until claimed, then a person | | scripts, styles, fonts |
| `GET /privacy`, `GET /terms` | none | everyone | | a page that loads nothing else |
| `GET /api/period?ago=0` | site | person | | `PeriodPage` |
| `POST /api/refresh` | site | person | | `PeriodPage` of the current period, once the read is over or, after 90 seconds, as it stands while the read goes on |
| `GET /api/profile` | site | person | | `Profile` |
| `PATCH /api/people/{id}` | site | admin; a person for their own `name` only | `PersonChange` | 204 |
| `GET /api/people/{id}/picture` | site | person | | JPEG |
| `PUT /api/people/{id}/picture` | site | admin, or the person | JPEG or PNG | 204 |
| `DELETE /api/people/{id}/picture` | site | admin, or the person | | 204 |
| `POST /api/people` | site | admin | `NewPerson` | 204 |
| `DELETE /api/people/{id}` | site | admin | | 204 |
| `GET /api/settings` | site | admin | | `Settings` |
| `PATCH /api/settings` | site | admin | `SettingsChange` | 204 |
| `PUT /api/accounts` | site | admin | `AccountsChange` | 204; 409 `none-counts`, `currencies` or `unusable` |
| `PUT /api/budget` | site | admin | `BudgetChange` | 204; 400 with the field at fault; 404 for a `pick` not in the list |
| `POST /api/budget/preview` | site | admin | `BudgetChange` | `BudgetPreview`, as `PUT /api/budget` would do it |
| `GET /api/banks?country=IE` | site | admin | | `BankList`; no banks without a country |
| `DELETE /api/banks/{id}` | site | admin | | 204: disconnects `BankStatus.ID` |
| `POST /api/connect` | site | admin | `ConnectRequest` | `ConnectResponse` |
| `GET /connect/start?state=…` | connect | admin | | to the bank's approval page |
| `GET /connect/callback` | connect | admin | the bank's `code` and `state`, or `error` | to `/` or `/setup`, see below |
| `GET /api/setup` | site | anyone until claimed, then the admin | | `Setup` |
| `POST /api/setup/claim` | site | anyone until claimed | `ClaimRequest` | 204 |
| `POST /api/setup/admin` | site | admin | `AdminRequest` | 204 |
| `POST /api/setup/done` | site | admin | | 204, for good; 409 `none-counts` while no account counts |
| `/mcp` | mcp | person | | Claude's tools |

- Until there is an admin, every other path under `/api` answers 409 `setup`, and `/` leads to `/setup`.
- Every other error under `/api` is a `Problem`. After a 204 the page reads again what it shows.
- Removing the admin, or changing their address, is refused by the store as well, and answers 409 `admin-fixed`.
- Changes are refused when they come from another site (`http.CrossOriginProtection`). The two
  `/connect` pages are plain page loads, which the one-time state guards instead. The state lasts
  ten minutes, works once for each of the two, and is lost when the app restarts.
- Everything but `/static` is sent with `Cache-Control: no-store`.
- Once the Access sign-in has run out, a request from the page is redirected to another site and fails. The page
  then reloads itself, once.

### A refresh

`Reader.Refresh` asks each bank on its own, so that one that refuses or is down holds back no other, and
returns once all have answered or failed. With nobody waiting, each bank is read at most four times in 24
hours. The answer is always 200 with what `View.Period` gives after it, or 500 `internal`; 502 `unavailable` is
only for `/api/banks` and `/api/connect`. For each bank:

| The bank | What is stored | What the page shows |
|---|---|---|
| answers | the read, and `Try` cleared | fresh figures |
| refuses | the accounts it answered for before, and `NextTry`: the time it gives, held between 15 minutes and 24 hours on, or about 6 hours on when it gives none. It holds for reading accounts only: the admin can still list banks, connect and renew | the old figures, and `nextTry` if they are the oldest |
| leaves an account unread or without a usable balance, and comes back whole for no account that counts | what it gave, and `NextTry` after 1 minute, then 1, 2 and 4 hours | as for a refusal |
| cannot be reached for some accounts, and comes back whole for one that counts | the others, and `Try` cleared | for those, the old figures and their age |
| ends access | the accounts it answered for before, and `Ended` | `disconnected` when an account that counts is behind it, otherwise a line for the admin only |
| answers, but not for one account | that account's `State`, `unreadable`, and the others | for an account that counts, `unusable` to the admin |
| gives an account's entries but no usable balance | the entries (`AccountRead.NoBalance`), with `Try` as in the two rows above; the balance stays with its own time, `Account.BalanceRead` | the new purchases, and the balance with its own age |
| is not asked: before `NextTry`, once ended, or with no account it can be asked about | nothing | the old figures |

Of an account left out, only the entries are asked for, never the balance. Each account is read from 14 days
before its last read, or before its oldest entry not booked if that is older, and over all the history the
bank gives when it has not been read since it was ticked or unticked, or that day lies over 80 days back.

The accounts of a read that were ticked or unticked, or came to be read through another approval, while it ran
are left out of it, and the rest is saved; the admin's change then reads that bank again. A renewal or a
disconnection drops the whole read of its bank, and keeps of it only a refusal.

## Accounts and banks

- An account is one however many approvals reach it, by `Account.Hash`, the bank's own lasting name for it.
  It is read through the approval that still works and lasts longest; Settings lists it under that bank only.
- Ticks belong to the account, so renewing keeps them. An account the renewal leaves out stays, with the state
  `not-approved`; Settings does not list one that is left out as well.
- At least one account counts once any does, all in one currency, and only an `open` one in a single currency
  can be ticked anew. One that counts may stay ticked once it cannot be read: its last balance stays in the sum
  and its age shows. While none counts, the only account that can be ticked counts by itself.
- A ticked or unticked account is not in the figures until its next read (`Account.InFigures`), which takes
  its whole history again.
- Disconnecting deletes the bank's session, its accounts that no other approval reaches, and their entries,
  traces and moves. What `Rules.Keep` gives is saved first. Only a copy brings it back, and the bank then needs
  approving again.

## Entries and days

- `internal/bank` fills the booking date when the bank sends none. It takes the first of these: the value
  date; the transaction date; the day of the time in the reference, if that lies in the 31 days before the
  read; for an entry not yet booked, the day of the read. A booked entry with none of them, like any entry it
  cannot read, makes that account's read fail as `ErrUnavailable`, without anything from the entry in the
  error. `ErrUnreadable` is kept for a bank that will not give the account. It gives the bank's `HOLD` as
  pending, and works out `Entry.Kind` from the bank's codes, its description and the other side. A code with the word `REFUND` gives the card kind, so that a credit with it is money back for a purchase.
- `Entry.Day` is the day an entry counts on: the transaction date where the bank gives one, otherwise the booking
  date. It decides the day of a purchase and its period, the day of a top-up, and how far apart the two sides
  of a transfer are. The booking date is used only for the key and for how far back each read goes.
- The time in a reference is its first 8 characters, read as a hexadecimal number: a Unix time, taken in the
  installation's time zone. The bank does not document this. A purchase's `time` is that time when it falls on
  its `Day`. Otherwise it is empty and only the day shows. Within a day, purchases without a time come last.
- `Entry.Key` tells an entry from the others of its account, and lasts across reads. It is the bank's reference
  where that is given to one entry only. Otherwise it is `reference/booking date/±amount/currency#n`, `n`
  counting among entries alike in all of that, which are told apart by the rest of their content. A pending
  entry's key starts with `pending/`: every read replaces all that is not booked, so one that completes is
  not counted twice. `internal/store` alone makes keys.
- `Purchase.id` is `Entry.ID`, made from the account and the key; `reference` is the bank's, shown as the
  transaction id.

### Traces

Of a left-out account the store keeps only booked entries that could be a transfer: not a card purchase, cash,
a direct debit or a fee, and not of nothing. A trace holds the key, the reference, the direction, amount,
currency, booking date and day, whether the other side is named as an account holder, as someone else or not
at all, and `MarkNumber` of the other side's account number: a SHA-256 of the trace's own account and the
number, so that marks cannot be compared across accounts. It has no key, so whoever holds the database or a
copy of it can find the number by trying every one; that is why the copies stay on the home server.
The bank's reference is kept as it is, as both sides of a transfer can carry it; the time of day of an
arrival comes from the entry in the account that counts. Traces are never shown as purchases.

## The budget

- `Period` is what one budget covers, and `Rhythm` which days start one: a weekday from 1, Monday, to 7, or a
  day of the month, whose last day stands for one it lacks. Until a budget is known it is a week from Monday.
  After a matched budget stops being found, periods go on as the last kept one did.
- What would be lost with entries is kept: `Kept.Moves` (own transfers recognised, so they stay so) and
  `Kept.Periods` (the earlier periods with their days and budget). Ticking, unticking and disconnecting save
  `Rules.Keep` first, and a change of budget saves what `Rules.Change` gives. The current `Budget` counts from
  the day after the last kept period, and over everything stored while there is none. During setup, and until
  a budget is first known, nothing is kept, so the first budget reaches back over all of it.
- `Rules.Change` alone works out which period of a new budget holds today; `POST /api/budget/preview` shows it
  before saving. A pick equal to the app's own choice is saved as no pick.
- An amount kept in another currency than the accounts that count now is no budget.
- `RegularTransfer.ID` is made by `internal/rules`, holds the length and a hash (for example `week/<hash>`) and no longer the weekday, and is the same each time it is worked out. A pick keeps working when the most common weekday changes.
- Settings and setup show `BudgetStatus.transfers`: with none and `looked`, nothing was found and the budget can
  be set by hand or left to matching; with one from the owner's own accounts, it is the app's `choice` and
  `inUse`; with only payments from outside, none is `choice` or `inUse` until the admin picks.

## The page

- `ago` counts periods back. Asking past the look-back gives 403 `out-of-reach`, and past the oldest period
  stored 404 `not-found`.
- Every amount is in `currency`, with `decimals` digits after the point; an amount said "without cents" is in
  whole units.
- The figures are those of the accounts in them: an account that counts is left out, and listed in `missing`,
  until it has been read since it was ticked and has given a balance. A bank that gives no balance for some of
  its accounts keeps the others, with their balances, in the figures. The state is `loading` while none is in
  the figures and one has not been read yet, and `live` with a null period when every one was read and none
  gave a balance.
- The age is that of the one read longest ago, and `nextTry` that of its bank. The page calls
  `POST /api/refresh` itself when it opens and `due` is set or the state is `loading`, unless `nextTry` is set. When the answer is still `loading` without `nextTry`, it asks again after
  2 seconds, at most 5 times, and then waits for the person to pull or open the page again.
- The age counts on from `ageSeconds` while the page is open, never from the device's clock. It turns yellow
  from 3 hours.
- `disconnected` with a null period shows the words for reconnecting and no figures. `access` names the banks to
  speak of, already cut to what this person may hear.
- With `nextTry` set the age line always names that time, however fresh the figures are.
- Details come with each purchase, so opening one asks the server for nothing. With several `accounts`, it
  names the account.
- The `/connect` pages lead back with `connect=` in the address: `done`, `added` (another bank, whose accounts
  are to be ticked), `cancelled`, `failed` or `no-account`. They lead to `/setup` while setup is unfinished,
  otherwise to `/`.
- The setup code is eight characters from `ABCDEFGHJKMNPQRSTUVWXYZ23456789`. Case, spaces and dashes do not matter.
  The fifth wrong one locks it.
- Names are 1 to 30 characters. A picture is at most 1 MB and 1024 pixels a side; the page
  draws it as a 512 pixel square JPEG first, which also turns a phone's own formats into one the server reads.
- A way unticked on a member's page goes to the admin. On the admin's own page a tick takes it from
  its owner, and taking one away works only with exactly one member, who gets it.

### A person's colour

| `colour` | Picture ground | Picture letter | Card ground | Card letter |
|---|---|---|---|---|
| 0, blue | `linear-gradient(150deg, #d3e0ff, #a5bfff)` | `#142c94` | `#8fafff` | `#122a8c` |
| 1, pink | `linear-gradient(150deg, #ffe0ec, #ffb9d4)` | `#8f1150` | `#ff9fc4` | `#7d0c44` |
| 2 to 7 | `linear-gradient(150deg, hsl(h 100% 92%), hsl(h 90% 80%))` | `hsl(h 75% 24%)` | `hsl(h 100% 80%)` | `hsl(h 80% 22%)` |
| 8 to 13 | `hsl(h 75% 24%)` | `hsl(h 100% 92%)` | `hsl(h 80% 22%)` | `hsl(h 100% 80%)` |

The hue `h` is entry `(colour - 2) % 6` of 145, 35, 275, 185, 65, 5. From 14 on the colours from 2 repeat. Every
card has `linear-gradient(135deg, rgb(255 255 255/.5), rgb(255 255 255/.06))` over its ground. Light and
dark use the same values.

## State files

`internal/web/static/states` has one made-up answer per file, for opening the page without a server. The
name says which: `setup-*` is `Setup`, `profile-*` is `Profile`, `settings*` is `Settings`, `banks` is itself and
the rest are `PeriodPage`. `earlier-1` to `earlier-5` answer `ago=1` to `ago=5` beside any weekly one, and
`earlier-month` beside `month`; `purchases` has one purchase of each kind, `disconnected-unread-*` is access that
ended before the first read, and `plain` a bank that gives no card numbers, times or references.

They never reach the program. `internal/web` embeds files by kind (`static/*.html`, `static/*.css`, `static/*.js`,
`static/fonts`) and never `static` as a whole, and a test there checks that no `states` folder was packed.
Whatever loads them lives in that folder too, so the page itself has no switch for it.
