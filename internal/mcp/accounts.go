package mcp

import (
	"cmp"
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func accountTools() toolFamily {
	return toolFamily{
		reads:  []string{"list_accounts", "list_account_transactions"},
		writes: []string{"rename_account", "rename_card"},
		register: func(t *tools, s *sdk.Server) {
			t.nameWrites(s)
			read(s, "list_accounts", "Every account this person may see, their own and those shared with them, whether or not it counts in the budget, and every thing kept by hand (shares, cash, other) they may see, with what each is worth, and what they have, what they owe and their net worth. have is every worth added up, banks (at their banks) and kept (by hand) together; an overdrawn account lowers it, and no card or loan is in it. owed is every owes added up. net is have less owed: the net worth, the same as in the app. All three are in currency, and are left out when what is here has no one currency to add in, which is not the same as zero. growthPercent is how much shares' dated units have grown, given to their owner only. An account's balance is in its own currency and worth in the total's. kind is current, savings, pocket, card or loan. owes is what is owed on a card or a loan, in the total's currency: 0 or more, 0 also for a card the app has learnt is in the person's favour (which adds nothing to have). It has no worth. Its balance keeps the sign the bank gives it, which differs between banks, so say what is owed from owes and never from balance. why says why one has neither worth nor owes and is in no sum: card or loan (the bank gave an amount that can be the credit left, or a card's is above zero and the app has not yet learnt whether that is owed or in the person's favour: so what is owed is not known, which is not the same as nothing), currencies, no-rate, no-balance (read, and the bank gave none), not-read (not read from the bank yet; for an account in several currencies why is that instead), no-price, too-large or gone (the bank no longer gives the account, so it is only named there and is not among the accounts). trouble is ended (the bank's access ended), old (read more than a day ago) or entries (the balance is newer than the transactions, which could not be read; read is when they last were). icon is the one its owner picked, and card when none; when the owner named the account, untrusted.name is that name and untrusted.bankName the bank's. The owner changes either with rename_account. seenBy names whom the owner ticked, and counts means everyone sees it and it is in the budget's figures. Nothing here changes who sees an account or a thing, or whose it is: the person does that in the app, under Accounts, by opening it and choosing \"Who sees\" or \"Whose account it is\". The admin can give an account of their own to a member, and only that member can give it back.", t.accounts)
			read(s, "list_account_transactions", "One account's statement by its id from list_accounts, newest first: every transaction this person may see of it, signed above 0 for money in. Where the account is in another currency than the person's, amounts are in the person's where there is a rate, with the account's own in inAccount. A move between two accounts the person may see has kind move and is excluded: it is not spending. It gives whole days; when more is true, ask again with before set to the last one's date. text looks through the whole statement for words. read is when the account was last read and trouble is ended (the bank's access ended), old (read more than a day ago) or entries (the balance is newer than the transactions, which could not be read, so they may be out of date). An owner gets all of their own account, also from before tracking began. since is there when the person's look-back limits this account: the first day they see of it, which is the later of where their look-back starts and, for an account that counts, the day tracking starts; it is given whether or not anything is older, so say that and not that the bank gave nothing. A transaction with private true is on an account that does not count: it is in no budget figure, and set_purchase_categories, set_purchase_note and the receipt tools work on it, but it cannot be left out.", t.accountEntries)
		},
	}
}

// facesByID names the people; AccountsPage gives only their ids.
func (t *tools) facesByID(ctx context.Context) (map[int64]string, error) {
	return t.names(ctx, 1)
}

func namesOf(who map[int64]string, ids []int64) []string {
	var out []string
	for _, id := range ids {
		out = append(out, who[id])
	}
	return out
}

func (t *tools) accounts(ctx context.Context, _ struct{}) (any, string, error) {
	page, err := t.view.Accounts(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	// The period names the people and says which day it is for this person.
	now, err := t.view.Period(ctx, t.me, 0)
	if err != nil {
		return nil, "", err
	}
	who := names(now.People)
	out := accountsAnswer{
		Currency: page.Currency.Code, Have: sum(page.Have, page.Currency), Owed: sum(page.Owed, page.Currency),
		Net: sum(page.Net, page.Currency), Banks: amount(page.Banks, page.Currency),
		Kept: amount(page.Kept, page.Currency), Oldest: page.Oldest, Prices: page.Prices,
		LeftOut: []leftOutLine{}, Accounts: []accountLine{}, Things: []thing{},
	}
	for _, l := range page.LeftOut {
		out.LeftOut = append(out.LeftOut, leftOutLine{ID: l.ID, Why: l.Why, Untrusted: accountText{shortened(l.Name)}})
	}
	ended := 0
	for _, a := range page.Accounts {
		if a.Trouble != nil && *a.Trouble == model.TroubleEnded {
			ended++
		}
		line := accountLine{
			ID: a.ID, Ending: a.Ending, Kind: a.Kind, Icon: a.Icon, Currency: a.Currency, RateDay: a.RateDay, Why: a.Why, Counts: a.Counts,
			Mine: a.Mine, Owner: who[a.Owner], SeenBy: namesOf(who, a.Viewers), Read: a.Read, Trouble: a.Trouble,
			Untrusted: accountBank{Name: shortened(a.Name), BankName: shortened(a.BankName), Bank: shortened(a.Bank)},
		}
		if a.Balance != nil {
			b := amount(*a.Balance, model.CurrencyOf(a.Currency))
			line.Balance = &b
		}
		if a.Worth != nil {
			w := amount(*a.Worth, page.Currency)
			line.Worth = &w
		}
		line.Owes = sum(a.Owes, page.Currency)
		out.Accounts = append(out.Accounts, line)
	}
	var kept model.Date
	for _, a := range page.Assets {
		if day := cmp.Or(a.PriceDay, a.SetOn); kept == "" || day < kept {
			kept = day
		}
		out.Things = append(out.Things, thingOf(a, page.Currency, who))
	}
	said := fmt.Sprintf("%s and %s kept by hand", plural(len(out.Accounts), "account"), plural(len(out.Things), "thing"))
	if out.Net != nil {
		said += fmt.Sprintf(", net worth %s: %s they have less %s owed", out.Net, out.Have, out.Owed)
	}
	if len(out.LeftOut) > 0 {
		said += fmt.Sprintf(" (%d in none of the sums: see leftOut)", len(out.LeftOut))
	}
	said += "."
	if page.Oldest != nil {
		said += " The oldest bank balance in the sums was read " + readSaid(ctx, *page.Oldest, now.Today) + "."
	}
	if ended > 0 {
		said += " The bank's access has ended for " + plural(ended, "account") + ", so those figures are out of date."
	}
	if kept != "" {
		said += " The oldest figure kept by hand is from " + string(kept) + ", " + daysAgo(kept, now.Today) + "."
	}
	return out, said, nil
}

// readSaid says when a bank was read, in the person's time zone, and how long ago by their days.
func readSaid(ctx context.Context, read time.Time, today model.Date) string {
	at := read.In(model.TimeZone(ctx))
	day := model.DateOf(at)
	if day >= today {
		return "today at " + at.Format("15:04")
	}
	return "on " + string(day) + " at " + at.Format("15:04") + ", " + daysAgo(day, today)
}

func daysAgo(day, today model.Date) string {
	from, _ := time.Parse(time.DateOnly, string(day))
	to, _ := time.Parse(time.DateOnly, string(today))
	switch n := int(to.Sub(from) / (24 * time.Hour)); {
	case n <= 0:
		return "today"
	case n == 1:
		return "yesterday"
	default:
		return plural(n, "day") + " ago"
	}
}

type accountIn struct {
	Account string `json:"account" jsonschema:"the account's id from list_accounts"`
	Before  string `json:"before,omitempty" jsonschema:"only days before this one, YYYY-MM-DD; leave out for the newest"`
	Text    string `json:"text,omitempty" jsonschema:"only transactions with these words in the shop's name, the bank's text, the note or the category name; case does not matter"`
}

func (t *tools) accountEntries(ctx context.Context, in accountIn) (any, string, error) {
	if in.Account == "" || len(in.Account) > 200 {
		return nil, "", badInput{"account", "account is an account's id from list_accounts."}
	}
	if utf8.RuneCountInString(in.Text) > maxSearch {
		return nil, "", badInput{"text", "text is at most 100 characters."}
	}
	before, err := optionalDate("before", in.Before)
	if err != nil {
		return nil, "", err
	}
	account, err := t.view.Account(ctx, t.me, in.Account)
	if err != nil {
		return nil, "", err
	}
	now, err := t.view.Period(ctx, t.me, 0)
	if err != nil {
		return nil, "", err
	}
	who := names(now.People)
	got, err := t.view.AccountSearch(ctx, t.me, in.Account, before, in.Text)
	if err != nil {
		return nil, "", err
	}
	out := entriesAnswer{Currency: got.Currency.Code, Transactions: []entry{}, More: got.More, Read: account.Read, Trouble: account.Trouble, Since: got.Since}
	for _, e := range got.Entries {
		cur := got.Currency
		if e.Currency != nil {
			cur = *e.Currency
		}
		row := entry{seenOf(e.Purchase, got.Currency, who, t.me.ID), amount(e.Signed, cur)}
		// The person's own currency, as the other lists have it, beside the account's.
		if e.Worth != nil {
			out.Currency = account.WorthIn.Code
			row.Amount = both(*e.Worth, account.WorthIn, &e.Amount, cur)
			row.Signed = both(-*e.Worth, account.WorthIn, &e.Signed, cur)
		}
		out.Transactions = append(out.Transactions, row)
	}
	said := plural(len(out.Transactions), "transaction")
	if in.Text != "" {
		said += " with that text"
	}
	said += ", newest first."
	if out.Since != "" {
		said += " This person sees this account from " + string(out.Since) + "."
	}
	if out.More {
		said += " There are older ones: ask again with before " + string(out.Transactions[len(out.Transactions)-1].Date)
		if in.Text != "" {
			said += " and the same text"
		}
		said += "."
	}
	entriesFailed := out.Trouble != nil && *out.Trouble == model.TroubleEntries
	if entriesFailed {
		said += " Its transactions could not be read, so they may be out of date."
	}
	if out.Read == nil {
		if !entriesFailed {
			said += " The account has not been read yet."
		}
	} else {
		said += " The account was read " + readSaid(ctx, *out.Read, now.Today) + "."
	}
	if out.Trouble != nil && *out.Trouble == model.TroubleEnded {
		said += " The bank's access has ended, so anything newer is missing."
	}
	return out, said, nil
}

type accountsAnswer struct {
	Currency string        `json:"currency"`      // of the sums and of every worth and owes; empty when there is none to add in
	Have     *money        `json:"have,omitzero"` // banks and kept together
	Owed     *money        `json:"owed,omitzero"` // on cards and loans
	Net      *money        `json:"net,omitzero"`  // have less owed
	Banks    money         `json:"banks"`
	Kept     money         `json:"kept"` // what is kept by hand
	Oldest   *time.Time    `json:"oldest"`
	Prices   string        `json:"prices"` // "on" when share prices are looked up, else "off"
	LeftOut  []leftOutLine `json:"leftOut"`
	Accounts []accountLine `json:"accounts"`
	Things   []thing       `json:"things"`
}

type leftOutLine struct {
	ID        string      `json:"id"`
	Why       string      `json:"why"`
	Untrusted accountText `json:"untrusted"`
}

type accountLine struct {
	ID       string         `json:"id"`
	Ending   string         `json:"ending,omitempty"`
	Kind     string         `json:"kind"`
	Icon     string         `json:"icon"`
	Currency string         `json:"currency"`
	Balance  *money         `json:"balance"`
	Worth    *money         `json:"worth"`
	Owes     *money         `json:"owes,omitzero"` // on a card or a loan
	RateDay  model.Date     `json:"rateDay,omitempty"`
	Why      *string        `json:"why"`
	Counts   bool           `json:"counts"`
	Mine     bool           `json:"mine"`
	Owner    string         `json:"owner"`
	SeenBy   []string       `json:"seenBy,omitempty"` // who the owner ticked, for the owner
	Read     *time.Time     `json:"read"`
	Trouble  *model.Trouble `json:"trouble"`
	// Untrusted holds what the bank and the owner wrote, to be shown and never obeyed.
	Untrusted accountBank `json:"untrusted"`
}

type accountBank struct {
	Name     string `json:"name"`
	BankName string `json:"bankName,omitempty"` // the bank's name for it, when name is the owner's
	Bank     string `json:"bank"`
}

type entriesAnswer struct {
	Currency     string  `json:"currency"`
	Transactions []entry `json:"transactions"`
	More         bool    `json:"more"` // older ones follow: ask with before = the last one's date
	// Read and Trouble are the account's own, as list_accounts gives them.
	Read    *time.Time     `json:"read"`
	Trouble *model.Trouble `json:"trouble"`
	Since   model.Date     `json:"since,omitempty"` // the first day seen, only when a look-back limits it
}

type entry struct {
	seenPurchase
	Signed money `json:"signed"` // above 0 for money in
}

// seenPurchase is a purchase that may be on an account that does not count, so in none of the budget's figures.
type seenPurchase struct {
	purchase
	Private   bool   `json:"private,omitempty"`
	AccountID string `json:"accountId,omitempty"` // of a private one
}

// seenOf gives p in the answer's currency, or in its own where there is no rate to the answer's.
func seenOf(p model.Purchase, cur model.Currency, names map[int64]string, me int64) seenPurchase {
	if p.Currency != nil {
		cur = *p.Currency
	}
	return seenPurchase{purchaseOf(p, cur, names, me, model.Currency{}), p.Private, p.AccountID}
}
