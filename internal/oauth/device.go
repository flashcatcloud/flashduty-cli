package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DeviceCodeGrantType is the token request grant_type of RFC 8628.
const DeviceCodeGrantType = "urn:ietf:params:oauth:grant-type:device_code"

// DeviceScopeO11yWriteKey is the device authorization scope for requesting a
// human-approved Observability write credential.
const DeviceScopeO11yWriteKey = "o11y:write_key"

// DeviceRequestOptions configures an optional scoped device authorization request.
type DeviceRequestOptions struct {
	Scope          string
	CredentialName string
	AuthHeader     string
	AppKey         string
}

// defaultPollInterval is RFC 8628 §3.2's interval when the server names none.
const defaultPollInterval = 5 * time.Second

// slowDownStep is how much a slow_down response lengthens the interval
// (RFC 8628 §3.5).
const slowDownStep = 5 * time.Second

// DeviceAuthorization is a started device sign-in (RFC 8628 §3.2): the user
// visits VerificationURI on any device and enters UserCode while the CLI
// polls with DeviceCode.
type DeviceAuthorization struct {
	DeviceCode      string
	UserCode        string
	VerificationURI string
	// Expiry is when the codes stop working.
	Expiry   time.Time
	Interval time.Duration
}

// StartDevice asks the authorization server for a device code and user code.
func StartDevice(ctx context.Context, hc *http.Client, md *Metadata) (*DeviceAuthorization, error) {
	return StartDeviceWithOptions(ctx, hc, md, DeviceRequestOptions{})
}

// StartDeviceWithOptions starts a device authorization request with optional
// scope, credential name, and caller authentication headers.
func StartDeviceWithOptions(ctx context.Context, hc *http.Client, md *Metadata, opts DeviceRequestOptions) (*DeviceAuthorization, error) {
	if md.DeviceAuthorizationEndpoint == "" {
		return nil, errors.New("the server does not offer device sign-in; use 'flashduty login --app-key'")
	}
	form := url.Values{"client_id": {ClientID}}
	if opts.Scope != "" {
		form.Set("scope", opts.Scope)
	}
	if opts.CredentialName != "" {
		form.Set("credential_name", opts.CredentialName)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, md.DeviceAuthorizationEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if opts.AuthHeader != "" {
		req.Header.Set("Authorization", opts.AuthHeader)
	}
	if opts.AppKey != "" {
		req.Header.Set("Fd-App-Key", opts.AppKey)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("device authorization request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var body struct {
		DeviceCode       string `json:"device_code"`
		UserCode         string `json:"user_code"`
		VerificationURI  string `json:"verification_uri"`
		ExpiresIn        int64  `json:"expires_in"`
		Interval         int64  `json:"interval"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
	if body.Error != "" {
		return nil, fmt.Errorf("device authorization request: %w", &TokenError{Code: body.Error, Description: body.ErrorDescription})
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("device authorization request: HTTP %d", resp.StatusCode)
	}
	if decodeErr != nil {
		return nil, fmt.Errorf("device authorization request: decode response: %w", decodeErr)
	}
	if body.DeviceCode == "" || body.UserCode == "" || body.ExpiresIn <= 0 {
		return nil, errors.New("device authorization request: response lacks device_code, user_code or expires_in")
	}
	// The user is told to open this address, so it must be a web page.
	if u, err := url.Parse(body.VerificationURI); err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("device authorization request: verification_uri %q is not an http(s) URL", body.VerificationURI)
	}
	da := &DeviceAuthorization{
		DeviceCode:      body.DeviceCode,
		UserCode:        body.UserCode,
		VerificationURI: body.VerificationURI,
		Expiry:          time.Now().Add(time.Duration(body.ExpiresIn) * time.Second),
		Interval:        time.Duration(body.Interval) * time.Second,
	}
	if da.Interval <= 0 {
		da.Interval = defaultPollInterval
	}
	return da, nil
}

// pollWait waits d or until ctx ends. Tests replace it.
var pollWait = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// PollDevice polls the token endpoint until the user approves or denies the
// device sign-in, or its codes expire. It waits the server's interval before
// every request and lengthens it on slow_down.
func PollDevice(ctx context.Context, hc *http.Client, md *Metadata, da *DeviceAuthorization) (*Token, error) {
	ctx, cancel := context.WithDeadline(ctx, da.Expiry)
	defer cancel()
	interval := da.Interval
	form := url.Values{
		"grant_type":  {DeviceCodeGrantType},
		"device_code": {da.DeviceCode},
		"client_id":   {ClientID},
	}
	for {
		if err := pollWait(ctx, interval); err != nil {
			if errors.Is(err, context.DeadlineExceeded) && !time.Now().Before(da.Expiry) {
				return nil, errors.New("the code expired before the sign-in was approved; run 'flashduty login --device' again")
			}
			return nil, fmt.Errorf("waiting for the device sign-in: %w", err)
		}
		tok, err := requestToken(ctx, hc, md.TokenEndpoint, form)
		if err == nil {
			return tok, nil
		}
		var te *TokenError
		if !errors.As(err, &te) {
			return nil, err
		}
		switch te.Code {
		case "authorization_pending":
		case "slow_down":
			interval += slowDownStep
		case "access_denied":
			return nil, errors.New("the sign-in was denied")
		case "expired_token":
			return nil, errors.New("the code expired before the sign-in was approved; run 'flashduty login --device' again")
		default:
			return nil, fmt.Errorf("device sign-in failed: %w", te)
		}
	}
}
