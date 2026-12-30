// Package oauth signs the CLI in to Flashduty with OAuth 2.1, against the
// authorization server the API base URL advertises (RFC 8414): either the
// authorization code flow with PKCE, a browser and a loopback redirect
// (RFC 8252), or the device authorization grant (RFC 8628) for hosts without
// a browser. It also refreshes the saved sign-in as requests need it.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// ClientID identifies the CLI to the authorization server: the URL of its
// client metadata document (draft-ietf-oauth-client-id-metadata-document).
// The document allows only the http://127.0.0.1/callback redirect, on any port.
const ClientID = "https://www.flashduty.com/oauth/flashduty-cli.json"

// Metadata is the part of the authorization server metadata the CLI uses.
type Metadata struct {
	Issuer                        string   `json:"issuer"`
	AuthorizationEndpoint         string   `json:"authorization_endpoint"`
	TokenEndpoint                 string   `json:"token_endpoint"`
	DeviceAuthorizationEndpoint   string   `json:"device_authorization_endpoint"`
	CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
	IssParameterSupported         bool     `json:"authorization_response_iss_parameter_supported"`
}

// Discover fetches the authorization server metadata of the Flashduty API at
// baseURL.
func Discover(ctx context.Context, hc *http.Client, baseURL string) (*Metadata, error) {
	u := strings.TrimRight(baseURL, "/") + "/.well-known/oauth-authorization-server"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("discover sign-in server: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s does not offer browser sign-in (HTTP %d from %s); use 'flashduty login --app-key'", baseURL, resp.StatusCode, u)
	}

	md := &Metadata{}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(md); err != nil {
		return nil, fmt.Errorf("discover sign-in server: decode %s: %w", u, err)
	}
	if err := checkMetadata(baseURL, md); err != nil {
		return nil, fmt.Errorf("discover sign-in server: %s: %w", u, err)
	}
	return md, nil
}

// checkMetadata accepts only metadata that keeps the sign-in with the server
// at baseURL. The issuer must be baseURL's own origin (RFC 8414 §3.3):
// otherwise a base URL that is not Flashduty could send the user to sign in
// at Flashduty and then receive the tokens with every API request. Tokens are
// redeemed only at the issuer's origin, and endpoints are http(s), plain http
// only when the base URL itself is http (a dev or on-premises install) or on
// loopback.
func checkMetadata(baseURL string, md *Metadata) error {
	base, err := url.Parse(baseURL)
	if err != nil {
		return fmt.Errorf("invalid base URL %q: %w", baseURL, err)
	}
	switch {
	case md.Issuer == "" || md.AuthorizationEndpoint == "" || md.TokenEndpoint == "":
		return errors.New("metadata lacks issuer, authorization_endpoint or token_endpoint")
	case !slices.Contains(md.CodeChallengeMethodsSupported, "S256"):
		return errors.New("the server does not support PKCE S256")
	}
	issuer, err := url.Parse(md.Issuer)
	if err != nil || origin(issuer) != origin(base) {
		return fmt.Errorf("the server's OAuth metadata names issuer %q, expected %s; use 'flashduty login --app-key'", md.Issuer, base.Scheme+"://"+base.Host)
	}
	for name, raw := range map[string]string{"authorization_endpoint": md.AuthorizationEndpoint, "token_endpoint": md.TokenEndpoint} {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || (base.Scheme != "http" && !isLoopback(u.Hostname())))) {
			return fmt.Errorf("%s %q must be an https URL", name, raw)
		}
	}
	if token, _ := url.Parse(md.TokenEndpoint); origin(token) != origin(issuer) {
		return fmt.Errorf("token_endpoint %q is not on the issuer's origin %s", md.TokenEndpoint, origin(issuer))
	}
	// The device endpoint is optional; when present it is where the device
	// code is minted, so it must belong to the issuer like the token endpoint.
	if md.DeviceAuthorizationEndpoint != "" {
		if device, err := url.Parse(md.DeviceAuthorizationEndpoint); err != nil || origin(device) != origin(issuer) {
			return fmt.Errorf("device_authorization_endpoint %q is not on the issuer's origin %s", md.DeviceAuthorizationEndpoint, origin(issuer))
		}
	}
	return nil
}

// origin is u's scheme, host and port, with the scheme's default port filled in.
func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Token is an issued token pair. A zero Expiry means the server gave no
// lifetime.
type Token struct {
	AccessToken  string
	RefreshToken string
	Expiry       time.Time
}

// TokenError is an error response from the token endpoint (RFC 6749 §5.2).
type TokenError struct {
	Code        string
	Description string
}

func (e *TokenError) Error() string {
	if e.Description != "" {
		return e.Code + ": " + e.Description
	}
	return e.Code
}

// Login signs in through the browser: it listens on an ephemeral 127.0.0.1
// port, calls open with the authorization URL for the user to visit, waits for
// the redirect carrying the authorization code, exchanges the code for tokens,
// and then sends the browser to the console's sign-in result page. ctx bounds
// the whole flow.
func Login(ctx context.Context, hc *http.Client, md *Metadata, open func(authURL string)) (*Token, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for the sign-in redirect: %w", err)
	}
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/callback", ln.Addr().(*net.TCPAddr).Port)

	verifier := randomString(32)
	state := randomString(16)
	sum := sha256.Sum256([]byte(verifier))

	authURL, err := url.Parse(md.AuthorizationEndpoint)
	if err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("invalid authorization_endpoint %q: %w", md.AuthorizationEndpoint, err)
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	authURL.RawQuery = q.Encode()

	// The page the browser lands on after the callback: the console's sign-in
	// result page, a sibling of its authorize page (so a console served under
	// a path prefix keeps it). The reason for a failure stays in the terminal.
	resultPage := func(status string) string {
		u := url.URL{Scheme: authURL.Scheme, Host: authURL.Host, Path: path.Join(path.Dir(authURL.Path), "done")}
		u.RawQuery = url.Values{"status": {status}}.Encode()
		return u.String()
	}

	type result struct {
		tok *Token
		err error
	}
	done := make(chan result, 1)
	var claimMu sync.Mutex
	claimed := false
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		q := r.URL.Query()
		// A response without this attempt's state is not ours (a stale tab, a
		// forged request): reject it and keep waiting for the real one.
		if q.Get("state") != state {
			http.Error(w, "This sign-in response does not belong to the running 'flashduty login' (state mismatch).", http.StatusBadRequest)
			return
		}
		claimMu.Lock()
		first := !claimed
		claimed = true
		claimMu.Unlock()
		if !first {
			http.Error(w, "This sign-in has already finished. Return to the terminal.", http.StatusConflict)
			return
		}
		// Redeem the code before answering, so the page reports the outcome of
		// the whole sign-in rather than of the redirect alone.
		var res result
		code, err := readCallback(q, md)
		if err != nil {
			res.err = err
		} else {
			res.tok, res.err = requestToken(ctx, hc, md.TokenEndpoint, url.Values{
				"grant_type":    {"authorization_code"},
				"code":          {code},
				"redirect_uri":  {redirectURI},
				"client_id":     {ClientID},
				"code_verifier": {verifier},
			})
		}
		done <- res
		status := "success"
		if res.err != nil {
			status = "error"
		}
		http.Redirect(w, r, resultPage(status), http.StatusFound)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		// Let the redirect finish sending before the listener goes away.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	open(authURL.String())

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for the browser sign-in: %w", ctx.Err())
	case res := <-done:
		return res.tok, res.err
	}
}

// readCallback validates an authorization response carrying this sign-in's
// state and returns its code. iss binds the response to the server the request
// was sent to (RFC 9207) and is checked before the response is acted on.
func readCallback(q url.Values, md *Metadata) (string, error) {
	switch iss := q.Get("iss"); {
	case iss != "" && iss != md.Issuer:
		return "", fmt.Errorf("the sign-in response came from issuer %q, expected %q", iss, md.Issuer)
	case iss == "" && md.IssParameterSupported:
		return "", errors.New("the sign-in response does not name its issuer")
	}
	if e := q.Get("error"); e != "" {
		return "", fmt.Errorf("sign-in was not completed: %v", &TokenError{Code: e, Description: q.Get("error_description")})
	}
	code := q.Get("code")
	if code == "" {
		return "", errors.New("the sign-in response carries no authorization code")
	}
	return code, nil
}

// Refresh exchanges a refresh token for a new token pair. The server rotates
// refresh tokens; when it returns none, the old one stays valid.
func Refresh(ctx context.Context, hc *http.Client, tokenEndpoint, refreshToken string) (*Token, error) {
	tok, err := requestToken(ctx, hc, tokenEndpoint, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {ClientID},
	})
	if err != nil {
		return nil, err
	}
	if tok.RefreshToken == "" {
		tok.RefreshToken = refreshToken
	}
	return tok, nil
}

func requestToken(ctx context.Context, hc *http.Client, tokenEndpoint string, form url.Values) (*Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var body struct {
		AccessToken      string `json:"access_token"`
		TokenType        string `json:"token_type"`
		ExpiresIn        int64  `json:"expires_in"`
		RefreshToken     string `json:"refresh_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
	if body.Error != "" {
		return nil, &TokenError{Code: body.Error, Description: body.ErrorDescription}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token request: HTTP %d", resp.StatusCode)
	}
	switch {
	case decodeErr != nil:
		return nil, fmt.Errorf("token request: decode response: %w", decodeErr)
	case body.AccessToken == "":
		return nil, errors.New("token request: response has no access_token")
	case !strings.EqualFold(body.TokenType, "bearer"):
		return nil, fmt.Errorf("token request: unsupported token_type %q", body.TokenType)
	}
	tok := &Token{AccessToken: body.AccessToken, RefreshToken: body.RefreshToken}
	if body.ExpiresIn > 0 {
		tok.Expiry = time.Now().Add(time.Duration(body.ExpiresIn) * time.Second)
	}
	return tok, nil
}

func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
