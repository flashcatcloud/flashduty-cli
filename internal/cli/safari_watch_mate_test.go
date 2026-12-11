package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flashcatcloud/go-flashduty"
)

// mateServer serves a Mate session m1 that dispatched one task w1, and a
// classic session c1.
func newMateServer(t *testing.T) *flashduty.Client {
	t.Helper()
	streams := map[string]string{
		"m1": sse(replyFrame("m-e1", "r1", "r1", "result", "on it", 1), settleFrame("m-e2", "r1", 2, 0)),
		"w1": sse(replyFrame("w-e1", "wi1", "wi1", "result", "disk full on db-1", 6), settleFrame("w-e2", "wi1", 7, 0)),
		"c1": sse(replyFrame("c-e1", "r1", "r1", "result", "done", 1), settleFrame("c-e2", "r1", 2, 0)),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SessionID string `json:"session_id"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		switch r.URL.Path {
		case "/safari/session/subscribe":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, streams[body.SessionID])
		case "/safari/session/get":
			data := map[string]any{"events": []any{}, "pending_messages": []any{},
				"session": map[string]any{"session_id": body.SessionID, "is_running": false}}
			if body.SessionID == "m1" {
				data["mode"] = "mate"
				data["workers"] = []any{
					map[string]any{"session_id": "w1", "title": "check db", "status": "completed", "updated_at": 5},
					map[string]any{"session_id": "w0", "title": "older task", "status": "completed", "updated_at": 0},
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"request_id": "r", "data": data})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := flashduty.NewClient("k", flashduty.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func runTestWatch(t *testing.T, c *flashduty.Client, sessionID string) []map[string]any {
	t.Helper()
	var out, errw bytes.Buffer
	r := newWatchRunner(c, sessionID, "r1", 0, &out, &errw)
	r.backoff = func(int) time.Duration { return time.Millisecond }
	r.confirmGap = time.Millisecond
	r.taskPoll = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.watchSession(ctx); err != nil {
		t.Fatalf("watch: %v (stderr %s)", err, errw.String())
	}
	var lines []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("line is not JSON: %q", l)
		}
		lines = append(lines, m)
	}
	return lines
}

func TestWatchMateFollowsItsTasks(t *testing.T) {
	lines := runTestWatch(t, newMateServer(t), "m1")
	bySession := map[string][]string{}
	for _, m := range lines {
		sid, _ := m["session_id"].(string)
		msg, _ := m["message"].(string)
		bySession[sid] = append(bySession[sid], m["type"].(string)+":"+msg)
	}
	if got := strings.Join(bySession["m1"], ","); got != "reply:on it,settled:" {
		t.Errorf("Mate lines = %q", got)
	}
	if got := strings.Join(bySession["w1"], ","); got != "reply:disk full on db-1,settled:" {
		t.Errorf("task lines = %q", got)
	}
	if _, ok := bySession["w0"]; ok {
		t.Errorf("a task last updated before the request began must not be followed: %v", bySession)
	}
}

func TestWatchClassicSessionFollowsOnlyItself(t *testing.T) {
	lines := runTestWatch(t, newMateServer(t), "c1")
	for _, m := range lines {
		if m["session_id"] != "c1" {
			t.Errorf("line from another session: %v", m)
		}
	}
	if len(lines) != 2 {
		t.Errorf("lines = %v", lines)
	}
}
