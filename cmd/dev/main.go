// Command dev opens the app on this machine with made-up data. It plays the bank and the sign-in, so
// that the app itself runs with all its checks and calls nobody outside.
package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/devaccess"
	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/push"
	"github.com/rossetv/budget/internal/web"
)

const team = "example.cloudflareaccess.com"

var audiences = map[access.Part]string{
	access.Site:    strings.Repeat("a", 64),
	access.Connect: strings.Repeat("b", 64),
	access.MCP:     strings.Repeat("c", 64),
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type options struct {
	state state
	as    string
	start time.Time
	port  int
	sky   string
}

func parse(args []string, errs io.Writer) (options, error) {
	flags := flag.NewFlagSet("dev", flag.ContinueOnError)
	flags.SetOutput(errs)
	name := flags.String("state", "usual", "what to show; a wrong name lists them all")
	as := flags.String("as", "", "who is signed in: alex, sam or jamie (default: whoever the state is about)")
	day := flags.String("day", "", "the day it is, such as 2027-05-04, at 12:30 (default: now, and 10 February 2027 for the several- and swipe states)")
	port := flags.Int("port", 8080, "the port on 127.0.0.1; 0 takes a free one")
	sky := flags.String("weather", "", "the weather everywhere, such as rain or rain,night (default: by the place asked about); a wrong name lists them")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() > 0 {
		return options{}, fmt.Errorf("%q means nothing here", flags.Arg(0))
	}

	o := options{start: time.Now(), port: *port, sky: *sky}
	if err := checkSky(o.sky); err != nil {
		return o, err
	}
	var ok bool
	if o.state, ok = find(*name); !ok {
		var names []string
		for _, s := range states {
			names = append(names, s.name)
		}
		return o, fmt.Errorf("there is no state %q; there are:\n  %s", *name, strings.Join(names, "\n  "))
	}
	if *day == "" && (strings.HasPrefix(o.state.name, "several-") || strings.HasPrefix(o.state.name, "swipe")) {
		*day = severalDay
	}
	switch *as {
	case "":
		o.as = o.state.as
	case "alex":
		o.as = alex
	case "sam":
		o.as = sam
	case "jamie":
		o.as = jamie
	default:
		return o, fmt.Errorf("-as is alex, sam or jamie, not %q", *as)
	}
	if *day != "" {
		d, err := model.ParseDate(*day)
		// A reference holds its time in 32 bits, from 1970 on.
		if err != nil || d < "2000-01-01" || d > "2100-01-01" {
			return o, fmt.Errorf("-day is a day of this century such as 2027-05-04, not %q", *day)
		}
		o.start, _ = time.ParseInLocation("2006-01-02 15:04", *day+" 12:30", devbank.Zone)
	}
	return o, nil
}

// run serves until ctx is done.
func run(ctx context.Context, args []string, out, errs io.Writer) (err error) {
	o, err := parse(args, errs)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", o.port))
	if err != nil {
		return fmt.Errorf("%w; -port takes another one", err)
	}
	defer func() { _ = listener.Close() }()
	site := "http://" + listener.Addr().String()

	dir, err := os.MkdirTemp("", "budget-dev-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	signIn, err := devaccess.New(team, audiences)
	if err != nil {
		return err
	}
	// The app fetches the sign-in's public keys through this, as it always does.
	before := http.DefaultTransport
	http.DefaultTransport = signIn
	defer func() { http.DefaultTransport = before }()

	level := new(slog.LevelVar)
	log := slog.New(slog.NewTextHandler(errs, &slog.HandlerOptions{Level: level}))
	h, err := newHousehold(ctx, dir, site, o.start, key, log)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, h.close()) }()
	h.sky = o.sky
	level.Set(slog.LevelError + 1) // a refusal on the way to a state is no news
	if err := o.state.seed(ctx, h); err != nil {
		return fmt.Errorf("cannot reach the state %s: %w", o.state.name, err)
	}
	h.clock.set(o.start)
	level.Set(slog.LevelInfo)

	code, err := setupCode(ctx, h, log)
	if err != nil {
		return err
	}
	pushKey, err := push.LoadOrCreateKey(dir)
	if err != nil {
		return err
	}
	app, err := newApp(parts{
		store: h.store, reader: h.reader, view: h.view, rates: h.rates, prices: h.prices, access: access.New(team, audiences),
		site: site, code: code, log: log, pushKey: pushKey, weather: h.weather,
	})
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           signIn.Front(h.toPretendBank(app), o.as),
		ReadHeaderTimeout: time.Minute,
	}
	var running sync.WaitGroup
	defer running.Wait()
	running.Go(func() { h.reader.Run(ctx) })
	running.Go(func() { h.rates.Run(ctx) })
	running.Go(func() { h.prices.Run(ctx) })
	running.Go(func() { <-ctx.Done(); _ = server.Close() })

	announce(out, o, site)
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// setupCode is made and logged, as the app does, while setup is not done.
func setupCode(ctx context.Context, h *household, log *slog.Logger) (string, error) {
	i, err := h.store.Installation(ctx)
	if err != nil || i.SetUp {
		return "", err
	}
	code := web.SetupCode()
	log.Info("setup is not done: claim the site with this code", "code", code)
	return code, nil
}

func announce(out io.Writer, o options, site string) {
	who, _, _ := strings.Cut(o.as, "@")
	_, _ = fmt.Fprintf(out, "State %s, signed in as %s. Open:\n  %s\n", o.state.name, who, site+o.state.open)
	if o.state.then != "" {
		_, _ = fmt.Fprintf(out, "Then: %s.\n", o.state.then)
	}
	file := "/states/" + o.state.name + ".json"
	if _, err := os.Stat(filepath.Join(pages, file)); err == nil {
		file = "/static" + file
		_, _ = fmt.Fprintf(out, "A made-up answer for it:\n  %s\n", site+file)
	}
	_, _ = fmt.Fprintln(out, "Ctrl+C ends it and removes its data.")
}

// toPretendBank sends the browser to the pretend bank's approval page, which is not at the https
// address the app was given.
func (h *household) toPretendBank(app http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/connect/start" {
			w = &redirects{w, h.bankAddress}
		}
		app.ServeHTTP(w, r)
	})
}

type redirects struct {
	http.ResponseWriter
	bankAddress string
}

func (w *redirects) WriteHeader(status int) {
	if path, ok := strings.CutPrefix(w.Header().Get("Location"), devbank.ApprovalSite); ok {
		w.Header().Set("Location", w.bankAddress+path)
	}
	w.ResponseWriter.WriteHeader(status)
}
