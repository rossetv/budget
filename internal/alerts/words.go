package alerts

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// symbols are the currencies the app lets a person choose; any other shows its code.
var symbols = map[string]string{"EUR": "€", "USD": "$", "GBP": "£", "KZT": "₸"}

// cash writes an amount as the page does: the digits after the point only when they are not all zero.
func cash(c model.Cents, cur model.Currency) string {
	unit := pow10(cur.Decimals)
	return money(c, cur, c%unit == 0)
}

// written says an amount is not nothing once rounded to whole units.
func written(c model.Cents, cur model.Currency) bool { return c >= (pow10(cur.Decimals)+1)/2 }

// wholeCash writes an amount rounded to whole units, half away from zero.
func wholeCash(c model.Cents, cur model.Currency) string { return money(c, cur, true) }

func money(c model.Cents, cur model.Currency, whole bool) string {
	unit := pow10(cur.Decimals)
	neg := c < 0
	if neg {
		c = -c
	}
	digits := cur.Decimals
	if whole {
		c, digits = (c+unit/2)/unit, 0
		unit = 1
	}
	text := group(strconv.FormatInt(int64(c/unit), 10))
	if digits > 0 {
		text += fmt.Sprintf(".%0*d", digits, int64(c%unit))
	}
	sym, ok := symbols[cur.Code]
	if !ok && cur.Code != "" {
		sym = cur.Code + " "
	}
	if neg && c != 0 {
		return "-" + sym + text
	}
	return sym + text
}

func pow10(n int) model.Cents {
	p := model.Cents(1)
	for range n {
		p *= 10
	}
	return p
}

// group puts a comma between thousands.
func group(digits string) string {
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

// ordinal writes 1 as "1st", 22 as "22nd".
func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

// by names the day a period ends: its weekday when that is within the week, else its date.
func by(today, last model.Date) string {
	if n := today.DaysTo(last); n >= 0 && n < 7 {
		return last.Weekday().String()
	}
	return fmt.Sprintf("%d %s", dayOf(last), monthName(last))
}

func dayOf(d model.Date) int {
	n, _ := strconv.Atoi(string(d)[8:])
	return n
}

func monthName(d model.Date) string {
	n, _ := strconv.Atoi(string(d)[5:7])
	return time.Month(n).String()
}

func unitWord(every model.Length) string {
	switch every {
	case model.Daily:
		return "today"
	case model.Monthly:
		return "this month"
	}
	return "this week"
}

func limitWord(every model.LimitEvery) string {
	if every == model.LimitMonth {
		return "this month"
	}
	return "this week"
}

func onCourseWords(over, perDay model.Cents, today, last model.Date, cur model.Currency) (title, body string) {
	body = fmt.Sprintf("About %s over by %s.", wholeCash(over, cur), by(today, last))
	if written(perDay, cur) {
		body += fmt.Sprintf(" %s a day keeps you on budget.", wholeCash(perDay, cur))
	}
	return "On course to go over", body
}

func lateTopUpWords(e model.Expected, every model.Length, cur model.Currency) (title, body string) {
	usual := "on " + e.On
	if d, err := model.ParseDate(e.On); err == nil {
		usual = "on " + d.Weekday().String()
		if every == model.Monthly {
			usual = "on the " + ordinal(dayOf(d))
		}
	}
	return "The top-up is late", fmt.Sprintf("The %s usually arrives %s.", wholeCash(e.Amount, cur), usual)
}

// planLateWords holds no amount and no account, as a lock screen can be read by anyone.
func planLateWords(l model.LatePlanLine) (title, body string) {
	when := fmt.Sprintf("on %s %d %s", l.Due.Weekday(), dayOf(l.Due), monthName(l.Due))
	// The day stored for one due in a month is not one anybody gave.
	if l.InMonth {
		when = "in " + monthName(l.Due)
	}
	return "Something in your plan is late", fmt.Sprintf("%s was due %s.", l.Name, when)
}

// regularWords is only for a payment whose flag is up, down or stopped, and whose last date the person is shown.
func regularWords(p model.RegularPayment, cur model.Currency) (title, body string) {
	every := "a month"
	if p.Cadence == model.CadenceWeekly {
		every = "a week"
	}
	switch p.Flag {
	case model.RegularStopped:
		if p.Amount > 0 {
			body = fmt.Sprintf("Usually %s %s.", cash(p.Amount, cur), every)
		}
		return fmt.Sprintf("%s not seen since %s: stopped?", p.Name, monthName(p.LastSeen)), body
	case model.RegularUp, model.RegularDown:
		dir := "up"
		if p.Flag == model.RegularDown {
			dir = "down"
		}
		body = fmt.Sprintf("%s %s", cash(p.Amount, cur), every)
		if p.Previous != nil {
			body += fmt.Sprintf(", was %s", cash(*p.Previous, cur))
		}
		return fmt.Sprintf("%s went %s", p.Name, dir), body + "."
	}
	return "", ""
}

func limitWords(r model.LimitRow, over bool, cur model.Currency) (title, body string) {
	switch {
	case r.Left == nil: // a window the look-back cuts, which is only ever over: by how much is not known
		return r.Name + " is over its limit",
			fmt.Sprintf("More than %s %s", cash(r.Limit, cur), limitWord(r.Every))
	case over:
		return r.Name + " is over its limit",
			fmt.Sprintf("%s over %s %s", cash(-*r.Left, cur), cash(r.Limit, cur), limitWord(r.Every))
	}
	return r.Name + " is at 80%",
		fmt.Sprintf("%s left of %s %s", cash(*r.Left, cur), cash(r.Limit, cur), limitWord(r.Every))
}

func eveningWords(left, perDay model.Cents, every model.Length, today, last model.Date, cur model.Currency) (title, body string) {
	if left < 0 {
		title = fmt.Sprintf("%s over %s", wholeCash(-left, cur), unitWord(every))
	} else {
		title = fmt.Sprintf("%s left %s", wholeCash(left, cur), unitWord(every))
	}
	switch {
	case today >= last:
		body = "Today is the last day."
	case written(perDay, cur):
		body = fmt.Sprintf("%s a day until %s", wholeCash(perDay, cur), by(today, last))
	}
	return title, body
}

// readWords says when the banks were last read, in the zone of at.
func readWords(read time.Time, at time.Time) string {
	return "Banks last read " + read.In(at.Location()).Format("Monday 15:04")
}

// topic is a short URL-safe hash of the kind and subject, for a push service to replace an older alert with.
func topic(k model.AlertKind, subject string) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(int(k)) + "\x00" + subject))
	return base64.RawURLEncoding.EncodeToString(sum[:18])
}

func join(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimRight(p, "."); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ". ")
}
