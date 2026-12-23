package model

import "context"

// AssetsView is what View gives for the things kept by hand.
type AssetsView interface {
	// Assets gives the person's own things and those they are ticked on, each with its worth in their currency
	// or why there is none, and the total of those that have one.
	Assets(ctx context.Context, p Person) (AssetList, error)
	// CheckAsset gives the input ready to be kept, set today for the person, or a *FieldError.
	CheckAsset(ctx context.Context, p Person, in AssetInput) (AssetInput, error)
	// CheckChange is CheckAsset for the person's own thing with this id. One with purchases or sales keeps its
	// count when the units are left out, and gives ErrUnitsFixed when they are not.
	CheckChange(ctx context.Context, p Person, id string, in AssetInput) (AssetInput, error)
}
