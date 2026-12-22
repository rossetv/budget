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
| Data folder | `/data`: `budget.db`, `session.json` (the session of each connected bank), `push.json` (the key alerts are signed with) and `backups/` |
| Copies | one a day into `backups/`, the newest 14 kept, with neither a bank session, the bank key nor `push.json` |
| Before an update | the copy as it was goes into `backups/budget-version-N.db` (N the version it was), made with SQLite, never thinned out; if it cannot be made the update does not start. Nothing is copied for a new or current database |
| Putting a copy back | stop the app, delete a leftover `budget.db-journal` (left by a crash; SQLite would replay it over the copy), put the copy in the place of `budget.db`, owned by user 65532; `session.json` stays as it is. A bank whose session is not in `session.json`, as after the data folder was lost or the bank was disconnected, needs approving again |
| Bank key | `/run/secrets/bank-key.pem`, readable by the user above |
| Outgoing | `api.enablebanking.com`, the Access team's host, `nationalbank.kz` and, once someone switches alerts on, the push service of their device (`*.push.apple.com`, `fcm.googleapis.com`, `updates.push.services.mozilla.com`, `*.notify.windows.com`), all over HTTPS, through `HTTPS_PROXY` when set. The last is asked for exchange rates only, by the bare host (`www.` redirects), with no redirect followed and nothing of the household in the request |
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
| `GET /sw.js` | site | anyone until claimed, then a person | | the service worker, from `static/sw.js` |
| `GET /manifest.webmanifest` | site | anyone until claimed, then a person | | the web app manifest, from `static/manifest.webmanifest` |
| `GET /api/period?ago=0` | site | person | | `PeriodPage` |
| `GET /api/insights?range=week` | site | person | | `Insights`; `range` is `week` (the default) or `month`, anything else is 400 `bad-request` with field `range` |
| `GET /api/insights/top?range=week` | site | person | | `InsightsTop`: the biggest categories and places; `range` as above |
| `GET /api/insights/categories?range=week` | site | person | | `InsightsCategories`; `range` as above |
| `GET /api/insights/places?range=week` | site | person | | `InsightsPlaces`; `range` as above |
| `GET /api/insights/purchases?range=week&category=3` | site | person | | `InsightsPurchases` of a category, 0 being uncategorised; or `place=<key>` for a place. Exactly one of the two, else 400 `bad-request` with field `category`; 404 for a category that does not exist or a place with no purchases in the range |
| `GET /api/insights/day?date=2027-03-03` | site | person | | `InsightsDay`; 400 `bad-request` with field `date` for anything but a real day |
| `POST /api/refresh` | site | person | | `PeriodPage` of the current period, once the read is over or, after 90 seconds, as it stands while the read goes on |
| `GET /api/profile` | site | person | | `Profile`, and `pushKey`: the public half of the alert key, which the browser subscribes with |
| `PATCH /api/people/{id}` | site | admin; a person for their own `name` and `currency` only | `PersonChange` | 204; 400 `bad-request` with field `currency` for a code that is not one of `OwnCurrencies` or the account's own. Choosing a currency other than the account's calls `Rates.Wake` |
| `GET /api/people/{id}/picture` | site | person | | JPEG |
| `PUT /api/people/{id}/picture` | site | admin, or the person | JPEG or PNG | 204 |
| `DELETE /api/people/{id}/picture` | site | admin, or the person | | 204 |
| `POST /api/people` | site | admin | `NewPerson` | 204 |
| `DELETE /api/people/{id}` | site | admin | | 204 |
| `GET /api/settings` | site | admin | | `Settings` |
| `PATCH /api/settings` | site | admin | `SettingsChange` | 204 |
| `PUT /api/accounts` | site | admin | `AccountsChange` | 204; 409 `none-counts`, `currencies` or `unusable` |
| `PUT /api/tracking` | site | admin | `TrackingChange` | 204; 400 `future` with field `from` for a day after today. An empty `from` tracks everything; a body without `from` is 400 `bad-request`. Also marks that setup asked |
| `POST /api/tracking/preview` | site | admin | `TrackingChange` | `TrackingPreview`; 400 `future` as above |
| `POST /api/budgets` | site | admin | `BudgetInput` | 204 and the new budget is in `Settings.budgets`; 400 with the field at fault; 404 for a `pick` not in the list; 409 `same-day` with field `first` |
| `PUT /api/budgets/{first}` | site | admin | `BudgetInput` | 204, in place of that budget; errors as for `POST` |
| `DELETE /api/budgets/{first}` | site | admin | | 204; 404; 409 `only-budget` |
| `PUT /api/purchases/{id}/excluded` | site | person | `{"excluded": bool}` | 204; 400 with field `excluded` when missing; 409 when the row is locked; 403 and 404 as above |
| `POST /api/categories` | site | person | `CategoryInput`, with `income` for a category of money in | 204; 400 `bad-request` with field `name` or `icon`; 409 `name-taken` |
| `PATCH /api/categories/{id}` | site | person | `CategoryInput` | 204; 400 as for `POST`; 404; 409 `name-taken` |
| `DELETE /api/categories/{id}` | site | person | | 204; 404. Purchases and merchants that had it become uncategorised |
| `PATCH /api/merchants` | site | person | `MerchantRename` | 204; 400 with field `merchant` or `name` |
| `PUT /api/purchases/{id}/category` | site | person | `PurchaseCategoryChange` | 200, the `Purchase` as it now stands; 400 with field `categoryId` for a missing one, 0 being uncategorised; 403 `out-of-reach` and 404 as `Period` |
| `PUT /api/purchases/{id}/note` | site | person | `PurchaseNote` | 204; 400 with field `note` when missing or over 200 characters; 403 and 404 as above |
| `GET /api/purchases/{id}/receipt` | site | person | | JPEG, with `Cache-Control: private, no-cache` and an `ETag`; 304 on a matching `If-None-Match`; 403 and 404 as above, 404 too for a purchase with none |
| `PUT /api/purchases/{id}/receipt` | site | person | an image, JPEG or PNG | 200 `PurchaseReceipt`; 413 `too-large`; 415 `not-a-picture`; 403 and 404 as above |
| `DELETE /api/purchases/{id}/receipt` | site | person | | 204; 403 and 404 as above |
| `POST /api/budgets/preview` | site | admin | `BudgetInput` | `BudgetOutlook` of adding it, `changes` counting what it would change |
| `POST /api/budgets/{first}/preview` | site | admin | `BudgetInput` | `BudgetOutlook` of putting it in place of that budget |
| `GET /api/regular` | site | person | | `RegularPage`: `Coming`, `Later` and `Stopped` regular payments and free to spend |
| `PUT /api/regular/{stream}/out` | site | person | | `RegularPage` with that payment left out; 404 for a stream not listed |
| `DELETE /api/regular/{stream}/out` | site | person | | `RegularPage` with it counted again; 404 |
| `GET /api/limits` | site | person | | `Limits` |
| `PUT /api/limits/{category}` | site | person | `{"amount": cents, "every": "week" or "month"}` | `Limits`; 400 with field `amount` or `every`; 404 |
| `DELETE /api/limits/{category}` | site | person | | `Limits`; 404 |
| `GET /api/trends?by=week&category=…` | site | person | | `Trends`; `by` is `week` (default) or `month`, `category` optional; 400 with field `category` |
| `GET /api/search?q=…&person=…&category=…&min=1&page=0` | site | person | | `SearchResult`; `person` and `category` repeat, `q` is at most 200 characters, `min=1` keeps only larger amounts; 400 with the field at fault |
| `GET /api/rules` | site | person | | `RulesPage`, the rules in the order they are tried |
| `POST /api/rules/preview` | site | person | `RuleDraft` | `RulePreview` of what the rule would change, without making it |
| `POST /api/rules` | site | person | `RuleDraft` | `{rule, preview, rules}`; 400 with the field at fault |
| `PUT /api/rules/order` | site | person | `{"ids": [...]}`, every rule once | `RulesPage`; 400 with field `ids` |
| `DELETE /api/rules/{id}` | site | person | | `RulesPage` as it now stands; 404 |
| `PUT /api/push` | site | person | `{endpoint, keys: {p256dh, auth}, kinds: [1..5]}` | 204, saves this device for the person; 400 with field `endpoint` (only Apple's, Google's, Mozilla's or Windows' push service is accepted), `keys` or `kinds` |
| `DELETE /api/push` | site | person | `{"endpoint"}` | 204 |
| `POST /api/push/check` | site | person | `{"endpoint"}` | whether the device is this person's and the server key still matches |
| `GET /api/banks?country=IE` | site | admin | | `BankList`; no banks without a country |
| `DELETE /api/banks/{id}` | site | admin | | 204: disconnects `BankStatus.ID` |
| `POST /api/connect` | site | admin | `ConnectRequest` | `ConnectResponse` |
| `GET /connect/start?state=…` | connect | admin | | to the bank's approval page |
| `GET /connect/callback` | connect | admin | the bank's `code` and `state`, or `error` | to `/` or `/setup`, see below |
| `GET /api/setup` | site | anyone until claimed, then the admin | | `Setup` |
| `POST /api/setup/claim` | site | anyone until claimed | `ClaimRequest` | 204 |
| `POST /api/setup/admin` | site | admin | `AdminRequest` | 204 |
| `POST /api/setup/done` | site | admin | | 204, for good; 409 `none-counts` while no account counts |
| `/mcp` | mcp | person | | Claude's tools: reads, writes (admin-only for the budget, tracking start and counted accounts), and `refresh_from_bank`, which is `Reader.Refresh` with no visitor, answered with `get_budget` once the read is over or, after 60 seconds, as it stands while the read goes on |

- The insights figures are the household's, without who paid; `/api/insights/day` answers 403 `out-of-reach` for a day before the person's look-back, as `Period` does.
- A place with no merchant name has the key `NO-MERCHANT` and an empty name; `/api/insights/purchases?place=NO-MERCHANT` lists its purchases.
- Every insights page and the day sheet are in one currency: the person's own when every day the pages read has a rate (both ranges and the week before), else the account's. The hero's `spent` and the lists' `total` are the same figure. A person who may see only the current period gets no recap, streak, trend or change; `streak.edge` is set for a person with a look-back limit whose run has no over-budget week and reached the start of what they may count, whatever is stored before it.
- `/api/insights/day` gives an empty day, with no budget, for a day the person may see that is before the oldest stored period.
- `{first}` is a budget's first day, `2027-01-04`, or `beginning` (`BudgetBeginning`) for the one that has none.
- Until there is an admin, every other path under `/api` answers 409 `setup`, and `/` leads to `/setup`.
- Every other error under `/api` is a `Problem`. After a 204 the page reads again what it shows.
- Removing the admin, or changing their address, is refused by the store as well, and answers 409 `admin-fixed`.
- Changes are refused when they come from another site (`http.CrossOriginProtection`). The two
  `/connect` pages are plain page loads, which the one-time state guards instead. The state lasts
  ten minutes, works once for each of the two, and is lost when the app restarts.
- The purchase paths are open to every person, for a purchase within their look-back. The note is one line; a receipt is a picture of a purchase's receipt.
- Everything but `/static`, `/sw.js`, `/manifest.webmanifest` and a receipt is sent with `Cache-Control: no-store`; those are `private, no-cache`.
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

## Time zones

- Instants are stored as UTC microseconds since 1970 and sent to the page as UTC (`Z`). Entries' dates, budgets,
  periods and rates are calendar days (`YYYY-MM-DD`) with no zone, kept as the bank or the person wrote them.
- Each person has `Person.TimeZone`, an IANA zone such as `Europe/Dublin`; empty, the default, follows the
  browser. The page sends the browser's IANA zone in the `X-Time-Zone` header on every API call. The web layer
  resolves the effective zone as the person's own when set, else the header, else UTC, and puts it on the
  request context; `internal/view` and `internal/reader` work in that zone. MCP uses the person's own zone or
  UTC. Background reads, rates and daily copies use UTC internally.
- `PeriodPage.timeZone` names the effective zone the page's clocks are in, and `PersonDetail.timeZone` is the
  person's choice (`""` for automatic). The page formats instants with `Intl.DateTimeFormat` in that zone;
  `Purchase.Time`, `Freshness.Updated` and `Freshness.NextTry` follow it; `Freshness` timestamps are UTC in JSON.
- Setup no longer asks for a zone. A person chooses or clears their zone on their profile
  (`PATCH /api/people/{id}` with `timeZone`); the admin may do the same on another person's page.

## Entries and days

- `internal/bank` fills the booking date when the bank sends none. It takes the first of these: the value
  date; the transaction date; the day of the time in the reference, if that lies in the 31 days before the
  read; for an entry not yet booked, the day of the read. A booked entry with none of them, like any entry it
  cannot read, makes that account's read fail as `ErrUnavailable`, without anything from the entry in the
  error. `ErrUnreadable` is kept for a bank that will not give the account. It gives the bank's `HOLD` as
  pending, and works out `Entry.Kind` from the bank's codes, its description and the other side. A code with the word `REFUND` gives the card way, so that a credit with it is a refund of a purchase. It also sets `Entry.Kind`: a move between own accounts or pockets, an exchange, a zero-amount check, a declined, cancelled or scheduled payment, another status, or `foreign` for a currency other than its account's.
- `Entry.Day` is the day an entry counts on: the transaction date where the bank gives one, otherwise the booking
  date. It decides the day of a purchase and its period, the day of a top-up, and how far apart the two sides
  of a transfer are. The booking date is used only for the key and for how far back each read goes.
- The time in a reference is its first 8 characters, read as a hexadecimal number: a Unix time, a UTC instant.
  The bank does not document this. A purchase's `time` is that instant written in the person's time zone when it
  falls on its `Day` there. Otherwise it is empty and only the day shows. Within a day, purchases without a time
  come last.
- `Entry.MerchantCode` is the bank's `merchant_category_code`, trimmed, empty when it sends none. It is stored and decides nothing.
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

## Every transaction

- The list holds every entry of the counted accounts, not only spending. A `Purchase` carries `kind` (empty for a plain one, else `move`, `exchange`, `check`, `declined`, `cancelled`, `scheduled`, `other` or `foreign`) and `as` (`spending`, `refund` or `income`; a refund has a negative `amount`). A row dated after the current period shows when its period comes.
- `excluded` rows count in no total: day totals, `Spent`, budget left, Extra, pace and Claude's totals. `excludedBy` says `app` or `person`. The app excludes by default moves, exchanges, checks, declined, cancelled, scheduled and other-status payments, and `foreign` ones. Anyone flips a row with `PUT /api/purchases/{id}/excluded`.
- `locked` is `top-up` for the matched budget's top-up (`topUp` is true on it), which always counts, and `currency` for a `foreign` row, which never does; both answer 409 to the call above.
- The old rule that read a transfer to someone with the holder's name as an own move is gone. Past periods recount, so card repayments count as spending.

## Categories and merchants

- A category is a name of 1 to 30 characters and one of `CategoryIcons`, on the spending list or, with `income`, the income list (`DefaultCategories` holds only spending categories; the income ones, Budget allowance, Salary, Interest, Gifts and Other income, are added by a store migration, under a suffixed name such as `Salary (income)` where the plain one was taken). Names are unique across both lists. The category a matched top-up takes has `allowance`. A payer remembers an income category as a shop remembers a spending one. A new database starts with `DefaultCategories` (ids 1 to 12). People may rename, repicture and remove any of them and add others; the first twelve ids are never given again. Any person changes the list; it is the household's.
- A removed category leaves the purchases and merchants that had it without one; the store clears them with `ON DELETE SET NULL`.
- A purchase's category is its own pick (`Entry.Category`, nil for none, a pointer to 0 for uncategorised), else the category remembered for its merchant (`Merchants`), else uncategorised. `Purchase.Category` and `CategoryID` are the result.
- A pick on a purchase becomes its merchant's remembered category, for purchases first received afterwards. Setting it, by a pick or as the merchant's default, first pins every purchase of that merchant already there to the category it shows, so nothing already there changes.
- A merchant is keyed by `MerchantKey` of the shop name `view` shows (`Purchase.Merchant`): case and spacing are ignored. Its rule holds a custom name (`Purchase.Name` when set, otherwise the bank's) and a default category. `Profile`, `Settings` and `PeriodPage` carry `Categories` for the pickers. A `Purchase` carries `note` (empty when none) and `receipt` (the address of its photo with a version, empty when none). `receiptKind` is `photo`, `pdf` or empty. `categorySet` says who set the category shown: `person`, `claude`, `rule`, `frozen` (pinned for the merchant), `shop` (the shop's or payer's default shows) or `none`. A purchase with its own category row reads that row's setter, even when its category does not fit the flow and none shows; with no own row it reads `shop` or `none`, and a top-up reads `none` even while the allowance category shows. It has no `ownCategory` or `merchantCategoryId`.
- A pending purchase's category, note and receipt follow it to its booked entry, which has a new key. `SaveRead` gives them, in this order, to the same entry sent again; to an entry new in that read that matches in content, direction, amount and currency within seven days; else one of the same merchant that fits best, with the same direction and currency, within seven days and an amount within 30%; else the only entry of the same amount. What no entry takes is kept for 14 days and offered to later reads; a hold the bank cancels loses them after that.
- Claude's `purchase` carries `kind`, `as`, `refund`, `excluded`, `excludedBy`, `locked`, `topUp`, and `way` for how it was paid. `income_totals` totals money in; `set_exclusions` excludes or includes by id; `create_category` takes `income`; `what_is_not_counted` lists these rules. It carries `categoryId` and `categorySource`, which takes the six `categorySet` values, and `receiptKind`; the bank's text and every name (`category`, `merchant`, `customName`, `account`, `shop`) sit under its `untrusted` object, where `shop` is the custom name when one is shown.
- Claude reads a purchase's note as `untrusted.note`, cut to 300 characters like other text, and a `hasReceipt` flag. `get_purchase` adds the receipt as an image part, only for a purchase within the person's look-back. Claude cannot write a note or a receipt.
- `set_purchase_categories` takes a category id, `none` or `shop` (follow the shop's default again) for each purchase and changes only that purchase, never a shop's default. `set_merchant_category` sets only that default and changes no existing purchase. Given an income category it sets the payer's default instead, and is refused for a shop the person sees no money in from; it reports the stored payer default as `before`, and `changed` false when it is already that. `none` removes the shop's default and the payer's too when one is stored.

## The budget

- `Period` is what one budget covers, and `Rhythm` which days start one: a weekday from 1, Monday, to 7, or a
  day of the month, whose last day stands for one it lacks. A monthly rhythm keeps the day it was given: a 31st
  stays a 31st. Until a budget is known it is a week from Monday.
- The budgets are `Ledger.Budgets`, ordered by `First`, the one with none first, and no two share a `First`.
  Each holds from its `First` until the day before the next one's, the last without an end. An empty `First`
  is "from the beginning". A typed budget takes its rhythm from its first day: weeks begin on that weekday,
  months on that day of the month. With no first day, the rhythm sent is used. Time before the first budget is
  divided in its rhythm carried backwards, and has no budget.
- `Kept.Periods` are the frozen periods: earlier periods whose budget no longer depends on what is stored.
  Ticking, unticking and disconnecting save `Rules.Keep` first, which freezes matched periods only; a typed
  one is always worked out. Each budget change (`Rules.Plan`) freezes every finished period of a matched budget
  as it shows, so that no later transfer touches it; only the periods the changed budget governs are worked out
  again first. A frozen period wins over the list for the days it covers, and runs of alike
  frozen periods show as one `BudgetEntry`. Frozen periods may have gaps, where a change of budget forgot some.
  A listed run of frozen periods that is not in `Ledger.Budgets` is changed and removed like any other entry,
  named by its first day; only a first that names neither gives `ErrNotFound`. The `pick` of such an entry is
  `gone` when no transfer known now brought its amount; its periods stay as frozen, and a change of the entry
  keeps them where its transfer would have to work them out again. Frozen periods of another rhythm than the
  budget that holds them are worked out again whenever that budget is changed, or saved as it is: so are the
  single days without a budget that an update from before the list leaves, and they become its periods. A run of
  them has no `amount`, whichever transfer is known now.
- The update turns the old budget into one `BudgetItem` whose `First` is the day after the last kept period, or
  empty when none was kept. The kept periods stay.
- `Rules.Plan` is the only place that works out an edit, and `Rules.Outlook` what it would do, which is what
  the preview shows. The store saves a `BudgetPlan` whole and in one transaction: the new list, and
  the whole list of frozen periods as it must be after the change (`Periods`, oldest first, gaps allowed), in
  place of the old. A period the edit touches is left out or cut; the others are as they were. Nothing else of
  the stored data changes.
- A budget is changed, or removed, as one entry: `Was` names it by its first day, which may itself be changed.
  After a removal the budget before it carries on; with none before it, those days have no budget. The only
  budget can be changed and not removed (`ErrOnlyBudget`). A first day another budget has is `ErrSameDay`, and
  saves nothing.
- A period is made from its whole rhythm, and its budget is the one holding its uncut first day. It is then
  cut where that budget ends: the period in which another budget begins ends the day before and keeps its
  whole budget, and pace and "left by" use that end. Then it is cut at the tracking start. No period after
  the one holding today is made, so a budget that begins later changes nothing before its day.
- Until a matched budget's top-up arrives, budget left is 0 and `Now.expected` (`amount`, `on`, `late`) is set. On the due day the budget line is hollow, "due today"; from the day after, `late` is true and it shows in the warning colour. The top-up row is tinted with a "Budget allowance" badge.
- A matched budget follows its transfer's own days. When its first day is not one of them, it opens with a short
  period up to the next, whose budget is the latest such transfer before the first day, or none. `Opens` of
  `BudgetOutlook` is where the first full period begins.
- A matched budget keeps its transfer by `Pick`. An empty `Pick` leaves the choice to the app, and a pick equal
  to the app's own choice is saved empty, whether or not another budget follows. Where one does, what the budget
  brought is not left to later transfers: see the frozen periods above.
- An amount kept in another currency than the accounts that count now is no budget.
- `RegularTransfer.ID` is made by `internal/rules`, holds the length and a hash (for example `week/<hash>`) and no longer the weekday, and is the same each time it is worked out. A pick keeps working when the most common weekday changes.
- Settings and setup show `BudgetStatus.transfers`: with none and `looked`, nothing was found and the budget can
  be set by hand or left to matching; with one from the owner's own accounts, it is the app's `choice` and
  `inUse`; with only payments from outside, none is `choice` or `inUse` until the admin picks.
- `Settings.budgets` lists every `BudgetEntry` newest first: those that begin later, the one that holds today,
  the earlier ones. `current` and `next` are what the Settings row names, `next` the one that begins soonest
  after today. A matched entry's `amount` is its transfer's latest by its last day or today, null with none.
- Setup's budget step adds the first budget with `POST /api/budgets`, with or without a first day.

### Who does what

| | Does |
|---|---|
| `internal/store` | saves `Ledger.Budgets`, `Kept`, rates and what a person or the installation holds; knows no rule. `ChangeBudgets` runs the function it is given on the ledger inside its transaction |
| `internal/rules` | works out every period, budget, plan and outlook from the whole `Ledger`, the tracking start applied last; knows nothing of who is looking or of currencies |
| `internal/reader` | `SetTracking` and `ChangeBudgets`: checks the day, takes the clock and the request's time zone, and joins `Store` and `Rules`; the frozen periods saved are those `Plan` gives |
| `internal/view` | what each person sees: hides what the tracking start and the look-back hide, translates, and fills `Settings` and the previews |
| `internal/web` | checks each field of input, who may ask, and turns errors into `Problem`s |

## Tracking start

- `Installation.TrackFrom` is the first day purchases are shown, empty for all. `Ledger.Installation` carries
  it to rules, which gives them the whole ledger and clips spending and periods last. The balance, the
  matching of budgets and the telling of own transfers from spending still use everything stored.
- A purchase before it appears nowhere for anyone, the admin included: not in the page, a total, an earlier
  period, a card list (`OwnedWay`, `Settings.olderWays`) or Claude's answers. Nothing is deleted, so moving
  it earlier or removing it brings everything back as it was.
- A period that holds the tracking start begins on it and keeps its whole budget. `Oldest` stops there, and
  `ago` past it is a `*NotTrackedError`, which `/api/period` answers as 404 `not-found`. `PeriodPage.trackFrom`
  and `PurchaseList.trackFrom` give the day, so that the page can say that one cannot go further back and
  Claude can say when tracking began; `PurchaseList.since` is the later of that and the look-back.
- `Reader.SetTracking` refuses a day after today in the person's time zone with `ErrFuture`, and sets
  `Installation.TrackingAsked` whatever the day. `TrackingPreview.hidden` is `Rules.Hidden(from)`.

## Cards

- A way is listed (`OwnedWay`) only when it was used since the tracking start, or never used. A way used only
  before the start is not listed, and `Settings.olderWays` lists such cards (digits, network when known, person), its length their count. One never used, as a card given by
  its digits, is listed with `lastUsed` empty: that is how "never used" differs from "used only before the start".
- `lastShop` is the name of the purchase of `lastUsed`; `shops` are the names it was used at since the start,
  each once, newest first, at most 50. Searching matches digits or any of `shops`.
- A way that is not listed still belongs to its person. A `PersonChange.pays` never changes the owner of a way
  it does not name, so saving a list does not untick what the list did not show.

## Each person's currency

- `Person.Currency` is a code from `OwnCurrencies` or the account's own, empty until chosen (then amounts are
  in the account's currency). A person sets their own through `PATCH /api/people/{id}`; the admin sets anyone's.
  A member who asks for another person's, or for more than their `name` and `currency`, is refused with 403.
- Everything is worked out in the account's currency; `internal/view` translates last, each shown amount on
  its own, rounded half away from zero, so a translated total can differ from the sum of its rows by the last
  digit, and by a few units over many rows. The rate is one for a whole period: today's for the current one, the last day's for a finished one.
  Each purchase is translated at the rate of the period it falls in, so a `PurchaseList` over several periods has
  no one rate and each of its purchases carries its own `rate`. In the page `rate` is the page's.
- A `Cents` is a count of the smallest unit of its own `Currency`, 10^-`decimals` of the unit. A translated
  amount is `round(a * rate * 10^to.decimals / 10^from.decimals)`, half away from zero, for the account's amount
  `a`. `Shown` gives the decimals as shown: tenge none, so a translated tenge amount is whole tenge. A purchase's
  `original` keeps the bank's own currency and decimals, and carries `approximate` (boolean, present and true only when the amount was worked out and is not the only fit). When the person's currency is the account's, nothing is
  translated: no `rate`, decimals as they are. The same holds for `from == to`. Settings stays in the account's currency.
- A currency equal to the account's own is stored as empty. While no account counts, any of `OwnCurrencies` is
  allowed. If the account's currency later becomes the one chosen, nothing is translated.
- `Rates.Rate(from, to, day)` is a pair worked out through the tenge from the days `Store.RatesOn` holds, and
  `Rate.Day` is the day it is really from. It never asks the source. With none, `ErrNoRate`: amounts stay in
  the account's currency and `RateLine.why` is `none`.
- `internal/fx` asks the source for every day of the last 400 days, newest first, about one a second, then
  once a day, and only while somebody has a currency other than the account's. `Rates.Wake` starts it at once
  and never waits. Each day is saved for every currency the source gives, in tenge per unit, by
  `Store.SaveRates`. A day before today already saved is never overwritten; a day answered without rates is saved
  with none, so it is not asked again; a day the source did not answer is asked again later.
- `RateLine.day` is set only when the rate is from over 3 days before the day it stands for.

## Setup's tracking step

- The step `tracking` comes after `accounts` and before `budget`: an account counts and
  `Installation.TrackingAsked` is not set. It is answered with `PUT /api/tracking`, which sets it for any day,
  empty included. `Setup.today` and `Setup.earliest` give the page "this month" and "everything the bank gives".
- An installation that was set up before the step existed has `TrackingAsked` and `SetUp` set by the update,
  so it is never asked, and nothing it shows changes until somebody chooses a start, a budget or a currency.
- `Profile.rate` is today's rate for the person's own currency, or why there is none, and `Profile.accountCurrency`
  the account's, for the list "Show amounts in".

## The page

- `ago` counts periods back. Asking past the look-back gives 403 `out-of-reach`, and past the oldest period
  stored 404 `not-found`.
- Every amount is in `currency`, with `decimals` digits after the point; an amount said "without cents" is in
  whole units. For a person who chose another currency and has a rate, `currency` is theirs, `rate` says how the
  amounts were translated (`from` the account's, `to` theirs) and each purchase has `paid`, the account's own
  amount, for the details. Without a rate the amounts stay in the account's currency and `rate.why` says so.
  `inAccount` is null except in `View.PeriodBoth`, for Claude, which gets each amount in both currencies and
  the rate.
- `Period.nextEvery` and `Period.nextTopUp` are the rhythm and kind of the budget that covers the day after the
  period, which can differ from this one's when another budget begins there; for the last budget they are its
  own. `nextEvery` is empty only when no budget covers that day.
- `BudgetOutlook.span` holds both ends and is null when `changes` is 0. `changes` counts every period that
  changes, `hidden` how many of them are before the tracking start, and `length` is their length, empty when mixed.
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
  names the account. The sheet shows the merchant's custom name in its heading and the bank's own name under
  `Merchant:` once renamed, and lets a person rename the merchant, choose the purchase's category (the list
  of categories comes with the page) or make that category the merchant's default. The list row shows the
  category under the name when it has one.
- The `/connect` pages lead back with `connect=` in the address: `done`, `added` (another bank, whose accounts
  are to be ticked), `cancelled`, `failed` or `no-account`. They lead to `/setup` while setup is unfinished,
  otherwise to `/`.
- The setup code is eight characters from `ABCDEFGHJKMNPQRSTUVWXYZ23456789`. Case, spaces and dashes do not matter.
  The fifth wrong one locks it.
- Names are 1 to 30 characters. A picture is at most 1 MB and 1024 pixels a side; the page
  draws it as a 512 pixel square JPEG first, which also turns a phone's own formats into one the server reads.
- A receipt is at most 3 MiB, JPEG or PNG, up to 3200 pixels a side; the page shrinks it first, and the server redraws it to fit 1600 pixels as a JPEG. It is kept in the database, so every receipt is in every daily copy: receipts grow the database and the copies.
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

The program `go run ./cmd/dev` has states of its own, among them `every-kind` (one row of each kind), `budget-due`, `budget-late` and `budget-here`: `go run ./cmd/dev -state budget-due -day 2027-05-10`.

They never reach the program. `internal/web` embeds files by kind (`static/*.html`, `static/*.css`, `static/*.js`,
`static/*.webmanifest`, `static/*.png`, `static/fonts`) and never `static` as a whole, and a test there checks that no `states` folder was packed.
Whatever loads them lives in that folder too, so the page itself has no switch for it.
