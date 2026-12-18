// Command gen fetches the newest US Treasury rates of exchange and rewrites
// rates.json. Run it by hand from the repository root with `make rates`; the
// app, the tests and the build never run it.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/rossetv/budget/internal/rates"
)

const endpoint = "https://api.fiscaldata.treasury.gov/services/api/fiscal_service/v1/accounting/od/rates_of_exchange" +
	"?fields=country_currency_desc,exchange_rate,record_date&sort=-record_date&page%5Bsize%5D=10000&filter=record_date:gte:"

// historyYears is how far back the margins are measured.
const historyYears = 5

func main() {
	if err := run("internal/rates/rates.json"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(out string) (err error) {
	req, err := http.NewRequest(http.MethodGet, endpoint+time.Now().AddDate(-historyYears, -1, 0).Format("2006-01-02"), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "rates-refresh")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("treasury answered %s", resp.Status)
	}
	var body struct {
		Data []rates.Row `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}
	t, err := rates.Build(body.Data)
	if err != nil {
		return err
	}
	data, err := t.Marshal()
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(data, '\n'), 0o644)
}
