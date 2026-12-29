# Contract between the parts

For whoever changes one part of the app without reading the others. The types are in
[internal/model](../internal/model): `page.go`, `coach.go` and `weather.go` are the JSON, `ports.go` the interfaces, `bank.go` and
`people.go`, `budget.go`, `goals.go` and `own.go` what is stored and how accounts are told apart, `sight.go`, `assets.go`,
`prices.go` and `plans.go` what is private and the `view_*.go` files their pages. This page holds only what
types cannot say.

## Running it

| What | Value |
|---|---|
| Port | 8080, plain HTTP, every address |
| Doors | optional, `POST /drop` alone: the socket `BUDGET_PUBLIC_DOOR` (mode 0666, so its folder's mode is the lock; one left behind is removed at start) takes public links, and the address `BUDGET_APPS_DOOR` takes links for other apps |
| Health | `GET /health` on 127.0.0.1:8081 only, so nothing outside the container reaches it. `budget health` asks it and exits 0 or 1, as the image has no shell |
| User | 65532:65532 |
| Data folder | `/data`: `budget.db`, `session.json` (the session of each connected bank), `push.json` (the key alerts are signed with), `price-key.json` (the key for share prices and what is known of it, mode 0600, once set) and `backups/` |
| Copies | one a day into `backups/`, the newest 14 kept, with neither a bank session, the bank key, `push.json` nor `price-key.json` |
| Before an update | the copy as it was goes into `backups/budget-version-N.db` (N the version it was), made with SQLite. Once there are 14 daily copies, one older (by file time) than the oldest of them is removed, never the newest such copy. If it cannot be made the update does not start. Nothing is copied for a new or current database |
| Putting a copy back | stop the app, delete a leftover `budget.db-journal` (left by a crash; SQLite would replay it over the copy), put the copy in the place of `budget.db`, owned by user 65532; `session.json` stays as it is. A bank whose session is not in `session.json`, as after the data folder was lost or the bank was disconnected, needs approving again |
| Bank key | `/run/secrets/bank-key.pem`, readable by the user above |
| Outgoing | `api.enablebanking.com`, the Access team's host, `nationalbank.kz`, once the admin sets a price key `www.alphavantage.co`, once someone allows their location `api.open-meteo.com` (a rounded place and nothing else; see [Weather](#weather)) and, once someone switches alerts on, the push service of their device (`*.push.apple.com`, `fcm.googleapis.com`, `updates.push.services.mozilla.com`, `*.notify.windows.com`), all over HTTPS, through `HTTPS_PROXY` when set. A copy to an app in `BUDGET_HANDOVER` goes to its inside address over plain HTTP and never through the proxy. `nationalbank.kz` is asked for exchange rates only, by the bare host (`www.` redirects), with no redirect followed and nothing of the household in the request; the price source is under [Share prices](#share-prices) |
| Lost admin account | `budget admin <new address>`, run in the container. It uses a method of `internal/store` that is not in the `Store` interface, as nothing else may change that address |

Every setting not marked optional is required. One that is missing or malformed is named in the log and the app exits.

| Setting | Example |
|---|---|
| `BUDGET_SITE` | `https://budget.example.test`, no slash at the end |
| `BUDGET_ACCESS_TEAM` | `example.cloudflareaccess.com` |
| `BUDGET_AUDIENCE_SITE` | the audience tag of the Access application for the site |
| `BUDGET_AUDIENCE_CONNECT` | the one for `/connect` |
| `BUDGET_AUDIENCE_MCP` | the one for `/mcp` |
| `BUDGET_BANK_APPLICATION` | the Enable Banking application id |
| `BUDGET_HANDOVER` | optional: `https://files.example.com/drop#=http://files:8080/drop`, comma-separated, each host once |
| `BUDGET_PUBLIC_DOOR` | optional: `unix:/door/public.sock`, an absolute path |
| `BUDGET_APPS_DOOR` | optional: `192.0.2.10:8082`, one IP address and a port, never every address. With it set, the site's `/drop` takes public links alone; without it, both kinds |
| `BUDGET_UPLOAD_URL` | optional: `https://drop.example.test/budget`, lower case, with a path and no slash at the end: where a public link points. Without it, `<BUDGET_SITE>/drop` |

The return address to register with Enable Banking is `<BUDGET_SITE>/connect/callback`.

## Paths

The proof is the `Cf-Access-Jwt-Assertion` header. "Person" is anyone in the app, the admin included.
Without a valid proof for that part of the site, or for an address that is nobody's, the answer is a 403
with an empty body, under `/api` too. That is the one error there that is not a `Problem`. Only `/drop` takes no proof.

| Path | Proof | Who | Takes | Gives |
|---|---|---|---|---|
| `GET /` | site | person | | the page; to `/setup` for the admin until the step is `done` |
| `GET /setup` | site | anyone until claimed, then the admin | | the setup page; to `/` once done |
| `GET /static/…` | site | anyone until claimed, then a person | | scripts, styles, fonts |
| `GET /sw.js` | site | anyone until claimed, then a person | | the service worker, from `static/sw.js` |
| `GET /manifest.webmanifest` | site | anyone until claimed, then a person | | the web app manifest, from `static/manifest.webmanifest` |
| `GET /api/period?ago=0` | site | person | | `PeriodPage` |
| `GET /api/insights?range=week` | site | person | | `Insights`: the overview, the total and the four biggest categories and places; `range` is `week` (the default) or `month`, anything else is 400 `bad-request` with field `range`. Where part of the range is older than the reader may see, `hero.since` is the first day they may |
| `GET /api/insights/categories?range=week` | site | person | | `InsightsCategories`; `range` as above |
| `GET /api/insights/places?range=week` | site | person | | `InsightsPlaces`; `range` as above |
| `GET /api/insights/purchases?range=week&category=3` | site | person | | `InsightsPurchases` of a category, 0 being uncategorised; or `place=<key>` for a place. Exactly one of the two, else 400 `bad-request` with field `category`; 404 for a category that does not exist or a place with no purchases in the range. A category can be asked for by the days of a bar of the trends, `first=` and `last=` in place of `range`: 400 with field `first` or `last` for what is no day, a `first` after today, a `last` before `first` or more than a month or so after it, and refused as `/api/insights/day` is before what the reader may see |
| `GET /api/insights/day?date=2027-03-03` | site | person | | `InsightsDay`; 400 `bad-request` with field `date` for anything but a real day; 404 for a day after the current week or before tracking begins |
| `POST /api/refresh` | site | person | | `PeriodPage` of the current period, once the read is over or, after 90 seconds, as it stands while the read goes on |
| `POST /api/weather` | site | person | `{"latitude", "longitude"}`, rounded | `WeatherNow`; 400 `bad-request`, 429 `weather-often`, 502 `weather-source`; see [Weather](#weather) |
| `GET /api/profile` | site | person | | `Profile`, and `pushKey`: the public half of the alert key, which the browser subscribes with |
| `PATCH /api/people/{id}` | site | admin; a person for their own `name`, `currency` and `timeZone` only | `PersonChange` | 204; 400 `bad-request` with field `currency` for a code that is not one of `OwnCurrencies` or the account's own, and with field `timeZone` for a name that is not a known time zone (empty is allowed). Choosing a currency other than the account's calls `Rates.Wake`. 409 `card-taken` for a way of paying another member holds, without `move` |
| `GET /api/people/{id}/picture` | site | person | | JPEG |
| `PUT /api/people/{id}/picture` | site | admin, or the person | JPEG or PNG | 204 |
| `DELETE /api/people/{id}/picture` | site | admin, or the person | | 204 |
| `POST /api/people` | site | admin | `NewPerson` | 204; 409 `card-taken` for a card a member holds, without `move` |
| `DELETE /api/people/{id}` | site | admin | | 204 |
| `GET /api/settings` | site | admin | | `Settings` |
| `PATCH /api/settings` | site | admin | `SettingsChange` | 204 |
| `PUT /api/accounts` | site | admin | `AccountsChange`, whose `was` is every account that counted when the page was drawn | 204; 400 with field `was` when missing; 409 `changed` when others count by now, `none-counts`, `currencies`, `unusable` or `not-shared`; 409 `loses-transfer`, see [The budget](#the-budget) |
| `PUT /api/tracking` | site | admin | `TrackingChange` | 204; 400 `future` with field `from` for a day after today. An empty `from` tracks everything; a body without `from` is 400 `bad-request`. Also marks that setup asked |
| `POST /api/tracking/preview` | site | admin | `TrackingChange` | `TrackingPreview`; 400 `future` as above |
| `POST /api/budgets` | site | admin | `BudgetInput` | 204 and the new budget is in `Settings.budgets`; 400 with the field at fault; 404 for a `pick` not in the list; 409 `same-day` with field `first` |
| `PUT /api/budgets/{first}` | site | admin | `BudgetInput` | 204, in place of that budget; errors as for `POST` |
| `DELETE /api/budgets/{first}` | site | admin | | 204; 404; 409 `only-budget` |
| `PUT /api/purchases/{id}/excluded` | site | person | `{"excluded": bool}` | 204; 400 with field `excluded` when missing; 409 when the row is locked; 403 and 404 as above |
| `POST /api/categories` | site | person | `CategoryInput`, with `income` for a category of money in | 204; 400 `bad-request` with field `name` or `icon`; 409 `name-taken` |
| `PATCH /api/categories/{id}` | site | person | `CategoryInput` | 204; 400 as for `POST`; 404; 409 `name-taken` |
| `GET /api/categories/{id}/uses` | site | person | | `CategoryUses`: the purchases in it that the person may see (`limited` when their look-back may hide more), whether it has a limit, and its number of rules; 404 |
| `DELETE /api/categories/{id}` | site | person | | 204; 404. Purchases and merchants that had it become uncategorised, and goals lose it; its limit and its rules go |
| `PATCH /api/merchants` | site | person | `MerchantRename` | 204; 400 with field `merchant` or `name`; 404 for a shop or payer in no row the person may see, on the budget's list or an account's statement; 409 `changed` when the custom name is neither `was` nor the new one (a custom name spelled as `merchant` counts as none for an empty `was`), without naming it |
| `PUT /api/purchases/{id}/category` | site | person | `PurchaseCategoryChange` | 200, the `Purchase` as it now stands; 400 with field `categoryId` for a missing one, 0 being uncategorised; 403 `out-of-reach` and 404 as `Period`; 409 `changed` with `categoryId`, the one it shows now, when that is neither `was` nor the new one |
| `PUT /api/purchases/{id}/note` | site | person | `PurchaseNote` | 204; 400 with field `note` when missing or over 200 characters; 403 and 404 as above; 409 `changed` with `note`, the note as it now is, when it is neither `was` nor the new one |
| `GET /api/purchases/{id}` | site | person | | `PurchaseList` of that one purchase; 403 and 404 as above |
| `GET /api/purchases/{id}/receipts/{receipt}` | site | person | | the JPEG, or the PDF as a download, with `Cache-Control: private, no-cache` and an `ETag`; `?download` makes a photo a download too, the file named after the receipt, a later one of the same name numbered; 304 on a matching `If-None-Match`; 403 and 404 as above, 404 too for a receipt that is not this purchase's |
| `POST /api/purchases/{id}/receipts` | site | person | a JPEG, PNG or PDF with its `Content-Type`, and optionally its name, percent-encoded, in `X-Receipt-Name`; from the page, the person it was picked under in `X-Receipt-Person` | 200 `PurchaseReceipt`: `{receipt, already}`, `already` true when the purchase held this file and nothing was added; 409 `receipts-full`, or `another-person` where `X-Receipt-Person` is not who is signed in, before anything else about the purchase; 413 `too-large`, or `too-costly` for a picture that takes too much memory to open; 415 `not-a-picture`; 400; 403 and 404 as above |
| `DELETE /api/purchases/{id}/receipts/{receipt}` | site | person | | 204, that receipt only; 403 and 404 as above, 404 too for a receipt that is not this purchase's |
| `POST /api/budgets/preview` | site | admin | `BudgetInput` | `BudgetOutlook` of adding it, `changes` counting what it would change |
| `POST /api/budgets/{first}/preview` | site | admin | `BudgetInput` | `BudgetOutlook` of putting it in place of that budget |
| `GET /api/regular` | site | person | | `RegularPage`: `Coming`, `Later` and `Stopped` regular payments and free to spend |
| `PUT /api/regular/{stream}/out` | site | person | | `RegularPage` with that payment left out; 404 for a stream not listed |
| `DELETE /api/regular/{stream}/out` | site | person | | `RegularPage` with it counted again; 404 |
| `GET /api/limits` | site | person | | `Limits` |
| `PUT /api/limits/{category}` | site | person | `{"amount": cents, "every": "week" or "month", "currency": code, optional}` | `Limits`; 400 with field `amount`, `every` or `categoryId`; 404; 409 `changed` |
| `DELETE /api/limits/{category}` | site | person | | `Limits`; 404 |
| `GET /api/trends?by=week&category=…` | site | person | | `Trends`; `by` is `week` (default) or `month`, `category` optional; 400 with field `category`; 404 for a category that does not exist or is of money in |
| `GET /api/search?q=…&person=…&category=…&min=1&page=0` | site | person | | `SearchResult`, whose `older` says that some match, on this page or not, is from before tracking began; `person` and `category` repeat, `q` is at most 200 characters, `min=1` keeps only larger amounts; 400 with the field at fault |
| `GET /api/rules` | site | person | | `RulesPage`, the rules in the order they are tried |
| `POST /api/rules/preview` | site | person | `RuleDraft`, with `id` for a change to that rule | `RulePreview` of what saving it would change, without saving; the refusals of saving; 404 for an unknown `id` |
| `POST /api/rules` | site | person | `RuleDraft` | `{rule, preview, rules}`; 400 with the field at fault, or `rule-exists`; 409 `changed` |
| `PUT /api/rules/{id}` | site | person | `RuleDraft` | as `POST /api/rules`, the rule changed in its place; 404 |
| `PUT /api/rules/order` | site | person | `{"ids": [...]}`, every rule once | `RulesPage`; 400 with field `ids`, or `rule-exists` |
| `DELETE /api/rules/{id}` | site | person | | `RulesPage` as it now stands; 404 |
| `GET /api/accounts` | site | person | | `AccountsPage`: the accounts and things kept by hand the person may see, what they have and owe, and their net worth; see [Net worth](#net-worth) |
| `GET /api/accounts/{id}` | site | person | | `AccountPage`; for the account's owner only, `people` and `give_to`, whom they may make the owner; 404 |
| `GET /api/accounts/{id}/entries?before=2027-01-04` | site | person | | `AccountEntries`: whole days, newest first, older than `before` when given; a row may carry `plan_line` (the line of the reader's own plan it ticks) and `theirs` (a `move` with neither side known to be the reader's own); `since` when a look-back limits the reader on this account; `months` on the first page, see [Net worth](#net-worth); 400 with field `before`; 404 |
| `PUT /api/accounts/{id}/viewers` | site | the account's owner | `{"people": [ids], "was": [ids], "counted": bool, "counts": bool}`, with `agreed` and `check` as in `AccountsChange` | 204; 400 with field `people`, `was`, `counted` or `counts` when missing; 404 for an account that is not the person's, or for ticking themselves or nobody; 409 `changed`, `counts`, `not-shared`, or as `PUT /api/accounts`; 403 for a member making one count. See [Who sees what](#who-sees-what) |
| `PATCH /api/accounts/{id}` | site | the account's owner | `{"name", "icon"}`, either or both | 204; 400 `bad-request` with field `name` or `icon`, or an empty field with neither; 404 for an account that is not the person's. See [Names and icons](#names-and-icons) |
| `PATCH /api/cards/{last4}` | site | admin | `{"name"}` | 204; 400 with field `last4` for anything but four digits, or `name` |
| `PUT /api/accounts/{id}/owner` | site | the account's owner | `{"person": id}` | 204; 400 with field `person`; 404 unless the account is the asker's and, of the asker and the person, one is the admin and the other a member |
| `GET /api/currencies` | site | person | | the codes a thing kept by hand can be offered in: those of the newest rates kept, `KZT` and the person's own |
| `POST /api/assets` | site | person | `AssetInput` | `{"id"}`; 400 with field `name`, `kind`, `currency` (no rate for it), `amount`, `units`, `price`, `symbol` or `exchange` |
| `PUT /api/assets/{id}` | site | the owner | `AssetInput` | 204; 400 as for `POST`; 404; 409 `units-fixed` or `ticker-fixed`, see [Shares](#shares) |
| `DELETE /api/assets/{id}` | site | the owner | | 204; 404. Its purchases and sales go with it |
| `GET /api/assets/{id}` | site | the owner or a ticked person | | `HoldingPage` of shares; `own` is null for anybody but the owner; 404 |
| `POST /api/assets/{id}/moves` | site | the owner | `{"moves": [{kind, day, units, price, fee}], "skip_known": bool, "dry": bool}` | `HoldingChange`; see [Shares](#shares) for this and the next three |
| `PUT /api/assets/{id}/moves/{move}` | site | the owner | `{"move": {kind, day, units, price, fee}, "dry": bool}`, the whole move | `HoldingChange` |
| `DELETE /api/assets/{id}/moves/{move}` | site | the owner | `{"dry": bool}`; a body is required, `{}` will do | `HoldingChange` |
| `PUT /api/assets/{id}/count` | site | the owner | `{"units", "day", "dry": bool}` or `{"clear": true, "dry": bool}` | `HoldingChange` |
| `PUT /api/assets/{id}/viewers` | site | the owner | `{"people": [ids], "was": [ids]}` | 204; 400 with field `people` or `was`; 404, also for an unknown person; 409 `changed` |
| `GET /api/tickers?q=…` | site | person | | the `Listing`s found; `q` is 1 to 64 characters, 400 with field `q`; refusals as below |
| `GET /api/tickers/price?symbol=…` | site | person | | a `Quote`, which is not stored; 400 with field `symbol`; refusals as below |
| `GET /api/price-key` | site | admin | | `KeyStatus`: the state and the day a daily round last brought a price, never the key or how many lookups were used |
| `PUT /api/price-key` | site | admin | `{"key"}` | `KeyStatus`, after trying the key; 400 with field `key`; 409 `key-refused`, and the key is not kept. One that could not be tried is kept as `untried` |
| `DELETE /api/price-key` | site | admin | | 204 |
| `GET /api/plan?of=…` | site | person | | `PlanMonth`, this month of the person's own plan, or of the plan of `of`; 404 unless they ticked the person |
| `POST /api/plan/lines` | site | person | `[PlanLine, …]` | `{"ids"}`, all or none; 404 for an account the person may not see; 409 for a line that cannot be kept or a plan past 200 lines, with a sentence as text |
| `PUT /api/plan/lines/{id}` | site | the maker | `PlanLine` | 204; 404; 409 as for `POST` |
| `DELETE /api/plan/lines/{id}` | site | the maker | | 204; 404 |
| `GET /api/plan/lines/{id}/payments?due=…` | site | the maker | | the `PlanPayment`s that can be picked for that due time; 400 with field `due` for a day the line does not fall due on, or one over 11 years from today; 404 |
| `PUT /api/plan/lines/{id}/tick` | site | the maker | `{due, paid, amount, payment}` | 204; `paid` left out takes back what was said; `payment` is one of the list above, with no `amount`: with `paid` true the one that paid, with `paid` false one that did not, after whose day another still ticks the time off; 400 with field `due`, `paid` or `amount` (the last two only beside a `payment`); 409 with a sentence for an `amount` of 0 or less, one too large or one sent without `paid` true; 404 |
| `PUT /api/plan/viewers` | site | the maker | `{"people": [ids], "was": [ids]}` | 204; 400 with field `people` or `was`; 404 for an unknown person or oneself; 409 `changed` |
| `GET /api/plan/repeats` | site | person | | `Repeat`s: what repeats in the accounts the person may see and no line of theirs covers; `own` marks a move between accounts of one person, `like` names the line that may already be the payment |
| `GET /api/goals` | site | person | | `GoalsPage` |
| `POST /api/goals` | site | person | `NewGoal` | `GoalChange`; 400 with field `name`, `price`, `target`, `category`, `note`, `owners`, `saving`, `first` or `token`; 409, also `used` or `void` for its `token` |
| `POST /api/goals/plan` | site | person | `GoalPlanAsk` | `GoalSuggestion`: the category the name says, and ways to save for it; nothing changes. 400 with field `name`, `price`, `target` or `amount` |
| `POST /api/goals/settle` | site | person | `{"token"}` | `GoalTry`: what the token came to, made void if it was not known; 400 with field `token` |
| `PUT /api/goals/{id}` | site | person | `GoalEdit` | `GoalChange`; 400 with the field at fault; 404; 409, also `changed` when the details are no longer as `was`; `used` or `void` for a `token` |
| `PUT /api/goals/{id}/saving` | site | person | `GoalSavingInput` | `GoalChange`; 400 with field `amount` or `target`; 404; 409, also `changed` when the target or the saving is no longer as `was`; `used` or `void` for a `token` |
| `GET /api/goals/{id}/moves` | site | person | | `GoalHistory`, all the person may see of it; 404 |
| `POST /api/goals/{id}/moves` | site | person | `GoalMoneyInput` | `GoalChange`; 400 with field `kind`, `amount` or `token`; 404; 409, also `used` or `void` for its `token` |
| `GET /api/goals/{id}/purchases` | site | person | | `PurchaseList` of what the goal can be marked bought as; 404; 409 |
| `PUT /api/goals/{id}/bought` | site | person | `GoalBoughtInput`, its `purchase` an id or null | `GoalChange`; 404, also for a purchase that cannot be picked; 409, also `changed` when it was bought or has another purchase since `was`; `used` or `void` for a `token` |
| `DELETE /api/goals/{id}` | site | person | `GoalRemoval`, or no body | `GoalChange`; 404; 409 `changed` when it no longer holds what `was` says; `used` or `void` for a `token` |
| `PUT /api/push` | site | person | `{endpoint, keys: {p256dh, auth}, kinds: [1..6]}` | 204, saves this device for the person; 400 with field `endpoint` (only Apple's, Google's, Mozilla's or Windows' push service is accepted), `keys` or `kinds` |
| `DELETE /api/push` | site | person | `{"endpoint"}` | 204 |
| `POST /api/push/check` | site | person | `{"endpoint"}` | whether the device is this person's and the server key still matches |
| `GET /api/banks?country=IE` | site | admin | | `BankList`; no banks without a country |
| `DELETE /api/banks/{id}` | site | admin | `TransferAnswer`, or no body | 204: disconnects `BankStatus.ID`; 409 `loses-transfer`, see [The budget](#the-budget) |
| `POST /api/connect` | site | admin | `ConnectRequest` | `ConnectResponse` |
| `GET /connect/start?state=…` | connect | admin | | to the bank's approval page |
| `GET /connect/callback` | connect | admin | the bank's `code` and `state`, or `error` | to `/` or `/setup`, see below |
| `GET /api/setup` | site | anyone until claimed, then the admin | | `Setup`; in its `settings.people`, `keeps` is true for one with a plan or something kept by hand, which removing them deletes, and is left out otherwise |
| `POST /api/setup/claim` | site | anyone until claimed | `ClaimRequest` | 204 |
| `POST /api/setup/admin` | site | admin | `AdminRequest` | 204 |
| `POST /api/setup/done` | site | admin | | 204, for good; 409 `none-counts` while no account counts |
| `/mcp` | mcp | person | | Claude's tools: reads, writes (admin-only for the budget, tracking start, counted accounts and card names), and `refresh_from_bank`, which is `Reader.Refresh` with no visitor, answered with `get_budget` once the read is over or, after 60 seconds, as it stands while the read goes on |
| `POST /drop` | none | whoever holds the link | its token in the header `X-Upload-Token`, and the bytes of a JPEG, PNG or PDF, no form | 200 `{"purchase_id", "receipt_id", "name", "kind", "already_there", "receipts"}`, `receipts` being how many the purchase now holds; otherwise `{"error"}`, which says what to do next: 404 for a link unknown, used, expired or of a kind this door does not take, or a header missing or sent twice, all alike; 422 over a public link for another size (said before the body is read; `Content-Length` must be there) or another SHA-256 (never opened); 404 with its own words, and the link ends, where the purchase was pending and its id now names another shop's; 409 when the purchase is full, and the link ends; 410 from a link that has added its file: the file is no longer on the purchase, the link can no longer look at the purchase, or it has taken its repeats, and nothing is added; 405; 413 too large, or a picture that takes too much memory to open; 415 not a whole JPEG, PNG or PDF, or a form; 400 empty or broken off; 408 too slow, 429 (a file is on its way to this link), 503 (too many at once, or no room on the disk) and 500, these four with `Retry-After` |

- Claude's `create_receipt_link` makes a link for one purchase, one person and the receipt's name. With `size_bytes` and `sha256` it is public, `<BUDGET_UPLOAD_URL>#<token>`: it takes that file alone, once, and the upload must begin within 5 minutes. Without them it is for another app, `https://budget.example.test/drop#<token>`: it takes any receipt, and the upload must begin within 15. What follows `#` is the token for the header, and is never sent as part of an address. A link has five tries; an upload refused as busy or for no room, or that failed by the app's own fault, is not one. Links for one purchase may be open together. Only its SHA-256 is kept, in memory, so a restart ends it. A person may have 50 waiting, the app 200.
- A public link that has added its file answers as unknown from then on, the same file included. A link for another app that has added its file stays until its 15 minutes end, and counts for neither number (the oldest such is forgotten to make room). It takes five more uploads, and answers any further one with the body unread. The same bytes sent again are answered 200 with `already_there` true, or 410 if the file is no longer on that purchase, and it never adds again; other bytes get the 404 of an unknown link. `receipt_id` and `name` are left out where the file was removed and then added again another way.
- Everything else that begins with `/drop` is a 404, with any method. That and an unknown token are answered with the body unread. A file has 30 seconds to arrive, and a second more for each 256 KiB of it. Eight arrive at once, four of one person, and one at a time over each link. The person must then still be able to change the purchase, or a link that has added nothing is as if unknown. Neither the token, what follows `/drop` nor any header is logged. A link made and each upload over a live link write one `upload link` line: `link` (the first 12 hex digits of the token's SHA-256), `kind` (`public` or `app`), `bytes` and `outcome` (`made`, `stored`, `wrong size`, `wrong file`, `wrong kind`, `too large`, `too slow`, `broken off`, `busy`, `no room`, `failed`). Any other request writes a `receipt link` line with its method, status and duration.
- The price routes refuse with 409 `no-price-key` or `key-refused` (a member is only ever told `no-price-key`),
  429 `no-lookups` (until tomorrow) or `too-soon`, 404 `unknown-ticker` and 502 `price-source`.
- A goal refuses with 409 and a sentence as text what cannot be done as things stand: more than there is, a
  price that is already saved, no room to save each period, no leftover waiting, already bought, a purchase that
  is another goal's or that the person may not see, a goal in another currency than the budget. To a save sent
  with a token the refusal is a `Problem` with code `conflict` and the sentence in `message`.
- The `/api/purchases` paths also take an entry of an account that does not count, for those who may see it:
  a category or note changes that entry only, and `excluded` answers 404.
- What a person may not see answers as something that does not exist, on every path that takes an id.
- A member removed (`DELETE /api/people/{id}`) takes their plan and the things they kept by hand. Their
  accounts go back to the admin: one that counts stays as it is, the others lose the notes, receipts and
  categories on their entries, and the names and icons their owner gave them. Goals and the money in them stay:
  one left with no owner is the admin's, and its history keeps the name.
- The insights figures are the household's, without who paid, and each purchase listed carries its `id`; `/api/insights/day` answers 403 `out-of-reach` for a day before the person's look-back, as `Period` does.
- A place with no merchant name has the key `NO-MERCHANT` and an empty name; `/api/insights/purchases?place=NO-MERCHANT` lists its purchases.
- A week in the insights is the budget period while the budget runs by the week, else Monday to Sunday.
- Every budget in the insights and in `Trends` is less what goals saved from it, and that of a period to come less what they will save, so a period has the budget the main page gives it.
- An insights range is in one currency: the person's own when every day of it that they may see has a rate, else the account's. The day sheet is in its week's currency, and `recap.currency` is the account's where a day of that week has no rate. `hero.over` is what was spent beyond the budget, else null. For a week of a weekly budget, and for a month that is itself the budget's period, the hero's figures are the week page's own. A person who may see only the current period gets no recap, streak, trend or change; `streak.edge` is set for a person with a look-back limit whose run has no over-budget week and reached the start of what they may count, whatever is stored before it. The weeks of a trend leave out those before the person may see anything, and all of them for one who may see only the current period; `part` marks the week their look-back's own first day falls inside.
- `Trends` averages the whole, finished periods shown, once for the chart: for one category that is every bar's `line` and what each is compared with, and the three largest categories of a bar are held against their averages over the same periods. A period cut short, still running or of a rhythm the budget no longer runs by is not in it, and the only period in it is compared with nothing. A week bar of another rhythm than the newest bar's is held against no average, though all spending is still held against its own budget. What the running week or month under budget has left (its `compare.diff` below zero) is, under Week, the week page's `budgetLeft` whatever the budget's rhythm, and under Month the card's `hero.leftOver`: what is left of the balance where that is less, and no unit off in another currency.
- A category's `change` is against `compared`, as many days at the start of the previous week or month as this one has had. There is none where those days spent under a tenth of what has been spent so far; `new` marks a category with nothing bought in them.
- `/api/insights/day` gives an empty day, with no budget, for a day before the oldest stored period, to a person with no look-back limit. One with a limit gets the day's share of the budget there too.
- `{first}` is a budget's first day, `2027-01-04`, or `beginning` (`BudgetBeginning`) for the one that has none.
- Until there is an admin, every other path under `/api` answers 409 `setup`, and `/` leads to `/setup`.
- Every other error under `/api` is a `Problem`, but for a refused plan line, `excluded` on a locked row and a goal's refusal of a request without a token, which are sentences as text. After a 204 the page reads again what it shows.
- The three `viewers` paths take the whole list of who is ticked, and in `was` who saw the thing when the page
  was drawn; everyone else in the household sees an account that counts. For an account, `counted` says whether
  it counted then. When either is no longer so, nothing is saved and the answer is 409 `changed`: read it again
  and ask the person again.
- Removing the admin, or changing their address, is refused by the store as well, and answers 409 `admin-fixed`.
- Changes are refused when they come from another site (`http.CrossOriginProtection`). The two
  `/connect` pages are plain page loads, which the one-time state guards instead. The state lasts
  ten minutes, works once for each of the two, and is lost when the app restarts.
- The purchase paths are open to every person, for a purchase within their look-back. The note is one line, without control or format characters (the joiners, the marks U+200E and U+200F, U+06DD and the tag characters U+E0020 to U+E007F stay); a receipt is a photo or a PDF, reached only through its own purchase.
- `was`, in the changes of a note, a purchase's category and a shop's name, is what the page showed. Without it nothing is compared, and a change sent again after its answer was lost is no conflict.
- A request under `/api/purchases/{id}` with the id a purchase had while pending reaches the booked purchase, with the rights checked on that one, for 14 days. It does only where the bank's reference or an exact twin (content, direction, amount and currency, within seven days) tells for certain which it became; a booking with another amount or text is not followed by its likeness. Otherwise, and after a restart since it booked (the ids are kept in memory only), it is answered as an unknown id. A pending purchase's id holds its creditor, debtor, card and text too, so it never passes to another purchase that takes its place.
- Everything but `/static`, `/sw.js`, `/manifest.webmanifest` and a receipt is sent with `Cache-Control: no-store`; those are `private, no-cache` with an `ETag`.
- The two pages name each file under `/static/` with `?v=` and a hash of what it holds, and the sheets name their fonts the same way; the hashes are put in as the program starts. A file asked for with its own hash is sent with `Cache-Control: private, max-age=31536000, immutable`, so it is not asked for again until it changes; with another `v` or none it is answered as above.
- Once the Access sign-in has run out, a request from the page is redirected to another site and fails. A read
  then reloads the page, once, unless that would lose what is typed, a write still unanswered, or a file that is on
  its way or could not be kept on the device, and not for a few seconds after a write was refused, while the page says
  it was not saved. A write never reloads it. Pulling Home to refresh reads at once, as does Try again on a receipt or a note; a pull that something unsaved holds back says so. The message
  has a Sign in button that reloads the page: a note is carried over, and where something else typed would be lost it
  says so first.

### A refresh

`Reader.Refresh` asks each bank on its own, so that one that refuses or is down holds back no other, and
returns once all have answered or failed, not waiting for a bank none of whose accounts count. With nobody waiting, each bank is read at most four times in 24
hours. The answer is always 200 with what `View.Period` gives after it, or 500 `internal`; 502 `unavailable` is
only for `/api/banks` and `/api/connect`. For each bank:

| The bank | What is stored | What the page shows |
|---|---|---|
| answers | the read, and `Try` cleared | fresh figures |
| refuses | the accounts it answered for before, with the entries of one whose balance alone it refused in the read that found it refuses full history, and `NextTry`: the time it gives, held between 15 minutes and 24 hours on, or about 6 hours on when it gives none. It holds for reading accounts only: the admin can still list banks, connect and renew | the old figures, and `nextTry` if they are the oldest |
| leaves an account unread or without a usable balance, and comes back whole for no account that counts | what it gave, and `NextTry` after 1 minute, then 1, 2 and 4 hours | as for a refusal |
| cannot be reached for some accounts, and comes back whole for one that counts | the others, and `Try` cleared | for those, the old figures and their age |
| ends access | the accounts it answered for before, and `Ended` | `disconnected` when an account that counts is behind it, otherwise a line for the admin only |
| answers, but not for one account | that account's `State`, `unreadable`, and the others | for an account that counts, `unusable` to the admin |
| gives an account's entries but no usable balance | the entries (`AccountRead.NoBalance`), with `Try` as in the two rows above; the balance stays with its own time, `Account.BalanceRead` | the new purchases, and the balance with its own age |
| gives an account's balance but its entries cannot be read | the balance alone, as `Account.Shown` (`AccountRead.NoEntries`), with `Try` as for one left unread | Accounts shows the new balance, with `trouble` `entries`; the budget keeps the last balance that came with entries |
| is not asked: before `NextTry`, once ended, or with no account it can be asked about | nothing | the old figures |

Accounts that do not count are read with the others, after those that count, entries and balance (one in
several currencies has no balance). Where a bank has both, those that do not count get at most 45 seconds
while somebody waits, and their failure is theirs alone. Each account is read from 14 days
before its last read, or before its oldest entry not booked if that is older, and over all the history the
bank gives when it has not been read since it was ticked or unticked, or that day lies over 80 days back.

A bank that fails when asked for all of it (`ErrBankFailed`) is asked for the last 90 days instead. If that
answers, the account keeps `FullRefused` until its bank is approved again, and is asked for 90 days wherever
all would be. Stored booked entries stay; one not booked that is older than the read goes.

The accounts of a read that were ticked or unticked, or came to be read through another approval, while it ran
are left out of it, and the rest is saved; the admin's change then reads that bank again. A renewal or a
disconnection drops the whole read of its bank, and keeps of it only a refusal.

## Accounts and banks

- An account is one however many approvals reach it, by `Account.Hash`, the bank's own lasting name for it.
  It is read through the approval that still works and lasts longest; Settings lists it under that bank only.
- Ticks belong to the account, so renewing keeps them. An account the renewal leaves out stays, with the state
  `not-approved`. One that does not count is read no more: Accounts only names it in `left_out`, with `why` `gone`,
  and it is not in `accounts` or any sum. Settings does not list it either, but names another person's in the
  bank's `gone`, as disconnecting deletes it too.
- At least one account counts once any does, all in one currency, and only an `open` one in a single currency
  can be ticked anew. One that counts may stay ticked once it cannot be read: its last balance stays in the sum
  and its age shows. The app never ticks one by itself, not even the only one there is.
- A ticked or unticked account is not in the figures until its next read (`Account.InFigures`), which takes
  its whole history again.
- Disconnecting deletes the bank's session, its accounts that no other approval reaches, with their names and
  icons, and their entries, traces and moves. What `Rules.Keep` gives is saved first. Only a copy brings it
  back, and the bank then needs approving again.

## Net worth

- `have` is every `worth`: banks and things kept by hand, an overdrawn account below 0. `owed` is every `owes`, what is
  owed on cards and loans, and `net` is `have` less `owed`. A card or loan is never in `have` and has no `worth`. All
  three are absent, never 0, where there is no one currency to add in.
- That currency is the person's, else the shared budget's, else the one all share. Cards and loans choose it only
  where there is nothing else. `oldest` is the oldest read among the rows with a `worth` or an `owes`.
- A row in no sum says `why` and is named in `left_out`: `currencies`, `not-read` for an account never read from the
  bank, `no-balance` for one read with none, `no-rate` or `too-large`; for a thing kept by hand also `no-price`. A
  card or loan's `balance` and `converted` keep the bank's own sign.
- A balance is the first of `ITAV`, `CLAV`, `OPAV`, `FWAV` (available), then `CLBD`, `ITBD`, `XPCD`, `OPBD`, `PRCD`
  (booked) the bank gives in the account's currency. A card or loan that does not count takes the booked ones first,
  as what is available on it can be the credit left. `XPCD` and the available ones are not booked.
- A card or loan is owed when its balance is booked, or available and below 0. An available 0 or more, and a card's
  booked balance above 0 while its `owed_sign` is unknown, say nothing: `why` is `card` or `loan`. A card whose booked
  balance has the sign opposite to `owed_sign` is in the person's favour: `owes` 0, and nothing is added to `have`.
  A loan is never in the person's favour.
- `owed_sign` is the sign of a card's booked balance that means money owed. It is learnt from a balance that moved by
  exactly what the newly booked entries come to, all one way, with none the other way since 7 days before the last
  read, from a balance that already had that sign. Two such moves that agree make it known; one against forgets it.
- `months`, oldest first, at most 6, come with the first page of an account's entries: `{month, in, out}` in the
  account's currency, over all the rows the person may see, moves too, but not what never moved (declined, cancelled,
  scheduled, checks and the like) nor a payment in another currency. A month they see only in part is left out, one with nothing
  is zeros, none is after the last read of the entries, and an account in several currencies has none.
- A looked-up price over 5 days old is marked old, and a balance read over 24 hours ago.

## Names and icons

- An account's owner gives it a name (1 to 30 characters) and one of `AccountIcons` (`card`, the default,
  `bank`, `piggy`, `wallet`, `cash`, `house`, `car`, `plane`, `cart`, `bag`, `bolt`, `gift`, `heart`, `star`,
  `paw`, `fork`, `cup`, `bus`, `book`, `phone`, `music`). An empty name, or the bank's own, gives the bank's back.
  The page takes no empty `icon`; `rename_account` takes it as `card`.
- Who sees the account sees both. Anyone else, the admin included, gets the bank's name and no icon.
- On an account row, an account page and `AccountChoice`, `name` is the one to show, `bank_name` (the bank's
  short name) is there only while `name` is the owner's, and `icon` only for who may see the account.
  A `Purchase` has `accountIcon`, absent for `card`. A plan line, a repeat and a gone account have the name only.
- The admin names a card by its last four digits, so the name stays when the card changes hands, and two cards
  with the same digits share it. It is 1 to 30 characters. An empty name removes it, as does the label the card
  has without one. `ways[]`, `olderWays[]` and `purchase.way` carry `name` only when there is
  one.
- `trouble` `entries`, on an account: its balance was read after its entries, which could not be. `read` is
  then when entries were last read, or null. Accounts and its sums use the newest balance, the budget the one
  that came with entries. A balance itself over 24 hours old is `old` instead, with `read` its own time.

## Who sees what

- Goals are the household's: every member sees each one and may do everything to it. The look-back limits a
  goal's history, the day it was bought, its purchase (also which can be picked) and the offer of a leftover.
  Of a purchase they may not see they are told only that there is one (`purchaseHidden`), and can neither
  replace it nor take it off. A person with no limit can, also when it lies before the tracking start, but not
  when its account has stopped counting and they may not see it; the account's owner then always can, whatever
  their limit, and who it is shared with by name can from the day their limit starts. All this holds too while the
  bank has dropped a pending purchase that may still be booked. What a goal holds is always whole.
- Every account and thing kept by hand has one owner. An account is the admin's when its bank is linked. The
  admin, asked to confirm by the page, can give one of their own to a member (`GiveAccount`), and only that
  member can give it back; nobody takes one. Either way everyone is unticked, and its name, icon, notes, receipts
  and categories go with it. While a member has it, Settings tells the admin its name, whether it counts and whose
  it is, and nothing else.
- Only the owner sees it until they tick people by name. An account that counts is seen by everyone, people
  added later included. `store.SightStore` is the only way to what is in an account that does not count: it
  takes who is asking.
- The admin alone decides what counts. Their own account may be private when they tick it
  (`AccountsChange.confirm` says they were asked). A member's can count only when everyone already sees it;
  otherwise 409 `not-shared`. On "Who sees" it can be made
  to count only with everyone ticked, by the admin only.
- On "Who sees", unticking someone on a counted account stops it counting (409 `counts` unless that is sent),
  which a member cannot do; the people still ticked keep seeing it. Unticked on the bank page it is private to
  its owner again. Claude's `set_counted_accounts` leaves it seen by everyone.
- Another person's account is read back to their look-back; one that counts no earlier than the tracking start.
  Its owner sees all the app has, also from before the tracking start. Where a look-back applies, the statement
  gives `since`, the first day the reader sees (the later of their look-back and, for an account that counts, the
  tracking start), whether or not anything is older.
- A statement's row carries `worth`, its `amount` in the account page's `worth_in` at the rate the budget's pages
  use for that day. It is left out with no rate, when the row is in that currency already, and on a `foreign` row.
- Money moved between two accounts the person may see is, on an account's page and in Search, a row of kind
  `move`, excluded by the app unless somebody set its switch. Rows are matched among those the person sees and no
  others, so a private account's row whose other side they do not see stays as the statement has it.
- A move whose other account is known and may be seen by the person is named by it: `Purchase.Name` is
  `To <account>` or `From <account>`, given again as `moveName`, on every page and in Claude's answers. A
  account is the one the row's own number names, else the matched one, and none where a row on a third
  account could be the other side as well. A place in Insights keeps the shop's name. A custom name of the household wins, and `customName` and the rename field are never the account's name. Accounts
  of one name are told apart among those the person sees, as elsewhere.
- The details of a row of a private account are its shared row's: category, note, receipts. A category or note
  there never changes a shop's name or default, a rule or a limit. The household's names, defaults and rules
  show a category there.
- Search covers every account the person may see; a row says which. Money in a currency with no rate is shown
  in its own and is in no sum, and is left out by the least amount filter. The budget's pages (home, Trends,
  Limits, Regular payments, Category rules) cover the accounts that count only.

## Share prices

- The admin sets the key in the app only. It is kept in `price-key.json`, never in the database, an
  environment variable, a log, an error or an answer. Members learn only whether prices are looked up.
- `internal/prices` runs a round a day, from 06:00 UTC to the next: each held symbol, longest waiting first,
  is asked for its last close before that day; with nothing held it asks `IBM`, the source's example, to try
  the key. A holding added since the round began gets a look of its own within about a minute, and that answer
  is kept on the holding alone.
- The free plan allows 25 lookups a UTC day: 15 for the rounds and new holdings, 10 for searches and picks. Calls
  are 1.5 seconds apart. What does not fit waits for a later day.
- What a person looks up spares only that person a search, and a price they were shown in the last day goes on
  their new holding with no further lookup, in the app and through Claude. Neither outlives a restart.
- A refused key is left alone until the next round. A failed lookup leaves the last price with its day, and a
  price in another currency than the holding's is not used. Pence (`GBX`) are kept as pounds.
- The source is sent the key, the searched text, symbols and nothing else of the household.
- A holding's closes are its own, never shared by symbol. Each round keeps the source's daily series (about 100
  trading days) on every holding of the symbol made before the round. The weekly and monthly series are fetched
  once for each holding, one call each, from what the round and new holdings leave of the 15; and again when
  days are missing between the closes kept and a new daily series. Another symbol or currency drops the closes.

## Shares

- Units are in 1e-8, prices in 1e-6, money in cents of the holding's currency, percentages in hundredths
  (`AssetRow.worth` stays in the list's currency). Percentages are rounded to a tenth of a percent.
  `kind` is `buy` or `sell`; an `id` sent inside a move is ignored.
- These writes need `Content-Type: application/json`, `DELETE` included, and refuse unknown keys. `dry` saves nothing.
- The typed count is how many units there were at the end of its day. A move on or before that day only explains
  it, unless the dated units then pass the count and are the total;
  a later one changes the total. Sales take the oldest units first, purchases of a day before its sales.
- `skip_known` leaves out a row with the kind, day and units of a move already there (not of another row), and
  names it in `known`. A holding takes 2000 moves at most, a request 500.
- A holding with moves keeps its kind, currency and symbol, but the symbol may be left out, to type the price.
  Its `units` are left out or 0; any other value, even the count's own, is 409 `units-fixed`.
- `own.count.covered` says the purchases account for the count: there is a purchase, and the dated units left at the
  end of the count day reach it, or all but under 0.001.
- A month, a year or the last 12 months is left out when no close falls in it, when the close it starts from is over
  10 days before it, or when it has ended and its last close is over 10 days before its end.
- `AssetRow.growth` is only in the owner's answers, and null without dated units.
- A close over 40% from the one before is a jump. No percentage, gain or growth is given across one, in a list or on
  the page. `jumps` is on `HoldingPage` itself, so whoever the holding is shared with sees them too.
- `own.steps`, oldest first, is what had been paid for the units held after each day with a purchase or a sale, as
  `[day, paid]`, translated in `theirs.own` as `line` is.
- Anybody else gets the closes and each period's `change`, never its `money`, and `own` null.
- Where the list's currency is not the holding's and has a rate, the owner's answers also carry `theirs`: their
  money in the list's currency, every amount at the rate of `AssetRow.worth` and translated on its own, each `grown`
  being the shown worth less the shown `paid`, the `money` of a period still running the shown worth of the dated units
  less the shown rest of it, and `undated_worth` what those two leave of the shown `worth`. The page's is `{currency, own, years, months, bought}`, `bought` the
  cost of each year's purchases; a change's `{currency, own, changed_sales, added}`, `added` the sums of the
  purchases it adds. Each move of those has `in_all`, what changed hands. `price` and `fee` stay the holding's, as
  does everything outside `theirs`, which Claude's answers are made from. There is no `theirs` where an amount of it
  would be too large.

| Refusal | When |
|---|---|
| 404 `not-found` | no such holding or move, a stranger, or a viewer writing |
| 400 `bad-request` | `field` is `moves.<row>.<kind, day, units, price or fee>`; `moves` alone for none or too many; the plain name when changing one move or the count. A wrong JSON type names no row |
| 400 `too-large` | the figures would be too large to sum (413 `too-large` is a body over 64 KiB) |
| 409 `short-sale` | a sale would be left without its units; `sale` is `{id, day, units}` (`id` empty for one being added), `held` what there was |

## Limits and category rules

- A week limit runs for the budget's period while the budget runs by the week, else Monday to Sunday. A month
  limit runs for the calendar month.
- `Limits` is `{currency, rate, rows, unset}`. Amounts are in the person's `currency`; `rate` is a `RateLine`,
  null with nothing to translate. While it translates, each row has `own`, its amounts in the account's currency.
- A row is `{category, name, icon, every, limit, spent, left, pace, forecast, over, early?, state?, since?,
  first, last, usual, own?}`, and `own` is `{limit, spent, left, forecast}`. `first` and `last` are the window's
  days. `since` is the day `spent` counts from when the tracking start or a look-back cuts the window.
- Where the person's look-back cuts the window, `left` is null, `forecast` 0, `over` false and `state` absent,
  unless what they see is already over, when it is `over`.
- An unset category is `{id, name, icon, income, spent, since?, usual, own?}`, `spent` being this calendar
  month's and `own` being `{spent}`.
- `usual` is `{week, month}`: the average of up to the last three whole windows of that length that the person
  knows of from their beginning, each null with no such window or an average of nothing or less. Knowledge begins
  at the oldest purchase the person may see: a window counts when it starts on that day or later. With no
  purchase in sight both are null. It offers a figure to type, and its `month` is what the coach holds a category
  without a limit against; where it is null, such a category has no line.
- `RulesPage` is `{rules, categories, currency, rate, limited}`. A rule's `amount` is in `currency`, with `own`
  beside it while translated. Every person sees every rule.
- `RuleDraft` is `{contains, band, amount, currency?, category, past}`, and `id` in a preview.
- A limit and a rule's amount are typed in the person's currency and kept in the account's, by the rules of a
  goal's: `currency` is the code it was typed in, 409 `changed` if it would now be read in another, and a figure
  sent back as it was shown stays as stored. A limit may also be sent in the account's currency, and is then
  taken as it is.
- Where one of the account's cents is worth two or more of the smallest unit of the person's currency, a
  translated `limit` and rule `amount` are told as the roundest figure, up to the nearest ten (hundred
  for a cent worth more than ten), that is within half a cent of them, unless that would make them nothing. The
  other amounts are not rounded.
- A translated `spent` is added up as Trends adds it up, each purchase at its period's rate, or at today's where
  a day with a purchase in sight has no rate. `left` is `limit` less `spent` as both are told, and `state`, `forecast` and
  `over` follow from those two. Where the account's spending is within its limit and the rounding alone would
  tell it as past, `spent` is told as `limit`.
- A rule is refused when another has the same words, as matching compares them, and the same amount band, or
  when an earlier one's words are contained in its own and take the same amounts or wider. A changed rule is also
  refused when it would come to do that to a later one, which could be reached until then, and so is a move that
  would leave a rule nothing to take where it had something. The answer is 400
  `{code: "rule-exists", field: "contains", message, rule, category}`, the last two being the other rule's.
  Claude's refusal names the other rule by its id alone.
- Claude has the same through `list_category_limits`, `set_category_limit`, `remove_category_limit`,
  `list_category_rules`, `preview_category_rule`, `create_category_rule`, `update_category_rule`,
  `reorder_category_rules` and `delete_category_rule`.
- A changed rule keeps its position. With `past` it is applied as a new one is; what it categorised before and
  no longer takes keeps its category.

## The plan

- A line falls due: weekly on its weekday; every 2 or 4 weeks counted from `start`; monthly on `monthday` (31,
  or a day the month lacks, is its last); every 3 months, every year and once "in a month", whose due time is
  that month's last day.
- A line covers the repeats of a payee that its name or taught words tell apart and that make its amount within 1%:
  several together, or on a monthly line a weekly one four or five times over, where none is that amount alone. Else it
  covers one `Repeat` at most, so another like it is still offered: one its words tell apart within 25% of its amount,
  whatever the line's account, rhythm or ticking by hand; one in its account and at its rhythm that could tick it off;
  or one of the payee it was taught. A `Repeat` is not offered either while one of its last two payments is a part of a
  line's time. A payment on the last day of each month is offered with `monthday` 31, whatever
  else that payee pays in the month.
- A `Repeat` has `own` where most of its payments move money between two accounts of one person. It is never offered
  as money in; on the page it starts unticked and is in no count. A person who cannot see the account the money came
  from is offered such a move as money in, as saying otherwise would tell them the hidden account exists.
- Where the other account of such a move is known and seen, a `PlanPayment` is named `To <account>` (`From <account>`
  for money in), as the account's list has it, and a `maybe` by the account alone. A `Repeat` has that as its `title`,
  which the page shows; its `name`, which a line made of it takes and Claude is given, stays the bank's words, as those
  a plan is shared with read line names and may not see the account. A name the person gave the payee stays.
- A `Repeat` that no line covers may have `like`, the name of a line that may already be that payment. Only a line that
  covers no repeat of its own, nor takes one as parts, and is not a one-off is named: one of its direction and
  currency which is in its account and tells its payee apart by name or taught words though the amount is another, or
  else one of its amount and rhythm on another account, on its day or within 3 days. A yearly line is named for its
  payee in its account alone, whatever the amount and the day. A line is named
  on one `Repeat` at most: its payee first, then the nearest day. Such a `Repeat` is offered, and on the page it starts
  unticked and is in no count. Where only such ones are left to add, a plain row in the plan, and on a Regular
  payments with none to show, leads to them.
- A payment counts for a due time from 3 days before it to 4 after it (weekly, whose windows share a day: a payment
  on it goes to the nearer due day), or from 4 days before it (2 or 4 weeks) or 10 (monthly; 14 for money in) until the
  day before the next one's window opens; for one due in a month, from 10 days before the month to 45 days after it.
- It must be booked or pending, in the line's account and go its way. With words that speak for the line (those
  learned from a payment picked by hand, else the line's name) it ticks the line off within 25% of the amount, or from
  half to double on a line that varies. In a name, a
  bank's own words ("card", "bank") and filler ("from", "monthly", "bill", "com", "Ltd") do not speak, and a word with a digit
  is not needed beside others. A payment with some of the name's words of 3 letters or more,
  too few to speak for it, has to be within 25%; one with none within 1%, on a line that varies too.
- A payment whose words speak for another line in that account and direction is not taken for its amount alone,
  whatever that amount; one with only some of the other's words is not where that line could take it. Nor is one taken
  whose words speak better for another line, but by a line that has all its own words in it and its own amount within 1%.
- A payment goes to the line with the most of its name's words in it, one with a digit counting half. It ticks off
  one time only: the one the person picked goes first, then the best fit. `ticks_off` on a `PlanPayment` names the other
  line it ticks off or is a part of now; only booked ones are offered, and picking one takes it from the time that kept it.
- A time of a line of a fixed amount that is due on a day may be paid in parts: payments under 75% of the amount whose
  words speak for the line and for no other as well, from its window, the oldest first, less those that would pass the
  amount and, where that makes it whole, less one other. It is `paid` once they add up to the amount to the cent, or
  within 1% where all are alike, as thirds. Until then it is `due` or `late`, and alerted, as without them, and only
  parts that are alike and each a half, a third, a quarter or a fifth of the amount, within 1%, count, as others may be
  purchases from a payee that sells more. It has what those come to in `part`
  (`amount`, `amount_now`, `payments` with `id` and `day`), which counts as paid and the rest as still to pay. One
  payment that ticks the time off goes before parts, and one short of the amount takes as parts those of its window
  that make it whole to the cent, else none. A payment whose amount came back from its payee within 31 days ticks
  nothing off and is no part, nor are the parts of one time whose sum came back in one payment; one the person picked
  stays. Money that ticks off a line of its own, or moves between two accounts of one person, is not money back. A
  payment in the next window that completes a time is that time's, if it was made over 4 days before the next is due. A
  time gathers no part when more than one other payment to its payee was left over in the window before, as at a shop;
  those that fit under the amount together, with nothing else to tick the time off, are not counted as such.
  An incomplete part is not told where the time is `unknown`, where its window begins before what can be seen, or where a viewer may not know what the maker said of
  the time. A viewer's has no `id`.
- `payment` on a paid time is the `id` of its `PlanPayment`, for the maker alone.
- A line knows its payee once it was taught words, a payment was picked for it or one was found by its name. A time
  that would be `late` may be asked about, with a booked payment that is free in its window and account and speaks for no
  other line as `maybe` (`id`, `day`, `name`, `amount`, `amount_now`), each payment on one time only:
  - of a payee not known yet, one of about the amount (within 25% on a line that varies, else 1%): the time is `due`,
    counts as still to come and sends no alert;
  - else one within 50% on a line that varies, or 25%; or, on a line of a fixed amount whose words the payment has, one over
    125% and up to double, also from half to 75% on a line due in a month. The time stays `late` and is alerted. This is asked of
    one time of a line at once, the earliest payment first, and never of a payee with several payments in the window.

  A day from before the line was made (other than a one-off's) is not asked about. Only the plan's
  maker is given it; to a viewer the time is as without it.
- A time is `paid`, `due`, `late` (from the day after, or after the month) or `unknown`, when the account was not
  read since, it lies before what can be seen or the account can no longer be seen; it is then never `late`. A time
  that fell due before the line was made, and of which nothing was said, is not `late` but `due` (unless a payment
  ticks it off), and so is one that fell due before the line's rhythm, day, start, account, direction or by hand last changed. A line with none this month
  is `aside` (3 months, year: a third or a twelfth of its planned amount counts every month) or `other-month`.
  Otherwise a paid time counts its real amount. What someone said by hand stands over what was found.
  `late_before` holds earlier times that are late and still alerted, for the maker alone. A "just once" line of
  a past month keeps its time there, `late` or `unknown`, until it is paid, however long ago and also if the line
  was added later; it counts in no sum, alerts no more than any other and can be ticked. While one is not said
  to be paid by hand, every account's payments and every line's ticks are read from 151 days before its month, so
  that what paid it goes on being found. A viewer is given this
  one too. Without one there, such a line is done with: so is the maker's own when it is `unknown` and its month's
  last day lies before what they can see, and a viewer's `unknown` one once three months have passed
  since its month. One the maker ticks by hand is in `ticked_before` for the rest of the month it was ticked in,
  to be unticked; it is in no sum and no viewer is given it.
- A repeating line's time of last month that the maker ticked by hand is in `done_before` for 14 days after it was
  due, to be unticked; it is in no sum and no viewer is given it.
- A tick keeps its amount with the currency of the line at the time. Should the line's change, the sums convert
  from the tick's, and the time's `amount` and `over` are in the line's: both null with no rate to it.
- Every amount also comes in the looking person's `currency`, null without a rate: a line's `amount_now`, a time's
  `amount_now` and `over_now` (their difference, null where it rounds to nothing), and the `amount_now` of a `PlanPayment` and of a `Repeat`. An amount paid in another
  currency than the line's is converted from that one. Each time is converted and rounded by itself, so a line's
  times add up to what it counts.
- `rate_day`, on the month, on a line, a `PlanPayment` and a `Repeat`, is there when a figure stands on an old exchange rate: that rate's day.
- A change to a line turns the booked payments the bank ticked off since the start of last month into ticks by
  hand of them, so that they stay, one paid in parts as one tick of their sum; not a change of its section or group alone, nor one that has it look in another
  account or for money the other way.
- Ticks from last month on move with a line's changed day or rhythm, each to the day of its own week, else the
  nearest free one of its month, and return when the old day does. One with no day there counts for nothing until
  its day is due again.
- A tick from a picked payment teaches the line the bank's words, and taking it back gives the line its old ones.
  A new name or amount on a line with no words teaches it those of the last payment its name found, never of one
  found by the amount alone; saying `not paid` of a time its words found forgets them.
- `keep_account` in a change leaves the line on an account the maker can no longer see.
- A plan is shared to look at only. A viewer sees whether, when and with how much each line was paid, also from
  the maker's own account that they may not see, which is not named. A payment from a third person's account they
  may not see is not known to them.

## Alerts for the plan

The kind `plan-late` (6) is off until switched on per device. It goes once per due time of the person's own plan
that is late by 3 working days, counted up to the account's last read unless the line is ticked by hand, and by
at most 14 days; not for a day before the line was made or last changed in direction, rhythm, day, start, account
or by hand. It names only the month for a line due in a month, and no amount or account. It is
sent from 09:00 to 21:59 in the person's time zone.

## Goals

A goal is a thing the household saves up for: a name, a price, one or more owners and, if wanted, a target day, a
spending category and a note. Saved money is a mark on the balance: nothing moves at a bank. What a goal holds
is the sum of its moves, which are only ever added; a removed goal is kept, and shown nowhere.

- A goal saves nothing until somebody sets an amount each period. That amount, every change to it, a pause and a
  resume hold from the next period: the first to begin after the day it was set, also where a change of budget since
  has moved that day. A period saves once, when it has begun and its budget is known: the goals
  take in the order they were added, each no more than it still needs, and all together no more than the budget.
  A period with no known budget saves nothing, and what one saved never changes.
- The budget that amounts, rooms and finishes go by, called the next one below, is that of the first period to come
  that goals can still save from: it begins after the days already saved for, within some ten years, and its budget
  is known. A matched budget is taken to bring what the last transfer did, and is not known where no transfer has
  come. A goal's finish counts from the first period its own amount holds in, the current one while its transfer can
  still come. Only `nextBudget` is always of the very next period.
- A new or changed amount is cut to what the other goals leave of the next budget and to what the goal still
  needs. While the current period's transfer can still come, the others first take what that period saves for them.
  A budget lowered since never stops a saving being lowered: a goal that is saving can also be set to what
  the next period takes for it, and one it takes nothing for can still be set lower. When the budget's period
  changes, say from weeks to months, amounts are converted to the same pace.
- A target day that has passed cannot be set, nor an amount be worked out from it (400 `target`); one that has
  passed since it was set stays.
- A change of price that ends below what a goal holds returns the rest to Extra in the same write, as taking it out
  does, and the `GoalChange` says how much in `back`, in the person's currency (absent when nothing went back). A
  price the goal keeps moves nothing, and one that shows as what is saved means that amount. A bought goal keeps what
  it has.
- A goal that has its price, however it came by it, is paused from the next period with its amount remembered, so
  that saving starts again only when somebody resumes it.
- A goal set to save that the next period has nothing left for, as when the budget is lowered, or that has no
  budget to save from, is `no-room`, with no finish.
- The store records what is due before and after a bank read, an approval, a change of the zone goals go by or a
  change to goals; the app also does at its start and every 10 minutes. A change of budgets records
  what was due under the old ones first, and afterwards saves only for a period that begins that day. One that it
  sets to begin that day saves at once, by what was set earlier that day too. Days to come of a period that saved
  nothing are free for the new periods, and those of one that saved something are not: goals save again from the
  first period that begins after them.
- Periods begin for goals by the admin's chosen time zone, else that of the admin's last device, else UTC.
- Money is put in only from Extra and only up to the price, and taken out up to what the goal holds; both count
  at once. The last period's leftover is offered once, to any one goal.
- Marking a goal bought releases what it holds and stops its saving. The purchase picked for it, at once or
  later, is left out of the budget, can be counted again like any other, and belongs to one goal at most. When
  another or none is picked in its place it counts again, unless a person had left it out themselves.
  Removing a goal returns what it holds to Extra and leaves its purchase out.
- A goal keeps the currency it was added in. While the budget is in another, it counts in no figure and can only
  be removed.
- Every save of a goal takes a `token` of the caller's own, 16 to 200 characters, new for each save. A new goal and a
  move need one; the others may leave it out, and are then guarded by `was` alone. It comes to one of two ends, and
  stays there:
  - `held`: its save is stored. The same request sent again stores nothing and is answered with `replay`; another
    request with it is 409 `used`. Both carry `stored`, what the token's own save stored: its
    `kind`, the goal, and the amount moved or the saving set, with the first day of the period
    it starts with: while that is to come, the first the goals can save from.
  - `void`: it saved nothing and never will, as its save was refused or was settled before it came. A save sent
    with it is 409 `void`.

  Success, refusal and settling all name the `token` and its `state`. Any other answer, or none, says nothing of
  the save: `POST /api/goals/settle` does, and no copy still on its way can store anything after it has said
  `void`. A void token is forgotten after 30 days.
- `GoalEdit` says in `was` what the person was shown, its price as shown. A change of saving, a marking as bought
  and a removal may too, their amounts in the budget's currency (the row's `own`, or the row's figures without
  one); without `was` they compare nothing. `GoalEdit` may likewise say what was saved in `wasSaved`, compared only
  when the new price gives money back. When it is no longer so, the answer is 409 `changed` and nothing is
  written: read the goals again. A request for what is there already, as a retry is, succeeds all the same; a goal
  already removed is 404.
- A row's `history` is its 40 latest entries, and `moreHistory` says that there are older ones. A `saved` entry
  has in `every` the length of the period it was saved from, `day`, `week` or `month`, though the budget's may
  have changed since.
- Amounts to start from are `presets`, a list of `{kind, amount}` with `kind` `easy`, `balanced` or `fast`. A row
  has them for its own room and what it still needs, the page for a new goal of any price, and `GoalSuggestion`
  as its `options` with a `kind`, for the price asked. They are a quarter, a half and three quarters of what is
  usually left, or of a fifth of the budget with nothing to go by, in whole units and never more than the room.
  What is usually left is the middle of up to 12 past periods, each with what goals saved from it added back, at
  the pace of the coming period's length. So taking one of these amounts does not change them, and a goal and a
  new one that need as much are offered the same where both have the room. `balanced` takes at least two periods
  and `easy` three, so something cheap can have fewer than three. A row's list is empty when the goal is bought
  or done, there is no room or budget, or it is in another currency.
- A goal that finishes more than five years off is offered an amount in `nearer`: what meets its target, else the
  balanced preset, else the least that finishes within five years.
- In another currency than the budget's, a typed amount is divided by the day's `rate` and a shown one multiplied
  by it, each rounded half away from zero. An amount equal to a figure as shown, such as the room, what a goal
  still needs or the leftover, means that figure. `GoalsPage` and its rows then carry `own`, the figures in the
  budget's currency, from which the page works out finishes and offered amounts as the server does.
- `NewGoal`, `GoalEdit`, `GoalSavingInput` and `GoalMoneyInput` may name in `currency` the code their amounts were
  typed in. If they would be read in another by now, because a rate has come or gone or the person chose anew, the
  answer is 409 `changed` and nothing is written; a request without it is read as it comes.

On the site, Goals is in the account menu, after Plan. A dot there and on the picture
(`goalsWaiting`) shows that a leftover waits or that Extra could pay for a goal. The Goals page lists the goals
by what is to be done about them: all saved, being saved for and finishing within a year, finishing later, not
saving, and bought. A goal opens on its own sheet with its planner, history and actions. On the main page, "Next week's budget" (or month's, or day's) shows while goals
make the next one differ from this one's.

Claude has `list_goals`, `suggest_goal_plan`, `add_goal`, `change_goal`, `set_goal_saving`, `move_goal_money`,
`mark_goal_bought` and `remove_goal`, with the page's rules and rights. It is told to ask before marking a goal
bought or removing one, that neither can be undone, and that a refused call spends its token. `change_goal`, `set_goal_saving`, `mark_goal_bought` and `remove_goal` refuse a call
without `was`, what `list_goals` showed of what they change, except `mark_goal_bought` with only an id, which
changes nothing. `change_goal` also takes `saved` in `was`, which it need not be given: where a lower price gives
money back and the goal no longer holds that much, the call is refused as `changed`. An answer to a change of saving says what is saved each period and from when, the finish
(the earliest there is, when the target cannot be met; both count a period that waits for its transfer) and what can be spent of the next period's budget; the
change answers carry `next`, `budget` and `nextBudget`. `list_goals` gives `visibleFrom`, how far back a person
with a look-back limit sees. Goal amounts carry no `inAccount`.

## Claude and accounts

`list_accounts`, `list_account_transactions`, `find_ticker`, `add_asset`, `change_asset`, `remove_asset`,
`get_plan`, `list_repeating_payments_for_plan`, `list_plan_line_payments`, `add_plan_lines`, `change_plan_line`,
`remove_plan_line`, `tick_plan_line`, `rename_account`, `get_shares`, `add_share_moves`, `change_share_move`,
`remove_share_move` and `set_share_count` answer for the person alone, as the pages do.
`tick_plan_line` takes `payment` with `paid` or `not_paid`, the latter as the page's No to "Paid to …?".
`add_share_moves` skips the rows already there unless it is given `addEqual`, and the four share writes take `preview`.
`change_asset` refuses typed units on a holding with purchases or sales.
`rename_account` takes a `name`, an `icon` or both, for an account the person owns; `rename_card` is the
admin's, takes `last4` and `name`, and refuses digits that have no name and are on no card listed. Both answer
with before and after. `list_accounts` gives each account's `icon`, `untrusted.bankName` beside an owner's name
and `trouble` `entries`, `list_account_transactions` gives `since` as the page's answer does; a card's name is
`untrusted.cardName` on purchases, `read_settings` and `who_am_i`.
No tool changes who sees anything or whose an account is, or reads or sets the price key.
`set_counted_accounts` counts only an account everyone sees already.
`list_plan_line_payments` gives `ticksOff` and `get_plan` `rateDay`, `lateBefore`, `tickedBefore`, `doneBefore`,
`amountNow`, `overNow` and a time's `part` and `maybe` (its id as `payment`), as `ticks_off`, `rate_day`, `late_before`, `ticked_before`, `done_before`, `amount_now` and `over_now` above.
`list_repeating_payments_for_plan` gives `own` and `like` too, and leaves those out of the number it says.
`list_accounts` gives `have`, `owed` and `net` from the page's own sums, and `owes` on a card or loan, whose
`balance` keeps the bank's sign. `get_shares` gives the jumps as `suddenJumps`.

## Weather

- It is on by default. `localStorage.weather` is the rounded place, or `off` once switched off or refused; with neither,
  the page asks the device as it opens, once the figures are there, unless the browser says location is blocked.
- The place is rounded on the device and refused, not rounded, by the server: latitude in tenths of a degree,
  longitude in steps of `max(1, ceil(0.9 / cos(latitude)))` tenths, so a step is never under 10 km. It goes in the
  body, as addresses end up in the logs of proxies.
- The server asks `api.open-meteo.com` for the current weather and the last 24 hours, with no name, cookie or header
  of the person's, through `HTTPS_PROXY`, with no redirect followed. It keeps no place: a salted hash of each
  person's last one, in memory until they send another or a restart, and the answer for it for 15 minutes.
- A person may ask about 12 new places in 24 hours, then 429 `weather-often` and the page keeps what it has. 502
  `weather-source` when the service cannot be asked or its answer is not whole.
- The page sends `Permissions-Policy: geolocation=(self)`, so only the app's own pages may ask for a location.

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
  entry's key starts with `pending/`: every read replaces all that is not booked. Its id also holds its creditor, debtor, card and text, so that an id never passes to another purchase that takes its key, while two alike in all of those stay as one; a booked entry's id is its account and key alone. So one that completes is
  not counted twice. `internal/store` alone makes keys.
- `Purchase.id` is `Entry.ID`, made from the account and the key (and, while pending, what is above); `reference` is the bank's, shown on
  the purchase's sheet unless it is only an id (a UUID, or one long run of letters and digits).

### Traces

Of a left-out account the shared figures see only booked entries that could be a transfer: not a card purchase,
cash, a direct debit or a fee, and not of nothing. The rest of it is reached through `SightStore` alone. A trace holds the key, the reference, the direction, amount,
currency, booking date and day, whether the other side is named as an account holder, as someone else or not
at all, and `MarkNumber` of the other side's account number: a SHA-256 of the trace's own account and the
number, so that marks cannot be compared across accounts. It has no key, so whoever holds the database or a
copy of it can find the number by trying every one; that is why the copies must stay private.
The bank's reference is kept as it is, as both sides of a transfer can carry it; the time of day of an
arrival comes from the entry in the account that counts. Traces are never shown as purchases.

## Every transaction

- The list holds every entry of the counted accounts, not only spending. A `Purchase` carries `kind` (empty for a plain one, else `move`, `exchange`, `check`, `declined`, `cancelled`, `scheduled`, `other` or `foreign`) and `as` (`spending`, `refund` or `income`; a refund has a negative `amount`). A row dated after the current period shows when its period comes.
- `excluded` rows count in no total: day totals, `Spent`, budget left, Extra, pace and Claude's totals. `excludedBy` says `app` or `person`. The app excludes by default moves, exchanges, checks, declined, cancelled, scheduled and other-status payments, and `foreign` ones. Anyone flips a row with `PUT /api/purchases/{id}/excluded`.
- `locked` is `top-up` for the matched budget's top-up (`topUp` is true on it), which always counts, and `currency` for a `foreign` row, which never does; both answer 409 to the call above.
- The old rule that read a transfer to someone with the holder's name as an own move is gone. Past periods recount, so card repayments count as spending.

## Categories and merchants

- A category is a name of 1 to 30 characters and one of `CategoryIcons`, on the spending list or, with `income`, the income list (`DefaultCategories` holds only spending categories; the income ones, Budget allowance, Salary, Interest, Gifts and Other income, are added by a store migration, under a suffixed name such as `Salary (income)` where the plain one was taken). Names are unique across both lists. The category a matched top-up takes has `allowance`. A payer remembers an income category as a shop remembers a spending one. A new database starts with `DefaultCategories` (ids 1 to 12). People may rename, repicture and remove any of them and add others; the first twelve ids are never given again. Any person changes the list; it is the household's.
- A removed category leaves the purchases, merchants and goals that had it without one; the store clears them with `ON DELETE SET NULL`. Its limit and its rules are deleted with it. Nothing comes back when a category of the same name is added.
- A purchase's category is its own pick (`Entry.Category`, nil for none, a pointer to 0 for uncategorised), else the category remembered for its merchant (`Merchants`), else uncategorised. `Purchase.Category` and `CategoryID` are the result.
- A pick on a purchase becomes its merchant's remembered category, for purchases first received afterwards. Setting it, by a pick or as the merchant's default, first pins every purchase of that merchant already there to the category it shows, so nothing already there changes.
- A merchant is keyed by `MerchantKey` of the shop name `view` shows (`Purchase.Merchant`): case and spacing are ignored. Its rule holds a custom name (`Purchase.Name` when set, otherwise the bank's) and a default category. `Profile`, `Settings` and `PeriodPage` carry `Categories` for the pickers. A `Purchase` carries `note` (empty when none) and `receipts`, oldest first, each `{id, name, kind, size, day, by, address}`: `kind` is `photo`, `pdf` or empty, `size` the bytes of the file as sent (as stored, for one from before receipts could be several), `by` `you`, `Claude` or a person's name, and `day` and `by` empty when not known. `categorySet` says who set the category shown: `person`, `claude`, `rule`, `frozen` (pinned for the merchant), `shop` (the shop's or payer's default shows) or `none`. A purchase with its own category row reads that row's setter, even when its category does not fit the flow and none shows; with no own row it reads `shop` or `none`, and a top-up reads `none` even while the allowance category shows. It has no `ownCategory` or `merchantCategoryId`.
- A pending purchase's category, note and receipts follow it to its booked entry, which has a new key. `SaveRead` gives them, in this order, to the same entry sent again; to an entry new in that read with the same bank reference, one the bank gives to no other entry, the same direction and currency and within seven days, whatever its amount; to an entry new in that read that matches in content, direction, amount and currency within seven days; else one of the same merchant that fits best, with the same direction and currency, within seven days and an amount within 30%; else the only entry of the same amount. What no entry takes is kept for 14 days and offered to later reads. A booked entry that arrives while the hold is still listed, and could be it, is remembered with it. Where a hold still listed and a new booked entry are each other's only exact twin, the booked one gets what the hold has at once. When the hold leaves and no new booking is its own, what it has goes to the remembered exact twin nearest in day; failing that and the matching above, it waits seven days for its own booking, and then goes to the only remembered entry of its merchant (within seven days and 30%), or with none of those to the only one, of the same amount under another name. After 14 days a note or receipt still waiting is set aside: kept in the database for good, matched with nothing and shown nowhere. A category or exclusion alone is deleted. The link to a goal the purchase was picked for goes the same way, and ends after those 14 days. Where a remembered entry still waits because the account has not been read since, all of it is kept until that read gives it. A purchase that gets the receipts of two holds them all, the same file once, even past 10. A purchase shows one note; another that comes to it is set aside the same way.
- Claude's `purchase` carries `kind`, `as`, `refund`, `excluded`, `excludedBy`, `locked`, `topUp`, and `way` for how it was paid. `income_totals` totals money in; `set_exclusions` excludes or includes by id; `create_category` takes `income`; `what_is_not_counted` lists these rules. It carries `categoryId` and `categorySource`, which takes the six `categorySet` values, `hasReceipt` and `receiptCount`; the bank's text and every name (`category`, `merchant`, `customName`, `account`, `cardName`, `shop`) sit under its `untrusted` object, where `shop` is the custom name when one is shown.
- `spending_overview` (`range` `week` or `month`, optional `date`) and `spending_breakdown` (`range`, `by` `category` or `place`; `hidden` says only part of the range is counted) answer as Trends does. `find_purchases` takes `no_merchant`. `spending_trends` by `week` means budget periods, and marks approximate budgets. For the admin, `preview_budget_change` says what `change_budget` or `set_tracking_start` would do and changes nothing; with goals that save, `goals` holds the first period they save from, what they would take of its budget and what is left to spend; `read_settings` gives no key, code or email address, leaves out accounts the admin may not see and always says Settings may list more.
- Claude reads a purchase's note as `untrusted.note`, cut to 300 characters like other text, and `hasReceipt` and `receiptCount`. `get_purchase` lists `receipts` as `{id, kind, size, day, by}` with each name under `untrusted`, only for a purchase within the person's look-back. It adds the contents of one only when its id is given as `receipt`: a photo as an image, a PDF of at most 1 MiB embedded. Claude writes them with `set_purchase_note` (given `was`, the note as it last read it, nothing is written over another one and the error is `changed`), `create_receipt_link` (`purchase_id`, `name`), `attach_receipt` (the same, with `content` and `kind`) and `remove_receipt` (`purchase_id`, `receipt_id`).
- With `BUDGET_HANDOVER` set, Claude also has `copy_receipt_to_app` (`purchase_id`, `receipt_id`, `link`), for a purchase the person may see. `link` must be a listed `https://<host>/drop#` followed by 20 to 128 characters from A-Z, a-z, 0-9, `_` and `-`. The stored file is sent once, as the raw body of a `POST` to the inside address, with no proxy and no redirect followed: `Host` the public host, `Expect: 100-continue`, `X-Upload-Token` the code, `X-Drop-Name` the receipt's name with `.pdf` or `.jpg`, percent-encoded, at most 255 bytes decoded, and `X-Drop-Since` when the receipt was added, RFC 3339 UTC, left out when not known. A 200 or 201 with a JSON object is taken, and the answer's `sha256` is that of the bytes sent, in lower-case hex; a 4xx is refused; a 5xx, with or without `{"error"}`, or a connection broken after any of the file went out is unclear: Claude reads the words that came back, and is told not to copy it again without looking. When none of the file went out, nothing was sent.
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
- `Now.BudgetLeft`, `Now.Extra`, `Now.Saved` and `Now.Pending` add up to `Balance`. `Pending` is the spending still
  pending on the accounts whose bank gives only a booked balance, which has not yet taken it off; own transfers and
  money in are no part of it. What is left is never more than the balance less the last two, so Extra is below zero
  only when the balance is short of them. In another currency each figure is translated on its own and Extra is what
  the others leave of the balance; where there is no Extra, `BudgetLeft` is instead, or `Pending` with nothing left. A period's `Budget` is given
  less `Saving`, what goals took from it, and `LeftOver` goes by that; `Settings.budgets` are whole. A budget
  lowered below what a period saved leaves `Saving` as it was, and `Budget` at zero; one removed leaves it too,
  and no `Budget`. What is left goes by the whole budget less `Saving`, so that a refund gives back nothing that
  was saved.
- `RegularPage.Free`, what is free to spend, is `Now.BudgetLeft` plus `Now.Extra` less `ComingSum`, each in the
  shown currency: the page's own sum of them. Below zero it is what is short. With no budget, or one awaited, it is
  the balance less `Saved`, `Pending` and `ComingSum`; null only while there is no balance. `Left` is null with no
  budget.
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
  be set by hand or left to matching; with one from the admin's own accounts, it is the app's `choice` and
  `inUse`; with only payments from outside, none is `choice` or `inUse` until the admin picks.
- A change of the accounts that count can end the transfer the budget, or a later one, follows. The rules work
  that out for the accounts wanted, as once each has been read, and `PUT /api/accounts` and the `viewers` path
  then answer 409 `loses-transfer`, and save nothing, unless `agreed` says the admin was told. With `check` they
  save nothing and answer 200 with `TransferCheck`. No answer says which transfer or account it is.
  `DELETE /api/banks/{id}` does the same for the accounts that would be left counting; one reached through
  another approved bank stays. Claude's `set_counted_accounts` makes the change and says what was lost;
  Claude cannot disconnect a bank.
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
| `internal/view` | what each person sees: hides what the tracking start, the look-back and ownership hide, translates, and fills `Settings` and the previews |
| `internal/planner` | when a plan's lines fall due, which payments tick them off and the month's sums; no store and no clock |
| `internal/prices` | asks the price source, keeps the day's prices and holds the key |
| `internal/weather` | asks the weather service about a rounded place, only when `internal/web` asks it; keeps each person's last answer for 15 minutes, in memory alone |
| `internal/web` | checks each field of input, who may ask, and turns errors into `Problem`s |

## Tracking start

- `Installation.TrackFrom` is the first day purchases are shown, empty for all. `Ledger.Installation` carries
  it to rules, which gives them the whole ledger and clips spending and periods last. The balance, the
  matching of budgets and the telling of own transfers from spending still use everything stored.
- A purchase before it appears in none of the budget's figures for anyone, the admin included (an account's own owner still sees it in Accounts and search): not in the page, a total, an earlier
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
  The `Profile` of a member with a look-back limit lists both as never used, so that it tells nothing of an older purchase.
- `lastShop` is the name of the purchase of `lastUsed`; `shops` are the names it was used at since the start,
  each once, newest first, at most 50. Searching matches digits or any of `shops`.
- A way that is not listed still belongs to its person. A `PersonChange.pays` never changes the owner of a way
  it does not name, so saving a list does not untick what the list did not show.
- A way of paying a member holds goes to another member only with `move`, a field of `NewPerson` and of `PersonChange`
  (it covers every way in `pays`). Without it nothing of the request is saved and the answer is 409
  `CardTakenProblem`: `{"code": "card-taken", "field": "", "holder": "Sam", "last4": "2222"}`. It names the first
  such way only, its `last4` empty when it is no card. A way
  nobody holds and one the new owner already holds need no `move`, nor does one the person being changed gives up
  to the admin; one a third member holds does, also on its way to the admin.

## Each person's currency

- `Person.Currency` is a code from `OwnCurrencies` or the account's own, empty until chosen (then amounts are
  in the account's currency). A person sets their own through `PATCH /api/people/{id}`; the admin sets anyone's.
  A member who asks for another person's, or for more than their `name` and `currency`, is refused with 403.
- Everything is worked out in the account's currency; `internal/view` translates last, each shown amount on
  its own, rounded half away from zero. A total is translated once, over everything it covers, and rounded at the
  end. In rows that add up to it (a week's days, categories, places, persons, shops and Claude's groups by category or merchant) what
  rounding leaves over goes one unit each to the largest, equal ones by name and those of a single purchase after the rest, so that no row is more than a unit from
  its own amount translated. Claude's rows by week, month or period, those of income included, each read their own
  amount translated once, so they can differ from the total by a few units; a purchase's amount never changes, so a day can differ from the sum of its purchases by a few units. The rate is one for a whole period: today's for the current one, the last day's for a finished one.
  Each purchase is translated at the rate of the period it falls in, so a `PurchaseList` over several periods has
  no one rate and each of its purchases carries its own `rate`. In the page `rate` is the page's.
- A `Cents` is a count of the smallest unit of its own `Currency`, 10^-`decimals` of the unit. A translated
  amount is `round(a * rate * 10^to.decimals / 10^from.decimals)`, half away from zero, for the account's amount
  `a`. `Shown` gives the decimals as shown: tenge none, so a translated tenge amount is whole tenge. A purchase's
  `original` keeps the bank's own currency and decimals, and carries `approximate` (boolean, present and true only when the amount was worked out and is not the only fit). When the person's currency is the account's, nothing is
  translated: no `rate`, decimals as they are. The same holds for `from == to`. Settings keeps its amounts in the account's
  currency and carries `rate` as `Profile` does, by which the page shows the current and later budgets. An earlier
  budget also carries `translated` and its own `rate`: its amount at the rate of the first period it was used in,
  both null where it cannot be translated. Claude's `get_budget` gives an earlier budget's amount that way,
  marked `approximate`, and the current and later ones at `rate`, all with the account's own in `inAccount`. One
  with no rate stays in the account's currency.
- A currency equal to the account's own is stored as empty. While no account counts, any of `OwnCurrencies` is
  allowed. If the account's currency later becomes the one chosen, nothing is translated.
- `Rates.Rate(from, to, day)` is a pair worked out through the tenge from the days `Store.RatesOn` holds, and
  `Rate.Day` is the day it is really from. It never asks the source. With none, `ErrNoRate`: amounts stay in
  the account's currency and `RateLine.why` is `none`.
- `internal/fx` asks the source for every day of the last 400 days, newest first, about one a second, then
  once a day, whatever currency people chose. `Rates.Wake` starts it at once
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

- `coach` (`Coach`) comes with the current period only, from `GET /api/period` and `POST /api/refresh`, never for
  Claude, and is left out when it cannot be worked out. It holds only what this person may see, in their currency:
  a category whose limit state they cannot be told has no line, `before` is null where the tracking start or look-back
  cuts that period, and a fourth visit is marked only when the five weeks up to its day are within what they know of,
  from the oldest purchase they may see. A category with no limit has a line against 1.5
  times its usual month (none for Health & beauty, Bills, cash or fees), over only when also past it by a day's share
  of the budget. A line's `state`, `step` and `share` go by the category's purchases without its bills, less any money
  back. Its bills up to the last purchase that is no bill count with them only where the two together are near or over
  the line and neither is so alone; over it only together, `step` is 1 and never more, while `share` tells the two
  together. A bill with no time counts as the last of its day. A line's `spent` is for purchases that are no bill. Bills
  counts everything, as `Limits` does. `quiet` counts from that oldest purchase at the earliest, is 0 with none in
  sight, and is 0 until the bank has been read today.
- `ago` counts periods back. Asking past the look-back gives 403 `out-of-reach`, and past the oldest period
  stored 404 `not-found`. For a person with a look-back limit, `oldest` is the period of the oldest entry they may
  see, a period between it and the limit is 404 too, and `limited` is always true. The limit takes in the whole period
  its day falls in, also with nothing stored there. What is stored before it changes none of this.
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
- `unticked` is true when the state is `new` and a connected bank only lacks ticked accounts. The admin and members
  get the same, and the page then speaks of choosing accounts, not of connecting a bank.
- The age is that of the one read longest ago, and `nextTry` that of its bank. The page calls
  `POST /api/refresh` itself when it opens and `due` is set or the state is `loading`, unless `nextTry` is set. When the answer is still `loading` without `nextTry`, it asks again after
  2 seconds, at most 5 times, and then waits for the person to pull or open the page again.
- The age counts on from `ageSeconds` while the page is open, never from the device's clock. It turns yellow
  from 3 hours.
- `disconnected` with a null period shows the words for reconnecting and no figures. `access` names the banks to
  speak of, already cut to what this person may hear.
- With `nextTry` set the age line always names that time, however fresh the figures are.
- Details come with each purchase, so opening one from a list on the page asks the server for nothing. With several
  `accounts`, it names the account. The sheet shows the merchant's custom name in its heading and the bank's own name
  under it once renamed, and lets a person rename the merchant, unless the account is private, and choose the purchase's
  category (the list of categories comes with the page). The list row shows the category under the name when it has one.
- Categories are added, renamed, given a picture and removed in that list and nowhere else. A name that is not
  in it can be added, and is then the purchase's. What is added from money in is an income category, from any
  other purchase a spending one. In a row the picture turns the name into a field and opens the
  pictures and `Delete` under it; anywhere else, the name included, picks the category. A picture is saved when chosen, a name on Enter or on
  leaving the field. Removing asks first and says what `uses` answers.
- The `/connect` pages lead back with `connect=` in the address: `done`, `added` (another bank, whose accounts
  are to be ticked), `cancelled`, `failed` or `no-account`. They lead to `/setup` while setup is unfinished,
  otherwise to `/`.
- The setup code is eight characters from `ABCDEFGHJKMNPQRSTUVWXYZ23456789`. Case, spaces and dashes do not matter.
  The fifth wrong one locks it.
- Names are 1 to 30 characters, at least one of them visible; a goal's takes 40. Text-direction overrides,
  embeddings and isolates (U+202A to U+202E, U+2066 to U+2069) are dropped from a name. A picture is at most 1 MB and 1024 pixels a side; the page
  draws it as a 512 pixel square JPEG first, which also turns a phone's own formats into one the server reads.
- A purchase takes at most 10 receipts. The same file, by its bytes as sent or as stored, is kept once on a purchase, and sending it again is not an error, also when the purchase is full. A name is at most 80 characters; with none it is `Photo` or `Receipt`.
- A receipt, from the page, over a link or from Claude's `attach_receipt`, is at most 3 MiB: a JPEG or PNG of up to 3200 pixels a side, or a PDF. A picture whose header says that opening it would hold more than 120 MB is refused unopened. The page shrinks a photo first and the server redraws it to fit 1600 pixels as a JPEG, the way up its EXIF orientation says; a PDF is kept as sent, once it starts and ends like one. It is kept in the database, so every receipt is in every daily copy: receipts grow the database and the copies.
- A way unticked on a member's page goes to the admin. On the admin's own page a tick takes it from
  its owner, and taking one away works only with exactly one member, who gets it, once the page has asked.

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

### The page's files

In `internal/web/static`. One page loads them all, and they hand each other what they share on `budget`.

| File | Holds |
|---|---|
| `pages.js` | the stack of pages, saving and the rows the pages share |
| `settings-page.js`, `people-page.js`, `budget-page.js`, `bank-page.js`, `categories-page.js` | Settings' first page; people, profiles and cards; the budget and its days; a bank and connecting one; categories |
| `accounts.js`, `worth.js` | the Accounts page and an account's; the groups, rows and left-out names it shares with the home |
| `swipe.js`, `swipe-life.js` | the home's views and the piggy on them |
| `menu.js` | the menu |

`settings.css` holds the looks the settings pages share; each page's own are in its stylesheet.

## State files

`internal/web/static/states` has one made-up answer per file, for opening the page without a server. The
name says which: `setup-*` is `Setup`, `profile-*` is `Profile`, `settings*` is `Settings`, `banks` is itself and
the rest are `PeriodPage`. `earlier-1` to `earlier-5` answer `ago=1` to `ago=5` beside any weekly one, and
`earlier-month` beside `month`; `purchases` has one purchase of each kind, `disconnected-unread-*` is access that
ended before the first read, and `plain` a bank that gives no card numbers, times or references.

The program `go run ./cmd/dev` has made-up households too: `-state several-accounts` (Alex, the admin, and
Sam and Jamie: private and shared accounts, an account that is Sam's, things kept by hand, an old price and a
plan), `several-no-key`, `several-no-plan` (ten payments repeat, one a move between own accounts) and `several-stale`; and
`swipe` (something of every kind), `swipe-edges` (hard accounts and things), `swipe-charts` (hard graphs) and
`one-account` (nothing but the budget's account). `-as sam` or `-as jamie`
shows a member's view; in the `several-` and `swipe` states the day is 10 February 2027 unless `-day` says otherwise. The price source is pretend,
and `cmd/dev/prices.go` has the one key it takes.

The weather service is pretend too. At latitude 50.0 the longitude picks a sky: -31.0 is the first of the list in
`cmd/dev/weather.go`, -32.0 the second, and any other place is under cloud. `-weather rain` (or `rain,night`) sets it
for every place.

It has states of its own, among them `every-kind` (one row of each kind), `budget-due`, `budget-late` and `budget-here`: `go run ./cmd/dev -state budget-due -day 2027-05-10`.

They never reach the program. `internal/web` embeds files by kind (`static/*.html`, `static/*.css`, `static/*.js`,
`static/*.webmanifest`, `static/*.png`, `static/fonts`) and never `static` as a whole, and a test there checks that no `states` folder was packed.
Whatever loads them lives in that folder too, so the page itself has no switch for it.
