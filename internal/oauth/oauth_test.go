package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAS is an authorization server that plays both sides of the browser
// flow: its "browser" (the open callback from browser) follows the
// authorization URL straight to the loopback redirect.
type fakeAS struct {
	t   *testing.T
	srv *httptest.Server

	mu         sync.Mutex
	challenge  string
	redirect   string
	tokenCalls int
	verified   bool // the code exchange presented the verifier of the challenge
	// landed is where the callback sent the browser (its Location header).
	landed string
	// replay is the callback URL the browser was sent to.
	replay string
	// issueRefresh is the refresh_token the token endpoint returns next.
	issueRefresh string
	// tokenHandler, when set, answers token requests instead of the default.
	tokenHandler func(w http.ResponseWriter, form url.Values)
}

func newFakeAS(t *testing.T) *fakeAS {
	as := &fakeAS{t: t, issueRefresh: "refresh-1"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                           as.srv.URL,
			"authorization_endpoint":           as.srv.URL + "/oauth/authorize",
			"token_endpoint":                   as.srv.URL + "/oauth/token",
			"code_challenge_methods_supported": []string{"S256"},
			"authorization_response_iss_parameter_supported": true,
		})
	})
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse token form: %v", err)
		}
		as.mu.Lock()
		as.tokenCalls++
		handler := as.tokenHandler
		as.mu.Unlock()
		if handler != nil {
			handler(w, r.PostForm)
			return
		}
		as.serveCodeExchange(w, r.PostForm)
	})
	as.srv = httptest.NewServer(mux)
	t.Cleanup(as.srv.Close)
	return as
}

func (as *fakeAS) serveCodeExchange(w http.ResponseWriter, form url.Values) {
	as.mu.Lock()
	defer as.mu.Unlock()
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	switch {
	case form.Get("grant_type") != "authorization_code",
		form.Get("code") != "code-1",
		form.Get("client_id") != ClientID,
		form.Get("redirect_uri") != as.redirect:
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_request"})
		return
	case base64.RawURLEncoding.EncodeToString(sum[:]) != as.challenge:
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant", "error_description": "code_verifier mismatch"})
		return
	}
	as.verified = true
	writeToken(w, "access-1", as.issueRefresh, 3600)
}

func writeToken(w http.ResponseWriter, access, refresh string, expiresIn int) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    expiresIn,
		"refresh_token": refresh,
	})
}

// browser returns an open callback that checks the authorization request and
// delivers redirect(q) — the authorization response — to the redirect_uri.
func (as *fakeAS) browser(redirect func(q url.Values) url.Values) func(string) {
	return func(authURL string) {
		u, err := url.Parse(authURL)
		if err != nil {
			as.t.Fatalf("parse authorization URL: %v", err)
		}
		q := u.Query()
		if u.Path != "/oauth/authorize" || q.Get("response_type") != "code" || q.Get("client_id") != ClientID ||
			q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" {
			as.t.Errorf("authorization request = %s", authURL)
		}
		ru, err := url.Parse(q.Get("redirect_uri"))
		if err != nil || ru.Scheme != "http" || ru.Hostname() != "127.0.0.1" || ru.Port() == "" || ru.Path != "/callback" {
			as.t.Errorf("redirect_uri = %q", q.Get("redirect_uri"))
		}
		as.mu.Lock()
		as.challenge = q.Get("code_challenge")
		as.redirect = q.Get("redirect_uri")
		as.mu.Unlock()

		resp := url.Values{"code": {"code-1"}, "state": {q.Get("state")}, "iss": {as.srv.URL}}
		ru.RawQuery = redirect(resp).Encode()
		as.mu.Lock()
		as.replay = ru.String()
		as.mu.Unlock()
		res, err := noFollow.Get(ru.String())
		if err != nil {
			as.t.Errorf("follow redirect: %v", err)
			return
		}
		_ = res.Body.Close()
		if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			as.t.Errorf("callback page X-Content-Type-Options = %q, want nosniff", got)
		}
		if res.StatusCode != http.StatusFound {
			as.t.Errorf("callback status = %d, want 302", res.StatusCode)
		}
		as.mu.Lock()
		as.landed = res.Header.Get("Location")
		as.mu.Unlock()
	}
}

func (as *fakeAS) login(t *testing.T, redirect func(q url.Values) url.Values) (*Token, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	md, err := Discover(ctx, http.DefaultClient, as.srv.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	return Login(ctx, http.DefaultClient, md, as.browser(redirect))
}

func unchanged(q url.Values) url.Values { return q }

// noFollow is the test browser: it stops at the callback's answer so the
// test can see where the callback sends it.
var noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// assertLanded checks the browser was sent to the console's result page with
// the given status, on the authorization endpoint's origin.
func (as *fakeAS) assertLanded(t *testing.T, status string) {
	t.Helper()
	as.mu.Lock()
	defer as.mu.Unlock()
	if want := as.srv.URL + "/oauth/done?status=" + status; as.landed != want {
		t.Errorf("browser sent to %q, want %q", as.landed, want)
	}
}

func TestLoginCodeFlowWithPKCE(t *testing.T) {
	as := newFakeAS(t)
	tok, err := as.login(t, unchanged)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if tok.AccessToken != "access-1" || tok.RefreshToken != "refresh-1" {
		t.Errorf("token = %+v", tok)
	}
	if d := time.Until(tok.Expiry); d < 59*time.Minute || d > time.Hour {
		t.Errorf("expiry in %v, want about 1h", d)
	}
	as.assertLanded(t, "success")
	as.mu.Lock()
	defer as.mu.Unlock()
	if !as.verified {
		t.Error("the code exchange did not present the verifier matching the challenge")
	}
}

func TestLoginRejectsResponse(t *testing.T) {
	tests := []struct {
		name     string
		redirect func(q url.Values) url.Values
		want     string
	}{
		{
			name:     "issuer mismatch",
			redirect: func(q url.Values) url.Values { q.Set("iss", "https://attacker.example"); return q },
			want:     `issuer "https://attacker.example"`,
		},
		{
			name:     "issuer missing though advertised",
			redirect: func(q url.Values) url.Values { q.Del("iss"); return q },
			want:     "does not name its issuer",
		},
		{
			name: "user declined",
			redirect: func(q url.Values) url.Values {
				q.Del("code")
				q.Set("error", "access_denied")
				return q
			},
			want: "access_denied",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			as := newFakeAS(t)
			_, err := as.login(t, tt.redirect)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Login error = %v, want it to contain %q", err, tt.want)
			}
			as.assertLanded(t, "error")
			as.mu.Lock()
			defer as.mu.Unlock()
			if as.tokenCalls != 0 {
				t.Errorf("token endpoint called %d times for a rejected response", as.tokenCalls)
			}
		})
	}
}

// A response with another state is rejected without ending the sign-in, so a
// stray or forged request cannot abort it, and its code is never redeemed.
func TestLoginIgnoresForeignState(t *testing.T) {
	as := newFakeAS(t)
	var forgedStatus int
	tok, err := as.login(t, func(q url.Values) url.Values {
		forged := url.Values{"code": {"forged-code"}, "state": {"forged"}, "iss": {as.srv.URL}}
		as.mu.Lock()
		cb, _ := url.Parse(as.redirect)
		as.mu.Unlock()
		cb.RawQuery = forged.Encode()
		res, err := http.Get(cb.String())
		if err != nil {
			t.Fatalf("send forged response: %v", err)
		}
		_ = res.Body.Close()
		forgedStatus = res.StatusCode
		return q
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if forgedStatus != http.StatusBadRequest {
		t.Errorf("forged response status = %d, want 400", forgedStatus)
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if tok.AccessToken != "access-1" || as.tokenCalls != 1 {
		t.Errorf("token %+v after %d token calls, want the real code redeemed once", tok, as.tokenCalls)
	}
}

func TestLoginSurfacesTokenError(t *testing.T) {
	as := newFakeAS(t)
	as.tokenHandler = func(w http.ResponseWriter, _ url.Values) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant", "error_description": "code expired"})
	}
	_, err := as.login(t, unchanged)
	var te *TokenError
	if !errors.As(err, &te) || te.Code != "invalid_grant" {
		t.Fatalf("Login error = %v, want invalid_grant", err)
	}
	as.assertLanded(t, "error")
}

func TestLoginHonorsContext(t *testing.T) {
	as := newFakeAS(t)
	md, err := Discover(context.Background(), http.DefaultClient, as.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = Login(ctx, http.DefaultClient, md, func(string) {}) // the user never finishes
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Login error = %v, want deadline exceeded", err)
	}
}

func TestDiscoverRequiresSupport(t *testing.T) {
	notFound := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(notFound.Close)
	if _, err := Discover(context.Background(), http.DefaultClient, notFound.URL); err == nil || !strings.Contains(err.Error(), "--app-key") {
		t.Errorf("Discover on a server without metadata = %v, want a hint to use --app-key", err)
	}

	noPKCE := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"issuer":"x","authorization_endpoint":"x","token_endpoint":"x","code_challenge_methods_supported":["plain"]}`))
	}))
	t.Cleanup(noPKCE.Close)
	if _, err := Discover(context.Background(), http.DefaultClient, noPKCE.URL); err == nil || !strings.Contains(err.Error(), "S256") {
		t.Errorf("Discover without S256 = %v", err)
	}
}

func TestRefreshKeepsRefreshTokenWhenNotRotated(t *testing.T) {
	as := newFakeAS(t)
	as.tokenHandler = func(w http.ResponseWriter, form url.Values) {
		if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "r-old" || form.Get("client_id") != ClientID {
			t.Errorf("refresh form = %v", form)
		}
		writeToken(w, "a-new", "", 3600)
	}
	tok, err := Refresh(context.Background(), http.DefaultClient, as.srv.URL+"/oauth/token", "r-old")
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "a-new" || tok.RefreshToken != "r-old" {
		t.Errorf("token = %+v", tok)
	}
}

func TestCheckMetadata(t *testing.T) {
	valid := func(issuer string) *Metadata {
		return &Metadata{
			Issuer:                        issuer,
			AuthorizationEndpoint:         "https://console.example.com/oauth/authorize",
			TokenEndpoint:                 issuer + "/oauth/token",
			CodeChallengeMethodsSupported: []string{"S256"},
		}
	}
	tests := []struct {
		name    string
		base    string
		md      func() *Metadata
		wantErr string
	}{
		{name: "issuer is the base origin", base: "https://api.example.com", md: func() *Metadata { return valid("https://api.example.com") }},
		{name: "default port and path prefix", base: "https://API.example.com:443/gw", md: func() *Metadata { return valid("https://api.example.com") }},
		{name: "plain http install", base: "http://192.0.2.10:8080", md: func() *Metadata {
			md := valid("http://192.0.2.10:8080")
			md.AuthorizationEndpoint = "http://192.0.2.11/oauth/authorize"
			return md
		}},
		{name: "issuer of another server", base: "https://api.example.com", md: func() *Metadata { return valid("https://api.flashcat.cloud") }, wantErr: `names issuer "https://api.flashcat.cloud", expected https://api.example.com; use`},
		// An install reached at an internal address whose metadata names a
		// public issuer: refused, pointing at App Key sign-in.
		{name: "issuer differs from an internal http base", base: "http://192.0.2.10:11480", md: func() *Metadata {
			md := valid("https://console.dev.example.com")
			md.AuthorizationEndpoint = "https://console-fe.example.com/oauth/authorize"
			return md
		}, wantErr: `OAuth metadata names issuer "https://console.dev.example.com", expected http://192.0.2.10:11480; use 'flashduty login --app-key'`},
		{name: "authorization endpoint on the console host", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.AuthorizationEndpoint = "https://console.example.org/oauth/authorize"
			return md
		}},
		{name: "authorization endpoint not http(s)", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.AuthorizationEndpoint = "file:///etc/passwd"
			return md
		}, wantErr: "authorization_endpoint"},
		{name: "plain http endpoint under an https base", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.AuthorizationEndpoint = "http://console.example.com/oauth/authorize"
			return md
		}, wantErr: "authorization_endpoint"},
		{name: "plain http endpoint on loopback", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.AuthorizationEndpoint = "http://127.0.0.1:3000/oauth/authorize"
			return md
		}},
		{name: "token endpoint on another origin", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.TokenEndpoint = "https://collector.example.net/oauth/token"
			return md
		}, wantErr: "not on the issuer's origin"},
		{name: "unparsable authorization endpoint", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.AuthorizationEndpoint = "https://a%zz/"
			return md
		}, wantErr: "authorization_endpoint"},
		{name: "unparsable token endpoint", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.TokenEndpoint = "https://a%zz/"
			return md
		}, wantErr: "token_endpoint"},
		{name: "device endpoint on the issuer", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.DeviceAuthorizationEndpoint = "https://api.example.com/oauth/device/code"
			return md
		}},
		{name: "device endpoint on another origin", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.DeviceAuthorizationEndpoint = "https://collector.example.net/oauth/device/code"
			return md
		}, wantErr: "device_authorization_endpoint"},
		{name: "no S256", base: "https://api.example.com", md: func() *Metadata {
			md := valid("https://api.example.com")
			md.CodeChallengeMethodsSupported = []string{"plain"}
			return md
		}, wantErr: "S256"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkMetadata(tt.base, tt.md())
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("checkMetadata = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("checkMetadata = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// Only the first response with the right state is processed; a repeat (a
// reload, a second tab) is told the sign-in already finished.
func TestLoginProcessesOneResponse(t *testing.T) {
	as := newFakeAS(t)
	var repeat int
	as.tokenHandler = func(w http.ResponseWriter, form url.Values) {
		// While the first response is being redeemed, replay it.
		as.mu.Lock()
		cb := as.replay
		as.mu.Unlock()
		res, err := noFollow.Get(cb)
		if err != nil {
			t.Errorf("replay: %v", err)
		} else {
			_ = res.Body.Close()
			repeat = res.StatusCode
		}
		as.serveCodeExchange(w, form)
	}
	if _, err := as.login(t, unchanged); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if repeat != http.StatusConflict {
		t.Errorf("repeated response status = %d, want 409", repeat)
	}
	as.assertLanded(t, "success")
}

// Cancelling while the code is being redeemed ends the sign-in and still
// sends the browser to the error page.
func TestLoginCanceledDuringExchange(t *testing.T) {
	as := newFakeAS(t)
	release := make(chan struct{})
	defer close(release)
	as.tokenHandler = func(http.ResponseWriter, url.Values) { <-release }
	md, err := Discover(context.Background(), http.DefaultClient, as.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err = Login(ctx, http.DefaultClient, md, as.browser(unchanged))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Login error = %v, want deadline exceeded", err)
	}
	as.assertLanded(t, "error")
}

func TestResultPageFollowsAuthorizePath(t *testing.T) {
	as := newFakeAS(t)
	md, err := Discover(context.Background(), http.DefaultClient, as.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	md.AuthorizationEndpoint = as.srv.URL + "/console/oauth/authorize"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	browse := as.browser(unchanged)
	if _, err := Login(ctx, http.DefaultClient, md, func(u string) {
		browse(strings.Replace(u, "/console/oauth/authorize", "/oauth/authorize", 1))
	}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if want := as.srv.URL + "/console/oauth/done?status=success"; as.landed != want {
		t.Errorf("browser sent to %q, want %q", as.landed, want)
	}
}
