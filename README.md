# budget

A private page on your own server that shows a household what is left of its budget for the day, week or month.
Beside that shared budget, each person has **Accounts**, every account they may see and what they keep by hand
(shares, cash, anything else), private until shared, and a **Plan** of what comes in and goes out, which the
bank ticks off. It reads the bank accounts through [Enable Banking](https://enablebanking.com), read-only: it
can never move money.

![The page on a phone: what is left this week in euros, the same week in tenge, and a bank that needs reconnecting](docs/screens.svg)

Several banks and accounts count together. Each purchase sits on the day the bank says it was made. Each
person sees everything in euros, dollars, pounds or tenge, at the National Bank of Kazakhstan's daily rate,
and can ask Claude about it, which gets both amounts.

Beyond the week's balance:

- **Alerts** on the phone when the week is going over budget, a top-up is late, a regular payment changes
  price or stops, a category nears its limit, or something in your plan is late; optionally what is left each
  evening.
- **Regular payments**: the weekly and monthly payments found in the spending, and **Free to spend**, what
  is left less what they still take this period.
- **Limits**: a weekly or monthly limit per category, with a warning at 80%.
- **Trends**: the last 8 weeks or 6 months, compared, for everything or one category.
- **Search** over every transaction you may see, by text, person, category and a minimum amount.
- **Category rules**: a purchase whose name contains some text gets a category before anyone picks it.
- **Goals**: things the household saves up for, shared by everyone. A goal can save an amount out of each
  period's budget, from the next one on, until its price is reached, and take money from Extra (the balance
  beyond the budget) at any time. Saved money stays in the bank; it is only no longer shown as yours to spend.

Accounts, Plan and Goals are in the account menu (the person's picture), as are Trends, Regular payments,
Limits and Category rules, which are about the shared budget only.
Search is the button in the transaction list's header. Alerts are switched on, per device, in Your profile.
On an iPhone, add budget to the Home Screen first (Share, Add to Home Screen), open it from there and sign in
once: Safari only allows alerts to a Home Screen app.

## How it fits together

![Alex, Sam and Claude reach budget through Cloudflare Access and your proxy; budget reads the banks through Enable Banking, the rates from the National Bank of Kazakhstan and, only with a key, share prices from Alpha Vantage; it shows everyone the shared budget and each person what is theirs or shared with them, and keeps everything in /data](docs/how-it-fits.svg)

## Try it

```
go run ./cmd/dev
```

The whole app on http://127.0.0.1:8080, against a pretend bank and a made-up household (Alex, Sam, Jamie).
`-state`, `-as`, `-day` and `-port` pick what to show; a wrong state name lists them all, and
`-state several-accounts` shows Accounts and a plan.

## Deploy

You need a server with Docker, a domain on Cloudflare and an [Enable Banking](https://enablebanking.com)
account.

1. Make the three [Cloudflare Access](#cloudflare-access) applications. In the Enable Banking application,
   register `https://budget.example.test/connect/callback` as the return address.
2. Fill in the settings. Every one is required; a missing or malformed one is named in the log and the app
   exits.
   ```
   cp deploy/.env.example deploy/.env
   ```
   | Setting | Example |
   |---|---|
   | `BUDGET_SITE` | `https://budget.example.test`, lower case, no slash |
   | `BUDGET_ACCESS_TEAM` | `example.cloudflareaccess.com` |
   | `BUDGET_AUDIENCE_SITE` | audience tag of the Access application for `/` |
   | `BUDGET_AUDIENCE_CONNECT` | the one for `/connect` |
   | `BUDGET_AUDIENCE_MCP` | the one for `/mcp` |
   | `BUDGET_BANK_APPLICATION` | the Enable Banking application id |
3. Give the Enable Banking application's private key to user 65532, and to no one else:
   ```
   cp /path/to/your/key.pem deploy/bank-key.pem
   chmod 0400 deploy/bank-key.pem
   sudo chown 65532 deploy/bank-key.pem
   ```
   Compose outside Swarm ignores a file secret's uid, gid and mode, so the key keeps the host file's owner
   and mode. Only where `chown` is not possible, use `chmod 0444`, which lets every user on the host read
   it.
4. Start it:
   ```
   docker compose -f deploy/docker-compose.example.yml up -d
   ```
   Build the image with `docker build -t example/budget .`, or use the one CI publishes at
   `ghcr.io/rossetv/budget:latest`. It runs read-only, as user 65532, with no capabilities and no new
   privileges, and serves plain HTTP on `127.0.0.1:8080`: point your proxy or tunnel there.
5. Do the [first setup](#first-setup).

## Cloudflare Access

Three Access applications on the same host, each with its own audience tag (the app refuses two the same):

| Application | Path | Who |
|---|---|---|
| site | `/` | everyone in the household |
| connect | `/connect` | the admin only |
| mcp | `/mcp` | everyone who uses Claude |

Bank approval pages are reached only through `/connect`, so only the admin can link a bank, and a sign-in
for one part opens no other.

## First setup

![The setup code, from the app's log, the day to track from, and the budget it found, to confirm or set by hand](docs/setup.svg)

1. Read the setup code (8 characters) from the log:
   `docker compose -f deploy/docker-compose.example.yml logs budget`. The fifth wrong code locks it until
   the app restarts.
2. Open the site and enter it. You become the admin; add the others.
3. Pick the country and bank, and approve on the bank's page. Link every account at that bank in the
   Enable Banking application first: an account not linked then is not read.
4. Tick the accounts you spend from: these count in the shared budget, and everyone in the household sees them;
   the others are private to you, in Accounts. Say from when to track (this month, everything the bank gives, or
   a day you choose), and confirm the budget it found, or set one by hand.

In Settings the admin can move the tracking start (earlier purchases are hidden from the shared budget, never
deleted), give each budget a first day, so that earlier times can have their own, and pick each person's cards
from a list that can be searched. Each person picks their currency in their profile.

For share prices, the admin pastes a free [Alpha Vantage](https://www.alphavantage.co/support/#api-key) key
in Settings, under Share prices. There is no setting for it. Without one, prices are typed by hand.

## Claude

Each person adds `https://budget.example.test/mcp` as a connector in Claude and signs in through Access.
They see only what the page lets them see.

Claude can read the budget, the periods, purchases, categories and merchants, and total spending by category,
merchant, week, month or budget period. It also reads the regular payments, the limits and the rules, spending
trends, and searches the shared budget's transactions (`find_purchases`). It reads their accounts and those
shared with them, looking for words in one account's statement at a time (`list_account_transactions`), what
they keep by hand and their plan, and the household's goals, with ways to save for a new one.

It can change the household's categories, a purchase's category, note and receipt, a merchant's name or default
category, category limits, category rules, whether a regular payment is left out, your own name, currency and
time zone, what you keep by hand, your plan and the goals: add, change, save, put in, take out, mark bought
and remove. Changing the budget, the tracking start and which accounts
count is for the admin only; Claude refuses members. Who sees anything, whose an account is and the price key
are left to you, in the app: Claude can make an account count only if everyone sees it already, one it stops
counting stays seen by everyone, and it cannot read or set the key.

Claude asks before deleting a category, changing the budget, the tracking start or which accounts count, or
removing a thing kept by hand, a line of the plan or a goal, or marking a goal bought. Every change is
answered with what it was before and
after, but the app keeps no history. Categories and merchants are shared, so a change reaches purchases
outside a member's look-back too. Claude never moves money. It asks the bank only when you ask it for fresh
figures, as pulling down on the page does, and you aren't at the bank then, so each ask uses one of the few
reads a day the bank allows without you. A newly counted account shows up at the next read.

1. Switch on **Managed OAuth** for the `/mcp` application (Zero Trust > Access controls > Applications >
   the `/mcp` application > Edit > Advanced settings). It is off by default. The app already checks the
   token in the `Cf-Access-Jwt-Assertion` header, and Claude supports the RFC 8707 that Managed OAuth
   needs.
2. Set the grant's session duration (the refresh token) as long as you are comfortable with: it is what
   keeps Claude signed in. The access token lasts 15 minutes by default, and an ordinary Access session is
   capped at one month.

| To cut someone off | They lose Claude |
|---|---|
| remove them in the app | at their next call |
| remove them from the Cloudflare policy | when their access token next refreshes (about every 15 minutes by default) |
| revoke the user in Cloudflare | at once |

## Backups

`/data` holds `budget.db`, `session.json` (each bank's session), `push.json` (the key alerts are signed with),
`price-key.json` (the share price key, once set) and `backups/`. A copy goes into `backups/` each day, and the
newest 14 are kept. Copies hold neither the bank key nor any session, nor `push.json`, nor `price-key.json`:
after losing the data folder, set the price key again. Without `push.json`, alerts stop reaching a device until
its owner next opens the app, which subscribes it again with the kinds it remembers (notification permission
must still be granted).

Before an update changes the form of the database, the app also keeps its copy as it was, as
`backups/budget-version-N.db`, which is never thinned out. If that copy cannot be made, the update does not start.
An older image refuses a newer database: to go back, restore that copy as below.

To restore:

1. Stop the app.
2. Delete a leftover `budget.db-journal`, left by a crash: SQLite would replay it over the copy.
3. Put the copy in the place of `budget.db` and give it to user 65532 (`sudo chown 65532 budget.db`), or
   the app does not start. Keep `session.json`: a bank whose session is not in it must be approved again.
4. Start the app, on the older image if you are going back.

A lost admin address can be changed only from the server:

```
docker compose -f deploy/docker-compose.example.yml exec budget /budget admin alex@example.test
```

## Work on it

| | |
|---|---|
| `make check` | secret scan, gofmt, vet, lint and tests |
| `make hooks` | runs `make check` and the secret scan before each push |
| `make browser` | opens the app in headless Chrome, phone and computer, light and dark |

CI runs the same checks on pull requests and publishes `ghcr.io/rossetv/budget` on `main`. [CONTRIBUTING.md](CONTRIBUTING.md) describes the checks and [SECURITY.md](SECURITY.md) how to report a vulnerability privately.

The Go types and the paths between the parts are in [docs/contract.md](docs/contract.md).

## Limits

- Only Revolut in Ireland, with a euro account, has been tried with a real bank.
- The accounts that count share one currency. Personal accounts only: a card or a loan is in no total.
- Share prices are the last market close, and 15 different tickers are priced a day.
- A monthly budget is found after about 3 months, since matching needs the same transfer three times.
  Until then, set it by hand.
- The list shows every transaction, but only the bank's word on a declined or cancelled payment: many banks send none.
- Card repayments count as spending, even to someone with your own name.
- Only about 90 days of history are read at first; older history builds up from then on.
- Only weekly and monthly regular payments are found (three times or more), not fortnightly, quarterly or yearly ones.
- An iPhone gets alerts only from a Home Screen app.
- A foreign card payment's original amount is worked out from the euro taken and the bank's rate, so it can be
  off; the roundest fit is shown with a tilde (~₸1,900).

[All the limits](docs/limits.md)

## Privacy

Whoever runs the server can read its database, whatever the app shows: every account, private ones too.

Nothing leaves the machine except calls to `api.enablebanking.com`, the Cloudflare Access team host,
`nationalbank.kz` for the day's rates, which is sent only a date, and, once a price key is set,
`www.alphavantage.co` (`HTTPS_PROXY` is honoured). On a new install the app asks the National Bank for about
400 past days, one date each, over about 7 minutes. Its terms of use were not checked: read them before you
run the app.

The price source is sent the key, what someone types to find a ticker, when they type it, the ticker they pick,
and the tickers held: when a holding is added and once a day from 06:00 UTC. It is not told how many anyone has,
or whose they are. While nobody holds any, it is asked for `IBM`, its own documentation's example.

Alerts add one more contact, only once someone has switched them on: the app posts each alert to the push
service of that person's device, so allow these hosts if you use an egress proxy (`HTTPS_PROXY` is honoured):
`*.push.apple.com`, `fcm.googleapis.com`, `updates.push.services.mozilla.com` and `*.notify.windows.com`.
The alert is encrypted so that only the device can read it. The service still sees that a message went to that
device, when, and how large it was, the site's full address (the signing key names it), and a label that repeats
for the same alert, so it can tell that two messages are about the same thing.

Bank text is treated as untrusted, and entry text never goes into the log or
an error.

The one exception is Claude. What `/mcp` answers (purchases, IBANs, transaction ids, balances, things kept by
hand, the plan, goals) goes to each person's Claude, so it is held by Anthropic under that person's own Claude account
and terms, not by this server. Add the connector only for people who are fine with that.
