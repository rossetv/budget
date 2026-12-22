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

func TestCallsAtOnceSettleOnOneStreamSecret(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	const calls = 8
	got := make(chan string, calls)
	for range calls {
		go func() {
			secret, err := s.StreamSecret(t.Context())
			if err != nil {
				got <- err.Error()
				return
			}
			got <- string(secret)
		}()
	}
	first := <-got
	for range calls - 1 {
		equal(t, <-got, first)
	}
	equal(t, len(first), 32)
}
