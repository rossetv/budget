package store

import "testing"

func TestTheStreamSecretIsMadeOnceAndKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	first := get[[]byte](t)(s.StreamSecret(t.Context()))
	equal(t, len(first), 32)
	equal(t, get[[]byte](t)(s.StreamSecret(t.Context())), first)
	must(t, s.Close())

	again := open(t, dir)
	equal(t, get[[]byte](t)(again.StreamSecret(t.Context())), first)
}

func TestTwoInstallsHaveDifferentStreamSecrets(t *testing.T) {
	t.Parallel()
	a := get[[]byte](t)(open(t, t.TempDir()).StreamSecret(t.Context()))
	b := get[[]byte](t)(open(t, t.TempDir()).StreamSecret(t.Context()))
	if string(a) == string(b) {
		t.Fatal("two installs share a secret")
	}
}
