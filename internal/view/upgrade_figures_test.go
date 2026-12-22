package view

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	_ "unsafe" // for the schema steps an older version ran

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/store"
)

//go:linkname schemaSteps github.com/rossetv/budget/internal/store.versions
var schemaSteps []string

// move is a transfer of this many days ago that names nobody.
func move(h *home, account, ref string, credit bool, amount model.Cents, ago int) model.Entry {
	return model.Entry{
		Account: account, Reference: ref, Status: model.StatusBooked, Credit: credit, Amount: amount, Currency: "EUR",
		Kind: model.EntryTransfer, BookingDate: model.DateOf(h.now).AddDays(-ago),
	}
}

func TestAnUpgradeAndReadingEveryAccountWholeLeaveTheSharedFiguresAsTheyWere(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	h := &home{t: t, store: s, now: moment(t, "2026-06-15T12:00:00Z")}
	clock := func() time.Time { return h.now }
	h.View = New(s, clock)
	h.alex, err = s.Claim(t.Context(), "alex@example.com")
	h.must(err)
	h.sam, err = s.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.com", LookBack: model.LookBackEverything, Last4: "2222"})
	h.must(err)

	others := func(hash, name, iban, holder string) model.Account {
		a := account(hash, name, iban)
		a.Holder = holder
		return a
	}
	until := h.now.AddDate(0, 0, 90)
	first := h.approve(0, "Example Bank", until, account("main", "Main", "IE29AIBK93115212345678"),
		account("pocket", "Pocket", ""), account("old", "Old", "GB82WEST12345698765432"))
	second := h.approve(0, "Sample Bank", until, others("sams", "Sam's", "DE89370400440532013000", "Sam Sample"))

	var mine []model.Entry
	for week := range 10 {
		mine = append(mine, model.Entry{
			Account: "main", Reference: "shop" + string(rune('a'+week)), Status: model.StatusBooked, Amount: 2000 + model.Cents(week), Currency: "EUR",
			Kind: model.EntryCard, BookingDate: model.DateOf(h.now).AddDays(-7 * week), Creditor: model.Party{Name: "Corner Shop"}, Card: model.Card{Last4: "1111"},
		})
	}
	mine = append(mine,
		move(h, "main", "to-pocket", false, 40000, 3),
		move(h, "main", "to-old", false, 5000, 50),
		move(h, "main", "unmatched", false, 7000, 60), // the pocket's side is older than what was first given
		move(h, "main", "money-in", true, 9000, 61),   // the pocket paid this much to a name that is a holder only later
	)
	paid := move(h, "pocket", "to-jamie", false, 9000, 61)
	paid.Creditor = model.Party{Name: "Jamie Sample"}
	pocket := []model.Entry{move(h, "pocket", "from-main", true, 40000, 3), paid}
	old := []model.Entry{move(h, "old", "from-main-old", true, 5000, 50)}
	sams := []model.Entry{move(h, "sams", "sams-own", true, 1234, 20)}

	// The admin's yes is what shares an account nobody else sees.
	count := func(accounts ...string) {
		t.Helper()
		h.must(h.store.Count(t.Context(), model.CountChoice{Accounts: accounts, Confirmed: accounts},
			func(l model.Ledger) model.Kept { return rules.New(l, h.here()).Keep() }))
	}
	count("main", "old")
	h.read(first, counted("main", 50000, mine...), counted("old", 100, old...), leftOut("pocket", pocket...))
	h.read(second, leftOut("sams", sams...))
	count("main")
	h.read(first, counted("main", 50000, mine...), leftOut("old"), leftOut("pocket", pocket...))
	h.setUp()

	// What the older version kept: of the accounts that did not count, traces only, and the entries of one that once did.
	path := filepath.Join(dir, "budget.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(10000)")
	h.must(err)
	for _, q := range []string{
		`DELETE FROM entries WHERE account IN ('pocket', 'sams')`,
		`DELETE FROM traces WHERE account = 'old'`,
		`UPDATE accounts SET catch_up = 1 WHERE counts = 0`, // reads here as the older version read it
	} {
		_, err := db.Exec(q)
		h.must(err)
	}
	figures := func() string {
		t.Helper()
		var out []any
		for _, p := range []model.Person{h.alex, h.sam} {
			for ago := 0; ago <= h.period(p, 0).Oldest; ago++ {
				out = append(out, h.period(p, ago))
			}
			out = append(out, h.purchases(p))
		}
		data, err := json.MarshalIndent(out, "", " ")
		h.must(err)
		return string(data)
	}
	same := func(when, want string) {
		t.Helper()
		got := strings.Split(figures(), "\n")
		lines := strings.Split(want, "\n")
		for i := range max(len(got), len(lines)) {
			if i >= len(got) || i >= len(lines) || got[i] != lines[i] {
				t.Fatalf("%s the figures changed at line %d: %v, were %v", when, i, got[i:min(i+4, len(got))], lines[i:min(i+4, len(lines))])
			}
		}
	}
	before := figures()
	h.must(db.Close())
	h.must(s.Close())
	asOlderVersion(t, path)

	s, err = store.Open(t.Context(), dir)
	h.must(err)
	t.Cleanup(func() { _ = s.Close() })
	h.store, h.View = s, New(s, clock)
	same("after the update", before)

	third := h.approve(0, "Third Bank", until, others("jamies", "Jamie's", "FR1420041010050500013M02606", "Jamie Sample"))
	h.read(third, leftOut("jamies", move(h, "jamies", "jamies-own", true, 4321, 5)))
	same("after a bank was linked", before)

	// A read reaches back to an entry still waiting, past the days the first whole read traced.
	waiting := move(h, "pocket", "waiting", false, 800, 50)
	waiting.Status = model.StatusPending
	whole := slices.Concat(pocket, []model.Entry{move(h, "pocket", "old-side", true, 7000, 60), waiting})
	readAll := func() {
		h.read(first, counted("main", 50000, mine...), counted("old", 100, old...), counted("pocket", 200, whole...))
	}
	// The first whole read can come while an account counts. With no balance it stays out of the figures, so
	// only what is traced of it could change them.
	count("main", "pocket")
	unbalanced := leftOut("pocket", whole...)
	unbalanced.NoBalance = true
	h.read(first, counted("main", 50000, mine...), leftOut("old"), unbalanced)
	count("main")
	same("after the pocket was first read whole while it counted, and stopped", before)
	readAll()
	h.read(second, counted("sams", 300, sams...))
	same("after every account was read whole", before)
	readAll()
	same("after a second read that reached back to a waiting entry", before)

	count("main", "pocket")
	count("main")
	same("after the pocket counted and stopped", before)
	readAll()
	same("after the pocket counted and stopped and was read", before)
}

// asOlderVersion puts the database's rows into one made by the steps up to version 11.
func asOlderVersion(t *testing.T, path string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	current := path + ".current"
	must(os.Rename(path, current))
	db, err := sql.Open("sqlite", "file:"+path)
	must(err)
	defer func() { must(db.Close()) }()
	db.SetMaxOpenConns(1) // the attached database belongs to one connection
	for _, q := range schemaSteps[:11] {
		_, err := db.Exec(q)
		must(err)
	}
	_, err = db.Exec(`ATTACH ? AS current`, current)
	must(err)
	names := func(q string, args ...any) (out []string) {
		t.Helper()
		rows, err := db.Query(q, args...)
		must(err)
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var name string
			must(rows.Scan(&name))
			out = append(out, name)
		}
		must(rows.Err())
		return out
	}
	for _, table := range names(`SELECT name FROM main.sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`) {
		columns := `"` + strings.Join(names(`SELECT name FROM pragma_table_info(?, 'main')`, table), `", "`) + `"`
		_, err := db.Exec(`DELETE FROM main.` + table)
		must(err)
		_, err = db.Exec(`INSERT INTO main.` + table + ` (` + columns + `) SELECT ` + columns + ` FROM current.` + table)
		must(err)
	}
	_, err = db.Exec(`PRAGMA main.user_version = 11`)
	must(err)
}
