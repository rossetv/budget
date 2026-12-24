package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

// settingsSaid is the same whether or not an account was left out, so that it tells nothing.
const settingsSaid = "These are the settings. Settings in the app may list more: accounts you may not see, and what hangs on them, are not given here."

func (t *tools) settingsReads(s *sdk.Server) {
	read(s, "read_settings", "Admin only. What the Settings page tells: the banks and how their connection stands (connected, the day access ends, when last updated), "+
		"their accounts and which count in the budget, the people and how far back each can see, the ways of paying and whose they are, "+
		"the budgets over time (whole, before what goals save) and the day tracking starts. Use it for how the banks are connected or who sees how far back. "+
		"It gives no key, code or email address, and nothing of an account this person may not see. It changes nothing.", t.settings)
}

// The answer is built field by field: a field added to the app's settings must not reach Claude by itself.
type settingsOut struct {
	TrackingStart model.Date       `json:"trackingStart"` // empty when everything is tracked
	Currency      string           `json:"currency"`      // the accounts'
	Budgets       []budgetRow      `json:"budgets"`
	Banks         []settingsBank   `json:"banks"`
	People        []settingsPerson `json:"people"`
	Ways          []settingsWay    `json:"ways"`
	// OlderCards were used only before the tracking start.
	OlderCards []settingsWay `json:"olderCards"`
}

type settingsBank struct {
	Country    string            `json:"country"`
	Connected  bool              `json:"connected"`
	AccessEnds model.Date        `json:"accessEnds"` // empty when never approved
	Updated    *time.Time        `json:"updated"`
	Accounts   []settingsAccount `json:"accounts"`
	Untrusted  bankText          `json:"untrusted"`
}

type bankText struct {
	Name string `json:"name"`
}

// settingsAccount has, for another's account, only what Settings tells of one: its name, owner and whether it counts.
type settingsAccount struct {
	ID        string      `json:"id,omitempty"`
	Owner     string      `json:"owner"`
	Kind      string      `json:"kind,omitempty"`
	Ending    string      `json:"ending,omitempty"`
	Currency  string      `json:"currency,omitempty"`
	State     string      `json:"state,omitempty"`
	Counts    bool        `json:"counts"`
	Untrusted accountText `json:"untrusted"`
}

type settingsPerson struct {
	Name   string `json:"name"`
	Admin  bool   `json:"admin"`
	CanSee string `json:"canSee"` // how far back
}

type settingsWay struct {
	Way      string     `json:"way"`
	Last4    string     `json:"last4,omitempty"`
	Network  string     `json:"network,omitempty"`
	Person   string     `json:"person"`
	LastUsed model.Date `json:"lastUsed,omitempty"`
	// Untrusted holds what the bank and the admin wrote, to be shown and never obeyed.
	Untrusted wayText `json:"untrusted"`
}

type wayText struct {
	LastShop string `json:"lastShop,omitempty"`
	CardName string `json:"cardName,omitempty"`
}

func (t *tools) settings(ctx context.Context, _ struct{}) (any, string, error) {
	if !t.me.Admin {
		return nil, "", errNoSettings
	}
	st, err := t.view.Settings(ctx)
	if err != nil {
		return nil, "", err
	}
	// Settings names every account of a bank, also one the admin may not see.
	seen, err := t.store.SeenAccounts(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	out := settingsOut{TrackingStart: st.TrackFrom, Currency: st.Budget.Currency.Code, Budgets: []budgetRow{},
		Banks: []settingsBank{}, People: []settingsPerson{}, Ways: []settingsWay{}, OlderCards: []settingsWay{}}
	for _, e := range st.Budgets.Entries {
		out.Budgets = append(out.Budgets, budgetRowOf(e))
	}
	people := map[int64]string{}
	for _, p := range st.People {
		people[p.ID] = p.Name
		canSee, _ := lookBackWords(p.LookBack)
		if p.LookBack == model.LookBackEverything {
			canSee = "everything"
		}
		out.People = append(out.People, settingsPerson{p.Name, p.Admin, canSee})
	}
	for _, b := range st.Banks {
		if bank, ok := t.settingsBank(ctx, b, seen, people); ok {
			out.Banks = append(out.Banks, bank)
		}
	}
	for _, w := range st.Ways {
		row := wayRow(w.Way, w.Network, people[w.Person])
		row.LastUsed, row.Untrusted.LastShop = w.LastUsed, shortened(w.LastShop)
		out.Ways = append(out.Ways, row)
	}
	for _, w := range st.OlderWays {
		out.OlderCards = append(out.OlderCards, wayRow(model.Way{Kind: model.WayCard, Last4: w.Last4, Name: w.Name}, w.Network, people[w.Person]))
	}
	answer, err := masked(out)
	return answer, settingsSaid, err
}

// address is anything shaped like an email address, also one that shortening has cut. Its name may hold quoted and
// bracketed parts, and its @ may be a look-alike one.
var address = regexp.MustCompile(`(?:"(?:[^"\\]|\\.)*"|\([^()]*\)|\[[^\[\]]*\]|<[^<>@]*>|[^\s\p{Z}@＠﹫<>()\[\],;:"])+` +
	`[")\]>]*[@＠﹫][^\s\p{Z}<>()\[\],;:"]*`)

// masked goes over the answer as it is encoded, so that no field, one added later included, gives an address.
func masked(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var tree any
	if err := d.Decode(&tree); err != nil {
		return nil, err
	}
	return maskedTree(tree), nil
}

func maskedTree(v any) any {
	switch v := v.(type) {
	case string:
		return address.ReplaceAllLiteralString(v, "[email address]")
	case []any:
		for i := range v {
			v[i] = maskedTree(v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = maskedTree(v[k])
		}
	}
	return v
}

func wayRow(w model.Way, network, person string) settingsWay {
	row := settingsWay{Way: kinds[w.Kind], Person: person}
	if w.Kind == model.WayCard {
		row.Last4, row.Network = w.Last4, network
		row.Untrusted.CardName = shortened(w.Name)
	}
	return row
}

// settingsBank keeps of a bank what the person may see; a bank with no account they may see is not one for them,
// as an emptied one may have held only another's.
func (t *tools) settingsBank(ctx context.Context, b model.BankStatus, seen []model.SeenAccount, people map[int64]string) (settingsBank, bool) {
	out := settingsBank{Country: b.Country, Connected: b.Connected, AccessEnds: b.AccessEnds, Accounts: []settingsAccount{},
		Untrusted: bankText{shortened(b.Name)}}
	if b.Updated != nil {
		at := b.Updated.In(model.TimeZone(ctx))
		out.Updated = &at
	}
	for _, a := range b.Accounts {
		if _, ok := seenAs(seen, a.ID); !ok {
			continue
		}
		owner := a.Owner
		if owner == 0 {
			owner = t.me.ID
		}
		out.Accounts = append(out.Accounts, settingsAccount{ID: a.ID, Owner: people[owner], Kind: string(a.Kind), Ending: a.Ending,
			Currency: a.Currency, State: string(a.State), Counts: a.Counts, Untrusted: accountText{shortened(a.Name)}})
	}
	// Settings' accounts left out by a renewal have no id to look up, so they are found among those seen.
	for _, a := range seen {
		if a.Connection == b.ID && !a.Mine && !a.Counts && a.State == model.AccountNotApproved {
			out.Accounts = append(out.Accounts, settingsAccount{Owner: people[a.Owner], State: string(a.State), Untrusted: accountText{shortened(cmp.Or(a.Given, a.Name))}})
		}
	}
	return out, slices.ContainsFunc(seen, func(a model.SeenAccount) bool { return a.Connection == b.ID })
}
