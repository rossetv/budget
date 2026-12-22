# Limits

What budget does not do, or does only in part. The ones that matter most are in the [README](../README.md#limits).

## Banks

- Only Revolut in Ireland, with a euro account, has been tried with a real bank.
- The rules for top-ups, direct debits, times of day and original currencies were worked out from Revolut's data; another bank may be recognised less.
- Only about 90 days of history are read at first; older history builds up from then on.
- At some banks a second approval with the same login ends the first.
- A bank that gives no references: entries are told apart by content, so one the bank later changes can count twice or go missing for a while.
- The bank sets the pace. Background reads happen at most four times a day for each bank; the page also reads when opened with figures older than 15 minutes, and on refresh. Claude's refresh_from_bank asks too, as nobody at the bank, so it uses one of those four reads. A bank that refuses is left alone until the time it names (else about 6 hours).

## Accounts and currencies

- Personal accounts only; not for credit cards or overdrafts.
- One currency: accounts from several banks count together, but only in one currency. Each person can also see amounts in EUR, USD, GBP or KZT, and no other; Settings, where budgets are typed, stays in the account's currency.
- A translated purchase is worked out from the account's amount, not from the receipt's, so it can differ a little from it.
- An account in several currencies at once cannot be chosen.
- An account unticked for longer than the bank's history keeps a gap.
- A foreign payment's currency is named by matching the bank's rate to the National Bank's rates, and its original amount is worked out from the euro taken. Where several amounts fit, the roundest is shown with a tilde (~₸1,900) as not exact.
- Currencies whose rates sit too close are never named: the UAE dirham, Qatari riyal and Saudi riyal; the yuan and Danish krone; the ringgit and złoty.
- Currencies the National Bank does not publish are never named: Albanian lek, Bosnian mark, Icelandic króna, Moroccan dirham, New Zealand dollar, Philippine peso.
- Payments older than about 400 days show no original.
- On a fresh install nothing is named until the National Bank's history is filled in, about 7 minutes.
- Dollar and pound payments mostly come out exact; a few show only the currency.
- A refund is worked out the same way but, as the bank may round it either way, more often shows a rounded amount with the tilde or only the currency.
- Approximate amounts may not add up to a day's total.

## Exchange rates

- Rates come from the National Bank of Kazakhstan once a day, whatever currency people see. The source is sent only a date. Its terms of use were not checked: whoever runs the app should read them.
- A period has one rate: today's for the current one, its last day's for a finished one. A translated total can differ from the sum of its rows by the last digit, and by a few units over many rows.
- Rates go back about 400 days, so an older period may have none. With no rate, amounts stay in the account's currency and the page says why.
- When the source does not answer, the last rate known is used, with its day shown once it is more than three days old.

## Purchases and transfers

- The direct-debit rule is a pattern, not something the bank documents.
- The time of day comes from the start of the bank's entry reference, which is undocumented. Where it does not fit the booking date, only the day shows.
- Entries with no way of paying (bank fees, purchases made inside Revolut) show nothing at the right of their details.
- Categories come only from the household's picks. The bank's merchant category code is stored and decides nothing, so a purchase stays uncategorised until someone chooses; a merchant remembers the last category picked for it and gives it to its new purchases. A renamed merchant and its default go by the shop name the app shows, ignoring case and spacing, so two names that differ in other ways are two merchants. Removing a category leaves its purchases uncategorised.
- A transfer between counted accounts can skew the balance until both banks show it.
- A transfer to your own account at another bank shows as spending until the other side arrives. A transfer to someone with your own name is spending too, so a card repayment counts as one, in past periods as well.
- Topping up with another account's card counts as spending.
- Two unrelated payments of the same amount a few days apart can be taken for an own transfer.
- With a booked balance, Extra is too high until pending purchases book.

## Every transaction

- Declined, rejected or cancelled payments show only if the bank reports them, and only for as long as it does. Many banks never report a declined card payment, and a pending payment the bank drops leaves the list.
- A pending payment that books looking quite different, next to an identical pending one, or more than two weeks after the bank dropped it may not be known as the same, and its exclude switch returns to its default. A switch set on a pending payment that never books is lost. Categories, notes and receipts behave the same.
- A name belongs to one category across both lists, so a household that already has a spending category named like a new income one gets that income category under a slightly different name.
- A transaction the app excluded stays excluded after it gets a category, until its switch is turned off.

## Regular payments, limits, trends, search and rules

- Only payments out that repeat weekly (same weekday) or monthly (same day) at least three times are found; fortnightly, quarterly and yearly ones are not. A payment is found from the whole history, but a member sees no date or amount before their look-back.
- A payment that misses its usual day by more than the allowance is flagged as stopped and no longer counts as still to come. Leaving one out is shared by the household and lasts until someone brings it back.
- Free to spend is what is left of the period less the regular payments still to come, so a payment the app has not found is not in it.
- A category limit is a week (the budget period) or a calendar month, in the account's currency. Income categories have none.
- A limit shows no forecast in its first days: the first day of a week, the first two days of a month, counted from when tracking starts or a member's look-back.
- A category with no limit shows what was spent in it this calendar month, within a member's look-back.
- Trends show the last 8 weeks or 6 months. The current one is not over yet, so its total is so far.
- Search covers every transaction a person may see, with text of at most 200 characters; a member's look-back still applies.
- A category rule matches text in the purchase's name and an amount band, tried in order, first match wins. It never overrides a category a person picked.
- Alerts need a browser that supports web push; an iPhone only from the Home Screen. A device the push service no longer knows is forgotten. Each kind is sent at most once a day for the same thing, and a lost `push.json` stops them until each person next opens the app, which subscribes the device again with its remembered kinds if notification permission is still granted.

## Budgets and periods

- Automatic matching needs the same transfer three times, so a monthly budget is found after about 3 months. Until then set it by hand. A top-up shifted by more than a weekend or holiday would explain may not be matched, and its period then shows no budget.
- A budget holds from its first day until the day before the next one's. The period in which a new budget begins ends the day before and keeps its whole budget, as does one cut short by the tracking start. The only budget cannot be removed.
- Whenever a budget is changed, the finished periods of an automatic budget are kept as they were shown. An amount whose transfer is lost stays. The later periods of the last automatic budget can still change if its transfers do.
- If the bank that held the transfers is disconnected, setting a budget by hand over finished periods replaces their amounts for good, and removing it again does not bring them back (the preview says how many periods change). With the bank still connected they do come back.
- In past weeks whose budget was already fixed, the Budget allowance badge goes on the payment the app picks today, which rarely is not the one that set that week's budget.
- A top-up counts only up to 2 days off its usual day for a weekly budget, 4 for a monthly one. Later, or on a new day, the budget is called late and none of it counts until the new day has come often enough to be matched.
- If the top-up is missing and another transfer from the same pocket arrives, it is taken for a changed top-up.
- A top-up moved for good by a day or two is read as a late one until the new day has occurred more often than the old; then the periods of the automatic budget in use are re-dated (amounts unchanged).
- While a top-up arrives late, a smaller transfer from the same account that arrived on the due day is shown as that period's budget until the usual one arrives (up to two days).

## Tracking start and cards

- The tracking start only hides. The bank is still read in full and nothing is deleted; moving the start earlier, or removing it, brings the purchases back.
- Cards used only before the tracking start are not listed. One ticked earlier still belongs to its person, and saving the list does not untick it.
- On the admin's own page a card can be unticked only when there is exactly one member; with more, untick it on that member's page.

## The app, sign-in and Claude

- English only.
- Checked at phone sizes in a browser only, not on a real phone.
- Claude's sign-in was proved on a test server only.
- A well-formed but wrong audience tag shows only when a sign-in is refused; the log then says so.

## Publishing

- The pre-push check runs on the developer's machine and can be skipped; the publish check stops the image, not the code upload.
- The Sigstore log names the repository and that an image was published, even while the repository is private.
- The owner's GitHub and Docker Hub account name stays visible in the repository address, the image name, the signature and the commits.
