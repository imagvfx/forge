package main

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/securecookie"
	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
	"github.com/kybin/bml"
)

func TestAppLoginAction(t *testing.T) {
	long := string(make([]byte, maxAppState+1))
	cases := []struct {
		port  string
		state string
		want  string
	}{
		{"8765", "s", "http://127.0.0.1:8765/login"},
		{"1024", "s", "http://127.0.0.1:1024/login"},
		{"65535", "s", "http://127.0.0.1:65535/login"},
		{"+8765", "s", "http://127.0.0.1:8765/login"},
		{"1023", "s", ""},
		{"65536", "s", ""},
		{"", "s", ""},
		{"80@evil.com", "s", ""},
		{"8765/x", "s", ""},
		{"8765", "", ""},
		{"8765", long, ""},
	}
	for _, c := range cases {
		got, err := appLoginAction(c.port, c.state)
		if c.want == "" {
			if err == nil {
				t.Errorf("%q: want error, got %q", c.port, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.port, err)
			continue
		}
		if got != c.want {
			t.Errorf("%q: got %q, want %q", c.port, got, c.want)
		}
	}
}

// TestLoginRefusesBadAppPort checks that /login refuses an app login it
// cannot post back to the user's machine.
func TestLoginRefusesBadAppPort(t *testing.T) {
	h := &loginHandler{oidc: &forge.OIDC{}}
	for _, q := range []string{"app_port=80&app_state=s", "app_port=8765"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/login?"+q, nil)
		h.Handle(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", q, w.Code)
		}
	}
}

// TestAppLoginPostPage checks that the page posts the escaped session to the
// loopback address.
func TestAppLoginPostPage(t *testing.T) {
	tmpl := template.Must(bml.ToHTMLTemplate(template.New("").Funcs(pageHandlerFuncs), "tmpl/*"))
	recipe := struct {
		Action  string
		User    string
		Session string
		State   string
	}{
		Action:  "http://127.0.0.1:8765/login",
		User:    "a@example.com",
		Session: `s"><b>`,
		State:   "st",
	}
	var out strings.Builder
	err := tmpl.ExecuteTemplate(&out, "app_login_post.bml", recipe)
	if err != nil {
		t.Fatal(err)
	}
	page := out.String()
	for _, want := range []string{
		`action="http://127.0.0.1:8765/login"`,
		`name="user" value="a@example.com"`,
		`name="session" value="s&#34;&gt;&lt;b&gt;"`,
		`name="state" value="st"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s", want)
		}
	}
}

// TestDevLogin checks that -dev mode stops at a page only on /login, signs in
// on a post or another page, and posts an app login to the app's port.
func TestDevLogin(t *testing.T) {
	db, err := testDB(t)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	err = sqlite.AddUser(db, ctx, &forge.User{Name: "dev@example.com", Called: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	Tmpl = template.Must(bml.ToHTMLTemplate(template.New("").Funcs(pageHandlerFuncs), "tmpl/*"))
	secureCookie = securecookie.New(securecookie.GenerateRandomKey(32), nil)
	h := &loginHandler{db: db, devUser: "dev@example.com"}
	cases := []struct {
		method   string
		url      string
		code     int
		body     string
		location string
	}{
		{"GET", "/login", 200, "Log in as dev@example.com", ""},
		{"GET", "/login", 200, `href="/app-login-test"`, ""},
		{"POST", "/login", 303, "", "/"},
		{"GET", "/test?a=b", 303, "", "/test?a=b"},
		{"GET", "/login?app_port=8765&app_state=st", 200, `action="http://127.0.0.1:8765/login"`, ""},
		{"GET", "/login?app_port=80&app_state=st", 400, "", ""},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(c.method, c.url, nil)
		h.Handle(w, r)
		if w.Code != c.code {
			t.Errorf("%s %s: got %d, want %d", c.method, c.url, w.Code, c.code)
		}
		if !strings.Contains(w.Body.String(), c.body) {
			t.Errorf("%s %s: missing %s", c.method, c.url, c.body)
		}
		location := w.Header().Get("Location")
		if location != c.location {
			t.Errorf("%s %s: got location %q, want %q", c.method, c.url, location, c.location)
		}
	}
}
