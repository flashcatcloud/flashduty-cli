package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flashcatcloud/go-flashduty"
)

// serveJSONBody points the CLI at a server that records each request body and
// answers with reply.
func serveJSONBody(t *testing.T, reply http.HandlerFunc) *map[string]any {
	t.Helper()
	got := new(map[string]any)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, got)
		reply(w, r)
	}))
	t.Cleanup(srv.Close)
	newClientFn = func() (*flashduty.Client, error) {
		return flashduty.NewClient("test-key", flashduty.WithBaseURL(srv.URL))
	}
	return got
}

func TestSessionReplaySegmentsStreams(t *testing.T) {
	for _, segments := range []string{"{\"records\":[1]}\n", "{\"records\":[1]}\n{\"records\":[2]}\n"} {
		saveAndResetGlobals(t)
		serveJSONBody(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.Header().Set("X-Search-After-Ctx", "CURSOR")
			_, _ = io.WriteString(w, segments)
		})
		stdout, stderr, err := execCommandSplit("rum", "session-replay-segments", "s1", "--json")
		if err != nil {
			t.Fatal(err)
		}
		if stdout != segments || !strings.Contains(stderr, "--search-after-ctx CURSOR") {
			t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
		}
	}
}

func TestSessionReplaySegmentsURLMode(t *testing.T) {
	saveAndResetGlobals(t)
	serveJSONBody(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":{"items":["https://example.com/seg"],"search_after_ctx":""}}`)
	})
	out, err := execCommand("rum", "session-replay-segments", "s1", "--url-mode", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "https://example.com/seg") {
		t.Errorf("output = %q", out)
	}
}

// The server validates the configuration, so what the caller wrote must reach it:
// a mistyped knob, an explicit false, and no enabled where none was given.
func TestRemoteConfigUpdateSendsConfigVerbatim(t *testing.T) {
	for _, config := range []string{
		`{"default":{"sessionSamplingRate":20},"enabled":true}`,
		`{"default":{},"enabled":false}`,
		`{"default":{}}`,
	} {
		saveAndResetGlobals(t)
		sent := serveJSONBody(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"data":{"version":2}}`)
		})
		if _, err := execCommand("rum", "application-remote-config-update", "app", "--data", `{"config":`+config+`}`); err != nil {
			t.Fatal(err)
		}
		if got, _ := json.Marshal((*sent)["config"]); string(got) != config {
			t.Errorf("sent config %s, want %s", got, config)
		}
	}
}
