package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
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
	origOpen, origRead, origStdin := openBrowserFn, readAppKeyFn, loginStdinFn
	t.Cleanup(func() { openBrowserFn, readAppKeyFn, loginStdinFn = origOpen, origRead, origStdin })
	loginStdinFn = func() (io.Reader, bool) { return failingReader{t}, false }
}

// failingReader fails the test when the login command reads it.
type failingReader struct{ t *testing.T }

func (r failingReader) Read([]byte) (int, error) {
	r.t.Error("login read stdin")
	return 0, io.EOF
}

// typeAtTerminal makes the method prompt read input from a terminal.
func typeAtTerminal(input string) {
	loginStdinFn = func() (io.Reader, bool) { return strings.NewReader(input), true }
}

// failBrowser fails the test when login takes the browser path.
func failBrowser(t *testing.T) func(string) error {
	return func(string) error { t.Error("login opened a browser"); return nil }
}

// failAppKey fails the test when login takes the App Key path.
func failAppKey(t *testing.T) func() ([]byte, error) {
	return func() ([]byte, error) { t.Error("login asked for an app key"); return nil, io.EOF }
}

// fakeFlashduty is one server playing the Flashduty API and its
// authorization server. The API accepts the issued access token or app key
// "key-1".
type fakeFlashduty struct {
	srv *httptest.Server

	mu          sync.Mutex
	lastAuth    string
	devicePolls int
}

func newFakeFlashduty(t *testing.T) *fakeFlashduty {
	f := &fakeFlashduty{}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                         f.srv.URL,
			"authorization_endpoint":                         f.srv.URL + "/oauth/authorize",
			"token_endpoint":                                 f.srv.URL + "/oauth/token",
			"device_authorization_endpoint":                  f.srv.URL + "/oauth/device/code",
			"code_challenge_methods_supported":               []string{"S256"},
			"authorization_response_iss_parameter_supported": true,
		})
	})
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "flashduty-cli/") {
			t.Errorf("device request User-Agent = %q, want the CLI's", r.Header.Get("User-Agent"))
		}
		if r.PostForm.Get("client_id") != oauth.ClientID {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code":               "dc-1",
			"user_code":                 "BCDF-GHJK",
			"verification_uri":          f.srv.URL + "/oauth/device",
			"verification_uri_complete": f.srv.URL + "/oauth/device?user_code=BCDF-GHJK",
			"expires_in":                600,
			"interval":                  1,
		})
	})
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("grant_type") == oauth.DeviceCodeGrantType {
			f.mu.Lock()
			f.devicePolls++
			polls := f.devicePolls
			f.mu.Unlock()
			switch {
			case r.PostForm.Get("device_code") != "dc-1" || r.PostForm.Get("client_id") != oauth.ClientID:
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			case polls == 1:
				// The user has not approved yet.
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"authorization_pending"}`))
			default:
				_, _ = w.Write([]byte(`{"access_token":"oauth:a1","token_type":"Bearer","expires_in":3600,"refresh_token":"oauth:r1"}`))
			}
			return
		}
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
	readAppKeyFn = failAppKey(t)
	typeAtTerminal("1\n")

	out, err := execCommand("login", "--base-url", f.srv.URL)
	if err != nil {
		t.Fatalf("login: %v\n%s", err, out)
	}
	if !strings.Contains(out, "1) Browser sign-in") || !strings.Contains(out, "2) Device code") || !strings.Contains(out, "3) App Key") {
		t.Errorf("output = %q, want the sign-in method prompt", out)
	}
	if !strings.Contains(out, "No browser on this host?") || !strings.Contains(out, "flashduty login --device") {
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
	openBrowserFn = failBrowser(t)
	typeAtTerminal("3\n")

	out, err := execCommand("login")
	if err != nil {
		t.Fatalf("login: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Enter your Flashduty App Key:") {
		t.Errorf("output = %q, want the App Key prompt", out)
	}
	cfg := readConfig(t)
	if cfg.AppKey != "key-1" || cfg.OAuth != nil {
		t.Errorf("saved config = %+v, want the app key replacing the sign-in", cfg)
	}
}

func TestLoginMethodPrompt(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantAppKey bool
	}{
		{name: "empty input picks the browser", input: "\n"},
		{name: "invalid input asks again", input: "4\nbrowser\n3\n", wantAppKey: true},
		{name: "last line without newline", input: "3", wantAppKey: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupAuthTest(t)
			f := newFakeFlashduty(t)
			typeAtTerminal(tt.input)
			if tt.wantAppKey {
				readAppKeyFn = func() ([]byte, error) { return []byte("key-1"), nil }
				openBrowserFn = failBrowser(t)
			} else {
				readAppKeyFn = failAppKey(t)
				openBrowserFn = f.browser(t)
			}

			out, err := execCommand("login", "--base-url", f.srv.URL)
			if err != nil {
				t.Fatalf("login: %v\n%s", err, out)
			}
			if !strings.Contains(out, "Choose 1, 2 or 3 [1]:") {
				t.Errorf("output = %q, want the sign-in method prompt", out)
			}
			if cfg := readConfig(t); (cfg.AppKey == "key-1") != tt.wantAppKey || (cfg.OAuth != nil) == tt.wantAppKey {
				t.Errorf("saved config = %+v, want app key = %v", cfg, tt.wantAppKey)
			}
		})
	}
}

func TestLoginMethodPromptGivesUpAfterThreeInvalidChoices(t *testing.T) {
	setupAuthTest(t)
	readAppKeyFn = failAppKey(t)
	openBrowserFn = failBrowser(t)
	typeAtTerminal("4\n5\n6\n3\n")

	out, err := execCommand("login")
	if err == nil || !strings.Contains(err.Error(), "no valid sign-in method after 3 attempts") {
		t.Fatalf("error = %v, want giving up after 3 attempts\n%s", err, out)
	}
	if n := strings.Count(out, "Choose 1, 2 or 3"); n != 3 {
		t.Errorf("prompt shown %d times, want 3\n%s", n, out)
	}
}

func TestLoginMethodFlagsSkipPrompt(t *testing.T) {
	setupAuthTest(t)
	f := newFakeFlashduty(t)
	// setupAuthTest left a terminal-less stdin that fails the test when read.

	readAppKeyFn = failAppKey(t)
	openBrowserFn = f.browser(t)
	if out, err := execCommand("login", "--browser", "--base-url", f.srv.URL); err != nil {
		t.Fatalf("login --browser: %v\n%s", err, out)
	}
	if cfg := readConfig(t); cfg.OAuth == nil {
		t.Errorf("saved config = %+v, want a browser sign-in", cfg)
	}

	readAppKeyFn = func() ([]byte, error) { return []byte("key-1"), nil }
	openBrowserFn = failBrowser(t)
	if out, err := execCommand("login", "--app-key"); err != nil {
		t.Fatalf("login --app-key: %v\n%s", err, out)
	}
	if cfg := readConfig(t); cfg.AppKey != "key-1" || cfg.OAuth != nil {
		t.Errorf("saved config = %+v, want the app key", cfg)
	}
}

func TestLoginRejectsBothMethodFlags(t *testing.T) {
	setupAuthTest(t)
	readAppKeyFn = failAppKey(t)
	openBrowserFn = failBrowser(t)

	_, err := execCommand("login", "--browser", "--app-key")
	if err == nil || !strings.Contains(err.Error(), "none of the others can be") {
		t.Fatalf("error = %v, want --browser and --app-key rejected together", err)
	}
}

func TestLoginRejectsNoBrowserWithAppKey(t *testing.T) {
	setupAuthTest(t)
	readAppKeyFn = failAppKey(t)
	openBrowserFn = failBrowser(t)

	_, err := execCommand("login", "--no-browser", "--app-key")
	if err == nil || !strings.Contains(err.Error(), "none of the others can be") {
		t.Fatalf("error = %v, want --no-browser and --app-key rejected together", err)
	}
}

// urlWatcher buffers writes and invokes onURL once for the first http(s) URL
// written to it. Used to simulate an external caller reading stderr and
// opening the printed sign-in URL.
type urlWatcher struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	fired bool
	wg    sync.WaitGroup
	onURL func(string)
}

var httpURLPattern = regexp.MustCompile(`(https?://[^\s"'<>]+)\s`)

func (w *urlWatcher) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if !w.fired {
		if m := httpURLPattern.FindStringSubmatch(w.buf.String()); len(m) == 2 {
			u := m[1]
			w.fired = true
			w.wg.Add(1)
			go func() {
				defer w.wg.Done()
				w.onURL(u)
			}()
		}
	}
	return n, err
}

func (w *urlWatcher) Wait() {
	w.wg.Wait()
}

func (w *urlWatcher) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func TestLoginWithNoBrowserPrintsURLWithoutOpeningBrowser(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "no-browser alone", args: []string{"login", "--no-browser"}},
		{name: "browser and no-browser", args: []string{"login", "--browser", "--no-browser"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupAuthTest(t)
			f := newFakeFlashduty(t)
			openBrowserFn = failBrowser(t)
			readAppKeyFn = failAppKey(t)

			var gotURL string
			var urlMu sync.Mutex
			watcher := &urlWatcher{
				onURL: func(u string) {
					urlMu.Lock()
					gotURL = u
					urlMu.Unlock()
					_ = f.browser(t)(u)
				},
			}

			resetCommandFlags(rootCmd)
			outBuf := new(bytes.Buffer)
			rootCmd.SetOut(outBuf)
			rootCmd.SetErr(watcher)
			args := append(append([]string(nil), tc.args...), "--base-url", f.srv.URL)
			err := executeArgs(args)
			watcher.Wait()
			rootCmd.SetArgs(nil)
			rootCmd.SetOut(nil)
			rootCmd.SetErr(nil)
			resetCommandFlags(rootCmd)

			if err != nil {
				t.Fatalf("login %v: %v\nstdout=%s\nstderr=%s", tc.args, err, outBuf.String(), watcher.String())
			}
			stderr := watcher.String()
			if !strings.Contains(stderr, "Open this URL in a browser on this machine to sign in to Flashduty:") {
				t.Errorf("stderr = %q, want --no-browser prompt", stderr)
			}
			if strings.Contains(stderr, "Opening your browser") {
				t.Errorf("stderr = %q, must not claim browser was opened", stderr)
			}
			urlMu.Lock()
			captured := gotURL
			urlMu.Unlock()
			if !strings.HasPrefix(captured, f.srv.URL+"/oauth/authorize?") {
				t.Errorf("captured URL = %q, want authorize endpoint", captured)
			}
			if !strings.Contains(outBuf.String(), "Logged in successfully.") || !strings.Contains(outBuf.String(), "Ada") {
				t.Errorf("stdout = %q, want login success and identity", outBuf.String())
			}
			cfg := readConfig(t)
			if cfg.OAuth == nil || cfg.OAuth.AccessToken != "oauth:a1" {
				t.Errorf("saved config = %+v, want OAuth sign-in saved", cfg)
			}
		})
	}
}

func TestLoginWithDeviceSavesSignIn(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		stdin func()
	}{
		{name: "device flag", args: []string{"login", "--device"}},
		{name: "prompt choice", args: []string{"login"}, stdin: func() { typeAtTerminal("2\n") }},
		// setupAuthTest leaves a terminal-less stdin: nobody to ask and no
		// browser to rely on, so login uses the device code.
		{name: "no terminal", args: []string{"login"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupAuthTest(t)
			f := newFakeFlashduty(t)
			if err := config.Save(&config.Config{AppKey: "old-key"}); err != nil {
				t.Fatal(err)
			}
			openBrowserFn = failBrowser(t)
			readAppKeyFn = failAppKey(t)
			if tc.stdin != nil {
				tc.stdin()
			}

			out, err := execCommand(append(tc.args, "--base-url", f.srv.URL)...)
			if err != nil {
				t.Fatalf("login: %v\n%s", err, out)
			}
			for _, want := range []string{f.srv.URL + "/oauth/device\n", "BCDF-GHJK", "Logged in successfully.", "Ada"} {
				if !strings.Contains(out, want) {
					t.Errorf("output = %q, want it to contain %q", out, want)
				}
			}
			// Only the address and the code are printed, never a link that
			// carries the code.
			if strings.Contains(out, "user_code=") || strings.Contains(out, "dc-1") {
				t.Errorf("output = %q, want neither the complete URI nor the device code", out)
			}
			cfg := readConfig(t)
			if cfg.AppKey != "" || cfg.OAuth == nil || cfg.OAuth.AccessToken != "oauth:a1" || cfg.OAuth.RefreshToken != "oauth:r1" ||
				cfg.OAuth.TokenEndpoint != f.srv.URL+"/oauth/token" || cfg.OAuth.BaseURL != f.srv.URL {
				t.Fatalf("saved config = %+v / %+v, want the device sign-in replacing the app key", cfg, cfg.OAuth)
			}
		})
	}
}

func TestLoginRejectsDeviceWithOtherMethods(t *testing.T) {
	for _, other := range []string{"--browser", "--no-browser", "--app-key"} {
		setupAuthTest(t)
		readAppKeyFn = failAppKey(t)
		openBrowserFn = failBrowser(t)
		if _, err := execCommand("login", "--device", other); err == nil || !strings.Contains(err.Error(), "none of the others can be") {
			t.Errorf("login --device %s: error = %v, want the flags rejected together", other, err)
		}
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
