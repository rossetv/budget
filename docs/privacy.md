# Privacy

![Who sees what: everyone sees the shared budget; Alex's savings, shared with Sam, are seen by Alex and Sam; Sam's own account is seen by Sam, and the admin sees only its name; Sam's plan, shares and cash are seen by Sam; whoever runs the server can read everything](privacy.svg)

A name or icon given to an account is seen only by those who see the account. The admin can also limit how far
back each member sees.

## What leaves the server

| To | What it gets | When |
|---|---|---|
| `api.enablebanking.com` | requests to read your accounts | through the day, and when you open the app |
| your Cloudflare Access host | a request for its public keys | to check sign-ins |
| `nationalbank.kz` | a date | daily, for exchange rates |
| `www.alphavantage.co` | your key, tickers and ticker searches; never how many you hold or who does | only with a price key |
| your phone's push service | an encrypted alert, its time and size, a label that repeats for the same alert, and your site's address | only with alerts on |
| Anthropic | whatever Claude reads for you: purchases, IBANs, balances, account and card names, your plan | only if you connect Claude |

Outgoing calls honour `HTTPS_PROXY`. If yours has an allow list, the push hosts are `*.push.apple.com`,
`fcm.googleapis.com`, `updates.push.services.mozilla.com` and `*.notify.windows.com`.

The terms of use of `nationalbank.kz` were not checked. Read them before you run the app.
