package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/securecookie"
)

// TestLoginCallbackState checks that a callback is rejected unless its
// state matches a state kept in the session.
func TestLoginCallbackState(t *testing.T) {
	secureCookie = securecookie.New(securecookie.GenerateRandomKey(32), nil)
	h := &loginHandler{}
	cases := []struct {
		label   string
		session map[string]string
		url     string
		want    string
	}{
		{"no session", nil, "/login/callback?code=c", "no login state"},
		{"empty state", map[string]string{"user": "a"}, "/login/callback?state=&code=c", "no login state"},
		{"other state", map[string]string{"state": "s"}, "/login/callback?state=t&code=c", "states are different"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", c.url, nil)
		if c.session != nil {
			w := httptest.NewRecorder()
			err := setSession(w, c.session)
			if err != nil {
				t.Fatal(err)
			}
			r.AddCookie(w.Result().Cookies()[0])
		}
		w := httptest.NewRecorder()
		h.HandleCallback(w, r)
		if w.Code != 400 {
			t.Errorf("%s: got %d, want 400", c.label, w.Code)
		}
		if !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s: got %q, want %q", c.label, w.Body.String(), c.want)
		}
	}
}
