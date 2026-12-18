package main

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/rossetv/budget/internal/bank"
	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/reader"
	"github.com/rossetv/budget/internal/store"
)

const (
	application = "00000000-0000-4000-8000-000000000001"
	alex        = "alex@example.com"
	sam         = "sam@example.com"
)

var visitor = model.Visitor{IP: "192.0.2.1", UserAgent: "cmd/dev"}

// household is the app's real store, reader and bank client, with a pretend bank at the other end.
type household struct {
	start  time.Time // the household's time when the program began
	clock  *clock
	bank   *devbank.Bank
	store  *store.Store
	reader *reader.Reader

	bankAddress string
	bankServer  *http.Server
}

func newHousehold(ctx context.Context, dir, site string, start time.Time, key *rsa.PrivateKey, log *slog.Logger) (*household, error) {
	h := &household{start: start, clock: &clock{}}
	h.clock.set(start)
	h.bank = devbank.New(devbank.Settings{Application: application, Key: &key.PublicKey, Site: site, Now: h.clock.now})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	h.store, err = store.Open(ctx, dir)
	if err != nil {
		return nil, errors.Join(err, listener.Close())
	}
	h.bankAddress = "http://" + listener.Addr().String()
	h.bankServer = &http.Server{Handler: h.bank, ReadHeaderTimeout: time.Minute}
	go func() { _ = h.bankServer.Serve(listener) }()
	client := bank.New(application, key, site, bank.WithBaseURL(h.bankAddress), bank.WithClock(h.clock.now))
	h.reader = reader.New(storeInTime{h.store, h.clock}, bankInTime{client, h.clock}, log)
	return h, nil
}

func (h *household) close() error {
	done, cancel := context.WithCancel(context.Background())
	cancel()
	h.reader.Run(done) // ends the read that may be running
	return errors.Join(h.bankServer.Close(), h.store.Close())
}

// moveIn makes Alex the admin and adds Sam, who pays with one card.
func (h *household) moveIn(ctx context.Context) error {
	admin, err := h.store.Claim(ctx, alex)
	if err != nil {
		return err
	}
	name := "Alex"
	if err := h.store.ChangePerson(ctx, admin.ID, model.PersonChange{Name: &name}); err != nil {
		return err
	}
	if _, err := h.store.AddPerson(ctx, model.NewPerson{Name: "Sam", Email: sam, LookBack: model.LookBackMonth, Last4: "2222"}); err != nil {
		return err
	}
	return h.store.UpdateInstallation(ctx, func(i *model.Installation) { i.TimeZone = devbank.Zone.String() })
}

func (h *household) chooseBank(ctx context.Context) (state string, err error) {
	return h.reader.Prepare(ctx, model.BankID{Country: devbank.Country, Name: devbank.Name})
}

func (h *household) approve(ctx context.Context) error {
	state, err := h.chooseBank(ctx)
	if err != nil {
		return err
	}
	address, err := h.reader.Start(ctx, state)
	if err != nil {
		return err
	}
	back, err := h.bank.Approve(address)
	if err != nil {
		return err
	}
	u, err := url.Parse(back)
	if err != nil {
		return err
	}
	return h.reader.Finish(ctx, u.Query().Get("state"), u.Query().Get("code"), visitor)
}

// show chooses the main account, which starts its first read.
func (h *household) show(ctx context.Context) error {
	session, err := h.store.Session(ctx)
	if err != nil {
		return err
	}
	return h.reader.ChooseAccount(ctx, session.Accounts[0].Hash, visitor)
}

// connect goes from nothing to a first read at this moment of what the bank then knows.
func (h *household) connect(ctx context.Context, at time.Time, l devbank.Ledger) error {
	h.clock.set(at)
	h.bank.Serve(l.At(at))
	if err := errors.Join(h.moveIn(ctx), h.approve(ctx), h.show(ctx)); err != nil {
		return err
	}
	return h.read(ctx, nil)
}

// read reads the bank and expects this answer.
func (h *household) read(ctx context.Context, want error) error {
	err := h.reader.Refresh(ctx, visitor)
	switch {
	case want == nil:
		return err
	case errors.Is(err, want):
		return nil
	}
	return errors.Join(fmt.Errorf("the pretend bank did not answer with %w", want), err)
}
