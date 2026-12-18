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

Accounts from several banks and currencies are counted together. Each purchase sits on the day the bank
says it was made. Bank text is treated as untrusted.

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
docker compose -f deploy/docker-compose.example.yml up -d
```

[deploy/docker-compose.example.yml](deploy/docker-compose.example.yml) runs it read-only, as user 65532, with
no capabilities and no new privileges, the key mounted read-only at `/run/secrets/bank-key.pem` and the data
in the `/data` volume.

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

### First setup

1. Open the site and read the setup code (8 characters) from the app's log: `docker compose logs budget`.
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

To restore: stop the app, put the copy in the place of `budget.db`, start it. Keep `session.json`; a bank
whose session is not in it must be approved again.

### Lost admin address

```
docker compose exec budget /budget admin alex@example.com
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

- English only.
- Personal accounts only; not for credit cards or overdrafts.
- The bank sets the pace: it is read about every 6 hours, at most four times a day for each bank. A bank
  that refuses is left alone until the time it names (else about 6 hours).

## Privacy

Nothing leaves the machine except calls to `api.enablebanking.com` and the Cloudflare Access team host
(`HTTPS_PROXY` is honoured). Entry text never goes into the log or an error.
