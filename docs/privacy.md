# Privacy

![Who sees what: everyone sees the shared budget; Alex's savings, shared with Sam, are seen by Alex and Sam; Sam's own account is seen by Sam, and the admin sees only its name; Sam's plan, shares and cash are seen by Sam; whoever runs the server can read everything; only if you allow your location, a rounded place goes to Open-Meteo](privacy.svg)

A name or icon given to an account is seen only by those who see the account. The admin can give an account of
their own to a member, and only that member can give it back; its name, icon, categories, notes and receipts go with it each way. Everyone
sees every goal. The name of a removed person stays in the history of goals. The admin can also limit how far back
each member sees.

| Someone you share a holding of shares with | |
|---|---|
| sees | its name, units and worth, the price chart with the days its price moved more than 40%, and the price's own growth by year and month |
| never sees | purchases, sales, what you paid, fees, what you made, your growth, or that some units have no date |

The app never shows who else holds the same fund. How soon a new holding's history comes does depend on how many
holdings and different funds the household has, never on which. With about 14 different funds or more in the
household, a new holding of one already held can get its price a day sooner, which hints that somebody holds it,
never who.

A receipt is stored with its name, when it was added, who added it and whether it came through Claude. Whoever sees
the purchase sees its name, the day, and who added it, or Claude in their place. A PDF added in the app is named
after its file.

A receipt you add in the app is kept on your device, with the shop's name, until the app has stored it, and the app
shows it and sends it only as yours. It leaves the device once stored, when you discard it, share it or download it from the app, or
where it is refused as soon as you pick it. One that has waited and then cannot be added, as where its purchase is full,
not found or no longer yours to see, is offered to you to save, and so is one still failing after 14 days. On a shared
device, another person's is deleted when someone else has the app open after 14 days.

A note refused because your sign-in had run out, once you press Try again, is held in the browser's tab while you sign in,
then sent as yours and removed from there.

A note or receipt that found no booked purchase stays in the database and in its daily copies, where the app neither
shows it nor lets you remove it.

For the piggy, your device keeps a line for each of this period's purchases (an id, the day, whether it is pending
and whether it is a purchase, refund or top-up), the reactions already played or waiting, how each category stood and
the pile lying there (its kind, how high and its week). Shops and amounts are not kept in readable form: each is a
short scrambled mark, though the key is kept beside it, so someone who can read the device's storage could find a shop's
name or an amount by trying values. The piggy's size, whether it is a skeleton and that pile are kept in the clear. All
of it is started afresh when another person opens the app there, when the currency or the length of the period changes,
or on the first opening after 5 weeks away. While weather is on, the device also keeps your place rounded to about
10 km. That belongs to the device, not to a person, and stays until weather is switched off, or the app finds location
blocked for it. Resetting the permission, so that the browser would ask again, does not by itself remove it: the last
place stays in use and weather is still asked for it. Switching weather off removes it, and the device keeps only that
it is off. Refusing the location when Budget asks does the same. Where the browser had already blocked it, weather
starts once it is allowed.

Claude makes two kinds of receipt link:

| Link | Made for | Takes | Sending must start within |
|---|---|---|---|
| public | a file in Claude's sandbox | that exact file (its size and SHA-256), once | 5 minutes |
| for another app | a file that app holds, such as a mail attachment | one receipt, whatever the file; the same one again is answered "already there" | 15 minutes |

Whoever holds one learns the purchase's id, how many receipts it holds, and the id, name and kind of the one that
holds their file, and nothing else.

With `BUDGET_HANDOVER` set ([Install](install.md#2-fill-in-the-settings)), a receipt can leave budget for the apps on
that list. Claude copies it there on your word, over a one-time link the other app gave out, and budget does this for
nobody else: there is no button or address for it. It sends the file, its name and when it was added, of a purchase
you can see, and budget asks no question of its own. What the other app does with it is that app's business.

## What leaves the server

| To | What it gets | When |
|---|---|---|
| `api.enablebanking.com` | requests to read your accounts | through the day, and when you open the app |
| your Cloudflare Access host | a request for its public keys | to check sign-ins |
| `nationalbank.kz` | a date | daily, for exchange rates |
| `api.open-meteo.com` | a place rounded to about 10 km, from your server's address | only with weather on and your location allowed |
| `www.alphavantage.co` | your key, tickers and ticker searches; never how many you hold, what you paid or who holds them | only with a price key |
| your phone's push service | an encrypted alert, its time and size, a label that repeats for the same alert, and your site's address | only with alerts on |
| an app in `BUDGET_HANDOVER` | a receipt's file, its name and when it was added | only when you ask Claude to copy it there |
| Anthropic | whatever Claude reads for you: purchases, IBANs, balances, account and card names, your plan, your share purchases and sales, goals | only if you connect Claude |

Weather is asked for by your server, so [Open-Meteo](https://open-meteo.com) sees the server's address, as every
service above does, and by its terms may keep the rounded place in its logs for up to 90 days. budget never sends your
location off the device unrounded, though to find it your browser may ask its maker's own location service. The device
asks for it as the app opens, until you refuse or switch weather off, and when you switch it on. With a place kept, it
asks again only where the browser needs no question. The server does not store the place or log it: it keeps a scrambled
fingerprint of each person's last place in memory until they send another or it restarts, and the weather for it for 15
minutes. For a daily cap on new places, it also keeps in memory when each person asked about one, with no place in it.

Outgoing calls honour `HTTPS_PROXY`, except a copy to another app, which never goes through a proxy. If yours has an allow list, the push hosts are `*.push.apple.com`,
`fcm.googleapis.com`, `updates.push.services.mozilla.com` and `*.notify.windows.com`.

The terms of use of `nationalbank.kz` were not checked. Read them before you run the app.
