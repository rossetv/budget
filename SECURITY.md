# Security

**Report a vulnerability [privately on GitHub](https://github.com/rossetv/budget/security/advisories/new)**, never in
a public issue or pull request. Say what it allows, how to reproduce it and which image (`sha-<commit>`) you ran.

We aim to answer within five working days and to agree a date for disclosure with you. Only the latest image,
`ghcr.io/rossetv/budget:latest`, gets fixes.

| In scope | Out of scope |
|---|---|
| sign-in and Cloudflare Access token checks | running it without Access or a proxy in front |
| the bank key, bank requests and stored sessions | a key file that other users can read |
| what Claude may see and change over `/mcp` | flaws in Enable Banking, Cloudflare or another service |
| one person seeing what another keeps private | |
| a receipt link that opens anything but its own purchase, takes more than it was made for, or has its code logged | |
| a copy to another app that sends a file to an address off the list, or logs a link's code | |
| secrets in logs or errors, the database and its copies | |

## Known, and by design

- Whoever runs the server can read the whole database.
- Claude is told to treat bank text as data and to ask before deleting. A shop's name could still try to steer it, so
  connect it only for people you trust to change shared data.
- A receipt link needs no sign-in: whoever holds it can add one file to its purchase. A public one takes only the
  file it was made for, within 5 minutes; one for another app takes any receipt, within 15. What they learn is in
  [Privacy](docs/privacy.md).
- What Claude reads goes to that person's Claude account. See [Privacy](docs/privacy.md).
