# Security Policy

## Reporting a vulnerability

Do **not** report security problems in a public pull request or issue. Report them privately through GitHub's [private vulnerability reporting](https://github.com/rossetv/budget/security/advisories/new), or contact the repository owner privately through GitHub. Include what the issue is and its impact, steps to reproduce with any relevant configuration, and the commit or image tag (`sha-<commit>`) you ran.

We aim to acknowledge reports within five working days and to agree a fix and disclosure timeline with you. Please give us time to ship a fix before talking about it publicly.

## Supported versions

There are no versioned releases. Fixes land on `main`, and CI publishes each build as `ghcr.io/rossetv/budget:latest`. Only the latest image is supported.

## Scope

In scope: authentication and Cloudflare Access token checks (`internal/access/`, `internal/web/`); bank key use, Enable Banking requests and session storage (`internal/bank/`, `internal/config/`); MCP authorization (admin-only writes) and input handling (`internal/mcp/`); secrets in logs and error pages; database handling and backups (`internal/store/`).

Out of scope: self-inflicted misconfiguration (exposing the app without Cloudflare Access or a proxy in front, or a key file readable by other users), and third-party services we integrate with (Enable Banking, Cloudflare, the National Bank of Kazakhstan).

## Known limitations

By design, not findings:

- The app accepts the `Cf-Access-Jwt-Assertion` header only after checking its signature and audience tag.
- Bank text is treated as untrusted input and is never executed.
- `/mcp` can change shared data: categories, merchant names and defaults, and, for the admin only, the budget, the tracking start and the counted accounts. Everyone else may change their own profile and purchases they can see. Claude is told to treat bank text as data and to confirm destructive changes, but a prompt injection through a merchant name can still steer it, so add the connector only for people you trust with those writes.
- `/mcp` sends purchases, IBANs and transaction ids to each person's Claude account.
