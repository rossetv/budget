package mcp

import (
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestThePaceNamesTheLastDayOfThePeriodAsHomeDoes(t *testing.T) {
	t.Parallel()
	period := model.Period{First: "2027-05-03", Last: "2027-05-09", Next: "2027-05-10", Every: model.Weekly}
	for _, kind := range []model.PaceKind{model.PaceUseExtra, model.PaceLeft} {
		said := paceOf(&model.Pace{Kind: kind, Amount: 500}, period, model.Currency{Code: "EUR", Decimals: 2}, nil, model.Currency{}, false).Said
		if !strings.HasSuffix(said, "2027-05-09.") {
			t.Errorf("%s: %s", kind, said)
		}
	}
}
