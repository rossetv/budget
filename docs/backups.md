# Backups

budget copies its database into `/data/backups` every day and keeps the newest 14. Keep a copy of that
folder somewhere private: it holds every purchase.

Receipts are inside the database, so each copy holds them all. 10 receipts of 3 MiB are 30 MiB on
one purchase, and about 450 MiB with the 14 daily copies.

| In `/data` | Holds | In the daily copy | If you lose it |
|---|---|---|---|
| `budget.db` | everything you see | yes | restore a copy |
| `session.json` | the bank connections | no | approve each bank again |
| `push.json` | the key alerts are signed with | no | alerts return when each person opens the app |
| `price-key.json` | the share price key | no | paste it in Settings again |

## Restore a copy

1. Stop the app.
2. Delete `budget.db-journal` if it is there. It would be replayed over your copy.
3. Put the copy in the place of `budget.db`, then `sudo chown 65532 budget.db`. Leave `session.json` as it is.
4. Start the app.

## Go back a version

An older image refuses a newer database. Before an update changes the database, such as the one that lets a purchase
hold several receipts, the app saves the old one as `backups/budget-version-N.db`. The only way back is to restore
that copy and start the older image; what was added since is not in it. Once there are 14 daily copies, such a copy
older than all of them is removed, unless it is the newest one.

## Replace a lost admin address

```
docker compose -f deploy/docker-compose.example.yml exec budget /budget admin alex@example.test
```
