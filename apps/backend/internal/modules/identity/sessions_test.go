package identity_test

import "testing"

func TestSessionsResolvesATokenToItsPersonAndRefusesAStranger(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.signUp("ana")
	want := w.call(ana, "POST /v1/auth/sign-in", "").ID
	if got, err := w.module.Sessions.Authenticate(t.Context(), ana); err != nil || got != want {
		t.Fatalf("resolved %v (%v), want %v", got, err, want)
	}
	if _, err := w.module.Sessions.Authenticate(t.Context(), "expired"); err == nil {
		t.Fatal("an unknown token was accepted")
	}
}
