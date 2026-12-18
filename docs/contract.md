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
| Data folder | `/data`: `budget.db`, `session.json` (the bank session, never in a copy) and `backups/` |
| Bank key | `/run/secrets/bank-key.pem`, readable by the user above |
| Outgoing | `api.enablebanking.com` and the Access team's host, both over HTTPS, through `HTTPS_PROXY` when set |
| Lost admin account | `budget admin <new address>`, run in the container |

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
Without a valid proof for that part of the site, or for an address that is nobody's, the answer is an
empty 403.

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
- Errors under `/api` are a `Problem`. After a 204 the page reads again what it shows.
- A refresh the bank refuses is not an error: the answer is 200 with the old figures and `nextTry`.
- Changes are refused when they come from another site (`http.CrossOriginProtection`). The two
  `/connect` pages are plain page loads, which the one-time state guards instead. The state lasts
  ten minutes, works once for each of the two, and is lost when the app restarts.
- Everything but `/static` is sent with `Cache-Control: no-store`.
- Once the Access sign-in has run out, a request from the page is redirected to another site and fails. The page
  then reloads itself, once.

## The page

- `ago` counts weeks back. Asking past the look-back gives 403 `out-of-reach`.
- The page calls `POST /api/refresh` itself when it opens and `ageSeconds` is over 15 minutes or the
  state is `loading`, unless `nextTry` is set. The age counts on from `ageSeconds` while the page is
  open, never from the device's clock. It turns yellow from 3 hours.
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

`colour` 0 is the design's blue and 1 its pink. From 2 on, the hue is entry `(colour - 2) % 6` of
145, 35, 275, 185, 65, 5:

| | Picture without a photo | Card |
|---|---|---|
| Ground | `linear-gradient(150deg, hsl(h 100% 92%), hsl(h 90% 80%))` | `hsl(h 100% 80%)` |
| Letter | `hsl(h 75% 24%)` | `hsl(h 80% 22%)` |

From 8 on, ground and letter change places, with the letter's colour flat. After 14 people colours repeat.

## State files

`internal/web/static/states` has one made-up answer per file, for opening the page without a server. The
name says which: `setup-*` is `Setup`, `profile-*` is `Profile`, `settings` and `banks` are themselves and
the rest are `WeekPage`. `earlier-1` to `earlier-5` answer `ago=1` to `ago=5` beside any of them, and `purchases`
has one purchase of each kind.

They never reach the program. `internal/web` embeds files by kind (`static/*.html`, `static/*.css`, `static/*.js`,
`static/fonts`) and never `static` as a whole, and a test there checks that no `states` folder was packed.
Whatever loads them lives in that folder too, so the page itself has no switch for it.
