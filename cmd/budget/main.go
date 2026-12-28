// Command budget serves the weekly budget page. docs/contract.md says how it runs.
//
//	budget                    serves the site, with every setting in the environment
//	budget health             asks the running app whether it is well, and exits 0 or 1
//	budget admin <address>    gives the admin a new address, for one who lost theirs
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/mail"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // the image has no zone files, and people may choose their own zone

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/alerts"
	"github.com/rossetv/budget/internal/bank"
	"github.com/rossetv/budget/internal/config"
	"github.com/rossetv/budget/internal/drop"
	"github.com/rossetv/budget/internal/fx"
	"github.com/rossetv/budget/internal/handover"
	"github.com/rossetv/budget/internal/mcp"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
	"github.com/rossetv/budget/internal/push"
	"github.com/rossetv/budget/internal/reader"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/store"
	"github.com/rossetv/budget/internal/view"
	"github.com/rossetv/budget/internal/weather"
	"github.com/rossetv/budget/internal/web"
)

const (
	dataFolder    = "/data"
	siteAddress   = ":8080"
	healthAddress = "127.0.0.1:8081"
	// backupEvery only looks for the day's copy, which is made once.
	backupEvery = time.Hour
	// pinEvery is how long after a period begins its saving may stay unrecorded.
	pinEvery = 10 * time.Minute
	// shutdownWait lets requests under way finish; a refresh still waiting on a bank is cut. It stays under the 10 seconds docker stop allows.
	shutdownWait = 8 * time.Second
)

// ratesBase, pricesBase and weatherBase are where exchange rates, share prices and the weather are asked for;
// tests put a local source in their place.
var (
	ratesBase   = fx.DefaultBase
	pricesBase  = prices.DefaultBase
	weatherBase = weather.DefaultBase
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(ctx, os.Args[1:], log); err != nil {
		log.Error("budget stopped", "err", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, log *slog.Logger) error {
	switch {
	case len(args) == 0:
		return start(ctx, log)
	case args[0] == "health" && len(args) == 1:
		return health(ctx, "http://"+healthAddress+"/health")
	case args[0] == "admin" && len(args) == 2:
		if err := setAdmin(ctx, dataFolder, args[1]); err != nil {
			return err
		}
		log.Info("the admin's address is changed")
		return nil
	}
	return errors.New("budget takes no arguments, or health, or admin <address>")
}

func start(ctx context.Context, log *slog.Logger) error {
	c, err := config.Load()
	if err != nil {
		return fmt.Errorf("the settings are not all right:\n%w", err)
	}
	site, err := net.Listen("tcp", siteAddress)
	if err != nil {
		return err
	}
	well, err := net.Listen("tcp", healthAddress)
	if err != nil {
		return errors.Join(err, site.Close())
	}
	public, apps, err := doors(c)
	if err != nil {
		return errors.Join(err, site.Close(), well.Close())
	}
	return serve(ctx, c, dataFolder, site, well, public, apps, log)
}

// doors opens the receipt links' own doors, each nil where not set.
func doors(c config.Config) (public, apps net.Listener, err error) {
	if c.PublicDoor != "" {
		if public, err = listenSocket(c.PublicDoor); err != nil {
			return nil, nil, err
		}
	}
	if c.AppsDoor != "" {
		if apps, err = net.Listen("tcp", c.AppsDoor); err != nil {
			if public != nil {
				_ = public.Close()
			}
			return nil, nil, err
		}
	}
	return public, apps, nil
}

// listenSocket listens on a unix socket that any user may write to: the mode of its folder is the lock.
func listenSocket(path string) (net.Listener, error) {
	// One left by an earlier run would keep this one from listening.
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	// Closing would remove whatever is at the path by then, which may be a newer copy's socket.
	l.SetUnlinkOnClose(false)
	if err := os.Chmod(path, 0o666); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

// serve runs the app on these listeners until ctx is done, and closes them. public and apps may be nil.
func serve(ctx context.Context, c config.Config, dir string, site, well, public, apps net.Listener, log *slog.Logger) (err error) {
	defer func() {
		for _, l := range []net.Listener{site, well, public, apps} {
			if l != nil {
				_ = l.Close()
			}
		}
	}()
	s, err := store.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Close()) }()

	s.SettleGoalsWith(func(now time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
		return rules.NewWithGoals(l, now, nil, g).Due()
	})
	figures := func(l model.Ledger, now time.Time) model.Rules { return rules.New(l, now) }
	rates := fx.New(s, ratesBase, func() model.Date { return model.DateOf(time.Now().UTC()) }, log)
	quotes := prices.New(s, pricesBase, time.Now, log)
	v := view.New(s, time.Now, view.WithFX(rates))
	pushKey, err := push.LoadOrCreateKey(dir)
	if err != nil {
		return err
	}
	notifier := alerts.NewNotifier(s, v, push.NewSender(pushKey, c.Site), log, time.Now)
	rd := reader.New(s, bank.New(c.BankApplication, c.BankKey, c.Site), figures, log,
		reader.WithCategoriser(v.CategoriseNew),
		reader.WithAfterRead(notifier.Signal))
	check := access.New(c.Team, c.Audiences)

	i, err := s.Installation(ctx)
	if err != nil {
		return err
	}
	var code string
	if !i.SetUp {
		code = web.SetupCode()
		log.Info("setup is not done: claim the site with this code", "code", code)
	}
	page, err := web.New(web.Parts{Store: s, Reader: rd, View: v, Rates: rates, Prices: quotes, Access: check, Site: c.Site, Code: code, Log: log, PushKey: pushKey,
		Weather: weather.New(weatherBase, time.Now)})
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	links := drop.New(drop.Address{Site: c.Site, Upload: c.UploadURL, AppsDoor: apps != nil, Data: dir}, mcp.Reach(v, s.People), s, log)
	var copies *handover.Client
	if c.Handover != nil {
		copies = handover.New(c.Handover)
	}
	mux.Handle("/", page)
	mux.Handle("/mcp", mcp.New(v, s.PersonByEmail, mcp.Changes{Store: s, Reader: rd, Rates: rates, Prices: quotes, Links: links, Handover: copies}, check, log))
	server := web.NewServer("", links.Before(mux), log)
	healthServer := &http.Server{Handler: healthHandler(s), ReadHeaderTimeout: 5 * time.Second}

	// The reader outlives the servers, as a request under way may still use it.
	background, stopBackground := context.WithCancel(context.WithoutCancel(ctx))
	defer stopBackground()
	// What fell due while the app was off is recorded before anyone is answered.
	pinGoals(ctx, s, log)
	running := make(chan struct{}, 6)
	go func() { rd.Run(background); running <- struct{}{} }()
	go func() { notifier.Run(background); running <- struct{}{} }()
	go func() { rates.Run(background); running <- struct{}{} }()
	go func() { quotes.Run(background); running <- struct{}{} }()
	go func() { backUp(background, s, log); running <- struct{}{} }()
	go func() { keepGoalsPinned(background, s, pinEvery, log); running <- struct{}{} }()
	servers, listeners := []*http.Server{server, healthServer}, []net.Listener{site, well}
	if public != nil {
		servers, listeners = append(servers, web.NewServer("", links.PublicDoor(), log)), append(listeners, public)
	}
	if apps != nil {
		servers, listeners = append(servers, web.NewServer("", links.AppsDoor(), log)), append(listeners, apps)
	}
	served := make(chan error, len(servers))
	for i, one := range servers {
		go func() { served <- one.Serve(listeners[i]) }()
	}
	log.Info("serving", "site", c.Site)

	select {
	case <-ctx.Done():
	case err = <-served:
		err = fmt.Errorf("a server stopped: %w", err)
	}
	closing, done := context.WithTimeout(context.Background(), shutdownWait)
	defer done()
	for _, one := range servers {
		if one.Shutdown(closing) != nil {
			_ = one.Close()
		}
	}
	stopBackground()
	for range cap(running) {
		<-running
	}
	log.Info("stopped")
	return err
}

// healthHandler is well while the database answers.
func healthHandler(s *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if _, err := s.Installation(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})
	return mux
}

// backUp makes the day's copy at start and then once each day, until ctx is done.
func backUp(ctx context.Context, s *store.Store, log *slog.Logger) {
	tick := time.NewTicker(backupEvery)
	defer tick.Stop()
	for {
		if err := s.Backup(ctx, model.DateOf(time.Now().UTC())); err != nil && ctx.Err() == nil {
			log.Error("the day's copy of the data failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// keepGoalsPinned records what goals save soon after each period begins, until ctx is done.
func keepGoalsPinned(ctx context.Context, s *store.Store, every time.Duration, log *slog.Logger) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			pinGoals(ctx, s, log)
		}
	}
}

// pinGoals records what goals are due now, whether or not anyone has looked.
func pinGoals(ctx context.Context, s *store.Store, log *slog.Logger) {
	_, err := s.ChangeGoals(ctx, nil)
	if err != nil && ctx.Err() == nil {
		log.Error("what goals save could not be recorded", "err", err)
	}
}

// health asks the running app, for the image's health check, which has no shell to do it with.
func health(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the app answered %d", resp.StatusCode)
	}
	return nil
}

// setAdmin is for an admin who lost their account. It runs beside the app, which the store allows.
func setAdmin(ctx context.Context, dir, address string) (err error) {
	if a, err := mail.ParseAddress(address); err != nil || a.Address != address {
		return errors.New("admin takes one plain email address, such as alex@example.com")
	}
	s, err := store.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	switch err := s.SetAdminEmail(ctx, address); {
	case errors.Is(err, model.ErrNotFound):
		return errors.New("there is no admin yet: claim the site with the setup code from the log")
	case errors.Is(err, model.ErrEmailTaken):
		return errors.New("that address is another person's: remove them on the page first")
	default:
		return err
	}
}
