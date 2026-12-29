# <img src="docs/logo.svg" width="36" height="36" alt="" align="top"> Budget

![Sam pays €22.35 at Corner Grocer; the bank lists it and budget reads the list, read-only; budget takes it off the week, €182.53 left of €365; every phone shows what is left, an alert comes if you are overspending, and Claude answers when you ask](docs/how-it-works.svg)

A private page, on your own server, that shows a household what is left of its budget for the day, week or
month, and a swipe away its net worth, savings and investments. It reads your bank accounts through [Enable Banking](https://enablebanking.com) and can never move money.
The household can also save up in it for bigger things.

![Four pages on a phone: Budget with what is left this week, Net worth a swipe away with every account under it, Trends with each day and where the money went, and Plan with what comes in and goes out this month](docs/screens.svg)

The piggy stands at the end of what is left, hands a coin to each new purchase and catches the money that
comes back. It grows fat or thin with the budget, turns skeleton when it is gone, cheers and scolds, and, if you
allow your location, dresses for the weather where you are.

## Try it

With Go installed, this opens the whole app with a pretend bank and a made-up household:

```
go run ./cmd/dev
```

Then open http://127.0.0.1:8080. Add `-state swipe` for net worth, savings and investments,
`-state several-accounts` for a plan, or `-state goals-usual` for Goals.

## Read on

| I want to | Page |
|---|---|
| find my way around the app | [Using budget](docs/using.md) |
| run it on my server | [Install](docs/install.md) |
| ask Claude about my money | [Claude](docs/claude.md) |
| know who sees what, and what leaves the server | [Privacy](docs/privacy.md) |
| restore a copy, go back a version or replace the admin | [Backups](docs/backups.md) |
| know what it cannot do | [Limits](docs/limits.md) |
| change the code | [Contributing](CONTRIBUTING.md) |
| report a vulnerability | [Security](SECURITY.md) |
