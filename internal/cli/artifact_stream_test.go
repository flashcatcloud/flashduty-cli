package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/flashcatcloud/go-flashduty"
)

// The endpoint returns the file itself, not the {request_id, error, data}
// envelope gfStub always sends, so this test wires its own stub server. The
// body is JSON on purpose: a file that happens to be JSON must come out as
// written, not be decoded as an envelope.
func TestSafariArtifactStreamWritesFileVerbatim(t *testing.T) {
	saveAndResetGlobals(t)

	const file = `{"data":{"not":"an envelope"}}`
	var gotPath, gotToken, gotMode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.URL.Query().Get("t")
		gotMode = r.URL.Query().Get("mode")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, file)
	}))
	t.Cleanup(srv.Close)
	newClientFn = func() (*flashduty.Client, error) {
		return flashduty.NewClient("test-key", flashduty.WithBaseURL(srv.URL))
	}

	out, err := execCommand("safari", "artifact-stream", "--t", "tok_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/safari/artifact/stream" || gotToken != "tok_1" || gotMode != "download" {
		t.Fatalf("request = %s t=%q mode=%q", gotPath, gotToken, gotMode)
	}
	if out != file {
		t.Fatalf("output = %q, want %q", out, file)
	}
}

func TestSafariArtifactStreamRequiresToken(t *testing.T) {
	saveAndResetGlobals(t)
	if _, err := execCommand("safari", "artifact-stream"); err == nil {
		t.Fatal("expected an error without --t")
	}
}
