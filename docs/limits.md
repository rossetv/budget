# Limits

What budget does not do, or does only in part. The five that matter most are in the [README](../README.md#limits).

## Banks

- Only Revolut in Ireland, with a euro account, has been tried with a real bank.
- The rules for top-ups, direct debits, times of day and original currencies were worked out from Revolut's data; another bank may be recognised less.
- Only about 90 days of history are read at first; older history builds up from then on.
- At some banks a second approval with the same login ends the first.
- A bank that gives no references: entries are told apart by content, so one the bank later changes can count twice or go missing for a while.
- The bank sets the pace. Background reads happen at most four times a day for each bank; the page also reads when opened with figures older than 15 minutes, and on refresh. A bank that refuses is left alone until the time it names (else about 6 hours).

## Accounts and currencies

- Personal accounts only; not for credit cards or overdrafts.
- One currency: accounts from several banks count together, but only in one currency.
- An account in several currencies at once cannot be chosen.
- An account unticked for longer than the bank's history keeps a gap.
- Some currencies are never named, because their rates sit too close to another's; the rest are named only when exactly one currency fits. A rare currency can be named as a common one.
- The packed rates stop naming original currencies 6 months after their date. Run `make rates` and release a new image to renew.

## Purchases and transfers

- The direct-debit rule is a pattern, not something the bank documents.
- The time of day comes from the start of the bank's entry reference, which is undocumented. Where it does not fit the booking date, only the day shows.
- Entries with no way of paying (bank fees, purchases made inside Revolut) show nothing at the right of their details.
- A transfer between counted accounts can skew the balance until both banks show it.
- A transfer to your own account at another bank shows as spending until the other side arrives.
- Topping up with another account's card counts as spending.
- Two unrelated payments of the same amount a few days apart can be taken for an own transfer.
- With a booked balance, Extra is too high until pending purchases book.

## Budgets and periods

- Automatic matching needs the same transfer three times, so a monthly budget is found after about 3 months. Until then set it by hand. A top-up shifted by more than a weekend or holiday would explain may not be matched, and its period then shows no budget.
- Changing a budget's length or first day cuts the last earlier period short. Changing back does not restore the periods the first change replaced.
- If the top-up is missing and another transfer from the same pocket arrives, it is taken for a changed top-up.
- A top-up moved for good by a day or two is read as a late one until the new day has occurred more often than the old; then earlier periods are re-dated (amounts unchanged).
- While a top-up arrives late, a smaller transfer from the same account that arrived on the due day is shown as that period's budget until the usual one arrives (up to two days).

## The app, sign-in and Claude

- English only.
- Checked at phone sizes in a browser only, not on a real phone.
- Claude's sign-in was proved on a test server only.
- A well-formed but wrong audience tag shows only when a sign-in is refused; the log then says so.

## Publishing

- The pre-push check runs on the developer's machine and can be skipped; the publish check stops the image, not the code upload.
- The Sigstore log names the repository and that an image was published, even while the repository is private.
- The owner's GitHub and Docker Hub account name stays visible in the repository address, the image name, the signature and the commits.
