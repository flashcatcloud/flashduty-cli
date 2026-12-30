package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeDeviceAS answers the device endpoint and then the token endpoint with
// the scripted responses, in order; the last one repeats.
type fakeDeviceAS struct {
	srv *httptest.Server

	mu     sync.Mutex
	script []string
	polls  int
	forms  []map[string]string
}

func newFakeDeviceAS(t *testing.T, script ...string) (*fakeDeviceAS, *Metadata) {
	t.Helper()
	as := &fakeDeviceAS{script: script}
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("client_id") != ClientID {
			t.Errorf("device request client_id = %q", r.PostForm.Get("client_id"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code":      "dc-1",
			"user_code":        "BCDF-GHJK",
			"verification_uri": as.srv.URL + "/oauth/device",
			"expires_in":       600,
			"interval":         5,
		})
	})
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		as.mu.Lock()
		as.forms = append(as.forms, map[string]string{
			"grant_type": r.PostForm.Get("grant_type"), "device_code": r.PostForm.Get("device_code"), "client_id": r.PostForm.Get("client_id"),
		})
		step := as.script[min(as.polls, len(as.script)-1)]
		as.polls++
		as.mu.Unlock()
		if step == "ok" {
			_, _ = w.Write([]byte(`{"access_token":"oauth:a1","token_type":"Bearer","expires_in":3600,"refresh_token":"oauth:r1"}`))
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"` + step + `"}`))
	})
	as.srv = httptest.NewServer(mux)
	t.Cleanup(as.srv.Close)
	return as, &Metadata{
		Issuer:                      as.srv.URL,
		TokenEndpoint:               as.srv.URL + "/oauth/token",
		DeviceAuthorizationEndpoint: as.srv.URL + "/oauth/device/code",
	}
}

// recordWaits replaces pollWait with one that returns at once and records
// how long each poll would have waited.
func recordWaits(t *testing.T) *[]time.Duration {
	t.Helper()
	var waits []time.Duration
	orig := pollWait
	pollWait = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return ctx.Err()
	}
	t.Cleanup(func() { pollWait = orig })
	return &waits
}

func TestDeviceFlowPollsUntilApproved(t *testing.T) {
	waits := recordWaits(t)
	as, md := newFakeDeviceAS(t, "authorization_pending", "slow_down", "authorization_pending", "ok")

	da, err := StartDevice(context.Background(), http.DefaultClient, md)
	if err != nil {
		t.Fatal(err)
	}
	if da.UserCode != "BCDF-GHJK" || da.VerificationURI != as.srv.URL+"/oauth/device" || da.Interval != 5*time.Second ||
		time.Until(da.Expiry) < 9*time.Minute {
		t.Fatalf("device authorization = %+v", da)
	}
	tok, err := PollDevice(context.Background(), http.DefaultClient, md, da)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "oauth:a1" || tok.RefreshToken != "oauth:r1" {
		t.Fatalf("token = %+v", tok)
	}
	// Every poll waits the interval first; slow_down adds five seconds for
	// the rest of the flow.
	want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second}
	if len(*waits) != len(want) {
		t.Fatalf("waits = %v, want %v", *waits, want)
	}
	for i := range want {
		if (*waits)[i] != want[i] {
			t.Fatalf("waits = %v, want %v", *waits, want)
		}
	}
	for _, f := range as.forms {
		if f["grant_type"] != DeviceCodeGrantType || f["device_code"] != "dc-1" || f["client_id"] != ClientID {
			t.Fatalf("token request form = %v", f)
		}
	}
}

func TestDeviceFlowStops(t *testing.T) {
	for step, want := range map[string]string{
		"access_denied":  "the sign-in was denied",
		"expired_token":  "the code expired",
		"invalid_grant":  "device sign-in failed: invalid_grant",
		"invalid_client": "device sign-in failed: invalid_client",
	} {
		t.Run(step, func(t *testing.T) {
			recordWaits(t)
			_, md := newFakeDeviceAS(t, "authorization_pending", step)
			da, err := StartDevice(context.Background(), http.DefaultClient, md)
			if err != nil {
				t.Fatal(err)
			}
			_, err = PollDevice(context.Background(), http.DefaultClient, md, da)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("PollDevice = %v, want %q", err, want)
			}
		})
	}
}

func TestDeviceFlowGivesUpAtExpiry(t *testing.T) {
	recordWaits(t)
	_, md := newFakeDeviceAS(t, "authorization_pending")
	da := &DeviceAuthorization{DeviceCode: "dc-1", Expiry: time.Now().Add(-time.Second), Interval: time.Second}
	_, err := PollDevice(context.Background(), http.DefaultClient, md, da)
	if err == nil || !strings.Contains(err.Error(), "the code expired") {
		t.Fatalf("PollDevice = %v, want the code expired", err)
	}
}

func TestStartDeviceRejects(t *testing.T) {
	if _, err := StartDevice(context.Background(), http.DefaultClient, &Metadata{}); err == nil || !strings.Contains(err.Error(), "does not offer device sign-in") {
		t.Errorf("no device endpoint: %v", err)
	}

	for name, body := range map[string]string{
		"error response":      `{"error":"invalid_client"}`,
		"missing user code":   `{"device_code":"dc","verification_uri":"https://console.example.com/oauth/device","expires_in":600}`,
		"non-http verify uri": `{"device_code":"dc","user_code":"BCDF-GHJK","verification_uri":"javascript:alert(1)","expires_in":600}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(body, "error") {
					w.WriteHeader(http.StatusUnauthorized)
				}
				_, _ = w.Write([]byte(body))
			}))
			t.Cleanup(srv.Close)
			if _, err := StartDevice(context.Background(), http.DefaultClient, &Metadata{DeviceAuthorizationEndpoint: srv.URL}); err == nil {
				t.Fatal("StartDevice succeeded, want an error")
			}
		})
	}
}
