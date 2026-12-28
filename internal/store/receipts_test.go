package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func attached(t *testing.T, s *Store, e model.Entry, body string) model.StoredReceipt {
	t.Helper()
	r, already, err := s.AddReceipt(t.Context(), e.ID(), model.NewReceipt{Image: []byte(body), Sent: []byte("sent " + body)})
	must(t, err)
	if already {
		t.Fatalf("%q was there already", body)
	}
	return r
}

func receiptIDs(receipts []model.StoredReceipt) []int64 {
	var out []int64
	for _, r := range receipts {
		out = append(out, r.ID)
	}
	return out
}

func receiptsOn(t *testing.T, s *Store, e model.Entry) []model.StoredReceipt {
	t.Helper()
	return get[[]model.StoredReceipt](t)(s.ListReceipts(t.Context(), e.ID()))
}

// newestImage is the image of the newest receipt on a purchase, and empty where it has none.
func newestImage(t *testing.T, s *Store, e model.Entry) string {
	t.Helper()
	on := receiptsOn(t, s, e)
	if len(on) == 0 {
		return ""
	}
	_, image, err := s.GetReceipt(t.Context(), e.ID(), on[len(on)-1].ID)
	must(t, err)
	return string(image)
}

// kinds runs together the kinds of the receipts.
func kinds(receipts []model.StoredReceipt) (all string) {
	for _, r := range receipts {
		all += r.Kind
	}
	return all
}

func count(t *testing.T, s *Store, query string) (n int) {
	t.Helper()
	must(t, s.db.QueryRowContext(t.Context(), query).Scan(&n))
	return n
}

// beforeReceipts is a database of the version that kept one receipt a purchase, on booked and pending ones.
func beforeReceipts(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	before := &Store{dir: dir, db: old}
	must(t, before.migrate(t.Context(), versions[:15]))
	parked := `INSERT INTO parked (account, reference, merchant, content, credit, currency, amount, day, has_category, note, image, version, parked_at) VALUES `
	for _, q := range []string{
		`INSERT INTO connections (id, bank_country, bank_name, access_ends) VALUES (1, 'IE', 'Example Bank', 0)`,
		`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, counts, last_read, balance_read) VALUES ('hash-main', 'Alex Example', 'Main', 'current', 'IE00', '', 'EUR', 1, 1, 1)`,
		`INSERT INTO receipts (account, key, image, version, kind) VALUES
			('hash-main', 'pdf', x'255044462d312e340a', 'v1', 'pdf'),
			('hash-main', 'photo', x'ffd8ffe0', 'v2', 'photo'),
			('hash-main', 'other', x'0102', 'v3', '')`,
		parked + `('hash-main', 'a', '', '', 0, 'EUR', 100, '2026-03-01', 0, 'kept', x'255044462d312e370a', 'v4', 1),
			('hash-main', 'b', '', '', 0, 'EUR', 200, '2026-03-01', 0, NULL, x'ffd8ffe1ff', 'v5', 1),
			('hash-main', 'c', '', '', 0, 'EUR', 300, '2026-03-01', 0, 'no image', NULL, NULL, 1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, old.Close())
	return dir
}

func rowsOf(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	must(t, err)
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var row string
		must(t, rows.Scan(&row))
		out = append(out, row)
	}
	must(t, rows.Err())
	return out
}

func TestMigratingKeepsEveryReceiptOnItsPurchase(t *testing.T) {
	t.Parallel()
	s := open(t, beforeReceipts(t))
	equal(t, rowsOf(t, s.db, `SELECT coalesce(r.key, 'parked ' || p.reference) || ' ' || r.kind || ' ' || hex(r.image) || ' ' || r.name || ' ' || r.size
		|| ' [' || r.sent || r.added_at || r.via || ']' || (r.added_by IS NULL)
		FROM receipts AS r LEFT JOIN parked AS p ON p.id = r.parked ORDER BY 1`), []string{
		"other  0102 Receipt 2 []1",
		"parked a pdf 255044462D312E370A Receipt 9 []1",
		"parked b photo FFD8FFE1FF Receipt 5 []1",
		"pdf pdf 255044462D312E340A Receipt 9 []1",
		"photo photo FFD8FFE0 Receipt 4 []1",
	})
	equal(t, rowsOf(t, s.db, `SELECT reference || ' ' || coalesce(note, '') FROM parked ORDER BY id`), []string{"a kept", "b ", "c no image"})
	equal(t, count(t, s, `PRAGMA user_version`), len(versions))
}

func TestMigratingReceiptsKeepsTheGoalsOfTheirPurchases(t *testing.T) {
	t.Parallel()
	dir := beforeReceipts(t)
	old, err := sql.Open("sqlite", "file:"+filepath.Join(dir, databaseFile)+"?_pragma=foreign_keys(1)")
	must(t, err)
	_, err = old.Exec(`INSERT INTO goals (name, price, currency, added) VALUES ('Desk', 20000, 'EUR', 1), ('Tent', 9000, 'EUR', 2);
		INSERT INTO goal_purchases (goal, account, key, left_out) VALUES (1, 'hash-main', 'photo', 1);
		UPDATE parked SET goal = 2, goal_left_out = 1 WHERE reference = 'a'`)
	must(t, err)
	must(t, old.Close())

	s := open(t, dir)
	equal(t, rowsOf(t, s.db, `SELECT goal || ' ' || key || ' ' || left_out FROM goal_purchases`), []string{"1 photo 1"})
	equal(t, rowsOf(t, s.db, `SELECT reference || ' ' || goal || ' ' || goal_left_out || ' ' || (SELECT hex(image) FROM receipts WHERE parked = parked.id)
		FROM parked WHERE goal IS NOT NULL`), []string{"a 2 1 255044462D312E370A"})
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE key = 'photo'`), 1)
}

func TestAReceiptsImageIsItsLastColumn(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	equal(t, rowsOf(t, s.db, `SELECT name FROM pragma_table_info('receipts') ORDER BY cid DESC LIMIT 1`), []string{"image"})
}

func TestAMigrationThatWouldLoseAReceiptLeavesTheOldSchema(t *testing.T) {
	t.Parallel()
	for name, broken := range map[string][2]string{
		"a row is not copied":   {"FROM parked WHERE image IS NOT NULL", "FROM parked WHERE image IS NOT NULL AND reference <> 'a'"},
		"an image is cut short": {"'Receipt', image, length(image) FROM receipts", "'Receipt', substr(image, 1, 1), length(image) FROM receipts"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := beforeReceipts(t)
			changed := strings.Replace(versions[15], broken[0], broken[1], 1)
			if changed == versions[15] {
				t.Fatal("nothing was broken")
			}
			old, err := sql.Open("sqlite", "file:"+filepath.Join(dir, databaseFile)+"?_pragma=foreign_keys(1)")
			must(t, err)
			defer func() { _ = old.Close() }()
			err = (&Store{dir: dir, db: old}).migrate(t.Context(), append(versions[:15:15], changed))
			if err == nil || !strings.Contains(err.Error(), "CHECK constraint") {
				t.Fatalf("the migration gave %v", err)
			}
			equal(t, rowsOf(t, old, `SELECT user_version FROM pragma_user_version`), []string{"15"})
			equal(t, rowsOf(t, old, `SELECT key || ' ' || hex(image) FROM receipts ORDER BY key`),
				[]string{"other 0102", "pdf 255044462D312E340A", "photo FFD8FFE0"})
			equal(t, rowsOf(t, old, `SELECT hex(image) FROM parked WHERE image IS NOT NULL ORDER BY id`),
				[]string{"255044462D312E370A", "FFD8FFE1FF"})
		})
	}
}

func TestParkedReceiptsAreReadPastAndGoToTheBookedPurchase(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	other := entry("shop", model.StatusBooked, 700)
	read(t, s, id, other, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	var want []int64
	for _, body := range []string{"one", "two", "three"} {
		want = append(want, attached(t, s, byAmount(t, s, 2000), body).ID)
	}

	read(t, s, id, other)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL AND key IS NULL`), 3)
	read(t, s, id, other)
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx)); len(got) != 0 {
		t.Fatalf("parked receipts are attached: %+v", got)
	}
	sam := get[model.Person](t)(s.Claim(ctx, "alex@example.test"))
	get[[]model.SeenEntry](t)(s.SeenEntries(ctx, sam, []model.AccountSpan{{Account: main}}))
	equal(t, len(receiptsOn(t, s, byAmount(t, s, 700))), 0)

	read(t, s, id, other, meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	equal(t, receiptIDs(receiptsOn(t, s, byAmount(t, s, 2300))), want)
	equal(t, count(t, s, `SELECT count(*) FROM parked`), 0)
}

func TestReceiptsOfAHoldListedBesideItsBookedTwinMoveToIt(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	hold := meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	read(t, s, id, hold)
	var want []int64
	for _, body := range []string{"one", "two", "three"} {
		want = append(want, attached(t, s, onlyEntry(t, s), body).ID)
	}
	read(t, s, id, hold, meal("final", "BOOK", 2000, "2026-03-02", "Dinner"))
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
}

func TestParkedReceiptsJoinThoseThereKeepingTheSameFileOnceAndPassingTen(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	other := entry("shop", model.StatusBooked, 700)
	read(t, s, id, other, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	hold := byAmount(t, s, 2000)
	attached(t, s, hold, "both")
	for i := range 6 {
		attached(t, s, hold, fmt.Sprintf("hold %d", i))
	}
	_, _, err := s.AddReceipt(t.Context(), hold.ID(), model.NewReceipt{Image: []byte("redrawn"), Sent: []byte("original")})
	must(t, err)
	booked := byAmount(t, s, 700)
	first := attached(t, s, booked, "both")
	for i := range 5 {
		attached(t, s, booked, fmt.Sprintf("booked %d", i))
	}
	_, _, err = s.AddReceipt(t.Context(), booked.ID(), model.NewReceipt{Image: []byte("redrawn since"), Sent: []byte("original")})
	must(t, err)
	read(t, s, id, other)

	var claim int64
	must(t, s.db.QueryRow(`SELECT id FROM parked`).Scan(&claim))
	must(t, s.write(t.Context(), func(tx *sql.Tx) error {
		return give(t.Context(), tx, claim, booked.Key, "", false)
	}))
	got := receiptsOn(t, s, booked)
	// Eight and seven, less the one file in both by its bytes and the one by what was sent.
	equal(t, len(got), 13)
	equal(t, count(t, s, fmt.Sprintf(`SELECT count(*) FROM receipts WHERE id = %d`, first.ID)), 0)
}

func TestAPurchaseBookedLastWeekGetsNoParkedReceipt(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	old := meal("before", "BOOK", 2000, "2026-02-23", "Dinner")
	hold := meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	read(t, s, id, old, hold)
	attached(t, s, entryKeyed(t, s, byStatus(t, s, "PDNG")), "tonight")
	read(t, s, id, old)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "before"))), 0)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
}

func byStatus(t *testing.T, s *Store, status string) string {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && e.Status == status {
			return e.Key
		}
	}
	t.Fatalf("no entry that is %s", status)
	return ""
}

func TestWhatNoBookedPurchaseCameForIsKeptButLandsOnNone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	hold := meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	other := meal("", "PDNG", 700, "2026-03-01", "Bread")
	other.Creditor.Name = "Corner Bakery"
	third := meal("", "PDNG", 900, "2026-03-01", "Fuel")
	third.Creditor.Name = "Fuel Stop"
	read(t, s, id, hold, other, third)
	want := []int64{attached(t, s, byAmount(t, s, 2000), "one").ID, attached(t, s, byAmount(t, s, 2000), "two").ID}
	must(t, s.SetNote(t.Context(), byAmount(t, s, 700).ID(), "for the picnic"))
	must(t, s.SetPurchaseCategory(t.Context(), byAmount(t, s, 900).ID(), model.CategoryTransport))
	read(t, s, id)
	equal(t, count(t, s, `SELECT count(*) FROM parked`), 3)

	// The bank's day of the later purchase is still near the hold's: only the time parked keeps them apart.
	again, bread := meal("again", "BOOK", 2000, "2026-03-03", "Dinner"), meal("bread", "BOOK", 700, "2026-03-03", "Bread")
	bread.Creditor.Name = "Corner Bakery"
	readAfter(t, s, id, 15)
	readAfter(t, s, id, 16, again, bread)
	readAfter(t, s, id, 17, again, bread)
	var kept []int64
	for _, k := range rowsOf(t, s.db, `SELECT CAST(id AS TEXT) FROM receipts WHERE parked IS NOT NULL ORDER BY seq`) {
		kept = append(kept, get[int64](t)(strconv.ParseInt(k, 10, 64)))
	}
	equal(t, kept, want)
	equal(t, rowsOf(t, s.db, `SELECT coalesce(note, '') FROM parked ORDER BY id`), []string{"", "for the picnic"})
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context())); len(got) != 0 {
		t.Fatalf("what was set aside shows: %+v", got)
	}

	must(t, s.Disconnect(t.Context(), id, nothingKept))
	equal(t, count(t, s, `SELECT count(*) FROM receipts`), 0)
	equal(t, count(t, s, `SELECT count(*) FROM parked`), 0)
}

func TestDisconnectingABankTakesItsParkedReceiptsToo(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	attached(t, s, onlyEntry(t, s), "one")
	read(t, s, id)
	must(t, s.Disconnect(t.Context(), id, nothingKept))
	equal(t, count(t, s, `SELECT count(*) FROM receipts`), 0)
}

// unguessable fails where ids, taken in the order the receipts were added, would tell of the others.
func unguessable(t *testing.T, ids []int64) {
	t.Helper()
	for i, id := range ids {
		// The page reads an id as a JavaScript number.
		if id < 1 || id >= 1<<53 {
			t.Errorf("id %d is out of range", id)
		}
		if i > 0 && id == ids[i-1]+1 {
			t.Errorf("the ids run on: %v", ids)
		}
	}
}

func TestAReceiptsIDTellsNothingOfOtherReceipts(t *testing.T) {
	t.Parallel()
	t.Run("added", func(t *testing.T) {
		t.Parallel()
		s, id := connected(t)
		read(t, s, id, entry("shop", model.StatusBooked, 100))
		var ids []int64
		for i := range 10 {
			ids = append(ids, attached(t, s, onlyEntry(t, s), fmt.Sprintf("file %d", i)).ID)
		}
		unguessable(t, ids)
	})
	t.Run("moved by the migration", func(t *testing.T) {
		t.Parallel()
		s := open(t, beforeReceipts(t))
		var ids []int64
		for _, row := range rowsOf(t, s.db, `SELECT id FROM receipts ORDER BY rowid`) {
			id, err := strconv.ParseInt(row, 10, 64)
			must(t, err)
			ids = append(ids, id)
		}
		equal(t, len(ids), 5)
		unguessable(t, ids)
	})
}

// numberBackwards gives the receipts ids that fall as they were added, as chance may.
func numberBackwards(t *testing.T, s *Store) {
	t.Helper()
	_, err := s.db.ExecContext(t.Context(), `UPDATE receipts SET id = 1000 - seq`)
	must(t, err)
}

func TestReceiptsAreListedOldestFirstWhateverTheirIDs(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	e := onlyEntry(t, s)
	for _, name := range []string{"one", "two", "three"} {
		_, _, err := s.AddReceipt(t.Context(), e.ID(), model.NewReceipt{Image: []byte(name), Name: name})
		must(t, err)
	}
	numberBackwards(t, s)

	want := []string{"one", "two", "three"}
	equal(t, receiptNames(receiptsOn(t, s, e)), want)
	all := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))
	equal(t, receiptNames(all[[2]string{e.Account, e.Key}].Receipts), want)
}

func receiptNames(receipts []model.StoredReceipt) []string {
	var out []string
	for _, r := range receipts {
		out = append(out, r.Name)
	}
	return out
}

func TestOfTwoSameReceiptsTheEarlierIsKeptWhateverTheirIDs(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	other := entry("shop", model.StatusBooked, 700)
	read(t, s, id, other, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	for _, p := range []struct {
		amount model.Cents
		name   string
	}{{2000, "earlier"}, {700, "later"}} {
		_, _, err := s.AddReceipt(t.Context(), byAmount(t, s, p.amount).ID(), model.NewReceipt{Image: []byte("same"), Name: p.name})
		must(t, err)
	}
	booked := byAmount(t, s, 700)
	read(t, s, id, other)
	numberBackwards(t, s)

	var claim int64
	must(t, s.db.QueryRow(`SELECT id FROM parked`).Scan(&claim))
	must(t, s.write(t.Context(), func(tx *sql.Tx) error {
		return give(t.Context(), tx, claim, booked.Key, "", false)
	}))
	equal(t, receiptNames(receiptsOn(t, s, booked)), []string{"earlier"})
}

func TestAReceiptSentTwiceIsKeptOnceAndTheEleventhIsRefused(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	ctx, e := t.Context(), onlyEntry(t, s)
	put := func(image, sent string) (model.StoredReceipt, bool, error) {
		return s.AddReceipt(ctx, e.ID(), model.NewReceipt{Image: []byte(image), Sent: []byte(sent)})
	}
	first := attached(t, s, e, "one")
	equal(t, first.Size, len("sent one"))
	for i := range 9 {
		attached(t, s, e, fmt.Sprintf("more %d", i))
	}
	for name, again := range map[string][2]string{
		"the same file sent":  {"drawn otherwise", "sent one"},
		"the same bytes kept": {"one", "one"},
	} {
		got, already, err := put(again[0], again[1])
		must(t, err)
		if !already || got.ID != first.ID {
			t.Errorf("%s: receipt %d, already %v", name, got.ID, already)
		}
	}
	_, _, err := put("eleventh", "eleventh")
	wantErr(t, err, model.ErrReceiptsFull)
	equal(t, len(receiptsOn(t, s, e)), 10)

	equal(t, get[bool](t)(s.HasReceiptSent(ctx, e.ID(), model.SentHash([]byte("sent one")))), true)
	must(t, s.DeleteReceipt(ctx, e.ID(), first.ID))
	equal(t, get[bool](t)(s.HasReceiptSent(ctx, e.ID(), model.SentHash([]byte("sent one")))), false)
	if back := attached(t, s, e, "one"); back.ID == first.ID {
		t.Error("a removed receipt's id was given again")
	}
}

func TestAReceiptIsNotReachedThroughAnotherPurchase(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("one", model.StatusBooked, 100), entry("two", model.StatusBooked, 200))
	ctx := t.Context()
	its, other := byAmount(t, s, 100), byAmount(t, s, 200)
	r := attached(t, s, its, "mine")
	_, _, err := s.GetReceipt(ctx, other.ID(), r.ID)
	wantErr(t, err, model.ErrNotFound)
	wantErr(t, s.DeleteReceipt(ctx, other.ID(), r.ID), model.ErrNotFound)
	_, _, err = s.GetReceipt(ctx, "nope", r.ID)
	wantErr(t, err, model.ErrNotFound)
	_, image, err := s.GetReceipt(ctx, its.ID(), r.ID)
	must(t, err)
	equal(t, string(image), "mine")
}

func TestAPurchaseWithSeveralReceiptsIsSeenOnceAndOnlyByThoseWhoSeeIt(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	ctx := t.Context()
	spans := []model.AccountSpan{{Account: main}, {Account: savings}}
	at := time.Date(2026, 8, 11, 9, 30, 0, 0, time.UTC)
	for _, e := range h.entries(h.alex, spans...) {
		if e.Key == "2026-08-10" {
			for _, body := range []string{"one", "two", "three"} {
				_, _, err := h.AddReceipt(ctx, e.ID(), model.NewReceipt{Image: []byte(body), By: h.alex.ID, Via: model.ReceiptViaPerson, At: at})
				must(t, err)
			}
		}
	}
	got := h.entries(h.alex, spans...)
	equal(t, len(got), 4)
	for _, e := range got {
		if want := map[bool]int{true: 3}[e.Key == "2026-08-10"]; len(e.Receipts) != want {
			t.Errorf("%s %s has %d receipts, want %d", e.Account, e.Key, len(e.Receipts), want)
		} else if want > 0 && (e.Receipts[0].By != h.alex.ID || !e.Receipts[0].At.Equal(at) || e.Receipts[0].Via != "person") {
			t.Errorf("the receipt is %+v", e.Receipts[0])
		}
	}
	for _, e := range h.entries(h.jamie, spans...) {
		if e.Account == savings {
			t.Errorf("somebody who may not see the account is given %+v", e)
		}
	}
}

func TestRemovingAPersonLeavesTheirReceiptsWithNobodyNamed(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	e := h.entries(h.alex, model.AccountSpan{Account: main})[0]
	_, _, err := h.AddReceipt(t.Context(), e.ID(), model.NewReceipt{Image: []byte("sams"), By: h.sam.ID, Via: model.ReceiptViaPerson})
	must(t, err)
	must(t, h.RemovePerson(context.WithoutCancel(t.Context()), h.sam.ID))
	got := receiptsOn(t, h.Store, e.Entry)
	equal(t, len(got), 1)
	equal(t, got[0].By, int64(0))
}

func TestAReceiptsNameIsMadeFitToKeep(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ given, kind, want string }{
		{"  Order\n confirmation.PDF ", "pdf", "Order confirmation"},
		{"scan.pdf", "photo", "scan.pdf"},
		{"\t ", "photo", "Photo"},
		{".pdf", "pdf", "Receipt"},
		{strings.Repeat("é", 90), "pdf", strings.Repeat("é", 80)},
	} {
		equal(t, receiptName(c.given, c.kind), c.want)
	}
}
