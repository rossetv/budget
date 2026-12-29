# Claude

![Three chats with Claude: it answers how the week is going, it changes a category and says what it was before, and it asks before deleting; it never moves money, shows others' private data or changes who sees what](claude.svg)

Claude sees what you see in the app, and no more. Ask for your net worth and it gives the app's figure, with what
you have and what you owe. What it reads goes to your own Claude account, so
[Anthropic holds it](privacy.md), not this server.

## Connect it

1. The admin, once: in Cloudflare Zero Trust, open the `/mcp` application, Edit, Advanced settings, and switch on
   **Managed OAuth**. The grant's session duration there sets how long Claude stays signed in.
2. Each person: copy **Address for Claude** from Your profile, add it as a connector in Claude and sign in. It is
   your site's address with `/mcp` at the end.

## Good to know

- Categories, shop names and goals are shared, so a change reaches everyone.
- A price left out of a share purchase or sale is filled with that day's close, or the last one before it; for
  shares whose price you type, with that price, if typed by that day. The answer says so. With no price known by
  then, Claude needs one from you.
- It can rename your own accounts and pick their icons, and name cards for the admin.
- It can add receipts to a purchase, look at each one and remove one. A purchase holds up to 10, and adding never
  replaces one. It gets a receipt's contents only when it asks for that one. A PDF over 1 MiB is not shown to it.
- It sends each receipt over its own one-time link, which [your server must let in](install.md#1-make-the-three-doors).
  To send a file from its sandbox, add your site's host (with `BUDGET_UPLOAD_URL` set, that address's host) in Claude
  under Settings, Capabilities, Additional allowed domains.
- With [another app listed](install.md#2-fill-in-the-settings), it can copy a receipt there, over a one-time link that
  app gave it. The file goes from app to app, not through Claude. You may set this to "always allow" where every app
  listed is your own, with one limit to know: the app a link leads to checks it, but not whose account there made it.
- Each change is answered with what was there before. The app keeps no history of changes, except of the money
  put into and taken out of goals, and by whom.
- Asking for fresh figures uses one of the four reads a day most banks allow. Opening the page does not.

## Cut someone off

| Do this | They lose Claude |
|---|---|
| remove them in the app | at their next question |
| remove them from the Cloudflare policy | in about 15 minutes |
| revoke them in Cloudflare | at once |
