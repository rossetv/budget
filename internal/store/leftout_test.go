package store

import "testing"

func TestAStreamIsLeftOutAndTakenBackEitherWayOver(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	equal(t, len(get[[]string](t)(s.LeftOut(ctx))), 0)

	must(t, s.SetLeftOut(ctx, "b", true))
	must(t, s.SetLeftOut(ctx, "a", true))
	must(t, s.SetLeftOut(ctx, "a", true))
	equal(t, get[[]string](t)(s.LeftOut(ctx)), []string{"a", "b"})

	must(t, s.SetLeftOut(ctx, "a", false))
	must(t, s.SetLeftOut(ctx, "a", false))
	must(t, s.SetLeftOut(ctx, "never", false))
	equal(t, get[[]string](t)(s.LeftOut(ctx)), []string{"b"})
}
