package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
	"github.com/flashcatcloud/flashduty-cli/internal/oauth"
)

// setupAuthTest isolates the config file and the credential environment.
func setupAuthTest(t *testing.T) {
	t.Helper()
	saveAndResetGlobals(t)
	home := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	} else {
		t.Setenv("HOME", home)
	}
	t.Setenv("FLASHDUTY_APP_KEY", "")
	t.Setenv("FLASHDUTY_BASE_URL", "")
	t.Setenv("FLASHDUTY_CRED_FD", "")
	newClientFn = defaultNewClient
	origOpen, origRead := openBrowserFn, readAppKeyFn
	t.Cleanup(func() { openBrowserFn, readAppKeyFn = origOpen, origRead })
}

// fakeFlashduty is one server playing the Flashduty API and its
// authorization server. The API accepts the issued access token or app key
// "key-1".
type fakeFlashduty struct {
	srv *httptest.Server

	mu       sync.Mutex
	lastAuth string
}

func newFakeFlashduty(t *testing.T) *fakeFlashduty {
	f := &fakeFlashduty{}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                           f.srv.URL,
			"authorization_endpoint":           f.srv.URL + "/oauth/authorize",
			"token_endpoint":                   f.srv.URL + "/oauth/token",
			"code_challenge_methods_supported": []string{"S256"},
			"authorization_response_iss_parameter_supported": true,
		})
	})
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("code") != "code-1" || r.PostForm.Get("client_id") != oauth.ClientID {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"oauth:a1","token_type":"Bearer","expires_in":3600,"refresh_token":"oauth:r1"}`))
	})
	mux.HandleFunc("/member/info", func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		f.mu.Lock()
		f.lastAuth = auth
		f.mu.Unlock()
		if auth != "Bearer oauth:a1" && r.URL.Query().Get("app_key") != "key-1" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"Unauthorized","message":"no"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"request_id":"r","data":{"account_name":"Acme","member_name":"Ada","email":"ada@example.com"}}`))
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// browser approves the sign-in: it follows the authorization URL to the
// loopback redirect the way the consent page does.
func (f *fakeFlashduty) browser(t *testing.T) func(string) error {
	return func(authURL string) error {
		u, _ := url.Parse(authURL)
		q := u.Query()
		cb, _ := url.Parse(q.Get("redirect_uri"))
		cb.RawQuery = url.Values{"code": {"code-1"}, "state": {q.Get("state")}, "iss": {f.srv.URL}}.Encode()
		resp, err := http.Get(cb.String())
		if err != nil {
			t.Errorf("follow redirect: %v", err)
			return nil
		}
		_ = resp.Body.Close()
		return nil
	}
}

func readConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Read()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestLoginWithBrowserSavesSignIn(t *testing.T) {
	setupAuthTest(t)
	f := newFakeFlashduty(t)
	if err := config.Save(&config.Config{AppKey: "old-key"}); err != nil {
		t.Fatal(err)
	}
	openBrowserFn = f.browser(t)

	out, err := execCommand("login", "--base-url", f.srv.URL)
	if err != nil {
		t.Fatalf("login: %v\n%s", err, out)
	}
	if !strings.Contains(out, "No browser on this host?") || !strings.Contains(out, "flashduty login --app-key") {
		t.Errorf("output = %q, want the hint for hosts without a browser", out)
	}
	if !strings.Contains(out, "Logged in successfully.") || !strings.Contains(out, "Ada") {
		t.Errorf("output = %q", out)
	}
	cfg := readConfig(t)
	if cfg.AppKey != "" || cfg.BaseURL != f.srv.URL || cfg.OAuth == nil {
		t.Fatalf("saved config = %+v, want the sign-in replacing the app key", cfg)
	}
	o := cfg.OAuth
	if o.BaseURL != f.srv.URL || o.TokenEndpoint != f.srv.URL+"/oauth/token" || o.AccessToken != "oauth:a1" || o.RefreshToken != "oauth:r1" || time.Until(o.Expiry) < 59*time.Minute {
		t.Errorf("saved sign-in = %+v", o)
	}

	// Later commands authenticate with the bearer token, not an app key.
	out, err = execCommand("whoami")
	if err != nil {
		t.Fatalf("whoami: %v\n%s", err, out)
	}
	if f.lastAuth != "Bearer oauth:a1" {
		t.Errorf("whoami Authorization = %q", f.lastAuth)
	}
	if !strings.Contains(out, "Auth:     OAuth sign-in") || strings.Contains(out, "oauth:a1") {
		t.Errorf("whoami output = %q, want the credential type and no token", out)
	}
}

func TestLoginWithAppKeyReplacesSignIn(t *testing.T) {
	setupAuthTest(t)
	f := newFakeFlashduty(t)
	if err := config.Save(&config.Config{BaseURL: f.srv.URL, OAuth: &config.OAuth{BaseURL: f.srv.URL, AccessToken: "x"}}); err != nil {
		t.Fatal(err)
	}
	readAppKeyFn = func() ([]byte, error) { return []byte("key-1"), nil }
	openBrowserFn = func(string) error { t.Error("--app-key opened a browser"); return nil }

	out, err := execCommand("login", "--app-key")
	if err != nil {
		t.Fatalf("login --app-key: %v\n%s", err, out)
	}
	cfg := readConfig(t)
	if cfg.AppKey != "key-1" || cfg.OAuth != nil {
		t.Errorf("saved config = %+v, want the app key replacing the sign-in", cfg)
	}
}

func TestLogoutRemovesSavedCredential(t *testing.T) {
	setupAuthTest(t)
	if err := config.Save(&config.Config{BaseURL: "https://api.example.com", OAuth: &config.OAuth{BaseURL: "https://api.example.com", AccessToken: "x"}}); err != nil {
		t.Fatal(err)
	}
	out, err := execCommand("logout")
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	cfg := readConfig(t)
	if cfg.OAuth != nil || cfg.AppKey != "" || cfg.BaseURL != "https://api.example.com" {
		t.Errorf("config after logout = %+v", cfg)
	}
	if !strings.Contains(out, "Logged out") {
		t.Errorf("output = %q", out)
	}
	if _, err := execCommand("whoami"); err == nil || !strings.Contains(err.Error(), "flashduty login") {
		t.Errorf("whoami after logout = %v, want a hint to log in", err)
	}
}

func TestResolveCredentialPrecedence(t *testing.T) {
	const base = "https://api.example.com"
	signIn := &config.OAuth{BaseURL: base, AccessToken: "oauth:a1"}
	tests := []struct {
		name     string
		saved    config.Config
		env      string
		flag     string
		baseFlag string
		want     string // kind:source-or-secret
		wantErr  string
	}{
		{name: "env app key beats saved sign-in", saved: config.Config{BaseURL: base, OAuth: signIn}, env: "env-key", want: "app_key:env-key"},
		{name: "flag beats env", saved: config.Config{BaseURL: base, OAuth: signIn}, env: "env-key", flag: "flag-key", want: "app_key:flag-key"},
		{name: "saved sign-in", saved: config.Config{BaseURL: base, OAuth: signIn}, want: "oauth:oauth:a1"},
		{name: "saved app key", saved: config.Config{BaseURL: base, AppKey: "file-key"}, want: "app_key:file-key"},
		{name: "sign-in is not sent to another base URL", saved: config.Config{BaseURL: base, OAuth: signIn}, baseFlag: "https://other.example.com", wantErr: "the saved sign-in is for https://api.example.com"},
		{name: "nothing saved", saved: config.Config{BaseURL: base}, wantErr: "not logged in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupAuthTest(t)
			if err := config.Save(&tt.saved); err != nil {
				t.Fatal(err)
			}
			t.Setenv("FLASHDUTY_APP_KEY", tt.env)
			flagAppKey, flagBaseURL = tt.flag, tt.baseFlag

			cred, err := resolveCredential()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := cred.Kind + ":" + cred.appKey
			if cred.oauth != nil {
				got = cred.Kind + ":" + cred.oauth.AccessToken
			}
			if got != tt.want {
				t.Errorf("credential = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestConfigSetAppKeyReplacesSignIn(t *testing.T) {
	setupAuthTest(t)
	if err := config.Save(&config.Config{BaseURL: "https://api.example.com", OAuth: &config.OAuth{BaseURL: "https://api.example.com", AccessToken: "x"}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLASHDUTY_BASE_URL", "https://env.example.com")
	if _, err := execCommand("config", "set", "app_key", "key-1"); err != nil {
		t.Fatal(err)
	}
	cfg := readConfig(t)
	if cfg.AppKey != "key-1" || cfg.OAuth != nil || cfg.BaseURL != "https://api.example.com" {
		t.Errorf("config = %+v, want the app key replacing the sign-in and the env base URL not persisted", cfg)
	}
}

func TestOpenBrowserOpensOnlyHTTPURLs(t *testing.T) {
	for _, u := range []string{"file:///etc/passwd", "javascript:alert(1)", "smb://host/share", "C:\\Windows\\notepad.exe"} {
		if err := openBrowser(u); err == nil || !strings.Contains(err.Error(), "not an http(s) URL") {
			t.Errorf("openBrowser(%q) = %v, want a refusal", u, err)
		}
	}
}
