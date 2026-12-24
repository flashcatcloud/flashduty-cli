package oauth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
)

// transportEnv is a token endpoint plus an API that accepts one access token
// at a time, with the config file in a temporary home.
type transportEnv struct {
	t      *testing.T
	tokens *httptest.Server
	api    *httptest.Server

	mu           sync.Mutex
	valid        string // the access token the API accepts
	refreshCalls int
	apiBodies    []string
	// refresh answers refresh requests.
	refresh func(w http.ResponseWriter, form url.Values)
}

func newTransportEnv(t *testing.T) *transportEnv {
	t.Helper()
	home := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	} else {
		t.Setenv("HOME", home)
	}

	e := &transportEnv{t: t}
	e.tokens = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		e.mu.Lock()
		e.refreshCalls++
		refresh := e.refresh
		e.mu.Unlock()
		refresh(w, r.PostForm)
	}))
	t.Cleanup(e.tokens.Close)
	e.api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.apiBodies = append(e.apiBodies, string(body))
		if r.Header.Get("Authorization") != "Bearer "+e.valid {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(e.api.Close)
	return e
}

// rotate makes the token endpoint accept refresh token from and issue the pair
// (access, to), which the API then accepts.
func (e *transportEnv) rotate(from, access, to string) {
	e.refresh = func(w http.ResponseWriter, form url.Values) {
		if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != from || form.Get("client_id") != ClientID {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		e.mu.Lock()
		e.valid = access
		e.mu.Unlock()
		writeToken(w, access, to, 3600)
	}
}

// save writes a sign-in to the config file and returns it.
func (e *transportEnv) save(access, refresh string, expiry time.Time) config.OAuth {
	e.t.Helper()
	cred := config.OAuth{
		BaseURL:       e.api.URL,
		TokenEndpoint: e.tokens.URL,
		AccessToken:   access,
		RefreshToken:  refresh,
		Expiry:        expiry,
	}
	if err := config.Save(&config.Config{BaseURL: e.api.URL, OAuth: &cred}); err != nil {
		e.t.Fatal(err)
	}
	return cred
}

// call sends one API request through tr the way the SDK does: with the bearer
// token the client was built with.
func (e *transportEnv) call(tr *Transport, issued, body string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, e.api.URL+"/member/info", strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+issued)
	return tr.RoundTrip(req)
}

func (e *transportEnv) stored() *config.OAuth {
	e.t.Helper()
	cfg, err := config.Read()
	if err != nil {
		e.t.Fatal(err)
	}
	return cfg.OAuth
}

func TestTransportRefreshesBeforeExpiryAndPersistsRotation(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(30*time.Second))
	e.rotate("r1", "a2", "r2")

	tr := NewTransport(cred, http.DefaultTransport)
	resp, err := e.call(tr, "a1", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if e.refreshCalls != 1 {
		t.Errorf("refresh calls = %d, want 1", e.refreshCalls)
	}
	got := e.stored()
	if got == nil || got.AccessToken != "a2" || got.RefreshToken != "r2" || time.Until(got.Expiry) < 59*time.Minute {
		t.Fatalf("saved sign-in = %+v, want the rotated pair", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(config.ConfigPath())
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("config mode = %o, want 600", perm)
		}
	}

	// The next request uses the new token without another refresh.
	resp, err = e.call(tr, "a1", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || e.refreshCalls != 1 {
		t.Errorf("second call: status %d, refresh calls %d", resp.StatusCode, e.refreshCalls)
	}
}

func TestTransportRefreshesOn401AndReplaysBody(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(time.Hour)) // the server revoked a1 early
	e.rotate("r1", "a2", "r2")

	resp, err := e.call(NewTransport(cred, http.DefaultTransport), "a1", `{"page":1}`)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if len(e.apiBodies) != 2 || e.apiBodies[1] != `{"page":1}` {
		t.Errorf("API bodies = %q, want the body sent again", e.apiBodies)
	}
	if got := e.stored(); got.RefreshToken != "r2" {
		t.Errorf("saved refresh token = %q, want r2", got.RefreshToken)
	}
}

func TestTransportExpiredRefreshAsksToLogInAgain(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(-time.Minute))
	e.rotate("other", "a2", "r2") // r1 is no longer accepted

	_, err := e.call(NewTransport(cred, http.DefaultTransport), "a1", `{}`)
	if !errors.Is(err, ErrSignInExpired) {
		t.Fatalf("error = %v, want ErrSignInExpired", err)
	}
	if !strings.Contains(err.Error(), "run 'flashduty login' again") {
		t.Errorf("error %q does not tell the user to log in again", err)
	}
	if got := e.stored(); got.RefreshToken != "r1" {
		t.Errorf("saved sign-in changed to %+v", got)
	}
}

func TestTransportAdoptsPairRefreshedByAnotherProcess(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(time.Hour))
	// Another process rotated the pair after this one loaded the config.
	e.save("a2", "r2", time.Now().Add(time.Hour))
	e.valid = "a2"
	e.rotate("r2", "a3", "r3")

	resp, err := e.call(NewTransport(cred, http.DefaultTransport), "a1", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || e.refreshCalls != 0 {
		t.Errorf("status %d, refresh calls %d; want the saved pair used without a refresh", resp.StatusCode, e.refreshCalls)
	}
}

func TestTransportRecoversFromConcurrentRotation(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(-time.Minute))
	// Another process wins the race: it redeems r1 and saves its pair while
	// this process's refresh with r1 is in flight.
	e.refresh = func(w http.ResponseWriter, form url.Values) {
		e.save("a2", "r2", time.Now().Add(time.Hour))
		e.mu.Lock()
		e.valid = "a2"
		e.mu.Unlock()
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}

	resp, err := e.call(NewTransport(cred, http.DefaultTransport), "a1", `{}`)
	if err != nil {
		t.Fatalf("error = %v, want the other process's pair adopted", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d", resp.StatusCode)
	}
}

func TestTransportStopsAfterLogout(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(-time.Minute))
	e.rotate("r1", "a2", "r2")
	if err := config.Save(&config.Config{BaseURL: e.api.URL}); err != nil { // flashduty logout
		t.Fatal(err)
	}

	_, err := e.call(NewTransport(cred, http.DefaultTransport), "a1", `{}`)
	if !errors.Is(err, ErrSignInExpired) {
		t.Fatalf("error = %v, want ErrSignInExpired", err)
	}
	if e.refreshCalls != 0 || e.stored() != nil {
		t.Errorf("refresh calls %d, saved sign-in %+v; logout must not be undone", e.refreshCalls, e.stored())
	}
}

// closeTracker is a request body that records whether it was closed.
type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error {
	c.closed = true
	return nil
}

func TestTransportClosesBodyWhenNoTokenIsAvailable(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(time.Hour))
	if err := config.Save(&config.Config{BaseURL: e.api.URL}); err != nil { // flashduty logout
		t.Fatal(err)
	}

	body := &closeTracker{Reader: strings.NewReader(`{}`)}
	req, err := http.NewRequest(http.MethodPost, e.api.URL+"/member/info", body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer a1")
	if _, err := NewTransport(cred, http.DefaultTransport).RoundTrip(req); !errors.Is(err, ErrSignInExpired) {
		t.Fatalf("error = %v, want ErrSignInExpired", err)
	}
	if !body.closed {
		t.Error("request body left open after RoundTrip failed")
	}
}

func TestTransportLeavesOtherAuthorizationAlone(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(-time.Minute))
	e.valid = "trigger-token"

	resp, err := e.call(NewTransport(cred, http.DefaultTransport), "trigger-token", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || e.refreshCalls != 0 {
		t.Errorf("status %d, refresh calls %d", resp.StatusCode, e.refreshCalls)
	}
}

func TestTransportDoesNotUndoLogoutDuringRefresh(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(-time.Minute))
	e.refresh = func(w http.ResponseWriter, form url.Values) {
		if err := config.Save(&config.Config{BaseURL: e.api.URL}); err != nil { // flashduty logout, mid-refresh
			t.Error(err)
		}
		writeToken(w, "a2", "r2", 3600)
	}

	_, err := e.call(NewTransport(cred, http.DefaultTransport), "a1", `{}`)
	if !errors.Is(err, ErrSignInExpired) {
		t.Fatalf("error = %v, want ErrSignInExpired", err)
	}
	if got := e.stored(); got != nil {
		t.Errorf("saved sign-in = %+v after logout", got)
	}
}

func TestTransportSavesRotationWhenRequestIsCancelled(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(-time.Minute))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.rotate("r1", "a2", "r2")
	rotate := e.refresh
	e.refresh = func(w http.ResponseWriter, form url.Values) {
		cancel() // the user interrupts the command while the server rotates the pair
		rotate(w, form)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.api.URL+"/member/info", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer a1")
	if resp, err := NewTransport(cred, http.DefaultTransport).RoundTrip(req); err == nil {
		_ = resp.Body.Close()
	}
	if got := e.stored(); got.RefreshToken != "r2" {
		t.Errorf("saved refresh token = %q, want the rotated r2", got.RefreshToken)
	}
}

// Saving a rotated pair rewrites only the oauth block: a base_url changed by
// 'config set' and keys this version does not know survive.
func TestTransportRefreshKeepsConcurrentConfigChanges(t *testing.T) {
	e := newTransportEnv(t)
	cred := e.save("a1", "r1", time.Now().Add(-time.Minute))
	e.rotate("r1", "a2", "r2")
	rotate := e.refresh
	e.refresh = func(w http.ResponseWriter, form url.Values) {
		cfg, err := os.ReadFile(config.ConfigPath())
		if err != nil {
			t.Error(err)
		}
		// Another writer, between this process's read and its save.
		changed := strings.Replace(string(cfg), "base_url: "+e.api.URL+"\n", "base_url: https://changed.example.com\nfuture_key: keep\n", 1)
		if err := os.WriteFile(config.ConfigPath(), []byte(changed), 0o600); err != nil {
			t.Error(err)
		}
		rotate(w, form)
	}

	resp, err := e.call(NewTransport(cred, http.DefaultTransport), "a1", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	raw, err := os.ReadFile(config.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "future_key: keep") {
		t.Errorf("config lost an unknown key:\n%s", raw)
	}
	cfg := e.stored()
	all, _ := config.Read()
	if all.BaseURL != "https://changed.example.com" || cfg.RefreshToken != "r2" || cfg.AccessToken != "a2" {
		t.Errorf("config = base_url %q, oauth %+v; want the concurrent base_url and the rotated pair", all.BaseURL, cfg)
	}
}
