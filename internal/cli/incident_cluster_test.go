package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flashcatcloud/go-flashduty"
)

func TestCommandIncidentRecall_RequestAndOutputFormats(t *testing.T) {
	longDiag := "ROOT_CAUSE_START: " + strings.Repeat("redis shard-3 OOM maxmemory exhausted and client pool blocked; ", 120) + "ROOT_CAUSE_END_VERBATIM"
	if len(longDiag) < 5000 {
		t.Fatalf("expected long diag fixture >= 5000 bytes, got %d", len(longDiag))
	}

	recallPayload := map[string]any{
		"matched":     true,
		"track":       "theme",
		"match_score": 0.9125,
		"theme": map[string]any{
			"theme_id":                "66c0a1b2c3d4e5f6a7b8c9d1",
			"account_id":              1001,
			"channel_id":              55,
			"status":                  "active",
			"title":                   "Redis shard-3 OOM",
			"title_source":            "llm",
			"dominant_rule":           "redis_oom_critical",
			"incident_count":          14,
			"substantive_count":       12,
			"diagnosed_count":         5,
			"first_seen_at":           1700000000,
			"last_seen_at":            1700500000,
			"time_span_sec":           500000,
			"short_unacked_10m_share": 0.14,
			"governance_flags":        []string{"flapping_noise"},
			"adaptive_threshold":      0.71,
			"tau_multi":               0.66,
			"created_at":              1700000000,
			"updated_at":              1700500000,
			"experience_summary": map[string]any{
				"summary":            "Shard-3 runs out of maxmemory during peak traffic.",
				"common_root_causes": []string{"maxmemory too low", "missing eviction policy"},
				"quick_checks":       []string{"redis-cli info memory"},
				"suggested_actions":  []string{"raise maxmemory to 8G"},
				"updated_at":         1700500100,
			},
		},
		"precedents": []map[string]any{
			{
				"incident_id":     "66c0a1b2c3d4e5f6a7b8c9d2",
				"num":             "A1B2C3",
				"title":           "Order API 5xx due to Redis OOM",
				"start_time":      1700400000,
				"score":           0.934,
				"sub_cluster_key": "shard-3",
				"has_diagnosis":   true,
				"diag_source":     "ai_sre",
				"diag_text":       longDiag,
			},
		},
	}

	t.Run("default limit and toon output preserves full diag_text", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = recallPayload

		stdout, stderr, err := execCommandSplit("incident", "recall", "66c0a1b2c3d4e5f6a7b8c9d0", "--output-format", "toon")
		if err != nil {
			t.Fatalf("execCommandSplit: %v (stderr=%s)", err, stderr)
		}
		if stub.lastPath != "/incident/cluster/recall" {
			t.Fatalf("path = %q, want /incident/cluster/recall", stub.lastPath)
		}
		if stub.lastBody["incident_id"] != "66c0a1b2c3d4e5f6a7b8c9d0" {
			t.Fatalf("incident_id = %#v, want 66c0a1b2c3d4e5f6a7b8c9d0", stub.lastBody["incident_id"])
		}
		if got, _ := stub.lastBody["limit"].(float64); got != 5 {
			t.Fatalf("limit = %#v, want 5", stub.lastBody["limit"])
		}
		for _, want := range []string{
			"matched: true",
			"track: theme",
			"match_score: 0.9125",
			"theme_id: 66c0a1b2c3d4e5f6a7b8c9d1",
			"diag_source",
			"diag_text",
			"ROOT_CAUSE_START:",
			"ROOT_CAUSE_END_VERBATIM",
			longDiag,
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("toon output missing %q", want)
			}
		}
		if strings.Contains(stdout, "DiagText") || strings.Contains(stdout, "MatchScore") {
			t.Errorf("toon output must use snake_case tags, not Go field names:\n%s", stdout)
		}
	})

	t.Run("custom limit and json output preserves full diag_text", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = recallPayload

		out, err := execCommand("incident", "recall", "66c0a1b2c3d4e5f6a7b8c9d0", "--limit", "10", "--json")
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		if got, _ := stub.lastBody["limit"].(float64); got != 10 {
			t.Fatalf("limit = %#v, want 10", stub.lastBody["limit"])
		}
		var parsed incidentClusterRecallResponse
		if err := json.Unmarshal([]byte(out), &parsed); err != nil {
			t.Fatalf("unmarshal json output: %v\n%s", err, out)
		}
		if !parsed.Matched || parsed.Track != "theme" || len(parsed.Precedents) != 1 {
			t.Fatalf("unexpected parsed recall response: %+v", parsed)
		}
		if parsed.Precedents[0].DiagText != longDiag {
			t.Fatalf("diag_text was modified or truncated: got len=%d want len=%d", len(parsed.Precedents[0].DiagText), len(longDiag))
		}
	})

	t.Run("fields projection works in json mode", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = recallPayload

		out, err := execCommand("incident", "recall", "66c0a1b2c3d4e5f6a7b8c9d0", "--json", "--fields", "matched,track,match_score")
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(out), &obj); err != nil {
			t.Fatalf("unmarshal projected json: %v\n%s", err, out)
		}
		if len(obj) != 3 || obj["matched"] != true || obj["track"] != "theme" {
			t.Fatalf("unexpected projected object: %#v", obj)
		}
	})

	t.Run("table mode preserves full diag_text verbatim", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = recallPayload

		out, err := execCommand("incident", "recall", "66c0a1b2c3d4e5f6a7b8c9d0")
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		for _, want := range []string{
			"Matched:     true",
			"Track:       theme",
			"Redis shard-3 OOM",
			"Shard-3 runs out of maxmemory during peak traffic.",
			"ROOT_CAUSE_START:",
			"ROOT_CAUSE_END_VERBATIM",
			longDiag,
		} {
			if !strings.Contains(out, want) {
				t.Errorf("table output missing %q", want)
			}
		}
	})

	t.Run("resolves 6-char short incident num before recall", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.dataForPath = func(path string, _ map[string]any) any {
			if path == "/incident/list" {
				return map[string]any{
					"items": []map[string]any{{
						"incident_id": "66c0a1b2c3d4e5f6a7b8c9d0",
						"num":         "A1B2C3",
						"title":       "Redis OOM",
					}},
				}
			}
			return map[string]any{"matched": false, "track": "none", "match_score": 0, "precedents": []any{}}
		}

		out, err := execCommand("incident", "recall", "A1B2C3", "--json")
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		if stub.lastPath != "/incident/cluster/recall" {
			t.Fatalf("lastPath = %q, want /incident/cluster/recall", stub.lastPath)
		}
		if stub.lastBody["incident_id"] != "66c0a1b2c3d4e5f6a7b8c9d0" {
			t.Fatalf("resolved incident_id = %#v, want 66c0a1b2c3d4e5f6a7b8c9d0", stub.lastBody["incident_id"])
		}
		if !strings.Contains(out, `"track": "none"`) {
			t.Fatalf("unexpected unmatched json: %s", out)
		}
	})

	t.Run("rejects invalid limit without hitting server", func(t *testing.T) {
		for _, bad := range []string{"0", "-1", "21"} {
			saveAndResetGlobals(t)
			stub := newGFStub(t)
			_, err := execCommand("incident", "recall", "66c0a1b2c3d4e5f6a7b8c9d0", "--limit", bad)
			if err == nil {
				t.Errorf("limit=%s: expected error, got nil", bad)
			}
			if stub.requests != 0 {
				t.Errorf("limit=%s: expected 0 HTTP requests, got %d", bad, stub.requests)
			}
		}
	})
}

func TestCommandIncidentThemeList_RequestAndOutputs(t *testing.T) {
	listPayload := map[string]any{
		"total": 2,
		"items": []map[string]any{
			{
				"theme_id":                "66c0a1b2c3d4e5f6a7b8c9d1",
				"account_id":              1001,
				"channel_id":              42,
				"status":                  "active",
				"title":                   "Gateway API 504 timeout",
				"title_source":            "llm",
				"dominant_rule":           "gateway_504",
				"incident_count":          18,
				"substantive_count":       15,
				"diagnosed_count":         4,
				"first_seen_at":           1700000000,
				"last_seen_at":            1700800000,
				"time_span_sec":           800000,
				"short_unacked_10m_share": 0.16,
				"governance_flags":        []string{"flapping_noise"},
				"adaptive_threshold":      0.72,
				"tau_multi":               0.67,
				"created_at":              1700000000,
				"updated_at":              1700800000,
			},
		},
		"last_run": map[string]any{
			"run_id":                "66c0a1b2c3d4e5f6a7b8c9ff",
			"account_id":            1001,
			"channel_id":            42,
			"status":                "succeeded",
			"trigger_source":        "schedule",
			"total_incidents":       120,
			"substantive_incidents": 98,
			"diagnosed_incidents":   19,
			"theme_count":           2,
			"active_theme_count":    2,
			"id_churn_rate":         0.01,
			"tau_multi":             0.67,
			"duration_ms":           84,
		},
	}

	t.Run("all filter flags reach wire and toon renders snake_case", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = listPayload

		stdout, stderr, err := execCommandSplit(
			"incident", "theme", "list",
			"--channel-id", "42",
			"--status", "active",
			"--governance-flag", "flapping_noise",
			"--orderby", "incident_count",
			"--asc",
			"--page", "2",
			"--limit", "15",
			"--output-format", "toon",
		)
		if err != nil {
			t.Fatalf("execCommandSplit: %v (stderr=%s)", err, stderr)
		}
		if stub.lastPath != "/incident/theme/list" {
			t.Fatalf("path = %q, want /incident/theme/list", stub.lastPath)
		}
		if got, _ := stub.lastBody["channel_id"].(float64); got != 42 {
			t.Fatalf("channel_id = %#v, want 42", stub.lastBody["channel_id"])
		}
		if stub.lastBody["status"] != "active" {
			t.Fatalf("status = %#v, want active", stub.lastBody["status"])
		}
		if stub.lastBody["governance_flag"] != "flapping_noise" {
			t.Fatalf("governance_flag = %#v, want flapping_noise", stub.lastBody["governance_flag"])
		}
		if stub.lastBody["orderby"] != "incident_count" {
			t.Fatalf("orderby = %#v, want incident_count", stub.lastBody["orderby"])
		}
		if stub.lastBody["asc"] != true {
			t.Fatalf("asc = %#v, want true", stub.lastBody["asc"])
		}
		if got, _ := stub.lastBody["p"].(float64); got != 2 {
			t.Fatalf("p = %#v, want 2", stub.lastBody["p"])
		}
		if got, _ := stub.lastBody["limit"].(float64); got != 15 {
			t.Fatalf("limit = %#v, want 15", stub.lastBody["limit"])
		}
		for _, want := range []string{"theme_id", "66c0a1b2c3d4e5f6a7b8c9d1", "Gateway API 504 timeout", "total: 2", "last_run:"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("toon output missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("table mode renders rows and footer", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = listPayload

		out, err := execCommand("incident", "theme", "list", "--channel-id", "42")
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		for _, want := range []string{"THEME ID", "Gateway API 504 timeout", "18 (sub:15 diag:4)", "flapping_noise", "Showing 1 result"} {
			if !strings.Contains(out, want) {
				t.Errorf("table output missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("empty structured output remains valid json", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = map[string]any{"items": []any{}, "total": 0}

		out, err := execCommand("incident", "theme", "list", "--channel-id", "42", "--json")
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		var parsed incidentThemeListResponse
		if err := json.Unmarshal([]byte(out), &parsed); err != nil {
			t.Fatalf("empty json output not valid JSON: %v\n%s", err, out)
		}
		if parsed.Total != 0 || len(parsed.Items) != 0 {
			t.Fatalf("unexpected empty response: %+v", parsed)
		}
	})

	t.Run("fields projection on envelope without last_run", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = map[string]any{
			"total": 1,
			"items": listPayload["items"],
		}

		out, err := execCommand("incident", "theme", "list", "--channel-id", "42", "--json", "--fields", "theme_id,title,status")
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(out), &obj); err != nil {
			t.Fatalf("unmarshal projected json: %v\n%s", err, out)
		}
		items, ok := obj["items"].([]any)
		if !ok || len(items) != 1 {
			t.Fatalf("expected 1 projected item, got %#v", obj)
		}
		row := items[0].(map[string]any)
		if len(row) != 3 || row["theme_id"] != "66c0a1b2c3d4e5f6a7b8c9d1" || row["status"] != "active" {
			t.Fatalf("unexpected projected row: %#v", row)
		}
	})

	t.Run("validates channel-id, page, and limit", func(t *testing.T) {
		cases := [][]string{
			{"incident", "theme", "list", "--channel-id", "0"},
			{"incident", "theme", "list", "--channel-id", "42", "--page", "0"},
			{"incident", "theme", "list", "--channel-id", "42", "--limit", "101"},
		}
		for _, args := range cases {
			saveAndResetGlobals(t)
			stub := newGFStub(t)
			if _, err := execCommand(args...); err == nil {
				t.Errorf("args %v: expected error, got nil", args)
			}
			if stub.requests != 0 {
				t.Errorf("args %v: expected 0 HTTP requests, got %d", args, stub.requests)
			}
		}
	})
}

func TestCommandIncidentThemeInfo_RequestAndOutputs(t *testing.T) {
	longDiag := "FULL_MEMBER_DIAG_START: " + strings.Repeat("upstream gateway pool saturation caused 504; ", 110) + "FULL_MEMBER_DIAG_END"

	infoPayload := map[string]any{
		"theme": map[string]any{
			"theme_id":                "66c0a1b2c3d4e5f6a7b8c9d1",
			"account_id":              1001,
			"channel_id":              42,
			"status":                  "active",
			"title":                   "Gateway API 504 timeout",
			"title_source":            "manual",
			"incident_count":          10,
			"substantive_count":       9,
			"diagnosed_count":         3,
			"first_seen_at":           1700000000,
			"last_seen_at":            1700800000,
			"time_span_sec":           800000,
			"short_unacked_10m_share": 0.1,
			"adaptive_threshold":      0.73,
			"tau_multi":               0.66,
			"scope_badges": []map[string]any{
				{"key": "env", "value": "prod", "coverage": 1.0},
			},
			"top_breakdowns": []map[string]any{
				{
					"key":             "service",
					"coverage":        0.9,
					"distinct_values": 2,
					"entropy":         0.88,
					"score":           0.79,
					"values": []map[string]any{
						{"value": "api-gw", "count": 6, "share": 0.6},
						{"value": "order-gw", "count": 3, "share": 0.3},
					},
				},
			},
		},
		"members": []map[string]any{
			{
				"theme_id":          "66c0a1b2c3d4e5f6a7b8c9d1",
				"incident_id":       "66c0a1b2c3d4e5f6a7b8c9d2",
				"num":               "D4E5F6",
				"title":             "Gateway 504 on /checkout",
				"incident_start_at": 1700700000,
				"is_substantive":    true,
				"is_short_flap":     false,
				"has_diagnosis":     true,
				"diag_source":       "human",
				"diag_text":         longDiag,
				"score_to_centroid": 0.91,
				"sub_cluster_key":   "api-gw",
				"assigned_by":       "leiden",
				"created_at":        1700700100,
			},
		},
	}

	t.Run("default member-limit and toon output preserves full diag_text", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = infoPayload

		stdout, stderr, err := execCommandSplit(
			"incident", "theme", "info",
			"--channel-id", "42",
			"--theme-id", "66c0a1b2c3d4e5f6a7b8c9d1",
			"--output-format", "toon",
		)
		if err != nil {
			t.Fatalf("execCommandSplit: %v (stderr=%s)", err, stderr)
		}
		if stub.lastPath != "/incident/theme/info" {
			t.Fatalf("path = %q, want /incident/theme/info", stub.lastPath)
		}
		if got, _ := stub.lastBody["channel_id"].(float64); got != 42 {
			t.Fatalf("channel_id = %#v, want 42", stub.lastBody["channel_id"])
		}
		if stub.lastBody["theme_id"] != "66c0a1b2c3d4e5f6a7b8c9d1" {
			t.Fatalf("theme_id = %#v, want 66c0a1b2c3d4e5f6a7b8c9d1", stub.lastBody["theme_id"])
		}
		if got, _ := stub.lastBody["member_limit"].(float64); got != 50 {
			t.Fatalf("member_limit = %#v, want 50", stub.lastBody["member_limit"])
		}
		for _, want := range []string{"theme:", "members", "FULL_MEMBER_DIAG_START:", "FULL_MEMBER_DIAG_END", longDiag} {
			if !strings.Contains(stdout, want) {
				t.Errorf("toon output missing %q", want)
			}
		}
	})

	t.Run("custom member-limit and table output preserves full diag_text", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)
		stub.data = infoPayload

		out, err := execCommand(
			"incident", "theme", "info",
			"--channel-id", "42",
			"--theme-id", "66c0a1b2c3d4e5f6a7b8c9d1",
			"--member-limit", "25",
		)
		if err != nil {
			t.Fatalf("execCommand: %v", err)
		}
		if got, _ := stub.lastBody["member_limit"].(float64); got != 25 {
			t.Fatalf("member_limit = %#v, want 25", stub.lastBody["member_limit"])
		}
		for _, want := range []string{"Gateway API 504 timeout", "env=prod", "api-gw", longDiag} {
			if !strings.Contains(out, want) {
				t.Errorf("table output missing %q", want)
			}
		}
	})
}

func TestCommandIncidentCluster_HandlesServerErrors(t *testing.T) {
	saveAndResetGlobals(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"request_id":"req-403","error":{"code":"NoLicense","message":"This feature requires the On-call Professional plan."}}`))
	}))
	t.Cleanup(srv.Close)

	newClientFn = func() (*flashduty.Client, error) {
		return flashduty.NewClient("test-key", flashduty.WithBaseURL(srv.URL))
	}

	_, err := execCommand("incident", "recall", "66c0a1b2c3d4e5f6a7b8c9d0", "--output-format", "toon")
	if err == nil {
		t.Fatal("expected error on 403 NoLicense, got nil")
	}
	if !strings.Contains(err.Error(), "NoLicense") && !strings.Contains(err.Error(), "Professional") {
		t.Fatalf("unexpected error message: %v", err)
	}
}
