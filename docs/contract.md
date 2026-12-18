# Contract between the parts

For whoever changes one part of the app without reading the others. The types are in
[internal/model](../internal/model): `page.go` is the JSON, `ports.go` the interfaces, `bank.go` and
`people.go` what is stored. This page holds only what types cannot say.

## Running it

| What | Value |
|---|---|
| Port | 8080, plain HTTP, every address |
| Health | `GET /health` on 127.0.0.1:8081 only, so nothing outside the container reaches it. `budget health` asks it and exits 0 or 1, as the image has no shell |
| User | 65532:65532 |
| Data folder | `/data`: `budget.db`, `session.json` (the bank session) and `backups/` |
| Copies | one a day into `backups/`, the newest 14 kept, with neither the bank session nor the bank key |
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
| `GET /setup` | site | anyone until claimed, then the admin | | the setup page; to `/` once done, unless the address has `connect=done` |
| `GET /static/…` | site | anyone until claimed, then a person | | scripts, styles, fonts |
| `GET /privacy`, `GET /terms` | none | everyone | | a page that loads nothing else |
| `GET /api/week?ago=0` | site | person | | `WeekPage` |
| `POST /api/refresh` | site | person | | `WeekPage` of this week, once the read is over |
| `GET /api/profile` | site | person | | `Profile` |
| `PATCH /api/people/{id}` | site | admin; a person for their own `name` only | `PersonChange` | 204 |
| `GET /api/people/{id}/picture` | site | person | | JPEG |
| `PUT /api/people/{id}/picture` | site | admin, or the person | JPEG or PNG | 204 |
| `DELETE /api/people/{id}/picture` | site | admin, or the person | | 204 |
| `POST /api/people` | site | admin | `NewPerson` | 204 |
| `DELETE /api/people/{id}` | site | admin | | 204 |
| `GET /api/settings` | site | admin | | `Settings` |
| `PATCH /api/settings` | site | admin | `SettingsChange` | 204 |
| `GET /api/banks?country=IE` | site | admin | | `BankList`; no banks without a country |
| `POST /api/connect` | site | admin | `BankID`, both fields empty to renew | `ConnectResponse` |
| `GET /connect/start?state=…` | connect | admin | | to the bank's approval page |
| `GET /connect/callback` | connect | admin | the bank's `code` and `state`, or `error` | to `/` or `/setup`, see below |
| `GET /api/setup` | site | anyone until claimed, then the admin | | `Setup` |
| `POST /api/setup/claim` | site | anyone until claimed | `ClaimRequest` | 204 |
| `POST /api/setup/admin` | site | admin | `AdminRequest` | 204 |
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

### What a refresh answers

| `Reader.Refresh` gives | `POST /api/refresh` answers |
|---|---|
| no error | 200, the fresh figures |
| `ErrRefused` | 200, the old figures and `nextTry`: the time the bank gives, held between 15 minutes and 24 hours from now, or about 6 hours on when it gives none |
| `ErrUnavailable` | 200, the old figures and `nextTry`, after 1 minute, then 1, 2 and 4 hours |
| `ErrNotYet` | 200, the old figures and `nextTry`; the bank was not asked |
| `ErrAccessEnded` | 200, state `disconnected` with the last known figures, or a null week when the account was never read; the bank may not have been asked |
| `ErrNotFound` | 200, state `new` when no account is shown, otherwise `disconnected`, with a null week when that account was never read |
| `ErrNotShown` | 200, state `loading`: the admin chose another account during the read, and its own read follows |
| anything else | 500 `internal` |

The body of each 200 is what `View.Week` gives after the read. 502 `unavailable` is only for `/api/banks`
and `/api/connect`.

## Entries and days

- A purchase's `date` is the entry's booking date, pending or not. It decides the day and the week,
  for the top-up as well.
- `internal/bank` fills the booking date when the bank sends none, so it is never empty elsewhere. It takes the
  first of these: the day of the time in the reference, if that lies in the 31 days before the read; the value
  date; the day of the read. The last is for entries not yet booked only.
- A booked entry without a reference, or without any of those dates, makes the read fail as `ErrUnavailable`.
  The error says which of the two it was in plain words, `internal/reader` logs it, and neither holds
  anything from the entry.
- The time in a reference is its first 8 characters, read as a hexadecimal number: a Unix time, taken in the
  installation's time zone. The bank does not document this.
- A purchase's `time` is that time when it falls on the booking date. Otherwise, or without a reference, it
  is empty and only the day shows.
- Within a day, purchases without a time come last.

## The page

- `ago` counts weeks back. Asking past the look-back gives 403 `out-of-reach`, and past the oldest week stored
  404 `not-found`.
- The page calls `POST /api/refresh` itself when it opens and `ageSeconds` is over 15 minutes or the
  state is `loading`, unless `nextTry` is set. It never does so while `disconnected` or `new`. When the answer is
  still `loading` without `nextTry`, it asks again after 2 seconds, at most 5 times, and then waits for the
  person to pull or open the page again.
- The age counts on from `ageSeconds` while the page is open, never from the device's clock. It turns yellow
  from 3 hours.
- `disconnected` with a null week shows the words for reconnecting and no figures.
- With `nextTry` set the age line always names that time, however fresh the figures are.
- Details come with each purchase, so opening one asks the server for nothing.
- The `/connect` pages lead back with `connect=` in the address: `done`, `cancelled`, `failed` or `no-account`. They lead
  to `/setup` while setup is unfinished or was finished by this approval, otherwise to `/`. Setup shows
  its last screen for the step `done` with `connect=done`, and after choosing the account.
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
name says which: `setup-*` is `Setup`, `profile-*` is `Profile`, `settings` and `banks` are themselves and
the rest are `WeekPage`. `earlier-1` to `earlier-5` answer `ago=1` to `ago=5` beside any of them, `purchases`
has one purchase of each kind, and `disconnected-unread-*` is access that ended before the first read.

They never reach the program. `internal/web` embeds files by kind (`static/*.html`, `static/*.css`, `static/*.js`,
`static/fonts`) and never `static` as a whole, and a test there checks that no `states` folder was packed.
Whatever loads them lives in that folder too, so the page itself has no switch for it.
