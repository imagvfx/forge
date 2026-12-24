package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
)

type loginHandler struct {
	db          *sql.DB
	oidc        *forge.OIDC
	mailDomains []string
	apps        *AppSessionManager
	devUser     string
}

func (h *loginHandler) Handle(w http.ResponseWriter, r *http.Request) {
	err := func() error {
		if h.devUser != "" {
			if r.FormValue("app_port") != "" {
				return h.postAppLogin(r.Context(), w, h.devUser, r.FormValue("app_port"), r.FormValue("app_state"))
			}
			if r.URL.Path == "/login" && r.Method != "POST" {
				// Stop at a page, so a logout does not sign in again,
				// and it can show how to test an app login.
				// Other pages sign in at once.
				recipe := struct {
					DevUser string
				}{
					DevUser: h.devUser,
				}
				return Tmpl.ExecuteTemplate(w, "dev_login.bml", recipe)
			}
			sid, err := sqlite.AddSession(h.db, r.Context(), h.devUser)
			if err != nil {
				return err
			}
			session := map[string]string{
				"user": h.devUser,
				"sid":  sid,
			}
			err = setSession(w, session)
			if err != nil {
				return err
			}
			entryURL := r.URL.String()
			if r.URL.Path == "/login" {
				entryURL = "/"
			}
			http.Redirect(w, r, entryURL, http.StatusSeeOther)
			return nil
		}
		session, err := getSession(r)
		if err != nil {
			clearSession(w)
			return err
		}
		// state prevents hijacking of communication
		//
		// Note: Google Chrome (and maybe other browsers too) silently loads this page again in the background.
		// Skip creating a new state in that case, as it would break the whole login process.
		if session["state"] == "" {
			session["state"] = newLoginToken()
		}
		// nonce prevents replay attack
		if session["nonce"] == "" {
			session["nonce"] = newLoginToken()
		}
		entryURL := r.URL.String()
		if r.URL.Path == "/login" {
			entryURL = "/"
		}
		session["entry_url"] = entryURL
		appKey := r.FormValue("app_session_key")
		if appKey != "" {
			// Need to store the authentication info so the app can retrieve it with the api.
			session["app_session_key"] = appKey
		}
		// Set them even when empty, so a login left by an app does not post
		// a later browser login to it.
		session["app_port"] = r.FormValue("app_port")
		session["app_state"] = r.FormValue("app_state")
		if session["app_port"] != "" {
			_, err := appLoginAction(session["app_port"], session["app_state"])
			if err != nil {
				return err
			}
		}
		setSession(w, session)
		recipe := struct {
			OIDC      *forge.OIDC
			OIDCState string
			OIDCNonce string
		}{
			OIDC:      h.oidc,
			OIDCState: session["state"],
			OIDCNonce: session["nonce"],
		}
		err = Tmpl.ExecuteTemplate(w, "login.bml", recipe)
		if err != nil {
			return err
		}
		return nil
	}()
	handleError(w, err)
}

// newLoginToken returns a random token for the state or nonce of a login.
func newLoginToken() string {
	seed := make([]byte, 1024)
	rand.Read(seed)
	hs := sha256.New()
	hs.Write(seed)
	return fmt.Sprintf("%x", hs.Sum(nil))
}

func (h *loginHandler) HandleCallback(w http.ResponseWriter, r *http.Request) {
	err := func() error {
		session, err := getSession(r)
		if err != nil {
			clearSession(w)
			return err
		}
		if session["state"] == "" {
			// The login did not start here, or it already ended.
			return fmt.Errorf("no login state in session")
		}
		if r.FormValue("state") != session["state"] {
			return fmt.Errorf("send and recieved states are different")
		}
		// code is needed for backend communication
		code := r.FormValue("code")
		if code == "" {
			return fmt.Errorf("no code in oauth response")
		}
		resp, err := http.PostForm("https://oauth2.googleapis.com/token", url.Values{
			"code":          {code},
			"client_id":     {h.oidc.ClientID},
			"client_secret": {h.oidc.ClientSecret},
			"redirect_uri":  {h.oidc.RedirectURI},
			"grant_type":    {"authorization_code"},
		})
		if err != nil {
			return err
		}
		oa := OIDCResponse{}
		dec := json.NewDecoder(resp.Body)
		err = dec.Decode(&oa)
		if err != nil {
			return err
		}
		part := strings.Split(oa.IDToken, ".")
		if len(part) != 3 {
			return fmt.Errorf("oauth id token should consist of 3 parts")
		}
		// usually we need to verify the jwt token, but skip it as we just got it from the authorization server.
		payload, err := base64.RawURLEncoding.DecodeString(part[1])
		if err != nil {
			return err
		}
		op := OIDCPayload{}
		dec = json.NewDecoder(bytes.NewReader(payload))
		err = dec.Decode(&op)
		if err != nil {
			return err
		}
		if session["nonce"] == "" {
			return fmt.Errorf("no login nonce in session")
		}
		if op.Nonce != session["nonce"] {
			return fmt.Errorf("sent and received nonces are different")
		}
		if !op.EmailVerified {
			return forge.Unauthorized("email not verified: %s", op.Email)
		}
		if !allowEmail(op.Email, h.mailDomains) {
			return forge.Unauthorized("email domain not allowed: %s", op.Email)
		}
		user := op.Email
		called := op.Name
		ctx := forge.ContextWithContextID(r.Context(), uuid.NewString())
		ctx = forge.ContextWithUserName(ctx, user)
		_, err = sqlite.GetUser(h.db, ctx, user)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
			u := &forge.User{
				Name:   user,
				Called: called,
			}
			err := sqlite.AddUser(h.db, ctx, u)
			if err != nil {
				return err
			}
		}
		sid, err := sqlite.AddSession(h.db, ctx, user)
		if err != nil {
			return err
		}
		session["user"] = user
		session["sid"] = sid
		// clear session info that was created for the login process.
		session["state"] = ""
		session["nonce"] = ""
		appKey := session["app_session_key"]
		session["app_session_key"] = ""
		appPort := session["app_port"]
		appState := session["app_state"]
		session["app_port"] = ""
		session["app_state"] = ""
		entryURL := session["entry_url"]
		session["entry_url"] = ""
		err = setSession(w, session)
		if err != nil {
			return err
		}
		if appPort != "" {
			return h.postAppLogin(ctx, w, user, appPort, appState)
		}
		if appKey != "" {
			encoded, err := h.newAppSession(ctx, user)
			if err != nil {
				return err
			}
			sess := AppSession{
				User:    user,
				Session: encoded,
			}
			h.apps.SendSession(appKey, sess)
			http.Redirect(w, r, "/app-login-completed", http.StatusSeeOther)
			return nil
		}
		http.Redirect(w, r, entryURL, http.StatusSeeOther)
		return nil

	}()
	handleError(w, err)
}

// newAppSession adds a session for an app and returns it encoded like the
// session cookie.
// The app gets its own session, so a logout in the browser keeps it.
func (h *loginHandler) newAppSession(ctx context.Context, user string) (string, error) {
	sid, err := sqlite.AddSession(h.db, ctx, user)
	if err != nil {
		return "", err
	}
	session := map[string]string{
		"user": user,
		"sid":  sid,
	}
	return secureCookie.Encode("session", session)
}

// postAppLogin adds an app session for the user and renders the page that
// posts it to the app's loopback port.
func (h *loginHandler) postAppLogin(ctx context.Context, w http.ResponseWriter, user, port, state string) error {
	action, err := appLoginAction(port, state)
	if err != nil {
		return err
	}
	encoded, err := h.newAppSession(ctx, user)
	if err != nil {
		return err
	}
	recipe := struct {
		Action  string
		User    string
		Session string
		State   string
	}{
		Action:  action,
		User:    user,
		Session: encoded,
		State:   state,
	}
	// The page holds the session.
	w.Header().Set("Cache-Control", "no-store")
	return Tmpl.ExecuteTemplate(w, "app_login_post.bml", recipe)
}

func (h *loginHandler) HandleAppLoginCompleted(w http.ResponseWriter, r *http.Request) {
	err := Tmpl.ExecuteTemplate(w, "app_login_completed.bml", nil)
	handleError(w, err)
}

// HandleAppLoginTest shows how to test an app login by hand in -dev mode.
func (h *loginHandler) HandleAppLoginTest(w http.ResponseWriter, r *http.Request) {
	err := Tmpl.ExecuteTemplate(w, "app_login_test.bml", nil)
	handleError(w, err)
}

func (h *loginHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	err := func() error {
		session, _ := getSession(r)
		sid := session["sid"]
		if sid != "" {
			err := sqlite.DeleteSession(h.db, r.Context(), sid)
			if err != nil {
				return err
			}
		}
		clearSession(w)
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil
	}()
	handleError(w, err)
}

type OIDCResponse struct {
	IDToken string `json:"id_token"`
}

type OIDCPayload struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Nonce         string `json:"nonce"`
}
