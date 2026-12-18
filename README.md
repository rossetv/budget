# budget

A private page that shows what is left of a household's budget for the day, week or month. It reads
accounts from banks through [Enable Banking](https://enablebanking.com), read-only: it can never move money.

```
Example Bank, Sample Savings
        | read-only, about every 6 hours (Enable Banking)
        v
      budget  --->  https://budget.example.test   Alex (admin), Sam
        |           /mcp                          Claude, one connection each
        v
      /data: budget.db, session.json, backups/
```

Several banks and accounts are counted together, in one currency. Each purchase sits on the day the bank
says it was made. Bank text is treated as untrusted.

## What you need

A server with Docker, a domain on Cloudflare, and an [Enable Banking](https://enablebanking.com) account.

## Try it

```
go run ./cmd/dev
```

Runs the whole app on http://127.0.0.1:8080 against a pretend bank, with a made-up household (Alex, Sam).
`-state`, `-as`, `-day` and `-port` pick what to show; a wrong state name lists them all.

## Deploy

The image (`Dockerfile`, distroless, user 65532) listens on plain HTTP on port 8080 and needs Cloudflare
Access in front. Build it with `docker build -t example/budget .`, or use the one the CI publishes.

```
cp deploy/.env.example deploy/.env                    # fill it in
cp /path/to/your/key.pem deploy/bank-key.pem          # the Enable Banking application's private key
sudo chown 65532 deploy/bank-key.pem                  # user 65532 must be able to read it
chmod 0400 deploy/bank-key.pem
docker compose -f deploy/docker-compose.example.yml up -d
```

[deploy/docker-compose.example.yml](deploy/docker-compose.example.yml) runs it read-only, as user 65532, with
no capabilities and no new privileges, the key mounted read-only at `/run/secrets/bank-key.pem` and the data
in the `/data` volume. Compose outside Swarm ignores the uid, gid and mode of a file secret, so the key keeps the
host file's owner and mode: `chown 65532` it and keep mode 0400. Only where `chown` is not possible, use
`chmod 0444`, which lets every user on the host read the key.

Every setting is required; a missing or malformed one is named in the log and the app exits.

| Setting | Example |
|---|---|
| `BUDGET_SITE` | `https://budget.example.test`, lower case, no slash |
| `BUDGET_ACCESS_TEAM` | `example.cloudflareaccess.com` |
| `BUDGET_AUDIENCE_SITE` | audience tag of the Access application for `/` |
| `BUDGET_AUDIENCE_CONNECT` | the one for `/connect` |
| `BUDGET_AUDIENCE_MCP` | the one for `/mcp` |
| `BUDGET_BANK_APPLICATION` | the Enable Banking application id |

### Cloudflare Access

Make three Access applications on the same host, each with its own audience tag (the app refuses two the same):

| Application | Path | Who |
|---|---|---|
| site | `/` | everyone in the household |
| connect | `/connect` | the owner only |
| mcp | `/mcp` | everyone who uses Claude |

Bank approval pages are reached only through `/connect`, so only the owner can link a bank. Splitting the
audiences also means a sign-in proof for one part opens no other. In the Enable Banking application,
register `https://budget.example.test/connect/callback` as the return address.

For Claude's sign-in, switch on **Managed OAuth** for the `/mcp` application (Zero Trust > Access controls >
Applications > the `/mcp` application > Edit > Advanced settings). It is off by default. The app already checks
the Access token in the `Cf-Access-Jwt-Assertion` header, and Claude supports the RFC 8707 that Managed OAuth needs.

What keeps Claude signed in is the grant's session duration (the refresh token): set it as long as you are
comfortable with. The access token itself lasts 15 minutes by default, and an ordinary Access session is
capped at one month.

Someone removed in the app loses Claude at their next call. Someone removed only from the Cloudflare policy
is cut off when their access token next refreshes (policies are checked at each refresh, about every 15
minutes by default). Revoking the user in Cloudflare cuts them off at once.

### First setup

1. Open the site and read the setup code (8 characters) from the app's log: `docker compose -f deploy/docker-compose.example.yml logs budget`.
   The fifth wrong code locks it.
2. Enter it. You become the admin. Add the others (Alex adds Sam).
3. Pick the country and bank, and approve on the bank's page. **Link every account at that bank in the
   Enable Banking application before connecting**: an account not linked then is not read.
4. Tick the accounts you spend from, and confirm the budget it finds, or set one by hand.

### Claude

Each person adds `https://budget.example.test/mcp` as a connector in Claude and signs in through Access.
They see only what the page lets them see.

### Backups

`/data` holds `budget.db`, `session.json` (each bank's session) and `backups/`. One copy a day goes into
`backups/` and the newest 14 are kept. Copies hold neither the bank key nor any session.

To restore: stop the app, delete a leftover `budget.db-journal`, put the copy in the place of `budget.db`, start it. Keep `session.json`; a bank
whose session is not in it must be approved again.

### Lost admin address

```
docker compose -f deploy/docker-compose.example.yml exec budget /budget admin alex@example.com
```

Gives the admin a new address. Nothing else can change it.

## Work on it

| | |
|---|---|
| `make check` | secret scan, gofmt, vet, lint and tests |
| `make hooks` | runs `make check` and the secret scan before each push |
| `make browser` | opens the app in headless Chrome, phone and computer, light and dark |
| `make rates` | renews the packed exchange rates; uses the network, run it by hand about every three months |

Rates are packed into the program; a named original is only trusted up to 6 months after the table's date,
so renew before then.

The Go types and the paths between the parts are in [docs/contract.md](docs/contract.md).

## Limits

Banks and matching
- Only Revolut in Ireland, with a euro account, has been tried with a real bank.
- The rules for top-ups, direct debits, times of day and original currencies were worked out from Revolut's data; another bank may be recognised less.
- Only about 90 days of history are read at first; older history builds up from then on.
- The direct-debit rule is a pattern, not something the bank documents.
- The time of day comes from the start of the bank's entry reference, which is undocumented. Where it does not fit the booking date, only the day shows.
- A bank that gives no references: entries are told apart by content, so one the bank later changes can count twice or go missing for a while.
- At some banks a second approval with the same login ends the first.
- An account in several currencies at once cannot be chosen.
- Entries with no way of paying (bank fees, purchases made inside Revolut) show nothing at the right of their details.
- Some currencies are never named, because their rates sit too close to another's; the rest are named only when exactly one currency fits. A rare currency can be named as a common one.
- The packed rates stop naming original currencies 6 months after their date. Run `make rates` and release a new image to renew.
- The bank sets the pace. Background reads happen at most four times a day for each bank; the page also
  reads when opened with figures older than 15 minutes, and on refresh. A bank that refuses is left alone
  until the time it names (else about 6 hours).

Money and periods
- English only.
- Personal accounts only; not for credit cards or overdrafts.
- One currency: accounts from several banks count together, but only in one currency.
- Automatic matching needs the same transfer three times, so a monthly budget is found after about 3 months. Until then set it by hand. A top-up shifted by more than a weekend or holiday would explain may not be matched, and its period then shows no budget.
- Changing a budget's length or first day cuts the last earlier period short. Changing back does not restore the periods the first change replaced.
- If the top-up is missing and another transfer from the same pocket arrives, it is taken for a changed top-up.
- A top-up moved for good by a day or two is read as a late one until the new day has occurred more often than the old; then earlier periods are re-dated (amounts unchanged).
- While a top-up arrives late, a smaller transfer from the same account that arrived on the due day is shown as that period's budget until the usual one arrives (up to two days).
- A transfer between counted accounts can skew the balance until both banks show it.
- A transfer to your own account at another bank shows as spending until the other side arrives.
- Topping up with another account's card counts as spending.
- Two unrelated payments of the same amount a few days apart can be taken for an own transfer.
- With a booked balance, Extra is too high until pending purchases book.
- An account unticked for longer than the bank's history keeps a gap.

Sign-in and Claude
- Claude's sign-in was proved on a test server only.
- A well-formed but wrong audience tag shows only when a sign-in is refused; the log then says so.

Publishing
- The pre-push check runs on the developer's machine and can be skipped; the publish check stops the image, not the code upload.
- The Sigstore log names the repository and that an image was published, even while the repository is private.
- The owner's GitHub and Docker Hub account name stays visible in the repository address, the image name, the signature and the commits.
- Checked at phone sizes in a browser only, not on a real phone.

## Privacy

Nothing leaves the machine except calls to `api.enablebanking.com` and the Cloudflare Access team host
(`HTTPS_PROXY` is honoured). Entry text never goes into the log or an error.

The one exception is Claude. What `/mcp` answers (purchases, IBANs, transaction ids) goes to each person's
Claude, so it is held by Anthropic under that person's own Claude account and terms, not by this server.
Add the connector only for people who are fine with that.
