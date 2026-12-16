package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/securecookie"
	"github.com/imagvfx/forge"
	"github.com/kybin/bml"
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

// TestLoginPageNonce checks that the login page sends the nonce kept in the
// session, and keeps it when the page loads again.
func TestLoginPageNonce(t *testing.T) {
	Tmpl = template.Must(bml.ToHTMLTemplate(template.New("").Funcs(pageHandlerFuncs), "tmpl/*"))
	secureCookie = securecookie.New(securecookie.GenerateRandomKey(32), nil)
	h := &loginHandler{oidc: &forge.OIDC{}}
	var cookie *http.Cookie
	nonce := ""
	for i := range 2 {
		r := httptest.NewRequest("GET", "/login", nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.Handle(w, r)
		cookie = w.Result().Cookies()[0]
		r = httptest.NewRequest("GET", "/", nil)
		r.AddCookie(cookie)
		session, err := getSession(r)
		if err != nil {
			t.Fatal(err)
		}
		if session["nonce"] == "" {
			t.Fatalf("load %d: no nonce", i)
		}
		if !strings.Contains(w.Body.String(), "nonce="+session["nonce"]) {
			t.Errorf("load %d: page lacks the session nonce", i)
		}
		if nonce != "" && session["nonce"] != nonce {
			t.Errorf("load %d: nonce changed", i)
		}
		nonce = session["nonce"]
	}
}
