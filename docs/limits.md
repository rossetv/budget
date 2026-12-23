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

- Personal accounts only; not for credit cards or overdrafts in the shared budget.
- One currency: accounts from several banks count together, but only in one currency, and at least one counts while there is a budget. Each person can also see amounts in EUR, USD, GBP or KZT, and no other; Settings, where budgets are typed, stays in the account's currency.
- A translated purchase is worked out from the account's amount, not from the receipt's, so it can differ a little from it.
- An account in several currencies at once cannot count, and is shown without a balance.
- An account that went unread for longer than the bank's history keeps a gap.
- An account the bank no longer gives since a renewal is named beside the total in Accounts and is not in it.
- A comma or point before exactly three digits can be read two ways. In an amount of two decimals a comma parts thousands, so 1,250 is 1250 in every browser. In a price, a number of shares or an amount in a currency of three decimals it goes by the browser's own decimal mark, so in an English browser 138,455 is 138455.
- A card or a loan is left out of the total only if the bank marks it as one; otherwise its balance is in it.
- Accounts that do not count are read along with the shared ones, with at most 45 seconds for them while somebody waits; one slower than that gets its first full read from the next scheduled read.
- At a bank that refused more reads today, an account that starts to count waits like the others.
- The bank connection's free terms cover the accounts of the person who registered for it: a member's own accounts need that person's agreement with the provider, which the app cannot check.
- A foreign payment's currency is named by matching the bank's rate to the National Bank's rates, and its original amount is worked out from the euro taken. Where several amounts fit, the roundest is shown with a tilde (~₸1,900) as not exact.
- Currencies whose rates sit too close are never named: the UAE dirham, Qatari riyal and Saudi riyal; the yuan and Danish krone; the ringgit and złoty.
- Currencies the National Bank does not publish are never named: Albanian lek, Bosnian mark, Icelandic króna, Moroccan dirham, New Zealand dollar, Philippine peso.
- Payments older than about 400 days show no original.
- On a fresh install nothing is named until the National Bank's history is filled in, about 7 minutes.
- Dollar and pound payments mostly come out exact; a few show only the currency.
- A refund is worked out the same way but, as the bank may round it either way, more often shows a rounded amount with the tilde or only the currency.
- Approximate amounts may not add up to a day's total.

## Who sees what

- Whoever runs the server can read its database, whatever the app shows.
- A transfer between the shared budget and a linked private account shows to everyone as money moved between own accounts, and is left out of spending, even where the statement names nobody: others may infer that such an account is linked, though not which, where or what is in it.
- A payment from the shared budget into somebody's private account shows the bank's own text, not the payee's name, as for any linked account that does not count.
- Money moved between two accounts the reader may see is no spending, on an account's page or in Search. Money moved out of a private account into one they may not see stays as the statement has it, and counts in a search's total like any payment.
- The admin sees in Settings the name and the owner of every linked account, never its balance or transactions.
- Categories are one list for the household: one added while sorting a private account is seen by everyone.
- On a transaction of an account that does not count, a category from a shop's default or a category rule is not saved: changing or deleting either changes it on past ones too. One a person picked stays, and the shared budget's purchases keep theirs.
- What was matched while an account counted stays so after it stops: past weeks keep their figures.
- An account made to count brings the past the app has of it into the shared budget, within the tracking start.
- An admin who disconnects a bank and links it again owns its accounts again.
- The admin sets which address each person signs in with, so an admin who puts one of their own in place of a member's opens what that member keeps private.
- In search, a result in a currency with no rate is shown in its own currency and left out of the total and of the least-amount filter.

## Share prices

- The free price source finds a holding by its ticker, not by its ISIN or a phrase. It allows about 25 lookups a day for the whole household: 15 price different tickers in the daily round and 10 are only for people searching and picking. With more than 15 different tickers, some are priced on a later day.
- A new holding takes the price you were shown in the last day. Without one (the app restarted since, say) its first price comes from the daily round's 15, so with more than 15 different tickers in the household it can show none for up to two days.
- A looked-up holding whose price is missing or old can be switched to a typed price on its page.
- A price is the last market close, not live. With 14 or 15 tickers one price may come a day late, once, after a late round.
- Someone told that the searches are used up can guess that another person looked something up; someone who adds many holdings on one day may guess from a price that comes late that others hold some too.
- After the source refused a new holding's first look, everybody's new holdings wait for the next one.
- A key saved after the day's round is first tried by the next one (06:00 UTC).
- London prices come in pence and are turned into pounds. A listing that changes its currency is noticed only when it is looked up by its ticker again.
- Whether the price source always refuses a mistyped key was not tested.

## Plan

- A payment is recognised by its account, day, amount and the bank's words: a line that varies and whose name is not in those words may be missed, or matched to the wrong payment, and is then put right by hand: the person says which payment it was, and the app knows it the next month.
- A line whose account you can no longer see keeps it, but the bank no longer ticks it off and its times are never shown as late: tick them by hand.
- Payments made from a bank's pocket may not come through the bank connection; a line for one is then ticked off by hand.
- The list of what repeats holds only the same amount, weekly or monthly, three times: a salary or bill that varies is added by hand.
- Those a plan is shared with see when and with how much each line was paid, also from an account of its maker's that they may not see, which is not named. A payment from a third person's account that they may not see is not known to them: the line shows only what was planned. A payment from before what they can see (their look-back, or the tracking start on a shared account) shows to them as "Can't tell" and counts as still to pay. Someone who sees the paying account can guess, from a fitting payment that was not taken, that the maker has the payee as an account in the app.
- A plan holds at most 200 lines a person; adding very many at once (about 200 full ones) is refused as too large a request: add them in parts.

## Exchange rates

- Rates come from the National Bank of Kazakhstan once a day, whatever currency people see. The source is sent only a date. Its terms of use were not checked: whoever runs the app should read them.
- A period has one rate: today's for the current one, its last day's for a finished one. A translated total can differ from the sum of its rows by the last digit, and by a few units over many rows.
- Rates go back about 400 days, so an older period may have none. With no rate, amounts stay in the account's currency and the page says why; in Accounts, an account or a thing with no rate is left out of the total.
- When the source does not answer, the last rate known is used, with its day shown once it is more than three days old.

## Purchases and transfers

- The direct-debit rule is a pattern, not something the bank documents.
- The time of day comes from the start of the bank's entry reference, which is undocumented. Where it does not fit the booking date, only the day shows.
- Entries with no way of paying (bank fees, purchases made inside Revolut) show nothing at the right of their details.
- Categories come only from the household's picks. The bank's merchant category code is stored and decides nothing, so a purchase stays uncategorised until someone chooses; a merchant remembers the last category picked for it and gives it to its new purchases. A renamed merchant and its default go by the shop name the app shows, ignoring case and spacing, so two names that differ in other ways are two merchants. Removing a category leaves its purchases uncategorised.
- A transfer between counted accounts can skew the balance until both banks show it.
- A transfer to your own account at another bank shows as spending until the other side arrives. A transfer to someone with your own name is spending too, so a card repayment counts as one, in past periods as well.
- Topping up with another account's card counts as spending.
- Two unrelated payments of the same amount a few days apart can be taken for an own transfer, in the budget as on an account's page and in Search.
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
- Search covers every transaction a person may see, with text of at most 200 characters; a member's look-back still applies, but not to their own accounts.
- A category rule matches text in the purchase's name and an amount band, tried in order, first match wins. It never overrides a category a person picked.
- Alerts need a browser that supports web push; an iPhone only from the Home Screen. A device the push service no longer knows is forgotten. Each kind is sent at most once a day for the same thing, and a lost `push.json` stops them until each person next opens the app, which subscribes the device again with its remembered kinds if notification permission is still granted.

## Goals

- Saved money is only a mark. Move it to an account that does not count and the balance falls while the goal still marks it, so it is taken off twice until you take it out of the goal.
- Until a goal is marked bought with its purchase, the purchase counts as spending like any other.
- A pending purchase picked for a bought goal may have to be picked again if the bank books it looking quite different.
- The purchase of a bought goal can be changed only by someone who sees it in the budget: not by a member whose look-back ends after it, nor by anyone while its account does not count.
- Goals' amounts can add up to more than the budget when a goal that had little left to save needs more again, as after money is taken out. No period takes more than its budget: goals added later get less.
- A finish date assumes saving goes on at the same amount.
- A price is at most 10,000,000,000.00, and no goal can be added while no account counts.
- In a currency other than the budget's, each figure is rounded on its own, so sums can differ by the last digit, and a price typed in it can come back a digit off as the rate moves.
- If the budget moves to accounts in another currency, goals in the old one stay but count in no figure, save nothing and take no money until it moves back. They can be removed.
- A period starts for goals by the admin's time zone: someone in another zone can see its saving some hours early or late, and for a few hours around a period change the Goals page's Extra goes by the admin's day.
- With a budget matched to a transfer, saving waits until the transfer shows in the app, and the most that can be saved and "Next week's budget" rest on the last transfer's amount.
- When a budget change re-cuts days already saved for, what was saved stands, and the period that now holds those days saves nothing more.
- A member whose look-back is the current period only is offered no leftover.
- The leftover offered counts the purchases known when it is tapped.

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

- The tracking start only hides, and not from an account's own owner in Accounts and search. The bank is still read in full and nothing is deleted; moving the start earlier, or removing it, brings the purchases back.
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
