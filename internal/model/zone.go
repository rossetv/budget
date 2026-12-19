package model

import (
	"context"
	"time"
)

// ParseTimeZone gives the location for an IANA zone name. An empty name, Local and an unknown name give nil.
func ParseTimeZone(name string) *time.Location {
	if name == "" || name == "Local" {
		return nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	return loc
}

type zoneKey struct{}

// WithClientTimeZone keeps the browser's zone for the request; an unknown name leaves the context as it was.
func WithClientTimeZone(ctx context.Context, name string) context.Context {
	if loc := ParseTimeZone(name); loc != nil {
		return context.WithValue(ctx, zoneKey{}, loc)
	}
	return ctx
}

// WithTimeZone sets the zone the request works in.
func WithTimeZone(ctx context.Context, loc *time.Location) context.Context {
	if loc == nil {
		loc = time.UTC
	}
	return context.WithValue(ctx, zoneKey{}, loc)
}

// TimeZone gives the zone the request works in, UTC when none is set.
func TimeZone(ctx context.Context) *time.Location {
	if loc, ok := ctx.Value(zoneKey{}).(*time.Location); ok && loc != nil {
		return loc
	}
	return time.UTC
}

// EffectiveTimeZone gives a person's own zone when set, else the browser's zone from the request, else UTC.
func EffectiveTimeZone(override string, ctx context.Context) *time.Location {
	if loc := ParseTimeZone(override); loc != nil {
		return loc
	}
	return TimeZone(ctx)
}
