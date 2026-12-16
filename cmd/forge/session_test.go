package main

import (
	"testing"
	"time"
)

// TestAppSessionSendFirst checks that a session sent before the app asks is
// kept for it.
func TestAppSessionSendFirst(t *testing.T) {
	m := NewAppSessionManager()
	m.SendSession("k", AppSession{User: "alice"})
	sess, err := m.RecieveSession("k")
	if err != nil {
		t.Fatal(err)
	}
	if sess.User != "alice" {
		t.Fatalf("got %q", sess.User)
	}
}

// TestAppSessionRecieveFirst checks that a waiting app gets a session sent later.
func TestAppSessionRecieveFirst(t *testing.T) {
	m := NewAppSessionManager()
	got := make(chan AppSession)
	go func() {
		sess, err := m.RecieveSession("k")
		if err != nil {
			t.Error(err)
		}
		got <- sess
	}()
	time.Sleep(10 * time.Millisecond)
	m.SendSession("k", AppSession{User: "alice"})
	sess := <-got
	if sess.User != "alice" {
		t.Fatalf("got %q", sess.User)
	}
}

// TestAppSessionSendTwice checks that a second send with one key keeps the
// first session and does not panic.
func TestAppSessionSendTwice(t *testing.T) {
	m := NewAppSessionManager()
	m.SendSession("k", AppSession{User: "alice"})
	m.SendSession("k", AppSession{User: "bob"})
	sess, err := m.RecieveSession("k")
	if err != nil {
		t.Fatal(err)
	}
	if sess.User != "alice" {
		t.Fatalf("got %q", sess.User)
	}
	m.SendSession("k", AppSession{User: "bob"})
}

// TestAppSessionRecieveTwice checks that two apps waiting with one key do
// not panic, and only one of them gets the session.
func TestAppSessionRecieveTwice(t *testing.T) {
	m := NewAppSessionManager()
	got := make(chan AppSession, 2)
	for range 2 {
		go func() {
			sess, _ := m.RecieveSession("k")
			got <- sess
		}()
	}
	time.Sleep(10 * time.Millisecond)
	m.SendSession("k", AppSession{User: "alice"})
	sess := <-got
	if sess.User != "alice" {
		t.Fatalf("got %q", sess.User)
	}
	m.deleteSession("k")
	select {
	case sess := <-got:
		t.Fatalf("second app got %q", sess.User)
	case <-time.After(10 * time.Millisecond):
	}
}
