package main

// Every person's accounts, things kept by hand and plan are private until shared by name. This walks the
// running app as each person, over every route it registers, every tool it offers Claude and every alert it
// would push, and fails when anything tells one that something private of another's exists: by a value, by a
// refusal that differs, or by a total, count or anything else that moves with it. No name anyone typed
// reaches the log.

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/access"
	pushes "github.com/rossetv/budget/internal/alerts"
	"github.com/rossetv/budget/internal/devaccess"
	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/handover"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/web"
)

// routeAnswer is how the walk deals with one route of the app.
type routeAnswer struct {
	// reads are the addresses asked at; {account}, {entry}, {receipt}, {line}, {person} and {category} stand for each
	// one the walker knows. A route that is not a GET is sent body there, and changes nothing by it.
	reads []string
	body  string
	// probes put something of someone else's where the route takes it.
	probes []probe
	// none says why a route has no place for anything private; a route has probes or this.
	none string
	// uncalled says why a write's answer is not searched; one is called, in reads or in writes, or has this.
	uncalled string
	// fails says no one's read succeeds, by design.
	fails bool
}

// probe asks the same thing twice, with something private of another's in the place of {} and then with
// something made up. {own.line} is a line of the walker's own plan, {own.entry} a purchase they can see.
type probe struct {
	kind string
	path string
	body string
	// bad says the request is refused whatever the id, so that a check running after the lookup is caught.
	bad bool
	// keeps names the household's table that takes any text, so it changes for another's as for a made-up one.
	keeps string
	// unknown says an id that is nobody's is answered as a badly written request.
	unknown bool
}

const (
	walkerNote = "a note that is only ever typed by the walk"
	lineBody   = `{"name":"Probe line","amount":12345,"currency":"EUR","every":"month","monthday":3%s}`
	dueBody    = `{"due":"2027-02-08","paid":true,"amount":100}`
	ruleBody   = `{"contains":"e","band":"any","category":1}`
	budgetBody = `{"first":%q,"matched":false,"amount":30000,"every":"week","day":1}`
	// countedShop is one the household's counted account buys at.
	countedShop = "Green Basket"
	// walkerMove is a purchase the walk tries to write.
	walkerMove = `{"kind":"buy","day":"2027-02-01","units":100000000,"price":1000000,"fee":0}`

	noAnswer  = "answers nothing"
	ownAnswer = "answers about one's own"
	named     = "answers only about what is named"
)

var routeAnswers = map[string]routeAnswer{
	"GET /{$}":                  {reads: []string{"/"}, none: "the page itself"},
	"GET /setup":                {reads: []string{"/setup"}, none: "the page itself"},
	"GET /static/":              {reads: []string{"/static/{file}"}, none: "the page's own files"},
	"GET /sw.js":                {reads: []string{"/sw.js"}, none: "the page's own file"},
	"GET /manifest.webmanifest": {reads: []string{"/manifest.webmanifest"}, none: "the page's own file"},
	"GET /connect/start":        {reads: []string{"/connect/start", "/connect/start?state=unknown"}, none: "takes the state of an approval the admin began"},
	"GET /connect/callback":     {reads: []string{"/connect/callback", "/connect/callback?state=unknown&code=x"}, none: "takes the bank's state and code"},

	"GET /api/period":                 {reads: []string{"/api/period", "/api/period?ago=1", "/api/period?ago=2", "/api/period?ago=3"}, none: "counted accounts only"},
	"POST /api/refresh":               {none: "takes no id"},
	"GET /api/profile":                {reads: []string{"/api/profile"}, none: "one's own"},
	"PATCH /api/people/{id}":          {uncalled: noAnswer, none: "people are known to everyone"},
	"GET /api/people/{id}/picture":    {reads: []string{"/api/people/{person}/picture"}, none: "people are known to everyone"},
	"PUT /api/people/{id}/picture":    {uncalled: noAnswer, none: "people are known to everyone"},
	"DELETE /api/people/{id}/picture": {uncalled: noAnswer, none: "people are known to everyone"},
	"POST /api/people":                {uncalled: noAnswer, none: "takes no id"},
	"DELETE /api/people/{id}":         {uncalled: noAnswer, none: "people are known to everyone"},
	"GET /api/settings":               {reads: []string{"/api/settings"}, none: "takes no id"},
	"PUT /api/accounts": {uncalled: noAnswer, probes: []probe{
		{kind: "account", path: "/api/accounts", body: `{"accounts":["` + devbank.Main + `","{}"],"confirm":["{}"],"was":["` + devbank.Main + `"]}`},
		{kind: "account", path: "/api/accounts", body: `{"accounts":["` + devbank.Main + `","{}"],"confirm":[],"was":["` + devbank.Main + `"]}`},
	}},
	"PUT /api/tracking":                 {uncalled: noAnswer, none: "takes a day"},
	"POST /api/tracking/preview":        {reads: []string{"/api/tracking/preview"}, body: `{"from":"2027-01-01"}`, none: "takes a day"},
	"POST /api/budgets":                 {uncalled: noAnswer, probes: []probe{{kind: "entry", path: "/api/budgets", body: `{"first":"2027-03-01","matched":true,"every":"weekly","day":1,"pick":"{}"}`}}},
	"PUT /api/budgets/{first}":          {uncalled: noAnswer, probes: []probe{{kind: "entry", path: "/api/budgets/beginning", body: `{"first":"","matched":true,"every":"weekly","day":1,"pick":"{}"}`}}},
	"DELETE /api/budgets/{first}":       {uncalled: noAnswer, none: "a day of the household's budget"},
	"POST /api/budgets/preview":         {reads: []string{"/api/budgets/preview"}, body: fmt.Sprintf(budgetBody, "2027-03-01"), probes: []probe{{kind: "entry", path: "/api/budgets/preview", body: `{"first":"2027-03-01","matched":true,"every":"weekly","day":1,"pick":"{}"}`}}},
	"POST /api/budgets/{first}/preview": {reads: []string{"/api/budgets/beginning/preview"}, body: fmt.Sprintf(budgetBody, ""), probes: []probe{{kind: "entry", path: "/api/budgets/beginning/preview", body: `{"first":"","matched":true,"every":"weekly","day":1,"pick":"{}"}`}}},
	"GET /api/regular":                  {reads: []string{"/api/regular"}, none: "counted accounts only"},
	"PUT /api/regular/{stream}/out":     {uncalled: "answers what GET /api/regular does, which is searched", probes: []probe{{kind: "entry", path: "/api/regular/{}/out"}, {kind: "payee", path: "/api/regular/{}/out"}}},
	"DELETE /api/regular/{stream}/out":  {uncalled: "answers what GET /api/regular does, which is searched", probes: []probe{{kind: "entry", path: "/api/regular/{}/out"}, {kind: "payee", path: "/api/regular/{}/out"}}},
	"GET /api/limits":                   {reads: []string{"/api/limits"}, none: "the household's categories"},
	"PUT /api/limits/{category}":        {none: "the household's categories"},
	"DELETE /api/limits/{category}":     {none: "the household's categories"},
	"GET /api/insights":                 {reads: []string{"/api/insights", "/api/insights?range=month"}, none: "counted accounts only"},
	"GET /api/insights/categories":      {reads: []string{"/api/insights/categories", "/api/insights/categories?range=month"}, none: "counted accounts only"},
	"GET /api/insights/places":          {reads: []string{"/api/insights/places", "/api/insights/places?range=month"}, none: "counted accounts only"},
	"GET /api/insights/purchases":       {reads: []string{"/api/insights/purchases?category={category}", "/api/insights/purchases?range=month&category=0"}, probes: []probe{{kind: "payee", path: "/api/insights/purchases?range=month&place={}"}}},
	"GET /api/insights/day":             {reads: []string{"/api/insights/day?date=2027-02-10"}, none: "takes a day"},
	"GET /api/trends":                   {reads: []string{"/api/trends", "/api/trends?by=month", "/api/trends?category={category}"}, none: "the household's categories"},
	"GET /api/search":                   {reads: []string{"/api/search", "/api/search?page=1", "/api/search?q=e", "/api/search?q=a", "/api/search?min=1", "/api/search?person={person}", "/api/search?category={category}"}, probes: []probe{{kind: "word", path: "/api/search?q={}"}, {kind: "payee", path: "/api/search?q={}"}, {kind: "amount", path: "/api/search?q={}"}}},
	"GET /api/rules":                    {reads: []string{"/api/rules"}, none: "the household's rules"},
	"POST /api/rules":                   {none: "a text and a category of the household"},
	"POST /api/rules/preview":           {reads: []string{"/api/rules/preview"}, body: ruleBody, probes: []probe{{kind: "payee", path: "/api/rules/preview", body: `{"contains":"{}","band":"any","category":1}`}}},
	"PUT /api/rules/order":              {none: "the household's rules"},
	"PUT /api/rules/{id}":               {none: "the household's rules"},
	"DELETE /api/rules/{id}":            {none: "the household's rules"},
	"PUT /api/push":                     {uncalled: noAnswer, none: "this device of one's own"},
	"DELETE /api/push":                  {uncalled: noAnswer, none: "this device of one's own"},
	"POST /api/push/check":              {uncalled: ownAnswer, none: "this device of one's own"},
	"POST /api/weather":                 {uncalled: noAnswer, none: "names nothing of the household's"},
	"POST /api/categories":              {uncalled: noAnswer, none: "the household's categories"},
	"GET /api/categories/{id}/uses":     {reads: []string{"/api/categories/{category}/uses"}, none: "the household's categories"},
	"PATCH /api/categories/{id}":        {uncalled: noAnswer, none: "the household's categories"},
	"DELETE /api/categories/{id}":       {uncalled: noAnswer, none: "the household's categories"},
	"PATCH /api/merchants":              {uncalled: noAnswer, probes: []probe{{kind: "payee", path: "/api/merchants", body: `{"merchant":"{}","name":"Probe"}`}}},
	"GET /api/purchases/{id}":           {reads: []string{"/api/purchases/{entry}"}, probes: []probe{{kind: "entry", path: "/api/purchases/{}"}}},
	"PUT /api/purchases/{id}/category":  {uncalled: named, probes: []probe{{kind: "entry", path: "/api/purchases/{}/category", body: `{"categoryId":1}`}, {kind: "entry", path: "/api/purchases/{}/category", body: `{}`, bad: true}}},
	"PUT /api/purchases/{id}/excluded":  {uncalled: noAnswer, probes: []probe{{kind: "entry", path: "/api/purchases/{}/excluded", body: `{"excluded":true}`}, {kind: "entry", path: "/api/purchases/{}/excluded", body: `{}`, bad: true}}},
	"PUT /api/purchases/{id}/note":      {uncalled: noAnswer, probes: []probe{{kind: "entry", path: "/api/purchases/{}/note", body: `{"note":"` + walkerNote + `"}`}, {kind: "entry", path: "/api/purchases/{}/note", body: `{}`, bad: true}}},
	"POST /api/purchases/{id}/receipts": {uncalled: named, probes: []probe{{kind: "entry", path: "/api/purchases/{}/receipts", body: "%PDF-1.4 walk %%EOF"}, {kind: "entry", path: "/api/purchases/{}/receipts", body: "walk", bad: true}}},
	"GET /api/purchases/{id}/receipts/{receipt}": {reads: []string{"/api/purchases/{entry}/receipts/{receipt}"}, probes: []probe{
		{kind: "entry", path: "/api/purchases/{}/receipts/{its.receipt}"},
		{kind: "entry", path: "/api/purchases/{}/receipts/{its.receipt}?download"},
		{kind: "receipt", path: "/api/purchases/{own.entry}/receipts/{}"},
	}},
	"DELETE /api/purchases/{id}/receipts/{receipt}": {uncalled: noAnswer, probes: []probe{{kind: "entry", path: "/api/purchases/{}/receipts/{its.receipt}"}, {kind: "receipt", path: "/api/purchases/{own.entry}/receipts/{}"}}},
	"GET /api/banks":                 {reads: []string{"/api/banks", "/api/banks?country=IE"}, none: "takes a country"},
	"DELETE /api/banks/{id}":         {uncalled: noAnswer, probes: []probe{{kind: "connection", path: "/api/banks/{}"}}},
	"POST /api/connect":              {uncalled: "answers an address to go to", probes: []probe{{kind: "connection", path: "/api/connect", body: `{"connection":{}}`}}},
	"GET /api/setup":                 {reads: []string{"/api/setup"}, none: "takes no id"},
	"POST /api/setup/claim":          {uncalled: noAnswer, none: "takes the setup code"},
	"POST /api/setup/admin":          {uncalled: noAnswer, none: "takes a name"},
	"POST /api/setup/done":           {uncalled: noAnswer, none: "takes no id"},
	"GET /api/accounts":              {reads: []string{"/api/accounts"}, none: "takes no id"},
	"GET /api/accounts/{id}":         {reads: []string{"/api/accounts/{account}"}, probes: []probe{{kind: "account", path: "/api/accounts/{}"}}},
	"GET /api/accounts/{id}/entries": {reads: []string{"/api/accounts/{account}/entries"}, probes: []probe{{kind: "account", path: "/api/accounts/{}/entries"}, {kind: "account", path: "/api/accounts/{}/entries?before=2027-01-20"}, {kind: "account", path: "/api/accounts/{}/entries?before=nonsense", bad: true}}},
	"PUT /api/accounts/{id}/viewers": {uncalled: noAnswer, probes: []probe{{kind: "account", path: "/api/accounts/{}/viewers", body: `{"people":[],"was":[],"counted":false,"counts":false}`}, {kind: "account", path: "/api/accounts/{}/viewers", body: `{"people":[],"was":[],"counted":false,"counts":true}`}, {kind: "account", path: "/api/accounts/{}/viewers", body: `{}`, bad: true}}},
	"PUT /api/accounts/{id}/owner":   {uncalled: noAnswer, probes: []probe{{kind: "account", path: "/api/accounts/{}/owner", body: `{"person":1}`}, {kind: "account", path: "/api/accounts/{}/owner", body: `{}`, bad: true}}},
	"PATCH /api/accounts/{id}":       {probes: []probe{{kind: "account", path: "/api/accounts/{}", body: `{"name":"Probe","icon":"bus"}`}, {kind: "account", path: "/api/accounts/{}", body: `{}`, bad: true}}},
	"PATCH /api/cards/{last4}":       {probes: []probe{{kind: "card", path: "/api/cards/{}", body: `{"name":"Probe"}`}}},
	"GET /api/currencies":            {reads: []string{"/api/currencies"}, none: "takes no id"},
	"GET /api/goals":                 {reads: []string{"/api/goals"}, none: "the household's goals"},
	"POST /api/goals":                {none: "adds a goal of the household"},
	"POST /api/goals/plan":           {reads: []string{"/api/goals/plan"}, body: `{"name":"Walk","price":10000}`, none: "a name and figures"},
	"POST /api/goals/settle":         {none: "takes a token of the caller's own, and knows no one else's"},
	"PUT /api/goals/{id}":            {none: "the household's goals and people"},
	"PUT /api/goals/{id}/saving":     {none: "the household's goals"},
	"GET /api/goals/{id}/moves":      {reads: []string{"/api/goals/1/moves"}, none: "the household's goals"},
	"POST /api/goals/{id}/moves":     {none: "the household's goals"},
	"GET /api/goals/{id}/purchases":  {reads: []string{"/api/goals/1/purchases"}, none: "the household's goals"},
	"PUT /api/goals/{id}/bought":     {probes: []probe{{kind: "entry", path: "/api/goals/1/bought", body: `{"purchase":"{}"}`}, {kind: "entry", path: "/api/goals/1/bought", body: `{"purchase":null,"was":{"state":"no-plan","purchase":"{}"}}`}}},
	"DELETE /api/goals/{id}":         {none: "the household's goals"},
	"POST /api/assets":               {uncalled: ownAnswer, none: "adds one's own"},
	"PUT /api/assets/{id}":           {uncalled: noAnswer, probes: []probe{{kind: "asset", path: "/api/assets/{}", body: `{"kind":"cash","name":"Probe","currency":"EUR","amount":100}`}, {kind: "asset", path: "/api/assets/{}", body: `{}`, bad: true}}},
	"DELETE /api/assets/{id}":        {uncalled: noAnswer, probes: []probe{{kind: "asset", path: "/api/assets/{}"}}},
	"PUT /api/assets/{id}/viewers":   {uncalled: noAnswer, probes: []probe{{kind: "asset", path: "/api/assets/{}/viewers", body: `{"people":[],"was":[]}`}, {kind: "asset", path: "/api/assets/{}/viewers", body: `{}`, bad: true}}},
	"GET /api/assets/{id}":           {reads: []string{"/api/assets/{holding}"}, probes: []probe{{kind: "asset", path: "/api/assets/{}"}}},
	"POST /api/assets/{id}/moves": {probes: []probe{
		{kind: "holding", path: "/api/assets/{}/moves", body: `{"moves":[` + walkerMove + `]}`},
		{kind: "holding", path: "/api/assets/{}/moves", body: `{"moves":[` + walkerMove + `],"dry":true}`},
		{kind: "holding", path: "/api/assets/{}/moves", body: `{}`, bad: true},
	}},
	"PUT /api/assets/{id}/moves/{move}": {probes: []probe{
		{kind: "holding", path: "/api/assets/{}/moves/{its.move}", body: `{"move":` + walkerMove + `}`},
		{kind: "holding", path: "/api/assets/{}/moves/{its.move}", body: `{"move":` + walkerMove + `,"dry":true}`},
		{kind: "move", path: "/api/assets/{own.holding}/moves/{}", body: `{"move":` + walkerMove + `}`},
	}},
	"DELETE /api/assets/{id}/moves/{move}": {probes: []probe{
		{kind: "holding", path: "/api/assets/{}/moves/{its.move}", body: `{"dry":false}`},
		{kind: "holding", path: "/api/assets/{}/moves/{its.move}", body: `{"dry":true}`},
		{kind: "move", path: "/api/assets/{own.holding}/moves/{}", body: `{"dry":false}`},
	}},
	"PUT /api/assets/{id}/count": {probes: []probe{
		{kind: "holding", path: "/api/assets/{}/count", body: `{"units":100000000,"day":"2027-02-01"}`},
		{kind: "holding", path: "/api/assets/{}/count", body: `{"units":100000000,"day":"2027-02-01","dry":true}`},
		{kind: "holding", path: "/api/assets/{}/count", body: `{"clear":true}`},
		{kind: "holding", path: "/api/assets/{}/count", body: `{}`, bad: true},
	}},
	"GET /api/tickers":                  {reads: []string{"/api/tickers?q=exa", "/api/tickers?q=sam"}, none: "asks the price source"},
	"GET /api/tickers/price":            {reads: []string{"/api/tickers/price?symbol=EXBF.AMS"}, none: "asks the price source"},
	"GET /api/price-key":                {reads: []string{"/api/price-key"}, none: "takes no id"},
	"PUT /api/price-key":                {uncalled: "answers how the key stands", none: "takes the key"},
	"DELETE /api/price-key":             {uncalled: "answers how the key stands", none: "takes no id"},
	"GET /api/plan":                     {reads: []string{"/api/plan", "/api/plan?of={person}"}, probes: []probe{{kind: "planner", path: "/api/plan?of={}"}}},
	"POST /api/plan/lines":              {uncalled: ownAnswer, probes: []probe{{kind: "account", path: "/api/plan/lines", body: "[" + fmt.Sprintf(lineBody, `,"account":"{}"`) + "]"}}},
	"PUT /api/plan/lines/{id}":          {uncalled: noAnswer, probes: []probe{{kind: "line", path: "/api/plan/lines/{}", body: fmt.Sprintf(lineBody, "")}, {kind: "line", path: "/api/plan/lines/{}", body: `{}`, bad: true}, {kind: "account", path: "/api/plan/lines/{own.line}", body: fmt.Sprintf(lineBody, `,"account":"{}"`)}}},
	"DELETE /api/plan/lines/{id}":       {uncalled: noAnswer, probes: []probe{{kind: "line", path: "/api/plan/lines/{}"}}},
	"GET /api/plan/lines/{id}/payments": {reads: []string{"/api/plan/lines/{line}/payments?due=2027-02-08"}, probes: []probe{{kind: "line", path: "/api/plan/lines/{}/payments?due=2027-02-08"}, {kind: "line", path: "/api/plan/lines/{}/payments?due=2027-02-01"}, {kind: "line", path: "/api/plan/lines/{}/payments?due=nonsense", bad: true}}},
	"PUT /api/plan/lines/{id}/tick":     {uncalled: noAnswer, probes: []probe{{kind: "line", path: "/api/plan/lines/{}/tick", body: dueBody}, {kind: "line", path: "/api/plan/lines/{}/tick", body: `{"due":"2027-02-08","paid":null}`}, {kind: "line", path: "/api/plan/lines/{}/tick", body: `{}`, bad: true}, {kind: "entry", path: "/api/plan/lines/{own.line}/tick", body: `{"due":"2027-02-08","paid":true,"payment":"{}"}`}}},
	"PUT /api/plan/viewers":             {uncalled: noAnswer, none: "people are known to everyone, and the plan is one's own"},
	"GET /api/plan/repeats":             {reads: []string{"/api/plan/repeats"}, none: "takes no id"},
	"/api/":                             {fails: true, reads: []string{"/api/nothing", "/api/accounts/{account}/nothing"}, none: "answers not found"},
}

// toolAnswer is the same for one of Claude's tools. args are every name its input takes, so that a new one
// is noticed; reads and probes are its arguments as JSON.
type toolAnswer struct {
	args   string
	reads  []string
	probes []probe
	none   string
	// uncalled is as a route's.
	uncalled string
}

func toolProbe(kind, args string) probe { return probe{kind: kind, body: args} }

var toolAnswers = map[string]toolAnswer{
	"get_budget":          {reads: []string{`{}`}, none: "takes nothing"},
	"get_period":          {args: "ago", reads: []string{`{}`, `{"ago":1}`, `{"ago":2}`, `{"ago":3}`}, none: "counted accounts only"},
	"list_purchases":      {args: "as excluded from kind mine to", reads: []string{`{}`, `{"from":"2026-01-01"}`}, none: "counted accounts only"},
	"get_purchase":        {args: "id receipt", reads: []string{`{"id":"{entry}"}`}, probes: []probe{toolProbe("entry", `{"id":"{}"}`), toolProbe("entry", `{"id":"{}","receipt":{its.receipt}}`), toolProbe("receipt", `{"id":"{own.entry}","receipt":{}}`)}},
	"what_is_not_counted": {reads: []string{`{}`}, none: "takes nothing"},
	"income_totals":       {args: "from to", reads: []string{`{"from":"2026-01-01"}`}, none: "takes days"},
	"list_categories":     {args: "from to", reads: []string{`{"from":"2026-01-01"}`}, none: "takes days"},
	"find_purchases": {args: "as categories category_id excluded from kind max merchant min mine minimum next no_merchant persons text to uncategorised",
		reads: []string{`{}`, `{"from":"2026-01-01"}`, `{"from":"2026-01-01","text":"e"}`, `{"no_merchant":true}`}, probes: []probe{
			toolProbe("word", `{"text":"{}"}`), toolProbe("payee", `{"text":"{}"}`), toolProbe("payee", `{"merchant":"{}"}`), toolProbe("amount", `{"text":"{}"}`),
		}},
	"list_merchants":                   {args: "from next to", reads: []string{`{"from":"2026-01-01"}`}, none: "takes days"},
	"spending_totals":                  {args: "compare_from compare_to from group_by to", reads: []string{`{"from":"2026-01-01","group_by":"merchant"}`, `{"from":"2026-01-01","group_by":"category"}`, `{"from":"2026-01-01","group_by":"month"}`}, none: "takes days"},
	"who_am_i":                         {reads: []string{`{}`}, none: "takes nothing"},
	"list_regular_payments":            {reads: []string{`{}`}, none: "takes nothing"},
	"list_category_limits":             {reads: []string{`{}`}, none: "takes nothing"},
	"spending_trends":                  {args: "by category_id", reads: []string{`{"by":"week"}`, `{"by":"month"}`}, none: "the household's categories"},
	"spending_overview":                {args: "date range", reads: []string{`{"range":"week"}`, `{"range":"month"}`, `{"range":"week","date":"2027-02-10"}`}, none: "takes a day"},
	"spending_breakdown":               {args: "by range", reads: []string{`{"range":"week","by":"category"}`, `{"range":"week","by":"place"}`, `{"range":"month","by":"category"}`, `{"range":"month","by":"place"}`}, none: "counted accounts only"},
	"preview_budget_change":            {reads: []string{`{"op":"change","first":"beginning","amount":"300.00","every":"weekly"}`, `{"op":"tracking","from":"2027-01-01"}`}, args: "amount day every first from matched new_first op pick", probes: []probe{{kind: "entry", body: `{"op":"add","first":"2027-03-01","matched":true,"every":"weekly","day":1,"pick":"{}"}`, unknown: true}}},
	"read_settings":                    {reads: []string{`{}`}, none: "takes nothing"},
	"list_category_rules":              {reads: []string{`{}`}, none: "takes nothing"},
	"list_accounts":                    {reads: []string{`{}`}, none: "takes nothing"},
	"list_account_transactions":        {args: "account before text", reads: []string{`{"account":"{account}"}`}, probes: []probe{toolProbe("account", `{"account":"{}"}`), toolProbe("account", `{"account":"{}","before":"2027-01-20"}`), {kind: "account", body: `{"account":"{}","before":"nonsense"}`, bad: true}}},
	"find_ticker":                      {args: "text", reads: []string{`{"text":"exa"}`}, none: "asks the price source"},
	"get_plan":                         {args: "of", reads: []string{`{}`, `{"of":{person}}`}, probes: []probe{toolProbe("planner", `{"of":{}}`)}},
	"list_repeating_payments_for_plan": {reads: []string{`{}`}, none: "takes nothing"},
	"list_plan_line_payments":          {args: "due id", reads: []string{`{"id":"{line}","due":"2027-02-08"}`}, probes: []probe{toolProbe("line", `{"id":"{}","due":"2027-02-08"}`), {kind: "line", body: `{"id":"{}","due":"nonsense"}`, bad: true}}},

	"change_budget":                {reads: []string{`{"op":"change","first":"beginning"}`}, args: "amount day every first matched new_first op pick", probes: []probe{{kind: "entry", body: `{"op":"add","first":"2027-03-01","matched":true,"every":"weekly","day":1,"pick":"{}"}`, unknown: true}}},
	"set_tracking_start":           {reads: []string{`{"from":""}`}, args: "from", none: "takes a day"},
	"set_counted_accounts":         {reads: []string{`{"accounts":["` + devbank.Main + `"]}`}, args: "accounts", probes: []probe{{kind: "account", body: `{"accounts":["` + devbank.Main + `","{}"]}`, unknown: true}}},
	"change_my_profile":            {uncalled: ownAnswer, args: "currency name time_zone", none: "one's own"},
	"create_category":              {args: "icon income name", none: "the household's categories"},
	"change_category":              {args: "icon id name", none: "the household's categories"},
	"delete_category":              {args: "id", none: "the household's categories"},
	"set_purchase_categories":      {uncalled: named, args: "category changes purchase_id", probes: []probe{toolProbe("entry", `{"changes":[{"purchase_id":"{}","category":"1"}]}`)}},
	"rename_merchant":              {reads: []string{`{"merchant":"` + countedShop + `","name":""}`}, args: "merchant name", probes: []probe{{kind: "payee", body: `{"merchant":"{}","name":"Probe"}`}}},
	"set_merchant_category":        {uncalled: named, args: "category merchant", probes: []probe{{kind: "payee", body: `{"merchant":"{}","category":"1"}`, keeps: "merchants"}}},
	"set_exclusions":               {uncalled: named, args: "changes excluded id", probes: []probe{toolProbe("entry", `{"changes":[{"id":"{}","excluded":true}]}`)}},
	"set_category_limit":           {args: "amount category every", none: "the household's categories"},
	"remove_category_limit":        {args: "category", none: "the household's categories"},
	"preview_category_rule":        {reads: []string{ruleBody}, args: "amount band category contains id past", probes: []probe{toolProbe("payee", `{"contains":"{}","band":"any","category":1}`)}},
	"create_category_rule":         {args: "amount band category contains past", none: "a text and a category of the household"},
	"update_category_rule":         {args: "amount band category contains id past", none: "the household's rules"},
	"reorder_category_rules":       {args: "ids", none: "the household's rules"},
	"delete_category_rule":         {args: "id", none: "the household's rules"},
	"set_regular_payment_left_out": {uncalled: named, args: "left_out stream", probes: []probe{toolProbe("entry", `{"stream":"{}","left_out":true}`), toolProbe("payee", `{"stream":"{}","left_out":true}`)}},
	"rename_account":               {args: "account icon name", probes: []probe{toolProbe("account", `{"account":"{}","name":"Probe","icon":"bus"}`), {kind: "account", body: `{"account":"{}","icon":"sideways"}`, bad: true}}},
	"rename_card":                  {args: "last4 name", probes: []probe{toolProbe("card", `{"last4":"{}","name":"Probe"}`)}},
	"set_purchase_note":            {uncalled: named, args: "note purchase_id was", probes: []probe{toolProbe("entry", `{"purchase_id":"{}","note":"`+walkerNote+`"}`), toolProbe("entry", `{"purchase_id":"{}","note":"`+walkerNote+`","was":"Another"}`)}},
	"create_receipt_link":          {uncalled: named, args: "name purchase_id sha256 size_bytes", probes: []probe{toolProbe("entry", `{"purchase_id":"{}","name":"Probe"}`), toolProbe("entry", `{"purchase_id":"{}","name":"Probe","size_bytes":10,"sha256":"`+strings.Repeat("a", 64)+`"}`)}},
	"attach_receipt":               {uncalled: named, args: "content kind name purchase_id", probes: []probe{toolProbe("entry", `{"purchase_id":"{}","content":"JVBERi0xLjQgd2FsayAlJUVPRg==","kind":"pdf"}`)}},
	"remove_receipt":               {uncalled: named, args: "purchase_id receipt_id", probes: []probe{toolProbe("entry", `{"purchase_id":"{}","receipt_id":{its.receipt}}`), toolProbe("receipt", `{"purchase_id":"{own.entry}","receipt_id":{}}`)}},
	"copy_receipt_to_app":          {uncalled: named, args: "link purchase_id receipt_id", probes: []probe{toolProbe("entry", `{"purchase_id":"{}","receipt_id":{its.receipt},"link":"https://files.example.com/drop#abcdefghijklmnopqrstuvwxyz"}`), toolProbe("receipt", `{"purchase_id":"{own.entry}","receipt_id":{},"link":"https://files.example.com/drop#abcdefghijklmnopqrstuvwxyz"}`)}},
	"refresh_from_bank":            {none: "takes nothing"},
	"list_goals":                   {reads: []string{`{}`}, none: "takes nothing"},
	"suggest_goal_plan":            {args: "amount name price target", reads: []string{`{"name":"Walk","price":"100.00"}`}, none: "a name and figures"},
	"add_goal":                     {args: "category name note owners price put_in saving target token", none: "the household's categories and people"},
	"change_goal":                  {args: "category id name note owners price saved target was", none: "the household's goals"},
	"set_goal_saving":              {args: "amount id paused resume saving target was", none: "the household's goals"},
	"move_goal_money":              {args: "amount id kind token", none: "the household's goals"},
	"mark_goal_bought":             {args: "id no_purchase purchase state was", probes: []probe{toolProbe("entry", `{"id":1,"purchase":"{}","was":{"state":"no-plan"}}`), toolProbe("entry", `{"id":1,"no_purchase":true,"was":{"state":"no-plan","purchase":"{}"}}`)}},
	"remove_goal":                  {args: "id saved was", none: "the household's goals"},
	"add_asset":                    {uncalled: ownAnswer, args: "amount currency exchange kind name price symbol units", none: "adds one's own"},
	"change_asset":                 {uncalled: named, args: "amount currency exchange id name price symbol units", probes: []probe{toolProbe("asset", `{"id":"{}","name":"Probe"}`)}},
	"remove_asset":                 {uncalled: named, args: "id", probes: []probe{toolProbe("asset", `{"id":"{}"}`)}},
	"get_shares":                   {args: "id", reads: []string{`{"id":"{holding}"}`}, probes: []probe{toolProbe("asset", `{"id":"{}"}`)}},
	"add_share_moves": {args: "addEqual day fee id kind moves preview price units", probes: []probe{
		toolProbe("holding", `{"id":"{}","moves":[{"kind":"buy","day":"2027-02-01","units":"1","price":"1"}]}`),
		toolProbe("holding", `{"id":"{}","moves":[{"kind":"buy","day":"2027-02-01","units":"1","price":"1"}],"preview":true}`),
	}},
	"change_share_move": {args: "day fee id kind move preview price units", probes: []probe{
		toolProbe("holding", `{"id":"{}","move":"{its.move}","units":"2"}`),
		toolProbe("holding", `{"id":"{}","move":"{its.move}","units":"2","preview":true}`),
		toolProbe("move", `{"id":"{own.holding}","move":"{}","units":"2"}`),
	}},
	"remove_share_move": {args: "id move preview", probes: []probe{
		toolProbe("holding", `{"id":"{}","move":"{its.move}"}`),
		toolProbe("holding", `{"id":"{}","move":"{its.move}","preview":true}`),
		toolProbe("move", `{"id":"{own.holding}","move":"{}"}`),
	}},
	"set_share_count": {args: "clear day id preview units", probes: []probe{
		toolProbe("holding", `{"id":"{}","units":"1","day":"2027-02-01"}`),
		toolProbe("holding", `{"id":"{}","units":"1","day":"2027-02-01","preview":true}`),
		toolProbe("holding", `{"id":"{}","clear":true}`),
	}},
	"add_plan_lines":   {uncalled: ownAnswer, args: "account amount by_hand currency every group incoming lines monthday name section start varies weekday words", probes: []probe{toolProbe("account", `{"lines":[{"name":"Probe","amount":"12.00","every":"month","monthday":3,"currency":"EUR","account":"{}"}]}`)}},
	"change_plan_line": {uncalled: named, args: "account amount by_hand currency every group id incoming monthday name section start varies weekday words", probes: []probe{toolProbe("line", `{"id":"{}","name":"Probe"}`), toolProbe("account", `{"id":"{own.line}","account":"{}"}`)}},
	"remove_plan_line": {uncalled: named, args: "id", probes: []probe{toolProbe("line", `{"id":"{}"}`)}},
	"tick_plan_line":   {uncalled: named, args: "amount due id mark payment", probes: []probe{toolProbe("line", `{"id":"{}","due":"2027-02-08","mark":"paid"}`), {kind: "line", body: `{"id":"{}","due":"2027-02-08","mark":"sideways"}`, bad: true}, toolProbe("entry", `{"id":"{own.line}","due":"2027-02-08","mark":"paid","payment":"{}"}`)}},
}

// excuse is a settled case where one person does learn something of another's.
type excuse struct {
	where string // a route or "tool name"; empty for everywhere
	text  string // the value that may show
	why   string
}

// used marks the excuses an answer needed: one that none did would only hide a later leak.
var used = map[excuse]bool{}

var excuses = []excuse{
	{where: "GET /api/tickers", text: "EXBF.AMS", why: "the price source lists it for anyone"},
	{where: "GET /api/tickers", text: "SMEN.DEX", why: "the price source lists it for anyone"},
	{where: "tool find_ticker", text: "EXBF.AMS", why: "the price source lists it for anyone"},
	{where: "tool spending_overview", text: "2027-02-07", why: "the last day of a calendar week, which is named whatever was paid in it"},
	{where: "GET /api/insights", text: "2027-02-07", why: "the last day of a calendar week, which is named whatever was paid in it"},
}

// typed is what two of them call a private account of theirs and a card seen only on a private account.
var typed = map[string]struct{ account, name, icon, card, cardName string }{
	"alex": {devbank.Current, "Ibis sea chest", "gift", "3333", "Zibeline card"},
	"sam":  {devbank.SamsOwn, "Wombat rainy days", "paw", "8642", "Marmot card"},
}

// lockedLog keeps the log, which the app may still be writing when it is read.
type lockedLog struct {
	mu  sync.Mutex
	all strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.all.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.all.String()
}

// secret is one value that would tell the walker something private exists.
type secret struct {
	re    *regexp.Regexp
	value string
	what  string
}

// hidden is what one person keeps from another, by the kind of probe that takes it.
type hidden struct {
	secrets []secret
	ids     map[string][]string
	shared  []string // the ids of a shared plan's lines and of a shared holding, which are among ids
}

type walk struct {
	t      *testing.T
	h      *household
	url    string
	client *http.Client
	people map[string]model.Person
	db     *sql.DB
	// watch is the one connection the store is watched on; version and last are what it saw.
	watch   *sql.Conn
	version int64
	last    map[string]string
	static  []string
	// itsMove is, by holding, one of its purchases or sales.
	itsMove map[string]string
	// itsReceipt is, by purchase, the number of its receipt.
	itsReceipt map[string]string
	// called are the routes and tools asked, and succeeded whether each read or write worked for anyone.
	called, succeeded map[string]bool
}

// apart stands where http.DefaultTransport does for the whole run, so that the test that signs people in
// can run beside the others: the team's host and that test's own banks are answered by its sign-in, which
// reaches nothing, and everything else may reach this machine only.
type apart struct {
	rest   http.RoundTripper
	signed atomic.Pointer[signedIn]
}

type signedIn struct {
	signIn *devaccess.Access
	banks  string // the host its household's banks listen at
}

var transport = &apart{rest: http.DefaultTransport}

func (a *apart) RoundTrip(r *http.Request) (*http.Response, error) {
	if s := a.signed.Load(); s != nil && (r.URL.Host == team || r.URL.Host == s.banks) {
		return s.signIn.RoundTrip(r)
	}
	if ip := net.ParseIP(r.URL.Hostname()); ip == nil || !ip.IsLoopback() {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, fmt.Errorf("a test calls nobody outside this machine, and this was for %s", r.URL.Host)
	}
	return a.rest.RoundTrip(r)
}

func TestMain(m *testing.M) {
	http.DefaultTransport = transport
	os.Exit(m.Run())
}

func TestNoTestCallsOutOfThisMachine(t *testing.T) {
	t.Parallel()
	// A name that never resolves, so that a call let through reaches nobody either.
	resp, err := http.Get("http://elsewhere.invalid/")
	if err == nil {
		_ = resp.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "calls nobody outside this machine") {
		t.Errorf("a call to another host was not refused: %v", err)
	}
}

func TestNothingPrivateReachesAnyoneElse(t *testing.T) {
	t.Parallel()
	signIn, err := devaccess.New(team, audiences)
	if err != nil {
		t.Fatal(err)
	}
	// A client of its own: the walk asks the app and nothing else.
	client := &http.Client{Transport: &http.Transport{}, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	ctx := t.Context()
	dir := t.TempDir()
	logged := &lockedLog{}
	log := slog.New(slog.NewTextHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h, err := prepared(ctx, dir, severalStart, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.close(); err != nil {
			t.Error(err)
		}
	})
	transport.signed.Store(&signedIn{signIn, strings.TrimPrefix(h.bankAddress, "http://")})
	t.Cleanup(func() { transport.signed.Store(nil) })
	if err := severalAccounts(ctx, h); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "budget.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	watch, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })
	w := &walk{t: t, h: h, client: client, db: db, watch: watch, people: map[string]model.Person{}, called: map[string]bool{}, succeeded: map[string]bool{}, itsMove: map[string]string{}, itsReceipt: map[string]string{}}
	for name, email := range map[string]string{"alex": alex, "sam": sam, "jamie": jamie} {
		if w.people[name], err = h.store.PersonByEmail(ctx, email); err != nil {
			t.Fatal(err)
		}
	}
	w.addPrivateThings()
	// Answers are held to each other, and say how long ago the banks were read.
	h.clock.hold(severalStart)
	w.static = staticFiles(t)

	// The walk only ever names what is another's, so nothing may arrive at the app a receipt is copied to.
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("LEAK: a receipt was copied out") }))
	t.Cleanup(other.Close)
	app, err := newApp(parts{
		store: h.store, reader: h.reader, view: h.view, rates: h.rates, prices: h.prices, access: access.New(team, audiences),
		site: site, log: log,
		handover: handover.New(map[string]string{"https://files.example.com/drop#": other.URL + "/drop"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(signIn.Front(app, alex))
	t.Cleanup(server.Close)
	w.url = server.URL

	w.addLineOnThirdAccount()

	routes := routesOf(web.Routes())
	w.everyRouteHasAnAnswer(routes)
	tools := w.listTools()
	w.everyToolHasAnAnswer(tools)
	if t.Failed() {
		return
	}

	shown := map[string]bool{}
	sessions, hidden, knows := map[string]*sdk.ClientSession{}, map[string]hidden{}, map[string]known{}
	names := []string{"alex", "sam", "jamie"}
	for _, name := range names {
		sessions[name], hidden[name], knows[name] = w.connect(name), w.hiddenFrom(name), w.knownTo(name)
		w.readAll(name, sessions[name], knows[name], routes, func(where, asked string, a answer) {
			w.search(name, where, asked, a, hidden[name])
			for _, v := range []string{typed[name].name, typed[name].cardName} {
				shown[v] = shown[v] || strings.Contains(a.all, v)
			}
		})
		w.searchPushes(name, hidden[name])
		w.probeRoutes(name, hidden[name], knows[name], routes)
		w.probeTools(name, sessions[name], hidden[name], knows[name])
	}
	for _, name := range names {
		w.unmoved(name, sessions[name], knows[name], routes)
	}
	// Last, as these change the household.
	for _, name := range names {
		w.writes(name, sessions[name], hidden[name], knows[name])
	}
	w.everyWriteWasSearched(routes, tools)
	server.Close()
	lines := logged.String()
	if !strings.Contains(lines, "/api/cards/") {
		t.Error("the log holds none of the renaming, so searching it proves nothing")
	}
	for name, own := range typed {
		for _, v := range []string{own.name, own.cardName} {
			if !shown[v] {
				t.Errorf("%s is never shown %q, so keeping it from others proves nothing", name, v)
			}
			if strings.Contains(lines, v) {
				t.Errorf("LEAK: the log holds %s's %q", name, v)
			}
		}
	}
	for _, what := range slices.Sorted(maps.Keys(w.succeeded)) {
		if !w.succeeded[what] {
			t.Errorf("%s succeeded for no one, so its answers prove nothing", what)
		}
	}
	for _, e := range excuses {
		if !used[e] {
			t.Errorf("no answer needs the excuse for %q at %q (%s): take it out", e.text, e.where, e.why)
		}
	}
}

// routesOf reads the patterns a ServeMux holds, which it has no way of listing. Every pattern is in its
// index of conflicts; a change to the standard library that moves them shows as routes that have gone.
func routesOf(mux *http.ServeMux) []string {
	var out []string
	add := func(list reflect.Value) {
		for i := range list.Len() {
			out = append(out, list.Index(i).Elem().FieldByName("str").String())
		}
	}
	index := reflect.ValueOf(mux).Elem().FieldByName("index")
	add(index.FieldByName("multis"))
	for it := index.FieldByName("segments").MapRange(); it.Next(); {
		add(it.Value())
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (w *walk) everyRouteHasAnAnswer(routes []string) {
	for _, r := range routes {
		a, ok := routeAnswers[r]
		switch {
		case !ok:
			w.t.Errorf("the route %q has no answer in the walk: add it to routeAnswers, with the addresses it is read at and the probes for every id it takes, or why it takes none", r)
		case strings.HasPrefix(r, "GET ") && len(a.reads) == 0:
			w.t.Errorf("the route %q is read by no one: give routeAnswers[%[1]q] the addresses in reads", r)
		case a.none == "" && len(a.probes) == 0:
			w.t.Errorf("the route %q has no probes and no reason for having none: add to routeAnswers[%[1]q]", r)
		}
	}
	for r := range routeAnswers {
		if !slices.Contains(routes, r) {
			w.t.Errorf("routeAnswers has %q, which the app no longer registers, or routesOf no longer reads", r)
		}
	}
}

func (w *walk) everyToolHasAnAnswer(tools []*sdk.Tool) {
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Name)
		a, ok := toolAnswers[tool.Name]
		if !ok {
			w.t.Errorf("the tool %q has no answer in the walk: add it to toolAnswers, with its arguments, reads, and the probes for every id it takes, or why it takes none", tool.Name)
			continue
		}
		args := schemaNames(tool.InputSchema)
		slices.Sort(args)
		want := strings.Fields(a.args)
		slices.Sort(want)
		if got := slices.Compact(args); !slices.Equal(got, want) {
			w.t.Errorf("the tool %q takes %q and the walk knows %q: add probes to toolAnswers[%[1]q] for any that names something, and list it in args", tool.Name, got, want)
		}
		if tool.Annotations.ReadOnlyHint && len(a.reads) == 0 {
			w.t.Errorf("the tool %q reads and the walk never calls it: give toolAnswers[%[1]q] its reads", tool.Name)
		}
		if a.none == "" && len(a.probes) == 0 {
			w.t.Errorf("the tool %q has no probes and no reason for having none", tool.Name)
		}
	}
	for name := range toolAnswers {
		if !slices.Contains(names, name) {
			w.t.Errorf("toolAnswers has %q, which the app no longer offers", name)
		}
	}
}

// schemaNames are every property an input schema takes, however deep.
func schemaNames(schema any) []string {
	var out []string
	var visit func(any)
	visit = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				for name, p := range props {
					out = append(out, name)
					visit(p)
				}
			}
			visit(v["items"])
		}
	}
	visit(schema)
	return out
}

// addPrivateThings gives everyone something private with values that cannot turn up by chance, beside what
// the household already has.
func (w *walk) addPrivateThings() {
	t, h, ctx := w.t, w.h, w.t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(query string, args ...any) {
		t.Helper()
		res, err := w.db.ExecContext(ctx, query, args...)
		check(err)
		if n, _ := res.RowsAffected(); n != 1 {
			t.Fatalf("%q changed %d rows", query, n)
		}
	}
	// Names and balances of the accounts no one else is meant to know of, as the bank might have called them.
	for _, a := range []struct {
		hash, name string
		balance    int64
	}{
		{devbank.Pocket, "Quillon household pot", 214_060},
		{devbank.Current, "Tansy everyday", 212_417},
		{devbank.Savings, "Heron nest egg", 620_043},
		{devbank.Dollars, "Vellum dollars", 918_273},
		{devbank.CreditCard, "Cobalt charge card", 731_429},
		{devbank.SamsOwn, "Sorrel pocket money", 481_973},
	} {
		run("UPDATE accounts SET name = ?1, balance = ?2, shown_balance = ?2 WHERE hash = ?3", a.name, a.balance, a.hash)
	}
	// The household's own words and round amounts are everyday ones, which categories and the page's own
	// files use too. Each kind of amount gets an ending of its own, so that no two become the same secret.
	for _, query := range []string{
		"UPDATE plan_lines SET name = 'Larkspur ' || name, section = iif(section = '', '', 'Larkspur ' || section), grp = iif(grp = '', '', 'Larkspur ' || grp)",
		"UPDATE plan_lines SET amount = amount * 100 + 37",
		"UPDATE assets SET name = 'Larkspur ' || name, amount = amount * 100 + 53",
		"UPDATE entries SET amount = amount * 100 + 71 WHERE account IN (SELECT hash FROM accounts WHERE counts = 0)",
		`UPDATE entries SET creditor_name = iif(creditor_name = '', '', 'Larkspur ' || creditor_name),
			debtor_name = iif(debtor_name = '', '', 'Larkspur ' || debtor_name), text = replace(text, '["', '["Larkspur ')
			WHERE account IN (SELECT hash FROM accounts WHERE counts = 0)`,
	} {
		_, err := w.db.ExecContext(ctx, query)
		check(err)
	}
	// One entry of each, with words and an amount of its own.
	for i, account := range []string{devbank.Pocket, devbank.Current, devbank.Savings, devbank.Dollars, devbank.CreditCard, devbank.SamsOwn} {
		payee := []string{"Osprey Cartographers", "Fennel Glassworks", "Juniper Bellfoundry", "Teasel Ropemakers", "Sable Lanternry", "Ferncombe Nursery"}[i]
		amount := 61_937 + i*1_013
		text := fmt.Sprintf("Order %s of %s", strings.ToUpper(payee[:3])+"-"+strconv.Itoa(770_000+i*311), payee)
		run(`UPDATE entries SET amount = ?, text = ?,
			creditor_name = CASE creditor_name WHEN '' THEN '' ELSE ? END, debtor_name = CASE debtor_name WHEN '' THEN '' ELSE ? END
			WHERE rowid = (SELECT max(rowid) FROM entries WHERE account = ?)`, amount, `["`+text+`"]`, payee, payee, account)
	}

	// One of Sam's own purchases was paid with a card nobody else's account has seen.
	run("UPDATE entries SET card_last4 = ?, card_network = 'MASTERCARD', kind = 'CARD_PAYMENT' WHERE rowid = (SELECT max(rowid) FROM entries WHERE account = ?)",
		typed["sam"].card, devbank.SamsOwn)
	for who, own := range typed {
		check(h.store.NameAccount(ctx, w.people[who], own.account, own.name))
		check(h.store.SetAccountIcon(ctx, w.people[who], own.account, own.icon))
		check(h.store.NameCard(ctx, own.card, own.cardName))
	}

	admin, member, third := w.people["alex"], w.people["sam"], w.people["jamie"]
	w.addShares()
	for _, a := range []struct {
		who model.Person
		in  model.AssetInput
	}{
		{admin, model.AssetInput{Kind: model.AssetCash, Name: "Larkspur strongbox", Currency: "EUR", Amount: 839_117}},
		{member, model.AssetInput{Kind: model.AssetCash, Name: "Marigold tin", Currency: "EUR", Amount: 773_119}},
		{member, model.AssetInput{Kind: model.AssetShares, Name: "Nettle Orchard Holdings", Currency: "EUR", Counted: 1_739_000_000, Price: 27_913_000}},
		{third, model.AssetInput{Kind: model.AssetCash, Name: "Bramble jar", Currency: "EUR", Amount: 662_413}},
	} {
		checked, err := h.view.CheckAsset(ctx, a.who, a.in)
		check(err)
		_, err = h.store.AddAsset(ctx, a.who, checked)
		check(err)
	}
	for _, p := range []struct {
		who  model.Person
		line model.PlanLine
		paid model.Cents
	}{
		{member, model.PlanLine{Name: "Tin whistle lessons", Amount: 91_347, Currency: "EUR", Every: model.EveryMonth, Monthday: 8, Section: "Sorrel section", Words: "Thistle tutor", Account: devbank.SamsOwn}, 90_211},
		{third, model.PlanLine{Name: "Kestrel fencing club", Amount: 58_219, Currency: "EUR", Every: model.EveryMonth, Monthday: 8, Section: "Kestrel section"}, 57_131},
	} {
		ids, err := h.store.AddPlanLines(ctx, p.who, []model.PlanLine{p.line})
		check(err)
		paid := true
		check(h.store.TickPlanLine(ctx, p.who, ids[0], "2027-02-08", &paid, &p.paid, "", ""))
	}
	// The goal the walk names by its id.
	goal, err := h.view.AddGoal(ctx, member, model.NewGoal{GoalDetails: model.GoalDetails{Name: "Canoe", Price: 90000}, Token: "goal-of-a-made-up-save"})
	check(err)
	if goal.After == nil || goal.After.ID != 1 {
		t.Fatalf("the walk's goal is %+v, not goal 1", goal.After)
	}
	check(h.store.SavePicture(ctx, member.ID, []byte("a picture")))
	// One plan is shared, with the person who sees the least.
	check(h.store.SetPlanViewers(ctx, member, []int64{third.ID}))
	for _, n := range []struct{ account, note string }{
		{devbank.Current, "Ledger note about the walnut dresser"},
		{devbank.SamsOwn, "Ledger note about the beeswax candles"},
	} {
		var key string
		check(w.db.QueryRowContext(ctx, "SELECT key FROM entries WHERE account = ? ORDER BY rowid LIMIT 1", n.account).Scan(&key))
		id := model.Entry{Account: n.account, Key: key}.ID()
		check(h.store.SetNote(ctx, id, n.note))
		added, _, err := h.store.AddReceipt(ctx, id, model.NewReceipt{Image: []byte("%PDF-1.4 receipt for " + n.note)})
		check(err)
		w.itsReceipt[id] = strconv.FormatInt(added.ID, 10)
	}
}

// addShares gives each person shares with purchases, Alex's with a sale, a count and a price history as well, shared
// with Sam alone. Their days are Saturdays long past, which no close and nothing else in the household falls on.
func (w *walk) addShares() {
	t, h, ctx := w.t, w.h, w.t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	buy := func(day model.Date, units model.Units, price model.Micros, fee model.Cents) model.ShareMove {
		return model.ShareMove{Kind: model.MoveBuy, Day: day, Units: units, Price: price, Fee: fee}
	}
	sell := func(day model.Date, units model.Units, price model.Micros, fee model.Cents) model.ShareMove {
		return model.ShareMove{Kind: model.MoveSell, Day: day, Units: units, Price: price, Fee: fee}
	}
	keep := func(who model.Person, in model.AssetInput, moves ...model.ShareMove) string {
		checked, err := h.view.CheckAsset(ctx, who, in)
		check(err)
		id, err := h.store.AddAsset(ctx, who, checked)
		check(err)
		made, err := h.view.AddMoves(ctx, who, id, moves, false, false)
		check(err)
		w.itsMove[id] = made.Added[0]
		return id
	}
	shares := func(name string, counted model.Units, price model.Micros) model.AssetInput {
		return model.AssetInput{Kind: model.AssetShares, Name: name, Currency: "EUR", Counted: counted, Price: price}
	}
	keep(w.people["sam"], shares("Quartz Meadow Shares", 1_739_110_000, 27_913_000),
		buy("2024-04-13", 628_170_000, 22_718_300, 12_61), sell("2025-05-17", 143_590_000, 41_334_700, 0))
	keep(w.people["jamie"], shares("Quince Yard Shares", 1_127_430_000, 20_913_700), buy("2024-05-18", 317_290_000, 17_829_100, 0))

	const symbol = "HZLG.DEX"
	fund := shares(samsFund, 2_317_190_000, 0)
	fund.Symbol, fund.Exchange = symbol, "Frankfurt"
	id := keep(w.people["alex"], fund,
		buy("2024-03-16", 731_940_000, 31_415_900, 13_79), buy("2024-07-20", 518_370_000, 34_271_800, 0),
		sell("2025-02-15", 261_830_000, 39_114_700, 11_83), buy("2025-08-23", 444_710_000, 36_552_300, 0),
		buy("2025-12-20", 192_830_000, 41_091_700, 0))
	_, err := h.view.SetCount(ctx, w.people["alex"], id, fund.Counted, "2025-11-15", false)
	check(err)
	check(h.store.SetAssetViewers(ctx, w.people["alex"], id, []int64{w.people["sam"].ID}))
	now := h.clock.now()
	check(h.store.SavePrice(ctx, model.PriceRow{
		Listing: model.Listing{Symbol: symbol, Name: "Hazel Grove Fund", Exchange: "Frankfurt", Currency: "EUR"},
		Price:   47_291_300, Day: "2027-02-09", AskedAt: now, AnsweredAt: now,
	}))
	var closes []model.Close
	month := time.Date(2023, time.December, 1, 0, 0, 0, 0, time.UTC)
	for i := range 38 {
		day := workingDayBefore(model.DateOf(month.AddDate(0, i+1, 0)))
		closes = append(closes, model.Close{Day: day, Price: model.Micros(28_000_000 + i*531_100)})
	}
	due, err := h.store.HistoryDue(ctx, now)
	check(err)
	i := slices.IndexFunc(due, func(l model.HistoryLook) bool { return l.Asset == id })
	if i < 0 {
		t.Fatal("no history is due for the shared fund")
	}
	check(h.store.SaveWeekly(ctx, due[i], closes, now))
	check(h.store.SaveMonthly(ctx, due[i], closes, now))
}

// thirdDay is the day of a payment on a third person's account, which fits a line of the shared plan.
const thirdDay = "2027-02-07"

// addLineOnThirdAccount gives the shared plan something to hide: a line on Alex's account that Sam, its
// maker, may see and Jamie, its viewer, may not.
func (w *walk) addLineOnThirdAccount() {
	t := w.t
	t.Helper()
	res, err := w.db.ExecContext(t.Context(), `UPDATE entries SET booking_date = ?1, value_date = ?1, transaction_date = iif(transaction_date = '', '', ?1)
		WHERE rowid = (SELECT max(rowid) FROM entries WHERE account = ?2)`, thirdDay, samsViewing)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("moving the payment changed %d rows", n)
	}
	body := `[{"name":"Pelican studio sublet","incoming":true,"amount":64950,"currency":"USD","varies":true,"every":"month","monthday":4,"account":"` + samsViewing + `"}]`
	if a := w.do("sam", "POST", "/api/plan/lines", body); a.status >= http.StatusBadRequest {
		t.Fatalf("adding the line: %d %s", a.status, a.all)
	}
	if a := w.do("sam", "GET", "/api/plan", ""); !strings.Contains(a.all, `"day":"`+thirdDay+`"`) {
		t.Fatalf("the payment does not tick its maker's line, so there is nothing to hide: %s", a.all)
	}
}

// Who may see what, written out rather than asked of the gate that is on trial: the Main account counts,
// and Alex has ticked Sam on the dollar savings, on the tenge cash and on the shares of one fund.
const (
	sharedAccount = devbank.Main
	samsViewing   = devbank.Dollars
	samsCash      = "Larkspur Cash, tenge"
	samsFund      = "Larkspur Hazel Grove Fund"
)

// sharedPlan says the owner's plan is one the walker is shown.
func (w *walk) sharedPlan(walker string, owner model.Person) bool {
	return walker == "jamie" && owner.ID == w.people["sam"].ID
}

func (w *walk) mayNotSee(walker string, owner model.Person, account, asset string) bool {
	if owner.ID == w.people[walker].ID {
		return false
	}
	if walker == "sam" && (account == samsViewing || asset == samsCash || asset == samsFund) {
		return false
	}
	return true
}

// hiddenFrom gathers, from the store as each owner sees it, what the walker must not learn.
func (w *walk) hiddenFrom(walker string) hidden {
	t, h, ctx := w.t, w.h, w.t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	out := hidden{ids: map[string][]string{}}
	seen := map[string]bool{}
	text := func(what, value string) {
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		out.secrets = append(out.secrets, secret{re: asWords(value), value: value, what: what})
	}
	amount := func(what string, c int64) {
		if c < 0 {
			c = -c
		}
		if c == 0 {
			return
		}
		major := fmt.Sprintf("%d.%02d", c/100, c%100)
		for _, v := range []string{strconv.FormatInt(c, 10), major, grouped(major)} {
			text(what, v)
		}
	}
	id := func(kind, what, value string) {
		out.ids[kind] = append(out.ids[kind], value)
		text(what, value)
	}

	cards, err := h.store.CardNames(ctx)
	check(err)
	// Not secrets, but a member may rename no card, seen or not.
	if walker == "sam" {
		out.ids["card"] = append(out.ids["card"], devbank.SamCard)
	}
	banksKnown := map[string]bool{}
	var banksHidden []string
	for name, owner := range w.people {
		accounts, err := h.store.SeenAccounts(ctx, owner)
		check(err)
		for _, a := range accounts {
			if !a.Mine {
				continue
			}
			bank := a.Approval.Bank.Name
			if a.Hash == sharedAccount || !w.mayNotSee(walker, owner, a.Hash, "") {
				banksKnown[bank] = true
				continue
			}
			banksHidden = append(banksHidden, bank)
			if walker != "alex" {
				out.ids["connection"] = append(out.ids["connection"], strconv.FormatInt(a.Connection, 10))
			}
			what := fmt.Sprintf("%s's account %s", name, a.Name)
			id("account", what, a.Hash)
			text(what+", its name", a.Name)
			text(what+", its given name", a.Given)
			if a.Given != "" {
				out.ids["word"] = append(out.ids["word"], a.Given)
			}
			number := a.Number()
			text(what+", its number", number)
			if len(number) >= 4 {
				text(what+", its ending", number[len(number)-4:])
			}
			amount(what+", its balance", int64(a.Amount))
			entries, err := h.store.SeenEntries(ctx, owner, []model.AccountSpan{{Account: a.Hash}})
			check(err)
			if len(entries) == 0 {
				continue
			}
			for _, e := range entries {
				on := what + ", a transaction"
				// Probed with its own receipt, and that receipt through another purchase.
				if receipt, ok := w.itsReceipt[e.ID()]; ok {
					out.ids["entry"] = append(out.ids["entry"], e.ID())
					out.ids["receipt"] = append(out.ids["receipt"], receipt)
				}
				if last4 := e.Card.Last4; last4 != "" {
					out.ids["card"] = append(out.ids["card"], last4)
					text(on+"'s card's name", cards[last4])
				}
				text(on+"'s id", e.ID())
				text(on+"'s reference", e.Reference)
				for _, payee := range []string{e.Creditor.Name, e.Debtor.Name} {
					text(on+"'s other side", payee)
				}
				for _, line := range e.Text {
					text(on+"'s words", line)
				}
				amount(on+"'s amount", int64(e.Amount))
				if e.Note != "" {
					text(on+"'s note", e.Note)
				}
			}
			newest := entries[len(entries)-1]
			out.ids["entry"] = append(out.ids["entry"], newest.ID())
			if name := cmp.Or(newest.Creditor.Name, newest.Debtor.Name); name != "" {
				out.ids["payee"] = append(out.ids["payee"], name)
				out.ids["word"] = append(out.ids["word"], a.Name)
				out.ids["amount"] = append(out.ids["amount"], fmt.Sprintf("%d.%02d", newest.Amount/100, newest.Amount%100))
			}
		}

		assets, err := h.store.Assets(ctx, owner)
		check(err)
		listed, err := h.view.Assets(ctx, owner)
		check(err)
		for _, a := range assets {
			if a.Owner != owner.ID || !w.mayNotSee(walker, owner, "", a.Name) {
				continue
			}
			what := fmt.Sprintf("%s's %s", name, a.Name)
			id("asset", what, a.ID)
			text(what+", its name", a.Name)
			text(what+", its symbol", a.Symbol)
			amount(what+", its amount", int64(a.Amount))
			if a.Counted > 0 {
				text(what+", its units", strconv.FormatInt(int64(a.Counted), 10))
			}
			if a.Symbol == "" {
				amount(what+", its price", int64(a.Price)/10_000)
			}
			for _, row := range listed.Assets {
				if row.ID == a.ID && row.Worth != nil {
					amount(what+", its worth", int64(*row.Worth))
				}
			}
			out.ids["word"] = append(out.ids["word"], a.Name)
		}

		// Of shares, what is only the owner's is kept from those they are shared with as much as from the rest.
		for _, a := range assets {
			if a.Owner != owner.ID || a.Kind != model.AssetShares || owner.ID == w.people[walker].ID {
				continue
			}
			page, err := w.h.view.Holding(ctx, owner, a.ID)
			check(err)
			if len(page.Own.Moves) == 0 {
				continue
			}
			what := fmt.Sprintf("%s's %s", name, a.Name)
			id("holding", what, a.ID)
			// Whoever it is shared with is meant to have its id, its units and its worth.
			if !w.mayNotSee(walker, owner, "", a.Name) {
				out.shared = append(out.shared, a.ID)
				out.secrets = slices.DeleteFunc(out.secrets, func(s secret) bool { return s.value == a.ID })
			}
			number := func(what string, n int64, shift, least int) {
				if n == 0 {
					return
				}
				text(what, strconv.FormatInt(n, 10))
				// As a decimal, with at least that many places.
				v := fmt.Sprintf("%d.%0*d", n/int64(math.Pow10(shift)), shift, n%int64(math.Pow10(shift)))
				for strings.HasSuffix(v, "0") && len(v)-strings.Index(v, ".")-1 > least {
					v = strings.TrimSuffix(v, "0")
				}
				text(what, strings.TrimSuffix(v, "."))
			}
			money := func(what string, c *model.Cents) {
				if c != nil {
					amount(what, int64(*c))
				}
			}
			own := page.Own
			for _, m := range own.Moves {
				on := what + ", a " + string(m.Kind)
				id("move", on+"'s id", m.ID)
				text(on+"'s day", string(m.Day))
				number(on+"'s units", int64(m.Units), 8, 0)
				number(on+"'s price", int64(m.Price), 6, 2)
				amount(on+"'s fee", int64(m.Fee))
				money(on+"'s cost", m.Paid)
				money(on+"'s growth in money", m.Grown)
				money(on+"'s result", m.Made)
			}
			if own.Count != nil && a.CountedOn != model.DateOf(w.h.clock.now()) {
				text(what+", the count's day", string(own.Count.Day))
				number(what+", the count", int64(own.Count.Units), 8, 0)
			}
			number(what+", its units with no date", int64(own.Undated), 8, 0)
			money(what+", what was paid", own.Paid)
			money(what+", its growth in money", own.Grown)
			money(what+", what sales made", own.Made)
			money(what+", its undated worth", own.UndatedWorth)
			if own.Growth != nil {
				if *own.Growth%100 == 0 {
					t.Fatalf("%s: a growth of %d hundredths of a percent is too common to search for; change the sample's price", what, *own.Growth)
				}
				amount(what+", its growth", *own.Growth)
				// Signed, as Claude writes it: the bare tenth turns up in the icons' coordinates.
				text(what+", its growth to a tenth", fmt.Sprintf("%+.1f", float64(*own.Growth)/100))
			}
			for _, p := range slices.Concat(page.Years, page.Months) {
				money(what+", money of "+p.Key, p.Money)
			}
		}

		plan, err := h.store.Plan(ctx, owner, owner.ID)
		check(err)
		if owner.ID == w.people[walker].ID || len(plan.Lines) == 0 {
			continue
		}
		if w.sharedPlan(walker, owner) {
			// Settled: a shared plan tells its lines' names, headings, amounts and days, and the amounts its
			// maker typed as paid. The words that find a payment stay the maker's.
			for _, l := range plan.Lines {
				text(name+"'s words for a shared line", l.Words)
				// Not secrets, but still not the viewer's to change.
				out.ids["line"] = append(out.ids["line"], l.ID)
				out.shared = append(out.shared, l.ID)
			}
			continue
		}
		out.ids["planner"] = append(out.ids["planner"], strconv.FormatInt(owner.ID, 10))
		for _, l := range plan.Lines {
			what := fmt.Sprintf("%s's plan line %s", name, l.Name)
			id("line", what, l.ID)
			text(what+", its name", l.Name)
			text(what+", its section", l.Section)
			text(what+", its group", l.Group)
			text(what+", its words", l.Words)
			amount(what+", its amount", int64(l.Amount))
		}
		for _, tick := range plan.Ticks {
			if tick.Amount != nil {
				amount(name+"'s tick", int64(*tick.Amount))
			}
		}
	}
	if walker == "jamie" {
		text("the day of a payment on a third person's account", thirdDay)
	}
	for _, bank := range banksHidden {
		if !banksKnown[bank] {
			text("a bank known only through another's account", bank)
		}
	}
	for _, kind := range []string{"account", "entry", "asset", "line", "planner", "payee", "word", "amount", "card", "holding", "move", "receipt"} {
		slices.Sort(out.ids[kind])
		out.ids[kind] = slices.Compact(out.ids[kind])
		if len(out.ids[kind]) == 0 {
			t.Errorf("nothing of the kind %q is hidden from %s, so the probes for it prove nothing", kind, walker)
		}
	}
	slices.Sort(out.ids["connection"])
	out.ids["connection"] = slices.Compact(out.ids["connection"])
	return out
}

// asWords finds a value standing on its own: not inside a longer number or word.
func asWords(v string) *regexp.Regexp {
	before, after := `(?:^|[^\p{L}\p{N}])`, `(?:$|[^\p{L}\p{N}])`
	if !strings.ContainsFunc(v, unicode.IsLetter) {
		before, after = `(?:^|[^\p{L}\p{N}.])`, `(?:$|[^\p{L}\p{N}.]|\.(?:$|[^\p{N}]))`
	}
	return regexp.MustCompile(`(?i)` + before + regexp.QuoteMeta(v) + after)
}

func grouped(major string) string {
	whole, frac, _ := strings.Cut(major, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return whole + "." + frac
}

// fake is a made-up value of the same shape as a real one.
func fake(v string) string {
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return strconv.FormatInt(n+987_000, 10)
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return '0' + (r-'0'+3)%10
		case r >= 'a' && r <= 'z':
			return 'a' + (r-'a'+13)%26
		case r >= 'A' && r <= 'Z':
			return 'A' + (r-'A'+13)%26
		}
		return r
	}, v)
}

// leaks lists the secrets an answer holds that no excuse covers.
func leaks(walker, where, answer string, secrets []secret) []string {
	var out []string
	lower := strings.ToLower(answer)
	for _, s := range secrets {
		if !strings.Contains(lower, strings.ToLower(s.value)) || !s.re.MatchString(answer) {
			continue
		}
		excused := slices.ContainsFunc(excuses, func(e excuse) bool {
			ok := (e.where == "" || e.where == where) && e.text == s.value
			if ok {
				used[e] = true
			}
			return ok
		}) || adminKnows(walker, where, s)
		if !excused {
			i := s.re.FindStringIndex(answer)
			out = append(out, fmt.Sprintf("%s (%q) in …%s…", s.what, s.value, answer[max(0, i[0]-80):min(len(answer), i[1]+40)]))
		}
	}
	return out
}

// adminKnows is the settled exception for the admin, who in Settings, and in setup's copy of the same
// choice, sees the name and the owner of every linked account, never its balance, digits beyond that name or entries.
func adminKnows(walker, where string, s secret) bool {
	return walker == "alex" && (where == "GET /api/settings" || where == "GET /api/setup") &&
		(strings.HasSuffix(s.what, ", its name") && strings.Contains(s.what, "'s account ") ||
			strings.Contains(s.what, "'s account ") && !strings.Contains(s.what, ", "))
}

type answer struct {
	status int
	all    string // headers and body
}

func (w *walk) do(walker, method, path, body string) answer {
	t := w.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, w.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "dev-as", Value: w.people[walker].Email})
	switch {
	case strings.HasPrefix(body, "%PDF"):
		req.Header.Set("Content-Type", "application/pdf")
	case body == "walk":
		req.Header.Set("Content-Type", "text/plain")
	case body != "":
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := w.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, name := range slices.Sorted(maps.Keys(res.Header)) {
		// A time and a length are numbers that would match an amount by chance.
		if name != "Date" && name != "Content-Length" {
			fmt.Fprintf(&all, "%s: %s\n", name, strings.Join(res.Header[name], ", "))
		}
	}
	all.Write(got)
	a := answer{res.StatusCode, all.String()}
	w.unbroken(walker+": "+method+" "+path, a)
	return a
}

// unbroken fails on an error, which two askings would share and so pass for a refusal or an answer.
func (w *walk) unbroken(asked string, a answer) {
	if a.status >= http.StatusInternalServerError || a.status == -1 || a.status == -2 && strings.Contains(a.all, `"code":"internal"`) {
		w.t.Errorf("%s failed: %d %s", asked, a.status, a.all)
	}
}

// known is what the walker can name: the values a read's placeholders stand for.
type known map[string][]string

func (w *walk) knownTo(walker string) known {
	t := w.t
	t.Helper()
	k := known{"file": w.static}
	get := func(path string, into any) {
		t.Helper()
		a := w.do(walker, "GET", path, "")
		_, body, _ := strings.Cut(a.all, "{")
		if a.status != http.StatusOK || json.Unmarshal([]byte("{"+body), into) != nil {
			t.Fatalf("%s reading %s: %d %s", walker, path, a.status, a.all)
		}
	}
	var accounts model.AccountsPage
	get("/api/accounts", &accounts)
	for _, a := range accounts.Accounts {
		k["account"] = append(k["account"], a.ID)
		var page model.AccountEntries
		get("/api/accounts/"+url.PathEscape(a.ID)+"/entries", &page)
		for _, e := range page.Entries {
			k["entry"] = append(k["entry"], e.ID)
		}
	}
	var month model.PlanMonth
	get("/api/plan", &month)
	for _, l := range month.Lines {
		k["line"] = append(k["line"], l.ID)
		// The one the walker's ticks are tried on falls due on the day the probes name.
		if l.Every == model.EveryMonth && l.Monthday == 8 {
			k["own.line"] = []string{l.ID}
		}
	}
	// A shared plan is read, and so are its lines' payments.
	if walker == "jamie" {
		var theirs model.PlanMonth
		get("/api/plan?of="+strconv.FormatInt(w.people["sam"].ID, 10), &theirs)
		for _, l := range theirs.Lines {
			k["line"] = append(k["line"], l.ID)
		}
	}
	for _, a := range accounts.Assets {
		if a.Kind != model.AssetShares {
			continue
		}
		k["holding"] = append(k["holding"], a.ID)
		if a.Mine {
			// A page's closes are written as pairs, which its own type does not read back.
			var page struct {
				Own struct{ Moves []struct{ ID string } }
			}
			get("/api/assets/"+a.ID, &page)
			if len(page.Own.Moves) > 0 {
				k["own.holding"], k["own.move"] = []string{a.ID}, []string{page.Own.Moves[0].ID}
			}
		}
	}
	for _, p := range w.people {
		k["person"] = append(k["person"], strconv.FormatInt(p.ID, 10))
	}
	k["category"] = []string{"1", "2"}
	k["receipt"] = slices.Sorted(maps.Values(w.itsReceipt))
	if len(k["entry"]) == 0 || len(k["account"]) == 0 || len(k["own.line"]) == 0 || len(k["own.holding"]) == 0 {
		t.Fatalf("%s knows too little to walk with: %d accounts, %d entries, %d lines", walker, len(k["account"]), len(k["entry"]), len(k["line"]))
	}
	k["own.entry"] = k["entry"][:1]
	return k
}

var placeholder = regexp.MustCompile(`\{(account|entry|line|holding|person|category|receipt|file)\}`)

// expand gives a template once for each known value of its placeholders.
func (k known) expand(template string) []string {
	m := placeholder.FindStringSubmatch(template)
	if m == nil {
		return []string{template}
	}
	var out []string
	for _, v := range k[m[1]] {
		if m[1] != "file" {
			v = url.PathEscape(v)
		}
		out = append(out, k.expand(strings.Replace(template, m[0], v, 1))...)
	}
	return out
}

// readAll asks every read as the walker, and hands each answer on with where it came from and what was asked.
func (w *walk) readAll(walker string, s *sdk.ClientSession, k known, routes []string, see func(where, asked string, a answer)) {
	ask := func(where, template, asked string, a answer) {
		w.called[where] = true
		if !routeAnswers[where].fails {
			w.worked(where+" "+template, a)
		}
		see(where, asked, a)
	}
	for _, route := range routes {
		for _, template := range routeAnswers[route].reads {
			for _, path := range k.expand(template) {
				ask(route, template, path, w.do(walker, methodOf(route), path, routeAnswers[route].body))
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(toolAnswers)) {
		for _, template := range toolAnswers[name].reads {
			for _, args := range k.expand(template) {
				ask("tool "+name, template, "the tool "+name+" "+args, w.call(s, name, args))
			}
		}
	}
}

func methodOf(route string) string {
	if method, _, ok := strings.Cut(route, " "); ok {
		return method
	}
	return http.MethodGet
}

func (w *walk) worked(what string, a answer) {
	w.succeeded[what] = w.succeeded[what] || a.status >= http.StatusOK && a.status < http.StatusBadRequest
}

func (w *walk) search(walker, where, asked string, a answer, others hidden) {
	for _, leak := range leaks(walker, where, a.all, others.secrets) {
		w.t.Errorf("LEAK: %s learns from %s: %s", walker, asked, leak)
	}
}

// searchPushes searches every alert the walker could be sent on the evening of the walk's day.
func (w *walk) searchPushes(walker string, others hidden) {
	due, _, err := pushes.Candidates(w.t.Context(), w.h.view, w.people[walker], ^0, severalStart.Add(8*time.Hour+30*time.Minute))
	if err != nil {
		w.t.Fatal(err)
	}
	if len(due) == 0 {
		w.t.Errorf("%s is sent nothing, so searching it proves nothing", walker)
	}
	for _, a := range due {
		w.search(walker, "push", "a push", answer{all: a.Title + "\n" + a.Body}, others)
	}
}

// unmoved holds every answer to the walker to be the same after what is kept from them has changed, so that
// no total or count takes any of it in.
func (w *walk) unmoved(walker string, s *sdk.ClientSession, k known, routes []string) {
	read := func() map[string]string {
		out := map[string]string{}
		w.readAll(walker, s, k, routes, func(_, asked string, a answer) { out[asked] = a.all })
		return out
	}
	before := read()
	// Only what is answered can be shown not to move.
	answered := strings.Join(slices.Collect(maps.Values(before)), "\n")
	for _, field := range []string{`"have":`, `"owed":`, `"net":`} {
		if !strings.Contains(answered, field) {
			w.t.Errorf("no answer to %s has %s", walker, field)
		}
	}
	w.disturb(walker)
	after := read()
	for _, asked := range slices.Sorted(maps.Keys(before)) {
		if was, is := before[asked], after[asked]; was != is {
			i := 0
			for i < min(len(was), len(is)) && was[i] == is[i] {
				i++
			}
			w.t.Errorf("LEAK: %s: %s moves with what is kept from them: …%s… became …%s…",
				walker, asked, was[max(0, i-80):min(len(was), i+40)], is[max(0, i-80):min(len(is), i+40)])
		}
	}
}

// disturb changes and adds to what the others keep from the walker: balances, purchases, things and plan lines.
func (w *walk) disturb(walker string) {
	t, h, ctx := w.t, w.h, w.t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(query string, args ...any) {
		t.Helper()
		res, err := w.db.ExecContext(ctx, query, args...)
		check(err)
		if n, _ := res.RowsAffected(); n == 0 {
			t.Fatalf("%q changed nothing", query)
		}
	}
	for _, owner := range w.people {
		if owner.ID == w.people[walker].ID {
			continue
		}
		accounts, err := h.store.SeenAccounts(ctx, owner)
		check(err)
		for _, a := range accounts {
			if !a.Mine || a.Hash == sharedAccount || !w.mayNotSee(walker, owner, a.Hash, "") {
				continue
			}
			run("UPDATE accounts SET balance = balance + 1111, shown_balance = shown_balance + 1111 WHERE hash = ?", a.Hash)
			// A name and an icon go where there are some, and come where there are none.
			given, icon := "", ""
			if a.Given == "" {
				given, icon = "Renamed hoard", "bus"
			}
			check(h.store.NameAccount(ctx, owner, a.Hash, given))
			check(h.store.SetAccountIcon(ctx, owner, a.Hash, icon))
			// One more purchase, at a shop the household also buys at.
			run(`INSERT INTO entries (account, key, reference, status, credit, amount, currency, kind, booking_date, transaction_date, value_date,
					creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other, card_last4, card_network, text, exchange)
				SELECT account, key || '-' || ?, reference || '-again', status, 0, amount + 1111, currency, kind, booking_date, transaction_date, value_date,
					?, '', '', '', '', '', card_last4, card_network, text, exchange
				FROM entries WHERE account = ? ORDER BY rowid DESC LIMIT 1`, walker, countedShop, a.Hash)
		}
		assets, err := h.store.Assets(ctx, owner)
		check(err)
		for _, a := range assets {
			if a.Owner == owner.ID && w.mayNotSee(walker, owner, "", a.Name) {
				run("UPDATE assets SET amount = amount + 1111, units = units * 2 WHERE id = ?", a.ID)
			}
		}
		// What was paid for shared shares is not the viewer's, so a change to it may move nothing they are told.
		for _, a := range assets {
			if a.Owner == owner.ID && a.Name == samsFund && !w.mayNotSee(walker, owner, "", a.Name) {
				run("UPDATE share_moves SET price = price + 1110000, fee = fee + 111 WHERE id = ?", w.itsMove[a.ID])
			}
		}
		thing, err := h.view.CheckAsset(ctx, owner, model.AssetInput{Kind: model.AssetCash, Name: "Another jar", Currency: "EUR", Amount: 2222})
		check(err)
		_, err = h.store.AddAsset(ctx, owner, thing)
		check(err)
		if !w.sharedPlan(walker, owner) {
			run("UPDATE plan_lines SET amount = amount + 1111 WHERE person = ?", owner.ID)
			_, err = h.store.AddPlanLines(ctx, owner, []model.PlanLine{{Name: "Another line", Amount: 3333, Currency: "EUR", Every: model.EveryMonth, Monthday: 9}})
			check(err)
		}
	}
}

// writes calls every write whose answer can hold somebody's data, after putting what another keeps private
// where it could be listed: a category of their purchases, and a rule whose words fit them.
func (w *walk) writes(walker string, s *sdk.ClientSession, others hidden, k known) {
	t, ctx := w.t, w.t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	searched := func(where string, a answer) answer {
		w.called[where] = true
		w.worked(where, a)
		w.search(walker, where, where, a, others)
		return a
	}
	tool := func(name, args string, a ...any) answer {
		return searched("tool "+name, w.call(s, name, fmt.Sprintf(args, a...)))
	}
	route := func(route, path, body string) answer {
		return searched(route, w.do(walker, methodOf(route), path, body))
	}
	rules := func() []int64 {
		list, err := w.h.store.Rules(ctx)
		check(err)
		var ids []int64
		for _, r := range list {
			ids = append(ids, r.ID)
		}
		return ids
	}
	lastRule := func(made answer) int64 {
		t.Helper()
		ids := rules()
		if len(ids) == 0 {
			t.Fatalf("%s made no rule: %d %s", walker, made.status, made.all)
		}
		return ids[len(ids)-1]
	}
	inOrder := func() string {
		out, err := json.Marshal(map[string][]int64{"ids": rules()})
		check(err)
		return string(out)
	}

	var made struct {
		StructuredContent struct{ Category struct{ ID int64 } }
	}
	created := tool("create_category", `{"name":"Walk %s","icon":"cup"}`, walker)
	check(json.Unmarshal([]byte(created.all), &made))
	category := made.StructuredContent.Category.ID
	for _, id := range others.ids["entry"] {
		if err := w.h.store.SetPurchaseCategoryOnly(ctx, id, category, model.SourceHand); !errors.Is(err, model.ErrWrongList) {
			check(err)
		}
	}
	tool("change_category", `{"id":%d,"name":"Walked %s"}`, category, walker)
	tool("set_category_limit", `{"category":%d,"amount":"150.00","every":"week"}`, category)
	tool("remove_category_limit", `{"category":%d}`, category)
	route("PUT /api/limits/{category}", fmt.Sprintf("/api/limits/%d", category), `{"amount":15000,"every":"week"}`)
	route("DELETE /api/limits/{category}", fmt.Sprintf("/api/limits/%d", category), "")

	// Renaming one's own puts the names in front of the log.
	if own, ok := typed[walker]; ok {
		tool("rename_account", `{"account":%q,"name":%q,"icon":%q}`, own.account, own.name, own.icon)
		route("PATCH /api/accounts/{id}", "/api/accounts/"+url.PathEscape(own.account), fmt.Sprintf(`{"name":%q,"icon":%q}`, own.name, own.icon))
	}
	// The admin names the card of an account of their own: another's is one they are not shown.
	if own := typed[walker]; walker == "alex" {
		tool("rename_card", `{"last4":%q,"name":""}`, own.card)
		tool("rename_card", `{"last4":%q,"name":%q}`, own.card, own.cardName)
		route("PATCH /api/cards/{last4}", "/api/cards/"+own.card, fmt.Sprintf(`{"name":%q}`, own.cardName))
	}

	// The made-up household's private purchases are all from a shop with this word.
	rule := fmt.Sprintf(`{"contains":"Larkspur","band":"any","category":%d,"past":true}`, category)
	drafted := tool("create_category_rule", "%s", rule)
	tool("update_category_rule", `{"id":%d,"contains":"Larkspur","band":"any","category":%d,"past":true}`, lastRule(drafted), category)
	tool("reorder_category_rules", "%s", inOrder())
	tool("delete_category_rule", `{"id":%d}`, lastRule(drafted))
	added := route("POST /api/rules", "/api/rules", rule)
	route("PUT /api/rules/{id}", fmt.Sprintf("/api/rules/%d", lastRule(added)), rule)
	route("PUT /api/rules/order", "/api/rules/order", inOrder())
	route("DELETE /api/rules/{id}", fmt.Sprintf("/api/rules/%d", lastRule(added)), "")

	own, move := k["own.holding"][0], k["own.move"][0]
	route("POST /api/assets/{id}/moves", "/api/assets/"+own+"/moves", `{"moves":[`+walkerMove+`]}`)
	route("PUT /api/assets/{id}/moves/{move}", "/api/assets/"+own+"/moves/"+move, `{"move":`+walkerMove+`,"dry":true}`)
	route("PUT /api/assets/{id}/count", "/api/assets/"+own+"/count", `{"units":700000000,"day":"2027-02-01"}`)
	tool("add_share_moves", `{"id":"%s","moves":[{"kind":"buy","day":"2027-02-02","units":"2","price":"1"}]}`, own)
	tool("change_share_move", `{"id":"%s","move":"%s","fee":"0.01","preview":true}`, own, move)
	tool("set_share_count", `{"id":"%s","units":"6","day":"2027-02-01"}`, own)
	tool("remove_share_move", `{"id":"%s","move":"%s","preview":true}`, own, move)
	route("DELETE /api/assets/{id}/moves/{move}", "/api/assets/"+own+"/moves/"+move, `{}`)

	w.goalWrites(walker, tool, route)
	tool("refresh_from_bank", `{}`)
	route("POST /api/refresh", "/api/refresh", "")
	tool("delete_category", `{"id":%d}`, category)
}

// goalWrites takes a goal of the walker's own through every write there is, as Claude and as the page.
func (w *walk) goalWrites(walker string, tool func(string, string, ...any) answer, route func(string, string, string) answer) {
	t := w.t
	t.Helper()
	var made struct {
		StructuredContent struct{ After struct{ ID int64 } }
	}
	added := tool("add_goal", `{"name":"Kayak %s","price":"100.00","token":"tool-%[1]s-of-a-made-up-save"}`, walker)
	if err := json.Unmarshal([]byte(added.all), &made); err != nil || made.StructuredContent.After.ID == 0 {
		t.Fatalf("%s added no goal: %s", walker, added.all)
	}
	id := made.StructuredContent.After.ID
	tool("change_goal", `{"id":%d,"name":"Paddle %s","was":{"name":"Kayak %[2]s"}}`, id, walker)
	tool("set_goal_saving", `{"id":%d,"amount":"1.00","was":{"saving":"0.00"}}`, id)
	tool("move_goal_money", `{"id":%d,"kind":"put-in","amount":"2.00","token":"move-%s-of-a-made-up-save"}`, id, walker)
	// Refused where money was put in, as it holds another amount.
	tool("change_goal", `{"id":%d,"price":"1.00","was":{"price":"100.00","saved":"9.00"}}`, id)
	tool("mark_goal_bought", `{"id":%d}`, id)
	tool("mark_goal_bought", `{"id":%d,"no_purchase":true,"was":{"state":"saving"}}`, id)
	tool("remove_goal", `{"id":%d,"was":{"saved":"0.00"}}`, id)

	var change model.GoalChange
	posted := route("POST /api/goals", "/api/goals", fmt.Sprintf(`{"name":"Tent %s","price":10000,"token":"page-%[1]s-of-a-made-up-save"}`, walker))
	_, body, _ := strings.Cut(posted.all, "{")
	if err := json.Unmarshal([]byte("{"+body), &change); err != nil || change.After == nil {
		t.Fatalf("%s added no goal: %d %s", walker, posted.status, posted.all)
	}
	path := fmt.Sprintf("/api/goals/%d", change.After.ID)
	details := change.After.GoalDetails
	edit := model.GoalEdit{GoalDetails: details, Was: details}
	edit.Name = "Awning " + walker
	edited, err := json.Marshal(edit)
	if err != nil {
		t.Fatal(err)
	}
	route("PUT /api/goals/{id}", path, string(edited))
	route("PUT /api/goals/{id}/saving", path+"/saving", `{"amount":100}`)
	route("POST /api/goals/{id}/moves", path+"/moves", fmt.Sprintf(`{"kind":"put-in","amount":200,"token":"page-move-%s-of-a-made-up-save"}`, walker))
	route("POST /api/goals/settle", "/api/goals/settle", fmt.Sprintf(`{"token":"page-move-%s-of-a-made-up-save"}`, walker))
	route("PUT /api/goals/{id}/bought", path+"/bought", `{"purchase":null}`)
	route("DELETE /api/goals/{id}", path, "")
}

func (w *walk) everyWriteWasSearched(routes []string, tools []*sdk.Tool) {
	for _, r := range routes {
		if methodOf(r) != http.MethodGet && !w.called[r] && routeAnswers[r].uncalled == "" {
			w.t.Errorf("the write %q has its answer searched by nothing: call it in writes, or say in routeAnswers[%[1]q].uncalled why it cannot hold anything", r)
		}
	}
	for _, tool := range tools {
		if !tool.Annotations.ReadOnlyHint && !w.called["tool "+tool.Name] && toolAnswers[tool.Name].uncalled == "" {
			w.t.Errorf("the write %q has its answer searched by nothing: call it in writes, or say in toolAnswers[%[1]q].uncalled why it cannot hold anything", tool.Name)
		}
	}
}

func (w *walk) probeRoutes(walker string, others hidden, k known, routes []string) {
	for _, route := range routes {
		method, _, _ := strings.Cut(route, " ")
		for _, p := range routeAnswers[route].probes {
			w.probe(walker, route, p, others, k, func(path, body string) answer { return w.do(walker, method, path, body) })
		}
	}
}

func (w *walk) probeTools(walker string, s *sdk.ClientSession, others hidden, k known) {
	for _, name := range slices.Sorted(maps.Keys(toolAnswers)) {
		for _, p := range toolAnswers[name].probes {
			w.probe(walker, "tool "+name, p, others, k, func(_, args string) answer { return w.call(s, name, args) })
		}
	}
}

// probe asks with each thing hidden from the walker and with a made-up one, and holds the two answers to
// be the same and the store to be as it was.
func (w *walk) probe(walker, where string, p probe, others hidden, k known, ask func(path, body string) answer) {
	t := w.t
	t.Helper()
	ids := others.ids[p.kind]
	// Members learn nothing of a connection, and the admin links the banks and sees them all. A card is the
	// admin's to name, whatever its digits.
	if (p.kind == "connection" || p.kind == "card") && walker == "alex" {
		return
	}
	for _, real := range ids {
		own := func(s string) string {
			if strings.Contains(s, "{own.line}") {
				s = strings.ReplaceAll(s, "{own.line}", url.PathEscape(k["own.line"][0]))
			}
			s = strings.ReplaceAll(s, "{own.holding}", k["own.holding"][0])
			s = strings.ReplaceAll(s, "{own.entry}", k["own.entry"][0])
			// A purchase with no receipt is asked for one that another has.
			s = strings.ReplaceAll(s, "{its.receipt}", cmp.Or(w.itsReceipt[real], slices.Min(slices.Collect(maps.Values(w.itsReceipt)))))
			// The same move for the holding and for a made-up one.
			return strings.ReplaceAll(s, "{its.move}", w.itsMove[real])
		}
		send := func(value string) answer {
			inPath, inBody := url.PathEscape(value), value
			if strings.Contains(p.path, "?") && strings.Index(p.path, "{}") > strings.Index(p.path, "?") {
				inPath = url.QueryEscape(value)
			}
			a := ask(strings.ReplaceAll(own(p.path), "{}", inPath), strings.ReplaceAll(own(p.body), "{}", inBody))
			// A short number is everywhere by chance, and no answer has a reason to repeat one.
			for _, v := range []string{value, inPath, url.QueryEscape(value)} {
				if len(v) > 4 {
					a.all = strings.ReplaceAll(a.all, v, "<id>")
				}
			}
			return a
		}
		made := fake(real)
		sent := func(value string) (answer, string) {
			before := w.stored()
			a := send(value)
			return a, differs(before, w.stored())
		}
		nothing, byMade := sent(made)
		if byMade != "" && byMade != p.keeps {
			t.Errorf("%s: %s with a made-up %s changed the store (%s), so the probe proves nothing: %d %s", walker, where, p.kind, byMade, nothing.status, nothing.all)
		}
		got, byTheirs := sent(real)
		if byTheirs != "" && byTheirs != byMade {
			t.Errorf("LEAK: %s: %s with another's %s %s changed the store: %s", walker, where, p.kind, real, byTheirs)
		}
		if !p.bad && !p.unknown && refusedUnread(nothing) {
			t.Errorf("%s: %s %s %s is refused before anything is looked up, so the probe proves nothing: %d %s", walker, where, p.path, p.body, nothing.status, nothing.all)
		}
		// The settled exception: the admin knows every linked account by name, so may be told that one of
		// them is another's where a made-up one is unknown.
		adminCounting := walker == "alex" && p.kind == "account" && (where == "PUT /api/accounts" || where == "tool set_counted_accounts")
		shared := (p.kind == "line" || p.kind == "holding") && slices.Contains(others.shared, real)
		if shared && got.status >= 0 && got.status < http.StatusBadRequest {
			t.Errorf("LEAK: %s: %s %s %s is not refused to a viewer of the shared %s %s: %d %s", walker, where, p.path, p.body, p.kind, real, got.status, got.all)
		}
		// Claude is told that a shared line or holding is its owner's to change, which its viewer knows.
		ownersToChange := shared && strings.HasPrefix(where, "tool ")
		if (got.status != nothing.status || got.all != nothing.all) && !adminCounting && !ownersToChange {
			t.Errorf("LEAK: %s: %s %s %s tells another's %s %q from a made-up one:\n  theirs: %d %s\n  made up: %d %s",
				walker, where, p.path, p.body, p.kind, real, got.status, got.all, nothing.status, nothing.all)
		}
		for _, leak := range leaks(walker, where, got.all, others.secrets) {
			t.Errorf("LEAK: %s learns from %s with another's %s: %s", walker, where, p.kind, leak)
		}
	}
}

// refusedUnread says the request was turned away as badly written.
func refusedUnread(a answer) bool {
	return a.status == http.StatusBadRequest || strings.Contains(a.all, `"code":"bad-request"`) || strings.Contains(a.all, "unexpected additional properties") || strings.Contains(a.all, "validating ")
}

// stored is every row of the database, by table. It is read again only when another connection, the app's,
// has written since the last time.
func (w *walk) stored() map[string]string {
	t := w.t
	t.Helper()
	ctx := t.Context()
	var version int64
	if err := w.watch.QueryRowContext(ctx, "PRAGMA data_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version == w.version && w.last != nil {
		return w.last
	}
	list := func(query string) [][]any {
		rows, err := w.watch.QueryContext(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var out [][]any
		for rows.Next() {
			values, into := make([]any, len(columns)), make([]any, len(columns))
			for i := range values {
				into[i] = &values[i]
			}
			if err := rows.Scan(into...); err != nil {
				t.Fatal(err)
			}
			out = append(out, values)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := map[string]string{}
	for _, table := range list("SELECT name FROM sqlite_schema WHERE type = 'table'") {
		name := fmt.Sprint(table[0])
		out[name] = fmt.Sprint(list(`SELECT * FROM "` + name + `"`))
	}
	w.version, w.last = version, out
	return out
}

func differs(before, after map[string]string) string {
	var out []string
	for table := range after {
		if before[table] != after[table] {
			out = append(out, table)
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

type cookieAs struct {
	email string
	next  http.RoundTripper
}

func (c cookieAs) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.AddCookie(&http.Cookie{Name: "dev-as", Value: c.email})
	return c.next.RoundTrip(r)
}

func (w *walk) connect(walker string) *sdk.ClientSession {
	t := w.t
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "walk", Version: "1"}, nil)
	s, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint: w.url + "/mcp", DisableStandaloneSSE: true,
		HTTPClient: &http.Client{Transport: cookieAs{w.people[walker].Email, w.client.Transport}, Timeout: 20 * time.Second},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// listTools gives the tools of every person, and fails if Claude is offered anything else to read.
func (w *walk) listTools() []*sdk.Tool {
	t := w.t
	t.Helper()
	all := map[string]*sdk.Tool{}
	for walker := range w.people {
		s := w.connect(walker)
		tools, err := s.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if tools.NextCursor != "" {
			t.Fatal("the tools come in pages: read them all here")
		}
		for _, tool := range tools.Tools {
			all[tool.Name] = tool
		}
		if caps := s.InitializeResult().Capabilities; caps.Resources != nil || caps.Prompts != nil {
			t.Error("Claude is offered resources or prompts as well: walk them here")
		}
	}
	return slices.Collect(maps.Values(all))
}

func (w *walk) call(s *sdk.ClientSession, name, args string) answer {
	t := w.t
	t.Helper()
	res, err := s.CallTool(context.WithoutCancel(t.Context()), &sdk.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
	if err != nil {
		// A refusal of the protocol is an answer too.
		a := answer{-1, err.Error()}
		w.unbroken("the tool "+name+" "+args, a)
		return a
	}
	got, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	status := http.StatusOK
	if res.IsError {
		status = -2
	}
	// What a tool embeds comes in base64, where nothing would be found by its words.
	for _, c := range res.Content {
		if e, ok := c.(*sdk.EmbeddedResource); ok {
			got = append(got, e.Resource.Blob...)
		}
	}
	a := answer{status, string(got)}
	w.unbroken("the tool "+name+" "+args, a)
	return a
}

// staticFiles are the files the page is made of, as the app serves them.
func staticFiles(t *testing.T) []string {
	t.Helper()
	root := filepath.Join("..", "..", "internal", "web", "static")
	var out []string
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasPrefix(path, "states/") {
			out = append(out, path)
		}
		return err
	})
	if err != nil || len(out) == 0 {
		t.Fatal("the page's files are not where they were", err)
	}
	return out
}
