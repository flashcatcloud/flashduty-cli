package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/flashcatcloud/go-flashduty"
)

// The model-update body carries only the flags the user set: an omitted flag
// keeps the account's current model, and an empty value restores the default.
func TestSafariModelUpdateSendsOnlySetFlags(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want map[string]any
	}{
		"one model":     {[]string{"--mate-model", "pro"}, map[string]any{"mate_model": "pro"}},
		"restore empty": {[]string{"--default-model", ""}, map[string]any{"default_model": ""}},
		"both":          {[]string{"--default-model", "max", "--mate-model", "lite"}, map[string]any{"default_model": "max", "mate_model": "lite"}},
	} {
		t.Run(name, func(t *testing.T) {
			saveAndResetGlobals(t)
			var got map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/safari/model/update" {
					t.Errorf("path = %s", r.URL.Path)
				}
				_ = json.NewDecoder(r.Body).Decode(&got)
				_ = json.NewEncoder(w).Encode(map[string]any{"request_id": "r", "data": map[string]any{
					"models": []string{"lite", "pro", "max"}, "default_model": "lite", "mate_model": "pro", "mate": true, "can_edit": true,
				}})
			}))
			t.Cleanup(srv.Close)
			newClientFn = func() (*flashduty.Client, error) {
				return flashduty.NewClient("test-key", flashduty.WithBaseURL(srv.URL))
			}
			if _, err := execCommand(append([]string{"safari", "model-update"}, tc.args...)...); err != nil {
				t.Fatalf("model-update: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("body = %v, want %v", got, tc.want)
			}
		})
	}
}
