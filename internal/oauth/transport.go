package oauth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
)

// ErrSignInExpired means the saved sign-in can no longer be refreshed.
var ErrSignInExpired = errors.New("your Flashduty sign-in has expired or was revoked; run 'flashduty login' again")

// refreshMargin is how long before expiry an access token is refreshed, so a
// token does not expire between the check and the server reading it.
const refreshMargin = time.Minute

// Transport authenticates API requests with the saved sign-in. It replaces the
// bearer token the client was built with by the current access token,
// refreshes the token shortly before it expires and once more when the server
// answers 401, and saves each rotated token pair to the config file.
//
// The config file is shared by every CLI process, and a refresh invalidates
// the previous token pair. Transport therefore reads the saved pair before
// each request, and a refresh rejected because another process redeemed the
// same refresh token adopts the pair that process saves.
type Transport struct {
	base   http.RoundTripper
	hc     *http.Client // token endpoint client
	issued string       // the bearer header value the SDK puts on requests

	mu   sync.Mutex
	cred config.OAuth
}

// NewTransport returns a Transport for cred, the sign-in loaded from the
// config file, sending requests through base.
func NewTransport(cred config.OAuth, base http.RoundTripper) *Transport {
	return &Transport{
		base:   base,
		hc:     &http.Client{Timeout: 30 * time.Second},
		issued: "Bearer " + cred.AccessToken,
		cred:   cred,
	}
}

// RoundTrip implements http.RoundTripper. A request carrying any other
// Authorization (an endpoint with its own bearer token) passes through as is.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("Authorization") != t.issued {
		return t.base.RoundTrip(req)
	}
	access, err := t.accessToken(req.Context())
	if err != nil {
		// RoundTrip must close the body even when it sends nothing.
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	resp, err := t.send(req, access, req.Body)
	// A request whose body cannot be replayed (a streamed upload) is not retried.
	if err != nil || resp.StatusCode != http.StatusUnauthorized || (req.Body != nil && req.GetBody == nil) {
		return resp, err
	}
	_ = resp.Body.Close()
	if access, err = t.refresh(req.Context(), access); err != nil {
		return nil, err
	}
	var body io.ReadCloser
	if req.Body != nil {
		if body, err = req.GetBody(); err != nil {
			return nil, err
		}
	}
	return t.send(req, access, body)
}

func (t *Transport) send(req *http.Request, access string, body io.ReadCloser) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Body = body
	r.Header.Set("Authorization", "Bearer "+access)
	return t.base.RoundTrip(r)
}

// accessToken returns the saved access token, refreshed first when it is about
// to expire. It reads the config file each time, so a pair another process
// rotated (which invalidates this process's copy) is picked up before the
// request goes out.
func (t *Transport) accessToken(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.reload(); err != nil {
		return "", err
	}
	if !t.expiring() {
		return t.cred.AccessToken, nil
	}
	return t.refreshLocked(ctx)
}

// refresh replaces the rejected access token stale and returns the new one.
func (t *Transport) refresh(ctx context.Context, stale string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.reload(); err != nil {
		return "", err
	}
	if t.cred.AccessToken != stale && !t.expiring() {
		return t.cred.AccessToken, nil // another request or process already refreshed it
	}
	return t.refreshLocked(ctx)
}

func (t *Transport) expiring() bool {
	return !t.cred.Expiry.IsZero() && time.Until(t.cred.Expiry) < refreshMargin
}

// refreshLocked redeems the refresh token and saves the rotated pair. The
// server invalidates the old pair as soon as it answers, so the exchange is
// not cancelled with the request that triggered it. A response that is lost
// anyway (a network timeout, the process killed before the save) loses the
// sign-in: the saved refresh token is already invalid and the next refresh
// asks the user to run 'flashduty login' again.
func (t *Transport) refreshLocked(ctx context.Context) (string, error) {
	used := t.cred.RefreshToken
	tok, err := Refresh(context.WithoutCancel(ctx), t.hc, t.cred.TokenEndpoint, used)
	if err != nil {
		var te *TokenError
		if !errors.As(err, &te) || te.Code != "invalid_grant" {
			return "", fmt.Errorf("refresh Flashduty sign-in: %w", err)
		}
		return t.awaitRotation(used)
	}

	next := t.cred
	next.AccessToken = tok.AccessToken
	next.RefreshToken = tok.RefreshToken
	next.Expiry = tok.Expiry
	err = config.UpdateOAuth(func(saved *config.OAuth) (*config.OAuth, error) {
		switch {
		case saved == nil || saved.BaseURL != t.cred.BaseURL:
			return nil, ErrSignInExpired // logged out meanwhile: do not save the sign-in back
		case saved.RefreshToken != used:
			next = *saved // a new login replaced the pair meanwhile; keep it
		}
		return &next, nil
	})
	if errors.Is(err, ErrSignInExpired) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("save refreshed Flashduty sign-in: %w", err)
	}
	t.cred = next
	return t.cred.AccessToken, nil
}

// rotationWait bounds how long a rejected refresh waits for the process that
// redeemed the same refresh token first to save the pair it got.
const rotationWait = 2 * time.Second

// awaitRotation handles a refresh token the server rejected. When another
// process redeemed it moments earlier, that process saves the new pair shortly;
// adopt it. Otherwise the sign-in has expired or was revoked.
func (t *Transport) awaitRotation(used string) (string, error) {
	for deadline := time.Now().Add(rotationWait); ; time.Sleep(100 * time.Millisecond) {
		if err := t.reload(); err != nil {
			return "", err
		}
		if t.cred.RefreshToken != used {
			return t.cred.AccessToken, nil
		}
		if time.Now().After(deadline) {
			return "", ErrSignInExpired
		}
	}
}

// reload adopts the sign-in saved in the config file, which another process
// may have refreshed. A sign-in removed or replaced by one for another base
// URL (logout, login elsewhere) ends this one too.
func (t *Transport) reload() error {
	cfg, err := config.Read()
	if err != nil {
		return err
	}
	if cfg.OAuth == nil || cfg.OAuth.BaseURL != t.cred.BaseURL {
		return ErrSignInExpired
	}
	t.cred = *cfg.OAuth
	return nil
}
