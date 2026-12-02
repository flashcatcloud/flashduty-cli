package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/flashcatcloud/go-flashduty"
)

func requireIncidentCardFootersSDK(t *testing.T) {
	t.Helper()
	if _, ok := reflect.TypeFor[flashduty.TemplateUpdateRequest]().FieldByName("IncidentCardFooters"); !ok {
		t.Fatalf("linked go-flashduty module lacks TemplateUpdateRequest.IncidentCardFooters; publish/tag go-flashduty feat/incident-card-footers and bump require in go.mod (or run locally with GOWORK including go-flashduty)")
	}
}

func newRawBodyStub(t *testing.T, respData any) (lastPath, lastRawBody *string) {
	t.Helper()
	var path, rawBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		path = r.URL.Path
		rawBody = strings.TrimSpace(string(b))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"request_id": gfStubRequestID,
			"error":      map[string]any{"code": "OK", "message": ""},
			"data":       respData,
		})
	}))
	t.Cleanup(srv.Close)
	newClientFn = func() (*flashduty.Client, error) {
		return flashduty.NewClient("test-key", flashduty.WithBaseURL(srv.URL))
	}
	return &path, &rawBody
}

func TestCommandTemplateUpdateIncidentCardFootersWireFormat(t *testing.T) {
	requireIncidentCardFootersSDK(t)
	cases := []struct {
		name     string
		args     []string
		wantJSON string
	}{
		{
			name: "omitted leaves incident_card_footers absent",
			args: []string{
				"template", "update", "6605a1b2c3d4e5f6a7b8c9d0",
				"--template-name", "Prod",
			},
			wantJSON: `{"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
		{
			name: "explicit null omits incident_card_footers without warning",
			args: []string{
				"template", "update", "6605a1b2c3d4e5f6a7b8c9d0",
				"--template-name", "Prod",
				"--data", `{"incident_card_footers":null}`,
			},
			wantJSON: `{"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
		{
			name: "empty object sends literal empty object to clear all channels",
			args: []string{
				"template", "update", "6605a1b2c3d4e5f6a7b8c9d0",
				"--template-name", "Prod",
				"--data", `{"incident_card_footers":{}}`,
			},
			wantJSON: `{"incident_card_footers":{},"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
		{
			name: "pinned_comment with explicit false booleans preserved",
			args: []string{
				"template", "update", "6605a1b2c3d4e5f6a7b8c9d0",
				"--template-name", "Prod",
				"--data", `{"incident_card_footers":{"feishu_app":{"mode":"pinned_comment","pin_ai_sre":false,"pin_comment_type_ids":["6605a1b2c3d4e5f6a7b8c9d1"],"keep_latest_activity":false},"zoom_app":{"mode":"hidden"}}}`,
			},
			wantJSON: `{"incident_card_footers":{"feishu_app":{"keep_latest_activity":false,"mode":"pinned_comment","pin_ai_sre":false,"pin_comment_type_ids":["6605a1b2c3d4e5f6a7b8c9d1"]},"zoom_app":{"mode":"hidden"}},"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			saveAndResetGlobals(t)
			gotPath, gotBody := newRawBodyStub(t, map[string]any{})

			_, stderrText, err := execCommandSplit(tc.args...)
			if err != nil {
				t.Fatalf("execCommandSplit(%v): %v (stderr=%q)", tc.args, err, stderrText)
			}
			if stderrText != "" {
				t.Errorf("unexpected stderr warning (field stripped?): %q", stderrText)
			}
			if *gotPath != "/template/update" {
				t.Errorf("path = %q, want /template/update", *gotPath)
			}
			if *gotBody != tc.wantJSON {
				t.Errorf("wire JSON = %s\nwant      = %s", *gotBody, tc.wantJSON)
			}
		})
	}
}

func TestCommandTemplateCreateIncidentCardFootersWireFormat(t *testing.T) {
	requireIncidentCardFootersSDK(t)
	saveAndResetGlobals(t)
	gotPath, gotBody := newRawBodyStub(t, map[string]any{
		"template_id":   "6605a1b2c3d4e5f6a7b8c9d0",
		"template_name": "Prod",
	})

	_, stderrText, err := execCommandSplit(
		"template", "create",
		"--template-name", "Prod",
		"--data", `{"incident_card_footers":{"dingtalk_app":{"mode":"pinned_comment","pin_ai_sre":false,"keep_latest_activity":true}}}`,
	)
	if err != nil {
		t.Fatalf("template create: %v (stderr=%q)", err, stderrText)
	}
	if stderrText != "" {
		t.Errorf("unexpected stderr warning: %q", stderrText)
	}
	if *gotPath != "/template/create" {
		t.Errorf("path = %q, want /template/create", *gotPath)
	}
	want := `{"incident_card_footers":{"dingtalk_app":{"keep_latest_activity":true,"mode":"pinned_comment","pin_ai_sre":false}},"template_name":"Prod"}`
	if *gotBody != want {
		t.Errorf("wire JSON = %s\nwant      = %s", *gotBody, want)
	}
}

func TestCommandTemplatePreviewIncidentCardFootersAndStageWireFormat(t *testing.T) {
	requireIncidentCardFootersSDK(t)
	saveAndResetGlobals(t)
	gotPath, gotBody := newRawBodyStub(t, map[string]any{
		"success":          true,
		"content":          "rendered",
		"message":          "",
		"size_bytes":       8,
		"size_limit_bytes": 30720,
		"card": map[string]any{
			"title": "Mock incident",
			"elements": []map[string]any{
				{"type": "template"},
				{"type": "footer_pinned", "label": "AI SRE", "content": "Root cause found"},
				{"type": "divider"},
				{"type": "footer_note", "content": "Alice acknowledged"},
			},
		},
	})

	stdoutText, stderrText, err := execCommandSplit(
		"template", "preview",
		"--type", "feishu_app",
		"--preview-stage", "normal_comment",
		"--data", `{"incident_card_footers":{"feishu_app":{"mode":"pinned_comment","pin_ai_sre":false,"keep_latest_activity":false}}}`,
		"--json",
	)
	if err != nil {
		t.Fatalf("template preview: %v (stderr=%q)", err, stderrText)
	}
	if stderrText != "" {
		t.Errorf("unexpected stderr warning: %q", stderrText)
	}
	if *gotPath != "/template/preview" {
		t.Errorf("path = %q, want /template/preview", *gotPath)
	}
	want := `{"incident_card_footers":{"feishu_app":{"keep_latest_activity":false,"mode":"pinned_comment","pin_ai_sre":false}},"preview_stage":"normal_comment","type":"feishu_app"}`
	if *gotBody != want {
		t.Errorf("wire JSON = %s\nwant      = %s", *gotBody, want)
	}
	if !strings.Contains(stdoutText, `"footer_pinned"`) || !strings.Contains(stdoutText, `"footer_note"`) || !strings.Contains(stdoutText, `"AI SRE"`) {
		t.Errorf("preview output missing footer elements:\n%s", stdoutText)
	}
}

func TestCommandTemplateUpdateUnknownExtraFooterChildWarnsOnly(t *testing.T) {
	requireIncidentCardFootersSDK(t)
	cases := []struct {
		name     string
		data     string
		wantWarn string
		wantBody string
	}{
		{
			name:     "ordinary unknown extra child",
			data:     `{"incident_card_footers":{"slack_app":{"mode":"pinned_comment","unknown_extra":true}}}`,
			wantWarn: "warning: --data fields not sent, unknown to this CLI version: incident_card_footers.slack_app.unknown_extra\n",
			wantBody: `{"incident_card_footers":{"slack_app":{"mode":"pinned_comment"}},"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
		{
			name:     "unknown literal dotted key ending with declared child name",
			data:     `{"incident_card_footers":{"slack_app":{"mode":"pinned_comment","extra.keep_latest_activity":true}}}`,
			wantWarn: "warning: --data fields not sent, unknown to this CLI version: incident_card_footers.slack_app.extra.keep_latest_activity\n",
			wantBody: `{"incident_card_footers":{"slack_app":{"mode":"pinned_comment"}},"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
		{
			name:     "mixed-case declared fields bind cleanly without warning",
			data:     `{"Incident_Card_Footers":{"slack_app":{"Mode":"pinned_comment","Keep_Latest_Activity":false}}}`,
			wantWarn: "",
			wantBody: `{"incident_card_footers":{"slack_app":{"keep_latest_activity":false,"mode":"pinned_comment"}},"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			saveAndResetGlobals(t)
			gotPath, gotBody := newRawBodyStub(t, map[string]any{})

			_, stderrText, err := execCommandSplit(
				"template", "update", "6605a1b2c3d4e5f6a7b8c9d0",
				"--template-name", "Prod",
				"--data", tc.data,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v (stderr=%q)", err, stderrText)
			}
			if stderrText != tc.wantWarn {
				t.Errorf("stderr = %q, want %q", stderrText, tc.wantWarn)
			}
			if *gotPath != "/template/update" {
				t.Errorf("path = %q, want /template/update", *gotPath)
			}
			if *gotBody != tc.wantBody {
				t.Errorf("wire JSON = %s\nwant      = %s", *gotBody, tc.wantBody)
			}
		})
	}
}
