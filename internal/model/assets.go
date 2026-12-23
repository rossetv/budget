package model

import (
	"context"
	"time"
)

type AssetKind string

const (
	AssetShares AssetKind = "shares"
	AssetCash   AssetKind = "cash"
	AssetOther  AssetKind = "other"
)

// Units is a number of shares in hundred millionths of one.
type Units int64

// AssetInput is a thing kept by hand as its owner gives it.
type AssetInput struct {
	Kind     AssetKind `json:"kind"`
	Name     string    `json:"name"`
	Symbol   string    `json:"symbol"` // shares looked up; empty for those with a typed price
	Exchange string    `json:"exchange"`
	Currency string    `json:"currency"`
	Counted  Units     `json:"units"`  // shares only: the count a person typed
	Price    Micros    `json:"price"`  // shares only, typed, in Currency; 0 when Symbol is set
	Amount   Cents     `json:"amount"` // cash and other only
	// SetOn is today for the person. ChangeAsset keeps the stored day unless what a unit or the whole is worth changes.
	SetOn Date `json:"-"`
	// HasMoves says that the typed count may be 0: there are purchases or sales, or the shares already stand at 0 units.
	HasMoves bool `json:"-"`
}

// Asset is a thing kept by hand as one person may see it.
type Asset struct {
	AssetInput
	CountedOn Date // the day Counted was true; empty for what is not shares
	ID        string
	Owner     int64     // Person.ID
	Created   time.Time // when it was added, or last given another symbol or currency for its shares
	Viewers   []int64   // the people ticked on it, only for the owner
	Quote     *PriceRow // the round's price of Symbol if that round began after Created, else the asset's own first one
}

// AssetStore takes who is asking. Only the owner changes an asset. One that is missing and one that is
// someone else's give the same ErrNotFound.
type AssetStore interface {
	// Assets gives the person's own and those they are ticked on.
	Assets(ctx context.Context, person Person) ([]Asset, error)
	AddAsset(ctx context.Context, person Person, a AssetInput) (id string, err error)
	ChangeAsset(ctx context.Context, person Person, id string, a AssetInput) error
	RemoveAsset(ctx context.Context, person Person, id string) error
	// SetAssetViewers ticks these people and no others; an unknown person is ErrNotFound. When was is given
	// and others are ticked by now, nothing changes and it is ErrChanged.
	SetAssetViewers(ctx context.Context, person Person, id string, people []int64, was ...[]int64) error
}
