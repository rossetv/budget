package web

// The two public pages, which Enable Banking links to. They hold nothing about any household, as every
// installation serves the same words.

//nolint:misspell // CSS spells it so.
const legalStyle = `body{margin:0 auto;max-width:40rem;padding:2rem 1.25rem 3rem;font:1rem/1.55 system-ui,-apple-system,"Segoe UI",sans-serif;color:#1b1f2a;background:#fff}` +
	`h1{font-size:1.6rem;line-height:1.2;margin:0 0 1rem}h2{font-size:1.1rem;margin:1.75rem 0 .4rem}p,ul{margin:0 0 .8rem}li{margin:.2rem 0}` +
	`@media (prefers-color-scheme:dark){body{color:#e6e8ef;background:#11141b}}`

const legalHead = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<style>` + legalStyle + `</style>
`

const privacyPage = legalHead + `<title>Privacy</title>
</head>
<body>
<h1>Privacy</h1>
<p>This budget app is run by a household for itself, on its own server. It shows the household the balance
of the bank accounts it chose and what it has spent from them.</p>

<h2>What it reads</h2>
<p>With the approval of the account holder at their bank, the app reads accounts through Enable Banking:
their balances and their transactions, with each one's date, amount, the other side's name and account
number, and the bank's own text. It can only read. It cannot move money or start a payment.</p>

<h2>What it keeps</h2>
<ul>
<li>A copy of the transactions of the accounts the household chose, so that history older than the bank
gives is not lost.</li>
<li>Of other approved accounts, only what tells a transfer between the household's own accounts from
spending: the date, the amount and its direction, the bank's reference, and a fingerprint of the other
side's account number. No shop, name or text.</li>
<li>The name, Google address and picture of each person the admin let in, and which card belongs to
whom.</li>
</ul>
<p>All of it stays on the household's server, with a copy made each day and kept for two weeks. Nothing is
sold or passed on, and there is no advertising or tracking.</p>

<h2>Who sees what</h2>
<p>Only the people the household's admin added, each signing in with their own Google account. Each sees
the balance and the spending as far back as the admin allows. Only the admin sees the settings and can
connect a bank. The two companies the app works through see what they need: Enable Banking, to reach the
bank, and Cloudflare, to sign people in.</p>

<h2>Removing data</h2>
<p>When the admin disconnects a bank, the app deletes everything it read from that bank's accounts. The
daily copies holding it are gone within two weeks. When the admin removes a person, their name, address and
picture are deleted. Access can also be withdrawn at the bank at any time, after which the app reads
nothing more. To have something removed, ask the household's admin.</p>
</body>
</html>
`

const termsPage = legalHead + `<title>Terms</title>
</head>
<body>
<h1>Terms</h1>
<p>This budget app is run by a household for itself, on its own server, and only the people its admin adds
can use it. There is no charge.</p>

<h2>Read only</h2>
<p>The app reads bank accounts through Enable Banking, with the account holder's approval at their bank.
It cannot move money or start a payment. An approval lasts until the bank ends it, the account holder
withdraws it at the bank, or the admin disconnects the bank in the app.</p>

<h2>The figures</h2>
<p>The figures come from the bank and can be late or incomplete; the page says how old they are. The
bank's own statements are the record that counts. The app is offered as it is, without any promise that it
is right or always there.</p>

<h2>Signing in</h2>
<p>Each person signs in with their own Google account and keeps it to themselves. The admin decides who may
use the app and how far back each person sees, and can end anyone's use at any time.</p>

<p>How the app treats what it reads is on the <a href="/privacy">privacy page</a>.</p>
</body>
</html>
`
