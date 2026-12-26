package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
	"github.com/flashcatcloud/flashduty-cli/internal/oauth"
)

func TestO11yCredentialRequestWriteEnvAndNoPlaintextOutput(t *testing.T) {
	setupAuthTest(t)

	const secretVal = "fdo11y_cn_topsecret_do_not_print_123456"
	var polls atomic.Int32
	var gotScope, gotCredName, gotStartAuth, gotCreateAuth string

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                         srv.URL,
				"authorization_endpoint":                         "https://console.example.com/oauth/authorize",
				"token_endpoint":                                 srv.URL + "/oauth/token",
				"device_authorization_endpoint":                  srv.URL + "/oauth/device/code",
				"response_types_supported":                       []string{"code"},
				"code_challenge_methods_supported":               []string{"S256"},
				"authorization_response_iss_parameter_supported": true,
			})
		case "/oauth/device/code":
			_ = r.ParseForm()
			gotScope = r.Form.Get("scope")
			gotCredName = r.Form.Get("credential_name")
			gotStartAuth = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dev-code-1",
				"user_code":        "BCDF-GHJK",
				"verification_uri": "https://console.example.com/oauth/device",
				"expires_in":       600,
				"interval":         1,
			})
		case "/oauth/token":
			if polls.Add(1) == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "oauth:short-lived-write-key-token",
				"token_type":   "Bearer",
				"expires_in":   120,
				"scope":        oauth.DeviceScopeO11yWriteKey,
			})
		case "/o11y/credential/create":
			gotCreateAuth = r.Header.Get("Authorization")
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"credential_id": "cred-uuid-1",
					"name":          body.Name,
					"prefix":        "fdo11y_cn_tops",
					"secret":        secretVal,
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	if err := config.Save(&config.Config{
		BaseURL: srv.URL,
		OAuth: &config.OAuth{
			BaseURL:       srv.URL,
			TokenEndpoint: srv.URL + "/oauth/token",
			AccessToken:   "oauth:user-session-token",
			RefreshToken:  "oauth:user-refresh-token",
			Expiry:        time.Now().Add(time.Hour),
		},
	}); err != nil {
		t.Fatal(err)
	}

	origClientFn := o11yWriteKeyHTTPClientFn
	t.Cleanup(func() { o11yWriteKeyHTTPClientFn = origClientFn })
	o11yWriteKeyHTTPClientFn = func(*credential) *http.Client { return srv.Client() }

	envPath := filepath.Join(t.TempDir(), "sub", "o11y.env")
	if err := os.MkdirAll(filepath.Dir(envPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envPath, []byte("EXISTING_VAR=keep-me\nFLASHDUTY_O11Y_WRITE_KEY=old-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	t.Cleanup(func() {
		rootCmd.SetOut(io.Discard)
		rootCmd.SetErr(io.Discard)
		resetO11yCredentialFlags(t)
	})

	err := executeArgs([]string{"o11y", "credential", "request", "--name", "prod-collector", "--write-env", envPath, "--json"})
	if err != nil {
		t.Fatalf("credential request failed: %v\nstderr: %s", err, stderr.String())
	}

	if gotScope != oauth.DeviceScopeO11yWriteKey {
		t.Errorf("scope = %q, want %q", gotScope, oauth.DeviceScopeO11yWriteKey)
	}
	if gotCredName != "prod-collector" {
		t.Errorf("credential_name = %q, want prod-collector", gotCredName)
	}
	if gotStartAuth != "Bearer oauth:user-session-token" {
		t.Errorf("start Authorization = %q, want user OAuth bearer", gotStartAuth)
	}
	if gotCreateAuth != "Bearer oauth:short-lived-write-key-token" {
		t.Errorf("create Authorization = %q, want short-lived write-key bearer", gotCreateAuth)
	}

	// Plaintext secret must NEVER appear in stdout or stderr.
	if strings.Contains(stdout.String(), secretVal) || strings.Contains(stderr.String(), secretVal) {
		t.Fatalf("plaintext secret leaked to output!\nstdout: %s\nstderr: %s", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "BCDF-GHJK") {
		t.Errorf("stderr missing user code: %s", stderr.String())
	}

	var res o11yCredentialResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal stdout JSON %q: %v", stdout.String(), err)
	}
	if res.CredentialID != "cred-uuid-1" || res.Name != "prod-collector" || res.Prefix != "fdo11y_cn_tops" {
		t.Fatalf("unexpected JSON result: %+v", res)
	}

	info, err := os.Stat(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("env file mode = %o, want 0600", perm)
	}
	rawEnv, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	wantEnv := "EXISTING_VAR=keep-me\nFLASHDUTY_O11Y_WRITE_KEY=" + secretVal + "\n"
	if string(rawEnv) != wantEnv {
		t.Errorf("env file content = %q, want %q", string(rawEnv), wantEnv)
	}
}

func TestO11yCredentialRequestK8sSecret(t *testing.T) {
	setupAuthTest(t)

	const secretVal = "fdo11y_cn_k8s_secret_value_999"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                         srv.URL,
				"authorization_endpoint":                         "https://console.example.com/oauth/authorize",
				"token_endpoint":                                 srv.URL + "/oauth/token",
				"device_authorization_endpoint":                  srv.URL + "/oauth/device/code",
				"response_types_supported":                       []string{"code"},
				"code_challenge_methods_supported":               []string{"S256"},
				"authorization_response_iss_parameter_supported": true,
			})
		case "/oauth/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dev-code-2",
				"user_code":        "WXYZ-BCDF",
				"verification_uri": "https://console.example.com/oauth/device",
				"expires_in":       600,
				"interval":         1,
			})
		case "/oauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "oauth:write-key-tok-2",
				"token_type":   "Bearer",
				"expires_in":   120,
				"scope":        oauth.DeviceScopeO11yWriteKey,
			})
		case "/o11y/credential/create":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"credential_id": "cred-uuid-2",
					"name":          "k8s-prod",
					"prefix":        "fdo11y_cn_k8s_",
					"secret":        secretVal,
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("FLASHDUTY_APP_KEY", "test-app-key-123")
	t.Setenv("FLASHDUTY_BASE_URL", srv.URL)

	origClientFn := o11yWriteKeyHTTPClientFn
	t.Cleanup(func() { o11yWriteKeyHTTPClientFn = origClientFn })
	o11yWriteKeyHTTPClientFn = func(*credential) *http.Client { return srv.Client() }

	var gotNS, gotName, gotKey, gotSecret string
	origApply := applyK8sSecretFn
	t.Cleanup(func() { applyK8sSecretFn = origApply })
	applyK8sSecretFn = func(_ context.Context, namespace, name, key, secret string) error {
		gotNS, gotName, gotKey, gotSecret = namespace, name, key, secret
		return nil
	}

	var stdout, stderr bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	t.Cleanup(func() {
		rootCmd.SetOut(io.Discard)
		rootCmd.SetErr(io.Discard)
		resetO11yCredentialFlags(t)
	})

	err := executeArgs([]string{"o11y", "credential", "request", "--name", "k8s-prod", "--k8s-secret", "observability/flashduty-write-key"})
	if err != nil {
		t.Fatalf("k8s-secret request failed: %v", err)
	}
	if gotNS != "observability" || gotName != "flashduty-write-key" || gotKey != defaultWriteKeyK8sKey || gotSecret != secretVal {
		t.Fatalf("k8s apply args = (%q, %q, %q, %q)", gotNS, gotName, gotKey, gotSecret)
	}
	if strings.Contains(stdout.String(), secretVal) || strings.Contains(stderr.String(), secretVal) {
		t.Fatalf("plaintext secret leaked to output!\nstdout: %s\nstderr: %s", stdout.String(), stderr.String())
	}

	// Manifest JSON builder check.
	manifest, err := buildK8sSecretManifest("observability", "flashduty-write-key", "write-key", secretVal)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(manifest, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["kind"] != "Secret" || parsed["type"] != "Opaque" {
		t.Fatalf("unexpected manifest: %s", string(manifest))
	}
}

func resetO11yCredentialFlags(t *testing.T) {
	t.Helper()
	cmd, _, err := rootCmd.Find([]string{"o11y", "credential", "request"})
	if err != nil {
		return
	}
	for _, f := range []string{"name", "write-env", "env-var", "k8s-secret", "k8s-key"} {
		_ = cmd.Flags().Set(f, cmd.Flags().Lookup(f).DefValue)
	}
	flagJSON = false
	flagOutputFormat = ""
}

func TestO11yCredentialRequestValidation(t *testing.T) {
	setupAuthTest(t)
	t.Cleanup(func() { resetO11yCredentialFlags(t) })

	for name, args := range map[string][]string{
		"missing destination": {"o11y", "credential", "request", "--name", "a"},
		"both destinations":   {"o11y", "credential", "request", "--name", "a", "--write-env", "/tmp/a", "--k8s-secret", "ns/s"},
		"invalid env var":     {"o11y", "credential", "request", "--name", "a", "--write-env", "/tmp/a", "--env-var", "BAD-VAR"},
		"invalid k8s secret":  {"o11y", "credential", "request", "--name", "a", "--k8s-secret", "a/b/c"},
	} {
		t.Run(name, func(t *testing.T) {
			resetO11yCredentialFlags(t)
			if err := executeArgs(args); err == nil {
				t.Fatalf("%s: expected error, got nil", name)
			}
		})
	}
}
