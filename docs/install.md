# Install

![You and Claude reach budget through Cloudflare Access and your proxy, a receipt over a one-time link with no sign-in; budget reads the banks through Enable Banking, exchange rates from the National Bank of Kazakhstan and, if you want them, share prices from Alpha Vantage; it asks Open-Meteo for the weather at a rounded place, only if you allow your location; it sends alerts through push services and, when you ask Claude, a receipt straight to one of your other apps over a one-time link, if you set that up; it keeps everything in /data](how-it-fits.svg)

You need a server with Docker, a domain on Cloudflare and an [Enable Banking](https://enablebanking.com) account.

## 1. Make the three doors

In Cloudflare Access, make three applications on the same host. Each has its own audience tag.

| Path | Let in |
|---|---|
| `/` | the household |
| `/connect` | the admin only, as this is where a bank is linked |
| `/mcp` | whoever uses Claude |

To let Claude send receipts, add one more for `/drop`, with the action Bypass for everyone. The app checks each
one-time link itself. Let nothing else past, and set a rate limit there. Your proxy must pass the header
`X-Upload-Token` on, keep it out of its log, and take a body of 3 MiB there: nginx stops at 1 MB unless
`client_max_body_size` says more.

In Enable Banking, register `https://budget.example.test/connect/callback` as the return address, with your own
host, and link every account you want budget to read.

## 2. Fill in the settings

```
cp deploy/.env.example deploy/.env
```

These six are required. The log names one that is missing or wrong.

| Setting | Value |
|---|---|
| `BUDGET_SITE` | `https://budget.example.test`, lower case, no slash at the end |
| `BUDGET_ACCESS_TEAM` | `example.cloudflareaccess.com` |
| `BUDGET_AUDIENCE_SITE` | the audience tag for `/` |
| `BUDGET_AUDIENCE_CONNECT` | the one for `/connect` |
| `BUDGET_AUDIENCE_MCP` | the one for `/mcp` |
| `BUDGET_BANK_APPLICATION` | the Enable Banking application id |

One more is optional. It lets Claude [copy a receipt to another of your apps](privacy.md): leave it out and there is
no such tool.

```
BUDGET_HANDOVER=https://files.example.com/drop#=http://files:8080/drop
```

Each entry is what that app's one-time links begin with, `=`, and the address on your own network that takes the
file instead; separate several with commas. Budget must reach that address directly, and the app there must accept
a `POST /drop` as budget's [contract](contract.md) describes it.

### Doors of their own for receipt links

Optional. Without them both [kinds of receipt link](privacy.md) arrive at `/drop` on your site.

| Setting | What it does |
|---|---|
| `BUDGET_PUBLIC_DOOR` | a socket that takes public links alone: `unix:/door/public.sock` |
| `BUDGET_APPS_DOOR` | one IP address and port, never `0.0.0.0`, that takes links for other apps alone, such as `192.0.2.10:8082`. With it set, `/drop` on your site takes public links only |
| `BUDGET_UPLOAD_URL` | where a public link points, such as `https://drop.example.test/budget`, lower case, no slash at the end |

For a public host of its own, make the socket's folder for budget and your proxy alone (101 is the group of the
official nginx image):

```
sudo install -d -o 65532 -g 101 -m 0710 /srv/budget-door
```

Mount it at `/door` in both containers, set the first and last settings, and let `drop.example.test`, with no
Access in front and with a rate limit, send its one path to the door's `/drop`:

```
location = /budget {
    client_max_body_size 3m;
    proxy_pass http://unix:/door/public.sock:/drop;
}
```

Set `BUDGET_APPS_DOOR` only when every app that sends over a link for another app can reach that address on a
network you share with it, and sends its `POST /drop` there.

## 3. Add the bank key

Give the Enable Banking private key to the app's user, 65532, and nobody else:

```
cp /path/to/your/key.pem deploy/bank-key.pem
chmod 0400 deploy/bank-key.pem
sudo chown 65532 deploy/bank-key.pem
```

## 4. Start it

In `deploy/docker-compose.example.yml`, set the image to `ghcr.io/rossetv/budget:latest`, or to one you built with
`docker build -t example/budget .`. Then:

```
docker compose -f deploy/docker-compose.example.yml up -d
docker compose -f deploy/docker-compose.example.yml logs budget
```

Point your proxy or tunnel at `127.0.0.1:8080`. The log has your setup code.

## 5. Set it up

![Setup on a phone: enter the code from the log, tick the accounts you spend from, pick the day to track from, and confirm the budget it found](setup.svg)

Open the site and enter the code. Whoever does becomes the admin. Five wrong codes lock it until a restart.

Everyone sees the accounts you tick. The others stay private to you.

Weather needs no key; it asks each person for their location, and Your profile switches it off. Open-Meteo's free service is for non-commercial use,
up to 10,000 calls a day. If your server's outgoing traffic goes through an allow list, add `api.open-meteo.com`
([what it gets](privacy.md#what-leaves-the-server)).

For share prices, paste a free [Alpha Vantage](https://www.alphavantage.co/support/#api-key) key in Settings. For
Claude, see [Claude](claude.md).
